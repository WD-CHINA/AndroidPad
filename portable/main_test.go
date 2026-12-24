package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func sandboxPanel(t *testing.T) *panel {
	t.Helper()
	root := t.TempDir()
	return &panel{host: "127.0.0.1:36455", token: strings.Repeat("a", 64),
		manager: newManager(filepath.Join(root, "SDK"), filepath.Join(root, ".android", "avd"), filepath.Join(root, "cache"))}
}
func roundtrip(p *panel, method, path, host, origin, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-AndroidPad", token)
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	return w
}
func TestPanelLocalOriginAndActions(t *testing.T) {
	p := sandboxPanel(t)
	for _, entry := range []struct {
		host, origin, token string
		want                int
	}{
		{p.host, "", "", 403},
		{p.host, "", p.token, 200},
		{p.host, "http://" + p.host, p.token, 200},
		{p.host, "https://example.org", p.token, 403},
		{"example.org", "", p.token, 403},
	} {
		r := roundtrip(p, "GET", "/api/state", entry.host, entry.origin, entry.token, "")
		if r.Code != entry.want {
			t.Fatalf("status %v", r.Code)
		}
	}
	for _, path := range []string{"/", "/app.js", "/style.css"} {
		r := roundtrip(p, "GET", path, p.host, "", "", "")
		if r.Code != 200 || r.Body.Len() < 300 || r.Header().Get("X-Frame-Options") != "DENY" || strings.Contains(r.Body.String(), p.token) {
			t.Fatal(path)
		}
	}
	r := roundtrip(p, "GET", "/other", p.host, "", p.token, "")
	if r.Code != http.StatusNotFound {
		t.Fatal("unexpected file")
	}
}
func TestPanelConsent(t *testing.T) {
	p := sandboxPanel(t)
	p.manager.state.Phase = "consent"
	p.manager.state.Packages = []Package{{Key: "tools", url: "hidden", sha1: "digest", LicenseText: "visible"}}
	data, _ := json.Marshal(p.manager.snapshot())
	if strings.Contains(string(data), "hidden") || strings.Contains(string(data), "digest") || !strings.Contains(string(data), "visible") {
		t.Fatal("client must not supply archive metadata")
	}
	for _, body := range []string{`{"action":"install"}`, `{"action":"install","accepted":true,"url":"fake"}`, `{"action":"install"}{}`, `{"action":"start","id":"AndroidPad_1"}`, `{"action":"create","name":"test"}`} {
		w := roundtrip(p, "POST", "/api/action", p.host, "", p.token, body)
		if w.Code == 200 || p.manager.snapshot().Phase != "consent" {
			t.Fatalf("unexpected install with %s", body)
		}
	}
}
