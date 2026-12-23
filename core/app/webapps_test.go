package app_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/debkosh/project-b/oskit/launcher"

	"projectb/app"
	"projectb/engine"
	"projectb/profiles"
)

// item is what the shell's menu says for app.install now, and "" when it has none.
func (r *rig) installItem() (title string) {
	r.onMain(func() {
		for _, it := range r.a.Commands.ShellMenu(r.a.Prefs.Shell(), false) {
			if it.Action == "app.install" {
				title = it.Title
			}
		}
	})
	return title
}

// offering is an app on recipes.test's page, which offers itself.
func offering(t *testing.T, m engine.Manifest) *rig {
	t.Helper()
	return offeringIn(t, t.TempDir(), m)
}

// offeringIn is offering with the profile folder dir.
func offeringIn(t *testing.T, dir string, m engine.Manifest) *rig {
	t.Helper()
	r := start(t, dir)
	r.visit("https://recipes.test/")
	b, _ := json.Marshal(m)
	r.manifest(string(b))
	return r
}

// manifest has the first window's page say its manifest is m, an engine.Manifest as JSON.
func (r *rig) manifest(m string) {
	var tab engine.TabID
	r.onMain(func() { tab = r.a.Tabs.ActiveIn(1) })
	r.e.Fire(1, tab, "manifest", m)
	r.e.Settle()
}

// question waits for the window's question as the shell is told it.
func (r *rig) question(is func(q map[string]any) bool) map[string]any {
	r.t.Helper()
	m := r.waitFor(func(m map[string]any) bool {
		q, _ := m["installApp"].(map[string]any)
		return m["t"] == "installApp" && is(q)
	})
	q, _ := m["installApp"].(map[string]any)
	return q
}

func TestNoPageIsOfferedToInstallWhereTheOSHasNoIconForIt(t *testing.T) {
	r := offering(t, recipes)
	defer r.stop()
	r.sys.Launchers.SetNone(true)
	if got := r.installItem(); got != "" {
		t.Fatalf("the menu says %q", got)
	}
	r.sys.Launchers.SetNone(false)
	if got := r.installItem(); got != "Install Recipes…" {
		t.Fatalf("with icons again, the menu says %q", got)
	}
}

func TestAPageThatOffersAnAppIsInstalledFromTheMenuAndOpened(t *testing.T) {
	r := offering(t, recipes)
	defer r.stop()
	var tab engine.TabID
	r.onMain(func() { tab = r.a.Tabs.ActiveIn(1) })
	if got := r.installItem(); got != "Install Recipes…" {
		t.Fatalf("the menu says %q", got)
	}
	r.onMain(func() { r.a.Commands.Run("app.install") })
	q := r.question(func(q map[string]any) bool { return q != nil && q["icon"] != "" })
	if q["name"] != "Recipes" || q["site"] != "recipes.test" || !strings.HasPrefix(q["icon"].(string), "data:image/png;base64,") {
		t.Fatalf("it asks %v", q)
	}
	r.shell(`{"t":"installAnswer","install":true,"name":"Cooking"}`)
	r.question(func(q map[string]any) bool { return q == nil })
	// The page went on in the app's window, and its own keeps a new tab.
	r.expect("installed", [][]string{{""}}, justRecipes)
	r.onMain(func() {
		if l, has := r.sys.Launchers.Get(r.a.WebApps.List()[0].ID); !has || l.Name != "Cooking" {
			t.Errorf("the OS's icon is %+v", l)
		}
		if now := r.a.Tabs.ActiveIn(r.a.Tabs.Front()); now != tab {
			t.Errorf("the app's tab is %d, want the page's own, %d", now, tab)
		}
		apps := r.a.WebApps.List()
		if len(apps) != 1 || apps[0].Name != "Cooking" {
			t.Errorf("installed %+v", apps)
		} else if _, err := os.Stat(r.a.WebApps.IconPath(apps[0].ID)); err != nil {
			t.Error(err)
		}
	})
	// In the app's own window there is nothing to install; back on the page, it opens.
	if got := r.installItem(); got != "" {
		t.Fatalf("in the app the menu says %q", got)
	}
	r.e.Fire(1, 0, "focus", "")
	r.visit("https://recipes.test/")
	b, _ := json.Marshal(recipes)
	r.manifest(string(b))
	if got := r.installItem(); got != "Open Cooking" {
		t.Fatalf("once installed the menu says %q", got)
	}
}

