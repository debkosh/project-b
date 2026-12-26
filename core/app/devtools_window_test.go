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

// Inspect is the last row of a site's page's menu, whatever the press was on, and opens the
// tools on it; a page of ours, and any page off the Mac, has no such row.
func TestInspectInThePagesMenu(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.onMain(func() { r.a.Commands.WriteFor(commands.Mac) })
	r.visit("https://a.test/")
	r.show(1)
	tab := r.activeID()
	for _, press := range []string{`{}`, `{"link":"https://b.test/"}`, `{"selection":"words"}`, `{"editable":true}`} {
		if got := ids(r.rightClick(press)); got[len(got)-1] != "page.inspect" {
			t.Fatalf("a menu for %s ends %v", press, got)
		}
	}
	r.choose(r.rightClick(`{}`), "page.inspect")
	r.e.Settle()
	if got := r.e.InspectedAt(); !slices.Equal(got, []engine.TabID{tab}) {
		t.Fatalf("Inspect opened %v", got)
	}
	r.onMain(func() { r.a.Commands.WriteFor(commands.Linux) })
	if got := ids(r.rightClick(`{}`)); slices.Contains(got, "page.inspect") {
		t.Fatalf("Inspect is in a page's menu off the Mac: %v", got)
	}
}
