package core

import (
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise the shared manager's consent boundary, SDK install and handoff to
// AVD creation in one session, with no external network or system SDK.
func TestSetupConsentToDevice(t *testing.T) {
	m := NewMac(t.TempDir())
	platform, err := sdkTarget(runtime.GOOS, runtime.GOARCH)
	padMust(t, err)
	for _, part := range platform.components[1:] {
		for _, file := range part.files {
			padTestWrite(t, filepath.Join(m.sdk, part.dir, file), "#!/bin/sh\nexit 0\n")
		}
	}
	if err := sdkSpace(m.sdk, 4_000_000_000); err != nil {
		t.Skip(err)
	}
	archive := sdkTestZIP(t,
		sdkTestEntry{"platform-tools/adb", "#!/bin/sh\necho 'List of devices attached'\n", 0755},
		sdkTestEntry{"platform-tools/source.properties", "Pkg.Revision=42.0.1", 0644})
	name := "platform-tools_r42.0.1-" + platform.toolsOS + ".zip"
	pkg := sdkTestPackage(archive, name)
	manifest := strings.NewReplacer(">linux<", ">"+platform.os+"<", strings.Repeat("a", 40), pkg.sha1,
		"<size>50", fmt.Sprintf("<size>%d", len(archive))).Replace(string(sdkTestXML(name)))
	var downloads atomic.Int32
	sdkStub(t, func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case sdkRepo + "repository2-3.xml":
			return sdkResponse(200, []byte(manifest)), nil
		case pkg.url:
			downloads.Add(1)
			return sdkResponse(200, archive), nil
		default:
			return nil, fmt.Errorf("unexpected SDK request %s", req.URL)
		}
	})
	wait := func(phase string) State {
		t.Helper()
		for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); time.Sleep(25 * time.Millisecond) {
			state := m.Snapshot()
			if state.Phase == phase {
				return state
			}
			if state.Phase == "error" {
				t.Fatal(state.Detail)
			}
		}
		t.Fatal("timed out", phase)
		return State{}
	}
	m.Resume()
	plan := wait("consent")
	if !plan.CreateDevice || len(plan.Packages) != 1 || plan.Packages[0].LicenseText == "" || m.Action(Request{Action: "install"}) == nil ||
		downloads.Load() != 0 || !padAbsent(m.devices.home) {
		t.Fatal("missing consent gate", plan)
	}
	padMust(t, m.Action(Request{Action: "install", Accepted: true}))
	state := wait("ready")
	if state.Detail != "" || len(state.Devices) != 1 || state.Devices[0].ID != macPrimary || downloads.Load() != 1 {
		t.Fatal("setup", state)
	}
}
