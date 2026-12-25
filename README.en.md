# AndroidPad

[简体中文](README.md) · [Releases](https://github.com/WD-CHINA/AndroidPad/releases) · [Build and test](CONTRIBUTING.md)

Manage multiple Android virtual devices with Google Play. On first launch, AndroidPad checks for existing components. After you review and accept the applicable Google terms, it downloads the missing SDK tools and system image, creates the first AVD and starts it. No separate Android Studio or Java installation is required. The interface is in Simplified Chinese.

Since v2.2, AndroidPad uses [one Go core](portable/internal/core) for SDK setup, AVD management and ADB commands on all three platforms. macOS links it into the native SwiftUI app and keeps its Dock integration. Windows and Linux use the same core with a local browser panel.

<img src="docs/manager.png" width="790" alt="The native macOS manager with two running Android devices">

## Downloads

| Platform | Installation |
| --- | --- |
| [macOS 14+, Apple silicon](https://github.com/WD-CHINA/AndroidPad/releases/download/v2.3.1/AndroidPad-2.3.1-macos-arm64.zip) | Extract the ZIP and move `安卓启动台.app` to Applications. |
| [Windows x64](https://github.com/WD-CHINA/AndroidPad/releases/download/v2.3.1/AndroidPad-2.3.1-windows-x64.exe) | Run the portable EXE. |
| [Linux x86_64](https://github.com/WD-CHINA/AndroidPad/releases/download/v2.3.1/AndroidPad-2.3.1-linux-x86_64.tar.gz) | Extract and run `./AndroidPad` on a graphical desktop with a browser and `xdg-open`. |

The Mac build is ad hoc signed without notarization. The Windows build is unsigned. Your OS may show a warning. [Verify the checksums](https://github.com/WD-CHINA/AndroidPad/releases/download/v2.3.1/SHA256SUMS) or [build locally](CONTRIBUTING.md).

## First use

- Allow about 12 GB of free space and access to Google's SDK servers. Windows needs hardware virtualization and Windows Hypervisor Platform. Linux needs access to KVM and a graphical session. See [Google’s acceleration guide](https://developer.android.com/studio/run/emulator-acceleration).
- Review the licenses, then start installation. A fresh download is about 2.4 GB. The launcher verifies the sizes and checksums of Platform-Tools, Android Emulator and the API 36.1 Google Play image. Retry an interrupted download to resume where supported.
- Sign in to Google Play inside the emulator. Use **＋** and **全部启动** to create another device and start both. Each has independent storage. ChatGPT opens its Play Store listing when the app is missing.
- **Mac** — Click the app or its Dock icon to open the manager. To start or focus a device directly, right-click the running launcher in the Dock and choose the device. Accessibility access is optional for restoring minimized windows and arranging them side by side.
- **Windows and Linux** — A local management page opens in your browser. Emulators run in their own windows. The local service binds only to `127.0.0.1`. Keep the session URL private. Launch the program again to reopen the page. Closing the tab leaves downloads running. The service exits after about three idle minutes.

On Apple silicon, select the Android release, Google Play preference and WebView version independently when creating a device. AndroidPad installs missing official images and verifies the configuration in a disposable headless emulator before registering an AVD with an empty data disk. Custom WebView builds are prepared in AOSP debug images. Version 83 uses the AOSP build, and versions 89, 99 and 100 use Bromite. Google Play images are checked against the provider they actually support.

## Existing environments

The Mac SDK lives in `~/Library/Android/sdk`, the Windows SDK in `%LOCALAPPDATA%\Android\Sdk`, and the Linux SDK in `~/Android/Sdk`. Windows and Linux respect absolute paths in `ANDROID_HOME` or `ANDROID_SDK_ROOT`, in that order. Global environment variables remain unchanged.

Devices live in `.android/avd` under your home directory. The native Mac launcher keeps the 2.0 and 2.1 template `Medium_Phone_API_36.1` and its managed devices. The portable editions create `AndroidPad_1`. Conflicting device registrations and incomplete SDK folders are preserved for manual review. Removing a powered-off secondary device moves it to the Trash on Mac or to `AndroidPad-Recovery` under the AVD directory on Windows and Linux.

[MITNC-1.0 license](LICENSE). Google SDK components and system images are fetched independently under [Google's terms](https://developer.android.com/studio/terms). AndroidPad is an independent project. All third-party marks belong to their respective owners.
