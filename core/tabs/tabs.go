// Package tabs owns the windows and the tabs: which windows exist, which is in front,
// each one's tabs in order and which of them is active, and each tab's state, the
// workspace it is in among it. Tab state changes only through this manager. A window's active tab is the one the user acts on
// there: its shell shows it and gives it the keyboard, and says where it put it in its
// layout, which shows it. A window always has a tab and an active one, and closes when its
// last tab goes (OnEmpty). Commands act on the active tab of the window in front. A tab
// keeps its id for its life.
//
// A tab is a web tab or one of ours, an internal tab: one of our own pages, such as
// settings, in our pages' own context. Its kind is fixed for life, and every manager and
// shell hears it in the tab's page (docs/windows.md, "Our own pages are tabs").
package tabs

import (
	"cmp"
	"maps"
	"math"
	"net/url"
	"slices"
	"strings"

	"projectb/engine"
	"projectb/search"
)

// Tab is a copy of one tab's state. Subscribers can keep it.
type Tab struct {
	ID engine.TabID `json:"id"`
	// Page is the internal page one of our tabs shows, "settings", or "" for a web tab. It
	// is given when the tab is made and never changes.
	Page string `json:"page,omitempty"`
	// Tools is the tab this one shows the developer tools for (tools.go), 0 for any other.
	Tools engine.TabID `json:"tools,omitempty"`
	// Workspace is the id of the workspace the tab is in: "" is the profile's own storage,
	// Main's. It stays the same whichever window the tab is in, and changes only when the tab
	// is taken to another (ToWorkspace). One of our tabs starts in that of the tab it was
	// opened from.
	Workspace string `json:"workspace"`
	URL       string `json:"url"`
	Title     string `json:"title"`
	// Name is what the person called the tab, "" while they haven't: shown for its title.
	Name    string `json:"name,omitempty"`
	Loading bool   `json:"loading"`
	// Progress is how far the load has got, 0 to 1.
	Progress float64 `json:"progress"`
	Blocked  bool    `json:"blocked"`
	Crashed  bool    `json:"crashed"`
	// Asleep says it has no page in memory, only its address, title and place: a restored tab
	// not shown yet, or one put to sleep (docs/sleeping-tabs.md). It loads once it is shown.
	Asleep bool `json:"asleep,omitempty"`
	// Desktop says its page was loaded as the site's desktop site, on Android
	// (docs/desktop-site.md): the Desktop site item's check.
	Desktop bool `json:"desktop,omitempty"`
	// Audible is while its page makes sound, muted or not, Muted while the tab is muted, and
	// Floating while a video of its page is in the small window (docs/popout-video.md).
	Audible  bool `json:"audible,omitempty"`
	Muted    bool `json:"muted,omitempty"`
	Floating bool `json:"floating,omitempty"`
	// Error is why its page failed to load, one of engine.Failure's words, and ErrorCode
	// the engine's own name for it, only to show.
	Error     engine.Failure `json:"error,omitempty"`
	ErrorCode string         `json:"errorCode,omitempty"`
	// Favicon is a data: URL, or "" when the page has none.
	Favicon string `json:"favicon,omitempty"`
	// Thumb is the address of a picture of its page as it last looked, a small JPEG our
	// pages can load, or "" for none yet. A commit at another address drops it, as it is of
	// the page before; one that only changes the #fragment keeps it.
	Thumb string `json:"thumb,omitempty"`

	CanGoBack    bool `json:"canGoBack"`
	CanGoForward bool `json:"canGoForward"`
	// Connection is how its page reached it: "secure", "insecure", or "" for one that
	// isn't a site, as our own pages and the blank page aren't. ConnectionNote says why in
	// one line, when there is something to say (docs/daily-driver.md).
	Connection     string `json:"connection,omitempty"`
	ConnectionNote string `json:"connectionNote,omitempty"`
	// shownConn and shownNote are the engine's word on the page shown, which changed() makes
	// Connection: the address can move to an http one before its page commits, after Continue
	// to site or typing, while the page shown is still the https one before it, and an http
	// address is never secure.
	shownConn, shownNote string
	// Certificate is its https page's certificate, or the one that failed to load it,
	// worded for the site panel (certificate.go); nil for none.
	Certificate *Certificate `json:"certificate,omitempty"`
	// Notice is what a shell draws over its page while it has nothing to show (notice.go).
	Notice *Notice `json:"notice,omitempty"`
	// Danger is what the dangerous sites' lists say of its page's site, refused or opened
	// anyway (notice.go), nil for one they don't name.
	Danger *Danger `json:"danger,omitempty"`
	// AdsBlocked is how many requests of its page the ad blocker kept from their hosts.
	AdsBlocked int `json:"adsBlocked,omitempty"`
	// FramesStopped is how many frames of its page went to a dangerous site and were stopped
	// (HandleFrameStarting), and StoppedSites those sites, each once, as they came,
	// a long name by its end.
	FramesStopped int      `json:"framesStopped,omitempty"`
	StoppedSites  []string `json:"stoppedSites,omitempty"`
	// PopupsBlocked is how many tabs its page opened that Go closed as they opened: pop-ups,
	// opened with no tap while Allow pop-ups is off, and those Links to other sites refused.
	// BlockedPopup is the address of the latest that had one, which Open it opens.
	PopupsBlocked int    `json:"popupsBlocked,omitempty"`
	BlockedPopup  string `json:"blockedPopup,omitempty"`
	// Translate is its page's translation (docs/translate.md): nil for a page in a language
	// the person reads, or not told yet.
	Translate *Translation `json:"translate,omitempty"`
	// Group is the id of the tab group it is in, "" for none (groups.go).
	Group string `json:"group,omitempty"`
	// Document says it shows a file in a sealed viewer (docs/documents.md): URL is the file's
	// address, and Title its name, whatever the page says.
	Document bool `json:"document,omitempty"`
	// Pin is the id of the pin the tab is open for, "" for none (package pins). A window
	// has one tab for a pin at most, and its pinned tabs come first in its order, in the
	// pins' order. A pinned tab is in no group.
	Pin string `json:"pin,omitempty"`
	// App is the installed app whose page it is, in an OS's one window (onewindow.go), "" for a
	// tab. fromApp says an app's page opened the tab (ReturnToApp).
	App     string `json:"app,omitempty"`
	fromApp bool
	// HTTPAllowedUntil is when its http page's host stops being allowed over http with no
	// warning (https.go), in Unix milliseconds, 0 for one that isn't.
	HTTPAllowedUntil int64 `json:"httpAllowedUntil,omitempty"`
	// Typed says the navigation that just committed was of an address the person typed or
	// chose after typing (Typed). Only OnNavigationFinished's subscribers see it set.
	Typed bool `json:"-"`
	// NewPage says the navigation now finishing is one that started, so the page is another. A
	// move within a page never starts one. For OnNavigationFinished alone.
	NewPage bool `json:"-"`

	// committed is the address of the page the tab last committed, which Thumb is of.
	committed string
	// started is the engine's id for the latest navigation that started, whose address
	// the tab shows until it commits or fails.
	started int64
	// passing is the host the latest navigation went to when that is a dangerous site opened
	// anyway, "" for any other: what it went to may be a file (DangerousFile).
	passing string
	// typed is the engine's id for the navigation a typed load started, -1 until it starts,
	// 0 for none.
	typed int64
	// The title and icon of the page shown as a navigation started, which it gets back when
	// the navigation ends with nothing shown instead (refused on its way, stopped, a
	// download).
	shownTitle, shownFavicon string
	// byPage says the page started the latest navigation (pagenav.go).
	byPage bool
	// The tab whose page opened this one, and its page then; ownPage says this tab has
	// had a page of its own since.
	opener    engine.TabID
	openerURL string
	ownPage   bool
	// from is the tab a link opened this one from, which it is placed after.
	from engine.TabID
	// unseen: made by New Tab or from a link, and not shown yet (Activate).
	unseen bool
	// refused: Links to other sites closes the tab, which nothing may load meanwhile.
	refused bool
	// held: a tab of one of our pages made ahead, out of sight (PreparePage). It is in no
	// window's order and nobody hears of it until OpenPage shows it.
	held bool
	// blank: made with nothing to load, and nothing asked of it since.
	blank bool
	// chain is the certificate chain of its page as the engine last reported it, and
	// insecureReason why the engine called the connection insecure ("certificate", ...).
	chain          []engine.Cert
	chainURL       string
	insecureReason string
}

// Gate runs before a navigation. Returning false blocks it, and later gates don't run.
type Gate func(url string) bool

// Pages are our pages a tab of ours can show, each at the engine's address for it.
var Pages = []string{"settings", "history", "bookmarks", "downloads", "tasks", "welcome", "report"}

// PageOf is which of Pages an address is, whichever of its sections it names, or "" for
// any other address.
func (m *Manager) PageOf(u string) string {
	p, ours := m.eng.OurPage(u)
	page, _, _ := strings.Cut(string(p), "/")
	if !ours || !slices.Contains(Pages, page) {
		return ""
	}
	return page
}

// PageURL is the address of one of Pages.
func (m *Manager) PageURL(page string) string { return m.eng.PageURL(engine.Page(page)) }

// Workspaces is what the manager reads of the profile's list of workspaces.
type Workspaces interface {
	// First is the first workspace in the list, where a tab opens when nothing picks one.
	First() string
	Has(id string) bool
	StorageOf(id string) string
}

// Pins is what the manager reads of the profile's pins.
type Pins interface {
	// Index is where a pin is in the profile's order of pins.
	Index(id string) int
}

// BlankURL is the empty page every engine has. A tab showing it reads as empty, as a new
// tab does: no address, titled New Tab, nothing in history.
const BlankURL = engine.BlankURL

