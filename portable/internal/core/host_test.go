package core

import (
	"path/filepath"
	"testing"
)

func TestHostIdentity(t *testing.T) {
	d := NewDevices(filepath.Join(t.TempDir(), "模拟 SDK"), "", "arm64-v8a")
	exe := filepath.Join(d.sdk, "emulator", "qemu", "darwin-aarch64", "qemu-system-aarch64")
	const stamp = "Thu Dec 24 09:30:00 2026"
	const id = "AndroidPad_2"
	meta := stamp + "   " + exe
	for _, tt := range []struct {
		args, mode       string
		hidden, readOnly bool
	}{
		{"-avd AndroidPad_2 -cores 4", "u", false, false},
		{"@AndroidPad_2 -no-window -read-only", "u", true, true},
		{"-avd AndroidPad_2 -qt-hide-window", "w", true, false},
		{"-avd AndroidPad_2", "r", false, true},
	} {
		expected := Host{PID: 110, Identity: stamp, ReadOnly: tt.readOnly, Hidden: tt.hidden}
		if got := d.identifyHost(id, 110, tt.mode, meta, meta+" "+tt.args); got == nil || *got != expected {
			t.Fatalf("%q: %+v", tt.args, got)
		}
	}
	for _, args := range []string{"-avd AndroidPad_20", "-avd Medium_Phone_API_36.1", "@Other", "-avd AndroidPad_2 -avd Other", "-avd"} {
		if d.identifyHost(id, 110, "u", meta, meta+" "+args) != nil {
			t.Errorf("accepted %q", args)
		}
	}
	for _, other := range []string{"", stamp + " /other/sdk/qemu-system-aarch64", "Thu Dec 24 09:30:01 2026   " + exe} {
		if d.identifyHost(id, 110, "u", other, meta+" -avd "+id) != nil {
			t.Errorf("accepted %q", other)
		}
	}
}

func TestHostLockAndConsole(t *testing.T) {
	if pid, mode := lockOwner("p110\nf9\nau"); pid != 110 || mode != "u" {
		t.Fatal(pid, mode)
	}
	for _, text := range []string{"", "p0\nf2\nar", "p110\nf2", "p110\nf2\nau\np111\nf3\nar", "p110\nf2\na?"} {
		if pid, _ := lockOwner(text); pid != 0 {
			t.Errorf("accepted lock %q", text)
		}
	}
	const ports = "p110\nf7\nn127.0.0.1:5554\nf8\nn[::1]:5554\np111\nf7\nn*:5556"
	if !ownsConsole(ports, 110, "emulator-5554") {
		t.Fatal("missing console")
	}
	for _, s := range []string{"emulator-5556", "emulator-554", "5554", "usb"} {
		if ownsConsole(ports, 110, s) {
			t.Errorf("wrong route %s", s)
		}
	}
}
