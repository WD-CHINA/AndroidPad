import SwiftUI
import AppKit

extension Color {
    init(rgb:UInt32) {self.init(.sRGB,red:Double(rgb >> 16)/255,green:Double(rgb >> 8 & 255)/255,blue:Double(rgb & 255)/255)}
}
struct ScenicPhone:View {
    var body:some View {
        Canvas { context, size in
            let s = size.width/120
            context.scaleBy(x:s,y:s)
            func solid(_ path:Path,_ hex:UInt32) {context.fill(path,with:.color(Color(rgb:hex)))}
            func box(_ x:Double,_ y:Double,_ w:Double,_ h:Double,_ r:Double)->Path{
                Path(roundedRect:CGRect(x:x,y:y,width:w,height:h),cornerRadius:r,style:.continuous)
            }
            let rim=box(2,1,116,231,22)
            let edge=Gradient(colors:[0xe8fafc,0x7197ab,0xe1f7ff,0x416c90,0xadc8e0].map{ Color(rgb:UInt32($0)) })
            context.fill(rim,with:.linearGradient(edge,startPoint:.zero,endPoint:CGPoint(x:113,y:215)))
            solid(box(0.1,46,2,25,1),0x97b9d6)
            solid(box(117.9,62,2,30,1),0x97b9d6)
            solid(box(4,3,112,227,20),0x061827)
            let screen=box(7,6,106,221,17)
            context.clip(to:screen)
            let sky=Gradient(colors:[0x3879ed,0x67dfee,0xf6ebbc,0x339bb0].map{Color(rgb:UInt32($0))})
            context.fill(screen,with:.linearGradient(sky,startPoint:CGPoint(x:85,y:0),endPoint:CGPoint(x:50,y:165)))
            solid(Path(ellipseIn:CGRect(x:29,y:46,width:31,height:31)),0xfff3c8)
            func hill(_ pts:[Double],_ top:UInt32,_ bottom:UInt32,_ y:Double) {
                var p=Path();p.move(to:CGPoint(x:0,y:pts[0]))
                for i in stride(from:1,to:pts.count,by:6) {
                    p.addCurve(to:CGPoint(x:pts[i+4],y:pts[i+5]),control1:CGPoint(x:pts[i],y:pts[i+1]),control2:CGPoint(x:pts[i+2],y:pts[i+3]))
                }
                p.addLine(to:CGPoint(x:120,y:240));p.addLine(to:CGPoint(x:0,y:240));p.closeSubpath()
                context.fill(p,with:.linearGradient(Gradient(colors:[Color(rgb:top),Color(rgb:bottom)]),startPoint:CGPoint(x:20,y:y),endPoint:CGPoint(x:95,y:y+75)))
            }
            hill([92,22,94,27,74,50,82,80,93,87,53,120,48],0x6bc4cd,0x99ebd4,62)
            hill([79,35,76,48,127,83,99,101,88,103,85,120,87],0x209da6,0xa8f1c1,86)
            hill([146,29,138,33,111,60,110,91,110,91,91,120,85],0x38dfb1,0x147e92,110)
            hill([114,19,118,39,155,68,139,88,129,102,131,120,112],0x105b88,0x103660,131)
            hill([206,28,187,37,185,66,165,97,144,110,149,120,145],0x0c4571,0x091c48,160)
            solid(Path(ellipseIn:CGRect(x:57,y:11,width:6,height:6)),0x09182a)
            solid(box(44,219,32,2.2,1.1),0xe5f3ff)
        }.aspectRatio(120/234.0,contentMode:.fit).accessibilityHidden(true)
    }
}

