import Foundation
import Darwin

func expect(_ test: @autoclosure () throws -> Bool, _ name: String) throws {
    guard try test() else { fatalError(name) }
    print("PASS",name)
}

func reject(_ name: String, _ f: () throws -> Void) {
    do { try f(); fatalError(name) }
    catch { print("PASS",name) }
}

let fm = FileManager.default
let sandbox = URL(fileURLWithPath: fm.currentDirectoryPath, isDirectory: true).appendingPathComponent("test-home-"+UUID().uuidString, isDirectory: true)
let base = sandbox.appendingPathComponent(".android/avd")
let original = base.appendingPathComponent("Medium_Phone.avd")
let image = "system-images/android-36.1/google_apis_playstore/arm64-v8a/"
let sdk = sandbox.appendingPathComponent("Library/Android/sdk/"+image)
func write(_ url: URL, _ value: String) throws { try Data(value.utf8).write(to: url) }
func read(_ url: URL) throws -> String { try String(contentsOf: url,encoding:.utf8) }
func checkFirstRun() throws {
    let home = sandbox.appendingPathComponent("初次安装 Test")
    let root = home.appendingPathComponent(".android/avd")
    let entry = root.appendingPathComponent(Engine.name + ".ini")
    let dir = root.appendingPathComponent("Medium_Phone.avd")
    let ini = dir.appendingPathComponent("config.ini")
    let img = home.appendingPathComponent("Library/Android/sdk/" + image + "system.img")
    let catalog = Catalog(home: home.path)
    try fm.createDirectory(at: home, withIntermediateDirectories: true)
    try expect(try !catalog.primaryExists() && !fm.fileExists(atPath: root.path), "empty home inspection has no side effects")
    reject("require the Play image before initial creation") { try catalog.ensurePrimary() }
    try expect(!fm.fileExists(atPath: root.path), "missing SDK leaves no partial AVD")
    try fm.createDirectory(at: img, withIntermediateDirectories: true)
    reject("reject a directory in place of the system image") { try catalog.ensurePrimary() }
    try fm.removeItem(at: img)
    try write(img, "image fixture")

    let android = home.appendingPathComponent(".android")
    let linkTarget = home.appendingPathComponent("unrelated")
    try fm.createDirectory(at: linkTarget, withIntermediateDirectories: true)
    try fm.createSymbolicLink(at: android, withDestinationURL: linkTarget)
    reject("reject symbolic link in the AVD parent") { try catalog.ensurePrimary() }
    try expect(try fm.contentsOfDirectory(atPath: linkTarget.path).isEmpty, "symlink target unchanged")
    try fm.removeItem(at: android)
    try expect(try catalog.ensurePrimary() && catalog.primaryExists(), "bootstrap the first AVD without a template")
    let registration = try read(entry), settings = try read(ini)
    try expect(registration.contains("path=" + dir.path + "\n") && registration.contains("path.rel=avd/Medium_Phone.avd\n"),
               "primary registration points to its local directory")
    let required = ["AvdId=" + Engine.name, "image.sysdir.1=" + image, "PlayStore.enabled=true", "abi.type=arm64-v8a",
                    "target=android-36.1", "tag.id=google_apis_playstore", "hw.lcd.width=1080", "hw.lcd.height=2400"]
    try expect(required.allSatisfy { settings.contains($0 + "\n") }, "bootstrap Play ARM64 settings")
    try expect(try fm.contentsOfDirectory(atPath: dir.path) == ["config.ini"] && !catalog.canRemove(Engine.name),
               "primary starts empty and cannot be removed")
    let userData = dir.appendingPathComponent("userdata-qemu.img")
    try write(userData, "account fixture")
    try write(ini, settings + "custom.setting=keep\n")
    let secondID = try catalog.create(label: "第二台")
    let second = root.appendingPathComponent(secondID + ".avd")
    try expect(secondID == "AndroidPad_2" && catalog.list() == [Engine.name, secondID],
               "create the second device after setup")
    try expect(try !read(second.appendingPathComponent("config.ini")).contains("custom.setting")
               && !fm.fileExists(atPath: second.appendingPathComponent("userdata-qemu.img").path),
               "secondary never inherits data or private settings")
    try fm.removeItem(at: img)
    try expect(try catalog.primaryExists() && !catalog.ensurePrimary(), "existing primary recognized without SDK")
    try expect(try read(entry) == registration && read(userData) == "account fixture" && read(ini) == settings + "custom.setting=keep\n",
               "repeated setup preserves data and custom configuration")
    try write(img, "image fixture")
    try fm.removeItem(at: entry)
    reject("orphaned original directory blocks creation") { try catalog.ensurePrimary() }
    try expect(try read(userData) == "account fixture" && !fm.fileExists(atPath: entry.path), "no takeover of unregistered AVD")
    let named = root.appendingPathComponent(Engine.name + ".avd")
    try fm.moveItem(at: dir, to: named)
    reject("orphaned full-ID directory blocks creation") { _ = try catalog.primaryExists() }
    let custom = root.appendingPathComponent("Custom phone.avd")
    try fm.moveItem(at: named, to: custom)
    reject("unregistered custom folder with matching ID blocks creation") { try catalog.ensurePrimary() }
    try write(entry, "path=" + custom.path + "\n")
    try expect(try catalog.primaryExists() && !catalog.ensurePrimary(), "accept a registered Android Studio directory")
    let customConfig = custom.appendingPathComponent("config.ini")
    try write(customConfig, "AvdId=Other\n")
    reject("reject mismatched primary ID") { try catalog.ensurePrimary() }
    try expect(try read(customConfig) == "AvdId=Other\n", "foreign config remains unmodified")
    try write(entry, "path=relative/path\n")
    reject("reject relative AVD registration") { _ = try catalog.primaryExists() }
    try write(entry, registration)
    reject("registered directory missing") { try catalog.ensurePrimary() }
    try fm.removeItem(at: entry)
    try fm.createSymbolicLink(at: entry, withDestinationURL: root.appendingPathComponent("missing"))
    reject("never replace a dangling registration") { try catalog.ensurePrimary() }
    try fm.removeItem(at: entry)
    try fm.createSymbolicLink(at: dir, withDestinationURL: custom)
    reject("never replace a linked AVD directory") { try catalog.ensurePrimary() }
    try fm.removeItem(at: dir)
    try write(root.appendingPathComponent("another.ini"), "path=" + dir.path + "\n")
    reject("avoid reusing another registration's directory") { try catalog.ensurePrimary() }
}

