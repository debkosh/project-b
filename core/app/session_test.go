package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"projectb/engine"
	"projectb/tabs"
)

// onMain runs f on the engine's thread and waits for it.
func (r *rig) onMain(f func()) {
	done := make(chan struct{})
	r.e.Post(func() { f(); close(done) })
	<-done
}

// urls is every tab's address, in the windows' order.
func (r *rig) urls() []string {
	var out []string
	r.onMain(func() {
		for _, tab := range r.a.Tabs.All() {
			out = append(out, tab.URL)
		}
	})
	return out
}

func TestTabsComeBackAtEveryStartUnlessTheSettingSaysANewTabButAlwaysAfterACrash(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir)
	r.visit("https://a.test/")
	r.shell(`{"t":"newTab"}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 2 })
	r.visit("https://b.test/")
	r.stop()
	if _, err := os.Stat(filepath.Join(dir, "session.json")); err != nil {
		t.Fatal(err)
	}

	// A clean quit, and the default: they come back, the one in the background unloaded.
	again := start(t, dir)
	if got := again.urls(); len(got) != 2 || got[0] != "https://a.test/" || got[1] != "https://b.test/" {
		t.Fatalf("after a quit the tabs are %v", got)
	}
	var active, waiting engine.TabID
	again.onMain(func() {
		for _, tab := range again.a.Tabs.All() {
			if tab.URL == "https://a.test/" {
				waiting = tab.ID
			}
		}
		active = again.a.Tabs.ActiveIn(1)
	})
	again.e.Settle()
	again.onMain(func() {
		if got, _ := again.a.Tabs.Get(active); got.URL != "https://b.test/" {
			t.Errorf("the active tab is %s, want b.test's", got.URL)
		}
		if got := again.e.Loaded(waiting); got == "https://a.test/" {
			t.Error("a background tab loaded before it was shown")
		}
		again.a.Tabs.Activate(waiting)
	})
	again.waitForTab(func(tab map[string]any) bool {
		return tab["id"] == float64(waiting) && tab["loading"] == false && tab["title"] == "Mock a.test"
	})
	again.onMain(func() {
		if got := again.e.Loaded(waiting); got != "https://a.test/" {
			t.Errorf("shown, it loaded %q", got)
		}
		again.a.Prefs.SetStart("fresh")
	})
	again.stop()

	// A crash brings them back whatever the setting says.
	os.WriteFile(filepath.Join(dir, "crash.log"), []byte("pid 1\n"), 0o600)
	crashed := start(t, dir)
	if got := crashed.urls(); len(got) != 2 {
		t.Fatalf("after a crash the tabs are %v", got)
	}
	crashed.onMain(func() {
		for _, tab := range crashed.a.Tabs.All() {
			if tab.URL == "https://b.test/" && tab.Title != "Mock b.test" {
				t.Errorf("after a crash b.test's tab is titled %q", tab.Title)
			}
		}
	})
	crashed.stop()

	// A clean quit with On start set to start fresh: none of them.
	fresh := start(t, dir)
	defer fresh.stop()
	for _, u := range fresh.urls() {
		if u != "" {
			t.Fatalf("starting fresh the tabs are %v", fresh.urls())
		}
	}
}

func TestAClosedTabAndAClosedWindowReopenNewestFirst(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.shell(`{"t":"newTab"}`)
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 2 })
	b := m["active"].(float64)
	r.visit("https://b.test/")
	r.shell(`{"t":"newTab"}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 3 })
	r.visit("https://c.test/")
	r.shell(fmt.Sprintf(`{"t":"closeTab","id":%v}`, b))
	r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 2 })

	var w2 engine.WindowID
	r.onMain(func() { w2, _ = r.a.NewWindow("https://d.test/") })
	r.e.Settle()
	r.e.Fire(w2, 0, "close", "")
	r.e.Settle()

	var titles []string
	r.onMain(func() {
		for _, it := range r.a.Commands.ListItems("recentlyClosed") {
			titles = append(titles, it.Title)
		}
	})
	if len(titles) != 2 || titles[0] != "1 tab" || titles[1] != "Mock b.test" {
		t.Fatalf("Recently Closed lists %v", titles)
	}

	// The newest, the window, comes back with its tab.
	r.onMain(func() { r.a.Commands.Run("tab.reopenClosed") })
	r.e.Settle()
	if got := r.urls(); len(got) != 3 || got[2] != "https://d.test/" {
		t.Fatalf("after reopening the window the tabs are %v", got)
	}
	// Then the tab, into its window at its place, active.
	r.onMain(func() {
		r.a.Window.Request(1, engine.WindowFront)
		r.a.Commands.Run("tab.reopenClosed")
	})
	r.e.Settle()
	r.onMain(func() {
		in1 := r.a.Tabs.AllIn(1)
		if len(in1) != 3 || in1[1].URL != "https://b.test/" || r.a.Tabs.ActiveIn(1) != in1[1].ID {
			t.Errorf("window 1 after reopening the tab: %+v, active %v", in1, r.a.Tabs.ActiveIn(1))
		}
		if len(r.a.Commands.ListItems("recentlyClosed")) != 0 {
			t.Error("Recently Closed still lists what came back")
		}
	})
}

