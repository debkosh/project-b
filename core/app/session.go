package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"

	"projectb/commands"
	"projectb/engine"
	"projectb/prefs"
	"projectb/session"
	"projectb/settings"
	"projectb/tabs"
	"projectb/timeline"
	"projectb/window"
)

// The profile's windows and tabs, kept as they change and opened again at the next start,
// and the tabs and windows the person closed, to bring back (docs/daily-driver.md).

// restore opens the windows and tabs the last run kept, the first in window first, and
// says whether it did: at every start when the On start setting says continue, and after
// a crash whatever it says. Each window's active tab loads now; the others once first
// shown.
//
// A start that opened only an app's window leaves them in the session, and so does closing
// the last browser window while an app's is open: the next browser window does this then.
func (a *App) restore(e engine.Engine, first engine.WindowID) bool {
	last := a.Session.Last()
	crashed := a.Crash.Last() != "" && !a.browserShown
	a.browserShown = true
	if !crashed && a.Prefs.Start() != prefs.StartContinue || len(last.Windows) == 0 {
		timeline.Infof("session: nothing to restore")
		return false
	}
	tabs := 0
	for _, sw := range last.Windows {
		tabs += len(sw.Tabs)
	}
	timeline.Infof("session: restoring %s and %s from %s", count(len(last.Windows), "window"), count(tabs, "tab"), filepath.Join(a.dir, "session.json"))
	// The tabs' subscribers hear of them all once, not once a tab.
	a.Tabs.Batch(func() {
		for i, sw := range last.Windows {
			w := first
			if i > 0 {
				w = a.openWindow()
			}
			a.openSessionWindow(e, w, sw)
		}
	})
	// The window that was in front comes to the front again.
	e.Post(func() { a.Window.Request(first, engine.WindowFront) })
	return true
}

// keptClosed takes what was closed in the last run, which comes back into the windows there
// are now.
func (a *App) keptClosed() {
	a.closed = a.Session.Last().Closed
	for i := range a.closed {
		a.closed[i].In = 0
	}
}

// openSessionWindow puts a kept window's tabs and groups in window w, where it was on
// screen. Its active tab loads now; the others once first shown.
func (a *App) openSessionWindow(e engine.Engine, w engine.WindowID, sw session.Window) {
	if b := sw.Bounds; b.W > 0 && b.H > 0 {
		// Once the app has started and listens to the engine.
		e.Post(func() { e.SetWindowBounds(w, b) })
	}
	ids := make([]engine.TabID, 0, len(sw.Tabs))
	for j, st := range sw.Tabs {
		ids = append(ids, a.restoreTab(w, st, j == sw.Active))
	}
	if len(ids) == 0 {
		a.Tabs.Create(w)
		return
	}
	for _, g := range sw.Groups {
		var members []engine.TabID
		for j, st := range sw.Tabs {
			if st.Group == g.ID {
				members = append(members, ids[j])
			}
		}
		if len(members) == 0 {
			continue
		}
		id := a.Tabs.CreateGroup(members, g.Name, g.Color)
		if g.Collapsed {
			collapsed := true
			a.Tabs.EditGroup(id, nil, nil, &collapsed)
		}
	}
	for _, n := range sw.Splits {
		if root := splitOf(n, ids); root != nil {
			a.Tabs.RestoreSplit(w, root)
		}
	}
	a.Tabs.Activate(ids[min(max(sw.Active, 0), len(ids)-1)])
}

// restoreTab opens a kept tab at the end of window w, in its workspace, or the first when
// that one is gone; it loads now when load.
func (a *App) restoreTab(w engine.WindowID, st session.Tab, load bool) engine.TabID {
	ws := st.Workspace
	if !a.knownWorkspace(ws) {
		ws = a.Workspaces.First()
	}
	if st.URL == "" {
		return a.Tabs.Add(w, ws, "", false)
	}
	id := a.Tabs.Restore(w, ws, st.URL, st.Title, load)
	if st.Name != "" {
		a.Tabs.Rename(id, st.Name)
	}
	return id
}

func (a *App) knownWorkspace(id string) bool {
	for _, ws := range a.Workspaces.List() {
		if ws.ID == id {
			return true
		}
	}
	return false
}

