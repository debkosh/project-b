package tabs

import (
	"slices"
	"strconv"

	"projectb/engine"
)

// A split: two tabs or more of one window whose pages show together, beside, above and below
// each other (docs/split-view.md). A tab is in one split at most, and the active tab says
// which split its window shows. A split's tabs are of one workspace, and in one group or
// none; they are next to each other in the window's order and in their group's, in the order
// they lie on screen. No pinned tab is in one. fitSplits holds all of that, each time the
// list changes, so nothing else has to: a tab put between two of them lands after them.

// Split is a copy of one split.
type Split struct {
	ID   string `json:"id"`
	Root *Node  `json:"root"`
}

// Node is a pane, showing Tab, or a row or a column of Parts, each with its share of the
// room in Sizes, which add up to 1. No part of a row is a row, nor of a column a column.
type Node struct {
	Tab   engine.TabID `json:"tab,omitempty"`
	Dir   Dir          `json:"dir,omitempty"`
	Parts []*Node      `json:"parts,omitempty"`
	Sizes []float64    `json:"sizes,omitempty"`
}

// Dir is how a node's parts lie.
type Dir string

const (
	Row    Dir = "row"    // Left to right.
	Column Dir = "column" // Top to bottom.
)

// Side is where a tab goes beside another's pane.
type Side string

const (
	Left   Side = "left"
	Right  Side = "right"
	Top    Side = "top"
	Bottom Side = "bottom"
)

// lies is the way two panes lie with one at side s of the other, and whether that one is
// first; false for no side.
func (s Side) lies() (dir Dir, first, ok bool) {
	switch s {
	case Left:
		return Row, true, true
	case Right:
		return Row, false, true
	case Top:
		return Column, true, true
	case Bottom:
		return Column, false, true
	}
	return "", false, false
}

// Tabs are the tabs of a node's panes, left to right and top to bottom.
func (n *Node) Tabs() []engine.TabID {
	if len(n.Parts) == 0 {
		return []engine.TabID{n.Tab}
	}
	var out []engine.TabID
	for _, p := range n.Parts {
		out = append(out, p.Tabs()...)
	}
	return out
}

func (n *Node) clone() *Node {
	c := &Node{Tab: n.Tab, Dir: n.Dir, Sizes: slices.Clone(n.Sizes)}
	for _, p := range n.Parts {
		c.Parts = append(c.Parts, p.clone())
	}
	return c
}

