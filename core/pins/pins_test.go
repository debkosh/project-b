package pins

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A new profile has no pins and no file.
func TestANewProfileHasNoPins(t *testing.T) {
	dir := t.TempDir()
	if l := New(dir).List(); l == nil || len(l) != 0 {
		t.Fatalf("list %#v", l)
	}
	if _, err := os.Stat(filepath.Join(dir, "pins.json")); !os.IsNotExist(err) {
		t.Fatalf("a file before any pin: %v", err)
	}
}

// A pin gets an id Go makes and goes after its workspace's others; the list is the file
// beside workspaces.json, read again by the next start.
func TestPinsAreKeptInTheProfileInTheirOrder(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	changes := 0
	m.OnChanged(func() { changes++ })
	a1 := m.Add("", "https://a.test/", "A", "data:image/png;base64,AA==")
	b1 := m.Add("0a1b2c3d", "https://b.test/", "B", "")
	a2 := m.Add("", "https://a2.test/", "A2", "")
	if !regexp.MustCompile(`^[0-9a-f]{8}$`).MatchString(a1.ID) || a1.ID == b1.ID || a1.ID == a2.ID || changes != 3 {
		t.Fatalf("made %+v %+v %+v, %d changes", a1, b1, a2, changes)
	}
	want := []Pin{a1, a2, b1}
	if l := m.List(); !slices.Equal(l, want) || m.Index(b1.ID) != 2 || m.Index("nothere") != -1 {
		t.Fatalf("list %+v", l)
	}
	if got := New(dir).List(); !slices.Equal(got, want) {
		t.Fatalf("read again %+v", got)
	}
	if p, ok := m.Get(a2.ID); !ok || p != a2 {
		t.Fatalf("get %+v %v", p, ok)
	}
}

// Removing a pin takes it out, an unknown one is refused, and deleting a workspace takes
// its pins.
func TestRemovingPins(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	a := m.Add("", "https://a.test/", "A", "")
	b := m.Add("0a1b2c3d", "https://b.test/", "B", "")
	c := m.Add("0a1b2c3d", "https://c.test/", "C", "")
	changes := 0
	m.OnChanged(func() { changes++ })
	if err := m.Remove(b.ID); err != nil || m.Remove(b.ID) == nil {
		t.Fatalf("remove: %v", err)
	}
	m.RemoveWorkspace("nothere")
	m.RemoveWorkspace("0a1b2c3d")
	if l := New(dir).List(); !slices.Equal(l, []Pin{a}) || changes != 2 {
		t.Fatalf("left %+v after %d changes; c was %+v", l, changes, c)
	}
}

// tree is the list as it shows: each row's title, after two spaces for each folder it is in.
func tree(m *Manager) string {
	depth, out := map[string]int{}, ""
	for _, p := range m.List() {
		if p.Folder != "" {
			depth[p.ID] = depth[p.Folder] + 1
		}
		out += strings.Repeat("  ", depth[p.ID]) + p.Title + "\n"
	}
	return out
}

// Pins go in folders and folders in folders, what is in one straight after it. A row moves
// before another or last, a folder with all in it, but not into itself or another
// workspace; a refused move changes nothing. Removing a folder leaves what was in it there.
func TestFoldersOfPins(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	a, b, c := m.Add("", "https://a.test/", "a", ""), m.Add("", "https://b.test/", "b", ""), m.Add("", "https://c.test/", "c", "")
	w := m.Add("0a1b2c3d", "https://w.test/", "w", "")
	is := func(want string) {
		t.Helper()
		if got := tree(m); got != want || got != tree(New(dir)) {
			t.Fatalf("the list is\n%swant\n%s", got, want)
		}
	}
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	trips, err := m.Wrap(b.ID, "trips")
	do(err)
	is("a\ntrips\n  b\nc\nw\n")
	lisbon, err := m.AddFolder("", "lisbon", trips.ID)
	do(err)
	do(m.Move(c.ID, "", lisbon.ID, ""))
	do(m.Move(a.ID, "", trips.ID, b.ID))
	is("trips\n  a\n  b\n  lisbon\n    c\nw\n")
	do(m.Move(lisbon.ID, "", "", trips.ID))
	is("lisbon\n  c\ntrips\n  a\n  b\nw\n")
	do(m.Move(trips.ID, "", lisbon.ID, c.ID))
	is("lisbon\n  trips\n    a\n    b\n  c\nw\n")
	for what, err := range map[string]error{
		"into itself":                  m.Move(lisbon.ID, "", lisbon.ID, ""),
		"into a folder in it":          m.Move(lisbon.ID, "", trips.ID, ""),
		"into a pin":                   m.Move(a.ID, "", c.ID, ""),
		"before itself":                m.Move(a.ID, "", trips.ID, a.ID),
		"before a row elsewhere":       m.Move(c.ID, "", "", a.ID),
		"into another workspace's":     m.Move(w.ID, w.Workspace, lisbon.ID, ""),
		"before another workspace's":   m.Move(a.ID, "", "", w.ID),
		"unpinning a folder":           m.Remove(trips.ID),
		"removing a pin as a folder":   m.RemoveFolder(a.ID),
		"closing a pin":                m.SetClosed(a.ID, true),
		"naming a folder with nothing": m.Rename(trips.ID, " "),
	} {
		if err == nil {
			t.Errorf("%s was done", what)
		}
	}
	is("lisbon\n  trips\n    a\n    b\n  c\nw\n")
	do(m.SetClosed(trips.ID, true))
	do(m.Rename(a.ID, " A "))
	if p, _ := New(dir).Get(a.ID); p.Title != "A" || !p.Named {
		t.Errorf("renamed: %+v", p)
	}
	if p, _ := New(dir).Get(trips.ID); !p.Closed {
		t.Errorf("closed: %+v", p)
	}
	do(m.RemoveFolder(lisbon.ID))
	is("trips\n  A\n  b\nc\nw\n")
	do(m.RemoveFolder(trips.ID))
	is("A\nb\nc\nw\n")
}

