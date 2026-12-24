package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"projectb/timeline"
)

// Arc's Spaces come over as workspaces with their names and colours: on a new profile the
// first takes Main's place. Each has the profile's Favorites, its pinned tabs as pins, those
// in folders too, and its open tabs, which load nothing until shown. Brought again, nothing
// comes twice. The other profile's Spaces come only with it. Arc's app isn't there, only its
// folder, as for someone who removed it (it closed on 22 December 2026). No name of theirs is in the log
// (docs/logging.md).
func TestArcsSpacesComeOver(t *testing.T) {
	_, from := timeline.Since(^uint64(0) >> 1)
	defer func() {
		entries, _ := timeline.Since(from)
		told := false
		for _, e := range entries {
			told = told || strings.Contains(e.Text, "favorites")
			if m := regexp.MustCompile(`\b(Home|Work|News|Trips|Lisbon|Tracker|example)\b`).FindString(e.Text); m != "" {
				t.Errorf("the log has %s: %s", m, e.Text)
			}
		}
		if !told {
			t.Error("the log doesn't say what came")
		}
	}()
	home, _ := filepath.Abs("../../browserdata/testdata/arc")
	filepath.WalkDir(home, func(path string, d os.DirEntry, err error) error {
		if err != nil || strings.HasSuffix(path, ".app") {
			t.Errorf("the test home has an app, or can't be read: %s %v", path, err)
		}
		return nil
	})
	p := startImports(t, home)
	p.say(`{"t":"findBrowsers"}`)
	arc := profilesOf(browserIn(t, next(t, p.got, "browsers")["browsers"].([]any), "arc"))
	key := arc[0]["key"].(string)
	if c := arc[0]["counts"].(map[string]any); len(c["spaces"].([]any)) != 2 || c["pinned"] != 4.0 || c["open"] != 3.0 || c["favorites"] != 2.0 {
		t.Fatalf("Arc · Personal holds %v", c)
	}

	type state struct {
		spaces, pins, open []string
		loaded             int
		favorites          map[string][]struct{ URL, Title string }
	}
	now := func() (s state) {
		p.r.e.Settle()
		p.r.e.Post(func() {
			names, in := map[string]string{}, map[string]string{}
			for _, w := range p.r.a.Workspaces.List() {
				names[w.ID] = w.Name
				s.spaces = append(s.spaces, w.Name+" "+w.Color)
			}
			for _, x := range p.r.a.Pins.List() {
				if x.Named != (x.Title == "News") {
					t.Errorf("%q named by the person: %v", x.Title, x.Named)
				}
				at := names[x.Workspace]
				if x.Folder != "" {
					at = in[x.Folder]
				}
				in[x.ID] = at + "/" + x.Title
				s.pins = append(s.pins, at+": "+x.Title+" "+x.URL)
			}
			for _, x := range p.r.a.Tabs.All() {
				if x.Page == "" && x.URL != "" {
					s.open = append(s.open, names[x.Workspace]+": "+x.Title)
					if x.Loading {
						s.loaded++
					}
				}
			}
			var data struct {
				Favorites map[string][]struct{ URL, Title string }
			}
			json.Unmarshal(p.r.a.ShellData.Get("arshell"), &data)
			s.favorites = map[string][]struct{ URL, Title string }{}
			for id, f := range data.Favorites {
				s.favorites[names[id]] = f
			}
		})
		p.r.e.Settle()
		return s
	}

	if got := string(p.bring(key, "spaces")["spaces"]); got != `{"spaces":["Home","Work"],"favorites":2,"pinned":4,"folders":2,"open":3,"already":0,"skipped":2}` {
		t.Fatalf("brought %s", got)
	}
	s := now()
	if !slices.Equal(s.spaces, []string{"Home #3399ff", "Work #ff6600"}) {
		t.Errorf("the workspaces are %q", s.spaces)
	}
	if !slices.Equal(s.pins, []string{"Home: News https://news.example.org/", "Home: Trips ", "Home/Trips: Maps https://maps.example.com/", "Home/Trips: Lisbon ", "Home/Trips/Lisbon: Hotel https://hotel.example.com/lisbon", "Work: Tracker https://tracker.example.com/"}) {
		t.Errorf("the pins are %q", s.pins)
	}
	if !slices.Equal(s.open, []string{"Home: Left", "Home: Right", "Home: Recipe"}) || s.loaded != 0 {
		t.Errorf("open: %q, %d loading", s.open, s.loaded)
	}
	for _, name := range []string{"Home", "Work"} {
		if f := s.favorites[name]; len(f) != 2 || f[0].Title != "Mail" || f[1].URL != "https://calendar.example.com/" {
			t.Errorf("%s's Favorites are %v", name, f)
		}
	}

	if got := string(p.bring(key, "spaces")["spaces"]); got != `{"spaces":["Home","Work"],"favorites":2,"pinned":0,"folders":0,"open":0,"already":7,"skipped":2}` {
		t.Fatalf("again: %s", got)
	}
	if again := now(); len(again.spaces) != 2 || len(again.pins) != 6 || len(again.open) != 3 || len(again.favorites["Home"]) != 2 {
		t.Errorf("again: %+v", again)
	}

	// Renamed here, a Space is still known.
	p.r.e.Post(func() { p.r.a.Workspaces.SetName("", "House") })
	if got := p.bring(key, "spaces")["spaces"]; !strings.Contains(string(got), `"spaces":["House","Work"]`) {
		t.Errorf("renamed, then again: %s", got)
	}

	p.bring(arc[1]["key"].(string), "spaces")
	if s := now(); len(s.spaces) != 3 || s.spaces[2][:8] != "Space 1 " || len(s.favorites["Space 1"]) != 1 {
		t.Errorf("with Studio: %q, %v", s.spaces, s.favorites)
	}
	// One Arc profile's Spaces share sign-ins; the other's have their own.
	p.r.e.Post(func() {
		ws := p.r.a.Workspaces
		l := ws.List()
		if ws.StorageOf(l[0].ID) != ws.StorageOf(l[1].ID) || ws.StorageOf(l[2].ID) != l[2].ID || len(ws.SharesWith(l[2].ID)) != 0 {
			t.Errorf("the storage: %+v", l)
		}
	})
	p.r.e.Settle()
}

