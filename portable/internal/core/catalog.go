package core

import (
	"errors"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Build a clean AVD on every platform. Only hardware and image properties
// in this allowlist may be inherited from the old Mac device. Never copy
// account data, identifiers, snapshots or references to existing disks.
func (d *Devices) settings(id, name string) ([]byte, error) {
	return d.settingsForTarget(id, name, androidTarget)
}

func (d *Devices) settingsForTarget(id, name, target string) ([]byte, error) {
	return d.imageSettings(id, name, target, true)
}

func (d *Devices) imageSettings(id, name, target string, inherit bool) ([]byte, error) {
	arch := d.abi
	if arch == "arm64-v8a" {
		arch = "arm64"
	}
	api, tag, display, image := d.targetImage(target)
	cfg := map[string]string{
		"PlayStore.enabled": strconv.FormatBool(tag == playTag), "abi.type": d.abi, "disk.dataPartition.size": "6G",
		"hw.accelerometer": "yes", "hw.arc": "false", "hw.audioInput": "yes", "hw.battery": "yes",
		"hw.camera.back": "virtualscene", "hw.camera.front": "emulated", "hw.cpu.arch": arch,
		"hw.dPad": "no", "hw.device.manufacturer": "Generic", "hw.device.name": "medium_phone",
		"hw.gps": "yes", "hw.gpu.enabled": "yes", "hw.gpu.mode": "auto", "hw.gyroscope": "yes",
		"hw.initialOrientation": "portrait", "hw.keyboard": "yes", "hw.lcd.density": "420",
		"hw.lcd.height": "2400", "hw.lcd.width": "1080", "hw.mainKeys": "no", "hw.ramSize": "2048",
		"hw.sdCard": "yes", "hw.sensors.light": "yes", "hw.sensors.magnetic_field": "yes",
		"hw.sensors.orientation": "yes", "hw.sensors.pressure": "yes", "hw.sensors.proximity": "yes",
		"hw.trackBall": "no", "image.sysdir.1": image, "runtime.network.latency": "none",
		"runtime.network.speed": "full", "sdcard.size": "512M", "showDeviceFrame": "yes",
		"skin.dynamic": "yes", "tag.display": display, "tag.displaynames": display,
		"tag.id": tag, "tag.ids": tag,
		"target": api, "vm.heapSize": "336",
	}
	if inherit && d.mac && id != d.primary() && target == androidTarget {
		original := padIni(filepath.Join(d.dir(d.primary()), "config.ini"))
		if original["AvdId"] != d.primary() {
			return nil, errors.New("无法核对主设备配置，已保留原有数据。")
		}
		for _, k := range []string{"abi.type", "tag.id", "PlayStore.enabled", "image.sysdir.1", "target"} {
			if original[k] != cfg[k] {
				return nil, errors.New("请检查原设备配置和 API 36.1 Google Play 镜像。")
			}
		}
		for key := range cfg {
			if value := original[key]; value != "" && !strings.ContainsAny(value, "\x00\r\n") {
				cfg[key] = value
			}
		}
	}
	if d.mac && id == d.primary() {
		name = "Medium Phone API 36.1"
	}
	cfg["AvdId"] = id
	cfg["avd.ini.displayname"] = name
	cfg["avd.ini.encoding"] = "UTF-8"
	cfg["hw.cpu.ncore"] = "4"
	cfg["fastboot.forceColdBoot"] = "no"
	cfg["fastboot.forceFastBoot"] = "yes"
	w, ew := strconv.Atoi(cfg["hw.lcd.width"])
	h, eh := strconv.Atoi(cfg["hw.lcd.height"])
	if ew != nil || eh != nil || w <= 0 || h <= 0 {
		return nil, errors.New("请检查原设备的屏幕尺寸。")
	}
	size := strconv.Itoa(w) + "x" + strconv.Itoa(h)
	cfg["skin.name"], cfg["skin.path"] = size, size

	keys := make([]string, 0, len(cfg))
	for k := range cfg {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out strings.Builder
	for _, k := range keys {
		out.WriteString(k + "=" + cfg[k] + "\n")
	}
	return []byte(out.String()), nil
}
