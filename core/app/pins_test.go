package app_test

import (
	"fmt"
	"testing"

	"projectb/engine"
	"projectb/pins"
	"projectb/tabs"
)

func isPins(n int) func(map[string]any) bool {
	return func(m map[string]any) bool { l, ok := m["pins"].([]any); return m["t"] == "pins" && ok && len(l) == n }
}

// tabsNow is window w's tabs as Go has them.
func (r *rig) tabsNow(w engine.WindowID) []tabs.Tab {
	var list []tabs.Tab
	r.e.Post(func() { list = r.a.Tabs.AllIn(w) })
	r.e.Settle()
	return list
}

// A shell pins a tab: every shell hears the pin, the tab carries it, and the profile keeps
// it. Closing the tab keeps the pin, openPin opens a tab for it, first, or shows the one open, and
// unpin removes it, its tab staying. A tab with no address, and one of ours, aren't pinned.
func TestAShellPinsATabAndThePinOutlivesItsTab(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir)
	defer r.stop()
	if snap := r.waitFor(func(m map[string]any) bool { return m["t"] == "snapshot" }); fmt.Sprint(snap["pins"]) != "[]" {
		t.Fatalf("a new profile's pins: %v", snap["pins"])
	}
	r.shell(`{"t":"pinTab","id":1}`)
	r.visit("https://a.test/")
	r.shell(`{"t":"pinTab","id":1}`)
	p := r.waitFor(isPins(1))["pins"].([]any)[0].(map[string]any)
	pin := p["id"].(string)
	if p["url"] != "https://a.test/" || p["workspace"] != "" || p["title"] != "Mock a.test" {
		t.Fatalf("the pin is %v", p)
	}
	r.waitFor(func(m map[string]any) bool {
		l, _ := m["tabs"].([]any)
		return m["t"] == "tabs" && len(l) == 1 && l[0].(map[string]any)["pin"] == pin
	})
	if l := pins.New(dir).List(); len(l) != 1 || l[0].ID != pin {
		t.Fatalf("the profile keeps %+v", l)
	}

	// Another tab keeps the window open: it closes with its last tab.
	r.shell(`{"t":"newTab"}`)
	r.waitFor(isTabs(2))
	r.shell(`{"t":"closeTab","id":1}`)
	r.waitFor(isTabs(1))
	r.shell(`{"t":"openPin","pin":"` + pin + `"}`)
	r.waitForTab(func(t map[string]any) bool {
		return t["pin"] == pin && t["title"] == "Mock a.test" && t["loading"] == false
	})
	r.shell(`{"t":"openPin","pin":"` + pin + `"}`)
	r.e.Settle()
	open := r.tabsNow(1)
	if len(open) != 2 || open[0].Pin != pin || open[0].URL != "https://a.test/" || r.activeID() != open[0].ID {
		t.Fatalf("after openPin twice: %+v, active %v", open, r.activeID())
	}

	r.shell(`{"t":"unpin","pin":"` + pin + `"}`)
	r.waitFor(isPins(0))
	if now := r.tabsNow(1); len(now) != 2 || now[0].ID != open[0].ID || now[0].Pin != "" {
		t.Fatalf("after unpin: %+v", now)
	}

	r.openSettings()
	r.shell(fmt.Sprintf(`{"t":"pinTab","id":%d}`, r.settingsTab))
	r.e.Settle()
	if l := pins.New(dir).List(); len(l) != 0 {
		t.Fatalf("our tab was pinned: %+v", l)
	}
}

func (r *rig) activeID() engine.TabID {
	var id engine.TabID
	r.e.Post(func() { id = r.a.Tabs.ActiveID() })
	r.e.Settle()
	return id
}

// Pin Tab is in the Tab menu: off for a new tab, Pin Tab on a web tab, and Unpin Tab once
// it is pinned.
func TestPinTabFromTheMenu(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	item := func() engine.MenuItem {
		var found engine.MenuItem
		var walk func([]engine.MenuItem)
		walk = func(items []engine.MenuItem) {
			for _, it := range items {
				if it.Action == "tab.pin" {
					found = it
				}
				walk(it.Items)
			}
		}
		r.e.Post(func() { walk(r.e.Menu()) })
		r.e.Settle()
		return found
	}
	if it := item(); it.Title != "Pin Tab" || it.Enabled {
		t.Fatalf("on a new tab: %+v", it)
	}
	r.visit("https://a.test/")
	if it := item(); it.Title != "Pin Tab" || !it.Enabled {
		t.Fatalf("on a web tab: %+v", it)
	}
	r.e.Post(func() { r.a.MenuChosen("tab.pin") })
	r.waitFor(isPins(1))
	r.e.Settle()
	if it := item(); it.Title != "Unpin Tab" || !it.Enabled {
		t.Fatalf("on a pinned tab: %+v", it)
	}
	r.e.Post(func() { r.a.MenuChosen("tab.pin") })
	r.waitFor(isPins(0))
}

