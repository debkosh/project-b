// Package sleep decides when a tab gives its page's memory back (docs/sleeping-tabs.md): one
// not looked at for a while, unless something keeps it awake. It keeps when each tab was last
// in use, and one timer for the next that is due. What keeps a tab awake, and putting it to
// sleep, are its caller's: it knows no engine and no tab but by id.
package sleep

import (
	"slices"
	"time"

	"projectb/engine"
)

// Reason is why a tab stays awake however long it goes unused.
type Reason string

const (
	Pinned        Reason = "pinned"        // The person pinned it.
	Notifications Reason = "notifications" // Its site may send them, and asleep it can't.
	Playing       Reason = "playing"       // It plays sound, or did within a minute.
	Floating      Reason = "floating"      // Its video is in a floating window.
	Call          Reason = "call"          // Camera, microphone, shared screen or a live WebRTC connection.
	Typed         Reason = "typed"         // Something typed in the page would be lost.
	Leave         Reason = "leave"         // It would ask "Leave site?".
	Downloading   Reason = "downloading"   // A download that began in it runs.
	Loading       Reason = "loading"       // Its page is on its way.
	Asking        Reason = "asking"        // A dialog or a permission question of its waits.
	Document      Reason = "document"      // A PDF, whose place would be lost.
	DevTools      Reason = "devtools"      // Developer tools are open on it.
	Device        Reason = "device"        // It is connected to a USB, serial, HID or Bluetooth device.
	Shown         Reason = "shown"         // Its page is on screen.
	Unknown       Reason = "unknown"       // What its page has can't be told, so it may have any of these.
)

// Choices are how long the setting lets a tab go unused before it sleeps; 0 is Never.
var Choices = []time.Duration{30 * time.Minute, time.Hour, 2 * time.Hour, 6 * time.Hour, 0}

// Default is the choice until the person makes one.
const Default = 2 * time.Hour

// Again is how long after a tab due to sleep was kept awake it is asked about again.
const Again = 5 * time.Minute

// Env is what the manager needs of the app, all of it on the main thread.
type Env struct {
	// Now is a clock that stands still while the computer sleeps, as time.Now's monotonic
	// reading does on a Mac and on Linux: a night with the lid closed is no time unused.
	Now func() time.Time
	// Later runs f once, on the main thread, d from now by that clock, unless stopped.
	Later func(d time.Duration, f func()) (stop func())
	// Keeps is what keeps a tab awake now, none for one that may sleep.
	Keeps func(engine.TabID) []Reason
	// Sleep puts a tab to sleep, and says whether it could.
	Sleep func(engine.TabID) bool
}

// Manager keeps when each tab that is awake was last in use.
type Manager struct {
	env   Env
	after time.Duration
	// unused is since when each tab that is awake and not in use has been so.
	unused map[engine.TabID]time.Time
	// kept is when a tab due to sleep was last kept awake.
	kept map[engine.TabID]time.Time
	stop func()
}

// New returns a manager that puts a tab to sleep once it has gone unused for after, or none
// for 0.
func New(env Env, after time.Duration) *Manager {
	return &Manager{env: env, after: after, unused: map[engine.TabID]time.Time{}, kept: map[engine.TabID]time.Time{}}
}

// SetAfter changes how long a tab may go unused; 0 is Never. The time each has already gone
// unused counts.
func (m *Manager) SetAfter(d time.Duration) {
	m.after = d
	clear(m.kept)
	m.wait()
}

// Tabs takes every tab that is awake, and those of them in use: on screen, or a window's
// active one. Call it when either changes. One no longer in use, or opened behind another,
// starts its time now; one that closed or fell asleep is forgotten.
func (m *Manager) Tabs(awake, inUse []engine.TabID) {
	now := m.env.Now()
	for _, id := range awake {
		if slices.Contains(inUse, id) {
			delete(m.unused, id)
			delete(m.kept, id)
		} else if _, ok := m.unused[id]; !ok {
			m.unused[id] = now
		}
	}
	for id := range m.unused {
		if !slices.Contains(awake, id) {
			delete(m.unused, id)
			delete(m.kept, id)
		}
	}
	m.wait()
}

// Unused is how long a tab has gone unused, 0 for one in use or asleep.
func (m *Manager) Unused(id engine.TabID) time.Duration {
	since, ok := m.unused[id]
	if !ok {
		return 0
	}
	return m.env.Now().Sub(since)
}

// Stop ends the timer, for good: the app is stopping.
func (m *Manager) Stop() {
	m.after = 0
	m.wait()
}

// due is when a tab is to be asked about.
func (m *Manager) due(id engine.TabID) time.Time {
	at := m.unused[id].Add(m.after)
	if kept, ok := m.kept[id]; ok && kept.Add(Again).After(at) {
		return kept.Add(Again)
	}
	return at
}

// wait sets the timer for the next tab due, in place of the one before.
func (m *Manager) wait() {
	if m.stop != nil {
		m.stop()
		m.stop = nil
	}
	if m.after <= 0 || len(m.unused) == 0 {
		return
	}
	var next time.Time
	for id := range m.unused {
		if at := m.due(id); next.IsZero() || at.Before(next) {
			next = at
		}
	}
	m.stop = m.env.Later(max(0, next.Sub(m.env.Now())), m.run)
}

// run puts every tab that is due to sleep, the longest unused first, or keeps it and asks
// again later.
func (m *Manager) run() {
	m.stop = nil
	now := m.env.Now()
	var due []engine.TabID
	for id := range m.unused {
		if !m.due(id).After(now) {
			due = append(due, id)
		}
	}
	slices.SortFunc(due, func(a, b engine.TabID) int { return m.unused[a].Compare(m.unused[b]) })
	for _, id := range due {
		// Putting one to sleep tells the app, which may call Tabs: this one may be gone.
		if _, ok := m.unused[id]; !ok {
			continue
		}
		if len(m.env.Keeps(id)) == 0 && m.env.Sleep(id) {
			delete(m.unused, id)
			delete(m.kept, id)
		} else {
			m.kept[id] = now
		}
	}
	m.wait()
}
