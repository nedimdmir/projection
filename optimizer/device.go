package main

import (
	"sort"
	"strings"
)

// Pkg is a package the optimizer can remove.
type Pkg struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"` // malware | ads | bloat
	Reason string `json:"reason"`
	Off    bool   `json:"off"` // unchecked by default
}

// Profile describes a known firmware family.
type Profile struct {
	ID             string
	Name           string
	Tested         bool
	Markers        []string // any package or file that identifies the firmware
	Packages       []Pkg
	StockLaunchers []string
	SystemFiles    []string // deleted via overlay remount when adb root is available
	InitServices   []string // init services to stop
	OffProps       map[string]string
	TuneRC         string   // asset name of the boot tuning rc
	TuneScript     string   // asset installed to /vendor/bin and run by the rc
	OnDemand       []string // components disabled so their app only runs when opened
	// remote key that toggles Rockchip "KeyMouse" (a step-by-step mouse cursor on the D-pad)
	MouseKeyLayout string
	MouseScanCode  string
}

// Known indicators of compromise found on cheap projector / TV box firmware.
var malwareIOC = []Pkg{
	{"com.rockchip.itvbox", "malware", "Encrypted payload loader (DexClassLoader + Cipher), disguised as com.google.android.RkService", false},
	{"com.shzhtxcz.txbox", "malware", "Silent app installer (dropper) + ad server client (shzhtxcz.com/seo/ad)", false},
	{"com.sszztxr.oott", "malware", "Vendor OTA with silent install permission", false},
	{"com.sszztxr.app", "malware", "Vendor service with silent install permission", false},
	{"com.oranth.accessibility", "malware", "Hidden accessibility service with INSTALL_PACKAGES", false},
	{"com.shzhtxcz.txbox.launcher", "ads", "Stock launcher with embedded ad SDK (com.media.systemadsolution)", false},
	// publicly reported on Allwinner H713 "HY300 Pro+" firmware (SilentSDK / residential proxy)
	{"com.hotack.silentsdk", "malware", "SilentSDK remote-access / residential proxy (reported on HY300 Pro+ H713 firmware)", false},
	{"com.hotack.writesn", "malware", "Companion of SilentSDK (reported on HY300 Pro+ H713 firmware)", false},
}

var malwareFiles = []string{"/system/bin/daemon12138", "/data/adb/prebuilt", "/data/cells"}

var profiles = []Profile{
	{
		ID:      "txcz-rk3326",
		Name:    "Rockchip RK3326 projector (\"HY300\" clone, txcz firmware)",
		Tested:  true,
		Markers: []string{"com.shzhtxcz.txbox", "com.shzhtxcz.txbox.launcher", "com.sszztxr.oott", "/system/bin/daemon12138", "/system/app/TxczSetting"},
		Packages: []Pkg{
			{"com.aispeech.tvui", "bloat", "Chinese voice assistant (auto-installed)", false},
			{"com.android.mgstv", "bloat", "Xuper Chinese streaming app", false},
			{"com.shzhtxcz.txcz.test", "bloat", "Factory test app with install permission", false},
			{"com.rockchip.devicetest", "bloat", "Factory test app", false},
			{"com.google.android.youtube.tv", "bloat", "Stock YouTube (replaced by SmartTube)", true},
			{"com.android.se", "bloat", "Secure Element service (no SIM/NFC on a projector)", false},
			{"com.android.cellbroadcastreceiver", "bloat", "Emergency SMS alerts (no SIM on a projector)", false},
			{"com.android.htmlviewer", "bloat", "HTML viewer", false},
			{"com.android.wallpaperpicker", "bloat", "Wallpaper picker", false},
		},
		StockLaunchers: []string{"com.shzhtxcz.txbox.launcher"},
		SystemFiles: []string{
			"/system/bin/daemon12138", "/system/app/txczbox", "/system/app/txcz_app", "/system/app/txcz_ota",
			"/system/app/txcz_launcher", "/system/app/txcztest", "/system/priv-app/Oranth", "/system/app/RKDeviceTest",
			"/system/usr/exapp/fast_app", "/odm/bundled_uninstall_back-app/Xuper5.1.3",
		},
		InitServices: []string{"daemon12138", "abc", "logcatd"},
		OffProps:     map[string]string{"persist.daemon12138_switch": "0", "persist.abc_switch": "0", "persist.sys.txcz.adopen1": "0"},
		TuneRC:       "projection-tune-rk3326.rc",
		TuneScript:   "projection-tune.sh",
		// QuickShare (AirPlay/DLNA/Miracast receiver) idles at ~100 MB RAM + 18% CPU. Instead of removing it,
		// stop it from auto-starting; the launcher's "Cast" tile starts it when needed.
		OnDemand:       []string{"com.bozee.usbdisplay/.USBDisplayReceiver"},
		MouseKeyLayout: "/vendor/usr/keylayout/ff200010_pwm.kl",
		MouseScanCode:  "388",
	},
	{
		ID:   "generic",
		Name: "Generic Android TV projector / box",
	},
}

