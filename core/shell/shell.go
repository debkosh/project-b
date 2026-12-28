// Package shell is the contract with the shell, the page each window has: a snapshot of
// state when it starts, events when things change, commands from the user. Every message
// says which window's shell it is to or from. It owns nothing else.
package shell

import (
	"encoding/json"
	"slices"

	"projectb/crash"
	"projectb/engine"
	"projectb/prefs"
	"projectb/sites"
	"projectb/suggest"
	"projectb/tabs"
	"projectb/timeline"
	"projectb/tones"
	"projectb/update"
	"projectb/window"
)

// command is what the shell sends us.
type command struct {
	T    string          `json:"t"`
	Text string          `json:"text"`
	ID   int64           `json:"id"`
	Data json.RawMessage `json:"data"`
	// Typed says navigate's or newTab's text was typed in an address field and entered:
	// an address so reached is a typed one (docs/store.md), a search is not.
	Typed bool `json:"typed"`
	// Workspace is where newTab opens its tab, by the workspace's id. Without it the tab
	// opens in the workspace of the window's active tab.
	Workspace *string `json:"workspace"`
	// The tab groups' (tabs/groups.go): GroupWith is the tab newTab opens beside in its
	// group; Group a group's id; IDs the tabs createGroup groups; and what editGroup
	// changes, each only when sent.
	GroupWith engine.TabID   `json:"groupWith"`
	Group     string         `json:"group"`
	IDs       []engine.TabID `json:"ids"`
	Name      *string        `json:"name"`
	Color     *string        `json:"color"`
	Collapsed *bool          `json:"collapsed"`
	// The splits' (tabs/splits.go): SplitWith is the tab newTab opens its tab beside in a
	// split, With the tab splitTab puts one beside, and Side the side of it for both; Split a
	// split's id; and Root the tree sizeSplit takes the sizes of.
	SplitWith engine.TabID `json:"splitWith"`
	With      engine.TabID `json:"with"`
	Side      tabs.Side    `json:"side"`
	Split     string       `json:"split"`
	Root      *tabs.Node   `json:"root"`
	On        bool         `json:"on"`
	// Action is the action chosen on a tab's notice.
	Action string `json:"action"`
	// Background opens newTab's tab behind the active one, as a link opened in a new
	// tab is.
	Background bool `json:"background"`
	// Kinds are the kinds of row suggest's shell draws (package suggest); none is
	// history alone.
	Kinds []string `json:"kinds"`
	// Hosts are the sites siteTiles asks the letter tiles of.
	Hosts []string `json:"hosts"`
	// Rows is how many rows suggest's shell has room for, besides the actions; 0 is the
	// default for the text's length.
	Rows int `json:"rows"`
	// moveTab's: Index is the place the tab has in its window's order after the move, and
	// Window the window it moves into, this one when left out.
	Index  int             `json:"index"`
	Window engine.WindowID `json:"window"`
	// Value is what setPref sets the pref Name to.
	Value string `json:"value"`
	// Without, on ready, is what the shell does without: fields of the snapshot, each also
	// the t of the messages that update it, which it then never gets
	// (docs/bookmark-folders.md, "A folder at a time").
	Without []string `json:"without"`
	// Rect is where the control that asked for a share sheet is, to anchor it.
	Rect engine.Rect `json:"rect"`
	// Then is what closeTab makes active when it closes the active tab: "recent", the
	// tab used before it; anything else, its neighbour.
	Then string `json:"then"`
}

// requests are the names the shell uses for engine.WindowRequest.
var requests = map[string]engine.WindowRequest{
	"close":      engine.WindowClose,
	"minimise":   engine.WindowMinimise,
	"zoom":       engine.WindowZoom,
	"fullScreen": engine.WindowFullScreen,
}

