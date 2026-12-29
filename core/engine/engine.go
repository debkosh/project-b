// Package engine is the contract between our app and a browser engine.
//
// App code only ever sees this package. The real implementation wraps Chromium's
// content layer (see ../../engine); the mock is pure Go (see ../mockengine).
//
// Threading: every Engine call and every Listener call happens on the main thread.
// A worker goroutine that finishes something uses Post to get back onto it.
//
// Start-up. The platform's wrapper starts the app's core, then the engine (docs/layers.md):
// PBInit reads the command line's --root, --profile, --user-data-dir and --picker, chooses the
// profile and claims its folder, and hands the engine its command line with the switches the
// profile's flags ask for; or this copy quits, when another copy has the profile and has been
// handed the addresses. The engine then owns the process's run loop, and calls the core in
// this order (core/cmd/lib, PBGoCalls in engine/abi/pb_abi.h):
//
//  1. copy_dir: the folder this copy keeps its files in.
//  2. timeline_start, then start, handing over the engine's calls: the core opens the
//     profile (Engine.OpenProfile) and its first windows, or the picker's window.
//  3. run_posted, on the main thread, each time Engine.Post asks for a wakeup.
//  4. stop, as the app ends.
package engine

import (
	"errors"
	"net/netip"
	"strings"
	"time"
	"unsafe"
)

// TabID identifies a tab across the boundary. Content's own objects never cross it.
type TabID int64

// WindowID identifies a window across the boundary. The app makes them, 1 for the first.
type WindowID int64

// Rect is in window coordinates, CSS pixels.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Contains reports whether the point is inside the rectangle.
func (r Rect) Contains(x, y float64) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Mods are the modifier keys held with a key. The values cross to the engine as they are.
type Mods int

const (
	ModCtrl Mods = 1 << iota
	ModAlt       // Option on a Mac.
	ModShift
	ModCmd // The Command key on a Mac, the Windows key elsewhere.
)

// Key is one key press: its Windows virtual-key code, which every engine reports on
// every platform, and the modifiers held with it.
type Key struct {
	Code int  `json:"code"`
	Mods Mods `json:"mods"`
}

// KeyPhase is when the engine asks about a key.
type KeyPhase int

const (
	// KeyBeforePage: the key is about to go to a page. Saying yes keeps it from the page.
	KeyBeforePage KeyPhase = iota + 1
	// KeyUnhandled: the page had the key and didn't use it.
	KeyUnhandled
)

// Surface is which kind of page had the keyboard when a key was pressed: a tab's, ours
// among them, or the shell.
type Surface int

const (
	SurfacePage Surface = iota + 1
	SurfaceShell
)

// Page is which of our pages covers a window: a shell, or the picker in a copy that
// hasn't chosen its profile. Each is an app of its own, at an address of the engine's
// (Engine.PageURL): a shell's page is "shell/<id>". A native shell, drawn by the platform's own
// views and not a page, is "native/<id>": the engine makes that shell's view where it
// would load a page (docs/native-shell.md).
type Page string

// PagePicker is the picker's page.
const PagePicker Page = "picker"

// PageTools is Chromium's developer tools, in a tab for them (CreateTools).
const PageTools Page = "devtools"

// ShellPage is the page of the shell called id.
func ShellPage(id string) Page { return Page("shell/" + id) }

// Manifest is what a page's web app manifest says (docs/web-apps.md): content's parser has
// checked the addresses and put the standard's defaults where the site says nothing.
type Manifest struct {
	// Page is the address of the page it is of.
	Page string
	// ID tells the app from the others of its site, whatever else in the manifest changes.
	ID        string
	Name      string
	ShortName string
	// Start is the page the app opens at, and StartGiven whether the site named it, where
	// otherwise it is the page the manifest was read on.
	Start      string
	StartGiven bool
	// Scope is the address every page of the app's starts with.
	Scope string
	// Display is how the site asks to be shown: "standalone", "minimal-ui", "fullscreen" or
	// "browser".
	Display string
	// Theme is the site's colour, "#rrggbb", or "" when it names none.
	Theme string
	Icons []ManifestIcon
}

// Badge is what a site asks its app's icon to show (navigator.setAppBadge).
type Badge struct {
	Workspace string
	// URL is the page's address, or the scope of the service worker that asked, with Worker.
	URL    string
	Worker bool
	// Count is its number, -1 for a badge with none, 0 for no badge.
	Count int64
}

// ManifestIcon is one of a manifest's icons. Size is the shorter side of the largest it says
// it has, in pixels, or 0 where it says none or any, as a drawing does.
type ManifestIcon struct {
	URL  string
	Size int
	// Plain says it is for showing as it is, and not only as a mask or in one colour.
	Plain bool
}

// NativeShellPage is the native shell called id.
func NativeShellPage(id string) Page { return Page("native/" + id) }

// Shell is the id of the shell the page is, web or native, or "" for a page that isn't a
// shell.
func (p Page) Shell() string {
	for _, prefix := range []string{"shell/", "native/"} {
		if id, ok := strings.CutPrefix(string(p), prefix); ok {
			return id
		}
	}
	return ""
}

// MenuItem is one entry of the native menu bar. A submenu has Items; a separator has
// none of the rest.
type MenuItem struct {
	Title     string `json:"title,omitempty"`
	Action    string `json:"action,omitempty"` // What choosing it runs, by id.
	Key       *Key   `json:"key,omitempty"`    // The key it shows; nil for none.
	Enabled   bool   `json:"enabled,omitempty"`
	Checked   bool   `json:"checked,omitempty"`
	Separator bool   `json:"separator,omitempty"`
	Role      string `json:"role,omitempty"` // For a submenu the OS fills: "services".
	// List stands in for the items of a list that changes, which the engine asks for,
	// by this name, each time its menu opens (Listener.MenuList).
	List  string     `json:"list,omitempty"`
	Items []MenuItem `json:"items,omitempty"`
}

// Menu is the whole menu bar. Role says which menu the OS knows as which: "app",
// "window" and "help".
type Menu []MenuItem

// EditCommand is a text-editing command for whichever page has the keyboard.
type EditCommand int

const (
	EditUndo EditCommand = iota + 1
	EditRedo
	EditCut
	EditCopy
	EditPaste
	EditPasteAndMatchStyle
	EditDelete
	EditSelectAll
)

// AppCommand is something only the OS can do for the app.
type AppCommand int

const (
	AppAbout AppCommand = iota + 1
	AppHide
	AppHideOthers
	AppShowAll
	AppBringAllToFront
	AppQuit // Ends the app, every window at once.
)

// EraseKind is what EraseWorkspace erases, as bits.
type EraseKind int

const (
	// EraseSiteData is the cookies, every kind of site storage and service workers.
	EraseSiteData EraseKind = 1 << iota
	// EraseCache is the HTTP cache, and the pages the engine kept ready ahead.
	EraseCache
	// EraseAll is everything a workspace keeps.
	EraseAll = EraseSiteData | EraseCache
)

// Erasure is what EraseWorkspace erases: the kinds of storage, stored since a time, the
// zero time for from the start, of the sites named, registrable domains, or of every site
// for none but those kept.
type Erasure struct {
	Since time.Time
	Kinds EraseKind
	Sites []string
	Keep  []string
}

// SiteData is what a workspace's storage holds for one host: the cookies set for it as
// their domain, and the bytes it keeps in every kind of site storage.
type SiteData struct {
	Host    string `json:"host"`
	Cookies int    `json:"cookies"`
	Bytes   int64  `json:"bytes"`
}

