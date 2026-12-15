package downloads

import (
	"path/filepath"
	"testing"
	"time"

	"projectb/engine"
	"projectb/mockengine"
	"projectb/mocksystem"
)

// A running download's row carries its speed, measured over a second or more and smoothed,
// for the Downloads page's speed and time left; paused, it has none, and starts over after.
func TestARunningDownloadsRowCarriesItsSpeed(t *testing.T) {
	at := time.Unix(1000, 0)
	now = func() time.Time { return at }
	defer func() { now = time.Now }()
	e, sys := mockengine.New(), mocksystem.New(func(f func()) { f() })
	dir := t.TempDir()
	m := New(e, sys, t.TempDir(), dir)
	var last Item
	m.OnProgress(func(it Item) { last = it })
	path := filepath.Join(dir, "film.mp4")
	step := func(after time.Duration, got int64, paused bool) int64 {
		at = at.Add(after)
		m.Updated(engine.Download{ID: 1, Path: path, URL: "https://a.test/film.mp4", State: engine.DownloadProgress, Received: got, Total: 100_000_000, Paused: paused})
		return last.Speed
	}

	step(0, 0, false)
	if s := step(500*time.Millisecond, 500_000, false); s != 0 {
		t.Fatalf("half a second in: speed %d, want none yet", s)
	}
	if s := step(500*time.Millisecond, 1_000_000, false); s != 1_000_000 {
		t.Fatalf("a second in, a megabyte: speed %d, want 1000000", s)
	}
	if s := step(time.Second, 3_000_000, false); s != 1_300_000 {
		t.Fatalf("then 2 MB in a second: speed %d, want 1300000, smoothed", s)
	}
	if s := step(time.Second, 3_000_000, true); s != 0 {
		t.Fatalf("paused: speed %d, want none", s)
	}
	step(time.Second, 3_000_000, false)
	if s := step(time.Second, 3_500_000, false); s != 500_000 {
		t.Fatalf("resumed: speed %d, want 500000, not smoothed with before the pause", s)
	}
	m.Updated(engine.Download{ID: 1, Path: path, URL: "https://a.test/film.mp4", State: engine.DownloadDone, Received: 100_000_000, Total: 100_000_000})
	if got := m.List()[0].Speed; got != 0 {
		t.Fatalf("done: speed %d, want none", got)
	}
}