// Manager connects the shell page to the managers.
type Manager struct {
	eng     engine.Engine
	tabs    *tabs.Manager
	suggest *suggest.Manager
	// onBack takes the back key first, when set.
	onBack func(w engine.WindowID) bool
	// onMenuOpened hears that a shell's menu opened in window w, when set.
	onMenuOpened func(w engine.WindowID)
	// onCrashDetails opens the last run's crash report in window w, when set.
	onCrashDetails func(w engine.WindowID)
	window         *window.Manager
	prefs          *prefs.Manager
	update         *update.Manager
	crash          *crash.Manager
	run            func(action string)
	keys           func() map[string]string
	os             string
	parts          []Part
	onCloseWindow  func(engine.WindowID)
	holdsKeyboard  func(engine.WindowID) bool
	// The windows whose shell page has said it's ready. Until then nothing reaches it:
	// its script isn't there to take a message, and the snapshot it asks for has it all,
	// a new window's first tab included.
	heard map[engine.WindowID]bool
	// without is what each window's shell said on ready it does without, and snapshotting
	// the window whose snapshot is being made, while it is.
	without      map[engine.WindowID]map[string]bool
	snapshotting engine.WindowID
	// The shell's own data, by window: the latest it saved, which Go never reads. It
	// outlives a shell that crashed and reloaded, and goes with the shell, the window, or
	// a reset to a template.
	data map[engine.WindowID]json.RawMessage
	// closing is the windows whose shell has something of its own open that Close Tab closes.
	closing map[engine.WindowID]bool
	// listed is the tabs each window's shell was last sent, by window. The tabs message
	// carries no favicons, a data URL each that it would send again on every change to
	// every window, so a tab new to a window's list is sent with its favicon on its own.
	listed map[engine.WindowID]map[engine.TabID]bool
	// Whether app.ready is marked: a shell first showed Go's state. Once a process.
	ready bool
	// moving is the span waiting for a shell's next layout report, or "".
	moving string
	// onKeyboard hears the soft keyboard coming up or going, when set.
	onKeyboard func(up bool)
}

// Part is what another manager adds to the shell's contract: its state in the snapshot,
// and commands of its own, from window w's shell. Handle says whether the command was
// one of its.
type Part struct {
	Snapshot func(into map[string]any)
	Handle   func(w engine.WindowID, t string, msg []byte) bool
}

// AddPart adds a part.
func (m *Manager) AddPart(p Part) { m.parts = append(m.parts, p) }

// New returns a manager. run runs an action by id, as a menu item would; keys says the key
// each action shows, on platform os, for the shell's hints.
func New(eng engine.Engine, t *tabs.Manager, s *suggest.Manager, w *window.Manager, p *prefs.Manager, u *update.Manager, c *crash.Manager, run func(action string), keys func() map[string]string, os string) *Manager {
	return &Manager{eng: eng, tabs: t, suggest: s, window: w, prefs: p, update: u, crash: c, run: run, keys: keys, os: os, heard: map[engine.WindowID]bool{}, without: map[engine.WindowID]map[string]bool{}, data: map[engine.WindowID]json.RawMessage{}, closing: map[engine.WindowID]bool{}, listed: map[engine.WindowID]map[engine.TabID]bool{}}
}

// OnCloseWindow names what a shell's own close button does.
func (m *Manager) OnCloseWindow(f func(engine.WindowID)) { m.onCloseWindow = f }

// HoldsKeyboard names when a window's shell keeps the keyboard from its page, as over a
// question of Go's.
func (m *Manager) HoldsKeyboard(f func(engine.WindowID) bool) { m.holdsKeyboard = f }

// Interaction runs what one thing the user asked for in window w does, as a span on the
// timeline: it begins here unless the shell began it at the click, and ends once w's
// shell has drawn the result.
func (m *Manager) Interaction(w engine.WindowID, name string, do func()) {
	timeline.Begin(name)
	timeline.Mark(name + ".go")
	do()
	timeline.Mark(name + ".done")
	m.send(w, map[string]any{"t": "paint", "span": name})
}

// typed runs load, typed when the command's text was typed and reads as an address.
func (m *Manager) typed(c command, load func()) {
	if c.Typed && tabs.LooksLikeAddress(c.Text) {
		m.tabs.Typed(load)
	} else {
		load()
	}
}

