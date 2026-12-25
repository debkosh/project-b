package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"projectb/engine"
	"projectb/prefs"
	"projectb/shell"
	"projectb/shells"
	"projectb/sites"
	"projectb/sleep"
	"projectb/tabs"
)

// soundWait is how long after a tab's sound stops it still counts as playing: between two songs.
const soundWait = time.Minute

// sleepers puts tabs not looked at for a while to sleep, and those a person asks for
// (docs/sleeping-tabs.md). Main thread.
type sleepers struct {
	a *App
	e engine.Engine
	m *sleep.Manager
	// now is the clock, still while the computer sleeps.
	now func() time.Time
	// heard is when each tab last made sound: the time it stopped, or, while on, of its start.
	heard   map[engine.TabID]time.Time
	playing map[engine.TabID]bool
	// saving are the tabs a download began in since none last ran.
	saving map[engine.TabID]bool
	// awake are the tabs the clock was last told are awake.
	awake []engine.TabID
}

// startSleeping has unused tabs sleep. Not on Android, which ends hidden pages itself.
func (a *App) startSleeping(e engine.Engine, cfg Config) {
	s := &sleepers{a: a, e: e, now: cfg.SleepNow, heard: map[engine.TabID]time.Time{}, playing: map[engine.TabID]bool{}, saving: map[engine.TabID]bool{}}
	a.sleepers = s
	if s.now == nil {
		s.now = time.Now
	}
	later := cfg.SleepLater
	if later == nil {
		later = func(d time.Duration, f func()) func() {
			stopped := false
			t := time.AfterFunc(d, func() {
				e.Post(func() {
					if !stopped {
						f()
					}
				})
			})
			return func() { stopped = true; t.Stop() }
		}
	}
	s.m = sleep.New(sleep.Env{Now: s.now, Later: later, Keeps: s.keeps, Sleep: s.sleep}, s.after())
	a.Shell.AddPart(s.shellPart())
	if shells.OnAndroid {
		return
	}
	a.Tabs.OnListChanged(s.look)
	a.Window.OnShowing(func(engine.WindowID, []engine.TabID, []engine.TabID) { s.look() })
	a.Prefs.OnChanged(func(prefs.Prefs) { s.m.SetAfter(s.after()) })
	a.Tabs.OnChanged(func(t tabs.Tab) {
		if t.Audible != s.playing[t.ID] {
			s.playing[t.ID], s.heard[t.ID] = t.Audible, s.now()
		}
		// One opened behind another has no address yet when the list tells of it, and one
		// asleep may be loaded where it is.
		if !t.Asleep && canSleep(t) && !slices.Contains(s.awake, t.ID) {
			s.look()
		}
	})
	a.Tabs.OnClosed(func(t tabs.Tab) {
		delete(s.playing, t.ID)
		delete(s.heard, t.ID)
		delete(s.saving, t.ID)
	})
}

func (s *sleepers) after() time.Duration {
	return time.Duration(s.a.Prefs.All().SleepAfter) * time.Minute
}

// inUse are the tabs on screen, and each window's active one, which its shell may be drawing
// over.
func (s *sleepers) inUse() []engine.TabID {
	var ids []engine.TabID
	for _, w := range s.a.Window.Windows() {
		ids = append(append(ids, s.a.Window.Showing(w)...), s.a.Tabs.ActiveIn(w))
	}
	return ids
}

// look hands the clock the tabs awake and those in use. One asleep that is now in use wakes.
func (s *sleepers) look() {
	inUse := s.inUse()
	for _, id := range inUse {
		s.a.Tabs.Woken(id)
	}
	s.awake = nil
	for _, t := range s.a.Tabs.All() {
		if !t.Asleep && canSleep(t) {
			s.awake = append(s.awake, t.ID)
		}
	}
	s.m.Tabs(s.awake, inUse)
}

// canSleep says whether a tab has a site's page: not ours, nor an installed app's, nor none.
func canSleep(t tabs.Tab) bool { return t.Page == "" && t.App == "" && t.URL != "" }

