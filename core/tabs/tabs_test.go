package tabs

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"projectb/engine"
)

// fakeEngine records what the manager asks of it.
type fakeEngine struct {
	engine.Engine
	next   engine.TabID
	closed []engine.TabID
	// reloads counts the reloads asked for; loads are the addresses loaded.
	reloads  int
	reloaded []engine.TabID
	loads    []string
	// in is the workspace each tab was made in, by its id.
	in map[engine.TabID]string
	// ours are the tabs made in our pages' context.
	ours []engine.TabID
	// empty are the tabs made empty, to start no renderer until they load.
	empty []engine.TabID
	// unload are the tabs whose page has a beforeunload or unload handler, so a person's
	// close asks it first; asked are those it asked.
	unload, asked []engine.TabID
}

func (f *fakeEngine) CreateInternalTab() engine.TabID {
	f.next++
	f.ours = append(f.ours, f.next)
	return f.next
}

func (f *fakeEngine) CreateTools(engine.TabID) engine.TabID { return f.CreateInternalTab() }

// PageURL and OurPage name our pages' addresses as the real engine does.
func (f *fakeEngine) PageURL(p engine.Page) string {
	if p == engine.PageTools {
		return "devtools://devtools/"
	}
	return "chrome://" + string(p) + "/"
}

func (f *fakeEngine) OurPage(raw string) (engine.Page, bool) {
	u, err := url.Parse(raw)
	if err == nil && u.Scheme == "devtools" && u.Host == "devtools" {
		return engine.PageTools, true
	}
	if err != nil || u.Scheme != "chrome" || u.Host == "" {
		return "", false
	}
	return engine.Page(u.Host + strings.TrimSuffix(u.Path, "/")), true
}

func (f *fakeEngine) CreateTab(workspace string, empty bool) engine.TabID {
	f.next++
	if empty {
		f.empty = append(f.empty, f.next)
	}
	if f.in == nil {
		f.in = map[engine.TabID]string{}
	}
	f.in[f.next] = workspace
	return f.next
}

func (f *fakeEngine) ThumbnailURL(tab engine.TabID, revision int64) string {
	return fmt.Sprintf("chrome://thumb/%d?v=%d", tab, revision)
}

func (f *fakeEngine) DuplicateTab(engine.TabID) engine.TabID { f.next++; return f.next }
func (f *fakeEngine) WriteClipboard(string)                  {}
func (f *fakeEngine) CloseTab(id engine.TabID)               { f.closed = append(f.closed, id) }
func (f *fakeEngine) AskToCloseTab(id engine.TabID) bool {
	if !slices.Contains(f.unload, id) {
		return false
	}
	f.asked = append(f.asked, id)
	return true
}
func (f *fakeEngine) LoadURL(_ engine.TabID, u string) { f.loads = append(f.loads, u) }
func (f *fakeEngine) Reload(id engine.TabID)           { f.reloads++; f.reloaded = append(f.reloaded, id) }
func (f *fakeEngine) GoBack(engine.TabID)              {}

// work is the first workspace in the tests' list.
const work = "0a1b2c3d"

// list is a profile's list of workspaces, by their ids.
type list []string

func (l *list) First() string              { return (*l)[0] }
func (l *list) StorageOf(id string) string { return id }
func (l *list) Has(id string) bool         { return slices.Contains(*l, id) }
func (l *list) remove(id string)           { *l = slices.DeleteFunc(*l, func(x string) bool { return x == id }) }

// pinList is a profile's pins, by their ids, in their order.
type pinList []string

func (l *pinList) Index(id string) int { return slices.Index(*l, id) }

// oneWindow is a manager with window 1, whose list has work first, then Main, and no pins.
func oneWindow(e engine.Engine) *Manager {
	m := New(e, &list{work, ""}, &pinList{})
	m.AddWindow(1)
	return m
}

func ids(tabs []Tab) []engine.TabID {
	out := make([]engine.TabID, len(tabs))
	for i, t := range tabs {
		out[i] = t.ID
	}
	return out
}

func TestCreateCloseAndActivate(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	lists := 0
	m.OnListChanged(func() { lists++ })

	a, b, c := m.Create(1), m.Create(1), m.Create(1)
	if m.ActiveID() != c || !slices.Equal(ids(m.All()), []engine.TabID{a, b, c}) {
		t.Fatalf("after create: active %v all %v", m.ActiveID(), ids(m.All()))
	}

	m.Activate(a)
	if m.ActiveID() != a {
		t.Fatalf("activate: active %v", m.ActiveID())
	}
	m.ActivateNext(false)
	m.ActivateNext(false)
	m.ActivateNext(false)
	if m.ActiveID() != a {
		t.Fatalf("next wraps: active %v", m.ActiveID())
	}
	m.ActivateNext(true)
	if m.ActiveID() != c {
		t.Fatalf("previous wraps: active %v", m.ActiveID())
	}
	m.ActivateAt(1)
	if m.ActiveID() != b {
		t.Fatalf("at: active %v", m.ActiveID())
	}

	// Closing the active tab moves to its right neighbour; closing the last one, left.
	m.Close(b)
	if m.ActiveID() != c || !slices.Equal(e.closed, []engine.TabID{b}) {
		t.Fatalf("close active: active %v closed %v", m.ActiveID(), e.closed)
	}
	m.Close(c)
	if m.ActiveID() != a {
		t.Fatalf("close last in order: active %v", m.ActiveID())
	}
	if lists == 0 {
		t.Fatal("list changes never announced")
	}
}

// Closing a window's last tab says so, for the window to close, as a window always has a tab.
func TestClosingTheLastTabEmptiesTheWindowForItToClose(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	empty := false
	m.OnEmpty(func(w engine.WindowID) { empty = w == 1 })
	m.Close(m.Create(1))
	if !empty || len(m.All()) != 0 {
		t.Fatalf("empty %v all %v", empty, m.All())
	}
}

// A window's first tab is its active one, though it was opened behind, as a new window's is.
func TestATabIntoAWindowWithNoTabsIsActive(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	m.Close(m.Create(1))
	a := m.Add(1, work, "", false)
	if m.ActiveIn(1) != a {
		t.Fatalf("added behind into a window with none: active %v", m.ActiveIn(1))
	}
	m.Close(a)
	m.HandleTabOpened(0, 9, "https://b.test/", work, false, true)
	if m.ActiveIn(1) != 9 {
		t.Fatalf("opened behind into a window with none: active %v", m.ActiveIn(1))
	}
	b := m.Add(1, work, "", false)
	if m.ActiveIn(1) != 9 || m.WindowOf(b) != 1 {
		t.Fatalf("added behind beside a tab: active %v", m.ActiveIn(1))
	}
}

func TestATabAPageOpensIsShownOnlyInTheForeground(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	a := m.Create(1)
	m.HandleTabOpened(a, 7, "https://b.test/", "", false, true)
	if m.ActiveID() != a || m.All()[1].URL != "https://b.test/" {
		t.Fatalf("background open: active %v all %v", m.ActiveID(), m.All())
	}
	m.HandleTabOpened(a, 8, "https://c.test/", "", true, true)
	if m.ActiveID() != 8 {
		t.Fatalf("foreground open: active %v", m.ActiveID())
	}
}