// CloseTab is Close Tab in window w: it closes the active tab, and with the last one the
// window. While the shell has something of its own open for Close Tab to close, the shell
// hears it instead.
func (m *Manager) CloseTab(w engine.WindowID) {
	if m.closing[w] {
		m.send(w, map[string]any{"t": "closeKey"})
		return
	}
	m.Interaction(w, "tab.close", func() { m.tabs.AskToClose(m.tabs.ActiveIn(w), false) })
}

// SwitchTabLayout is the interaction that moves the tabs. The page moves too, a step
// later: the shell measures where it now goes and Go places it. So this span ends once
// the shell has drawn after that.
func (m *Manager) SwitchTabLayout(layout string) {
	if layout == m.prefs.TabLayout() {
		return
	}
	timeline.Begin("tabs.layout")
	timeline.Mark("tabs.layout.go")
	m.moving = "tabs.layout"
	m.prefs.SetTabLayout(layout)
	timeline.Mark("tabs.layout.done")
}

// Handle takes one command from window w's shell.
func (m *Manager) Handle(w engine.WindowID, msg []byte) {
	var c command
	if err := json.Unmarshal(msg, &c); err != nil {
		timeline.Warnf("shell: bad message: %v", err)
		return
	}
	switch c.T {
	case "ready":
		m.heard[w] = true
		// A shell that doesn't say has New Tab after the tabs.
		m.tabs.NewTabsFirst(w, false)
		delete(m.closing, w)
		m.without[w] = map[string]bool{}
		for _, t := range c.Without {
			m.without[w][t] = true
		}
		all := m.tabs.AllIn(w)
		m.listed[w] = map[engine.TabID]bool{}
		for _, t := range all {
			m.listed[w][t.ID] = true
		}
		snapshot := map[string]any{
			"t":                  "snapshot",
			"tabs":               all,
			"active":             m.tabs.ActiveIn(w),
			"groups":             m.tabs.GroupsIn(w),
			"splits":             m.tabs.SplitsIn(w),
			"windowColor":        m.window.Color(),
			"tones":              tones.Of(m.window.Color()),
			"controls":           m.window.Controls(w),
			"cornerRadius":       m.window.CornerRadius(w),
			"tabLayout":          m.prefs.TabLayout(),
			"theme":              m.prefs.Theme(),
			"addressBarPosition": m.prefs.AddressBarPosition(),
			"searchEngine":       m.prefs.SearchEngine(),
			"prefs":              m.prefs.All(),
			"update":             m.update.State(),
			"running":            m.update.Running(),
			"crashLog":           m.crash.Last(),
			"crashReport":        m.crash.Report(),
			"platform":           m.os,
			"keys":               m.keys(),
			"data":               m.data[w],
		}
		m.snapshotting = w
		for _, p := range m.parts {
			p.Snapshot(snapshot)
		}
		m.snapshotting = 0
		for t := range m.without[w] {
			delete(snapshot, t)
		}
		m.send(w, snapshot)
		timeline.Mark("shell.ready")
		timeline.Infof("window %d: shell %s ready", w, m.prefs.Shell())
	case "shown":
		// The shell shows the snapshot, so the app can be used. Tests wait for this line.
		if !m.ready {
			m.ready = true
			timeline.Mark("app.ready")
			// The release works: its starts stop counting toward a rollback.
			m.update.Healthy()
		}
	case "timeline":
		timeline.FromPage("shell", msg)
	case "navigate":
		m.typed(c, func() { m.tabs.Navigate(w, c.Text) })
	case "back":
		// A phone's back key leaves a page's full screen before it goes back.
		if m.onBack != nil && m.onBack(w) {
			return
		}
		m.tabs.Back()
	case "forward":
		m.tabs.Forward()
	case "reload":
		m.tabs.Reload()
	case "listHistory":
		// A hold on Back or Forward: the tab's history comes back as "history".
		m.tabs.ListHistory(w)
	case "goToHistory":
		m.tabs.GoToHistory(engine.TabID(c.ID), c.Index)
	case "newTab":
		m.Interaction(w, "tab.new", func() {
			// An address of one of our pages shows the window's tab of it.
			if page := m.tabs.PageOf(m.tabs.Normalize(c.Text)); page != "" {
				m.tabs.OpenPage(w, page)
				return
			}
			// With text, the new tab goes there: an address or a search.
			u := ""
			if c.Text != "" {
				u = m.tabs.Normalize(c.Text)
			}
			m.typed(c, func() {
				switch {
				case c.SplitWith != 0:
					m.tabs.CreateSplit(c.SplitWith, c.Side, u, !c.Background)
				case c.GroupWith != 0:
					m.tabs.NewTabWith(c.GroupWith, u, !c.Background)
				case c.Workspace == nil:
					m.tabs.NewTab(w, m.tabs.NewTabWorkspace(w), u, !c.Background)
				default:
					m.tabs.NewTab(w, *c.Workspace, u, !c.Background)
				}
			})
		})
	// A tab moves within its window, or into another at index; a window it leaves empty
	// closes, as Move does for any tab.
	case "moveTab":
		id, to := engine.TabID(c.ID), c.Window
		if to == 0 {
			to = w
		}
		if m.tabs.WindowOf(id) == to {
			m.tabs.Reorder(id, c.Index)
		} else if m.tabs.WindowOf(id) != 0 && slices.Contains(m.window.Windows(), to) {
			m.tabs.Move(id, to, max(0, min(c.Index, len(m.tabs.AllIn(to)))))
		}
	case "renameTab":
		m.tabs.Rename(engine.TabID(c.ID), c.Text)
	case "noticeAction":
		// What the person chose on a tab's notice: the tab by id, the action by text.
		m.tabs.NoticeAction(engine.TabID(c.ID), c.Action)
	case "closeTab":
		id := engine.TabID(c.ID)
		if id == 0 {
			id = m.tabs.ActiveIn(w)
		}
		if c.Then == "recent" {
			// The tab used before it takes its place, as a phone's back key wants, once
			// the back key has left a page's full screen: a tab with no history, as one
			// that started empty is, closes with this rather than going back.
			if m.onBack != nil && m.onBack(w) {
				return
			}
			// At the start of an installed app's page the key leaves for the Home screen, and at
			// the start of a tab the app opened it goes back to the app (tabs/onewindow.go).
			if t, _ := m.tabs.Get(id); t.App != "" {
				m.eng.RequestWindow(w, engine.WindowMinimise)
				return
			}
			if m.tabs.ReturnToApp(id) {
				return
			}
			m.Interaction(w, "tab.close", func() { m.tabs.AskToClose(id, true) })
			return
		}
		m.Interaction(w, "tab.close", func() { m.tabs.AskToClose(id, false) })
	case "activateTab":
		m.Interaction(w, "tab.activate", func() { m.tabs.Activate(engine.TabID(c.ID)) })
	// The clipboard, written for a shell: a shell page's own write is refused without a
	// click, and an action it runs from the menu bar or a key has none.
	case "copyText":
		m.eng.WriteClipboard(c.Text)
	// Text to the system's share sheet, as a phone's field shares its page's address.
	case "shareText":
		m.eng.ShareText(w, c.Text)
	case "createGroup":
		m.tabs.CreateGroup(c.IDs, derefOr(c.Name), derefOr(c.Color))
	case "addToGroup":
		m.tabs.AddToGroup(engine.TabID(c.ID), c.Group)
	case "removeFromGroup":
		m.tabs.RemoveFromGroup(engine.TabID(c.ID))
	case "editGroup":
		m.tabs.EditGroup(c.Group, c.Name, c.Color, c.Collapsed)
	// A group's tabs, together, before a tab: a phone's group card dragged onto a card.
	case "moveGroup":
		m.tabs.MoveGroup(c.Group, engine.TabID(c.ID))
	case "ungroup":
		m.tabs.Ungroup(c.Group)
	case "splitTab":
		m.tabs.SplitTab(engine.TabID(c.ID), c.With, c.Side)
	case "swapInSplit":
		m.tabs.SwapInSplit(engine.TabID(c.ID), c.With)
	case "sizeSplit":
		m.tabs.SizeSplit(c.Split, c.Root)
	case "unsplitTab":
		m.tabs.Unsplit(engine.TabID(c.ID))
	case "endSplit":
		m.tabs.EndSplit(c.Split)
	// A split's tabs, together, before a tab.
	case "moveSplit":
		m.tabs.MoveSplit(c.Split, engine.TabID(c.ID))
	// A shell is privileged: it may set any of Go's prefs, by name, as the settings page
	// does, through the same setters and so with the same checks.
	case "setPref":
		if c.Name == nil || !m.prefs.Set(*c.Name, c.Value) {
			timeline.Warnf("shell: setPref: no pref %v", c.Name)
		}
	case "newTabsAt":
		// Which end of its list the shell has New Tab at, where new tabs open.
		m.tabs.NewTabsFirst(w, c.Text == "start")
	case "setTabLayout":
		m.SwitchTabLayout(c.Text)
	case "setAddressBarPosition":
		m.prefs.SetAddressBarPosition(c.Text)
	case "backCloses":
		m.eng.SetShellBack(w, c.On)
	case "closeCloses":
		m.closing[w] = c.On
	case "backKey":
		// The phone's back key, which the engine reports on this channel while the shell
		// said it closes something: the shell hears it.
		m.send(w, map[string]any{"t": "backKey"})
	case "keyboard":
		// The phone's soft keyboard coming up or going, which the window reports on this
		// channel: the shell hears it, and its bars under the page step aside while it is up.
		if m.onKeyboard != nil {
			m.onKeyboard(c.On)
		}
		m.send(w, map[string]any{"t": "keyboard", "on": c.On})
	case "run":
		m.run(c.Text)
	case "menuOpened":
		if m.onMenuOpened != nil {
			m.onMenuOpened(w)
		}
	case "relaunch":
		m.update.Relaunch()
	case "retryUpdate":
		m.update.Retry()
	case "cancelUpdate":
		m.update.Cancel()
	case "crashDetails":
		// The app's crash notice's Details: the report opens in a tab, to read before
		// choosing whom to send it to (docs/crash-and-error-reports.md).
		if m.onCrashDetails != nil {
			m.onCrashDetails(w)
		}
	case "dismissCrash":
		m.crash.Dismiss()
		m.sendAll(map[string]any{"t": "crashLog", "crashLog": "", "crashReport": ""})
	case "siteTiles":
		// A native shell's letter tiles, the web shells' colours (tones.SiteTilesOf), for
		// the palette light or dark (On).
		tiles := map[string]tones.SiteTiles{}
		for _, h := range c.Hosts {
			tiles[h] = tones.SiteTilesOf(c.On, h)
		}
		m.send(w, map[string]any{"t": "siteTiles", "dark": c.On, "tiles": tiles})
	case "suggest":
		m.suggest.Query(w, c.Text, c.Kinds, c.Rows, func(items []suggest.Row) {
			m.send(w, map[string]any{"t": "suggestions", "id": c.ID, "items": items})
		})
	case "layout":
		var l window.ShellLayout
		if err := json.Unmarshal(msg, &l); err != nil {
			timeline.Warnf("shell: bad layout: %v", err)
			return
		}
		m.window.HandleShellLayout(w, l)
		if m.moving != "" {
			timeline.Mark(m.moving + ".page_moved")
			m.send(w, map[string]any{"t": "paint", "span": m.moving})
			m.moving = ""
		}
	case "window":
		if r, ok := requests[c.Text]; ok && r == engine.WindowClose {
			m.onCloseWindow(w)
		} else if ok {
			m.window.Request(w, r)
		} else {
			timeline.Warnf("shell: unknown window request %q", c.Text)
		}
	case "focusTab":
		// A shell asks for its active tab's page. One no longer active, as when Go took
		// the address typed for it to another tab while the request was on its way, would
		// take the keyboard back to a page about to be hidden, and with it make that tab
		// active again.
		if id := engine.TabID(c.ID); m.tabs.ActiveIn(w) == id && !(m.holdsKeyboard != nil && m.holdsKeyboard(w)) {
			m.eng.FocusTab(w, id)
		}
	case "focusShell":
		m.eng.FocusShell(w)
	case "data":
		m.data[w] = c.Data
	default:
		for _, p := range m.parts {
			if p.Handle(w, c.T, msg) {
				return
			}
		}
		timeline.Warnf("shell: unknown command %q", c.T)
	}
}

