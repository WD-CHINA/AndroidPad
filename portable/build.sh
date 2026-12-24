#!/bin/bash
# Cross-compile the Windows executable and the portable Linux desktop archive.
set -euo pipefail
cd "$(dirname "$0")"
out="${1:-../dist}"
target="${2:-all}"
case "$target" in
    all|windows|linux) ;;
    *) echo "Usage: $0 [output-directory] [all|windows|linux]" >&2; exit 2 ;;
esac

# Use the same release number as the native app, including cross-builds.
version=$(sed -n 's|.*<key>CFBundleShortVersionString</key><string>\([^<]*\)</string>.*|\1|p' ../Info.plist)
[[ "$version" =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?$ ]] || { echo "Invalid version in Info.plist" >&2; exit 1; }
mkdir -p "$out"
export CGO_ENABLED=0 GOARCH=amd64
if [[ "$target" != linux ]]; then
    GOOS=windows go build -buildvcs=false -trimpath -ldflags='-s -w -H=windowsgui' -o "$out/AndroidPad-${version}-windows-x64.exe" .
fi
if [[ "$target" == windows ]]; then exit 0; fi

tmp="$(mktemp -d)"
trap 'rm -f "$tmp/AndroidPad" "$tmp/LICENSE"; rmdir "$tmp"' EXIT
GOOS=linux go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$tmp/AndroidPad" .
cp ../LICENSE "$tmp/LICENSE"
if tar --version | grep -q 'bsdtar'; then
    archive_opts=(--uid 0 --gid 0 --uname root --gname root)
else
    archive_opts=(--owner=0 --group=0 --numeric-owner)
fi
COPYFILE_DISABLE=1 tar "${archive_opts[@]}" -czf "$out/AndroidPad-${version}-linux-x86_64.tar.gz" -C "$tmp" AndroidPad LICENSE