// Manager owns the tabs.
type Manager struct {
	eng        engine.Engine
	own        own
	guard      func(PageNavigation) bool
	workspaces Workspaces
	pins       Pins
	// search turns words into a search's address.
	search   func(words string) string
	tabs     map[engine.TabID]*Tab
	windowOf map[engine.TabID]engine.WindowID
	windows  map[engine.WindowID]*window
	// used is every window, the one in front first, then in the order they were last in
	// front.
	used []engine.WindowID

	gates      []Gate
	onChanged  []func(Tab)
	onFinished []func(Tab)
	onTitle    []func(Tab)
	onDetails  func(engine.TabID, string)
	// onDocument and onDocumentCopy are OnDocument's and OnDocumentCopy's.
	onDocument     func(engine.TabID)
	onDocumentCopy func(Tab)
	askDocument    func(tab engine.TabID, reload bool, do func()) bool
	onHTTP3Off     func(url string)
	// onDateSettings opens the OS's date and time settings, nil where there are none to open.
	onDateSettings func()
	onList         []func()
	onFilled       []func(engine.TabID)
	// batching is set while Batch runs, and listed when the list changed meanwhile.
	batching, listed bool
	onClosed         []func(Tab)
	onEmpty          []func(w engine.WindowID)
	onFront          []func(engine.WindowID)
	// phone says a phone shell shows the tabs (SetPhone).
	phone func() bool
	// browserWindow finds a browser window, or opens one (SetBrowserWindow).
	browserWindow func(front bool) engine.WindowID
	onMoved       []func(tab engine.TabID, from engine.WindowID, fromIndex int, to engine.WindowID)
	onLeaving     []func(engine.TabID)
	// groupSeq numbers the groups, for their ids.
	groupSeq int
	// splitSeq numbers the splits, for theirs.
	splitSeq int
	// certificates is each tab's certificate error, until it navigates again; passed is
	// the hosts whose certificate errors the person chose to pass, until the app quits, each
	// to the reason it had, for the site panel's words.
	certificates map[engine.TabID]*certificate
	passed       map[string]string
	// danger asks whether an address is a dangerous site's (SetDanger); unsafe is each tab's
	// refused dangerous site, until it navigates again; passedUnsafe the hosts the person
	// chose to open anyway, with what the lists said of each, until the app quits.
	danger       func(url string) (Danger, bool)
	unsafe       map[engine.TabID]*unsafeSite
	passedUnsafe map[string]Danger
	// waiting is each restored tab not shown yet, with the address it loads when it is
	// first made active. Until then it has its address and title, and the blank page.
	waiting map[engine.TabID]string
	// asked is each tab a person asked to close, until its page lets it go: true when the
	// tab used before it then becomes active (AskToClose).
	asked map[engine.TabID]bool
	// forward is each tab brought to the front as its page asks whether to leave (ShowAsking).
	forward map[engine.TabID]bool
	// onClosedAt hear of a tab the person closed: as it was, its window and its place.
	onClosedAt []func(t Tab, w engine.WindowID, index int)
	// typing says the loads asked for now are typed (Typed).
	typing bool
	// fromApp says the loads asked for now are of links another app sent (FromApp).
	fromApp bool
	// unasked says the loads asked for now are ones no person asked for (Unasked).
	unasked bool
	// httpsFirst is HTTPS first's policy (https.go), and httpOnly each tab's http address
	// whose https try failed, stopped for its notice to ask, until it navigates again.
	httpsFirst HTTPSFirst
	httpOnly   map[engine.TabID]string
}

// Typed runs f, whose loads are of an address the person typed in an address field and
// entered, or chose from suggestions after typing: the navigation each starts is Typed when
// it commits, whatever address it ends at.
func (m *Manager) Typed(f func()) {
	m.typing = true
	defer func() { m.typing = false }()
	f()
}

// FromApp runs f, whose loads are of links another app sent, which the engine hears of
// (engine.LoadURLFromApp).
func (m *Manager) FromApp(f func()) {
	m.fromApp = true
	defer func() { m.fromApp = false }()
	f()
}

// Unasked runs f, whose loads no person asked for, as an extension's: they may come while
// someone types on a new tab, so OnFilled doesn't hear of them.
func (m *Manager) Unasked(f func()) {
	m.unasked = true
	defer func() { m.unasked = false }()
	f()
}

// loadURL loads u in tab id, typed while Typed runs, from another app while FromApp runs.
func (m *Manager) loadURL(id engine.TabID, u string) {
	// A document's tab goes nowhere, and may hold what a person filled in: an address asked for
	// there opens beside it.
	if t := m.tabs[id]; t != nil && t.Document {
		m.OpenBeside(id, u)
		return
	}
	if m.Blank(id) && !m.unasked {
		defer func() {
			for _, f := range m.onFilled {
				f(id)
			}
		}()
	}
	if t := m.tabs[id]; t != nil {
		t.blank, t.Asleep = false, false
		t.typed = 0
		if m.typing {
			t.typed = -1
		}
	}
	if m.fromApp {
		m.eng.LoadURLFromApp(id, u)
		return
	}
	m.eng.LoadURL(id, u)
}

// window is one window's tabs: their order, the active one, and recent use.
type window struct {
	order  []engine.TabID
	active engine.TabID
	// recent is every tab, the most recently shown first. While a cycle through it runs,
	// cycle is the order it started with and at is where it has got to.
	recent []engine.TabID
	cycle  []engine.TabID
	at     int
	// groups are its tab groups, in the order they were made.
	groups []*Group
	// splits are its splits, in the order they were made (splits.go).
	splits []*Split
	// held is its tab of each of our pages made ahead (PreparePage), by page.
	held map[string]engine.TabID
	// app is the installed app whose window it is, "" for a browser window (appwindow.go).
	app string
	// apps are the installed apps' pages it holds where the OS has one window (onewindow.go),
	// in no other list here.
	apps []engine.TabID
	// newFirst has a new tab open first in the list, not last: its shell's New Tab is at that
	// end (NewTabsFirst).
	newFirst bool
	// told: its shell has loaded. early are the tabs Open made before it had, as at a start
	// with a link: they go to New Tab's end once the shell has said which it is.
	told  bool
	early []engine.TabID
	// newTab is the active tab while it is one New Tab, a link or another app made, or a new
	// tab gone back to, and no other was active since it was first shown: closing it goes back to the tab
	// used before it. 0 otherwise.
	newTab engine.TabID
}

// New returns a manager with no windows, on the profile's workspaces and pins.
func New(eng engine.Engine, w Workspaces, p Pins) *Manager {
	o := own{Engine: eng, issued: map[engine.TabID]string{}}
	return &Manager{eng: o, own: o, workspaces: w, pins: p, search: defaultEngine().For, tabs: map[engine.TabID]*Tab{}, windowOf: map[engine.TabID]engine.WindowID{}, windows: map[engine.WindowID]*window{}, certificates: map[engine.TabID]*certificate{}, passed: map[string]string{}, unsafe: map[engine.TabID]*unsafeSite{}, httpOnly: map[engine.TabID]string{}, passedUnsafe: map[string]Danger{}, waiting: map[engine.TabID]string{}, asked: map[engine.TabID]bool{}, forward: map[engine.TabID]bool{},
		askDocument: func(engine.TabID, bool, func()) bool { return false }}
}

// defaultEngine is the engine a manager searches with until SetSearch says another.
func defaultEngine() search.Engine {
	e, _ := search.Get(search.Default)
	return e
}

// AddGate adds a gate. Gates run in the order they were added.
func (m *Manager) AddGate(g Gate) { m.gates = append(m.gates, g) }

// OnChanged subscribes to any change in a tab's state.
func (m *Manager) OnChanged(f func(Tab)) { m.onChanged = append(m.onChanged, f) }

// OnNavigationFinished subscribes to committed navigations.
func (m *Manager) OnNavigationFinished(f func(Tab)) { m.onFinished = append(m.onFinished, f) }

// OnTitleChanged subscribes to title changes.
func (m *Manager) OnTitleChanged(f func(Tab)) { m.onTitle = append(m.onTitle, f) }

// OnListChanged subscribes to a tab opening or closing, or a window's active tab changing.
func (m *Manager) OnListChanged(f func()) { m.onList = append(m.onList, f) }

// OnFilled subscribes to a load a person asked for starting in a tab that was Blank: a new
// tab becoming a page's.
func (m *Manager) OnFilled(f func(id engine.TabID)) { m.onFilled = append(m.onFilled, f) }

// OnClosed subscribes to a tab closing, on its own or with its window.
func (m *Manager) OnClosed(f func(Tab)) { m.onClosed = append(m.onClosed, f) }

// OnEmpty subscribes to a window's last tab leaving it, closed or moved to another window,
// for the window to close: a window always has a tab.
func (m *Manager) OnEmpty(f func(w engine.WindowID)) { m.onEmpty = append(m.onEmpty, f) }

// OnLeaving subscribes to a window's active tab just before another becomes active there,
// while its page still shows. Not for a tab that closed or moved away.
func (m *Manager) OnLeaving(f func(engine.TabID)) { m.onLeaving = append(m.onLeaving, f) }

// OnFrontChanged subscribes to another window coming to the front.
func (m *Manager) OnFrontChanged(f func(engine.WindowID)) { m.onFront = append(m.onFront, f) }

// OnMoved subscribes to a tab moving from its place in one window to another window.
func (m *Manager) OnMoved(f func(tab engine.TabID, from engine.WindowID, fromIndex int, to engine.WindowID)) {
	m.onMoved = append(m.onMoved, f)
}

// AddWindow adds a window with no tabs. It is the window in front.
func (m *Manager) AddWindow(w engine.WindowID) {
	m.windows[w] = &window{}
	m.toFront(w)
}

// toFront puts a window first in the order of use, and says so when it wasn't.
func (m *Manager) toFront(w engine.WindowID) {
	was := m.Front()
	m.used = slices.Insert(slices.DeleteFunc(m.used, func(u engine.WindowID) bool { return u == w }), 0, w)
	m.frontMaybeChanged(was)
}

