import AppKit
import Combine
import Foundation

/// One refresh per fleet. The queue keeps command results in UI order, while
/// a separate fast window lookup remains available during ADB operations.
final class Fleet: ObservableObject {
    @Published private(set) var devices: [Model] = []
    @Published var selected = ""
    @Published private(set) var preferred = ""
    private let prefs: UserDefaults
    private let queue = DispatchQueue(label:"local.androidpad.commands",qos:.userInitiated)
    private var timer: Timer?
    private var refreshing = false
    private var links: [String:AnyCancellable] = [:]
    var present: (() -> Void)?
    var current: Model { devices.first{$0.id==selected} ?? devices[0] }
    var primary: Model { devices.first{$0.id==preferred} ?? devices[0] }
    var activeCount: Int { devices.filter{$0.report.state == .running}.count }
    var waiting: Bool { devices.contains{$0.busy || $0.choice != nil} }
    var stoppingAllowed: Bool { !waiting && devices.contains{$0.report.canClose && $0.report.state != .blocked} }

    init(_ records: [Report], prefs: UserDefaults = .standard) {
        self.prefs = prefs
        preferred = prefs.string(forKey:"defaultAVD") ?? ""
        reconcile(records)
        selected = preferred
    }
    deinit { timer?.invalidate() }

    private func reconcile(_ records: [Report]) {
        guard !records.isEmpty else { return }
        let old=Dictionary(uniqueKeysWithValues: devices.map{($0.id,$0)})
        let live=Set(records.map(\.id))
        links=links.filter{live.contains($0.key)}
        var models=[Model]()
        for record in records {
            if let model=old[record.id] {
                model.report=record
                models.append(model)
            } else {
                let label=prefs.string(forKey:"alias."+record.id) ?? record.name
                let model=Model(record,label:label)
                model.fleet=self
                links[model.id]=model.objectWillChange.sink{ [weak self] _ in self?.objectWillChange.send() }
                models.append(model)
            }
        }
        devices=models
        if !live.contains(preferred) { preferred=models[0].id }
        if !live.contains(selected) { selected=preferred }
    }

    func start() {
        guard timer==nil else{return}
        timer=Timer.scheduledTimer(withTimeInterval:4,repeats:true) { [weak self] _ in
            guard let self else{return}
            if NSApp.windows.contains(where:{$0.isVisible && $0.title=="安卓启动台"}) ||
               self.devices.contains(where:{$0.pending != nil || [.booting,.slow].contains($0.report.state)}) {
                self.refresh()
            }
        }
        refresh()
    }
    func reveal(_ model: Model) {
        if !devices.contains(where:{$0.choice != nil}) { selected=model.id }
        present?()
    }
    func refresh() {
        guard !refreshing else {return}
        refreshing=true
        submit(.init("refresh"))
    }
    func submit(_ request: Core.Request, for model: Model? = nil, title: String = "",
                completion: ((Snapshot) -> Void)? = nil) {
        model?.actionText=title
        let poll=request.action=="refresh"
        queue.async { [weak self] in
            let result=Result { try Core.send(request) }
            DispatchQueue.main.async {
                guard let self else {return}
                if poll {self.refreshing=false}
                model?.actionText=""
                do {
                    let state=try result.get()
                    guard let records=state.devices, !records.isEmpty else {
                        throw Failure("无法读取虚拟机列表，请检查设备登记。")
                    }
                    self.reconcile(records)
                    completion?(state)
                    for device in self.devices {device.updated()}
                    if !state.detail.isEmpty {self.current.tell(state.detail)}
                } catch {
                    model?.cancelQueue()
                    if let model {self.reveal(model)}
                    self.current.tell(error.localizedDescription,duration:12)
                    if !poll {self.refresh()}
                }
            }
        }
    }
    func setDefault(_ model:Model) {
        preferred=model.id
        prefs.set(preferred,forKey:"defaultAVD")
    }
    private func showError(_ text:String) {
        let a=NSAlert()
        a.messageText="无法完成操作"
        a.informativeText=text
        a.addButton(withTitle:"好")
        a.runModal()
    }
    private func confirm(title:String,detail:String,button:String)->Bool {
        let a=NSAlert()
        a.messageText=title
        a.informativeText=detail
        a.alertStyle = .warning
        a.addButton(withTitle:"取消").keyEquivalent="\r"
        a.addButton(withTitle:button).hasDestructiveAction=true
        return a.runModal() == .alertSecondButtonReturn
    }
    static func deviceDialog(creating:Bool, name:String, targets:[String]) -> (NSAlert,NSTextField,DeviceOptions?) {
        let dialog=NSAlert()
        dialog.messageText=creating ? "新建虚拟机" : "重命名虚拟机"
        dialog.informativeText=creating ? "新设备使用独立数据盘，创建前会后台验证所选配置。" : "仅修改启动台中的名称。"
        let input=NSTextField(frame:NSRect(x:0,y:0,width:236,height:24))
        input.stringValue=name
        input.placeholderString="设备名称"
        input.setAccessibilityLabel("设备名称")
        let options=creating ? DeviceOptions(input:input,targets:targets) : nil
        dialog.accessoryView=(options as NSView?) ?? input
        dialog.addButton(withTitle:creating ? "创建" : "保存")
        dialog.addButton(withTitle:"取消").keyEquivalent="\u{1b}"
        dialog.window.initialFirstResponder=input
        return (dialog,input,options)
    }

