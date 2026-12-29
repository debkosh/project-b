// Package system is the Go core's door to the OS: what the managers ask of the OS itself, apart
// from the engine, which only shows pages (docs/layers.md). Each OS has its own implementation,
// in system/platform, which only the core's library links; mocksystem is the tests' and the
// mock engine's. This package is the interface alone, so the managers build and test with no cgo.
//
// Threading: every call is made on the main thread, and an implementation hops to the thread
// its OS wants itself. Each answer runs on the main thread exactly once for each question
// asked, after the call that asked has returned.
package system

import (
	"os"
	"sync"

	"github.com/debkosh/project-b/oskit/launcher"

	"projectb/crash"
)

// System is what the managers ask of the OS.
type System interface {
	// OpenFile opens a file as the OS would, in the app it opens with. RevealFile shows it in
	// the file manager: Finder on the Mac, the Downloads app on a phone.
	OpenFile(path string)
	RevealFile(path string)
	// FileExists says whether a file the app saved is still there: a path in the file system,
	// or a phone's content:// copy in its shared Downloads, which deleting it in the Files app
	// takes away (oskit/open's Exists). What the OS won't say counts as there.
	FileExists(path string) bool
	// ReadFile opens a file the app saved for reading, either kind (oskit/open's Read).
	ReadFile(path string) (*os.File, error)
	// OpenLink hands a link that isn't the web's to the OS's app for it (oskit/open's
	// OpenLink): tel:, mailto:, geo:, another app's own scheme, a phone's intent: link.
	// answered says whether an app took it.
	OpenLink(link string, answered func(opened bool))
	// OpenDateSettings opens the OS's date and time settings, for a clock that is wrong: the
	// Mac's and Android's; Linux, whose desktop keeps its own, does nothing.
	OpenDateSettings()

	// IsDefaultBrowser says whether the app is the default browser now. AskDefaultBrowser asks
	// the OS to make it so, which asks the person: macOS's question, Android's sheet. answered
	// says whether it is once the person has answered; a question dismissed says what is so.
	IsDefaultBrowser() bool
	AskDefaultBrowser(answered func(isDefault bool))
	// DefaultBrowserLive says whether IsDefaultBrowser sees a change the person makes in the OS's
	// settings while the app runs. Linux's Flatpak reads the desktop's choice as it was when the
	// app started (docs/research/linux.md, 4), so it doesn't.
	DefaultBrowserLive() bool
	// Desktop is the Linux desktop the app runs on, "gnome", "kde" or "other", for the pages'
	// words where the person must go to the desktop's own settings, as to set the default
	// browser; "" off Linux.
	Desktop() string

	// MediaOS names the OS when it keeps its own permission for the app's camera and
	// microphone besides a site's, "android" or "macos", and "" where it lets the app use
	// both (Linux). That permission is oskit/media's: MediaAllowed says whether it lets the
	// app use a kind ("camera", "microphone", "geolocation") now; MediaOff that it has the
	// kind off for every app; AskMedia asks it, which may ask the
	// person, answered once with each kind as it stands; OpenMediaSettings opens where the
	// person can change it; and OnMediaReturn is how the app hears it came back to the
	// front, as after those settings. Set once, as the app starts.
	MediaOS() string
	MediaAllowed(kind string) bool
	MediaOff(kind string) bool
	AskMedia(kinds []string, answered func(allowed map[string]bool))
	OpenMediaSettings(kind string)
	OnMediaReturn(returned func())

	// NotificationsAllowed says whether the app may show its own notifications, as a
	// download's. AskNotifications asks, where the OS asks the person: a phone, from Android 13.
	// A Mac's are the app's own to show: allowed, and answered says so.
	NotificationsAllowed() bool
	AskNotifications(answered func(allowed bool))

	// SetDockColor draws the app's Dock icon with a small dot in color, "#rrggbb", the
	// profile's, so each running profile's copy tells itself apart there; tones.None, no
	// colour picked, draws no dot. A phone has no Dock.
	SetDockColor(color string)

	// SetDockBadge shows label on the app's Dock icon, or nothing for "": the installed sites'
	// counts (docs/web-apps.md). macOS shows it once the person allows the app's notifications,
	// which the first label asks. Linux and a phone have no Dock.
	SetDockBadge(label string)

	// SetLauncher puts an icon of its own where the OS keeps its apps, which starts the app
	// with arguments of its own, or changes the one of its id, and says what became of it;
	// RemoveLauncher takes it away (oskit/launcher). An installed site has one
	// (docs/web-apps.md). HasLaunchers says whether this OS has them yet: no site is offered to
	// install where it doesn't.
	// OnLauncherOpened is how one opened on Android reaches Go, by its id, on the main thread:
	// there it starts no copy with arguments. Set once, as the app starts.
	HasLaunchers() bool
	SetLauncher(l launcher.Entry, answered func(launcher.Answer))
	RemoveLauncher(id string)
	OnLauncherOpened(opened func(id string))
	// LauncherWindow is the app id the windows of the icon called id have on Linux, so the
	// desktop shows them under it, and "" elsewhere. SetLauncherBadge shows a count on that
	// icon, where the desktop does, or nothing for 0.
	LauncherWindow(id string) string
	SetLauncherBadge(id string, count int64)

	// OpenFullDiskAccess opens the Mac's System Settings at Privacy & Security's Full Disk
	// Access, where the person can let the app read what macOS keeps behind it. A phone's data
	// is each app's own, and it does nothing.
	OpenFullDiskAccess()

	// ShowNotification shows one of the app's notifications on the system: a page's, once Go
	// has let it, or the update's. A click on it comes back through OnNotificationClicked;
	// RemoveNotification takes it away, as when its page closes it. Both are oskit/notify's
	// on every OS.
	ShowNotification(n Notification)
	RemoveNotification(id string)
	// OnNotificationClicked is how a click on a notification ShowNotification showed reaches
	// Go: clicked runs on the main thread with its id and the button's action, "" for the
	// notification itself. Set once, as the app starts.
	OnNotificationClicked(clicked func(id, action string))

	// OnOpenURLs is how the links and files the OS hands the app reach Go: on the Mac what
	// it opens with the app as the default browser or a file's app, on Android a link
	// another app sends. opened runs on the main thread with them. Set once, as the app or
	// the picker starts.
	OnOpenURLs(opened func(urls []string))

	// OnReopened is how the app hears it was opened again while it runs, from the Mac's Dock,
	// Finder or Spotlight, or by its icon on Android: reopened runs on the main thread. On Linux
	// a second copy starts and hands over instead. Set once, as the app starts.
	OnReopened(reopened func())

	// VerifyPerson checks that the person at the device is its owner, with whatever the
	// device has: Touch ID or the Mac's password; a fingerprint, a face or the screen lock
	// on a phone. The OS asks in a sheet of its own, each time, and nothing is remembered.
	// answered runs once with how it ended, unless the returned cancel ran first, which
	// takes the sheet away and leaves answered unrun.
	VerifyPerson(check PersonCheck, answered func(Verdict)) (cancel func())
	// CanVerifyPerson is whether this OS has such a check for VerifyPerson to ask: a Mac
	// and a phone have. Linux has none: there the desktop's keyring, which keeps the device
	// key and asks to be unlocked, is what stands before a saved password.
	CanVerifyPerson() bool

	// SavingPower is whether the device is saving its battery now: the Mac's Low Power Mode,
	// a desktop's power saver, Android's Battery Saver. What only pleases the eye rests then.
	// Any goroutine may call it, and it may wait on the OS a moment.
	SavingPower() bool

	// CanUseSecurityKey is whether the app can see a security key plugged in here. In the
	// Flatpak it can't, unless the person gave the app all devices.
	CanUseSecurityKey() bool

	// CopySecret puts text on the clipboard marked as a secret, a password a person copied,
	// so that what keeps or shows the clipboard's history leaves it out: on the Mac the
	// pasteboard's concealed and transient types, which clipboard managers and Universal
	// Clipboard's history honour; on Android the clip's sensitive flag, which also hides the
	// system's preview of it from Android 13.
	CopySecret(text string)
	// CopiedText is the text on the clipboard, for a phone's Paste and go: "" when it holds
	// none or what it holds is marked a secret, and always on Linux. Android 12 and later tell
	// the person as it reads what another app copied. Quietly, such text is left unread, and
	// unread says it is there. On the main thread.
	CopiedText(quietly bool) (text string, unread bool)

	// CanScanCode is whether this device has a scanner of the app's to read a QR code
	// with its camera: a phone's. ScanCode opens it over the app, under prompt; answered
	// runs once, with the code's text, or with ok false when the person left the scanner
	// or it couldn't open. Where there is none it answers false.
	CanScanCode() bool
	ScanCode(prompt string, answered func(text string, ok bool))
	// ScanCodes opens the scanner for a code of any kind (docs/passkeys.md, The scanner), in
	// the app's look, its theme and tones as JSON: its
	// camera reads on, and read words the panel each code gets. A press on the panel's
	// button closes the scanner and runs pressed with the code and the button's action; what
	// the panel can do by itself, a copy or joining a Wi-Fi network, and leaving the scanner,
	// run nothing. Where there is no scanner it does nothing.
	ScanCodes(look string, read func(text string) ScanPanel, pressed func(text, action string))

	// AskBluetooth asks for what a signal to a computer close by needs (docs/passkeys.md, A
	// computer's QR code): the OS's permission, once, and Bluetooth on. answered runs once.
	// A phone's alone; elsewhere it answers BluetoothRefused.
	AskBluetooth(answered func(Bluetooth))

	// Report is what a crash report says of this device, for the app at version: the
	// release, the OS and the device, and on Android the app's own log and the lines of
	// ended, this run's children that crashed, by pid.
	Report(version string, ended []int) []crash.Section
}

