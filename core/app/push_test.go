package app_test

import (
	"reflect"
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

// The person hears of a site whose pushes show nothing, and the click opens its settings, also
// in a run after the one that told them.
func TestSilentPushesAreToldAndTheClickOpensTheSitesSettings(t *testing.T) {
	const id = "silent-pushes:https://kitchen.test"
	r := start(t, t.TempDir())
	r.main(func() { r.a.SilentPushes("https://kitchen.test") })
	if got := r.sys.Notifications(); !reflect.DeepEqual(got, []string{id}) {
		t.Fatalf("shown %v, want %s", got, id)
	}
	if r.sys.Notes()[0].Group == "" {
		t.Error("it has no group: two of them, and Android bundles them and takes the tap (docs/fragility.md)")
	}
	r.stop()

	r = start(t, t.TempDir())
	defer r.stop()
	r.sys.Click(id)
	r.e.Settle()
	if r.settingsIn(1) == 0 {
		t.Error("the click opened no settings")
	}
	if got := r.e.NotificationsClicked(); len(got) != 0 {
		t.Errorf("the engine got clicks on %v: the notification is the app's own", got)
	}
}
