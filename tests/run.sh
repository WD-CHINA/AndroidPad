#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
(cd portable && go test ./... && go vet ./...)
if [ "$(uname -s)" = Darwin ]; then
    base="$PWD/build"
    source ./mac-build-flags.sh
    prepare_mac_target "$(uname -m)"
    "${compiler[@]}" "${files[@]}" tests/main.swift -o "$base/check"
    "$base/check"
fi
