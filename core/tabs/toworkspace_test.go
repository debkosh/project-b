package tabs

import (
	"slices"
	"testing"

	"projectb/engine"
)

// shared is a list whose workspaces all use one storage.
type shared struct{ list }

func (*shared) StorageOf(string) string { return "" }

// inMain is a tab of window 1 in Main, showing an address.
func inMain(m *Manager, u string) engine.TabID {
	id := m.Add(1, "", u, true)
	m.tabs[id].URL = u
	return id
}

// A tab taken to another workspace opens again there, behind the tab active after it, and
// closes here for Recently Closed, out of its group; a window with it alone stays open.
func TestATabReopensInAnotherWorkspace(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	empty, kept := 0, []Tab{}
	m.OnEmpty(func(engine.WindowID) { empty++ })
	m.OnClosedAt(func(t Tab, _ engine.WindowID, _ int) { kept = append(kept, t) })
	a, b := inMain(m, "https://a.test/"), inMain(m, "https://b.test/")
	m.CreateGroup([]engine.TabID{a, b}, "Trip", "")
	m.ToWorkspace(b, work)
	l := m.AllIn(1)
	if len(l) != 2 || l[0].ID != a || l[1].Workspace != work || l[1].Group != "" || e.in[l[1].ID] != work || m.ActiveIn(1) != a {
		t.Fatalf("the tabs are %+v, active %d", l, m.ActiveIn(1))
	}
	if !slices.Equal(e.closed, []engine.TabID{b}) || len(kept) != 1 || kept[0].ID != b || e.loads[len(e.loads)-1] != "https://b.test/" {
		t.Fatalf("closed %v, kept %+v, loaded %v", e.closed, kept, e.loads)
	}
	m.ToWorkspace(a, work)
	m.ToWorkspace(l[1].ID, work)
	if l := m.AllIn(1); len(l) != 2 || empty != 0 {
		t.Fatalf("the tabs are %+v, the window emptied %d times", l, empty)
	}
	one := oneWindow(&fakeEngine{})
	one.OnEmpty(func(engine.WindowID) { empty++ })
	one.ToWorkspace(inMain(one, "https://a.test/"), work)
	if l := one.AllIn(1); len(l) != 1 || l[0].Workspace != work || one.ActiveIn(1) != l[0].ID || empty != 0 {
		t.Fatalf("a window's only tab: %+v, active %d, emptied %d times", l, one.ActiveIn(1), empty)
	}
}

// Only a tab that would open again there is asked about: not one that shares its storage with
// the workspace, is there already or is one of our pages, nor for a workspace there isn't.
func TestOnlyATabThatOpensAgainReopens(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a := inMain(m, "https://a.test/")
	same := New(&fakeEngine{}, &shared{list{work, ""}}, &pinList{})
	same.AddWindow(1)
	if !m.Reopens(a, work) || m.Reopens(a, "") || m.Reopens(a, "nothere") || m.Reopens(99, work) || same.Reopens(inMain(same, "https://a.test/"), work) {
		t.Fatal("Reopens is wrong about a tab")
	}
}

// Between workspaces that share their storage the tab itself goes, with no load.
func TestATabGoesAsItIsWhereStorageIsShared(t *testing.T) {
	e := &fakeEngine{}
	m := New(e, &shared{list{work, ""}}, &pinList{"p"})
	m.AddWindow(1)
	a := inMain(m, "https://a.test/")
	loads := len(e.loads)
	m.ToWorkspace(a, work)
	if l := m.AllIn(1); len(l) != 1 || l[0].ID != a || l[0].Workspace != work || len(e.loads) != loads || len(e.closed) != 0 {
		t.Fatalf("the tabs are %+v, loads %v, closed %v", l, e.loads, e.closed)
	}
	b, c := inMain(m, "https://b.test/"), inMain(m, "https://c.test/")
	m.ToWorkspace(c, work)
	if m.ActiveIn(1) != b || len(m.AllIn(1)) != 3 {
		t.Fatalf("the active tab gone from Main, %d is active, want %d", m.ActiveIn(1), b)
	}
	m.Bind(a, "p")
	m.PinToWorkspace("p", "")
	if g, _ := m.Get(a); g.Workspace != "" || g.Pin != "p" {
		t.Fatalf("a pin's tab: %+v", g)
	}
}

// A pin's tab goes with its pin, and the new one is the pin's; another pin's stays.
func TestAPinsTabGoesWithIt(t *testing.T) {
	e := &fakeEngine{}
	m := New(e, &list{work, ""}, &pinList{"p", "q"})
	m.AddWindow(1)
	a, b := inMain(m, "https://a.test/"), inMain(m, "https://b.test/")
	m.Bind(a, "p")
	m.Bind(b, "q")
	m.PinToWorkspace("p", work)
	l := m.AllIn(1)
	if len(l) != 2 || l[0].Pin != "p" || l[0].Workspace != work || l[0].ID == a || l[1].ID != b || l[1].Pin != "q" || l[1].Workspace != "" {
		t.Fatalf("the tabs are %+v", l)
	}
}

// A sleeping tab goes too, whether the engine gave its page back or it was restored and not
// shown yet: with its address where it opens again, and asleep still where it goes as it is.
func TestASleepingTabGoesToAnotherWorkspace(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	slept := inMain(m, "https://slept.test/")
	inMain(m, "https://a.test/")
	m.Slept(slept)
	restored := m.Restore(1, "", "https://restored.test/", "Restored", false)
	for id, u := range map[engine.TabID]string{slept: "https://slept.test/", restored: "https://restored.test/"} {
		m.ToWorkspace(id, work)
		l := m.AllIn(1)
		i := slices.IndexFunc(l, func(g Tab) bool { return g.Workspace == work && e.loads[len(e.loads)-1] == u })
		if _, still := m.Get(id); len(l) != 3 || i < 0 || still {
			t.Fatalf("%s: the tabs are %+v, loads %v", u, l, e.loads)
		}
	}
	same := New(&fakeEngine{}, &shared{list{work, ""}}, &pinList{})
	same.AddWindow(1)
	b := inMain(same, "https://b.test/")
	inMain(same, "https://a.test/")
	same.Slept(b)
	same.ToWorkspace(b, work)
	if g, ok := same.Get(b); !ok || !g.Asleep || g.Workspace != work {
		t.Fatalf("where the storage is shared: %+v", g)
	}
}
