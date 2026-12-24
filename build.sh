#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
base="$PWD/build"
mkdir -p "$base"
app="$base/安卓启动台.app"
iconset="$base/PadIcon.iconset"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$iconset"
compiler=(xcrun swiftc -swift-version 5 -target arm64-apple-macos14.0)
files=(Engine.swift Catalog.swift SDKManifest.swift SDKTransfer.swift SDKInstaller.swift SetupView.swift Fleet.swift WindowFocus.swift Model.swift Look.swift ManagerView.swift main.swift)
"${compiler[@]}" -D PAD_TOOLS "${files[@]}" -o "$base/Artwork"
"$base/Artwork" --icon "$base/Icon.png"
for size in 16 32 128 256 512; do
  sips -z "$size" "$size" "$base/Icon.png" --out "$iconset/icon_${size}x${size}.png" >/dev/null
  sips -z "$((2*size))" "$((2*size))" "$base/Icon.png" --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o "$app/Contents/Resources/PadIcon.icns"
cp Info.plist "$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist"
"${compiler[@]}" -O "${files[@]}" -o "$app/Contents/MacOS/AndroidPad"
codesign --force --sign - --identifier local.androidpad.mediumphone "$app"
codesign --verify --strict --verbose=2 "$app"
printf '%s\n' "$app"