// An Arc's sidebar that can't be read offers no Spaces, and says why. One that turned so
// after it was listed ends its step with a message. Neither makes anything here. With an item
// of an unknown kind in it instead, the rest comes, and the page hears how many stayed.
func TestADamagedArcBringsNothing(t *testing.T) {
	home := t.TempDir()
	if err := os.CopyFS(home, os.DirFS("../../browserdata/testdata/arc")); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, "Library/Application Support/Arc/StorableSidebar.json")
	whole, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	change := func(from, to string) []byte {
		b := strings.Replace(string(whole), from, to, 1)
		if b == string(whole) {
			t.Fatalf("the made-up file has no %s", from)
		}
		return []byte(b)
	}
	// A folder of the first Space holds a row that isn't in the file.
	part := change(`"id": "p3"`, `"id": "gone"`)
	p := startImports(t, home)
	p.say(`{"t":"findBrowsers"}`)
	key := profilesOf(browserIn(t, next(t, p.got, "browsers")["browsers"].([]any), "arc"))[0]["key"].(string)

	if err := os.WriteFile(file, part, 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"t": "import", "key": key, "what": []string{"spaces"}})
	p.say(string(b))
	next(t, p.got, "importStep") // doing
	if m := next(t, p.got, "importStep"); m["state"] != "done" || m["result"] != nil || m["error"] != "We couldn't read all of Arc's sidebar, so we brought none of it" {
		t.Errorf("the step ended %v", m)
	}
	next(t, p.got, "imported")
	p.r.e.Settle()
	p.r.e.Post(func() {
		open := 0
		for _, x := range p.r.a.Tabs.All() {
			if x.Page == "" && x.URL != "" {
				open++
			}
		}
		if l := p.r.a.Workspaces.List(); len(l) != 1 || l[0].Name != "Main" || len(p.r.a.Pins.List()) != 0 || open != 0 || strings.Contains(string(p.r.a.ShellData.Get("arshell")), "example") {
			t.Errorf("it made something: %+v, %d pins, %d tabs", l, len(p.r.a.Pins.List()), open)
		}
	})
	p.r.e.Settle()

	p.say(`{"t":"findBrowsers"}`)
	c := profilesOf(browserIn(t, next(t, p.got, "browsers")["browsers"].([]any), "arc"))[0]["counts"].(map[string]any)
	if c["spacesUnread"] != true || c["spaces"] != nil || c["pinned"] != nil {
		t.Errorf("listed again it holds %v", c)
	}

	if err := os.WriteFile(file, change(`"easel"`, `"hologram"`), 0o600); err != nil {
		t.Fatal(err)
	}
	p.say(`{"t":"findBrowsers"}`)
	c = profilesOf(browserIn(t, next(t, p.got, "browsers")["browsers"].([]any), "arc"))[0]["counts"].(map[string]any)
	if c["leftOut"] != 2.0 || c["pinned"] != 4.0 || c["spacesUnread"] != nil {
		t.Errorf("with an unknown kind it holds %v", c)
	}
	if got := string(p.bring(key, "spaces")["spaces"]); got != `{"spaces":["Home","Work"],"favorites":2,"pinned":4,"folders":2,"open":3,"already":0,"skipped":2}` {
		t.Errorf("with an unknown kind it brought %s", got)
	}
}

