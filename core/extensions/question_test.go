//go:build extensions

package extensions

import (
	"fmt"
	"slices"
	"testing"

	"projectb/engine"
)

type answers struct {
	installs
	got []string
}

func (e *answers) AnswerInstallPrompt(id int64, yes bool) { e.got = append(e.got, fmt.Sprint(id, yes)) }
func (e *answers) CloseExtensionPopup()                   {}

// An answer is for the question it names. A question another takes the place of is answered no, so
// whoever asked it isn't left waiting; an extension's own never takes another's place.
func TestAnAnswerIsForItsQuestion(t *testing.T) {
	e := &answers{}
	m := New(e, t.TempDir(), func() engine.TabID { return 1 })
	m.HandlePrompt(engine.InstallPrompt{ID: 11, Extension: "a", More: true})
	first := m.Prompt().Number
	m.HandlePrompt(engine.InstallPrompt{ID: 12, Extension: "b"})
	m.Answer(first, true)
	if m.Prompt() == nil || m.Prompt().Extension != "b" {
		t.Fatalf("the first question's answer closed the second: %v", e.got)
	}
	m.HandlePrompt(engine.InstallPrompt{ID: 13, Extension: "a", More: true})
	m.Answer(m.Prompt().Number, true)
	if want := []string{"11 false", "13 false", "12 true"}; m.Prompt() != nil || !slices.Equal(e.got, want) {
		t.Errorf("answered %v, want %v", e.got, want)
	}
}
