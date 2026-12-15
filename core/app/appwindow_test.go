package app_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"projectb/app"
	"projectb/engine"
	"projectb/profiles"
	"projectb/update"
)

var recipes = engine.Manifest{
	Page: "https://recipes.test/", ID: "https://recipes.test/", Name: "Recipes",
	Start: "https://recipes.test/", StartGiven: true, Scope: "https://recipes.test/", Display: "standalone",
	Icons: []engine.ManifestIcon{{URL: "https://recipes.test/512.png", Size: 512, Plain: true}},
}

func startApp(t *testing.T, dir, id string, urls ...string) *rig {
	t.Helper()
	return startWith(t, app.Config{ProfileDir: dir, App: id, URLs: urls, Profiles: profiles.New(t.TempDir()), Update: update.Config{StateDir: filepath.Join(dir, "updates")}})
}

// windows is each window's addresses: the browser's, the one used last first, and the apps'.
func (r *rig) windows() (browser, apps [][]string) {
	r.e.Settle()
	r.onMain(func() {
		for _, w := range r.a.Tabs.Windows() {
			urls := []string{}
			for _, tab := range r.a.Tabs.AllIn(w) {
				urls = append(urls, tab.URL)
			}
			if r.a.Tabs.AppIn(w) != "" {
				apps = append(apps, urls)
			} else {
				browser = append(browser, urls)
			}
		}
	})
	return browser, apps
}

func (r *rig) expect(when string, browser, apps [][]string) {
	r.t.Helper()
	b, a := r.windows()
	if !reflect.DeepEqual(b, browser) || !reflect.DeepEqual(a, apps) {
		r.t.Fatalf("%s: browser windows %v and apps %v, want %v and %v", when, b, a, browser, apps)
	}
}

// installed is a profile with a.test open and Recipes installed, quit: its folder and the
// app's id.
func installed(t *testing.T) (dir, id string) {
	dir = t.TempDir()
	r := start(t, dir)
	r.visit("https://a.test/")
	r.onMain(func() {
		icon := r.a.WebApps.NewIconPath("test")
		if err := os.WriteFile(icon, []byte("a png"), 0o600); err != nil {
			t.Error(err)
		}
		id = r.a.WebApps.Install(recipes, r.a.Workspaces.First(), "Recipes", icon).ID
	})
	r.stop()
	return dir, id
}

var justRecipes = [][]string{{"https://recipes.test/"}}

func TestAnAppOpensAloneAndTheBrowsersWindowsComeBackWhenTheyAreWanted(t *testing.T) {
	for name, want := range map[string]struct {
		do      func(*rig)
		browser [][]string
	}{
		"a copy started for nothing": {func(r *rig) { r.a.Handover(nil) }, [][]string{{"https://a.test/"}}},
		"a link handed over":         {func(r *rig) { r.a.Handover([]string{"https://b.test/"}) }, [][]string{{"https://a.test/", "https://b.test/"}}},
		"New Tab":                    {func(r *rig) { r.a.Commands.Run("tab.new") }, [][]string{{"https://a.test/", ""}}},
		"New Window":                 {func(r *rig) { r.a.Commands.Run("window.new") }, [][]string{{""}, {"https://a.test/"}}},
	} {
		t.Run(name, func(t *testing.T) {
			dir, id := installed(t)
			r := startApp(t, dir, id)
			defer r.stop()
			r.expect("at the start", nil, justRecipes)
			r.onMain(func() { want.do(r) })
			r.expect("after", want.browser, justRecipes)
		})
	}
}

// The Mac starts no second copy when Project B is opened from the Dock or Finder.
func TestOpenedAgainWhileItRunsTheBrowserComesUnlessItIsThere(t *testing.T) {
	dir, id := installed(t)
	r := startApp(t, dir, id)
	defer r.stop()
	r.expect("at the start", nil, justRecipes)
	r.sys.Reopen()
	r.expect("opened again", [][]string{{"https://a.test/"}}, justRecipes)
	r.onMain(func() { r.a.OpenApp(id) })
	r.windows()
	r.sys.Reopen()
	r.expect("and again", [][]string{{"https://a.test/"}}, justRecipes)
	r.onMain(func() {
		if r.a.Tabs.AppIn(r.a.Tabs.Front()) != id {
			t.Error("the app used last didn't stay in front")
		}
	})
}