// TabChanged tells the shell of a tab's window that its state changed.
func (m *Manager) TabChanged(t tabs.Tab) {
	m.send(m.tabs.WindowOf(t.ID), map[string]any{"t": "tab", "tab": t})
}

// TabsChanged tells each window's shell which tabs it has now and which is active, with
// no favicons: the shell keeps each tab's from the snapshot and the tab messages. A tab
// new to the window's list, such as one moved in from another window, follows as a tab
// message of its own when it has a favicon.
func (m *Manager) TabsChanged() {
	for _, w := range m.window.Windows() {
		list := m.tabs.AllIn(w)
		listed := make(map[engine.TabID]bool, len(list))
		var arrived []tabs.Tab
		for i, t := range list {
			listed[t.ID] = true
			if t.Favicon != "" && !m.listed[w][t.ID] {
				arrived = append(arrived, t)
			}
			list[i].Favicon = ""
		}
		m.listed[w] = listed
		m.send(w, map[string]any{"t": "tabs", "tabs": list, "active": m.tabs.ActiveIn(w), "groups": m.tabs.GroupsIn(w), "splits": m.tabs.SplitsIn(w)})
		for _, t := range arrived {
			m.send(w, map[string]any{"t": "tab", "tab": t})
		}
	}
}

// PrefsChanged sends the shells Go's prefs, all of them, after any changed.
func (m *Manager) PrefsChanged(p prefs.Prefs) {
	m.sendAll(map[string]any{"t": "prefs", "prefs": p})
}