// Deleting a workspace deletes its pins, and leaves the others.
func TestDeletingAWorkspaceDeletesItsPins(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.shell(`{"t":"pinTab","id":1}`)
	r.shell(`{"t":"createWorkspace","text":"Work","color":"#5b7fd6"}`)
	m := r.waitFor(func(m map[string]any) bool {
		l, _ := m["workspaces"].([]any)
		return m["t"] == "workspaces" && len(l) == 2
	})
	work := m["workspaces"].([]any)[1].(map[string]any)["id"].(string)
	r.shell(`{"t":"newTab","workspace":"` + work + `","text":"https://b.test/"}`)
	r.waitForTab(func(t map[string]any) bool { return t["title"] == "Mock b.test" && t["loading"] == false })
	r.shell(fmt.Sprintf(`{"t":"pinTab","id":%d}`, r.activeID()))
	r.waitFor(isPins(2))
	r.shell(`{"t":"deleteWorkspace","workspace":"` + work + `"}`)
	r.waitFor(isPins(1))
	if l := pins.New(dir).List(); len(l) != 1 || l[0].Workspace != "" {
		t.Fatalf("the profile keeps %+v", l)
	}
}

// A shell takes a tab to another workspace, where it opens again, the old one going to
// Recently Closed, and a folder of pins, its pin's open tab with it. Main is one to go to, and
// a workspace there isn't is refused.
func TestAShellTakesTabsAndPinsToAnotherWorkspace(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.shell(`{"t":"createWorkspace","text":"Work","color":"#5b7fd6"}`)
	m := r.waitFor(func(m map[string]any) bool {
		l, _ := m["workspaces"].([]any)
		return m["t"] == "workspaces" && len(l) == 2
	})
	work := m["workspaces"].([]any)[1].(map[string]any)["id"].(string)
	r.visit("https://a.test/")
	r.shell(`{"t":"pinTab","id":1}`)
	pin := r.waitFor(isPins(1))["pins"].([]any)[0].(map[string]any)["id"].(string)
	r.shell(`{"t":"newPinFolder","pin":"` + pin + `"}`)
	folder := r.waitFor(isPins(2))["pins"].([]any)[0].(map[string]any)["id"].(string)
	r.shell(`{"t":"newTab","text":"https://b.test/"}`)
	r.waitForTab(func(t map[string]any) bool { return t["url"] == "https://b.test/" && t["loading"] == false })
	b := r.activeID()

	where := func() map[string]string {
		in := map[string]string{}
		for _, x := range r.tabsNow(1) {
			in[x.URL] = x.Workspace
		}
		return in
	}
	r.shell(fmt.Sprintf(`{"t":"tabToWorkspace","id":%d,"workspace":"nothere"}`, b))
	r.shell(`{"t":"movePin","pin":"` + folder + `","workspace":"nothere"}`)
	r.e.Settle()
	if in := where(); len(in) != 2 || in["https://a.test/"] != "" || in["https://b.test/"] != "" {
		t.Fatalf("to a workspace there isn't: %v", in)
	}
	r.shell(fmt.Sprintf(`{"t":"tabToWorkspace","id":%d,"workspace":"%s"}`, b, work))
	r.waitForTab(func(t map[string]any) bool {
		return t["url"] == "https://b.test/" && t["workspace"] == work && t["loading"] == false
	})
	r.shell(`{"t":"movePin","pin":"` + folder + `","workspace":"` + work + `"}`)
	r.waitForTab(func(t map[string]any) bool {
		return t["url"] == "https://a.test/" && t["workspace"] == work && t["loading"] == false
	})
	// Each is a new tab in Work's own storage, so no login of Main's comes along.
	for _, x := range r.tabsNow(1) {
		var in string
		r.e.Post(func() { in = r.e.Workspace(x.ID) })
		r.e.Settle()
		if in != work || x.ID == 1 || x.ID == b {
			t.Errorf("%s is tab %d in the storage %q, want a new tab in Work's", x.URL, x.ID, in)
		}
	}
	if in, now := where(), r.tabsNow(1); len(now) != 2 || in["https://a.test/"] != work || in["https://b.test/"] != work || now[0].Pin != pin {
		t.Fatalf("both in Work: %+v", now)
	}
	r.shell(`{"t":"movePin","pin":"` + folder + `","workspace":""}`)
	r.waitForTab(func(t map[string]any) bool {
		w, _ := t["workspace"].(string)
		return t["url"] == "https://a.test/" && w == "" && t["loading"] == false
	})
	if now := r.tabsNow(1); len(now) != 2 || now[0].Pin != pin || now[0].Workspace != "" {
		t.Fatalf("the pin back in Main: %+v", now)
	}
}

