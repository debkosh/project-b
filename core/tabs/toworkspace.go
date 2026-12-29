package tabs

import "projectb/engine"

// ToWorkspace takes a tab to another workspace, out of its group and its split. Where the
// two share their storage the tab goes as it is, and one of our pages always does, as it
// uses neither's. Elsewhere it can't, as the engine fixes
// a tab's storage when it makes it: its address opens there in a new tab behind the active
// one, and the tab closes, for Recently Closed. The person has agreed to lose what its page
// would (Reopens).
func (m *Manager) ToWorkspace(id engine.TabID, workspace string) {
	if t := m.tabs[id]; t != nil && t.Pin == "" {
		m.toWorkspace(id, workspace)
	}
}

// PinToWorkspace takes the tabs open for a pin along as the pin goes to another workspace.
func (m *Manager) PinToWorkspace(pin, workspace string) {
	for _, t := range m.All() {
		if t.Pin == pin {
			m.toWorkspace(t.ID, workspace)
		}
	}
}

// Reopens says whether a tab taken to a workspace opens again there, its page as it is lost.
func (m *Manager) Reopens(id engine.TabID, workspace string) bool {
	return m.goes(id, workspace) && !m.sharedWith(id, workspace)
}

// goes says whether a tab can go to a workspace: an app's window can't, and a tab there
// already doesn't.
func (m *Manager) goes(id engine.TabID, workspace string) bool {
	t := m.tabs[id]
	return t != nil && !t.held && t.App == "" && t.Workspace != workspace && m.workspaces.Has(workspace)
}

func (m *Manager) sharedWith(id engine.TabID, workspace string) bool {
	return m.tabs[id].Page != "" || m.workspaces.StorageOf(m.tabs[id].Workspace) == m.workspaces.StorageOf(workspace)
}

func (m *Manager) toWorkspace(id engine.TabID, workspace string) {
	if !m.goes(id, workspace) {
		return
	}
	t, w := m.tabs[id], m.windowOf[id]
	if m.sharedWith(id, workspace) {
		// As when it closes there, a tab it leaves behind takes over from it, if one is.
		win, next, tools := m.windows[w], m.neighbour(id), m.besideTools(id)
		if heir := m.leaveSplit(id); heir != 0 {
			next = heir
		}
		m.leaveGroup(id)
		if from := t.Workspace; id == win.active && next != 0 && m.tabs[next].Workspace == from {
			t.Workspace = workspace
			m.Activate(next)
		}
		t.Workspace = workspace
		m.arrange(w)
		m.listChanged()
		// Its developer tools beside it go along, beside it still.
		for _, x := range tools {
			m.toWorkspace(x, workspace)
			m.putBeside(x, id, Right)
			m.listChanged()
		}
		return
	}
	u, pin := t.URL, t.Pin
	if waiting, ok := m.waiting[id]; ok {
		u = waiting
	}
	// First the new one, so a window with this tab alone stays open. A pin has one tab in a
	// window, so the old one gives it up.
	t.Pin = ""
	there := m.addAt(w, workspace, u, false, false, false)
	if pin != "" {
		m.tabs[there].Pin = pin
		m.arrange(w)
		m.listChanged()
	}
	m.Rename(there, t.Name)
	m.close(id, false)
}
