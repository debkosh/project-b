package tabs

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"projectb/engine"
)

// drawn writes a node as text: a pane by its tab, a row in (), a column in [].
func drawn(n *Node) string {
	if len(n.Parts) == 0 {
		return fmt.Sprint(n.Tab)
	}
	var in []string
	for i, p := range n.Parts {
		in = append(in, fmt.Sprintf("%s:%.3g", drawn(p), n.Sizes[i]))
	}
	if n.Dir == Row {
		return "(" + strings.Join(in, " ") + ")"
	}
	return "[" + strings.Join(in, " ") + "]"
}

func splitsOf(m *Manager, w engine.WindowID) string {
	var out []string
	for _, s := range m.SplitsIn(w) {
		out = append(out, drawn(s.Root))
	}
	return strings.Join(out, " ")
}

func orderOf(m *Manager, w engine.WindowID) string {
	var out []engine.TabID
	for _, t := range m.AllIn(w) {
		out = append(out, t.ID)
	}
	return strings.Trim(fmt.Sprint(out), "[]")
}

// five is a window with tabs 1 to 5, the last active.
func five(t *testing.T) (*Manager, *fakeEngine) {
	t.Helper()
	eng := &fakeEngine{}
	m := oneWindow(eng)
	for range 5 {
		m.Create(1)
	}
	if got := orderOf(m, 1); got != "1 2 3 4 5" {
		t.Fatalf("the tabs are %s", got)
	}
	return m, eng
}

func expect(t *testing.T, m *Manager, what, splits, order string, active engine.TabID) {
	t.Helper()
	if s, o, a := splitsOf(m, 1), orderOf(m, 1), m.ActiveIn(1); s != splits || o != order || a != active {
		t.Fatalf("%s: splits %q, order %s, active %d; want %q, %s, %d", what, s, o, a, splits, order, active)
	}
}

func TestATabSplitsAnyPaneAtAnySide(t *testing.T) {
	m, _ := five(t)
	lists := 0
	m.OnListChanged(func() { lists++ })
	m.SplitTab(4, 2, Right)
	expect(t, m, "right", "(2:0.5 4:0.5)", "1 2 4 3 5", 4)
	if lists != 1 {
		t.Fatalf("the list was told %d times, so a shell could show half of it", lists)
	}
	m.SplitTab(1, 4, Bottom)
	expect(t, m, "bottom", "(2:0.5 [4:0.5 1:0.5]:0.5)", "2 4 1 3 5", 1)
	m.SplitTab(5, 2, Left)
	expect(t, m, "left, in the same row", "(5:0.25 2:0.25 [4:0.5 1:0.5]:0.5)", "5 2 4 1 3", 5)
	m.SplitTab(3, 5, Top)
	expect(t, m, "top", "([3:0.5 5:0.5]:0.25 2:0.25 [4:0.5 1:0.5]:0.5)", "3 5 2 4 1", 3)
	// A pane dropped on another of its own split moves there.
	m.SplitTab(3, 1, Right)
	expect(t, m, "moved within", "(5:0.25 2:0.25 [4:0.5 (1:0.5 3:0.5):0.5]:0.5)", "5 2 4 1 3", 3)
	// And turns a split of two about.
	m, _ = five(t)
	m.SplitTab(2, 1, Right)
	m.SplitTab(2, 1, Top)
	expect(t, m, "turned", "[2:0.5 1:0.5]", "2 1 3 4 5", 2)
	for _, no := range []func(){
		func() { m.SplitTab(2, 2, Left) },
		func() { m.SplitTab(3, 1, "") },
		func() { m.SplitTab(3, 99, Left) },
		func() { m.SplitTab(99, 1, Left) },
	} {
		no()
		expect(t, m, "nothing", "[2:0.5 1:0.5]", "2 1 3 4 5", 2)
	}
}

