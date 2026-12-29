// Package mockengine is a browser engine with no browser in it. Its page is a set of
// buttons that fire the events real content would, for the tab it shows: navigation,
// title, failure, crash, a page opening a tab, a key press, full screen. A window shows a
// mock page for each tab its layout lists.
package mockengine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"projectb/engine"
	"projectb/securedns"
)

// loadDelay is how long a mock page takes to load.
const loadDelay = 100 * time.Millisecond

// Controls is where the mock's window controls sit: what macOS 26 gives a window with
// a unified toolbar, whose buttons centre 26px down. Full screen hides them.
var Controls = engine.Rect{X: 19, Y: 19, W: 60, H: 14}

// CornerRadius is what macOS 26 rounds that window's corners with. Full screen has none.
const CornerRadius = 26.0

// Width and Height are a mock window's content size until its dev window reports its
// own, as the real window's first size.
const (
	Width  = 1100.0
	Height = 700.0
)

// Keys are the names the mock page uses for key presses, as a Mac keyboard has them.
var Keys = map[string]engine.Key{
	"focusAddressBar": {Code: 'L', Mods: engine.ModCmd},
	"escape":          {Code: 0x1b},
	"newTab":          {Code: 'T', Mods: engine.ModCmd},
	"newWindow":       {Code: 'N', Mods: engine.ModCmd},
	"closeTab":        {Code: 'W', Mods: engine.ModCmd},
	"nextTab":         {Code: 0xDD, Mods: engine.ModCmd | engine.ModShift},
	"previousTab":     {Code: 0xDB, Mods: engine.ModCmd | engine.ModShift},
	"recentTab":       {Code: 0x09, Mods: engine.ModCtrl},
	"recentTabBack":   {Code: 0x09, Mods: engine.ModCtrl | engine.ModShift},
	"tab1":            {Code: '1', Mods: engine.ModCmd},
	"tab2":            {Code: '2', Mods: engine.ModCmd},
	"tab3":            {Code: '3', Mods: engine.ModCmd},
	"tab9":            {Code: '9', Mods: engine.ModCmd},
	"settings":        {Code: 0xBC, Mods: engine.ModCmd},
	"f10":             {Code: 0x79},
	"alt":             {Code: 0x12, Mods: engine.ModAlt},
	"splitRight":      {Code: 'D', Mods: engine.ModCmd | engine.ModAlt},
	"splitDown":       {Code: 'D', Mods: engine.ModCmd | engine.ModShift},
	"paneLeft":        {Code: 0x25, Mods: engine.ModCtrl | engine.ModCmd},
	"paneRight":       {Code: 0x27, Mods: engine.ModCtrl | engine.ModCmd},
	"paneUp":          {Code: 0x26, Mods: engine.ModCtrl | engine.ModCmd},
	"paneDown":        {Code: 0x28, Mods: engine.ModCtrl | engine.ModCmd},
	"dividerLeft":     {Code: 0x25, Mods: engine.ModCtrl | engine.ModShift | engine.ModCmd},
	"dividerRight":    {Code: 0x27, Mods: engine.ModCtrl | engine.ModShift | engine.ModCmd},
	"dividerUp":       {Code: 0x26, Mods: engine.ModCtrl | engine.ModShift | engine.ModCmd},
	"dividerDown":     {Code: 0x28, Mods: engine.ModCtrl | engine.ModShift | engine.ModCmd},
	"zoomPane":        {Code: 0x0D, Mods: engine.ModShift | engine.ModCmd},
}

// tab is one mock tab's session history and what its page shows.
type tab struct {
	// document is what a document's page was sent, nil for any other tab.
	document []DocumentMessage
	history  []string // The committed URLs.
	pos      int      // The current one in history, or -1 before the first.
	navSeq   int
	// nav is the id of the latest navigation, from the engine's one counter, as content's.
	nav     int64
	state   string // What the mock page shows: empty, loading, loaded, blocked, crashed.
	current string
	zoom    float64
	// sound is what the tab plays, which a test sets with Fire's "sound".
	sound engine.Sound
	// awake is what keeps it from sleeping, which a test sets with Fire's "awake".
	awake string
	// workspace is the app's id for the workspace the tab is in, "" for the profile's own storage.
	workspace string
	// internal says it is one of ours, in our pages' context, and page is which of our
	// pages it shows, as its address names it.
	internal bool
	page     string
}

// Engine implements engine.Engine. Run is the main thread: everything happens there,
// as it does with real content. Each window the app makes is a dev window of its own, the
// shell at /?window=<id> on the dev server.
type Engine struct {
	leaveVideo engine.TabID
	// NoControls: the windows have no controls of the OS's, as on Linux and Windows,
	// where the shell draws its own (ui/WindowButtons.vue). The mock's -platform sets it.
	NoControls bool
	// InlineThumbnails gives each tab's picture as a data: URL, where no server serves
	// them: in a web page (core/cmd/webdemo). Set before Run.
	InlineThumbnails bool
	// PushChecks counts the app's calls of CheckPushes.
	PushChecks int

	queue    chan func()
	listener engine.Listener
	nextTab  engine.TabID
	nextNav  int64
	tabs     map[engine.TabID]*tab
	// first is the workspace the app last said is first; erased are the erases it asked
	// for, in order. The mock makes no tab on its own, so only tests read them, as they do
	// the profile folders the app opened.
	// unsaved is the tabs whose pages a test gave unsaved work: "yes", or "silent" for one
	// that never answers. Main thread.
	unsaved map[engine.TabID]string
	// slept are the tabs SleepTab put to sleep, and memory what ReadMemory reads.
	slept  []engine.TabID
	asleep map[engine.TabID]bool // Those of them not shown since.
	memory *engine.Memory
	first  string
	erased []Erase
	// siteData is what each workspace's storage holds, by host, and what a quit would
	// erase (sitedata.go).
	siteData       map[string][]engine.SiteData
	quitWorkspaces []string
	quitErasure    engine.Erasure
	profiles       []string
	rules          []engine.BlockRules
	secureDNS      []string
	http3Off       []string
	desktopSites   []string
	// blocker is the blocker's table the app last set, nil for none; blockerChanges counts
	// BlockerChanged; blockingOff is the origins last set. Main thread.
	blocker        unsafe.Pointer
	blockerChanges int
	blockingOff    []string
	// badCerts is the hosts a test gave a bad certificate, each to why it is bad, as
	// engine.CertificateError says it. Main thread.
	badCerts map[string]string
	// httpOnly is the hosts a test gave no https: an upgraded navigation's try fails
	// there. Main thread.
	httpOnly map[string]bool
	// printed is the tabs whose pages the app printed, in order. Under mu.
	printed []engine.TabID
	// inspected is the tabs whose developer tools the app opened, in order, and inspectedAt
	// those on what a menu was on. Under mu.
	inspected, inspectedAt []engine.TabID
	// The page scripts the app gave, by world, the document each frame that spoke has, and
	// what the app sent to page scripts (forms.go).
	pageScripts   map[int]string
	pageDocuments map[string]string
	pageSent      []PageSent
	// captures are the pictures the app asked for, in order, and thumbs each tab's latest.
	// Under mu.
	captures []Capture
	thumbs   map[engine.TabID]thumbnail
	// perms is the page's permission requests and the app's answers.
	perms permissionLog

	// Written on the main thread, read by the dev server's goroutines.
	mu                 sync.Mutex
	windows            map[engine.WindowID]*window
	feeds              map[engine.WindowID]*Feeds
	requests           []engine.WindowRequest
	fromApp            []string
	modes              []engine.WindowMode
	closed             []engine.WindowID
	quit               bool
	refused            int // RefuseQuit
	shownColor         string
	menu               engine.Menu
	edits              []engine.EditCommand
	netLog, crashDumps string
	clipboard          string
	downloads          downloads
	fetches            fetches
	chooser            []engine.FileChooserAnswer
	dialogs            dialogs
	finds              finds
	// focused is the tab last given the keyboard, by FocusTab or a press in its page.
	focused engine.TabID
	// shared is the file ShareFile last offered, as a share sheet would; published, the
	// one PublishFile was last given.
	shared, published string
	// sharedText is the text ShareText last offered; copiedImage, the file CopyImage last
	// put on the clipboard; savedImages, every SaveImage asked, in order.
	sharedText, copiedImage string
	// respelt is the word ReplaceMisspelling last put in a page.
	respelt     string
	savedImages []SavedImage
	// deleted is what DeleteDownload was given.
	deleted []string
	// left is whether the back key left the app, as Android does with no tab to go back
	// in or close.
	left bool
	// showRegions is the Show window regions flag, as the app launched with it.
	showRegions bool
	// folder is what the next ChooseFolder answers, as a test sets it ("choose"), and
	// folderStarts where each one asked opened.
	folder       string
	folderStarts []string
	// settings are what the settings page in each tab of ours hears.
	settings map[engine.TabID]*Feed

	// The fake extension runtime, in a build with extensions.
	extensions extensionRuntime
}

