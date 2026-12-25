# AndroidPad · 安卓启动台

[English](README.en.md) · [下载 v2.3.1](https://github.com/WD-CHINA/AndroidPad/releases/tag/v2.3.1) · [构建与测试](CONTRIBUTING.md)

在电脑上管理带 Google Play 的 Android 虚拟机。**首次启动会检查本机环境，确认 Google 许可条款后自动下载缺少的 SDK 组件、创建第一台设备并启动。** 无需预装 Android Studio、Java 或手动配置 AVD。

从 v2.2 开始，macOS、Windows 和 Linux 版本共用[同一套 Go 核心](portable/internal/core)，统一处理 SDK 安装、虚拟机管理和 ADB 操作。macOS 通过静态链接保留 SwiftUI 原生界面和 Dock 功能，Windows 和 Linux 继续使用本机网页面板。

<img src="docs/manager.png" width="790" alt="macOS 设备管理器中有两台正在运行的 Android 虚拟机">

## 选择下载版本

| 系统 | 下载 | 打开方式 |
| --- | --- | --- |
| macOS 14 及以上 · Apple 芯片 | [macOS ARM64](https://github.com/WD-CHINA/AndroidPad/releases/download/v2.3.1/AndroidPad-2.3.1-macos-arm64.zip) | 解压，将「安卓启动台.app」移到「应用程序」后打开 |
| Windows · Intel / AMD 64 位 | [Windows x64](https://github.com/WD-CHINA/AndroidPad/releases/download/v2.3.1/AndroidPad-2.3.1-windows-x64.exe) | 双击运行便携版 EXE，保留该文件供下次使用 |
| Linux 图形桌面 · Intel / AMD 64 位 | [Linux x86_64](https://github.com/WD-CHINA/AndroidPad/releases/download/v2.3.1/AndroidPad-2.3.1-linux-x86_64.tar.gz) | 解压后运行目录里的 `./AndroidPad`，需有默认浏览器和 `xdg-open` |

macOS 版使用本机临时签名，未经 Apple 公证。Windows 版未做商业代码签名。系统可能提示未知开发者。可以[核对 SHA-256](https://github.com/WD-CHINA/AndroidPad/releases/download/v2.3.1/SHA256SUMS) 或[自行构建](CONTRIBUTING.md)。

## 第一次打开

1. 确保能访问 Google 的 Android SDK 下载服务器，建议预留至少 12 GB 可用空间。Windows 需要启用 CPU 虚拟化和 Windows 虚拟机监控程序平台，Linux 需要可用的 KVM 和图形桌面。详见 [Google 的硬件加速说明](https://developer.android.com/studio/run/emulator-acceleration)。
2. 查看安装清单和各项许可条款。确认后，应用会从 Google 官方仓库下载 Android SDK Platform-Tools、Android Emulator 和 API 36.1 Google Play 系统镜像。全新安装约需下载 2.4 GB，实际大小以界面为准。
3. 下载完成后自动校验、解压并创建「安卓 1」。模拟器首次开机需要一些时间。进入 Google Play 后，在模拟器内登录自己的账号。
4. 需要双开时，打开管理面板，点 **＋** 创建第二台，再点「全部启动」。新设备使用独立数据盘，需单独登录。ChatGPT 快捷入口会启动已安装的应用，未安装时会尝试打开商店详情页。

在 Apple 芯片 Mac 上，新建窗口可分别选 Android 版本、Google Play 和 WebView。工具会安装缺失的官方镜像并用临时虚拟机验证，成功后才登记使用空数据盘的新设备。自定义 WebView 在 AOSP 调试镜像中制备，83 使用 AOSP 构建，89、99、100 使用 Bromite 构建。Google Play 镜像只验证其系统实际支持的 WebView。

<img src="docs/setup.png" width="490" alt="macOS 首次配置窗口，显示三项下载和 Google 许可条款">

## 管理设备

**macOS**　单击应用或 Dock 图标打开启动台。右键点按 Dock 图标并选择设备名称，可以启动或唤醒该设备。右键点按列表中的设备可以更改默认设备。按 ⌘N 新建、⌘R 刷新、⌘1 打开 Google Play、⌘2 打开 ChatGPT。并排排列和自动还原最小化窗口需要辅助功能权限，升级后可能需要重新授权。

**Windows 和 Linux**　启动程序会在默认浏览器中打开这台电脑上的管理面板，模拟器在独立窗口中运行。服务仅监听 `127.0.0.1`。地址中的会话凭据只供本机使用，请勿分享。重新运行程序可再次打开面板。关掉网页后，安装任务会继续，管理服务空闲约三分钟后退出。

三端都支持独立启动、关机、重命名和批量操作。关闭管理器不会自动关闭运行中的模拟器。移除只对已关机且由启动台创建的非主设备开放，需要二次确认。macOS 将设备移至废纸篓，Windows 和 Linux 则移至设备目录下的 `AndroidPad-Recovery`。

## 目录与升级

| 内容 | 路径 |
| --- | --- |
| macOS SDK | `~/Library/Android/sdk` |
| Windows SDK | `%LOCALAPPDATA%\Android\Sdk` |
| Linux SDK | `~/Android/Sdk` |
| 虚拟机 | 用户主目录下的 `.android/avd` |

Windows 和 Linux 优先读取指向绝对路径的 `ANDROID_HOME`，其次读取 `ANDROID_SDK_ROOT`。应用不会修改全局环境变量。已有完整组件会被复用。安装中断后可重试，服务器支持时会续传。已有目录损坏或同名配置冲突时会提示处理，避免覆盖用户数据。

macOS 沿用 2.0 和 2.1 版的 `Medium_Phone_API_36.1` 和由启动台创建的设备。Windows 和 Linux 使用 `AndroidPad_1` 作为主设备。其他工具创建的任意 AVD 不会自动加入列表。安装包不附带 SDK、系统镜像、应用或账号数据。

## 许可

[MITNC-1.0 许可证](LICENSE) · [报告问题](https://github.com/WD-CHINA/AndroidPad/issues)

AndroidPad 是独立项目。Google 的 SDK 和系统镜像受各自的[许可条款](https://developer.android.com/studio/terms)约束。Android、Google Play 和 ChatGPT 等名称与标志归各自权利人所有。