func TestFaviconFollowsThePage(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://a.test/")
	m.HandleFaviconChanged(id, "data:image/png;base64,AAAA")
	if m.Active().Favicon == "" {
		t.Fatal("favicon not recorded")
	}
	m.HandleNavigationStarting(id, 2, "https://b.test/")
	if m.Active().Favicon != "" {
		t.Fatal("a new page keeps the old page's favicon")
	}
}

// A tab's picture is of the page it was taken of: a reload or a new #fragment keeps it, and
// a page at another address drops it once it commits, not while the old page still shows.
func TestThumbFollowsThePage(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://a.test/")
	m.HandleNavigationFinished(id, 1, "https://a.test/")
	if m.Active().Thumb != "" {
		t.Fatal("a picture before any was taken")
	}
	m.HandleThumbnail(id, 3)
	if got := m.Active().Thumb; got != fmt.Sprintf("chrome://thumb/%d?v=3", id) {
		t.Fatalf("thumb %q", got)
	}
	m.HandleNavigationFinished(id, 2, "https://a.test/#part")
	m.HandleNavigationStarting(id, 3, "https://a.test/")
	m.HandleNavigationFinished(id, 3, "https://a.test/")
	if m.Active().Thumb == "" {
		t.Fatal("a reload or a #fragment dropped the picture")
	}
	m.HandleNavigationStarting(id, 4, "https://b.test/")
	if m.Active().Thumb == "" {
		t.Fatal("the picture went while the old page still showed")
	}
	m.HandleNavigationFinished(id, 4, "https://b.test/")
	if m.Active().Thumb != "" {
		t.Fatal("a new page keeps the old page's picture")
	}
	m.HandleThumbnail(99, 1)
}

func TestWordsGoToTheSearchGiven(t *testing.T) {
	m := New(&fakeEngine{}, &list{""}, &pinList{})
	if got := m.Normalize("two words"); got != "https://duckduckgo.com/?q=two+words" {
		t.Fatalf("before any engine is given: %q", got)
	}
	m.SetSearch(func(w string) string { return "https://find.test/?q=" + w })
	if got := m.Normalize("word"); got != "https://find.test/?q=word" {
		t.Fatalf("Normalize = %q", got)
	}
	if got := m.Normalize("example.com"); got != "https://example.com" {
		t.Fatalf("an address stays an address: %q", got)
	}
	if !LooksLikeAddress("example.com") || LooksLikeAddress("two words") || LooksLikeAddress("word") {
		t.Fatal("LooksLikeAddress is wrong")
	}
}

func TestNormalizeInput(t *testing.T) {
	for in, want := range map[string]string{
		"":                      "",
		"  example.com ":        "https://example.com",
		"example.com:8080/a":    "https://example.com:8080/a",
		"https://example.com/a": "https://example.com/a",
		"http://example.com":    "http://example.com",
		"localhost:3000":        "http://localhost:3000",
		"about:blank":           "about:blank",
		"how do tabs work":      "https://duckduckgo.com/?q=how+do+tabs+work",
		"tabs":                  "https://duckduckgo.com/?q=tabs",
	} {
		if got := NormalizeInput(in, defaultEngine().For); got != want {
			t.Errorf("NormalizeInput(%q) = %q, want %q", in, got, want)
		}
	}
}

// loads records what the manager asks the engine to load.
type loads struct {
	fakeEngine
	urls []string
}

func (l *loads) LoadURL(_ engine.TabID, u string) { l.urls = append(l.urls, u) }

func TestANewTabLoadsNothingAndTheBlankPageReadsAsEmpty(t *testing.T) {
	e := &loads{}
	m := oneWindow(e)
	id := m.Create(1)
	if len(e.urls) != 0 {
		t.Fatalf("a new tab loaded %v", e.urls)
	}
	if tab := m.Active(); tab.URL != "" || tab.Title != "" {
		t.Fatalf("a new tab shows as url %q title %q", tab.URL, tab.Title)
	}
	m.HandleNavigationStarting(id, 1, BlankURL)
	m.HandleNavigationFinished(id, 1, BlankURL)
	m.HandleTitleChanged(id, BlankURL) // Content's title for an untitled page.
	if tab := m.Active(); tab.URL != "" || tab.Title != "" {
		t.Fatalf("the blank page shows as url %q title %q", tab.URL, tab.Title)
	}
	m.HandleNavigationStarting(id, 2, "https://example.com/")
	m.HandleNavigationFinished(id, 2, "https://example.com/")
	m.HandleTitleChanged(id, "Example Domain")
	if tab := m.Active(); tab.URL != "https://example.com/" || tab.Title != "Example Domain" {
		t.Fatalf("a real page shows as url %q title %q", tab.URL, tab.Title)
	}
}

// A tab made to load an address has it from the first a shell hears of the tab, before the
// engine says its load starts: with none it read as a new tab, and Fox's address field took
// the keyboard and stayed empty over the page.
func TestATabMadeToLoadAnAddressHasItBeforeItsLoadStarts(t *testing.T) {
	const u = "https://example.com/"
	m := oneWindow(&loads{})
	first := m.Create(1)
	var told []string
	m.OnListChanged(func() { told = append(told, m.Active().URL) })
	for what, open := range map[string]func() engine.TabID{
		"a new tab":              func() engine.TabID { return m.NewTab(1, "", u, true) },
		"a tab at the end":       func() engine.TabID { return m.Add(1, "", u, true) },
		"a tab in a tab's group": func() engine.TabID { return m.CreateWith(first, u, true) },
		"a link":                 func() engine.TabID { return m.OpenIn(u, true) },
		"a tab in a split":       func() engine.TabID { return m.CreateSplit(first, Right, u, true) },
	} {
		told = nil
		id := open()
		if m.ActiveID() != id || len(told) == 0 || told[len(told)-1] != u {
			t.Errorf("%s: the shell heard of it at %q, want %q", what, told, u)
		}
	}
	if m.Create(1); m.Active().URL != "" {
		t.Errorf("a new tab with nothing to load has the address %q", m.Active().URL)
	}
}

// A tab made to load nothing yet starts no renderer until it loads: New Tab, a tab restored
// for later. One made with an address, or restored to load now, takes the engine's spare.
func TestOnlyATabThatLoadsNothingYetIsMadeEmpty(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	blank := m.Create(1)
	typed := m.Add(1, "", "https://example.com/", true)
	grouped := m.CreateWith(typed, "https://example.org/", true)
	later := m.Restore(1, "", "https://a.test/", "A", false)
	now := m.Restore(1, "", "https://b.test/", "B", true)
	if !slices.Equal(e.empty, []engine.TabID{blank, later}) {
		t.Fatalf("made empty %v, want the new tab %d and the tab restored for later %d (not %d, %d, %d)", e.empty, blank, later, typed, grouped, now)
	}
}