// Engine is what the app can ask a browser engine to do.
type Engine interface {
	// OpenProfile makes the profile's own storage, its cookies, site data and cache, in its
	// folder dir, where the engine keeps its files in a folder of its own. The app calls it
	// once, as this copy becomes the profile's, before it asks for any tab; a copy that
	// starts on the picker calls it in the copy it starts for the chosen profile.
	OpenProfile(dir string)
	// SetBlockRules says which hosts no request of a page may reach: the page itself, its
	// frames, images, scripts, fetches, workers and WebSockets. A tab's own navigation also
	// asks NavigationStarting, which decides what the tab shows. The app sets them once,
	// at start, before any tab.
	SetBlockRules(r BlockRules)
	// SetSecureDNS says where every workspace's lookups go: mode is securedns.Off,
	// Automatic or Secure, and template the DNS-over-HTTPS server's, "" when Off. The app
	// sets it at start, before any tab, and again whenever it changes. docs/secure-dns.md.
	SetSecureDNS(mode, template string)
	// SetHTTP3Off says the domains whose sites load without HTTP/3 (docs/http3.md): each
	// and the hosts under it go through the app's tunnel at 127.0.0.1:port, every other
	// request as before. The app sets them at start, before any tab, and whenever they
	// change; none, or port 0, sends nothing through the tunnel.
	SetHTTP3Off(port int, domains []string)
	// SetDesktopSites says, on Android, which pages the browser loads as their desktop site
	// (docs/desktop-site.md): every site's when byDefault, but those of domains, and the
	// other way round. Each domain covers the hosts under it. The app sets them at start,
	// before any tab, and whenever they change; a load the browser starts follows them, as
	// does a reload, and a page's own links keep the way of the page they're on. Off
	// Android, nothing.
	SetDesktopSites(byDefault bool, domains []string)
	// SetDesktopSite loads the tab's page again as its desktop site, or not, as Chrome's
	// Desktop site does, from the address that first led to it. DesktopSite follows once
	// it commits. Nothing on the tab's first blank page, or off Android.
	SetDesktopSite(tab TabID, on bool)
	// SetMuted mutes the tab, or not, whatever its page plays. TabSound follows.
	SetMuted(tab TabID, on bool)
	// SetVideoFloating floats the video playing in the tab's page in a small window over every
	// app, on a phone in a small view over the app's pages, or puts it back in its page, still
	// playing (docs/popout-video.md). TabSound follows when it does. Nothing when the page has no
	// one video that can, or on an engine with no such window.
	SetVideoFloating(tab TabID, on bool)
	// SetLeaveVideo names the tab whose video floats if the person leaves the app now, or 0
	// for none (docs/popout-video.md, "Leaving the app"). Android asks before the app has
	// gone, so it is told ahead. A phone's engine only; nothing elsewhere.
	SetLeaveVideo(tab TabID)
	// ResolveHost looks host up for the app's tunnel, as a load of it would, with the
	// Secure DNS SetSecureDNS last set: in Secure mode never the system's resolver.
	// HostResolved follows with id.
	ResolveHost(id int64, host string)
	// CheckSecureDNS asks template's server alone, over DNS-over-HTTPS, to look a known
	// name up; SecureDNSChecked follows with template.
	CheckSecureDNS(template string)
	// SetBlocker hands the engine the blocker (docs/blocking.md): hooks is the address of
	// its PBBlockerHooks table, which stays valid until the next call, or nil for none, when
	// Block ads is off. The app sets it at start, before any tab, and whenever it is turned
	// on or off.
	SetBlocker(hooks unsafe.Pointer)
	// BlockerChanged says the blocker's rules changed, so the engine forgets the answers it
	// kept; a page's requests follow the rules of when they start.
	BlockerChanged()
	// SetBlockingOff says the sites, by origin, where the blocker is off: their pages' requests
	// and parts aren't asked about. The app sets them at start and whenever they change.
	SetBlockingOff(origins []string)
	// CreateTab makes a hidden tab in a workspace, by the app's id for it: "" is the
	// profile's own storage, which a profile's first workspace, Main, has. A window's layout
	// shows it. A workspace keeps its own cookies and site storage, and a tab stays in its
	// workspace for its life, as does every tab it opens. An empty tab, one that loads
	// nothing yet, starts no renderer until it loads; one about to load takes the engine's
	// spare renderer, so its first page is quicker.
	CreateTab(workspace string, empty bool) TabID
	// CreateInternalTab makes a hidden tab of ours: one for our own pages, in their own
	// context, where the shells load, with no workspace's storage, and that context's for its life. A
	// window's layout shows it, and LoadURL takes it to its page, chrome://<page>/.
	CreateInternalTab() TabID
	// CreateDocumentTab makes a hidden tab for a document (docs/documents.md), whose one page is
	// the HTML given, sealed off: a process and a storage of its own, no network, and nowhere
	// to go. LoadURL with the file's address loads the page, once, and that is the address
	// the tab goes by.
	CreateDocumentTab(page []byte) TabID
	// SendToDocument delivers one message to that page, JSON or, when binary, bytes. The page
	// speaks first.
	SendToDocument(tab TabID, data []byte, binary bool)
	// SetFirstWorkspace says which workspace a tab the engine makes on its own goes in, one
	// a client of the debugging port or an extension asks for: the first in the profile's
	// list. The app says so at start, before any such tab, and whenever the first changes.
	SetFirstWorkspace(workspace string)
	// EraseWorkspace erases what the erasure says of a workspace's storage. Deleting a
	// workspace asks for all of it once the app has closed its tabs; Settings' Clear
	// browsing data asks with them open, and their pages stay. For "", the profile's own
	// storage, extensions keep their own.
	EraseWorkspace(workspace string, r Erasure)
	// ListSiteData counts what a workspace's storage holds, by host; SiteDataListed
	// follows with it.
	ListSiteData(workspace string)
	// SetQuitErasure says what to erase as the app quits, in each workspace named: a quit
	// runs it and waits for it, at most a few seconds, before the app ends. An erasure of
	// no kinds erases nothing. A desktop engine's: a phone's app has no quit of its own.
	SetQuitErasure(workspaces []string, r Erasure)
	CloseTab(tab TabID)
	// AskToCloseTab is a person closing a tab. A page with no beforeunload or unload
	// handler has nothing to say: it returns false, and the caller closes the tab.
	// Otherwise it returns true, the page's beforeunload runs, asking them through Dialog
	// when it wants to, then its unload, and CloseRequested comes once the tab may go.
	// When they stay, nothing comes.
	AskToCloseTab(tab TabID) bool
	// AskUnsaved asks a tab's page whether closing it would lose something, showing the
	// person nothing and closing nothing. A page with no beforeunload handler has nothing
	// to lose: it returns false. Otherwise it returns true and UnsavedAnswered comes, in
	// half a second for a page that hangs, which then counts as having nothing. None comes
	// for a tab that closes first, or one still at its own "Leave site?".
	AskUnsaved(tab TabID) bool
	// KeepsAwake is what of a tab's page keeps it from sleeping (docs/sleeping-tabs.md):
	// package sleep's words, none for a page that may, and "unknown" where it can't be told.
	KeepsAwake(tab TabID) []string
	// SleepTab gives a hidden tab's page back, whatever keeps it awake, and says whether it
	// did. The tab keeps its title, icon and history, and its page loads again once the tab is
	// next shown.
	SleepTab(tab TabID) bool
	// ReadMemory reads the memory of every process of ours. MemoryRead follows. Nothing on
	// Android, where no tab sleeps yet either.
	ReadMemory()
	// RefuseQuit tells a logout, a restart or a shutdown that QuitAsked told of that the
	// person stays, which stops it. With none waiting it does nothing.
	RefuseQuit()
	LoadURL(tab TabID, url string)
	// LoadURLFromApp is LoadURL for a link another app sent. On Android a page it loads may
	// hand on to another app as it loads, within 15 seconds, as Chrome lets a page an intent
	// opened: wa.me's chat page goes to whatsapp:// so. Elsewhere it is LoadURL.
	LoadURLFromApp(tab TabID, url string)

	// GoBack, GoForward and Reload move within the tab's own session history. What
	// happens next arrives as ordinary navigation events.
	GoBack(tab TabID)
	GoForward(tab TabID)
	Reload(tab TabID)
	// ListHistory asks for the tab's session history, its entries back and forward;
	// HistoryListed answers. GoToHistory moves the tab to one of them, by its index in
	// that answer, in one step, as Back pressed several times would land.
	ListHistory(tab TabID)
	GoToHistory(tab TabID, index int)
	// ReloadBypassingCache reloads without the cache; Stop stops loading.
	ReloadBypassingCache(tab TabID)
	Stop(tab TabID)
	// Zoom sets the tab's page zoom as a factor, 1 for actual size; the engine keeps it
	// for the page's host, as browsers do. ZoomOf says what it is now.
	Zoom(tab TabID, factor float64)
	ZoomOf(tab TabID) float64
	// DuplicateTab makes a hidden copy of the tab, its history included, of its kind: in its
	// workspace, or in our pages' context for one of ours. The copy loads only once this has
	// returned, so its first navigation finds it known.
	DuplicateTab(tab TabID) TabID
	// Edit runs a text-editing command in whichever page has the keyboard.
	Edit(c EditCommand)
	// WriteClipboard puts plain text on the system clipboard.
	WriteClipboard(text string)
	// FinishNetLog closes the net log that is running, so it is complete, and starts the
	// next at once; NetLogFinished hands over the closed one.
	FinishNetLog()
	// CrashDumps is the newest crash dumps, up to newest of them, read as text: each one's
	// process, time, signal, Chromium's message and the crashing thread's frames. "" for
	// none.
	CrashDumps(newest int) string
	// SiteName is the name a site's host shows by (docs/ux-guide.md, "Site names"): host,
	// as an address has it, in its own letters when the engine's spoof check passes, else
	// unchanged, so a lookalike keeps its xn-- form. Any goroutine.
	SiteName(host string) string
	// DownloadURL downloads url as tab's page would, through the Save panel when saveAs;
	// tab 0 downloads it as the browser's own. It says it comes from referrer, the page
	// the download first came from, as Retry has it; "" in a tab is the page of the tab's
	// last menu, as Chrome's Save Link As does: a site may serve its files only to its own
	// pages.
	DownloadURL(tab TabID, url, referrer string, saveAs bool)
	// DownloadCommand acts on a running download.
	DownloadCommand(id DownloadID, c DownloadCommand)
	// TargetDownload answers a download whose DownloadTarget held it: where it goes, as
	// DownloadTarget would have said, or no path to refuse it. One not held is ignored.
	TargetDownload(id DownloadID, t DownloadTarget)
	// ShowDownload shows how a download stands where the system shows such things: on a
	// phone, its notification, with its progress while it runs and, once done, a tap that
	// opens the file. id is Go's, the same for the download's whole life. An engine with
	// nowhere to show it does nothing.
	ShowDownload(id int, d Download)
	// AnswerDialog answers a page's dialog: OK or not, and a prompt's text.
	AnswerDialog(id DialogID, ok bool, text string)
	// AnswerSignIn answers a site's or a proxy's sign-in: the username and password, or
	// no to cancel it.
	AnswerSignIn(id DialogID, ok bool, username, password string)
	// AnswerPasskey says what the person did at a passkey request's step
	// (docs/passkeys.md): the action, cancel, pin, account, phone, key, bluetoothOn,
	// bluetoothSettings or retry, and its text, a PIN or an account's index. An engine
	// with no passkey requests does nothing.
	AnswerPasskey(id DialogID, action, text string)
	// AnswerComputer answers the QR code a computer's browser shows for a passkey on a
	// phone (docs/passkeys.md, A computer's QR code): code is its text, and id Go's own for
	// what follows, below zero. The engine says what the computer asks as PasskeyStep's key,
	// ownMake and ownSign, says computerEnded with a reason, offline or away, when it can't
	// reach the computer or loses it, and takes AnswerPasskey's cancel, own, made, signed
	// and ownFailed. It opens and closes no dialog for it. A phone's alone.
	AnswerComputer(id DialogID, code string)
	// Find searches a tab's page for text: a new search, or the next match forward or
	// back. FindReply answers with request. StopFinding ends it, keeping the match
	// selected.
	Find(tab TabID, request int, text string, forward, next bool)
	StopFinding(tab TabID)
	// Print prints a tab's page through the system's print panel, over its window on a
	// Mac and Android's print sheet on a phone, which have their own preview.
	Print(tab TabID)
	// CreateTools makes a hidden tab of ours that shows Chromium's developer tools for a web
	// tab, and loads them. They follow that tab from page to page. It is 0 where there are
	// none, as anywhere but the Mac so far.
	CreateTools(tab TabID) TabID
	// InspectMenuTarget has every tools open for a tab show what its last menu was opened on.
	InspectMenuTarget(tab TabID)
	// CaptureThumbnail copies what a tab's page shows now, scaled down to at most maxWidth
	// device pixels across, never up, and keeps it in the engine as the tab's picture
	// until the next or the tab closes. Thumbnail follows once it is kept; a copy that
	// fails says nothing. ThumbnailURL is the address our pages load that picture at,
	// changing with each revision; it only names it.
	CaptureThumbnail(tab TabID, maxWidth int)
	// ExitReason is why the app's process with this id, one from an earlier run, ended, as
	// a phone's system keeps it: "crash", "native crash" or "not responding" for a crash,
	// one of Android's own reasons, such as "low memory" or "user requested", or "no crash
	// logged" when Android kept no reason and its crash log holds none of that process;
	// "" when the system doesn't say, as a desktop's doesn't.
	ExitReason(pid int) string
	// ChooseFolder asks the person for a folder, in a dialog on the window opening at start,
	// or where it last was for "", as Import asks for another browser's; FolderChosen
	// follows with it, or "" for none. A phone has no such dialog and answers nothing.
	ChooseFolder(w WindowID, start string)
	ThumbnailURL(tab TabID, revision int64) string
	// ExitPageFullScreen takes a tab's page out of full screen, as its own
	// exitFullscreen() would; PageFullScreen follows.
	ExitPageFullScreen(tab TabID)
	// ClickNotification fires the click event of a notification a page or its service worker
	// showed, as the person's click on it on the system does, which reaches the app first
	// (core/system). A service worker's may be an earlier run's, shown from any of workspaces.
	ClickNotification(id string, workspaces []string)
	// CheckPushes ends the pushes of sites that may no longer notify, and connects to the push
	// service when one of the profile's sites is still subscribed (docs/web-apps.md). The app
	// calls it when its start is over, and after that when a site's setting changes.
	CheckPushes()
	// AnswerPermission answers a page's PermissionRequested, one status for each of its
	// kinds, in their order.
	AnswerPermission(id PermissionID, statuses []PermissionStatus)
	// PermissionsChanged says what sites are allowed has changed: the engine asks again
	// (PermissionStatusOf) for every page that uses or watches a permission, so one that
	// follows where the person is stops as its site is blocked.
	PermissionsChanged()

	// CreateWindow makes window w, with its page, and puts it on screen with its first
	// layout, a little down and right of window near, or where a first window goes when
	// near is 0. It tells WindowChanged once this call has returned.
	CreateWindow(w, near WindowID, page Page, l WindowLayout)
	// SetWindowPage loads another page in window w in place of the one covering it, which
	// is gone with all it had. The new page starts as a new window's does. The tabs stay
	// where the window's layout last put them.
	SetWindowPage(w WindowID, page Page)
	// SetWindowApp gives window w an app id of its own on Linux, by which the desktop shows it
	// under an installed site's icon (System.LauncherWindow). It does nothing elsewhere.
	SetWindowApp(w WindowID, app string)

	// RequestWindow asks a native window to close, minimise, zoom, go in or out of full
	// screen, or come to the front. What follows arrives as WindowClosed or
	// WindowChanged.
	RequestWindow(w WindowID, r WindowRequest)
	// SetWindowBounds puts a window's frame on screen at r, y down from the top of the
	// main screen. What follows arrives as WindowChanged.
	SetWindowBounds(w WindowID, r Rect)
	// SetWindowMode puts a window into a mode from whatever it is in now, where the
	// requests above toggle. What follows arrives as WindowChanged.
	SetWindowMode(w WindowID, m WindowMode)

	// SetWindowLayout is everything about how a window behaves, from the window
	// manager, whenever any of it changes: which tabs it shows, and where.
	SetWindowLayout(w WindowID, l WindowLayout)
	// FocusTab gives the keyboard to tab's page in window w. While w's layout doesn't show
	// the tab yet, w's shell holds the keyboard, so a key still reaches Go, and the tab gets
	// it once a layout of w shows it. FocusShell gives it to a window's shell page, which
	// then places it inside itself; it, a press in a page or the shell, or another FocusTab for
	// the window drops a tab still waiting (docs/windows.md#focus-is-gos-decided-2026-12-04).
	FocusTab(w WindowID, tab TabID)
	FocusShell(w WindowID)

	// SendToShell delivers one message to a window's shell page.
	SendToShell(w WindowID, msg []byte)
	// SetShellBack says whether the phone's back key goes to the shell first, while it
	// has something open that the key closes: the engine then sends {"t":"backKey"} on
	// the shell's channel, as if the shell had, instead of going back in the page.
	SetShellBack(w WindowID, on bool)
	// ShareFile offers the file at path to the system's share sheet, anchored on a
	// rectangle in the window's shell coordinates.
	ShareFile(w WindowID, path string, anchor Rect)
	// ShareText offers text, such as a link, to the system's share sheet: Android's chooser.
	// Nothing on the Mac, whose menus don't offer it.
	ShareText(w WindowID, text string)
	// SaveImage fetches the image at url as tab's page would, from its cache when it has
	// it, scaled down to at most maxSize pixels on its longer side (0 keeps its size), and
	// writes it at path as a PNG; ImageSaved follows with path.
	SaveImage(tab TabID, url, path string, maxSize int)
	// Fetch fetches an address into a file as a page would, through the engine's own network
	// (docs/video-streams.md); Fetched follows with its id, once, unless CancelFetch comes
	// first.
	Fetch(f FetchRequest)
	// CancelFetch stops a fetch, whose file goes; nothing is told of it after.
	CancelFetch(id FetchID)
	// CopyImage puts the image file at path on the system's clipboard: Android's. Nothing
	// on the Mac, whose menus don't offer it.
	CopyImage(path string)
	// ReplaceMisspelling puts word in place of the misspelt one the last right click in tab's
	// page was on. The page has the keyboard.
	ReplaceMisspelling(tab TabID, word string)
	// PublishFile hands a finished file in the downloads folder to the system: a finished
	// download, a stream's MP4, or a file Go put there itself, such as a saved crash report.
	// On a phone it is copied into the shared Downloads, DownloadPublished saying where, and
	// opened from there; on the Mac, where the folder is the user's own Downloads, nothing
	// is to be done. Go asks once it knows the file is one to keep: a download that turns
	// out to be a stream's playlist is read instead (docs/video-streams.md).
	// mime is its type, or "" for the phone to tell from its name.
	PublishFile(path, mime string)
	// DeleteDownload deletes a finished download's copy in a phone's shared Downloads, by
	// the downloads folder's path for it: false when there is none. A desktop's downloads
	// are the user's own files, and it answers false.
	DeleteDownload(path string) bool

	// SendToPage delivers one message to the page of ours a tab shows.
	SendToPage(tab TabID, msg []byte)

	// SetMenu replaces the native menu bar, where the platform has one.
	SetMenu(m Menu)
	AppCommand(c AppCommand)

	// Post runs fn on the main thread, later.
	Post(fn func())

	// SetPageScript gives the engine the page script for world, PageForms or PageTranslate
	// (docs/password-autofill.md, docs/translate.md): the engine runs it in every frame of
	// every tab's page, in that world of its own that the page's scripts can't reach, and
	// carries its messages. Set once, before any tab opens.
	SetPageScript(world int, source string)
	// SendPage sends a message to world's page script in a frame: kind and its payload,
	// JSON. It reaches only the document to names: a frame that has gone on to another page
	// gets nothing, and false says so.
	SendPage(world int, to FormFrame, kind, payload string) bool

	// PageURL is the address one of our pages has in this engine, and OurPage the page an
	// address is, when it is one of ours. ViewSourceURL is the address that shows a
	// page's source. Each only names an address; nothing loads.
	PageURL(p Page) string
	OurPage(url string) (Page, bool)
	ViewSourceURL(url string) string
}

