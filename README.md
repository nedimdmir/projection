# Projection Optimizer

**Ucuz Android projeksiyonları tek tıkla temizleyen, hızlandıran ve reklamsız bir ana ekranla gelen araç.**
**One-click cleanup, speed-up and an ad-free home screen for cheap Android projectors.**

[Türkçe](#türkçe) · [English](#english) · [Güvenlik bulguları / Security findings](docs/FINDINGS.md)

![platform](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-blue) ![android](https://img.shields.io/badge/Android%20TV-9%E2%80%9314-green) ![license](https://img.shields.io/badge/license-MIT-lightgrey)

---

## Türkçe

### Ne yapar?

Ucuz "HY300" tipi projeksiyonlar fabrikadan **arka kapı, gizli uygulama yükleyici ve reklam yazılımıyla** gelebiliyor. Arayüz kasıyor, YouTube takılıyor, Play Store kurulumları donuyor. Bu araç bilgisayarınızdan (USB veya Wi‑Fi üzerinden ADB ile) cihaza bağlanır ve şunları yapar:

| | İşlem | Açıklama |
|---|---|---|
| 🛡 | **Zararlı yazılım temizliği** | Bilinen arka kapı servislerini durdurur; gizli yükleyici ve reklam uygulamalarını kaldırır. |
| 🧹 | **Sistem dosyalarından silme** *(root)* | Arka kapı dosyalarını sistem bölümünden siler, bir daha geri gelmezler. Geri alınabilir. |
| 📦 | **Gereksiz uygulamalar** | Seçtiğiniz gereksiz uygulamaları kaldırır (geri yüklenebilir). |
| 🗑 | **Kayıt çöpü** | Durmadan belleğe yazan kayıt servislerini kapatır (test cihazında **2 GB** çöp vardı). |
| ⚡ | **Hız ve gecikme** | Animasyonları, arka plan taramalarını ve konumu kapatır. Root varsa: GPU sabit en yüksek hızda, işlemci tabanı 1008 MHz (Play Store kaydırmada en kötü takılma 200 ms → 65 ms), kurulum/güncelleme sırasında arayüz donmaz, kumandanın yanlışlıkla fare moduna geçiren tuşu kapanır, son kullanılan uygulamalar arka planda tutulur. |
| ▶ | **SmartTube** | Reklamsız, hafif YouTube (son sürüm GitHub'dan). |
| 🏠 | **Ev ana ekranı** | ~30 KB, reklamsız, kumandaya uygun ana ekran. **Yansıtma** sayfası: otomatik duvar düzeltme (kalibre et / şimdi düzelt / aç-kapa), 4 köşe manuel düzeltme, odak, montaj modu, Video/DRM bilgisi. **Yansıt** kartı (AirPlay/DLNA alıcısı sadece açınca çalışır, ana ekrana dönünce kapanır). |
| 🔒 | **Güvenlik** | Üreticinin parolasız açık bıraktığı **ağ üzerinden root ADB** erişimini işlem sonunda kapatır. Ev ana ekranında bağlantı kutucuğuna uzun basarak tekrar açılır. |
| 🕒 | **Saat** | Saat dilimini bilgisayarınızdan alıp düzeltir. |
| ↩ | **Geri al** | Her işlemden önce yedek alınır; tek tıkla geri dönülür. |

Test cihazında sonuç: boştaki RAM **690 MB → 1.05 GB**, boş depolama **1.1 GB → 3.2 GB**, sistem yükü **8.6 → ~1.5**, cihaz yalnızca Google sunucularıyla konuşuyor.

### Kullanım

1. [Releases](https://github.com/nedimdmir/projection/releases/latest) sayfasından işletim sisteminize uygun dosyayı indirin ve çalıştırın. Tarayıcıda arayüz açılır.
2. Projeksiyonda **geliştirici seçeneklerini** açın: *Ayarlar → Sistem/Cihaz Tercihleri → Hakkında → "Derleme"ye 7 kez basın.* Menüde yoksa Play Store'dan bir "Developer Options" kısayol uygulaması kullanın.
3. **USB hata ayıklama**yı açın. Wi‑Fi için cihazın IP adresini girin; bağlantı noktası farklıysa **Yenile** ağdaki cihazı bulur. Android 11+ "Kablosuz hata ayıklama" için **Eşleştir** bölümünü kullanın.
4. Cihazı seçin → tarama sonucunu inceleyin → **Tek tıkla optimize et**.
5. İsterseniz SmartTube'da *Settings → Player → Video presets → "720p 30fps avc"* seçin (donanım çözücü).

ADB bilgisayarda yoksa araç Google'ın resmi `platform-tools` paketini indirir.

### Desteklenen cihazlar

| Cihaz | Durum |
|---|---|
| **"HY300" klonu, Rockchip RK3326, Android 12, txcz yazılımı** (`rk3326_sgo`, ör. *Leerfei HY300 00060110*) | ✅ **Test edildi**, tüm özellikler (root dahil) |
| Allwinner H713 HY300 / HY300 Pro / HY320 / HY350 ve benzerleri | 🟡 Genel mod: tarama, bilinen zararlılar (ör. `com.hotack.silentsdk`), SmartTube, ana ekran, hız ayarları. **Test edilmedi.** |
| Diğer Android TV 9–14 projeksiyon / TV kutuları (ADB açılabilen) | 🟡 Genel mod, test edilmedi |

Root özellikleri yalnızca `userdebug` yazılımlarda (`adb root`) veya `su` olan cihazlarda çalışır. Cihazınızda denediyseniz lütfen bir *issue* açın, listeye ekleyelim.

### Diller

* Masaüstü aracı: **Türkçe**, **English** (sistem diline göre, sağ üstten değiştirilebilir)
* Ev ana ekranı ve Yansıtma sayfası: **Türkçe**, **English** (cihaz diline göre)

### Bilinmesi gerekenler (donanım sınırları)

* Netflix / Prime Video bu tür cihazlarda **Widevine L3** nedeniyle en fazla **SD (~480p)** gönderir. Prime Video TV uygulaması HDCP isteyen içerikleri ("HDMI bağlantısı" hatası) oynatmaz; bu bir kopya koruma politikasıdır ve araç bunu aşmaz.
* RK3326 donanımı **4K, VP9, AV1 çözemez**; panel 720p'dir.
* Bu cihazda mesafe sensörü ve kamera yoktur: otomatik düzeltme eğim sensörüyle (dikey) yapılır. Üretici kalibrasyonu yapılmadığı için hiç çalışmıyordu; Ev → **Yansıtma → Kalibre et** ile bir kez kalibre edin.
* TV'lerdeki ara kare üretme (MEMC) için özel donanım gerekir; bu cihazlarda yoktur.

### Güvenlik ve gizlilik

* Araç yalnızca `127.0.0.1` üzerinde çalışır; istekler rastgele bir oturum anahtarıyla korunur.
* Hiçbir veri dışarı gönderilmez. İnternete yalnızca Google (ADB), GitHub (SmartTube) için çıkılır.
* Kaldırılan sistem uygulamaları **Geri al** ile geri yüklenir. Sistem dosyaları **Sistem dosyalarını da geri al** ile fabrika haline döner (arka kapı dahil!).
* Bulguların ayrıntısı: [docs/FINDINGS.md](docs/FINDINGS.md)

---

## English

### What it does

Cheap "HY300"-style projectors can ship with a **root backdoor, hidden app installers and adware**. The UI lags, YouTube stutters, Play Store installs freeze. This tool connects from your computer over ADB (USB or Wi‑Fi) and:

| | Action | Details |
|---|---|---|
| 🛡 | **Malware cleanup** | Stops known backdoor services; removes hidden loaders and ad apps. |
| 🧹 | **Delete from system files** *(root)* | Removes backdoor files from the system partition so they never come back. Reversible. |
| 📦 | **Bloatware** | Removes the apps you tick (restorable). |
| 🗑 | **Log spam** | Stops log services that constantly write to eMMC (the test unit had **2 GB** of logs). |
| ⚡ | **Speed & latency** | Disables animations, background scans and location. With root: GPU fixed at top clock, CPU floor 1008 MHz (Play Store scrolling worst frame 200 ms → 65 ms), installs/updates no longer freeze the UI, the remote key that accidentally enables mouse mode is disabled, recent apps stay warm in the background. |
| ▶ | **SmartTube** | Ad-free, light YouTube client (latest from GitHub). |
| 🏠 | **Ev launcher** | ~30 KB ad-free remote-friendly home screen. **Projection** page: auto wall keystone (calibrate / fix now / on-off), manual 4-corner keystone, focus, mounting mode, video/DRM info. **Cast** tile (AirPlay/DLNA receiver runs only while used and stops when you return home). |
| 🔒 | **Security** | Closes the **password-less root ADB over the network** that vendor firmware leaves open. Long-press the network chip on the Ev home screen to reopen. |
| 🕒 | **Clock** | Sets the time zone from your computer. |
| ↩ | **Undo** | A backup is taken before every run; one click to restore. |

Result on the test unit: free RAM **690 MB → 1.05 GB**, free storage **1.1 GB → 3.2 GB**, load **8.6 → ~1.5**, the device only talks to Google.

### Usage

1. Download the file for your OS from [Releases](https://github.com/nedimdmir/projection/releases/latest) and run it; the UI opens in your browser.
2. On the projector enable **developer options**: *Settings → System/Device Preferences → About → press "Build" 7 times* (or use a "Developer Options" shortcut app from the Play Store).
3. Turn on **USB debugging**. For Wi‑Fi enter the device IP; if the port is not 5555, **Refresh** finds it on the network. For Android 11+ "Wireless debugging" use **Pair**.
4. Select the device → review the scan → **One-click optimize**.
5. Optionally in SmartTube choose *Settings → Player → Video presets → "720p 30fps avc"* (hardware decoder).

If ADB is missing, the tool downloads Google's official `platform-tools`.

### Supported devices

| Device | Status |
|---|---|
| **"HY300" clone, Rockchip RK3326, Android 12, txcz firmware** (`rk3326_sgo`, e.g. *Leerfei HY300 00060110*) | ✅ **Tested**, all features incl. root |
| Allwinner H713 HY300 / HY300 Pro / HY320 / HY350 and similar | 🟡 Generic mode: scan, known malware (e.g. `com.hotack.silentsdk`), SmartTube, launcher, speed tweaks. **Untested.** |
| Other Android TV 9–14 projectors / boxes with ADB | 🟡 Generic mode, untested |

Root features need `userdebug` firmware (`adb root`) or `su`. Tried it on your device? Please open an issue so it can be added.

### Languages

* Desktop tool: **Türkçe**, **English** (auto, switch top-right)
* Ev launcher and Projection page: **Türkçe**, **English** (follows device language)

### Hardware limits

* Netflix / Prime Video stream at most **SD (~480p)** on **Widevine L3** devices. The Prime Video TV app refuses titles that require HDCP ("HDMI connection" error); that is a copy-protection policy and this tool does not bypass it.
* RK3326 cannot decode **4K, VP9 or AV1**; the panel is 720p.
* No distance sensor or camera on this unit: auto keystone is tilt-based (vertical). It never ran because the factory calibration was missing; calibrate once via Ev → **Projection → Calibrate**.
* TV-style motion interpolation (MEMC) needs dedicated hardware these devices do not have.

### Security & privacy

* Runs on `127.0.0.1` only; API calls require a random per-session token.
* Nothing is uploaded. Network access is limited to Google (ADB download) and GitHub (SmartTube).
* Removed system apps come back with **Undo**; **Also restore system files** returns the system partition to factory state (backdoor included!).
* Details: [docs/FINDINGS.md](docs/FINDINGS.md)

---

## Build

```bash
# launcher (needs Android SDK build-tools + platform, JDK 17)
cd launcher && JAVA_HOME=/path/to/jdk17 ./build.sh
# desktop tool (Go 1.22+), embeds launcher/Ev.apk
cd optimizer && ./build.sh v1.0.0
```

## Project layout

```
optimizer/   Go desktop tool (local web UI, ADB, profiles, undo)
launcher/    "Ev" launcher + Projection page (plain Java, no Gradle)
device/      boot tuning files installed to /vendor (root)
docs/        security findings
```

## Disclaimer

Use at your own risk. Modifying system partitions can void warranty. Always keep the backup the tool creates.

## License

MIT
