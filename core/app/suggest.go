package app

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"projectb/commands"
	"projectb/engine"
	"projectb/shell"
	"projectb/suggest"
	"projectb/tabs"
)

// maxPasted is the longest text Paste and go takes, in bytes: past any address or search, a
// copied document is neither.
const maxPasted = 8 << 10

// suggestSources gives the suggestion list its sources beside history: every open tab of
// the profile but the one the asking window shows, with its workspace's name; the actions that can run now, with their keys;
// the search engine; the bookmarks; and the tabs closed lately (docs/daily-driver.md).
func (a *App) suggestSources() suggest.Sources {
	listed := func(all []tabs.Tab) []suggest.Tab {
		names := map[string]string{}
		for _, w := range a.Workspaces.List() {
			names[w.ID] = w.Name
		}
		out := make([]suggest.Tab, len(all))
		for i, t := range all {
			out[i] = suggest.Tab{ID: int64(t.ID), Title: t.Title, Name: t.Name, URL: t.URL, Detail: names[t.Workspace]}
		}
		return out
	}
	// The bookmarks as suggestions see them, made once after each change.
	var marks []suggest.Bookmark
	a.Bookmarks.OnChanged(func() { marks = nil })
	return suggest.Sources{
		Tabs: func(w engine.WindowID) []suggest.Tab {
			active := a.Tabs.ActiveIn(w)
			return listed(slices.DeleteFunc(a.Tabs.All(), func(t tabs.Tab) bool { return t.ID == active }))
		},
		Closed: func() []suggest.Closed {
			var out []suggest.Closed
			for _, c := range a.closed {
				if c.Tab != nil {
					out = append(out, suggest.Closed{Title: cmp.Or(c.Tab.Name, c.Tab.Title), URL: c.Tab.URL})
				}
			}
			return out
		},
		Actions: func() []suggest.Action {
			keys := a.Commands.ShownKeys()
			titles := a.Commands.Titles()
			if a.onPhone() {
				titles = slices.DeleteFunc(titles, func(t commands.ActionTitle) bool { return !slices.Contains(phoneActions, t.ID) })
			}
			out := make([]suggest.Action, len(titles))
			for i, t := range titles {
				out[i] = suggest.Action{ID: t.ID, Title: t.Title, Detail: keys[t.ID], NoEnter: t.ID == "app.quit" || t.ID == "window.close"}
			}
			return append(out, a.moveActions()...)
		},
		Engine: func() (string, func(string) string) {
			e := a.Prefs.SearchEngine()
			return e.Name, e.For
		},
		Bookmarks: func() []suggest.Bookmark {
			if marks == nil {
				list := a.Bookmarks.List()
				marks = make([]suggest.Bookmark, len(list))
				for i, b := range list {
					marks[i] = suggest.Bookmark{Title: b.Title, URL: b.URL, Added: b.Added}
				}
			}
			return marks
		},
	}
}

// phoneActions are the actions a phone's list offers: what its menus run, and the tabs' own that
// need no window or key.
var phoneActions = []string{
	"app.settings", "bookmarks.show", "downloads.show", "find.open", "history.show", "nav.reload", "page.desktopSite", "page.print",
	"scan.code", "tab.close", "tab.duplicate", "tab.new", "tab.rename", "tab.reopenClosed",
}

// moveTab, before a workspace's id, is the action that takes the tab in front there.
const moveTab = "tab.toWorkspace:"

// moveActions are Move Tab to each other workspace, for a site's tab, as its menu has them.
func (a *App) moveActions() []suggest.Action {
	t := a.Tabs.Active()
	if !pinnable(t) || a.inApp() {
		return nil
	}
	var out []suggest.Action
	for _, w := range a.Workspaces.List() {
		if w.ID == t.Workspace {
			continue
		}
		act := suggest.Action{ID: moveTab + w.ID, Title: "Move Tab to " + w.Name, Place: w.Name, Color: w.Color}
		if a.Tabs.Reopens(t.ID, w.ID) {
			act.Note = "Opens the page again there"
		}
		out = append(out, act)
	}
	return out
}