// BlockRules are what the app's policy blocks, compiled for the engine to refuse
// requests by.
type BlockRules struct {
	// Hosts are blocked with every host under them, each lower case.
	Hosts []string
}

// Script is one of the person's scripts for a page: its id, its source, and when it runs,
// "document-start" or "document-end".
type Script struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	RunAt  string `json:"runAt"`
}

// The page scripts' worlds, as SetPageScript, SendPage and PageScriptMessage name them:
// the engine runs each in a world of its own and knows nothing of what it does. Matches
// PBPageWorld in pb_abi.h.
const (
	PageForms     = 0 // the form script (docs/password-autofill.md)
	PageTranslate = 1 // the translate script (docs/translate.md)
)

// FormFrame is the frame a page script's message came from, as the engine itself knows it:
// nothing in it is the page's word (docs/password-autofill.md, the stamp).
type FormFrame struct {
	Tab TabID
	// Frame is the frame, and Document its document, new at each navigation: the engine's
	// own names for them, which mean nothing outside it.
	Frame, Document string
	// Origin is the frame's committed origin, scheme://host[:port], or "null" for none.
	Origin string
	// Top is the tab's own frame; CrossOrigin a frame with a frame of another origin above
	// it; Opaque a sandboxed frame or one with no origin of its own; Secure https with a
	// certificate that checks.
	Top, CrossOrigin, Opaque, Secure bool
	// X and Y are where the frame's top left corner is in the tab's page, so a box the
	// script gives in its frame can be placed in the page.
	X, Y float64
}

