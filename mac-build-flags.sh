# Shared flags for the native app and the isolated Swift/Go tests.
compiler=(xcrun swiftc -whole-module-optimization -swift-version 5 -target arm64-apple-macos14.0
    -import-objc-header "$base/AndroidPadCore.h" "$base/AndroidPadCore.a"
    -framework Security -framework SystemConfiguration -framework CoreFoundation)
files=(Core.swift SetupView.swift Fleet.swift WindowFocus.swift Model.swift Look.swift ManagerView.swift AppDelegate.swift)