// Arc's export file brings its Spaces, everything in them pinned, each with sign-ins of its
// own, as the file doesn't say which share them. Again, nothing comes twice, whatever a
// workspace is called now. A file that isn't written as Arc's brings nothing and says so.
func TestArcsExportComesOver(t *testing.T) {
	p := startImports(t, t.TempDir())
	file := func(text string) map[string]any {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"t": "importFile", "kind": "arc", "name": "Arc Data Export.md", "text": text})
		p.say(string(b))
		return next(t, p.got, "fileImported")
	}
	result := func(m map[string]any) string {
		b, _ := json.Marshal(m["result"])
		return string(b)
	}
	const export = "# Work\n\n## Favorites\n- https://example.com/\n- arc://boosts\n\n## Plans\n- https://example.com/plan\n\n# Home\n\n## Favorites\n- https://example.org/\n"
	if m := file(export[:len(export)-5]); m["result"] != nil || m["error"] != "This doesn't look like Arc's export, so nothing was imported." {
		t.Fatalf("cut short: %v", m)
	}
	p.r.e.Settle()
	p.r.e.Post(func() {
		if l := p.r.a.Workspaces.List(); len(l) != 1 || l[0].Name != "Main" || len(p.r.a.Pins.List()) != 0 {
			t.Errorf("a file cut short left %+v", l)
		}
	})
	if got := result(file(export)); got != `{"already":0,"favorites":0,"folders":1,"open":0,"pinned":3,"skipped":1,"spaces":["Work","Home"]}` {
		t.Fatalf("brought %s", got)
	}
	p.r.e.Post(func() { p.r.a.Workspaces.SetName("", "Office") })
	if got := result(file(export)); got != `{"already":3,"favorites":0,"folders":0,"open":0,"pinned":0,"skipped":1,"spaces":["Office","Home"]}` {
		t.Fatalf("again: %s", got)
	}
	p.r.e.Post(func() {
		ws, pins := p.r.a.Workspaces, p.r.a.Pins.List()
		l := ws.List()
		if len(l) != 2 || len(ws.SharesWith(l[0].ID)) != 0 || len(ws.SharesWith(l[1].ID)) != 0 {
			t.Errorf("the workspaces: %+v", l)
		}
		if len(pins) != 4 || pins[0].Title != "example.com" || pins[0].Named || !pins[1].IsFolder || pins[2].Folder != pins[1].ID || pins[3].Workspace != l[1].ID {
			t.Errorf("the pins: %+v", pins)
		}
	})
	p.r.e.Settle()
}
