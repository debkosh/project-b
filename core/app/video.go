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
func (a *App) startFloatingVideo(e engine.Engine) {
	inUse := map[engine.WindowID][]engine.TabID{}
	look := func(w engine.WindowID) {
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
	a.Window.OnShowing(func(w engine.WindowID, _, _ []engine.TabID) { look(w) })
	a.Tabs.OnListChanged(func() {
		for _, w := range a.Window.Windows() {
			look(w)
		}
	})
}

// startLeaveVideo keeps a phone's engine told which tab's video floats if the person leaves the
// app now: the one whose page is on screen, by the rules for a tab left. A shell that draws
// over the page, as the tab switcher does, shows no tab, and a page of ours plays nothing.
func (a *App) startLeaveVideo(e engine.Engine) {
	var told engine.TabID
	look := func() {
		var now engine.TabID
		for _, w := range a.Window.Windows() {
			for _, id := range a.Window.Showing(w) {
				if t, ok := a.Tabs.Get(id); ok && a.Prefs.All().FloatVideo && t.Page == "" && t.Audible && !t.Muted {
					now = id
				}
			}
		}
		if now != told {
			told = now
			e.SetLeaveVideo(now)
		}
	}
	a.Window.OnShowing(func(engine.WindowID, []engine.TabID, []engine.TabID) { look() })
	a.Tabs.OnChanged(func(tabs.Tab) { look() })
	a.Tabs.OnListChanged(look)
	a.Prefs.OnChanged(func(prefs.Prefs) { look() })
}
