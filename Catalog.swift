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

    private func template() throws -> [String:String] {
        guard validBase, let path = ini(registration(Engine.name))["path"] else {
            throw Failure("无法读取原设备的配置。")
        }
        let dir = URL(fileURLWithPath: path, isDirectory: true)
        let config = ini(dir.appendingPathComponent("config.ini"))
        guard dir.deletingLastPathComponent().path == base.path,
              identity(dir, directory: true) != nil,
              config["AvdId"] == Engine.name, config["abi.type"] == "arm64-v8a",
              config["tag.id"] == "google_apis_playstore", config["PlayStore.enabled"] == "true",
              config["image.sysdir.1"] == systemImage, config["target"] == "android-36.1",
              fm.isReadableFile(atPath: homeURL.appendingPathComponent("Library/Android/sdk/" + systemImage + "system.img").path)
        else { throw Failure("请检查原设备配置和本机的 API 36.1 ARM64 Google Play 镜像。") }

        // No userdata, snapshots, device IDs, external storage paths, or host-specific options.
        let allowed: Set<String> = [
            "PlayStore.enabled", "abi.type", "disk.dataPartition.size", "hw.accelerometer", "hw.arc",
            "hw.audioInput", "hw.battery", "hw.camera.back", "hw.camera.front", "hw.cpu.arch",
            "hw.dPad", "hw.device.manufacturer", "hw.device.name", "hw.gps", "hw.gpu.enabled",
            "hw.gpu.mode", "hw.gyroscope", "hw.initialOrientation", "hw.keyboard", "hw.lcd.density",
            "hw.lcd.height", "hw.lcd.width", "hw.mainKeys", "hw.ramSize", "hw.sdCard",
            "hw.sensors.light", "hw.sensors.magnetic_field", "hw.sensors.orientation",
            "hw.sensors.pressure", "hw.sensors.proximity", "hw.trackBall", "image.sysdir.1",
            "runtime.network.latency", "runtime.network.speed", "sdcard.size", "showDeviceFrame",
            "skin.dynamic", "tag.display", "tag.displaynames", "tag.id", "tag.ids", "target", "vm.heapSize"
        ]
        return config.filter { allowed.contains($0.key) }
    }

    func create(label: String) throws -> String {
        let title = label.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !title.isEmpty, title.count <= 40,
              title.rangeOfCharacter(from: CharacterSet.controlCharacters.union(.newlines)) == nil
        else { throw Failure("请输入 1 至 40 个字符的单行设备名称。") }
        var config = try template()
        var next = 2
        while !absent(folder(prefix + String(next))) || !absent(registration(prefix + String(next))) {
            next += 1
            if next > 9999 { throw Failure("无法分配设备编号，请检查设备目录。") }
        }
        let id = prefix + String(next), dir = folder(id)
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
        do {
            try Data(text.utf8).write(to: dir.appendingPathComponent("config.ini"), options: .withoutOverwriting)
            try Data(owner(id, key).utf8).write(to: dir.appendingPathComponent(marker), options: .withoutOverwriting)
            try Data(entry.utf8).write(to: registration(id), options: .withoutOverwriting)
        } catch {
            if identity(dir, directory: true) == key {
                for file in ["config.ini", marker] { unlink(dir.appendingPathComponent(file).path) }
                rmdir(dir.path)
            }
            throw error
        }
        return id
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
