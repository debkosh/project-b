package tabs

import (
	"slices"
	"testing"

	"projectb/engine"
)

func groupTabs(m *Manager, w engine.WindowID) [][]engine.TabID {
	var out [][]engine.TabID
	for _, g := range m.GroupsIn(w) {
		out = append(out, g.Tabs)
	}
	return out
}

func TestAGroupKeepsItsTabsAndEndsWithItsLastTab(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a, b, c := m.Create(1), m.Create(1), m.Create(1)
	lists := 0
	m.OnListChanged(func() { lists++ })
	g := m.CreateGroup([]engine.TabID{a, b}, "", "")
	gs := m.GroupsIn(1)
	if g == "" || len(gs) != 1 || gs[0].Color != "0" || !slices.Equal(gs[0].Tabs, []engine.TabID{a, b}) || lists != 1 {
		t.Fatalf("groups %+v, lists %d", gs, lists)
	}
	if x, _ := m.Get(a); x.Group != g {
		t.Fatalf("tab a is in %q", x.Group)
	}
	// The next group takes the next colour, the swatch farthest from the first's.
	m.CreateGroup([]engine.TabID{c}, "Solo", "")
	if gs := m.GroupsIn(1); gs[1].Color != "181" || gs[1].Name != "Solo" {
		t.Fatalf("second group %+v", gs[1])
	}
	// c joins the first group, which ends its own, a group of one left with none.
	m.AddToGroup(c, g)
	if got := groupTabs(m, 1); len(got) != 1 || !slices.Equal(got[0], []engine.TabID{a, b, c}) {
		t.Fatalf("groups %v", got)
	}
	// Down to one tab, it stays a group; it ends as its last tab leaves.
	m.RemoveFromGroup(b)
	m.Close(c)
	if got := groupTabs(m, 1); len(got) != 1 || !slices.Equal(got[0], []engine.TabID{a}) {
		t.Fatalf("a group of one should stay: %v", got)
	}
	if x, _ := m.Get(a); x.Group != g {
		t.Fatalf("tab a is in %q", x.Group)
	}
	m.RemoveFromGroup(a)
	if got := m.GroupsIn(1); len(got) != 0 {
		t.Fatalf("a group with no tabs is left: %+v", got)
	}
}

func TestAGroupHoldsOneWorkspaceOfOneWindow(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	m.AddWindow(2)
	a, b := m.CreateIn(1, ""), m.CreateIn(1, "")
	work := m.CreateIn(1, "w1")
	other := m.CreateIn(2, "")
	g := m.CreateGroup([]engine.TabID{a, work, b, other}, "", "")
	m.AddToGroup(work, g)
	m.AddToGroup(other, g)
	if got := groupTabs(m, 1); len(got) != 1 || !slices.Equal(got[0], []engine.TabID{a, b}) {
		t.Fatalf("groups %v", got)
	}
	// Moving to another window takes a tab out; the group of one left stays.
	m.Move(b, 2, 0)
	if got := groupTabs(m, 1); len(got) != 1 || !slices.Equal(got[0], []engine.TabID{a}) {
		t.Fatalf("groups %v", got)
	}
}

func TestANewTabWithATabJoinsOrStartsItsGroup(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a := m.CreateIn(1, "w1")
	b := m.CreateWith(a, "", true)
	gs := m.GroupsIn(1)
	if len(gs) != 1 || !slices.Equal(gs[0].Tabs, []engine.TabID{a, b}) || m.ActiveIn(1) != b {
		t.Fatalf("groups %+v, active %d", gs, m.ActiveIn(1))
	}
	if x, _ := m.Get(b); x.Workspace != "w1" || x.Group != gs[0].ID {
		t.Fatalf("new tab %+v", x)
	}
	c := m.CreateWith(a, "", true)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{a, b, c}) {
		t.Fatalf("groups %v", got)
	}
}

func TestATabAPageOpensJoinsItsOpenersGroupAfterIt(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	a, b := m.Create(1), m.Create(1)
	g := m.CreateGroup([]engine.TabID{a, b}, "", "")
	e.next++
	opener, _ := m.Get(a)
	m.HandleTabOpened(a, e.next, "https://opened.test/", opener.Workspace, true, true)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{a, e.next, b}) {
		t.Fatalf("groups %v", got)
	}
	if x, _ := m.Get(e.next); x.Group != g {
		t.Fatalf("opened tab %+v", x)
	}
}