// window is one mock window.
type window struct {
	page   engine.Page
	layout engine.WindowLayout
	// visible are the tabs the layout shows, in its order. The window has a mock page for
	// each, by its place in the list, its slot, and pages is what each slot's shows.
	visible           []engine.TabID
	pages             [][]byte
	hidden            []engine.TabID // Tabs told they are hidden by the last layout.
	full              bool           // Full screen, so there are no window controls.
	w, h              float64        // The window's content size.
	bounds            engine.Rect    // Its frame on screen.
	minimised, zoomed bool
	// ours are our tabs whose page this window holds, as the real window holds their
	// views: the tabs of ours its layout was the last to show, until they close. The dev
	// window keeps a frame of our page for each.
	ours      []our
	shellBack bool               // The phone's back key goes to the shell.
	reported  engine.WindowState // The last one reported.
	// focusWaiting is the tab FocusTab gave the keyboard before the window showed it, or 0.
	focusWaiting engine.TabID
}

// our is one of our tabs, and which of our pages it shows.
type our struct {
	Tab  engine.TabID `json:"tab"`
	Page string       `json:"page"`
}

// Feeds are what one window's dev window hears.
type Feeds struct {
	Shell Feed // Messages to the shell page.
	Page  Feed // State for the mock pages, each message for one slot.
	// What the dev window draws with the shell, where the real window has views of its
	// own: the pages, ours among them, and an extension's popup. Each message is
	// WindowState's.
	Window Feed
}

// New returns an engine. Call Run to start its main thread.
func New() *Engine {
	return &Engine{queue: make(chan func(), 4096), tabs: map[engine.TabID]*tab{},
		windows: map[engine.WindowID]*window{}, feeds: map[engine.WindowID]*Feeds{}, settings: map[engine.TabID]*Feed{}}
}

// Run is the main loop. It never returns.
func (e *Engine) Run() {
	for fn := range e.queue {
		fn()
	}
}

// PageURL, OurPage and ViewSourceURL name addresses as the real engine does, though
// the mock loads none of them.
// webSchemes are the schemes a tab loads itself, ours, chrome:, among them; a link to any
// other is an app's.
var webSchemes = map[string]bool{"http": true, "https": true, "about": true, "data": true, "blob": true, "file": true, "javascript": true, "chrome": true, "devtools": true}

func (e *Engine) PageURL(p engine.Page) string {
	if p == engine.PageTools {
		return "devtools://devtools/"
	}
	return "chrome://" + string(p) + "/"
}

func (e *Engine) OurPage(raw string) (engine.Page, bool) {
	u, err := url.Parse(raw)
	if err == nil && u.Scheme == "devtools" && u.Host == "devtools" {
		return engine.PageTools, true
	}
	if err != nil || u.Scheme != "chrome" || u.Host == "" {
		return "", false
	}
	return engine.Page(strings.ToLower(u.Host) + strings.TrimSuffix(u.Path, "/")), true
}

func (e *Engine) ViewSourceURL(u string) string { return "view-source:" + u }

// OpenProfile records the profile's folder. The mock keeps no site data, so the folder
// is only for tests.
func (e *Engine) OpenProfile(dir string) { e.profiles = append(e.profiles, dir) }

// Profiles are the folders the app opened, in order. On the main thread.
func (e *Engine) Profiles() []string { return e.profiles }

// SetBlockRules records the rules. The mock's pages make no requests to refuse.
func (e *Engine) SetBlockRules(r engine.BlockRules) { e.rules = append(e.rules, r) }

// SetSecureDNS records the mode and template, as "mode template". The mock's pages look
// nothing up.
func (e *Engine) SetSecureDNS(mode, template string) {
	e.secureDNS = append(e.secureDNS, strings.TrimSpace(mode+" "+template))
}

// SetHTTP3Off records the port and domains, as "port domain domain". The mock's pages
// connect nowhere.
func (e *Engine) SetHTTP3Off(port int, domains []string) {
	e.http3Off = append(e.http3Off, strings.Join(append([]string{strconv.Itoa(port)}, domains...), " "))
}

// SetDesktopSites records the default and the domains, as "on|off domain domain".
func (e *Engine) SetDesktopSites(byDefault bool, domains []string) {
	e.desktopSites = append(e.desktopSites, strings.Join(append([]string{map[bool]string{true: "on", false: "off"}[byDefault]}, domains...), " "))
}

// DesktopSites is what the app set, in order. On the main thread.
func (e *Engine) DesktopSites() []string { return e.desktopSites }

// SetDesktopSite loads the tab's page again, as the real one does, and says it committed
// the way asked.
func (e *Engine) SetDesktopSite(id engine.TabID, on bool) {
	t := e.tabs[id]
	if t == nil || t.pos < 0 {
		return
	}
	e.Reload(id)
	e.listener.DesktopSite(id, on)
}

// HTTP3Off is what the app set, in order. On the main thread.
func (e *Engine) HTTP3Off() []string { return e.http3Off }

// SecureDNS is what the app set, in order. On the main thread.
func (e *Engine) SecureDNS() []string { return e.secureDNS }

// ResolveHost answers 127.0.0.1 for any name but one ending in .invalid, which no name
// server can have, and which fails as ERR_NAME_NOT_RESOLVED.
func (e *Engine) ResolveHost(id int64, host string) {
	if strings.HasSuffix(host, ".invalid") {
		e.Post(func() { e.listener.HostResolved(id, nil, "ERR_NAME_NOT_RESOLVED") })
		return
	}
	e.Post(func() { e.listener.HostResolved(id, []string{"127.0.0.1"}, "") })
}

// CheckSecureDNS answers that the server looked a name up, but one whose host ends in
// .invalid, which no server can have, so a test and the shell's contract can show both.
func (e *Engine) CheckSecureDNS(template string) {
	ok := !strings.HasSuffix(securedns.Host(template), ".invalid")
	e.Post(func() { e.listener.SecureDNSChecked(template, ok) })
}

// SetBlocker keeps the blocker's table, for a test to read. The mock's pages make no
// requests.
func (e *Engine) SetBlocker(hooks unsafe.Pointer) { e.blocker = hooks }

// Blocker is the table the app last set, nil for none. Main thread.
func (e *Engine) Blocker() unsafe.Pointer { return e.blocker }

// BlockerChanged counts the app's word that the rules changed.
func (e *Engine) BlockerChanged() { e.blockerChanges++ }

// BlockerChanges is how many times the app said the rules changed. Main thread.
func (e *Engine) BlockerChanges() int { return e.blockerChanges }

// SetBlockingOff keeps the origins where the blocker is off.
func (e *Engine) SetBlockingOff(origins []string) { e.blockingOff = slices.Clone(origins) }

// BlockingOff is the origins the app last set. Main thread.
func (e *Engine) BlockingOff() []string { return e.blockingOff }

// BlockRules are the rules the app set, in order. On the main thread.
func (e *Engine) BlockRules() []engine.BlockRules { return e.rules }

// SetSwitches takes the switches the app launches with, from the flags saved in the
// profile, as the real engine finds them on its command line before content starts.
// Call it before the app starts.
func (e *Engine) SetSwitches(switches []string) {
	e.showRegions = slices.Contains(switches, "--pb-show-regions")
}

