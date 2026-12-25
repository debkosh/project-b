package memory

import (
	"reflect"
	"testing"

	"projectb/engine"
)

const mb = 1 << 20

func read(ps ...engine.Process) Usage {
	// 9 is a page of ours.
	return Read(engine.Memory{Processes: ps}, func(id engine.TabID) bool { return id != 9 })
}

func ids(t ...engine.TabID) []engine.TabID { return t }

func page(bytes int64, pages []engine.TabID, tabs ...engine.TabID) engine.Process {
	return engine.Process{Kind: engine.ProcessRenderer, Bytes: bytes * mb, Pages: pages, Tabs: append(append([]engine.TabID{}, pages...), tabs...)}
}

func TestEachProcessHasOneRow(t *testing.T) {
	u := read(
		engine.Process{Kind: engine.ProcessBrowser, Bytes: 100 * mb},
		engine.Process{Kind: engine.ProcessGraphics, Bytes: 200 * mb},
		page(50, ids(1)),
		page(80, ids(2, 3)),
		// Tab 4's own page, whose site tab 1 embeds too.
		page(60, ids(4), 1),
		// Tab 1's embedded page.
		engine.Process{Kind: engine.ProcessRenderer, Bytes: 30 * mb, Tabs: ids(1), Sites: []string{"ads.example"}},
		// One the two that share a process embed.
		engine.Process{Kind: engine.ProcessRenderer, Bytes: 5 * mb, Tabs: ids(2, 3)},
		// One site's in three tabs, and a small one.
		engine.Process{Kind: engine.ProcessRenderer, Bytes: 40 * mb, Tabs: ids(1, 2, 4), Sites: []string{"player.example"}},
		engine.Process{Kind: engine.ProcessRenderer, Bytes: 3 * mb, Tabs: ids(1, 4), Sites: []string{"count.example"}},
		// The windows' interface, and a page of ours.
		page(20, nil), page(10, ids(9)),
	)
	want := []Row{
		{Tabs: ids(2, 3), Bytes: 85 * mb},
		{Tabs: ids(1), Bytes: 80 * mb},
		{Tabs: ids(4), Bytes: 60 * mb},
		{Tabs: ids(1, 2, 4), Bytes: 40 * mb, Embedded: true, Sites: []string{"player.example"}},
		{Bytes: 3 * mb, Embedded: true},
	}
	if !reflect.DeepEqual(u.Rows, want) {
		t.Fatalf("rows\n%+v, want\n%+v", u.Rows, want)
	}
	if own := []Part{{"Graphics", 200 * mb}, {"Browser", 100 * mb}, {"Interface", 30 * mb}}; !reflect.DeepEqual(u.Own, own) {
		t.Fatalf("own %+v, want %+v", u.Own, own)
	}
	sum := u.Tabs
	for _, p := range u.Own {
		sum += p.Bytes
	}
	if u.Total != 598*mb || sum != u.Total {
		t.Fatalf("total %d, rows and parts %d, want both %d", u.Total/mb, sum/mb, 598)
	}
}

// An extension's process is the extensions', whichever tab has a page of it; a process of a
// kind not known is Other, never left out.
func TestExtensionsAndOthersAreNamed(t *testing.T) {
	u := read(
		engine.Process{Kind: engine.ProcessExtension, Bytes: 7 * mb, Tabs: ids(1)},
		engine.Process{Kind: "utility", Bytes: 2 * mb},
		engine.Process{Kind: "something new", Bytes: 1 * mb},
	)
	if want := []Part{{"Extensions", 7 * mb}, {"Other", 3 * mb}}; !reflect.DeepEqual(u.Own, want) || len(u.Rows) != 0 {
		t.Fatalf("own %+v, rows %+v", u.Own, u.Rows)
	}
}

func TestNothingReadIsNothing(t *testing.T) {
	if u := read(); u.Total != 0 || u.Rows != nil || u.Own != nil {
		t.Fatalf("%+v", u)
	}
}
