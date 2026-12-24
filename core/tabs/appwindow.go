package tabs

import (
	"slices"

	"projectb/engine"
)

// An installed app's window (docs/web-apps.md): it holds one tab, the app's, and takes no
// other. Whatever would open a tab there, a link, New Tab or one of our pages, opens it in a
// browser window, so each place that makes a tab asks taking first.

// AddAppWindow adds the window of the installed app called app, with no tab yet. It is the
// window in front.
func (m *Manager) AddAppWindow(w engine.WindowID, app string) {
	m.windows[w] = &window{app: app}
	m.toFront(w)
}

// OpenApp opens the one tab of app window w, in a workspace, at u.
func (m *Manager) OpenApp(w engine.WindowID, workspace, u string) engine.TabID {
	id := m.create(w, workspace, false)
	m.bound(id, u)
	m.Activate(id)
	m.loadURL(id, u)
	return id
}

// MoveToApp moves a browser window's tab into app window w, which has none, as it is, with no
// reload. Its window gets a new tab first when that was its only one, so it doesn't close, and
// a pinned tab leaves its pin where it is.
func (m *Manager) MoveToApp(id engine.TabID, w engine.WindowID) {
	from := m.windowOf[id]
	if len(m.windows[from].order) == 1 {
		m.Create(from)
	}
	m.tabs[id].Pin = ""
	m.Move(id, w, 0)
}

// AppIn is the installed app window w shows: the one it is of, or whose page covers it in the
// one window (onewindow.go). It is "" for a window showing a browser tab.
func (m *Manager) AppIn(w engine.WindowID) string {
	if app := m.AppOf(m.ActiveIn(w)); app != "" {
		return app
	}
	return m.ownedBy(w)
}

// ownedBy is the installed app window w is of, or "" for a browser window.
func (m *Manager) ownedBy(w engine.WindowID) string {
	if win := m.windows[w]; win != nil {
		return win.app
	}
	return ""
}

// BrowserWindows returns the windows that aren't an app's, the one used last first.
func (m *Manager) BrowserWindows() []engine.WindowID {
	return slices.DeleteFunc(m.Windows(), func(w engine.WindowID) bool { return m.ownedBy(w) != "" })
}

// SetBrowserWindow sets what finds the browser window that takes a tab an app's window
// doesn't, or opens one, and brings it to the front when front.
func (m *Manager) SetBrowserWindow(f func(front bool) engine.WindowID) { m.browserWindow = f }

// taking is the window a tab meant for window w opens in: w, or a browser window when w is
// an app's, which comes to the front for a tab that is shown.
func (m *Manager) taking(w engine.WindowID, shown bool) engine.WindowID {
	if m.ownedBy(w) == "" {
		return w
	}
	return m.browserWindow(shown)
}