// ScanPanel is what the scanner's panel says of a code it read, and what its buttons do.
type ScanPanel struct {
	// Icon is the kind's: link, passkey, wifi, phone, app or text. Title and Detail say what the
	// code holds.
	Icon   string `json:"icon"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	// Button is the one big button, and Action what it does: copy and wifi are the
	// scanner's own, and any other goes to ScanCodes' pressed.
	Button string `json:"button"`
	Action string `json:"action"`
	// Other is the small button under it, "" for none, and OtherAction what that does.
	Other       string `json:"other,omitempty"`
	OtherAction string `json:"otherAction,omitempty"`
	// Copy is what copy puts on the clipboard, and Secret marks it as a password.
	Copy   string `json:"copy,omitempty"`
	Secret bool   `json:"secret,omitempty"`
	// Link is a link for another app, whose name the scanner puts in the title where the
	// OS gives it.
	Link string `json:"link,omitempty"`
	// WiFi is the network wifi asks the OS to join.
	WiFi *WiFi `json:"wifi,omitempty"`
}

// WiFi is a network as its QR code names it. Security is wpa, sae (WPA3 alone) or "" for an
// open one.
type WiFi struct {
	Name     string `json:"name"`
	Password string `json:"password,omitempty"`
	Security string `json:"security,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
}

