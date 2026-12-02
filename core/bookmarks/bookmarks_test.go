package bookmarks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"projectb/store"
)

// open is the bookmarks of a store of their own in dir, closed with the test.
func open(t *testing.T, dir string) *Manager {
	m := openIn(t, dir)
	t.Cleanup(m.st.Close)
	return m
}

// openIn is open whose store the test closes, to start again on the same folder.
func openIn(t *testing.T, dir string) *Manager {
	t.Helper()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return New(dir, st)
}

// in is the titles in folder parent, in their places.
func in(m *Manager, parent string) string {
	var t []string
	for _, e := range m.All() {
		if e.Parent == parent {
			t = append(t, e.Title)
		}
	}
	return strings.Join(t, " ")
}

// A bookmark goes first in the folder last saved in; an address is bookmarked once; an
// edit keeps the id; and it all comes back after a restart.
func TestBookmarksAreKeptEditedAndRemoved(t *testing.T) {
	dir := t.TempDir()
	m := openIn(t, dir)
	heard := 0
	m.OnChanged(func() { heard++ })
	a, _ := m.Add("A", "https://a.test/")
	m.Add("B", "https://b.test/")
	if again, _ := m.Add("A again", "https://a.test/"); again.ID != a.ID || heard != 2 {
		t.Fatalf("a second Add of an address: %+v, heard %d", again, heard)
	}
	if got := in(m, Top); got != "B A" {
		t.Fatalf("the top holds %q", got)
	}
	if err := m.Edit(a.ID, "", "https://b.test/"); err == nil {
		t.Fatal("an address bookmarked already should be refused")
	}
	if err := m.Edit(a.ID, "", "https://a.test/home"); err != nil {
		t.Fatal(err)
	}
	if e, _ := m.Get(a.ID); e.Title != "https://a.test/home" || e.Modified < e.Added {
		t.Fatalf("after the edit: %+v", e)
	}
	m.RemoveURL("https://b.test/")
	m.st.Close()
	again := open(t, dir)
	if l := again.List(); len(l) != 1 || l[0].ID != a.ID || !again.Has("https://a.test/home") {
		t.Fatalf("after a restart: %+v", l)
	}
	if len(a.ID) != 16 {
		t.Fatalf("id %q", a.ID)
	}
}

// Folders hold bookmarks and folders; a move puts an entry first in its new folder and
// changes that entry alone; a folder doesn't go into itself; removing a folder takes all
// it holds.
func TestFolders(t *testing.T) {
	m := open(t, t.TempDir())
	work, _ := m.NewFolder(Top, "Work")
	design, _ := m.NewFolder(work.ID, "Design")
	a, _ := m.Add("A", "https://a.test/")
	b, _ := m.Add("B", "https://b.test/")
	if _, err := m.NewFolder("nope", "X"); err == nil {
		t.Fatal("a folder in no folder")
	}
	before, _ := m.Get(b.ID)
	if err := m.Move(a.ID, design.ID); err != nil {
		t.Fatal(err)
	}
	m.Move(b.ID, design.ID)
	if got := in(m, design.ID); got != "B A" {
		t.Fatalf("Design holds %q", got)
	}
	if after, _ := m.Get(b.ID); after.Place == before.Place && after.Parent == before.Parent {
		t.Fatal("the move changed nothing")
	}
	if err := m.Move(work.ID, design.ID); err == nil {
		t.Fatal("a folder went into one it holds")
	}
	if err := m.Move(work.ID, work.ID); err == nil {
		t.Fatal("a folder went into itself")
	}
	if err := m.Edit(design.ID, "", ""); err == nil {
		t.Fatal("a folder with no name")
	}
	m.Remove(work.ID)
	if all := m.All(); len(all) != 0 {
		t.Fatalf("left after removing Work: %+v", all)
	}
}

