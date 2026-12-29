package tabs

import (
	"slices"
	"testing"

	"projectb/engine"
)

const toolsURL = "devtools://devtools/"

// follows opens a web tab at u and its developer tools.
func follows(m *Manager, u string) (web, tools engine.TabID) {
	web = m.CreateIn(1, "")
	m.HandleNavigationStarting(web, 1, u)
	return web, m.OpenTools(web)
}

func panes(m *Manager, w engine.WindowID) (all [][]engine.TabID) {
	for _, s := range m.SplitsIn(w) {
		all = append(all, s.Root.Tabs())
	}
	return
}

// The tools open beside their tab, in its workspace and group; asked for again they are the
// same tab; and a page of ours has none.
func TestToolsOpenBesideTheirTab(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	web := m.CreateIn(1, "")
	m.HandleNavigationStarting(web, 1, "https://a.test/")
	m.HandleTitleChanged(web, "A")
	g := m.CreateGroup([]engine.TabID{web}, "G", "")
	x := m.OpenTools(web)
	tab, _ := m.Get(x)
	if tab.Tools != web || tab.Page != "devtools" || tab.Group != g || tab.Title != "Tools: A" || m.ActiveIn(1) != x {
		t.Fatalf("the tools are %+v, active %v", tab, m.ActiveIn(1))
	}
	if p := panes(m, 1); len(p) != 1 || !slices.Equal(p[0], []engine.TabID{web, x}) {
		t.Fatalf("the splits are %v", p)
	}
	m.Activate(web)
	if again := m.OpenTools(web); again != x || m.ActiveIn(1) != x || len(m.AllIn(1)) != 2 {
		t.Fatalf("asked again: %v of %v", again, m.AllIn(1))
	}
	if m.OpenTools(x) != 0 || m.OpenTools(m.OpenPage(1, "settings")) != 0 || m.OpenTools(99) != 0 {
		t.Fatal("tools opened for one of our own, or for no tab")
	}
}

// They follow their tab from page to page, by its title too.
func TestToolsAreNamedAsTheirTabGoesOn(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	web, x := follows(m, "https://a.test/")
	title := func() string { tab, _ := m.Get(x); return tab.Title }
	m.HandleTitleChanged(web, "A")
	m.HandleNavigationStarting(x, 5, toolsURL)
	m.HandleTitleChanged(x, "DevTools")
	if title() != "Tools: A" {
		t.Fatalf("they are %q", title())
	}
	m.HandleNavigationStarting(web, 2, "https://b.test/")
	if title() != "Tools: A" {
		t.Fatalf("between two pages they are %q", title())
	}
	m.HandleTitleChanged(web, "B")
	if tab, _ := m.Get(x); tab.Title != "Tools: B" || tab.Tools != web {
		t.Fatalf("on the next page they are %+v", tab)
	}
	m.Rename(web, "Mine")
	if title() != "Tools: Mine" {
		t.Fatalf("their tab named Mine, they are %q", title())
	}
	m.Rename(web, "")
	if title() != "Tools: B" {
		t.Fatalf("its name taken away, they are %q", title())
	}
}

// A reload with the tools in front is the page's, as in Chrome: by the key, the bar's button and
// the tab's menu. Any other tab, one of ours too, reloads itself.
func TestToolsReloadTheirPage(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	web, x := follows(m, "https://a.test/")
	ours := m.OpenPage(1, "settings")
	m.HandleNavigationStarting(ours, 7, "chrome://settings/")
	for _, c := range []struct{ on, want engine.TabID }{{x, web}, {web, web}, {ours, ours}} {
		m.Activate(c.on)
		e.reloaded = nil
		m.Reload()
		m.ReloadTab(c.on, false)
		if !slices.Equal(e.reloaded, []engine.TabID{c.want, c.want}) {
			t.Fatalf("a reload of %v reloaded %v, want %v twice", c.on, e.reloaded, c.want)
		}
	}
}

