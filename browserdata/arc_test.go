package browserdata

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// arcs are the made-up Arc's profiles, Personal and Studio, found as any browser's are.
func arcs(t *testing.T, home string) []Profile {
	t.Helper()
	bs := find(home, "darwin")
	if len(bs) != 1 || bs[0].ID != "arc" || len(bs[0].Profiles) != 2 {
		t.Fatalf("found %+v, want Arc with two profiles", bs)
	}
	return bs[0].Profiles
}

func TestArcSidebar(t *testing.T) {
	ps := arcs(t, "testdata/arc")
	want := []Sidebar{{
		Favorites: []Bookmark{{Title: "Mail", URL: "https://mail.example.com/"}, {Title: "Calendar", URL: "https://calendar.example.com/"}},
		Spaces: []Space{{
			ID: "S1", Name: "Home", Emoji: "🏡", Color: "#3399ff",
			Pinned: []Bookmark{
				{Title: "News", URL: "https://news.example.org/", Named: true}, // the person's name for it
				{Title: "Trips", Children: []Bookmark{
					{Title: "Maps", URL: "https://maps.example.com/"},
					{Title: "Lisbon", Children: []Bookmark{{Title: "Hotel", URL: "https://hotel.example.com/lisbon"}}},
				}},
			},
			Open: []Bookmark{{Title: "Left", URL: "https://example.com/left"}, {Title: "Right", URL: "https://example.com/right"}, {Title: "Recipe", URL: "https://example.com/recipe"}},
		}, {
			ID: "S2", Name: "Work", Color: "#ff6600",
			Pinned: []Bookmark{{Title: "Tracker", URL: "https://tracker.example.com/"}},
		}},
		Skipped: 2, // the Easel and Arc's own settings page
	}, {
		Favorites: []Bookmark{{Title: "Chat", URL: "https://chat.example.net/"}},
		Spaces: []Space{{
			ID:     "S3",
			Name:   "Space 1",
			Pinned: []Bookmark{{Title: "Studio", URL: "https://studio.example.net/"}},
			Open:   []Bookmark{{Title: "Draft", URL: "https://example.net/draft"}},
		}},
	}}
	for i, p := range ps {
		got, err := p.Sidebar()
		if err != nil {
			t.Fatal(err)
		}
		c, err := p.Counts()
		if want := []Counts{{Spaces: []string{"Home", "Work"}, Favorites: 2, Pinned: 4, Open: 3, LeftOut: 2}, {Spaces: []string{"Space 1"}, Favorites: 1, Pinned: 1, Open: 1}}[i]; err != nil || !reflect.DeepEqual(c, want) {
			t.Errorf("%s holds %+v, %v; want %+v", p.Name, c, err, want)
		}
		if !reflect.DeepEqual(got, want[i]) {
			t.Errorf("%s:\n got %+v\nwant %+v", p.Name, got, want[i])
		}
	}
}

// A sidebar whose folders hold each other ends, and a file that isn't one says so.
func TestArcSidebarOddFiles(t *testing.T) {
	loop := `{"sidebar":{"containers":[{"global":{}},{"spaces":["S",{"title":"S","containerIDs":["pinned","A"]}],
		"topAppsContainerIDs":[],"items":["A",{"id":"A","childrenIds":["B","B"],"data":{"list":{}}},
		"B",{"id":"B","title":"B","childrenIds":["A","T"],"data":{"list":{}}},
		"T",{"id":"T","childrenIds":[],"data":{"tab":{"savedURL":"https://example.com/","savedTitle":"T"}}}]}]}}`
	s, err := arcSidebar([]byte(loop), "Default")
	if err != nil || len(s.Spaces) != 1 || len(s.Spaces[0].Pinned) != 1 || len(s.Spaces[0].Pinned[0].Children) != 1 {
		t.Errorf("a loop gave %+v, %v", s, err)
	}
	for _, bad := range []string{``, `[]`, `{}`, `{"sidebar":{"containers":[]}}`} {
		if s, err := arcSidebar([]byte(bad), "Default"); err == nil {
			t.Errorf("%q gave %+v, want an error", bad, s)
		}
	}
}