// BlankURL is the empty page every engine has.
const BlankURL = "about:blank"

// Sound is what a tab plays: Audible while its page makes sound, muted or not, Muted while the
// tab is muted, and Floating while a video of its page is in the small window.
type Sound struct{ Audible, Muted, Floating bool }

// Memory is what each process of ours uses, of the computer's memory in bytes.
type Memory struct {
	Computer  int64     `json:"computer"`
	Processes []Process `json:"processes"`
}

// Process is one process of ours. Bytes is its private memory: on a Mac its physical
// footprint, elsewhere what of it no other process shares, in memory or swapped out.
type Process struct {
	Kind  string `json:"kind"`
	Bytes int64  `json:"bytes"`
	// Tabs are the tabs with a page or a frame in it, and Pages those whose own page is.
	Tabs  []TabID `json:"tabs"`
	Pages []TabID `json:"pages"`
	// Sites are the hosts of the frames it has that are inside other pages.
	Sites []string `json:"sites"`
}

// The kinds of process that are told apart. Any other is the engine's own word for it.
const (
	ProcessBrowser   = "browser"
	ProcessRenderer  = "renderer"
	ProcessGraphics  = "gpu"
	ProcessNetwork   = "network"
	ProcessExtension = "extension"
)

// Listener is what an engine tells the app. There is exactly one.
type Listener interface {
	// ShellMessage is one message from a window's shell page.
	ShellMessage(w WindowID, msg []byte)

	// NavigationStarting fires at the start and on each redirect, whatever started it,
	// and its answer says what becomes of it. nav is the engine's id for the navigation,
	// larger for one started later; its finish or failure carries the same.
	NavigationStarting(tab TabID, nav int64, url string) Navigation
	// FrameStarting fires as an http or https navigation of a frame inside a tab's page starts
	// and on each redirect; page is the address of the page the tab shows. "" lets it go on; anything else is a page, whole, as HTML, that the
	// frame shows instead, nothing being asked of the address.
	FrameStarting(tab TabID, page, url string) string
	NavigationFinished(tab TabID, nav int64, url string)
	// AppLink says a press in a tab's own page went to a link no page loads: one of the
	// app's own, project-b:, or another app's, whose scheme the engine doesn't load (tel:,
	// mailto:, intent:). The engine drops every navigation to one, and tells of none started
	// without a user gesture or in a frame, nor of a redirect to the app's own. A redirect
	// to another app's is told when a press started the navigation, as a tapped short link
	// reaches an app; and on Android, one a page's script goes to as it loads, within 15
	// seconds of the press, or the LoadURLFromApp, that led to the page (docs/outside-links.md).
	AppLink(tab TabID, url string)
	// NavigationFailed says why, as one of the Failure words, and code is the engine's
	// own name for it, only to show. detail is what the engine knows of the failed load,
	// for its report; empty when nothing showed instead (a download, a stop, a 204).
	NavigationFailed(tab TabID, nav int64, url string, why Failure, code string, detail LoadDetail)
	// NetLogFinished hands over the net log FinishNetLog closed, complete, at path; ""
	// when no net log was running.
	NetLogFinished(path string)
	// HistoryChanged says whether the tab can currently go back and forward.
	HistoryChanged(tab TabID, canGoBack, canGoForward bool)
	// HistoryListed answers ListHistory: the tab's session history, oldest first, and the
	// index of the entry it shows.
	HistoryListed(tab TabID, entries []HistoryEntry, current int)
	TitleChanged(tab TabID, title string)
	LoadingChanged(tab TabID, loading bool)
	// LoadProgressChanged says how far the page's load has got, 0 to 1.
	LoadProgressChanged(tab TabID, progress float64)
	// ContextMenu says a long press or a right click in a tab's page was on a link, an
	// image or a selection, which a shell may offer to act on.
	ContextMenu(tab TabID, m ContextMenu)
	// ScrollDirectionChanged says the page began to scroll down, or back up: a phone
	// shell hides its bars while the page scrolls down.
	ScrollDirectionChanged(tab TabID, down bool)
	PageCrashed(tab TabID)
	// DesktopSite says, on Android, whether the page a tab's navigation committed was
	// loaded as its desktop site: the desktop user agent, laid out at a desktop width.
	DesktopSite(tab TabID, on bool)
	// TabSound says what a tab plays, whenever any of it changes.
	TabSound(tab TabID, s Sound)
	// ManifestChanged is the web app manifest the page a tab shows names (docs/web-apps.md),
	// told as it is read, and the zero Manifest once the tab shows a page with none.
	ManifestChanged(tab TabID, m Manifest)
	// BadgeSet is a site setting the count on its app's icon, or clearing it.
	BadgeSet(b Badge)
	// SilentPushes is a site sent three pushes in a row that showed the person nothing, though
	// it promised each would (docs/web-apps.md).
	SilentPushes(origin string)
	// FaviconChanged carries the page's icon as a data: URL, or "" when the page has
	// none the engine could fetch.
	FaviconChanged(tab TabID, dataURL string)

	// TabOpened says a page opened a new tab (target=_blank, window.open). The engine
	// has already created it, hidden, in workspace, its opener's; the app decides whether
	// to show it. A tab a client of the debugging port asks for is in the first
	// workspace, and may be in a window of its own, newWindow; a page's never is, so its
	// tab goes in its window. tapped says a real tap, click or key reached the opener's page
	// just before, Chromium's user activation, which a page's script can't fake; a tab no
	// page opened is always tapped. Allow pop-ups off, an untapped one is a pop-up Go blocks.
	TabOpened(opener, tab TabID, url, workspace string, foreground, newWindow, tapped bool)

	// TabFocused says the keyboard went into a visible tab's page: a click, Tab from the
	// shell, or FocusTab.
	TabFocused(tab TabID)

	// CloseRequested says something asked to close a tab: its page called
	// window.close(), a DevTools client closed its target, or the page let a person's
	// close go on (AskToCloseTab). ActivateRequested asks
	// for a tab to be shown, as a DevTools client's Target.activateTarget does. The app
	// decides; the engine has done nothing yet.
	CloseRequested(tab TabID)
	// UnsavedAnswered is AskUnsaved's answer: whether the tab's page would lose something.
	UnsavedAnswered(tab TabID, unsaved bool)
	// MemoryRead is what ReadMemory read, with no process when it failed.
	MemoryRead(m Memory)
	ActivateRequested(tab TabID)

	// Key asks about one key press in any of our pages, at either phase. Returning true
	// means the app used it.
	Key(k Key, phase KeyPhase, in Surface) bool
	// ModsChanged says which modifiers are held now, whenever that changes.
	ModsChanged(m Mods)
	// MenuChosen says the user chose a menu item, by its action id.
	MenuChosen(action string)
	// MenuList is the items of the menu list name (MenuItem.List) as they are now. The
	// engine asks each time a menu holding it opens.
	MenuList(name string) Menu
	// OSBindings carries the keys the OS lets people give our menu items, by item
	// title, as macOS App Shortcuts does. It fires after start and whenever they change.
	OSBindings(byTitle map[string]Key)

	// PageMessage is one message from the page of ours a tab shows, page being its name.
	PageMessage(tab TabID, page Page, msg []byte)
	// DocumentMessage is one message from the page of a document's tab, JSON or, when binary,
	// bytes. A file nobody trusts may have written it. presses is how many clicks, taps and
	// keys the page has had, as the engine counts them.
	DocumentMessage(tab TabID, data []byte, binary bool, presses int64)
	// PickerMessage is one message from the picker's page, in a copy that hasn't chosen
	// its profile.
	PickerMessage(w WindowID, msg []byte)

	// WindowClosed says a window closed, asked by the app or by its own close button.
	// Its shell page is gone with it; its tabs are still there.
	WindowClosed(w WindowID)
	// WindowCloseAsked says the person pressed a window's own close button, and QuitAsked
	// that the OS asked for a quit, as the Dock's Quit does. The engine has done nothing: the
	// app closes the window, or quits, once it may. systemEnds is a Mac's logout, restart or
	// shutdown, which waits, 45 seconds, for the app to end or for RefuseQuit.
	WindowCloseAsked(w WindowID)
	QuitAsked(systemEnds bool)
	// WindowFocused says a window became the one in front, the one keys go to.
	WindowFocused(w WindowID)

	// WindowChanged says what a native window is now. It fires after start, on
	// resize and on entering or leaving full screen.
	WindowChanged(w WindowID, s WindowState)

	// ShellCrashed says a window's shell page's renderer died. The engine reloads it, and
	// the new shell reports its layout again.
	ShellCrashed(w WindowID)

	// ProcessCrashed says a child process crashed.
	ProcessCrashed(p ProcessCrash)

	// DevToolsCommand is one of our own DevTools commands, ProjectB.*, from a client of
	// the debugging port, with its params as JSON. The result is the reply's result,
	// as JSON. ErrUnknownCommand leaves the reply to content, which says it has no such
	// method.
	DevToolsCommand(method string, params []byte) (result any, err error)

	// DownloadTarget asks where a download goes, before any of it is saved. A target
	// with no path refuses it.
	DownloadTarget(r DownloadRequest) DownloadTarget
	// DownloadUpdated says what a download is now: on each change once it has a path.
	DownloadUpdated(d Download)

	// FileChooser asks whether a page may open the file panel, and where it opens. The
	// panel is the system's own.
	FileChooser(r FileChooserRequest) FileChooserAnswer
	// FilesChosen says the user chose count files in the panel, from folder.
	FilesChosen(tab TabID, count int, folder string)

	// DialogOpened says a page asks the user something and waits for AnswerDialog.
	// DialogClosed says the engine gave up on one, as when its tab navigated or closed.
	DialogOpened(d Dialog)
	DialogClosed(id DialogID)
	// PasskeyStep says what a passkey request, a dialog of kind passkey, asks of the
	// person now (docs/passkeys.md): the step's name, key, pin, touch, account, phone,
	// phoneBusy or error, and what it carries, a JSON object.
	PasskeyStep(id DialogID, step, carries string)

	// FindReply says how a search in a tab's page went: the matches so far, which one is
	// active, from 1, and whether the count is final.
	FindReply(tab TabID, request, matches, active int, final bool)

	// PageFullScreen says a tab's page asked to fill the screen, as a video's full screen
	// button does, or to stop. IsPageFullScreen is the engine asking whether it does now.
	PageFullScreen(tab TabID, on bool)
	IsPageFullScreen(tab TabID) bool
	// Thumbnail says the engine kept a new picture of a tab's page, as CaptureThumbnail
	// asked: revision is greater for each newer one, for ThumbnailURL.
	Thumbnail(tab TabID, revision int64)
	// FolderChosen is how ChooseFolder ended: the folder, or "" for none.
	FolderChosen(w WindowID, path string)
	// ImageSaved is how SaveImage ended: whether the image is now a PNG at path.
	ImageSaved(path string, ok bool)
	// Fetched is how a Fetch ended: its file is whole at its path when it is FetchOK, and
	// gone otherwise.
	Fetched(f Fetched)
	// SecureDNSChecked is how CheckSecureDNS ended: whether template's server looked a
	// name up.
	SecureDNSChecked(template string, ok bool)
	// HostResolved is how ResolveHost ended: host's addresses, or the error that left none,
	// as a failed load names it, "ERR_NAME_NOT_RESOLVED".
	HostResolved(id int64, addresses []string, err string)
	// DownloadNotificationCommand is a phone's notification of a download, by the id
	// ShowDownload gave it, asking to cancel, pause or resume it.
	DownloadNotificationCommand(id int, c DownloadCommand)
	// DownloadPublished is a phone's copy of a finished file in its shared Downloads, by the
	// file's path: its content:// address, the download's path from then on, as Chromium's
	// is; "" when the copy failed.
	DownloadPublished(path, address string)
	// SiteDataListed is what ListSiteData found in a workspace's storage, by host.
	SiteDataListed(workspace string, hosts []SiteData)

	// PermissionRequested is a page asking to use what kinds name. Every kind a page can
	// ask for comes here, those the app answers without asking the person too. The app
	// answers with AnswerPermission, now or once the person has.
	PermissionRequested(r PermissionRequest)
	// PermissionStatusOf is a kind's state for origin, as a page reads it, in tab's page or
	// 0 for a page in no tab: a worker's, or one of our own pages'.
	PermissionStatusOf(tab TabID, origin, kind string) PermissionStatus

	// ConnectionChanged says how the page a tab shows reached it: over a secure
	// connection, an insecure one and why, or neither, as for one of our pages.
	ConnectionChanged(tab TabID, c Connection)

	// CertificateError asks about a certificate error on a request of tab's, 0 for none.
	// True lets the request through; false refuses it.
	CertificateError(tab TabID, e CertificateError) bool

	// HTTPSFailed asks about a navigation NavigationStarting upgraded whose https try
	// failed (docs/https-first.md): url is the http address it was asked for, why one of
	// the HTTPSWhy words. True loads url over http; false stops the navigation, and the
	// tab shows that it was stopped.
	HTTPSFailed(tab TabID, nav int64, url string, why HTTPSWhy) bool

	// SparksFor is the scripts a frame of tab's runs in the page it is about to show at
	// url, each in a world of its own: mainFrame says it is the tab's own.
	SparksFor(tab TabID, url string, mainFrame bool) []Script
	// PageScriptMessage is a message from world's page script in a frame: kind and its
	// payload, JSON, with the frame as the engine knows it.
	PageScriptMessage(world int, from FormFrame, kind, payload string)
	// AdBlocked says the ad blocker kept one request of tab's page from its host.
	AdBlocked(tab TabID)
	// PrintRequested asks whether a frame of tab's page may print itself, as its
	// window.print() asks. True prints it, as Print does.
	PrintRequested(tab TabID) bool

	// NotificationShown is a page showing a notification. True lets it: the engine fires the
	// page's show event, and the app puts it on the system itself (core/system).
	NotificationShown(n Notification) bool
	// NotificationClosed says the page, or its service worker, closed a notification it showed.
	NotificationClosed(id string)
}