// Feeds are window w's feeds, whether or not the window exists yet. Any goroutine.
func (e *Engine) Feeds(w engine.WindowID) *Feeds {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.feeds[w] == nil {
		e.feeds[w] = &Feeds{}
	}
	return e.feeds[w]
}

// PageFeed is what the page of ours in tab hears, whether or not the tab exists yet. Any
// goroutine.
func (e *Engine) PageFeed(tab engine.TabID) *Feed {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.settings[tab] == nil {
		e.settings[tab] = &Feed{}
	}
	return e.settings[tab]
}

// SetListener sets who hears the engine's events, and reports the windows the app has
// made so far to it, as the real engine does once the call that made each has returned.
func (e *Engine) SetListener(l engine.Listener) {
	e.listener = l
	for _, w := range slices.Sorted(maps.Keys(e.windows)) {
		e.reportWindow(w)
	}
}

func (e *Engine) reportWindow(w engine.WindowID) {
	win := e.windows[w]
	if win == nil {
		return
	}
	s := engine.WindowState{W: win.w, H: win.h, FullScreen: win.full, Bounds: win.bounds, Minimised: win.minimised, Zoomed: win.zoomed}
	if !win.full {
		if !e.NoControls {
			s.Controls = Controls
		}
		s.CornerRadius = CornerRadius
	}
	e.mu.Lock()
	win.reported = s
	e.mu.Unlock()
	e.listener.WindowChanged(w, s)
	e.Feeds(w).Window.Publish(e.WindowState(w))
}

// Resize is window w's dev window reporting its content size, as the real window reports
// a resize. One whose window closed reports to no one. Any goroutine.
func (e *Engine) Resize(w engine.WindowID, width, height float64) {
	e.Post(func() {
		if win := e.windows[w]; win != nil {
			win.w, win.h = width, height
			e.reportWindow(w)
		}
	})
}

// Reported is the state window w last reported.
func (e *Engine) Reported(w engine.WindowID) engine.WindowState {
	e.mu.Lock()
	defer e.mu.Unlock()
	if win := e.windows[w]; win != nil {
		return win.reported
	}
	return engine.WindowState{}
}

// CreateWindow makes a window. The first one's colour is what the real window paints
// when it first goes on screen.
func (e *Engine) CreateWindow(w, near engine.WindowID, page engine.Page, l engine.WindowLayout) {
	e.mu.Lock()
	if len(e.windows) == 0 && e.shownColor == "" {
		e.shownColor = l.FrameColor
	}
	// Every mock window starts where the real first one does.
	e.windows[w] = &window{page: page, layout: l, w: Width, h: Height, bounds: engine.Rect{X: 80, Y: 60, W: Width, H: Height}}
	e.mu.Unlock()
	if e.listener != nil {
		e.Post(func() { e.reportWindow(w) })
	}
}

// SetWindowApp does nothing: the dev windows are under no icon.
func (e *Engine) SetWindowApp(engine.WindowID, string) {}

// SetWindowPage loads another page in the window. Its dev window loads the shell its state
// names.
func (e *Engine) SetWindowPage(w engine.WindowID, page engine.Page) {
	e.mu.Lock()
	e.windows[w].page = page
	e.mu.Unlock()
	e.Feeds(w).Window.Publish(e.WindowState(w))
}

func (e *Engine) CreateTab(workspace string, _ bool) engine.TabID {
	e.nextTab++
	e.tabs[e.nextTab] = &tab{pos: -1, state: "empty", workspace: workspace}
	return e.nextTab
}

func (e *Engine) CreateInternalTab() engine.TabID {
	id := e.CreateTab("", false)
	e.tabs[id].internal = true
	return id
}

// CreateDocumentTab makes a tab for a document. The mock keeps no page: a test plays it, with
// the messages sent to it in Document.
func (e *Engine) CreateDocumentTab([]byte) engine.TabID {
	id := e.CreateTab("", false)
	e.tabs[id].document = []DocumentMessage{}
	return id
}

// DocumentMessage is one message sent to a document's page.
type DocumentMessage struct {
	Data   []byte
	Binary bool
}

// SendToDocument keeps the message for Document.
func (e *Engine) SendToDocument(id engine.TabID, data []byte, binary bool) {
	if t := e.tabs[id]; t != nil && t.document != nil {
		t.document = append(t.document, DocumentMessage{append([]byte(nil), data...), binary})
	}
}

// Document is what a document's page was sent, in order. Main thread.
func (e *Engine) Document(id engine.TabID) []DocumentMessage {
	if t := e.tabs[id]; t != nil {
		return t.document
	}
	return nil
}

// Internal says whether a tab is one of ours. Main thread.
func (e *Engine) Internal(id engine.TabID) bool {
	t := e.tabs[id]
	return t != nil && t.internal
}

// Workspace is the workspace a tab is in, "" for the profile's own storage. Main thread.
func (e *Engine) Workspace(id engine.TabID) string {
	if t := e.tabs[id]; t != nil {
		return t.workspace
	}
	return ""
}

func (e *Engine) SetFirstWorkspace(workspace string) { e.first = workspace }

// FirstWorkspace is the workspace the app last said is first. Main thread.
func (e *Engine) FirstWorkspace() string { return e.first }

// Erase is one erase the app asked for: the workspace, how many of its tabs were still
// open then, which the app closes first, and what it asked for.
type Erase struct {
	Workspace string
	Open      int
	engine.Erasure
}

func (e *Engine) EraseWorkspace(workspace string, r engine.Erasure) {
	open := 0
	for _, t := range e.tabs {
		if t.workspace == workspace && !t.internal {
			open++
		}
	}
	e.erased = append(e.erased, Erase{workspace, open, r})
	e.eraseSiteData(workspace, r)
}

// Erased are the erases the app asked for, in order. Main thread.
func (e *Engine) Erased() []Erase { return slices.Clone(e.erased) }

// KeepsAwake is what a test said of the tab's page with Fire's "awake".
func (e *Engine) KeepsAwake(id engine.TabID) []string {
	if t := e.tabs[id]; t != nil {
		return strings.Fields(t.awake)
	}
	return []string{"unknown"}
}

// SleepTab gives the page of a tab not shown back, as the real one does, until it shows again.
func (e *Engine) SleepTab(id engine.TabID) bool {
	t := e.tabs[id]
	if t == nil || t.awake == "shown" || e.asleep[id] {
		return false
	}
	if e.asleep == nil {
		e.asleep = map[engine.TabID]bool{}
	}
	e.slept, e.asleep[id] = append(e.slept, id), true
	return true
}

// Slept are the tabs put to sleep, in order. Main thread.
func (e *Engine) Slept() []engine.TabID { return slices.Clone(e.slept) }

// ReadMemory is what a test said with Fire's "memory", or a process for each tab with a page,
// of sizes that differ, and the browser's own.
func (e *Engine) ReadMemory() {
	m := e.memory
	if m == nil {
		const mb = 1 << 20
		m = &engine.Memory{Computer: 16 << 30, Processes: []engine.Process{
			{Kind: engine.ProcessBrowser, Bytes: 180 * mb}, {Kind: engine.ProcessGraphics, Bytes: 240 * mb},
			{Kind: engine.ProcessNetwork, Bytes: 40 * mb}, {Kind: engine.ProcessRenderer, Bytes: 90 * mb},
		}}
		for _, id := range slices.Sorted(maps.Keys(e.tabs)) {
			if e.tabs[id].current != "" && !e.tabs[id].internal && !e.asleep[id] {
				m.Processes = append(m.Processes, engine.Process{Kind: engine.ProcessRenderer, Bytes: (60 + 37*int64(id)) * mb, Tabs: []engine.TabID{id}, Pages: []engine.TabID{id}})
			}
		}
	}
	e.Post(func() { e.listener.MemoryRead(*m) })
}

// AskUnsaved: a page answers on a later turn, as the real one's process does.
func (e *Engine) AskUnsaved(id engine.TabID) bool {
	switch e.unsaved[id] {
	case "yes":
		e.Post(func() { e.listener.UnsavedAnswered(id, true) })
	case "silent":
	default:
		return false
	}
	return true
}

