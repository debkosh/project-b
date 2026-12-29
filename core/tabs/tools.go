package tabs

import (
	"slices"

	"projectb/engine"
)

// Developer tools are a tab of ours that follows another (docs/devtools.md): Tab.Tools is the
// tab it is for, and stays so from page to page. All else is as for any tab of ours: it is in
// that tab's workspace and group, in a split beside it, and can be dragged, split or closed.

// OpenTools shows tab id's developer tools: the tab open for them, or a new one in a split on
// its right. It returns that tab, or 0 where id is no web tab or the engine has none. One
// that is already open is only a shortcut: nothing breaks with two.
func (m *Manager) OpenTools(id engine.TabID) engine.TabID {
	t := m.tabs[id]
	if t == nil || t.held || t.Page != "" {
		return 0
	}
	if open := m.toolsOf(id); len(open) > 0 {
		m.Activate(open[0])
		return open[0]
	}
	x := m.eng.CreateTools(id)
	if x == 0 {
		return 0
	}
	m.Batch(func() {
		n := m.addTools(x, id, m.taking(m.windowOf[id], true))
		if m.windowOf[x] == m.windowOf[id] {
			m.beside(x, id)
			if !m.putBeside(x, id, Right) && t.Group != "" {
				m.join(x, t.Group, id)
			}
		}
		m.listChanged()
		m.loadURL(x, n.URL)
		m.Activate(x)
	})
	return x
}

// reloads is the tab a reload of tab id is for: tools stay, and the page they are for loads
// again, as Command-R in Chrome's does.
func (m *Manager) reloads(id engine.TabID) engine.TabID {
	if t := m.tabs[id]; t != nil && m.tabs[t.Tools] != nil {
		return t.Tools
	}
	return id
}

func (m *Manager) addTools(x, id engine.TabID, w engine.WindowID) *Tab {
	n := m.add(x, w)
	n.Page, n.Workspace, n.Tools = string(engine.PageTools), m.tabs[id].Workspace, id
	n.URL = m.eng.PageURL(engine.PageTools)
	m.nameTools(n)
	return n
}

// toolsOf are the tabs of tools for tab id, the ones used last in their window first.
func (m *Manager) toolsOf(id engine.TabID) []engine.TabID {
	var shown, rest []engine.TabID
	for x, t := range m.tabs {
		if t.Tools != id {
			continue
		}
		if win := m.windows[m.windowOf[x]]; win != nil && win.active == x {
			shown = append(shown, x)
		} else {
			rest = append(rest, x)
		}
	}
	slices.Sort(shown)
	slices.Sort(rest)
	return append(shown, rest...)
}

// closeTools closes the tools for tab id, before it goes itself.
func (m *Manager) closeTools(id engine.TabID) {
	for _, x := range m.toolsOf(id) {
		m.close(x, false)
	}
}

// besideTools are the tools for tab id in its own split, which go where it goes.
func (m *Manager) besideTools(id engine.TabID) []engine.TabID {
	s := m.splitOf(id)
	if s == nil {
		return nil
	}
	in := s.Root.Tabs()
	return slices.DeleteFunc(m.toolsOf(id), func(x engine.TabID) bool { return !slices.Contains(in, x) })
}

// nameTools titles tools after the page they are for, or the name its tab was given. While that has no title yet, between
// two pages, they keep the one they had.
func (m *Manager) nameTools(t *Tab) bool {
	name := "Tools"
	if on := m.tabs[t.Tools]; on != nil && on.Label() != "" {
		name += ": " + on.Label()
	} else if t.Title != "" {
		return false
	}
	was := t.Title
	t.Title = name
	return was != name
}