func TestOnlyAPageThatOffersAnAppHasTheMenuItem(t *testing.T) {
	plain := recipes
	plain.Display = "browser"
	r := offering(t, plain)
	defer r.stop()
	if got := r.installItem(); got != "" {
		t.Fatalf("a site that asks for a tab has %q", got)
	}
}

func TestAnAppWhoseIconDoesNotComeHasTheOneTheShellDraws(t *testing.T) {
	m := recipes
	m.Icons, m.Theme = []engine.ManifestIcon{{URL: "gone:icon", Size: 512, Plain: true}}, "#c2410c"
	r := offering(t, m)
	defer r.stop()
	r.onMain(func() { r.a.Commands.Run("app.install") })
	r.question(func(q map[string]any) bool { return q != nil && q["drawn"] == true && q["theme"] == "#c2410c" })
	// What isn't a picture installs nothing, and the question stays.
	r.shell(`{"t":"installAnswer","install":true,"name":"Recipes","icon":"data:image/png;base64,AAAA"}`)
	r.e.Settle()
	r.onMain(func() {
		if n := len(r.a.WebApps.List()); n != 0 {
			t.Errorf("%d apps installed with no icon", n)
		}
	})
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2)))
	r.shell(`{"t":"installAnswer","install":true,"name":"Recipes","icon":"data:image/png;base64,` + base64.StdEncoding.EncodeToString(b.Bytes()) + `"}`)
	r.expect("installed", [][]string{{""}}, justRecipes)
	r.onMain(func() {
		if got, err := os.ReadFile(r.a.WebApps.IconPath(r.a.WebApps.List()[0].ID)); err != nil || !bytes.Equal(got, b.Bytes()) {
			t.Errorf("its icon is %d bytes, %v", len(got), err)
		}
	})
}

func TestTheQuestionGoesWithItsPageAndLeavesNoFile(t *testing.T) {
	for name, end := range map[string]func(*rig){
		"cancelled":        func(r *rig) { r.shell(`{"t":"installAnswer","install":false}`) },
		"the page is gone": func(r *rig) { r.manifest("") },
	} {
		t.Run(name, func(t *testing.T) {
			r := offering(t, recipes)
			defer r.stop()
			r.onMain(func() { r.a.Commands.Run("app.install") })
			r.question(func(q map[string]any) bool { return q != nil && q["icon"] != "" })
			end(r)
			r.question(func(q map[string]any) bool { return q == nil })
			r.e.Settle()
			r.onMain(func() {
				left, _ := filepath.Glob(filepath.Join(filepath.Dir(r.a.WebApps.IconPath("x")), "*"))
				if len(left) != 0 || len(r.a.WebApps.List()) != 0 {
					t.Errorf("left %v, installed %v", left, r.a.WebApps.List())
				}
			})
		})
	}
}

// Only the desktop's yes installs (docs/web-apps.md): after its no, or when it can't add the icon,
// nothing is left, and a refusal is said over the page that asked.
func TestAnAppTheDesktopDoesNotAddIsNotInstalled(t *testing.T) {
	for name, became := range map[string]launcher.Answer{"turned down": launcher.TurnedDown, "refused": launcher.Refused} {
		t.Run(name, func(t *testing.T) {
			r := offering(t, recipes)
			defer r.stop()
			r.sys.Launchers.SetAnswer(became)
			install := func() {
				r.onMain(func() { r.a.Commands.Run("app.install") })
				r.question(func(q map[string]any) bool { return q != nil && q["icon"] != "" && q["refused"] == false })
				r.shell(`{"t":"installAnswer","install":true,"name":"Cooking"}`)
				r.question(func(q map[string]any) bool { return q == nil })
			}
			install()
			if became == launcher.Refused {
				r.question(func(q map[string]any) bool { return q != nil && q["refused"] == true })
				// Even a yes only closes it.
				r.shell(`{"t":"installAnswer","install":true,"name":"Cooking"}`)
				r.question(func(q map[string]any) bool { return q == nil })
			}
			r.e.Settle()
			r.onMain(func() {
				left, _ := filepath.Glob(filepath.Join(filepath.Dir(r.a.WebApps.IconPath("x")), "*"))
				if len(left) != 0 || len(r.a.WebApps.List()) != 0 {
					t.Errorf("left %v, installed %v", left, r.a.WebApps.List())
				}
			})
			r.expect("still in the browser", [][]string{{"https://recipes.test/"}}, nil)
			if got := r.installItem(); got != "Install Recipes…" {
				t.Errorf("then the menu says %q", got)
			}
			r.sys.Launchers.SetAnswer(launcher.Added)
			install()
			r.expect("installed the next time", [][]string{{""}}, justRecipes)
		})
	}
}

