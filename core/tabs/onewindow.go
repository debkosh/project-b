package tabs

import (
	"slices"

	"projectb/engine"
)

// Android has one window, so an installed app has none of its own there: its page is one the
// window holds beside the tabs (docs/web-apps.md, "On Android, in the one window"). It can be
// the active one, and is in no list of the window's, so the switcher, the count, the session
// and the order never see it. Tab.App names its app.

// AppPage is the page of the installed app called app, or 0 while it isn't open.
func (m *Manager) AppPage(app string) engine.TabID {
	for _, win := range m.windows {
		for _, id := range win.apps {
			if m.tabs[id].App == app {
				return id
			}
		}
	}
	return 0
}

// OpenAppPage opens the installed app called app in window w, in a workspace, at u, and shows
// it.
func (m *Manager) OpenAppPage(w engine.WindowID, app, workspace, u string) engine.TabID {
	id := m.eng.CreateTab(m.workspaces.StorageOf(workspace), false)
	m.tabs[id] = &Tab{ID: id, Workspace: workspace, App: app}
	m.windowOf[id] = w
	m.windows[w].apps = append(m.windows[w].apps, id)
	m.Activate(id)
	m.loadURL(id, u)
	return id
}

// MakeAppPage makes a tab the page of the installed app called app, as it is, with no reload,
// and shows it. Its window gets a new tab first when that was its only one, as a window always
// has one, and a pinned tab leaves its pin where it is.
func (m *Manager) MakeAppPage(id engine.TabID, app string) {
	t := m.tabs[id]
	if t == nil || t.App != "" {
		return
	}
	w := m.windowOf[id]
	if len(m.windows[w].order) == 1 {
		m.Create(w)
	}
	m.leaveGroup(id)
	m.detach(id)
	t.Pin, t.App = "", app
	m.windowOf[id] = w
	win := m.windows[w]
	win.apps = append(win.apps, id)
	if win.active == id {
		m.listChanged()
		return
	}
	m.Activate(id)
}

// AppOf is the installed app whose page a tab is, in a window of its own or in the one window,
// or "" for a browser tab.
func (m *Manager) AppOf(id engine.TabID) string {
	if t := m.tabs[id]; t != nil && t.App != "" {
		return t.App
	}
	if win := m.windows[m.windowOf[id]]; win != nil {
		return win.app
	}
	return ""
}

// ReturnToApp shows the app's page that opened tab id, which stays, and says whether one did:
// what a phone's back key does there with nothing to go back to.
func (m *Manager) ReturnToApp(id engine.TabID) bool {
	t := m.tabs[id]
	if t == nil || !t.fromApp {
		return false
	}
	m.Activate(t.opener)
	return true
}

// LeaveApp shows window w's tab used last when an app's page covers it.
func (m *Manager) LeaveApp(w engine.WindowID) {
	win := m.windows[w]
	if win == nil || m.tabs[win.active] == nil || m.tabs[win.active].App == "" {
		return
	}
	if len(win.recent) == 0 {
		m.Create(w)
		return
	}
	m.Activate(win.recent[0])
}

// closeApp closes an app's page. Closed while it is shown, the tab used last is shown.
func (m *Manager) closeApp(id engine.TabID) {
	w := m.windowOf[id]
	win := m.windows[w]
	if win.active == id {
		m.LeaveApp(w)
	}
	win.apps = slices.DeleteFunc(win.apps, func(a engine.TabID) bool { return a == id })
	t := *m.tabs[id]
	delete(m.tabs, id)
	delete(m.windowOf, id)
	delete(m.certificates, id)
	delete(m.unsafe, id)
	delete(m.waiting, id)
	delete(m.asked, id)
	for _, o := range m.tabs {
		if o.opener == id {
			o.fromApp = false
		}
	}
	m.eng.CloseTab(id)
	m.closed(t)
	m.listChanged()
}