// RefuseQuit is counted, for Refused.
func (e *Engine) RefuseQuit() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.refused++
}

// Refused is how many times the app refused the system's quit.
func (e *Engine) Refused() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.refused
}

// AskToCloseTab: the mock's pages have no beforeunload, so each may go at once.
func (e *Engine) AskToCloseTab(engine.TabID) bool { return false }

func (e *Engine) CloseTab(id engine.TabID) {
	e.dropDialogs(id)
	e.dropThumbnail(id)
	delete(e.tabs, id)
	for w, win := range e.windows {
		for slot, v := range win.visible {
			if v == id {
				e.publishPage(w, slot, 0, "none", "")
			}
		}
		if e.letGo(win, id) {
			e.Feeds(w).Window.Publish(e.WindowState(w))
		}
	}
}

// letGo takes one of our tabs out of the window's, and says whether it was there.
func (e *Engine) letGo(win *window, id engine.TabID) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := len(win.ours)
	win.ours = slices.DeleteFunc(win.ours, func(o our) bool { return o.Tab == id })
	return len(win.ours) != n
}

func (e *Engine) LoadURL(id engine.TabID, u string) { e.navigate(id, u) }

// LoadURLFromApp is LoadURL, kept in FromApp.
func (e *Engine) LoadURLFromApp(id engine.TabID, u string) {
	e.mu.Lock()
	e.fromApp = append(e.fromApp, u)
	e.mu.Unlock()
	e.navigate(id, u)
}

// FromApp are the addresses the app loaded as links another app sent, in order.
func (e *Engine) FromApp() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.fromApp...)
}

// Loaded is the address a tab's page last committed, "" for none. Main thread.
func (e *Engine) Loaded(id engine.TabID) string {
	if t := e.tabs[id]; t != nil {
		return t.current
	}
	return ""
}

func (e *Engine) GoBack(id engine.TabID) {
	if t := e.tabs[id]; t != nil && t.pos > 0 {
		e.moveTo(id, t.pos-1)
	}
}

func (e *Engine) GoForward(id engine.TabID) {
	if t := e.tabs[id]; t != nil && t.pos < len(t.history)-1 {
		e.moveTo(id, t.pos+1)
	}
}

// ListHistory answers on a later task, as content would, with the tab's committed
// addresses and their titles.
func (e *Engine) ListHistory(id engine.TabID) {
	t := e.tabs[id]
	if t == nil {
		return
	}
	entries := make([]engine.HistoryEntry, len(t.history))
	for i, u := range t.history {
		entries[i] = engine.HistoryEntry{URL: u, Title: titleOf(u)}
	}
	current := t.pos
	e.Post(func() { e.listener.HistoryListed(id, entries, current) })
}

func (e *Engine) GoToHistory(id engine.TabID, index int) {
	if t := e.tabs[id]; t != nil && index >= 0 && index < len(t.history) && index != t.pos {
		e.moveTo(id, index)
	}
}

func (e *Engine) Reload(id engine.TabID) {
	if t := e.tabs[id]; t != nil && t.pos >= 0 {
		e.moveTo(id, t.pos)
	}
}

// RequestWindow does what the real window does with each request, as far as what it
// reports goes, and records every request. Closing says the window closed.
func (e *Engine) RequestWindow(w engine.WindowID, r engine.WindowRequest) {
	e.mu.Lock()
	e.requests = append(e.requests, r)
	e.mu.Unlock()
	switch r {
	case engine.WindowClose:
		// Like the real one, it closes on a later turn, after the call that asked.
		e.Post(func() {
			for slot := range max(1, len(e.windows[w].visible)) {
				e.publishPage(w, slot, 0, "closed", "")
			}
			e.mu.Lock()
			delete(e.windows, w)
			e.closed = append(e.closed, w)
			e.mu.Unlock()
			e.listener.WindowClosed(w)
		})
	case engine.WindowFullScreen:
		e.windows[w].full = !e.windows[w].full
		e.reportWindow(w)
	case engine.WindowMinimise:
		e.windows[w].minimised = true
		e.reportWindow(w)
	case engine.WindowZoom:
		e.windows[w].zoomed = !e.windows[w].zoomed
		e.reportWindow(w)
	case engine.WindowFront:
		e.windows[w].minimised = false
		e.reportWindow(w)
		// Like the real one, it has the focus on a later turn.
		e.Post(func() {
			if e.windows[w] != nil {
				e.listener.WindowFocused(w)
			}
		})
	}
}

// SetWindowMode puts the window into a mode, as the real one does, and reports it.
func (e *Engine) SetWindowMode(w engine.WindowID, m engine.WindowMode) {
	e.mu.Lock()
	e.modes = append(e.modes, m)
	e.mu.Unlock()
	win := e.windows[w]
	win.full, win.minimised, win.zoomed = m == engine.ModeFullScreen, m == engine.ModeMinimised, m == engine.ModeZoomed
	e.reportWindow(w)
}

// SetWindowBounds moves and sizes the window, as the real one does, and reports it.
func (e *Engine) SetWindowBounds(w engine.WindowID, r engine.Rect) {
	e.windows[w].bounds = r
	e.reportWindow(w)
}

// The real window puts each visible tab's view where the layout says, and tells a tab
// that leaves the list it is hidden. The mock says where each goes on the window's Window
// feed, and its dev window puts a mock page there for each, by slot: a slot that shows
// another tab now hears what that tab shows.
func (e *Engine) SetWindowLayout(w engine.WindowID, l engine.WindowLayout) {
	win := e.windows[w]
	var visible []engine.TabID
	for _, v := range l.Tabs {
		if e.tabs[v.Tab] != nil {
			visible = append(visible, v.Tab)
			delete(e.asleep, v.Tab)
		}
	}
	// Our tabs it shows are its now, and no other window's.
	for _, id := range visible {
		if t := e.tabs[id]; t.internal && !slices.ContainsFunc(win.ours, func(o our) bool { return o.Tab == id }) {
			for other, o := range e.windows {
				if other != w && e.letGo(o, id) {
					e.Feeds(other).Window.Publish(e.WindowState(other))
				}
			}
			e.mu.Lock()
			win.ours = append(win.ours, our{id, t.page})
			e.mu.Unlock()
		}
	}
	e.mu.Lock()
	win.layout = l
	win.hidden = win.hidden[:0]
	for _, id := range win.visible {
		if !slices.Contains(visible, id) && e.tabs[id] != nil && !e.shownElsewhere(w, id) {
			win.hidden = append(win.hidden, id)
		}
	}
	old := win.visible
	win.visible = visible
	if win.focusWaiting != 0 && slices.Contains(visible, win.focusWaiting) {
		e.focused, win.focusWaiting = win.focusWaiting, 0
	}
	e.mu.Unlock()
	e.Feeds(w).Window.Publish(e.WindowState(w))
	for slot, id := range visible {
		if slot >= len(old) || old[slot] != id {
			t := e.tabs[id]
			e.publishPage(w, slot, id, t.state, t.current)
		}
	}
}

// shown is the tab in window w's slot, or 0.
func (e *Engine) shown(w engine.WindowID, slot int) engine.TabID {
	if win := e.windows[w]; win != nil && slot < len(win.visible) {
		return win.visible[slot]
	}
	return 0
}

// shownElsewhere says whether a window other than w shows a tab: one that moved there,
// which the real engine doesn't tell it is hidden as it leaves w.
func (e *Engine) shownElsewhere(w engine.WindowID, id engine.TabID) bool {
	for other, win := range e.windows {
		if other != w && slices.Contains(win.visible, id) {
			return true
		}
	}
	return false
}

// Page is where a layout puts the first visible tab's page, or nothing.
func Page(l engine.WindowLayout) engine.Rect {
	if len(l.Tabs) == 0 {
		return engine.Rect{}
	}
	return l.Tabs[0].Rect
}

// Layout is the last layout the app gave window w, or none once it closed.
func (e *Engine) Layout(w engine.WindowID) engine.WindowLayout {
	e.mu.Lock()
	defer e.mu.Unlock()
	if win := e.windows[w]; win != nil {
		return win.layout
	}
	return engine.WindowLayout{}
}

