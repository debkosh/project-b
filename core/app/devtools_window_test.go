package app_test

import (
	"slices"
	"testing"

	"projectb/commands"
	"projectb/engine"
)

// Developer Tools opens the active tab's, from its menu row and by its key, before the page
// can take the key; it is off on a page of ours, and in no menu off the Mac.
func TestDeveloperTools(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.onMain(func() { r.a.Commands.WriteFor(commands.Mac) })
	r.visit("https://a.test/")
	tab := r.activeID()
	press := func() (took bool) {
		r.onMain(func() {
			took = r.a.Commands.Key(engine.Key{Code: 'I', Mods: engine.ModAlt | engine.ModCmd}, engine.KeyBeforePage)
		})
		return
	}

	r.e.Fire(1, 0, "menu", "dev.tools")
	r.e.Settle()
	if got := r.e.Inspected(); !slices.Equal(got, []engine.TabID{tab}) {
		t.Fatalf("Developer Tools opened %v", got)
	}
	if !press() {
		t.Fatal("the page got the key first")
	}
	if got := r.e.Inspected(); !slices.Equal(got, []engine.TabID{tab, tab}) {
		t.Fatalf("the key opened %v", got)
	}

	r.onMain(func() { r.a.MenuChosen("app.settings") })
	r.waitForTab(func(t map[string]any) bool { return t["page"] == "settings" })
	r.e.Fire(1, 0, "menu", "dev.tools")
	press()
	r.e.Settle()
	if got := r.e.Inspected(); len(got) != 2 {
		t.Fatalf("Settings' own page was opened in the tools: %v", got)
	}

	// row says whether the menu has it.
	row := func() (has bool) {
		var walk func([]engine.MenuItem)
		walk = func(items []engine.MenuItem) {
			for _, it := range items {
				has = has || it.Action == "dev.tools"
				walk(it.Items)
			}
		}
		r.onMain(func() { walk(r.e.Menu()) })
		return
	}
	if !row() {
		t.Fatal("a Mac's menu has no Developer Tools")
	}
	r.onMain(func() { r.a.Commands.WriteFor(commands.Linux) })
	r.onMain(func() { r.a.Tabs.Create(1) })
	r.e.Settle()
	if row() {
		t.Fatal("Developer Tools is in a menu off the Mac")
	}
}
