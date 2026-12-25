// Package window owns how each native window behaves: which areas drag it, which belong
// to its shell, which tabs it shows and where, its frame, and requests to close, minimise, zoom or
// go full screen. It is the only manager that tells the engine about the windows.
package window

import (
	"maps"
	"slices"

	"projectb/engine"
	"projectb/timeline"
	"projectb/tones"
)

// ShellLayout is what the shell reports about itself: the rectangles that are its own,
// the bars and empty spaces in the top row that drag the window, the controls inside
// those that stay the shell's, the tabs it shows and where, the window size it measured
// against, and the band it wants around the window's edge.
type ShellLayout struct {
	Shell    []engine.Rect       `json:"shell"`
	Controls []engine.Rect       `json:"controls"`
	Drag     []engine.Rect       `json:"drag"`
	Tabs     []engine.VisibleTab `json:"tabs"`
	ViewW    float64             `json:"viewW"`
	ViewH    float64             `json:"viewH"`
	// Frame is the band's width in CSS pixels, 0 for none. The window draws it in the
	// frame colour over the shell and the pages, so a shell keeps its pages inside it.
	Frame float64 `json:"frame"`
	// Foot is the colour, "#rrggbb", that Android's navigation bar takes to go on from the bar
	// over it, "" for its own.
	Foot string `json:"foot"`
}

// Manager owns the windows.
type Manager struct {
	eng       engine.Engine
	page      engine.Page
	color     string
	app       *appColour
	theme     engine.Theme
	windows   map[engine.WindowID]*window
	onChanged []func(engine.WindowID, engine.Rect, float64)
	onColor   []func(string)
	onEvent   []func(Event)
	onShowing []func(w engine.WindowID, was, now []engine.TabID)
	onLayout  []func()
	// front says which window is in front, which the tabs manager keeps.
	front func() engine.WindowID
}

// appColour is the colour the windows' frames have while an installed app's page shows in
// Android's one window, "#rrggbb" or tones.None.
type appColour struct{ color string }

// window is what the manager keeps for one window: the shell's last report, the
// engine's last state, and the layout last sent.
type window struct {
	shell ShellLayout
	state engine.WindowState
	sent  engine.WindowLayout
	// own says the window's page is its own, and not the one that covers the others: an
	// installed app's window has one whichever shell the profile loads.
	own bool
}

// New returns a manager with no windows. Every window it opens is covered by page and
// has the accent, color, "#rrggbb", and the theme. front says which window is in
// front.
func New(eng engine.Engine, page engine.Page, color string, theme engine.Theme, front func() engine.WindowID) *Manager {
	return &Manager{eng: eng, page: page, color: color, theme: theme, windows: map[engine.WindowID]*window{}, front: front}
}

// Open makes window id, a little down and right of window near, or where a first window
// goes when near is 0. Its first layout carries the frame colour, and no band until its
// shell asks for one. The engine reports its state after it starts.
func (m *Manager) Open(id, near engine.WindowID) { m.open(id, near, m.page, false) }

// OpenOwn is Open for a window covered by a page of its own, which SetPage leaves there.
func (m *Manager) OpenOwn(id, near engine.WindowID, page engine.Page) { m.open(id, near, page, true) }

func (m *Manager) open(id, near engine.WindowID, page engine.Page, own bool) {
	w := &window{own: own}
	m.windows[id] = w
	w.sent = m.layout(w)
	m.eng.CreateWindow(id, near, page, w.sent)
	timeline.Infof("window %d: opened, loading %s", id, page)
	m.event(Event{Kind: Opened, Window: id})
}

// Close forgets a window that closed.
func (m *Manager) Close(id engine.WindowID) {
	was := m.Showing(id)
	delete(m.windows, id)
	timeline.Infof("window %d: closed", id)
	m.event(Event{Kind: Closed, Window: id})
	m.showingMaybeChanged(id, was)
}

// Windows returns the open windows, in the order they were opened.
func (m *Manager) Windows() []engine.WindowID {
	ids := slices.Collect(maps.Keys(m.windows))
	slices.Sort(ids)
	return ids
}

