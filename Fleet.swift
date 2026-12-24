import AppKit
import Combine
import Foundation

/// One independent controller per AVD. Selection and the Dock default are separate.
final class Fleet: ObservableObject {
    @Published private(set) var devices:[Model] = []
    @Published var selected=Engine.name
    @Published private(set) var preferred=Engine.name
    private let catalog=Catalog()
    private let prefs=UserDefaults.standard
    var present:(() -> Void)?
    private var attached=false
    private var links:[String:AnyCancellable]=[:]
    var current:Model { devices.first{$0.id==selected} ?? devices[0] }
    var primary:Model { devices.first{$0.id==preferred} ?? devices[0] }
    var activeCount:Int {devices.filter{$0.report.state == .running}.count}
    var waiting:Bool {devices.contains{$0.busy || $0.choice != nil}}
    var stoppingAllowed:Bool {devices.contains{$0.report.canClose && $0.report.state != .blocked && !$0.busy}}

    init() {
        for id in catalog.list() {
            let fallback="安卓 "+(id==Engine.name ? "1" : String(id.split(separator:"_").last ?? "2"))
            let label=prefs.string(forKey:"alias."+id) ?? fallback
            devices.append(Model(id:id,label:label))
        }
        if devices.isEmpty {devices=[Model()]}
        if let id=prefs.string(forKey:"defaultAVD"),devices.contains(where:{$0.id==id}) {preferred=id}
        selected=preferred
    }
    private func connect(_ model:Model) {
        model.needsPanel={ [weak self,weak model] in
            guard let self=self,let model=model,self.devices.contains(where:{$0===model}) else{return}
            if !self.devices.contains(where:{$0.choice != nil}) {self.selected=model.id}
            self.present?()
        }
        links[model.id]=model.objectWillChange.sink{ [weak self] _ in self?.objectWillChange.send() }
        model.start()
    }
    func start() {
        guard !attached else{return}
        attached=true
        devices.forEach(connect)
    }
    func refresh(){devices.forEach{$0.refresh()}}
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
    func edit(_ existing:Model?=nil) {
        guard !devices.contains(where:{$0.choice != nil}) else{return}
        var n=2
        while devices.contains(where:{$0.label=="安卓 "+String(n) || $0.id=="AndroidPad_"+String(n)}) {n+=1}
        let dialog=NSAlert()
        let creating=existing==nil
        dialog.messageText=creating ? "新建虚拟机" : "重命名虚拟机"
        dialog.informativeText=creating ? "使用 Google Play 系统镜像和独立数据盘。新设备需要单独登录账号。" : "仅修改启动台中的名称。设备和登录数据将保留。"
        let input=NSTextField(frame:NSRect(x:0,y:0,width:292,height:25))
        input.stringValue=existing?.label ?? "安卓 "+String(n)
        input.placeholderString="设备名称"
        input.setAccessibilityLabel("设备名称")
        dialog.accessoryView=input
        dialog.addButton(withTitle:creating ? "创建" : "保存")
        dialog.addButton(withTitle:"取消").keyEquivalent="\u{1b}"
        dialog.window.initialFirstResponder=input
        while dialog.runModal() == .alertFirstButtonReturn {
            let name=input.stringValue.trimmingCharacters(in:.whitespacesAndNewlines)
            if name.isEmpty || name.count>22 || name.rangeOfCharacter(from:.controlCharacters) != nil ||
                devices.contains(where:{$0.id != existing?.id && $0.label.localizedCaseInsensitiveCompare(name) == .orderedSame}) ||
                ["显示启动台","全部启动","全部关机…","Google Play","ChatGPT"].contains(name) {
                dialog.informativeText="请输入 1 到 22 个字符，名称不能与其他设备或菜单项重复。"
                continue
            }
            do {
                let model:Model
                if let existing=existing {model=existing; model.label=name}
                else {
                    let id=try catalog.create(label:name)
                    model=Model(id:id,label:name)
                    devices.append(model)
                    connect(model)
                    model.refresh()
                }
                prefs.set(name,forKey:"alias."+model.id)
                selected=model.id
            } catch {showError(error.localizedDescription)}
            return
        }
    }
    func canRemove(_ model:Model)->Bool {
        model.id != Engine.name && model.report.state == .off && !model.busy && model.pending==nil && model.choice==nil && catalog.canRemove(model.id)
    }
    func remove(_ model:Model) {
        guard canRemove(model) else{return}
        guard confirm(title:"移除“"+model.label+"”？",detail:"该虚拟机的应用、数据盘和登录信息将随设备一起移至废纸篓。其他设备不受影响。",button:"移至废纸篓") else{return}
        guard canRemove(model),Engine(id:model.id).probe(fast:true).state == .off else{showError("设备状态已变化，请关机后再试。");return}
        do {
            try catalog.remove(model.id)
            if preferred==model.id {setDefault(devices[0])}
            if selected==model.id {selected=preferred}
            links[model.id]=nil
            devices.removeAll{$0.id==model.id}
            prefs.removeObject(forKey:"alias."+model.id)
        } catch {showError(error.localizedDescription)}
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
    func startAll() {devices.forEach{$0.startIfOff()}}
    func stopAll() {
        let targets=devices.compactMap{m -> (Model,Machine)? in
            guard !m.busy,m.choice==nil,m.report.state != .blocked,m.report.canClose,let t=m.report.target else{return nil}
            return (m,t)
        }
        guard !targets.isEmpty else {refresh();return}
        let names=targets.map{$0.0.label}.joined(separator:"、")
        guard confirm(title:"关闭 "+String(targets.count)+" 台虚拟机？",detail:"将关闭"+names+"。请先保存编辑中的内容，设备上的应用和账号数据会保留。",button:"全部关机") else{return}
        for (m,t) in targets where !m.busy && m.report.owners==[t] {
            m.request(.power)
            if m.choice == .power {m.confirm(.power)}
        }
    }
}