// A tab restored for later is asleep until anything loads in it: once it is made active, or
// when it is told to load, still behind the active one. One restored to load now never is.
func TestARestoredTabIsAsleepUntilItLoads(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	m.Create(1)
	asleep := func(id engine.TabID) bool { t.Helper(); tab, _ := m.Get(id); return tab.Asleep }
	shown := m.Restore(1, "", "https://a.test/", "A", false)
	told := m.Restore(1, "", "https://b.test/", "B", false)
	left := m.Restore(1, "", "https://c.test/", "C", false)
	now := m.Restore(1, "", "https://d.test/", "D", true)
	if !asleep(shown) || !asleep(told) || !asleep(left) || asleep(now) {
		t.Fatalf("restored: %+v", m.All())
	}
	m.Activate(shown)
	m.Load(told, "https://e.test/")
	if asleep(shown) || asleep(told) || !asleep(left) {
		t.Fatalf("once one is active and one loads: %+v", m.All())
	}
	// Loading by itself, as an extension has it do, wakes it too.
	m.HandleNavigationStarting(left, 1, "https://c.test/")
	if asleep(left) {
		t.Fatal("asleep with a page on its way")
	}
}

// A URL with a user name and password shows without them, while loading and once committed,
// so the password isn't in the address bar, history, bookmarks or sync.
func TestAURLsPasswordIsNotShown(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "http://user:secret@example.com/a?b#c")
	if tab := m.Active(); tab.URL != "http://example.com/a?b#c" {
		t.Fatalf("loading, the tab shows %q", tab.URL)
	}
	m.HandleNavigationFinished(id, 1, "http://user:secret@example.com/a?b#c")
	if tab := m.Active(); tab.URL != "http://example.com/a?b#c" {
		t.Fatalf("committed, the tab shows %q", tab.URL)
	}
	m.HandleNavigationFinished(id, 2, "https://example.org/x%20y")
	if tab := m.Active(); tab.URL != "https://example.org/x%20y" {
		t.Fatalf("a URL with no password shows as %q", tab.URL)
	}
}

// The blank page can commit, or fail, after the user's navigation has begun. That late
// result leaves the address the user is going to, which shows until its own commit.
func TestALateBlankPageLeavesTheNewerAddress(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, BlankURL)
	m.HandleNavigationStarting(id, 2, "https://example.com/")
	m.HandleNavigationFinished(id, 1, BlankURL)
	if tab := m.Active(); tab.URL != "https://example.com/" {
		t.Fatalf("after the blank page's late commit the tab shows %q", tab.URL)
	}
	m.HandleNavigationFailed(id, 1, BlankURL, engine.FailOther, "ERR_FAILED")
	if tab := m.Active(); tab.URL != "https://example.com/" || tab.Error != "" {
		t.Fatalf("after the blank page's late failure the tab shows %q, error %q", tab.URL, tab.Error)
	}
	m.HandleNavigationFinished(id, 2, "https://example.com/")
	if tab := m.Active(); tab.URL != "https://example.com/" {
		t.Fatalf("the newer navigation's commit shows %q", tab.URL)
	}
}

// A navigation that shows nothing instead, as one that becomes a download or is refused on
// its way, ends as a failure with none named, at the page still shown: the address goes back
// to that page, so a restore loads it and not the download, no error shows, and the page's
// title and icon come back.
func TestANavigationThatBecomesADownloadLeavesThePageShown(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://example.com/")
	m.HandleNavigationFinished(id, 1, "https://example.com/")
	m.HandleTitleChanged(id, "Example")
	m.HandleNavigationStarting(id, 2, "https://example.com/report.pdf")
	m.HandleNavigationFailed(id, 2, "https://example.com/", "", "")
	if tab := m.Active(); tab.URL != "https://example.com/" || tab.Error != "" || tab.Loading || tab.Title != "Example" {
		t.Fatalf("after the download the tab shows %q, %q, error %q, loading %v", tab.URL, tab.Title, tab.Error, tab.Loading)
	}
}

// Each window has its own tabs, its own active tab and its own recent order; commands act
// on the window in front, and a tab a page opens goes in its opener's window.
func TestWindowsKeepTheirOwnTabs(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	a, b := m.Create(1), m.Create(1)
	m.AddWindow(2)
	if m.Front() != 2 || m.ActiveID() != 0 {
		t.Fatalf("a new window is in front, with no tabs: front %v active %v", m.Front(), m.ActiveID())
	}
	c := m.Create(2)
	if m.WindowOf(c) != 2 || !slices.Equal(ids(m.AllIn(2)), []engine.TabID{c}) || !slices.Equal(ids(m.AllIn(1)), []engine.TabID{a, b}) {
		t.Fatalf("window 1 %v, window 2 %v", ids(m.AllIn(1)), ids(m.AllIn(2)))
	}
	if m.ActiveIn(1) != b || m.ActiveID() != c {
		t.Fatalf("active: window 1 %v, in front %v", m.ActiveIn(1), m.ActiveID())
	}

	// Next tab and Ctrl+Tab stay within the window in front.
	m.ActivateNext(false)
	m.CycleRecent(false)
	if m.ActiveID() != c || m.ActiveIn(1) != b {
		t.Fatalf("a window of one tab cycles to itself: %v, window 1 %v", m.ActiveID(), m.ActiveIn(1))
	}
	m.Focus(1)
	m.ActivateNext(false)
	if m.Front() != 1 || m.ActiveID() != a || m.ActiveIn(2) != c {
		t.Fatalf("after window 1 came to the front: front %v active %v, window 2 %v", m.Front(), m.ActiveID(), m.ActiveIn(2))
	}

	// A page in window 2 opens a tab: it goes in window 2, though window 1 is in front.
	m.HandleTabOpened(c, 9, "https://p.test/", "", true, true)
	if m.WindowOf(9) != 2 || m.ActiveIn(2) != 9 || m.ActiveID() != a {
		t.Fatalf("opened tab in window %v, window 2 active %v, in front %v", m.WindowOf(9), m.ActiveIn(2), m.ActiveID())
	}
	// One no page opened goes in the window in front.
	m.HandleTabOpened(0, 10, "https://q.test/", "", true, true)
	if m.WindowOf(10) != 1 {
		t.Fatalf("tab with no opener in window %v", m.WindowOf(10))
	}

	// Closing window 2's last tab empties window 2 only.
	var emptied []engine.WindowID
	m.OnEmpty(func(w engine.WindowID) { emptied = append(emptied, w) })
	m.Close(9)
	m.Close(c)
	if !slices.Equal(emptied, []engine.WindowID{2}) || len(m.AllIn(1)) != 3 {
		t.Fatalf("emptied %v, window 1 %v", emptied, ids(m.AllIn(1)))
	}
}

// Removing a window closes its tabs, and the window used before it is in front again.
func TestRemovingAWindowClosesItsTabs(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	a := m.Create(1)
	m.AddWindow(2)
	b, c := m.Create(2), m.Create(2)
	m.RemoveWindow(2)
	if m.Front() != 1 || m.ActiveID() != a || !slices.Equal(m.Windows(), []engine.WindowID{1}) {
		t.Fatalf("front %v active %v windows %v", m.Front(), m.ActiveID(), m.Windows())
	}
	if !slices.Equal(e.closed, []engine.TabID{b, c}) || len(m.All()) != 1 || m.WindowOf(b) != 0 {
		t.Fatalf("closed %v, all %v", e.closed, ids(m.All()))
	}
}

