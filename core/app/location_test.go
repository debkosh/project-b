package app_test

import "testing"

// A page that follows where the person is goes on hearing it until the engine asks again what
// its site is allowed: a site's setting changed has it do so (docs/location.md).
func TestASettingChangedHasTheEngineAskAgain(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.openSettings()
	r.e.Settle()
	was := r.e.PermissionChanges()
	r.settings(`{"t":"setSiteSetting","origin":"https://maps.test","kind":"camera","value":"block"}`)
	r.e.Settle()
	if n := r.e.PermissionChanges(); n != was+1 {
		t.Fatalf("the engine was told %d times, want once", n-was)
	}
}
