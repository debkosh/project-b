package app_test

import (
	"fmt"
	"slices"
	"testing"

	"projectb/engine"
	"projectb/tabs"
)

// findState is the find message's find, or nil for none.
func (r *rig) find(match func(f map[string]any) bool) map[string]any {
	r.t.Helper()
	m := r.waitFor(func(m map[string]any) bool {
		if m["t"] != "find" {
			return false
		}
		f, _ := m["find"].(map[string]any)
		return match(f)
	})
	f, _ := m["find"].(map[string]any)
	return f
}

func TestFindInPage(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	r.e.Fire(1, 0, "menu", "find.open")
	r.find(func(f map[string]any) bool { return f != nil && f["text"] == "" })
	r.waitFor(func(m map[string]any) bool { return m["t"] == "focusFind" })

	r.shell(`{"t":"findText","tab":1,"text":"mock"}`)
	f := r.find(func(f map[string]any) bool { return f != nil && f["matches"] == float64(3) })
	if f["active"] != float64(1) || f["text"] != "mock" {
		t.Fatalf("find = %v", f)
	}
	r.shell(`{"t":"findNext","tab":1,"forward":true}`)
	r.find(func(f map[string]any) bool { return f != nil && f["active"] == float64(2) })
	r.shell(`{"t":"findNext","tab":1,"forward":false}`)
	r.shell(`{"t":"findNext","tab":1,"forward":false}`)
	r.find(func(f map[string]any) bool { return f != nil && f["active"] == float64(3) })

	r.shell(`{"t":"findText","tab":1,"text":"nothing here"}`)
	r.find(func(f map[string]any) bool {
		return f != nil && f["matches"] == float64(0) && f["active"] == float64(0)
	})

	// A find for a tab whose bar isn't open goes nowhere.
	r.shell(`{"t":"findText","tab":7,"text":"other"}`)
	r.shell(`{"t":"findClose","tab":1}`)
	r.find(func(f map[string]any) bool { return f == nil })
	r.e.Settle()
	if got := r.e.FindsStopped(); !slices.Equal(got, []engine.TabID{1}) {
		t.Fatalf("stopped = %v", got)
	}

	// Opened again, it searches for the last text, and Find Next with it closed opens it.
	r.e.Fire(1, 0, "menu", "find.next")
	r.find(func(f map[string]any) bool { return f != nil && f["text"] == "nothing here" })
}

// In a document the bar has its page look, which knows the words of pages not drawn yet; the engine's own
// find isn't asked. An answer to an earlier search, or one that makes no sense, counts for nothing.
func TestFindInAPDF(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/files/tides.pdf")
	pdf := first(r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" }))
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, pdf["id"]))
	r.e.Settle()
	var doc tabs.Tab
	r.main(func() { doc = r.a.Tabs.Active() })
	says := func(m string) { r.main(func() { r.a.DocumentMessage(doc.ID, []byte(m), false, 0) }) }
	asked := func() (last string) {
		r.e.Settle()
		r.main(func() {
			all := r.e.Document(doc.ID)
			last = string(all[len(all)-1].Data)
		})
		return
	}
	says(`{"t":"ready"}`)
	r.e.Fire(1, 0, "menu", "find.open")
	r.shell(fmt.Sprintf(`{"t":"findText","tab":%d,"text":"rocks"}`, doc.ID))
	if got := asked(); got != `{"id":1,"step":0,"t":"find","text":"rocks"}` {
		t.Fatalf("its page was asked %s", got)
	}
	says(`{"t":"found","id":1,"n":1,"of":7}`)
	r.find(func(f map[string]any) bool {
		return f != nil && f["matches"] == float64(7) && f["active"] == float64(1)
	})
	r.shell(fmt.Sprintf(`{"t":"findNext","tab":%d,"forward":false}`, doc.ID))
	if got := asked(); got != `{"id":2,"step":-1,"t":"find","text":"rocks"}` {
		t.Fatalf("the one before asked %s", got)
	}
	says(`{"t":"found","id":1,"n":5,"of":5}`)
	says(`{"t":"found","id":2,"n":9,"of":7}`)
	says(`{"t":"found","id":2,"n":7,"of":7}`)
	if f := r.find(func(f map[string]any) bool { return f != nil && f["active"] != float64(1) }); f["active"] != float64(7) || f["matches"] != float64(7) {
		t.Fatalf("find = %v", f)
	}
	r.shell(fmt.Sprintf(`{"t":"findClose","tab":%d}`, doc.ID))
	if got := asked(); got != `{"id":3,"step":0,"t":"find","text":""}` {
		t.Fatalf("closing it asked %s", got)
	}
	if got := r.e.FindsStopped(); len(got) != 0 {
		t.Fatalf("the engine was asked too: %v", got)
	}
}
