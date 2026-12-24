import Foundation
import Darwin

enum Destination: String {
    case device, play, chat
    var name: String { switch self { case .device: return "模拟器"; case .play: return "Google Play"; case .chat: return "ChatGPT" } }
}
enum State: String {
    case checking, off, booting, running, slow, blocked, missing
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
struct Machine: Equatable {
    let pid: Int32
    let readOnly: Bool
    let hidden: Bool
    let owned: Bool
    let identity: String
    var visibleAndWritable: Bool { owned && !readOnly && !hidden }
}
struct Report {
    var state: State = .checking
    var owners: [Machine] = []
    var serial: String?
    var message: String = ""
    var target: Machine? { owners.first(where: { $0.visibleAndWritable }) }
    var canClose: Bool { owners.count == 1 && owners[0].owned }
}
struct Failure: LocalizedError {
    let errorDescription: String?
    init(_ message: String) { errorDescription = message }
}
struct CmdResult {
    let output: String
    let success: Bool
}
final class Bytes: @unchecked Sendable {
    var data = Data()
}
enum Shell {
    // Commands are always fixed executables with separate arguments. No shell parsing.
    static func run(_ executable: String, _ args: [String], seconds: Double = 3) -> CmdResult {
        let command = Process(), pipe = Pipe(), finished = DispatchSemaphore(value: 0)
        let readDone = DispatchSemaphore(value: 0), capture = Bytes()
        command.executableURL = URL(fileURLWithPath: executable)
        command.arguments = args
        command.standardInput = FileHandle.nullDevice
        command.standardError = FileHandle.nullDevice
        command.standardOutput = pipe
        command.terminationHandler = { _ in finished.signal() }
        do { try command.run() } catch { return CmdResult(output: "",success:false) }
        DispatchQueue.global(qos:.utility).async {
            capture.data = pipe.fileHandleForReading.readDataToEndOfFile()
            readDone.signal()
        }
        if finished.wait(timeout:.now() + seconds) == .timedOut {
            if command.isRunning { command.terminate() }
            if finished.wait(timeout:.now() + 0.3) == .timedOut && command.isRunning {
                // Only time out our own short-lived diagnostic command.
                Darwin.kill(command.processIdentifier,SIGKILL)
            }
            return CmdResult(output:"",success:false)
        }
        guard readDone.wait(timeout:.now() + 0.6) == .success else { return CmdResult(output:"",success:false) }
        return CmdResult(output: String(decoding:capture.data,as:UTF8.self).trimmingCharacters(in:.whitespacesAndNewlines), success:command.terminationStatus == 0)
    }
}

final class Engine {
    static let name = "Medium_Phone_API_36.1"
    let id: String
    let home: String
    let root: String
    let emulator: String
    let adb: String
    let disk: String
    var child: Process?
    var launchedAt: Date?
    var notReadySince: Date?
    var lastLog: URL?
    init(id: String = Engine.name, home: String = NSHomeDirectory()) {
        self.id=id
        self.home=home
        let sdk=home + "/Library/Android/sdk"
        root=sdk
        emulator=sdk + "/emulator/emulator"
        let systemADB="/opt/homebrew/bin/adb"
        adb=FileManager.default.isExecutableFile(atPath:sdk+"/platform-tools/adb") ? sdk+"/platform-tools/adb" : systemADB
        let base=home+"/.android/avd"
        let ini=(try? String(contentsOfFile:base+"/"+id+".ini",encoding:.utf8)) ?? ""
        let line=ini.split(separator:"\n").first { $0.hasPrefix("path=") }
        disk=line.map {String($0.dropFirst(5)).trimmingCharacters(in:.whitespacesAndNewlines)} ?? base+"/"+(id == Self.name ? "Medium_Phone" : id)+".avd"
    }