struct Backdrop:View {
    var body: some View {
        ZStack {
            LinearGradient(colors:[Color(rgb:0x0e203a),Color(rgb:0x123760),Color(rgb:0x137577)],startPoint:.topLeading,endPoint:.bottomTrailing)
            RadialGradient(colors:[Color(rgb:0x4d9dff).opacity(0.48),.clear],center:UnitPoint(x:0.59,y:1.13),startRadius:1,endRadius:206)
            Canvas { ctx,size in
                let w=size.width,h=size.height
                for i in 0..<11 {
                    let a=CGFloat(i)
                    var p=Path()
                    p.move(to:CGPoint(x:w*0.35+a*8,y:h+10))
                    p.addCurve(to:CGPoint(x:w+18,y:8+a*11),control1:CGPoint(x:w*0.61+a*10,y:h*0.55-a*7),control2:CGPoint(x:w*0.68+a*7,y:h*0.81-a*14))
                    ctx.stroke(p,with:.color(.white.opacity(0.12)),lineWidth:0.65)
                }
            }
            ScenicPhone().frame(width:116).rotationEffect(.degrees(12)).shadow(color:.black.opacity(0.32),radius:14,x:-5,y:9)
                .frame(maxWidth:.infinity,maxHeight:.infinity,alignment:.trailing).padding(.trailing,60).offset(y:32)
        }.accessibilityHidden(true)
    }
}
struct CardPress: ButtonStyle {
    @Environment(\.colorScheme) var scheme
    @Environment(\.accessibilityReduceMotion) var reduce
    var primary=false
    func makeBody(configuration:Configuration)->some View {
        let shape=RoundedRectangle(cornerRadius:primary ? 10 : 14,style:.continuous)
        configuration.label.background {
            shape.fill(primary ? Color.white : (scheme == .dark ? Color(white:0.195) : Color(nsColor:.controlBackgroundColor)))
            .overlay(shape.strokeBorder(primary ? .clear : Color.primary.opacity(0.09),lineWidth:1))
            .overlay(shape.fill(Color.primary.opacity(configuration.isPressed ? 0.10 : 0)))
            .shadow(color:.black.opacity(0.055),radius:2,y:1)
        }.opacity(configuration.isPressed ? 0.88 : 1)
        .scaleEffect(configuration.isPressed && !reduce ? 0.984 : 1)
        .animation(reduce ? nil : .easeOut(duration:0.1),value:configuration.isPressed)
    }
}
struct PlayLogo:View {
    var body:some View {
        Canvas { c,sz in
            c.scaleBy(x:sz.width/40,y:sz.height/40)
            var border=Path()
            border.move(to:CGPoint(x:4,y:5))
            border.addQuadCurve(to:CGPoint(x:10,y:1.8),control:CGPoint(x:4,y:-1))
            border.addLine(to:CGPoint(x:36,y:16.6))
            border.addQuadCurve(to:CGPoint(x:36,y:23.4),control:CGPoint(x:42,y:20))
            border.addLine(to:CGPoint(x:10,y:38.2))
            border.addQuadCurve(to:CGPoint(x:4,y:35),control:CGPoint(x:4,y:41))
            border.closeSubpath()
            c.clip(to:border)
            func segment(_ hex:UInt32, _ a:CGPoint, _ b:CGPoint, _ d:CGPoint) {
                var p=Path();p.move(to:a);p.addLine(to:b);p.addLine(to:d);p.closeSubpath()
                c.fill(p,with:.color(Color(rgb:hex)))
            }
            c.fill(border,with:.color(Color(rgb:0xfbbc04)))
            segment(0x34a853,CGPoint(x:0,y:-5),CGPoint(x:42,y:0),CGPoint(x:0,y:41))
            segment(0xea4335,CGPoint(x:0,y:-1),CGPoint(x:42,y:40),CGPoint(x:0,y:45))
            segment(0x4285f4,CGPoint(x:0,y:-3),CGPoint(x:22,y:20),CGPoint(x:0,y:43))
        }
    }
}
struct Tile:View {
    let destination: Destination
    var action:()->Void
    @State private var over=false
    @Environment(\.isEnabled) var enabled
    var body:some View {
        Button(action:action) {
            HStack(spacing:11) {
                if destination == .play {
                    PlayLogo().frame(width:30,height:30).padding(5).background(.white,in:RoundedRectangle(cornerRadius:10))
                        .overlay(RoundedRectangle(cornerRadius:10).strokeBorder(.black.opacity(0.065)))
                } else if FileManager.default.fileExists(atPath:"/Applications/ChatGPT.app") {
                    Image(nsImage:NSWorkspace.shared.icon(forFile:"/Applications/ChatGPT.app")).resizable()
                        .frame(width:48,height:48).padding(-4)
                } else {
                    Image(systemName:"bubble.left.and.bubble.right.fill").font(.system(size:19)).foregroundStyle(.white)
                        .frame(width:40,height:40).background(.black,in:RoundedRectangle(cornerRadius:10))
                }
                Text(destination.name).font(.system(size:15,weight:.semibold))
                Spacer(minLength:4)
                Image(systemName:"arrow.up.right").font(.system(size:13,weight:.medium))
                    .foregroundStyle(over && enabled ? Color.accentColor:Color.secondary)
            }.padding(.horizontal,14).frame(maxWidth:.infinity,minHeight:69)
            .contentShape(Rectangle())
        }.buttonStyle(CardPress()).onHover { over=$0 }.opacity(enabled ? 1 : 0.48)
        .help(destination == .play ? "在模拟器中打开 Google Play" : "在模拟器中打开 ChatGPT，未安装时查看商店详情")
        .accessibilityLabel("打开 "+destination.name)
    }
}

