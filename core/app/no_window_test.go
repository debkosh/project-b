package app_test

import (
	"testing"

	"projectb/engine"
)

// Once the last window has closed the app is ending, and what arrives after it on a later
// turn is left undone: each of these opened a tab in no window, and stopped the app.
func TestNothingActsOnceTheLastWindowClosed(t *testing.T) {
	// Each way in, run on the turn after the window closed; the app still answers after it.
	gone := func(t *testing.T, way func(r *rig, download int)) {
		r := startDownloading(t, t.TempDir(), t.TempDir())
		r.visit("https://a.test/")
		r.show(1)
		r.e.Fire(1, 0, "download", "https://a.test/files/page.html")
		id := int(first(r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" }))["id"].(float64))
		r.e.Post(func() { r.a.WindowClosed(1) })
		r.e.Post(func() { way(r, id) })
		r.e.Settle()
		var tabs int
		done := make(chan struct{})
		r.e.Post(func() { tabs = len(r.a.Tabs.All()); close(done) })
		<-done
		if tabs != 0 {
			t.Fatalf("%d tabs with no window", tabs)
		}
	}
	ways := map[string]func(r *rig, download int){
		"a link handed over": func(r *rig, _ int) { r.a.Handover([]string{"https://b.test/"}) },
		"a page of ours handed over": func(r *rig, _ int) {
			r.a.Handover([]string{"project-b://sync?address=https%3A%2F%2Fsync.example.test%2Fsync%2Fabc"})
		},
		"New Tab's key": func(r *rig, _ int) {
			r.a.Key(engine.Key{Code: 'T', Mods: engine.ModCmd}, engine.KeyBeforePage, engine.SurfacePage)
		},
		"the menu's New Tab":  func(r *rig, _ int) { r.a.MenuChosen("tab.new") },
		"the menu's Settings": func(r *rig, _ int) { r.a.MenuChosen("app.settings") },
		"the menu's History":  func(r *rig, _ int) { r.a.MenuChosen("history.show") },
		"a download opened":   func(r *rig, download int) { r.a.Downloads.Act(download, "open") },
	}
	for name, way := range ways {
		t.Run(name, func(t *testing.T) { gone(t, way) })
	}
}