// Connection is how a tab's page reached it. Reason says why an insecure one is:
// "not-encrypted" (plain http), "certificate" (its certificate has an error) or
// "mixed-content" (a secure page that loaded something over plain http).
type Connection struct {
	State  ConnectionState
	Reason string
	// Chain is an https page's certificate chain, the site's own first; nil for none.
	Chain []Cert
}

// Cert is one certificate of a chain, as the engine reads it (engine/browser/certificates.h):
// whom it is for and who issued it, by name and organisation; when it is valid, in Unix
// seconds; its serial number and SHA-256 fingerprint in hex; its key, "rsa" or "ecdsa", and
// size; and the DNS names it covers.
type Cert struct {
	Subject    string   `json:"subject"`
	SubjectOrg string   `json:"subjectOrg"`
	Issuer     string   `json:"issuer"`
	IssuerOrg  string   `json:"issuerOrg"`
	NotBefore  float64  `json:"notBefore"`
	NotAfter   float64  `json:"notAfter"`
	Serial     string   `json:"serial"`
	SHA256     string   `json:"sha256"`
	Key        string   `json:"key"`
	KeyBits    int      `json:"keyBits"`
	Names      []string `json:"names"`
}

// ConnectionState matches PBConnection.
type ConnectionState int

const (
	ConnectionNone ConnectionState = iota
	ConnectionSecure
	ConnectionInsecure
)