func (m *Manager) frontMaybeChanged(was engine.WindowID) {
	if now := m.Front(); now != was && now != 0 {
		for _, f := range m.onFront {
			f(now)
		}
	}
}

// RemoveWindow closes a window's tabs and forgets it. The window used before it is in
// front now.
func (m *Manager) RemoveWindow(w engine.WindowID) {
	m.dropHeld(w)
	for _, id := range slices.Concat(m.windows[w].order, m.windows[w].apps) {
		for _, x := range m.toolsOf(id) {
			if m.windowOf[x] != w {
				m.close(x, false)
			}
		}
		t := *m.tabs[id]
		delete(m.tabs, id)
		delete(m.certificates, id)
		delete(m.unsafe, id)
		delete(m.waiting, id)
		delete(m.windowOf, id)
		m.eng.CloseTab(id)
		m.closed(t)
	}
	delete(m.windows, w)
	was := m.Front()
	m.used = slices.DeleteFunc(m.used, func(u engine.WindowID) bool { return u == w })
	m.listChanged()
	m.frontMaybeChanged(was)
}

// Focus says a window came to the front.
func (m *Manager) Focus(w engine.WindowID) {
	if m.windows[w] != nil {
		m.toFront(w)
	}
}

// Front is the window in front, the one used last, or 0 when there is none.
func (m *Manager) Front() engine.WindowID {
	if len(m.used) == 0 {
		return 0
	}
	return m.used[0]
}

// Windows returns the windows, the one in front first.
func (m *Manager) Windows() []engine.WindowID { return slices.Clone(m.used) }

// WindowOf is the window a tab is in, or 0 for no tab.
func (m *Manager) WindowOf(id engine.TabID) engine.WindowID { return m.windowOf[id] }

// front is the window in front's tabs.
func (m *Manager) front() *window { return m.windows[m.Front()] }

// NewTabsFirst says at which end of window w's list its shell has New Tab, where a new tab
// opens however it is asked for: first, right after the pinned tabs, or last. A tab a page
// opens, a restored one, one reopened, a copy, a folder's bookmarks and an extension's go where
// they always do.
func (m *Manager) NewTabsFirst(w engine.WindowID, first bool) {
	if win := m.windows[w]; win != nil {
		win.newFirst = first
		if first {
			m.placeNew(w, win.early)
		}
		// The first word is of the shell loading (core/shell, "ready"), its own comes after.
		if first || win.told {
			win.early = nil
		}
		win.told = true
	}
}

// placeNew has the tabs ids of window w first in its list, after the pinned tabs, in the
// order given, each in no group, as a new tab is.
func (m *Manager) placeNew(w engine.WindowID, ids []engine.TabID) {
	ids = slices.DeleteFunc(slices.Clone(ids), func(id engine.TabID) bool {
		return m.windowOf[id] != w || m.tabs[id].Pin != ""
	})
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		m.leaveGroup(id)
	}
	win := m.windows[w]
	win.order = slices.DeleteFunc(win.order, func(id engine.TabID) bool { return slices.Contains(ids, id) })
	win.order = slices.Insert(win.order, m.pinnedIn(w), ids...)
	m.listChanged()
}

// SetPhone sets what says a phone shell shows the tabs. There a link's tab goes last and a
// closed one gives way to its neighbour, as the phone's own lists have them.
func (m *Manager) SetPhone(f func() bool) { m.phone = f }

func (m *Manager) onPhone() bool { return m.phone != nil && m.phone() }

// Create is New Tab: it opens a new tab at New Tab's end of window w, loading nothing, in the
// workspace New Tab takes there (NewTabWorkspace), and makes it active.
func (m *Manager) Create(w engine.WindowID) engine.TabID {
	return m.CreateIn(w, m.NewTabWorkspace(w))
}

// NewTabWorkspace is the workspace a new tab in window w opens in: that of w's active tab,
// or the first when w has none.
func (m *Manager) NewTabWorkspace(w engine.WindowID) string {
	if t := m.tabs[m.ActiveIn(w)]; t != nil {
		return t.Workspace
	}
	return m.workspaces.First()
}

// FirstWorkspace is the first workspace in the profile's list, where a tab opens when
// nothing picks one.
func (m *Manager) FirstWorkspace() string { return m.workspaces.First() }

// PageIn is the tab of one of our pages to go to in window w: the active one if it shows the
// page, else the first in the workspace the window is in, or 0. There can be more.
func (m *Manager) PageIn(w engine.WindowID, page string) engine.TabID {
	win, workspace := m.windows[w], m.NewTabWorkspace(w)
	if t := m.tabs[win.active]; t != nil && t.Page == page {
		return t.ID
	}
	for _, id := range win.order {
		if t := m.tabs[id]; t.Page == page && t.Workspace == workspace {
			return id
		}
	}
	return 0
}

// OpenPage shows one of our pages in window w: the tab open for it in the workspace the
// window is in, or a new one there beside the active tab. Either is made active. A new one
// is the tab PreparePage made, when there is one, its page already loaded.
func (m *Manager) OpenPage(w engine.WindowID, page string) engine.TabID {
	workspace := m.NewTabWorkspace(w)
	w = m.taking(w, true)
	if id := m.PageIn(w, page); id != 0 {
		m.Activate(id)
		return id
	}
	active := m.ActiveIn(w)
	id := m.unhold(w, page)
	ahead := id != 0
	if ahead {
		win := m.windows[w]
		win.order = append(win.order, id)
		win.recent = append(win.recent, id)
		m.windowOf[id] = w
	} else {
		id = m.eng.CreateInternalTab()
		m.add(id, w)
	}
	t := m.tabs[id]
	t.Page, t.Workspace, t.URL = page, workspace, m.PageURL(page)
	if active != 0 {
		m.beside(id, active)
	}
	if !ahead {
		m.loadURL(id, t.URL)
	}
	t.Notice = m.noticeOf(t)
	t.Certificate = m.certificateFor(t)
	m.Activate(id)
	return id
}

// PreparePage makes window w's tab of one of our pages ahead, out of sight, and loads its
// page, when w has none, shown or made ahead: OpenPage then shows it, drawn at once if
// its page is ready. Until then it is no tab to anyone: in no window's order, so not
// counted, listed, saved or restored, never shown, focused or given the keyboard, and
// nobody hears of its changes. It stays until OpenPage takes it or its window closes. A
// phone's menu sheet asks for the settings page as it opens, as Settings is a tap away.
func (m *Manager) PreparePage(w engine.WindowID, page string) {
	win := m.windows[w]
	if win == nil || win.app != "" || m.PageIn(w, page) != 0 || win.held[page] != 0 {
		return
	}
	id := m.eng.CreateInternalTab()
	t := &Tab{ID: id, Page: page, URL: m.PageURL(page), held: true}
	m.tabs[id] = t
	if win.held == nil {
		win.held = map[string]engine.TabID{}
	}
	win.held[page] = id
	m.loadURL(id, t.URL)
}

// Prepared is window w's tab of one of our pages made ahead (PreparePage) and not shown
// yet, or 0.
func (m *Manager) Prepared(w engine.WindowID, page string) engine.TabID {
	if win := m.windows[w]; win != nil {
		return win.held[page]
	}
	return 0
}

// unhold takes window w's tab of a page made ahead out of hiding and returns it, or 0 when
// there is none. One whose page crashed meanwhile is closed instead, for a new one.
func (m *Manager) unhold(w engine.WindowID, page string) engine.TabID {
	id := m.windows[w].held[page]
	if id == 0 {
		return 0
	}
	delete(m.windows[w].held, page)
	t := m.tabs[id]
	t.held = false
	if t.Crashed {
		m.drop(id)
		return 0
	}
	return id
}

// drop closes a tab made ahead that nobody saw, as if it never was: its page's own
// subscribers hear it closed (OnClosed), but no window and no list of closed tabs does.
func (m *Manager) drop(id engine.TabID) {
	t := *m.tabs[id]
	delete(m.tabs, id)
	m.eng.CloseTab(id)
	m.closed(t)
}

// dropHeld drops window w's tabs made ahead.
func (m *Manager) dropHeld(w engine.WindowID) {
	for page, id := range m.windows[w].held {
		delete(m.windows[w].held, page)
		m.drop(id)
	}
}

// CreateIn opens a new tab at New Tab's end of window w, loading nothing, in a workspace, by
// its id, and makes it active.
func (m *Manager) CreateIn(w engine.WindowID, workspace string) engine.TabID {
	return m.NewTab(w, workspace, "", true)
}

// NewTab is Add for a tab a person asks for as a new one: at New Tab's end of the window
// (NewTabsFirst).
func (m *Manager) NewTab(w engine.WindowID, workspace, u string, foreground bool) engine.TabID {
	w = m.taking(w, foreground)
	return m.addAt(w, workspace, u, foreground, m.windows[w].newFirst, true)
}

// Add opens a new tab at the end of window w, in a workspace, at u, an address or a search,
// or loading nothing for "", and makes it active when foreground, or leaves it behind the
// active one.
func (m *Manager) Add(w engine.WindowID, workspace, u string, foreground bool) engine.TabID {
	return m.addAt(m.taking(w, foreground), workspace, u, foreground, false, false)
}

// addAt is Add in window w itself, first after the pinned tabs or last; asked says a person
// asked for a new tab.
func (m *Manager) addAt(w engine.WindowID, workspace, u string, foreground, first, asked bool) engine.TabID {
	id := m.create(w, workspace, u == "")
	m.tabs[id].unseen = asked
	m.bound(id, u)
	if win := m.windows[w]; first {
		win.order = slices.Insert(win.order[:len(win.order)-1], m.pinnedIn(w), id)
	}
	m.shown(id, foreground)
	if u != "" {
		m.loadURL(id, u)
	}
	return id
}

