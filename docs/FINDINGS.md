# Security findings: RK3326 "HY300" clone projector (txcz firmware)

Device: projector sold as **Leerfei HY300**. Under the hood it is **not** an Allwinner H713 like the original HY300, but a **Rockchip RK3326** (4× Cortex‑A35, 2 GB RAM, 720p panel) running Android 12 `userdebug`.

```
ro.build.fingerprint = Google/rk3326_sgo/rk3326_sgo:12/SQ3A.220705.003.A1/txcz01071738:userdebug/release-keys
ro.txcz.model        = rk3326-V12_PaoTong-daemon12138
ro.build.user/host   = txcz / txczhost2
```

The firmware variant name itself contains the backdoor's name.

## 1. Root backdoor: `daemon12138`

| | |
|---|---|
| Binary | `/system/bin/daemon12138` (10.7 MB, Go, statically linked) |
| SHA‑256 | `af1ecf8fc1bf25ad10763c866233e539f907ad3d7218caeddf52a7a340d896fc` |
| Started by | `/system/etc/init/vendor.daemon12138.rc`, `on property:sys.boot_completed=1`, runs as `root`, SELinux `u:r:su:s0` |
| Kill switch | `persist.daemon12138_switch` (only stops it, boot trigger restarts it) |
| Network | outbound TLS to `64.62.203.100:443` right after boot |

Strings show the capabilities:

* `https://cp.ketts.online/cloudPhone/pub/...` ("cloud phone" control panel)
* bundled **chromedp** (remote control of a headless Chrome: `Input.synthesizeScrollGesture`, `Emulation.setUserAgentOverride`, `--remote-debugging-port`) → typical **ad‑fraud / click‑bot** tooling
* silent install paths `/data/local/tmp/app.apk`, `runsh.apk`, `/data/adb/prebuilt/*`, `/data/adb/init.sh`, `umount.sh`, `hide/`
* DNS logging `/data/adb/prebuilt/dns.log`, cell storage `/data/cells/`

No public report about `daemon12138` was found (Nov 2026). It matches the pattern of BadBox 2.0 style firmware backdoors.

## 2. Payload loader: `com.rockchip.itvbox`

* 97 KB APK, `DexClassLoader` + `CipherInputStream`, `LOADER_VERSION_KEY` → decrypts and runs a hidden payload.
* Components disguised as Google: `com.google.android.RkService`, `com.google.android.RkReceiver`.
* Installed **silently on every boot** by `com.shzhtxcz.txbox` (installer = `com.shzhtxcz.txbox`), even after being uninstalled.
* SHA‑256: `688034fa461812507f9986ac2bbdf322bcdf4b16d17f053f0ef9adf3b010ff1a`

## 3. Dropper / ad client: `com.shzhtxcz.txbox` (`/system/app/txczbox`)

* Holds `INSTALL_PACKAGES`; installs `com.rockchip.itvbox` and `com.aispeech.tvui` in the background.
* Talks to `http://oldapi.shzhtxcz.com/seo/ad/serialIsCheck`, `http://shzhtxcz.com/videoadmin`.
* SHA‑256: `e1224e200c094e41139f929b57e06b335560cd850299dbccfad18ed30b6e7b38`

## 4. Other vendor apps with silent‑install rights

| Package | Path | Note |
|---|---|---|
| `com.sszztxr.oott` | `/system/app/txcz_ota` | vendor OTA, `INSTALL_PACKAGES` |
| `com.sszztxr.app` | `/system/app/txcz_app` | vendor service, `INSTALL_PACKAGES` |
| `com.oranth.accessibility` | `/system/priv-app/Oranth` | hidden accessibility service + `INSTALL_PACKAGES` |
| `com.shzhtxcz.txbox.launcher` | `/system/app/txcz_launcher` | stock launcher with ad SDK `com.media.systemadsolution` (`AVOD010AdPlayerActivity`, `com.speed.adv.AdService`) |
| `com.shzhtxcz.txcz.test` | `/system/app/txcztest` | factory test, `INSTALL_PACKAGES` |

Vendor ad flag: `persist.sys.txcz.adopen1=1`.

## 4b. Unauthenticated root ADB on the network

```
persist.internet_adb_enable = 1
service.adb.tcp.port        = 3268      (announced via mDNS _adb._tcp)
ro.adb.secure               = (unset)   -> no RSA authorization prompt
ro.debuggable               = 1         -> `adb root` works
```

Once developer options are on, **anyone on the same network gets a root shell without any confirmation**. Projection Optimizer reports this as a high-severity finding and its last step closes the port (`persist.internet_adb_enable=0`, `service.adb.tcp.port=-1`). The Ev launcher shows a warning while it is open and toggles it with a long-press on the network chip.

