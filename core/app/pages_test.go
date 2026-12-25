package app_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"projectb/bookmarks"
	"projectb/engine"
)

// openPage runs the action that shows a page of ours, says the page is ready, and returns
// its tab and what it hears.
func (r *rig) openPage(action, page string) (engine.TabID, <-chan []byte) {
	r.t.Helper()
	r.e.Fire(1, 0, "menu", action)
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 2 })
	tab := engine.TabID(m["active"].(float64))
	got, stop := r.e.PageFeed(tab).Subscribe()
	r.t.Cleanup(stop)
	r.e.Post(func() { r.a.PageMessage(tab, engine.Page(page), []byte(`{"t":"ready"}`)) })
	return tab, got
}

func next(t *testing.T, ch <-chan []byte, kind string) map[string]any {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case b := <-ch:
			var m map[string]any
			json.Unmarshal(b, &m)
			if m["t"] == kind {
				return m
			}
		case <-deadline:
			t.Fatalf("no %s message", kind)
		}
	}
}

func TestTheHistoryPageListsSearchesAndForgets(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.visit("https://b.test/news")
	tab, got := r.openPage("history.show", "history")
	snap := next(t, got, "snapshot")
	if items := snap["items"].([]any); len(items) != 2 {
		t.Fatalf("items = %v", items)
	}
	say := func(msg string) { r.e.Post(func() { r.a.PageMessage(tab, "history", []byte(msg)) }) }
	say(`{"t":"search","text":"news"}`)
	if items := next(t, got, "items")["items"].([]any); len(items) != 1 || items[0].(map[string]any)["url"] != "https://b.test/news" {
		t.Fatalf("search = %v", items)
	}
	say(`{"t":"delete","urls":["https://b.test/news"]}`)
	if items := next(t, got, "items")["items"].([]any); len(items) != 1 || items[0].(map[string]any)["url"] != "https://a.test/" {
		t.Fatalf("after the delete: %v", items)
	}
	say(`{"t":"clear","since":0}`)
	if items := next(t, got, "items")["items"].([]any); len(items) != 0 {
		t.Fatalf("after clear: %v", items)
	}
	// A page of ours opens an address beside itself.
	say(`{"t":"open","url":"https://c.test/"}`)
	r.waitForTab(func(tab map[string]any) bool {
		return tab["url"] == "https://c.test/" && tab["loading"] == false && tab["title"] != ""
	})
}

// Cmd+D and the star bookmark the page into the folder last saved in and have the window's
// shell show the panel for it; the panel's Enter saves a name and a folder, which the next
// bookmark goes into too. The Bookmarks page makes folders, moves entries, edits and
// removes them, a folder with all it holds (docs/bookmark-folders.md).
func TestBookmarksFromTheShellAndThePage(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.e.Fire(1, 0, "menu", "bookmarks.toggle")
	shown := func() map[string]any {
		return r.waitFor(func(m map[string]any) bool { return m["t"] == "bookmarkPanel" })["bookmarkPanel"].(map[string]any)
	}
	p := shown()
	panel := p["id"].(string)
	a, _ := r.a.Bookmarks.Get(panel)
	if a.URL != "https://a.test/" || a.Parent != "" || p["new"] != true {
		t.Fatalf("Cmd+D bookmarked %+v, panel %v", a, p)
	}
	// Again on a bookmarked page, the panel shows for the same bookmark.
	r.e.Fire(1, 0, "menu", "bookmarks.toggle")
	if again := shown(); again["id"] != panel || again["new"] != false || len(r.a.Bookmarks.List()) != 1 {
		t.Fatalf("a second Cmd+D: panel %v, %d bookmarks", again, len(r.a.Bookmarks.List()))
	}

	tab, got := r.openPage("bookmarks.show", "bookmarks")
	if b := next(t, got, "snapshot")["bookmarks"].([]any); len(b) != 1 {
		t.Fatalf("page's bookmarks = %v", b)
	}
	say := func(msg string, args ...any) {
		r.e.Post(func() { r.a.PageMessage(tab, "bookmarks", []byte(fmt.Sprintf(msg, args...))) })
	}
	say(`{"t":"newFolder","parent":"","title":"Reading"}`)
	next(t, got, "bookmarks")
	var reading string
	for _, e := range r.a.Bookmarks.All() {
		if e.Kind == "folder" {
			reading = e.ID
		}
	}
	r.shell(fmt.Sprintf(`{"t":"saveBookmark","bookmark":%q,"title":"A page","parent":%q}`, a.ID, reading))
	next(t, got, "bookmarks")
	r.shell(`{"t":"bookmark","url":"https://b.test/","title":"B"}`)
	b := shown()["id"].(string)
	if e, _ := r.a.Bookmarks.Get(b); e.Parent != reading {
		t.Fatalf("the star after a save into Reading put B in %q", e.Parent)
	}
	next(t, got, "bookmarks")

	say(`{"t":"moveBookmark","id":%q,"parent":""}`, b)
	next(t, got, "bookmarks")
	// A shell's moveBookmark, a phone's held folder's Move to…: a folder goes into another,
	// and not into itself nor into one it holds.
	say(`{"t":"newFolder","parent":"","title":"Later"}`)
	next(t, got, "bookmarks")
	var later string
	for _, e := range r.a.Bookmarks.All() {
		if e.Kind == "folder" && e.Title == "Later" {
			later = e.ID
		}
	}
	r.shell(fmt.Sprintf(`{"t":"moveBookmark","bookmark":%q,"parent":%q}`, later, reading))
	next(t, got, "bookmarks")
	if e, _ := r.a.Bookmarks.Get(later); e.Parent != reading {
		t.Fatalf("a shell's moveBookmark left Later in %q", e.Parent)
	}
	r.shell(fmt.Sprintf(`{"t":"moveBookmark","bookmark":%q,"parent":%q}`, reading, later))
	r.shell(fmt.Sprintf(`{"t":"moveBookmark","bookmark":%q,"parent":%q}`, reading, reading))
	r.shell(fmt.Sprintf(`{"t":"moveBookmark","bookmark":%q,"parent":""}`, later))
	next(t, got, "bookmarks")
	if e, _ := r.a.Bookmarks.Get(reading); e.Parent != "" {
		t.Fatalf("Reading went into itself or a folder it holds: %q", e.Parent)
	}
	if e, _ := r.a.Bookmarks.Get(later); e.Parent != "" {
		t.Fatalf("Later didn't come back to the top: %q", e.Parent)
	}
	say(`{"t":"removeBookmark","id":%q}`, later)
	next(t, got, "bookmarks")
	say(`{"t":"editBookmark","id":%q,"title":"Home","url":"https://a.test/"}`, b)
	if m := next(t, got, "error"); m["id"] != b {
		t.Fatalf("an address bookmarked already: %v", m)
	}
	say(`{"t":"editBookmark","id":%q,"title":"Bee","url":"https://b.test/"}`, b)
	next(t, got, "bookmarks")
	if e, _ := r.a.Bookmarks.Get(b); e.Parent != "" || e.Title != "Bee" {
		t.Fatalf("after the move and edit: %+v", e)
	}
	say(`{"t":"removeBookmark","id":%q}`, reading)
	if l := next(t, got, "bookmarks")["bookmarks"].([]any); len(l) != 1 || l[0].(map[string]any)["id"] != b {
		t.Fatalf("after removing Reading: %v", l)
	}
}