// OnClosedAt subscribes to a tab closing on its own, not with its window: the tab as it
// was, group and all, its window and its place there.
func (m *Manager) OnClosedAt(f func(t Tab, w engine.WindowID, index int)) {
	m.onClosedAt = append(m.onClosedAt, f)
}

// Restore opens a tab the profile had before, at the end of window w, behind the active
// one, with its address and title. It loads now when load, else once first made active.
func (m *Manager) Restore(w engine.WindowID, workspace, u, title string, load bool) engine.TabID {
	id := m.create(w, workspace, !load)
	t := m.tabs[id]
	t.URL, t.Title = u, title
	if load {
		m.loadURL(id, u)
	} else {
		m.waiting[id] = u
		t.Asleep = true
	}
	m.shown(id, false)
	return id
}

// shown makes a new tab active, or tells of it behind the active one. In a window with
// no tabs before it, it is the active one either way.
func (m *Manager) shown(id engine.TabID, foreground bool) {
	if foreground || m.windows[m.windowOf[id]].active == 0 {
		m.Activate(id)
	} else {
		m.listChanged()
	}
}

// create opens a new tab at the end of window w, in a workspace. It loads nothing; an empty
// one, which nothing loads into yet, starts no renderer until it does, and the shell draws a
// new tab where its page goes.
func (m *Manager) create(w engine.WindowID, workspace string, empty bool) engine.TabID {
	id := m.eng.CreateTab(m.workspaces.StorageOf(workspace), empty)
	t := m.add(id, w)
	t.Workspace, t.blank = workspace, empty
	return id
}

// bound gives a tab made to load u its address before it is first shown, as one a page opens
// has: its load starts a moment later, and a shell takes a tab with no address for a new tab,
// and the keyboard for its address field. One of our own pages opens in its own tab instead.
func (m *Manager) bound(id engine.TabID, u string) {
	if m.PageOf(u) == "" {
		m.tabs[id].URL = address(u)
	}
}

// Blank says a tab has nothing in it, nor on its way: a new tab, which a shell shows its
// own new tab for. A tab made to load an address isn't, even before its load starts.
func (m *Manager) Blank(id engine.TabID) bool {
	t := m.tabs[id]
	return t != nil && t.blank && t.URL == "" && t.Page == ""
}

// address is what a tab shows for a URL: nothing for the blank page, and no user name or
// password, as Chrome shows none. The tab's URL goes to the address bar, history, bookmarks,
// closed tabs and sync, so a password typed into a URL went to all of them.
func address(u string) string {
	if u == BlankURL {
		return ""
	}
	if p, err := url.Parse(u); err == nil && p.User != nil {
		p.User = nil
		return p.String()
	}
	return u
}

func (m *Manager) add(id engine.TabID, w engine.WindowID) *Tab {
	t := &Tab{ID: id}
	m.tabs[id] = t
	m.windowOf[id] = w
	win := m.windows[w]
	win.order = append(win.order, id)
	win.recent = append(win.recent, id)
	return t
}

// Activate makes a tab the active one in its window.
func (m *Manager) Activate(id engine.TabID) {
	if m.tabs[id] == nil || m.tabs[id].held {
		return
	}
	win := m.windows[m.windowOf[id]]
	if id == win.active {
		return
	}
	if win.active != 0 {
		for _, f := range m.onLeaving {
			f(win.active)
		}
	}
	win.newTab = 0
	if win.active != 0 && (m.tabs[id].unseen || m.Blank(id)) {
		win.newTab = id
	}
	m.tabs[id].unseen = false
	win.active = id
	if win.cycle == nil && m.tabs[id].App == "" {
		win.touch(id)
	}
	m.wake(id)
	m.listChanged()
}

// wake loads a tab that came back with the session and has yet to be shown.
func (m *Manager) wake(id engine.TabID) {
	if u, ok := m.waiting[id]; ok {
		delete(m.waiting, id)
		m.loadURL(id, u)
	}
}

// touch makes a tab the most recent.
func (win *window) touch(id engine.TabID) {
	if i := slices.Index(win.recent, id); i >= 0 {
		win.recent = slices.Delete(win.recent, i, i+1)
	}
	win.recent = slices.Insert(win.recent, 0, id)
}

// CycleRecent shows the next tab back in recent order in the window in front, as the
// OS's app switcher does while its key is held: each press goes one further, past the
// oldest it comes round to the newest, and the order stays as it was until EndCycle.
// Reverse goes the other way.
func (m *Manager) CycleRecent(reverse bool) {
	win := m.front()
	if len(win.recent) < 2 {
		return
	}
	if win.cycle == nil {
		win.cycle = slices.Clone(win.recent)
		win.at = 0
	}
	n := len(win.cycle)
	if reverse {
		win.at = (win.at + n - 1) % n
	} else {
		win.at = (win.at + 1) % n
	}
	m.Activate(win.cycle[win.at])
}

// EndCycle ends a cycle through recent tabs: the tab it stopped on becomes the most recent.
func (m *Manager) EndCycle() {
	for _, win := range m.windows {
		win.endCycle()
	}
}

func (win *window) endCycle() {
	if win.cycle == nil {
		return
	}
	win.cycle = nil
	win.touch(win.active)
}

// ActivateAt shows the tab at a position in the window in front, counting from zero. Out
// of range does nothing.
func (m *Manager) ActivateAt(i int) {
	if win := m.front(); i >= 0 && i < len(win.order) {
		m.Activate(win.order[i])
	}
}

// ActivateLast shows the last tab of the window in front.
func (m *Manager) ActivateLast() { m.ActivateAt(len(m.front().order) - 1) }

// ActivateNext shows the tab after the active one in the window in front, or before it,
// wrapping around.
func (m *Manager) ActivateNext(reverse bool) {
	win := m.front()
	n := len(win.order)
	if n < 2 {
		return
	}
	i := slices.Index(win.order, win.active)
	if reverse {
		m.ActivateAt((i + n - 1) % n)
	} else {
		m.ActivateAt((i + 1) % n)
	}
}

// Close closes a tab. Closing the active one activates the tab whose pane takes its room in
// its split (splits.go); with no split, its right neighbour in its
// workspace, or the left one at the end (neighbour); but closing a new tab, from New Tab, a
// link or another app, goes back to the tab used before it, unless another was active since.
// Closing a window's last tab fires OnEmpty, for the window to close.
func (m *Manager) Close(id engine.TabID) { m.close(id, false) }

// CloseToRecent closes a tab as Close does, but when it was the active one, the tab used
// just before it becomes active rather than its neighbour, as a phone's back key does on
// a tab with no history left.
func (m *Manager) CloseToRecent(id engine.TabID) { m.close(id, true) }

// AskToClose is a person closing a tab, as Close, or with recent as CloseToRecent. A page
// with a beforeunload or unload handler is asked first, and its "Leave site?" may keep it:
// the tab then closes only once the engine says it may (HandleCloseRequested). Close
// closed every tab at once, and the page never asked.
func (m *Manager) AskToClose(id engine.TabID, recent bool) {
	if m.tabs[id] == nil || m.tabs[id].held {
		return
	}
	delete(m.forward, id)
	if m.tabs[id].Document {
		m.asked[id] = recent
		if !m.askDocument(id, false, func() { m.HandleCloseRequested(id) }) {
			m.HandleCloseRequested(id)
		}
		return
	}
	if m.eng.AskToCloseTab(id) {
		m.asked[id] = recent
		return
	}
	m.close(id, recent)
}

// ShowAsking makes a tab the active one as its page asks whether to leave, for a shell draws
// the active tab's question. Let go, one that was behind gives way to the tab the person was
// in; kept, it stays in front.
func (m *Manager) ShowAsking(id engine.TabID) {
	if t := m.tabs[id]; t == nil || t.App != "" || m.windows[m.windowOf[id]].active == id {
		return
	}
	m.Activate(id)
	m.forward[id] = true
}

// HandleCloseRequested closes a tab the engine says may go: one a person asked to close,
// as they asked, or one its page or a DevTools client closed.
func (m *Manager) HandleCloseRequested(id engine.TabID) {
	recent := m.asked[id]
	delete(m.asked, id)
	m.close(id, recent)
}

func (m *Manager) close(id engine.TabID, recent bool) {
	if m.tabs[id] == nil || m.tabs[id].held {
		return
	}
	m.closeTools(id)
	w := m.windowOf[id]
	if m.tabs[id].App != "" {
		m.closeApp(id)
		return
	}
	// As it was, in its group, for whoever keeps closed tabs to bring back.
	was := *m.tabs[id]
	if u, ok := m.waiting[id]; ok {
		was.URL = u
	}
	next := m.neighbour(id)
	if m.windows[w].newTab == id && !m.onPhone() {
		recent = true
	}
	if heir := m.leaveSplit(id); heir != 0 {
		next, recent = heir, false // The split stays shown.
	}
	recent = recent || m.forward[id]
	m.leaveGroup(id)
	i := m.detach(id)
	t := *m.tabs[id]
	delete(m.tabs, id)
	delete(m.certificates, id)
	delete(m.unsafe, id)
	delete(m.waiting, id)
	delete(m.asked, id)
	delete(m.forward, id)
	m.eng.CloseTab(id)
	m.closed(t)
	for _, f := range m.onClosedAt {
		f(was, w, i)
	}
	m.left(w, id, next, recent)
}

func (m *Manager) closed(t Tab) {
	for _, f := range m.onClosed {
		f(t)
	}
}

