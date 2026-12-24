import AppKit
import SwiftUI

private func amount(_ size: Int64) -> String {
    ByteCountFormatter.string(fromByteCount: size, countStyle: .file)
}

struct SetupPlan {
    let packages: [SDKPackage]
    let createDevice: Bool
    var size: Int64 { packages.reduce(0) { $0 + $1.size } }
    var licenses: [SDKPackage] {
        var seen = Set<String>()
        return packages.filter { seen.insert($0.licenseID).inserted }
    }
}

final class SetupModel: ObservableObject {
    enum Phase { case checking, consent, installing, cancelling, failed }
    struct Progress {
        var title = ""
        var detail = ""
        var fraction = 0.0
    }
    @Published var phase = Phase.checking
    @Published var plan: SetupPlan?
    @Published var progress = Progress()
    @Published var accepted = false
    @Published var message = ""
    var finished: ((Snapshot) -> Void)?
    var terminating = false
    var active: Bool { phase == .checking || phase == .installing || phase == .cancelling }

    func check() {
        accepted = false
        plan = nil
        phase = .checking
        send("retry")
    }
    func install() {
        guard accepted, phase == .consent else { return }
        phase = .installing
        send("install")
    }
    func cancel() {
        guard active, phase != .cancelling else { return }
        phase = .cancelling
        // The single outstanding poll will observe cancellation or completion.
        do { _ = try Core.send(.init("cancel")) }
        catch { failed(error.localizedDescription) }
    }
    private func send(_ action: String) {
        do { update(try Core.send(.init(action, accepted: accepted))) }
        catch { failed(error.localizedDescription) }
    }
    private func failed(_ reason: String) {
        message = reason
        phase = .failed
        if terminating { NSApp.reply(toApplicationShouldTerminate: true) }
    }
    func update(_ state: Snapshot) {
        if terminating && !["checking", "installing"].contains(state.phase) {
            NSApp.reply(toApplicationShouldTerminate: true)
            return
        }
        switch state.phase {
        case "checking", "installing":
            if phase != .cancelling {
                phase = state.phase == "checking" ? .checking : .installing
                progress = Progress(title: state.title, detail: amount(state.done)+" / "+amount(state.total),
                                    fraction: min(1, Double(state.done) / Double(max(1,state.total))))
            }
            DispatchQueue.main.asyncAfter(deadline: .now()+0.25) { [weak self] in
                guard let self, self.active else { return }
                self.send("state")
            }
        case "consent":
            plan = SetupPlan(packages: state.packages ?? [], createDevice: state.createDevice)
            phase = .consent
        case "ready": finished?(state)
        default: failed(state.detail)
        }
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
                            Text("共 "+amount(plan.size)).font(.headline).monospacedDigit()
                        }
                        VStack(spacing:0) {
                            ForEach(plan.packages,id:\.key) { item in
                                HStack(spacing:9) {
                                    Image(systemName:item.key == "image" ? "square.stack.3d.up" : item.key == "tools" ? "wrench.and.screwdriver" : "iphone")
                                        .frame(width:18).foregroundStyle(.secondary)
                                    Text(item.title).fontWeight(.medium)
                                    Spacer()
                                    Text(amount(item.size)).foregroundStyle(.secondary).monospacedDigit()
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
