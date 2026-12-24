# 开发与测试 · Development

## 共享核心 · Shared core

三端共用 [Go 核心](portable/internal/core)。修改 SDK 安装、设备管理或 ADB 行为时，请在这里实现并补充隔离测试。macOS 在进程内调用静态库，Windows 和 Linux 使用本地浏览器面板。三个安装包都包含所需运行时代码。

All three apps use the same Go manager. macOS links it as a static archive. Windows and Linux import it directly from the local HTTP adapter. Keep SDK and device decisions in the shared package and platform UI code in the adapters.

| 代码 | 职责 |
| --- | --- |
| `portable/internal/core/manager.go` | 首次配置、许可确认、下载状态、设备操作和批量任务 |
| `portable/internal/core/sdk*.go` | Google 目录、镜像选择、续传、校验、解压和安装 |
| `portable/internal/core/devices.go`、`catalog*.go` | 创建和识别 AVD、保留旧版登记、路由 ADB 命令、管理数据盘 |
| `portable/internal/core/desktop.go`、`host.go`、`device_*.go` | 原生窗口的进程身份、文件锁和平台差异 |
| `portable/native/main_darwin.go`、`Core.swift` | 在 Swift 和 Go 之间传递请求和状态，管理跨语言字符串的生命周期 |
| `AppDelegate.swift`、`WindowFocus.swift`、`Fleet.swift`、`Model.swift` | Dock、原生菜单、窗口唤醒与排列、用户偏好和界面状态 |
| `portable/main.go`、`portable/web/` | Windows 和 Linux 的本地管理面板 |

## macOS

需要 Mac、Go 1.23 或更新版本、Xcode 命令行工具、macOS SDK 和图形桌面。运行 `./build.sh` 会先用 cgo 生成 `build/AndroidPadCore.a` 和对应头文件，再编译 SwiftUI 应用。测试和图标生成器使用构建机器的架构，最终应用始终面向 Apple 芯片。Intel Mac 可交叉编译，运行应用需要 Apple 芯片。

Build on a Mac with Go 1.23+, Xcode command line tools, a macOS SDK and a desktop session. The tests and artwork generator run on the host architecture. The final app targets Apple silicon even on Intel runners. The test runner uses temporary homes, local fixture archives and simulated devices. Opening the actual app uses your normal SDK and AVDs.

```sh
git clone https://github.com/WD-CHINA/AndroidPad.git
cd AndroidPad
./tests/run.sh
./build.sh
open "build/安卓启动台.app" --args --panel
```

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

Use `go test -race ./...` where supported. To validate real package selection without fetching archives, set `ANDROIDPAD_REPO_XML` and `ANDROIDPAD_IMAGES_XML` to local copies of the [SDK index](https://dl.google.com/android/repository/repository2-3.xml) and [Google Play image index](https://dl.google.com/android/repository/sys-img/google_apis_playstore/sys-img2-3.xml).

## 验收与报告 · Checks and reports

- 在隔离的用户目录验证全新安装和重试，确认没有授权时不会下载 SDK 压缩包。再次启动应直接复用组件。
- 修改设备路由后用两台测试设备核对启动、关机、重命名和移除。确认已有设备的数据盘保持独立。
- 提交问题时附系统版本、架构、模拟器版本和复现步骤。移除账号、路径和凭据。请勿上传 SDK、数据盘、快照或本地管理面板的会话地址。

Use disposable test devices for integration checks. Verify first launch, offline reuse and independent device routing. Redact account details, paths, credentials and session URLs. Never submit SDK archives, virtual disks or snapshots.

## 发布 · Releases

[GitHub Actions](.github/workflows/release.yml) 会在推送到 `main` 时分别在 macOS、Windows 和 Linux 上运行测试并打包，三个产物通过检查后才能发布。开发构建保留 7 天。

1. 更新 `Info.plist` 的短版本号和构建号，更新中英文下载链接，在 `docs/releases/v<版本号>.md` 编写发布说明。
2. 推送到 `main`，检查三个平台的构建和校验结果。
3. 在通过检查的提交上创建并推送匹配短版本号的标签，例如 `v2.2`。工作流会重新构建并将三个安装包与 `SHA256SUMS` 一起发布到 GitHub Releases。

The workflow tests and packages each platform on its own runner. A push to `main` only builds and verifies artifacts. A matching version tag publishes the three packages and their SHA-256 checksums using the release notes in `docs/releases/`.