// Move moves a tab to window w, at index in its list, and makes it the active tab there:
// a pinned tab goes to its place among the pinned tabs, and another tab after them. The
// tab keeps its id, its pin and its page, which goes on running. The window it left goes on
// as if the tab had closed there.
func (m *Manager) Move(id engine.TabID, w engine.WindowID, index int) {
	t := m.tabs[id]
	if t == nil || t.held {
		return
	}
	from := m.windowOf[id]
	// A window has one tab for each pin: a tab moved to a window that has one of its pin
	// shows that window's tab, and stays where it was.
	if from != w && t.Pin != "" {
		if there := m.PinIn(w, t.Pin); there != 0 {
			m.Activate(there)
			return
		}
	}
	next := m.neighbour(id)
	var tools []engine.TabID
	if from != w {
		tools = m.besideTools(id)
		if heir := m.leaveSplit(id); heir != 0 {
			next = heir
		}
		m.leaveGroup(id)
	}
	i := m.detach(id)
	m.windowOf[id] = w
	win := m.windows[w]
	win.order = slices.Insert(win.order, index, id)
	m.arrange(w)
	win.recent = append(win.recent, id)
	win.active = id
	win.touch(id)
	for _, f := range m.onMoved {
		f(id, from, i, w)
	}
	m.left(from, id, next, false)
	// Its developer tools beside it go along, beside it still.
	for _, x := range tools {
		m.Move(x, w, slices.Index(win.order, id)+1)
		m.SplitTab(x, id, Right)
	}
	if len(tools) > 0 {
		m.Activate(id)
	}
}

// detach takes a tab out of its window's lists, and says where it was in its order.
func (m *Manager) detach(id engine.TabID) int {
	win := m.windows[m.windowOf[id]]
	win.endCycle()
	i := slices.Index(win.order, id)
	delete(m.windowOf, id)
	win.order = slices.Delete(win.order, i, i+1)
	if j := slices.Index(win.recent, id); j >= 0 {
		win.recent = slices.Delete(win.recent, j, j+1)
	}
	return i
}

// neighbour is the tab that takes over when tab id leaves its window, in the order people see:
// a group's tabs together, in the group's own order, where its first is. It is the next one in
// id's workspace, else the one before; with none left there, the same in any workspace,
// and never one of with, which leave too. 0 when no other tab stays.
func (m *Manager) neighbour(id engine.TabID, with ...engine.TabID) engine.TabID {
	win := m.windows[m.windowOf[id]]
	var seen []engine.TabID
	for _, t := range win.order {
		if slices.Contains(seen, t) {
			continue
		}
		if g, _ := m.group(m.tabs[t].Group); g != nil {
			seen = append(seen, g.Tabs...)
		} else {
			seen = append(seen, t)
		}
	}
	i := slices.Index(seen, id)
	after, before := seen[i+1:], slices.Clone(seen[:i])
	slices.Reverse(before)
	stay := slices.DeleteFunc(slices.Concat(after, before), func(t engine.TabID) bool { return slices.Contains(with, t) })
	for _, t := range stay {
		if m.tabs[t].Workspace == m.tabs[id].Workspace {
			return t
		}
	}
	if len(stay) > 0 {
		return stay[0]
	}
	return 0
}

// left is what window w does once a tab has left it, closed or moved: with no tabs it fires
// OnEmpty, for the window to close; if the tab was active, next is, its neighbour, or with
// recent the tab used before it.
func (m *Manager) left(w engine.WindowID, id, next engine.TabID, recent bool) {
	win := m.windows[w]
	if len(win.order) == 0 {
		win.active = 0
		m.listChanged()
		for _, f := range m.onEmpty {
			f(w)
		}
		return
	}
	if id == win.active {
		win.active = 0
		if recent && len(win.recent) > 0 {
			next = win.recent[0]
		}
		m.Activate(next)
		return
	}
	m.listChanged()
}

// All returns copies of every tab, window by window in the order they were opened, each
// window's in order.
func (m *Manager) All() []Tab {
	ids := slices.Sorted(maps.Keys(m.windows))
	var out []Tab
	for _, w := range ids {
		out = append(out, m.AllIn(w)...)
		for _, id := range m.windows[w].apps {
			out = append(out, *m.tabs[id])
		}
	}
	return out
}

// CountByWorkspace returns how many web tabs each workspace has open, in every window, by
// the workspace's id, copying none: those that close if it is deleted, as our pages don't.
func (m *Manager) CountByWorkspace() map[string]int {
	counts := map[string]int{}
	for _, t := range m.tabs {
		if t.Page == "" {
			counts[t.Workspace]++
		}
	}
	return counts
}

// IDsIn is the tabs of window w, an installed app's page included.
func (m *Manager) IDsIn(w engine.WindowID) []engine.TabID {
	if win := m.windows[w]; win != nil {
		return append(slices.Clone(win.order), win.apps...)
	}
	return nil
}

// AllIn returns copies of window w's tabs, in order, without the apps' pages it holds.
func (m *Manager) AllIn(w engine.WindowID) []Tab {
	order := m.windows[w].order
	out := make([]Tab, len(order))
	for i, id := range order {
		out[i] = *m.tabs[id]
	}
	return out
}

// RecentIn returns copies of window w's tabs, the most recently shown first, its active
// tab left out.
func (m *Manager) RecentIn(w engine.WindowID) []Tab {
	win := m.windows[w]
	if win == nil {
		return nil
	}
	var out []Tab
	for _, id := range win.recent {
		if t, ok := m.tabs[id]; ok && id != win.active {
			out = append(out, *t)
		}
	}
	return out
}

// ActiveID returns the active tab of the window in front, or zero when there is none.
func (m *Manager) ActiveID() engine.TabID {
	if win := m.front(); win != nil {
		return win.active
	}
	return 0
}

// ActiveIn returns window w's active tab, or zero when it has none or the window is gone:
// an answer that comes on a later turn asks for a window that may have closed since.
func (m *Manager) ActiveIn(w engine.WindowID) engine.TabID {
	if win := m.windows[w]; win != nil {
		return win.active
	}
	return 0
}

// Active returns a copy of the active tab of the window in front.
func (m *Manager) Active() Tab {
	if t, ok := m.tabs[m.ActiveID()]; ok {
		return *t
	}
	return Tab{}
}

// Navigate turns what the user typed into a URL and loads it in window w's active tab. The
// tab's own address again, a tap in the field and Enter, reloads it: loaded as a new
// address, a page with a #part only scrolled there, and any other lost its scroll.
func (m *Manager) Navigate(w engine.WindowID, text string) {
	u := m.Normalize(text)
	id := m.ActiveIn(w)
	if u == "" || id == 0 {
		return
	}
	if t := m.tabs[id]; t != nil && t.URL == u {
		m.reload(t)
		return
	}
	// An http address typed in full loads over http as typed, its host allowed in the tab's
	// workspace (https.go), as Chrome takes a typed scheme to be meant.
	if t := m.tabs[id]; t != nil && t.Page == "" && m.httpsFirst != nil && strings.HasPrefix(strings.ToLower(strings.TrimSpace(text)), "http://") {
		m.httpsFirst.Allow(t.Workspace, u)
	}
	m.loadURL(id, u)
}

// Back moves the active tab back in its history.
func (m *Manager) Back() {
	if t := m.tabs[m.ActiveID()]; t != nil && t.CanGoBack {
		m.eng.GoBack(m.ActiveID())
	}
}

// Forward moves the active tab forward in its history.
func (m *Manager) Forward() {
	if t := m.tabs[m.ActiveID()]; t != nil && t.CanGoForward {
		m.eng.GoForward(m.ActiveID())
	}
}

// ListHistory asks the engine for window w's active tab's session history, which comes
// back as HistoryListed.
func (m *Manager) ListHistory(w engine.WindowID) {
	if id := m.ActiveIn(w); id != 0 {
		m.eng.ListHistory(id)
	}
}

// GoToHistory moves tab id to the entry at index of the history the engine listed.
func (m *Manager) GoToHistory(id engine.TabID, index int) {
	if t := m.tabs[id]; t != nil {
		m.eng.GoToHistory(id, index)
	}
}

// Reload reloads the active tab.
func (m *Manager) Reload() {
	if t := m.tabs[m.reloads(m.ActiveID())]; t != nil && t.URL != "" {
		m.reload(t)
	}
}

// reload loads tab t's page again. A document's page is loaded afresh, as nothing in its tab
// moves by itself.
func (m *Manager) reload(t *Tab) {
	if t.Document {
		again := func() { m.loadDocument(t) }
		if t.Crashed || !m.askDocument(t.ID, true, again) {
			again()
		}
		return
	}
	m.eng.Reload(t.ID)
}

// loadDocument loads the viewer in a document's tab, the one navigation it gets.
func (m *Manager) loadDocument(t *Tab) {
	if m.onDocument != nil {
		m.onDocument(t.ID)
	}
	t.started, t.typed = 0, 0
	t.blank, t.Asleep = false, false
	m.eng.LoadURL(t.ID, t.URL)
}

// OnDocument hears that a document's tab loads its page, at first and at each reload.
func (m *Manager) OnDocument(f func(engine.TabID)) { m.onDocument = f }

// AskDocument asks the person before a document's tab closes, or with reload loads afresh, and says whether
// it did: do runs then once they say yes, and otherwise nothing was to ask.
func (m *Manager) AskDocument(ask func(tab engine.TabID, reload bool, do func()) bool) {
	m.askDocument = ask
}

// OnDocumentCopy opens a document's file again, for Duplicate.
func (m *Manager) OnDocumentCopy(f func(Tab)) { m.onDocumentCopy = f }

// ReloadBypassingCache reloads the active tab without the cache.
func (m *Manager) ReloadBypassingCache() {
	if t := m.tabs[m.reloads(m.ActiveID())]; t != nil && t.Document {
		m.reload(t)
	} else if t != nil && t.URL != "" {
		m.eng.ReloadBypassingCache(t.ID)
	}
}

// Stop stops the active tab loading.
func (m *Manager) Stop() {
	if t := m.tabs[m.ActiveID()]; t != nil && t.Loading {
		m.eng.Stop(m.ActiveID())
	}
}

