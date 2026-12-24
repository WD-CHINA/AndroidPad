import Foundation
import Darwin

/// The original phone is always available to the launcher. All additional phones
/// need both a matching registration and our marker in their own data directory.
struct Catalog {
    private let fm = FileManager.default
    private let base: URL
    private let homeURL: URL
    private let prefix = "AndroidPad_"
    private let marker = ".androidpad-owner"
    private let systemImage = "system-images/android-36.1/google_apis_playstore/arm64-v8a/"

    init(home: String = NSHomeDirectory()) {
        homeURL = URL(fileURLWithPath: home, isDirectory: true).resolvingSymlinksInPath()
        base = homeURL.appendingPathComponent(".android/avd", isDirectory: true)
    }

    private func registration(_ id: String) -> URL { base.appendingPathComponent(id + ".ini") }
    private func folder(_ id: String) -> URL { base.appendingPathComponent(id + ".avd", isDirectory: true) }

    private func number(_ id: String) -> Int? {
        guard let n = Int(id.dropFirst(prefix.count)), n >= 2, id == prefix + String(n) else { return nil }
        return n
    }

    // lstat sees broken links too. Never interpret them as an available name.
    private func absent(_ url: URL) -> Bool {
        var info = stat()
        return lstat(url.path, &info) != 0 && errno == ENOENT
    }

    private func identity(_ url: URL, directory: Bool = false) -> String? {
        var info = stat()
        guard lstat(url.path, &info) == 0, info.st_uid == getuid(),
              info.st_mode & S_IFMT == (directory ? S_IFDIR : S_IFREG),
              directory || info.st_nlink == 1 else { return nil }
        return "\(info.st_dev)-\(info.st_ino)"
    }

    private var validBase: Bool {
        base.resolvingSymlinksInPath().path == base.path && identity(base, directory: true) != nil
    }

    private func read(_ url: URL) -> String? {
        guard identity(url) != nil else { return nil }
        return try? String(contentsOf: url, encoding: .utf8)
    }

    private func ini(_ url: URL) -> [String:String] {
        var result = [String:String]()
        for line in (read(url) ?? "").split(whereSeparator: { $0.isNewline }) {
            let parts = line.split(separator: "=", maxSplits: 1, omittingEmptySubsequences: false)
            if parts.count == 2 {
                let key = parts[0].trimmingCharacters(in: .whitespaces)
                guard result[key] == nil else { return [:] }
                result[key] = parts[1].trimmingCharacters(in: .whitespaces)
            }
        }
        return result
    }

    private func owner(_ id: String, _ identity: String) -> String {
        "local.androidpad.mediumphone\n\(id)\n\(identity)\n"
    }

    // APFS can assign a different volume number after a restart. Check the
    // directory inode on the same volume as the AVD root, even after a remount.
    private func validMarker(_ dir: URL, _ id: String) -> Bool {
        guard let key = identity(dir, directory: true), let root = identity(base, directory: true),
              let current = key.lastIndex(of: "-"), root.hasPrefix(key[...current]),
              let data = read(dir.appendingPathComponent(marker)),
              let saved = data.split(separator: "\n").last, let sep = saved.lastIndex(of: "-"),
              Int32(saved[..<sep]) != nil, saved[sep...] == key[current...] else { return false }
        return data == owner(id, String(saved))
    }

    private func managed(_ id: String) -> Bool {
        guard number(id) != nil, validBase else { return false }
        let dir = folder(id)
        guard validMarker(dir, id),
              ini(dir.appendingPathComponent("config.ini"))["AvdId"] == id else { return false }
        let entry = ini(registration(id))
        return entry["path"] == dir.path && entry["path.rel"] == "avd/" + dir.lastPathComponent
    }

    func list() -> [String] {
        guard validBase, let files = try? fm.contentsOfDirectory(atPath: base.path) else { return [Engine.name] }
        let ids = files.filter { $0.hasSuffix(".ini") }.map { String($0.dropLast(4)) }.filter(managed)
        return [Engine.name] + ids.sorted { (number($0) ?? 0) < (number($1) ?? 0) }
    }

    private var primaryFolder: URL { folder("Medium_Phone") }

    /// Check each component separately. A dangling link is a conflict even if
    /// the SDK and the rest of the directory tree have never been installed.
    private func checkBase(create: Bool) throws -> Bool {
        for dir in [base.deletingLastPathComponent(), base] {
            if absent(dir) {
                guard create else { return false }
                guard mkdir(dir.path, 0o700) == 0 || errno == EEXIST else {
                    throw Failure("无法创建设备目录 \(dir.lastPathComponent)，请检查文件夹权限。")
                }
            }
            guard identity(dir, directory: true) != nil else {
                throw Failure("设备目录 \(dir.lastPathComponent) 不可用，请检查权限或符号链接。")
            }
        }
        return true
    }

