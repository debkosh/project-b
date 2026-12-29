// Package platform is system.System on the OS the core runs on: the Mac's in Objective-C beside
// the Go, Android's through Java, which go_table.c reaches over JNI (docs/layers.md). Only the
// core's library, core/cmd/lib, links it; everything else in core/ sees system.System.
package platform

/*
#include <stdint.h>
*/
import "C"

import (
	"os"
	"slices"

	"github.com/debkosh/project-b/oskit/launcher"
	"github.com/debkosh/project-b/oskit/media"
	"github.com/debkosh/project-b/oskit/notify"
	"github.com/debkosh/project-b/oskit/open"

	"projectb/system"
	"projectb/timeline"
)

// madeUpLocation is the switch of a driven run that gives its pages a made-up position, through
// DevTools: macOS isn't asked then, and goes on keeping the real one.
const madeUpLocation = "--pb-made-up-location"

// System is this OS's system.System. There is one, as there is one OS: New returns it.
type System struct {
	// notes are the OS's notifications (oskit/notify), and opener its opening of files and
	// links (oskit/open).
	notes  notify.Notifier
	opener open.Opener
	// media is the OS's own camera and microphone permission (oskit/media).
	media media.Media
	// launchers are the icons of installed sites (oskit/launcher).
	launchers launcher.Launchers
	// checks are the checks of the person the OS has not answered, by the number that
	// crosses with its answer, and lastCheck the last number given. Main thread.
	checks    map[int32]func(system.Verdict)
	lastCheck int32
	// scans are the scans of a code the OS has not answered, as checks are.
	scans    map[int32]func(string, bool)
	lastScan int32
	// readCode words a code for the open scanner of any kind, and codePressed hears its
	// button; bluetooth are the questions about it not yet answered, as checks are.
	readCode      func(string) system.ScanPanel
	codePressed   func(text, action string)
	bluetooth     map[int32]func(system.Bluetooth)
	lastBluetooth int32
}

var the = &System{notes: notify.New(), opener: open.New(), media: media.New(), launchers: launcher.New("dev.projectb.browser", launcherFailed)}

var _ system.System = the

// New is this OS's system.System.
func New() *System { return the }

func launcherFailed(err error) { timeline.Errorf("launcher: %v", err) }

func (s *System) HasLaunchers() bool { return s.launchers.Works() }
func (s *System) SetLauncher(l launcher.Entry, answered func(launcher.Answer)) {
	s.launchers.Set(l, answered)
}
func (s *System) RemoveLauncher(id string)                { s.launchers.Remove(id) }
func (s *System) OnLauncherOpened(opened func(id string)) { s.launchers.OnOpened(opened) }
func (s *System) LauncherWindow(id string) string         { return s.launchers.Window(id) }
func (s *System) SetLauncherBadge(id string, count int64) { s.launchers.SetBadge(id, count) }

func (s *System) SetDockBadge(label string) { s.notes.SetBadge(label) }

func (s *System) NotificationsAllowed() bool { return s.notes.Allowed() }

func (s *System) AskNotifications(answered func(allowed bool)) { s.notes.Ask(answered) }

func (s *System) ShowNotification(n system.Notification) {
	note := notify.Note{ID: n.ID, Group: n.Group, Title: n.Title, Subtitle: n.Subtitle, Body: n.Body, Ongoing: n.Ongoing, Progress: n.Progress, Quiet: n.Quiet, Closes: n.Closes}
	for _, a := range n.Actions {
		note.Actions = append(note.Actions, notify.Action{ID: a.ID, Label: a.Label})
	}
	s.notes.Show(note)
}

func (s *System) RemoveNotification(id string) { s.notes.Remove(id) }

func (s *System) OnNotificationClicked(clicked func(id, action string)) { s.notes.OnClick(clicked) }

