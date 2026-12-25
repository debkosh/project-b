//go:build extensions

package extensions

import (
	"testing"
	"time"

	"projectb/engine"
)

// installs is an engine that has only a list, which a test sets.
type installs struct {
	calls
	list []engine.Extension
}

// calls has the rest of the engine's functions, which no test here calls.
type calls interface{ engine.Extensions }

func (e *installs) Extensions() []engine.Extension  { return e.list }
func (e *installs) AnswerInstallPrompt(int64, bool) {}

// add answers yes to id's question and has it come in, its background failed or not yet.
func add(t *testing.T, e *installs, id string, failed bool) *Manager {
	m := New(e, t.TempDir(), func() engine.TabID { return 1 })
	m.HandlePrompt(engine.InstallPrompt{ID: 1, Extension: id, Name: "Never starts"})
	m.AnswerPrompt(true)
	e.list = append(e.list, engine.Extension{ID: id, Name: "Never starts", Failed: failed})
	m.HandleChanged()
	return m
}

func TestOneJustAddedThatFailsIsSaidOnce(t *testing.T) {
	e := &installs{}
	m := add(t, e, "a", false)
	if m.Partly() != nil {
		t.Fatal("said of one that hasn't failed")
	}
	e.list[0].Failed = true
	m.HandleChanged()
	if p := m.Partly(); p == nil || *p != (Partly{"a", "Never starts", false, false}) {
		t.Fatalf("partly = %+v", p)
	}
	m.DismissPartly()
	m.HandleChanged()
	if m.Partly() != nil {
		t.Fatal("said a second time")
	}
	// An update of it that fails as well is the row's to say.
	e.list[0].Failed = false
	m.HandleChanged()
	e.list[0].Failed = true
	m.HandleChanged()
	if m.Partly() != nil {
		t.Fatal("said again after an update")
	}
}

func TestOneThatFailsAsItComesInIsSaid(t *testing.T) {
	if m := add(t, &installs{}, "a", true); m.Partly() == nil {
		t.Fatal("not said")
	}
}

func TestOneThatFailsLaterIsTheRowsToSay(t *testing.T) {
	e := &installs{}
	m := add(t, e, "a", false)
	m.added = m.added.Add(-partlyWithin - time.Second)
	e.list[0].Failed = true
	m.HandleChanged()
	if m.Partly() != nil {
		t.Fatal("said, though it failed long after it came in")
	}
}

func TestOneThatFailsWithAnotherTabInFrontIsTheRowsToSay(t *testing.T) {
	e := &installs{}
	m := add(t, e, "a", false)
	m.activeTab = func() engine.TabID { return 2 }
	e.list[0].Failed = true
	m.HandleChanged()
	m.activeTab = func() engine.TabID { return 1 }
	m.HandleChanged()
	if m.Partly() != nil {
		t.Fatal("said over another page")
	}
}

func TestOneNobodyWasAskedAboutIsTheRowsToSay(t *testing.T) {
	e := &installs{}
	m := New(e, t.TempDir(), func() engine.TabID { return 1 })
	// As at a start with one installed, and as an import or sync brings one.
	e.list = []engine.Extension{{ID: "a", Failed: true}}
	m.HandleChanged()
	if m.Partly() != nil {
		t.Fatal("said of one the person didn't just add")
	}
}

