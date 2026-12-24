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