// Info is what the UI shows about a device.
type Info struct {
	Serial       string            `json:"serial"`
	Model        string            `json:"model"`
	Brand        string            `json:"brand"`
	Platform     string            `json:"platform"`
	Android      string            `json:"android"`
	BuildType    string            `json:"buildType"`
	ABI          string            `json:"abi"`
	RootPossible bool              `json:"rootPossible"`
	Profile      string            `json:"profile"`
	ProfileName  string            `json:"profileName"`
	Tested       bool              `json:"tested"`
	Findings     []Finding         `json:"findings"`
	Removable    []Pkg             `json:"removable"`
	Suspicious   []Pkg             `json:"suspicious"`
	Storage      string            `json:"storage"`
	RAM          string            `json:"ram"`
	Extra        map[string]string `json:"extra"`
}

// Finding is a security/performance problem detected on the device.
type Finding struct {
	Severity string `json:"severity"` // high | medium | info
	Key      string `json:"key"`
	Detail   string `json:"detail"`
}

func (d *Device) packages() (all map[string]string, disabled map[string]bool, system map[string]bool) {
	all, disabled, system = map[string]string{}, map[string]bool{}, map[string]bool{}
	for _, l := range strings.Split(d.Sh("pm list packages -f"), "\n") {
		l = strings.TrimPrefix(strings.TrimSpace(l), "package:")
		if i := strings.LastIndex(l, "="); i > 0 {
			all[l[i+1:]] = l[:i]
		}
	}
	for _, l := range strings.Split(d.Sh("pm list packages -d"), "\n") {
		disabled[strings.TrimPrefix(strings.TrimSpace(l), "package:")] = true
	}
	for _, l := range strings.Split(d.Sh("pm list packages -s"), "\n") {
		system[strings.TrimPrefix(strings.TrimSpace(l), "package:")] = true
	}
	return
}

func fileExists(d *Device, p string) bool {
	return strings.TrimSpace(d.Sh("[ -e "+p+" ] && echo y")) == "y"
}

// detectProfile picks the first profile whose marker is present.
func detectProfile(d *Device, pk map[string]string) Profile {
	for _, p := range profiles {
		for _, m := range p.Markers {
			if strings.HasPrefix(m, "/") {
				if fileExists(d, m) {
					return p
				}
			} else if _, ok := pk[m]; ok {
				return p
			}
		}
	}
	return profiles[len(profiles)-1]
}

// knownGood are packages never offered for removal in generic mode.
var knownGoodPrefix = []string{
	"android", "com.android.", "com.google.", "org.smarttube", "com.nedim.ev", "com.netflix.",
	"com.amazon.", "com.disney.", "com.spotify.", "com.mxtech.", "org.videolan.",
}

func isKnownGood(p string) bool {
	for _, k := range knownGoodPrefix {
		if p == k || strings.HasPrefix(p, k) {
			return true
		}
	}
	return false
}

