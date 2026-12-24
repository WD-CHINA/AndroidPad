package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type panelState struct {
	Phase    string    `json:"phase"`
	Title    string    `json:"title"`
	Detail   string    `json:"detail"`
	Done     int64     `json:"done"`
	Total    int64     `json:"total"`
	Packages []Package `json:"packages"`
	Devices  []Device  `json:"devices"`
	Busy     bool      `json:"busy"`
}
type panelRequest struct {
	Action   string `json:"action"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Accepted bool   `json:"accepted"`
}
type manager struct {
	mu         sync.Mutex
	state      panelState
	sdk, cache string
	devices    *Devices
	cancel     context.CancelFunc
	refreshMu  sync.Mutex
	playUntil  time.Time
}

func newManager(sdk, avds, cache string) *manager {
	abi := "x86_64"
	if runtime.GOARCH == "arm64" {
		abi = "arm64-v8a"
	}
	return &manager{sdk: sdk, cache: cache, devices: NewDevices(sdk, avds, abi),
		state: panelState{Phase: "checking", Title: "检查本机环境", Packages: []Package{}, Devices: []Device{}}}
}
func (m *manager) snapshot() panelState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}
func (m *manager) failed(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cancel = nil
	m.state.Phase = "error"
	m.state.Title = "环境准备未完成"
	m.state.Detail = err.Error()
	if errors.Is(err, context.Canceled) {
		m.state.Title = "安装已暂停"
		m.state.Detail = "已下载的部分会保留，重试时可继续下载。"
	}
}
func (m *manager) begin(action string, accepted bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if action == "cancel" {
		if m.cancel != nil {
			m.cancel()
		}
		return nil
	}
	if m.cancel != nil {
		return errors.New("安装任务正在运行")
	}
	packages := m.state.Packages
	switch action {
	case "install":
		if m.state.Phase != "consent" || len(packages) == 0 || !accepted {
			return errors.New("请先阅读并同意 Google 许可条款")
		}
		m.state.Phase = "installing"
		m.state.Title = "准备下载"
	case "retry", "check":
		if m.state.Phase != "error" && m.state.Phase != "checking" {
			return errors.New("当前无需重复检查")
		}
		m.state.Phase = "checking"
		m.state.Title = "检查本机环境"
		m.state.Detail = ""
		m.state.Done = 0
		m.state.Total = 0
		m.state.Packages = []Package{}
		packages = nil
	default:
		return errors.New("未知请求")
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	go func() {
		defer cancel()
		if err := m.prepare(ctx, packages); err != nil {
			m.failed(err)
		}
	}()
	return nil
}
func (m *manager) prepare(ctx context.Context, approved []Package) error {
	existing, err := m.devices.PrimaryExists()
	if err != nil {
		return err
	}
	if approved == nil {
		pkgs, err := PlanSDK(ctx, m.sdk)
		if err != nil {
			return err
		}
		if len(pkgs) > 0 {
			m.mu.Lock()
			defer m.mu.Unlock()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			m.state.Packages = pkgs
			m.state.Phase = "consent"
			m.state.Title = "配置 Android 环境"
			for _, p := range pkgs {
				m.state.Total += p.Size
			}
			m.cancel = nil
			return nil
		}
	} else {
		err = InstallSDK(ctx, m.sdk, m.cache, approved, func(label string, done, total int64) {
			m.mu.Lock()
			m.state.Title = label
			m.state.Done = done
			m.state.Total = total
			m.mu.Unlock()
		})
		if err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	ok, err := SDKReady(m.sdk)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("组件目录已变化，请重新检查")
	}
	m.mu.Lock()
	m.state.Title = "准备虚拟机"
	m.mu.Unlock()
	if err = m.devices.EnsurePrimary(); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var warning string
	if !existing {
		if err = m.startDevice(padPrimary); err != nil {
			warning = err.Error()
		}
	}
	list, err := m.devices.List()
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.cancel = nil
	m.state = panelState{Phase: "ready", Packages: []Package{}, Devices: list, Detail: warning}
	if !existing && warning == "" {
		m.playUntil = time.Now().Add(4 * time.Minute)
	}
	m.mu.Unlock()
	return nil
}
func (m *manager) accelCheck() error {
	if runtime.GOOS == "linux" {
		file, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
		if err != nil {
			return errors.New("无法使用 /dev/kvm。请启用 CPU 虚拟化并确认当前用户有 KVM 访问权限，然后点击启动。")
		}
		file.Close()
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return errors.New("需要在 Linux 图形桌面中打开模拟器")
		}
	}
	if runtime.GOOS == "windows" {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, filepath.Join(m.sdk, "emulator", "emulator.exe"), "-accel-check")
		cmd.Env = m.devices.commandEnv()
		padProcess(cmd, false)
		if err := cmd.Run(); err != nil {
			return errors.New("模拟器未检测到可用加速。请启用 CPU 虚拟化和 Windows 虚拟机监控程序平台，重启电脑后再试。")
		}
	}
	return nil
}
func (m *manager) startDevice(id string) error {
	if err := m.accelCheck(); err != nil {
		return err
	}
	return m.devices.Action(id, "start", "")
}
func (m *manager) refresh() {
	if !m.refreshMu.TryLock() {
		return
	}
	defer m.refreshMu.Unlock()
	m.mu.Lock()
	if m.state.Phase != "ready" || m.state.Busy {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	list, err := m.devices.List()
	var play bool
	m.mu.Lock()
	if !m.state.Busy {
		if err != nil {
			m.state.Detail = err.Error()
		} else {
			m.state.Devices = list
			for _, d := range list {
				if d.ID == padPrimary && d.State == "running" && time.Now().Before(m.playUntil) {
					play = true
					m.playUntil = time.Time{}
				}
			}
		}
	}
	m.mu.Unlock()
	if play {
		_ = m.devices.Action(padPrimary, "play", "")
	}
}
func (m *manager) action(q panelRequest) error {
	switch q.Action {
	case "install", "cancel", "retry":
		return m.begin(q.Action, q.Accepted)
	}
	m.mu.Lock()
	if m.state.Phase != "ready" || m.state.Busy {
		m.mu.Unlock()
		return errors.New("请等待当前操作完成")
	}
	m.state.Busy = true
	if q.ID == padPrimary || q.Action == "stopAll" {
		m.playUntil = time.Time{}
	}
	m.mu.Unlock()
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()
	var err error
	switch q.Action {
	case "create":
		err = m.devices.Create(strings.TrimSpace(q.Name))
	case "start":
		err = m.startDevice(q.ID)
	case "startAll":
		if err = m.accelCheck(); err == nil {
			err = m.devices.StartAll()
		}
	case "stopAll":
		var targets []Device
		targets, err = m.devices.List()
		for _, d := range targets {
			if d.State == "running" || (d.State == "starting" && d.Serial != "") {
				if failure := m.devices.Action(d.ID, "stop", ""); failure != nil {
					err = errors.Join(err, fmt.Errorf("%s · %w", d.Name, failure))
				}
			}
		}
	case "stop", "play", "chat", "rename", "remove":
		err = m.devices.Action(q.ID, q.Action, strings.TrimSpace(q.Name))
	default:
		err = errors.New("未知操作")
	}
	list, readErr := m.devices.List()
	m.mu.Lock()
	m.state.Busy = false
	if readErr == nil {
		m.state.Devices = list
	}
	m.state.Detail = ""
	if err != nil {
		m.state.Detail = err.Error()
	}
	m.mu.Unlock()
	return errors.Join(err, readErr)
}