// ThemeChanged tells the shells to be light, dark or as the system is.
func (m *Manager) ThemeChanged(theme string) {
	m.sendAll(map[string]any{"t": "theme", "theme": theme})
}

// TabLayoutChanged tells the shells where the tabs go now.
func (m *Manager) TabLayoutChanged(layout string) {
	m.sendAll(map[string]any{"t": "tabLayout", "tabLayout": layout})
}

// OnBack gives f the shell's back first, the phone's back key: f says whether it used it.
func (m *Manager) OnBack(f func(w engine.WindowID) bool) { m.onBack = f }

// OnMenuOpened names what hears that a shell's menu opened in a window: a phone's menu
// sheet says so as it opens, as its Settings is a tap away.
func (m *Manager) OnMenuOpened(f func(w engine.WindowID)) { m.onMenuOpened = f }

// OnCrashDetails says who opens the last run's crash report, as the crash notice's Details
// asks.
func (m *Manager) OnCrashDetails(f func(w engine.WindowID)) { m.onCrashDetails = f }

// OnKeyboard names what hears the soft keyboard come up or go, as the window reports it.
func (m *Manager) OnKeyboard(f func(up bool)) { m.onKeyboard = f }

// SendTo sends one window's shell a message.
func (m *Manager) SendTo(w engine.WindowID, v any) { m.send(w, v) }

