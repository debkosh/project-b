package browserdata

import (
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
				{Title: "News", URL: "https://news.example.org/"},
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
		if want := []Counts{{Spaces: []string{"Home", "Work"}, Favorites: 2, Pinned: 4, Open: 3}, {Spaces: []string{"Space 1"}, Favorites: 1, Pinned: 1, Open: 1}}[i]; err != nil || !reflect.DeepEqual(c, want) {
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
		"items":["A",{"id":"A","childrenIds":["B","B"],"data":{"list":{}}},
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
