package app

import (
	"bytes"
	"encoding/json"
	"slices"

	"projectb/engine"
	"projectb/tabs"
)

// folderPage is how many bookmarks a search answers at a time.
const folderPage = 100

// shellFolders is what a shell that asks for a folder at a time is told
// (docs/bookmark-folders.md, "A folder at a time"): every folder, with its count and first
// sites, as bookmarkFolders; which of its window's tabs are bookmarked, as bookmarkedTabs;
// each folder it shows, as bookmarkFolder, again when that folder changes; and what a
// bookmarkSearch finds. Every answer comes from the bookmarks' index, made once a change.
type shellFolders struct {
	a *App
	// views is the folders each window's shell shows.
	views *folderViews[engine.WindowID]
	// marked is the tabs each window's shell was last told are bookmarked.
	marked map[engine.WindowID][]engine.TabID
}

func (a *App) bookmarkFolders() *shellFolders {
	f := &shellFolders{a: a, views: newFolderViews(a, func(w engine.WindowID, v any) { a.Shell.SendTo(w, v) }), marked: map[engine.WindowID][]engine.TabID{}}
	a.Tabs.OnChanged(func(t tabs.Tab) { f.tell(a.Tabs.WindowOf(t.ID)) })
	a.Tabs.OnListChanged(func() {
		for _, w := range a.Window.Windows() {
			f.tell(w)
		}
	})
	return f
}

// snapshot adds window w's part to its snapshot.
func (f *shellFolders) snapshot(w engine.WindowID, into map[string]any) {
	into["bookmarkFolders"] = f.a.Bookmarks.FolderList()
	f.marked[w] = f.bookmarked(w)
	into["bookmarkedTabs"] = f.marked[w]
	f.views.forget(w)
}

// changed tells every shell what a change to the bookmarks changed for it.
func (f *shellFolders) changed() {
	f.a.Shell.Send(map[string]any{"t": "bookmarkFolders", "bookmarkFolders": f.a.Bookmarks.FolderList()})
	f.views.changed()
	for _, w := range f.a.Window.Windows() {
		f.tell(w)
	}
}

// tell sends window w's shell which of its tabs are bookmarked, when that changed.
func (f *shellFolders) tell(w engine.WindowID) {
	if w == 0 || !f.a.Shell.WantedBy(w, "bookmarkedTabs") {
		return
	}
	now := f.bookmarked(w)
	if slices.Equal(now, f.marked[w]) {
		return
	}
	f.marked[w] = now
	f.a.Shell.SendTo(w, map[string]any{"t": "bookmarkedTabs", "bookmarkedTabs": now})
}

// bookmarked is window w's tabs whose address is bookmarked.
func (f *shellFolders) bookmarked(w engine.WindowID) []engine.TabID {
	out := []engine.TabID{}
	for _, t := range f.a.Tabs.AllIn(w) {
		if t.URL != "" && f.a.Bookmarks.Has(t.URL) {
			out = append(out, t.ID)
		}
	}
	return out
}

// handle takes showFolders and bookmarkSearch from window w's shell (folderViews.handle).
func (f *shellFolders) handle(w engine.WindowID, t string, msg []byte) bool {
	return f.views.handle(w, t, msg)
}

// folderViews is what each of those that ask for a folder at a time, a window's shell or a
// tab's Bookmarks page by its key, shows, with what it was last sent of each folder, and
// how to send it.
type folderViews[K comparable] struct {
	a     *App
	shown map[K]map[string][]byte
	send  func(K, any)
}

func newFolderViews[K comparable](a *App, send func(K, any)) *folderViews[K] {
	return &folderViews[K]{a: a, shown: map[K]map[string][]byte{}, send: send}
}

// forget drops what k shows: one that starts again is sent a folder once it asks again.
func (v *folderViews[K]) forget(k K) { delete(v.shown, k) }

// changed sends each the folders it shows that a change to the bookmarks changed.
func (v *folderViews[K]) changed() {
	for k, shown := range v.shown {
		for id, sent := range shown {
			v.folder(k, id, sent)
		}
	}
}

// folder sends k folder id's entries, unless they are what it was sent.
func (v *folderViews[K]) folder(k K, id string, sent []byte) {
	b, _ := json.Marshal(v.a.Bookmarks.Children(id))
	if sent != nil && bytes.Equal(b, sent) {
		return
	}
	v.shown[k][id] = b
	v.send(k, map[string]any{"t": "bookmarkFolder", "id": id, "entries": json.RawMessage(b)})
}

// handle takes showFolders {folders}, the folders k shows now, and bookmarkSearch {id,
// text, folder, from, limit}. It says whether the message was one of them.
func (v *folderViews[K]) handle(k K, t string, msg []byte) bool {
	switch t {
	case "showFolders":
		var c struct {
			Folders []string `json:"folders"`
		}
		json.Unmarshal(msg, &c)
		old := v.shown[k]
		v.shown[k] = map[string][]byte{}
		for _, id := range c.Folders {
			// One it has keeps what it was sent: it is sent again only once changed.
			v.folder(k, id, old[id])
		}
	case "bookmarkSearch":
		var c struct {
			ID     int64  `json:"id"`
			Text   string `json:"text"`
			Folder string `json:"folder"`
			From   int    `json:"from"`
			// Limit is how many at most, a hundred when left out: a shell that searches every
			// bookmark itself, as Standard's command box does, asks for them all once.
			Limit int `json:"limit"`
		}
		json.Unmarshal(msg, &c)
		limit := folderPage
		if c.Limit > 0 {
			limit = c.Limit
		}
		found, more := v.a.Bookmarks.Search(c.Text, c.Folder, max(c.From, 0), limit)
		v.send(k, map[string]any{"t": "bookmarkSearch", "id": c.ID, "found": found, "more": more})
	default:
		return false
	}
	return true
}
