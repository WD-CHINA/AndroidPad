package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	padPrimary = "AndroidPad_1"
	padMarker  = ".androidpad-device.json"
	padRunFile = ".androidpad-run.json"
	padOwner   = "AndroidPad/portable/1"
)

type Device struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	State         string `json:"state"`
	Serial        string `json:"serial"`
	Message       string `json:"message,omitempty"`
	RemoveBlocked bool   `json:"removeBlocked,omitempty"`
}

type Devices struct {
	sdk, home, abi string
	mu             sync.Mutex
}

type padRecord struct{ Owner, ID, ABI, Name string }
type padRun struct {
	PID    int
	At     time.Time
	Log    string
	Failed bool
}

func NewDevices(sdk, avdHome, abi string) *Devices {
	return &Devices{sdk: sdk, home: avdHome, abi: abi}
}

func padNumber(id string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(id, "AndroidPad_"))
	if err != nil || n < 1 || n > 9999 || id != "AndroidPad_"+strconv.Itoa(n) {
		return 0
	}
	return n
}
func padValidName(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= 40 && strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) < 0
}
func (d *Devices) dir(id string) string   { return filepath.Join(d.home, id+".avd") }
func (d *Devices) entry(id string) string { return filepath.Join(d.home, id+".ini") }
func (d *Devices) image() string {
	return "system-images/android-36.1/google_apis_playstore/" + d.abi + "/"
}
func (d *Devices) binary(dir, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(d.sdk, dir, name)
}
func padAbsent(path string) bool { _, err := os.Lstat(path); return os.IsNotExist(err) }
func padDir(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0
}
func padRead(path string) []byte {
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 1024*1024 {
		return nil
	}
	b, _ := os.ReadFile(path)
	return b
}
func padIni(path string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(padRead(path)), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if _, dup := out[key]; dup {
			return nil
		}
		out[key] = strings.TrimSpace(value)
	}
	return out
}
func padNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
func padJSON(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".androidpad-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if e := temp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

func (d *Devices) validHome() error {
	if !filepath.IsAbs(d.home) || strings.ContainsAny(d.home, "\r\n") || (d.abi != "x86_64" && d.abi != "arm64-v8a") {
		return errors.New("设备目录或处理器架构无效。")
	}
	for _, p := range []string{filepath.Dir(d.home), d.home} {
		if !padAbsent(p) && !padDir(p) {
			return errors.New("设备目录不可用，请检查权限和符号链接。")
		}
	}
	return nil
}

// A matching directory name alone does not confer ownership. Refuse foreign
// registrations, symlinks and other ABIs even when the numeric ID is familiar.
func (d *Devices) record(id string) (padRecord, error) {
	var r padRecord
	if padNumber(id) == 0 || !padDir(d.dir(id)) {
		return r, errors.New("未找到受管理的设备目录。")
	}
	dir := d.dir(id)
	entry := padIni(d.entry(id))
	cfg := padIni(filepath.Join(dir, "config.ini"))
	if json.Unmarshal(padRead(filepath.Join(dir, padMarker)), &r) != nil ||
		r.Owner != padOwner || r.ID != id || r.ABI != d.abi || !padValidName(r.Name) ||
		entry["path"] != dir || entry["target"] != "android-36.1" ||
		cfg["AvdId"] != id || cfg["abi.type"] != d.abi || cfg["image.sysdir.1"] != d.image() {
		return r, fmt.Errorf("%s 的标记、位置或镜像不匹配，已保留原有数据。", id)
	}
	return r, nil
}
func (d *Devices) PrimaryExists() (bool, error) {
	if err := d.validHome(); err != nil {
		return false, err
	}
	if padAbsent(d.entry(padPrimary)) && padAbsent(d.dir(padPrimary)) {
		return false, nil
	}
	_, err := d.record(padPrimary)
	return err == nil, err
}
func (d *Devices) checkImage() error {
	info, err := os.Stat(filepath.Join(d.sdk, filepath.FromSlash(d.image()), "system.img"))
	if !filepath.IsAbs(d.sdk) || err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("未找到 API 36.1 Google Play 系统镜像（%s）。", d.abi)
	}
	return nil
}