// keepSession writes the profile's windows and tabs whenever they change: a tab's
// address, title or place, a group, a window's frame; and keeps what the person closes.
func (a *App) keepSession(e engine.Engine) {
	// A change comes in a burst (a close moves the active tab and changes the list): one
	// save after the burst, in the main loop's next turn.
	pending := false
	later := func() {
		if pending {
			return
		}
		pending = true
		e.Post(func() {
			pending = false
			a.saveSession()
		})
	}
	a.Tabs.OnListChanged(later)
	a.Tabs.OnChanged(func(tabs.Tab) { later() })
	a.Window.OnEvent(func(ev window.Event) {
		if ev.Kind == window.BoundsChanged {
			later()
		}
	})
	a.Tabs.OnClosedAt(func(t tabs.Tab, w engine.WindowID, index int) {
		if a.quitting || !t.Web() || !slices.Contains(a.Tabs.BrowserWindows(), w) {
			return
		}
		st := sessionTab(t)
		a.keepClosed(session.Closed{Tab: &st, In: int64(w), Index: index})
	})
}

// windowClosing keeps a window the person closed, before its tabs go with it. One that
// closes because the app quits is the session's, not closed, and so is the last browser
// window while an installed app's is open.
func (a *App) windowClosing(w engine.WindowID) {
	if a.quitting || a.Tabs.AppIn(w) != "" || len(a.Tabs.BrowserWindows()) <= 1 {
		return
	}
	if sw := a.sessionWindow(w); len(sw.Tabs) > 0 {
		a.keepClosed(session.Closed{Window: &sw})
	}
}

// keepClosed adds what was closed to Recently Closed. The change to the tab list that
// follows every close saves the session, after the burst, and builds the menu again, so
// neither is done here a second time.
func (a *App) keepClosed(c session.Closed) {
	a.closed = append([]session.Closed{c}, a.closed...)
	if len(a.closed) > session.ClosedLimit {
		a.closed = a.closed[:session.ClosedLimit]
	}
}

// reopen brings back the closed tab or window at i, newest first: a tab into its window at
// its place, or the window in front when its own is gone, active and loading; a window
// where it was.
func (a *App) reopen(e engine.Engine, i int) {
	if i < 0 || i >= len(a.closed) {
		return
	}
	c := a.closed[i]
	a.closed = append(a.closed[:i:i], a.closed[i+1:]...)
	if c.Window != nil {
		a.openSessionWindow(e, a.anotherWindow(e), *c.Window)
		a.saveSession()
		a.refreshMenu()
		return
	}
	w := engine.WindowID(c.In)
	if !a.windowOpen(w) {
		w = a.browserWindow(e, true)
	}
	id := a.restoreTab(w, *c.Tab, true)
	a.Tabs.Reorder(id, c.Index)
	a.Tabs.Activate(id)
	a.saveSession()
	a.refreshMenu()
}

// forgetClosed takes the newest closed tab at url out of Recently Closed.
func (a *App) forgetClosed(url string) {
	for i, x := range a.closed {
		if x.Tab != nil && x.Tab.URL == url {
			a.closed = append(a.closed[:i:i], a.closed[i+1:]...)
			a.saveSession()
			a.refreshMenu()
			return
		}
	}
}

func (a *App) windowOpen(w engine.WindowID) bool {
	for _, x := range a.Tabs.Windows() {
		if x == w {
			return true
		}
	}
	return false
}

// closedList is the History menu's Recently Closed: each closed tab by its title, each
// window by its number of tabs, newest first.
func (a *App) closedList(e engine.Engine) commands.List {
	return commands.List{
		ID: "recentlyClosed",
		Items: func() []commands.ListItem {
			var items []commands.ListItem
			for i, c := range a.closed {
				title := ""
				if c.Window != nil {
					title = fmt.Sprintf("%d tabs", len(c.Window.Tabs))
					if len(c.Window.Tabs) == 1 {
						title = "1 tab"
					}
				} else {
					title = cmp.Or(c.Tab.Name, c.Tab.Title, c.Tab.URL)
				}
				items = append(items, commands.ListItem{Key: strconv.Itoa(i), Title: title})
			}
			return items
		},
		Choose: func(key string) {
			if i, err := strconv.Atoi(key); err == nil {
				a.reopen(e, i)
			}
		},
	}
}

