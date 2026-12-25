package app_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"projectb/app"
	"projectb/engine"
	"projectb/profiles"
	"projectb/tabs"
	"projectb/update"
)

// sleepClock is a clock a test moves. The rig's main thread alone uses it.
type sleepClock struct {
	now  time.Time
	jobs map[int]sleepJob
	next int
}

type sleepJob struct {
	at time.Time
	f  func()
}

func (c *sleepClock) later(d time.Duration, f func()) func() {
	c.next++
	id := c.next
	c.jobs[id] = sleepJob{c.now.Add(d), f}
	return func() { delete(c.jobs, id) }
}

type sleepRig struct {
	*rig
	c *sleepClock
}

// pass moves the clock on, running what falls due.
func (r *sleepRig) pass(d time.Duration) {
	r.e.Post(func() {
		r.c.now = r.c.now.Add(d)
		for id, j := range r.c.jobs {
			if !j.at.After(r.c.now) {
				delete(r.c.jobs, id)
				j.f()
			}
		}
	})
	r.e.Settle()
}

func (r *sleepRig) slept() (ids []engine.TabID) {
	r.e.Post(func() { ids = r.e.Slept() })
	r.e.Settle()
	return ids
}

func (r *sleepRig) asleep(id engine.TabID) (is bool) {
	r.e.Post(func() { t, _ := r.a.Tabs.Get(id); is = t.Asleep })
	r.e.Settle()
	return is
}

// sleepy starts the app with a site in tab 1, behind tab 2, a new tab on screen.
func sleepy(t *testing.T) *sleepRig {
	c := &sleepClock{now: time.Now(), jobs: map[int]sleepJob{}}
	dir := t.TempDir()
	r := &sleepRig{startWith(t, app.Config{ProfileDir: dir, Profiles: profiles.New(t.TempDir()), Update: update.Config{StateDir: filepath.Join(dir, "updates")},
		SleepNow: func() time.Time { return c.now }, SleepLater: c.later}), c}
	t.Cleanup(r.stop)
	r.visit("https://a.test/")
	r.shell(`{"t":"newTab"}`)
	r.waitFor(isTabs(2))
	r.lay(2)
	return r
}