// Lock the catalog across processes. Never wait behind a hung launcher.
func (d *Devices) mutate(fn func() error) error {
	if !d.mu.TryLock() {
		return errors.New("设备操作正在进行，请稍后重试。")
	}
	defer d.mu.Unlock()
	if err := d.validHome(); err != nil {
		return err
	}
	if err := os.MkdirAll(d.home, 0700); err != nil {
		return err
	}
	p := filepath.Join(d.home, ".androidpad-manager.lock")
	if !padAbsent(p) {
		if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
			return errors.New("设备目录锁无效。")
		}
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if !padLock(f) {
		return errors.New("另一启动台正在操作设备，请稍后重试。")
	}
	return fn()
}
func (d *Devices) ensure() error {
	exists, err := d.PrimaryExists()
	if exists || err != nil {
		return err
	}
	return d.publish(padPrimary, "安卓 1")
}
func (d *Devices) EnsurePrimary() error {
	if exists, err := d.PrimaryExists(); exists || err != nil {
		return err
	}
	if err := d.checkImage(); err != nil {
		return err
	}
	return d.mutate(d.ensure)
}
func (d *Devices) Create(name string) error {
	name = strings.TrimSpace(name)
	if !padValidName(name) {
		return errors.New("请输入 1 至 40 个字符的单行设备名。")
	}
	return d.mutate(func() error {
		if err := d.ensure(); err != nil {
			return err
		}
		for n := 2; n <= 9999; n++ {
			id := "AndroidPad_" + strconv.Itoa(n)
			if padAbsent(d.entry(id)) && padAbsent(d.dir(id)) {
				return d.publish(id, name)
			}
		}
		return errors.New("没有可用的设备编号。")
	})
}

func (d *Devices) publish(id, name string) error {
	if err := d.checkImage(); err != nil {
		return err
	}
	dir := d.dir(id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	// The emulator populates a clean data partition at first boot.
	arch := d.abi
	if arch == "arm64-v8a" {
		arch = "arm64"
	}
	cfg := fmt.Sprintf(`AvdId=%s
avd.ini.displayname=%s
avd.ini.encoding=UTF-8
PlayStore.enabled=true
abi.type=%s
hw.cpu.arch=%s
hw.cpu.ncore=4
hw.device.manufacturer=Generic
hw.device.name=medium_phone
hw.lcd.width=1080
hw.lcd.height=2400
hw.lcd.density=420
hw.ramSize=2048
hw.mainKeys=no
hw.keyboard=yes
hw.battery=yes
hw.gps=yes
hw.gpu.enabled=yes
hw.gpu.mode=auto
hw.initialOrientation=portrait
hw.camera.front=emulated
hw.camera.back=virtualscene
hw.sdCard=yes
sdcard.size=512M
disk.dataPartition.size=6G
fastboot.forceColdBoot=no
fastboot.forceFastBoot=yes
showDeviceFrame=yes
skin.dynamic=yes
skin.name=1080x2400
skin.path=1080x2400
image.sysdir.1=%s
tag.display=Google Play
tag.displaynames=Google Play
tag.id=google_apis_playstore
tag.ids=google_apis_playstore
target=android-36.1
vm.heapSize=336
`, id, name, d.abi, arch, d.image())
	reg := "avd.ini.encoding=UTF-8\npath=" + dir + "\ntarget=android-36.1\n"
	marker, _ := json.Marshal(padRecord{padOwner, id, d.abi, name})
	created := []string{}
	for _, item := range []struct {
		path string
		data []byte
	}{
		{filepath.Join(dir, "config.ini"), []byte(cfg)},
		{filepath.Join(dir, padMarker), marker},
		{d.entry(id), []byte(reg)},
	} {
		if err := padNew(item.path, item.data); err != nil {
			for _, p := range created {
				os.Remove(p)
			}
			os.Remove(dir)
			return err
		}
		created = append(created, item.path)
	}
	return nil
}

func (d *Devices) commandEnv() []string {
	env := []string{}
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "ANDROID_AVD_HOME", "ANDROID_SDK_ROOT", "ANDROID_HOME", "ANDROID_SERIAL", "ADB_SERVER_SOCKET", "ANDROID_ADB_SERVER_PORT", "ANDROID_ADB_SERVER_ADDRESS":
			continue
		}
		env = append(env, pair)
	}
	return append(env, "ANDROID_AVD_HOME="+d.home, "ANDROID_SDK_ROOT="+d.sdk, "ANDROID_HOME="+d.sdk)
}