// only is node n with the panes keep says, or nil with none. A part that goes gives its
// share to the one before it, or after it when it was first.
func (n *Node) only(keep func(engine.TabID) bool) *Node {
	if len(n.Parts) == 0 {
		if keep(n.Tab) {
			return n
		}
		return nil
	}
	out := &Node{Dir: n.Dir}
	freed := 0.0
	for i, p := range n.Parts {
		kept := p.only(keep)
		switch {
		case kept != nil:
			out.add(kept, n.Sizes[i]+freed)
			freed = 0
		case len(out.Sizes) > 0:
			out.Sizes[len(out.Sizes)-1] += n.Sizes[i]
		default:
			freed += n.Sizes[i]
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

// add puts p last in n with a share of n's room: one that lies the way n does gives n its
// own parts.
func (n *Node) add(p *Node, share float64) {
	if p.Dir != n.Dir {
		n.Parts = append(n.Parts, p)
		n.Sizes = append(n.Sizes, share)
		return
	}
	for i, q := range p.Parts {
		n.Parts = append(n.Parts, q)
		n.Sizes = append(n.Sizes, share*p.Sizes[i])
	}
}

// put is node n with tab id in a pane at a side of with's, the two sharing its room.
func (n *Node) put(id, with engine.TabID, dir Dir, first bool) *Node {
	if len(n.Parts) == 0 {
		if n.Tab != with {
			return n
		}
		parts := []*Node{n, {Tab: id}}
		if first {
			slices.Reverse(parts)
		}
		return &Node{Dir: dir, Parts: parts, Sizes: []float64{0.5, 0.5}}
	}
	out := &Node{Dir: n.Dir}
	for i, p := range n.Parts {
		out.add(p.put(id, with, dir, first), n.Sizes[i])
	}
	return out
}

// swap has the panes of tabs a and b show each other's tab.
func (n *Node) swap(a, b engine.TabID) {
	switch n.Tab {
	case a:
		n.Tab = b
	case b:
		n.Tab = a
	}
	for _, p := range n.Parts {
		p.swap(a, b)
	}
}

// heir is the pane that takes the room of tab id's as it goes: the nearest of the part
// before it, or after it when it is first; 0 for a pane not in n, or alone in it.
func (n *Node) heir(id engine.TabID) engine.TabID {
	for i, p := range n.Parts {
		if len(p.Parts) > 0 {
			if h := p.heir(id); h != 0 {
				return h
			}
		} else if p.Tab == id {
			if i == 0 {
				return n.Parts[1].Tabs()[0]
			}
			before := n.Parts[i-1].Tabs()
			return before[len(before)-1]
		}
	}
	return 0
}

// sized is whether o is n with other sizes, and only those: the same panes in the same
// places, each part with some room.
func (n *Node) sized(o *Node) bool {
	if o == nil || n.Tab != o.Tab || n.Dir != o.Dir || len(n.Parts) != len(o.Parts) || len(n.Sizes) != len(o.Sizes) {
		return false
	}
	for i, p := range n.Parts {
		if !(o.Sizes[i] > 0) || !p.sized(o.Parts[i]) {
			return false
		}
	}
	return true
}

// even makes each node's shares add up to 1.
func (n *Node) even() {
	total := 0.0
	for _, s := range n.Sizes {
		total += s
	}
	for i, p := range n.Parts {
		n.Sizes[i] /= total
		p.even()
	}
}

// SplitsIn returns copies of window w's splits, in the order they were made.
func (m *Manager) SplitsIn(w engine.WindowID) []Split {
	out := []Split{}
	if win := m.windows[w]; win != nil {
		for _, s := range win.splits {
			out = append(out, Split{ID: s.ID, Root: s.Root.clone()})
		}
	}
	return out
}

// splitOf is the split tab id is in, or nil.
func (m *Manager) splitOf(id engine.TabID) *Split {
	if win := m.windows[m.windowOf[id]]; win != nil {
		for _, s := range win.splits {
			if slices.Contains(s.Root.Tabs(), id) {
				return s
			}
		}
	}
	return nil
}

// split finds a split by id, and the window it is in.
func (m *Manager) split(id string) (*Split, *window) {
	for _, win := range m.windows {
		for _, s := range win.splits {
			if s.ID == id {
				return s, win
			}
		}
	}
	return nil, nil
}

// together is the tabs of tab id's split, id among them, or id alone.
func (m *Manager) together(id engine.TabID) []engine.TabID {
	if s := m.splitOf(id); s != nil {
		return s.Root.Tabs()
	}
	return []engine.TabID{id}
}

// splittable says whether a tab can be in a split at all: a tab of a browser window, not
// pinned.
func (m *Manager) splittable(id engine.TabID) bool {
	t, win := m.tabs[id], m.windows[m.windowOf[id]]
	return t != nil && win != nil && !t.held && t.App == "" && t.Pin == "" && win.app == ""
}

// SplitTab puts tab id in a pane at a side of tab with's, in with's split or a new one of the
// two, out of any other split, and makes it active. It goes in with's group, or in none when
// with is in none. Nothing changes for two tabs of different windows or workspaces, a pinned
// one, or one of our pages beside a tab in a group, as our pages are in no group.
func (m *Manager) SplitTab(id, with engine.TabID, side Side) {
	if m.putBeside(id, with, side) {
		m.Batch(func() {
			m.listChanged()
			m.Activate(id)
		})
	}
}

func (m *Manager) putBeside(id, with engine.TabID, side Side) bool {
	dir, first, ok := side.lies()
	if !ok || id == with || !m.splittable(id) || !m.splittable(with) {
		return false
	}
	t, o := m.tabs[id], m.tabs[with]
	if m.windowOf[id] != m.windowOf[with] || t.Workspace != o.Workspace || o.Group != "" && !groupable(t) {
		return false
	}
	m.leaveSplit(id)
	if o.Group == "" {
		m.leaveGroup(id)
	} else {
		m.join(id, o.Group, with)
	}
	// It comes to with's place in the lists, not with to its.
	after(m.windows[m.windowOf[with]].order, id, with)
	if g, _ := m.group(o.Group); g != nil {
		after(g.Tabs, id, with)
	}
	s := m.splitOf(with)
	if s == nil {
		s = m.newSplit(m.windows[m.windowOf[with]], &Node{Tab: with})
	}
	s.Root = s.Root.put(id, with, dir, first)
	return true
}

func (m *Manager) newSplit(win *window, root *Node) *Split {
	m.splitSeq++
	s := &Split{ID: "s" + strconv.Itoa(m.splitSeq), Root: root}
	win.splits = append(win.splits, s)
	return s
}

// SwapInSplit has tabs id and with, of one split, take each other's pane, its size staying the
// pane's, and makes id active.
func (m *Manager) SwapInSplit(id, with engine.TabID) {
	s := m.splitOf(id)
	if s == nil || id == with || m.splitOf(with) != s {
		return
	}
	s.Root.swap(id, with)
	m.Batch(func() {
		m.listChanged()
		m.Activate(id)
	})
}

// CreateSplit opens a new tab, at u or loading nothing for "", in a pane at a side of tab
// with's, in with's workspace and group; active when foreground. Beside a tab that can be in
// no split it is a new tab in the same workspace. Returns 0 when with is no tab.
func (m *Manager) CreateSplit(with engine.TabID, side Side, u string, foreground bool) engine.TabID {
	if m.tabs[with] == nil {
		return 0
	}
	w := m.windowOf[with]
	if win := m.windows[w]; win != nil && !m.splittable(with) {
		return m.addAt(w, m.HomeOf(with), u, foreground, win.newFirst, true)
	}
	id := m.create(w, m.HomeOf(with), u == "")
	m.tabs[id].unseen = true
	m.bound(id, u)
	m.putBeside(id, with, side)
	m.shown(id, foreground)
	if u != "" {
		m.loadURL(id, u)
	}
	return id
}

// RestoreSplit makes a split of window w's tabs as root lays them out, as one kept with the
// session comes back.
func (m *Manager) RestoreSplit(w engine.WindowID, root *Node) {
	if win := m.windows[w]; win != nil && root != nil {
		root = root.clone()
		root.even()
		m.newSplit(win, root)
		m.listChanged()
	}
}

// SizeSplit gives a split the sizes of root, its own tree with its dividers moved. A tree of
// other panes, as one that changed while a divider was dragged, changes nothing.
func (m *Manager) SizeSplit(split string, root *Node) {
	if s, _ := m.split(split); s != nil && s.Root.sized(root) {
		s.Root = root.clone()
		s.Root.even()
		m.listChanged()
	}
}

// Unsplit takes tab id out of its split, whose other tabs stay in it, to just after them.
func (m *Manager) Unsplit(id engine.TabID) {
	if s := m.splitOf(id); s != nil {
		m.leaveSplit(id)
		rest := s.Root.Tabs()
		last := rest[len(rest)-1]
		after(m.windows[m.windowOf[id]].order, id, last)
		if g, _ := m.group(m.tabs[id].Group); g != nil && slices.Contains(g.Tabs, last) {
			after(g.Tabs, id, last)
		}
		m.listChanged()
	}
}

// EndSplit ends a split, its tabs staying where they are, each alone.
func (m *Manager) EndSplit(split string) {
	if s, win := m.split(split); s != nil {
		m.endSplit(s, win)
		m.listChanged()
	}
}

func (m *Manager) endSplit(s *Split, win *window) {
	win.splits = slices.DeleteFunc(win.splits, func(x *Split) bool { return x == s })
}

// leaveSplit takes tab id out of its split, and returns the tab whose pane takes its room, 0
// when it was in none. A split left with one tab ends.
func (m *Manager) leaveSplit(id engine.TabID) engine.TabID {
	s := m.splitOf(id)
	if s == nil {
		return 0
	}
	heir := s.Root.heir(id)
	m.keepIn(s, m.windows[m.windowOf[id]], func(x engine.TabID) bool { return x != id })
	return heir
}

// keepIn leaves in a split only the tabs keep says, and ends it at one.
func (m *Manager) keepIn(s *Split, win *window, keep func(engine.TabID) bool) {
	s.Root = s.Root.only(keep)
	if s.Root == nil || len(s.Root.Parts) == 0 {
		m.endSplit(s, win)
	}
}

// MoveSplit moves a split's tabs together to just before tab before, or to the window's end
// for 0. As a tab moved alone does (Reorder), they join the group they land inside, and leave
// their own when they land away from it. A tab of another split stands for that whole split.
func (m *Manager) MoveSplit(split string, before engine.TabID) {
	s, win := m.split(split)
	if s == nil {
		return
	}
	ids := s.Root.Tabs()
	if slices.Contains(ids, before) {
		return
	}
	rest := slices.DeleteFunc(slices.Clone(win.order), func(id engine.TabID) bool { return slices.Contains(ids, id) })
	at := len(rest)
	if m.windowOf[before] == m.windowOf[ids[0]] && m.tabs[before] != nil {
		at = slices.Index(rest, m.together(before)[0])
	}
	at = max(at, m.pinnedIn(m.windowOf[ids[0]]))
	win.order = slices.Insert(rest, at, ids...)
	m.settleGroup(win, ids, at)
	m.listChanged()
}

// fitSplits fits every split to the tabs: a tab gone, pinned, or no longer in its split's
// window, workspace or group leaves it, and a split of one ends; then a split's tabs are put
// next to each other, where the first of them is. The tabs of the split a window shows load,
// if they came back with the session and have yet to.
func (m *Manager) fitSplits() {
	for w, win := range m.windows {
		for _, s := range slices.Clone(win.splits) {
			ids := s.Root.Tabs()
			here := func(id engine.TabID) bool { return m.windowOf[id] == w && m.splittable(id) }
			// The first web tab's group is the split's, as one of our pages is in none.
			like := -1
			for i, id := range ids {
				if here(id) && (like < 0 || m.tabs[ids[like]].Page != "" && m.tabs[id].Page == "") {
					like = i
				}
			}
			m.keepIn(s, win, func(id engine.TabID) bool {
				return here(id) && m.tabs[id].Workspace == m.tabs[ids[like]].Workspace && m.tabs[id].Group == m.tabs[ids[like]].Group
			})
			if s.Root == nil || len(s.Root.Parts) == 0 {
				continue
			}
			ids = s.Root.Tabs()
			gather(win.order, ids)
			if g, _ := m.group(m.tabs[ids[0]].Group); g != nil {
				gather(g.Tabs, ids)
			}
			if slices.Contains(ids, win.active) {
				for _, id := range ids {
					m.wake(id)
				}
			}
		}
	}
}

// after moves id, in list, to just after with.
func after(list []engine.TabID, id, with engine.TabID) {
	rest := slices.DeleteFunc(slices.Clone(list), func(x engine.TabID) bool { return x == id })
	copy(list, slices.Insert(rest, slices.Index(rest, with)+1, id))
}

// gather puts ids, all of them in list, next to each other in their own order, from where the
// first of them in the list is.
func gather(list, ids []engine.TabID) {
	at := slices.IndexFunc(list, func(id engine.TabID) bool { return slices.Contains(ids, id) })
	out := slices.Clone(list[:at])
	out = append(out, ids...)
	for _, id := range list[at:] {
		if !slices.Contains(ids, id) {
			out = append(out, id)
		}
	}
	copy(list, out)
}
