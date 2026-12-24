#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build
xcrun swiftc -swift-version 5 Engine.swift tests/main.swift -o build/check
./build/check
./tests/catalog/run.sh