## 5. Performance problems in the firmware

* `/vendor/bin/abc` (Rockchip log collector) runs `logcat -b all -f /data/vendor/logs/...` forever: **2.0 GB** of a 3.7 GB `/data` partition was log files. This is why Play Store installs stalled.
* `logpersistd` enabled (userdebug default).
* CPU governor `interactive` with `go_hispeed_load=99` → slow reaction to remote input.
* `motor_run` kernel thread (focus motor) busy‑polls at ~12 % of one core.
* `com.bozee.usbdisplay` (screen‑cast receiver) idles at ~100 MB RAM and 18 % CPU.
* Time zone `GMT` by default → wrong clock.
* GPU governor `simple_ondemand` and a CPU floor of 408 MHz (the power HAL resets `scaling_min_freq` after every hint). Measured while scrolling the Play Store with the remote: 99th‑percentile frame time **200 ms → 65 ms** with the GPU fixed at 400 MHz and an `interactive/boost` floor of 1008 MHz; idle temperature unchanged (~63 °C, throttling starts at 70 °C). Raising the DDR floor gave no measurable gain.
* Remote key scancode 388 (`PROFILE_SWITCH`) toggles Rockchip's `KeyMouse` mode: a mouse cursor that moves 5 px per D‑pad press. Easy to hit by accident.
* Auto keystone ("wall detection") never runs: the tilt service only corrects relative to a calibration angle (`persist.txcz.tt.angle`, `persist.txcz.tt.bdstate`), and it only self‑calibrates when the sensor reads within ±5° of level. With the swivel head tilted, it stays "未标定" (not calibrated) forever. The Ev **Projection** page adds *Calibrate* / *Fix now* / *Auto on‑off*.
* `ro.config.low_ram=true` kills the last background app immediately (`am_kill … cached #1`), so returning to an app reloads it. `max_cached_processes` is raised to 12.
* Android 12 cached‑apps freezer cannot freeze binder on this kernel, so it **kills** Google services, media and storage providers instead (`Unable to freeze binder interface`); they restart in a loop and cause random stutter. Disabled with `cached_apps_freezer=disabled` (0 such kills after reboot). Launcher focus effect without elevation shadows: home‑screen 99th‑percentile frame 40 ms → 20 ms.
* Sustained playback (YouTube 720p, 2 × 3 min): 72–75 °C, no cooling device engaged, no dropped frames.

## 6. What Projection Optimizer does about it

| Problem | Fix | Reversible |
|---|---|---|
| `daemon12138` | stop, delete binary + rc from `/system` (overlayfs), remove `/data/adb/prebuilt`, `/data/cells` | `adb enable-verity` |
| loader / dropper / ad apps | uninstall (`pm uninstall`) and delete from `/system` | yes (except the data‑app loader, deleted for good) |
| log spam | `persist.abc_switch=0`, logpersist off, logs deleted | yes |
| input lag | CPU governor tuning, animations off | yes |
| freezes during installs | dex2oat limited to 2 threads on cores 2‑3 | yes |
| screen cast idle load | receiver only starts when the **Cast** tile is opened | yes |

## 7. Hardware limits (cannot be fixed in software)

* Widevine **L3**, HDCP unprotected → Netflix / Prime Video stream at most **SD (~480p)**. The Prime Video TV app requests 1080p (the decoder can do it) and then refuses titles that require HDCP: `HdcpInsufficient: HDCP 0.0 is not sufficient for 1920x1080 content`. This is the service's copy‑protection policy; the tool does not spoof HDCP.
* Hardware video decoders: H.264 + HEVC, max **1920×1088**; no VP9 / AV1 / 4K. YouTube must be forced to H.264 (SmartTube preset `720p 30fps avc`).
* Panel is 1280×720.
* No ToF distance sensor and no camera: "wall/obstacle detection" menu entries belong to other models. Auto keystone uses only the accelerometer (vertical tilt).
* No motion‑interpolation (MEMC) hardware; software frame interpolation would add latency on this CPU.

## References

* FBI PSA on BadBox 2.0 (off‑brand Android TV boxes and projectors): https://therecord.media/iot-devices-vulnerable-to-badbox-botnet-fbi
* SilentSDK found on HY300 Pro+ (Allwinner H713) projectors: https://dev.to/kserude/silentsdk-rat-malware-found-in-cheap-android-projectors-security-risks-and-solutions-explored-2gbh
* CERT.AZ note on the $35 projector: https://www.cert.gov.az/en/news/a-35-projector-has-turned-into-a-source-of-hidden-cyberthreats
