package app_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"projectb/app"
	"projectb/mockengine"
	"projectb/mocksystem"
	"projectb/profiles"
	"projectb/update"
)

// startForPush starts the app on dir as a site's push does while it is shut. Not startWith: its
// rig is a window's shell, and here there is no window.
func startForPush(t *testing.T, dir string) (*mockengine.Engine, *app.App) {
	t.Helper()
	e := mockengine.New()
	var a *app.App
	ready := make(chan struct{})
	e.Post(func() {
		a = app.Start(e, app.Config{
			ProfileDir: dir, Push: true, System: mocksystem.New(e.Post), Profiles: profiles.New(t.TempDir()),
			URLs:   []string{"https://never.test/"},
			Update: update.Config{StateDir: filepath.Join(dir, "updates")},
		})
		e.SetListener(a)
		close(ready)
	})
	go e.Run()
	<-ready
	e.Settle()
	t.Cleanup(func() { onMain(e, a.Session.Close) })
	return e, a
}

func onMain(e *mockengine.Engine, f func()) {
	done := make(chan struct{})
	e.Post(func() { f(); close(done) })
	<-done
}

// crashedProfile is a profile whose last run had one page open and crashed.
func crashedProfile(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	r := start(t, dir)
	r.visit("https://soup.test/")
	r.stop()
	if err := os.WriteFile(filepath.Join(dir, "crash.log"), []byte("pid 1\npanic: soup\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func read(t *testing.T, path ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAStartForAPushOpensNothingAndLeavesTheProfileAsItWas(t *testing.T) {
	dir := crashedProfile(t)
	session, log := read(t, dir, "session.json"), read(t, dir, "crash.log")
	e, a := startForPush(t, dir)
	onMain(e, func() {
		if w := a.Tabs.Windows(); len(w) != 0 || !a.Unopened() {
			t.Errorf("windows %v, unopened %v: want none, true", w, a.Unopened())
		}
		a.Handover([]string{"https://late.test/"})
	})
	// The background jobs wait for nothing in the tests, so one begun would have run by now.
	time.Sleep(50 * time.Millisecond)
	onMain(e, func() {
		if e.PushChecks != 0 {
			t.Error("the background jobs began")
		}
		a.Stop()
	})
	if now := read(t, dir, "session.json"); now != session {
		t.Errorf("the session is %s, was %s", now, session)
	}
	if now := read(t, dir, "crash.log"); now != log {
		t.Errorf("the crash log is %q, was %q", now, log)
	}
}

func TestAnAppStartedForAPushOpensAsAnyStartDoes(t *testing.T) {
	dir := crashedProfile(t)
	e, a := startForPush(t, dir)
	onMain(e, func() { a.Open([]string{"https://bread.test/"}) })
	e.Settle()
	onMain(e, func() {
		var urls []string
		for _, tab := range a.Tabs.All() {
			urls = append(urls, tab.URL)
		}
		if len(a.Tabs.Windows()) != 1 || len(urls) != 2 || urls[0] != "https://soup.test/" || urls[1] != "https://bread.test/" {
			t.Errorf("windows %v with %q: want one, with the last run's page and the link", a.Tabs.Windows(), urls)
		}
		if a.Unopened() || a.Crash.Last() == "" {
			t.Errorf("unopened %v, the crash to tell of %q: want false, and one", a.Unopened(), a.Crash.Last())
		}
		// Opened already: what the activity asks again is nothing.
		a.Open([]string{"https://again.test/"})
		if n := len(a.Tabs.All()); n != 2 {
			t.Errorf("%d tabs after a second Open, want 2", n)
		}
	})
	checks := 0
	for end := time.Now().Add(5 * time.Second); checks == 0 && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		onMain(e, func() { checks = e.PushChecks })
	}
	if checks != 1 {
		t.Errorf("%d checks of the pushes, want 1: the background jobs", checks)
	}
	onMain(e, func() {
		a.Tabs.Create(a.Tabs.Front())
		a.Stop()
	})
	if _, err := os.Stat(filepath.Join(dir, "crash.log")); !os.IsNotExist(err) {
		t.Errorf("the crash log is back once it was told of: %v", err)
	}
}
