package app_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"projectb/commands"
	"projectb/engine"
)

// Developer Tools opens the active tab's in a tab beside it, from its menu row and by its key,
// before the page can take the key, and goes to that tab when it is open; it is off on a page
// of ours, the tools' own among them, and in no menu off the Mac.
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
	tools := r.activeID()
	r.onMain(func() {
		if x, _ := r.a.Tabs.Get(tools); x.Tools != tab || x.URL != "devtools://devtools/" || !x.Loading || len(r.a.Tabs.SplitsIn(1)) != 1 {
			t.Errorf("the tools' tab is %+v", x)
		}
	})
	if press() {
		t.Fatal("the key opened tools for the tools")
	}
	r.onMain(func() { r.a.Tabs.Activate(tab) })
	if !press() {
		t.Fatal("the page got the key first")
	}
	r.e.Settle()
	if got := r.e.Inspected(); len(got) != 1 || r.activeID() != tools {
		t.Fatalf("the key opened %v, active %v", got, r.activeID())
	}

	r.onMain(func() { r.a.MenuChosen("app.settings") })
	r.waitForTab(func(t map[string]any) bool { return t["page"] == "settings" })
	r.e.Fire(1, 0, "menu", "dev.tools")
	press()
	r.e.Settle()
	if got := r.e.Inspected(); len(got) != 1 {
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

// The tools' tab isn't kept over a restart: its tab is, alone. A session that names the
// tools' address, by a hand or a fault, opens no tools.
func TestToolsDontComeBackAfterARestart(t *testing.T) {
	dir := t.TempDir()
	r := start(t, dir)
	r.onMain(func() { r.a.Commands.WriteFor(commands.Mac) })
	r.visit("https://a.test/")
	r.onMain(func() { r.a.MenuChosen("dev.tools") })
	r.e.Settle()
	if got := r.urls(); len(got) != 2 {
		t.Fatalf("the tabs are %v", got)
	}
	r.stop()
	again := start(t, dir)
	if got := again.urls(); !slices.Equal(got, []string{"https://a.test/"}) {
		t.Fatalf("after a restart the tabs are %v", got)
	}
	again.stop()

	file := filepath.Join(dir, "session.json")
	kept, _ := os.ReadFile(file)
	os.WriteFile(file, []byte(strings.Replace(string(kept), "https://a.test/", "devtools://devtools/", 1)), 0o600)
	last := start(t, dir)
	defer last.stop()
	last.e.Settle()
	last.onMain(func() {
		for _, tab := range last.a.Tabs.All() {
			if tab.Tools != 0 || tab.Page != "" || last.e.Loaded(tab.ID) == "devtools://devtools/" {
				t.Errorf("the session opened %+v, at %q", tab, last.e.Loaded(tab.ID))
			}
		}
	})
}

// A workspace deleted with a tab and its tools in it, alone in their window: both close, and
// the window stays with a new tab.
func TestDeletingAWorkspaceClosesItsTools(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "workspaces.json"), []byte(`{"version":2,"workspaces":[{"id":"0a1b2c3d","name":"Work","color":"#5b7fd6"},{"id":"","name":"Main","color":"#3470d0"}]}`), 0o600)
	r := start(t, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.onMain(func() {
		r.a.Commands.WriteFor(commands.Mac)
		r.a.MenuChosen("dev.tools")
	})
	r.e.Settle()
	r.shell(`{"t":"deleteWorkspace","workspace":"0a1b2c3d"}`)
	r.e.Settle()
	r.onMain(func() {
		if all := r.a.Tabs.AllIn(1); len(all) != 1 || all[0].Page != "" || all[0].URL != "" || all[0].Workspace != "" {
			t.Errorf("the window has %+v", all)
		}
	})
}