// A shell puts pins in folders: a new folder goes round a pin, or inside a folder, a move
// takes the pin's tab with it in the window's order, a tab can be pinned straight into a
// folder, and a folder isn't a pin to open. Go refuses a folder dropped into itself.
func TestAShellPutsPinsInFolders(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.shell(`{"t":"pinTab","id":1}`)
	a := r.waitFor(isPins(1))["pins"].([]any)[0].(map[string]any)["id"].(string)
	r.shell(`{"t":"newPinFolder","pin":"` + a + `"}`)
	l := r.waitFor(isPins(2))["pins"].([]any)
	folder := l[0].(map[string]any)
	f := folder["id"].(string)
	if folder["title"] != "New Folder" || folder["isFolder"] != true || l[1].(map[string]any)["folder"] != f {
		t.Fatalf("a folder round a pin: %v", l)
	}
	r.shell(`{"t":"renamePin","pin":"` + f + `","text":"Trips"}`)
	r.shell(`{"t":"newPinFolder","folder":"` + f + `"}`)
	r.waitFor(isPins(3))

	r.shell(`{"t":"newTab","text":"https://b.test/"}`)
	r.waitForTab(func(t map[string]any) bool { return t["url"] == "https://b.test/" && t["loading"] == false })
	b := r.activeID()
	r.shell(fmt.Sprintf(`{"t":"pinTab","id":%d,"folder":"%s","before":"%s"}`, b, f, a))
	r.waitFor(isPins(4))
	r.e.Settle()
	if now := r.tabsNow(1); len(now) != 2 || now[0].ID != b || now[1].Pin != a {
		t.Fatalf("pinned before a, the tabs are %+v", now)
	}
	r.shell(`{"t":"movePin","pin":"` + a + `","folder":"","before":"` + f + `"}`)
	r.e.Settle()
	if now := r.tabsNow(1); now[0].Pin != a || now[1].ID != b {
		t.Fatalf("a moved out before the folder, the tabs are %+v", now)
	}
	r.shell(`{"t":"movePin","pin":"` + f + `","folder":"` + f + `"}`)
	r.shell(`{"t":"openPin","pin":"` + f + `"}`)
	r.shell(`{"t":"closePinFolder","pin":"` + f + `","closed":true}`)
	r.e.Settle()
	var list []pins.Pin
	r.e.Post(func() { list = r.a.Pins.List() })
	r.e.Settle()
	if len(list) != 4 || list[1].Title != "Trips" || !list[1].Closed || len(r.tabsNow(1)) != 2 {
		t.Fatalf("the pins are %+v", list)
	}
	r.shell(`{"t":"removePinFolder","pin":"` + f + `"}`)
	if l := r.waitFor(isPins(3))["pins"].([]any); l[1].(map[string]any)["folder"] != nil {
		t.Fatalf("what was in the folder: %v", l)
	}
}

// A pin that came with no title or icon, as an import's, has its page's once it has been
// opened, and keeps them when the tab closes. One left on another page keeps what it had.
func TestAPinKeepsItsPagesTitle(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir)
	defer r.stop()
	r.waitFor(func(m map[string]any) bool { return m["t"] == "snapshot" })
	var id string
	r.e.Post(func() { id = r.a.Pins.Add("", "https://a.test/", "a.test", "").ID })
	r.e.Settle() // the shell hears of the pin before id is set
	r.waitFor(isPins(1))
	title := func() string { return pins.New(dir).List()[0].Title }
	icon := func() string { return pins.New(dir).List()[0].Favicon }
	r.shell(`{"t":"openPin","pin":"` + id + `"}`)
	r.waitForTab(func(t map[string]any) bool { return t["pin"] == id && t["title"] == "Mock a.test" })
	r.e.Settle()
	if got := title(); got != "Mock a.test" {
		t.Fatalf("opened, the pin is %q", got)
	}
	r.e.Post(func() { r.a.FaviconChanged(r.a.Tabs.ActiveID(), "data:a") })
	r.e.Settle()
	if got := icon(); got != "data:a" {
		t.Fatalf("shown, the pin's icon is %q", got)
	}
	r.visit("https://login.test/")
	r.e.Post(func() { r.a.FaviconChanged(r.a.Tabs.ActiveID(), "data:login") })
	r.e.Settle()
	var tab engine.TabID
	for _, x := range r.tabsNow(1) {
		if x.Pin == id {
			if tab = x.ID; x.Title != "Mock login.test" {
				t.Fatalf("the pin's tab went to %q", x.Title)
			}
		}
	}
	r.shell(fmt.Sprintf(`{"t":"closeTab","id":%d}`, tab))
	r.waitFor(isTabs(1))
	if title() != "Mock a.test" || icon() != "data:a" {
		t.Fatalf("closed on another page, the pin is %q, %q", title(), icon())
	}
}
