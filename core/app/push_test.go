package app_test

import (
	"testing"
	"time"

	"projectb/sites"
)

// The engine is asked to look at the pushes once the start is over, and again as a site's
// setting changes, so a site blocked from notifying keeps no connection open.
func TestPushesAreCheckedAfterTheStartAndWhenASiteChanges(t *testing.T) {
	r := start(t, t.TempDir())
	checks := func() (n int) {
		r.main(func() { n = r.e.PushChecks })
		return
	}
	for end := time.Now().Add(5 * time.Second); checks() == 0 && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	if n := checks(); n != 1 {
		t.Fatalf("%d checks after the start, want 1", n)
	}
	r.main(func() { r.a.Sites.Set("https://kitchen.test", sites.Notifications, sites.Block) })
	if n := checks(); n != 2 {
		t.Fatalf("%d checks after a site was blocked, want 2", n)
	}
}
