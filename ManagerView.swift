import SwiftUI
import AppKit

private struct DeviceRow:View {
    @ObservedObject var model:Model
    @ObservedObject var fleet:Fleet
    @State private var hovering=false
    var picked:Bool {fleet.selected==model.id}
    var tint:Color {
        switch model.report.state {
        case .running:return .green
        case .booting,.checking:return .blue
        case .blocked,.missing,.slow:return .orange
        case .off:return .secondary.opacity(0.55)
        }
    }
    private var isDefault:Bool {fleet.preferred == model.id}
    private var rowColor:Color {
        if picked {return Color.accentColor.opacity(0.14)}
        return Color.primary.opacity(hovering ? 0.055 : 0)
    }

    private var rowLabel:some View {
        HStack(spacing:11) {
            ScenicPhone().frame(width:24,height:46)
                .hueRotation(.degrees(model === fleet.devices.first ? 0 : 72))
            VStack(alignment:.leading,spacing:5) {
                HStack(spacing:5) {
                    Text(model.label).font(.system(size:14,weight:.semibold)).lineLimit(1)
                    if isDefault {
                        Image(systemName:"star.fill").font(.system(size:10)).foregroundStyle(.orange)
                            .help("Dock 默认设备")
                    }
                }
                HStack(spacing:5) {
                    Circle().fill(tint).frame(width:6,height:6)
                    Text(model.busy ? model.actionText : model.report.state.title).lineLimit(1)
                        .font(.system(size:12)).foregroundStyle(.secondary)
                }
            }
            Spacer(minLength:0)
        }.padding(.horizontal,12).frame(maxWidth:.infinity,minHeight:66)
            .background(RoundedRectangle(cornerRadius:12,style:.continuous).fill(rowColor))
            .contentShape(Rectangle())
    }

    @ViewBuilder private var rowMenu:some View {
        Button("打开模拟器") {
            fleet.selected=model.id
            model.openFromDock()
        }
        Button("设为 Dock 默认设备") {fleet.setDefault(model)}.disabled(isDefault)
        Button("重命名…") {fleet.edit(model)}
        if model !== fleet.devices.first {
            Divider()
            Button("移除虚拟机…",role:.destructive) {fleet.remove(model)}.disabled(!fleet.canRemove(model))
        }
    }

    private var rowButton:some View {
        let value = model.report.state.title + (isDefault ? "，默认设备" : "")
        let traits:AccessibilityTraits = picked ? .isSelected : []
        return Button {fleet.selected=model.id} label:{rowLabel}
            .buttonStyle(.plain)
            .onHover {hovering=$0}
            .accessibilityLabel(Text("选择" + model.label))
            .accessibilityValue(Text(value))
            .accessibilityAddTraits(traits)
            .help(Text(model.label + "  ·  " + model.id))
    }

    var body:some View {
        rowButton.contextMenu {rowMenu}
    }
}

struct ManagerView:View {
    @ObservedObject var fleet:Fleet
    var body:some View {
        HStack(spacing:0) {
            VStack(alignment:.leading,spacing:0) {
                HStack {
                    Text("我的设备").font(.system(size:15,weight:.semibold))
                    Spacer()
                    Button {fleet.edit()} label:{Image(systemName:"plus.circle").frame(width:24,height:24)}
                        .buttonStyle(.borderless).font(.system(size:16,weight:.medium))
                        .accessibilityLabel("新建虚拟机").help("新建虚拟机  ⌘N")
                }.padding(.horizontal,18).padding(.top,43).padding(.bottom,10)
                ScrollViewReader {proxy in
                    ScrollView {
                        VStack(spacing:4) {
                            ForEach(fleet.devices){m in DeviceRow(model:m,fleet:fleet).id(m.id)}
                        }.padding(.horizontal,10)
                    }.onChange(of:fleet.selected) { _,id in proxy.scrollTo(id) }
                }
                VStack(alignment:.leading,spacing:11) {
                    Divider()
                    Text("\(fleet.devices.count) 台设备 · \(fleet.activeCount) 台运行中")
                        .font(.system(size:12)).foregroundStyle(.secondary).monospacedDigit()
                    HStack(spacing:8) {
                        Button{fleet.startAll()} label:{
                            Label("全部启动",systemImage:"play.fill")
                        }.disabled(fleet.waiting || !fleet.devices.contains(where:{[.off,.checking].contains($0.report.state)}))
                        Button{fleet.stopAll()} label:{
                            Label("全部关机",systemImage:"power")
                        }.disabled(!fleet.stoppingAllowed)
                    }.font(.system(size:12)).controlSize(.regular)
                }.padding(.horizontal,15).padding(.bottom,17)
            }.frame(width:224)
                .background(Color(nsColor:.controlBackgroundColor).opacity(0.55))
            Divider()
            PadView(model:fleet.current,fleet:fleet).id(fleet.selected)
        }.background(Color(nsColor:.windowBackgroundColor))
        .frame(minWidth:754,minHeight:446)
    }
}
