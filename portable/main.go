// AndroidPad's portable edition uses the default browser as a local UI.
// Nothing listens on a LAN address. The random capability travels in the URL
// fragment and a request header, never in an HTTP path or query string.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/WD-CHINA/AndroidPad/portable/internal/core"
)

//go:embed web/index.html web/style.css web/app.js
var webFiles embed.FS

type panel struct {
	manager     *core.Manager
	host, token string
	last        atomic.Int64
}

func sendJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}
func (p *panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if r.Host != p.host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+p.host) {
		http.Error(w, "Local requests only", 403)
		return
	}
	if r.Method == "GET" {
		switch r.URL.Path {
		case "/", "/style.css", "/app.js":
			file := r.URL.Path
			if file == "/" {
				file = "/index.html"
			}
			t := map[string]string{"/index.html": "text/html", "/style.css": "text/css", "/app.js": "text/javascript"}
			w.Header().Set("Content-Type", t[file]+"; charset=utf-8")
			data, _ := webFiles.ReadFile("web" + file)
			_, _ = w.Write(data)
			return
		}
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-AndroidPad")), []byte(p.token)) != 1 {
		sendJSON(w, 403, map[string]string{"error": "请重新打开安卓启动台。"})
		return
	}
	p.last.Store(time.Now().Unix())
	switch {
	case r.Method == "GET" && r.URL.Path == "/api/state":
		sendJSON(w, 200, p.manager.Snapshot())
	case r.Method == "POST" && r.URL.Path == "/api/action":
		if strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) != "application/json" {
			sendJSON(w, 415, map[string]string{"error": "未知请求格式"})
			return
		}
		var q core.Request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if dec.Decode(&q) != nil || dec.Decode(&struct{}{}) != io.EOF {
			sendJSON(w, 400, map[string]string{"error": "请求无效"})
			return
		}
		if err := p.manager.Action(q); err != nil {
			sendJSON(w, 409, map[string]string{"error": err.Error()})
			return
		}
		sendJSON(w, 200, map[string]bool{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

func openPanel(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.User != nil || u.Port() == "" || u.Path != "/" || u.RawQuery != "" || len(u.Fragment) != 64 {
		return errors.New("本地面板地址无效，请重新打开应用")
	}
	if _, err = hex.DecodeString(u.Fragment); err != nil {
		return errors.New("无效的面板会话")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address)
	case "darwin":
		cmd = exec.Command("open", address)
	default:
		cmd = exec.Command("xdg-open", address)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func launchManager() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	sdk := filepath.Join(home, "Android", "Sdk")
	if runtime.GOOS == "windows" {
		sdk = filepath.Join(base, "Android", "Sdk")
	}
	if runtime.GOOS == "darwin" {
		sdk = filepath.Join(home, "Library", "Android", "sdk")
	}
	// Respect an absolute, explicitly configured SDK, without changing the
	// environment of other apps or editing the user's shell profile.
	for _, key := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if s := os.Getenv(key); filepath.IsAbs(s) {
			sdk = filepath.Clean(s)
			break
		}
	}
	avds := filepath.Join(home, ".android", "avd")
	dir := filepath.Join(base, "AndroidPad")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if !core.IsDirectory(dir) {
		return errors.New("无法验证本机缓存目录")
	}
	lock, err := os.OpenFile(filepath.Join(dir, "manager.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	endpoint := filepath.Join(dir, "session")
	if !core.TryLock(lock) {
		for i := 0; i < 20; i++ {
			if data := core.ReadSmallFile(endpoint); len(data) > 0 {
				return openPanel(string(data))
			}
			time.Sleep(100 * time.Millisecond)
		}
		return errors.New("管理器正在启动，请稍后再试")
	}
	_ = os.Remove(endpoint)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	var random [32]byte
	if _, err = rand.Read(random[:]); err != nil {
		return err
	}
	m := core.NewManager(sdk, avds, filepath.Join(dir, "Downloads"))
	p := &panel{host: listener.Addr().String(), token: hex.EncodeToString(random[:]), manager: m}
	p.last.Store(time.Now().Unix())
	srv := &http.Server{Handler: p, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	defer srv.Close()
	address := "http://" + p.host + "/#" + p.token
	if err = core.WriteNewFile(endpoint, []byte(address)); err != nil {
		return err
	}
	defer os.Remove(endpoint)
	noBrowser := len(os.Args) == 2 && os.Args[1] == "--no-browser"
	if noBrowser {
		fmt.Println("本机面板会话保存在", endpoint)
	} else if err = openPanel(address); err != nil {
		return fmt.Errorf("无法打开默认浏览器，请检查桌面环境和浏览器设置。%w", err)
	}
	if err = m.Begin("check", false); err != nil {
		return err
	}
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-tick.C:
			s := m.Snapshot()
			// A closed tab does not stop a download or kill an emulator.
			if !s.Busy && s.Phase != "installing" && time.Now().Unix()-p.last.Load() > 180 {
				return nil
			}
			if s.Phase == "ready" {
				go m.Refresh()
			}
		}
	}
}
func main() {
	if err := launchManager(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		showStartupError(err.Error())
		os.Exit(1)
	}
}
