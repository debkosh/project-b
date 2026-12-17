package app_test

import (
	"testing"

	"projectb/engine"
	"projectb/shells"
	"projectb/tabs"
)

// onAndroid is an installed Recipes in Android's one window, its page shown, over the new tab
// its window got when the page became the app's. It returns the app's id and page.
func onAndroid(t *testing.T) (r *rig, id string, page engine.TabID) {
	t.Helper()
	was := shells.OnAndroid
	shells.OnAndroid = true
	t.Cleanup(func() { shells.OnAndroid = was })
	r = offeringIn(t, androidProfile(t), recipes)
	if got := r.installItem(); got != "Add to Home screen…" {
		t.Fatalf("the menu says %q", got)
	}
	r.onMain(func() { page = r.a.Tabs.ActiveIn(1); r.a.Commands.Run("app.install") })
	r.question(func(q map[string]any) bool { return q != nil && q["icon"] != "" })
	r.shell(`{"t":"installAnswer","install":true,"name":"Recipes"}`)
	r.question(func(q map[string]any) bool { return q == nil })
	r.onMain(func() { id = r.a.WebApps.List()[0].ID })
	return r, id, page
}

// shows fails unless the one window shows tab, has n tabs listed, and is or isn't in the app.
func (r *rig) shows(what string, tab engine.TabID, n int, app string) {
	r.t.Helper()
	r.onMain(func() {
		if ws := r.a.Tabs.Windows(); len(ws) != 1 {
			r.t.Errorf("%s: %d windows", what, len(ws))
		}
		if got := r.a.Tabs.ActiveIn(1); got != tab {
			r.t.Errorf("%s: tab %d is shown, want %d", what, got, tab)
		}
		if got := len(r.a.Tabs.AllIn(1)); got != n {
			r.t.Errorf("%s: %d tabs are listed, want %d", what, got, n)
		}
		if got := r.a.Tabs.AppIn(1); got != app {
			r.t.Errorf("%s: in app %q, want %q", what, got, app)
		}
	})
}

func TestOnAndroidAnAppIsAPageOfTheOneWindow(t *testing.T) {
	r, id, page := onAndroid(t)
	defer r.stop()
	// The page went on as the app's, and the window kept a tab of its own.
	r.shows("installed", page, 1, id)
	var tab engine.TabID
	r.onMain(func() {
		tab = r.a.Tabs.AllIn(1)[0].ID
		if got := r.a.Tabs.AppOf(page); got != id {
			t.Errorf("the page is app %q's", got)
		}
	})
	// Project B's own icon shows the browser, and the app's brings its page back.
	r.onMain(r.sys.Reopen)
	r.e.Settle()
	r.shows("Project B opened", tab, 1, "")
	r.onMain(func() { r.sys.Launchers.Open(id) })
	r.e.Settle()
	r.shows("its icon tapped", page, 1, id)
	// A link from another app opens in the browser.
	r.onMain(func() { r.a.Handover([]string{"https://other.test/"}) })
	r.onMain(func() { tab = r.a.Tabs.ActiveIn(1) })
	r.shows("a link from outside", tab, 2, "")
	// Back there closes it, as any tab with nothing to go back to: the app didn't open it.
	r.shell(`{"t":"closeTab","then":"recent"}`)
	r.e.Settle()
	r.onMain(func() {
		if _, open := r.a.Tabs.Get(tab); open || r.a.Tabs.AppIn(1) != "" {
			t.Error("Back from a link of another app didn't close it, or showed the installed app")
		}
	})
}

func TestOnAndroidBackFromALinkTheAppOpenedShowsTheAppAgain(t *testing.T) {
	r, id, page := onAndroid(t)
	defer r.stop()
	var tab engine.TabID
	r.onMain(func() { tab = r.a.Tabs.OpenFrom(page, "https://other.test/", "", true) })
	r.shows("its link", tab, 2, "")
	r.shell(`{"t":"closeTab","then":"recent"}`)
	r.e.Settle()
	r.shows("back", page, 2, id)
	// With the app removed there is nothing to go back to.
	r.onMain(func() { r.a.Tabs.Activate(tab) })
	r.onMain(func() { r.a.Tabs.Close(page) })
	r.onMain(func() {
		if r.a.Tabs.ReturnToApp(tab) {
			t.Error("its tab goes back to an app that is closed")
		}
	})
}

func TestOnAndroidAnAppsPageIsKeptOutOfTheSessionAndGoesWithTheApp(t *testing.T) {
	r, id, page := onAndroid(t)
	defer r.stop()
	r.onMain(func() {
		if slicesHas(r.a.Tabs.AllIn(1), page) || !slicesHas(r.a.Tabs.All(), page) {
			t.Error("the app's page is among the window's tabs, or among none at all")
		}
	})
	r.openSettings()
	r.settings(`{"t":"removeApp","id":"` + id + `"}`)
	r.e.Settle()
	r.onMain(func() {
		if _, open := r.a.Tabs.Get(page); open || r.a.Tabs.AppPage(id) != 0 {
			t.Error("the removed app's page is still open")
		}
		if _, has := r.sys.Launchers.Get(id); has {
			t.Error("its icon is still there")
		}
	})
}

func TestOnAndroidClosingAnAppThatIsntShownLeavesTheOneThatIs(t *testing.T) {
	r, id, page := onAndroid(t)
	defer r.stop()
	var other engine.TabID
	r.onMain(func() { other = r.a.Tabs.OpenAppPage(1, "other", "", "https://other.test/") })
	r.onMain(func() { r.a.Tabs.Close(page) })
	r.e.Settle()
	r.shows("the other app's page", other, 1, "other")
	r.onMain(func() {
		if r.a.Tabs.AppPage(id) != 0 {
			t.Error("the closed page is still the app's")
		}
	})
}

func slicesHas(list []tabs.Tab, id engine.TabID) bool {
	for _, t := range list {
		if t.ID == id {
			return true
		}
	}
	return false
}
