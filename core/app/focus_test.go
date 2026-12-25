package app_test

import (
	"testing"

	"projectb/engine"
)

// Cmd+W closes a tab, and Go gives the keyboard to the tab made active in the same turn.
// The window doesn't show that tab until the shell's layout does, so the shell holds the
// keyboard meanwhile, and a second Cmd+W pressed there closes the next tab too. The
// layout then hands the keyboard to the tab it shows; a new tab's goes to the shell
// (docs/windows.md#focus-is-gos-decided-2026-12-04).
func TestCmdWTwiceBeforeTheLayoutClosesTwoTabs(t *testing.T) {
	r := start(t, t.TempDir())
	r.visit("https://a.test/")
	for _, u := range []string{"https://b.test/", "https://c.test/"} {
		r.shell(`{"t":"newTab","text":"` + u + `"}`)
		r.waitForTab(func(tab map[string]any) bool { return tab["url"] == u && tab["loading"] == false })
	}
	third := r.activeID()
	r.show(float64(third))
	r.e.Settle()
	if r.e.Focused() != third {
		t.Fatalf("the shown active tab %v hasn't the keyboard: %v", third, r.e.Focused())
	}

	closeTab := engine.Key{Code: 'W', Mods: engine.ModCmd}
	press := func(in engine.Surface) {
		r.e.Post(func() {
			if !r.a.Key(closeTab, engine.KeyBeforePage, in) {
				r.a.Key(closeTab, engine.KeyUnhandled, in)
			}
		})
		r.e.Settle()
	}
	press(engine.SurfacePage)
	second := r.activeID()
	if second == third || r.e.FocusWaiting(1) != second {
		t.Fatalf("after Cmd+W: active %v, the keyboard waits for %v, want %v held in the shell", second, r.e.FocusWaiting(1), second)
	}
	// No layout yet: the shell has the keyboard, and the key comes from it.
	press(engine.SurfaceShell)
	first := r.activeID()
	if first == second || r.e.FocusWaiting(1) != first {
		t.Fatalf("after a second Cmd+W in the shell: active %v, the keyboard waits for %v", first, r.e.FocusWaiting(1))
	}
	var n int
	r.e.Post(func() { n = len(r.a.Tabs.AllIn(1)) })
	r.e.Settle()
	if n != 1 {
		t.Fatalf("two Cmd+Ws left %d tabs, want 1", n)
	}
	r.show(float64(first))
	r.e.Settle()
	if r.e.Focused() != first || r.e.FocusWaiting(1) != 0 {
		t.Fatalf("once shown: focused %v, waiting %v, want %v and none", r.e.Focused(), r.e.FocusWaiting(1), first)
	}

	// A new tab has nothing to give the keyboard to: the shell takes it, and nothing waits.
	r.shell(`{"t":"newTab"}`)
	r.e.Settle()
	if blank := r.activeID(); blank == first || r.e.FocusWaiting(1) != 0 || r.e.Focused() != first {
		t.Fatalf("a new tab %v: waiting %v, focused %v", blank, r.e.FocusWaiting(1), r.e.Focused())
	}
}

// An address typed on a new tab gives its page the keyboard, as Space and the arrows are the
// page's from then on. The tab was the active one already, and Standard's box on it asked for
// nothing, so the shell kept it (docs/fragility.md).
func TestAPageLoadedInANewTabHasTheKeyboard(t *testing.T) {
	r := start(t, t.TempDir())
	r.visit("https://a.test/")
	first := r.activeID()
	r.show(float64(first))
	r.shell(`{"t":"newTab"}`)
	r.e.Settle()
	blank := r.activeID()
	r.shell(`{"t":"layout","tabs":[],"viewW":800,"viewH":600}`)
	r.e.Settle()
	if r.e.FocusWaiting(1) != 0 {
		t.Fatalf("a new tab: the keyboard waits for %v, want none", r.e.FocusWaiting(1))
	}
	r.shell(`{"t":"navigate","text":"https://b.test/","typed":true}`)
	r.e.Settle()
	if r.activeID() != blank || r.e.FocusWaiting(1) != blank {
		t.Fatalf("after the address: active %v, the keyboard waits for %v, want %v for both", r.activeID(), r.e.FocusWaiting(1), blank)
	}
	r.show(float64(blank))
	r.e.Settle()
	if r.e.Focused() != blank || r.e.FocusWaiting(1) != 0 {
		t.Fatalf("once shown: focused %v, waiting %v, want %v and none", r.e.Focused(), r.e.FocusWaiting(1), blank)
	}
}
