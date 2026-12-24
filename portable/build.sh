#!/bin/bash
# Cross-compile the Windows executable and the portable Linux desktop archive.
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p ../dist
export CGO_ENABLED=0 GOARCH=amd64
GOOS=windows go build -buildvcs=false -trimpath -ldflags='-s -w -H=windowsgui' -o ../dist/AndroidPad-2.1-windows-x64.exe .
tmp="$(mktemp -d)"
trap 'rm -f "$tmp/AndroidPad" "$tmp/LICENSE"; rmdir "$tmp"' EXIT
GOOS=linux go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$tmp/AndroidPad" .
cp ../LICENSE "$tmp/LICENSE"
if tar --version | grep -q 'bsdtar'; then
    archive_opts=(--uid 0 --gid 0 --uname root --gname root)
else
    archive_opts=(--owner=0 --group=0 --numeric-owner)
fi
COPYFILE_DISABLE=1 tar "${archive_opts[@]}" -czf ../dist/AndroidPad-2.1-linux-x86_64.tar.gz -C "$tmp" AndroidPad LICENSE
