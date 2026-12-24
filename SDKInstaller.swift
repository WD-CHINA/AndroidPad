import Foundation
import CryptoKit
import Darwin

struct SetupPlan {
    let packages:[SDKPackage]
    let createDevice:Bool
    var size:Int64 {packages.reduce(0){$0+$1.size}}
    var licenses:[SDKPackage] {
        var seen=Set<String>()
        return packages.filter {seen.insert($0.licenseID).inserted}
    }
}

struct SetupProgress {
    let title:String
    let detail:String
    let fraction:Double
    init(_ title:String,_ detail:String,_ fraction:Double) {
        self.title=title; self.detail=detail; self.fraction=fraction
    }
}

extension SDKPart {
    var requiredFiles:[String] {
        switch self {
        case .tools: return ["adb"]
        case .emulator: return ["emulator","qemu/darwin-aarch64/qemu-system-aarch64"]
        case .image: return ["system.img","vendor.img","kernel-ranchu","ramdisk.img"]
        }
    }
    var archiveRoot:String {String(relativePath.split(separator:"/").last!)}
}

// Only missing components are installed. Existing SDKs and virtual disks are never patched.
final class SDKInstaller {
    static let repository=URL(string:"https://dl.google.com/android/repository/repository2-3.xml")!
    static let images=URL(string:"https://dl.google.com/android/repository/sys-img/google_apis_playstore/sys-img2-3.xml")!
    private let fm=FileManager.default
    private let home:URL
    let sdk:URL
    let cache:URL
    let catalog:Catalog
    let transfer:SDKTransfer

    init(home:String=NSHomeDirectory(),transfer:SDKTransfer=SDKTransfer()) {
        self.home=URL(fileURLWithPath:home,isDirectory:true).resolvingSymlinksInPath()
        sdk=self.home.appendingPathComponent("Library/Android/sdk",isDirectory:true)
        cache=self.home.appendingPathComponent("Library/Caches/local.androidpad.mediumphone/Downloads",isDirectory:true)
        catalog=Catalog(home:home)
        self.transfer=transfer
    }
    private func exists(_ url:URL)->Bool {
        var info=stat()
        return lstat(url.path,&info)==0 || errno != ENOENT
    }
    func valid(_ part:SDKPart,at directory:URL)->Bool {
        part.requiredFiles.allSatisfy { name in
            let file=directory.appendingPathComponent(name)
            var info=stat()
            return lstat(file.path,&info)==0 && (info.st_mode & S_IFMT)==S_IFREG && info.st_size>0 &&
                (part == .image ? fm.isReadableFile(atPath:file.path) : fm.isExecutableFile(atPath:file.path))
        }
    }
    func missing() throws -> [SDKPart] {
        try SDKPart.allCases.filter {part in
            let dir=sdk.appendingPathComponent(part.relativePath)
            if valid(part,at:dir){return false}
            if exists(dir) {
                throw Failure("已有的 \(part.title) 不完整。请先修复或移走 ~/Library/Android/sdk/\(part.relativePath)，然后重试。原文件已保留。")
            }
            return true
        }
    }
    func ready() throws -> Bool {
        let registered=try catalog.primaryExists()
        let parts=try missing()
        return registered && parts.isEmpty
    }
    func plan() throws -> SetupPlan {
        let needsDevice=try !catalog.primaryExists()
        let parts=try missing()
        if parts.isEmpty {return SetupPlan(packages:[],createDevice:needsDevice)}
        let repo=try transfer.metadata(Self.repository)
        let images=try transfer.metadata(Self.images)
        let all=try SDKManifest.parse(repository:repo,images:images)
        return SetupPlan(packages:all.filter{parts.contains($0.part)},createDevice:needsDevice)
    }

    static func amount(_ size:Int64)->String {
        ByteCountFormatter.string(fromByteCount:size,countStyle:.file)
    }
    private func makeDirectory(_ dir:URL) throws {
        // Do not follow a link into a different SDK while publishing a package.
        let base=home.path+"/"
        guard dir.path.hasPrefix(base) else{throw Failure("安装路径超出用户目录。")}
        var current=home
        for piece in dir.path.dropFirst(base.count).split(separator:"/") {
            current.appendPathComponent(String(piece),isDirectory:true)
            if !exists(current) {
                guard mkdir(current.path,0o700)==0 || errno==EEXIST else {throw Failure("无法创建 \(piece) 目录，请检查磁盘空间和写入权限。")}
            }
            var info=stat()
            guard lstat(current.path,&info)==0,(info.st_mode & S_IFMT)==S_IFDIR,info.st_uid==getuid() else {
                throw Failure("安装目录 \(piece) 存在符号链接或权限冲突，已停止写入。")
            }
        }
    }
    private func locked<T>(_ operation:() throws -> T) throws -> T {
        try makeDirectory(cache)
        let lock=cache.appendingPathComponent("install.lock")
        let fd=open(lock.path,O_RDWR|O_CREAT|O_NOFOLLOW,0o600)
        guard fd>=0 else{throw Failure("无法打开安装锁，请检查缓存目录权限。")}
        defer{close(fd)}
        guard flock(fd,LOCK_EX|LOCK_NB)==0 else{throw Failure("另一个启动台正在安装，请稍后重试。")}
        return try operation()
    }
    // Google publishes SHA-1 digests alongside package sizes in the HTTPS SDK indexes.
    private func verify(_ archive:URL,_ package:SDKPackage) throws {
        var attrs=stat()
        guard lstat(archive.path,&attrs)==0,attrs.st_mode & S_IFMT == S_IFREG,
              attrs.st_nlink==1,attrs.st_uid==getuid(),attrs.st_size==package.size else{
            throw Failure("下载文件大小或类型不匹配，请重试。")
        }
        let file=try FileHandle(forReadingFrom:archive)
        defer{try? file.close()}
        var digest=Insecure.SHA1()
        while let data=try file.read(upToCount:1024*1024),!data.isEmpty {
            try transfer.checkCancellation()
            digest.update(data:data)
        }
        let hex=digest.finalize().map{String(format:"%02x",$0)}.joined()
        guard hex==package.sha1 else {
            try? fm.removeItem(at:archive)
            throw Failure("「\(package.part.title)」与 Google 目录提供的校验值不同，已丢弃本次下载，请重试。")
        }
    }

