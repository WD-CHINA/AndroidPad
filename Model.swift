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
    @Published var report: Report
    @Published var label: String
    @Published var actionText = ""
    @Published var notice = ""
    @Published var minimized = false
    @Published var choice: Choice?
    @Published var pending: Destination?
    weak var fleet: Fleet?
    var id: String { report.id }
    var log: URL? { report.log.map { URL(fileURLWithPath:$0) } }
    var busy: Bool { !actionText.isEmpty }
    private var noticeID = 0
    private var pendingSince: Date?
    private var confirmTarget: Machine?
    private var intended = Destination.device
    private var bringToFront = false
    init(_ device: Report, label: String) {
        report = device
        self.label = label
    }
    private func needsPanel() { fleet?.reveal(self) }
    private func refresh() { fleet?.refresh() }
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
        if let text=report.message, !text.isEmpty {return text}
        switch report.state {
        case .running:return "可写模式 · 登录和应用数据保留在本机"
        case .off:return "使用原有数据盘启动，保留登录状态"
        case .checking:return "正在检查本机设备…"
        default:return "设备状态更新中…"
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

    // A Dock click must work even if ADB or an installation check is slow.
    func openFromDock() {
        if busy {
            if let t=report.target { showWindow(t) }
            else { needsPanel() }
            return
        }
        minimized=false
        notice=""
        actionText="正在检查"
        let name=id
        DispatchQueue.global(qos:.userInitiated).async { [weak self] in
            let result=Result { try Core.window(name) }
            DispatchQueue.main.async {
                guard let self, self.fleet?.devices.contains(where:{$0 === self}) == true else { return }
                self.actionText=""
                do {
                    let current=try result.get()
                    if let window=current.target {
                        if window != self.report.target { self.report=current }
                        self.showWindow(window)
                        self.refresh()
                    } else if current.state == .off {
                        self.beginStart(.device, cold:false)
                    } else if current.state == .booting {
                        self.bringToFront=true
                        self.refresh()
                    } else {
                        self.needsPanel()
                        self.refresh()
                    }
                } catch { self.needsPanel(); self.tell(error.localizedDescription) }
            }
        }
    }

    func cancelQueue() { pending=nil; pendingSince=nil }
    func updated() {
        if minimized, report.target.map({WindowFocus.hasCollapsedPhone($0.pid)}) != true { minimized=false }
        guard !busy, choice==nil else { return }
        if bringToFront {
            if let window=report.target {
                bringToFront=false
                if NSApp.isActive { showWindow(window) }
            } else if report.state != .booting && report.state != .checking {
                bringToFront=false
                needsPanel()
            }
        }
        guard let app=pending else {return}
        if report.state == .running {
            cancelQueue()
            perform(app)
        } else if ![.checking,.booting].contains(report.state) || Date().timeIntervalSince(pendingSince ?? .distantPast)>160 {
            cancelQueue()
            tell("未能打开 "+app.name+"，请等设备就绪后重试。")
        }
    }
    func request(_ option: Choice, _ destination:Destination = .device) {
        guard !busy,report.canClose,let m=report.host else{return}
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

    func confirm(_ option: Choice) {
        guard let target=confirmTarget, !busy else { return }
        choice=nil
        cancelQueue()
        notice=""
        let next=intended
        let action=option == .power ? "stop" : option.rawValue
        fleet?.submit(.init(action,id:id,host:target), for:self,
                      title:option == .power ? "正在关机":"正在重启") { [weak self] _ in
            if option != .power { self?.afterLaunch(next) }
        }
    }
    private func showWindow(_ machine:Machine) {
        guard machine.visibleAndWritable,
              let app=NSRunningApplication(processIdentifier:machine.pid),
              !app.isTerminated, app.executableURL?.lastPathComponent.hasPrefix("qemu-system-")==true else {
            if report.state == .booting { return }
            tell("窗口还未就绪，稍后可再试。");needsPanel();refresh();return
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
                    self.needsPanel()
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

    private func beginStart(_ destination: Destination, cold: Bool) {
        fleet?.submit(.init(cold ? "cold":"start",id:id), for:self, title:"正在启动") { [weak self] _ in
            self?.afterLaunch(destination)
        }
    }
    private func afterLaunch(_ destination: Destination) {
        bringToFront=true
        if destination != .device {
            pending=destination
            pendingSince=Date()
        }
        refresh()
    }
    func perform(_ destination: Destination, cold: Bool=false) {
        guard !busy else {return}
        if destination == .play && !report.hasPlay {
            tell("此设备创建时未包含 Google Play。")
            return
        }
        if report.state == .blocked {
            if report.canClose { request(.replace,destination) } else { refresh() }
            return
        }
        notice=""
        cancelQueue()
        if destination == .device {
            if cold { beginStart(destination,cold:true) }
            else { openFromDock() }
        } else if report.state == .running, let window=report.target {
            showWindow(window)
            fleet?.submit(.init(destination.rawValue,id:id,host:window), for:self, title:"正在打开")
        } else {
            beginStart(destination,cold:false)
        }
    }
}
