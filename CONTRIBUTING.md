# 开发与测试 · Development

在 Apple 芯片 Mac 上安装 Xcode 命令行工具及 macOS SDK。构建和自检不需要登录 Google 账号。运行应用所需的模拟器环境见 [README](README.md)。

Use an Apple silicon Mac with the Xcode command line tools and macOS SDK. Build and run the isolated checks from the repository root. See [runtime requirements](README.en.md) before launching the app.

```sh
git clone https://github.com/WD-CHINA/AndroidPad.git
cd AndroidPad
./tests/run.sh
./build.sh
open "build/安卓启动台.app" --args --panel
```

| 位置 | 职责 |
| --- | --- |
| `Engine.swift` | 核对 AVD、进程和 ADB 目标，启动或关闭设备 |
| `Catalog.swift` | 读取模板白名单，创建独立设备，校验移除条件 |
| `Fleet.swift` 和 `Model.swift` | 管理设备选择、默认设备和每台设备的任务 |
| `WindowFocus.swift` | 还原和排列指定的模拟器窗口 |
| `main.swift`、`ManagerView.swift` 和 `Look.swift` | AppKit 菜单、Dock 和 SwiftUI 面板 |

`tests/main.swift` checks command timeouts, launch targets and device identification. `tests/catalog/run.sh` runs against a temporary home directory and substitutes a local test folder for the macOS Trash. These checks leave real virtual devices untouched.

修改设备识别或窗口控制后，请使用测试设备验证双开和最小化还原。提交问题时，附上 macOS、芯片和模拟器版本及复现步骤。请移除账号、私人路径、设备标识和日志中的凭据，勿上传数据盘或快照。

For window or device-routing changes, test two disposable AVDs. Include reproduction steps in bug reports. Redact private paths, account information, device identifiers and credentials. Keep AVD disks and snapshots out of issues and pull requests.
