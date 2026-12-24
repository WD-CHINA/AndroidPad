package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Keep the existing macOS SDK, download cache and Android Studio registration.
// Environment overrides remain a policy of the Windows/Linux adapter.
func NewMac(home string) *Manager {
	if canonical, err := filepath.EvalSymlinks(home); err == nil {
		home = canonical
	}
	m := NewManager(filepath.Join(home, "Library", "Android", "sdk"), filepath.Join(home, ".android", "avd"),
		filepath.Join(home, "Library", "Caches", "local.androidpad.mediumphone", "Downloads"))
	m.devices.mac = true
	return m
}

// Resume an existing installation without blocking a Dock click on ADB.
// Missing components and new devices take the normal shared setup path.
func (m *Manager) Resume() {
	if err := m.resume(); err != nil {
		m.failed(err)
	}
}
func (m *Manager) resume() error {
	ok, err := SDKReady(m.sdk)
	if err != nil {
		return err
	}
	if !ok {
		return m.Begin("check", false)
	}
	exists, err := m.devices.PrimaryExists()
	if err != nil {
		return err
	}
	if !exists {
		return m.Begin("check", false)
	}
	records, err := m.devices.records()
	if err != nil {
		return err
	}
	if len(records) == 0 || records[0].ID != m.devices.primary() {
		return errors.New("无法核对原设备，请刷新重试。")
	}
	devices := make([]Device, 0, len(records))
	for _, r := range records {
		devices = append(devices, Device{ID: r.ID, Name: r.Name, State: "checking", Directory: m.devices.dir(r.ID)})
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = State{Phase: "ready", Devices: devices, Packages: []Package{}}
	return nil
}

// Window focus uses the current disk owner, even while Android is unresponsive.
// Never infer permission to stop a device from this fast path.
func (m *Manager) Window(id string) (Device, error) {
	d := m.devices
	if !d.mac || d.number(id) == 0 {
		return Device{}, errors.New("无法识别设备")
	}
	if err := d.validHome(); err != nil {
		return Device{}, err
	}
	r, err := d.record(id)
	if err != nil {
		return Device{}, err
	}
	device := Device{ID: id, Name: r.Name, State: "off", Directory: d.dir(id)}
	if run := d.run(id); padAlive(run.PID) || (!run.Failed && run.PID > 0 && time.Since(run.At) < 10*time.Second) {
		device.State = "starting"
	}
	d.hostStatus(&device)
	return device, nil
}

func (d *Devices) annotate(item *Device, run padRun, noRoute bool) {
	if !d.mac {
		return
	}
	item.Directory = d.dir(item.ID)
	// Run metadata comes from the user's AVD. Never offer to open an arbitrary path.
	if filepath.Dir(run.Log) == item.Directory && strings.HasPrefix(filepath.Base(run.Log), "AndroidPad-") && filepath.Ext(run.Log) == ".log" {
		if fi, err := os.Lstat(run.Log); err == nil && fi.Mode().IsRegular() {
			item.Log = run.Log
		}
	}
	// The lock can belong to our own visible window before ADB appears
	// (or while the guest is stalled). Allow focusing that window, but no
	// serial means no ADB commands. Never override a conflicting route.
	if noRoute && item.State == "blocked" {
		window := Device{ID: item.ID, State: "starting"}
		d.hostStatus(&window)
		if window.Host != nil {
			item.Host = window.Host
			item.State, item.Message = window.State, window.Message
		}
		return
	}
	d.hostStatus(item)
}

// If an interrupted save left a stale snapshot, boot from the existing data disk.
func staleSnapshot(dir string) bool {
	disk, err := os.Stat(filepath.Join(dir, "userdata-qemu.img.qcow2"))
	if err != nil {
		return false
	}
	snapshot, err := os.Stat(filepath.Join(dir, "snapshots", "default_boot", "snapshot.pb"))
	return err != nil || disk.ModTime().Sub(snapshot.ModTime()) > 90*time.Second
}

func (d *Devices) waitForExit(id string, pid int) error {
	deadline := time.Now().Add(27 * time.Second)
	for time.Now().Before(deadline) {
		if !padAlive(pid) && !d.busy(id) {
			return nil
		}
		time.Sleep(350 * time.Millisecond)
	}
	return errors.New("仍在等待模拟器释放数据盘，请稍后刷新。")
}
