package tabs

import (
	"slices"
	"strconv"

	"projectb/engine"
	"projectb/tones"
)

// A tab group: tabs of one window and one workspace kept together under a name and a
// colour, which every shell draws its own way (docs/groups.md). A tab is in one group at
// most. A group ends when its last tab leaves it: one left with a single tab stays, so the
// tabs don't jump as a group comes and goes. Groups live in memory with their tabs.

// Group is a copy of one group. Tabs are its tabs' ids in the group's own order.
type Group struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Color     string         `json:"color"`
	Collapsed bool           `json:"collapsed"`
	Tabs      []engine.TabID `json:"tabs"`
}

// GroupsIn returns copies of window w's groups, in the order they were made.
func (m *Manager) GroupsIn(w engine.WindowID) []Group {
	out := []Group{}
	if win := m.windows[w]; win != nil {
		for _, g := range win.groups {
			c := *g
			c.Tabs = slices.Clone(g.Tabs)
			out = append(out, c)
		}
	}
	return out
}

// group finds a group by id, and the window it is in.
func (m *Manager) group(id string) (*Group, *window) {
	for _, win := range m.windows {
		for _, g := range win.groups {
			if g.ID == id {
				return g, win
			}
		}
	}
	return nil, nil
}

// fits says whether tab id can be in a group whose window is w and whose tabs are in
// workspace.
func (m *Manager) fits(id engine.TabID, w engine.WindowID, workspace string) bool {
	t := m.tabs[id]
	return t != nil && groupable(t) && m.windowOf[id] == w && t.Workspace == workspace
}

// groupable says whether a tab can be in a group at all. One of our tabs is in no
// workspace, so in no group, and a pinned tab is among the pinned ones, out of any group's
// run.
func groupable(t *Tab) bool { return t.Page == "" && t.Pin == "" }

// CreateGroup makes a group of the tabs ids: the first's window and workspace, and those
// of the rest that share them, each leaving any group it was in. A tab in a split brings
// the split's other tabs, here and as it joins or leaves a group. An empty color takes
// the one tones.Next picks from the window's other groups'. Returns the group's id, or ""
// when the first can be in no group.
func (m *Manager) CreateGroup(ids []engine.TabID, name, color string) string {
	id := m.newGroup(ids, name, color)
	if id != "" {
		m.listChanged()
	}
	return id
}

func (m *Manager) newGroup(ids []engine.TabID, name, color string) string {
	if len(ids) == 0 || m.tabs[ids[0]] == nil || !groupable(m.tabs[ids[0]]) {
		return ""
	}
	w := m.windowOf[ids[0]]
	workspace := m.tabs[ids[0]].Workspace
	win := m.windows[w]
	if !tones.Kept(color) {
		var inUse []string
		for _, g := range win.groups {
			inUse = append(inUse, g.Color)
		}
		color = tones.Next(inUse)
	}
	m.groupSeq++
	g := &Group{ID: "g" + strconv.Itoa(m.groupSeq), Name: name, Color: color}
	var all []engine.TabID
	for _, t := range ids {
		all = append(all, m.together(t)...)
	}
	for _, t := range all {
		if m.fits(t, w, workspace) && !slices.Contains(g.Tabs, t) {
			m.leaveGroup(t)
			g.Tabs = append(g.Tabs, t)
			m.tabs[t].Group = g.ID
		}
	}
	win.groups = append(win.groups, g)
	return g.ID
}

// AddToGroup puts tab id at the end of a group, out of any other, when it is in the
// group's window and workspace.
func (m *Manager) AddToGroup(id engine.TabID, group string) {
	joined := false
	for _, t := range m.together(id) {
		joined = m.join(t, group, 0) || joined
	}
	if joined {
		m.listChanged()
	}
}

// join puts tab id in group, after the tab after or at the end.
func (m *Manager) join(id engine.TabID, group string, after engine.TabID) bool {
	g, _ := m.group(group)
	if g == nil || len(g.Tabs) == 0 || slices.Contains(g.Tabs, id) {
		return false
	}
	first := g.Tabs[0]
	if !m.fits(id, m.windowOf[first], m.tabs[first].Workspace) {
		return false
	}
	m.leaveGroup(id)
	if i := slices.Index(g.Tabs, after); i >= 0 {
		g.Tabs = slices.Insert(g.Tabs, i+1, id)
	} else {
		g.Tabs = append(g.Tabs, id)
	}
	m.tabs[id].Group = g.ID
	return true
}

