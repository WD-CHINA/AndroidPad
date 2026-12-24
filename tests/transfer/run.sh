#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/androidpad-transfer.XXXXXX")"
cleanup() {
    if [ -e "$tmp/check" ]; then unlink "$tmp/check"; fi
    rmdir "$tmp"
}
trap cleanup EXIT
xcrun swiftc -swift-version 5 -D SDK_TRANSFER_TESTS ../../Engine.swift ../../SDKTransfer.swift main.swift -o "$tmp/check"
"$tmp/check"