// A rename holds once the desktop has it.
func TestARenameTheDesktopTurnsDownLeavesTheName(t *testing.T) {
	dir, id := installed(t)
	r := start(t, dir)
	defer r.stop()
	r.openSettings()
	r.sys.Launchers.SetAnswer(launcher.TurnedDown)
	r.settings(`{"t":"renameApp","id":"` + id + `","name":"Cooking"}`)
	r.e.Settle()
	r.onMain(func() {
		if got := r.a.WebApps.List()[0].Name; got != "Recipes" {
			t.Errorf("it is called %q", got)
		}
	})
}

func TestAnAppsWindowSaysWhenItsPageIsAnotherSites(t *testing.T) {
	dir, id := installed(t)
	r := startApp(t, dir, id)
	defer r.stop()
	r.e.Settle()
	// Told as its page changes, and in the snapshot of a window's page that starts afresh.
	told := func(url string, away bool) {
		t.Helper()
		r.shell(`{"t":"navigate","text":"` + url + `"}`)
		want := map[string]any{"id": id, "name": "Recipes", "site": "recipes.test", "away": away}
		r.waitFor(func(m map[string]any) bool { return m["t"] == "webApp" && reflect.DeepEqual(m["webApp"], want) })
		r.e.Settle()
		r.shell(`{"t":"ready"}`)
		if m := r.waitFor(func(m map[string]any) bool { return m["t"] == "snapshot" }); !reflect.DeepEqual(m["webApp"], want) {
			t.Fatalf("at %s the snapshot says %v", url, m["webApp"])
		}
	}
	told("https://accounts.test/", true)
	told("https://recipes.test/soup", false)

	// Its page goes on in a browser window, and its own closes.
	r.shell(`{"t":"webAppToTab"}`)
	r.expect("opened in a tab", [][]string{{"https://a.test/", "https://recipes.test/soup"}}, nil)
}

func TestRemovingAnAppClosesItsWindow(t *testing.T) {
	dir, id := installed(t)
	r := start(t, dir)
	defer r.stop()
	r.e.Settle()
	r.onMain(func() { r.a.OpenApp(id) })
	r.expect("open", [][]string{{"https://a.test/"}}, justRecipes)
	r.onMain(func() {
		var w engine.WindowID
		for _, x := range r.a.Tabs.Windows() {
			if r.a.Tabs.AppIn(x) == id {
				w = x
			}
		}
		r.a.Shell.Handle(w, []byte(`{"t":"webAppRemove"}`))
		if len(r.a.WebApps.List()) != 0 {
			t.Error("it is still listed")
		}
	})
	r.expect("removed", [][]string{{"https://a.test/"}}, nil)
}

func TestSettingsListsRenamesAndRemovesApps(t *testing.T) {
	dir, id := installed(t)
	r := start(t, dir)
	defer r.stop()
	got, snapshot := r.openSettings()
	apps := func(m map[string]any) []map[string]any {
		var out []map[string]any
		for _, a := range m["apps"].([]any) {
			out = append(out, a.(map[string]any))
		}
		return out
	}
	if a := apps(snapshot); len(a) != 1 || a[0]["name"] != "Recipes" || a[0]["site"] != "recipes.test" || !strings.HasPrefix(a[0]["icon"].(string), "data:image/png") {
		t.Fatalf("Settings lists %v", a)
	}
	r.settings(`{"t":"renameApp","id":"` + id + `","name":"Cooking"}`)
	r.waitOn(got, func(m map[string]any) bool { return m["t"] == "apps" && apps(m)[0]["name"] == "Cooking" })
	r.e.Settle()
	if l, _ := r.sys.Launchers.Get(id); l.Name != "Cooking" {
		t.Errorf("renamed, the OS has it as %+v", l)
	}
	r.settings(`{"t":"removeApp","id":"` + id + `"}`)
	r.waitOn(got, func(m map[string]any) bool { return m["t"] == "apps" && len(apps(m)) == 0 })
	r.e.Settle()
	if l, has := r.sys.Launchers.Get(id); has {
		t.Errorf("removed, the OS still has %+v", l)
	}
}