// A sidebar that isn't built as the reader expects gives an error and none of it, and the
// profile's counts say so. One that is, with an item of an unknown kind or a tab with no
// address among the others, gives the others and counts what stays. The made-up file is
// changed one way at a time.
func TestArcSidebarDamaged(t *testing.T) {
	const file = "Library/Application Support/Arc/StorableSidebar.json"
	whole, err := os.ReadFile(filepath.Join("testdata/arc", file))
	if err != nil {
		t.Fatal(err)
	}
	type object = map[string]any
	// at is the value of key in a list as Swift writes a dictionary.
	at := func(list any, key string) object {
		l := list.([]any)
		for i := 0; i < len(l); i += 2 {
			if l[i] == key {
				return l[i+1].(object)
			}
		}
		t.Fatalf("no %s in the made-up file", key)
		return nil
	}
	tab := func(c object, id string) object { return at(c["items"], id)["data"].(object)["tab"].(object) }
	damage := map[string]func(c object){
		"no tab with an address": func(c object) {
			for _, it := range c["items"].([]any) {
				if o, ok := it.(object); ok && o["data"].(object)["tab"] != nil {
					delete(o["data"].(object)["tab"].(object), "savedURL")
				}
			}
		},
		"a row that isn't there":            func(c object) { at(c["items"], "d2")["childrenIds"] = []any{"p3", "gone"} },
		"a row of no kind":                  func(c object) { at(c["items"], "p3")["data"] = object{} },
		"a tab of another shape":            func(c object) { at(c["items"], "p3")["data"] = object{"tab": "https://hotel.example.com/"} },
		"a folder that doesn't say of what": func(c object) { delete(at(c["items"], "d2"), "childrenIds") },
		"rows under another name":           func(c object) { c["rows"] = c["items"]; delete(c, "items") },
		"a Space of another shape":          func(c object) { at(c["spaces"], "S2")["containerIDs"] = "S2" },
		"a Space with its tabs unnamed":     func(c object) { at(c["spaces"], "S2")["containerIDs"] = []any{} },
		"a list cut short":                  func(c object) { l := c["spaces"].([]any); c["spaces"] = l[:len(l)-1] },
		"Favorites of nobody known":         func(c object) { c["topAppsContainerIDs"].([]any)[0] = "default" },
	}
	// Each of these leaves Hotel, in the folder Lisbon, in Arc: that many more stay.
	odd := map[string]struct {
		do   func(c object)
		more int
	}{
		"a tab with no address":          {func(c object) { delete(tab(c, "p3"), "savedURL") }, 1},
		"an address that isn't text":     {func(c object) { tab(c, "p3")["savedURL"] = object{"url": "https://hotel.example.com/"} }, 1},
		"an unknown kind":                {func(c object) { at(c["items"], "p3")["data"] = object{"hologram": object{"a": 1}} }, 1},
		"an unknown kind with one in it": {func(c object) { at(c["items"], "d2")["data"] = object{"hologram": object{}} }, 2},
	}
	files := map[string][]byte{"half a file": whole[:len(whole)/2], "an empty file": {}}
	change := func(do func(c object)) []byte {
		var f object
		if err := json.Unmarshal(whole, &f); err != nil {
			t.Fatal(err)
		}
		l := f["sidebar"].(object)["containers"].([]any)
		do(l[len(l)-1].(object))
		b, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for name, do := range damage {
		files[name] = change(do)
	}
	home := t.TempDir()
	if err := os.CopyFS(home, os.DirFS("testdata/arc")); err != nil {
		t.Fatal(err)
	}
	p := arcs(t, home)[0]
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(home, file), b, 0o600); err != nil {
			t.Fatal(err)
		}
		if s, err := p.Sidebar(); !errors.Is(err, ErrArcSidebar) || !reflect.DeepEqual(s, Sidebar{}) {
			t.Errorf("%s gave %+v, %v; want nothing and ErrArcSidebar", name, s, err)
		}
		if c, _ := p.Counts(); !reflect.DeepEqual(c, Counts{SpacesUnread: true}) {
			t.Errorf("%s counts %+v", name, c)
		}
	}

	for name, o := range odd {
		if err := os.WriteFile(filepath.Join(home, file), change(o.do), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := p.Sidebar()
		if err != nil || s.Skipped != 2+o.more || len(s.Spaces) != 2 {
			t.Errorf("%s gave %+v, %v", name, s, err)
			continue
		}
		if got := Tabs(s.Spaces[0].Pinned); len(got) != 2 || got[1].Title != "Maps" || len(s.Spaces[0].Open) != 3 || len(s.Spaces[1].Pinned) != 1 || len(s.Favorites) != 2 {
			t.Errorf("%s lost others too: %+v", name, s)
		}
		if c, err := p.Counts(); err != nil || !reflect.DeepEqual(c, Counts{Spaces: []string{"Home", "Work"}, Favorites: 2, Pinned: 3, Open: 3, LeftOut: 2 + o.more}) {
			t.Errorf("%s counts %+v, %v", name, c, err)
		}
	}
}