    func unpack(_ archive:URL,package:SDKPackage) throws {
        try verify(archive,package)
        let part=package.part
        let dir=sdk.appendingPathComponent(part.relativePath,isDirectory:true)
        let parent=dir.deletingLastPathComponent()
        try makeDirectory(parent)
        let members=Shell.run("/usr/bin/unzip",["-Z1",archive.path],seconds:45)
        let paths=members.output.split(whereSeparator:{$0.isNewline})
        guard members.success,!paths.isEmpty,paths.allSatisfy({ path in
            path.hasPrefix(part.archiveRoot+"/") && !path.contains("\\") && !path.contains(":") &&
            !path.split(separator:"/").contains(where:{$0==".." || $0=="."})
        }) else{throw Failure("「\(part.title)」的压缩包目录异常，已停止安装。")}
        let stage=parent.appendingPathComponent(".androidpad-stage-"+UUID().uuidString,isDirectory:true)
        guard mkdir(stage.path,0o700)==0 else{throw Failure("无法创建临时安装目录。")}
        defer{try? fm.removeItem(at:stage)}
        try transfer.checkCancellation()
        let proc=Process()
        proc.executableURL=URL(fileURLWithPath:"/usr/bin/ditto")
        proc.arguments=["-x","-k","--norsrc","--noextattr",archive.path,stage.path]
        proc.standardInput=FileHandle.nullDevice
        proc.standardOutput=FileHandle.nullDevice
        proc.standardError=FileHandle.nullDevice
        try proc.run()
        let timeout=Date().addingTimeInterval(600)
        while proc.isRunning {
            do {
                try transfer.checkCancellation()
                if Date()>timeout {throw Failure("解压超时，请检查磁盘空间后重试。")}
            } catch {
                if proc.isRunning {proc.terminate()}
                proc.waitUntilExit()
                throw error
            }
            Thread.sleep(forTimeInterval:0.12)
        }
        let contents=stage.appendingPathComponent(part.archiveRoot,isDirectory:true)
        guard proc.terminationStatus==0,contents.resolvingSymlinksInPath().path==contents.path,
              valid(part,at:contents), fm.isReadableFile(atPath:contents.appendingPathComponent("source.properties").path)
        else {throw Failure("未能解压或验证 \(part.title)，请检查磁盘空间并重试。")}
        try transfer.checkCancellation()
        // RENAME_EXCL preserves any component installed by Android Studio during the download.
        guard renamex_np(contents.path,dir.path,UInt32(RENAME_EXCL))==0 else {
            throw Failure("无法安装 \(part.title)，目标可能已被占用。原目录已保留，请重试。")
        }
    }

    func install(_ plan:SetupPlan,accepted:Bool,progress:@escaping (SetupProgress)->Void) throws {
        try transfer.checkCancellation()
        guard plan.packages.isEmpty || accepted else {throw Failure("请先阅读并同意 Google 许可条款。")}
        try locked {
            let remaining=try missing()
            let packages=plan.packages.filter{remaining.contains($0.part)}
            let total=packages.reduce(Int64(0)){$0+$1.size}
            if total>0 || plan.createDevice {
                let free=(try home.resourceValues(forKeys:[.volumeAvailableCapacityForImportantUsageKey])).volumeAvailableCapacityForImportantUsage
                let required:Int64=total*2+(plan.createDevice ? 4_000_000_000 : 1_000_000_000)
                if let free=free,free<required {throw Failure("磁盘空间不足。请预留至少 \(Self.amount(required)) 可用空间后重试。")}
            }
            var finished:Int64=0
            for (i,p) in packages.enumerated() {
                try transfer.checkCancellation()
                let archive=cache.appendingPathComponent(p.part.rawValue+"-"+p.sha1+".zip")
                let previous=finished
                let title="下载 "+p.part.title
                let denominator=Double(max(total,1))
                func update(_ n:Int64) {
                    let done=previous+n
                    progress(SetupProgress(title,"\(Self.amount(done)) / \(Self.amount(total))",Double(done)/denominator*0.9))
                }
                update(0)
                try transfer.download(p.url,to:archive,size:p.size,progress:update)
                finished+=p.size
                progress(SetupProgress("校验并安装 "+p.part.title,"第 \(i+1) 个组件，共 \(packages.count) 个",0.9*Double(finished)/denominator))
                try unpack(archive,package:p)
                try? fm.removeItem(at:archive)
            }
            guard try missing().isEmpty else {throw Failure("安装所需的组件已变化，请重新检查。")}
            try transfer.checkCancellation()
            progress(SetupProgress("准备第一台虚拟机","为安卓 1 检查独立数据目录",0.96))
            try catalog.ensurePrimary()
            guard try ready() else {throw Failure("设备初始化未完成，请重试。")}
            progress(SetupProgress("环境已就绪","即将打开模拟器",1))
        }
    }
}
