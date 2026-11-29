package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Backup records everything needed to undo a run.
type Backup struct {
	Serial    string            `json:"serial"`
	Time      string            `json:"time"`
	Profile   string            `json:"profile"`
	Home      string            `json:"home"`
	Settings  map[string]string `json:"settings"`
	Removed   []string          `json:"removed"`
	Disabled  []string          `json:"disabled"`
	Components []string          `json:"components"`
	TuneRC    bool              `json:"tuneRc"`
	SysEdited bool              `json:"systemEdited"`
}

// Job options sent by the UI.
type Job struct {
	Serial  string   `json:"serial"`
	Lang    string   `json:"lang"`
	Steps   []string `json:"steps"`   // security, system, remove, logs, speed, smarttube, launcher
	Remove  []string `json:"remove"`  // packages chosen in the UI
	Profile string   `json:"profile"` // detected profile id
	Timezone string  `json:"timezone"` // IANA zone of the PC, e.g. Europe/Istanbul
}

type runner struct {
	d    *Device
	job  Job
	prof Profile
	log  func(string)
	bk   *Backup
}

func (r *runner) t(tr, en string) string {
	if r.job.Lang == "tr" {
		return tr
	}
	return en
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var settingKeys = []string{
	"global window_animation_scale", "global transition_animation_scale", "global animator_duration_scale",
	"global wifi_scan_always_enabled", "global ble_scan_always_enabled",
	"global network_recommendations_enabled", "global verifier_verify_adb_installs",
	"secure location_mode", "global cached_apps_freezer",
}

func backupDir() string {
	if exe, err := os.Executable(); err == nil {
		d := filepath.Join(filepath.Dir(exe), "backups")
		if os.MkdirAll(d, 0o755) == nil {
			if f, err := os.CreateTemp(d, ".w"); err == nil {
				f.Close()
				os.Remove(f.Name())
				return d
			}
		}
	}
	d := filepath.Join(cacheDir(), "backups")
	_ = os.MkdirAll(d, 0o755)
	return d
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_.-]`)
var tzOK = regexp.MustCompile(`^[A-Za-z]+(/[A-Za-z0-9_+-]+){1,2}$`)

func backupPath(serial string) string {
	return filepath.Join(backupDir(), unsafeName.ReplaceAllString(serial, "_")+".json")
}

func (r *runner) saveBackup() {
	b, _ := json.MarshalIndent(r.bk, "", "  ")
	_ = os.WriteFile(backupPath(r.d.Serial), b, 0o644)
}

// loadBackup returns the stored backup for this device (merged across runs).
func loadBackup(serial string) (*Backup, error) {
	b, err := os.ReadFile(backupPath(serial))
	if err != nil {
		return nil, err
	}
	var bk Backup
	return &bk, json.Unmarshal(b, &bk)
}

func homeActivity(d *Device) string {
	out := d.Sh("cmd package resolve-activity --brief -c android.intent.category.HOME -a android.intent.action.MAIN | tail -1")
	if strings.Contains(out, "/") {
		return strings.TrimSpace(out)
	}
	return ""
}

// Run executes the selected steps.
func RunJob(d *Device, job Job, log func(string)) error {
	r := &runner{d: d, job: job, prof: profileByID(job.Profile), log: log}

	// ---- backup (merge with an older one so undo always reaches the original state) ----
	if old, err := loadBackup(d.Serial); err == nil {
		r.bk = old
	} else {
		r.bk = &Backup{Serial: d.Serial, Profile: job.Profile, Settings: map[string]string{}, Home: homeActivity(d)}
		for _, k := range settingKeys {
			r.bk.Settings[k] = strings.TrimSpace(d.Sh("settings get " + k))
		}
	}
	r.bk.Time = time.Now().Format(time.RFC3339)
	r.saveBackup()
	log("💾 " + r.t("Yedek: ", "Backup: ") + backupPath(d.Serial))

	// clock: many of these devices ship with GMT and no working time zone detection
	if tzOK.MatchString(job.Timezone) {
		cur := strings.TrimSpace(d.Sh("getprop persist.sys.timezone"))
		if cur != job.Timezone {
			d.Sh("service call alarm 3 s16 " + job.Timezone + " >/dev/null; settings put global auto_time 1")
			log("🕒 " + r.t("Saat dilimi: ", "Time zone: ") + cur + " → " + job.Timezone)
		}
	}

	needRoot := has(job.Steps, "system") || has(job.Steps, "logs") || has(job.Steps, "speed") || has(job.Steps, "security")
	if needRoot && d.Root == "" {
		if m := d.EnableRoot(log); m != "" {
			log("🔓 " + r.t("Root erişimi: ", "Root access: ") + m)
		} else {
			log("ℹ " + r.t("Root yok: sadece kullanıcı düzeyi işlemler yapılacak.", "No root: only user-level actions will run."))
		}
	}

	steps := []struct {
		id string
		fn func() error
	}{
		{"security", r.security},
		{"system", r.systemClean},
		{"remove", r.removePkgs},
		{"logs", r.logs},
		{"speed", r.speed},
		{"smarttube", r.smarttube},
		{"launcher", r.launcher},
	}
	for _, s := range steps {
		if !has(job.Steps, s.id) {
			continue
		}
		if err := s.fn(); err != nil {
			log("⚠ " + s.id + ": " + err.Error())
		}
		r.saveBackup()
	}
	if has(job.Steps, "lockdown") {
		r.lockdown() // last: this ends the network ADB session
	}
	log("✅ " + r.t("Bitti.", "Done."))
	return nil
}

func (r *runner) uninstall(pkg string, full bool) bool {
	r.d.Sh("am force-stop " + pkg)
	var out string
	if full {
		out = r.d.Sh("pm uninstall " + pkg)
	}
	if !strings.Contains(out, "Success") {
		out = r.d.Sh("pm uninstall -k --user 0 " + pkg)
		if strings.Contains(out, "Success") && !has(r.bk.Removed, pkg) {
			r.bk.Removed = append(r.bk.Removed, pkg)
		}
	}
	ok := strings.Contains(out, "Success")
	if !ok { // fall back to disabling
		if strings.Contains(r.d.Sh("pm disable-user --user 0 "+pkg), "disabled") {
			if !has(r.bk.Disabled, pkg) {
				r.bk.Disabled = append(r.bk.Disabled, pkg)
			}
			ok = true
		}
	}
	// Android 12 can soft-reboot (KeyChain race) when many packages are removed back to back.
	time.Sleep(2500 * time.Millisecond)
	return ok
}

func (r *runner) isDataApp(pkg string) bool {
	return strings.Contains(r.d.Sh("pm path "+pkg), "/data/app/")
}

// security: stop backdoors and remove known malware packages.
func (r *runner) security() error {
	r.log("🛡 " + r.t("Zararlı yazılım temizliği", "Malware cleanup"))
	if r.d.Root != "" {
		for _, s := range r.prof.InitServices {
			r.d.RootSh("stop " + s)
		}
		for k, v := range r.prof.OffProps {
			r.d.RootSh("setprop " + k + " " + v)
		}
		r.d.RootSh("stop daemon12138 2>/dev/null; kill -9 $(pidof daemon12138) 2>/dev/null; rm -rf /data/adb/prebuilt /data/cells")
	}
	pk, _, _ := r.d.packages()
	for _, m := range malwareIOC {
		if _, ok := pk[m.Name]; !ok {
			continue
		}
		full := r.isDataApp(m.Name)
		if r.uninstall(m.Name, full) {
			r.log("  ✔ " + m.Name)
		} else {
			r.log("  ✖ " + m.Name)
		}
	}
	return nil
}

// ensureSystemWritable remounts system partitions with overlayfs (adb root only).
func (r *runner) ensureSystemWritable() error {
	if r.d.Root != "adbroot" {
		return errors.New(r.t("sistem bölümü için 'adb root' gerekiyor (userdebug yazılım)", "system partition needs 'adb root' (userdebug firmware)"))
	}
	out, _ := r.d.adb.Run(2*time.Minute, r.d.adbArgs("remount")...)
	if strings.Contains(strings.ToLower(out), "reboot") {
		r.log("🔁 " + r.t("Doğrulama kapatıldı, cihaz yeniden başlatılıyor (1-2 dk)...", "Verity disabled, rebooting device (1-2 min)..."))
		_, _ = r.d.adb.Run(30*time.Second, r.d.adbArgs("reboot")...)
		time.Sleep(15 * time.Second)
		r.log("   " + r.t("Görüntü 2 dakikada gelmezse kumandadaki güç tuşuna basın ya da fişi çekip takın.",
			"If there is no picture after 2 minutes, press the remote's power button or unplug and replug."))
		if !r.d.WaitBoot(8*time.Minute, r.log) {
			return errors.New(r.t("cihaz geri gelmedi", "device did not come back"))
		}
		r.d.Root = ""
		if r.d.EnableRoot(r.log) != "adbroot" {
			return errors.New("adb root lost")
		}
		out, _ = r.d.adb.Run(2*time.Minute, r.d.adbArgs("remount")...)
	}
	if strings.TrimSpace(r.d.Sh("touch /system/.pw && rm /system/.pw && echo ok")) != "ok" {
		return errors.New("remount failed: " + strings.TrimSpace(out))
	}
	r.bk.SysEdited = true
	return nil
}

// systemClean deletes backdoor binaries and vendor droppers from the system image (overlay, reversible).
func (r *runner) systemClean() error {
	r.log("🧹 " + r.t("Sistem dosyalarından arka kapı/yükleyici temizliği", "Removing backdoor/droppers from system files"))
	if len(r.prof.SystemFiles) == 0 {
		r.log("  " + r.t("Bu profil için sistem dosyası listesi yok.", "No system file list for this profile."))
		return nil
	}
	if err := r.ensureSystemWritable(); err != nil {
		return err
	}
	for _, f := range r.prof.SystemFiles {
		if fileExists(r.d, f) {
			r.d.Sh("rm -rf " + shQuote(f))
			r.log("  ✔ " + f)
		}
	}
	if fileExists(r.d, "/system/etc/init/vendor.daemon12138.rc") {
		r.d.Sh("echo '# disabled by projection-optimizer' > /system/etc/init/vendor.daemon12138.rc")
	}
	return nil
}

func (r *runner) removePkgs() error {
	r.log("📦 " + r.t("Seçilen uygulamalar kaldırılıyor", "Removing selected apps"))
	pk, _, _ := r.d.packages()
	for _, p := range r.job.Remove {
		if _, ok := pk[p]; !ok {
			continue
		}
		if r.uninstall(p, false) {
			r.log("  ✔ " + p)
		} else {
			r.log("  ✖ " + p)
		}
	}
	return nil
}

func (r *runner) logs() error {
	r.log("🗑 " + r.t("Kayıt çöpü ve önbellek temizliği", "Log spam and cache cleanup"))
	if r.d.Root != "" {
		r.d.RootSh("setprop persist.abc_switch 0; stop abc; stop logcatd; setprop logd.logpersistd.enable false; setprop persist.logd.logpersistd ''")
		before := strings.TrimSpace(r.d.RootSh("du -sm /data/vendor/logs /data/misc/logd /data/anr /data/system/dropbox /data/tombstones 2>/dev/null | awk '{s+=$1}END{print s}'"))
		r.d.RootSh("rm -rf /data/vendor/logs/* /data/misc/logd/* /data/anr/* /data/system/dropbox/* /data/tombstones/*")
		r.log("  ✔ " + before + " MB " + r.t("silindi", "deleted"))
	}
	r.d.Sh("setprop persist.logd.size 65536")
	r.d.Sh("pm trim-caches 64G")
	r.log("  ✔ " + r.t("Uygulama önbellekleri temizlendi", "App caches trimmed"))
	return nil
}

func (r *runner) speed() error {
	r.log("⚡ " + r.t("Hız ve gecikme ayarları", "Speed and latency tuning"))
	r.d.Sh(strings.Join([]string{
		"settings put global window_animation_scale 0",
		"settings put global transition_animation_scale 0",
		"settings put global animator_duration_scale 0",
		"settings put global wifi_scan_always_enabled 0",
		"settings put global ble_scan_always_enabled 0",
		"settings put global network_recommendations_enabled 0",
		"settings put global verifier_verify_adb_installs 0",
	}, "; "))
	r.log("  ✔ " + r.t("Animasyonlar ve arka plan taramaları kapatıldı", "Animations and background scans disabled"))
	// a projector does not need location: this stops 5 always-on Google location services
	r.d.Sh("settings put secure location_mode 0")
	r.log("  ✔ " + r.t("Konum servisleri kapatıldı", "Location services turned off"))
	// Android 12 "cached apps freezer": on kernels without a working binder freeze it kills background
	// services instead ("Unable to freeze binder interface"), which then restart in a loop and cause stutter.
	if n := strings.TrimSpace(r.d.Sh("logcat -d -b events | grep -c 'Unable to freeze'")); n != "" && n != "0" {
		r.d.Sh("settings put global cached_apps_freezer disabled")
		r.log("  ✔ " + r.t("Bozuk uygulama dondurucu kapatıldı ("+n+" gereksiz yeniden başlatma), yeniden başlatınca geçerli",
			"Broken app freezer disabled ("+n+" needless restarts), effective after reboot"))
	}
	// apps that should only run when opened (e.g. screen-cast receiver)
	for _, c := range r.prof.OnDemand {
		out := r.d.RootSh("pm disable " + c)
		if strings.Contains(out, "disabled") {
			pkg := strings.SplitN(c, "/", 2)[0]
			r.d.Sh("am force-stop " + pkg)
			if !has(r.bk.Components, c) {
				r.bk.Components = append(r.bk.Components, c)
			}
			r.log("  ✔ " + r.t("Sadece açınca çalışır: ", "Runs only when opened: ") + pkg)
		}
	}
	if r.d.Root == "" {
		return nil
	}
	rcName := r.prof.TuneRC
	if rcName == "" {
		rcName = "projection-tune-generic.rc"
	}
	if err := r.ensureSystemWritable(); err != nil {
		// without a writable vendor partition apply the runtime part only (lost on reboot)
		r.d.RootSh("setprop dalvik.vm.dex2oat-threads 2; setprop dalvik.vm.dex2oat-cpu-set 2,3")
		r.log("  ℹ " + r.t("Kalıcı açılış ayarı yazılamadı, sadece bu oturum için uygulandı.", "Boot tuning could not be persisted; applied for this session only."))
		return nil
	}
	data, err := assets.ReadFile("assets/" + rcName)
	if err != nil {
		return err
	}
	tmp := filepath.Join(cacheDir(), "projection-tune.rc")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if out, err := r.d.adb.Run(time.Minute, r.d.adbArgs("push", tmp, "/vendor/etc/init/projection-tune.rc")...); err != nil {
		return fmt.Errorf("push: %s", out)
	}
	r.d.Sh("chmod 644 /vendor/etc/init/projection-tune.rc; restorecon /vendor/etc/init/projection-tune.rc 2>/dev/null; rm -f /vendor/etc/init/projeksiyon-tune.rc")
	r.bk.TuneRC = true
	if r.prof.MouseKeyLayout != "" && fileExists(r.d, r.prof.MouseKeyLayout) {
		// comment out the remote's mouse-mode key (takes effect after reboot)
		r.d.Sh("sed -i 's/^key " + r.prof.MouseScanCode + " .*PROFILE_SWITCH.*/# & (disabled by projection-optimizer)/' " + r.prof.MouseKeyLayout + "; restorecon " + r.prof.MouseKeyLayout + " 2>/dev/null")
		r.log("  ✔ " + r.t("Kumandanın fare modu tuşu kapatıldı (yeniden başlatınca)", "Remote mouse-mode key disabled (after reboot)"))
	}
	if r.prof.TuneScript != "" {
		if sh, err := assets.ReadFile("assets/" + r.prof.TuneScript); err == nil {
			ts := filepath.Join(cacheDir(), "projection-tune.sh")
			if os.WriteFile(ts, sh, 0o755) == nil {
				_, _ = r.d.adb.Run(time.Minute, r.d.adbArgs("push", ts, "/vendor/bin/projection-tune.sh")...)
				r.d.Sh("chmod 755 /vendor/bin/projection-tune.sh; restorecon /vendor/bin/projection-tune.sh 2>/dev/null; sh /vendor/bin/projection-tune.sh")
			}
		}
	}
	// apply now as well
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "write "):
			f := strings.Fields(l)
			if len(f) == 3 {
				r.d.Sh("echo " + f[2] + " > " + f[1] + " 2>/dev/null")
			}
		case strings.HasPrefix(l, "setprop "), strings.HasPrefix(l, "stop "):
			r.d.Sh(l + " 2>/dev/null")
		}
	}
	r.log("  ✔ " + r.t("Açılış ayarları kuruldu (işlemci tepkisi, kurulumlarda arayüz çekirdeği ayrı)", "Boot tuning installed (CPU response, UI cores reserved during installs)"))
	return nil
}

// lockdown closes network ADB (many vendor builds expose root ADB without authorization).
func (r *runner) lockdown() {
	r.log("🔒 " + r.t("Ağ üzerinden hata ayıklama kapatılıyor", "Closing network debugging"))
	r.log("   " + r.t("Tekrar açmak için: Ev ana ekranında bağlantı kutucuğuna uzun basın ya da Geliştirici seçeneklerinden açın.",
		"To turn it back on: long-press the network chip on the Ev home screen, or use Developer options."))
	r.d.RootSh("setprop persist.internet_adb_enable 0; setprop service.adb.tcp.port -1")
	// restarting adbd drops this connection, so do it in the background on the device
	_, _ = r.d.adb.Run(10*time.Second, r.d.adbArgs("shell", "nohup sh -c 'sleep 2; setprop ctl.restart adbd' >/dev/null 2>&1 &")...)
	r.log("  ✔ " + r.t("Kapatıldı (bağlantı birkaç saniye içinde kesilir).", "Closed (this connection drops in a few seconds)."))
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func (r *runner) smarttube() error {
	r.log("▶ " + r.t("SmartTube kuruluyor (reklamsız, hafif YouTube)", "Installing SmartTube (ad-free, light YouTube)"))
	body, err := httpGet("https://api.github.com/repos/yuliskov/SmartTube/releases/latest", time.Minute)
	if err != nil {
		return err
	}
	var rel ghRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return err
	}
	abis := strings.Split(r.d.Prop("ro.product.cpu.abilist"), ",")
	pick := ""
	for _, abi := range append(abis, "universal") {
		for _, a := range rel.Assets {
			if strings.HasSuffix(a.Name, "_"+strings.TrimSpace(abi)+".apk") {
				pick = a.URL
				break
			}
		}
		if pick != "" {
			break
		}
	}
	if pick == "" {
		return errors.New("no SmartTube apk for " + strings.Join(abis, ","))
	}
	r.log("  ⬇ " + rel.TagName + " — " + filepath.Base(pick))
	apk, err := httpGet(pick, 10*time.Minute)
	if err != nil {
		return err
	}
	p := filepath.Join(cacheDir(), "smarttube.apk")
	if err := os.WriteFile(p, apk, 0o644); err != nil {
		return err
	}
	out, _ := r.d.adb.Run(5*time.Minute, r.d.adbArgs("install", "-r", p)...)
	if !strings.Contains(out, "Success") {
		return errors.New(strings.TrimSpace(out))
	}
	r.d.Sh("cmd package compile -m speed-profile -f org.smarttube.stable >/dev/null 2>&1")
	r.log("  ✔ SmartTube " + rel.TagName)
	r.log("  💡 " + r.t("İpucu: SmartTube > Settings > Player > Video presets > \"720p 30fps avc\" seçin (donanım çözücü).",
		"Tip: SmartTube > Settings > Player > Video presets > choose \"720p 30fps avc\" (hardware decoder)."))
	return nil
}

func (r *runner) launcher() error {
	r.log("🏠 " + r.t("Hafif ana ekran (Ev) kuruluyor", "Installing light launcher (Ev)"))
	data, err := assets.ReadFile("assets/Ev.apk")
	if err != nil {
		return err
	}
	p := filepath.Join(cacheDir(), "Ev.apk")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return err
	}
	out, _ := r.d.adb.Run(3*time.Minute, r.d.adbArgs("install", "-r", p)...)
	if !strings.Contains(out, "Success") {
		return errors.New(strings.TrimSpace(out))
	}
	r.d.Sh("cmd package set-home-activity com.nedim.ev/.Home")
	for _, l := range r.prof.StockLaunchers {
		if r.uninstall(l, false) {
			r.log("  ✔ " + r.t("Eski ana ekran kapatıldı: ", "Stock launcher removed: ") + l)
		}
	}
	r.d.Sh("cmd package compile -m speed -f com.nedim.ev >/dev/null 2>&1; input keyevent KEYCODE_HOME")
	r.log("  ✔ " + r.t("Ev varsayılan ana ekran yapıldı", "Ev set as default home"))
	return nil
}

// Undo restores packages, settings and the original launcher from the backup.
func Undo(d *Device, lang string, restoreSystem bool, log func(string)) error {
	r := &runner{d: d, job: Job{Lang: lang}, log: log}
	bk, err := loadBackup(d.Serial)
	if err != nil {
		return errors.New(r.t("Bu cihaz için yedek bulunamadı", "No backup found for this device"))
	}
	r.bk = bk
	log("↩ " + r.t("Geri alınıyor: ", "Restoring: ") + bk.Time)
	all := append([]string{}, bk.Removed...)
	sort.Strings(all)
	for _, p := range all {
		out := d.Sh("cmd package install-existing " + p)
		log("  " + p + ": " + strings.TrimSpace(out))
		time.Sleep(1500 * time.Millisecond)
	}
	for _, p := range bk.Disabled {
		d.Sh("pm enable " + p)
		log("  ✔ enable " + p)
	}
	for _, c := range bk.Components {
		d.RootSh("pm enable " + c)
		log("  ✔ enable " + c)
	}
	for k, v := range bk.Settings {
		if v == "null" || v == "" {
			d.Sh("settings delete " + k)
		} else {
			d.Sh("settings put " + k + " " + v)
		}
	}
	if bk.Home != "" {
		d.Sh("cmd package set-home-activity " + bk.Home)
		log("  ✔ home: " + bk.Home)
	}
	if bk.TuneRC || restoreSystem {
		if d.Root == "" {
			d.EnableRoot(log)
		}
		if d.Root == "adbroot" {
			d.adb.Run(time.Minute, d.adbArgs("remount")...)
			d.Sh("sed -i 's/^# \\(key [0-9]* .*PROFILE_SWITCH\\) (disabled by projection-optimizer)$/\\1/' /vendor/usr/keylayout/*.kl 2>/dev/null")
			d.Sh("rm -f /vendor/etc/init/projection-tune.rc /vendor/etc/init/projeksiyon-tune.rc /vendor/bin/projection-tune.sh")
			if restoreSystem {
				out, _ := d.adb.Run(time.Minute, d.adbArgs("enable-verity")...)
				log("  " + strings.TrimSpace(out))
				log("  ⚠ " + r.t("Sistem dosyaları fabrika haline döner (arka kapı dahil). Cihazı yeniden başlatın.",
					"System files return to factory state (backdoor included). Reboot the device."))
			}
		}
	}
	log("✅ " + r.t("Geri alındı. Cihazı yeniden başlatın.", "Restored. Please reboot the device."))
	_ = os.Rename(backupPath(d.Serial), backupPath(d.Serial)+"."+time.Now().Format("20060102-150405")+".restored")
	return nil
}
