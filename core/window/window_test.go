package window

import (
	"reflect"
	"testing"

	"projectb/engine"
	"projectb/tones"
)

// recorder is an engine that keeps what the window manager told it.
type recorder struct {
	engine.Engine
	layouts  []engine.WindowLayout
	to       []engine.WindowID // The window each layout went to.
	created  []engine.WindowID // Each window made, and the one it was put near.
	requests []engine.WindowRequest
	pages    []engine.Page // Each page a window was given after it was made.
}

func (r *recorder) CreateWindow(w, near engine.WindowID, page engine.Page, l engine.WindowLayout) {
	r.created = append(r.created, w, near)
	r.SetWindowLayout(w, l)
}
func (r *recorder) SetWindowLayout(w engine.WindowID, l engine.WindowLayout) {
	r.layouts = append(r.layouts, l)
	r.to = append(r.to, w)
}
func (r *recorder) RequestWindow(w engine.WindowID, q engine.WindowRequest) {
	r.requests = append(r.requests, q)
}
func (r *recorder) SetWindowPage(w engine.WindowID, page engine.Page) {
	r.pages = append(r.pages, page)
}
func (r *recorder) last() engine.WindowLayout { return r.layouts[len(r.layouts)-1] }

// one is a manager with window 1 open.
func one(e *recorder) *Manager {
	m := New(e, engine.ShellPage("pbshell"), "#4f9e9e", engine.ThemeSystem, func() engine.WindowID { return 1 })
	m.Open(1, 0)
	return m
}

var (
	mac    = engine.Rect{X: 9, Y: 9, W: 60, H: 14}
	report = ShellLayout{
		Shell: []engine.Rect{{X: 0, Y: 0, W: 1100, H: 48}, {X: 0, Y: 48, W: 220, H: 652}},
		Drag:  []engine.Rect{{X: 80, Y: 4, W: 40, H: 40}, {X: 900, Y: 4, W: 196, H: 40}},
		Tabs:  []engine.VisibleTab{{Tab: 1, Rect: engine.Rect{X: 224, Y: 48, W: 872, H: 648}}},
		ViewW: 1100,
		ViewH: 700,
	}
)

func TestTheFirstLayoutCarriesTheFrameColourAndNoBand(t *testing.T) {
	e := &recorder{}
	one(e)
	if len(e.layouts) != 1 || e.last().FrameColor != tones.Neutral(false)["--frame"] || e.last().FrameWidth != 0 || len(e.last().Regions) != 0 {
		t.Fatalf("layouts %+v", e.layouts)
	}
}

// The band is the shell's: the window draws the width its shell asks for, none when it
// asks for none, and keeps it while a shell that crashed or was switched loads again.
func TestTheShellChoosesTheBand(t *testing.T) {
	e := &recorder{}
	m := one(e)
	banded := report
	banded.Frame = 4
	m.HandleShellLayout(1, banded)
	if e.last().FrameWidth != 4 {
		t.Fatalf("asked for 4: %+v", e.last())
	}
	m.HandleShellCrashed(1)
	if e.last().FrameWidth != 4 || len(e.last().Regions) != 0 {
		t.Fatalf("after a crash: %+v", e.last())
	}
	m.HandleShellLayout(1, report)
	if e.last().FrameWidth != 0 {
		t.Fatalf("asked for none: %+v", e.last())
	}
}