    /// A valid existing AVD needs no SDK installation check and no ownership
    /// marker. Its data directory may have a name chosen by Android Studio.
    func primaryExists() throws -> Bool {
        guard try checkBase(create: false) else { return false }
        let entry = registration(Engine.name)
        if !absent(entry) {
            guard let path = ini(entry)["path"], path.hasPrefix("/") else {
                throw Failure("无法读取 \(entry.lastPathComponent) 的设备路径，请在 Android Studio 中检查现有设备。")
            }
            let dir = URL(fileURLWithPath: path, isDirectory: true)
            guard dir.resolvingSymlinksInPath().path == dir.path, identity(dir, directory: true) != nil,
                  ini(dir.appendingPathComponent("config.ini"))["AvdId"] == Engine.name else {
                throw Failure("现有设备的目录或配置与 \(Engine.name) 不匹配。请检查登记路径和 config.ini，原有数据已保留。")
            }
            return true
        }

        // Studio may name the data directory after the hardware profile or the
        // full AVD ID. Never register a new device over a partially restored one.
        let reserved = [primaryFolder, folder(Engine.name)]
        for dir in reserved where !absent(dir) {
            throw Failure("已有 \(dir.lastPathComponent)，但缺少对应的登记文件。请先在 Android Studio 中恢复原设备。")
        }
        guard let files = try? fm.contentsOfDirectory(atPath: base.path) else {
            throw Failure("无法读取虚拟机目录，请检查 ~/.android/avd 的访问权限。")
        }
        for file in files {
            let url = base.appendingPathComponent(file)
            if file.hasSuffix(".avd"), identity(url, directory: true) != nil,
               ini(url.appendingPathComponent("config.ini"))["AvdId"] == Engine.name {
                throw Failure("在 \(file) 中找到了同名设备。请先在 Android Studio 中恢复已有设备的登记。")
            }
            if file.hasSuffix(".ini") {
                let existing = ini(url)
                if reserved.contains(where: {
                    existing["path"] == $0.path || existing["path.rel"] == "avd/" + $0.lastPathComponent
                }) {
                    throw Failure("已有设备登记 \(file) 使用了预留目录。请先在 Android Studio 中检查设备路径。")
                }
            }
        }
        return false
    }

    private func checkImage() throws {
        let image = homeURL.appendingPathComponent("Library/Android/sdk/" + systemImage + "system.img")
        var info = stat()
        guard lstat(image.path, &info) == 0, info.st_mode & S_IFMT == S_IFREG,
              fm.isReadableFile(atPath: image.path) else {
            throw Failure("未找到 API 36.1 ARM64 Google Play 系统镜像，请先安装到 ~/Library/Android/sdk。")
        }
    }

    // These are also the only settings inherited by additional devices. Disk
    // paths, snapshots, account data and unique identifiers are never copied.
    private var defaults: [String:String] {
        [
            "PlayStore.enabled": "true", "abi.type": "arm64-v8a", "disk.dataPartition.size": "6G",
            "hw.accelerometer": "yes", "hw.arc": "false", "hw.audioInput": "yes", "hw.battery": "yes",
            "hw.camera.back": "virtualscene", "hw.camera.front": "emulated", "hw.cpu.arch": "arm64",
            "hw.dPad": "no", "hw.device.manufacturer": "Generic", "hw.device.name": "medium_phone",
            "hw.gps": "yes", "hw.gpu.enabled": "yes", "hw.gpu.mode": "auto", "hw.gyroscope": "yes",
            "hw.initialOrientation": "portrait", "hw.keyboard": "yes", "hw.lcd.density": "420",
            "hw.lcd.height": "2400", "hw.lcd.width": "1080", "hw.mainKeys": "no", "hw.ramSize": "2048",
            "hw.sdCard": "yes", "hw.sensors.light": "yes", "hw.sensors.magnetic_field": "yes",
            "hw.sensors.orientation": "yes", "hw.sensors.pressure": "yes", "hw.sensors.proximity": "yes",
            "hw.trackBall": "no", "image.sysdir.1": systemImage, "runtime.network.latency": "none",
            "runtime.network.speed": "full", "sdcard.size": "512M", "showDeviceFrame": "yes",
            "skin.dynamic": "yes", "tag.display": "Google Play", "tag.displaynames": "Google Play",
            "tag.id": "google_apis_playstore", "tag.ids": "google_apis_playstore",
            "target": "android-36.1", "vm.heapSize": "336"
        ]
    }

    @discardableResult
    func ensurePrimary() throws -> Bool {
        guard try !primaryExists() else { return false }
        try checkImage()
        _ = try checkBase(create: true)
        guard try !primaryExists() else { return false }
        try publish(Engine.name, at: primaryFolder, title: "Medium Phone API 36.1", settings: defaults)
        return true
    }

