//go:build extensions

package extensions

import (
	"testing"

	"projectb/engine"
)

// marking is an engine whose store marks extensions, as the real one tells of it.
type marking struct {
	calls
	list []engine.Extension
	// asked is what the app asked the engine to turn on or off, or remove.
	asked []string
	m     *Manager
}

func (e *marking) Extensions() []engine.Extension { return append([]engine.Extension{}, e.list...) }
func (e *marking) SetExtensionEnabled(id string, on bool) {
	e.asked = append(e.asked, map[bool]string{true: "on ", false: "off "}[on]+id)
	e.set(func(x *engine.Extension) { x.Enabled, x.MarkedOff = on, false })
}
func (e *marking) UninstallExtension(id string) {
	e.asked = append(e.asked, "remove "+id)
	e.list = nil
	e.m.HandleChanged()
}
func (e *marking) set(f func(*engine.Extension)) {
	f(&e.list[0])
	e.m.HandleChanged()
}
func (e *marking) mark(mark string) {
	e.set(func(x *engine.Extension) { x.Mark, x.MarkedOff, x.Enabled = mark, x.Enabled, false })
}

func newMarking(t *testing.T, dir string, x engine.Extension) *marking {
	e := &marking{list: []engine.Extension{x}}
	e.m = New(e, dir, func() engine.TabID { return 1 })
	e.m.HandleChanged()
	return e
}

func one() engine.Extension {
	return engine.Extension{ID: "a", Name: "Weather", Enabled: true, Sites: []string{"https://*/*"}}
}

func TestOneMarkedHarmfulAsksByItselfOnce(t *testing.T) {
	dir := t.TempDir()
	e := newMarking(t, dir, one())
	if e.m.Marked() != nil || len(e.m.Asking()) != 0 {
		t.Fatal("asks of one with no mark")
	}
	e.mark("malware")
	if e.m.Marked() != nil || !e.m.HasHarmfulToTell() || len(e.m.Asking()) != 1 {
		t.Fatalf("asked at once, not at a good moment: %+v", e.m.Marked())
	}
	e.m.HandleGoodMoment()
	q := e.m.Marked()
	if q == nil || !q.Unasked || q.Anyway || q.Sites != "all" {
		t.Fatalf("question = %+v", q)
	}
	e.m.DismissMarked()
	e.m.HandleGoodMoment()
	if e.m.Marked() != nil {
		t.Fatal("asked again after Escape")
	}
	if w := e.m.Asking(); len(w) != 1 || w[0].Answered || w[0].Mark != "malware" {
		t.Fatalf("waiting = %+v", w)
	}
	// Nor after a restart.
	again := newMarking(t, dir, e.list[0])
	if again.m.HandleGoodMoment(); again.m.Marked() != nil {
		t.Fatal("asked again after a restart")
	}
}

func TestAMarkedOnesQuestionWaitsForAGoodMoment(t *testing.T) {
	e := newMarking(t, t.TempDir(), one())
	e.m.HandlePrompt(engine.InstallPrompt{ID: 1, Extension: "b", Name: "Notes"})
	e.mark("malware")
	if e.m.HandleGoodMoment(); e.m.Marked() != nil {
		t.Fatal("asked over another question")
	}
	e.m.prompt = nil
	e.m.HandleGoodMoment()
	if e.m.Marked() == nil {
		t.Fatal("not asked once the other question had gone")
	}
	e.m.LaterMarked() // Someone was typing.
	if e.m.Marked() != nil {
		t.Fatal("still asks")
	}
	e.m.HandleGoodMoment()
	if e.m.Marked() == nil {
		t.Fatal("not asked at the next tab")
	}
}

func TestTheMilderMarksHaveTheDotAlone(t *testing.T) {
	for _, mark := range []string{"policy", "unwanted"} {
		e := newMarking(t, t.TempDir(), one())
		e.mark(mark)
		if e.m.HandleGoodMoment(); e.m.Marked() != nil || len(e.m.Asking()) != 1 {
			t.Fatalf("%s: %+v, %+v", mark, e.m.Marked(), e.m.Asking())
		}
		e.m.Allow("a")
		if q := e.m.Marked(); q == nil || !q.Anyway || q.Unasked {
			t.Fatalf("%s, from the menu: %+v", mark, q)
		}
	}
}