// Duplicate opens a copy of the active tab, history and all, as the last tab, in its
// workspace, and shows it.
func (m *Manager) Duplicate() {
	t := m.tabs[m.ActiveID()]
	if t == nil {
		return
	}
	if t.Document {
		if m.onDocumentCopy != nil {
			m.onDocumentCopy(*t)
		}
		return
	}
	var id engine.TabID
	if t.Tools != 0 {
		id = m.eng.CreateTools(t.Tools)
		m.addTools(id, t.Tools, m.windowOf[t.ID])
		m.tabs[id].Workspace, m.tabs[id].Name = t.Workspace, t.Name
		m.loadURL(id, m.tabs[id].URL)
	} else {
		id = m.eng.DuplicateTab(t.ID)
		c := m.add(id, m.windowOf[t.ID])
		c.URL, c.Workspace, c.Page, c.Name = t.URL, t.Workspace, t.Page, t.Name
	}
	if t.Group != "" {
		m.join(id, t.Group, t.ID)
	}
	m.Activate(id)
}

// Rename gives a tab a name of the person's, shown for its page's title wherever it goes; an
// empty one gives the title back.
func (m *Manager) Rename(id engine.TabID, name string) {
	if t := m.tabs[id]; t != nil {
		t.Name = strings.TrimSpace(name)
		m.changed(t)
	}
}

// Label is what a list calls the tab: its name, or its page's title.
func (t Tab) Label() string { return cmp.Or(t.Name, t.Title) }

// Open opens URLs no page here led to, as another app's links, in new tabs of the window in
// front, and shows the last. They open at New Tab's end, as any new tab does (NewTabsFirst),
// in the order given, and in no group, which the tab in front may be in (a phone keeps them in
// it); one that is a page of ours goes to its tab where it is.
func (m *Manager) Open(urls ...string) {
	m.Batch(func() {
		var opened []engine.TabID
		var w engine.WindowID
		for _, u := range urls {
			id := m.OpenIn(u, true)
			if m.PageOf(u) == "" && m.tabs[id] != nil {
				opened, w = append(opened, id), m.windowOf[id]
				if !m.onPhone() {
					m.leaveGroup(id)
				}
				if win := m.windows[w]; win.active == id && len(win.order) > 1 {
					win.newTab = id
				}
			}
		}
		win := m.windows[w]
		switch {
		case win == nil:
		case !win.told:
			win.early = append(win.early, opened...)
		case win.newFirst:
			m.placeNew(w, opened)
		}
	})
}

// OpenIn opens a URL in a new last tab of the window in front, in the first workspace,
// shown or behind the active one.
func (m *Manager) OpenIn(u string, foreground bool) engine.TabID {
	return m.open(m.ActiveID(), 0, u, m.workspaces.First(), foreground)
}

// OpenFor opens a URL about a tab's page, such as its source, in a new tab after it, in its
// workspace, and shows it. The URL loads the page again, so in another workspace it would
// load it without the tab's cookies.
func (m *Manager) OpenFor(tab engine.TabID, u string) {
	if m.tabs[tab] != nil {
		m.open(tab, tab, u, m.tabs[tab].Workspace, true)
	}
}

// OpenFrom opens a URL in a new tab that tab opener's page asked for, as a link opened in
// a new tab is: in opener's window and group, after it, or in the window in front for 0, in the workspace
// given, shown or behind the active one.
func (m *Manager) OpenFrom(opener engine.TabID, u, workspace string, foreground bool) engine.TabID {
	return m.open(opener, opener, u, workspace, foreground)
}

// OpenIntoWorkspace opens a link of tab from's page in another workspace, behind the active
// tab and after from. No page there opened it, so it goes by none's rules (openerURL).
func (m *Manager) OpenIntoWorkspace(from engine.TabID, u, workspace string) engine.TabID {
	return m.open(0, from, u, workspace, false)
}

// Web says whether a tab shows the web, or nothing yet: not a page of ours, nor a document.
func (t Tab) Web() bool { return t.Page == "" && !t.Document }

// OpenDocument puts a document's tab the engine just made beside the active tab, shows it and loads
// it. address is the file's, and name what the tab is called.
func (m *Manager) OpenDocument(id engine.TabID, address, name string) {
	w := m.taking(m.Front(), true)
	workspace, active := m.NewTabWorkspace(w), m.ActiveIn(w)
	t := m.add(id, w)
	t.Document, t.URL, t.Title, t.Workspace = true, address, name, workspace
	if active != 0 {
		m.beside(id, active)
		if g := m.tabs[active].Group; g != "" {
			m.join(id, g, active)
		}
	}
	m.Activate(id)
	m.loadDocument(t)
}

// OpenBeside opens a URL one of our tabs asked for, which isn't one of our pages, as a web tab
// beside it, in the workspace it was opened from, and shows it.
func (m *Manager) OpenBeside(ours engine.TabID, u string) engine.TabID {
	workspace := m.tabs[ours].Workspace
	id := m.eng.CreateTab(m.workspaces.StorageOf(workspace), false)
	t := m.add(id, m.windowOf[ours])
	t.URL, t.Workspace = address(u), workspace
	m.beside(id, ours)
	if g := m.tabs[ours].Group; g != "" {
		m.join(id, g, ours)
	}
	m.Activate(id)
	m.loadURL(id, u)
	return id
}

// beside moves tab id, which add just put last in its window, to after tab after, or after
// the pinned tabs when after is one.
func (m *Manager) beside(id, after engine.TabID) {
	w := m.windowOf[id]
	win := m.windows[w]
	win.order = slices.Insert(win.order[:len(win.order)-1], slices.Index(win.order, after)+1, id)
	m.arrange(w)
}

// PinIn is window w's tab open for a pin, or 0 when it has none.
func (m *Manager) PinIn(w engine.WindowID, pin string) engine.TabID {
	for _, id := range m.windows[w].order {
		if m.tabs[id].Pin == pin {
			return id
		}
	}
	return 0
}

// Bind makes a web tab the one open for a pin in its window: it leaves its group, as a
// pinned tab is in none, and takes its place among the window's pinned tabs. Making the pin,
// and seeing the tab is one to pin, are the caller's.
func (m *Manager) Bind(id engine.TabID, pin string) {
	m.leaveGroup(id)
	m.tabs[id].Pin = pin
	m.arrange(m.windowOf[id])
	m.listChanged()
}

// Unbind makes each tab open for a pin an ordinary tab again, first after its window's
// pinned tabs, as the pin goes.
func (m *Manager) Unbind(pin string) {
	for id, t := range m.tabs {
		if t.Pin == pin {
			t.Pin = ""
			m.arrange(m.windowOf[id])
		}
	}
	m.listChanged()
}

// OpenPin opens a tab for a pin in window w, in its place among the pinned tabs, in the
// pin's workspace and at its address, and makes it active. It has the address from the
// start, as a tab a page opens does.
func (m *Manager) OpenPin(w engine.WindowID, pin, workspace, u string) engine.TabID {
	id := m.eng.CreateTab(m.workspaces.StorageOf(workspace), false)
	t := m.add(id, w)
	t.URL, t.Workspace, t.Pin = address(u), workspace, pin
	m.arrange(w)
	m.Activate(id)
	m.loadURL(id, u)
	return id
}

// arrange keeps window w's pinned tabs first, in their pins' order, and the rest in their
// own after them.
func (m *Manager) arrange(w engine.WindowID) {
	rank := func(id engine.TabID) int {
		if pin := m.tabs[id].Pin; pin != "" {
			return m.pins.Index(pin)
		}
		return math.MaxInt
	}
	slices.SortStableFunc(m.windows[w].order, func(a, b engine.TabID) int { return cmp.Compare(rank(a), rank(b)) })
}

// ArrangePins puts every window's pinned tabs in their pins' order again, once it changed.
func (m *Manager) ArrangePins() {
	for w := range m.windows {
		m.arrange(w)
	}
	m.listChanged()
}

// pinnedIn is how many of window w's tabs are pinned: the first that many in its order.
func (m *Manager) pinnedIn(w engine.WindowID) int {
	n := 0
	for _, id := range m.windows[w].order {
		if m.tabs[id].Pin != "" {
			n++
		}
	}
	return n
}

// open opens a URL in a new web tab, or one of our pages in the window's tab of it.
func (m *Manager) open(opener, from engine.TabID, u, workspace string, foreground bool) engine.TabID {
	if page := m.PageOf(u); page != "" {
		w := m.windowOf[opener]
		if w == 0 {
			w = m.Front()
		}
		return m.OpenPage(w, page)
	}
	id := m.eng.CreateTab(m.workspaces.StorageOf(workspace), false)
	m.opened(opener, from, id, u, workspace, foreground, true)
	m.loadURL(id, u)
	return id
}

// Get returns a copy of one tab.
func (m *Manager) Get(id engine.TabID) (Tab, bool) {
	if t, ok := m.tabs[id]; ok {
		return *t, true
	}
	return Tab{}, false
}

// ReloadTab reloads one tab, with or without the cache.
func (m *Manager) ReloadTab(id engine.TabID, bypassCache bool) {
	id = m.reloads(id)
	t := m.tabs[id]
	if t == nil {
		return
	}
	if bypassCache && !t.Document {
		m.eng.ReloadBypassingCache(id)
	} else {
		m.reload(t)
	}
}

// Load loads a URL in one tab.
func (m *Manager) Load(id engine.TabID, u string) {
	if m.tabs[id] != nil {
		m.loadURL(id, u)
	}
}

// zoomFactors are the steps zooming in and out moves through, as browsers have them.
var zoomFactors = []float64{0.25, 1.0 / 3, 0.5, 2.0 / 3, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5, 3, 4, 5}

