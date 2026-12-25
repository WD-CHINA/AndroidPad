package core

import "path/filepath"

// The Apple silicon 37.2.13 engine can abort in a gRPC callback if the
// Netsim Wi-Fi connection closes. Use the documented legacy network mode
// for this revision. Other emulator releases retain their SDK defaults.
func (d *Devices) emulatorCompatibilityArgs() []string {
	if !d.mac || d.abi != "arm64-v8a" {
		return nil
	}
	revision := padIni(filepath.Join(d.sdk, "emulator", "source.properties"))["Pkg.Revision"]
	switch revision {
	case "37.2.13", "37.2.13.0":
		return []string{"-feature", "-WiFiPacketStream"}
	default:
		return nil
	}
}