// SearchEngineChanged tells the shells the engine typed words go to now.
func (m *Manager) SearchEngineChanged(string) {
	m.sendAll(map[string]any{"t": "searchEngine", "searchEngine": m.prefs.SearchEngine()})
}

// ScrollDirectionChanged tells a tab's shell its page began to scroll down, or up.
func (m *Manager) ScrollDirectionChanged(tab engine.TabID, down bool) {
	direction := "up"
	if down {
		direction = "down"
	}
	m.send(m.tabs.WindowOf(tab), map[string]any{"t": "scroll", "tab": tab, "direction": direction})
}

// AddressBarPositionChanged tells the shells where a phone shell's address bar goes now.
func (m *Manager) AddressBarPositionChanged(at string) {
	m.sendAll(map[string]any{"t": "addressBarPosition", "addressBarPosition": at})
}

// UpdateChanged tells the shells what the updater is doing: nothing, checking,
// downloading, ready to relaunch, or failed.
func (m *Manager) UpdateChanged(s update.State) {
	m.sendAll(map[string]any{"t": "update", "update": s})
}

// WindowControlsChanged tells window w's shell where its native window controls now are
// and how round its corners are.
func (m *Manager) WindowControlsChanged(w engine.WindowID, r engine.Rect, cornerRadius float64) {
	m.send(w, map[string]any{"t": "controls", "controls": r, "cornerRadius": cornerRadius})
}