func TestTwoPagesOfASplitChangePlaces(t *testing.T) {
	m, _ := five(t)
	m.SplitTab(2, 1, Right)
	m.SplitTab(3, 1, Bottom)
	m.SplitTab(4, 2, Bottom)
	m.SizeSplit(m.SplitsIn(1)[0].ID, &Node{Dir: Row, Sizes: []float64{0.7, 0.3}, Parts: []*Node{
		{Dir: Column, Sizes: []float64{0.5, 0.5}, Parts: []*Node{{Tab: 1}, {Tab: 3}}},
		{Dir: Column, Sizes: []float64{0.5, 0.5}, Parts: []*Node{{Tab: 2}, {Tab: 4}}},
	}})
	expect(t, m, "four", "([1:0.5 3:0.5]:0.7 [2:0.5 4:0.5]:0.3)", "1 3 2 4 5", 4)
	lists := 0
	m.OnListChanged(func() { lists++ })
	m.SwapInSplit(3, 4)
	expect(t, m, "across the columns, each place its size", "([1:0.5 4:0.5]:0.7 [2:0.5 3:0.5]:0.3)", "1 4 2 3 5", 3)
	if lists != 1 {
		t.Fatalf("the list was told %d times, so a shell could show half of it", lists)
	}
	// Itself, a tab in no split, and one that isn't there.
	for _, with := range []engine.TabID{3, 5, 99, 0} {
		m.SwapInSplit(3, with)
	}
	m.SwapInSplit(5, 3)
	m.SwapInSplit(99, 3)
	expect(t, m, "nothing more", "([1:0.5 4:0.5]:0.7 [2:0.5 3:0.5]:0.3)", "1 4 2 3 5", 3)
	// Two in splits of their own stay in them.
	m.EndSplit(m.SplitsIn(1)[0].ID)
	m.SplitTab(4, 1, Right)
	m.SplitTab(3, 2, Right)
	m.SwapInSplit(4, 3)
	expect(t, m, "of two splits", "(1:0.5 4:0.5) (2:0.5 3:0.5)", "1 4 2 3 5", 3)
}

func TestAWindowHasManySplitsAndATabIsInOne(t *testing.T) {
	m, _ := five(t)
	m.SplitTab(2, 1, Right)
	m.SplitTab(4, 3, Right)
	expect(t, m, "two", "(1:0.5 2:0.5) (3:0.5 4:0.5)", "1 2 3 4 5", 4)
	m.SplitTab(2, 3, Left)
	expect(t, m, "2 leaves the first, which ends", "(2:0.25 3:0.25 4:0.5)", "1 2 3 4 5", 2)
	m.EndSplit(m.SplitsIn(1)[0].ID)
	expect(t, m, "ended", "", "1 2 3 4 5", 2)
}

func TestClosingAPaneGivesItsRoomToTheOneBeside(t *testing.T) {
	m, _ := five(t)
	m.SplitTab(2, 1, Right)
	m.SplitTab(3, 2, Bottom)
	m.Activate(1)
	m.Close(1)
	expect(t, m, "the first", "[2:0.5 3:0.5]", "2 3 4 5", 2)
	m.Activate(3)
	m.Close(3)
	expect(t, m, "the last: 2, not its neighbour 4", "", "2 4 5", 2)
	m.SplitTab(5, 2, Right)
	m.Activate(4)
	m.Close(5)
	expect(t, m, "one out of sight", "", "2 4", 4)
	// A close that goes back to the tab used before still keeps to the split.
	m, _ = five(t)
	m.SplitTab(2, 1, Right)
	m.Activate(4)
	m.Activate(2)
	m.CloseToRecent(2)
	expect(t, m, "to the recent one: 1, not 4", "", "1 3 4 5", 1)
	// One taken out of three, its room to the one before it.
	m, _ = five(t)
	m.SplitTab(2, 1, Right)
	m.SplitTab(3, 2, Right)
	m.Unsplit(2)
	expect(t, m, "taken out", "(1:0.75 3:0.25)", "1 3 2 4 5", 3)
	m.Unsplit(1)
	expect(t, m, "the first, to after it", "", "3 1 2 4 5", 3)
}

// Closed from behind, a page of a split that asks whether to leave brings its split forward;
// once it goes, the tab the person was in shows again, in the split or out of it.
func TestAPageOfASplitThatAsksGoesBackToWhereThePersonWas(t *testing.T) {
	for _, was := range []engine.TabID{5, 1} {
		m, e := five(t)
		m.SplitTab(2, 1, Right)
		m.SplitTab(3, 2, Bottom)
		m.Activate(was)
		e.unload = []engine.TabID{2}
		m.AskToClose(2, false)
		m.ShowAsking(2)
		expect(t, m, "asked", "(1:0.5 [2:0.5 3:0.5]:0.5)", "1 2 3 4 5", 2)
		m.HandleCloseRequested(2)
		expect(t, m, "gone", "(1:0.5 3:0.5)", "1 3 4 5", was)
	}
}

