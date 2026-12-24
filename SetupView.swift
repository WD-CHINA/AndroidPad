import AppKit
import SwiftUI

final class SetupModel: ObservableObject {
    enum Phase {case checking, consent, installing, cancelling, failed}
    @Published var phase=Phase.checking
    @Published var plan:SetupPlan?
    @Published var progress=SetupProgress("正在检查 Android 环境","检查本机组件和虚拟机",0)
    @Published var accepted=false
    @Published var message=""
    private var current:SDKInstaller?
    var finished:((Bool)->Void)?
    var terminating=false
    var active:Bool {current != nil}
    func check() {
        guard current==nil else{return}
        phase = .checking
        accepted=false
        plan=nil
        let worker=SDKInstaller()
        current=worker
        DispatchQueue.global(qos:.userInitiated).async {
            let result=Result {try worker.plan()}
            DispatchQueue.main.async {
                self.current=nil
                guard !self.terminating else{NSApp.reply(toApplicationShouldTerminate:true);return}
                do {
                    try worker.transfer.checkCancellation()
                    let plan=try result.get()
                    self.plan=plan
                    if plan.packages.isEmpty {self.install()} else {self.phase = .consent}
                } catch {self.failed(error)}
            }
        }
    }
    func install() {
        guard let plan=plan,current==nil,accepted || plan.packages.isEmpty else{return}
        let worker=SDKInstaller()
        current=worker
        let consent=accepted
        phase = .installing
        progress=SetupProgress("正在准备安装","检查可用磁盘空间",0)
        DispatchQueue.global(qos:.userInitiated).async {
            let result=Result {
                var lastUpdate=Date.distantPast,previous=""
                try worker.install(plan,accepted:consent){p in
                    if p.title != previous || Date().timeIntervalSince(lastUpdate)>0.12 {
                        previous=p.title;lastUpdate=Date()
                        DispatchQueue.main.async {
                            guard self.current === worker,self.phase == .installing else{return}
                            self.progress=p
                        }
                    }
                }
            }
            DispatchQueue.main.async {
                self.current=nil
                guard !self.terminating else{NSApp.reply(toApplicationShouldTerminate:true);return}
                switch result {
                case .success:self.finished?(plan.createDevice)
                case .failure(let error):self.failed(error)
                }
            }
        }
    }
    func cancel() {
        if let worker=current {phase = .cancelling;worker.transfer.cancel()}
    }
    private func failed(_ error:Error) {
        message=phase == .cancelling ? "安装已暂停。已下载的部分会保留，重试时可继续下载。" : error.localizedDescription
        phase = .failed
    }
}