let originalINI = base.appendingPathComponent(Engine.name+".ini")
let template = """
AvdId=\(Engine.name)
PlayStore.enabled=true
abi.type=arm64-v8a
image.sysdir.1=\(image)
target=android-36.1
tag.id=google_apis_playstore
disk.dataPartition.size=6G
hw.lcd.height=2400
hw.lcd.width=1080
hw.ramSize=2048
hw.device.hash2=PRIVATE
disk.dataPartition.path=PRIVATE
sdcard.path=PRIVATE
fastboot.chosenSnapshotFile=PRIVATE
androidid=PRIVATE
"""
let config = original.appendingPathComponent("config.ini")
let privateFile = original.appendingPathComponent("userdata-qemu.img")
try fm.createDirectory(at: original,withIntermediateDirectories: true)
defer { try? fm.removeItem(at:sandbox) }
try checkFirstRun()
try fm.createDirectory(at: sdk,withIntermediateDirectories: true)
try write(sdk.appendingPathComponent("system.img"),"")
try write(originalINI, "path=" + original.path + "\ntarget=android-36.1\n")
try write(config,template)
try write(privateFile,"PRIVATE")
let catalog = Catalog(home:sandbox.path)
try expect(catalog.list() == [Engine.name] && !catalog.canRemove(Engine.name), "first device protected")
reject("reject the original") { try catalog.remove(Engine.name) }
reject("reject path traversal") { try catalog.remove("AndroidPad_2/../Medium_Phone") }
reject("reject INI injection") { _ = try catalog.create(label:"bad\nsdcard.path=x") }
let id = try catalog.create(label:"第二台")
let second = base.appendingPathComponent(id+".avd")
try expect(id=="AndroidPad_2" && catalog.list()==[Engine.name,id] && catalog.canRemove(id), "managed registration")
let marker = second.appendingPathComponent(".androidpad-owner")
let metadata = try read(marker)
let volume = String(metadata.split(separator:"\n").last!.split(separator:"-").first!)
let remount = metadata.replacingOccurrences(of:"\n" + volume + "-",with:"\n7777-")
try write(marker, remount)
try expect(catalog.canRemove(id),"retain marker after volume number changes")
try write(marker, remount.replacingOccurrences(of:"7777-",with:"7777-0"))
try expect(!catalog.canRemove(id),"reject modified directory identity")
try write(marker, metadata)
let fresh = try read(second.appendingPathComponent("config.ini"))
try expect(!fresh.contains("PRIVATE") && fresh.contains("avd.ini.displayname=第二台") && fresh.contains("hw.ramSize=2048"),"allowlist and localized label")
try expect(try fm.contentsOfDirectory(atPath:second.path).sorted() == [".androidpad-owner","config.ini"], "empty new data directory")
let fakeEntry = base.appendingPathComponent("AndroidPad_3.ini")
try fm.createSymbolicLink(at:fakeEntry,withDestinationURL:base.appendingPathComponent("missing"))
let other = try catalog.create(label:"第三台")
try expect(other=="AndroidPad_4" && !catalog.canRemove("AndroidPad_02") && !catalog.canRemove("AndroidPad_3"),"skip dangling symlink and reject lookalikes")
let latest = base.appendingPathComponent(other+".avd")
let latestFile = latest.appendingPathComponent("config.ini")
try fm.removeItem(at:latestFile)
try fm.createSymbolicLink(at:latestFile,withDestinationURL:config)
try expect(catalog.list()==[Engine.name,id] && !catalog.canRemove(other),"reject symlinked config")
let lock = second.appendingPathComponent("multiinstance.lock")
try write(lock, "")
let p = Process(), pipe=Pipe()
p.executableURL=URL(fileURLWithPath:"/usr/bin/python3")
p.arguments=["-c","import sys,fcntl,time; f=open(sys.argv[1],'r+'); fcntl.lockf(f,fcntl.LOCK_EX); print('ready',flush=True); time.sleep(8)",lock.path]
p.standardOutput=pipe
try p.run()
try expect(pipe.fileHandleForReading.availableData == Data("ready\n".utf8),"acquire simulated emulator lock")
reject("protect running AVD"){try catalog.remove(id)}
p.terminate()
p.waitUntilExit()
try expect(catalog.list()==[Engine.name,id],"failed removal preserved device")
let trash = sandbox.appendingPathComponent(".Trash")
try write(trash,"occupied")
reject("simulate trash failure"){try catalog.remove(id)}
try expect(catalog.list()==[Engine.name,id],"rollback after trash failure")
try fm.removeItem(at:trash)
try catalog.remove(id)
try expect(catalog.list()==[Engine.name],"remove stopped AVD")
try expect(try fm.contentsOfDirectory(atPath:trash.path).sorted() == [id+".avd",id+".ini"],"move registration and data together")
try expect(try read(config)==template && read(privateFile)=="PRIVATE","original config and userdata preserved")
