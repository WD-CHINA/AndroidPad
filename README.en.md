# AndroidPad

[简体中文](README.md) · [Download for macOS](https://github.com/WD-CHINA/AndroidPad/releases/latest) · [Build and test](CONTRIBUTING.md)

Launch and switch between Android virtual devices from the Mac Dock. Each device keeps its own apps, accounts and storage. AndroidPad uses SwiftUI and AppKit. Its interface is in Simplified Chinese.

<img src="docs/manager.png" width="790" alt="AndroidPad with two running virtual devices and shortcuts for the selected device">

## Requirements

Version 2.0 targets Apple silicon and macOS 14 or later. It manages **one existing AVD named `Medium_Phone_API_36.1`** and devices created from that template by AndroidPad. Other existing AVDs are outside its scope.

1. Install Android Emulator, Platform-Tools and the API 36.1 Google Play ARM64 system image in Android Studio. This version uses `~/Library/Android/sdk`.
2. In [Device Manager](https://developer.android.com/studio/run/managing-avds), create a Medium Phone with that image if you do not already have the template. Keep your existing AVDs intact.
3. Run `~/Library/Android/sdk/emulator/emulator -list-avds` and check for the exact ID above. Creating another device requires the template under `~/.android/avd` and the image at `system-images/android-36.1/google_apis_playstore/arm64-v8a/system.img` inside the SDK.

## First run

Download the arm64 ZIP from [Releases](https://github.com/WD-CHINA/AndroidPad/releases), extract it and move `安卓启动台.app` to Applications. Add it to your Dock. The app is ad hoc signed and has no Apple notarization. If macOS blocks it, you can [build from source](CONTRIBUTING.md).

- Click the Dock icon to start or focus the default device. Right-click the running launcher and choose **显示启动台** to open the manager.
- Click **＋** to create a fresh device, then **全部启动** to start all devices. Use **并排显示** once both devices are running. The second device in the preview is an example. Each new device requires its own sign-in.
- Right-click the Dock icon and choose a device by name. Right-click a sidebar row and choose **设为 Dock 默认设备** to change the default.
- Press ⌘1 for Google Play, ⌘2 for ChatGPT, ⌘N to add a device or ⌘R to refresh. If ChatGPT is missing, the launcher requests its Play Store listing.
- Use **关机** to shut down one device or **全部关机** for all. Quitting the launcher leaves running emulators open.

## Storage and permissions

AndroidPad copies selected hardware and image settings to new devices. It leaves account data, installed apps and snapshots on the original disk. Only powered-off devices created by AndroidPad can be removed through the manager. After confirmation it moves their registration and data files to the Trash together.

Accessibility access is optional. It enables restoring minimized windows and arranging devices side by side. A new ad hoc build may require a new grant. You can always move or restore the windows manually.

The app uses `/opt/homebrew/bin/adb` when available, then falls back to the SDK copy. It checks the disk owner, local port and AVD name before sending device commands. Exiting a read-only instance discards its changes.

[MIT license](LICENSE). AndroidPad is an independent project. Android, Google Play, ChatGPT and their marks belong to their respective owners.