// Inspect gathers device info, detects the profile and scans for problems.
func Inspect(d *Device) Info {
	in := Info{Serial: d.Serial, Extra: map[string]string{}}
	props := d.Sh("for p in ro.product.model ro.product.brand ro.board.platform ro.build.version.release ro.build.type ro.product.cpu.abilist ro.debuggable; do echo \"$p=$(getprop $p)\"; done")
	pv := map[string]string{}
	for _, l := range strings.Split(props, "\n") {
		if i := strings.Index(l, "="); i > 0 {
			pv[l[:i]] = strings.TrimSpace(l[i+1:])
		}
	}
	in.Model, in.Brand, in.Platform = pv["ro.product.model"], pv["ro.product.brand"], pv["ro.board.platform"]
	in.Android, in.BuildType, in.ABI = pv["ro.build.version.release"], pv["ro.build.type"], pv["ro.product.cpu.abilist"]
	in.RootPossible = pv["ro.debuggable"] == "1" || d.Root != ""
	in.Storage = strings.TrimSpace(d.Sh("df -h /data | tail -1 | awk '{print $4\" free / \"$2}'"))
	in.RAM = strings.TrimSpace(d.Sh("awk '/MemTotal/{t=$2}/MemAvailable/{a=$2}END{printf \"%d MB free / %d MB\", a/1024, t/1024}' /proc/meminfo"))

	pk, disabled, system := d.packages()
	prof := detectProfile(d, pk)
	in.Profile, in.ProfileName, in.Tested = prof.ID, prof.Name, prof.Tested

	// --- security findings ---
	for _, m := range malwareIOC {
		if _, ok := pk[m.Name]; ok && !disabled[m.Name] {
			in.Findings = append(in.Findings, Finding{"high", "pkg", m.Name + " — " + m.Reason})
		}
	}
	for _, f := range malwareFiles {
		if fileExists(d, f) {
			in.Findings = append(in.Findings, Finding{"high", "file", f})
		}
	}
	if strings.TrimSpace(d.Sh("pidof daemon12138")) != "" {
		in.Findings = append(in.Findings, Finding{"high", "proc", "daemon12138 (root backdoor process) is running"})
	}
	// root processes talking to the internet (best effort, needs root to see owners)
	if net := d.RootSh("netstat -tnp 2>/dev/null | grep -E 'ESTABLISHED|SYN_SENT' | grep -vE '127.0.0.1|::1'"); net != "" {
		for _, l := range strings.Split(net, "\n") {
			if strings.Contains(l, "daemon") || strings.Contains(l, "/system/bin") {
				in.Findings = append(in.Findings, Finding{"high", "net", strings.Join(strings.Fields(l), " ")})
			}
		}
	}
	// --- performance findings ---
	if s := strings.TrimSpace(d.RootSh("du -sm /data/vendor/logs 2>/dev/null | cut -f1")); s != "" && s != "0" && s != "1" {
		in.Findings = append(in.Findings, Finding{"medium", "logs", "/data/vendor/logs = " + s + " MB"})
	}
	if strings.TrimSpace(d.Sh("pidof abc")) != "" {
		in.Findings = append(in.Findings, Finding{"medium", "abc", "abc log collector is writing to eMMC"})
	}
	if a := strings.TrimSpace(d.Sh("settings get global window_animation_scale")); a != "0" && a != "0.0" {
		in.Findings = append(in.Findings, Finding{"info", "anim", "window_animation_scale = " + a})
	}
	// vendor firmware often leaves root ADB open on the network without any authorization
	if port := strings.TrimSpace(d.Sh("getprop service.adb.tcp.port")); port != "" && !strings.HasPrefix(port, "-") && port != "0" {
		if strings.TrimSpace(d.Sh("getprop ro.adb.secure")) != "1" {
			in.Findings = append(in.Findings, Finding{"high", "adb", "Network ADB on port " + port + " without authorization: anyone on the network can control the device"})
		}
	}
	if _, ok := pk["com.netflix.mediaclient"]; ok {
		if _, tv := pk["com.netflix.ninja"]; !tv {
			in.Findings = append(in.Findings, Finding{"info", "netflix", "Netflix is the phone build (com.netflix.mediaclient), not the TV build; quality is limited by Widevine level"})
		}
	}
	if tz := strings.TrimSpace(d.Sh("getprop persist.sys.timezone")); tz == "" || tz == "GMT" || tz == "UTC" {
		in.Findings = append(in.Findings, Finding{"info", "tz", "Time zone is " + tz + " (clock may be wrong)"})
	}
	if _, ok := pk["org.smarttube.stable"]; !ok {
		in.Findings = append(in.Findings, Finding{"info", "yt", "SmartTube not installed"})
	}

	// --- removable packages: IOC + profile list, only those present ---
	seen := map[string]bool{}
	for _, list := range [][]Pkg{malwareIOC, prof.Packages} {
		for _, p := range list {
			if _, ok := pk[p.Name]; ok && !seen[p.Name] {
				seen[p.Name] = true
				in.Removable = append(in.Removable, p)
			}
		}
	}
	if _, tv := pk["com.netflix.ninja"]; tv {
		if _, ph := pk["com.netflix.mediaclient"]; ph && !seen["com.netflix.mediaclient"] {
			seen["com.netflix.mediaclient"] = true
			in.Removable = append(in.Removable, Pkg{"com.netflix.mediaclient", "bloat", "Phone build of Netflix (the TV build is installed)", false})
		}
	}
	// --- suspicious (generic): non-standard apps holding silent-install rights ---
	if out := d.Sh("dumpsys package packages | grep -E '^  Package \\[|android.permission.INSTALL_PACKAGES: granted=true'"); out != "" {
		cur := ""
		for _, l := range strings.Split(out, "\n") {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "Package [") {
				cur = strings.TrimSuffix(strings.SplitN(strings.TrimPrefix(l, "Package ["), "]", 2)[0], "]")
			} else if cur != "" && !seen[cur] && !isKnownGood(cur) {
				seen[cur] = true
				in.Suspicious = append(in.Suspicious, Pkg{cur, "suspicious", "Non-standard app with silent install permission", true})
			}
		}
	}
	sort.Slice(in.Suspicious, func(i, j int) bool { return in.Suspicious[i].Name < in.Suspicious[j].Name })
	_ = system
	return in
}

func profileByID(id string) Profile {
	for _, p := range profiles {
		if p.ID == id {
			return p
		}
	}
	return profiles[len(profiles)-1]
}
