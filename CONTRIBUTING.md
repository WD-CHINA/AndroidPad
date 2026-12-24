# 开发与测试 · Development

## macOS

需要 Apple 芯片 Mac、Xcode 命令行工具和 macOS SDK。构建及隔离测试不需要 Google 账号。启动实际应用时，如本机缺少组件，应用会打开环境配置窗口。

Build on an Apple silicon Mac with Xcode command line tools and a macOS SDK. The offline tests use temporary homes and fixture archives. The actual app offers setup if required components are missing.

```sh
git clone https://github.com/WD-CHINA/AndroidPad.git
cd AndroidPad
./tests/run.sh
./build.sh
open "build/安卓启动台.app" --args --panel
```

| 文件 | 职责 |
| --- | --- |
| `SDKManifest.swift`、`SDKTransfer.swift` | 解析 Google 稳定版目录、HTTPS 下载、超时、取消与续传 |
| `SDKInstaller.swift`、`SetupView.swift` | 检查本机、展示条款、校验安装包、暂存解压和发布目录 |
| `Engine.swift`、`Catalog.swift` | 创建首台和后续设备、核对进程与 ADB 路由、保护数据 |
| `Fleet.swift`、`Model.swift`、`WindowFocus.swift` | 多设备任务和窗口控制 |
| `main.swift`、`ManagerView.swift`、`Look.swift` | Dock、AppKit 和 SwiftUI |

## Windows and Linux

使用 Go 1.23 或更新版本。前端由可执行文件内嵌，不需要用户安装 Go、Node.js 或单独配置 Web 服务器。

Use Go 1.23 or newer. The portable manager embeds its HTML, CSS and JavaScript and uses the Go standard library. The Bash script produces both release artifacts in `dist/` at the repository root.

```sh
cd portable
go test ./...
go vet ./...
./build.sh
```

For a native build on Windows, run the following command in PowerShell from the `portable` directory.

```powershell
go build -trimpath -buildvcs=false -ldflags="-s -w -H=windowsgui" -o AndroidPad.exe .
```

Use `go test -race ./...` where supported. To validate real package selection without fetching archives, set `ANDROIDPAD_REPO_XML` and `ANDROIDPAD_IMAGES_XML` to local copies of the [SDK index](https://dl.google.com/android/repository/repository2-3.xml) and [Google Play image index](https://dl.google.com/android/repository/sys-img/google_apis_playstore/sys-img2-3.xml). The same two files are optional arguments to `tests/manifest/run.sh` on Mac.

## 验收与报告 · Checks and reports

- 在隔离的用户目录验证全新安装和重试，确认没有授权时不会下载 SDK 压缩包。再次启动应直接复用组件。
- 修改设备路由后用两台测试设备核对启动、关机、重命名和移除。确认已有设备的数据盘保持独立。
- 提交问题时附系统版本、架构、模拟器版本和复现步骤。移除账号、路径和凭据。请勿上传 SDK、数据盘、快照或本地管理面板的会话地址。

Use disposable test devices for integration checks. Verify first launch, offline reuse and independent device routing. Redact account details, paths, credentials and session URLs. Never submit SDK archives, virtual disks or snapshots.