func (d *Devices) adb(limit time.Duration, args ...string) (string, error) {
	if !filepath.IsAbs(d.sdk) {
		return "", errors.New("SDK 路径无效。")
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	c := exec.CommandContext(ctx, d.binary("platform-tools", "adb"), args...)
	c.WaitDelay = 300 * time.Millisecond
	c.Env = d.commandEnv()
	padProcess(c, false)
	b, err := c.CombinedOutput()
	if ctx.Err() != nil {
		return "", errors.New("ADB 响应超时，请检查模拟器状态。")
	}
	if err != nil {
		return "", fmt.Errorf("ADB 调用失败 %w", err)
	}
	return strings.TrimSpace(string(b)), nil
}

func padSerial(s string) bool {
	n, e := strconv.Atoi(strings.TrimPrefix(s, "emulator-"))
	return e == nil && n >= 1 && n <= 65535 && "emulator-"+strconv.Itoa(n) == s
}
func (d *Devices) avdField(serial, field string) string {
	if !padSerial(serial) {
		return ""
	}
	text, err := d.adb(2*time.Second, "-s", serial, "emu", "avd", field)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r", ""), "\n")
	if len(lines) == 1 || (len(lines) == 2 && lines[1] == "OK") {
		return lines[0]
	}
	return ""
}

// The same AVD ID can also exist under a different ANDROID_AVD_HOME.
// Current emulator consoles expose the absolute content path via "avd path".
func (d *Devices) matchesPath(serial, id string) bool {
	path := d.avdField(serial, "path")
	if !filepath.IsAbs(path) {
		return false
	}
	same := func(want string) bool {
		if runtime.GOOS == "windows" {
			return strings.EqualFold(filepath.Clean(path), filepath.Clean(want))
		}
		return filepath.Clean(path) == filepath.Clean(want)
	}
	if same(d.dir(id)) {
		return true
	}
	resolved, err := filepath.EvalSymlinks(d.dir(id))
	return err == nil && same(resolved)
}

func (d *Devices) matches(serial, id string) bool {
	return d.avdField(serial, "name") == id && d.matchesPath(serial, id)
}

// A guest can be offline while its host-side emulator console is already
// reachable. Track ambiguous routes separately from an unavailable ADB server.
type padRoutes struct {
	byID      map[string][]Device
	available bool
	uncertain bool
}

func (d *Devices) routes(wanted map[string]bool) padRoutes {
	routes := padRoutes{byID: map[string][]Device{}}
	text, err := d.adb(5*time.Second, "devices")
	if err != nil || !strings.Contains(text, "List of devices attached") {
		return routes
	}
	routes.available = true
	type result struct{ id, serial, state string }
	lines := strings.Split(text, "\n")
	results := make(chan result, len(lines))
	pending := 0
	for _, line := range lines {
		row := strings.Fields(line)
		if len(row) < 2 || !padSerial(row[0]) {
			continue
		}
		if row[1] != "device" {
			routes.uncertain = true
			if row[1] != "offline" {
				continue
			}
		}
		pending++
		go func(serial string, online bool) {
			id := d.avdField(serial, "name")
			state := "starting"
			if wanted[id] {
				if !d.matchesPath(serial, id) {
					state = "blocked"
				} else if online {
					if value, e := d.adb(2*time.Second, "-s", serial, "shell", "getprop", "sys.boot_completed"); e == nil && value == "1" {
						state = "running"
					}
				}
			}
			results <- result{id, serial, state}
		}(row[0], row[1] == "device")
	}
	for i := 0; i < pending; i++ {
		r := <-results
		if r.id == "" || r.state == "blocked" {
			routes.uncertain = true
		}
		if wanted[r.id] {
			routes.byID[r.id] = append(routes.byID[r.id], Device{Serial: r.serial, State: r.state})
		}
	}
	return routes
}

func (d *Devices) run(id string) padRun {
	var r padRun
	_ = json.Unmarshal(padRead(filepath.Join(d.dir(id), padRunFile)), &r)
	return r
}
func (d *Devices) busy(id string) bool {
	p := filepath.Join(d.dir(id), "multiinstance.lock")
	if padAbsent(p) {
		return false
	}
	if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
		return true
	}
	f, err := os.OpenFile(p, os.O_RDWR, 0)
	if err != nil {
		return true
	}
	defer f.Close()
	return !padLock(f)
}
func (d *Devices) inspect(records []padRecord) []Device {
	wanted := map[string]bool{}
	for _, r := range records {
		wanted[r.ID] = true
	}
	devices := []Device{}
	if len(records) == 0 {
		return devices
	}
	routes := d.routes(wanted)
	for _, r := range records {
		item := Device{ID: r.ID, Name: r.Name, State: "off", RemoveBlocked: !routes.available || routes.uncertain}
		run := d.run(r.ID)
		matched := routes.byID[r.ID]
		switch {
		case len(matched) > 1:
			item.State = "blocked"
			item.Message = "存在多个同名实例，请先手动关闭多余窗口。"
		case len(matched) == 1:
			item.State = matched[0].State
			if item.State == "blocked" {
				item.Message = "同名模拟器的数据目录不匹配或暂时无法核验。"
			} else {
				item.Serial = matched[0].Serial
			}
		case padAlive(run.PID) || (!run.Failed && run.PID > 0 && time.Since(run.At) < 10*time.Second):
			item.State = "starting"
			if time.Since(run.At) > 3*time.Minute {
				item.State = "blocked"
				item.Message = "模拟器尚未连接 ADB，请查看启动日志。"
			}
		case d.busy(r.ID) || (routes.uncertain && !padAbsent(filepath.Join(d.dir(r.ID), "hardware-qemu.ini.lock"))):
			item.State = "blocked"
			item.Message = "设备数据盘正在使用中。"
		case !routes.available:
			item.State = "blocked"
			item.Message = "ADB 暂时无法确认设备状态，请稍后刷新。"
		case run.Failed:
			item.Message = "上次启动未完成，请查看日志 " + run.Log
		}
		devices = append(devices, item)
	}
	return devices
}

