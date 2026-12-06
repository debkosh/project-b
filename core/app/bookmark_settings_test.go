package app_test

import (
	"projectb/prefs"
	"testing"
)

// Settings' Bookmarks: the page's snapshot has the prefs, the folders as bookmarkFolders and
// every entry as bookmarks; a pref it sets by name reaches the page and the shells as prefs,
// and is kept; a new folder reaches the page as bookmarkFolders, for the bar's folder list,
// and as bookmarks with the bookmark. A page that does without bookmarks, as ours does, gets
// the folders alone: thousands of bookmarks made the page's snapshot a megabyte.
func TestSettingsSetsWhereBookmarksShow(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir)
	defer r.stop()
	got, snap := r.openSettings()
	if p, _ := snap["prefs"].(map[string]any); p == nil || p["bookmarksNewTab"] != true || p["bookmarksBar"] != false {
		t.Fatalf("the snapshot's prefs are %v", snap["prefs"])
	}
	if _, ok := snap["bookmarks"].([]any); !ok {
		t.Fatalf("the snapshot's bookmarks are %v", snap["bookmarks"])
	}
	if _, ok := snap["bookmarkFolders"].([]any); !ok {
		t.Fatalf("the snapshot's bookmarkFolders are %v", snap["bookmarkFolders"])
	}
	r.settings(`{"t":"setPref","name":"bookmarksBar","value":"true"}`)
	m := r.waitOn(got, func(m map[string]any) bool { return m["t"] == "prefs" })
	if p := m["prefs"].(map[string]any); p["bookmarksBar"] != true {
		t.Fatalf("the page's prefs after setPref: %v", p)
	}
	r.waitFor(func(m map[string]any) bool {
		p, _ := m["prefs"].(map[string]any)
		return m["t"] == "prefs" && p["bookmarksBar"] == true
	})
	var folder string
	r.e.Post(func() {
		if _, err := r.a.Bookmarks.Add("A page", "https://a.example.com/"); err != nil {
			t.Error(err)
		}
		f, err := r.a.Bookmarks.NewFolder("", "Recipes")
		if err != nil {
			t.Error(err)
		}
		folder = f.ID
	})
	r.e.Settle()
	m = r.waitOn(got, func(m map[string]any) bool {
		list, _ := m["bookmarkFolders"].([]any)
		return m["t"] == "bookmarkFolders" && len(list) > 0
	})
	if list := m["bookmarkFolders"].([]any); len(list) != 1 || list[0].(map[string]any)["kind"] != "folder" {
		t.Fatalf("the page's bookmarkFolders: %v", list)
	}
	m = r.waitOn(got, func(m map[string]any) bool {
		list, _ := m["bookmarks"].([]any)
		return m["t"] == "bookmarks" && len(list) == 2
	})
	r.settings(`{"t":"setPref","name":"bookmarksBarFolder","value":"` + folder + `"}`)
	r.waitOn(got, func(m map[string]any) bool {
		p, _ := m["prefs"].(map[string]any)
		return m["t"] == "prefs" && p["bookmarksBarFolder"] == folder
	})
	r.flushPrefs()
	if p := prefs.New(dir).All(); !p.BookmarksBar || p.BookmarksBarFolder != folder {
		t.Fatalf("kept %+v", p)
	}

	// Ready again, without bookmarks: none in the snapshot, and none after a change, which
	// the folders still tell.
	r.settings(`{"t":"ready","without":["bookmarks"]}`)
	snap = r.waitOn(got, func(m map[string]any) bool { return m["t"] == "snapshot" })
	if _, ok := snap["bookmarks"]; ok || snap["bookmarkFolders"] == nil {
		t.Fatalf("a page without bookmarks got bookmarks %v, bookmarkFolders %v", snap["bookmarks"], snap["bookmarkFolders"])
	}
	r.e.Post(func() { r.a.Bookmarks.NewFolder("", "Trips") })
	r.waitOn(got, func(m map[string]any) bool {
		list, _ := m["bookmarkFolders"].([]any)
		return m["t"] == "bookmarkFolders" && len(list) == 2
	})
	r.settings(`{"t":"setPref","name":"bookmarksBar","value":"false"}`)
	r.waitOn(got, func(m map[string]any) bool {
		if m["t"] == "bookmarks" {
			t.Fatalf("a page without bookmarks got %v", m)
		}
		p, _ := m["prefs"].(map[string]any)
		return m["t"] == "prefs" && p["bookmarksBar"] == false
	})
}
