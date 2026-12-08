package app

import (
	"encoding/json"

	"projectb/engine"
	"projectb/shell"
	"projectb/timeline"
)

// bookmarkMessage is what the Bookmarks page sends about an entry: its id, a title and
// address, and a folder. The star's panel names its bookmark as bookmark, as a shell's
// message has a number for id.
type bookmarkMessage struct {
	T        string `json:"t"`
	ID       string `json:"id"`
	Bookmark string `json:"bookmark"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Parent   string `json:"parent"`
}

// openFolderMessage is a shell's Open all and the answer to its question (open_folder.go).
type openFolderMessage struct {
	Bookmark string `json:"bookmark"`
	Group    bool   `json:"asGroup"`
	Here     bool   `json:"here"`
	ID       int    `json:"id"`
	Open     bool   `json:"open"`
}

// bookmarksShellPart gives every shell the profile's bookmarks and folders, for the star on
// an address that is bookmarked and the panel it opens, and takes what they do
// (docs/bookmark-folders.md): bookmark {url, title}, the star, bookmarks the page into the
// folder last saved in and shows the panel; saveBookmark {bookmark, title, parent}, the panel's
// Enter; removeBookmark {bookmark}, its Remove; renameBookmark {bookmark, title}, a folder's
// Rename on a phone's new tab page; moveBookmark {bookmark, parent}, its Move to…, which
// the store refuses for a folder into itself or one it holds; openFolder {bookmark, asGroup,
// here}, a folder's Open all, and openFolderAnswer {id, open}, the answer to the question
// Go asks first of a big one (open_folder.go).
func (a *App) bookmarksShellPart(e engine.Engine) shell.Part {
	folders := a.bookmarkFolders()
	a.Bookmarks.OnChanged(func() {
		// The whole tree only while a shell takes it: one that asks for a folder at a time
		// does without it (docs/bookmark-folders.md, "A folder at a time").
		if a.Shell.Wanted("bookmarks") {
			a.Shell.Send(map[string]any{"t": "bookmarks", "bookmarks": a.Bookmarks.All()})
		}
		folders.changed()
	})
	return shell.Part{
		Snapshot: func(into map[string]any) {
			if a.Shell.Wanted("bookmarks") {
				into["bookmarks"] = a.Bookmarks.All()
			}
			folders.snapshot(a.Shell.Snapshotting(), into)
		},
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			if folders.handle(w, t, msg) {
				return true
			}
			var m bookmarkMessage
			switch t {
			case "bookmark":
				json.Unmarshal(msg, &m)
				a.bookmarkPage(e, w, m.Title, m.URL)
			case "saveBookmark":
				json.Unmarshal(msg, &m)
				if err := a.Bookmarks.Save(m.Bookmark, m.Title, m.Parent); err != nil {
					timeline.Warnf("%v", err)
				}
			case "removeBookmark":
				json.Unmarshal(msg, &m)
				a.Bookmarks.Remove(m.Bookmark)
			case "renameBookmark":
				// A folder's new name, or a bookmark's, from a phone's held tile.
				json.Unmarshal(msg, &m)
				b, ok := a.Bookmarks.Get(m.Bookmark)
				if !ok {
					return true
				}
				if err := a.Bookmarks.Edit(m.Bookmark, m.Title, b.URL); err != nil {
					timeline.Warnf("%v", err)
				}
			case "moveBookmark":
				// A folder, or a bookmark, into another folder, from a phone's held tile.
				json.Unmarshal(msg, &m)
				if err := a.Bookmarks.Move(m.Bookmark, m.Parent); err != nil {
					timeline.Warnf("%v", err)
				}
			case "openFolder":
				var o openFolderMessage
				json.Unmarshal(msg, &o)
				a.openFolder(w, folderOpen{Folder: o.Bookmark, Group: o.Group, Here: o.Here})
			case "openFolderAnswer":
				var o openFolderMessage
				json.Unmarshal(msg, &o)
				a.answerOpenFolder(w, o.ID, o.Open)
			default:
				return false
			}
			return true
		},
	}
}

// bookmarkPage bookmarks an address into the folder last saved in, or finds its bookmark,
// and has window w's shell show the star's panel for it, bookmarkPanel {id, new, bookmark}, with the
// focus, so the panel's Enter and Escape reach it. A shell with no panel has the bookmark
// saved all the same.
func (a *App) bookmarkPage(e engine.Engine, w engine.WindowID, title, url string) {
	added := !a.Bookmarks.Has(url)
	b, err := a.Bookmarks.Add(title, url)
	if err != nil {
		timeline.Warnf("%v", err)
		return
	}
	e.FocusShell(w)
	a.Shell.SendTo(w, map[string]any{"t": "bookmarkPanel", "bookmarkPanel": map[string]any{"id": b.ID, "new": added, "bookmark": b}})
}