// layout is the one decision: the controls in the drag areas first, as they are the
// shell's, then the drag areas, then the rest of the shell's, and the pages under
// everything else. In full screen there is no window to move, so nothing drags.
func (m *Manager) layout(w *window) engine.WindowLayout {
	light, dark := tones.Neutral(false), tones.Neutral(true)
	l := engine.WindowLayout{
		ViewW:      w.shell.ViewW,
		ViewH:      w.shell.ViewH,
		Tabs:       w.shell.Tabs,
		FrameColor: light["--frame"],
		FrameDark:  dark["--frame"],
		PageColor:  light["--bar"],
		PageDark:   dark["--bar"],
		FrameWidth: w.shell.Frame,
		FootColor:  w.shell.Foot,
		Theme:      m.theme,
	}
	if m.app != nil {
		l.FrameBars = true
		l.FrameColor, l.FrameDark = m.app.color, m.app.color
		if m.app.color == tones.None {
			l.FrameColor, l.FrameDark = l.PageColor, l.PageDark
		}
	}
	for _, r := range w.shell.Controls {
		l.Regions = append(l.Regions, engine.Region{Rect: r, Area: engine.AreaShell})
	}
	if !w.state.FullScreen {
		for _, r := range w.shell.Drag {
			l.Regions = append(l.Regions, engine.Region{Rect: r, Area: engine.AreaDrag})
		}
	}
	for _, r := range w.shell.Shell {
		l.Regions = append(l.Regions, engine.Region{Rect: r, Area: engine.AreaShell})
	}
	return l
}

// update sends a window's layout when it differs from the last one sent.
func (m *Manager) update(id engine.WindowID) {
	w := m.windows[id]
	l := m.layout(w)
	if l.ViewW == w.sent.ViewW && l.ViewH == w.sent.ViewH && slices.Equal(l.Tabs, w.sent.Tabs) &&
		l.FrameColor == w.sent.FrameColor && l.FrameDark == w.sent.FrameDark && l.PageColor == w.sent.PageColor && l.PageDark == w.sent.PageDark && l.FrameWidth == w.sent.FrameWidth && l.FrameBars == w.sent.FrameBars && l.FootColor == w.sent.FootColor && l.Theme == w.sent.Theme &&
		slices.Equal(l.Regions, w.sent.Regions) {
		return
	}
	w.sent = l
	m.eng.SetWindowLayout(id, l)
}

// updateAll sends every window's layout that changed.
func (m *Manager) updateAll() {
	for _, id := range m.Windows() {
		m.update(id)
	}
}

// HandleShellLayout takes a window's shell's report. One for a window that has closed
// is too late and goes.
func (m *Manager) HandleShellLayout(id engine.WindowID, l ShellLayout) {
	w := m.windows[id]
	if w == nil {
		return
	}
	was := m.Showing(id)
	w.shell = l
	m.update(id)
	m.showingMaybeChanged(id, was)
	for _, f := range m.onLayout {
		f()
	}
}

// Covered is whether the shell draws over all of a page it shows, as a phone's does with its
// tab switcher, a sheet or a new tab: the page is still laid out, and nobody sees it.
func (m *Manager) Covered(id engine.WindowID, tab engine.TabID) bool {
	w := m.windows[id]
	if w == nil {
		return false
	}
	for _, v := range w.shell.Tabs {
		if v.Tab != tab {
			continue
		}
		return slices.ContainsFunc(w.shell.Shell, func(s engine.Rect) bool {
			// A shell measures each to a fraction of a point.
			return s.X < v.Rect.X+1 && s.Y < v.Rect.Y+1 && s.X+s.W > v.Rect.X+v.Rect.W-1 && s.Y+s.H > v.Rect.Y+v.Rect.H-1
		})
	}
	return false
}

// OnLayout subscribes to every layout a shell reports, after the engine was told: Covered may
// have changed.
func (m *Manager) OnLayout(f func()) { m.onLayout = append(m.onLayout, f) }

// Showing is the tabs whose pages are on screen in a window, as its shell last reported
// them, a split's or a terminal's panes each among them, whichever shell it is. The active
// tab isn't in it while its shell draws something in its page's place, a new tab for one.
// It is what the layout says: a minimised window keeps its tabs.
func (m *Manager) Showing(id engine.WindowID) []engine.TabID {
	w := m.windows[id]
	if w == nil {
		return nil
	}
	ids := make([]engine.TabID, 0, len(w.shell.Tabs))
	for _, v := range w.shell.Tabs {
		ids = append(ids, v.Tab)
	}
	return ids
}

// OnShowing subscribes to the tabs a window shows changing, with the ones it showed before
// and those it shows now, after the engine was told; pages that only moved are no change,
// and a window that closes shows none. A tab moved to another window leaves the one before
// the other shows it: tabs.Manager.WindowOf already gives the new window then.
func (m *Manager) OnShowing(f func(w engine.WindowID, was, now []engine.TabID)) {
	m.onShowing = append(m.onShowing, f)
}