// Open says whether window w is open. Main thread.
func (e *Engine) Open(w engine.WindowID) bool { return e.windows[w] != nil }

// Windows are the windows open now.
func (e *Engine) Windows() []engine.WindowID {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Sorted(maps.Keys(e.windows))
}

// Requests are the window requests the app made, in order.
func (e *Engine) Requests() []engine.WindowRequest {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.WindowRequest(nil), e.requests...)
}

// Modes are the modes the app asked windows into, in order.
func (e *Engine) Modes() []engine.WindowMode {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.WindowMode(nil), e.modes...)
}

// ShownColor is the colour the first window painted when it went on screen.
func (e *Engine) ShownColor() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.shownColor
}

func (e *Engine) ReloadBypassingCache(id engine.TabID) { e.Reload(id) }

func (e *Engine) Stop(id engine.TabID) {
	if t := e.tabs[id]; t != nil && t.state == "loading" {
		t.navSeq++
		t.state = "loaded"
		e.listener.LoadingChanged(id, false)
	}
}

func (e *Engine) Zoom(id engine.TabID, factor float64) {
	if t := e.tabs[id]; t != nil {
		t.zoom = factor
	}
}

// SetMuted mutes the tab, and says so.
func (e *Engine) SetMuted(id engine.TabID, on bool) {
	if t := e.tabs[id]; t != nil && t.sound.Muted != on {
		t.sound.Muted = on
		e.listener.TabSound(id, t.sound)
	}
}

// SetVideoFloating floats the page's video, or puts it back, and says so: one that is
// audible, as the real engine asks a page that plays.
func (e *Engine) SetVideoFloating(id engine.TabID, on bool) {
	if t := e.tabs[id]; t != nil && t.sound.Floating != on && (t.sound.Audible || !on) {
		t.sound.Floating = on
		e.listener.TabSound(id, t.sound)
	}
}

// SetLeaveVideo keeps the tab a phone would float as the app is left.
func (e *Engine) SetLeaveVideo(id engine.TabID) { e.leaveVideo = id }

// LeaveVideo is the tab SetLeaveVideo last named.
func (e *Engine) LeaveVideo() engine.TabID { return e.leaveVideo }

func (e *Engine) ZoomOf(id engine.TabID) float64 {
	if t := e.tabs[id]; t != nil && t.zoom != 0 {
		return t.zoom
	}
	return 1
}

// DuplicateTab copies the tab's history into a new hidden tab, of its kind and in its
// workspace.
func (e *Engine) DuplicateTab(id engine.TabID) engine.TabID {
	n := e.CreateTab(e.Workspace(id), false)
	if t := e.tabs[id]; t != nil {
		c := *t
		c.history = append([]string(nil), t.history...)
		e.tabs[n] = &c
	}
	return n
}

func (e *Engine) Edit(c engine.EditCommand) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.edits = append(e.edits, c)
}

func (e *Engine) WriteClipboard(text string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.clipboard = text
}

// mockDetail is what the mock engine knows of a failed load at u: what a real engine
// would say of one over QUIC, for the report's every line to show.
func mockDetail(u, code string) engine.LoadDetail {
	return engine.LoadDetail{
		Error: code, Code: -356, Chain: []string{u}, Connection: "h3", Socket: "192.0.2.7:443",
		Steps: []engine.LoadStep{{Name: "lookup", Ms: 4}, {Name: "connect", Ms: 31}, {Name: "failed", Ms: 212}},
	}
}

// FinishNetLog hands over the net log SetNetLog named, as an engine's closed one.
func (e *Engine) FinishNetLog() {
	e.mu.Lock()
	path := e.netLog
	e.mu.Unlock()
	e.Post(func() { e.listener.NetLogFinished(path) })
}

// SetNetLog is the net log FinishNetLog hands over from now on, "" for none.
func (e *Engine) SetNetLog(path string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.netLog = path
}

// CrashDumps is what SetCrashDumps gave.
func (e *Engine) CrashDumps(int) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.crashDumps
}

// SetCrashDumps is what CrashDumps says from now on, as an engine reads its dumps.
func (e *Engine) SetCrashDumps(text string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.crashDumps = text
}

// Clipboard is the text the app last put on the clipboard.
func (e *Engine) Clipboard() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.clipboard
}

// FileChoosers are the app's answers to the pages' file panels, in order.
func (e *Engine) FileChoosers() []engine.FileChooserAnswer {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.FileChooserAnswer(nil), e.chooser...)
}

// Edits are the editing commands the app ran, in order.
func (e *Engine) Edits() []engine.EditCommand {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]engine.EditCommand(nil), e.edits...)
}

// WindowState is what window w holds besides the shell, and how it draws and hit-tests,
// as its Window feed sends it:
//
//	{"t":"window", "shell":the id of the shell the window loads,
//	 "pages":[{"tab":id,"rect":{x,y,w,h},"page":one of ours}] where each tab's page goes,
//	  by slot, page only for a tab of ours, whose page shows there in place of a mock one,
//	 "ours":[{"tab":id,"page":"settings"}] our tabs whose page the window holds,
//	 "regions":[{x,y,w,h,"area":"drag"|"shell"}],
//	 "frameColor":"#rrggbb", "frameDark":its colour while the window is dark,
//	 "theme":0 as the system is, 1 light, 2 dark,
//	 "frameBars":whether Android's navigation bar has it too,
//	 "footColor":that bar's own colour otherwise, "" for white or near-black,
//	 "frameWidth":px, "controls":the window buttons or null,
//	 "cornerRadius":px, "popup":the extension popup or null,
//	 "showRegions":whether to outline every rectangle the window manager tracks}
//
// The rectangles are the layout's, in the shell's coordinates, which on
// the mock are the dev window's. The regions are in order: the first that holds a point
// decides. A window that closed holds nothing. Any goroutine.
func (e *Engine) WindowState(w engine.WindowID) []byte {
	type region struct {
		engine.Rect
		Area string `json:"area"`
	}
	type shown struct {
		engine.VisibleTab
		Page string `json:"page,omitempty"`
	}
	e.mu.Lock()
	var l engine.WindowLayout
	var s engine.WindowState
	var page engine.Page
	pages := []shown{}
	ours := []our{}
	if win := e.windows[w]; win != nil {
		l, s, page, ours = win.layout, win.reported, win.page, append(ours, win.ours...)
		for _, v := range l.Tabs {
			if slices.Contains(win.visible, v.Tab) {
				p := shown{VisibleTab: v}
				if i := slices.IndexFunc(win.ours, func(o our) bool { return o.Tab == v.Tab }); i >= 0 {
					p.Page = win.ours[i].Page
				}
				pages = append(pages, p)
			}
		}
	}
	e.mu.Unlock()
	regions := []region{}
	for _, r := range l.Regions {
		regions = append(regions, region{r.Rect, AreaNames[r.Area]})
	}
	var controls *engine.Rect
	if s.Controls != (engine.Rect{}) {
		controls = &s.Controls
	}
	b, _ := json.Marshal(map[string]any{"t": "window", "shell": page.Shell(), "pages": pages, "ours": ours, "regions": regions,
		"frameColor": l.FrameColor, "frameDark": l.FrameDark, "theme": l.Theme, "frameBars": l.FrameBars, "footColor": l.FootColor, "frameWidth": l.FrameWidth, "controls": controls, "cornerRadius": s.CornerRadius,
		"popup": e.openPopup(w), "showRegions": e.showRegions})
	return b
}

// AreaNames are what the dev window and its tests call each area.
var AreaNames = [...]string{engine.AreaPage: "page", engine.AreaShell: "shell", engine.AreaDrag: "drag"}

func (e *Engine) SendToPage(tab engine.TabID, msg []byte) { e.PageFeed(tab).Publish(msg) }

func (e *Engine) SetMenu(m engine.Menu) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.menu = m
}

// PageOf is which page covers window w, or "" for one that isn't open.
func (e *Engine) PageOf(w engine.WindowID) engine.Page {
	e.mu.Lock()
	defer e.mu.Unlock()
	if win := e.windows[w]; win != nil {
		return win.page
	}
	return ""
}