func (s *System) OpenFile(path string)                   { s.opener.OpenFile(path) }
func (s *System) RevealFile(path string)                 { s.opener.Reveal(path) }
func (s *System) FileExists(path string) bool            { return s.opener.Exists(path) }
func (s *System) ReadFile(path string) (*os.File, error) { return s.opener.Read(path) }
func (s *System) OpenLink(link string, answered func(bool)) {
	s.opener.OpenLink(link, answered)
}
func (s *System) OpenDateSettings()                     { s.opener.OpenDateSettings() }
func (s *System) IsDefaultBrowser() bool                { return s.opener.IsDefaultBrowser() }
func (s *System) AskDefaultBrowser(answered func(bool)) { s.opener.AskDefaultBrowser(answered) }
func (s *System) MediaAllowed(kind string) bool {
	return kind == media.Location && slices.Contains(os.Args, madeUpLocation) || s.media.Allowed(kind)
}
func (s *System) MediaOff(kind string) bool { return s.media.Off(kind) }
func (s *System) AskMedia(kinds []string, answered func(map[string]bool)) {
	s.media.Ask(kinds, answered)
}
func (s *System) OpenMediaSettings(kind string)         { s.media.OpenSettings(kind) }
func (s *System) OnMediaReturn(returned func())         { s.media.OnReturn(returned) }
func (s *System) OnOpenURLs(opened func(urls []string)) { s.opener.OnOpenURLs(opened) }
func (s *System) OnReopened(reopened func())            { s.opener.OnReopened(reopened) }

// VerifyPerson asks the OS to check the person, as verifyPerson does it on this OS.
func (s *System) VerifyPerson(check system.PersonCheck, answered func(system.Verdict)) (cancel func()) {
	if s.checks == nil {
		s.checks = map[int32]func(system.Verdict){}
	}
	s.lastCheck++
	id := s.lastCheck
	s.checks[id] = answered
	s.verifyPerson(id, check)
	return func() {
		if _, waiting := s.checks[id]; waiting {
			delete(s.checks, id)
			s.cancelPerson(id)
		}
	}
}

// ScanCode opens the scanner, as scanCode does it on this OS.
func (s *System) ScanCode(prompt string, answered func(text string, ok bool)) {
	if s.scans == nil {
		s.scans = map[int32]func(string, bool){}
	}
	s.lastScan++
	s.scans[s.lastScan] = answered
	s.scanCode(s.lastScan, prompt)
}

// ScanCodes opens the scanner of any code, as scanCodes does it on this OS.
func (s *System) ScanCodes(look string, read func(text string) system.ScanPanel, pressed func(text, action string)) {
	s.readCode, s.codePressed = read, pressed
	s.scanCodes(look)
}

// AskBluetooth asks for Bluetooth, as askBluetooth does it on this OS.
func (s *System) AskBluetooth(answered func(system.Bluetooth)) {
	if s.bluetooth == nil {
		s.bluetooth = map[int32]func(system.Bluetooth){}
	}
	s.lastBluetooth++
	s.bluetooth[s.lastBluetooth] = answered
	s.askBluetooth(s.lastBluetooth)
}

// bluetoothAnswered ends question id about Bluetooth.
func (s *System) bluetoothAnswered(id int32, b system.Bluetooth) {
	if answered := s.bluetooth[id]; answered != nil {
		delete(s.bluetooth, id)
		answered(b)
	}
}

// scanned ends scan id with what it read, or with ok false.
func (s *System) scanned(id int32, text string, ok bool) {
	if answered := s.scans[id]; answered != nil {
		delete(s.scans, id)
		answered(text, ok)
	}
}

// PBSystemCodeScanned is the OS saying how scan id ended, on the main thread: the code's
// text, or ok 0 when the person left the scanner or it couldn't open.
//
//export PBSystemCodeScanned
func PBSystemCodeScanned(id C.int32_t, text *C.char, ok C.int) {
	the.scanned(int32(id), C.GoString(text), ok != 0)
}

// PBSystemPersonVerified is the OS saying how check id of the person ended, on the main
// thread: 0 verified, 1 not, 2 no screen lock. One taken back meanwhile says nothing.
//
//export PBSystemPersonVerified
func PBSystemPersonVerified(id C.int32_t, verdict C.int) {
	if answered := the.checks[int32(id)]; answered != nil {
		delete(the.checks, int32(id))
		answered(system.Verdict(verdict))
	}
}
