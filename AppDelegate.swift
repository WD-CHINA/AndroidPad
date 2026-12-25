import AppKit
import SwiftUI

struct PadIcon:View {
    var body:some View {
        ZStack {
            RoundedRectangle(cornerRadius:190,style:.continuous)
                .fill(LinearGradient(colors:[Color(rgb:0x49e4cc),Color(rgb:0x1b78c1),Color(rgb:0x102b69)],startPoint:.topLeading,endPoint:.bottomTrailing))
                .overlay(RoundedRectangle(cornerRadius:190,style:.continuous).strokeBorder(.white.opacity(0.28),lineWidth:6))
                .frame(width:846,height:846).shadow(color:.black.opacity(0.24),radius:14,y:10)
            ScenicPhone().frame(width:357,height:696).rotationEffect(.degrees(12)).shadow(color:Color(rgb:0x032058).opacity(0.5),radius:22,x:-8,y:16)
        }.frame(width:1024,height:1024)
    }
}

final class Delegate:NSObject, NSApplicationDelegate,NSMenuDelegate, NSWindowDelegate {
    var window:NSWindow!
    private var fleet: Fleet!
    init(fleet: Fleet? = nil) {
        self.fleet = fleet
        super.init()
    }
    private var setupWindow:NSWindow?
    private var setup:SetupModel?
    private var requestedMode:String?
    private var handlingOpen = false
    func applicationDidFinishLaunching(_ n:Notification) {
        #if PAD_TOOLS
        let args=CommandLine.arguments
        if args.count>2 && args[1]=="--icon" {
            let renderer=ImageRenderer(content:PadIcon())
            if let cg=renderer.cgImage {try! NSBitmapImageRep(cgImage:cg).representation(using:.png,properties:[:])!.write(to:URL(fileURLWithPath:args[2]))}
            NSApp.terminate(nil);return
        }
        if args.count>2 && args[1]=="--preview" {
            render(to:args[2]);NSApp.terminate(nil);return
        }
        #endif
        NSApp.setActivationPolicy(.regular)
        let bar=NSMenu()
        let appItem=NSMenuItem()
        let m=NSMenu(title:"安卓启动台")
        let panelItem=m.addItem(withTitle:"显示启动台",action:#selector(panel),keyEquivalent:",")
        panelItem.target=self
        m.addItem(withTitle:"关于安卓启动台", action:#selector(NSApplication.orderFrontStandardAboutPanel(_:)),keyEquivalent:"")
        m.addItem(.separator())
        m.addItem(withTitle:"隐藏安卓启动台",action:#selector(NSApplication.hide(_:)),keyEquivalent:"h")
        m.addItem(withTitle:"退出安卓启动台",action:#selector(NSApplication.terminate(_:)),keyEquivalent:"q")
        appItem.submenu=m;bar.addItem(appItem)
        let deviceItem=NSMenuItem(),deviceMenu=NSMenu(title:"设备")
        for (text,method,key) in [("新建虚拟机…",#selector(addDevice),"n"),("全部启动",#selector(startAll),""),("全部关机…",#selector(stopAll),""),("并排显示",#selector(arrange),"")] {
            let item=deviceMenu.addItem(withTitle:text,action:method,keyEquivalent:key)
            item.target=self
        }
        deviceItem.submenu=deviceMenu;bar.addItem(deviceItem)
        let editItem=NSMenuItem(),edit=NSMenu(title:"编辑")
        for (title,selector,key) in [("剪切",#selector(NSText.cut(_:)),"x"),("拷贝",#selector(NSText.copy(_:)),"c"),("粘贴",#selector(NSText.paste(_:)),"v"),("全选",#selector(NSText.selectAll(_:)),"a")] {
            edit.addItem(withTitle:title,action:selector,keyEquivalent:key)
        }
        editItem.submenu=edit;bar.addItem(editItem)
        let wi=NSMenuItem();let wm=NSMenu(title:"窗口")
        wm.addItem(withTitle:"最小化",action:#selector(NSWindow.miniaturize(_:)),keyEquivalent:"m")
        wm.addItem(withTitle:"关闭窗口",action:#selector(NSWindow.performClose(_:)),keyEquivalent:"w")
        wi.submenu=wm;bar.addItem(wi)
        NSApp.mainMenu=bar
        requestedMode=CommandLine.arguments.dropFirst().first
        do {
            let state=try Core.start()
            if state.phase=="ready" {startManager(state)}
            else {startSetup(state)}
        } catch {
            let alert=NSAlert(error:error)
            alert.runModal()
            NSApp.terminate(nil)
        }
    }
    private func startSetup(_ initial:Snapshot) {
        let model=SetupModel()
        let w=NSWindow(contentRect:NSRect(x:0,y:0,width:570,height:552),styleMask:[.titled,.closable,.miniaturizable,.fullSizeContentView],backing:.buffered,defer:false)
        w.title="配置安卓启动台"; w.titleVisibility = .hidden; w.titlebarAppearsTransparent=true
        w.isReleasedWhenClosed=false; w.isMovableByWindowBackground=true
        let host=NSHostingView(rootView:SetupView(model:model).ignoresSafeArea())
        host.sizingOptions=[]
        w.contentView=host
        w.setContentSize(NSSize(width:570,height:552))
        w.delegate=self
        w.center()
        setup=model
        setupWindow=w
        model.finished={ [weak self] state in
            guard let self=self else{return}
            self.setupWindow?.orderOut(nil)
            self.setupWindow=nil
            self.setup=nil
            self.startManager(state)
        }
        showSetup()
        model.update(initial)
    }
    func windowShouldClose(_ sender:NSWindow)->Bool {
        if sender === setupWindow {NSApp.terminate(nil);return false}
        return true
    }
    func applicationShouldTerminate(_ sender:NSApplication)->NSApplication.TerminateReply {
        guard let model=setup,model.active else{return .terminateNow}
        model.terminating=true
        model.cancel()
        return .terminateLater
    }
    private func showSetup(){
        if setupWindow?.isMiniaturized==true {setupWindow?.deminiaturize(nil)}
        setupWindow?.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps:true)
    }
    private func startManager(_ state:Snapshot) {
        guard let records=state.devices,!records.isEmpty else {
            let alert=NSAlert(error:Failure("未找到已登记的虚拟机，请检查设备目录。"))
            alert.runModal()
            NSApp.terminate(nil)
            return
        }
        fleet=Fleet(records)
        fleet.present = { [weak self] in self?.show() }
        if !state.detail.isEmpty {fleet.current.tell(state.detail,duration:12)}
        fleet.start()
        switch requestedMode {
        case "--panel": panel()
        case "--play": play()
        case "--chat": chat()
        default: panel()
        }
    }
    func applicationDockMenu(_ sender:NSApplication)->NSMenu? {
        let menu=NSMenu()
        if fleet == nil {
            menu.addItem(withTitle:"显示安装进度",action:#selector(panel),keyEquivalent:"").target=self
            return menu
        }
        for model in fleet.devices {
            let item=menu.addItem(withTitle:model.label,action:#selector(pick(_:)),keyEquivalent:"")
            item.representedObject=model.id
            item.target=self
            item.toolTip=model.id
            item.state=model.id==fleet.preferred ? .on : .off
        }
        menu.addItem(.separator())
        for (name,selector) in [("显示启动台",#selector(panel)),("全部启动",#selector(startAll)),("Google Play",#selector(play)),("ChatGPT",#selector(chat))] {
            if name=="Google Play" {
                menu.addItem(.separator())
                if !fleet.primary.report.hasPlay {continue}
            }
            let item=menu.addItem(withTitle:name,action:selector,keyEquivalent:"");item.target=self
        }
        return menu
    }
    var hasDialog:Bool {fleet == nil || setup != nil || NSApp.modalWindow != nil || window?.attachedSheet != nil || fleet.devices.contains{$0.choice != nil}}
    func reopen() {
        if setup != nil {showSetup();return}
        guard fleet != nil else {return}
        if NSEvent.modifierFlags.contains(.option) {panel()} else {front(fleet.primary)}
    }
    @objc func pick(_ item:NSMenuItem) {
        guard let id=item.representedObject as? String,let selected=fleet.devices.first(where:{$0.id==id}) else{return}
        // Context-menu selection alone does not always make the launcher active.
        NSApp.activate(ignoringOtherApps:true)
        DispatchQueue.main.asyncAfter(deadline:.now()+0.07) { [weak self] in self?.front(selected) }
    }
    func front(_ model:Model) {
        if hasDialog {show();return}
        guard !handlingOpen else{return}
        handlingOpen=true
        if window?.isVisible==true || window?.isMiniaturized==true {window.orderOut(nil)}
        fleet.selected=model.id
        DispatchQueue.main.async { [weak self] in
            guard let self=self else{return}
            self.handlingOpen=false
            model.openFromDock()
        }
    }
    @objc func panel() {
        if setup != nil {showSetup();return}
        guard let fleet else {return}
        show()
        fleet.refresh()
    }
    @objc func addDevice(){guard !hasDialog else{return};panel();fleet.edit()}
    @objc func startAll(){guard !hasDialog else{return};show();fleet.startAll()}
    @objc func arrange(){guard !hasDialog else{return};show();fleet.arrange()}
    @objc func stopAll(){guard !hasDialog else{return};show();fleet.stopAll()}
    @objc func play(){shortcut(.play)}
    @objc func chat(){shortcut(.chat)}
    func shortcut(_ dest:Destination){
        guard !hasDialog else{show();return}
        fleet.selected=fleet.preferred
        show()
        fleet.primary.perform(dest)
    }
    func show(){
        if setup != nil {showSetup();return}
        if window==nil {
            let w=NSWindow(contentRect:NSRect(x:0,y:0,width:790,height:474),styleMask:[.titled,.miniaturizable,.closable,.resizable,.fullSizeContentView],backing:.buffered,defer:false)
            w.title="安卓启动台";w.titleVisibility = .hidden;w.titlebarAppearsTransparent=true
            w.isMovableByWindowBackground=true;w.isReleasedWhenClosed=false
            w.minSize=NSSize(width:754,height:446)
            w.maxSize=NSSize(width:960,height:556)
            let host=NSHostingView(rootView:ManagerView(fleet:fleet).ignoresSafeArea())
            host.sizingOptions=[]
            w.contentView=host
            w.setFrame(NSRect(x:0,y:0,width:790,height:474),display:false)
            w.center();w.setFrameAutosaveName("AndroidPadManager")
            window=w
        }
        if window.isMiniaturized{window.deminiaturize(nil)}
        window.makeKeyAndOrderFront(nil);NSApp.activate(ignoringOtherApps:true)
    }
    func applicationShouldHandleReopen(_ sender:NSApplication, hasVisibleWindows flag:Bool)->Bool {
        panel();return false
    }
    func applicationDidBecomeActive(_ n:Notification){if window?.isVisible == true {fleet.refresh()}}
    func applicationShouldTerminateAfterLastWindowClosed(_ sender:NSApplication)->Bool {false}

    #if PAD_TOOLS
    func render(to dir:String) {
        let demo=SetupModel()
        let sizes:[Int64]=[16_597_626,420_629_851,1_958_370_801]
        fleet=Fleet([Report(id:"Medium_Phone_API_36.1",name:"安卓 1",state:.off),Report(id:"AndroidPad_2",name:"安卓 2",state:.off)])
        let packages=["tools","emulator","image"].enumerated().map{ index,part in
            SDKPackage(key:part,title:["Android SDK Platform-Tools","Android Emulator","Google Play 系统镜像 · API 36.1"][index],size:sizes[index],licenseID:"",licenseText:"")
        }
        demo.plan=SetupPlan(packages:packages,createDevice:true)
        demo.phase = .consent
        let content=NSHostingView(rootView:SetupView(model:demo))
        let preview=NSWindow(contentRect:NSRect(x:0,y:0,width:570,height:552),styleMask:[.borderless],backing:.buffered,defer:false)
        preview.appearance=NSAppearance(named:.aqua)
        preview.contentView=content
        content.layoutSubtreeIfNeeded();content.displayIfNeeded()
        if let bmp=content.bitmapImageRepForCachingDisplay(in:content.bounds) {
            content.cacheDisplay(in:content.bounds,to:bmp)
            try? bmp.representation(using:.png,properties:[:])?.write(to:URL(fileURLWithPath:dir).appendingPathComponent("setup.png"))
        }
        for (state,dark) in [(DeviceState.running,false),(.off,true)]{
            for model in fleet.devices {
                model.report.state=state
                model.report.serial=state == .off ? "" : "emulator-5554"
                model.report.host=state == .off ? nil : Machine(pid:1,identity:"preview",readOnly:false,hidden:false)
            }
            fleet.selected=dark ? fleet.devices.last!.id : fleet.devices.first!.id
            let v=NSHostingView(rootView:ManagerView(fleet:fleet).ignoresSafeArea())
            let w=NSWindow(contentRect:NSRect(x:0,y:0,width:790,height:474),styleMask:[.borderless],backing:.buffered,defer:false)
            w.appearance=NSAppearance(named:dark ? .darkAqua : .aqua)
            w.contentView=v
            v.layoutSubtreeIfNeeded();v.displayIfNeeded()
            if let bmp=v.bitmapImageRepForCachingDisplay(in:v.bounds) {
                v.cacheDisplay(in:v.bounds,to:bmp)
                try! bmp.representation(using:.png,properties:[:])!.write(to:URL(fileURLWithPath:dir).appendingPathComponent(state.rawValue+".png"))
            }
        }
    }
    #endif
}