// Menu is the last menu the app gave the window.
func (e *Engine) Menu() engine.Menu {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.menu
}

// ExitReason says nothing, as a desktop's system doesn't.
func (e *Engine) ExitReason(int) string { return "" }

// ChooseFolder answers with the folder a test set with Fire's "choose", or none, as a
// person who cancels the dialog does, and keeps where the dialog was to open.
func (e *Engine) ChooseFolder(w engine.WindowID, start string) {
	e.mu.Lock()
	e.folderStarts = append(e.folderStarts, start)
	e.mu.Unlock()
	e.Post(func() {
		path := e.folder
		e.folder = ""
		if e.listener != nil {
			e.listener.FolderChosen(w, path)
		}
	})
}

// FolderStarts is where each ChooseFolder's dialog was to open, in order. Any goroutine.
func (e *Engine) FolderStarts() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string{}, e.folderStarts...)
}

// AppCommand records a quit; the rest are the OS's.
func (e *Engine) AppCommand(c engine.AppCommand) {
	if c == engine.AppQuit {
		e.mu.Lock()
		e.quit = true
		e.mu.Unlock()
	}
}

// FocusTab gives the tab the keyboard, which the mock only remembers. As in the real
// engine, a tab window w doesn't show yet waits: w's shell has the keyboard meanwhile, and
// the tab gets it from the layout that shows it.
func (e *Engine) FocusTab(w engine.WindowID, tab engine.TabID) {
	e.mu.Lock()
	win := e.windows[w]
	if win == nil || e.tabs[tab] == nil {
		e.mu.Unlock()
		return
	}
	if slices.Contains(win.visible, tab) {
		win.focusWaiting = 0
		e.focused = tab
		e.mu.Unlock()
		return
	}
	e.mu.Unlock()
	e.FocusShell(w)
	e.mu.Lock()
	win.focusWaiting = tab
	e.mu.Unlock()
}

// FocusWaiting is the tab given the keyboard before window w showed it, or 0.
func (e *Engine) FocusWaiting(w engine.WindowID) engine.TabID {
	e.mu.Lock()
	defer e.mu.Unlock()
	if win := e.windows[w]; win != nil {
		return win.focusWaiting
	}
	return 0
}

// Focused is the tab last given the keyboard, by FocusTab or a press in its page.
func (e *Engine) Focused() engine.TabID {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.focused
}

// FocusShell gives window w's shell the keyboard: the dev window focuses the shell's
// frame, as the real window gives the shell's view focus.
func (e *Engine) FocusShell(w engine.WindowID) {
	e.mu.Lock()
	if win := e.windows[w]; win != nil {
		win.focusWaiting = 0
	}
	e.mu.Unlock()
	e.Feeds(w).Window.Publish([]byte(`{"t":"focusShell"}`))
}

func (e *Engine) SendToShell(w engine.WindowID, msg []byte) { e.Feeds(w).Shell.Publish(msg) }

func (e *Engine) ShareFile(w engine.WindowID, path string, anchor engine.Rect) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.shared = path
}

// DeleteDownload deletes, as far as a test can tell.
func (e *Engine) DeleteDownload(path string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.deleted = append(e.deleted, path)
	return true
}

// Deleted is what DeleteDownload was given.
func (e *Engine) Deleted() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.deleted...)
}

func (e *Engine) PublishFile(path, mime string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.published = path
}

// Published is the file PublishFile was last given, or "".
func (e *Engine) Published() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.published
}

// Shared is the file ShareFile last offered, or "".
func (e *Engine) Shared() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.shared
}

// Left is whether the back key left the app, with no tab to go back in or close.
func (e *Engine) Left() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.left
}

func (e *Engine) SetShellBack(w engine.WindowID, on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if win := e.windows[w]; win != nil {
		win.shellBack = on
	}
}

func (e *Engine) Post(fn func()) { e.queue <- fn }

// Settle returns once the engine has run everything posted to it so far, and everything
// that posted in turn: the queue has drained. Any goroutine but the main thread.
func (e *Engine) Settle() {
	done := make(chan struct{})
	var check func()
	check = func() {
		if len(e.queue) > 0 {
			e.Post(check)
			return
		}
		close(done)
	}
	e.Post(check)
	<-done
}

// Closed reports whether window w closed.
func (e *Engine) Closed(w engine.WindowID) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Contains(e.closed, w)
}

// Quit reports whether the app quit.
func (e *Engine) Quit() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.quit
}

// Hidden returns the tabs in window w told they are hidden by its last layout.
func (e *Engine) Hidden(w engine.WindowID) []engine.TabID {
	e.mu.Lock()
	defer e.mu.Unlock()
	if win := e.windows[w]; win != nil {
		return append([]engine.TabID(nil), win.hidden...)
	}
	return nil
}