// A tab moves to a place in another window's list, keeps its id and is active there; the
// window it left goes on as if it had closed there, and one left empty is emptied, by a
// move.
func TestMovingATabBetweenWindows(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	a, b := m.Create(1), m.Create(1)
	m.AddWindow(2)
	c := m.Create(2)
	var emptied []engine.WindowID
	m.OnEmpty(func(w engine.WindowID) { emptied = append(emptied, w) })

	m.Move(b, 2, 0)
	if m.WindowOf(b) != 2 || !slices.Equal(ids(m.AllIn(2)), []engine.TabID{b, c}) || m.ActiveIn(2) != b {
		t.Fatalf("window 2 %v active %v", ids(m.AllIn(2)), m.ActiveIn(2))
	}
	if !slices.Equal(ids(m.AllIn(1)), []engine.TabID{a}) || m.ActiveIn(1) != a || len(e.closed) != 0 {
		t.Fatalf("window 1 %v active %v, closed %v", ids(m.AllIn(1)), m.ActiveIn(1), e.closed)
	}
	m.Move(a, 2, 2)
	if !slices.Equal(ids(m.AllIn(2)), []engine.TabID{b, c, a}) || !slices.Equal(emptied, []engine.WindowID{1}) || len(e.closed) != 0 {
		t.Fatalf("window 2 %v, emptied %v, closed %v", ids(m.AllIn(2)), emptied, e.closed)
	}
}

// A tab is in the workspace it was made in for its life: a new one, one a page opened, a
// copy, and one moved to another window.
func TestATabKeepsItsWorkspace(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	plain := m.CreateIn(1, "")
	work := m.CreateIn(1, "0a1b2c3d")
	m.HandleTabOpened(work, 9, "https://p.test/", "0a1b2c3d", true, true)
	m.Duplicate()
	workspace := func(id engine.TabID) string { t, _ := m.Get(id); return t.Workspace }
	got := []string{workspace(plain), workspace(work), workspace(9), workspace(m.ActiveID())}
	if !slices.Equal(got, []string{"", "0a1b2c3d", "0a1b2c3d", "0a1b2c3d"}) || m.ActiveID() == 9 {
		t.Fatalf("workspaces %q, the copy %v", got, m.ActiveID())
	}
	m.AddWindow(2)
	m.Move(work, 2, 0)
	if m.WindowOf(work) != 2 || workspace(work) != "0a1b2c3d" || m.AllIn(2)[0].Workspace != "0a1b2c3d" {
		t.Fatalf("after the move: window %v, %+v", m.WindowOf(work), m.AllIn(2))
	}
}

// New Tab opens in the workspace of its window's active tab, and in the first one in a
// window with no tab.
func TestANewTabTakesTheActiveTabsWorkspace(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	workspace := func(id engine.TabID) string { t, _ := m.Get(id); return t.Workspace }
	first := m.Create(1)
	main := m.CreateIn(1, "")
	fromMain := m.Create(1)
	m.Activate(first)
	fromFirst := m.Create(1)
	m.AddWindow(2)
	inNewWindow := m.Create(2)
	got := []string{workspace(first), workspace(main), workspace(fromMain), workspace(fromFirst), workspace(inNewWindow)}
	if !slices.Equal(got, []string{work, "", "", work, work}) {
		t.Fatalf("workspaces %q", got)
	}
}

// A URL opened with no tab to take a workspace from, as a link from another app is, opens
// in the first workspace, whichever tab is active.
func TestAURLOpensInTheFirstWorkspace(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	m.CreateIn(1, "")
	id := m.OpenIn("https://p.test/", true)
	if tab, _ := m.Get(id); tab.Workspace != work || e.in[id] != work || tab.URL != "https://p.test/" {
		t.Fatalf("the tab is %+v, in %q in the engine", tab, e.in[id])
	}
}

// Closing the active tab to the recent one makes the tab used before it active, not its
// neighbour; a plain close keeps the neighbour.
func TestClosingToTheRecentTab(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a, b, c := m.Create(1), m.Create(1), m.Create(1)
	m.Activate(a)
	m.Activate(c)
	// c was opened last, a used before it; b is c's neighbour.
	m.CloseToRecent(c)
	if m.ActiveIn(1) != a {
		t.Fatalf("active %d, want the tab used before, %d", m.ActiveIn(1), a)
	}
	m.Activate(b)
	m.Close(b)
	if got := ids(m.AllIn(1)); !slices.Equal(got, []engine.TabID{a}) || m.ActiveIn(1) != a {
		t.Fatalf("tabs %v, active %d", got, m.ActiveIn(1))
	}
	m.CloseToRecent(a)
	if len(m.AllIn(1)) != 0 || m.ActiveIn(1) != 0 {
		t.Fatalf("tabs %v, active %d", ids(m.AllIn(1)), m.ActiveIn(1))
	}
}

// A person's close asks a page with a beforeunload handler first: its tab stays until the
// engine says it may go, so "Leave site?" can keep it, and then closes as asked, to the
// recent tab. A page with no handler closes at once. Closing went straight to CloseTab,
// and the page never asked.
func TestAPersonsCloseAsksThePageFirst(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	a, b, c := m.Create(1), m.Create(1), m.Create(1)
	e.unload = []engine.TabID{c}
	m.Activate(a)
	m.Activate(c)
	m.AskToClose(c, true)
	if !slices.Equal(e.asked, []engine.TabID{c}) || len(e.closed) != 0 || len(m.AllIn(1)) != 3 {
		t.Fatalf("asked %v, closed %v, tabs %v: the tab went before its page answered", e.asked, e.closed, ids(m.AllIn(1)))
	}
	// The person stays: nothing comes, and a second close asks again.
	m.AskToClose(c, true)
	if len(e.asked) != 2 || len(m.AllIn(1)) != 3 {
		t.Fatalf("asked %v, tabs %v", e.asked, ids(m.AllIn(1)))
	}
	m.HandleCloseRequested(c)
	if got := ids(m.AllIn(1)); !slices.Equal(got, []engine.TabID{a, b}) || m.ActiveIn(1) != a || !slices.Equal(e.closed, []engine.TabID{c}) {
		t.Fatalf("tabs %v, active %d, closed %v: want %d's close, to the tab used before", got, m.ActiveIn(1), e.closed, c)
	}
	m.AskToClose(b, false)
	if got := ids(m.AllIn(1)); !slices.Equal(got, []engine.TabID{a}) || len(e.asked) != 2 {
		t.Fatalf("a tab with no handler: tabs %v, asked %v", got, e.asked)
	}
}

// A tab behind another whose page asks comes to the front. Let go, the tab the person was in is
// active again, and not its neighbour; kept, it stays in front, and closed later it is as any.
func TestATabThatAsksComesToTheFront(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	page := func(u string) engine.TabID { return m.Add(1, "", u, true) }
	a, b, c, d := page("https://a.test/"), page("https://b.test/"), page("https://c.test/"), page("https://d.test/")
	e.unload = []engine.TabID{b, c}
	m.AskToClose(b, false)
	m.ShowAsking(b)
	if m.ActiveIn(1) != b {
		t.Fatalf("tab %d is active, want %d, whose page asks", m.ActiveIn(1), b)
	}
	m.HandleCloseRequested(b)
	if m.ActiveIn(1) != d {
		t.Fatalf("let go, tab %d is active, want %d, where the person was", m.ActiveIn(1), d)
	}
	m.AskToClose(c, false)
	m.ShowAsking(c)
	if m.ActiveIn(1) != c {
		t.Fatalf("kept, tab %d is active, want %d", m.ActiveIn(1), c)
	}
	m.Activate(a)
	m.Activate(c)
	m.AskToClose(c, false)
	m.ShowAsking(c)
	m.HandleCloseRequested(c)
	if m.ActiveIn(1) != d {
		t.Fatalf("closed in front, tab %d is active, want its neighbour %d", m.ActiveIn(1), d)
	}
}

