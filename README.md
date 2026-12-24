# AndroidPad · 安卓启动台

[English](README.en.md) · [下载 macOS 版](https://github.com/WD-CHINA/AndroidPad/releases/latest) · [参与开发](CONTRIBUTING.md)

从 Mac 程序坞启动、切换和并排查看多台 Android 模拟器。每台虚拟机都有独立的数据盘，可以登录不同账号。应用基于 SwiftUI 和 AppKit，界面为简体中文。

<img src="docs/manager.png" width="790" alt="安卓启动台管理面板，左侧两台设备正在运行，右侧显示安卓 1 的快捷入口和窗口控制">

> **安装前请检查**　2.0 需要一台已有的 `Medium_Phone_API_36.1` 作为模板。启动台只管理这台原机及自己创建的设备。截图中的第二台需要在本机新建。

## 准备环境

1. 使用配备 Apple 芯片的 Mac，系统版本为 macOS 14 或更高。
2. 在 Android Studio 中安装 Android Emulator、Platform-Tools 和 API 36.1 的 Google Play ARM64 系统镜像。此版本使用默认 SDK 目录 `~/Library/Android/sdk`。
3. 用 [Android Studio 设备管理器](https://developer.android.com/studio/run/managing-avds) 创建 Medium Phone，选择上述 Google Play 镜像。已有同名设备时请直接使用。运行下列命令确认输出包含 `Medium_Phone_API_36.1`。

```sh
~/Library/Android/sdk/emulator/emulator -list-avds
```

如果只有其他设备，请另外创建模板。不要改名或覆盖已有的数据盘。新建设备时，启动台会核对 `~/.android/avd` 下的模板配置和 SDK 内的 `system-images/android-36.1/google_apis_playstore/arm64-v8a/system.img`。

## 安装和双开

从 [Releases](https://github.com/WD-CHINA/AndroidPad/releases) 下载 arm64 压缩包，解压后将「安卓启动台.app」拖入「应用程序」，再拖入 Dock。发布包使用本机临时签名，未经 Apple 公证。macOS 可能阻止直接打开，也可以[从源码构建](CONTRIBUTING.md)。

1. 单击 Dock 图标启动默认设备。已运行时会切到该窗口。
2. 启动台运行时，右键点按 Dock 图标，选择「显示启动台」。点左上角的 **＋** 创建第二台设备。
3. 点「全部启动」。两台都显示「运行中」后，点右上角的「并排显示」。在第二台上单独登录需要的账号。

| 操作 | 入口 |
| --- | --- |
| 切换到指定设备 | 右键点按 Dock 图标，选择设备名称 |
| 修改单击 Dock 打开的设备 | 右键点按设备列表中的一行，选择「设为 Dock 默认设备」 |
| 打开 Google Play 或 ChatGPT | 在面板内选中设备，按 ⌘1 或 ⌘2。若未安装 ChatGPT，会请求打开商店详情页 |
| 重命名、冷启动或重启 | 选中设备，打开右上角的「更多操作」 |
| 新建或刷新 | ⌘N 新建虚拟机，⌘R 刷新状态 |
| 关机 | 在面板中选择「关机」或「全部关机」并确认。退出启动台会让模拟器继续运行 |

## 数据与权限

- 新建时只读取模板中的硬件和系统镜像配置。账号、应用数据、快照和设备标识不会复制到新机。压缩包不包含 SDK、系统镜像或用户数据。
- 移除功能仅适用于由启动台创建且已关机的设备。确认后，登记文件与整个设备目录会一起移至废纸篓。原机没有移除入口。
- 普通启动和窗口切换无需辅助功能授权。自动还原最小化窗口及并排排列需要系统的辅助功能权限。部分系统将该选项列在「隐私与安全」下的「系统与 App 保护覆盖」。临时签名变更后可能需要重新授权。也可以手动展开和移动窗口。
- 应用优先使用 `/opt/homebrew/bin/adb`，其次使用 SDK 内的 adb。通过磁盘占用进程、监听端口及 AVD 名称核对目标。遇到无窗口或只读实例时会提示处理，关闭只读实例会丢弃其改动。

## 开发与许可

[构建和自检](CONTRIBUTING.md) · [提交问题](https://github.com/WD-CHINA/AndroidPad/issues) · [MIT 许可证](LICENSE)

AndroidPad 是独立项目。Android、Google Play 和 ChatGPT 等名称与标志归各自权利人所有。
