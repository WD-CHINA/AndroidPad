import Foundation
import CryptoKit

let fm=FileManager.default
let root=fm.temporaryDirectory.appendingPathComponent("AndroidPadTest-"+UUID().uuidString)
try fm.createDirectory(at:root,withIntermediateDirectories:true)
defer{try? fm.removeItem(at:root)}
func check(_ value: @autoclosure () throws -> Bool,_ name:String) rethrows {
    if try !value(){fatalError(name)}
    print("PASS",name)
}
func refuses(_ name:String,_ body:() throws -> Void) {
    do { try body();fatalError(name) } catch {print("PASS",name)}
}
let test=SDKInstaller(home:root.path)
try check(!test.ready(),"unconfigured home needs setup")
let stage=root.appendingPathComponent("payload")
try fm.createDirectory(at:test.cache,withIntermediateDirectories:true)
var packages=[SDKPackage]()
for part in SDKPart.allCases {
    let folder=stage.appendingPathComponent(part.archiveRoot)
    for file in part.requiredFiles+["source.properties"] {
        let url=folder.appendingPathComponent(file)
        try fm.createDirectory(at:url.deletingLastPathComponent(),withIntermediateDirectories:true)
        try Data("fixture".utf8).write(to:url)
        try fm.setAttributes([.posixPermissions:0o755],ofItemAtPath:url.path)
    }
    let zip=root.appendingPathComponent("fixture.zip")
    let task=Shell.run("/usr/bin/ditto",["-c","-k","--norsrc","--noextattr","--keepParent",folder.path,zip.path])
    check(task.success,"build fixture "+part.title)
    let data=try Data(contentsOf:zip)
    let hash=Insecure.SHA1.hash(data:data).map{String(format:"%02x",$0)}.joined()
    try fm.moveItem(at:zip,to:test.cache.appendingPathComponent(part.rawValue+"-"+hash+".zip"))
    packages.append(SDKPackage(part:part,version:"1",url:URL(string:"https://dl.google.com/android/repository/fixture.zip")!,size:Int64(data.count),sha1:hash,licenseID:"fixture",licenseText:"isolated test"))
}
let plan=SetupPlan(packages:packages,createDevice:true)
check(plan.licenses.count==1,"combine identical terms")
refuses("no install without consent"){try test.install(plan,accepted:false){_ in}}
check(!fm.fileExists(atPath:test.sdk.path),"no SDK writes before consent")
let bad=root.appendingPathComponent("corrupt.zip")
try Data(repeating:0,count:Int(packages[0].size)).write(to:bad)
refuses("reject wrong checksum"){try test.unpack(bad,package:packages[0])}
check(!fm.fileExists(atPath:bad.path),"discard corrupt cache")
var complete=false
try test.install(plan,accepted:true) {if $0.fraction==1{complete=true}}
try check(complete && test.ready(),"complete all packages and create first AVD")
let again=try test.plan()
check(again.packages.isEmpty && !again.createDevice,"relaunch works offline")
let dir=test.sdk.appendingPathComponent(SDKPart.image.relativePath)
try fm.removeItem(at:dir.appendingPathComponent("vendor.img"))
refuses("retain incomplete third-party installations"){_ = try test.missing()}
check(fm.fileExists(atPath:dir.appendingPathComponent("system.img").path),"avoid replacing existing disk")
let canceled=SDKInstaller(home:root.path)
canceled.transfer.cancel()
refuses("cancel before setup"){try canceled.install(plan,accepted:true){_ in}}
