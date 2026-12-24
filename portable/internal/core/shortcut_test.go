package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Keep padFake's device discovery and use a dedicated script for launcher
// resolution. The target is deliberately the second emulator in adb devices.
const shortcutADB = `#!/bin/sh
set -eu
cd "$ANDROID_SDK_ROOT"
case "$*" in
  *" shell cmd package "*|*" shell pm "*|*" shell am start "*) ;;
  *) exec ./platform-tools/routes "$@" ;;
esac
echo "$*" >> shortcuts
[ "$1" = -s ] && [ "$2" = emulator-5556 ] || exit 9
read -r scenario < scenario
shift 2
case "$*" in
  "shell cmd package resolve-activity --brief -a android.intent.action.MAIN -c android.intent.category.LAUNCHER -p com.openai.chatgpt")
    case "$scenario" in
      absent|no-play|lookup-error|inconsistent|unresolved) exit 1 ;;
      replaced) echo Other > emulator-5556; echo 'com.openai.chatgpt/.LauncherAlias' ;;
      foreign) echo 'com.example.chat/.MainActivity' ;;
      invalid) echo 'com.openai.chatgpt/.Bad Activity' ;;
      *) printf 'priority=0 match=0x108000\r\ncom.openai.chatgpt/.LauncherAlias\r\n' ;;
    esac ;;
  "shell pm path com.openai.chatgpt")
    case "$scenario" in absent|no-play|lookup-error|inconsistent) exit 1 ;; esac
    echo 'package:/data/app/chat/base.apk' ;;
  "shell pm list packages com.openai.chatgpt")
    case "$scenario" in
      lookup-error) exit 1 ;;
      absent|no-play) exit 0 ;;
      *) echo 'package:com.openai.chatgpt' ;;
    esac ;;
  "shell pm path com.android.vending")
    [ "$scenario" != no-play ] || exit 1
    echo 'package:/system/priv-app/Play/base.apk' ;;
  "shell am start "*)
    case "$scenario" in
      launch-error) echo 'Error: activity unavailable' ;;
      transport-error) exit 1 ;;
      *) echo 'Starting: fixture' ;;
    esac ;;
  *) exit 3 ;;
esac
`

func TestChatShortcut(t *testing.T) {
	const launch = "shell am start -f 0x10200000 -a android.intent.action.MAIN -c android.intent.category.LAUNCHER -n com.openai.chatgpt/"
	const store = "shell am start -f 0x10200000 -a android.intent.action.VIEW -d market://details?id=com.openai.chatgpt -p com.android.vending"
	for _, tc := range []struct {
		scenario, intent string
		wantErr          bool
	}{
		{"resolved", launch + ".LauncherAlias", false},
		{"unresolved", launch + ".MainActivity", false},
		{"foreign", launch + ".MainActivity", false},
		{"invalid", launch + ".MainActivity", false},
		{"launch-error", launch + ".LauncherAlias", true},
		{"transport-error", launch + ".LauncherAlias", true},
		{"absent", store, false},
		{"no-play", "", true},
		{"lookup-error", "", true},
		{"inconsistent", "", true},
		{"replaced", "", true},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			d := padFake(t)
			adb := d.binary("platform-tools", "adb")
			padMust(t, os.Rename(adb, filepath.Join(d.sdk, "platform-tools", "routes")))
			padTestWrite(t, adb, shortcutADB)
			fake := func(file, text string) { padTestWrite(t, filepath.Join(d.sdk, file), text+"\n") }
			fake("scenario", tc.scenario)
			fake("serials", "emulator-5554 device\nemulator-5556 device")
			fake("emulator-5554", padPrimary)
			fake("emulator-5556", "AndroidPad_2")
			err := d.Action("AndroidPad_2", "chat", "")
			calls := string(ReadSmallFile(filepath.Join(d.sdk, "shortcuts")))
			if (err != nil) != tc.wantErr || calls == "" {
				t.Fatalf("chat returned %v, calls:\n%s", err, calls)
			}
			const target = "-s emulator-5556 "
			var launches []string
			for _, line := range strings.Split(strings.TrimSpace(calls), "\n") {
				if !strings.HasPrefix(line, target) {
					t.Fatalf("wrong route: %s", line)
				}
				if strings.Contains(line, " shell am start ") {
					launches = append(launches, strings.TrimPrefix(line, target))
				}
			}
			if strings.Join(launches, "\n") != tc.intent {
				t.Fatalf("wanted %q, got:\n%s", tc.intent, calls)
			}
		})
	}
}