// Fire makes the engine do what a button on a mock page of window w says, to the tab the
// page shows, or to the first tab the window shows for 0. Any goroutine.
func (e *Engine) Fire(w engine.WindowID, tab engine.TabID, kind, value string) {
	e.Post(func() {
		win := e.windows[w]
		if win == nil {
			return
		}
		shown := tab
		if shown == 0 {
			shown = e.shown(w, 0)
		}
		t := e.tabs[shown]
		switch kind {
		case "choose":
			// The folder the next ChooseFolder answers with, as a person picks one.
			e.folder = value
		case "navigate", "link":
			// The page goes to value: by its own script, navigate, or by a press on a link,
			// link. A navigation to one of the app's own links, or to another app's, a link
			// that isn't the web's, goes no further, and the app hears only of a press's, as
			// the engine's gate and its HandleExternalProtocol have it.
			if u, err := url.Parse(value); err == nil && !webSchemes[strings.ToLower(u.Scheme)] {
				if kind == "link" {
					e.listener.AppLink(shown, value)
				}
				return
			}
			e.navigate(shown, value)
		case "title":
			e.listener.TitleChanged(shown, value)
		case "unsaved":
			// The page has unsaved work from now on, with value "yes"; "silent" never answers
			// when asked, and "" has none again.
			if e.unsaved == nil {
				e.unsaved = map[engine.TabID]string{}
			}
			e.unsaved[shown] = value
		case "keyboard":
			// The phone's soft keyboard, up or down, as Android's window reports it.
			e.listener.ShellMessage(w, []byte(`{"t":"keyboard","on":`+strconv.FormatBool(value == "up")+`}`))
		case "backKey":
			// The phone's back key, as Android's window takes it: the shell's own, then the
			// page's history, then the tab itself, the one used before it taking its place.
			// With no tab shown it is Android's: the app goes.
			switch {
			case win.shellBack:
				e.listener.ShellMessage(w, []byte(`{"t":"backKey"}`))
			case len(win.visible) == 0:
				e.mu.Lock()
				e.left = true
				e.mu.Unlock()
			case t != nil && t.pos > 0:
				e.listener.ShellMessage(w, []byte(`{"t":"back"}`))
			default:
				e.listener.ShellMessage(w, []byte(`{"t":"closeTab","then":"recent"}`))
			}
		case "contextMenu":
			// A right-click or a long press, as content reports it: on a link to value, or
			// on what value says as JSON, {"link", "src", "media", "selection", "editable", ...}.
			m := engine.ContextMenu{X: 40, Y: 60, Link: value, LinkText: "a link"}
			if strings.HasPrefix(value, "{") {
				m = engine.ContextMenu{X: 40, Y: 60}
				json.Unmarshal([]byte(value), &m)
			}
			e.listener.ContextMenu(shown, m)
		case "pageFullscreen":
			// The page asks to fill the screen, as a video's button does.
			e.listener.PageFullScreen(shown, true)
		case "alert", "confirm", "prompt", "beforeunload", "signin":
			// The page asks; value is its words.
			e.openDialog(shown, kind, value)
		case "passkey":
			// The page asks for a passkey: value is "create" or "get" (passkeys.go).
			e.openPasskey(shown, value)
		case "passkeyStep":
			// A key or a phone brings the newest request to a step, or ends it.
			e.passkeyStep(value)
		case "computer":
			e.computer(value)
		case "chooseFile":
			// The page asks for a file; the user picks one in folder value, or cancels
			// with "".
			a := e.listener.FileChooser(engine.FileChooserRequest{Tab: shown, Mode: engine.FileChooserOpen})
			e.mu.Lock()
			e.chooser = append(e.chooser, a)
			e.mu.Unlock()
			if a.Allow && value != "" {
				e.listener.FilesChosen(shown, 1, value)
			}
		case "download":
			// The page starts a download of value.
			e.download(shown, value, "", false)
		case "downloadsFail":
			// Every running download fails where it got to.
			e.failDownloads()
		case "downloadsWait":
			// The phone's network goes: every running download waits for value, "wifi" or
			// "network"; with "", it is back, and they go on.
			if value == "" {
				e.findNetwork()
			} else {
				e.loseNetwork(value == "wifi")
			}
		case "downloadsStall":
			// Every running download's bytes stop where they are, still running.
			e.stallDownloads()
		case "downloadsStep":
			// Every stalled running download gets value more bytes, as a slow connection does.
			n, _ := strconv.ParseInt(value, 10, 64)
			e.stepStalled(n)
		case "notification":
			// The page shows a notification, its id in value.
			e.showNotification(shown, value)
		case "notificationClose":
			// The page closes the notification value it showed.
			e.listener.NotificationClosed(value)
		case "permission", "permissionQuiet":
			// The page asks for the kinds in value, from a press, or on its own.
			e.requestPermission(shown, value, kind == "permission")
		case "scroll":
			// value is down or up, as a page that scrolls makes content say.
			e.listener.ScrollDirectionChanged(shown, value == "down")
		case "certificate":
			// The page goes to value, whose host has a bad certificate from now on: expired, or
			// for the reason value starts with, "wrong-host https://example.test/".
			reason, u, ok := strings.Cut(value, " ")
			if !ok {
				reason, u = "expired", value
			}
			if e.badCerts == nil {
				e.badCerts = map[string]string{}
			}
			e.badCerts[hostOf(u)] = reason
			e.navigate(shown, u)
		case "httpOnly":
			// The page goes to value, an http address whose host has no https from now on.
			if e.httpOnly == nil {
				e.httpOnly = map[string]bool{}
			}
			e.httpOnly[hostOf(value)] = true
			e.navigate(shown, value)
		case "fail":
			// value is why, as engine.Failure says it, then the error's own name.
			if t != nil {
				t.navSeq++
				why, code, _ := strings.Cut(value, " ")
				e.listener.LoadingChanged(shown, false)
				e.listener.NavigationFailed(shown, t.nav, t.current, engine.Failure(why), code, mockDetail(t.current, code))
			}
		case "crash":
			if t != nil {
				t.navSeq++
				t.state = "crashed"
				e.listener.PageCrashed(shown)
				e.showPage(shown, t.state, t.current)
			}
		case "sound": // "on" while the page plays, "" once it stops.
			t.sound.Audible = value == "on"
			e.listener.TabSound(shown, t.sound)
		case "awake": // package sleep's words, a space between.
			t.awake = value
		case "memory": // What ReadMemory reads from now on, an engine.Memory as JSON.
			e.memory = &engine.Memory{}
			json.Unmarshal([]byte(value), e.memory)
		case "favicon":
			e.listener.FaviconChanged(shown, value)
		case "manifest":
			// The page's web app manifest, an engine.Manifest as JSON; "" for a page with none.
			var m engine.Manifest
			json.Unmarshal([]byte(value), &m)
			e.listener.ManifestChanged(shown, m)
		case "badge":
			// The page, or its service worker, sets its app's badge: an engine.Badge as JSON.
			var b engine.Badge
			json.Unmarshal([]byte(value), &b)
			e.listener.BadgeSet(b)
		case "print":
			// The page calls window.print().
			e.printRequested(shown)
		case "focusTab":
			// A press in the page, which takes the keyboard, as a click does in the real
			// window's.
			if t != nil {
				e.FocusTab(w, shown)
				e.listener.TabFocused(shown)
			}
		case "menu":
			// A menu bar item chosen, by its action id, as the real menu bar says.
			e.listener.MenuChosen(value)
		case "frame":
			// A frame inside the page goes to value.
			if t != nil && t.pos >= 0 && t.pos < len(t.history) {
				e.listener.FrameStarting(shown, t.history[t.pos], value)
			}
		case "open", "popup":
			// What a page's target=_blank or window.open does: the engine makes the
			// tab, in the page's workspace, tells the app, then loads it. "open" is one
			// after a tap; "popup" one the page opened on its own, which has none.
			id := e.CreateTab(e.Workspace(shown), false)
			e.listener.TabOpened(shown, id, value, e.Workspace(shown), true, false, kind == "open")
			e.navigate(id, value)
		case "key":
			// A key pressed in the page, which uses none of them.
			if k, ok := Keys[value]; ok && !e.listener.Key(k, engine.KeyBeforePage, engine.SurfacePage) {
				e.listener.Key(k, engine.KeyUnhandled, engine.SurfacePage)
			}
		case "siteData":
			// The page stored something: "host cookies bytes".
			e.fireSiteData(e.Workspace(shown), value)
		case "release":
			// Every modifier let go.
			e.listener.ModsChanged(0)
		case "mods":
			// The modifiers held now, engine.Mods as a number: "2" is Alt alone.
			if n, err := strconv.Atoi(value); err == nil {
				e.listener.ModsChanged(engine.Mods(n))
			}
		case "fullscreen":
			// The system's own button, which asks no one.
			win.full = !win.full
			e.reportWindow(w)
		case "focus":
			// The window comes to the front, as a click on it does.
			e.listener.WindowFocused(w)
		case "close":
			// Its own close button, which asks no one.
			e.mu.Lock()
			delete(e.windows, w)
			e.closed = append(e.closed, w)
			e.mu.Unlock()
			e.listener.WindowClosed(w)
		}
	})
}

// navigate is a new page: it replaces whatever was ahead of the current one.
func (e *Engine) navigate(id engine.TabID, u string) {
	e.load(id, u, func(t *tab, at string) {
		t.history = append(t.history[:t.pos+1], at)
		t.pos = len(t.history) - 1
	})
}

// moveTo loads a page already in the history.
func (e *Engine) moveTo(id engine.TabID, pos int) {
	e.load(id, e.tabs[id].history[pos], func(t *tab, at string) {
		t.history[pos] = at
		t.pos = pos
	})
}