// Closing the tab closes its tools, wherever they are, and theirs alone; closing the tools
// leaves the tab, with the whole room.
func TestToolsCloseWithTheirTab(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	m.AddWindow(2)
	other, otherTools := follows(m, "https://other.test/")
	web, x := follows(m, "https://a.test/")
	m.Close(x)
	if m.ActiveIn(1) != web || len(panes(m, 1)) != 1 {
		t.Fatalf("closed alone: active %v, splits %v", m.ActiveIn(1), panes(m, 1))
	}
	x = m.OpenTools(web)
	m.Move(x, 2, 0)
	if tab, _ := m.Get(x); tab.Tools != web || m.WindowOf(x) != 2 {
		t.Fatalf("in another window: %+v", tab)
	}
	if m.OpenTools(web) != x {
		t.Fatal("asked again, they aren't the ones in the other window")
	}
	m.Close(web)
	if _, ok := m.Get(x); ok {
		t.Fatal("they outlived their tab")
	}
	if _, ok := m.Get(otherTools); !ok {
		t.Fatal("another tab's tools closed too")
	}
	var emptied []engine.WindowID
	m.OnEmpty(func(w engine.WindowID) { emptied = append(emptied, w) })
	m.Close(other)
	if !slices.Equal(emptied, []engine.WindowID{1}) {
		t.Fatalf("a tab closed with its tools, the last two: emptied %v", emptied)
	}
}

// A window that closes takes the tools of its tabs with it, in another window too.
func TestToolsCloseWithTheirTabsWindow(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	m.AddWindow(2)
	m.CreateIn(2, "")
	_, x := follows(m, "https://a.test/")
	m.Move(x, 2, 0)
	m.RemoveWindow(1)
	if _, ok := m.Get(x); ok || len(m.AllIn(2)) != 1 {
		t.Fatalf("window 2 has %+v", m.AllIn(2))
	}
}

// A tab taken to another window or workspace has its tools beside it there.
func TestToolsGoWhereTheirTabGoes(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	m.AddWindow(2)
	m.CreateIn(1, "")
	web, x := follows(m, "https://a.test/")
	m.Move(web, 2, 0)
	if p := panes(m, 2); len(p) != 1 || !slices.Equal(p[0], []engine.TabID{web, x}) || len(panes(m, 1)) != 0 || m.ActiveIn(2) != web {
		t.Fatalf("splits %v and %v, active %v", panes(m, 1), p, m.ActiveIn(2))
	}
	// One that shares no storage opens the page again there, so the tools close with the old.
	m.ToWorkspace(web, work)
	if _, ok := m.Get(x); ok {
		t.Fatal("the tools outlived the tab they were for")
	}
}

// Two for one tab, which nothing here opens but Duplicate Tab, both work.
func TestTwoToolsForOneTab(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	web, x := follows(m, "https://a.test/")
	m.Duplicate()
	y := m.ActiveIn(1)
	if tab, _ := m.Get(y); y == x || tab.Tools != web || tab.URL != toolsURL {
		t.Fatalf("the copy is %+v", tab)
	}
	m.Close(web)
	if n := len(m.AllIn(1)); n != 0 {
		t.Fatalf("%d tabs left", n)
	}
}

// Nothing but the tools' own tab can go to their address, and it can go nowhere else.
func TestOnlyToolsGoToTheirAddress(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	m.AddGate(func(u string) bool { return u != toolsURL })
	web, x := follows(m, "https://a.test/")
	settings := m.OpenPage(1, "settings")
	before := len(m.AllIn(1))
	if got := m.HandleNavigationStarting(x, 1, toolsURL); got != engine.NavigationProceed {
		t.Fatalf("the tools' own load: %v", got)
	}
	if got := m.HandleNavigationStarting(web, 2, toolsURL); got != engine.NavigationBlock || len(m.AllIn(1)) != before {
		t.Fatalf("a web tab's: %v, tabs %v", got, m.AllIn(1))
	}
	if got := m.HandleNavigationStarting(settings, 1, toolsURL); got == engine.NavigationProceed {
		t.Fatal("Settings went to the tools")
	}
	for i, u := range []string{"https://b.test/", "chrome://settings/", "chrome://shell/pbshell/"} {
		if got := m.HandleNavigationStarting(x, int64(i+2), u); got != engine.NavigationElsewhere {
			t.Fatalf("the tools went to %s: %v", u, got)
		}
	}
	if tab, _ := m.Get(x); tab.URL != toolsURL || tab.Tools != web {
		t.Fatalf("the tools are now %+v", tab)
	}
}
