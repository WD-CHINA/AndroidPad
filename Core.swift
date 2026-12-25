import Foundation

enum Destination: String {
    case device, play, chat
    var name: String { switch self { case .device: return "模拟器"; case .play: return "Google Play"; case .chat: return "ChatGPT" } }
}

enum DeviceState: String, Decodable {
    case checking, off, booting = "starting", running, slow, blocked, missing
    var title: String {
        switch self {
        case .checking: return "正在检查"
        case .off: return "已关机"
        case .booting: return "正在启动"
        case .running: return "运行中"
        case .slow: return "设备未响应"
        case .blocked: return "被占用"
        case .missing: return "需要检查"
        }
    }
}

struct Machine: Codable, Equatable {
    let pid: Int32
    let identity: String
    let readOnly: Bool
    let hidden: Bool
    var visibleAndWritable: Bool { !readOnly && !hidden }
}

struct Report: Decodable {
    let id: String
    let name: String
    var state: DeviceState
    var serial = ""
    var host: Machine?
    var message: String?
    var directory: String?
    var log: String?
    var removeBlocked: Bool?
    var imageAPI:String?
    var imageType:String?
    var hasPlay:Bool {imageType != "aosp"}
    var imageSummary:String {
        let system=imageAPI.map{"Android API "+$0} ?? "Android"
        guard let imageType else {return system}
        return system + (imageType == "aosp" ? " · AOSP" : " · Google Play")
    }
    var target: Machine? { host?.visibleAndWritable == true ? host : nil }
    var canClose: Bool { host != nil && !serial.isEmpty }
}

struct SDKPackage: Decodable {
    let key, title: String
    let size: Int64
    let licenseID, licenseText: String
}

struct Snapshot: Decodable {
    let phase, title, detail: String
    let done, total: Int64
    let packages: [SDKPackage]?
    let devices: [Report]?
    let createDevice: Bool
    let removedBox: String?
    let androidTargets: [String]?
}

struct Failure: LocalizedError {
    let errorDescription: String?
    init(_ message: String) { errorDescription = message }
}

// The Go archive owns the session. Neither side retains pointers into the
// other's heap. SDK plans and local executable paths are never request fields.
enum Core {
    struct Fresh:Encodable {
        let android:String
        let play:Bool
        let webView:String
    }

    struct Request: Encodable {
        let action: String
        var id = ""
        var name = ""
        var accepted = false
        var androidTarget: String?
        var fresh:Fresh?
        var host: Machine?
        var targets: [String:Machine]?
        init(_ action: String, id: String = "", name: String = "", accepted: Bool = false,
             host: Machine? = nil, targets: [String:Machine]? = nil, androidTarget: String? = nil, fresh:Fresh? = nil) {
            self.action = action
            self.id = id
            self.name = name
            self.accepted = accepted
            self.androidTarget = androidTarget
            self.fresh=fresh
            self.host = host
            self.targets = targets
        }
    }

    private struct Status: Decodable { let error: String? }
    private static func invoke(_ payload: String, start: Bool) throws -> Snapshot {
        guard let input = strdup(payload) else { throw Failure("内存不足") }
        defer { free(input) }
        guard let output = start ? AndroidPadStart(input) : AndroidPadRequest(input) else {
            throw Failure("管理器未返回结果")
        }
        defer { free(output) }
        let data = Data(bytes: output, count: strlen(output))
        let decoder = JSONDecoder()
        if let error = try decoder.decode(Status.self, from: data).error { throw Failure(error) }
        return try decoder.decode(Snapshot.self, from: data)
    }

    static func start(home: String = NSHomeDirectory()) throws -> Snapshot {
        try invoke(home, start: true)
    }
    static func send(_ request: Request) throws -> Snapshot {
        let data = try JSONEncoder().encode(request)
        return try invoke(String(decoding: data, as: UTF8.self), start: false)
    }
    static func window(_ id: String) throws -> Report {
        guard let device = try send(Request("window", id: id)).devices?.first, device.id == id else {
            throw Failure("无法核对模拟器窗口")
        }
        return device
    }
}
