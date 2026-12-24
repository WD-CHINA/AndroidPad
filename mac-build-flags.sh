# Shared flags for the native app, artwork generator and isolated Swift/Go tests.
files=(Core.swift SetupView.swift Fleet.swift WindowFocus.swift Model.swift Look.swift ManagerView.swift AppDelegate.swift)

prepare_mac_target() {
    local arch="$1"
    ./build-core.sh "$arch"
    compiler=(xcrun swiftc -whole-module-optimization -swift-version 5 -target "$arch-apple-macos14.0"
        -import-objc-header "$base/AndroidPadCore.h" "$base/AndroidPadCore.a"
        -framework Security -framework SystemConfiguration -framework CoreFoundation)
}