// The OS's icon of an app starts Project B on this profile, with the app: the list's profile by
// its id, a folder named outright by its path.
func TestAnInstalledAppsIconStartsItsProfileWithIt(t *testing.T) {
	named, id := installed(t)
	root := t.TempDir()
	list := profiles.New(root)
	listed, err := list.Choose("", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(listed.Dir); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(listed.Dir, os.DirFS(named)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		dir, profile string
		want         []string
	}{
		{named, "", []string{"--user-data-dir=" + named, "--app=" + id}},
		{listed.Dir, listed.ID, []string{"--root=" + root, "--profile=" + listed.ID, "--app=" + id}},
	} {
		r := startWith(t, app.Config{ProfileDir: c.dir, Profiles: list, Profile: c.profile})
		r.openSettings()
		r.settings(`{"t":"renameApp","id":"` + id + `","name":"Cooking"}`)
		r.e.Settle()
		l, _ := r.sys.Launchers.Get(id)
		if l.Name != "Cooking" || !slices.Equal(l.Args, c.want) {
			t.Errorf("profile %q: %+v, want %q", c.profile, l, c.want)
		}
		if _, err := os.Stat(l.Icon); err != nil {
			t.Error(err)
		}
		r.stop()
	}
}

// An installed site's count shows on the Dock icon, from its page or its service worker, and
// goes as it clears it or is removed. Another workspace's, and a site not installed, show none.
func TestAnInstalledSitesCountShowsOnTheDock(t *testing.T) {
	dir, id := installed(t)
	r := start(t, dir)
	defer r.stop()
	var ws string
	// The app's workspace shares another's storage, which the engine names in a badge.
	r.onMain(func() {
		w, _ := r.a.Workspaces.Create("Sharing", "0")
		if err := r.a.Workspaces.Share(r.a.WebApps.List()[0].Workspace, w.ID); err != nil {
			t.Error(err)
		}
		ws = w.ID
	})
	for _, c := range []struct {
		b    engine.Badge
		want string
	}{
		{engine.Badge{Workspace: ws, URL: "https://other.test/", Count: 4}, ""},
		{engine.Badge{Workspace: "another", URL: "https://recipes.test/", Count: 4}, ""},
		{engine.Badge{Workspace: ws, URL: "https://recipes.test/inbox", Count: 4}, "4"},
		{engine.Badge{Workspace: ws, URL: "https://recipes.test/", Worker: true, Count: 5}, "5"},
		{engine.Badge{Workspace: ws, URL: "https://recipes.test/inbox", Count: -1}, "•"},
		{engine.Badge{Workspace: ws, URL: "https://recipes.test/inbox", Count: 1 << 62}, "99+"},
		{engine.Badge{Workspace: ws, URL: "https://recipes.test/inbox"}, ""},
		{engine.Badge{Workspace: ws, URL: "https://recipes.test/inbox", Count: 2}, "2"},
	} {
		v, _ := json.Marshal(c.b)
		r.e.Fire(1, 0, "badge", string(v))
		r.e.Settle()
		if got := r.sys.DockBadge(); got != c.want {
			t.Errorf("after %+v the Dock says %q, want %q", c.b, got, c.want)
		}
		if got := r.sys.Launchers.Badge(id); c.want != "" && got != max(c.b.Count, 0) {
			t.Errorf("after %+v its own icon says %d", c.b, got)
		}
	}
	r.openSettings()
	r.settings(`{"t":"removeApp","id":"` + id + `"}`)
	r.e.Settle()
	if got := r.sys.DockBadge(); got != "" {
		t.Errorf("removed, the Dock says %q", got)
	}
}

// Open in Settings' Apps opens the app's window, or brings it to the front, and Site settings
// shows its site's, in the same Settings.
func TestSettingsOpensAnAppAndItsSite(t *testing.T) {
	dir, id := installed(t)
	r := start(t, dir)
	defer r.stop()
	got, _ := r.openSettings()
	r.settings(`{"t":"appSite","id":"` + id + `"}`)
	r.waitOn(got, func(m map[string]any) bool {
		return m["t"] == "section" && m["section"] == "sites/https://recipes.test"
	})
	for range 2 {
		r.settings(`{"t":"openApp","id":"` + id + `"}`)
		r.e.Settle()
		r.onMain(func() {
			if n := len(r.a.Tabs.Windows()); n != 2 || r.a.Tabs.AppIn(r.a.Tabs.Front()) != id {
				t.Errorf("%d windows, the one in front is %q's", n, r.a.Tabs.AppIn(r.a.Tabs.Front()))
			}
			r.a.Window.Request(1, engine.WindowFront)
		})
		r.e.Settle()
	}
}
