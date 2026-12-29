package app_test

import (
	"fmt"
	"slices"
	"testing"

	"projectb/engine"
	"projectb/tabs"
)

// Print… prints the active tab's page, from the menu bar and from a right-click; a page's
// own window.print() prints it while its tab is the one shown, and not from behind.
func TestPrintingAPage(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	tab := r.activeID()

	r.e.Fire(1, 0, "menu", "page.print")
	r.e.Settle()
	if got := r.e.Printed(); !slices.Equal(got, []engine.TabID{tab}) {
		t.Fatalf("Print… printed %v", got)
	}

	r.choose(r.rightClick(`{}`), "page.print")
	r.e.Settle()
	if got := r.e.Printed(); !slices.Equal(got, []engine.TabID{tab, tab}) {
		t.Fatalf("the right-click's Print… printed %v", got)
	}

	r.e.Fire(1, tab, "print", "")
	r.e.Settle()
	if got := r.e.Printed(); !slices.Equal(got, []engine.TabID{tab, tab, tab}) {
		t.Fatalf("window.print() printed %v", got)
	}

	// A link opened in a new tab opens behind; its page can't print from there.
	r.choose(r.rightClick(`{"link":"https://b.test/"}`), "link.newTab")
	r.waitForTab(func(t map[string]any) bool { return t["url"] == "https://b.test/" && t["loading"] == false })
	var behind engine.TabID
	r.onMain(func() {
		for _, t := range r.a.Tabs.All() {
			if t.URL == "https://b.test/" {
				behind = t.ID
			}
		}
	})
	r.e.Fire(1, behind, "print", "")
	r.e.Settle()
	if got := r.e.Printed(); len(got) != 3 {
		t.Fatalf("a tab behind printed: %v", got)
	}
}

// A document prints once its page says its pages lie ready, once for each Print…, and not from behind.
func TestPrintingAPDF(t *testing.T) {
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
	says(`{"t":"ready"}`)
	print := func() { r.e.Fire(1, 0, "menu", "page.print"); r.e.Settle() }

	says(`{"t":"printable"}`)
	print()
	r.main(func() {
		all := r.e.Document(doc.ID)
		if got := string(all[len(all)-1].Data); got != `{"here":true,"t":"print"}` {
			t.Errorf("its page was asked %s", got)
		}
	})
	if got := r.e.Printed(); len(got) != 0 {
		t.Fatalf("printed before its pages lay ready: %v", got)
	}
	says(`{"t":"printable","here":true}`)
	says(`{"t":"printable","here":true}`)
	if got := r.e.Printed(); !slices.Equal(got, []engine.TabID{doc.ID}) {
		t.Fatalf("Print… printed %v", got)
	}
	print()
	r.main(func() { r.a.Tabs.Activate(1) })
	says(`{"t":"printable","here":true}`)
	if got := r.e.Printed(); len(got) != 1 {
		t.Fatalf("it printed from behind: %v", got)
	}
}
