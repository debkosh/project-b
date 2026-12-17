package app_test

import (
	"fmt"
	"slices"
	"testing"

	"projectb/bookmarks"
)

// A shell that asks for a folder at a time (docs/bookmark-folders.md): its ready says it
// does without bookmarks, so its snapshot has the folders with their counts and first sites,
// and which tabs are bookmarked, and no bookmarks; a folder it shows comes as
// bookmarkFolder, again when that folder changes and not when another does; a star tells it
// the tab is bookmarked; a search finds a hundred at a time. A shell whose ready names
// nothing still gets the whole tree, at its snapshot and at a change.
func TestAShellAsksForAFolderAtATime(t *testing.T) {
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
	// The plain shell first, as every shell was.
	r.shell(`{"t":"ready"}`)
	// The snapshot of this ready, not the start's, which came before the bookmarks.
	snap := r.waitFor(func(m map[string]any) bool {
		list, _ := m["bookmarks"].([]any)
		return m["t"] == "snapshot" && len(list) > 0
	})
	if list, _ := snap["bookmarks"].([]any); len(list) != 152 {
		t.Fatalf("a plain shell's snapshot has %d bookmarks, want the whole tree, 152", len(list))
	}

	r.shell(`{"t":"ready","without":["bookmarks"]}`)
	snap = r.waitFor(func(m map[string]any) bool { return m["t"] == "snapshot" })
	if _, ok := snap["bookmarks"]; ok {
		t.Fatalf("a shell without bookmarks got them")
	}
	folders, _ := snap["bookmarkFolders"].([]any)
	if len(folders) != 2 {
		t.Fatalf("bookmarkFolders %v, want the top and Trips", folders)
	}
	top, trip := folders[0].(map[string]any), folders[1].(map[string]any)
	if top["id"] != "" || top["count"] != 151.0 || trip["count"] != 150.0 || len(trip["sites"].([]any)) != 4 || trip["own"] != 4.0 || trip["sites"].([]any)[0].(map[string]any)["url"] != "https://place0.example/" || top["own"] != 1.0 {
		t.Fatalf("the folders' counts and sites: %v", folders)
	}
	if tabs, ok := snap["bookmarkedTabs"].([]any); !ok || len(tabs) != 0 {
		t.Fatalf("bookmarkedTabs %v, want none", snap["bookmarkedTabs"])
	}

	r.shell(`{"t":"showFolders","folders":["", "` + trips + `"]}`)
	got := map[string]int{}
	for len(got) < 2 {
		m := r.waitFor(func(m map[string]any) bool { return m["t"] == "bookmarkFolder" })
		got[m["id"].(string)] = len(m["entries"].([]any))
	}
	if got[""] != 2 || got[trips] != 150 {
		t.Fatalf("folders shown: %v, want the top's 2 and Trips' 150", got)
	}

	// A star on the page: it goes into the folder last saved in, the top, so the top is sent
	// again and Trips isn't, and the tab is bookmarked.
	r.visit("https://news.example/")
	// What visit read past had bookmarkedTabs: a snapshot again says it.
	r.shell(`{"t":"ready","without":["bookmarks"]}`)
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "snapshot" })
	if len(m["bookmarkedTabs"].([]any)) != 1 {
		t.Fatalf("a tab on a bookmarked page: %v", m["bookmarkedTabs"])
	}
	// A shell reloaded shows its folders again.
	r.shell(`{"t":"showFolders","folders":["", "` + trips + `"]}`)
	for range 2 {
		r.waitFor(func(m map[string]any) bool { return m["t"] == "bookmarkFolder" })
	}
	r.shell(`{"t":"bookmark","url":"https://new.example/","title":"New"}`)
	m = r.waitFor(func(m map[string]any) bool { return m["t"] == "bookmarkFolder" || m["t"] == "bookmarkPanel" })
	for m["t"] != "bookmarkFolder" {
		if p := m["bookmarkPanel"].(map[string]any); p["bookmark"].(map[string]any)["url"] != "https://new.example/" {
			t.Fatalf("the panel's bookmark: %v", p)
		}
		m = r.waitFor(func(m map[string]any) bool { return m["t"] == "bookmarkFolder" })
	}
	if m["id"] != "" || len(m["entries"].([]any)) != 3 {
		t.Fatalf("after a star, %v", m)
	}

	// A search, a hundred at a time.
	r.shell(`{"t":"bookmarkSearch","id":7,"text":"place","folder":""}`)
	m = r.waitFor(func(m map[string]any) bool { return m["t"] == "bookmarkSearch" })
	if m["id"] != 7.0 || len(m["found"].([]any)) != 100 || m["more"] != true {
		t.Fatalf("a search: id %v, %d found, more %v", m["id"], len(m["found"].([]any)), m["more"])
	}
	for _, s := range []struct {
		text string
		want int
		has  bool // Place 21, which has the 1 but not "place 1".
	}{
		{"place 1", 61, false}, // As typed: Place 1, 10 to 19, and 100 to 149.
		{"1 place", 69, true},  // No title has it as typed, so each word alone: 21, 31 and on to 91 too.
	} {
		r.shell(`{"t":"bookmarkSearch","id":8,"text":"` + s.text + `","folder":"` + trips + `","from":0}`)
		m = r.waitFor(func(m map[string]any) bool { return m["t"] == "bookmarkSearch" })
		var titles []string
		for _, e := range m["found"].([]any) {
			titles = append(titles, e.(map[string]any)["title"].(string))
		}
		if len(titles) != s.want || !slices.Contains(titles, "Place 149") || slices.Contains(titles, "Place 21") != s.has || m["more"] != false {
			t.Fatalf("%q in Trips: %d found, more %v, want %d", s.text, len(titles), m["more"], s.want)
		}
	}
}
