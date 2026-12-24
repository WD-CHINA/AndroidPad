#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
(cd portable && go test ./... && go vet ./...)
if [ "$(uname -s)" = Darwin ]; then
    base="$PWD/build"
    ./build-core.sh
    source ./mac-build-flags.sh
    "${compiler[@]}" "${files[@]}" tests/main.swift -o "$base/check"
    "$base/check"
fi