// Tampermonkey does nothing before user scripts are allowed, and says so; uBlock Origin Lite has
// them as well, for custom filters alone, and nothing is said of it.
func TestOnlyAScriptManagerSaysItsScriptsAreOff(t *testing.T) {
	for id, want := range map[string]bool{"dhdgffkkebhmkfjojejmpbldmpobfkfo": true, "ddkjiahejlhfcafbddmgiahcphecmpfh": false} {
		e := &installs{}
		m := New(e, t.TempDir(), func() engine.TabID { return 1 })
		m.HandlePrompt(engine.InstallPrompt{ID: 1, Extension: id, Name: "Scripts"})
		m.AnswerPrompt(true)
		e.list = []engine.Extension{{ID: id, Name: "Scripts", UserScripts: "off"}}
		m.HandleChanged()
		if p := m.Partly(); (p != nil) != want || want && *p != (Partly{id, "Scripts", true, false}) {
			t.Errorf("%s, just added: %+v, want said %v", id, p, want)
		}
		if row := m.View().Installed[0]; row.ScriptsOff != want || row.UserScripts != "off" {
			t.Errorf("%s: its row says off %v with the switch %q, want %v", id, row.ScriptsOff, row.UserScripts, want)
		}
		m.DismissPartly()
		m.HandleChanged()
		if m.Partly() != nil {
			t.Errorf("%s: said a second time", id)
		}
		e.list[0].UserScripts = "on"
		m.HandleChanged()
		if m.View().Installed[0].ScriptsOff {
			t.Errorf("%s: allowed, its row still says off", id)
		}
	}
}

// React Developer Tools is a panel our developer tools don't show and nothing more, so it is said
// once; Adblock Plus adds one beside its job, which only its details say.
func TestOneThatIsOnlyADeveloperToolsPanelSaysItDoesntWork(t *testing.T) {
	for id, want := range map[string]string{"fmkadmapgofadopljbjfkapdkoienihi": "only", "cfhdojbkjhnklbpkdaibdccddilifddb": "too"} {
		e := &installs{}
		m := New(e, t.TempDir(), func() engine.TabID { return 1 })
		m.HandlePrompt(engine.InstallPrompt{ID: 1, Extension: id, Name: "Panel"})
		m.AnswerPrompt(true)
		e.list = []engine.Extension{{ID: id, Name: "Panel", DevtoolsPanel: true}, {ID: "none"}}
		m.HandleChanged()
		if p := m.Partly(); (p != nil) != (want == "only") || p != nil && *p != (Partly{id, "Panel", false, true}) {
			t.Errorf("%s, just added: %+v", id, p)
		}
		if rows := m.View().Installed; rows[0].Panel != want || rows[1].Panel != "" {
			t.Errorf("%s: its row says %q and another's %q, want %q", id, rows[0].Panel, rows[1].Panel, want)
		}
		m.DismissPartly()
		m.HandleChanged()
		if m.Partly() != nil {
			t.Errorf("%s: said a second time", id)
		}
	}
}

// 1Password starts, and can't reach its app on this computer, so it is said once and on its row; one
// that only has the permission to reach an app says nothing.
func TestOneThatNeedsItsAppSaysItDoesntFullyWork(t *testing.T) {
	for id, want := range map[string]bool{"aeblfdkhhhdcdjpifhhbdiojplfjncoa": true, "ddkjiahejlhfcafbddmgiahcphecmpfh": false} {
		e := &installs{}
		m := New(e, t.TempDir(), func() engine.TabID { return 1 })
		m.HandlePrompt(engine.InstallPrompt{ID: 1, Extension: id, Name: "Passwords"})
		m.AnswerPrompt(true)
		e.list = []engine.Extension{{ID: id, Name: "Passwords", Enabled: true, Permissions: []string{"nativeMessaging"}}}
		m.HandleChanged()
		if p := m.Partly(); (p != nil) != want || want && *p != (Partly{id, "Passwords", false, false}) {
			t.Errorf("%s, just added: %+v, want said %v", id, p, want)
		}
		if got := m.View().Installed[0].NeedsApp; got != want {
			t.Errorf("%s: its row says %v, want %v", id, got, want)
		}
		m.DismissPartly()
		m.HandleChanged()
		if m.Partly() != nil {
			t.Errorf("%s: said a second time", id)
		}
		e.list[0].Enabled = false
		m.HandleChanged()
		if m.View().Installed[0].NeedsApp {
			t.Errorf("%s: off, its row still says it", id)
		}
	}
}