// CertificateError is what is wrong with a site's certificate: the address asked for; why,
// by Chromium's classification ("expired", "not-yet-valid", "clock-behind", "clock-ahead",
// "untrusted", "wrong-host", "revoked", "weak", "interception" or "invalid"); whether the
// request is for a tab's own page; whether the person may pass it, not for a site that
// demands a valid certificate; for "wrong-host", the www. name the certificate is for, or
// ""; and, for a tab's own page, the chain.
type CertificateError struct {
	URL       string
	Reason    string
	MainFrame bool
	Passable  bool
	OtherHost string
	Chain     []Cert
}

// Notification is one a page shows: the engine's id for it, the origin showing it, the
// page's address, "" for a service worker's, and what it says.
type Notification struct {
	ID     string
	Origin string
	Page   string
	Title  string
	Body   string
}

// PermissionID is the engine's number for a permission request, for this run only.
type PermissionID uint32

// PermissionRequest is a page's request: its tab, 0 for none, the origin asking, the kinds
// it asks for, and whether a press or a key led to it. A kind is named as the Permissions
// API names it ("camera", "microphone", "notifications", "clipboard-write",
// "geolocation"...), "unknown" for one the engine has no name for.
type PermissionRequest struct {
	ID      PermissionID
	Tab     TabID
	Origin  string
	Kinds   []string
	Gesture bool
}