// Our pages sit in groups and splits beside sites, and aren't kept: over a restart every web
// tab comes back in its order, group and split, with only our pages gone from them. A group
// or a split our pages alone made goes, and takes no web tab with it.
func TestOurPagesInGroupsAndSplitsLoseNoWebTabOverARestart(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir)
	r.visit("https://a.test/")
	r.onMain(func() {
		m := r.a.Tabs
		a := m.ActiveIn(1)
		b := m.OpenFrom(0, "https://b.test/", "", true)
		c := m.OpenFrom(0, "https://c.test/", "", true)
		d := m.OpenFrom(0, "https://d.test/", "", true)
		// a, Settings and b side by side in a group; c with History alone; d in no split, in a
		// group that Downloads leads.
		m.Activate(a)
		s := m.OpenPage(1, "settings")
		g := m.CreateGroup([]engine.TabID{a, b}, "Read", "")
		m.SplitTab(s, a, tabs.Right)
		m.SplitTab(b, s, tabs.Right)
		if got := m.GroupTabs(g); len(got) != 3 {
			t.Errorf("the group is %v", got)
		}
		m.Activate(c)
		h := m.OpenPage(1, "history")
		m.SplitTab(h, c, tabs.Right)
		m.Activate(d)
		m.CreateGroup([]engine.TabID{m.OpenPage(1, "downloads"), d}, "Files", "")
		m.CreateGroup([]engine.TabID{m.OpenPage(1, "bookmarks")}, "Ours", "")
		if n := len(m.SplitsIn(1)); n != 2 {
			t.Errorf("%d splits before the restart", n)
		}
	})
	r.stop()

	again := start(t, dir)
	defer again.stop()
	again.e.Settle()
	again.onMain(func() {
		m := again.a.Tabs
		url := func(id engine.TabID) string { tab, _ := m.Get(id); return tab.URL }
		var got []string
		for _, tab := range m.AllIn(1) {
			got = append(got, tab.URL)
		}
		slices.Sort(got)
		if want := []string{"https://a.test/", "https://b.test/", "https://c.test/", "https://d.test/"}; !slices.Equal(got, want) {
			t.Errorf("the tabs are %v, want %v", got, want)
		}
		groups := map[string][]string{}
		for _, g := range m.GroupsIn(1) {
			for _, id := range g.Tabs {
				groups[g.Name] = append(groups[g.Name], url(id))
			}
		}
		if len(groups) != 2 || !slices.Equal(groups["Read"], []string{"https://a.test/", "https://b.test/"}) || !slices.Equal(groups["Files"], []string{"https://d.test/"}) {
			t.Errorf("the groups are %v", groups)
		}
		splits := m.SplitsIn(1)
		if len(splits) != 1 {
			// Not Fatal: this is the engine's thread, which the test's end waits for.
			t.Errorf("the splits are %+v", splits)
			return
		}
		var panes []string
		for _, id := range splits[0].Root.Tabs() {
			panes = append(panes, url(id))
		}
		if !slices.Equal(panes, []string{"https://a.test/", "https://b.test/"}) {
			t.Errorf("the split has %v", panes)
		}
	})
}