func TestEditUngroupAndCloseAGroup(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	a, b, c := m.Create(1), m.Create(1), m.Create(1)
	g := m.CreateGroup([]engine.TabID{a, b}, "", "#123456")
	name, bad, yes := "Release", "red", true
	m.EditGroup(g, &name, &bad, &yes)
	if gs := m.GroupsIn(1); gs[0].Name != "Release" || gs[0].Color != "#123456" || !gs[0].Collapsed {
		t.Fatalf("group %+v", gs[0])
	}
	m.Ungroup(g)
	if x, _ := m.Get(b); len(m.GroupsIn(1)) != 0 || x.Group != "" {
		t.Fatalf("groups %+v, b %+v", m.GroupsIn(1), x)
	}
	g = m.CreateGroup([]engine.TabID{b, c}, "", "")
	m.CloseGroup(g)
	if got := ids(m.AllIn(1)); !slices.Equal(got, []engine.TabID{a}) || len(m.GroupsIn(1)) != 0 {
		t.Fatalf("tabs %v, groups %+v", got, m.GroupsIn(1))
	}
}

func TestANewTabInAGroupCanOpenBehind(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a := m.Create(1)
	b := m.CreateWith(a, "", false)
	if m.ActiveIn(1) != a || len(m.GroupsIn(1)) != 1 || !slices.Equal(m.GroupsIn(1)[0].Tabs, []engine.TabID{a, b}) {
		t.Fatalf("active %d, groups %+v", m.ActiveIn(1), m.GroupsIn(1))
	}
	if c := m.Add(1, "", "", false); m.ActiveIn(1) != a || len(m.AllIn(1)) != 3 || c == 0 {
		t.Fatalf("active %d, tabs %v", m.ActiveIn(1), ids(m.AllIn(1)))
	}
}

// Reorder moves a tab in its window, clamped, keeping the active one; between two tabs of
// a group it joins the group, and out of its group's run it leaves it.
func TestReorderMovesATabAndItsGroupFollowsWhereItLands(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a, b, c, d := m.Create(1), m.Create(1), m.Create(1), m.Create(1)
	order := func() []engine.TabID {
		var out []engine.TabID
		for _, t := range m.AllIn(1) {
			out = append(out, t.ID)
		}
		return out
	}
	active := m.ActiveIn(1)
	m.Reorder(d, 0)
	if !slices.Equal(order(), []engine.TabID{d, a, b, c}) || m.ActiveIn(1) != active {
		t.Fatalf("order %v, active %v", order(), m.ActiveIn(1))
	}
	m.Reorder(d, 99)
	if !slices.Equal(order(), []engine.TabID{a, b, c, d}) {
		t.Fatalf("clamped to the end: %v", order())
	}
	g := m.CreateGroup([]engine.TabID{a, b}, "", "")
	// d dropped between a and b joins their group, in the window's order.
	m.Reorder(d, 1)
	if got := groupTabs(m, 1); len(got) != 1 || !slices.Equal(got[0], []engine.TabID{a, d, b}) {
		t.Fatalf("groups after dropping d inside: %v, order %v", got, order())
	}
	// a dropped after c, with neither neighbour in its group, leaves it.
	m.Reorder(a, 3)
	if x, _ := m.Get(a); x.Group != "" || !slices.Equal(groupTabs(m, 1)[0], []engine.TabID{d, b}) {
		t.Fatalf("a is in %q, groups %v, order %v", x.Group, groupTabs(m, 1), order())
	}
	// b moved to the other side of d stays in the group, which follows the new order.
	m.Reorder(b, 0)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{b, d}) || g == "" {
		t.Fatalf("groups %v, order %v", got, order())
	}
}