func TestNoTabLandsInsideASplit(t *testing.T) {
	m, _ := five(t)
	m.SplitTab(2, 1, Right)
	m.Reorder(5, 1)
	expect(t, m, "moved between", "(1:0.5 2:0.5)", "1 2 5 3 4", 2)
	m.Reorder(1, 1)
	expect(t, m, "among its own", "(1:0.5 2:0.5)", "1 2 5 3 4", 2)
	m.Reorder(1, 3)
	expect(t, m, "away", "", "2 5 3 1 4", 2)
	// One a page in a grouped split opens joins the group after its opener, so between two.
	m, _ = five(t)
	g := m.CreateGroup([]engine.TabID{1, 2}, "", "")
	m.SplitTab(2, 1, Right)
	one, _ := m.Get(1)
	m.HandleTabOpened(1, 9, "https://a.test/", one.Workspace, false, true)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{1, 2, 9}) || g == "" {
		t.Fatalf("the group is %v", got)
	}
}

func TestASplitMovesAsOne(t *testing.T) {
	m, _ := five(t)
	m.SplitTab(2, 1, Right)
	id := m.SplitsIn(1)[0].ID
	m.MoveSplit(id, 5)
	expect(t, m, "before 5", "(1:0.5 2:0.5)", "3 4 1 2 5", 2)
	m.MoveSplit(id, 0)
	expect(t, m, "last", "(1:0.5 2:0.5)", "3 4 5 1 2", 2)
	m.MoveSplit(id, 1)
	expect(t, m, "onto itself", "(1:0.5 2:0.5)", "3 4 5 1 2", 2)
	m.SplitTab(4, 3, Right)
	m.MoveSplit(id, 4)
	expect(t, m, "before the whole of another", "(1:0.5 2:0.5) (3:0.5 4:0.5)", "1 2 3 4 5", 4)
	// Into a group and out of it.
	m.EndSplit(m.SplitsIn(1)[1].ID)
	m.CreateGroup([]engine.TabID{3, 4, 5}, "", "")
	m.MoveSplit(id, 4)
	expect(t, m, "in a group", "(1:0.5 2:0.5)", "3 1 2 4 5", 4)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{3, 1, 2, 4, 5}) {
		t.Fatalf("the group is %v", got)
	}
	m.RemoveFromGroup(1)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{3, 4, 5}) || splitsOf(m, 1) != "(1:0.5 2:0.5)" {
		t.Fatalf("the group is %v, the splits %s", got, splitsOf(m, 1))
	}
	m.AddToGroup(2, m.GroupsIn(1)[0].ID)
	if got := groupTabs(m, 1); !slices.Equal(got[0], []engine.TabID{3, 4, 5, 1, 2}) {
		t.Fatalf("the group is %v", got)
	}
}

func TestASplitIsOfOneGroupOneWorkspaceOneWindowAndNoPin(t *testing.T) {
	m, _ := five(t)
	g := m.CreateGroup([]engine.TabID{1, 2}, "", "")
	m.SplitTab(3, 1, Right)
	if x, _ := m.Get(3); x.Group != g {
		t.Fatalf("3 is in %q, not 1's group", x.Group)
	}
	m.SplitTab(1, 5, Left)
	if x, _ := m.Get(1); x.Group != "" {
		t.Fatalf("1 is still in %q", x.Group)
	}
	expect(t, m, "out of the group", "(1:0.5 5:0.5)", "3 2 4 1 5", 1)
	work := m.CreateIn(1, "w1")
	m.SplitTab(work, 5, Left)
	if got := splitsOf(m, 1); got != "(1:0.5 5:0.5)" {
		t.Fatalf("a tab of another workspace joined: %s", got)
	}
	m.Bind(1, "p1")
	if got := splitsOf(m, 1); got != "" {
		t.Fatalf("a pinned tab is in %s", got)
	}
	m.SplitTab(1, 5, Left)
	m.SplitTab(5, 1, Left)
	if got := splitsOf(m, 1); got != "" {
		t.Fatalf("a pinned tab joined %s", got)
	}
	m.SplitTab(4, 5, Left)
	m.AddWindow(2)
	m.Create(2)
	m.Activate(5)
	m.Move(5, 2, 0)
	if splitsOf(m, 1) != "" || splitsOf(m, 2) != "" || m.ActiveIn(1) != 4 {
		t.Fatalf("moved to a window: %q, %q, active %d", splitsOf(m, 1), splitsOf(m, 2), m.ActiveIn(1))
	}
}