func (d *Devices) List() ([]Device, error) {
	if err := d.validHome(); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(d.home)
	if os.IsNotExist(err) {
		return []Device{}, nil
	}
	if err != nil {
		return nil, err
	}
	var records []padRecord
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".ini")
		if !ok || padNumber(id) == 0 {
			continue
		}
		if r, err := d.record(id); err == nil {
			records = append(records, r)
		}
	}
	sort.Slice(records, func(i, j int) bool { return padNumber(records[i].ID) < padNumber(records[j].ID) })
	return d.inspect(records), nil
}

// StartAll resolves ADB routes once, before launching any new instances. A
// newly booting phone can appear offline until Android has finished loading.
func (d *Devices) StartAll() error {
	return d.mutate(func() error {
		devices, err := d.List()
		if err != nil {
			return err
		}
		var problems []error
		for _, device := range devices {
			if device.State == "blocked" {
				problems = append(problems, fmt.Errorf("%s %s", device.Name, device.Message))
				continue
			}
			if device.State != "off" {
				continue
			}
			if _, e := d.record(device.ID); e != nil {
				problems = append(problems, e)
				continue
			}
			if e := d.start(device.ID); e != nil {
				problems = append(problems, fmt.Errorf("%s %w", device.Name, e))
			}
		}
		return errors.Join(problems...)
	})
}

func (d *Devices) start(id string) error {
	if err := d.checkImage(); err != nil {
		return err
	}
	if d.busy(id) || padAlive(d.run(id).PID) {
		return errors.New("数据盘仍被占用。")
	}
	log, err := os.CreateTemp(d.dir(id), "AndroidPad-*.log")
	if err != nil {
		return err
	}
	defer log.Close()
	c := exec.Command(d.binary("emulator", "emulator"), "-avd", id, "-cores", "4")
	c.Dir = filepath.Join(d.sdk, "emulator")
	c.Env = d.commandEnv()
	c.Stdout = log
	c.Stderr = log
	padProcess(c, true)
	if err := c.Start(); err != nil {
		return fmt.Errorf("无法启动模拟器 %w", err)
	}
	file := filepath.Join(d.dir(id), padRunFile)
	run := padRun{PID: c.Process.Pid, At: time.Now(), Log: log.Name()}
	saveErr := padJSON(file, run)
	done := make(chan error, 1)
	// The emulator is an independent GUI process. Closing this manager must not
	// terminate it. A new manager consults ADB, its PID and the data-disk lock.
	go func() {
		err := c.Wait()
		if active := d.run(id); active.Log == run.Log && active.PID == run.PID {
			run.PID = 0
			run.Failed = err != nil
			_ = padJSON(file, run)
		}
		done <- err
	}()
	if saveErr != nil {
		return fmt.Errorf("模拟器已启动，但无法保存进程信息 %w", saveErr)
	}
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("模拟器启动失败，请查看日志 %s", log.Name())
		}
	case <-time.After(300 * time.Millisecond):
	}
	return nil
}