// WindowColorChanged tells the shells the frame's new colour, which the windows now paint,
// with the tones made from it, light and dark, which a shell paints itself with.
func (m *Manager) WindowColorChanged(color string) {
	m.sendAll(map[string]any{"t": "windowColor", "windowColor": color, "tones": tones.Of(color)})
}

// KeysChanged tells the shells the keys their hints show, after the keymap changed.
func (m *Manager) KeysChanged() {
	m.sendAll(map[string]any{"t": "keys", "keys": m.keys()})
}

// FocusAddressBar gives window w's shell focus and asks it to put that focus in the
// address bar.
func (m *Manager) FocusAddressBar(w engine.WindowID) {
	m.eng.FocusShell(w)
	m.send(w, map[string]any{"t": "focusAddressBar"})
}

// Action asks window w's shell to run one of its own actions, by id.
func (m *Manager) Action(w engine.WindowID, id string) {
	m.send(w, map[string]any{"t": "action", "id": id})
}

// Send sends one message to every shell, for a part.
func (m *Manager) Send(v any) { m.sendAll(v) }

// MenuBar has window w's shell show its menu bar, where it draws one (Linux and Windows):
// for a moment with the first menu's title focused, as Alt alone does, or with the first
// menu open, as F10 does.
func (m *Manager) MenuBar(w engine.WindowID, open bool) {
	m.send(w, map[string]any{"t": "menuBar", "open": open})
}

// Wanted says whether a part's field or message t is wanted: in a snapshot being made, by
// its window's shell; otherwise by any shell there is. A part asks before making what is
// dear to make, such as every bookmark. Without, it says which windows want it.
func (m *Manager) Wanted(t string) bool {
	if w := m.snapshotting; w != 0 {
		return !m.without[w][t]
	}
	for _, w := range m.window.Windows() {
		if m.heard[w] && !m.without[w][t] {
			return true
		}
	}
	return false
}

// WantedBy says whether window w's shell wants field or message t.
func (m *Manager) WantedBy(w engine.WindowID, t string) bool { return m.heard[w] && !m.without[w][t] }

// Snapshotting is the window whose snapshot is being made, while a part's Snapshot runs.
func (m *Manager) Snapshotting() engine.WindowID { return m.snapshotting }

// sendAll sends to every window's shell.
func (m *Manager) sendAll(v any) {
	for _, w := range m.window.Windows() {
		m.send(w, v)
	}
}

// send sends to window w's shell, once it has said it's ready.
func (m *Manager) send(w engine.WindowID, v any) {
	if !m.heard[w] {
		return
	}
	if msg, ok := v.(map[string]any); ok {
		if t, _ := msg["t"].(string); m.without[w][t] {
			return
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		timeline.Errorf("shell: %v", err)
		return
	}
	// A site's name as the engine has it, beside its address (sites.WithNames).
	m.eng.SendToShell(w, sites.WithNames(b))
}

// HandleShellCrashed waits for window w's reloaded shell to say it's ready, as the first
// did. Every other window's shell goes on hearing.
func (m *Manager) HandleShellCrashed(w engine.WindowID) {
	delete(m.heard, w)
	delete(m.closing, w)
}

// ShellChanged waits for every window's new shell to say it's ready, as after a crash: each
// window is loading another one, which starts from Go's data alone.
func (m *Manager) ShellChanged() {
	clear(m.heard)
	clear(m.closing)
	m.ForgetData()
}

// ForgetData drops every window's shell's own data, so the next shell to load in each
// starts from Go's data alone.
func (m *Manager) ForgetData() { clear(m.data) }

// WindowClosed forgets the shell of a window that closed, and its data: they went with the
// window.
func (m *Manager) WindowClosed(w engine.WindowID) {
	delete(m.heard, w)
	delete(m.data, w)
	delete(m.closing, w)
	delete(m.listed, w)
}

// derefOr is what s points at, or "" for nil.
func derefOr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