func TestPageOf(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	for in, want := range map[string]string{
		"chrome://settings/":            "settings",
		"chrome://settings/keyboard":    "settings",
		"chrome://shell/pbshell/":       "",
		"chrome://picker/":              "",
		"https://settings/":             "",
		"https://example.com/settings/": "",
		"about:blank":                   "",
	} {
		if got := m.PageOf(in); got != want {
			t.Errorf("PageOf(%q) = %q, want %q", in, got, want)
		}
	}
}

// Opening one of our pages opens a tab of ours beside the active tab and shows it; opening
// it again goes to that one, and another window gets its own.
func TestOurPageOpensBesideTheActiveTab(t *testing.T) {
	e := &loads{}
	m := oneWindow(e)
	a, b := m.CreateIn(1, ""), m.Create(1)
	m.Activate(a)
	s := m.OpenPage(1, "settings")
	tab, _ := m.Get(s)
	if !slices.Equal(ids(m.AllIn(1)), []engine.TabID{a, s, b}) || m.ActiveID() != s || !slices.Equal(e.ours, []engine.TabID{s}) {
		t.Fatalf("order %v, active %v, made in our context %v", ids(m.AllIn(1)), m.ActiveID(), e.ours)
	}
	if tab.Page != "settings" || tab.URL != "chrome://settings/" || e.urls[len(e.urls)-1] != "chrome://settings/" || tab.Workspace != "" {
		t.Fatalf("the tab is %+v, the last load %q", tab, e.urls[len(e.urls)-1])
	}
	m.Activate(b)
	if again := m.OpenPage(1, "settings"); again != s || m.ActiveID() != s || len(m.AllIn(1)) != 3 || len(e.ours) != 1 {
		t.Fatalf("opened again: %v, active %v, tabs %v", again, m.ActiveID(), ids(m.AllIn(1)))
	}
	m.AddWindow(2)
	if other := m.OpenPage(2, "settings"); other == s || m.WindowOf(other) != 2 || len(e.ours) != 2 {
		t.Fatalf("in window 2: %v, in window %v", other, m.WindowOf(other))
	}
}

// One of our tabs is in the workspace of the tab it was opened from: New Tab from it goes
// there, and it goes to another as it is, whatever storage the two have. The count is of the
// tabs a delete closes, so it isn't in it.
func TestOurTabIsInAWorkspaceAsAnyTab(t *testing.T) {
	e := &loads{}
	m := New(e, &list{work, ""}, &pinList{})
	m.AddWindow(1)
	m.CreateIn(1, "")
	s := m.OpenPage(1, "settings")
	workspace := func(id engine.TabID) string { t, _ := m.Get(id); return t.Workspace }
	if c := m.CountByWorkspace(); c[""] != 1 || c[work] != 0 {
		t.Fatalf("the counts are %v", c)
	}
	if fromIt := m.Create(1); workspace(fromIt) != "" {
		t.Fatalf("from our tab, in %q", workspace(fromIt))
	}
	m.Activate(s)
	if m.Reopens(s, work) {
		t.Fatal("our tab would open again in the other workspace")
	}
	m.ToWorkspace(s, work)
	if tab, ok := m.Get(s); !ok || tab.Workspace != work || tab.Page != "settings" {
		t.Fatalf("moved: %+v, there %v", tab, ok)
	}
	m.Activate(s)
	if fromIt := m.Create(1); workspace(fromIt) != work {
		t.Fatalf("from our tab once moved, in %q", workspace(fromIt))
	}
}

// One of our tabs joins groups as any tab does: it can lead one, a new tab beside it joins
// its group, and so does a link it opens.
func TestOurTabJoinsGroups(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a := m.CreateIn(1, work)
	s := m.OpenPage(1, "settings")
	b := m.CreateIn(1, work)
	g := m.CreateGroup([]engine.TabID{s, a}, "", "")
	m.AddToGroup(b, g)
	if got := m.GroupTabs(g); !slices.Equal(got, []engine.TabID{s, a, b}) {
		t.Fatalf("the group has %v", got)
	}
	beside := m.CreateWith(s, "", true)
	link := m.OpenBeside(s, "https://a.test/")
	for _, id := range []engine.TabID{beside, link} {
		if tab, _ := m.Get(id); tab.Group != g || tab.Workspace != work {
			t.Fatalf("opened from ours: %+v", tab)
		}
	}
	// Alone, a new tab beside it makes a group of the two.
	m.leaveGroup(s)
	two := m.CreateWith(s, "", true)
	if tab, _ := m.Get(s); tab.Group == "" || !slices.Equal(m.GroupTabs(tab.Group), []engine.TabID{s, two}) {
		t.Fatalf("a new tab beside ours in no group: %+v", m.GroupsIn(1))
	}
}

// Opening one of our pages goes to the tab open for it, and nothing keeps there from being
// more: a copy, and one moved to a window that has its page, are tabs as any.
func TestOurPageCanHaveManyTabs(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	web := m.CreateIn(1, "")
	s := m.OpenPage(1, "settings")
	m.Duplicate()
	copied := m.Active()
	if copied.ID == s || copied.Page != "settings" || copied.URL != "chrome://settings/" || len(m.AllIn(1)) != 3 {
		t.Fatalf("a duplicate of ours: %+v of tabs %v", copied, ids(m.AllIn(1)))
	}
	// The one in front, if it is one, and else the first.
	if got := m.OpenPage(1, "settings"); got != copied.ID {
		t.Fatalf("opened from the copy, went to %v", got)
	}
	m.Activate(web)
	if got := m.OpenPage(1, "settings"); got != s || len(m.AllIn(1)) != 3 {
		t.Fatalf("opened from a site, went to %v of %v", got, ids(m.AllIn(1)))
	}
	// Another workspace has its own.
	m.CreateIn(1, work)
	if got, _ := m.Get(m.OpenPage(1, "settings")); got.ID == s || got.ID == copied.ID || got.Workspace != work {
		t.Fatalf("opened in another workspace: %+v", got)
	}
	m.AddWindow(2)
	m.CreateIn(2, "")
	there := m.OpenPage(2, "settings")
	m.Move(s, 2, 0)
	if m.WindowOf(s) != 2 || m.ActiveIn(2) != s || m.WindowOf(there) != 2 || len(m.AllIn(2)) != 3 {
		t.Fatalf("moved where its page is: in window %v, window 2 %v active %v", m.WindowOf(s), ids(m.AllIn(2)), m.ActiveIn(2))
	}
	m.Close(copied.ID)
	if tab, ok := m.Get(s); !ok || tab.Page != "settings" {
		t.Fatalf("closing one took the other: %+v", tab)
	}
}

