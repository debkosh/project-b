package commands

import (
	"encoding/json"
	"testing"

	"projectb/mockengine"
)

// The shell's menu is the menu bar's tree for this window and its profile: what is the whole
// program's or made for a key stays out, a phone leaves the desktop's out, only the shell's
// own actions of the shells' show, a submenu of one action is that action, a list keeps its
// submenu, the app menu's items lead, an entry marked for the top level follows its menu
// there, and no line is left at an end or doubled.
func TestTheShellsMenu(t *testing.T) {
	m := New(mockengine.New(), t.TempDir(), func() bool { return false })
	for _, a := range []Action{
		{ID: "app.about"}, {ID: "app.settings", Title: "Settings…"}, {ID: "app.quit"},
		{ID: "tab.new", Title: "New Tab"}, {ID: "window.new", Title: "New Window"}, {ID: "tab.close", Title: "Close Tab", Enabled: func() bool { return false }},
		{ID: "page.print", Title: "Print…"},
		{ID: "edit.copy"}, {ID: "find.open", Title: "Find…"}, {ID: "find.next"},
		{ID: "view.tabsSide", Title: "Tabs on Side", Checked: func() bool { return true }},
		{ID: "arshell.ownTest", Title: "Curve's", Shell: "arshell"}, {ID: "tmshell.ownTest", Title: "Zoom Pane", Shell: "tmshell"},
	} {
		m.Register(a)
	}
	m.RegisterList(List{ID: "shells", Items: func() []ListItem { return []ListItem{{Key: "tmshell", Title: "Terminal", Checked: true}} }})
	m.Load()
	m.tree = []Node{
		{Title: "Project B", Role: "app", Items: []Node{{Action: "app.about", Scope: ScopeApp}, {Separator: true}, {Action: "app.settings"}, {Separator: true}, {Action: "app.quit", Scope: ScopeApp}}},
		{Title: "File", Items: []Node{{Action: "tab.new"}, {Action: "window.new", Desktop: true}, {Separator: true}, {Separator: true}, {Action: "tab.close"}, {Separator: true}, {Action: "page.print", Shell: ShellTop}}},
		{Title: "Edit", Items: []Node{{Action: "edit.copy", Scope: ScopeKeys}, {Separator: true}, {Title: "Find", Items: []Node{{Action: "find.open"}, {Action: "find.next", Scope: ScopeKeys}}}}},
		{Title: "View", Items: []Node{{Action: "view.tabsSide", Desktop: true}, {Title: "Shell", Items: []Node{{List: "shells"}}}, {Action: "arshell.ownTest"}, {Action: "tmshell.ownTest"}}},
		{Title: "Profiles", Scope: ScopeApp, Items: []Node{{Action: "tab.new"}}},
	}
	got := func(phone bool) string {
		b, _ := json.Marshal(m.ShellMenu("tmshell", phone))
		return string(b)
	}
	desktop := `[{"title":"Settings…","action":"app.settings","enabled":true},{"separator":true},` +
		`{"title":"File","items":[{"title":"New Tab","action":"tab.new","enabled":true},{"title":"New Window","action":"window.new","enabled":true},{"separator":true},{"title":"Close Tab","action":"tab.close"}]},` +
		`{"title":"Print…","action":"page.print","enabled":true},` +
		`{"title":"Find…","action":"find.open","enabled":true},` +
		`{"title":"View","items":[{"title":"Tabs on Side","action":"view.tabsSide","enabled":true,"checked":true,"checkable":true},{"title":"Shell","items":[{"title":"Terminal","action":"shells:tmshell","enabled":true,"checked":true,"checkable":true}]},{"title":"Zoom Pane","action":"tmshell.ownTest","enabled":true}]}]`
	if g := got(false); g != desktop {
		t.Fatalf("on a desktop the shell's menu is\n%s\nnot\n%s", g, desktop)
	}
	phone := `[{"title":"Settings…","action":"app.settings","enabled":true},{"separator":true},` +
		`{"title":"File","items":[{"title":"New Tab","action":"tab.new","enabled":true},{"separator":true},{"title":"Close Tab","action":"tab.close"}]},` +
		`{"title":"Print…","action":"page.print","enabled":true},` +
		`{"title":"Find…","action":"find.open","enabled":true},` +
		`{"title":"View","items":[{"title":"Shell","items":[{"title":"Terminal","action":"shells:tmshell","enabled":true,"checked":true,"checkable":true}]},{"title":"Zoom Pane","action":"tmshell.ownTest","enabled":true}]}]`
	if g := got(true); g != phone {
		t.Fatalf("on a phone the shell's menu is\n%s\nnot\n%s", g, phone)
	}
}

// An entry only for Android shows there alone, though Android keys as Linux; one whose
// check is off still says it has one.
func TestAnAndroidEntry(t *testing.T) {
	m := New(mockengine.New(), t.TempDir(), func() bool { return false })
	m.Register(Action{ID: "page.desktopSite", Title: "Desktop site", Checked: func() bool { return false }})
	m.Load()
	m.tree = []Node{{Title: "View", Items: []Node{{Action: "page.desktopSite", Only: "android", Shell: ShellTop}}}}
	menu := func() string {
		b, _ := json.Marshal(m.ShellMenu("mwshell", true))
		return string(b)
	}
	m.platform, m.os = Linux, "linux"
	if g := menu(); g != "null" && g != "[]" {
		t.Errorf("on Linux the shell's menu is %s", g)
	}
	m.os = "android"
	if g, want := menu(), `[{"title":"Desktop site","action":"page.desktopSite","enabled":true,"checkable":true}]`; g != want {
		t.Errorf("on Android the shell's menu is\n%s\nnot\n%s", g, want)
	}
}
