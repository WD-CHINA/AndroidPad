package core

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

const (
	chatPackage = "com.openai.chatgpt"
	playPackage = "com.android.vending"
)

var chatActivity = regexp.MustCompile(`^com\.openai\.chatgpt/\.?[A-Za-z_][A-Za-z0-9_.]*$`)

// Some Play images can resolve the launcher activity but reject an implicit
// MAIN intent restricted to the package. Use the verified component instead.
// A failed launch, timeout or incomplete package query is not proof of absence.
func (d *Devices) chatIntent(serial string, main []string) ([]string, error) {
	query := append([]string{"-s", serial, "shell", "cmd", "package", "resolve-activity", "--brief"}, main...)
	resolved, err := d.adb(6*time.Second, append(query, "-p", chatPackage)...)
	if err == nil {
		lines := strings.Split(resolved, "\n")
		if component := strings.TrimSpace(lines[len(lines)-1]); chatActivity.MatchString(component) {
			return append(main, "-n", component), nil
		}
	}
	installed := func(pkg string) bool {
		result, e := d.adb(6*time.Second, "-s", serial, "shell", "pm", "path", pkg)
		return e == nil && strings.HasPrefix(result, "package:")
	}
	if installed(chatPackage) {
		return append(main, "-n", chatPackage+"/.MainActivity"), nil
	}
	listed, e := d.adb(6*time.Second, "-s", serial, "shell", "pm", "list", "packages", chatPackage)
	if e != nil || listed != "" || !installed(playPackage) {
		return nil, errors.New("无法确认 ChatGPT 或 Google Play 的安装状态，请等 Android 就绪后重试。")
	}
	return []string{"-a", "android.intent.action.VIEW", "-d", "market://details?id=" + chatPackage, "-p", playPackage}, nil
}

func (d *Devices) openShortcut(serial, action string, verify func() bool) error {
	main := []string{"-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER"}
	intent := append(main, "-p", playPackage)
	if action == "chat" {
		var err error
		intent, err = d.chatIntent(serial, main)
		if err != nil {
			return err
		}
		// The device may have been restarted while querying the package manager.
		if !verify() {
			return errors.New("设备连接已变化，请刷新后重试。")
		}
	}
	args := append([]string{"-s", serial, "shell", "am", "start", "-f", "0x10200000"}, intent...)
	result, err := d.adb(12*time.Second, args...)
	if err != nil {
		return err
	}
	if strings.Contains(result, "Error:") || !strings.Contains(result, "Starting:") {
		return errors.New("无法打开应用，请检查 Android 状态。")
	}
	return nil
}
