package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

type FreshDevice struct {
	Android string `json:"android"`
	Play    bool   `json:"play"`
	WebView string `json:"webView"`
}

type freshPlan struct {
	spec     FreshDevice
	packages []Package
}

func (q FreshDevice) target() (string, string, error) {
	if !validAndroidTarget(q.Android) {
		return "", "", errors.New("请选择有效的 Android 版本。")
	}
	switch q.WebView {
	case "", "83", "89", "99", "100":
	default:
		return "", "", errors.New("请选择有效的 WebView 版本。")
	}
	if q.Play {
		return q.Android, playTag, nil
	}
	return aospTargetPrefix + q.Android, "default", nil
}

// FreshVersions lists stable Android APIs in either official image catalog.
func (m *Manager) FreshVersions() []string {
	platform, err := sdkTarget(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	type catalog struct{ base, tag string }
	catalogs := []catalog{{sdkImages, playTag}, {sdkAOSPImages, "default"}}
	results := make(chan []string, len(catalogs))
	for _, source := range catalogs {
		go func(source catalog) {
			var targets []string
			data, err := sdkMetadata(ctx, source.base+"sys-img2-3.xml")
			if err == nil {
				index, e := sdkReadIndex(data, true)
				if e == nil {
					for _, item := range index.Items {
						parts := strings.Split(item.Path, ";")
						if len(parts) != 4 || parts[0] != "system-images" || parts[2] != source.tag ||
							parts[3] != platform.abi || !validAndroidTarget(parts[1]) || item.Obsolete != nil ||
							len(item.Channels) != 1 || item.Channels[0].Ref != "channel-0" || len(item.Revision) != 1 ||
							item.Revision[0].Preview != nil {
							continue
						}
						targets = append(targets, parts[1])
					}
				}
			}
			results <- targets
		}(source)
	}
	var versions []string
	for range catalogs {
		versions = append(versions, <-results...)
	}
	versions = append(versions, androidTarget)
	slices.Sort(versions)
	versions = slices.Compact(versions)
	slices.Reverse(versions)
	return versions
}

func (m *Manager) PlanFresh(q FreshDevice) ([]Package, error) {
	if !m.devices.mac {
		return nil, errors.New("此创建流程目前用于 macOS。")
	}
	_, tag, err := q.target()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	packages, err := planSDKTarget(ctx, m.sdk, q.Android, tag)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.fresh = &freshPlan{q, packages}
	m.mu.Unlock()
	return packages, nil
}

func (m *Manager) createFresh(name string, q FreshDevice, accepted bool) error {
	name = strings.TrimSpace(name)
	if !padValidName(name) {
		return errors.New("请输入 1 至 40 个字符的单行设备名。")
	}

	target, tag, err := q.target()
	if err != nil {
		return err
	}
	m.mu.Lock()
	plan := m.fresh
	m.fresh = nil
	m.mu.Unlock()
	if plan == nil || plan.spec != q || (len(plan.packages) > 0 && !accepted) {
		return errors.New("安装清单已失效，请重新确认组件和许可。")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err = installSDKTarget(ctx, m.sdk, m.cache, q.Android, tag, plan.packages, func(title string, done, total int64) {
		m.mu.Lock()
		m.state.Title, m.state.Done, m.state.Total = title, done, total
		m.mu.Unlock()
	}); err != nil {
		return err
	}
	if !q.Play && q.WebView != "" && !(q.Android == "android-30" && q.WebView == "83") {
		prepared, e := m.devices.prepareWebViewImage(ctx, q.Android, q.WebView, m.cache)
		if e != nil {
			return e
		}
		err = m.devices.createFromImage(name, prepared, false)
		if err != nil {
			api, profile, ok := derivedWebViewTarget(prepared)
			if ok {
				_ = os.RemoveAll(filepath.Join(m.sdk, "system-images", api, profile))
			}
		}
		return err
	}
	if err = m.devices.verifyFreshImage(ctx, target, q.WebView); err != nil {
		return err
	}
	return m.devices.createFromImage(name, target, false)
}

type imageProbe struct {
	ctx    context.Context
	adb    string
	port   string
	env    []string
	serial string
	dir    string
}

func (p imageProbe) call(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(p.ctx, 35*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.adb, append([]string{"-P", p.port, "-s", p.serial}, args...)...)
	cmd.Env = p.env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (p imageProbe) query(args ...string) string {
	out, err := p.call(args...)
	if err != nil {
		return ""
	}
	return out
}

var activeWebView = regexp.MustCompile(`Current WebView package \(name, version\): \(([^,]+), (([0-9]+)(?:\.[0-9]+)+)\)`)

func matchesAndroidAPI(api, sdk, full string) bool {
	major, minor, _ := strings.Cut(strings.TrimPrefix(api, "android-"), ".")
	if sdk != major {
		return false
	}
	if minor == "" {
		minor = "0"
	}
	if full == "" {
		return minor == "0"
	}
	observedMajor, observedMinor, _ := strings.Cut(full, ".")
	if observedMinor == "" {
		observedMinor = "0"
	}
	return observedMajor == major && observedMinor == minor
}

// The probe boots a separate, temporary AVD and ADB server. Only a verified
// image is used to register the requested fresh device.
func (d *Devices) verifyFreshImage(parent context.Context, target, expected string) error {
	return d.probeImage(parent, target, false, func(probe imageProbe) error {
		_, _, major := probe.webView()
		if expected != "" && major != expected {
			_, version, _ := probe.webView()
			return fmt.Errorf("该镜像实际启用了 WebView %s，无法验证所选 WebView %s。未创建设备。", version, expected)
		}
		return nil
	})
}

func (p imageProbe) webView() (provider, version, major string) {
	result := activeWebView.FindStringSubmatch(p.query("shell", "dumpsys", "webviewupdate"))
	if len(result) != 4 {
		return "", "", ""
	}
	return result[1], result[2], result[3]
}

func (d *Devices) probeImage(parent context.Context, target string, writable bool, action func(imageProbe) error, afterStop ...func(string) error) error {
	ctx, cancel := context.WithTimeout(parent, 4*time.Minute)
	defer cancel()
	root, err := os.MkdirTemp("", "androidpad-image-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	id := "AndroidPadImageProbe_" + strings.TrimPrefix(filepath.Base(root), "androidpad-image-probe-")
	dir := filepath.Join(root, id+".avd")
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	cfg, err := d.imageSettings(id, id, target, false)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "config.ini"), cfg, 0600); err != nil {
		return err
	}
	api, tag, _, _ := d.targetImage(target)
	reg := "avd.ini.encoding=UTF-8\npath=" + dir + "\ntarget=" + api + "\n"
	if err = os.WriteFile(filepath.Join(root, id+".ini"), []byte(reg), 0600); err != nil {
		return err
	}

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	listener.Close()
	// Use an independent ADB daemon. Never send a mutation to the user's server.
	env := append(d.commandEnv(), "ANDROID_AVD_HOME="+root, "ANDROID_USER_HOME="+root,
		"ANDROID_EMULATOR_HOME="+root, "ANDROID_ADB_SERVER_PORT="+port, "ADB_SERVER_SOCKET=tcp:127.0.0.1:"+port)
	adb := d.binary("platform-tools", "adb")
	server := exec.CommandContext(ctx, adb, "-P", port, "--one-device", "ANDROIDPAD-NO-USB", "server", "nodaemon")
	server.Env = env
	if err = server.Start(); err != nil {
		return err
	}
	serverDone := make(chan error, 1)
	go func() { serverDone <- server.Wait() }()
	defer func() { _ = server.Process.Kill() }()
	for {
		c, e := net.DialTimeout("tcp4", "127.0.0.1:"+port, 200*time.Millisecond)
		if e == nil {
			c.Close()
			break
		}
		select {
		case e := <-serverDone:
			return fmt.Errorf("独立 ADB 服务启动失败：%v", e)
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}

	log, err := os.Create(filepath.Join(root, "boot.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	args := []string{"-avd", id, "-no-window", "-no-audio", "-no-snapshot", "-gpu", "swiftshader_indirect", "-cores", "2"}
	args = append(args, d.emulatorCompatibilityArgs()...)
	if writable {
		args = append(args, "-writable-system")
	}
	emulator := exec.CommandContext(ctx, d.binary("emulator", "emulator"), args...)
	emulator.Env = env
	emulator.Stdout, emulator.Stderr = log, log
	if err = emulator.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- emulator.Wait() }()
	running := true
	defer func() {
		if running {
			_ = emulator.Process.Kill()
			<-done
		}
	}()
	query := func(args ...string) string {
		sub, stop := context.WithTimeout(ctx, 4*time.Second)
		defer stop()
		cmd := exec.CommandContext(sub, adb, append([]string{"-P", port}, args...)...)
		cmd.Env = env
		out, e := cmd.Output()
		if e != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	re := regexp.MustCompile(`(?m)^(emulator-[0-9]+)\s+device\s*$`)
	for {
		for _, row := range re.FindAllStringSubmatch(query("devices"), -1) {
			serial := row[1]
			name := strings.TrimSpace(strings.Split(query("-s", serial, "emu", "avd", "name"), "\n")[0])
			if name != id {
				continue
			}
			localPath := strings.TrimSpace(strings.Split(query("-s", serial, "emu", "avd", "path"), "\n")[0])
			if !filepath.IsAbs(localPath) {
				continue
			}
			want, e := filepath.EvalSymlinks(dir)
			got, e2 := filepath.EvalSymlinks(localPath)
			if e != nil || e2 != nil || got != want {
				continue
			}
			if query("-s", serial, "shell", "getprop", "sys.boot_completed") != "1" {
				continue
			}
			sdk := query("-s", serial, "shell", "getprop", "ro.build.version.sdk")
			play := query("-s", serial, "shell", "pm", "path", "com.android.vending")
			probe := imageProbe{ctx: ctx, adb: adb, port: port, env: env, serial: serial, dir: dir}
			if _, _, major := probe.webView(); major == "" {
				continue
			}
			fullSDK := query("-s", serial, "shell", "getprop", "ro.build.version.sdk_full")
			matchesAPI := matchesAndroidAPI(api, sdk, fullSDK)
			if !matchesAPI || (strings.HasPrefix(play, "package:") != (tag == playTag)) {
				return errors.New("后台测试机的 Android API 或 Google Play 与所选配置不符。")
			}
			err := action(probe)
			if !writable || err != nil {
				return err
			}
			if _, err = probe.call("emu", "kill"); err != nil {
				return fmt.Errorf("无法关闭镜像配置测试机：%w", err)
			}
			select {
			case err = <-done:
				running = false
				if err == nil && len(afterStop) > 0 {
					return afterStop[0](dir)
				}
				return err
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		select {
		case e := <-done:
			running = false
			return fmt.Errorf("后台测试机提前退出：%v", e)
		case <-ctx.Done():
			return errors.New("后台测试机未能完成启动或 WebView 验证。")
		case <-time.After(2 * time.Second):
		}
	}
}
