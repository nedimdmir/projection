// Projection Optimizer: one-click cleanup and tuning for Android projectors over USB or Wi-Fi ADB.
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed web/index.html
var webFS embed.FS

//go:embed assets/*
var assets embed.FS

var version = "dev"

type server struct {
	adb   *ADB
	token string
	mu    sync.Mutex // one job at a time
	root  map[string]string
}

func main() {
	port := flag.Int("port", 0, "local port (0 = random)")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser")
	flag.Parse()

	b := make([]byte, 16)
	_, _ = rand.Read(b)
	s := &server{adb: &ADB{Path: findADB()}, token: hex.EncodeToString(b), root: map[string]string{}}

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.index)
	mux.HandleFunc("/api/status", s.auth(s.status))
	mux.HandleFunc("/api/setup-adb", s.auth(s.setupADB))
	mux.HandleFunc("/api/devices", s.auth(s.devices))
	mux.HandleFunc("/api/connect", s.auth(s.connect))
	mux.HandleFunc("/api/pair", s.auth(s.pair))
	mux.HandleFunc("/api/inspect", s.auth(s.inspect))
	mux.HandleFunc("/api/run", s.auth(s.run))
	mux.HandleFunc("/api/undo", s.auth(s.undo))

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	url := fmt.Sprintf("http://%s/?t=%s", ln.Addr().String(), s.token)
	fmt.Println("Projection Optimizer " + version)
	fmt.Println("Open / Açın: " + url)
	fmt.Println("Close this window to quit. / Çıkmak için bu pencereyi kapatın.")
	if !*noBrowser {
		go openBrowser(url)
	}
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.Serve(ln); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

func openBrowser(url string) {
	time.Sleep(300 * time.Millisecond)
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		c = exec.Command("open", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	_ = c.Start()
}

// auth protects the API from other web pages: token header + JSON only.
func (s *server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Token") != s.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, _ := fs.ReadFile(webFS, "web/index.html")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'")
	w.Header().Set("X-Frame-Options", "DENY")
	_, _ = w.Write([]byte(strings.Replace(string(data), "{{VERSION}}", version, 1)))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func (s *server) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"adb": s.adb.Path != "", "adbPath": s.adb.Path, "version": version, "os": runtime.GOOS})
}

func (s *server) setupADB(w http.ResponseWriter, r *http.Request) {
	if s.adb.Path != "" {
		writeJSON(w, map[string]any{"ok": true, "path": s.adb.Path})
		return
	}
	p, err := downloadADB(func(string) {})
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	s.adb.Path = p
	_, _ = s.adb.Run(20*time.Second, "start-server")
	writeJSON(w, map[string]any{"ok": true, "path": p})
}

type devEntry struct {
	Serial string `json:"serial"`
	State  string `json:"state"`
	Model  string `json:"model"`
	Kind   string `json:"kind"` // usb | wifi | mdns
}

func (s *server) devices(w http.ResponseWriter, r *http.Request) {
	if s.adb.Path == "" {
		writeJSON(w, []devEntry{})
		return
	}
	out, _ := s.adb.Run(15*time.Second, "devices", "-l")
	list := []devEntry{}
	seen := map[string]bool{}
	for _, l := range strings.Split(out, "\n")[1:] {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		e := devEntry{Serial: f[0], State: f[1], Kind: "usb"}
		if strings.Contains(f[0], ":") {
			e.Kind = "wifi"
		}
		for _, x := range f[2:] {
			if strings.HasPrefix(x, "model:") {
				e.Model = strings.TrimPrefix(x, "model:")
			}
		}
		seen[e.Serial] = true
		list = append(list, e)
	}
	// devices announcing ADB on the network (Android 11+ wireless debugging or vendor adbd)
	md, _ := s.adb.Run(10*time.Second, "mdns", "services")
	for _, l := range strings.Split(md, "\n") {
		f := strings.Fields(l)
		if len(f) >= 3 && strings.Contains(f[1], "_adb") && !strings.Contains(f[1], "pairing") && !seen[f[2]] {
			seen[f[2]] = true
			list = append(list, devEntry{Serial: f[2], State: "available", Model: f[0], Kind: "mdns"})
		}
	}
	writeJSON(w, list)
}

var addrOK = func(a string) bool {
	for _, c := range a {
		if !(c == '.' || c == ':' || c == '[' || c == ']' || c == '-' || c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return a != ""
}

func (s *server) connect(w http.ResponseWriter, r *http.Request) {
	var req struct{ Addr string }
	if readJSON(r, &req) != nil || !addrOK(req.Addr) {
		http.Error(w, "bad address", 400)
		return
	}
	addr := req.Addr
	if !strings.Contains(addr, ":") {
		addr += ":5555"
	}
	out, _ := s.adb.Run(20*time.Second, "connect", addr)
	ok := strings.Contains(out, "connected to")
	writeJSON(w, map[string]any{"ok": ok, "serial": addr, "out": strings.TrimSpace(out)})
}

func (s *server) pair(w http.ResponseWriter, r *http.Request) {
	var req struct{ Addr, Code string }
	if readJSON(r, &req) != nil || !addrOK(req.Addr) || !addrOK(req.Code) {
		http.Error(w, "bad input", 400)
		return
	}
	out, _ := s.adb.Run(30*time.Second, "pair", req.Addr, req.Code)
	writeJSON(w, map[string]any{"ok": strings.Contains(out, "Successfully"), "out": strings.TrimSpace(out)})
}

func (s *server) device(serial string) *Device {
	return &Device{adb: s.adb, Serial: serial, Root: s.root[serial]}
}

func (s *server) inspect(w http.ResponseWriter, r *http.Request) {
	var req struct{ Serial string }
	if readJSON(r, &req) != nil || !addrOK(req.Serial) {
		http.Error(w, "bad serial", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.device(req.Serial)
	if strings.TrimSpace(d.Sh("id -u")) == "0" {
		d.Root = "adbroot"
	}
	writeJSON(w, Inspect(d))
}

// stream sends log lines to the browser as they happen.
func stream(w http.ResponseWriter) func(string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fl, _ := w.(http.Flusher)
	return func(line string) {
		fmt.Fprintln(w, line)
		if fl != nil {
			fl.Flush()
		}
	}
}

func (s *server) run(w http.ResponseWriter, r *http.Request) {
	var job Job
	if readJSON(r, &job) != nil || !addrOK(job.Serial) {
		http.Error(w, "bad job", 400)
		return
	}
	for _, p := range job.Remove {
		if !addrOK(p) {
			http.Error(w, "bad package", 400)
			return
		}
	}
	if !s.mu.TryLock() {
		http.Error(w, "busy", 409)
		return
	}
	defer s.mu.Unlock()
	log := stream(w)
	d := s.device(job.Serial)
	_ = RunJob(d, job, log)
	s.root[job.Serial] = d.Root
}

func (s *server) undo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Serial        string
		Lang          string
		RestoreSystem bool
	}
	if readJSON(r, &req) != nil || !addrOK(req.Serial) {
		http.Error(w, "bad serial", 400)
		return
	}
	if !s.mu.TryLock() {
		http.Error(w, "busy", 409)
		return
	}
	defer s.mu.Unlock()
	log := stream(w)
	if err := Undo(s.device(req.Serial), req.Lang, req.RestoreSystem, log); err != nil {
		log("⚠ " + err.Error())
	}
}
