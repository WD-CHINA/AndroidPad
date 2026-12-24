import AppKit
import ApplicationServices

// Only inspect the emulator's own windows. Never prompt for accessibility on launch.
enum WindowFocus {
    static func hasCollapsedPhone(_ pid:pid_t) -> Bool {
        let windows=CGWindowListCopyWindowInfo([.optionAll,.excludeDesktopElements],kCGNullWindowID) as? [[String:Any]] ?? []
        var found=false
        for w in windows where w[kCGWindowOwnerPID as String] as? Int32 == pid {
            guard let box=w[kCGWindowBounds as String] as? [String:Any],
                  let width=box["Width"] as? Double, let height=box["Height"] as? Double,
                  width>120, height>120 else {continue}
            if w[kCGWindowIsOnscreen as String] as? Bool == true {return false}
            if max(width,height)/min(width,height)>1.35 {found=true}
        }
        return found
    }

    static var allowed:Bool {AXIsProcessTrusted()}
    private static func attribute(_ win:AXUIElement,_ key:String)->CFTypeRef? {
        var item:CFTypeRef?
        guard AXUIElementCopyAttributeValue(win,key as CFString,&item) == .success else{return nil}
        return item
    }
    private static func phone(_ pid:pid_t,_ id:String)->AXUIElement? {
        guard allowed,let host=NSRunningApplication(processIdentifier:pid),!host.isTerminated,
              host.executableURL?.lastPathComponent.hasPrefix("qemu-system-")==true else{return nil}
        let app=AXUIElementCreateApplication(pid)
        AXUIElementSetMessagingTimeout(app,1.2)
        guard let wins=attribute(app,kAXWindowsAttribute) as? [AXUIElement] else{return nil}
        let pattern="(?<![A-Za-z0-9_.-])"+NSRegularExpression.escapedPattern(for:id)+"(?![A-Za-z0-9_.-])"
        return wins.first {win in
            guard let title=attribute(win,kAXTitleAttribute) as? String else{return false}
            return title.range(of:pattern,options:.regularExpression) != nil
        }
    }
    static func unminimize(_ pid:pid_t, avd:String) -> Bool {
        guard let win=phone(pid,avd),attribute(win,kAXMinimizedAttribute) as? Bool==true,
              AXUIElementSetAttributeValue(win,kAXMinimizedAttribute as CFString,kCFBooleanFalse) == .success else{return false}
        AXUIElementPerformAction(win,kAXRaiseAction as CFString)
        return true
    }
    // Keep the toolbar space next to each device. Do not resize the guest or change its density.
    static func arrange(_ targets:[(pid_t,String)]) throws {
        guard allowed else {throw Failure("请先允许启动台控制模拟器窗口。")}
        guard let screen=NSScreen.screens.first else {throw Failure("无法识别主显示器。")}
        let boxes:[(AXUIElement,CGSize)]=targets.compactMap {pid,id in
            var size=CGSize.zero
            guard let win=phone(pid,id),let v=attribute(win,kAXSizeAttribute),
                  CFGetTypeID(v)==AXValueGetTypeID(),
                  AXValueGetValue(v as! AXValue,.cgSize,&size),min(size.width,size.height)>120 else{return nil}
            return (win,size)
        }
        guard boxes.count>=2,boxes.count==targets.count else {throw Failure("窗口还未就绪，请稍后重试。")}
        let space=screen.visibleFrame
        let gap:CGFloat=74
        let width=boxes.reduce(CGFloat(0)){$0+$1.1.width+gap}
        guard width <= space.width,boxes.allSatisfy({$0.1.height<=space.height}) else {throw Failure("屏幕放不下所有窗口，请先缩小模拟器窗口。")}
        var x=space.midX-width/2
        for (win,size) in boxes {
            if attribute(win,kAXMinimizedAttribute) as? Bool==true {
                AXUIElementSetAttributeValue(win,kAXMinimizedAttribute as CFString,kCFBooleanFalse)
            }
            let y=screen.frame.maxY-space.maxY+(space.height-size.height)/2
            var point=CGPoint(x:x.rounded(),y:y.rounded())
            guard let value=AXValueCreate(.cgPoint,&point),
                  AXUIElementSetAttributeValue(win,kAXPositionAttribute as CFString,value) == .success else {throw Failure("暂时无法移动窗口，请检查辅助功能权限。")}
            AXUIElementPerformAction(win,kAXRaiseAction as CFString)
            x+=size.width+gap
        }
    }
}