// Closing tabs counts one of ours as any: with the last site gone the window stays on ours,
// and only the last tab of all, ours or not, empties it for it to close.
func TestClosingTheLastTabCountsOurTab(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	var emptied []engine.WindowID
	m.OnEmpty(func(w engine.WindowID) { emptied = append(emptied, w) })
	web := m.CreateIn(1, "")
	s := m.OpenPage(1, "settings")
	m.CreateGroup([]engine.TabID{web, s}, "", "")
	m.Activate(web)
	m.Close(web)
	if m.ActiveID() != s || len(emptied) != 0 {
		t.Fatalf("the last site closed: active %v, emptied %v", m.ActiveID(), emptied)
	}
	m.Close(s)
	if !slices.Equal(emptied, []engine.WindowID{1}) || len(m.GroupsIn(1)) != 0 {
		t.Fatalf("ours, the last tab, closed: emptied %v, groups %+v", emptied, m.GroupsIn(1))
	}
}

// The one navigation rule. A tab of ours goes on to our pages, without the web's gates; any
// other address, however its navigation started, goes nowhere there and opens in a new
// web tab beside it, in the workspace it was opened from. A web tab asked for one of our
// pages stays as it was, and the window's tab of that page shows.
func TestOurPagesNavigateInPlaceAndAnythingElseOpensBeside(t *testing.T) {
	e := &loads{}
	m := oneWindow(e)
	m.AddGate(func(string) bool { return false })
	web := m.CreateIn(1, "")
	ours := m.OpenPage(1, "settings")
	last := m.Create(1)
	m.Activate(ours)

	if got := m.HandleNavigationStarting(ours, 1, "chrome://settings/keyboard"); got != engine.NavigationProceed {
		t.Fatalf("to our page: %v", got)
	}
	if tab, _ := m.Get(ours); tab.URL != "chrome://settings/keyboard" || tab.Blocked {
		t.Fatalf("our tab after its page: %+v", tab)
	}

	m.HandleNavigationFinished(ours, 1, "chrome://settings/")
	before := len(e.urls)
	if got := m.HandleNavigationStarting(ours, 2, "https://a.test/"); got != engine.NavigationElsewhere {
		t.Fatalf("to the web: %v", got)
	}
	opened := m.Active()
	if !slices.Equal(ids(m.AllIn(1)), []engine.TabID{web, ours, opened.ID, last}) || opened.Page != "" || opened.Workspace != "" ||
		opened.URL != "https://a.test/" || !slices.Equal(e.urls[before:], []string{"https://a.test/"}) {
		t.Fatalf("order %v, opened %+v, loads %v", ids(m.AllIn(1)), opened, e.urls[before:])
	}
	if tab, _ := m.Get(ours); tab.URL != "chrome://settings/" {
		t.Fatalf("our tab went with it: %+v", tab)
	}

	m.Activate(web)
	if got := m.HandleNavigationStarting(web, 3, "chrome://settings/"); got != engine.NavigationElsewhere || m.ActiveID() != ours || len(e.ours) != 1 {
		t.Fatalf("a web tab to our page: %v, active %v, ours made %v", got, m.ActiveID(), e.ours)
	}
	if tab, _ := m.Get(web); tab.URL != "" {
		t.Fatalf("the web tab went with it: %+v", tab)
	}
}

// An address of one of our pages asked for in a new tab shows the window's tab of it, and
// opens no web tab for it.
func TestOpeningOurAddressShowsOurTab(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	m.CreateIn(1, "")
	id := m.OpenIn("chrome://settings/", true)
	if tab, _ := m.Get(id); tab.Page != "settings" || len(m.AllIn(1)) != 2 || len(e.in) != 1 {
		t.Fatalf("opened %+v; tabs %v", tab, ids(m.AllIn(1)))
	}
}

func TestATabSaysHowItsPageReachedIt(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	changes := 0
	m.OnChanged(func(Tab) { changes++ })
	m.HandleConnectionChanged(id, engine.Connection{State: engine.ConnectionInsecure, Reason: "not-encrypted"})
	if tab, _ := m.Get(id); tab.Connection != "insecure" || !strings.Contains(tab.ConnectionNote, "isn't encrypted") {
		t.Fatalf("insecure: %+v", tab)
	}
	m.HandleConnectionChanged(id, engine.Connection{State: engine.ConnectionInsecure, Reason: "not-encrypted"})
	m.HandleConnectionChanged(id, engine.Connection{State: engine.ConnectionSecure})
	if tab, _ := m.Get(id); tab.Connection != "secure" || tab.ConnectionNote != "" || changes != 2 {
		t.Fatalf("secure: %+v after %d changes", tab, changes)
	}
}

// A load asked for under Typed makes the navigation it starts typed when it commits, after a
// redirect too, at whatever address it ends; another load, or a navigation the page starts
// first, is not typed, and only the one commit is.
func TestTypedNavigations(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	var typed []string
	m.OnNavigationFinished(func(t Tab) {
		if t.Typed {
			typed = append(typed, t.URL)
		}
	})
	nav := int64(0)
	visit := func(urls ...string) {
		nav++
		for _, u := range urls {
			m.HandleNavigationStarting(id, nav, u)
		}
		m.HandleNavigationFinished(id, nav, urls[len(urls)-1])
	}
	m.Typed(func() { m.Load(id, "https://git.test") })
	visit("https://git.test", "https://git.test/")
	visit("https://git.test/a")
	m.Load(id, "https://b.test/")
	visit("https://b.test/")
	m.Typed(func() { m.Load(id, "https://c.test/") })
	m.Load(id, "https://d.test/")
	visit("https://d.test/")
	m.Typed(func() { m.Navigate(1, "e.test") })
	visit("https://e.test")
	if strings.Join(typed, " ") != "https://git.test/ https://e.test" {
		t.Fatalf("typed = %v", typed)
	}
}

// Tabs restored in a Batch tell the list's subscribers once, at its end, with all of them
// there: a session of 200 tabs told each subscriber 200 times, each looking at every tab.
func TestABatchTellsTheListOnce(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	told, seen := 0, 0
	m.OnListChanged(func() { told, seen = told+1, len(m.All()) })
	before := len(m.All())
	m.Batch(func() {
		for i := range 50 {
			m.Restore(1, "", fmt.Sprintf("https://site%d.test/", i), "", i == 0)
		}
		m.Batch(func() { m.Restore(1, "", "https://inner.test/", "", false) })
	})
	if told != 1 || seen != before+51 {
		t.Fatalf("told %d times, last with %d tabs; want once, with %d", told, seen, before+51)
	}
	m.Batch(func() {})
	if told != 1 {
		t.Fatalf("a batch that changed nothing told the list")
	}
	m.Restore(1, "", "https://after.test/", "", false)
	if told != 2 {
		t.Fatalf("a tab after the batch told %d times in all, want 2", told)
	}
}

// A tap in the address field and Enter, the address unchanged, reloads the page: loaded as a
// new address, a page with a #part only scrolled there. Another address still loads.
func TestEnterOnTheSameAddressReloads(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://a.test/doc#part")
	m.HandleNavigationFinished(id, 1, "https://a.test/doc#part")
	m.Navigate(1, "https://a.test/doc#part")
	if e.reloads != 1 || len(e.loads) != 0 {
		t.Fatalf("the same address: %d reloads, loads %v; want a reload alone", e.reloads, e.loads)
	}
	m.Navigate(1, "https://a.test/doc")
	if e.reloads != 1 || strings.Join(e.loads, " ") != "https://a.test/doc" {
		t.Fatalf("another address: %d reloads, loads %v; want it loaded", e.reloads, e.loads)
	}
}