// RemoveFromGroup takes tab id out of its group.
func (m *Manager) RemoveFromGroup(id engine.TabID) {
	if t := m.tabs[id]; t != nil && t.Group != "" {
		for _, x := range m.together(id) {
			m.leaveGroup(x)
		}
		m.listChanged()
	}
}

// leaveGroup takes tab id out of its group, which ends when it has no tab left.
func (m *Manager) leaveGroup(id engine.TabID) {
	t := m.tabs[id]
	if t == nil || t.Group == "" {
		return
	}
	g, win := m.group(t.Group)
	t.Group = ""
	if g == nil {
		return
	}
	g.Tabs = slices.DeleteFunc(g.Tabs, func(x engine.TabID) bool { return x == id })
	if len(g.Tabs) == 0 {
		m.endGroup(g, win)
	}
}

func (m *Manager) endGroup(g *Group, win *window) {
	for _, t := range g.Tabs {
		if m.tabs[t] != nil {
			m.tabs[t].Group = ""
		}
	}
	win.groups = slices.DeleteFunc(win.groups, func(x *Group) bool { return x == g })
}

// EditGroup changes what of a group's name, colour and whether it is collapsed is given:
// nil leaves it. A colour a group can't keep (tones.Kept) is ignored.
func (m *Manager) EditGroup(group string, name, color *string, collapsed *bool) {
	g, _ := m.group(group)
	if g == nil {
		return
	}
	if name != nil {
		g.Name = *name
	}
	if color != nil && tones.Kept(*color) {
		g.Color = *color
	}
	if collapsed != nil {
		g.Collapsed = *collapsed
	}
	m.listChanged()
}

// Ungroup ends a group, leaving its tabs where they are.
func (m *Manager) Ungroup(group string) {
	if g, win := m.group(group); g != nil {
		m.endGroup(g, win)
		m.listChanged()
	}
}

// GroupTabs is a group's tabs, in its order; none for no group.
func (m *Manager) GroupTabs(group string) []engine.TabID {
	if g, _ := m.group(group); g != nil {
		return slices.Clone(g.Tabs)
	}
	return nil
}

// CloseGroup closes a group's tabs.
func (m *Manager) CloseGroup(group string) {
	if g, win := m.group(group); g != nil {
		tabs := slices.Clone(g.Tabs)
		// What is after the group takes over at once, not each of its tabs in turn.
		if slices.Contains(tabs, win.active) {
			if next := m.neighbour(tabs[len(tabs)-1], tabs...); next != 0 {
				m.Activate(next)
			}
		}
		for _, id := range tabs {
			m.Close(id)
		}
	}
}

// CreateWith opens a new tab beside tab with in its group, starting one of the two when
// it is in none: last in the group and at the end of with's window, in with's workspace; active when foreground, or behind the active one, as a link opened in a new
// tab is. Beside one of our tabs, which is in no group, it is a new tab in its home
// workspace, and beside a pinned tab, a new tab in its workspace. Returns 0 when with is no
// tab.
func (m *Manager) CreateWith(with engine.TabID, u string, foreground bool) engine.TabID {
	return m.createWith(with, u, foreground, false, false)
}

// NewTabWith is CreateWith for a tab a person asks for as a new one in the group: first in
// it where New Tab is at the list's start (NewTabsFirst). The group stays where it is.
func (m *Manager) NewTabWith(with engine.TabID, u string, foreground bool) engine.TabID {
	win := m.windows[m.windowOf[with]]
	return m.createWith(with, u, foreground, win != nil && win.newFirst, true)
}