func TestQuittingWithOnlyAnAppOpenKeepsTheBrowsersWindows(t *testing.T) {
	dir, id := installed(t)
	r := startApp(t, dir, id)
	r.windows()
	r.stop()
	r = start(t, dir)
	defer r.stop()
	r.expect("at the next start", [][]string{{"https://a.test/"}}, nil)
}

func TestClosingTheLastBrowserWindowBesideAnAppKeepsItAsAQuitDoes(t *testing.T) {
	dir, id := installed(t)
	r := start(t, dir)
	defer r.stop()
	r.onMain(func() { r.a.OpenApp(id) })
	r.expect("with both open", [][]string{{"https://a.test/"}}, justRecipes)
	r.e.Fire(1, 0, "close", "")
	r.expect("the browser's closed", nil, justRecipes)
	r.onMain(func() {
		if n := len(r.a.Commands.ListItems("recentlyClosed")); n != 0 {
			t.Errorf("Recently Closed lists %d, as if the window were gone", n)
		}
		r.a.Handover(nil)
	})
	r.expect("wanted again", [][]string{{"https://a.test/"}}, justRecipes)
}

func TestAnAppsWindowTakesNoOtherTab(t *testing.T) {
	for name, want := range map[string]struct {
		do  func(r *rig, tab engine.TabID)
		url string
	}{
		"Settings": {func(r *rig, _ engine.TabID) { r.a.Commands.Run("app.settings") }, ""},
		"a link to a new tab": {func(r *rig, tab engine.TabID) {
			r.a.Tabs.OpenFrom(tab, "https://b.test/", r.a.Workspaces.First(), true)
		}, "https://b.test/"},
	} {
		t.Run(name, func(t *testing.T) {
			dir, id := installed(t)
			r := start(t, dir)
			defer r.stop()
			r.windows()
			r.onMain(func() { r.a.OpenApp(id) })
			r.windows()
			r.onMain(func() {
				w := r.a.Tabs.Front()
				if r.a.Tabs.AppIn(w) != id {
					t.Errorf("the app's window isn't in front")
				}
				want.do(r, r.a.Tabs.ActiveIn(w))
			})
			b, a := r.windows()
			if len(b) != 1 || len(b[0]) != 2 || want.url != "" && b[0][1] != want.url || !reflect.DeepEqual(a, justRecipes) {
				t.Fatalf("browser windows %v, apps %v", b, a)
			}
			r.onMain(func() {
				if r.a.Tabs.AppIn(r.a.Tabs.Front()) != "" {
					t.Error("the browser window with the new tab isn't in front")
				}
			})
		})
	}
}

func TestAnOpenAppComesToTheFrontAndAGoneOneStartsTheBrowser(t *testing.T) {
	dir, id := installed(t)
	r := start(t, dir)
	r.onMain(func() { r.a.OpenApp(id) })
	r.windows()
	r.onMain(func() { r.a.Handover(nil) })
	r.windows()
	r.onMain(func() {
		if r.a.Tabs.AppIn(r.a.Tabs.Front()) != "" {
			t.Error("Project B started again left the app in front")
		}
		r.a.OpenApp(id)
	})
	r.expect("opened twice", [][]string{{"https://a.test/"}}, justRecipes)
	r.onMain(func() {
		if r.a.Tabs.AppIn(r.a.Tabs.Front()) != id {
			t.Error("opening it again didn't bring it to the front")
		}
		r.a.WebApps.Remove(id)
	})
	r.stop()
	gone := startApp(t, dir, id)
	defer gone.stop()
	gone.expect("its launcher after it was removed", [][]string{{"https://a.test/"}}, nil)
}
