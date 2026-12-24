import AppKit
import SwiftUI

enum Choice: String, Identifiable {
    case power, replace, restart
    var id:String {rawValue}
    var title:String {switch self{
    case .power:return "关闭这台模拟器？"
    case .replace:return "关闭占用实例并重新启动？"
    case .restart:return "重新启动模拟器？"
    }}
    var action:String {self == .power ? "关机" : "关闭并启动"}
}

final class Model: ObservableObject, Identifiable {
    let engine:Engine
    var id:String {engine.id}
    @Published var label:String
    init(id:String=Engine.name,label:String="安卓 1") {
        self.engine=Engine(id:id)
        self.label=label
        self.queue=DispatchQueue(label:"local.pad.tasks."+id,qos:.userInitiated)
    }
    @Published var report=Report()
    @Published var actionText=""
    @Published var notice=""
    @Published var minimized=false
    @Published var choice:Choice?
    @Published var pending:Destination?
    @Published var log:URL?
    var needsPanel: (() -> Void)?
    private var watchingStartup=false
    private let queue:DispatchQueue
    private var refreshing=false
    private var timer: Timer?
    private var noticeID=0
    private var pendingSince:Date?
    private var confirmTarget:Machine?
    private var intended=Destination.device
    var busy: Bool {!actionText.isEmpty}
    var mainLabel:String {
        if busy { return actionText }
        switch report.state {
        case .checking:return "检查设备"
        case .off:return "启动模拟器"
        case .blocked:return report.canClose ? "切换到可写模式" : "重新检查"
        case .missing:return "重新检查"
        default:return report.target==nil ? "正在启动" : "显示模拟器"
        }
    }
    var message:String {
        if minimized {return WindowFocus.allowed ? "窗口未能展开，请点按 Dock 中的窗口缩略图。" : "尚未获授权。可点按 Dock 中的窗口缩略图还原。"}
        if !notice.isEmpty {return notice}
        if let destination=pending {return "等待 Android 就绪后打开 "+destination.name+"…"}
        if !report.message.isEmpty {return report.message}
        switch report.state {
        case .running:return "可写模式 · 登录和应用数据保留在本机"
        case .off:return "使用原有数据盘启动，保留登录状态"
        case .checking:return "正在检查本机设备…"
        default:return "设备状态更新中…"
        }
    }
    deinit {timer?.invalidate()}
    func start() {
        guard timer==nil else {return}
        timer=Timer.scheduledTimer(withTimeInterval:5,repeats:true) { [weak self] _ in
            guard let self=self, self.choice==nil, self.pending != nil || self.watchingStartup || (NSApp.isActive && NSApp.windows.contains { $0.isVisible && $0.title=="安卓启动台" }) || self.report.state == .booting else {return}
            self.refresh()
        }
    }
    // A Dock click must not depend on a previous panel refresh or a responsive adb.
    func openFromDock() {
        if busy {
            if let t=report.target {showWindow(t)}
            else if actionText == "正在关机" {needsPanel?()}
            return
        }
        minimized=false
        notice=""
        actionText="正在启动"
        queue.async { [self] in
            let state=engine.probe(fast:true)
            do {
                if state.state == .off {
                    try engine.launch(cold:false)
                    let logFile=engine.lastLog
                    DispatchQueue.main.async {
                        self.log=logFile
                        self.watchingStartup=true
                        self.afterStart(Report(state:.booting,message:"正在启动 Android…"),.device)
                    }
                    return
                }
                DispatchQueue.main.async {
                    self.actionText=""
                    let sameWindow=state.target != nil && state.target==self.report.target
                    if !sameWindow || self.report.state != .running {self.report=state}
                    if let existing=state.target {
                        self.showWindow(existing)
                    } else if state.state == .booting {
                        // The process has started but might not hold the disk lock yet.
                        self.watchingStartup=true
                    } else {
                        self.needsPanel?()
                    }
                }
            } catch {
                self.finishError(error.localizedDescription)
            }
        }
    }
    func tell(_ value:String, duration:Double=8) {
        noticeID+=1
        let n=noticeID
        notice=value
        DispatchQueue.main.asyncAfter(deadline:.now()+duration) { [weak self] in
            if self?.noticeID==n {self?.notice=""}
        }
    }
    func refresh() {
        guard !refreshing,!busy else {return}
        refreshing=true
        let first=report.state == .checking
        queue.async { [self] in
            if first {
                let brief=engine.probe(fast:true)
                DispatchQueue.main.async {if !self.busy { self.report=brief }}
            }
            let state=engine.probe()
            DispatchQueue.main.async {
                self.refreshing=false
                guard !self.busy else {return}
                self.report=state
                if self.minimized, state.target.map({WindowFocus.hasCollapsedPhone($0.pid)}) != true { self.minimized=false }
                if self.watchingStartup {
                    if state.state == .running {
                        self.watchingStartup=false
                        if NSApp.isActive && !NSApp.windows.contains(where:{$0.isVisible && $0.title=="安卓启动台"}), let m=state.target { self.showWindow(m) }
                    } else if state.state != .booting {
                        self.watchingStartup=false
                        if state.state != .off || !state.message.isEmpty {self.needsPanel?()}
                    }
                }
                guard let dest=self.pending else {return}
                if state.state == .running {
                    self.pending=nil
                    self.perform(dest)
                } else if state.state != .booting || Date().timeIntervalSince(self.pendingSince ?? .distantPast)>160 {
                    self.pending=nil;self.tell("未能打开 "+dest.name+"，请等设备就绪后重试。")
                }
            }
        }
    }
    func cancelQueue() {pending=nil;pendingSince=nil}
    // A bulk request never replaces or interrupts an existing owner.
    func startIfOff() {
        guard !busy, choice==nil, pending==nil else{return}
        actionText="正在检查"
        queue.async { [self] in
            do {
                let state=engine.probe(fast:true)
                if state.state == .off {
                    try engine.launch(cold:false)
                    let file=engine.lastLog
                    DispatchQueue.main.async {
                        self.log=file
                        self.afterStart(Report(state:.booting,message:"正在启动 Android…"),.device)
                    }
                } else {
                    DispatchQueue.main.async {
                        self.actionText=""
                        if state.target == nil || state.target != self.report.target {self.report=state}
                        self.refresh()
                    }
                }
            } catch {finishError(error.localizedDescription)}
        }
    }
    func request(_ option: Choice, _ destination:Destination = .device) {
        guard !busy,report.canClose,let m=report.owners.first else{return}
        intended=destination
        confirmTarget=m
        choice=option
    }
    var warning:String {
        if confirmTarget?.readOnly == true {
            return "这会中断当前任务，丢弃只读实例中的修改。之后将启动能保存数据的窗口。"
        }
        return "请先保存正在编辑的内容。应用和账号数据会保留，未保存的操作可能丢失。"
    }
    func confirm(_ option:Choice) {
        guard let t=confirmTarget,!busy else{return}
        choice=nil
        cancelQueue()
        let destination=intended
        notice=""
        actionText="正在关机"
        queue.async { [self] in
            do {
                try engine.close(t)
                DispatchQueue.main.async {
                    self.report=Report(state:.off);self.actionText=""
                    if option != .power { self.perform(destination,cold:option == .restart) }
                }
            } catch {finishError(error.localizedDescription)}
        }
    }
    private func finishError(_ message:String) {
        DispatchQueue.main.async {
            self.actionText=""
            self.cancelQueue()
            self.watchingStartup=false
            self.needsPanel?()
            self.tell(message,duration:12)
            self.refresh()
        }
    }
    private func showWindow(_ machine:Machine) {
        guard machine.visibleAndWritable,
              let app=NSRunningApplication(processIdentifier:machine.pid),
              !app.isTerminated, app.executableURL?.lastPathComponent.hasPrefix("qemu-system-")==true else {
            if report.state == .booting { watchingStartup=true; return }
            tell("窗口还未就绪，稍后可再试。");needsPanel?();refresh();return
        }
        minimized=false
        if app.isHidden {app.unhide()}
        if !app.isActive {
            NSApp.yieldActivation(to:app)
            if !app.activate(from:.current,options:[.activateAllWindows]) {
                _=app.activate(options:[.activateAllWindows])
            }
        }
        DispatchQueue.main.asyncAfter(deadline:.now()+0.28) { [weak self] in
            guard let self=self, !app.isTerminated, self.report.target==machine else {return}
            if NSApp.isActive && !app.isActive {
                NSApp.yieldActivation(to:app)
                _=app.activate(options:[.activateAllWindows])
            }
            if WindowFocus.hasCollapsedPhone(machine.pid) {
                if WindowFocus.unminimize(machine.pid,avd:self.id) { return }
                // Give a normal Dock animation time to finish before offering help.
                DispatchQueue.main.asyncAfter(deadline:.now()+0.45) {
                    guard !app.isTerminated, self.report.target==machine, WindowFocus.hasCollapsedPhone(machine.pid) else {return}
                    self.minimized=true
                    self.needsPanel?()
                }
            }
        }
    }
    func explainRestore() {
        let alert=NSAlert()
        alert.messageText="允许还原和排列模拟器窗口"
        alert.informativeText="请在系统设置的「系统与 App 保护覆盖」或「辅助功能」中允许「安卓启动台」。此权限允许控制其他应用。启动台仅用它还原和排列所管理的模拟器窗口。你也可以手动调整窗口。"
        alert.addButton(withTitle:"打开系统设置")
        alert.addButton(withTitle:"取消")
        if alert.runModal() == .alertFirstButtonReturn,let url=URL(string:"x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility") {
            let options=["AXTrustedCheckOptionPrompt":true] as CFDictionary
            _=AXIsProcessTrustedWithOptions(options)
            NSWorkspace.shared.open(url)
        }
    }
    func perform(_ destination:Destination, cold:Bool=false) {
        guard !busy else{return}
        if report.state == .blocked {
            if report.canClose {request(.replace,destination)} else {refresh()}
            return
        }
        if report.state == .missing {refresh();return}
        if destination == .device,let m=report.target, !cold {
            notice=""
            if let active=NSRunningApplication(processIdentifier:m.pid),
               active.executableURL?.lastPathComponent.hasPrefix("qemu-system-")==true {
                showWindow(m); return
            }
        }
        notice=""
        cancelQueue()
        // macOS can transfer focus during the click. Do this before waiting for ADB.
        let immediate=destination != .device && report.state == .running ? report.target : nil
        if let machine=immediate {showWindow(machine)}
        actionText=destination == .device ? "正在启动" : "正在打开"
        queue.async { [self] in
            let state=engine.probe(fast:destination == .device)
            do {
                if state.state == .off {
                    try engine.launch(cold:cold)
                    let u=engine.lastLog
                    DispatchQueue.main.async {
                        self.log=u
                        self.afterStart(Report(state:.booting,message:"正在启动 Android，首次启动可能稍慢。"),destination)
                    }
                } else if state.state == .blocked || state.state == .missing {
                    DispatchQueue.main.async {self.report=state;self.actionText="";self.tell(state.message)}
                } else if let m=state.target, destination == .device {
                    DispatchQueue.main.async {self.actionText="";self.showWindow(m);self.refresh()}
                } else if let m=state.target, state.state == .running {
                    let redirected=try engine.open(destination,in:state)
                    DispatchQueue.main.async {
                        self.actionText="";self.report=state
                        if redirected {self.tell("ChatGPT 尚未安装，已请求打开商店详情页。")}
                        if immediate == nil && NSApp.isActive {self.showWindow(m)}
                    }
                } else if state.state == .slow {throw Failure("设备暂时没有响应，请稍后重试。")}
                else {DispatchQueue.main.async {self.afterStart(state,destination)}}
            } catch {finishError(error.localizedDescription)}
        }
    }
    private func afterStart(_ state:Report,_ d:Destination){
        report=state;actionText=""
        if d != .device {pending=d;pendingSince=Date()}
        DispatchQueue.main.asyncAfter(deadline:.now()+1.8) { self.refresh() }
    }
}