// load behaves like a real load: gates first, then later the commit, unless a newer
// navigation replaced it. commit is given the address the load ends at.
func (e *Engine) load(id engine.TabID, u string, commit func(t *tab, at string)) {
	t := e.tabs[id]
	if t == nil {
		return
	}
	if e.listener != nil {
		e.dropDialogs(id)
	}
	// A load asked for while the app is still starting begins once it listens.
	if e.listener == nil {
		e.Post(func() { e.load(id, u, commit) })
		return
	}
	e.nextNav++
	nav := e.nextNav
	answer := e.listener.NavigationStarting(id, nav, u)
	// Tried over https first, as the engine's interceptor does (docs/https-first.md): a
	// host the test gave no https asks the app, and loads over http or stops, blocked; any
	// other goes on at its https address, a redirect the app hears of.
	httpOnly, why := false, engine.HTTPSError
	if answer == engine.NavigationUpgrade && strings.HasPrefix(u, "http://") {
		// A host with a bad certificate falls back to http as one with no https does, unless
		// its certificate failed for this device's clock: that try fails, and shows the clock's
		// notice (docs/https-first.md).
		bad := e.badCerts[hostOf(u)]
		if e.httpOnly[hostOf(u)] || bad != "" && bad != "clock-behind" && bad != "clock-ahead" {
			httpOnly = true
			if bad != "" {
				why = engine.HTTPSCertificate
			}
		} else {
			u = "https://" + strings.TrimPrefix(u, "http://")
			answer = e.listener.NavigationStarting(id, nav, u)
		}
	}
	switch answer {
	case engine.NavigationElsewhere:
		// The app took the address to another tab: this one stays as it was.
		return
	case engine.NavigationBlock:
		t.navSeq++
		t.nav = nav
		t.state = "blocked"
		e.showPage(id, t.state, u)
		return
	}
	t.navSeq++
	seq := t.navSeq
	t.nav = nav
	if t.internal {
		t.page = hostOf(u)
	}
	e.listener.LoadingChanged(id, true)
	e.listener.LoadProgressChanged(id, 0.5)
	t.state = "loading"
	e.showPage(id, t.state, u)
	time.AfterFunc(loadDelay, func() {
		e.Post(func() {
			if e.tabs[id] != t || seq != t.navSeq {
				return
			}
			if httpOnly && !e.listener.HTTPSFailed(id, nav, u, why) {
				// Stopped, as the engine blocks it: its error page is the tab's entry.
				commit(t, u)
				t.current = u
				t.state = "blocked"
				e.listener.HistoryChanged(id, t.pos > 0, t.pos < len(t.history)-1)
				e.listener.LoadingChanged(id, false)
				e.listener.NavigationFailed(id, nav, u, engine.FailBlocked, "ERR_BLOCKED_BY_CLIENT", mockDetail(u, "ERR_BLOCKED_BY_CLIENT"))
				e.showPage(id, t.state, u)
				return
			}
			// A host the test gave a bad certificate: the app says whether it loads. Refused,
			// the address is the tab's entry all the same, as content's error page is, so a
			// reload asks again.
			insecure := false
			if reason := e.badCerts[hostOf(u)]; reason != "" && strings.HasPrefix(u, "https://") {
				ce := engine.CertificateError{URL: u, Reason: reason, MainFrame: true, Passable: reason != "revoked" && reason != "interception", Chain: mockChain(hostOf(u), reason)}
				if reason == "wrong-host" {
					ce.OtherHost = otherName(hostOf(u))
				}
				if !e.listener.CertificateError(id, ce) {
					commit(t, u)
					t.current = u
					t.state = "failed"
					e.listener.HistoryChanged(id, t.pos > 0, t.pos < len(t.history)-1)
					e.listener.LoadingChanged(id, false)
					d := mockDetail(u, "ERR_CERT_DATE_INVALID")
					d.Certificate = []string{"DATE_INVALID"}
					e.listener.NavigationFailed(id, nav, u, engine.FailTLS, "ERR_CERT_DATE_INVALID", d)
					e.showPage(id, t.state, u)
					return
				}
				insecure = true
			}
			commit(t, u)
			t.current = u
			t.state = "loaded"
			e.listener.HistoryChanged(id, t.pos > 0, t.pos < len(t.history)-1)
			e.listener.NavigationFinished(id, nav, u)
			if insecure {
				e.listener.ConnectionChanged(id, engine.Connection{State: engine.ConnectionInsecure, Reason: "certificate", Chain: mockChain(hostOf(u), e.badCerts[hostOf(u)])})
			} else {
				e.listener.ConnectionChanged(id, connectionOf(u))
			}
			// Our page is the real one, which gives its own title (core/cmd/dev).
			if !t.internal {
				e.listener.TitleChanged(id, titleOf(u))
			}
			e.listener.LoadProgressChanged(id, 1)
			e.listener.LoadingChanged(id, false)
			e.showPage(id, t.state, u)
		})
	})
}

// publishPage tells the mock page in window w's slot what to show: a tab, or 0 for none.
// The window keeps it for a page that connects later.
func (e *Engine) publishPage(w engine.WindowID, slot int, id engine.TabID, state, u string) {
	b, _ := json.Marshal(map[string]any{"slot": slot, "tab": id, "state": state, "url": u})
	if win := e.windows[w]; win != nil {
		e.mu.Lock()
		for len(win.pages) <= slot {
			win.pages = append(win.pages, nil)
		}
		win.pages[slot] = b
		e.mu.Unlock()
	}
	e.Feeds(w).Page.Publish(b)
}

// PageState is the last message for the mock page in window w's slot, or nil before any.
// Any goroutine.
func (e *Engine) PageState(w engine.WindowID, slot int) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	if win := e.windows[w]; win != nil && slot < len(win.pages) {
		return win.pages[slot]
	}
	return nil
}

// showPage tells the mock page of each slot that shows a tab what it shows now.
func (e *Engine) showPage(id engine.TabID, state, u string) {
	for w, win := range e.windows {
		for slot, v := range win.visible {
			if v == id {
				e.publishPage(w, slot, id, state, u)
			}
		}
	}
}

// titleOf is a mock page's title. The blank page has none, so content titles it with
// its address, as it does any untitled page.
func titleOf(u string) string {
	if u == engine.BlankURL {
		return u
	}
	return "Mock " + hostOf(u)
}

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Host
	}
	return raw
}

// Feed sends messages to whoever is connected right now.
type Feed struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

// Subscribe returns a channel of messages and a function to stop.
func (f *Feed) Subscribe() (<-chan []byte, func()) {
	c := make(chan []byte, 256)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.subs == nil {
		f.subs = map[chan []byte]struct{}{}
	}
	f.subs[c] = struct{}{}
	return c, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.subs, c)
	}
}

// Publish sends to everyone connected and never blocks the main thread.
func (f *Feed) Publish(msg []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for c := range f.subs {
		select {
		case c <- msg:
		default:
		}
	}
}

// connectionOf is how the mock says a page at u reached it: https is secure, http isn't
// encrypted, and anything else isn't a site.
func connectionOf(u string) engine.Connection {
	switch {
	case strings.HasPrefix(u, "https://"):
		return engine.Connection{State: engine.ConnectionSecure, Chain: mockChain(hostOf(u), "")}
	case strings.HasPrefix(u, "http://"):
		return engine.Connection{State: engine.ConnectionInsecure, Reason: "not-encrypted"}
	}
	return engine.Connection{}
}

// mockChain is the certificate chain the mock gives an https host: its own, issued by
// Example Issuing CA, issued by Example Root CA. An expired one ended 12 April 2015; any other
// runs from 30 days ago for 90 days. A wrong host's is for its other name.
func mockChain(host, reason string) []engine.Cert {
	day := func(t time.Time) float64 { return float64(t.Unix()) }
	from, until := time.Now().AddDate(0, 0, -30), time.Now().AddDate(0, 0, 60)
	if reason == "expired" {
		from, until = time.Date(2015, 4, 9, 12, 0, 0, 0, time.UTC), time.Date(2015, 4, 12, 23, 59, 59, 0, time.UTC)
	}
	name := host
	if reason == "wrong-host" {
		name = otherName(host)
	}
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	return []engine.Cert{
		{Subject: name, Issuer: "Example Issuing CA", IssuerOrg: "Example Trust", NotBefore: day(from), NotAfter: day(until),
			Serial: sum("serial " + name)[:32], SHA256: sum(name), Key: "ecdsa", KeyBits: 256, Names: []string{name, "*." + name}},
		{Subject: "Example Issuing CA", SubjectOrg: "Example Trust", Issuer: "Example Root CA", IssuerOrg: "Example Trust",
			NotBefore: day(time.Date(2024, 3, 13, 0, 0, 0, 0, time.UTC)), NotAfter: day(time.Date(2027, 3, 12, 23, 59, 59, 0, time.UTC)),
			Serial: sum("serial issuing")[:32], SHA256: sum("issuing"), Key: "ecdsa", KeyBits: 384},
		{Subject: "Example Root CA", SubjectOrg: "Example Trust", Issuer: "Example Root CA", IssuerOrg: "Example Trust",
			NotBefore: day(time.Date(2015, 6, 4, 11, 4, 38, 0, time.UTC)), NotAfter: day(time.Date(2035, 6, 4, 11, 4, 38, 0, time.UTC)),
			Serial: sum("serial root")[:32], SHA256: sum("root"), Key: "rsa", KeyBits: 4096},
	}
}

// otherName is host's www. name, or its name without www.: the name a wrong host's
// certificate is for in the mock, as Chromium's www match finds.
func otherName(host string) string {
	if strings.HasPrefix(host, "www.") {
		return strings.TrimPrefix(host, "www.")
	}
	return "www." + host
}