// keeps is everything that keeps a tab awake, the engine's reasons last.
func (s *sleepers) keeps(id engine.TabID) []sleep.Reason {
	t, ok := s.a.Tabs.Get(id)
	if !ok {
		return []sleep.Reason{sleep.Unknown}
	}
	var why []sleep.Reason
	add := func(is bool, r sleep.Reason) {
		if is && !slices.Contains(why, r) {
			why = append(why, r)
		}
	}
	add(slices.Contains(s.inUse(), id), sleep.Shown)
	add(t.Pin != "", sleep.Pinned)
	origin := sites.Origin(t.URL)
	add(origin != "" && s.a.Sites.Status(0, origin, sites.Notifications) == engine.PermissionGranted, sleep.Notifications)
	heard, once := s.heard[id]
	add(t.Audible || once && s.now().Sub(heard) < soundWait, sleep.Playing)
	add(t.Floating, sleep.Floating)
	add(s.downloading(id), sleep.Downloading)
	add(t.Loading, sleep.Loading)
	add(slices.ContainsFunc(s.a.dialogs.list, func(d pageDialog) bool { return d.Tab == id }) ||
		slices.ContainsFunc(s.a.Sites.Prompts(), func(p sites.Prompt) bool { return p.Tab == id }), sleep.Asking)
	for _, r := range s.e.KeepsAwake(id) {
		add(true, sleep.Reason(r))
	}
	return why
}

// downloading says whether a download that began in a tab may still run: any that runs counts
// once one began there, as the list doesn't say which tab each is of.
func (s *sleepers) downloading(id engine.TabID) bool {
	if !s.saving[id] {
		return false
	}
	for _, d := range s.a.Downloads.List() {
		if d.State == "progress" {
			return true
		}
	}
	clear(s.saving)
	return false
}

// saves records a download beginning in a tab.
func (s *sleepers) saves(id engine.TabID) {
	if id != 0 {
		s.saving[id] = true
	}
}

// sleep puts a tab to sleep, whatever keeps it awake but being in use.
func (s *sleepers) sleep(id engine.TabID) bool {
	t, ok := s.a.Tabs.Get(id)
	if !ok || t.Asleep || !canSleep(t) || slices.Contains(s.inUse(), id) || !s.e.SleepTab(id) {
		return false
	}
	s.a.Tabs.Slept(id)
	s.look()
	return true
}

// losses are the reasons that lose something when a tab sleeps anyway, and what is said of
// each, the first that fits being the question's.
var losses = []struct {
	why  sleep.Reason
	what string
}{
	{sleep.Typed, "What you typed there will be lost."},
	{sleep.Call, "You are in a call there. It will end."},
	{sleep.Leave, "Changes there may not be saved."},
	{sleep.Downloading, "A download that began there may stop."},
	{sleep.Unknown, "Anything you typed there will be lost."},
}

// ask puts a tab to sleep for the person in window w, who is asked first only when it would
// lose something.
func (s *sleepers) ask(w engine.WindowID, id engine.TabID) {
	t, ok := s.a.Tabs.Get(id)
	if !ok {
		return
	}
	why := s.keeps(id)
	for _, l := range losses {
		if slices.Contains(why, l.why) && !slices.Contains(why, sleep.Shown) {
			s.a.leavings.ask(leave{title: fmt.Sprintf("Put %s to sleep? %s", titleOf(t), l.what), stay: "Keep Awake", leave: "Put to Sleep",
				window: w, always: true, do: func() { s.sleep(id); s.a.tasks.soon() }})
			return
		}
	}
	s.sleep(id)
}

// shellPart takes a tab menu's Put Tab to Sleep: sleepTab, with the tab's id.
func (s *sleepers) shellPart() shell.Part {
	return shell.Part{
		Snapshot: func(map[string]any) {},
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			if t != "sleepTab" {
				return false
			}
			var c struct {
				ID engine.TabID `json:"id"`
			}
			json.Unmarshal(msg, &c)
			s.ask(w, c.ID)
			return true
		},
	}
}