// suggestShellPart runs the row a shell's user chose: an address, a search, a page or a
// bookmark loads in the window's active tab, or a new one; a tab is shown, in whichever
// window it is; a closed tab is reopened, as History > Recently Closed reopens it; an
// action runs. forgetSite takes a site the new tab offers out of history, every page of it;
// forgetPage one page, as a held suggestion's Remove from history does; forgetClosed the
// newest closed tab at an address from Recently closed, as the new tab page's Remove from
// list does. pasteTarget asks what Paste and go would open: the row the copied text makes, an
// address or a search, or none with nothing copied. Text another app copied, which Android tells
// the person of as it is read, is unread in the answer until the shell asks with read, as they
// choose Paste and go.
func (a *App) suggestShellPart(e engine.Engine) shell.Part {
	return shell.Part{
		Snapshot: func(map[string]any) {},
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			switch t {
			case "forgetSite", "forgetPage", "forgetClosed":
				var c struct {
					URL string `json:"url"`
				}
				json.Unmarshal(msg, &c)
				switch t {
				case "forgetSite":
					a.History.DeleteSite(c.URL)
				case "forgetPage":
					a.History.Delete(c.URL)
				default:
					a.forgetClosed(c.URL)
				}
				return true
			}
			if t == "pasteTarget" {
				var c struct {
					Read bool `json:"read"`
				}
				json.Unmarshal(msg, &c)
				copied, unread := a.System.CopiedText(!c.Read)
				target := func(row *suggest.Row) {
					a.Shell.SendTo(w, map[string]any{"t": "pasteTarget", "row": row, "unread": unread})
				}
				// One line, as the field makes of a paste.
				text := strings.Join(strings.Fields(copied), " ")
				if text == "" || len(text) > maxPasted {
					target(nil)
					return true
				}
				a.Suggest.Query(w, text, []string{suggest.KindAddress, suggest.KindSearch}, 1, func(rows []suggest.Row) { target(&rows[0]) })
				return true
			}
			if t != "chooseSuggestion" {
				return false
			}
			var c struct {
				Row    suggest.Row `json:"row"`
				NewTab bool        `json:"newTab"`
				// Workspace has the new tab open in it, last and in no group, as the shell's
				// own New tab does; with none it opens as a link's does, beside the active tab.
				Workspace *string `json:"workspace"`
			}
			json.Unmarshal(msg, &c)
			active := a.Tabs.ActiveIn(w)
			switch c.Row.Kind {
			case suggest.KindTab:
				if _, ok := a.Tabs.Get(engine.TabID(c.Row.Tab)); ok {
					a.ActivateRequested(engine.TabID(c.Row.Tab))
				}
			case suggest.KindAction:
				if to, ok := strings.CutPrefix(c.Row.Action, moveTab); ok {
					a.tabToWorkspace(w, active, to)
				} else {
					a.Commands.Run(c.Row.Action)
				}
			case suggest.KindClosed:
				// The newest closed tab at that address: the list may have changed since it
				// was sent, so the row names it by its address, not its place.
				for i, x := range a.closed {
					if x.Tab != nil && x.Tab.URL == c.Row.URL {
						a.Shell.Interaction(w, "tab.reopen", func() { a.reopen(e, i) })
						break
					}
				}
			case suggest.KindAddress, suggest.KindSearch, suggest.KindHistory, suggest.KindBookmark:
				load := func() {
					now, _ := a.Tabs.Get(active)
					switch {
					case c.Row.URL == "":
					case c.NewTab && c.Workspace != nil && a.Tabs.PageOf(c.Row.URL) == "":
						a.Tabs.NewTab(w, *c.Workspace, c.Row.URL, true)
					case c.NewTab || active == 0:
						// Where New Tab opens one: the active tab's workspace, or for a tab of
						// ours the one it was opened from, or the first when that is gone or the
						// window has no tab.
						a.Tabs.OpenFrom(active, c.Row.URL, a.Tabs.NewTabWorkspace(w), true)
					case c.Row.Typed && now.URL == c.Row.URL:
						// The tab's own address typed reloads it, as Navigate does.
						a.Tabs.ReloadTab(active, false)
					default:
						a.Tabs.Load(active, c.Row.URL)
					}
				}
				// An http address typed in full loads over http as typed (https_first.go).
				if c.Row.Typed && c.Row.Kind == suggest.KindAddress {
					ws := a.Tabs.NewTabWorkspace(w)
					if c.NewTab && c.Workspace != nil {
						ws = *c.Workspace
					} else if t, ok := a.Tabs.Get(active); ok && !c.NewTab && t.Page == "" {
						ws = t.Workspace
					}
					a.allowTypedHTTP(ws, c.Row.URL)
				}
				// An address chosen after typing is a typed one; a search is not.
				if c.Row.Typed && c.Row.Kind != suggest.KindSearch {
					a.Tabs.Typed(load)
				} else {
					load()
				}
			}
			return true
		},
	}
}
