package app

import (
	"encoding/json"
	"projectb/engine"
	"projectb/prefs"
	"projectb/settings"
	"projectb/timeline"
)

// bookmarkSettingsPart is Settings' Bookmarks: where bookmarks show and the bar's folder
// (docs/bookmark-folders.md). The page gets Go's prefs, all of them, as a shell does; the
// folders, for the bar's folder list, as bookmarkFolders; and every bookmark and folder as
// bookmarks, unless it does without them, as ours does: thousands of bookmarks made the
// page's snapshot a megabyte for a list of folders. It sets a pref by name, as a shell's
// setPref does, through the same setters.
func (a *App) bookmarkSettingsPart() settings.Part {
	a.Prefs.OnChanged(func(p prefs.Prefs) { a.Settings.Send(map[string]any{"t": "prefs", "prefs": p}) })
	a.Bookmarks.OnChanged(func() {
		a.Settings.Send(map[string]any{"t": "bookmarkFolders", "bookmarkFolders": a.Bookmarks.Folders()})
		if a.Settings.Wanted("bookmarks") {
			a.Settings.Send(map[string]any{"t": "bookmarks", "bookmarks": a.Bookmarks.All()})
		}
	})
	return settings.Part{
		Snapshot: func(into map[string]any) {
			into["prefs"] = a.Prefs.All()
			into["bookmarkFolders"] = a.Bookmarks.Folders()
			if a.Settings.Wanted("bookmarks") {
				into["bookmarks"] = a.Bookmarks.All()
			}
		},
		Handle: func(_ engine.TabID, t string, msg []byte) bool {
			if t != "setPref" {
				return false
			}
			var c struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			}
			if json.Unmarshal(msg, &c) != nil || !a.Prefs.Set(c.Name, c.Value) {
				timeline.Warnf("settings: setPref: no pref %q", c.Name)
			}
			return true
		},
	}
}
