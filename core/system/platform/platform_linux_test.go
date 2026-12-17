//go:build !android

package platform

import "testing"

// A security key is there only with all devices: not with the graphics card our manifest
// asks for, nor with input or usb, which leave /dev/hidraw out. The lines are Flatpak
// 1.16's own.
func TestAllDevicesInFlatpakInfo(t *testing.T) {
	for devices, want := range map[string]bool{
		"devices=dri;\n":       false,
		"devices=dri;all;\n":   true,
		"devices=dri;input;\n": false,
		"devices=dri;usb;\n":   false,
		"":                     false,
	} {
		info := "[Application]\nname=io.github.sudiptadeb.project-b\n\n[Context]\nshared=network;ipc;\n" + devices + "filesystems=xdg-download;\n"
		if got := allDevices(info); got != want {
			t.Errorf("%q: all devices = %v, want %v", devices, got, want)
		}
	}
}
