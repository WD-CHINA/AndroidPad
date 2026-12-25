package core

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestEmulatorCompatibilityArgs(t *testing.T) {
	for _, c := range []struct {
		revision string
		mac      bool
		abi      string
		legacy   bool
	}{
		{"37.2.13", true, "arm64-v8a", true},
		{"37.2.13.0", true, "arm64-v8a", true},
		{"37.2.12", true, "arm64-v8a", false},
		{"37.3.10", true, "arm64-v8a", false},
		{"37.2.13", true, "x86_64", false},
		{"37.2.13", false, "arm64-v8a", false},
		{"", true, "arm64-v8a", false},
	} {
		d := NewDevices(t.TempDir(), "", c.abi)
		d.mac = c.mac
		if c.revision != "" {
			padTestWrite(t, filepath.Join(d.sdk, "emulator", "source.properties"), "Pkg.Revision="+c.revision+"\n")
		}
		var want []string
		if c.legacy {
			want = []string{"-feature", "-WiFiPacketStream"}
		}
		if got := d.emulatorCompatibilityArgs(); !slices.Equal(got, want) {
			t.Fatalf("revision %q: got %v, want %v", c.revision, got, want)
		}
	}
}

func TestEmulatorGPUArgs(t *testing.T) {
	for _, c := range []struct {
		mac  bool
		abi  string
		want []string
	}{
		{true, "arm64-v8a", []string{"-gpu", "host"}},
		{true, "x86_64", nil},
		{false, "arm64-v8a", nil},
	} {
		d := NewDevices(t.TempDir(), "", c.abi)
		d.mac = c.mac
		if got := d.emulatorGPUArgs(); !slices.Equal(got, c.want) {
			t.Fatalf("mac=%v abi=%q: got %v, want %v", c.mac, c.abi, got, c.want)
		}
	}
}