// PermissionStatus is a permission's state. Matches PBPermissionStatus.
type PermissionStatus int

const (
	// PermissionAsk is undecided: a request may ask. A page that asked and got it back
	// was neither granted nor denied, as when a prompt is closed.
	PermissionAsk PermissionStatus = iota
	PermissionGranted
	PermissionDenied
)

// DialogID is the engine's number for a page's dialog.
type DialogID int64

// Dialog is what a page asks: its kind, alert, confirm, prompt, beforeunload (leave the
// page), signin (a site's or a proxy's request for a username and password) or passkey
// (a passkey request, whose steps follow as PasskeySteps), its words (a sign-in's realm,
// a passkey request's site), a prompt's text to start from, the origin of the frame asking (or
// of the site or proxy), and whether a leave-page question is for a reload, or a sign-in
// is a proxy's.
type Dialog struct {
	ID          DialogID
	Tab         TabID
	Kind        string
	Message     string
	DefaultText string
	Origin      string
	Reload      bool
}

// FileChooserMode is what a page's file panel picks.
type FileChooserMode int

const (
	FileChooserOpen FileChooserMode = iota
	FileChooserOpenMultiple
	FileChooserFolder
	FileChooserSave
)

// FileChooserRequest is a page asking for files: its tab, what it picks, and the types
// it accepts, such as ".pdf" or "image/*", none for any.
type FileChooserRequest struct {
	Tab    TabID
	Mode   FileChooserMode
	Accept []string
}

// FileChooserAnswer says whether the panel opens, and in which folder, "" for the
// system's choice.
type FileChooserAnswer struct {
	Allow  bool   `json:"allow"`
	Folder string `json:"folder"`
}

// DownloadID is the engine's number for a download, for this run only.
type DownloadID uint32

// DownloadRequest is a download about to start: its tab, 0 for none, its address, the
// file name the engine suggests from its headers, its type, and whether it asked for the
// Save panel, as Save Link As does.
type DownloadRequest struct {
	ID     DownloadID
	Tab    TabID
	URL    string
	Name   string
	Mime   string
	SaveAs bool
	// Through is the addresses it was redirected through on its way to URL.
	Through []string
}

// Asked is the address the download was asked for, before any redirect.
func (r DownloadRequest) Asked() string {
	if len(r.Through) > 0 {
		return r.Through[0]
	}
	return r.URL
}

// DownloadTarget is where a download goes, and whether the Save panel shows first,
// starting there. Hold keeps it waiting, nothing saved, while the person is asked, until
// TargetDownload says where it goes.
type DownloadTarget struct {
	Path   string `json:"path"`
	Prompt bool   `json:"prompt"`
	Hold   bool   `json:"hold,omitempty"`
}

// DownloadState is where a download is.
type DownloadState int

const (
	DownloadProgress DownloadState = iota
	DownloadDone
	DownloadCancelled
	DownloadFailed
	// DownloadWaiting is one whose network went, which goes on by itself once there is one;
	// DownloadWaitingWiFi waits for Wi-Fi alone, as it began on it. Android only.
	DownloadWaiting
	DownloadWaitingWiFi
)

// Download is a download as the engine reports it. Total is -1 when unknown.
type Download struct {
	ID   DownloadID
	Path string
	// Name is the file's name, for ShowDownload: "" is the path's last part, which a phone's
	// published copy, a content:// address, doesn't have.
	Name     string
	URL      string
	Mime     string
	State    DownloadState
	Received int64
	Total    int64
	Paused   bool
	// Reason is why a failed one failed: "connection" when its connection failed or
	// dropped, "server" when the server refused it, "disk" when there was no room for
	// it, or "" for any other reason.
	Reason string
	// Referrer is the page it came from, as it was asked for, or "".
	Referrer string
	// Server is the address of the server it came from, an IP, or "" when it isn't known.
	Server string
}

// AddressSpace is where on the network an address is, as Chromium's local network access
// sorts them. Matches PBAddressSpace.
type AddressSpace int

const (
	// SpaceAny is only where a fetch is made from: the person's own request, which is
	// refused nothing.
	SpaceAny AddressSpace = iota
	// SpaceLoopback is this computer.
	SpaceLoopback
	// SpaceLocal is the network this computer is on: a router, a printer, another computer.
	SpaceLocal
	// SpacePublic is the internet.
	SpacePublic
)

// SpaceOf is the address space of a server's IP address: public for one that doesn't read
// as an address, as Chromium's checks take what they don't know.
func SpaceOf(address string) AddressSpace {
	ip, err := netip.ParseAddr(strings.Trim(address, "[]"))
	if err != nil {
		return SpacePublic
	}
	ip = ip.Unmap()
	switch {
	case ip.IsLoopback():
		return SpaceLoopback
	case ip.IsPrivate(), ip.IsLinkLocalUnicast(), ip.IsUnspecified(), cgnat.Contains(ip):
		return SpaceLocal
	}
	return SpacePublic
}

// cgnat is the shared address space between a carrier and its customers (RFC 6598), local as
// Chromium has it.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// MorePrivate says a server in space to is on a more private address than a request made
// from space from may reach: this computer or its network from the internet. This computer
// and its network count as one, as in Chromium's check.
func MorePrivate(to, from AddressSpace) bool {
	return from == SpacePublic && (to == SpaceLoopback || to == SpaceLocal)
}

// FetchID is Go's number for a fetch.
type FetchID int64

// FetchRequest is an address to fetch into a new file at Path, as a page at the address
// Page in Workspace would: through the engine's own network in the workspace's storage,
// which decides the cookies that go, with the page's origin as the request's initiator, its
// site as the site for cookies and its address as the referrer; with Page "", as the
// person's own request. Only http and https. From is the address space the request is made
// from, as the one the playlist that names URL came from: the engine's network refuses a
// server on a more private address; SpaceAny refuses none. Range is "first-last", bytes of
// it, or "" for all.
type FetchRequest struct {
	ID        FetchID
	Workspace string
	Page      string
	URL       string
	Path      string
	Range     string
	From      AddressSpace
}

// FetchOutcome is how a fetch ended. Matches PBFetchResult.
type FetchOutcome int

const (
	FetchOK FetchOutcome = iota
	// FetchRefused: not http or https, or its server is on a more private address than the
	// request was made from.
	FetchRefused
	// FetchConnection: its connection failed or dropped.
	FetchConnection
	// FetchServer: the server answered with an error.
	FetchServer
)

// Fetched is how a fetch ended: the HTTP status, 0 for none, the address space of the
// server that answered, the address that answered after any redirects, its type, and the
// file name the server gave it, or "".
type Fetched struct {
	ID      FetchID
	Outcome FetchOutcome
	Status  int
	Space   AddressSpace
	URL     string
	Mime    string
	Name    string
}

// DownloadCommand is what can be done to a running download.
type DownloadCommand int

const (
	DownloadCancel DownloadCommand = iota + 1
	DownloadPause
	DownloadResume
	DownloadRemove
	// DownloadOpen is a tap on a phone's notification of a finished download: Open.
	DownloadOpen
	// DownloadList is a tap on those notifications shown as one, of no download: the Downloads page.
	DownloadList
)

