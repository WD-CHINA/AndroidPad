#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
base="$PWD/build"
mkdir -p "$base"
app="$base/安卓启动台.app"
iconset="$base/PadIcon.iconset"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" "$iconset"
source ./mac-build-flags.sh
# The icon generator runs on the build host. The distributed app always targets Apple silicon.
host_arch=$(uname -m)
prepare_mac_target "$host_arch"
files+=(main.swift)
"${compiler[@]}" -D PAD_TOOLS "${files[@]}" -o "$base/Artwork"
"$base/Artwork" --icon "$base/Icon.png"
for size in 16 32 128 256 512; do
  sips -z "$size" "$size" "$base/Icon.png" --out "$iconset/icon_${size}x${size}.png" >/dev/null
  sips -z "$((2*size))" "$((2*size))" "$base/Icon.png" --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o "$app/Contents/Resources/PadIcon.icns"
cp Info.plist "$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist"
if [[ "$host_arch" != arm64 ]]; then
    prepare_mac_target arm64
fi
"${compiler[@]}" -O "${files[@]}" -o "$app/Contents/MacOS/AndroidPad"
codesign --force --sign - --identifier local.androidpad.mediumphone "$app"
codesign --verify --strict --verbose=2 "$app"
printf '%s\n' "$app"
