package app

import (
	"projectb/engine"
)

// followActive gives the keyboard to each window's active tab as it changes: its page,
// or the shell for a tab with nothing loaded, whose command box takes it there. The page
// gets it once a load the person asked for starts in that tab, which stays the active one; an
// extension's leaves the keyboard where it is, as someone may be typing there. Go decides
// it in the same turn that changed the tab, and the engine holds it in the shell until
// the window shows the tab, so no key, a second Cmd+W among them, goes to no one while the
// shell is still drawing the change; and while a question of Go's is up, a tab that opens
// under it, as a link from another app, leaves the keyboard with the question (docs/windows.md#focus-is-gos-decided-2026-12-04).
func (a *App) followActive(e engine.Engine) {
	a.Tabs.OnFilled(func(id engine.TabID) {
		if w := a.Tabs.WindowOf(id); a.Tabs.ActiveIn(w) == id {
			e.FocusTab(w, id)
		}
	})
	active := map[engine.WindowID]engine.TabID{}
	a.Tabs.OnListChanged(func() {
		open := map[engine.WindowID]bool{}
		for _, w := range a.Tabs.Windows() {
			open[w] = true
			id := a.Tabs.ActiveIn(w)
			if id == active[w] {
				continue
			}
			active[w] = id
			switch {
			case id == 0:
			case a.Tabs.Blank(id), a.leavings.up(w):
				e.FocusShell(w)
			default:
				e.FocusTab(w, id)
			}
		}
		for w := range active {
			if !open[w] {
				delete(active, w)
			}
		}
	})
}