// A row goes to another workspace, a folder with all in it: last there, before a row there, or
// into a folder there; never into or before what is in a workspace other than the one named.
func TestARowMovesToAnotherWorkspace(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	const work = "0a1b2c3d"
	a, b := m.Add("", "https://a.test/", "a", ""), m.Add("", "https://b.test/", "b", "")
	w := m.Add(work, "https://w.test/", "w", "")
	trips, _ := m.Wrap(b.ID, "trips")
	lisbon, _ := m.AddFolder("", "lisbon", trips.ID)
	is := func(want string) {
		t.Helper()
		got := ""
		for _, p := range New(dir).List() {
			got += p.Workspace + ":" + p.Folder + ":" + p.Title + "\n"
		}
		if got != want {
			t.Fatalf("the list is\n%swant\n%s", got, want)
		}
	}
	for what, err := range map[string]error{
		"into a folder left behind": m.Move(a.ID, work, trips.ID, ""),
		"before a row left behind":  m.Move(a.ID, work, "", trips.ID),
		"before a row in the other": m.Move(a.ID, "", "", w.ID),
		"a folder into one in it":   m.Move(trips.ID, work, lisbon.ID, ""),
	} {
		if err == nil {
			t.Errorf("%s was done", what)
		}
	}
	if err := m.Move(trips.ID, work, "", w.ID); err != nil {
		t.Fatal(err)
	}
	is("::a\n" + work + "::trips\n" + work + ":" + trips.ID + ":b\n" + work + ":" + trips.ID + ":lisbon\n" + work + "::w\n")
	if err := m.Move(a.ID, work, lisbon.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := m.Move(b.ID, "", "", ""); err != nil {
		t.Fatal(err)
	}
	is(work + "::trips\n" + work + ":" + trips.ID + ":lisbon\n" + work + ":" + lisbon.ID + ":a\n" + work + "::w\n::b\n")
}

// A pin with no title takes its page's as it shows, and a later one as its tab closes; never
// another page's, an address, or in place of a name the person gave.
func TestAPinTakesItsPagesTitle(t *testing.T) {
	m := New(t.TempDir())
	p := m.Add("", "https://www.example.com/map", "example.com/map", "")
	told := 0
	m.OnChanged(func() { told++ })
	for _, c := range []struct {
		address, title string
		left           bool
		want           string
	}{
		{"https://login.example.com/", "Sign in", false, "example.com/map"},
		{"https://login.example.com/", "Sign in", true, "example.com/map"},
		{"https://www.example.com/map", "", true, "example.com/map"},
		{"https://www.example.com/map", "www.example.com/map", false, "example.com/map"},
		{"https://www.example.com/map", "example.com", true, "example.com/map"},
		{"https://example.com/map/", "The map", false, "The map"},
		{"https://example.com/map/", "(1) The map", false, "The map"},
		{"https://example.com/map/", "Maps", true, "Maps"},
		{"https://login.example.com/", "Sign in", true, "Maps"},
	} {
		m.Titled(p.ID, c.address, c.title, c.left)
		if got := m.List()[0].Title; got != c.want {
			t.Errorf("%s titled %q, closing %v: the pin is %q, want %q", c.address, c.title, c.left, got, c.want)
		}
	}
	if told != 2 {
		t.Errorf("told %d times, want 2", told)
	}
	m.Rename(p.ID, "Mine")
	m.Titled(p.ID, p.URL, "Maps", true)
	if got := m.List()[0]; got.Title != "Mine" || !got.Named {
		t.Errorf("a named pin is %+v", got)
	}
}

// A pin with no icon takes its page's at once, and a later one as its tab closes; a page with
// none, and another page, leave it as it was. A name the person gave doesn't matter to it.
func TestAPinTakesItsPagesIcon(t *testing.T) {
	m := New(t.TempDir())
	p := m.Add("", "https://example.com/mail", "", "")
	m.Rename(p.ID, "Mail")
	for _, c := range []struct {
		address, icon string
		left          bool
		want          string
	}{
		{"https://login.example.com/", "data:key", true, ""},
		{"https://example.com/mail", "", false, ""},
		{"https://www.example.com/mail/", "data:mail", false, "data:mail"},
		{"https://example.com/mail", "data:mail1", false, "data:mail"},
		{"https://example.com/mail", "data:mail2", true, "data:mail2"},
		{"https://example.com/mail", "", true, "data:mail2"},
		{"https://login.example.com/", "data:key", true, "data:mail2"},
	} {
		m.Iconed(p.ID, c.address, c.icon, c.left)
		if got := m.List()[0].Favicon; got != c.want {
			t.Errorf("%s with %q, closing %v: the pin has %q, want %q", c.address, c.icon, c.left, got, c.want)
		}
	}
}