// A page can open a tab as the app quits after its last window closed: with no window to
// take it, it goes.
func TestATabOpenedWithNoWindowLeftGoes(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	a := m.Create(1)
	m.RemoveWindow(1)
	m.HandleTabOpened(a, 7, "https://b.test/", "", true, true)
	if len(m.All()) != 0 || m.WindowOf(7) != 0 {
		t.Fatalf("all %v", ids(m.All()))
	}
}

// A new tab opens at the end of the list its shell has New Tab at (NewTabsFirst): last, or
// first after the pinned tabs, in whichever workspace. What isn't New Tab's stays as it was:
// a link's goes after the tab it came from, a restored one and a copy last.
func TestANewTabOpensAtNewTabsEnd(t *testing.T) {
	m := withPins()
	a, b, pin := m.Create(1), m.CreateIn(1, work), m.Create(1)
	m.Bind(pin, "p1")
	if got := order(m, 1); !slices.Equal(got, []engine.TabID{pin, a, b}) {
		t.Fatalf("with New Tab after the tabs: %v", got)
	}
	m.NewTabsFirst(1, true)
	c := m.Create(1)
	d := m.CreateIn(1, work)
	e := m.NewTab(1, "", "https://e.test/", false)
	if got := order(m, 1); !slices.Equal(got, []engine.TabID{pin, e, d, c, a, b}) || m.ActiveIn(1) != d {
		t.Fatalf("with New Tab before them: %v, active %d", got, m.ActiveIn(1))
	}
	link := m.OpenFrom(d, "https://link.test/", work, true)
	back := m.Restore(1, "", "https://back.test/", "Back", false)
	m.Duplicate()
	copied := m.ActiveIn(1)
	if got := order(m, 1); !slices.Equal(got, []engine.TabID{pin, e, d, link, c, a, b, back, copied}) {
		t.Fatalf("a link's, a restored one and a copy: %v", got)
	}
	// Another window's shell says for itself, and this one may change its mind.
	x, y := m.Create(2), m.Create(2)
	m.NewTabsFirst(1, false)
	z := m.Create(1)
	if got := order(m, 1); got[len(got)-1] != z || !slices.Equal(order(m, 2), []engine.TabID{x, y}) {
		t.Fatalf("window 1 %v, window 2 %v", got, order(m, 2))
	}
}

// With one workspace, Main, whose id is "", and no pins.
func TestANewTabOpensFirstWithMainAlone(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	m.NewTabsFirst(1, true)
	a, b := m.Create(1), m.Create(1)
	if got := order(m, 1); !slices.Equal(got, []engine.TabID{b, a}) || m.ActiveIn(1) != b {
		t.Fatalf("order %v, active %d", got, m.ActiveIn(1))
	}
}

// An address another app hands over has no page it came from: it opens at New Tab's end, out
// of the group of the tab in front, several in the order given with the last one shown. An
// extension's (OpenIn) goes last.
func TestAnAddressFromAnotherAppOpensAtNewTabsEnd(t *testing.T) {
	for _, first := range []bool{false, true} {
		m := withPins()
		pin, a, b := m.Create(1), m.CreateIn(1, ""), m.CreateIn(1, "")
		m.Bind(pin, "p1")
		m.NewTabsFirst(1, first)
		m.Open("https://x.test/")
		x := m.ActiveIn(1)
		m.Open("https://y.test/", "https://z.test/")
		z := m.ActiveIn(1)
		y := z - 1
		want := []engine.TabID{pin, a, b, x, y, z}
		if first {
			want = []engine.TabID{pin, y, z, x, a, b}
		}
		if got := order(m, 1); !slices.Equal(got, want) {
			t.Fatalf("first=%v: %v, want %v", first, got, want)
		}
		if ext := m.OpenIn("https://ext.test/", false); order(m, 1)[6] != ext {
			t.Fatalf("first=%v: an extension's tab: %v", first, order(m, 1))
		}
	}
	// With a group's tab in front it joins no group, at either end; on a phone it does.
	for _, c := range []struct {
		first, phone bool
		at           int
	}{{true, false, 0}, {false, false, 2}, {false, true, 2}} {
		m := oneWindow(&fakeEngine{})
		m.SetPhone(func() bool { return c.phone })
		m.NewTabsFirst(1, c.first)
		a, b := m.CreateIn(1, m.workspaces.First()), m.CreateIn(1, m.workspaces.First())
		g := m.CreateGroup([]engine.TabID{a, b}, "", "")
		m.Activate(a)
		m.Open("https://x.test/")
		if x, _ := m.Get(m.ActiveIn(1)); g == "" || (x.Group == g) != c.phone || order(m, 1)[c.at] != x.ID {
			t.Fatalf("%+v, from a group's tab: %+v, order %v", c, x, order(m, 1))
		}
	}
}

// A link that starts the app opens before its shell has said where New Tab is: it goes there
// once the shell has, and stays put when the shell, or another later, says otherwise.
func TestALinkThatStartsTheAppGoesToNewTabsEndOnceTheShellSays(t *testing.T) {
	start := func() (*Manager, engine.TabID, engine.TabID, []engine.TabID) {
		m := oneWindow(&fakeEngine{})
		a, b := m.Add(1, "", "https://a.test/", true), m.Add(1, "", "https://b.test/", true)
		m.Open("https://x.test/", "https://y.test/")
		y := m.ActiveIn(1)
		m.NewTabsFirst(1, false) // the shell loaded
		return m, a, b, []engine.TabID{y - 1, y}
	}
	m, a, b, xy := start()
	m.NewTabsFirst(1, true)
	if got := order(m, 1); !slices.Equal(got, []engine.TabID{xy[0], xy[1], a, b}) {
		t.Fatalf("New Tab on top: %v", got)
	}
	// Said at the end, or not at all by a shell another follows: nothing moves later.
	for _, more := range []int{1, 2} {
		m, a, b, xy = start()
		for range more {
			m.NewTabsFirst(1, false)
		}
		m.NewTabsFirst(1, true)
		if got := order(m, 1); !slices.Equal(got, []engine.TabID{a, b, xy[0], xy[1]}) {
			t.Fatalf("New Tab at the end, then moved: %v", got)
		}
	}
}

// Closing the active tab stays in its workspace while that has another tab in the window,
// whatever lies between them in the list; with none left there, one in another window or not,
// the next tab in any takes over.
func TestClosingATabStaysInItsWorkspace(t *testing.T) {
	m := withPins()
	page := func(w engine.WindowID, workspace string) engine.TabID {
		return m.Add(w, workspace, "https://p.test/", true)
	}
	pin := page(1, "")
	m.Bind(pin, "p1")
	w1, a, w2, b, w3 := page(1, work), page(1, ""), page(1, work), page(1, ""), page(1, work)
	page(2, "")
	for _, c := range []struct {
		what        string
		close, want engine.TabID
	}{
		{"the pinned tab", pin, a},
		{"its right one is past another workspace's", a, b},
		{"the last in the list", w3, w2},
		{"the workspace's last tab here, with one in window 2", b, w2},
		{"and one from the end", w2, w1},
	} {
		// Gone to from another tab, as one just opened goes back to the tab before it.
		m.Activate(w1)
		m.Activate(c.close)
		m.Close(c.close)
		if m.ActiveIn(1) != c.want {
			t.Fatalf("%s: closed %d, active %d, want %d", c.what, c.close, m.ActiveIn(1), c.want)
		}
	}
}