func (m *Manager) showingMaybeChanged(id engine.WindowID, was []engine.TabID) {
	now := m.Showing(id)
	if slices.Equal(was, now) {
		return
	}
	for _, f := range m.onShowing {
		f(id, was, now)
	}
}

// HandleShellCrashed drops what the dead shell claimed, so the pages take every press
// until the reloaded shell reports again. The pages stay where they were, and the band
// as it was. A window that has closed has nothing to drop.
func (m *Manager) HandleShellCrashed(id engine.WindowID) {
	w := m.windows[id]
	if w == nil {
		return
	}
	w.shell.Shell = nil
	w.shell.Controls = nil
	w.shell.Drag = nil
	w.shell.Foot = ""
	m.update(id)
}

// SetPage covers every window with page from now on, in place of the one there, but those
// with a page of their own (OpenOwn). As after
// a crash, what the old one claimed goes, and the pages stay where they were until the new
// one reports.
func (m *Manager) SetPage(page engine.Page) {
	m.page = page
	timeline.Infof("windows: every window loads %s now", page)
	for _, id := range m.Windows() {
		if m.windows[id].own {
			continue
		}
		m.eng.SetWindowPage(id, page)
		m.HandleShellCrashed(id)
	}
}

// HandleWindowChanged takes the engine's report about a window. The engine can report a
// window after Go has forgotten it, as while the app quits after its last window closed:
// that report goes.
func (m *Manager) HandleWindowChanged(id engine.WindowID, s engine.WindowState) {
	w := m.windows[id]
	if w == nil {
		return
	}
	old := w.state
	w.state = s
	m.update(id)
	if s.Bounds != old.Bounds {
		m.event(Event{Kind: BoundsChanged, Window: id})
	}
	if s.Controls != old.Controls || s.CornerRadius != old.CornerRadius {
		for _, f := range m.onChanged {
			f(id, s.Controls, s.CornerRadius)
		}
	}
}

// Bounds is a window's frame on screen as the engine last reported it, y down from the
// top of the main screen; zero before it has.
func (m *Manager) Bounds(id engine.WindowID) engine.Rect {
	if w := m.windows[id]; w != nil {
		return w.state.Bounds
	}
	return engine.Rect{}
}

// FullScreen says whether a window is in full screen. No window, as after the last one
// closed, is not.
func (m *Manager) FullScreen(id engine.WindowID) bool {
	w := m.windows[id]
	return w != nil && w.state.FullScreen
}

// Request asks a window to close, minimise, zoom, or go in or out of full screen.
// The engine reports what came of it.
func (m *Manager) Request(id engine.WindowID, r engine.WindowRequest) { m.eng.RequestWindow(id, r) }

// Color is the accent the shells and our pages paint with, "#rrggbb", or tones.None. The
// windows themselves are neutral.
func (m *Manager) Color() string { return m.color }

// OnColorChanged subscribes to the accent changing.
func (m *Manager) OnColorChanged(f func(string)) { m.onColor = append(m.onColor, f) }

// SetColor changes the accent, and tells whoever subscribed.
func (m *Manager) SetColor(color string) {
	if color == m.color {
		return
	}
	m.color = color
	for _, f := range m.onColor {
		f(color)
	}
}

// ShowApp gives the frame, and with it Android's status and navigation bars, an installed app's
// colour while its page shows, or with tones.None the plain light or dark of a page with none.
// The shells and our pages keep the profile's.
func (m *Manager) ShowApp(color string) {
	m.app = &appColour{color}
	m.updateAll()
}

// LeaveApp gives the frame the profile's colour again.
func (m *Manager) LeaveApp() {
	m.app = nil
	m.updateAll()
}

// SetTheme draws the windows' own parts light, dark or as the system does.
func (m *Manager) SetTheme(t engine.Theme) {
	m.theme = t
	m.updateAll()
}

// Controls returns where a window's native controls are. Empty when there are none, or
// no window.
func (m *Manager) Controls(id engine.WindowID) engine.Rect {
	if w := m.windows[id]; w != nil {
		return w.state.Controls
	}
	return engine.Rect{}
}

// CornerRadius returns the radius the OS rounds a window's corners with, in CSS
// pixels. 0 when the corners are square, as in full screen, or there is no window.
func (m *Manager) CornerRadius(id engine.WindowID) float64 {
	if w := m.windows[id]; w != nil {
		return w.state.CornerRadius
	}
	return 0
}

// OnControlsChanged subscribes to a window's controls moving, appearing or disappearing,
// and to its corner radius changing.
func (m *Manager) OnControlsChanged(f func(engine.WindowID, engine.Rect, float64)) {
	m.onChanged = append(m.onChanged, f)
}