    private func template() throws -> [String:String] {
        guard try primaryExists(), let path = ini(registration(Engine.name))["path"] else {
            throw Failure("无法读取原设备的配置。")
        }
        let config = ini(URL(fileURLWithPath: path, isDirectory: true).appendingPathComponent("config.ini"))
        guard config["AvdId"] == Engine.name, config["abi.type"] == "arm64-v8a",
              config["tag.id"] == "google_apis_playstore", config["PlayStore.enabled"] == "true",
              config["image.sysdir.1"] == systemImage, config["target"] == "android-36.1"
        else { throw Failure("请检查原设备配置和本机的 API 36.1 ARM64 Google Play 镜像。") }
        try checkImage()
        let allowed = defaults
        return config.filter { allowed[$0.key] != nil }
    }

    func create(label: String) throws -> String {
        let title = label.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !title.isEmpty, title.count <= 40,
              title.rangeOfCharacter(from: CharacterSet.controlCharacters.union(.newlines)) == nil
        else { throw Failure("请输入 1 至 40 个字符的单行设备名称。") }
        let config = try template()
        var next = 2
        while !absent(folder(prefix + String(next))) || !absent(registration(prefix + String(next))) {
            next += 1
            if next > 9999 { throw Failure("无法分配设备编号，请检查设备目录。") }
        }
        let id = prefix + String(next)
        try publish(id, at: folder(id), title: title, settings: config)
        return id
    }

    private func publish(_ id: String, at dir: URL, title: String, settings: [String:String]) throws {
        var config = settings
        config["AvdId"] = id
        config["avd.ini.displayname"] = title
        config["avd.ini.encoding"] = "UTF-8"
        config["hw.cpu.ncore"] = "4"
        config["fastboot.forceFastBoot"] = "yes"
        config["fastboot.forceColdBoot"] = "no"
        if let w = Int(config["hw.lcd.width"] ?? ""), let h = Int(config["hw.lcd.height"] ?? "") {
            config["skin.name"] = "\(w)x\(h)"
            config["skin.path"] = "\(w)x\(h)"
        }
        let text = config.keys.sorted().map { $0 + "=" + config[$0]! + "\n" }.joined()
        let entry = "avd.ini.encoding=UTF-8\npath=\(dir.path)\npath.rel=avd/\(dir.lastPathComponent)\ntarget=android-36.1\n"
        // Publish the .ini last. Never overwrite a registration made by another launcher.
        guard mkdir(dir.path, 0o700) == 0, let key = identity(dir, directory: true)
        else { throw Failure("无法新建设备目录，请检查权限并重试。") }
        var created = [URL]()
        func write(_ content: String, named name: String) throws {
            let url = dir.appendingPathComponent(name)
            try Data(content.utf8).write(to: url, options: .withoutOverwriting)
            created.append(url)
        }
        do {
            try write(text, named: "config.ini")
            if id != Engine.name { try write(owner(id, key), named: marker) }
            try Data(entry.utf8).write(to: registration(id), options: .withoutOverwriting)
        } catch {
            if identity(dir, directory: true) == key {
                for file in created { unlink(file.path) }
                rmdir(dir.path)
            }
            throw Failure("无法保存设备配置，请检查同名登记文件及目录写入权限。")
        }
    }

    func canRemove(_ id: String) -> Bool { managed(id) }

    func remove(_ id: String) throws {
        guard managed(id) else { throw Failure("只能移除由此启动台创建且配置完整的设备。") }
        let dir = folder(id), entry = registration(id)
        guard let original = ini(registration(Engine.name))["path"],
              URL(fileURLWithPath: original).resolvingSymlinksInPath().path != dir.path
        else { throw Failure("无法确认原设备的数据目录，已取消操作。") }

        // Respect the emulator's POSIX shared and exclusive locks, including other launchers.
        let lock = dir.appendingPathComponent("multiinstance.lock")
        var fd: Int32 = -1
        defer { if fd >= 0 { close(fd) } }
        if !absent(lock) {
            guard identity(lock) != nil else { throw Failure("设备锁异常，已取消操作。") }
            fd = open(lock.path, O_RDWR | O_NOFOLLOW)
            guard fd >= 0, flock(fd, LOCK_EX | LOCK_NB) == 0 else { throw Failure("设备仍在使用中，请先关机。") }
        }
        guard managed(id) else { throw Failure("设备配置已变化，请刷新后重试。") }
        let box = base.appendingPathComponent(id + "-" + UUID().uuidString, isDirectory: true)
        try fm.createDirectory(at: box, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
        let savedEntry = box.appendingPathComponent(entry.lastPathComponent)
        let savedDir = box.appendingPathComponent(dir.lastPathComponent)
        do {
            try fm.moveItem(at: entry, to: savedEntry)
            try fm.moveItem(at: dir, to: savedDir)
            try fm.trashItem(at: box, resultingItemURL: nil)
        } catch {
            if !absent(savedDir) { try? fm.moveItem(at: savedDir, to: dir) }
            if !absent(savedEntry) { try? fm.moveItem(at: savedEntry, to: entry) }
            if rmdir(box.path) != 0 { throw Failure("移动未完成，请检查恢复目录 " + box.path) }
            throw error
        }
    }
}
