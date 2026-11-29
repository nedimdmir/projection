package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ADB wraps the platform-tools adb binary.
type ADB struct {
	Path string
}

func exeName(n string) string {
	if runtime.GOOS == "windows" {
		return n + ".exe"
	}
	return n
}

func cacheDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	d = filepath.Join(d, "projection-optimizer")
	_ = os.MkdirAll(d, 0o755)
	return d
}

// findADB looks next to the executable, in PATH, then in the cache dir.
func findADB() string {
	cands := []string{}
	if exe, err := os.Executable(); err == nil {
		cands = append(cands, filepath.Join(filepath.Dir(exe), "platform-tools", exeName("adb")))
	}
	if p, err := exec.LookPath(exeName("adb")); err == nil {
		cands = append(cands, p)
	}
	cands = append(cands, filepath.Join(cacheDir(), "platform-tools", exeName("adb")))
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	return ""
}

// downloadADB fetches the official platform-tools from Google.
func downloadADB(log func(string)) (string, error) {
	osName := map[string]string{"windows": "windows", "darwin": "darwin", "linux": "linux"}[runtime.GOOS]
	if osName == "" {
		return "", fmt.Errorf("unsupported OS %s", runtime.GOOS)
	}
	url := "https://dl.google.com/android/repository/platform-tools-latest-" + osName + ".zip"
	log("⬇ " + url)
	data, err := httpGet(url, 5*time.Minute)
	if err != nil {
		return "", err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	dest := cacheDir()
	for _, f := range zr.File {
		name := filepath.Clean(f.Name)
		if strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			continue
		}
		p := filepath.Join(dest, name)
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(p, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, f.Mode()|0o600)
		if err != nil {
			rc.Close()
			return "", err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return "", err
		}
	}
	p := filepath.Join(dest, "platform-tools", exeName("adb"))
	if _, err := os.Stat(p); err != nil {
		return "", errors.New("adb not found in downloaded archive")
	}
	return p, nil
}

func httpGet(url string, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "projection-optimizer")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d for %s", resp.StatusCode, url)
	}
	return io.ReadAll(resp.Body)
}

// Run executes adb with a timeout and returns combined output.
func (a *ADB) Run(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, a.Path, args...)
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	s := strings.ReplaceAll(string(out), "\r", "")
	if ctx.Err() == context.DeadlineExceeded {
		return s, fmt.Errorf("timeout: adb %s", strings.Join(args, " "))
	}
	return s, err
}

// Device is a single target device.
type Device struct {
	adb    *ADB
	Serial string
	Root   string // "", "adbroot", "su"
}

func (d *Device) adbArgs(args ...string) []string {
	return append([]string{"-s", d.Serial}, args...)
}

// Sh runs a shell command as the adb shell user (or root if adb is root).
func (d *Device) Sh(cmd string) string {
	out, _ := d.adb.Run(90*time.Second, d.adbArgs("shell", cmd)...)
	return strings.TrimRight(out, "\n")
}

// RootSh runs a command with root privileges, if available.
func (d *Device) RootSh(cmd string) string {
	if d.Root == "su" {
		return d.Sh("su -c " + shQuote(cmd))
	}
	return d.Sh(cmd)
}

func (d *Device) Prop(name string) string { return strings.TrimSpace(d.Sh("getprop " + name)) }

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// IsWireless reports whether the serial is an ip:port.
func (d *Device) IsWireless() bool { return strings.Contains(d.Serial, ":") }

// WaitBoot waits until the device is online and boot completed.
func (d *Device) WaitBoot(max time.Duration, log func(string)) bool {
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		if d.IsWireless() {
			_, _ = d.adb.Run(8*time.Second, "connect", d.Serial)
		}
		out, _ := d.adb.Run(8*time.Second, d.adbArgs("shell", "getprop sys.boot_completed")...)
		if strings.TrimSpace(out) == "1" {
			time.Sleep(8 * time.Second) // let services settle
			return true
		}
		time.Sleep(4 * time.Second)
	}
	return false
}

// EnableRoot tries `adb root` (userdebug/eng builds) then `su`.
func (d *Device) EnableRoot(log func(string)) string {
	if strings.TrimSpace(d.Sh("id -u")) == "0" {
		d.Root = "adbroot"
		return d.Root
	}
	if d.Prop("ro.debuggable") == "1" {
		out, _ := d.adb.Run(20*time.Second, d.adbArgs("root")...)
		if !strings.Contains(out, "cannot") {
			time.Sleep(4 * time.Second)
			d.WaitBoot(60*time.Second, log)
			if strings.TrimSpace(d.Sh("id -u")) == "0" {
				d.Root = "adbroot"
				return d.Root
			}
		}
	}
	if strings.Contains(d.Sh("command -v su >/dev/null && su -c id 2>/dev/null"), "uid=0") {
		d.Root = "su"
		return d.Root
	}
	d.Root = ""
	return ""
}