// ZoomIn and ZoomOut move the active tab's page zoom one step; ZoomReset puts it back to
// actual size.
func (m *Manager) ZoomIn()    { m.zoomStep(1) }
func (m *Manager) ZoomOut()   { m.zoomStep(-1) }
func (m *Manager) ZoomReset() { m.zoomTo(1) }

func (m *Manager) zoomStep(dir int) {
	if m.tabs[m.ActiveID()] == nil {
		return
	}
	now := m.eng.ZoomOf(m.ActiveID())
	const near = 0.001
	if dir > 0 {
		for _, f := range zoomFactors {
			if f > now+near {
				m.zoomTo(f)
				return
			}
		}
		return
	}
	for i := len(zoomFactors) - 1; i >= 0; i-- {
		if zoomFactors[i] < now-near {
			m.zoomTo(zoomFactors[i])
			return
		}
	}
}

func (m *Manager) zoomTo(f float64) {
	if m.tabs[m.ActiveID()] != nil {
		m.eng.Zoom(m.ActiveID(), f)
	}
}

// HandleTabOpened records a tab a page opened, in the opener's window, or in the window
// in front when no tab opened it, in the workspace the engine made it in, and in its
// opener's group, after its opener, and shows it if the page asked for the foreground, or if
// it is its window's first. tapped says a real tap reached the opener's page just before: one it
// opened without is a pop-up, which the guard may refuse. One opened with no window left
// to take it, as while the app quits after its last window closed, goes.
func (m *Manager) HandleTabOpened(opener, id engine.TabID, u, workspace string, foreground, tapped bool) {
	m.opened(opener, opener, id, u, workspace, foreground, tapped)
}

// opened is HandleTabOpened for a tab whose place is by tab from, or last for 0.
func (m *Manager) opened(opener, from, id engine.TabID, u, workspace string, foreground, tapped bool) {
	w := m.windowOf[opener]
	if w == 0 {
		w = m.windowOf[from]
	}
	if w == 0 {
		w = m.Front()
	}
	if m.windows[w] == nil {
		return
	}
	w = m.taking(w, foreground)
	t := m.add(id, w)
	t.URL, t.Workspace = address(u), workspace
	// It goes by its opener's page until it has a page of its own: one that opens on the
	// blank page, or another site, its opener's Links to other sites may refuse at once.
	if o := m.tabs[opener]; o != nil {
		t.opener, t.openerURL = opener, o.URL
		t.byPage = true
		t.fromApp = o.App != ""
		if m.guard != nil && !m.pageMayOpen(t, u, !tapped) {
			return
		}
	}
	t.from, t.unseen = from, from != 0
	// A tab a page opens joins its opener's group, after it.
	if o := m.tabs[opener]; o != nil && o.Group != "" {
		g, _ := m.group(o.Group)
		prev := m.after(g.Tabs, opener)
		if m.join(id, o.Group, prev) && from != 0 && !m.onPhone() {
			// In the window's order too, as the keys go by it and Reorder sorts a group by it.
			win := m.windows[w]
			rest := win.order[:len(win.order)-1]
			win.order = slices.Insert(rest, slices.Index(rest, prev)+1, id)
		}
	} else if m.windowOf[from] == w && !m.onPhone() {
		m.placeAfter(id, from)
	}
	m.shown(id, foreground)
}

// after is the tab in list a link's tab from tab from goes after: from itself, or the last tab
// of its split, or the last of those right after it that came from it, or from one of them, so several opened from one page
// stay in the order they were opened. On a phone it is from.
func (m *Manager) after(list []engine.TabID, from engine.TabID) engine.TabID {
	if m.onPhone() {
		return from
	}
	last := m.lastBeside(from)
	for _, id := range list[slices.Index(list, last)+1:] {
		if !m.cameFrom(id, from) {
			break
		}
		last = id
	}
	return last
}

// lastBeside is the last tab of tab id's split, or id alone.
func (m *Manager) lastBeside(id engine.TabID) engine.TabID {
	ids := m.together(id)
	return ids[len(ids)-1]
}

// cameFrom says tab id was opened from tab from, or from one that was.
func (m *Manager) cameFrom(id, from engine.TabID) bool {
	for t := m.tabs[id]; t != nil && t.from != 0; t = m.tabs[t.from] {
		if t.from == from {
			return true
		}
	}
	return false
}

// placeAfter moves tab id, which add just put last in its window, to after tab from, or its
// split, and those already opened from it, never between two tabs of one group; from a pinned tab, first after
// the pinned ones and after those.
func (m *Manager) placeAfter(id, from engine.TabID) {
	win := m.windows[m.windowOf[id]]
	rest := win.order[:len(win.order)-1]
	at := slices.Index(rest, m.lastBeside(from)) + 1
	if at == 0 {
		return
	}
	if m.tabs[from].Pin != "" {
		at = m.pinnedIn(m.windowOf[id])
	}
	inside := func() bool { g := m.tabs[rest[at-1]].Group; return g != "" && m.tabs[rest[at]].Group == g }
	for at < len(rest) && (m.cameFrom(rest[at], from) || inside()) {
		at++
	}
	win.order = slices.Insert(rest, at, id)
}

// HandleTabFocused makes the tab whose page took the keyboard the active one.
func (m *Manager) HandleTabFocused(id engine.TabID) { m.Activate(id) }

// HandleNavigationStarting is the one check every navigation in a tab passes, however it
// started. A tab of ours goes on only to one of our pages, and takes any other address to
// a new web tab beside it. A web tab takes one of our pages to the window's tab of it.
// Otherwise a web tab runs the gates, and the tab records the result. nav is the engine's
// id for the navigation; one taken elsewhere is none of the tab's.
func (m *Manager) HandleNavigationStarting(id engine.TabID, nav int64, u string) engine.Navigation {
	t := m.tabs[id]
	if t == nil {
		return engine.NavigationBlock
	}
	// The first to start after a typed load is the one it asked for; a redirect is the same
	// navigation, and any other ends it.
	if t.typed == -1 {
		t.typed = nav
	} else if t.typed != nav {
		t.typed = 0
	}
	// A document's viewer loads once for each time it is asked to, and its page goes nowhere.
	if t.Document {
		if u != t.URL || t.started != 0 {
			return engine.NavigationBlock
		}
		t.started = nav
		t.Error, t.ErrorCode, t.Crashed, t.Progress = "", "", false, 0
		m.changed(t)
		return engine.NavigationProceed
	}
	ours, _ := m.eng.OurPage(u)
	switch page := m.PageOf(u); {
	case t.Tools != 0 && ours == engine.PageTools:
	case t.Page != "" && (page == "" || t.Tools != 0):
		m.OpenBeside(id, u)
		return engine.NavigationElsewhere
	case t.Page == "" && page != "":
		m.OpenPage(m.windowOf[id], page)
		return engine.NavigationElsewhere
	}
	// A restored tab keeps its address and title until anything loads.
	delete(m.waiting, id)
	t.Asleep = false
	// A page's navigation its site's Links to other sites refuses goes nowhere, and the tab
	// stays as it was.
	if !m.pageMay(t, nav, u) {
		return engine.NavigationElsewhere
	}
	t.started = nav
	t.URL, t.Error, t.ErrorCode, t.Crashed, t.Danger = address(u), "", "", false, nil
	t.passing = ""
	delete(m.certificates, id)
	delete(m.unsafe, id)
	delete(m.httpOnly, id)
	if t.Page == "" && !m.allowed(u) {
		t.Blocked, t.Loading = true, false
		m.changed(t)
		return engine.NavigationBlock
	}
	if t.Page == "" && m.isDangerous(t, u) {
		t.Loading = false
		m.changed(t)
		return engine.NavigationBlock
	}
	t.shownTitle, t.shownFavicon = t.Title, t.Favicon
	t.Blocked, t.Title, t.Favicon, t.Progress = false, "", "", 0
	if t.Tools != 0 {
		m.nameTools(t)
	}
	m.changed(t)
	return m.httpsAnswer(t, u)
}

// allowed runs the gates, in order, until one says no.
func (m *Manager) allowed(u string) bool {
	for _, g := range m.gates {
		if !g(u) {
			return false
		}
	}
	return true
}

// Shown is the page a tab shows now, its address and its title, whatever a navigation under
// way has put in their place meanwhile: a link that becomes a download changes the tab's
// address and clears its title for a moment. Nothing for a tab that is gone or one of ours.
func (m *Manager) Shown(id engine.TabID) (address, title string) {
	t := m.tabs[id]
	if t == nil || t.Page != "" {
		return "", ""
	}
	title = t.Title
	if title == "" {
		title = t.shownTitle
	}
	return t.committed, title
}

// HandleNavigationFinished records a committed navigation. One older than the latest
// started leaves the tab as it is: a new tab's blank page can commit after the user's
// navigation began, and the address that navigation is going to shows until it commits or
// fails, as Chrome shows its pending entry.
func (m *Manager) HandleNavigationFinished(id engine.TabID, nav int64, u string) {
	t := m.tabs[id]
	if _, ok := m.waiting[id]; t == nil || ok || nav < t.started {
		return
	}
	// A page restored from the back-forward cache never reports a start, so a commit
	// has to clear what an earlier navigation left behind.
	t.URL, t.Error, t.ErrorCode, t.Blocked, t.Crashed = address(u), "", "", false, false
	if withoutFragment(u) != withoutFragment(t.committed) {
		// A new page: its picture and its language are told again. A move within the page
		// keeps its translation.
		t.Thumb, t.Translate = "", nil
	}
	t.committed = u
	t.AdsBlocked, t.PopupsBlocked, t.BlockedPopup = 0, 0, ""
	t.FramesStopped, t.StoppedSites = 0, nil
	// The blank page a popup opens on isn't a page of its own: it still goes by its
	// opener's.
	t.ownPage = t.ownPage || t.URL != ""
	t.Typed, t.NewPage = t.typed == nav, t.started == nav
	for _, f := range m.onFinished {
		if !t.held {
			f(*t)
		}
	}
	t.NewPage = false
	if t.Typed {
		t.Typed, t.typed = false, 0
	}
	m.changed(t)
}