// What a real Arc's file was reported to have, in made-up form: before the sidebar's own, a
// Little Arc's container with a Space of no name and only open tabs (Cra's issue 749, 2026-12);
// a group of open tabs; and a folder never named.
func TestArcSidebarAsReported(t *testing.T) {
	tab := func(id string) string {
		return `"` + id + `",{"id":"` + id + `","childrenIds":[],"data":{"tab":{"savedURL":"https://example.com/` + id + `","savedTitle":"` + id + `"}}}`
	}
	file := `{"sidebar":{"containers":[
		{"littleBrowser":{"_0":"L"}},
		{"topAppsContainerIDs":[],"spaces":["X",{"id":"X","profile":{"default":true},"customInfo":{},"containerIDs":["unpinned","XO"]}],
		 "items":["XO",{"id":"XO","title":null,"childrenIds":[],"data":{"itemContainer":{}}}]},
		{"global":{}},
		{"topAppsContainerIDs":[],"spaces":["S",{"id":"S","title":"Home","profile":{"default":true},"containerIDs":["pinned","P","unpinned","O"]}],
		 "items":["P",{"id":"P","childrenIds":["F"],"data":{"itemContainer":{}}},"O",{"id":"O","childrenIds":["a","G","d"],"data":{"itemContainer":{}}},
			"F",{"id":"F","title":null,"childrenIds":["e"],"data":{"list":{}}},"G",{"id":"G","title":"Trip","childrenIds":["b","c"],"data":{"tabGroup":{}}},
			` + tab("a") + "," + tab("b") + "," + tab("c") + "," + tab("d") + "," + tab("e") + `]}]}}`
	s, err := arcSidebar([]byte(file), "Default")
	if err != nil || len(s.Spaces) != 1 || s.Spaces[0].Name != "Home" || s.Skipped != 0 {
		t.Fatalf("%+v, %v", s, err)
	}
	var open []string
	for _, b := range s.Spaces[0].Open {
		open = append(open, b.Title)
	}
	if !reflect.DeepEqual(open, []string{"a", "b", "c", "d"}) {
		t.Errorf("open: %q", open)
	}
	if p := s.Spaces[0].Pinned; len(p) != 1 || p[0].Title != "Folder" || len(p[0].Children) != 1 {
		t.Errorf("pinned: %+v", p)
	}
}

func TestNoArcSidebar(t *testing.T) {
	home := t.TempDir()
	if err := os.CopyFS(home, os.DirFS("testdata/arc")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, "Library/Application Support/Arc/StorableSidebar.json")); err != nil {
		t.Fatal(err)
	}
	for _, p := range append(arcs(t, home), Profile{Browser: "chrome", Dir: home}) {
		if s, err := p.Sidebar(); err != nil || !reflect.DeepEqual(s, Sidebar{}) {
			t.Errorf("%s: %+v, %v; want an empty sidebar", p.Browser, s, err)
		}
	}
}