func TestOneMarkedHarmfulIsTurnedOnFromSettingsAlone(t *testing.T) {
	e := newMarking(t, t.TempDir(), one())
	e.mark("malware")
	e.m.HandleGoodMoment()
	e.m.TurnOnAnyway()
	if len(e.asked) != 0 {
		t.Fatalf("turned on from the question that opened by itself: %v", e.asked)
	}
	e.m.DismissMarked()
	e.m.Allow("a")
	if e.m.Marked().Anyway {
		t.Fatal("the menu's question has a way to turn it on")
	}
	e.m.DismissMarked()
	e.m.SetEnabled("a", true)
	if len(e.asked) != 0 || !e.m.Marked().Anyway {
		t.Fatalf("Settings' switch: %v, %+v", e.asked, e.m.Marked())
	}
	e.m.TurnOnAnyway()
	if len(e.asked) != 1 || e.asked[0] != "on a" || e.m.Marked() != nil || len(e.m.Asking()) != 0 {
		t.Fatalf("turned on anyway: %v, %+v", e.asked, e.m.Asking())
	}
}

func TestKeepOffQuietsAMarkedOne(t *testing.T) {
	e := newMarking(t, t.TempDir(), one())
	e.mark("malware")
	e.m.HandleGoodMoment()
	e.m.KeepOff()
	if w := e.m.Asking(); len(e.asked) != 1 || e.asked[0] != "off a" || len(w) != 1 || !w[0].Answered {
		t.Fatalf("%v, %+v", e.asked, w)
	}
	// One the person had turned off themselves is the same: a line, and nothing that calls.
	off := one()
	off.Enabled = false
	e = newMarking(t, t.TempDir(), off)
	e.mark("malware")
	e.m.HandleGoodMoment()
	if w := e.m.Asking(); e.m.Marked() != nil || len(w) != 1 || !w[0].Answered {
		t.Fatalf("one off already: %+v, %+v", e.m.Marked(), w)
	}
}

func TestRemovingAMarkedOneAsksFirst(t *testing.T) {
	e := newMarking(t, t.TempDir(), one())
	e.mark("malware")
	e.m.HandleGoodMoment()
	e.m.AskRemove()
	if p := e.m.Prompt(); p == nil || !p.Remove || p.Name != "Weather" || e.m.Marked() != nil || len(e.asked) != 0 {
		t.Fatalf("%+v, %v", p, e.asked)
	}
	e.m.DismissPrompt()
	if e.m.Prompt() != nil || len(e.asked) != 0 {
		t.Fatalf("Escape removed it: %v", e.asked)
	}
	e.m.Allow("a")
	e.m.AskRemove()
	e.m.Answer(e.m.Prompt().Number, true)
	if len(e.asked) != 1 || e.asked[0] != "remove a" || e.m.Prompt() != nil {
		t.Fatalf("%v", e.asked)
	}
}

func TestAMarkTakenBackClosesItsQuestion(t *testing.T) {
	e := newMarking(t, t.TempDir(), one())
	e.mark("malware")
	e.m.HandleGoodMoment()
	e.m.DismissMarked()
	e.m.Allow("a")
	e.set(func(x *engine.Extension) { x.Mark, x.MarkedOff, x.Enabled = "", false, true })
	if e.m.Marked() != nil || len(e.m.Asking()) != 0 {
		t.Fatalf("%+v, %+v", e.m.Marked(), e.m.Asking())
	}
	// Marked again, it is news again.
	e.mark("malware")
	e.m.HandleGoodMoment()
	if e.m.Marked() == nil {
		t.Fatal("not asked at a new mark")
	}
}

func TestWhatAMarkedOneCouldRead(t *testing.T) {
	for want, x := range map[string]engine.Extension{
		"all":  {Permissions: []string{"debugger"}},
		"some": {Sites: []string{"https://a.example/*"}},
		"":     {Permissions: []string{"storage", "bookmarks"}},
	} {
		if got := reaches(x); got != want {
			t.Errorf("%v: %q, want %q", x, got, want)
		}
	}
}
