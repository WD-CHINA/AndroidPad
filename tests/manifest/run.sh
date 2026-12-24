#!/bin/bash
set -euo pipefail
src="$(cd "$(dirname "$0")/../.." && pwd)"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/androidpad-manifest.XXXXXX")"
trap 'rm -f "$tmp/check"; rmdir "$tmp"' EXIT
xcrun swiftc -swift-version 5 -target arm64-apple-macos14.0 "$src/Engine.swift" "$src/SDKManifest.swift" "$src/tests/manifest/main.swift" -o "$tmp/check"
"$tmp/check" "$@"