    func edit(_ existing:Model?=nil) {
        guard !devices.contains(where:{$0.choice != nil}) else{return}
        if let existing {
            presentDeviceDialog(existing,targets:[])
        } else {
            submit(.init("fresh-versions"),for:current,title:"正在查询官方系统镜像") { [weak self] state in
                self?.presentDeviceDialog(nil,targets:state.androidTargets ?? [])
            }
        }
    }

    private func presentDeviceDialog(_ existing:Model?,targets:[String]) {
        var n=2
        while devices.contains(where:{$0.label=="安卓 "+String(n) || $0.id=="AndroidPad_"+String(n)}) {n+=1}
        let creating=existing==nil
        let (dialog,input,options)=Self.deviceDialog(creating:creating,name:existing?.label ?? "安卓 "+String(n),targets:targets)
        while dialog.runModal() == .alertFirstButtonReturn {
            let name=input.stringValue.trimmingCharacters(in:.whitespacesAndNewlines)
            if name.isEmpty || name.count>22 || name.rangeOfCharacter(from:.controlCharacters) != nil ||
                devices.contains(where:{$0.id != existing?.id && $0.label.localizedCaseInsensitiveCompare(name) == .orderedSame}) ||
                ["显示启动台","全部启动","全部关机…","Google Play","ChatGPT"].contains(name) {
                dialog.informativeText="请输入 1 到 22 个字符，名称不能与其他设备或菜单项重复。"
                continue
            }
            let oldIDs=Set(devices.map(\.id))
            let target=existing ?? current
            let after: (Snapshot) -> Void = { [weak self] _ in
                guard let self, let model=existing ?? self.devices.first(where:{!oldIDs.contains($0.id) && $0.report.name==name}) else {return}
                model.label=name
                self.prefs.set(name,forKey:"alias."+model.id)
                self.selected=model.id
            }
            if let spec=options?.selection {
                submit(.init("plan-create",fresh:spec),for:target,title:"正在获取安装清单") { [weak self] state in
                    guard let self else {return}
                    let packages=state.packages ?? []
                    guard packages.isEmpty || self.confirmFreshPackages(packages) else {return}
                    self.submit(.init("create",name:name,accepted:!packages.isEmpty,fresh:spec),
                                for:target,title:"正在安装并后台验证",completion:after)
                }
            } else {
                submit(.init("rename",id:existing?.id ?? "",name:name),for:target,title:"正在重命名",completion:after)
            }
            return
        }
    }

    private func confirmFreshPackages(_ packages:[SDKPackage])->Bool {
        let alert=NSAlert()
        alert.messageText="下载安装系统镜像"
        alert.informativeText="确认 Google SDK 许可后，将在后台安装并验证。"
        let terms=NSTextView()
        terms.isEditable=false
        terms.string=packages.map{$0.title+" · "+$0.licenseID+"\n\n"+$0.licenseText}.joined(separator:"\n\n")
        let scroll=NSScrollView(frame:NSRect(x:0,y:0,width:300,height:165))
        scroll.hasVerticalScroller=true
        terms.frame=NSRect(origin:.zero,size:scroll.contentSize)
        terms.autoresizingMask=[.width]
        scroll.documentView=terms
        alert.accessoryView=scroll
        alert.addButton(withTitle:"同意并安装")
        alert.addButton(withTitle:"取消").keyEquivalent="\u{1b}"
        return alert.runModal() == .alertFirstButtonReturn
    }

