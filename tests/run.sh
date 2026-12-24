#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build
xcrun swiftc -swift-version 5 Engine.swift tests/main.swift -o build/check
./build/check
./tests/catalog/run.sh
./tests/manifest/run.sh
./tests/transfer/run.sh
xcrun swiftc -swift-version 5 Engine.swift Catalog.swift SDKManifest.swift SDKTransfer.swift SDKInstaller.swift tests/installer/main.swift -o build/check-installer
./build/check-installer
