package downloads

import (
	"os"
	"path/filepath"
	"testing"

	"projectb/engine"
	"projectb/mockengine"
	"projectb/mocksystem"
)

// Earlier finds the download a page's new one repeats: the same address, its fragment
// aside, running, or done with its file there. Not a failed one, one whose file has gone, one
// with no tab, one through the Save panel, nor a blob's.
func TestEarlierIsARunningOrKeptDownloadOfTheSameAddress(t *testing.T) {
	e, sys := mockengine.New(), mocksystem.New(func(f func()) { f() })
	dir := t.TempDir()
	m := New(e, sys, t.TempDir(), dir)
	kept := filepath.Join(dir, "kept.zip")
	os.WriteFile(kept, []byte("x"), 0o644)
	m.Updated(engine.Download{ID: 1, Path: kept, URL: "https://a.test/kept.zip", State: engine.DownloadDone})
	m.Updated(engine.Download{ID: 2, Path: filepath.Join(dir, "gone.zip"), URL: "https://a.test/gone.zip", State: engine.DownloadDone})
	m.Updated(engine.Download{ID: 3, Path: filepath.Join(dir, "run.zip"), URL: "https://a.test/run.zip", State: engine.DownloadProgress})
	m.Updated(engine.Download{ID: 4, Path: filepath.Join(dir, "bad.zip"), URL: "https://a.test/bad.zip", State: engine.DownloadFailed})

	for _, c := range []struct {
		r    engine.DownloadRequest
		want string
	}{
		{engine.DownloadRequest{Tab: 1, URL: "https://a.test/kept.zip#pb-download=Kept"}, "done"},
		{engine.DownloadRequest{Tab: 1, URL: "https://a.test/run.zip"}, "progress"},
		{engine.DownloadRequest{Tab: 1, URL: "https://a.test/gone.zip"}, ""},
		{engine.DownloadRequest{Tab: 1, URL: "https://a.test/bad.zip"}, ""},
		{engine.DownloadRequest{Tab: 1, URL: "https://a.test/kept.zip?v=2"}, ""},
		{engine.DownloadRequest{Tab: 0, URL: "https://a.test/kept.zip"}, ""},
		{engine.DownloadRequest{Tab: 1, URL: "https://a.test/kept.zip", SaveAs: true}, ""},
		{engine.DownloadRequest{Tab: 1, URL: "blob:https://a.test/1234"}, ""},
	} {
		got := ""
		if it := m.Earlier(c.r); it != nil {
			got = it.State
		}
		if got != c.want {
			t.Errorf("Earlier(%+v) = %q, want %q", c.r, got, c.want)
		}
	}
}
