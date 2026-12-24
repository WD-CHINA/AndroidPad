#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
src=../..
# Send deletion to an isolated mock directory instead of touching the user's Trash.
tmp="$(mktemp -d "$PWD/build.XXXXXX")"
trap 'rm -f "$tmp/Catalog.swift" "$tmp/check"; rmdir "$tmp"' EXIT
sed 's/try fm.trashItem(at: box, resultingItemURL: nil)/try fm.moveItem(at: box, to: homeURL.appendingPathComponent(".Trash"))/' "$src/Catalog.swift" > "$tmp/Catalog.swift"
if grep -q 'trashItem(' "$tmp/Catalog.swift"; then exit 2; fi
swiftc -swift-version 5 "$src/Engine.swift" "$tmp/Catalog.swift" main.swift -o "$tmp/check"
"$tmp/check"
