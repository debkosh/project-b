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
	// shown is the folders each window's shell shows, with what it was last sent of each.
	shown map[engine.WindowID]map[string][]byte
	// marked is the tabs each window's shell was last told are bookmarked.
	marked map[engine.WindowID][]engine.TabID
}

func (a *App) bookmarkFolders() *shellFolders {
	f := &shellFolders{a: a, shown: map[engine.WindowID]map[string][]byte{}, marked: map[engine.WindowID][]engine.TabID{}}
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
	delete(f.shown, w)
}

// changed tells every shell what a change to the bookmarks changed for it.
func (f *shellFolders) changed() {
	f.a.Shell.Send(map[string]any{"t": "bookmarkFolders", "bookmarkFolders": f.a.Bookmarks.FolderList()})
	for w, shown := range f.shown {
		for id, sent := range shown {
			f.folder(w, id, sent)
		}
	}
	for _, w := range f.a.Window.Windows() {
		f.tell(w)
	}
}

// folder sends window w's shell folder id's entries, unless they are what it was sent.
func (f *shellFolders) folder(w engine.WindowID, id string, sent []byte) {
	b, _ := json.Marshal(f.a.Bookmarks.Children(id))
	if sent != nil && bytes.Equal(b, sent) {
		return
	}
	f.shown[w][id] = b
	f.a.Shell.SendTo(w, map[string]any{"t": "bookmarkFolder", "id": id, "entries": json.RawMessage(b)})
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

// handle takes showFolders {folders}, the folders a shell shows now, and bookmarkSearch {id,
// text, folder, from, limit}. It says whether the message was one of them.
func (f *shellFolders) handle(w engine.WindowID, t string, msg []byte) bool {
	switch t {
	case "showFolders":
		var c struct {
			Folders []string `json:"folders"`
		}
		json.Unmarshal(msg, &c)
		old := f.shown[w]
		f.shown[w] = map[string][]byte{}
		for _, id := range c.Folders {
			// One it has keeps what it was sent: it is sent again only once changed.
			f.folder(w, id, old[id])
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
		found, more := f.a.Bookmarks.Search(c.Text, c.Folder, max(c.From, 0), limit)
		f.a.Shell.SendTo(w, map[string]any{"t": "bookmarkSearch", "id": c.ID, "found": found, "more": more})
	default:
		return false
	}
	return true
}
