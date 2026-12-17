//go:build !android

package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"projectb/crash"
	"projectb/system"
	"projectb/timeline"
)

// Linux's calls are desktop portals over D-Bus, from pure Go (docs/research/linux.md, 4), most
// of them oskit's. What has no portal yet says it isn't on this system, and every question is
// answered at once, so the managers run as they do elsewhere.

// writeClipboard is the engine's clipboard, plain text, which the library hands over at start
// (UseClipboard). Main thread.
var writeClipboard func(text string)

// UseClipboard gives CopySecret the engine's clipboard. Once, as the app starts.
func (s *System) UseClipboard(write func(text string)) { writeClipboard = write }

// CopySecret puts the text on the clipboard as Copy Link does, through the engine: no portal
// marks a clipboard entry as a secret, so it is plain text, as the desktop's other apps copy a
// password.
func (s *System) CopySecret(text string) {
	if writeClipboard == nil {
		timeline.Errorf("system: no clipboard to copy to")
		return
	}
	writeClipboard(text)
}

// CopiedText is none: only a phone's shells ask for it.
func (s *System) CopiedText(bool) (string, bool) { return "", false }

// DefaultBrowserLive is false in the Flatpak: its permission to read mimeapps.list mounts the
// file as it was when the sandbox started, so a change the desktop's settings make meanwhile,
// which replace the file, shows at the next start.
func (s *System) DefaultBrowserLive() bool { return os.Getenv("FLATPAK_ID") == "" }

// MediaOS is none: Linux keeps no permission of its own for the app's camera and microphone.
func (s *System) MediaOS() string { return "" }

// Desktop is GNOME or KDE, by XDG_CURRENT_DESKTOP, which may list several ("ubuntu:GNOME"),
// and other for the rest.
func (s *System) Desktop() string {
	for _, d := range strings.Split(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
		switch strings.ToUpper(d) {
		case "GNOME":
			return "gnome"
		case "KDE":
			return "kde"
		}
	}
	return "other"
}

// CanVerifyPerson: Linux has no check of the person a Flatpak can ask. What stands before a
// saved password here is the keyring that keeps the device key (docs/passwords.md).
func (s *System) CanVerifyPerson() bool { return false }

// verifyPerson says there is nothing to check the person with: CanVerifyPerson is false, so
// nothing asks.
func (s *System) verifyPerson(id int32, _ system.PersonCheck) {
	if answered := s.checks[id]; answered != nil {
		delete(s.checks, id)
		answered(system.NoScreenLock)
	}
}

func (s *System) cancelPerson(int32) {}

// CanUseSecurityKey: a key is a /dev/hidraw device, and the Flatpak has those only with all
// devices, which our manifest doesn't ask for and a person can give it (flatpak override
// --device=all). Flatpak writes what this run was given in /.flatpak-info; there is no such
// file outside a Flatpak, where nothing stands between the app and a key.
func (s *System) CanUseSecurityKey() bool {
	info, err := os.ReadFile("/.flatpak-info")
	return err != nil || allDevices(string(info))
}

// allDevices is whether info, a Flatpak's /.flatpak-info, gives the app all devices, as
// "devices=dri;all;".
func allDevices(info string) bool {
	for _, line := range strings.Split(info, "\n") {
		if list, ok := strings.CutPrefix(line, "devices="); ok {
			return slices.Contains(strings.Split(list, ";"), "all")
		}
	}
	return false
}

// SetDockColor and OpenFullDiskAccess are the Mac's: nothing on Linux.
func (s *System) SetDockColor(string) {}
func (s *System) OpenFullDiskAccess() {}

// Report is what a crash report says of this machine: the release, the distribution and the
// kernel, and whether it runs in the Flatpak.
func (s *System) Report(version string, _ []int) []crash.Section {
	// Inside the Flatpak, /etc/os-release is the runtime's; the host's is under /run/host.
	osName := "unknown"
	release, err := os.ReadFile("/run/host/os-release")
	if err != nil {
		release, err = os.ReadFile("/etc/os-release")
	}
	if err == nil {
		for _, line := range strings.Split(string(release), "\n") {
			if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				osName = strings.Trim(v, `"`)
			}
		}
	}
	kernel, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	inside := "no"
	if id := os.Getenv("FLATPAK_ID"); id != "" {
		inside = id
	}
	return []crash.Section{
		{Title: "Version", Text: "Project B " + version + ", " + runtime.GOOS + "/" + runtime.GOARCH + ", pid " + strconv.Itoa(os.Getpid())},
		{Title: "Linux", Text: osName + ", kernel " + strings.TrimSpace(string(kernel)) + ", Flatpak " + inside},
	}
}

// DownloadsDir is the user's Downloads folder; in the Flatpak, xdg-download (5) makes it the
// same path as outside. A desktop that names it otherwise (user-dirs.dirs) comes with step 4.
func DownloadsDir(home string) string { return filepath.Join(home, "Downloads") }

// CanScanCode: no scanner here; a code is typed.
func (s *System) CanScanCode() bool { return false }

func (s *System) scanCode(id int32, _ string) { s.scanned(id, "", false) }

func (s *System) scanCodes(string) {}

func (s *System) askBluetooth(id int32) { s.bluetoothAnswered(id, system.BluetoothRefused) }