func (m *Manager) createWith(with engine.TabID, u string, foreground, first, asked bool) engine.TabID {
	t := m.tabs[with]
	if t == nil {
		return 0
	}
	w := m.windowOf[with]
	if t.Page != "" {
		return m.addAt(w, m.HomeOf(with), u, foreground, first, asked)
	}
	id := m.create(w, t.Workspace, u == "")
	m.tabs[id].unseen = asked
	m.bound(id, u)
	if t.Group == "" {
		m.newGroup([]engine.TabID{with, id}, "", "")
	} else {
		m.join(id, t.Group, 0)
	}
	if g, _ := m.group(m.tabs[id].Group); g != nil && first {
		g.Tabs = slices.Insert(g.Tabs[:len(g.Tabs)-1], 0, id)
		// In the window's order too, right before the one that was first: moving a tab puts a
		// group's in the window's order (Reorder), and the keys go by it.
		win := m.windows[w]
		rest := win.order[:len(win.order)-1]
		win.order = slices.Insert(rest, slices.Index(rest, g.Tabs[1]), id)
	}
	m.shown(id, foreground)
	if u != "" {
		m.loadURL(id, u)
	}
	return id
}

// Reorder moves tab id to index in its window's order, the place it has after the move,
// clamped to the window, and to after its pinned tabs: those stay in their pins' order, so
// a pinned tab stays where it is. Its group follows where it lands, as dragging a tab does
// in Chrome: between two tabs of one group it joins that group; out of its own group's
// run, with neither neighbour in it, it leaves. A tab of a split moved among the split's own
// stays, as their order is how they lie on screen; moved anywhere else it leaves the split.
// The active tab stays as it was.
func (m *Manager) Reorder(id engine.TabID, index int) {
	w := m.windowOf[id]
	win := m.windows[w]
	if win == nil || m.tabs[id].Pin != "" {
		return
	}
	from := slices.Index(win.order, id)
	index = max(m.pinnedIn(w), min(index, len(win.order)-1))
	if index == from {
		return
	}
	if m.splitOf(id) != nil {
		if slices.Contains(m.together(id), win.order[index]) {
			return
		}
		m.leaveSplit(id)
	}
	win.order = slices.Insert(slices.Delete(win.order, from, from+1), index, id)
	m.settleGroup(win, []engine.TabID{id}, index)
	m.listChanged()
}

// settleGroup puts ids, tabs just moved together to index at in win's order, in the group
// they landed inside, or out of their own when they landed away from it.
func (m *Manager) settleGroup(win *window, ids []engine.TabID, at int) {
	var left, right string
	if at > 0 {
		left = m.tabs[win.order[at-1]].Group
	}
	if end := at + len(ids); end < len(win.order) {
		right = m.tabs[win.order[end]].Group
	}
	own := m.tabs[ids[0]].Group
	switch {
	case left != "" && left == right && left != own:
		for _, id := range ids {
			m.join(id, left, 0)
		}
	case own != "" && left != own && right != own:
		for _, id := range ids {
			m.leaveGroup(id)
		}
	}
	if g, _ := m.group(m.tabs[ids[0]].Group); g != nil {
		// A group's tabs keep the window's order, so a shell drawing the group sees the
		// move.
		slices.SortFunc(g.Tabs, func(a, b engine.TabID) int {
			return slices.Index(win.order, a) - slices.Index(win.order, b)
		})
	}
}

// MoveGroup moves a group's tabs together to just before tab before, or to the window's
// end for 0, as a phone's switcher drags a group's card onto another card. A tab in
// another group stands for that whole group, so no group is split; a pinned one for the
// first tab after the pinned ones.
func (m *Manager) MoveGroup(group string, before engine.TabID) {
	g, win := m.group(group)
	if g == nil {
		return
	}
	if other := m.tabs[before]; other != nil && other.Group == group {
		return
	}
	rest := slices.DeleteFunc(slices.Clone(win.order), func(id engine.TabID) bool { return slices.Contains(g.Tabs, id) })
	at := len(rest)
	if t := m.tabs[before]; t != nil && m.windowOf[before] == m.windowOf[g.Tabs[0]] {
		at = slices.Index(rest, before)
		if t.Group != "" {
			at = slices.IndexFunc(rest, func(id engine.TabID) bool { return m.tabs[id].Group == t.Group })
		}
	}
	at = max(at, min(m.pinnedIn(m.windowOf[g.Tabs[0]]), len(rest)))
	win.order = slices.Insert(rest, at, g.Tabs...)
	m.listChanged()
}
