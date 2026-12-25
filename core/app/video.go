package app

import (
	"encoding/json"
	"slices"

	"projectb/engine"
	"projectb/prefs"
	"projectb/shell"
	"projectb/tabs"
)

// mute mutes a tab, or not: one of ours plays nothing.
func (a *App) mute(e engine.Engine, id engine.TabID, on bool) {
	if t, ok := a.Tabs.Get(id); ok && t.Page == "" {
		e.SetMuted(id, on)
	}
}

// soundShellPart takes a shell's press on a tab's sound mark: muteTab, with on.
func (a *App) soundShellPart(e engine.Engine) shell.Part {
	return shell.Part{
		Snapshot: func(map[string]any) {},
		Handle: func(_ engine.WindowID, t string, msg []byte) bool {
			if t != "muteTab" {
				return false
			}
			var c struct {
				ID engine.TabID `json:"id"`
				On bool         `json:"on"`
			}
			json.Unmarshal(msg, &c)
			a.mute(e, c.ID, c.On)
			return true
		},
	}
}

// startFloatingVideo floats a tab's video when the person leaves the tab, and puts it back
// when they return (docs/popout-video.md). A window's tabs in use are those whose pages it
// shows and its active one, which a shell may be drawing over; a tab that stops being either,
// and is still there, in that window, was left.
//
// Nobody has left a tab until a tab they drag is let go: resting on one with it opens that
// one, and Escape goes back. A shell says dragTab, on, when it is lifted, and off once it has
// sent what the drop does; meanwhile no video floats or goes back, in any window.
func (a *App) startFloatingVideo(e engine.Engine) {
	inUse := map[engine.WindowID][]engine.TabID{}
	// The window whose shell has a tab in hand, 0 for none; and after a drag, the windows not
	// yet looked at, as their layout may still show a tab only rested on.
	var drag engine.WindowID
	late := map[engine.WindowID]bool{}
	var drop func()
	look := func(w engine.WindowID) {
		if drag != 0 && !slices.Contains(a.Window.Windows(), drag) {
			drop() // Its window closed with the tab in hand.
		}
		if drag != 0 || late[w] && !a.showsActive(w) {
			return
		}
		delete(late, w)
		now := a.Window.Showing(w)
		if id := a.Tabs.ActiveIn(w); id != 0 && !slices.Contains(now, id) {
			now = append(now, id)
		}
		was := inUse[w]
		if inUse[w] = now; len(now) == 0 {
			delete(inUse, w)
		}
		for _, id := range was {
			t, ok := a.Tabs.Get(id)
			if ok && !slices.Contains(now, id) && a.Tabs.WindowOf(id) == w && a.Prefs.All().FloatVideo && t.Audible && !t.Muted {
				e.SetVideoFloating(id, true)
			}
		}
		for _, id := range now {
			if t, _ := a.Tabs.Get(id); t.Floating && !slices.Contains(was, id) {
				e.SetVideoFloating(id, false)
			}
		}
	}
	drop = func() {
		if drag == 0 {
			return
		}
		drag = 0
		clear(late)
		for _, w := range a.Window.Windows() {
			late[w] = true
			look(w)
		}
	}
	a.Shell.AddPart(shell.Part{
		// A shell that starts anew has nothing in hand.
		Snapshot: func(map[string]any) {
			if a.Shell.Snapshotting() == drag {
				drop()
			}
		},
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			if t != "dragTab" {
				return false
			}
			var c struct {
				On bool `json:"on"`
			}
			json.Unmarshal(msg, &c)
			if c.On {
				drag = w
			} else if w == drag {
				drop()
			}
			return true
		},
	})
	a.Window.OnShowing(func(w engine.WindowID, _, _ []engine.TabID) { look(w) })
	a.Tabs.OnListChanged(func() {
		for _, w := range a.Window.Windows() {
			look(w)
		}
	})
}

// showsActive says whether window w's layout has caught up with its tabs: every page it shows
// is the active tab's or one in a split with it.
func (a *App) showsActive(w engine.WindowID) bool {
	with := []engine.TabID{a.Tabs.ActiveIn(w)}
	for _, s := range a.Tabs.SplitsIn(w) {
		if ids := s.Root.Tabs(); slices.Contains(ids, with[0]) {
			with = ids
			break
		}
	}
	for _, id := range a.Window.Showing(w) {
		if !slices.Contains(with, id) {
			return false
		}
	}
	return true
}

// startLeaveVideo keeps a phone's engine told which tab's video floats if the person leaves the
// app now: the one whose page is on screen, by the rules for a tab left. Under what the shell
// draws over all of the page, as the tab switcher, the person wasn't watching it.
func (a *App) startLeaveVideo(e engine.Engine) {
	var told engine.TabID
	look := func() {
		var now engine.TabID
		for _, w := range a.Window.Windows() {
			for _, id := range a.Window.Showing(w) {
				if t, ok := a.Tabs.Get(id); ok && a.Prefs.All().FloatVideo && t.Page == "" && t.Audible && !t.Muted && !a.Window.Covered(w, id) {
					now = id
				}
			}
		}
		if now != told {
			told = now
			e.SetLeaveVideo(now)
		}
	}
	a.Window.OnLayout(look)
	a.Tabs.OnChanged(func(tabs.Tab) { look() })
	a.Tabs.OnListChanged(look)
	a.Prefs.OnChanged(func(prefs.Prefs) { look() })
}
