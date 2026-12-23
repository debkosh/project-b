package sleep

import (
	"slices"
	"testing"
	"time"

	"projectb/engine"
)

// app is an app whose clock the test moves.
type app struct {
	now    time.Time
	at     time.Time
	timer  func()
	keeps  map[engine.TabID][]Reason
	refuse map[engine.TabID]bool
	asked  int
	slept  []engine.TabID
}

func start(after time.Duration) (*app, *Manager) {
	a := &app{now: time.Unix(1000, 0), keeps: map[engine.TabID][]Reason{}, refuse: map[engine.TabID]bool{}}
	return a, New(Env{
		Now: func() time.Time { return a.now },
		Later: func(d time.Duration, f func()) func() {
			a.at, a.timer = a.now.Add(d), f
			return func() { a.timer = nil }
		},
		Keeps: func(id engine.TabID) []Reason { a.asked++; return a.keeps[id] },
		Sleep: func(id engine.TabID) bool {
			if a.refuse[id] {
				return false
			}
			a.slept = append(a.slept, id)
			return true
		},
	}, after)
}

// pass moves the clock on, running the timer as each comes due.
func (a *app) pass(d time.Duration) {
	end := a.now.Add(d)
	for a.timer != nil && !a.at.After(end) {
		f := a.timer
		a.timer = nil
		a.now = a.at
		f()
	}
	a.now = end
}

func (a *app) want(t *testing.T, when string, ids ...engine.TabID) {
	t.Helper()
	if !slices.Equal(a.slept, ids) {
		t.Fatalf("%s: asleep %v, want %v", when, a.slept, ids)
	}
}

func ids(i ...engine.TabID) []engine.TabID { return i }

func TestATabSleepsOnceUnusedLongEnough(t *testing.T) {
	a, m := start(2 * time.Hour)
	m.Tabs(ids(1, 2, 3), ids(1))
	a.pass(time.Hour)
	m.Tabs(ids(1, 2, 3), ids(1, 3)) // 3 looked at, beside 1.
	m.Tabs(ids(1, 2, 3), ids(1))    // And left: its time starts over.
	if u := m.Unused(2); u != time.Hour {
		t.Fatalf("2 unused for %v", u)
	}
	a.pass(time.Hour - time.Second)
	a.want(t, "just before two hours")
	a.pass(time.Second)
	a.want(t, "after two hours", 2)
	a.pass(time.Hour)
	a.want(t, "an hour later", 2, 3)
	a.pass(24 * time.Hour)
	a.want(t, "a day later, the one in use", 2, 3)
}

func TestATabKeptAwakeIsAskedAgain(t *testing.T) {
	a, m := start(time.Hour)
	a.keeps[2] = []Reason{Playing}
	a.refuse[3] = true
	m.Tabs(ids(1, 2, 3), ids(1))
	a.pass(time.Hour)
	a.want(t, "one plays, one the engine refused")
	if a.asked != 2 {
		t.Fatalf("asked %d times in the first hour", a.asked)
	}
	a.keeps[2] = nil
	a.pass(Again - time.Second)
	a.want(t, "before it is asked again")
	a.pass(time.Second)
	a.want(t, "once the sound stopped", 2)
	a.refuse[3] = false
	a.pass(Again)
	a.want(t, "once the engine could", 2, 3)
	if a.timer != nil {
		t.Fatal("a timer runs with no tab left to sleep")
	}
}

func TestTheSettingAppliesToTimeAlreadyUnused(t *testing.T) {
	a, m := start(0)
	m.Tabs(ids(1, 2), ids(1))
	a.pass(3 * time.Hour)
	a.want(t, "Never")
	m.SetAfter(6 * time.Hour)
	a.pass(0)
	a.want(t, "six hours, three gone")
	m.SetAfter(2 * time.Hour)
	a.pass(0)
	a.want(t, "two hours, three gone", 2)
}

func TestAClosedTabAndAStoppedAppAskNothing(t *testing.T) {
	a, m := start(time.Hour)
	m.Tabs(ids(1, 2, 3), ids(1))
	m.Tabs(ids(1, 3), ids(1))
	m.Stop()
	a.pass(24 * time.Hour)
	if a.want(t, "stopped"); a.asked != 0 {
		t.Fatalf("asked %d times", a.asked)
	}
	if u := m.Unused(2); u != 0 {
		t.Fatalf("a closed tab is unused for %v", u)
	}
}

func TestTheDefaultIsAChoice(t *testing.T) {
	if !slices.Contains(Choices, Default) {
		t.Fatalf("%v isn't in %v", Default, Choices)
	}
}
