import AppKit
import SwiftUI

func check(_ pass: Bool, _ label: String) throws {
    guard pass else { throw Failure(label) }
    print("PASS", label)
}
func write(_ url: URL, _ text: String) throws {
    try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories:true)
    try Data(text.utf8).write(to:url)
    try FileManager.default.setAttributes([.posixPermissions:0o700],ofItemAtPath:url.path)
}
func exercise() throws {
    let fm=FileManager.default
    let name="AndroidPad-"+UUID().uuidString
    // macOS Foundation displays /var where POSIX realpath returns /private/var.
    guard let root = realpath(fm.temporaryDirectory.path,nil) else {throw Failure("temp directory")}
    defer {free(root)}
    let home=URL(fileURLWithPath:String(cString:root)).appendingPathComponent(name+" 隔离")
    let sdk=home.appendingPathComponent("Library/Android/sdk")
    let prefs=UserDefaults(suiteName:name)!
    defer { try? fm.removeItem(at:home); prefs.removePersistentDomain(forName:name) }
    try write(sdk.appendingPathComponent("platform-tools/adb"), """
        #!/bin/sh
        [ "$1" = devices ] || exit 1
        echo "List of devices attached"
        """)
    try write(sdk.appendingPathComponent("emulator/emulator"), """
        #!/bin/sh
        echo "$*" >> "$ANDROID_HOME/launches"
        """)
    #if arch(x86_64)
    let cpu="x86_64", abi="x86_64"
    #else
    let cpu="aarch64", abi="arm64-v8a"
    #endif
    try write(sdk.appendingPathComponent("emulator/qemu/darwin-\(cpu)/qemu-system-\(cpu)"),"fixture")
    for file in ["system.img","vendor.img","kernel-ranchu","ramdisk.img"] {
        try write(sdk.appendingPathComponent("system-images/android-36.1/google_apis_playstore/\(abi)/"+file),"fixture")
    }
    var snapshot=try Core.start(home:home.path)
    let deadline=Date().addingTimeInterval(15)
    while snapshot.phase=="checking" && Date()<deadline {
        Thread.sleep(forTimeInterval:0.05)
        snapshot=try Core.send(.init("state"))
    }
    let first="Medium_Phone_API_36.1", second="AndroidPad_2"
    try check(snapshot.phase=="ready" && snapshot.createDevice && snapshot.devices?.first?.id==first,
              "first start creates original Mac ID through Go ("+snapshot.detail+")")
    let dir=home.appendingPathComponent(".android/avd/Medium_Phone.avd")
    let disk=dir.appendingPathComponent("userdata-qemu.img.qcow2")
    try write(disk,"keep")
    let made=try Core.send(.init("create",name:"测试设备"))
    guard let records=made.devices else { throw Failure("missing device list") }
    try check(records.map(\.id)==[first,second] && records.first?.directory==dir.path,"independent registrations")
    try check(try Core.window(second).state == .off,"fast Dock probe")
    let updated=try Core.send(.init("rename",id:second,name:"开发机"))
    try check(updated.devices?.last?.name=="开发机","rename through shared manager")
    prefs.set("旧名称",forKey:"alias."+first)
    prefs.set(second,forKey:"defaultAVD")
    let fleet=Fleet(updated.devices!,prefs:prefs)
    let delegate=Delegate(fleet:fleet)
    let app=NSApplication.shared
    let menu=delegate.applicationDockMenu(app)!
    try check(menu.items.prefix(2).map(\.title)==["旧名称","开发机"] && menu.items[1].state == .on &&
              menu.items[1].representedObject as? String == second,"legacy aliases and preferred Dock item")
    try check(["显示启动台","全部启动","Google Play","ChatGPT"].allSatisfy{menu.item(withTitle:$0)?.action != nil},
              "native Dock shortcuts")
    let view=NSHostingView(rootView:ManagerView(fleet:fleet))
    view.frame=NSRect(x:0,y:0,width:790,height:474)
    view.layoutSubtreeIfNeeded()
    try check(view.fittingSize.width>0 && fleet.canRemove(fleet.current) && !fleet.canRemove(fleet.devices[0]),
              "native manager layout and removal guards")
    fleet.primary.openFromDock()
    let end=Date().addingTimeInterval(12)
    while fleet.primary.busy && Date()<end { RunLoop.main.run(until:Date().addingTimeInterval(0.05)) }
    let log=try String(contentsOf:sdk.appendingPathComponent("launches"),encoding:.utf8)
    try check(log.split(separator:"\n").count==2 && log.contains("-avd "+first+" ") &&
              log.contains("-avd "+second+" "),"Dock launches only the chosen AVD")
    let removed=try Core.send(.init("remove",id:second))
    try check(removed.devices?.count==1 && removed.removedBox?.hasPrefix(home.path+"/.android/avd/AndroidPad-Recovery/")==true,
              "recoverable removal without touching Trash")
    try check(try String(contentsOf:disk,encoding:.utf8)=="keep","original data untouched")
    do {
        _=try Core.send(.init("remove",id:first))
    } catch {
        print("PASS primary removal rejected")
        return
    }
    throw Failure("unsafe removal")
}
do { try exercise() }
catch { fputs("FAILED: "+error.localizedDescription+"\n",stderr); exit(1) }
