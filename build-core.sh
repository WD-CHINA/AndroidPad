#!/bin/bash
# Link the same manager used by the portable web entry point into AppKit.
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p build
archive="$PWD/build/AndroidPadCore.a"
cd portable
CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 MACOSX_DEPLOYMENT_TARGET=14.0 \
  go build -buildmode=c-archive -buildvcs=false -trimpath -o "$archive" ./native