func TestWhatEachPointDoes(t *testing.T) {
	e := &recorder{}
	m := one(e)
	m.HandleWindowChanged(1, engine.WindowState{W: 1100, H: 700, Controls: mac, CornerRadius: 26})
	m.HandleShellLayout(1, report)
	l := e.last()
	if !reflect.DeepEqual(l.Tabs, report.Tabs) || l.ViewW != 1100 || l.ViewH != 700 {
		t.Fatalf("layout %+v", l)
	}
	for _, c := range []struct {
		x, y float64
		want engine.Area
	}{
		{100, 20, engine.AreaDrag},   // The empty space after the window buttons, over the shell's top row.
		{1000, 20, engine.AreaDrag},  // The empty right end of the top row.
		{300, 20, engine.AreaShell},  // A control in the top row.
		{100, 600, engine.AreaShell}, // The sidebar, which never drags.
		{600, 300, engine.AreaPage},  // The page.
	} {
		if got := l.At(c.x, c.y); got != c.want {
			t.Errorf("At(%v, %v) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

// The shell decides which tabs show and where; the layout carries every one of them, so
// a shell that shows two tabs side by side gets both.
func TestTheLayoutCarriesEveryVisibleTab(t *testing.T) {
	e := &recorder{}
	m := one(e)
	split := report
	split.Tabs = []engine.VisibleTab{
		{Tab: 1, Rect: engine.Rect{X: 224, Y: 48, W: 436, H: 648}},
		{Tab: 2, Rect: engine.Rect{X: 660, Y: 48, W: 436, H: 648}},
	}
	m.HandleShellLayout(1, split)
	if !reflect.DeepEqual(e.last().Tabs, split.Tabs) {
		t.Fatalf("tabs %+v", e.last().Tabs)
	}
	m.HandleShellLayout(1, report)
	if !reflect.DeepEqual(e.last().Tabs, report.Tabs) {
		t.Fatalf("back to one tab: %+v", e.last().Tabs)
	}
}

func TestFullScreenSendsNoDragAreas(t *testing.T) {
	e := &recorder{}
	m := one(e)
	m.HandleShellLayout(1, report)
	m.HandleWindowChanged(1, engine.WindowState{W: 1440, H: 900, FullScreen: true})
	if got := e.last().At(100, 20); got != engine.AreaShell {
		t.Fatalf("in full screen the top row's empty space is %v", got)
	}
	for _, g := range e.last().Regions {
		if g.Area == engine.AreaDrag {
			t.Fatalf("a drag area in full screen: %+v", e.last().Regions)
		}
	}
	m.HandleWindowChanged(1, engine.WindowState{W: 1100, H: 700, Controls: mac, CornerRadius: 26})
	if got := e.last().At(100, 20); got != engine.AreaDrag {
		t.Fatalf("back from full screen the top row's empty space is %v", got)
	}
}

// A bar of controls that drags: its controls come first and are the shell's, then the bar
// drags wherever it has none, then the rest of the shell; in full screen nothing drags and
// the bar is the shell's like the rest.
func TestTheControlsInADragBarComeFirst(t *testing.T) {
	e := &recorder{}
	m := one(e)
	m.HandleWindowChanged(1, engine.WindowState{W: 1100, H: 700, Controls: mac, CornerRadius: 26})
	bar := engine.Rect{X: 0, Y: 0, W: 1100, H: 48}
	field := engine.Rect{X: 300, Y: 8, W: 500, H: 32}
	button := engine.Rect{X: 1050, Y: 10, W: 28, H: 28}
	m.HandleShellLayout(1, ShellLayout{
		Shell:    []engine.Rect{bar, {X: 0, Y: 48, W: 220, H: 652}},
		Controls: []engine.Rect{field, button},
		Drag:     []engine.Rect{bar},
		ViewW:    1100,
		ViewH:    700,
	})
	l := e.last()
	want := []engine.Region{{Rect: field, Area: engine.AreaShell}, {Rect: button, Area: engine.AreaShell}, {Rect: bar, Area: engine.AreaDrag},
		{Rect: bar, Area: engine.AreaShell}, {Rect: engine.Rect{X: 0, Y: 48, W: 220, H: 652}, Area: engine.AreaShell}}
	if !reflect.DeepEqual(l.Regions, want) {
		t.Fatalf("regions %+v", l.Regions)
	}
	for _, c := range []struct {
		x, y float64
		want engine.Area
	}{
		{400, 20, engine.AreaShell},  // The field.
		{1060, 20, engine.AreaShell}, // A button.
		{900, 20, engine.AreaDrag},   // The gap between them.
		{100, 20, engine.AreaDrag},   // The bar's empty start.
		{100, 600, engine.AreaShell}, // The sidebar.
		{600, 300, engine.AreaPage},  // The page.
	} {
		if got := l.At(c.x, c.y); got != c.want {
			t.Errorf("At(%v, %v) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
	m.HandleWindowChanged(1, engine.WindowState{W: 1100, H: 700, FullScreen: true})
	l = e.last()
	for _, g := range l.Regions {
		if g.Area == engine.AreaDrag {
			t.Fatalf("a drag area in full screen: %+v", l.Regions)
		}
	}
	if l.At(900, 20) != engine.AreaShell || l.At(400, 20) != engine.AreaShell {
		t.Fatalf("in full screen the gap is %v and the field %v", l.At(900, 20), l.At(400, 20))
	}
	m.HandleShellCrashed(1)
	if len(e.last().Regions) != 0 {
		t.Fatalf("after a crash the controls are still claimed: %+v", e.last().Regions)
	}
}

// Android's navigation bar goes on from the shell's bar over it, while the shell says so.
func TestTheShellChoosesTheFoot(t *testing.T) {
	e := &recorder{}
	m := one(e)
	footed := report
	m.HandleShellLayout(1, footed)
	footed.Foot = "#e1c8b9"
	m.HandleShellLayout(1, footed)
	if e.last().FootColor != "#e1c8b9" {
		t.Fatalf("asked for a colour: %+v", e.last())
	}
	m.HandleShellCrashed(1)
	if e.last().FootColor != "" {
		t.Fatalf("after a crash: %+v", e.last())
	}
}

func TestAnUnchangedLayoutIsNotSentTwice(t *testing.T) {
	e := &recorder{}
	m := one(e)
	m.HandleShellLayout(1, report)
	m.HandleShellLayout(1, report)
	// A resize changes the window's size, but not what the shell last reported.
	m.HandleWindowChanged(1, engine.WindowState{W: 1101, H: 700, Controls: mac, CornerRadius: 26})
	m.HandleWindowChanged(1, engine.WindowState{W: 1102, H: 700, Controls: mac, CornerRadius: 26})
	m.SetColor("#4f9e9e")
	if len(e.layouts) != 2 {
		t.Fatalf("sent %d layouts: %+v", len(e.layouts), e.layouts)
	}
}

// The windows are our grey whatever the accent, so a new one sends them nothing.
func TestTheAccentTellsSubscribersAndLeavesTheWindow(t *testing.T) {
	e := &recorder{}
	m := one(e)
	m.HandleShellLayout(1, report)
	sent := len(e.layouts)
	var got []string
	m.OnColorChanged(func(c string) { got = append(got, c) })
	m.SetColor("#3470d0")
	m.SetColor("#3470d0")
	if len(e.layouts) != sent || m.Color() != "#3470d0" || !reflect.DeepEqual(got, []string{"#3470d0"}) {
		t.Fatalf("window %+v, manager %v, changes %v", e.last(), m.Color(), got)
	}
}

func TestControlsChangeOnlyWhenDifferent(t *testing.T) {
	m := one(&recorder{})
	var got []engine.Rect
	var radii []float64
	m.OnControlsChanged(func(_ engine.WindowID, r engine.Rect, radius float64) {
		got = append(got, r)
		radii = append(radii, radius)
	})
	m.HandleWindowChanged(1, engine.WindowState{W: 1100, H: 700, Controls: mac, CornerRadius: 26})
	m.HandleWindowChanged(1, engine.WindowState{W: 1200, H: 700, Controls: mac, CornerRadius: 26})
	m.HandleWindowChanged(1, engine.WindowState{W: 1440, H: 900, FullScreen: true})
	if !reflect.DeepEqual(got, []engine.Rect{mac, {}}) || !reflect.DeepEqual(radii, []float64{26, 0}) {
		t.Fatalf("got %v radii %v", got, radii)
	}
	if m.Controls(1) != (engine.Rect{}) || m.CornerRadius(1) != 0 {
		t.Fatalf("controls = %v radius = %v", m.Controls(1), m.CornerRadius(1))
	}
}

func TestAShellCrashGivesThePageEveryPress(t *testing.T) {
	e := &recorder{}
	m := one(e)
	m.HandleShellLayout(1, report)
	m.HandleShellCrashed(1)
	if l := e.last(); len(l.Regions) != 0 || !reflect.DeepEqual(l.Tabs, report.Tabs) || l.At(300, 20) != engine.AreaPage {
		t.Fatalf("after the crash %+v", l)
	}
	// The reloaded shell reports the same layout as before, and it goes out again.
	m.HandleShellLayout(1, report)
	if got := e.last().At(300, 20); got != engine.AreaShell {
		t.Fatalf("the reloaded shell's control is %v", got)
	}
}

func TestRequestsGoToTheEngine(t *testing.T) {
	e := &recorder{}
	m := one(e)
	m.Request(1, engine.WindowFullScreen)
	m.Request(1, engine.WindowZoom)
	m.Request(1, engine.WindowMinimise)
	m.Request(1, engine.WindowClose)
	want := []engine.WindowRequest{engine.WindowFullScreen, engine.WindowZoom, engine.WindowMinimise, engine.WindowClose}
	if !reflect.DeepEqual(e.requests, want) {
		t.Fatalf("requests %v", e.requests)
	}
}

// Each window has its own layout, made from its own shell's report and its own state; the
// theme is every window's.
func TestEachWindowHasItsOwnLayout(t *testing.T) {
	e := &recorder{}
	m := one(e)
	m.HandleShellLayout(1, report)
	m.Open(2, 1)
	m.HandleWindowChanged(2, engine.WindowState{W: 1440, H: 900, FullScreen: true})
	m.HandleShellLayout(2, ShellLayout{Shell: report.Shell, Drag: report.Drag, ViewW: 1440, ViewH: 900})
	if !reflect.DeepEqual(e.created, []engine.WindowID{1, 0, 2, 1}) {
		t.Fatalf("created %v", e.created)
	}
	if e.to[len(e.to)-1] != 2 || len(e.last().Tabs) != 0 || e.last().At(100, 20) != engine.AreaShell {
		t.Fatalf("window 2's layout %+v", e.last())
	}
	if m.FullScreen(1) || !m.FullScreen(2) || m.Windows()[0] != 1 || len(m.Windows()) != 2 {
		t.Fatalf("full screen %v %v, windows %v", m.FullScreen(1), m.FullScreen(2), m.Windows())
	}
	sent := len(e.layouts)
	m.SetTheme(engine.ThemeDark)
	if !reflect.DeepEqual(e.to[sent:], []engine.WindowID{1, 2}) {
		t.Fatalf("the theme went to %v", e.to[sent:])
	}
	m.Close(2)
	sent = len(e.layouts)
	m.SetTheme(engine.ThemeLight)
	if !reflect.DeepEqual(e.to[sent:], []engine.WindowID{1}) || !reflect.DeepEqual(m.Windows(), []engine.WindowID{1}) {
		t.Fatalf("after window 2 closed the theme went to %v", e.to[sent:])
	}
}

// Another manager reads each window's bounds, state and whether it is in front, and hears
// windows open and close.
func TestWhatAnotherManagerReadsAndHears(t *testing.T) {
	front := engine.WindowID(1)
	m := New(&recorder{}, engine.ShellPage("pbshell"), "#4f9e9e", engine.ThemeSystem, func() engine.WindowID { return front })
	var events []Event
	m.OnEvent(func(e Event) { events = append(events, e) })
	m.Open(1, 0)
	m.Open(2, 1)
	m.HandleWindowChanged(1, engine.WindowState{Bounds: engine.Rect{X: 80, Y: 60, W: 1280, H: 720}, Zoomed: true})
	m.HandleWindowChanged(2, engine.WindowState{Bounds: engine.Rect{X: 109, Y: 89, W: 1280, H: 720}, Minimised: true})
	front = 2
	m.HandleFrontChanged(2)
	m.HandleTabMoved(7, 1, 3, 2)
	m.Close(1)
	want := []Window{{ID: 2, Bounds: engine.Rect{X: 109, Y: 89, W: 1280, H: 720}, State: StateMinimised, Front: true}}
	if got := m.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("windows %+v", got)
	}
	wantEvents := []Event{{Kind: Opened, Window: 1}, {Kind: Opened, Window: 2}, {Kind: BoundsChanged, Window: 1},
		{Kind: BoundsChanged, Window: 2}, {Kind: FrontChanged, Window: 2},
		{Kind: TabMoved, Window: 2, Tab: 7, From: 1, FromIndex: 3}, {Kind: Closed, Window: 1}}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("events %+v", events)
	}
}

// Another page in every window drops what the old one claimed, and leaves the tabs where
// they were; a window opened after it gets the new page too.
func TestAnotherPageDropsWhatTheOldOneClaimed(t *testing.T) {
	e := &recorder{}
	m := one(e)
	m.HandleShellLayout(1, report)
	m.SetPage(engine.ShellPage("mnshell"))
	if l := e.last(); !reflect.DeepEqual(e.pages, []engine.Page{"shell/mnshell"}) || len(l.Regions) != 0 || !reflect.DeepEqual(l.Tabs, report.Tabs) {
		t.Fatalf("pages %v, layout %+v", e.pages, l)
	}
	if m.page != "shell/mnshell" {
		t.Fatalf("a new window gets %q", m.page)
	}
}

// The engine can report a window after Go has forgotten it, as when the app quits after
// its last window closed: every report, and every question, about it then goes quietly.
func TestReportsAboutAClosedWindowGo(t *testing.T) {
	e := &recorder{}
	m := one(e)
	m.Close(1)
	sent := len(e.layouts)
	m.HandleWindowChanged(1, engine.WindowState{Bounds: engine.Rect{W: 1280, H: 720}, Controls: mac, CornerRadius: 16})
	m.HandleShellLayout(1, report)
	m.HandleShellCrashed(1)
	if len(e.layouts) != sent || m.Controls(1) != (engine.Rect{}) || m.CornerRadius(1) != 0 || len(m.Windows()) != 0 {
		t.Fatalf("layouts %d after %d, controls %v, radius %v, windows %v", len(e.layouts), sent, m.Controls(1), m.CornerRadius(1), m.Windows())
	}
}

// Another manager reads which tabs' pages are on screen, whichever is active, and hears
// when that changes: not when they only move, and with none once the window closes.
func TestTheTabsAWindowShows(t *testing.T) {
	m := one(&recorder{})
	type change struct {
		w        engine.WindowID
		was, now []engine.TabID
	}
	var got []change
	m.OnShowing(func(w engine.WindowID, was, now []engine.TabID) { got = append(got, change{w, was, now}) })
	if s := m.Showing(1); len(s) != 0 {
		t.Fatalf("before its shell reports, it shows %v", s)
	}

	pane := func(tab engine.TabID, x float64) engine.VisibleTab {
		return engine.VisibleTab{Tab: tab, Rect: engine.Rect{X: x, W: 400, H: 600}}
	}
	m.HandleShellLayout(1, ShellLayout{Tabs: []engine.VisibleTab{pane(3, 0), pane(5, 400)}})
	m.HandleShellLayout(1, ShellLayout{Tabs: []engine.VisibleTab{pane(3, 0), pane(5, 500)}})
	if s := m.Showing(1); !reflect.DeepEqual(s, []engine.TabID{3, 5}) {
		t.Fatalf("a split shows %v", s)
	}
	m.HandleShellCrashed(1) // The pages stay where they were.
	m.HandleShellLayout(1, ShellLayout{Tabs: []engine.VisibleTab{pane(5, 0)}})
	m.Close(1)
	want := []change{
		{1, []engine.TabID{}, []engine.TabID{3, 5}},
		{1, []engine.TabID{3, 5}, []engine.TabID{5}},
		{1, []engine.TabID{5}, nil},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("heard %v, want %v", got, want)
	}
	if s := m.Showing(1); len(s) != 0 {
		t.Fatalf("closed, it shows %v", s)
	}
}
