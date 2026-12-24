#!/bin/bash
# Link the same manager used by the portable web entry point into AppKit.
set -euo pipefail
cd "$(dirname "$0")"
case "${1:-arm64}" in
    arm64) goarch=arm64 ;;
    x86_64) goarch=amd64 ;;
    *) echo "Expected arm64 or x86_64" >&2; exit 2 ;;
esac
mkdir -p build
archive="$PWD/build/AndroidPadCore.a"
cd portable
CGO_ENABLED=1 GOOS=darwin GOARCH="$goarch" MACOSX_DEPLOYMENT_TARGET=14.0 \
  go build -buildmode=c-archive -buildvcs=false -trimpath -o "$archive" ./native