    func check() -> String? {
        let fm=FileManager.default
        if !fm.isExecutableFile(atPath:emulator) { return "未找到 Android Emulator，请检查 Android Studio 的 SDK 设置。" }
        if !fm.isExecutableFile(atPath:adb) { return "未找到 ADB，请在 Android Studio 中安装 Platform-Tools。" }
        if id != Self.name {
            let base=URL(fileURLWithPath:home).appendingPathComponent(".android/avd")
            guard disk == base.appendingPathComponent(id+".avd").path, fm.fileExists(atPath:base.appendingPathComponent(id+".ini").path) else {return "设备路径已更改，请检查虚拟机配置。"}
        }
        let path=disk+"/config.ini"
        guard let txt=try? String(contentsOfFile:path,encoding:.utf8),
              txt.split(separator:"\n").contains(where:{ $0.trimmingCharacters(in:.whitespaces) == "AvdId="+id })
        else { return "找不到 "+id+"，请在设备管理器中检查。" }
        return nil
    }
    static func owner(pid:Int32, access:String, args:String, path:String, stamp:String, expected name:String=Engine.name) -> Machine {
        let tokens=args.split(whereSeparator:{$0.isWhitespace}).map(String.init)
        let exe=path.split(separator:"/").last.map(String.init) ?? ""
        let qemu=exe.hasPrefix("qemu-system-") || exe == "emulator"
        let target=tokens.contains("@"+name) || zip(tokens,tokens.dropFirst()).contains { $0.0=="-avd" && $0.1==name }
        return Machine(pid:pid,readOnly:tokens.contains("-read-only") || access == "r",
                       hidden:tokens.contains("-no-window") || tokens.contains("-qt-hide-window") || exe.contains("headless"),
                       owned:qemu && target && !stamp.isEmpty,identity:stamp)
    }
    func owners() -> [Machine] {
        let data=Shell.run("/usr/sbin/lsof",["-nP","-F","pfa",disk+"/multiinstance.lock"])
        var access=[Int32:String](), pid:Int32?
        for line in data.output.split(separator:"\n") {
            if line.first=="p" { pid=Int32(line.dropFirst()); if let p=pid { access[p]="" } }
            if line.first=="a", let p=pid {access[p]=String(line.dropFirst())}
        }
        return access.keys.sorted().map { p in
            let meta=Shell.run("/bin/ps",["-ww","-p",String(p),"-o","lstart=","-o","command="]).output
            let stamp=String(meta.prefix(24))
            let path=Shell.run("/bin/ps",["-p",String(p),"-o","comm="]).output
            return Self.owner(pid:p,access:access[p] ?? "",args:meta,path:path,stamp:stamp,expected:id)
        }
    }
    func currentSerial(_ target:Machine) -> String? {
        let listening=Shell.run("/usr/sbin/lsof",["-nP","-a","-p",String(target.pid),"-iTCP","-sTCP:LISTEN","-Fn"]).output
        let ports=Set(listening.split(separator:"\n").compactMap { l -> Int? in
            guard l.hasPrefix("n"), let p=l.split(separator:":").last else{return nil}
            return Int(p)
        })
        let listed=Shell.run(adb,["devices"],seconds:4)
        for line in listed.output.split(separator:"\n") {
            let bits=line.split(whereSeparator:{$0.isWhitespace})
            guard bits.count>=2,bits[1]=="device",bits[0].hasPrefix("emulator-"),
                  let port=Int(bits[0].dropFirst(9)),ports.contains(port) else { continue }
            let s=String(bits[0])
            let answer=Shell.run(adb,["-s",s,"emu","avd","name"],seconds:2.5)
            if answer.success && answer.output.split(whereSeparator:{$0.isNewline}).first.map(String.init)==id {return s}
        }
        return nil
    }
    func probe(fast:Bool=false) -> Report {
        if let missing=check() {return Report(state:.missing,message:missing)}
        let processes=owners()
        if processes.isEmpty {
            notReadySince=nil
            if let started=launchedAt,Date().timeIntervalSince(started)<20, child?.isRunning==true {
                return Report(state:.booting,message:"正在创建模拟器窗口…")
            }
            if let started=launchedAt,Date().timeIntervalSince(started)<35,let p=child,!p.isRunning,p.terminationStatus != 0 {
                launchedAt=nil
                return Report(state:.off,message:"启动未完成，请查看启动日志后重试。")
            }
            return Report(state:.off)
        }
        guard let t=processes.first(where:{$0.visibleAndWritable}) else {
            let reason = processes.count>1 ? "多个实例正在使用此设备。请先关闭对应窗口。" :
                !processes[0].owned ? "设备正被其他进程占用，请稍后刷新。" :
                processes[0].readOnly ? "只读实例占用中，退出后不会保留它的修改。" : "设备已在后台运行，关闭后可启动独立窗口。"
            return Report(state:.blocked, owners:processes,message:reason)
        }
        if fast {return Report(state:.booting, owners:processes)}
        let s=currentSerial(t)
        if let serial=s, Shell.run(adb,["-s",serial,"shell","getprop","sys.boot_completed"],seconds:3.5).output=="1" {
            notReadySince=nil
            return Report(state:.running,owners:processes,serial:serial)
        }
        let now=Date()
        if notReadySince==nil { notReadySince=now }
        let age=now.timeIntervalSince((child?.processIdentifier == t.pid && child?.isRunning == true ? launchedAt : nil) ?? notReadySince ?? now)
        return Report(state:age < (launchedAt == nil ? 14 : 150) ? .booting : .slow,owners:processes,serial:s,
                      message:age < (launchedAt == nil ? 14 : 150) ? "正在等待 Android 就绪…" : "窗口仍在运行，Android 暂无响应。")
    }
    func launch(cold:Bool) throws {
        guard check()==nil, owners().isEmpty else {throw Failure("设备已被占用。请刷新后重试。")}
        if child?.isRunning == true {throw Failure("模拟器已在启动，请稍候。")}
        let log=FileManager.default.temporaryDirectory.appendingPathComponent("AndroidPad-"+UUID().uuidString+".log")
        guard FileManager.default.createFile(atPath:log.path,contents:nil,attributes:[.posixPermissions:0o600]) else{ throw Failure("无法创建启动日志。") }
        let out=try FileHandle(forWritingTo:log)
        defer {try? out.close()}
        // If a previous VM exited before saving a fresh snapshot, boot the current disk.
        let diskPath=disk+"/userdata-qemu.img.qcow2"
        let snapshot=disk+"/snapshots/default_boot/snapshot.pb"
        func modified(_ path:String)->Date? {
            (try? FileManager.default.attributesOfItem(atPath:path))?[.modificationDate] as? Date
        }
        let oldSnapshot=(modified(diskPath) ?? Date()).timeIntervalSince(modified(snapshot) ?? .distantPast)>90
        let p=Process()
        p.executableURL=URL(fileURLWithPath:emulator)
        var env=ProcessInfo.processInfo.environment
        env["ANDROID_HOME"]=root
        env["ANDROID_SDK_ROOT"]=root
        env["ANDROID_AVD_HOME"]=home+"/.android/avd"
        env["ANDROID_EMULATOR_HOME"]=home+"/.android"
        env["ANDROID_USER_HOME"]=home+"/.android"
        p.environment=env
        p.arguments=["-avd",id,"-cores","4"]+((cold || oldSnapshot) ? ["-no-snapshot-load"] : [])
        p.standardInput=FileHandle.nullDevice
        p.standardOutput=out
        p.standardError=out
        p.currentDirectoryURL=URL(fileURLWithPath:root+"/emulator")
        try p.run()
        child=p
        lastLog=log
        launchedAt=Date()
        notReadySince=nil
    }
    func close(_ previous: Machine) throws {
        let latest=owners()
        guard previous.owned,latest == [previous] else { throw Failure("运行实例已变化。已取消关机，请刷新。") }
        guard let s=currentSerial(previous), owners()==[previous] else {throw Failure("无法核对设备连接。请用模拟器的关闭按钮退出。")}
        let res=Shell.run(adb,["-s",s,"emu","kill"],seconds:6)
        if !res.success && owners().contains(previous) {throw Failure("模拟器没有接受关机请求，请手动关闭窗口。")}
        for _ in 0..<45 {
            if Darwin.kill(previous.pid,0) != 0 && owners().isEmpty {child=nil;launchedAt=nil;notReadySince=nil;return}
            Thread.sleep(forTimeInterval:0.6)
        }
        if owners().isEmpty {child=nil;launchedAt=nil;notReadySince=nil;return}
        throw Failure("仍在等待模拟器释放数据盘，请稍后刷新。")
    }
    static func isLaunchActivity(_ component:String,_ package:String) -> Bool {
        let prefix=package+"/"
        guard component.hasPrefix(prefix) else {return false}
        let suffix=component.dropFirst(prefix.count)
        return !suffix.isEmpty && suffix.allSatisfy{ $0.isASCII && ($0.isLetter || $0.isNumber || $0=="." || $0=="_" || $0=="$") }
    }
    func open(_ dest:Destination, in status:Report) throws -> Bool {
        guard dest != .device,let serial=status.serial,let t=status.target,owners().contains(t),currentSerial(t)==serial else { throw Failure("连接已变化，请刷新设备状态。") }
        func adbCall(_ args:[String], _ limit:Double=6)->CmdResult {Shell.run(adb,["-s",serial,"shell"]+args,seconds:limit)}
        let chat="com.openai.chatgpt", play="com.android.vending"
        let base=["am","start","-f","0x10200000"]
        func homeAction(_ package:String) -> [String] {
            let intent=["-a","android.intent.action.MAIN","-c","android.intent.category.LAUNCHER"]
            let result=adbCall(["cmd","package","resolve-activity","--brief"]+intent+["-p",package])
            let component=result.output.split(whereSeparator:{$0.isNewline}).last.map(String.init) ?? ""
            if result.success && Self.isLaunchActivity(component,package) {
                return intent+["-n",component]
            }
            if package==chat { return intent+["-n","com.openai.chatgpt/.MainActivity"] }
            return intent+["-p",package]
        }
        var action=[String](),showPage=false
        if dest == .chat {
            let result=adbCall(["pm","path",chat])
            if result.success && result.output.hasPrefix("package:") {
                action=homeAction(chat)
            } else {
                guard adbCall(["pm","path",play]).output.hasPrefix("package:") else {throw Failure("Android 正忙，请稍后重试。")}
                showPage=true
                action=["-a","android.intent.action.VIEW","-d","market://details?id="+chat,"-p",play]
            }
        } else {action=homeAction(play)}
        let response=adbCall(base+action,18)
        guard response.success && response.output.contains("Starting:") && !response.output.contains("Error:") else{throw Failure("未能打开 "+dest.name+"，请等系统就绪后重试。")}
        return showPage
    }
}