    func canRemove(_ model: Model) -> Bool {
        model !== devices.first && model.report.state == .off && model.report.removeBlocked != true &&
        !waiting && model.pending==nil
    }
    func remove(_ model: Model) {
        guard canRemove(model) else{return}
        guard confirm(title:"移除“"+model.label+"”？",detail:"该虚拟机的应用、数据盘和登录信息将随设备一起移至废纸篓。其他设备不受影响。",button:"移至废纸篓"),
              canRemove(model) else{return}
        let wasDefault=preferred==model.id
        submit(.init("remove",id:model.id),for:model,title:"正在移除") { [weak self] state in
            guard let self else {return}
            if wasDefault {self.setDefault(self.devices[0])}
            self.prefs.removeObject(forKey:"alias."+model.id)
            if let box=state.removedBox {
                do {try FileManager.default.trashItem(at:URL(fileURLWithPath:box),resultingItemURL:nil)}
                catch {self.showError("未能移至废纸篓，设备已保存在 "+box)}
            }
        }
    }
    func arrange() {
        let targets=devices.compactMap{m -> (pid_t,String)? in
            guard let t=m.report.target,m.report.state == .running else{return nil}
            return (t.pid,m.id)
        }
        guard targets.count>=2 else{refresh();current.tell("请先启动至少两台设备。");return}
        guard WindowFocus.allowed else {current.explainRestore();return}
        do {try WindowFocus.arrange(targets)}
        catch {current.tell(error.localizedDescription)}
    }
    func startAll() {
        guard !waiting else {return}
        submit(.init("startAll"),for:current,title:"正在启动")
    }
    func stopAll() {
        guard stoppingAllowed else {return}
        let windows=devices.filter{$0.report.state != .blocked && $0.report.canClose}
        let targets=Dictionary(uniqueKeysWithValues:windows.compactMap{ model in
            model.report.target.map{(model.id,$0)}
        })
        let names=windows.map(\.label).joined(separator:"、")
        guard !targets.isEmpty, confirm(title:"关闭 "+String(targets.count)+" 台虚拟机？",detail:"将关闭"+names+"。请先保存编辑中的内容，设备上的应用和账号数据会保留。",button:"全部关机") else{return}
        windows.forEach{$0.cancelQueue()}
        submit(.init("stopAll",targets:targets),for:current,title:"正在关机")
    }
}


/// The requested components are independent. The background boot confirms
/// the selected image actually provides the requested WebView.
final class DeviceOptions: NSView {
    private let android=NSPopUpButton()
    private let services=NSPopUpButton()
    private let webView=NSPopUpButton()

    var selection:Core.Fresh? {
        guard let api=android.selectedItem?.representedObject as? String,
              let play=services.selectedItem?.representedObject as? Bool,
              let web=webView.selectedItem?.representedObject as? String else {return nil}
        return .init(android:api,play:play,webView:web)
    }

    init(input:NSTextField,targets:[String]) {
        let width:CGFloat=236
        let row:CGFloat=54
        super.init(frame:NSRect(x:0,y:0,width:width,height:3*row+38))
        input.frame=NSRect(x:0,y:3*row+6,width:width,height:24)
        addSubview(input)
        for (index, pair) in [("Android 版本",android),("Google Play",services),("WebView",webView)].enumerated() {
            let y=CGFloat(2-index)*row
            let label=NSTextField(labelWithString:pair.0)
            label.frame=NSRect(x:0,y:y+28,width:width,height:17)
            pair.1.frame=NSRect(x:0,y:y,width:width,height:24)
            pair.1.setAccessibilityLabel(pair.0)
            addSubview(label)
            addSubview(pair.1)
        }
        let names=["21":"5","22":"5.1","23":"6","24":"7","25":"7.1","26":"8","27":"8.1","28":"9",
                   "29":"10","30":"11","31":"12","32":"12L","33":"13","34":"14","35":"15","36":"16"]
        let fallback=["android-36.1","android-36","android-35","android-34","android-33",
                      "android-32","android-31","android-30","android-29"]
        let choices=targets.count>1 ? targets : fallback
        for target in choices where target.hasPrefix("android-") {
            let api=String(target.dropFirst("android-".count))
            let major=api.split(separator:".").first.map(String.init) ?? api
            android.addItem(withTitle:names[major].map{"Android \($0)（API \(api)）"} ?? "Android API "+api)
            android.lastItem?.representedObject=target
        }
        if let current=android.itemArray.first(where:{$0.representedObject as? String == "android-36.1"}) {
            android.select(current)
        }
        for play in [true,false] {
            services.addItem(withTitle:play ? "包含 Google Play" : "无 Google Play")
            services.lastItem?.representedObject=play
        }
        for version in ["","83","89","99","100"] {
            let title: String
            switch version {
            case "": title="系统默认"
            case "83": title="83（AOSP）"
            default: title=version+"（Bromite）"
            }
            webView.addItem(withTitle:title)
            webView.lastItem?.representedObject=version
        }
    }

    required init?(coder:NSCoder) {return nil}
}