// Translation is a tab's page's translation, as core/app/translate.go has it.
type Translation struct {
	// From is the page's language, Into the one it is or would be translated into.
	From string `json:"from"`
	Into string `json:"into"`
	// State: "offered" (a shell may offer it), "quiet" (not offered, but Translate… knows
	// the language), "downloading", "translating", "translated", "failed".
	State string `json:"state"`
	// Done and Total are a download's bytes. Failed is the language that couldn't be
	// downloaded, none when the page couldn't be translated; Error why, in a few plain
	// words, when it is known.
	Done   int64  `json:"done,omitempty"`
	Total  int64  `json:"total,omitempty"`
	Failed string `json:"failed,omitempty"`
	Error  string `json:"error,omitempty"`
}

// SetTranslation sets a tab's translation, nil for none.
func (m *Manager) SetTranslation(id engine.TabID, tr *Translation) {
	if t := m.tabs[id]; t != nil {
		t.Translate = tr
		m.changed(t)
	}
}

// HandleAdBlocked counts one request of the tab's page the ad blocker kept from its host.
func (m *Manager) HandleAdBlocked(id engine.TabID) {
	if t := m.tabs[id]; t != nil {
		t.AdsBlocked++
		m.changed(t)
	}
}

// HandleNavigationFailed records a failed navigation, unless it is older than the latest
// started, as HandleNavigationFinished does.
func (m *Manager) HandleNavigationFailed(id engine.TabID, nav int64, u string, why engine.Failure, code string) {
	t := m.tabs[id]
	if t == nil || nav < t.started {
		return
	}
	t.URL, t.Error, t.ErrorCode, t.Loading = address(u), why, code, false
	if why == "" && code == "" && t.Title == "" {
		t.Title, t.Favicon = t.shownTitle, t.shownFavicon
	}
	m.changed(t)
}

// HandleHistoryChanged records whether the tab can go back and forward.
func (m *Manager) HandleHistoryChanged(id engine.TabID, canGoBack, canGoForward bool) {
	t := m.tabs[id]
	if t == nil || (t.CanGoBack == canGoBack && t.CanGoForward == canGoForward) {
		return
	}
	t.CanGoBack, t.CanGoForward = canGoBack, canGoForward
	m.changed(t)
}

// HandleTitleChanged records a new title. Content titles an untitled page with its
// address, so the blank page arrives titled about:blank; the tab shows no title.
func (m *Manager) HandleTitleChanged(id engine.TabID, title string) {
	if title == BlankURL {
		title = ""
	}
	t := m.tabs[id]
	if _, ok := m.waiting[id]; t == nil || ok || t.Title == title || t.Tools != 0 {
		return
	}
	t.Title = title
	for _, f := range m.onTitle {
		if !t.held {
			f(*t)
		}
	}
	m.changed(t)
}

// connectionNotes are what the site view says of an insecure connection, by reason.
var connectionNotes = map[string]string{
	"not-encrypted": "Your connection to this site isn't encrypted, so others on the network can see what you send",
	"certificate":   "This site's certificate isn't valid, so it may not be the site it says it is",
	"mixed-content": "Parts of this page load without encryption",
}

// HandleConnectionChanged records how the tab's page reached it.
func (m *Manager) HandleConnectionChanged(id engine.TabID, c engine.Connection) {
	t := m.tabs[id]
	if t == nil {
		return
	}
	state, note, reason := "", "", ""
	switch c.State {
	case engine.ConnectionSecure:
		state = "secure"
	case engine.ConnectionInsecure:
		state, note, reason = "insecure", connectionNotes[c.Reason], c.Reason
	}
	if t.shownConn == state && t.shownNote == note && t.insecureReason == reason && sameChain(t.chain, c.Chain) && t.chainURL == t.URL {
		return
	}
	t.shownConn, t.shownNote, t.insecureReason, t.chain, t.chainURL = state, note, reason, c.Chain, t.URL
	m.changed(t)
}

// HandleFaviconChanged records the page's icon.
func (m *Manager) HandleFaviconChanged(id engine.TabID, dataURL string) {
	t := m.tabs[id]
	if t == nil || t.Favicon == dataURL {
		return
	}
	t.Favicon = dataURL
	m.changed(t)
}

// HandleThumbnail records that the engine has a new picture of the tab's page.
func (m *Manager) HandleThumbnail(id engine.TabID, revision int64) {
	t := m.tabs[id]
	if t == nil {
		return
	}
	t.Thumb = m.eng.ThumbnailURL(id, revision)
	m.changed(t)
}

// withoutFragment is an address without its #fragment.
func withoutFragment(u string) string {
	u, _, _ = strings.Cut(u, "#")
	return u
}

// HandleLoadingChanged records the loading state.
func (m *Manager) HandleLoadingChanged(id engine.TabID, loading bool) {
	t := m.tabs[id]
	if t == nil || t.Loading == loading {
		return
	}
	t.Loading = loading
	m.changed(t)
}

// HandleLoadProgressChanged records how far the load has got.
func (m *Manager) HandleLoadProgressChanged(id engine.TabID, progress float64) {
	t := m.tabs[id]
	if t == nil || t.Progress == progress {
		return
	}
	t.Progress = progress
	m.changed(t)
}

// HandlePageCrashed records that the tab's renderer died.
func (m *Manager) HandlePageCrashed(id engine.TabID) {
	t := m.tabs[id]
	if t == nil {
		return
	}
	if t.Asleep {
		// Its process ended with its page, as it should.
		return
	}
	t.Crashed, t.Loading = true, false
	m.changed(t)
}

// HandleDesktopSite records whether the tab's page was loaded as its desktop site.
func (m *Manager) HandleDesktopSite(id engine.TabID, on bool) {
	t := m.tabs[id]
	if t == nil || t.Desktop == on {
		return
	}
	t.Desktop = on
	m.changed(t)
}

// Slept records that the engine gave a tab's page back.
func (m *Manager) Slept(id engine.TabID) {
	if t := m.tabs[id]; t != nil && !t.Asleep {
		t.Asleep, t.Loading, t.Audible, t.Floating = true, false, false, false
		m.changed(t)
	}
}

// Woken records that a tab asleep is on screen, which loads its page: the engine's own work for
// one put to sleep, and this one's for a restored tab not shown yet.
func (m *Manager) Woken(id engine.TabID) {
	t := m.tabs[id]
	if t == nil || !t.Asleep {
		return
	}
	if u, ok := m.waiting[id]; ok {
		delete(m.waiting, id)
		m.loadURL(id, u)
	}
	t.Asleep = false
	m.changed(t)
}

// HandleSound records what the tab plays.
func (m *Manager) HandleSound(id engine.TabID, s engine.Sound) {
	t := m.tabs[id]
	if t == nil || (engine.Sound{Audible: t.Audible, Muted: t.Muted, Floating: t.Floating}) == s {
		return
	}
	t.Audible, t.Muted, t.Floating = s.Audible, s.Muted, s.Floating
	m.changed(t)
}

func (m *Manager) changed(t *Tab) {
	if t.held {
		return
	}
	t.Notice = m.noticeOf(t)
	t.HTTPAllowedUntil = m.httpAllowedUntil(t)
	t.Connection, t.ConnectionNote = t.shownConn, t.shownNote
	if strings.HasPrefix(t.URL, "http://") && t.shownConn == "secure" {
		t.Connection, t.ConnectionNote = "insecure", connectionNotes["not-encrypted"]
	}
	// After Connection, which certificateFor reads.
	t.Certificate = m.certificateFor(t)
	for _, f := range m.onChanged {
		f(*t)
	}
	for _, x := range m.toolsOf(t.ID) {
		if m.nameTools(m.tabs[x]) {
			m.changed(m.tabs[x])
		}
	}
}

func (m *Manager) listChanged() {
	m.fitSplits()
	if m.batching {
		m.listed = true
		return
	}
	for _, f := range m.onList {
		f()
	}
}

// Batch runs fn, telling the list's subscribers once at its end of all it opened, closed and
// activated, as a session of 200 tabs coming back told every one of them 200 times, each
// looking at every tab (core/perf's big profile).
func (m *Manager) Batch(fn func()) {
	if m.batching {
		fn()
		return
	}
	m.batching = true
	defer func() {
		m.batching = false
		if m.listed {
			m.listed = false
			m.listChanged()
		}
	}()
	fn()
}

// SetSearch gives the manager what turns words into a search's address: the profile's
// search engine.
func (m *Manager) SetSearch(f func(words string) string) { m.search = f }

// SearchURL is a search for the words, however they read.
func (m *Manager) SearchURL(words string) string { return m.search(words) }

// Normalize turns address bar text into a URL, or a search for anything else.
func (m *Manager) Normalize(text string) string { return NormalizeInput(text, m.search) }

// LooksLikeAddress says text reads as an address, not as words to search for.
func LooksLikeAddress(text string) bool {
	never := func(string) string { return "" }
	return NormalizeInput(text, never) != ""
}

// NormalizeInput turns address bar text into a URL, or into what search makes of anything
// else.
func NormalizeInput(text string, search func(words string) string) string {
	s := strings.TrimSpace(text)
	switch {
	case s == "":
		return ""
	case strings.Contains(s, "://"),
		strings.HasPrefix(s, "about:"),
		strings.HasPrefix(s, "data:"):
		return s
	case strings.ContainsAny(s, " \t"):
		return search(s)
	case s == "localhost", strings.HasPrefix(s, "localhost:"), strings.HasPrefix(s, "127.0.0.1"):
		return "http://" + s
	case strings.Contains(s, "."):
		return "https://" + s
	}
	return search(s)
}