// Next is what people see: in a folder its own order, wherever its tabs are in the window's,
// then what is after the folder. Closing a whole folder goes to what is after it too.
func TestClosingATabFollowsTheOrderAFolderShows(t *testing.T) {
	m := withPins()
	page := func(workspace string) engine.TabID { return m.Add(1, workspace, "https://p.test/", true) }
	a, b, w, c, d, e := page(""), page(""), page(work), page(""), page(""), page("")
	g := m.CreateGroup([]engine.TabID{a, b}, "", "")
	// Added by hand, d is in the folder and still far down the window's list: a b d | c e.
	m.AddToGroup(d, g)
	closing := func(what string, id, want engine.TabID) {
		t.Helper()
		m.Activate(w)
		m.Activate(id)
		m.Close(id)
		if m.ActiveIn(1) != want {
			t.Fatalf("%s: active %d, want %d", what, m.ActiveIn(1), want)
		}
	}
	closing("inside the folder", b, d)
	closing("the folder's last", d, c)
	b = page("")
	m.AddToGroup(b, g)
	m.Activate(e)
	m.Activate(a)
	m.CloseGroup(g)
	if m.ActiveIn(1) != c || len(m.AllIn(1)) != 3 {
		t.Fatalf("the whole folder: active %d of %v, want %d", m.ActiveIn(1), order(m, 1), c)
	}
}

// A link's tab goes right after the tab it came from, several in the order they were opened,
// with what those opened between them; one that came between ends the run.
func TestALinksTabGoesAfterTheTabItCameFrom(t *testing.T) {
	for _, first := range []bool{false, true} {
		m := oneWindow(&fakeEngine{})
		a, b, c := m.Create(1), m.Create(1), m.Create(1)
		m.NewTabsFirst(1, first)
		x := m.OpenFrom(a, "https://x.test/", "", false)
		y := m.OpenFrom(a, "https://y.test/", "", false)
		inX := m.OpenFrom(x, "https://in-x.test/", "", false)
		z := m.OpenFrom(a, "https://z.test/", "", true)
		if got := order(m, 1); !slices.Equal(got, []engine.TabID{a, x, inX, y, z, b, c}) || m.ActiveIn(1) != z {
			t.Fatalf("first=%v: %v, active %d", first, got, m.ActiveIn(1))
		}
		// Moved away, y ends the run after x and what it opened.
		m.Reorder(y, 6)
		m.Reorder(z, 6)
		if last := m.OpenFrom(a, "https://last.test/", "", false); order(m, 1)[3] != last {
			t.Fatalf("after two were moved: %v, want %d fourth", order(m, 1), last)
		}
		// An extension's isn't a link's: last.
		if other := m.OpenIn("https://other.test/", true); order(m, 1)[len(m.AllIn(1))-1] != other {
			t.Fatalf("an extension's: %v", order(m, 1))
		}
	}
}

// From a pinned tab it goes first after the pinned ones, several in order; into another
// workspace, after the tab too, with no page there as its opener.
func TestALinksTabFromAPinnedTabAndIntoAWorkspace(t *testing.T) {
	m := withPins()
	a, p1, p2 := m.Create(1), m.Create(1), m.Create(1)
	m.Bind(p1, "p1")
	m.Bind(p2, "p2")
	x := m.OpenFrom(p1, "https://x.test/", "", false)
	y := m.OpenFrom(p1, "https://y.test/", "", false)
	if got := order(m, 1); !slices.Equal(got, []engine.TabID{p1, p2, x, y, a}) {
		t.Fatalf("from a pinned tab: %v", got)
	}
	w := m.OpenIntoWorkspace(x, "https://w.test/", work)
	if got := order(m, 1); !slices.Equal(got, []engine.TabID{p1, p2, x, w, y, a}) {
		t.Fatalf("into a workspace: %v", got)
	}
	if got, _ := m.Get(w); got.Workspace != work || got.opener != 0 {
		t.Fatalf("the workspace's tab is %+v", got)
	}
}

// Closing a tab New Tab or a link made goes back to the tab that was active before it, unless
// another was since; then, and for any other tab, its neighbour is next.
func TestClosingANewTabGoesBackToTheTabBefore(t *testing.T) {
	for _, first := range []bool{false, true} {
		m := oneWindow(&fakeEngine{})
		page := func(u string) engine.TabID { return m.Add(1, "", u, true) }
		a, b, c, d := page("https://a.test/"), page("https://b.test/"), page("https://c.test/"), page("https://d.test/")
		m.NewTabsFirst(1, first)
		back := func(what string, id, want engine.TabID) {
			t.Helper()
			if m.ActiveIn(1) != id {
				t.Fatalf("first=%v, %s: active %d, want the new tab %d", first, what, m.ActiveIn(1), id)
			}
			m.Close(id)
			if m.ActiveIn(1) != want {
				t.Fatalf("first=%v, %s closed: active %d, want %d", first, what, m.ActiveIn(1), want)
			}
		}
		m.Activate(b)
		back("New Tab", m.Create(1), b)
		back("New Tab with an address", m.NewTab(1, "", "https://n.test/", true), b)
		back("a link in front", m.OpenFrom(b, "https://l.test/", "", true), b)
		m.Open("https://mail.test/")
		back("another app's address", m.ActiveIn(1), b)
		m.Open("https://one.test/", "https://two.test/")
		two := m.ActiveIn(1)
		back("the last of two", two, two-1)
		m.Close(two - 1)
		m.Activate(b)
		// Opened behind, then gone to from another tab: back to that one.
		l := m.OpenFrom(b, "https://l.test/", "", false)
		m.Activate(d)
		m.Activate(l)
		back("a link opened behind", l, d)
		// Another tab since: the neighbour, as any tab.
		m.Activate(b)
		n := m.NewTab(1, "", "https://n.test/", true)
		m.Reorder(n, 1)
		m.Activate(d)
		m.Activate(n)
		back("one gone from and back to", n, b)
		m.Activate(d)
		m.Activate(b)
		back("an old tab", b, c)
		// An empty new tab gone back to is a new tab again.
		e := m.Create(1)
		m.Activate(a)
		m.Activate(d)
		m.Activate(e)
		back("an empty tab gone back to", e, d)
	}
}

// A phone's lists are their own: a link's tab goes last, and closing takes the neighbour.
func TestAPhoneKeepsItsOwnOrder(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	m.SetPhone(func() bool { return true })
	a, b, c := m.Create(1), m.Create(1), m.Create(1)
	m.Activate(a)
	x := m.OpenFrom(a, "https://x.test/", "", true)
	if got := order(m, 1); !slices.Equal(got, []engine.TabID{a, b, c, x}) {
		t.Fatalf("order %v", got)
	}
	m.Close(x)
	if m.ActiveIn(1) != c {
		t.Fatalf("active %d, want the neighbour %d", m.ActiveIn(1), c)
	}
}