// The star's panel saves a title and a folder, and the next bookmark goes into that folder,
// after a restart too; once the folder is gone, the next goes to the top.
func TestTheFolderLastSavedInTakesTheNext(t *testing.T) {
	dir := t.TempDir()
	m := openIn(t, dir)
	read, _ := m.NewFolder(Top, "Reading")
	a, _ := m.Add("A", "https://a.test/")
	if err := m.Save(a.ID, "Article", read.ID); err != nil {
		t.Fatal(err)
	}
	// It is kept, with the bookmark's title and folder.
	m.st.Close()
	m = open(t, dir)
	if e, _ := m.Get(a.ID); e.Title != "Article" || e.Parent != read.ID || m.Last() != read.ID {
		t.Fatalf("after a restart: %+v, last %q", e, m.Last())
	}
	b, _ := m.Add("B", "https://b.test/")
	if b.Parent != read.ID || in(m, read.ID) != "B Article" {
		t.Fatalf("B is in %q; Reading holds %q", b.Parent, in(m, read.ID))
	}
	m.Remove(read.ID)
	if c, _ := m.Add("C", "https://c.test/"); c.Parent != Top {
		t.Fatalf("with Reading gone, C went to %q", c.Parent)
	}
}

// The list from before folders becomes the top folder's, newest first, with new ids and the
// times in milliseconds; the file is read once and left as it was.
func TestTheListBeforeFoldersMovesToTheTop(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bookmarks.json")
	old := `{"version":1,"next":3,"bookmarks":[
		{"id":2,"title":"New","url":"https://new.test/","added":1700000200},
		{"id":1,"title":"Old","url":"https://old.test/","added":1700000100}]}`
	os.WriteFile(path, []byte(old), 0o600)
	m := openIn(t, dir)
	if got := in(m, Top); got != "New Old" {
		t.Fatalf("the top holds %q", got)
	}
	if l := m.List(); len(l) != 2 || max(l[0].Added, l[1].Added) != 1700000200000 || l[0].ID == l[1].ID || len(l[0].ID) != 16 {
		t.Fatalf("list %+v", l)
	}
	m.st.Close()
	if b, _ := os.ReadFile(path); string(b) != old {
		t.Fatalf("bookmarks.json changed: %s", b)
	}
	os.WriteFile(path, []byte(`{"version":1,"bookmarks":[{"title":"Later","url":"https://later.test/","added":1}]}`), 0o600)
	if got := in(open(t, dir), Top); got != "New Old" {
		t.Fatalf("read again: %q", got)
	}
}

