package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	macPrimary   = "Medium_Phone_API_36.1"
	macOwnerFile = ".androidpad-owner"
	macOwner     = "local.androidpad.mediumphone"
)

// The 2.x macOS launcher bound extra devices to their original directory's
// inode. A cloned marker, even in a directory with the same name, is invalid.
// APFS can assign a new device number when remounting the same volume.
func (d *Devices) macMarker(id, dir string) ([]byte, error) {
	dev, ino, ok := macIdentity(dir, true)
	root, _, valid := macIdentity(d.home, true)
	if !ok || !valid || dev != root {
		return nil, errors.New("设备目录标识无效。")
	}
	return []byte(fmt.Sprintf("%s\n%s\n%d-%d\n", macOwner, id, dev, ino)), nil
}

func (d *Devices) validMacMarker(id, dir string) bool {
	path := filepath.Join(dir, macOwnerFile)
	if !macOwned(path, false) {
		return false
	}
	dev, ino, ok := macIdentity(dir, true)
	root, _, valid := macIdentity(d.home, true)
	if !ok || !valid || dev != root {
		return false
	}
	body := string(ReadSmallFile(path))
	prefix := macOwner + "\n" + id + "\n"
	suffix := "-" + strconv.FormatUint(ino, 10) + "\n"
	saved := strings.TrimSuffix(strings.TrimPrefix(body, prefix), suffix)
	_, err := strconv.ParseInt(saved, 10, 32)
	return err == nil && body == prefix+saved+suffix
}

// No writes during discovery. Legacy installations don't have a JSON label.
// Only a rename creates that file; it never confers ownership.
func (d *Devices) macRecord(id, dir string, entry, cfg map[string]string) (padRecord, error) {
	invalid := fmt.Errorf("%s 的登记路径、设备标记或配置不匹配，原有数据已保留。", id)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir || !macOwned(dir, true) || !macOwned(d.entry(id), false) ||
		!macOwned(filepath.Join(dir, "config.ini"), false) || entry["path"] != dir || cfg["AvdId"] != id {
		return padRecord{}, invalid
	}
	name := "安卓 " + strconv.Itoa(d.number(id))
	if id != d.primary() {
		if entry["path.rel"] != "avd/"+filepath.Base(dir) || !d.validMacMarker(id, dir) {
			return padRecord{}, invalid
		}
		if title := cfg["avd.ini.displayname"]; padValidName(title) {
			name = title
		}
	}
	label := filepath.Join(dir, padMarker)
	if padAbsent(label) {
		return padRecord{padOwner, id, d.abi, name}, nil
	}
	var r padRecord
	if !macOwned(label, false) || json.Unmarshal(ReadSmallFile(label), &r) != nil ||
		r.Owner != padOwner || r.ID != id || r.ABI != d.abi || !padValidName(r.Name) {
		return padRecord{}, invalid
	}
	return r, nil
}

// Don't re-register over a partially restored Studio AVD. Both historical
// names are reserved, as are custom directories containing the primary ID.
func (d *Devices) checkReservedPrimary() error {
	reserved := []string{d.defaultDir(macPrimary), filepath.Join(d.home, macPrimary+".avd")}
	for _, dir := range reserved {
		if !padAbsent(dir) {
			return fmt.Errorf("已有 %s，但缺少主设备登记文件。请先在 Android Studio 中恢复原设备。", filepath.Base(dir))
		}
	}
	files, err := os.ReadDir(d.home)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, file := range files {
		path := filepath.Join(d.home, file.Name())
		switch filepath.Ext(path) {
		case ".avd":
			if macOwned(path, true) && padIni(filepath.Join(path, "config.ini"))["AvdId"] == macPrimary {
				return fmt.Errorf("在 %s 中找到了同名设备。请先恢复原设备登记。", file.Name())
			}
		case ".ini":
			other := padIni(path)
			for _, dir := range reserved {
				if other["path"] == dir || other["path.rel"] == "avd/"+filepath.Base(dir) {
					return fmt.Errorf("已有设备登记 %s 使用了预留目录。请先检查设备路径。", file.Name())
				}
			}
		}
	}
	return nil
}

func (d *Devices) macRemovalLock(id string) (*os.File, error) {
	if _, err := d.record(d.primary()); err != nil || d.dir(id) == d.dir(d.primary()) {
		return nil, errors.New("无法确认原设备的数据目录，已取消操作。")
	}
	path := filepath.Join(d.dir(id), "multiinstance.lock")
	if padAbsent(path) {
		return nil, nil
	}
	if !macOwned(path, false) {
		return nil, errors.New("设备锁异常，已取消操作。")
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	current, statErr := os.Lstat(path)
	opened, openErr := f.Stat()
	if statErr != nil || openErr != nil || !os.SameFile(current, opened) || !TryLock(f) {
		f.Close()
		return nil, errors.New("设备仍在使用中，请先关机。")
	}
	return f, nil
}