func (d *Devices) recoverableRemove(id string) error {
	if id == padPrimary {
		return errors.New("不能移除第一台设备。")
	}
	if d.busy(id) || padAlive(d.run(id).PID) {
		return errors.New("设备仍在运行。")
	}
	root := filepath.Join(d.home, "AndroidPad-Recovery")
	if padAbsent(root) {
		if e := os.Mkdir(root, 0700); e != nil {
			return e
		}
	}
	if !padDir(root) {
		return errors.New("设备恢复目录不可用。")
	}
	box, err := os.MkdirTemp(root, id+"-")
	if err != nil {
		return err
	}
	entry := d.entry(id)
	saved := filepath.Join(box, filepath.Base(entry))
	if err := os.Rename(entry, saved); err != nil {
		os.Remove(box)
		return err
	}
	if err := os.Rename(d.dir(id), filepath.Join(box, id+".avd")); err != nil {
		if !padAbsent(entry) || os.Rename(saved, entry) != nil {
			return fmt.Errorf("移除未完成，请检查恢复目录 %s", box)
		}
		os.Remove(box)
		return err
	}
	return nil
}

func (d *Devices) Action(id, action, name string) error {
	if padNumber(id) == 0 {
		return errors.New("无效的设备编号。")
	}
	return d.mutate(func() error {
		r, err := d.record(id)
		if err != nil {
			return err
		}
		switch action {
		case "rename":
			name = strings.TrimSpace(name)
			if !padValidName(name) {
				return errors.New("请输入 1 至 40 个字符的单行设备名。")
			}
			r.Name = name
			return padJSON(filepath.Join(d.dir(id), padMarker), r)
		case "remove":
			if id == padPrimary {
				return errors.New("不能移除第一台设备。")
			}
		case "start", "stop", "play", "chat":
		default:
			return errors.New("未知设备操作。")
		}
		status := d.inspect([]padRecord{r})[0]
		if status.State == "blocked" {
			return errors.New(status.Message)
		}
		if _, err = d.record(id); err != nil {
			return err
		}
		switch action {
		case "start":
			if status.State != "off" {
				return nil
			}
			return d.start(id)
		case "remove":
			if status.RemoveBlocked {
				return errors.New("有模拟器尚未连接或身份无法核实，请稍后再移除。")
			}
			if status.State != "off" {
				return errors.New("移除设备前请先关机。")
			}
			return d.recoverableRemove(id)
		case "stop":
			if status.State == "off" {
				return nil
			}
		default:
			if status.State != "running" {
				return errors.New("请先启动设备并等待 Android 就绪。")
			}
		}
		serial := status.Serial
		if serial == "" || !d.matches(serial, id) {
			return errors.New("设备连接已变化，请刷新后重试。")
		}
		if action == "stop" {
			result, e := d.adb(5*time.Second, "-s", serial, "emu", "kill")
			if e != nil {
				return e
			}
			if !strings.Contains(result, "OK") {
				return errors.New("设备未确认关机请求。")
			}
			return nil
		}
		pkg := "com.android.vending"
		if action == "chat" {
			pkg = "com.openai.chatgpt"
		}
		result, e := d.adb(8*time.Second, "-s", serial, "shell", "am", "start", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER", "-p", pkg)
		if action == "chat" && (e != nil || strings.Contains(result, "Error:")) {
			if !d.matches(serial, id) {
				return errors.New("设备连接已变化。")
			}
			result, e = d.adb(8*time.Second, "-s", serial, "shell", "am", "start", "-a", "android.intent.action.VIEW", "-d", "market://details?id=com.openai.chatgpt", "-p", "com.android.vending")
		}
		if e != nil {
			return e
		}
		if strings.Contains(result, "Error:") || !strings.Contains(result, "Starting:") {
			return errors.New("无法打开应用，请检查 Google Play 状态。")
		}
		return nil
	})
}