// A session.json as an app from before our pages were in groups and splits wrote it, with
// two workspaces, a group and a split: all of it comes back.
func TestASessionFromAnOlderAppComesBackWhole(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "workspaces.json"), []byte(`{"version":2,"workspaces":[{"id":"","name":"Main","color":"#3470d0"},{"id":"0a1b2c3d","name":"Work","color":"#5b7fd6"}]}`), 0o600)
	os.WriteFile(filepath.Join(dir, "session.json"), []byte(`{"windows":[{"bounds":{"x":10,"y":20,"w":900,"h":700},"tabs":[
		{"url":"https://a.test/","title":"A","workspace":""},
		{"url":"https://b.test/","title":"B","workspace":"","group":"g1"},
		{"url":"https://c.test/","title":"C","workspace":"","group":"g1"},
		{"url":"https://d.test/","title":"D","workspace":"0a1b2c3d"}],
		"active":3,"groups":[{"id":"g1","name":"Read","color":"#3470d0"}],
		"splits":[{"tab":0,"dir":"row","parts":[{"tab":1},{"tab":2}],"sizes":[0.3,0.7]}]}]}`), 0o600)
	r := start(t, dir)
	defer r.stop()
	r.e.Settle()
	if got := r.urls(); !slices.Equal(got, []string{"https://a.test/", "https://b.test/", "https://c.test/", "https://d.test/"}) {
		t.Fatalf("the tabs are %v", got)
	}
	r.onMain(func() {
		groups, splits, active := r.a.Tabs.GroupsIn(1), r.a.Tabs.SplitsIn(1), r.a.Tabs.Active()
		if len(groups) != 1 || len(groups[0].Tabs) != 2 || len(splits) != 1 || len(splits[0].Root.Tabs()) != 2 || active.URL != "https://d.test/" || active.Workspace != "0a1b2c3d" {
			t.Errorf("groups %+v, splits %+v, active %+v", groups, splits, active)
		}
	})
}

// A window that held only our pages comes back with a new tab, as a window always has one.
func TestAWindowOfOnlyOurPagesComesBackWithANewTab(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir)
	r.onMain(func() {
		first := r.a.Tabs.ActiveIn(1)
		r.a.Tabs.OpenPage(1, "settings")
		r.a.Tabs.Close(first)
	})
	r.stop()
	again := start(t, dir)
	defer again.stop()
	if got := again.urls(); !slices.Equal(got, []string{""}) {
		t.Fatalf("the tabs are %q", got)
	}
}

func TestATabsNameStaysThroughARestartACloseAndACopyAndAnEmptyOneGivesTheTitleBack(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir)
	r.visit("https://a.test/")
	named := func(r *rig, id any, want string) {
		t.Helper()
		r.waitForTab(func(tab map[string]any) bool {
			got, _ := tab["name"].(string)
			return tab["id"] == id && got == want && tab["title"] == "Mock a.test"
		})
	}
	r.shell(`{"t":"renameTab","id":1,"text":"  Rota  "}`)
	named(r, float64(1), "Rota")
	r.stop()

	again := start(t, dir)
	defer again.stop()
	labels := func() (out []string) {
		again.onMain(func() {
			for _, tab := range again.a.Tabs.All() {
				out = append(out, tab.Label())
			}
		})
		return out
	}
	if got := labels(); len(got) != 1 || got[0] != "Rota" {
		t.Fatalf("after a restart the tabs are called %v", got)
	}
	var id engine.TabID
	again.onMain(func() { id = again.a.Tabs.ActiveIn(1) })
	named(again, float64(id), "Rota")
	again.onMain(func() {
		again.a.Tabs.Duplicate()
		id = again.a.Tabs.ActiveIn(1)
	})
	for _, typed := range []string{"rota", "mock a"} {
		again.shell(`{"t":"suggest","id":7,"kinds":["tab"],"text":"` + typed + `"}`)
		rows, _ := again.waitFor(func(m map[string]any) bool { return m["t"] == "suggestions" })["items"].([]any)
		if !slices.ContainsFunc(rows, func(row any) bool {
			m := row.(map[string]any)
			return m["kind"] == "tab" && m["title"] == "Rota"
		}) {
			t.Errorf("%q finds %v", typed, rows)
		}
	}
	if got := labels(); len(got) != 2 || got[1] != "Rota" {
		t.Fatalf("with a copy the tabs are called %v", got)
	}
	again.onMain(func() {
		again.a.Tabs.Close(id)
		again.a.Commands.Run("tab.reopenClosed")
		id = again.a.Tabs.ActiveIn(1)
	})
	if got := labels(); len(got) != 2 || got[0] != "Rota" || got[1] != "Rota" {
		t.Fatalf("with the copy reopened the tabs are called %v", got)
	}
	again.shell(fmt.Sprintf(`{"t":"renameTab","id":%d,"text":" "}`, id))
	named(again, float64(id), "")
}