func TestADividerMovesOnlyItsOwnSplit(t *testing.T) {
	m, _ := five(t)
	m.SplitTab(2, 1, Right)
	id := m.SplitsIn(1)[0].ID
	pane := func(id engine.TabID) *Node { return &Node{Tab: id} }
	m.SizeSplit(id, &Node{Dir: Row, Parts: []*Node{pane(1), pane(2)}, Sizes: []float64{3, 1}})
	expect(t, m, "sized", "(1:0.75 2:0.25)", "1 2 3 4 5", 2)
	for _, n := range []*Node{
		nil,
		{Dir: Column, Parts: []*Node{pane(1), pane(2)}, Sizes: []float64{1, 1}},
		{Dir: Row, Parts: []*Node{pane(1), pane(3)}, Sizes: []float64{1, 1}},
		{Dir: Row, Parts: []*Node{pane(1), pane(2)}, Sizes: []float64{1, 0}},
		{Dir: Row, Parts: []*Node{pane(1), pane(2)}, Sizes: []float64{1}},
	} {
		m.SizeSplit(id, n)
		expect(t, m, "refused", "(1:0.75 2:0.25)", "1 2 3 4 5", 2)
	}
}

func TestANewTabOpensInASplit(t *testing.T) {
	m, _ := five(t)
	m.Activate(1)
	id := m.CreateSplit(1, Bottom, "", true)
	expect(t, m, "new", fmt.Sprintf("[1:0.5 %d:0.5]", id), fmt.Sprintf("1 %d 2 3 4 5", id), id)
	back := m.CreateSplit(2, Right, "https://a.test/", false)
	expect(t, m, "behind", fmt.Sprintf("[1:0.5 %d:0.5] (2:0.5 %d:0.5)", id, back), fmt.Sprintf("1 %d 2 %d 3 4 5", id, back), id)
	if m.CreateSplit(99, Right, "", true) != 0 {
		t.Fatal("a tab opened beside none")
	}
}

// A pane that came back with the session shows without being the active tab, so showing its
// split loads it.
func TestAKeptSplitLoadsAsItShows(t *testing.T) {
	m, _ := five(t)
	a := m.Restore(1, "", "https://a.test/", "A", false)
	b := m.Restore(1, "", "https://b.test/", "B", false)
	m.RestoreSplit(1, &Node{Dir: Row, Parts: []*Node{{Tab: a}, {Tab: b}}, Sizes: []float64{1, 3}})
	if len(m.waiting) != 2 {
		t.Fatalf("%d wait before the split shows", len(m.waiting))
	}
	m.Activate(a)
	if len(m.waiting) != 0 {
		t.Fatalf("still waiting as the split shows: %v", m.waiting)
	}
	if got := splitsOf(m, 1); got != fmt.Sprintf("(%d:0.25 %d:0.75)", a, b) {
		t.Fatalf("splits %s", got)
	}
}

// Links opened from a page of a split go after the split, in the order they were opened, in a
// group and out of one.
func TestLinksFromASplitGoAfterItInOrder(t *testing.T) {
	for _, grouped := range []bool{false, true} {
		m, _ := five(t)
		m.SplitTab(2, 1, Right)
		if grouped {
			m.CreateGroup([]engine.TabID{1}, "", "")
		}
		m.Activate(1)
		m.HandleTabOpened(1, 6, "https://a.test/", m.tabs[1].Workspace, false, true)
		m.HandleTabOpened(1, 7, "https://b.test/", m.tabs[1].Workspace, false, true)
		expect(t, m, "links", "(1:0.5 2:0.5)", "1 2 6 7 3 4 5", 1)
		if g, _ := m.group(m.tabs[1].Group); grouped && (g == nil || len(g.Tabs) != 4 || g.Tabs[2] != 6 || g.Tabs[3] != 7) {
			t.Fatalf("the group is %v", g)
		}
	}
}

// Closing a tab just opened in a split shows the split still, not the tab used before.
func TestClosingANewPaneKeepsTheSplitShown(t *testing.T) {
	m, _ := five(t)
	m.SplitTab(2, 1, Right)
	m.Activate(4)
	id := m.CreateSplit(2, Right, "", true)
	if m.windows[1].newTab != id {
		t.Fatal("it isn't a new tab, so this shows nothing")
	}
	m.Close(id)
	expect(t, m, "closed", "(1:0.5 2:0.5)", "1 2 3 4 5", 2)
}