struct PadView:View {
    @ObservedObject var model:Model
    @ObservedObject var fleet:Fleet
    var status:Color {
        switch model.report.state {
        case .running: return Color(rgb:0x56f1bb)
        case .slow,.missing,.blocked:return Color(rgb:0xffc470)
        case .booting,.checking:return Color(rgb:0x8ed8ff)
        case .off:return Color(rgb:0xbfcfdf)
        }
    }
    var icon:String {
        switch model.report.state {
        case .off: return "play.fill"
        case .blocked: return "arrow.triangle.2.circlepath"
        case .missing,.checking:return "arrow.clockwise"
        default:return "macwindow.on.rectangle"
        }
    }
    var body:some View {
        VStack(spacing:0) {
            HStack(spacing:10) {
                Spacer()
                if fleet.activeCount>=2 {
                    Button {fleet.arrange()} label:{Image(systemName:"rectangle.split.2x1").frame(width:22,height:22)}
                        .buttonStyle(.borderless).help("并排显示运行中的虚拟机").accessibilityLabel("并排显示")
                }
                Button {fleet.refresh()} label:{Image(systemName:"arrow.clockwise").frame(width:22,height:22)}
                    .buttonStyle(.borderless).help("刷新设备状态  ⌘R").accessibilityLabel("刷新设备状态")
                    .keyboardShortcut("r",modifiers:.command).disabled(model.busy)
                Menu {
                    Button("设为 Dock 默认设备"){fleet.setDefault(model)}.disabled(fleet.preferred==model.id)
                    Button("重命名…"){fleet.edit(model)}
                    Divider()
                    Button("冷启动"){model.perform(.device,cold:true)}.disabled(model.report.state != .off || model.busy)
                    Button("重新启动…"){model.request(.restart)}.disabled(!model.report.canClose || model.busy)
                    Divider()
                    Button("打开设备文件夹"){if let path=model.report.directory {NSWorkspace.shared.open(URL(fileURLWithPath:path))}}
                    Button("查看本次启动日志"){if let log=model.log{NSWorkspace.shared.open(log)}}.disabled(model.log==nil)
                    if model !== fleet.devices.first {
                        Divider()
                        Button("移除虚拟机…",role:.destructive){fleet.remove(model)}.disabled(!fleet.canRemove(model))
                    }
                } label:{Image(systemName:"ellipsis.circle").frame(width:22,height:22)}
                .menuIndicator(.hidden).menuStyle(.borderlessButton).fixedSize().help("更多操作").accessibilityLabel("更多操作")
            }.font(.system(size:15,weight:.medium)).foregroundStyle(.secondary).padding(.trailing,20)
            .frame(height:52).overlay(Text("安卓启动台").font(.system(size:14,weight:.semibold)).allowsHitTesting(false))
            VStack(alignment:.leading,spacing:0) {
                ZStack(alignment:.leading) {
                    Backdrop().hueRotation(.degrees(model === fleet.devices.first ? 0 : 72))
                    VStack(alignment:.leading,spacing:0) {
                        HStack(spacing:8) {
                            Circle().fill(status).frame(width:8,height:8).shadow(color:status.opacity(0.6),radius:4)
                            Text(model.report.state.title).font(.system(size:13,weight:.medium))
                        }.foregroundStyle(.white)
                        Text(model.label).lineLimit(1).minimumScaleFactor(0.75).frame(maxWidth:270,alignment:.leading).help(model.id).font(.system(size:29,weight:.bold,design:.rounded)).foregroundStyle(.white).padding(.top,10)
                        Text(model.report.imageSummary).font(.system(size:13,weight:.medium)).foregroundStyle(Color(rgb:0xc6d7ed)).padding(.top,3)
                        Spacer(minLength:12)
                        Button { model.perform(.device) } label:{
                            HStack(spacing:8) {
                                if model.busy {ProgressView().controlSize(.small).environment(\.colorScheme,.light)}
                                else { Image(systemName:icon).font(.system(size:14,weight:.semibold)) }
                                Text(model.mainLabel).font(.system(size:14,weight:.semibold))
                            }.padding(.horizontal,18).frame(height:38).foregroundStyle(Color(rgb:0x153054)).contentShape(Rectangle())
                        }.buttonStyle(CardPress(primary:true)).keyboardShortcut(.defaultAction)
                            .disabled(model.busy || model.report.state == .checking || (model.report.state == .booting && model.report.target==nil))
                    }.padding(.leading,26).padding(.vertical,23)
                }.frame(minHeight:198,maxHeight:310).clipShape(RoundedRectangle(cornerRadius:19,style:.continuous))
                HStack{
                    Text("快捷打开").font(.system(size:14,weight:.semibold))
                    Spacer()
                    if model.pending != nil {Button("取消等待"){model.cancelQueue()}.buttonStyle(.link)}
                }.padding(.top,21).padding(.bottom,11)
                HStack(spacing:12) {
                    if model.report.hasPlay {
                        Tile(destination:.play){model.perform(.play)}.keyboardShortcut("1",modifiers:.command)
                    }
                    Tile(destination:.chat){model.perform(.chat)}.keyboardShortcut("2",modifiers:.command)
                }.disabled(model.busy || [.checking,.missing,.slow,.blocked].contains(model.report.state) || model.pending != nil)
                HStack(spacing:7) {
                    let warn = model.minimized || !model.notice.isEmpty || [.slow,.blocked,.missing].contains(model.report.state)
                    Image(systemName:warn ? "info.circle" : "internaldrive").font(.system(size:13))
                    Text(model.message).font(.system(size:12.5)).lineLimit(2).fixedSize(horizontal:false,vertical:true).help(model.message)
                    Spacer(minLength:0)
                    if model.minimized {
                        Button("自动还原…"){model.explainRestore()}.buttonStyle(.link)
                    } else if model.report.canClose && model.report.state != .blocked {
                        Button { model.request(.power) } label:{
                            Label("关机",systemImage:"power").font(.system(size:12,weight:.medium))
                            .padding(.horizontal,3).padding(.vertical,2)
                        }.disabled(model.busy).help("关闭当前模拟器")
                    }
                }.foregroundStyle(.secondary).frame(height:50)
                Spacer(minLength:0).frame(maxHeight:1)
            }.padding(.horizontal,21)
        }.padding(.bottom,5).frame(minWidth:529,maxWidth:.infinity,minHeight:446,maxHeight:.infinity,alignment:.top)
        .background(Color(nsColor:.windowBackgroundColor).ignoresSafeArea())
        .alert(item:$model.choice) { option in
            Alert(title:Text(option.title),message:Text(model.label+" · "+model.warning),
                  primaryButton:.destructive(Text(option.action)){model.confirm(option)},
                  secondaryButton:.cancel(Text("取消")))
        }
    }
}