// Bluetooth is how AskBluetooth ended.
type Bluetooth int

const (
	BluetoothOn Bluetooth = iota
	// BluetoothRefused: the person, or the OS for them, refused the permission.
	BluetoothRefused
	// BluetoothOff: Bluetooth is off, and the person left it so.
	BluetoothOff
	// BluetoothNone: the device has no Bluetooth.
	BluetoothNone
)

// Notification is a page's notification as the system shows it: its title, the site's host
// under it, and its body. ID is the engine's, for its click.
type Notification struct {
	ID, Title, Subtitle, Body string
	// Group is what it belongs with, as oskit/notify's: a site's notifications are one group.
	Group string
	// Actions are its buttons, as oskit/notify's.
	Actions []NoteAction
	// Ongoing is a task still running, Progress its part done, 0 to 1 or -1 for unknown, and
	// Quiet a notification that makes no sound: a phone draws them, as the update's download.
	Ongoing  bool
	Progress float64
	Quiet    bool
	// Closes has the person's closing it come as a click on the action NoteClosed, on the Mac.
	Closes bool
}

// NoteClosed is the person closing a notification, as oskit/notify's.
const NoteClosed = "closed"

// NoteAction is a button on a notification: its action as a click names it, and its words.
type NoteAction struct{ ID, Label string }

// PersonCheck is what the OS's sheet says a check of the person is for. Reason ends the
// Mac's sentence, "Project B is trying to": "use a passkey for example.com". Title and
// Subtitle are a phone's sheet's.
type PersonCheck struct {
	Reason, Title, Subtitle string
}

// Verdict is how a check of the person ended.
type Verdict int

const (
	// Verified: the person is the device's owner.
	Verified Verdict = iota
	// Denied: the person said no, or didn't pass.
	Denied
	// NoScreenLock: the device has nothing to check a person with.
	NoScreenLock
)

// Question is one question the OS asks the person, which several callers may wait on at
// once: the OS is asked once, and each waiting answer runs once when it answers.
type Question struct {
	mu      sync.Mutex
	waiting []func(bool)
}

// Ask adds answered to those waiting, and asks the OS with ask when none waited before.
func (q *Question) Ask(answered func(bool), ask func()) {
	q.mu.Lock()
	q.waiting = append(q.waiting, answered)
	first := len(q.waiting) == 1
	q.mu.Unlock()
	if first {
		ask()
	}
}

// Answer runs every waiting answer once with v, on the caller's thread, the main one.
func (q *Question) Answer(v bool) {
	q.mu.Lock()
	waiting := q.waiting
	q.waiting = nil
	q.mu.Unlock()
	for _, answered := range waiting {
		answered(v)
	}
}
