//go:build extensions

package extensions

import (
	"slices"

	"projectb/engine"
)

// harmful is the store's mark on an extension it took down as malware.
const harmful = "malware"

// Marked is the question about an extension that is off as the store took it down, or warns of
// it. The answers are KeepOff, AskRemove and, where Anyway says so, TurnOnAnyway.
type Marked struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
	Mark string `json:"mark"`
	// Sites is what it could read and change while it was on: "all", "some" or "".
	Sites string `json:"sites"`
	// Anyway says the question has a way to turn it on.
	Anyway bool `json:"anyway"`
	// Unasked says it opened by itself: the shell doesn't put it over someone typing.
	Unasked bool `json:"unasked"`
}

// isOffMarked says whether e is off and has the store's mark.
func isOffMarked(e engine.Extension) bool { return e.Mark != "" && !e.Enabled }

// Marked is the question about an extension the store marked, or nil.
func (m *Manager) Marked() *Marked { return m.marked }

func (m *Manager) askMarked(e engine.Extension, anyway bool) { m.ask(e, anyway, false) }

func (m *Manager) ask(e engine.Extension, anyway, unasked bool) {
	m.marked = &Marked{ID: e.ID, Name: e.Name, Icon: e.Icon, Mark: e.Mark, Sites: reaches(e), Anyway: anyway, Unasked: unasked}
	m.changed()
}

// reaches is which sites an extension can read and change: "all", "some" or "".
func reaches(e engine.Extension) string {
	sites, every, _ := reach(slices.Concat(e.Permissions, e.Sites))
	switch {
	case every || slices.Contains(e.Permissions, "debugger"):
		return "all"
	case len(sites) > 0:
		return "some"
	}
	return ""
}

// marksChanged drops the question of one that is gone, on, or no longer marked, and what was
// said of a mark taken back.
func (m *Manager) marksChanged() {
	if m.marked != nil {
		if e, _ := m.Get(m.marked.ID); !isOffMarked(e) {
			m.marked = nil
		}
	}
	for id := range m.saved.ToldMark {
		if e, _ := m.Get(id); e.Mark == "" {
			delete(m.saved.ToldMark, id)
			m.save()
		}
	}
}

// harmfulToTell is an extension the store marked as harmful that nothing was said of yet.
func (m *Manager) harmfulToTell() (engine.Extension, bool) {
	for _, e := range m.list {
		if e.MarkedOff && e.Mark == harmful && m.saved.ToldMark[e.ID] != harmful {
			return e, true
		}
	}
	return engine.Extension{}, false
}

// HasHarmfulToTell says whether a question waits for a good moment to open by itself.
func (m *Manager) HasHarmfulToTell() bool {
	_, ok := m.harmfulToTell()
	return ok
}

// HandleGoodMoment opens the question of an extension the store marked as harmful, once, when
// nothing else about an extension is asked or said. It is off already, so the question can wait
// until the person is between two things: it never opens over a page as they type in it. The
// milder marks have the button's dot alone.
func (m *Manager) HandleGoodMoment() {
	if m.prompt != nil || m.refused != nil || m.partly != nil || m.marked != nil {
		return
	}
	if e, ok := m.harmfulToTell(); ok {
		m.ask(e, false, true)
	}
}

// LaterMarked puts off a question that opened by itself over someone typing.
func (m *Manager) LaterMarked() {
	m.marked = nil
	m.changed()
}

// DismissMarked closes the question with no answer, as Escape does: the Extensions button's dot
// stays, and it doesn't open by itself again.
func (m *Manager) DismissMarked() {
	if m.marked == nil {
		return
	}
	if m.marked.Mark == harmful {
		if m.saved.ToldMark == nil {
			m.saved.ToldMark = map[string]string{}
		}
		m.saved.ToldMark[m.marked.ID] = harmful
		m.save()
	}
	m.marked = nil
	m.changed()
}

// KeepOff answers that the extension stays off, whatever the store says of it later.
func (m *Manager) KeepOff() { m.answerMarked(func(id string) { m.eng.SetExtensionEnabled(id, false) }) }

// TurnOnAnyway answers that it is turned on; the same mark doesn't turn it off again.
func (m *Manager) TurnOnAnyway() {
	if m.marked != nil && m.marked.Anyway {
		m.answerMarked(func(id string) { m.eng.SetExtensionEnabled(id, true) })
	}
}

// AskRemove answers that it is removed, asking what removing one asks elsewhere.
func (m *Manager) AskRemove() {
	m.answerMarked(func(id string) {
		e, _ := m.Get(id)
		m.prompt, m.over = &Question{InstallPrompt: engine.InstallPrompt{Extension: id, Name: e.Name, Version: e.Version, Icon: e.Icon, Remove: true}, Can: []Can{}, own: true}, m.activeTab()
		m.changed()
	})
}

func (m *Manager) answerMarked(do func(id string)) {
	if m.marked == nil {
		return
	}
	id := m.marked.ID
	m.DismissMarked()
	do(id)
}
