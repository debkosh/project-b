package app

import (
	"encoding/json"
	"slices"
	"time"

	"projectb/downloads"
	"projectb/engine"
	"projectb/history"
	"projectb/sites"
	"projectb/timeline"
	"projectb/tones"
)

// The History, Bookmarks and Downloads pages (docs/daily-driver.md): pages of ours, each in
// a tab of ours, one per window. Go keeps what they show; each page asks for it and sends back what
// the user does.

// historyPage is how many visits the history page shows at a time.
const historyPage = 100

// ourPages keeps which tabs show the History, Bookmarks and Downloads pages, to send them
// changes.
type ourPages struct {
	a     *App
	e     engine.Engine
	shown map[engine.TabID]engine.Page
	// atATime is the Bookmarks pages that said on ready they do without the whole tree, and
	// views the folders each of them shows (docs/bookmark-folders.md, "A folder at a time").
	atATime map[engine.TabID]bool
	views   *folderViews[engine.TabID]
}

func newOurPages(a *App, e engine.Engine) *ourPages {
	p := &ourPages{a: a, e: e, shown: map[engine.TabID]engine.Page{}, atATime: map[engine.TabID]bool{}}
	p.views = newFolderViews(a, p.send)
	a.Prefs.OnThemeChanged(func(t string) { p.sendAll("", map[string]any{"t": "theme", "theme": t}) })
	// The Bookmarks page on a phone draws its entries as the density says.
	a.Prefs.OnDensityChanged(func(d, _ string) { p.sendAll("bookmarks", map[string]any{"t": "density", "density": d}) })
	a.Window.OnColorChanged(func(c string) { p.sendAll("", map[string]any{"t": "tones", "tones": tones.Of(c)}) })
	a.Bookmarks.OnChanged(p.bookmarksChanged)
	a.Downloads.OnChanged(func() { p.sendAll("downloads", map[string]any{"t": "downloads", "downloads": a.Downloads.List()}) })
	a.Downloads.OnProgress(func(d downloads.Item) { p.sendAll("downloads", map[string]any{"t": "download", "download": d}) })
	return p
}

func (p *ourPages) send(tab engine.TabID, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		timeline.Errorf("pages: %v", err)
		return
	}
	p.e.SendToPage(tab, sites.WithNames(b))
}

// sendAll sends to every tab showing page, or every one of these pages for "", forgetting
// the tabs gone.
// items sends the history page its first page of items for text, after a change.
func (p *ourPages) items(tab engine.TabID, text string) {
	p.a.History.List(text, 0, historyPage, func(items []history.Entry) {
		p.send(tab, map[string]any{"t": "items", "text": text, "items": items})
	})
}

func (p *ourPages) sendAll(page engine.Page, v any) {
	for tab, shown := range p.shown {
		if !p.live(tab) {
			continue
		}
		if page == "" || shown == page {
			p.send(tab, v)
		}
	}
}

// live says whether tab is still there, forgetting it if not.
func (p *ourPages) live(tab engine.TabID) bool {
	if _, ok := p.a.Tabs.Get(tab); ok {
		return true
	}
	delete(p.shown, tab)
	delete(p.atATime, tab)
	p.views.forget(tab)
	return false
}

// bookmarksChanged sends each Bookmarks page what a change to the bookmarks changed for it:
// the whole tree, or to one that asks for a folder at a time the folders, and those it shows
// that changed. Each list is made only if a page takes it.
func (p *ourPages) bookmarksChanged() {
	var whole, folders map[string]any
	for tab, shown := range p.shown {
		if shown != "bookmarks" || !p.live(tab) {
			continue
		}
		if p.atATime[tab] {
			if folders == nil {
				folders = map[string]any{"t": "bookmarkFolders", "bookmarkFolders": p.a.Bookmarks.FolderList()}
			}
			p.send(tab, folders)
		} else {
			if whole == nil {
				whole = map[string]any{"t": "bookmarks", "bookmarks": p.a.Bookmarks.All()}
			}
			p.send(tab, whole)
		}
	}
	p.views.changed()
}

// pageMessage is what the pages send: t, and what each needs of text, a time, the
// addresses, a download's id, an address, and what to do to a download. What the
// Bookmarks page sends is a bookmarkMessage.
type pageMessage struct {
	T      string   `json:"t"`
	Text   string   `json:"text"`
	Before int64    `json:"before"`
	Since  int64    `json:"since"`
	URLs   []string `json:"urls"`
	ID     int      `json:"id"`
	URL    string   `json:"url"`
	Action string   `json:"action"`
	// Without, on the Bookmarks page's ready, is what it does without: "bookmarks", the whole
	// tree, for a page that asks for a folder at a time.
	Without []string `json:"without"`
}