// A Bookmarks page that asks for a folder at a time (docs/bookmark-folders.md): its ready
// says it does without bookmarks, so its snapshot has the folders and no bookmarks; a folder
// it shows comes as bookmarkFolder, again when that folder changes and not when another
// does; a change sends it the folders and never the whole tree; a search finds a hundred at
// a time, and its edits still work. A page whose ready names nothing still gets the whole
// tree, as TestBookmarksFromTheShellAndThePage checks.
func TestABookmarksPageAsksForAFolderAtATime(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	var trips string
	r.main(func() {
		var nodes []bookmarks.Node
		for i := range 150 {
			nodes = append(nodes, bookmarks.Node{Title: fmt.Sprintf("Place %d", i), URL: fmt.Sprintf("https://place%d.example/", i)})
		}
		r.a.Bookmarks.Import(bookmarks.Top, []bookmarks.Node{{Title: "Trips", Children: nodes}, {Title: "News", URL: "https://news.example/"}})
		for _, f := range r.a.Bookmarks.FolderList() {
			if f.Title == "Trips" {
				trips = f.ID
			}
		}
	})
	r.e.Fire(1, 0, "menu", "bookmarks.show")
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 2 })
	tab := engine.TabID(m["active"].(float64))
	got, stop := r.e.PageFeed(tab).Subscribe()
	defer stop()
	say := func(msg string, args ...any) {
		r.e.Post(func() { r.a.PageMessage(tab, "bookmarks", []byte(fmt.Sprintf(msg, args...))) })
	}
	say(`{"t":"ready","without":["bookmarks"]}`)
	snap := next(t, got, "snapshot")
	if _, ok := snap["bookmarks"]; ok {
		t.Fatalf("a page without bookmarks got them")
	}
	if f := snap["bookmarkFolders"].([]any); len(f) != 2 || f[1].(map[string]any)["count"] != 150.0 {
		t.Fatalf("bookmarkFolders = %v", f)
	}

	say(`{"t":"showFolders","folders":[%q]}`, trips)
	shown := next(t, got, "bookmarkFolder")
	if shown["id"] != trips || len(shown["entries"].([]any)) != 150 {
		t.Fatalf("Trips came as %v with %d entries", shown["id"], len(shown["entries"].([]any)))
	}
	// A change outside Trips sends the folders and not Trips again; one in it sends Trips.
	say(`{"t":"newFolder","parent":"","title":"Reading"}`)
	next(t, got, "bookmarkFolders")
	say(`{"t":"editBookmark","id":%q,"title":"Journeys","url":""}`, trips)
	for {
		select {
		case b := <-got:
			var m map[string]any
			json.Unmarshal(b, &m)
			switch m["t"] {
			case "bookmarks":
				t.Fatalf("a page at a time was sent the whole tree")
			case "bookmarkFolder":
				t.Fatalf("Trips was sent again for a change outside it")
			}
			if m["t"] == "bookmarkFolders" {
				goto renamed
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no bookmarkFolders after a rename")
		}
	}
renamed:
	var place string
	r.main(func() {
		for _, e := range r.a.Bookmarks.Children(trips) {
			if e.Title == "Place 7" {
				place = e.ID
			}
		}
	})
	say(`{"t":"removeBookmark","id":%q}`, place)
	if again := next(t, got, "bookmarkFolder"); again["id"] != trips || len(again["entries"].([]any)) != 149 {
		t.Fatalf("after a removal in Trips: %v", again["id"])
	}

	say(`{"t":"bookmarkSearch","id":3,"text":"place","folder":""}`)
	found := next(t, got, "bookmarkSearch")
	if found["id"] != 3.0 || len(found["found"].([]any)) != 100 || found["more"] != true {
		t.Fatalf("search: id %v, %d found, more %v", found["id"], len(found["found"].([]any)), found["more"])
	}
}