struct SetupView:View {
    @ObservedObject var model:SetupModel
    @State private var terms=false
    @State private var tab=0
    var body:some View {
        VStack(spacing:0) {
            ZStack(alignment:.leading) {
                Backdrop()
                VStack(alignment:.leading,spacing:9) {
                    Label("安卓启动台",systemImage:"square.stack.3d.up").font(.system(size:14,weight:.semibold))
                        .foregroundStyle(Color(rgb:0xb9ecee))
                    Text("配置 Android 环境").font(.system(size:28,weight:.bold)).foregroundStyle(.white)
                    Text("Google Play   ·   API 36.1   ·   ARM64").font(.system(size:13,weight:.medium)).foregroundStyle(.white.opacity(0.86))
                }.padding(.leading,30).padding(.top,16)
            }.frame(height:159).clipped()
            VStack(alignment:.leading,spacing:15) {
                switch model.phase {
                case .checking,.cancelling:
                    Spacer()
                    ProgressView().controlSize(.regular)
                    Text(model.phase == .checking ? "正在检查本机组件和 Google 下载目录…" : "正在暂停安装…")
                        .font(.headline)
                    Spacer()
                case .failed:
                    Label("未完成安装",systemImage:"exclamationmark.circle").font(.title3.bold())
                    ScrollView {Text(model.message).textSelection(.enabled).frame(maxWidth:.infinity,alignment:.leading)}
                    Text("已完成的组件和已有设备会保留。").foregroundStyle(.secondary)
                case .consent:
                    if let plan=model.plan {
                        HStack {
                            Text("从 Google 下载").font(.headline)
                            Spacer()
                            Text("共 "+SDKInstaller.amount(plan.size)).font(.headline).monospacedDigit()
                        }
                        VStack(spacing:0) {
                            ForEach(plan.packages,id:\.part) { item in
                                HStack(spacing:9) {
                                    Image(systemName:item.part == .image ? "square.stack.3d.up" : item.part == .tools ? "wrench.and.screwdriver" : "iphone")
                                        .frame(width:18).foregroundStyle(.secondary)
                                    Text(item.part.title).fontWeight(.medium)
                                    Spacer()
                                    Text(SDKInstaller.amount(item.size)).foregroundStyle(.secondary).monospacedDigit()
                                }.padding(.horizontal,13).frame(height:39)
                            }
                        }.background(Color(nsColor:.controlBackgroundColor),in:RoundedRectangle(cornerRadius:10))
                        Text(plan.createDevice ? "安装到 ~/Library/Android/sdk，完成后自动创建第一台设备并打开 Google Play。" : "仅补齐缺失的 SDK 组件。保留现有虚拟机和登录数据。")
                            .foregroundStyle(.secondary).fixedSize(horizontal:false,vertical:true)
                        Spacer(minLength:0)
                        HStack(spacing:4) {
                            Toggle("我已阅读并同意",isOn:$model.accepted).toggleStyle(.checkbox)
                            Button("Google 许可条款"){tab=0;terms=true}.buttonStyle(.link)
                        }
                    }
                case .installing:
                    Spacer()
                    Text(model.progress.title).font(.title3.bold())
                    ProgressView(value:model.progress.fraction).progressViewStyle(.linear)
                    HStack {
                        Text(model.progress.detail)
                        Spacer()
                        Text("\(Int(model.progress.fraction*100))%")
                    }.monospacedDigit().foregroundStyle(.secondary)
                    Spacer()
                    Label("下载中断后可以重试，已完成的组件会保留。",systemImage:"arrow.down.circle").foregroundStyle(.secondary)
                }
            }.frame(maxWidth:.infinity,maxHeight:.infinity,alignment:.leading).padding(.horizontal,28).padding(.vertical,20)
            Divider()
            HStack {
                Button("退出") {NSApp.terminate(nil)}.buttonStyle(.link)
                Spacer()
                switch model.phase {
                case .failed: Button("重新检查"){model.check()}.buttonStyle(.borderedProminent).keyboardShortcut(.defaultAction)
                case .consent: Button("同意并安装"){model.install()}.buttonStyle(.borderedProminent).keyboardShortcut(.defaultAction).disabled(!model.accepted)
                case .installing,.checking,.cancelling: Button("暂停"){model.cancel()}.disabled(model.phase == .cancelling)
                }
            }.controlSize(.large).padding(.horizontal,28).frame(height:66)
        }.frame(width:570,height:552)
        .background(Color(nsColor:.windowBackgroundColor))
        .sheet(isPresented:$terms) {
            if let list=model.plan?.licenses, !list.isEmpty {
                VStack(alignment:.leading,spacing:14) {
                    Text("Google 许可条款").font(.title2.bold())
                    Picker("协议",selection:$tab) {
                        ForEach(list.indices,id:\.self){i in Text(list[i].licenseID).tag(i)}
                    }.pickerStyle(.segmented).labelsHidden()
                    ScrollView {Text(verbatim:list[tab].licenseText).textSelection(.enabled).frame(maxWidth:.infinity,alignment:.leading)}.id(tab)
                    HStack{Spacer();Button("完成"){terms=false}.keyboardShortcut(.defaultAction)}
                }.padding(22).frame(width:536,height:474)
            }
        }
    }
}