// LoadDetail is what the engine knows of a failed load (docs/crash-and-error-reports.md):
// the error, the addresses on the way, the connection, the name lookup and the time of each
// step. A field the engine doesn't know is empty.
type LoadDetail struct {
	// Error is the engine's name for it, ERR_QUIC_PROTOCOL_ERROR, and Code its number.
	Error string `json:"error,omitempty"`
	Code  int    `json:"code,omitempty"`
	// Chain is every address the load went to, redirects included, the failed one last.
	Chain []string `json:"chain,omitempty"`
	// Connection is the protocol it spoke, as the engine names it: "h3", "http/1.1".
	Connection string `json:"connection,omitempty"`
	// Socket is the address and port it connected to.
	Socket string `json:"socket,omitempty"`
	// DNSError is the name lookup's own error, and DNSSecure whether secure DNS gave it.
	DNSError  string `json:"dnsError,omitempty"`
	DNSSecure bool   `json:"dnsSecure,omitempty"`
	// Certificate is the certificate's errors, by the engine's names.
	Certificate []string `json:"certificate,omitempty"`
	// Steps is each step the load reached and when, in milliseconds from its start.
	Steps []LoadStep `json:"steps,omitempty"`
}

// LoadStep is one step of a load and when it came, in milliseconds from the load's start.
type LoadStep struct {
	Name string  `json:"name"`
	Ms   float64 `json:"ms"`
}

// Failure is why a navigation failed, in words any engine can say. A shell may match on
// them; the engine's own name for the error comes beside them, only to show.
type Failure string

const (
	FailNotFound    Failure = "not-found"    // The host's name doesn't resolve.
	FailOffline     Failure = "offline"      // There is no network.
	FailRefused     Failure = "refused"      // The host refused, reset or closed the connection.
	FailUnreachable Failure = "unreachable"  // No route to the host's address.
	FailTimeout     Failure = "timeout"      // The connection or the response took too long.
	FailTLS         Failure = "tls"          // The certificate or the TLS handshake failed.
	FailProxy       Failure = "proxy"        // The proxy failed.
	FailRedirects   Failure = "redirects"    // Too many redirects.
	FailBadResponse Failure = "bad-response" // An empty, invalid or undecodable response.
	FailBlocked     Failure = "blocked"      // The page's own rules or a port browsers refuse. The app's own block is the gate's.
	FailFile        Failure = "file"         // A local file is missing or can't be read.
	FailOther       Failure = "other"
)

// HTTPSWhy is why a navigation's https try failed.
type HTTPSWhy string

const (
	HTTPSCertificate HTTPSWhy = "certificate"   // A certificate error.
	HTTPSTimeout     HTTPSWhy = "timeout"       // No answer in time.
	HTTPSLoop        HTTPSWhy = "redirect-loop" // The https address sends back to http.
	HTTPSError       HTTPSWhy = "error"         // Any other failure to load it.
)

// Navigation is what becomes of a navigation a tab is about to make.
type Navigation int

const (
	// NavigationProceed lets it go on.
	NavigationProceed Navigation = iota
	// NavigationBlock stops it, and the tab shows that it was blocked.
	NavigationBlock
	// NavigationElsewhere stops it, and the tab stays as it was: the app has taken the
	// address to another tab.
	NavigationElsewhere
	// NavigationUpgrade lets an http navigation go on over https first (docs/https-first.md):
	// one that fails there asks HTTPSFailed. The engine goes on over http as asked for an
	// address no public certificate can have, as Chromium's HTTPS-Upgrades exempts it.
	NavigationUpgrade
)

// ErrUnknownCommand is DevToolsCommand's answer for a method it doesn't have.
var ErrUnknownCommand = errors.New("unknown command")

// Area is what a press at a point does.
type Area int

const (
	AreaPage  Area = iota // No region holds the point: it goes to the visible tab's page under it.
	AreaShell             // It goes to the shell.
	AreaDrag              // It moves the window.
)

// Region is one rectangle and what a press inside it does.
type Region struct {
	Rect Rect
	Area Area
}

// VisibleTab is a tab whose page a window shows, and where.
type VisibleTab struct {
	Tab  TabID `json:"tab"`
	Rect Rect  `json:"rect"`
}

// WindowLayout is everything the engine needs to make a window behave.
type WindowLayout struct {
	ViewW, ViewH float64      // The window size the shell measured; an engine places the pages only when it still has that size.
	Tabs         []VisibleTab // The tabs whose pages show, and where. Every other tab is hidden.
	Regions      []Region     // In order. The first that holds a point decides.
	FrameColor   string       // "#rrggbb", painted under the shell and the page.
	FrameDark    string       // In its place while the window is dark: the same, unless no colour is picked (tones.None).
	PageColor    string       // "#rrggbb", our own pages' background, the tones' --bar: shown where a page of ours has yet to draw.
	PageDark     string       // In its place while the window is dark.
	FrameWidth   float64      // The band drawn around the window's edge, over both.
	FrameBars    bool         // Android's navigation bar is the frame's colour too, as its status bar is: an installed app's page shows.
	FootColor    string       // "#rrggbb", Android's navigation bar while FrameBars is off; "" for its own white or near-black.
	Theme        Theme        // Light or dark for the window's own parts, or the system's.
}

// Theme is how the window's own parts, its buttons and title bar, are drawn.
type Theme int

const (
	ThemeSystem Theme = iota // Whatever the system is.
	ThemeLight
	ThemeDark
)

// At is the one hit test: what a press at x, y does.
func (l WindowLayout) At(x, y float64) Area {
	for _, r := range l.Regions {
		if r.Rect.Contains(x, y) {
			return r.Area
		}
	}
	return AreaPage
}

// ProcessCrash is a child process that died when it shouldn't have: a renderer, the GPU
// process or a utility process. The engine starts another when one is needed.
type ProcessCrash struct {
	Type     string // The kind of process, as the engine names it.
	Status   string // How it ended: "crashed", "was killed", "ran out of memory", "failed to launch", "was evicted for memory", "ended while in use" (Android: a crash, or Android ending it for memory, which content can't tell apart) or "exited abnormally".
	ExitCode int
	PID      int
	URL      string // The page a renderer showed, or "". crashes.log keeps its origin.
}

// WindowState is what the engine reports about its native window.
type WindowState struct {
	W, H         float64 // The content area, CSS pixels.
	Controls     Rect    // The native window buttons; empty when there are none.
	CornerRadius float64 // 0 when the corners are square.
	FullScreen   bool
	Bounds       Rect // The window's frame on screen, points, y down from the top of the main screen.
	Minimised    bool
	Zoomed       bool
}

// WindowRequest is what the window is asked to do. The first four are what pressing that
// window button does, so zoom and full screen go in or out. WindowFront brings the window
// to the front and makes the app the active one.
type WindowRequest int

const (
	WindowClose WindowRequest = iota + 1
	WindowMinimise
	WindowZoom
	WindowFullScreen
	WindowFront
)

// WindowMode is how a window sits on screen.
type WindowMode int

const (
	ModeNormal WindowMode = iota
	ModeMinimised
	ModeZoomed
	ModeFullScreen
)

// ContextMenu is what a long press or a right click in a page was on, at X, Y in the
// page: a link's address and words, an image's address (Media "image") or another
// medium's, and the selected text.
type ContextMenu struct {
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Link      string  `json:"link"`
	LinkText  string  `json:"linkText"`
	Src       string  `json:"src"`
	Media     string  `json:"media"`
	Selection string  `json:"selection"`
	// Editable says the press was in a field.
	Editable bool `json:"editable"`
	// The frame the press was in: its address, its id as extensions know it, 0 for the page
	// itself, and whether it is one inside the page.
	FrameURL string `json:"frameUrl,omitempty"`
	FrameID  int    `json:"frameId,omitempty"`
	Subframe bool   `json:"subframe,omitempty"`
	// Misspelt is the misspelt word in a field the press was on, and Suggestions the system's
	// for it, best first.
	Misspelt    string   `json:"misspelt,omitempty"`
	Suggestions []string `json:"suggestions,omitempty"`
}

// HistoryEntry is one entry of a tab's session history: the address it shows and the
// page's title, "" when it had none.
type HistoryEntry struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}
