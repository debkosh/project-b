package downloads

import (
	"path/filepath"
	"testing"

	"projectb/engine"
	"projectb/mockengine"
	"projectb/mocksystem"
)

// A download whose network went is still a running one that says what it waits for: no
// speed, no Retry; Resume and Cancel reach the engine's own download. Its network going and
// coming back each send the list, as a step of its bytes doesn't.
func TestADownloadWaitsForItsNetwork(t *testing.T) {
	e, sys := mockengine.New(), mocksystem.New(func(f func()) { f() })
	dir := t.TempDir()
	m := New(e, sys, t.TempDir(), dir)
	lists, steps := 0, 0
	m.OnChanged(func() { lists++ })
	m.OnProgress(func(Item) { steps++ })
	say := func(s engine.DownloadState, got int64) Item {
		m.Updated(engine.Download{ID: 1, Path: filepath.Join(dir, "film.mp4"), URL: "https://a.test/film.mp4", State: s, Received: got, Total: 40})
		return m.List()[0]
	}
	say(engine.DownloadProgress, 10)
	for s, want := range map[engine.DownloadState]string{engine.DownloadWaitingWiFi: "wifi", engine.DownloadWaiting: "network"} {
		lists, steps = 0, 0
		if it := say(s, 12); it.State != "progress" || it.WaitsFor != want || it.Speed != 0 || it.Reason != "" || it.Received != 12 {
			t.Fatalf("waiting for %s is %+v", want, it)
		}
		if lists != 1 || steps != 0 {
			t.Fatalf("its network going sent %d lists and %d steps, want the list", lists, steps)
		}
		if it := say(engine.DownloadProgress, 13); it.WaitsFor != "" || lists != 2 {
			t.Fatalf("going on is %+v, %d lists sent", it, lists)
		}
		say(engine.DownloadProgress, 14)
		if lists != 2 || steps != 1 {
			t.Fatalf("a step sent %d lists and %d steps, want one step more", lists, steps)
		}
	}
	// A waiting one is told to the phone's notification as it is, and one that gives up fails.
	say(engine.DownloadWaitingWiFi, 15)
	if n := e.Notices(); n[len(n)-1].State != engine.DownloadWaitingWiFi {
		t.Fatalf("its notification was told %+v", n[len(n)-1])
	}
	if it := say(engine.DownloadFailed, 15); it.State != "failed" || it.WaitsFor != "" {
		t.Fatalf("given up is %+v", it)
	}
}