// The tree of version 2 is read once as it was: its ids, folders, places, times and the
// folder last saved in.
func TestTheTreeIsReadOnce(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bookmarks.json"), []byte(`{"version":2,"last":"f1","entries":[
		{"id":"f1","parent":"","kind":"folder","title":"Work","added":5,"modified":6,"place":"i"},
		{"id":"b2","parent":"f1","kind":"bookmark","title":"Two","url":"https://two.test/","added":7,"modified":8,"place":"k"},
		{"id":"b1","parent":"f1","kind":"bookmark","title":"One","url":"https://one.test/","added":9,"modified":10,"place":"j"},
		{"id":"b3","parent":"","kind":"bookmark","title":"Top","url":"https://top.test/","added":1,"modified":2,"place":"a"}]}`), 0o600)
	m := open(t, dir)
	if got := in(m, Top) + " / " + in(m, "f1"); got != "Top Work / One Two" {
		t.Fatalf("read %q", got)
	}
	if e, _ := m.Get("b2"); e != (Entry{ID: "b2", Parent: "f1", Kind: KindBookmark, Title: "Two", URL: "https://two.test/", Added: 7, Modified: 8, Place: "k"}) {
		t.Fatalf("b2 = %+v", e)
	}
	if m.Last() != "f1" {
		t.Fatalf("last = %q", m.Last())
	}
}

// A key between two sorts between them, at either end too, and spread's keys are in order.
func TestPlaces(t *testing.T) {
	keys := spread(1000)
	if !slices.IsSorted(keys) || len(keys[999]) > 2 {
		t.Fatalf("spread: %v … %v", keys[:3], keys[997:])
	}
	pairs := [][2]string{{"", ""}, {"", "1"}, {"", "01"}, {"z", ""}, {"a", "b"}, {"a", "a1"}, {"az", "b"}, {"azz", "b0z"}, {keys[0], keys[1]}}
	for _, p := range pairs {
		k := between(p[0], p[1])
		if !(p[0] < k) || !(p[1] == "" || k < p[1]) || strings.HasSuffix(k, "0") {
			t.Errorf("between(%q, %q) = %q", p[0], p[1], k)
		}
	}
	// Always first, or always last: each key past the one before, and short still.
	first, last := "", ""
	for range 1000 {
		f, l := between("", first), between(last, "")
		if (first != "" && f >= first) || l <= last || strings.HasSuffix(f, "0") {
			t.Fatalf("between(\"\", %q) = %q, between(%q, \"\") = %q", first, f, last, l)
		}
		first, last = f, l
	}
	if len(first) > 40 || len(last) > 40 {
		t.Errorf("1000 firsts make a key %d long, 1000 lasts %d", len(first), len(last))
	}
}

// An import goes after what a folder holds, in its order, folders and all; made again it
// adds only what is new, into the folders it made, and leaves out an address bookmarked
// already, with a folder that would hold nothing else.
func TestImport(t *testing.T) {
	dir := t.TempDir()
	m := openIn(t, dir)
	m.Add("Mine", "https://mine.test/")
	tree := []Node{{Title: "From Chrome", Children: []Node{
		{Title: "Bookmarks bar", Children: []Node{
			{Title: "Docs", URL: "https://docs.test/", Added: 1000},
			{Title: "Work", Children: []Node{{Title: "Tracker", URL: "https://tracker.test/"}}},
			{Title: "Mine again", URL: "https://mine.test/"},
			{Title: "Only mine", Children: []Node{{URL: "https://mine.test/"}}},
		}},
	}}}
	got, err := m.Import(Top, tree)
	if err != nil || got != (Imported{Bookmarks: 2, Folders: 3, Skipped: 2}) {
		t.Fatalf("imported %+v, %v", got, err)
	}
	if s := in(m, Top); s != "Mine From Chrome" {
		t.Fatalf("the top holds %q", s)
	}
	folder := func(parent, title string) string {
		for _, e := range m.All() {
			if e.Parent == parent && e.Title == title && e.Kind == KindFolder {
				return e.ID
			}
		}
		t.Fatalf("no folder %q", title)
		return ""
	}
	bar := folder(folder(Top, "From Chrome"), "Bookmarks bar")
	if s := in(m, bar); s != "Docs Work" {
		t.Fatalf("the bar holds %q", s)
	}
	for _, e := range m.All() {
		if e.Title == "Docs" && e.Added != 1000 {
			t.Errorf("Docs keeps when it was added: %+v", e)
		}
	}

	tree[0].Children[0].Children = append(tree[0].Children[0].Children, Node{Title: "New", URL: "https://new.test/"})
	got, _ = m.Import(Top, tree)
	if got != (Imported{Bookmarks: 1, Skipped: 4}) {
		t.Fatalf("again: %+v", got)
	}
	if s := in(m, Top); s != "Mine From Chrome" {
		t.Fatalf("again, the top holds %q", s)
	}
	if s := in(m, bar); s != "Docs Work New" {
		t.Fatalf("again, the bar holds %q", s)
	}
	byID := func(a, b Entry) int { return strings.Compare(a.ID, b.ID) }
	all := slices.SortedFunc(slices.Values(m.All()), byID)
	m.st.Close()
	if again := slices.SortedFunc(slices.Values(open(t, dir).All()), byID); !slices.Equal(again, all) || len(again) != 7 {
		t.Fatalf("after a restart %+v, before %+v", again, all)
	}
}
