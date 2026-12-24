package downloads

import (
	"path/filepath"
	"testing"

	"projectb/engine"
	"projectb/mockengine"
	"projectb/mocksystem"
)

// A dangerous site's download is listed, stopped and why, with nothing saved and no Retry: under
// the address asked for, with the site's own beside it after a redirect. The same address again
// is the same row, first in the list, and a Retry refused keeps its row.
func TestARefusedDownloadIsListedAndSaysWhy(t *testing.T) {
	dir := t.TempDir()
	e, sys := mockengine.New(), mocksystem.New(func(f func()) { f() })
	m := New(e, sys, t.TempDir(), dir)
	const why, bad, good = "harm.test may harm your device", "https://harm.test/a.zip", "https://a.test/get"
	id := m.Refuse(engine.DownloadRequest{ID: 1, Tab: 1, URL: bad, Name: "a.zip", Through: []string{good}}, bad, why)
	it := m.List()[0]
	if it.ID != id || it.Name != "a.zip" || it.URL != good || it.Via != bad || !it.ViaLast || it.State != "failed" || it.Stopped != why || !it.NoRetry || it.Path != "" {
		t.Fatalf("refused after a redirect: %+v", it)
	}
	other := m.Refuse(engine.DownloadRequest{ID: 2, Tab: 1, URL: bad, Name: "a.zip"}, bad, why)
	if it := m.List()[0]; other == id || it.Via != "" || it.ViaLast || it.URL != bad {
		t.Fatalf("refused at its own address: %+v", it)
	}
	if again := m.Refuse(engine.DownloadRequest{ID: 3, Tab: 1, URL: bad, Name: "a.zip", Through: []string{good}}, bad, why); again != id || len(m.List()) != 2 || m.List()[0].ID != id {
		t.Fatalf("refused again: id %d, list %+v", again, m.List())
	}
	m.Refuse(engine.DownloadRequest{ID: 4, Tab: 1, URL: "https://b.test/c.zip", Name: "c.zip", Through: []string{"https://b.test/get", bad}}, bad, why)
	if it := m.List()[0]; it.URL != "https://b.test/get" || it.Via != bad || it.ViaLast {
		t.Fatalf("refused on its way through: %+v", it)
	}
	m.Act(m.List()[0].ID, "remove")
	m.Act(id, "retry")
	if m.running(site(good)) != 0 {
		t.Fatal("a refused one was retried")
	}

	m.Updated(engine.Download{ID: 9, Path: filepath.Join(dir, "b.zip"), URL: "https://harm.test/b.zip", State: engine.DownloadFailed, Referrer: "https://harm.test/"})
	row := m.List()[0].ID
	m.Act(row, "retry")
	if page := m.PageOfRow(engine.DownloadRequest{ID: 10, URL: "https://harm.test/b.zip"}); page != "https://harm.test/" {
		t.Fatalf("a Retry's page: %q", page)
	}
	if got := m.Refuse(engine.DownloadRequest{ID: 10, URL: "https://harm.test/b.zip", Name: "b.zip"}, "https://harm.test/b.zip", why); got != row || len(m.List()) != 3 || m.List()[0].Stopped != why {
		t.Fatalf("a Retry refused: id %d, want %d, list %+v", got, row, m.List())
	}
}
