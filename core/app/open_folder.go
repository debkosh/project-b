package app

import (
	"fmt"

	"projectb/bookmarks"
	"projectb/engine"
)

// openAsksFrom is how many bookmarks a folder's Open all asks before opening: 16 or more,
// as Chrome asks above 15 (the orchestrator's decision, 2026-12-08, matching Chrome; the
// count and the words are ux's). The one rule for every shell (docs/bookmark-folders.md,
// Open all).
const openAsksFrom = 16

// folderOpen is one Open all: the folder, whether its bookmarks open as a group named
// after it, and whether the first loads in the window's active tab, as on a phone, or in
// a new tab, as on a desktop.
type folderOpen struct {
	Folder string
	Group  bool
	Here   bool
}

// folderOpens keeps the one Open all each window has asked about and not yet answered.
type folderOpens struct {
	asks   int
	asking map[engine.WindowID]heldOpen
}

type heldOpen struct {
	id int
	folderOpen
}

// openFolder is a shell's Open all on a bookmark folder: its own bookmarks, in their
// places, each in a tab. Under openAsksFrom they open at once. From it on, nothing opens:
// the window's shell gets openFolderAsk, {id, count, title, line, yes}, shows it with the
// confirm it has, and answers openFolderAnswer {id, open}; only that answer opens them, so
// no shell opens that many without asking.
func (a *App) openFolder(w engine.WindowID, o folderOpen) {
	n := len(a.folderURLs(o.Folder))
	if n == 0 {
		return
	}
	if n < openAsksFrom {
		a.openFolderNow(w, o)
		return
	}
	if a.opens.asking == nil {
		a.opens.asking = map[engine.WindowID]heldOpen{}
	}
	a.opens.asks++
	a.opens.asking[w] = heldOpen{id: a.opens.asks, folderOpen: o}
	title, line := fmt.Sprintf("Open %d bookmarks?", n), "Each opens in a new tab."
	if o.Group {
		title, line = fmt.Sprintf("Open %d bookmarks in a group?", n), "They open as a new tab group."
	}
	a.Shell.SendTo(w, map[string]any{"t": "openFolderAsk", "openFolderAsk": map[string]any{"id": a.opens.asks, "count": n, "title": title, "line": line, "yes": "Open all"}})
}

// answerOpenFolder takes the answer to window w's question: open opens what was asked
// about, anything else drops it. An answer to a question no longer the window's does
// nothing.
func (a *App) answerOpenFolder(w engine.WindowID, id int, open bool) {
	h, ok := a.opens.asking[w]
	if !ok || h.id != id {
		return
	}
	delete(a.opens.asking, w)
	if open {
		a.openFolderNow(w, h.folderOpen)
	}
}

// folderURLs is the addresses of a folder's own bookmarks, in their places.
func (a *App) folderURLs(folder string) []string {
	var urls []string
	for _, e := range a.Bookmarks.Children(folder) {
		if e.Kind == bookmarks.KindBookmark {
			urls = append(urls, e.URL)
		}
	}
	return urls
}

// openFolderNow opens them. The first is in front: in the active tab with Here, else in a
// new tab; the rest open behind it. As a group, the rest join the first's group, starting
// one named after the folder when it is in none; a tab already in a group adds them to
// it as it is.
func (a *App) openFolderNow(w engine.WindowID, o folderOpen) {
	urls := a.folderURLs(o.Folder)
	if len(urls) == 0 {
		return
	}
	home := a.Tabs.NewTabWorkspace(w)
	first := a.Tabs.ActiveIn(w)
	if o.Here && first != 0 {
		a.Tabs.Navigate(w, urls[0])
	} else {
		first = a.Tabs.Add(w, home, urls[0], true)
	}
	t, _ := a.Tabs.Get(first)
	for _, u := range urls[1:] {
		if o.Group {
			a.Tabs.CreateWith(first, u, false)
		} else {
			a.Tabs.Add(w, home, u, false)
		}
	}
	if !o.Group || t.Group != "" || len(urls) < 2 {
		return
	}
	if made, _ := a.Tabs.Get(first); made.Group != "" {
		f, _ := a.Bookmarks.Get(o.Folder)
		name := f.Title
		a.Tabs.EditGroup(made.Group, &name, nil, nil)
	}
}