func TestMoveGroupMovesItsTabsTogetherAndSplitsNoOtherGroup(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a, b, c, d, e := m.Create(1), m.Create(1), m.Create(1), m.Create(1), m.Create(1)
	order := func() []engine.TabID {
		var out []engine.TabID
		for _, t := range m.AllIn(1) {
			out = append(out, t.ID)
		}
		return out
	}
	g := m.CreateGroup([]engine.TabID{d, e}, "", "")
	m.MoveGroup(g, b)
	if !slices.Equal(order(), []engine.TabID{a, d, e, b, c}) {
		t.Fatalf("before b: %v", order())
	}
	m.MoveGroup(g, 0)
	if !slices.Equal(order(), []engine.TabID{a, b, c, d, e}) {
		t.Fatalf("to the end: %v", order())
	}
	// Onto a tab of another group: before that whole group.
	h := m.CreateGroup([]engine.TabID{b, c}, "", "")
	m.MoveGroup(g, c)
	if !slices.Equal(order(), []engine.TabID{a, d, e, b, c}) {
		t.Fatalf("before the other group: %v", order())
	}
	if got := groupTabs(m, 1); len(got) != 2 || !slices.Equal(got[0], []engine.TabID{b, c}) && !slices.Equal(got[1], []engine.TabID{b, c}) {
		t.Fatalf("groups: %v (h %s)", got, h)
	}
	// Onto one of its own tabs: nothing.
	m.MoveGroup(g, e)
	if !slices.Equal(order(), []engine.TabID{a, d, e, b, c}) {
		t.Fatalf("onto itself: %v", order())
	}
}

// Where New Tab is at the group's start, a new tab in it is its first, and the group stays
// where it is among the window's tabs.
func TestANewTabInAGroupIsFirstWhereNewTabIs(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a, b, c, d := m.Create(1), m.Create(1), m.Create(1), m.Create(1)
	g := m.CreateGroup([]engine.TabID{b, c}, "", "")
	m.NewTabsFirst(1, true)
	n := m.NewTabWith(c, "", true)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{n, b, c}) {
		t.Fatalf("group %v, want the new tab first", got)
	}
	if x, _ := m.Get(n); x.Group != g || m.ActiveIn(1) != n {
		t.Fatalf("the new tab is %+v, active %d", x, m.ActiveIn(1))
	}
	if got := order(m, 1); !slices.Equal(got, []engine.TabID{a, n, b, c, d}) {
		t.Fatalf("the window's order %v, want the new tab right before the group's first", got)
	}
	// So moving another of its tabs leaves the new one first.
	m.Reorder(c, 2)
	m.Reorder(c, 3)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{n, b, c}) {
		t.Fatalf("after a move, group %v", got)
	}
	// Beside a tab in no group: the two make one, the new tab first.
	p := m.NewTabWith(d, "", true)
	if got := groupTabs(m, 1); len(got) != 2 || !slices.Equal(got[1], []engine.TabID{p, d}) {
		t.Fatalf("groups %v", got)
	}
	// A folder's bookmarks, opened with their first, keep their order.
	x1 := m.Add(1, "", "https://one.test/", true)
	x2 := m.CreateWith(x1, "https://two.test/", false)
	if got := groupTabs(m, 1); len(got) != 3 || !slices.Equal(got[2], []engine.TabID{x1, x2}) || order(m, 1)[len(m.AllIn(1))-1] != x2 {
		t.Fatalf("groups %v, order %v", got, order(m, 1))
	}
	m.NewTabsFirst(1, false)
	q := m.NewTabWith(b, "", true)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{n, b, c, q}) {
		t.Fatalf("group %v, want the new tab last again", got)
	}
}

// Several links opened from one tab of a group follow it in the order they were opened.
func TestLinksFromAGroupsTabKeepTheirOrder(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a, b := m.Create(1), m.Create(1)
	m.CreateGroup([]engine.TabID{a, b}, "", "")
	x := m.OpenFrom(a, "https://x.test/", m.tabs[a].Workspace, false)
	y := m.OpenFrom(a, "https://y.test/", m.tabs[a].Workspace, false)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{a, x, y, b}) || !slices.Equal(order(m, 1), got[0]) {
		t.Fatalf("group %v, order %v", got, order(m, 1))
	}
}

// A link of a group's tab sent to another workspace can't join the group: it goes after the
// whole group, not between its tabs.
func TestALinkIntoAWorkspaceGoesAfterTheWholeGroup(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	a, b, c := m.Create(1), m.Create(1), m.Create(1)
	m.CreateGroup([]engine.TabID{a, b}, "", "")
	home := m.tabs[a].Workspace
	other := work
	if home == work {
		other = ""
	}
	x := m.OpenIntoWorkspace(a, "https://x.test/", other)
	y := m.OpenIntoWorkspace(a, "https://y.test/", other)
	if got := order(m, 1); !slices.Equal(got, []engine.TabID{a, b, x, y, c}) {
		t.Fatalf("order %v", got)
	}
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{a, b}) {
		t.Fatalf("group %v", got)
	}
}
