package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConsentDoesNotExposeArchives(t *testing.T) {
	m := NewManager("", "", "")
	m.state.Phase = "consent"
	m.state.Packages = []Package{{Key: "tools", url: "hidden", sha1: "digest", LicenseText: "visible"}}
	data, _ := json.Marshal(m.Snapshot())
	if strings.Contains(string(data), "hidden") || strings.Contains(string(data), "digest") || !strings.Contains(string(data), "visible") {
		t.Fatal("client must not supply archive metadata")
	}

	for _, q := range []Request{{Action: "install"}, {Action: "start", ID: padPrimary}, {Action: "create", Name: "test"}} {
		if m.Action(q) == nil || m.Snapshot().Phase != "consent" {
			t.Fatal(q)
		}
	}
}

func TestWaitTracksOnlyOneInstance(t *testing.T) {
	m := NewManager("", "", "")
	now := time.Now()
	h := Host{PID: 42, Identity: now.Add(-time.Hour).Format(time.ANSIC)}
	list := []Device{{State: "starting", Host: &h}}
	m.noteWait(list, now)
	m.noteWait(list, now.Add(15*time.Second))
	if list[0].State != "slow" {
		t.Fatal(list)
	}
	list[0].State = "starting"
	h.Identity = now.Format(time.ANSIC)
	m.noteWait(list, now.Add(20*time.Second))
	m.noteWait(list, now.Add(60*time.Second))
	if list[0].State != "starting" {
		t.Fatal("new instance inherited old timeout")
	}
	list[0].State = "running"
	m.noteWait(list, now.Add(65*time.Second))
	if len(m.waiting) != 0 {
		t.Fatal("stale timeout")
	}
}

func TestColdBootUsesExistingDisk(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "userdata-qemu.img.qcow2")
	snapshot := filepath.Join(dir, "snapshots", "default_boot", "snapshot.pb")
	padTestWrite(t, image, "data")
	if !staleSnapshot(dir) {
		t.Fatal("missing snapshot")
	}
	padTestWrite(t, snapshot, "snapshot")
	if staleSnapshot(dir) {
		t.Fatal("current snapshot")
	}
	past := time.Now().Add(-2 * time.Minute)
	padMust(t, os.Chtimes(snapshot, past, past))
	if !staleSnapshot(dir) {
		t.Fatal("outdated snapshot")
	}
}