func TestTheDownloadsPageListsAndActs(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })

	tab, got := r.openPage("downloads.show", "downloads")
	snap := next(t, got, "snapshot")
	list := snap["downloads"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["name"] != "report.pdf" {
		t.Fatalf("the page's downloads = %v", list)
	}
	// The platform names its Show in Finder, Show in folder off the Mac.
	if snap["platform"] != r.a.Commands.Platform() {
		t.Fatalf("the page's platform = %v, want %q", snap["platform"], r.a.Commands.Platform())
	}
	say := func(msg string) { r.e.Post(func() { r.a.PageMessage(tab, "downloads", []byte(msg)) }) }
	say(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, list[0].(map[string]any)["id"]))
	r.e.Settle()
	if opened, urls := r.sys.Opened(), r.urls(); len(opened) != 1 || !strings.HasSuffix(opened[0], "/report.pdf") || slices.ContainsFunc(urls, func(u string) bool { return strings.HasSuffix(u, "/report.pdf") }) {
		t.Fatalf("Open from the page opened %v with the OS, tabs %v; want the OS alone", opened, urls)
	}
	// Share, from a phone's ⋮, hands the file to the system's share sheet.
	say(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"share"}`, list[0].(map[string]any)["id"]))
	r.e.Settle()
	if shared := r.e.Shared(); !strings.HasSuffix(shared, "report.pdf") {
		t.Fatalf("Share from the page shared %q", shared)
	}
	// Clear empties the list, and the page hears of it as of any change.
	say(`{"t":"clearDownloads"}`)
	if list := next(t, got, "downloads")["downloads"].([]any); len(list) != 0 {
		t.Fatalf("after Clear: %v", list)
	}
	// A phone's ← closes the page's tab, the tab used before taking its place.
	say(`{"t":"close"}`)
	r.e.Settle()
	var still bool
	r.e.Post(func() { _, still = r.a.Tabs.Get(tab) })
	r.e.Settle()
	if still {
		t.Fatal("← left the Downloads page's tab open")
	}
}

// A phone's Delete, from a download's ⋮: it deletes the download's copy and takes it off the
// list.
func TestTheDownloadsPageDeletes(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	tab, got := r.openPage("downloads.show", "downloads")
	id := next(t, got, "snapshot")["downloads"].([]any)[0].(map[string]any)["id"]
	r.e.Post(func() { r.a.PageMessage(tab, "downloads", []byte(fmt.Sprintf(`{"t":"deleteDownload","id":%v}`, id))) })
	if list := next(t, got, "downloads")["downloads"].([]any); len(list) != 0 {
		t.Fatalf("after Delete: %v", list)
	}
	if deleted := r.e.Deleted(); len(deleted) != 1 || !strings.HasSuffix(deleted[0], "report.pdf") {
		t.Fatalf("the engine deleted %v", deleted)
	}
}

// The Bookmarks page gets the density in its snapshot, Compact at first, and each change.
func TestTheBookmarksPageHearsTheDensity(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.e.Fire(1, 0, "menu", "bookmarks.show")
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 2 })
	tab := engine.TabID(m["active"].(float64))
	got, stop := r.e.PageFeed(tab).Subscribe()
	defer stop()
	r.e.Post(func() { r.a.PageMessage(tab, "bookmarks", []byte(`{"t":"ready","without":["bookmarks"]}`)) })
	if d := next(t, got, "snapshot")["density"]; d != "compact" {
		t.Fatalf("the snapshot's density is %v", d)
	}
	r.main(func() { r.a.Prefs.SetDensity("list") })
	if d := next(t, got, "density")["density"]; d != "list" {
		t.Fatalf("a change sends %v", d)
	}
}