// behind opens b.test in a tab behind the one on screen, and waits until it has loaded.
func (r *sleepRig) behind(t *testing.T) {
	t.Helper()
	r.e.Post(func() { r.a.Tabs.Add(1, "", "https://b.test/", false) })
	for range 200 {
		var tab tabs.Tab
		r.e.Post(func() { tab, _ = r.a.Tabs.Get(3) })
		r.e.Settle()
		if tab.URL != "" && !tab.Loading {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("tab 3 never loaded")
}

func TestAnUnusedTabSleepsAndWakesOnceShown(t *testing.T) {
	r := sleepy(t)
	r.pass(119 * time.Minute)
	if got := r.slept(); len(got) != 0 {
		t.Fatalf("slept before two hours: %v", got)
	}
	r.pass(time.Minute)
	if got := r.slept(); !reflect.DeepEqual(got, []engine.TabID{1}) || !r.asleep(1) {
		t.Fatalf("after two hours slept %v, asleep %v", got, r.asleep(1))
	}
	// The process that ends with its page is no crash.
	r.e.Post(func() { r.a.PageCrashed(1) })
	r.e.Post(func() {
		if tab, _ := r.a.Tabs.Get(1); tab.Crashed || tab.URL != "https://a.test/" {
			t.Errorf("asleep: %+v", tab)
		}
	})
	r.shell(`{"t":"activateTab","id":1}`)
	r.lay(1)
	if r.asleep(1) {
		t.Fatal("shown, it still says it sleeps")
	}
	// Its time starts again when it is left.
	r.shell(`{"t":"activateTab","id":2}`)
	r.lay(2)
	r.pass(119 * time.Minute)
	if got := r.slept(); len(got) != 1 {
		t.Fatalf("slept again too soon: %v", got)
	}
	r.pass(time.Minute)
	if got := r.slept(); len(got) != 2 {
		t.Fatalf("didn't sleep again: %v", got)
	}
}

func TestATabInAPaneNeverSleeps(t *testing.T) {
	r := sleepy(t)
	r.lay(1, 2)
	r.pass(5 * time.Hour)
	if got := r.slept(); len(got) != 0 {
		t.Fatalf("slept on screen: %v", got)
	}
}

func TestATabOpenedBehindAnotherSleeps(t *testing.T) {
	r := sleepy(t)
	r.behind(t)
	r.pass(2 * time.Hour)
	if got := r.slept(); len(got) != 2 {
		t.Fatalf("slept %v, want tab 1 and the one never shown", got)
	}
}

// Every reason keeps a tab awake, and one lifted lets it sleep when it is next asked about.
func TestWhatKeepsATabAwake(t *testing.T) {
	settle := func(r *sleepRig, f func()) { r.e.Post(f); r.e.Settle() }
	for name, c := range map[string]struct{ on, off func(r *sleepRig) }{
		"typed":   {func(r *sleepRig) { r.e.Fire(1, 1, "awake", "typed") }, func(r *sleepRig) { r.e.Fire(1, 1, "awake", "") }},
		"call":    {func(r *sleepRig) { r.e.Fire(1, 1, "awake", "call") }, func(r *sleepRig) { r.e.Fire(1, 1, "awake", "") }},
		"unknown": {func(r *sleepRig) { r.e.Fire(1, 1, "awake", "unknown") }, func(r *sleepRig) { r.e.Fire(1, 1, "awake", "") }},
		"playing": {func(r *sleepRig) { r.e.Fire(1, 1, "sound", "on") }, func(r *sleepRig) { r.e.Fire(1, 1, "sound", "") }},
		"notifications": {func(r *sleepRig) {
			settle(r, func() { r.a.Sites.Set("https://a.test", "notifications", "allow") })
		}, func(r *sleepRig) {
			settle(r, func() { r.a.Sites.Set("https://a.test", "notifications", "block") })
		}},
		"loading":  {func(r *sleepRig) { settle(r, func() { r.a.LoadingChanged(1, true) }) }, func(r *sleepRig) { settle(r, func() { r.a.LoadingChanged(1, false) }) }},
		"floating": {func(r *sleepRig) { settle(r, func() { r.a.TabSound(1, engine.Sound{Floating: true}) }) }, func(r *sleepRig) { settle(r, func() { r.a.TabSound(1, engine.Sound{}) }) }},
	} {
		t.Run(name, func(t *testing.T) {
			r := sleepy(t)
			c.on(r)
			r.e.Settle()
			for range 40 {
				r.pass(5 * time.Minute)
			}
			if got := r.slept(); len(got) != 0 {
				t.Fatalf("slept: %v", got)
			}
			c.off(r)
			r.e.Settle()
			r.pass(5 * time.Minute)
			r.pass(5 * time.Minute)
			if got := r.slept(); len(got) != 1 {
				t.Fatalf("still awake with nothing to keep it: %v", got)
			}
		})
	}
}

func TestADownloadKeepsItsTabAwake(t *testing.T) {
	r := sleepy(t)
	r.e.Post(func() {
		r.a.DownloadTarget(engine.DownloadRequest{ID: 7, Tab: 1, URL: "https://a.test/f.zip", Name: "f.zip"})
		r.a.DownloadUpdated(engine.Download{ID: 7, URL: "https://a.test/f.zip", State: engine.DownloadProgress, Total: 100})
	})
	r.e.Settle()
	r.pass(3 * time.Hour)
	if got := r.slept(); len(got) != 0 {
		t.Fatalf("slept while it downloads: %v", got)
	}
	r.e.Post(func() {
		r.a.DownloadUpdated(engine.Download{ID: 7, URL: "https://a.test/f.zip", State: engine.DownloadDone, Received: 100, Total: 100})
	})
	r.e.Settle()
	r.pass(5 * time.Minute)
	if got := r.slept(); len(got) != 1 {
		t.Fatalf("still awake once done: %v", got)
	}
}

func TestTheSettingSaysWhen(t *testing.T) {
	r := sleepy(t)
	set := func(v string) { r.settings(`{"t":"setPref","name":"sleepAfter","value":"` + v + `"}`); r.e.Settle() }
	set("0")
	r.pass(10 * time.Hour)
	if got := r.slept(); len(got) != 0 {
		t.Fatalf("Never, and slept %v", got)
	}
	// No choice of the setting's: it stays as it was.
	set("7")
	r.e.Post(func() {
		if got := r.a.Prefs.All().SleepAfter; got != 0 {
			t.Errorf("after 7: %d", got)
		}
	})
	r.e.Settle()
	set("30")
	r.pass(0)
	if got := r.slept(); !reflect.DeepEqual(got, []engine.TabID{1}) {
		t.Fatalf("30 minutes, long gone: slept %v", got)
	}
}

// leaving is the question window 1 shows, nil for none.
func (r *sleepRig) leaving(t *testing.T) map[string]any {
	t.Helper()
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "leaving" })
	q, _ := m["leaving"].(map[string]any)
	return q
}

