package downloads

import (
	"path/filepath"
	"testing"

	"projectb/engine"
	"projectb/mockengine"
	"projectb/mocksystem"
)

// A running download's steps go out as its row alone, and only its start and its end as the
// whole list: a long list sent whole on every step was drawn again whole each time, and a
// phone's Downloads page lagged while a download ran.
func TestARunningDownloadsStepsSendItsRowAlone(t *testing.T) {
	e, sys := mockengine.New(), mocksystem.New(func(f func()) { f() })
	dir := t.TempDir()
	m := New(e, sys, t.TempDir(), dir)
	var lists int
	var rows []Item
	m.OnChanged(func() { lists++ })
	m.OnProgress(func(it Item) { rows = append(rows, it) })
	path := filepath.Join(dir, "film.mp4")
	step := func(state engine.DownloadState, got int64) {
		m.Updated(engine.Download{ID: 1, Path: path, URL: "https://a.test/film.mp4", State: state, Received: got, Total: 300})
	}

	step(engine.DownloadProgress, 0)
	if lists != 1 || len(rows) != 0 {
		t.Fatalf("its start: %d lists, %d rows; want the list once", lists, len(rows))
	}
	step(engine.DownloadProgress, 100)
	step(engine.DownloadProgress, 200)
	if lists != 1 || len(rows) != 2 || rows[1].Received != 200 || rows[1].State != "progress" || rows[1].Name != "film.mp4" {
		t.Fatalf("two steps: %d lists, rows %+v; want two rows, the second at 200", lists, rows)
	}
	step(engine.DownloadDone, 300)
	if lists != 2 || len(rows) != 2 {
		t.Fatalf("its end: %d lists, %d rows; want the list again", lists, len(rows))
	}
}