func (p *ourPages) handle(tab engine.TabID, page engine.Page, msg []byte) {
	if page == "bookmarks" && p.handleBookmarks(tab, msg) {
		return
	}
	var m pageMessage
	if err := json.Unmarshal(msg, &m); err != nil {
		timeline.Warnf("pages: bad message from %s: %v", page, err)
		return
	}
	if m.T == "timeline" {
		timeline.FromPage(string(page), msg)
		return
	}
	if m.T == "ready" {
		p.shown[tab] = page
		snapshot := map[string]any{"t": "snapshot", "theme": p.a.Prefs.Theme(), "tones": tones.Of(p.a.Window.Color())}
		switch page {
		case "history":
			p.a.History.List("", 0, historyPage, func(items []history.Entry) {
				snapshot["items"] = items
				snapshot["now"] = time.Now().Unix()
				p.send(tab, snapshot)
			})
			return
		case "downloads":
			snapshot["downloads"] = p.a.Downloads.List()
			// For the name of Show in Finder, which is Show in folder off the Mac.
			snapshot["platform"] = p.a.Commands.Platform()
		default:
			snapshot["density"] = p.a.Prefs.Density()
			p.views.forget(tab)
			p.atATime[tab] = slices.Contains(m.Without, "bookmarks")
			if p.atATime[tab] {
				snapshot["bookmarkFolders"] = p.a.Bookmarks.FolderList()
			} else {
				snapshot["bookmarks"] = p.a.Bookmarks.All()
			}
		}
		p.send(tab, snapshot)
		return
	}
	switch m.T {
	case "open":
		// A page of ours opens an address beside itself, in a new tab of the workspace.
		if t, ok := p.a.Tabs.Get(tab); ok && m.URL != "" {
			p.a.Tabs.OpenFrom(tab, m.URL, t.Workspace, true)
		}
	// A held row's Copy link and Share, on a phone: the page's own clipboard write wants a
	// click the sheet's tap may not count as, and the share sheet is the system's.
	case "copyLink":
		p.e.WriteClipboard(m.URL)
	case "shareLink":
		p.e.ShareText(p.a.Tabs.WindowOf(tab), m.URL)
	case "search", "more":
		p.a.History.List(m.Text, m.Before, historyPage, func(items []history.Entry) {
			p.send(tab, map[string]any{"t": "items", "text": m.Text, "before": m.Before, "items": items})
		})
	case "delete":
		// The list comes after the delete: history's jobs run in the order asked.
		p.a.History.Delete(m.URLs...)
		p.items(tab, m.Text)
	case "clear":
		p.a.History.Clear(m.Since)
		p.items(tab, m.Text)
	case "downloadAction":
		if m.Action == "share" {
			// The system's share sheet, on the page's window.
			p.a.Downloads.Share(m.ID, p.a.Tabs.WindowOf(tab))
		} else if m.Action == "report" {
			p.a.reportPages.downloadDetails(p.a.Tabs.WindowOf(tab), m.ID)
		} else {
			p.a.Downloads.Act(m.ID, m.Action)
		}
	case "deleteDownload":
		p.a.Downloads.Delete(m.ID)
	case "close":
		// A page's own ← on a phone: as the back key does on a tab with no history, the
		// tab used before takes its place.
		p.a.Tabs.CloseToRecent(tab)
	case "clearDownloads":
		p.a.Downloads.Clear(0)
	default:
		timeline.Warnf("pages: %s sent %q, which it has no use for", page, m.T)
	}
}

// handleBookmarks does what the Bookmarks page asks of the tree (docs/bookmark-folders.md):
// editBookmark {id, title, url} renames a folder or edits a bookmark, moveBookmark {id,
// parent} moves an entry first into a folder, newFolder {parent, title} makes one there,
// and removeBookmark {id} takes an entry away with all it holds. A refusal goes back to
// the page as error {id, error}. A page that asks for a folder at a time also sends
// showFolders and bookmarkSearch, as a shell does (folderViews.handle). It says whether the
// message was one of these.
func (p *ourPages) handleBookmarks(tab engine.TabID, msg []byte) bool {
	var t struct {
		T string `json:"t"`
	}
	json.Unmarshal(msg, &t)
	if p.views.handle(tab, t.T, msg) {
		return true
	}
	var m bookmarkMessage
	if err := json.Unmarshal(msg, &m); err != nil {
		timeline.Warnf("pages: bad message from bookmarks: %v", err)
		return true
	}
	var err error
	switch m.T {
	case "editBookmark":
		err = p.a.Bookmarks.Edit(m.ID, m.Title, m.URL)
	case "moveBookmark":
		err = p.a.Bookmarks.Move(m.ID, m.Parent)
	case "newFolder":
		_, err = p.a.Bookmarks.NewFolder(m.Parent, m.Title)
	case "removeBookmark":
		p.a.Bookmarks.Remove(m.ID)
	default:
		return false
	}
	if err != nil {
		p.send(tab, map[string]any{"t": "error", "id": m.ID, "error": err.Error()})
	}
	return true
}