func TestPutTabToSleepAsksOnlyWhenSomethingIsLost(t *testing.T) {
	r := sleepy(t)
	r.shell(`{"t":"sleepTab","id":2}`)
	r.e.Settle()
	if got := r.slept(); len(got) != 0 {
		t.Fatalf("the tab on screen slept: %v", got)
	}
	r.e.Fire(1, 1, "awake", "typed")
	r.shell(`{"t":"sleepTab","id":1}`)
	q := r.leaving(t)
	line := q["lists"].([]any)[0].(map[string]any)["line"]
	if title := q["title"].(string); !strings.HasSuffix(title, " to sleep?") || line != "What you typed there will be lost." || q["stay"] != "Cancel" || q["leave"] != "Put to sleep" {
		t.Fatalf("question %v", q)
	}
	r.shell(fmt.Sprintf(`{"t":"answerLeaving","id":%v,"leave":false}`, q["id"]))
	r.e.Settle()
	if got := r.slept(); len(got) != 0 {
		t.Fatalf("kept awake, and slept: %v", got)
	}
	r.leaving(t)
	r.shell(`{"t":"sleepTab","id":1}`)
	r.shell(fmt.Sprintf(`{"t":"answerLeaving","id":%v,"leave":true}`, r.leaving(t)["id"]))
	r.e.Settle()
	if got := r.slept(); len(got) != 1 {
		t.Fatalf("put to sleep: %v", got)
	}
}

func TestPutTabToSleepDoesNotAskForAPinnedTab(t *testing.T) {
	r := sleepy(t)
	r.shell(`{"t":"pinTab","id":1}`)
	r.e.Settle()
	r.pass(3 * time.Hour)
	if got := r.slept(); len(got) != 0 {
		t.Fatalf("a pinned tab slept by itself: %v", got)
	}
	r.shell(`{"t":"sleepTab","id":1}`)
	r.e.Settle()
	if got := r.slept(); len(got) != 1 {
		t.Fatalf("by hand: %v", got)
	}
}

func TestTheTaskManager(t *testing.T) {
	r := sleepy(t)
	r.behind(t)
	const mb = 1 << 20
	b, _ := json.Marshal(engine.Memory{Computer: 16 << 30, Processes: []engine.Process{
		{Kind: "browser", Bytes: 100 * mb}, {Kind: "gpu", Bytes: 50 * mb},
		{Kind: "renderer", Bytes: 30 * mb, Tabs: []engine.TabID{1}, Pages: []engine.TabID{1}},
		{Kind: "renderer", Bytes: 70 * mb, Tabs: []engine.TabID{3}, Pages: []engine.TabID{3}},
	}})
	r.e.Fire(1, 1, "memory", string(b))
	r.e.Fire(1, 3, "awake", "typed")
	r.pass(2 * time.Hour)
	if got := r.slept(); !reflect.DeepEqual(got, []engine.TabID{1}) {
		t.Fatalf("slept %v", got)
	}
	var page engine.TabID
	r.e.Post(func() { page = r.a.Tabs.OpenPage(1, "tasks") })
	r.e.Settle()
	got, stop := r.e.PageFeed(page).Subscribe()
	defer stop()
	say := func(msg string) { r.e.Post(func() { r.a.PageMessage(page, "tasks", []byte(msg)) }) }
	say(`{"t":"ready"}`)
	if s := next(t, got, "snapshot"); s["platform"] == nil || s["theme"] == nil {
		t.Fatalf("snapshot %v", s)
	}
	u := next(t, got, "usage")
	if u["total"] != float64(250*mb) || u["tabs"] != float64(100*mb) || u["computer"] != float64(16<<30) {
		t.Fatalf("usage %v", u)
	}
	rows := u["rows"].([]any)
	first := rows[0].(map[string]any)["tabs"].([]any)[0].(map[string]any)
	if first["id"] != 3.0 || first["note"] != "You typed something there, so it stays awake" || first["sleeps"] != true || first["site"] != "b.test" {
		t.Fatalf("first %v", first)
	}
	// Tab 1 sleeps, but what was read still has its process: its row shows it once.
	if second := rows[1].(map[string]any)["tabs"].([]any)[0].(map[string]any); second["id"] != 1.0 || second["asleep"] != true || len(u["asleep"].([]any)) != 0 {
		t.Fatalf("second %v, asleep %v", second, u["asleep"])
	}
	r.e.Fire(1, 3, "awake", "")
	r.e.Fire(1, 1, "memory", `{"computer":1,"processes":[{"kind":"browser","bytes":5}]}`)
	say(`{"t":"sleep","id":3}`)
	u = next(t, got, "usage")
	if asleep := u["asleep"].([]any); len(asleep) != 2 || len(u["rows"].([]any)) != 0 {
		t.Fatalf("after Sleep: %v", u)
	}
	// A reading that failed says so, and the page keeps the last.
	r.e.Fire(1, 1, "memory", `{}`)
	say(`{"t":"read"}`)
	next(t, got, "failed")
	say(`{"t":"closeTab","id":3}`)
	say(`{"t":"show","id":1}`)
	r.e.Settle()
	r.e.Post(func() {
		if _, ok := r.a.Tabs.Get(3); ok || r.a.Tabs.ActiveIn(1) != 1 {
			t.Errorf("tab 3 there %v, active %d", ok, r.a.Tabs.ActiveIn(1))
		}
	})
	r.e.Settle()
}