// startSettingsPart gives the settings page the On start setting and takes its changes.
func (a *App) startSettingsPart() settings.Part {
	return settings.Part{
		Snapshot: func(into map[string]any) { into["start"] = a.Prefs.Start() },
		Handle: func(_ engine.TabID, t string, msg []byte) bool {
			if t != "setStart" {
				return false
			}
			var c struct {
				Text string `json:"text"`
			}
			json.Unmarshal(msg, &c)
			a.Prefs.SetStart(c.Text)
			a.Settings.Send(map[string]any{"t": "start", "start": a.Prefs.Start()})
			return true
		},
	}
}

// saveSession keeps the windows as they are now, and what was closed. Closing the last
// window keeps what was there before, for the next start, and so does quitting.
func (a *App) saveSession() {
	windows := a.Tabs.BrowserWindows()
	if a.quitting || len(windows) == 0 {
		return
	}
	s := session.Session{Closed: a.closed}
	for _, w := range windows {
		s.Windows = append(s.Windows, a.sessionWindow(w))
	}
	a.Session.Save(s)
}

// sessionWindow is window w as the session keeps it.
func (a *App) sessionWindow(w engine.WindowID) session.Window {
	sw := session.Window{Bounds: a.Window.Bounds(w), Tabs: []session.Tab{}}
	active := a.Tabs.ActiveIn(w)
	at := map[engine.TabID]int{}
	for _, t := range a.Tabs.AllIn(w) {
		// Our own pages, such as settings, aren't kept, nor is a document.
		if !t.Web() {
			continue
		}
		if t.ID == active {
			sw.Active = len(sw.Tabs)
		}
		at[t.ID] = len(sw.Tabs)
		sw.Tabs = append(sw.Tabs, sessionTab(t))
	}
	for _, g := range a.Tabs.GroupsIn(w) {
		sw.Groups = append(sw.Groups, session.Group{ID: g.ID, Name: g.Name, Color: g.Color, Collapsed: g.Collapsed})
	}
	for _, s := range a.Tabs.SplitsIn(w) {
		if n := sessionNode(s.Root, at); n != nil && len(n.Parts) > 0 {
			sw.Splits = append(sw.Splits, n)
		}
	}
	return sw
}

// sessionNode is a split's tree as the session keeps it, its tabs by their index, at, without
// those that aren't kept, our pages: a row or a column left with one part is that part, and
// nil is one left with none.
func sessionNode(n *tabs.Node, at map[engine.TabID]int) *session.Node {
	i, kept := at[n.Tab]
	if len(n.Parts) == 0 && !kept {
		return nil
	}
	if len(n.Parts) == 0 {
		return &session.Node{Tab: i}
	}
	out := &session.Node{Dir: string(n.Dir)}
	for j, p := range n.Parts {
		if q := sessionNode(p, at); q != nil {
			out.Parts, out.Sizes = append(out.Parts, q), append(out.Sizes, n.Sizes[j])
		}
	}
	switch len(out.Parts) {
	case 0:
		return nil
	case 1:
		return out.Parts[0]
	}
	return out
}

// splitOf is a kept split's tree with its tabs by the ids they have now, or nil for one that
// makes no sense, as a file changed by hand can hold.
func splitOf(n *session.Node, ids []engine.TabID) *tabs.Node {
	if len(n.Parts) == 0 {
		if n.Tab < 0 || n.Tab >= len(ids) {
			return nil
		}
		return &tabs.Node{Tab: ids[n.Tab]}
	}
	dir := tabs.Dir(n.Dir)
	if len(n.Parts) < 2 || len(n.Sizes) != len(n.Parts) || dir != tabs.Row && dir != tabs.Column {
		return nil
	}
	out := &tabs.Node{Dir: dir, Sizes: n.Sizes}
	for i, p := range n.Parts {
		q := splitOf(p, ids)
		if q == nil || !(n.Sizes[i] > 0) {
			return nil
		}
		out.Parts = append(out.Parts, q)
	}
	return out
}

func sessionTab(t tabs.Tab) session.Tab {
	return session.Tab{URL: t.URL, Title: t.Title, Name: t.Name, Workspace: t.Workspace, Group: t.Group}
}
