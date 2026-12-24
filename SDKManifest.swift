import Foundation

enum SDKPart: String, CaseIterable {
    case tools, emulator, image

    var title: String {
        switch self {
        case .tools: return "Android SDK Platform-Tools"
        case .emulator: return "Android Emulator"
        case .image: return "Google Play 系统镜像 · API 36.1"
        }
    }

    var relativePath: String {
        switch self {
        case .tools: return "platform-tools"
        case .emulator: return "emulator"
        case .image: return "system-images/android-36.1/google_apis_playstore/arm64-v8a"
        }
    }
}

struct SDKPackage {
    let part: SDKPart
    let version: String
    let url: URL
    let size: Int64
    let sha1: String
    let licenseID: String
    let licenseText: String
}

enum SDKManifest {
    static func parse(repository: Data, images: Data) throws -> [SDKPackage] {
        let tools = try root(repository, named: "sdk-repository")
        let system = try root(images, named: "sdk-sys-img")
        return try SDKPart.allCases.map { part in
            try package(part, in: part == .image ? system : tools)
        }
    }

    private static func root(_ data: Data, named name: String) throws -> XMLElement {
        // Both Google indexes are UTF-8 and require neither a DTD nor custom entities.
        guard !data.isEmpty, data.count <= 16 * 1024 * 1024,
              let xml = String(data: data, encoding: .utf8), !xml.utf8.contains(0),
              !xml.contains("<!DOCTYPE"), !xml.contains("<!ENTITY"),
              let document = try? XMLDocument(data: data, options: [.nodeLoadExternalEntitiesNever, .nodePreserveWhitespace]),
              document.dtd == nil, let root = document.rootElement(), root.localName == name
        else { throw Failure("Google SDK 目录格式错误，请检查网络后重试。") }
        return root
    }

    private static func package(_ part: SDKPart, in root: XMLElement) throws -> SDKPackage {
        let path = part.relativePath.replacingOccurrences(of: "/", with: ";")
        let candidates = root.elements(forName: "remotePackage").filter {
            $0.attr("path") == path && $0.one("channelRef")?.attr("ref") == "channel-0" &&
                $0.elements(forName: "obsolete").isEmpty
        }
        guard candidates.count == 1, let item = candidates.first,
              let revision = item.one("revision"), let version = version(revision),
              let licenseID = item.one("uses-license")?.attr("ref"),
              licenseID.range(of: #"^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$"#, options: .regularExpression) != nil,
              let archives = item.one("archives") else {
            throw Failure("未找到唯一有效的稳定版组件「\(part.title)」。")
        }
        let licenses = root.elements(forName: "license").filter { $0.attr("id") == licenseID }
        guard licenses.count == 1, let licenseText = licenses.first?.stringValue,
              !licenseText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            throw Failure("无法获取「\(part.title)」的许可协议。")
        }
        let matches = archives.elements(forName: "archive").filter { archive in
            let os = archive.value("host-os")
            let arch = archive.value("host-arch")
            let genericOS = archive.elements(forName: "host-os").isEmpty
            let genericArch = archive.elements(forName: "host-arch").isEmpty
            switch part {
            case .tools: return os == "macosx" && (genericArch || arch == "aarch64")
            case .emulator: return os == "macosx" && arch == "aarch64"
            case .image: return (genericOS || os == "macosx") && (genericArch || arch == "aarch64")
            }
        }
        // Read the full archive only. Patches can also contain a size, checksum and URL.
        guard matches.count == 1, let complete = matches.first?.one("complete"),
              let bytes = complete.value("size"), bytes.utf8.allSatisfy({ (48...57).contains($0) }),
              let size = Int64(bytes), size > 0, size < 32 * 1024 * 1024 * 1024,
              complete.one("checksum")?.attr("type")?.lowercased() == "sha1",
              let hash = complete.value("checksum"), hash.utf8.count == 40,
              hash.allSatisfy({ $0.isASCII && $0.isHexDigit }),
              let name = complete.value("url"), let url = archiveURL(name, for: part) else {
            throw Failure("「\(part.title)」的下载地址、平台或校验信息无效。")
        }
        return SDKPackage(part: part, version: version, url: url, size: size,
                          sha1: hash.lowercased(), licenseID: licenseID, licenseText: licenseText)
    }

    private static func version(_ revision: XMLElement) -> String? {
        guard revision.elements(forName: "preview").isEmpty else { return nil }
        var parts: [String] = []
        for (index, key) in ["major", "minor", "micro"].enumerated() {
            if revision.elements(forName: key).isEmpty { continue }
            guard index == parts.count, let value = revision.value(key),
                  value.utf8.allSatisfy({ (48...57).contains($0) }), UInt32(value) != nil else { return nil }
            parts.append(value)
        }
        return parts.isEmpty ? nil : parts.joined(separator: ".")
    }

    private static func archiveURL(_ file: String, for part: SDKPart) -> URL? {
        // Accept a single known ZIP filename, never a path or URL supplied by XML.
        let pattern: String
        switch part {
        case .tools: pattern = #"^platform-tools_r[0-9.]+-darwin\.zip$"#
        case .emulator: pattern = #"^emulator[-_]darwin_aarch64-[0-9]+\.zip$"#
        case .image: pattern = #"^arm64-v8a-36\.1_r[0-9]+\.zip$"#
        }
        guard file.utf8.count < 192, !file.contains(".."),
              file.range(of: pattern, options: .regularExpression) != nil else { return nil }
        let directory = part == .image ? "sys-img/google_apis_playstore/" : ""
        return URL(string: "https://dl.google.com/android/repository/" + directory + file)
    }
}

private extension XMLElement {
    func attr(_ key: String) -> String? { attribute(forName: key)?.stringValue }
    func one(_ key: String) -> XMLElement? {
        let matches = elements(forName: key)
        return matches.count == 1 ? matches.first : nil
    }
    func value(_ key: String) -> String? {
        one(key)?.stringValue?.trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
