//go:build extensions

package app_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"projectb/engine"
	"projectb/extensions"
)

// loadAsking loads an unpacked extension whose manifest asks for permissions and hosts, each a
// JSON list, and returns its id.
func (r *extRig) loadAsking(name, permissions, hosts string) string {
	r.t.Helper()
	dir := r.t.TempDir()
	manifest := fmt.Sprintf(`{"manifest_version": 3, "name": %q, "version": "1.0", "permissions": %s, "host_permissions": %s, "action": {},
		"content_scripts": [{"matches": ["<all_urls>"], "js": ["content.js"]}]}`, name, permissions, hosts)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.on(func() { r.x.LoadUnpackedExtension(dir) })
	id := ""
	r.on(func() {
		for _, e := range r.m.Installed() {
			if e.Name == name {
				id = e.ID
			}
		}
	})
	if id == "" {
		r.t.Fatalf("%s didn't load", name)
	}
	return id
}

// An extension sees the address, title and icon of a tab on a site it has access to, and of no
// other, whichever way it learns of the tab: the question before adding it named those sites.
func TestAnExtensionSeesOnlyItsSitesTabs(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	one := r.loadAsking("One site", `[]`, `["https://news.test/today/*"]`)
	none := r.loadAsking("No site", `["storage"]`, `[]`)
	all := r.loadAsking("Every tab", `["tabs"]`, `[]`)

	var news, bank engine.TabID
	r.on(func() {
		news = r.a.Tabs.OpenIn("https://news.test/other", true)
		bank = r.a.Tabs.OpenIn("https://bank.test/", true)
	})
	r.until("both pages", func() bool {
		a, _ := r.a.Tabs.Get(news)
		b, _ := r.a.Tabs.Get(bank)
		return a.Title != "" && b.Title != "" && !a.Loading && !b.Loading
	})
	type seen struct {
		ID    engine.TabID `json:"id"`
		URL   string       `json:"url"`
		Title string       `json:"title"`
		Icon  string       `json:"favIconUrl"`
	}
	// asked is what a call told extension id of each tab.
	asked := func(id, name, args string) map[engine.TabID]seen {
		t.Helper()
		answer := r.x.Call(id, name, args, 0)
		if answer.Error != "" {
			t.Fatalf("%s: %s", name, answer.Error)
		}
		var list []seen
		if json.Unmarshal(answer.Result, &list) != nil {
			list = make([]seen, 1)
			json.Unmarshal(answer.Result, &list[0])
		}
		out := map[engine.TabID]seen{}
		for _, s := range list {
			out[s.ID] = s
		}
		return out
	}
	hidden := func(s seen) bool { return s.ID != 0 && s.URL == "" && s.Title == "" && s.Icon == "" }

	got := asked(one, "tabs.query", `[{}]`)
	if got[news].URL != "https://news.test/other" || got[news].Title == "" {
		t.Errorf("its own site's tab: %+v", got[news])
	}
	if !hidden(got[bank]) {
		t.Errorf("another site's tab: %+v", got[bank])
	}
	if got := asked(one, "tabs.get", fmt.Sprintf(`[%d]`, bank)); !hidden(got[bank]) {
		t.Errorf("tabs.get of another site's tab: %+v", got[bank])
	}
	if got := asked(none, "tabs.query", `[{}]`); !hidden(got[news]) || !hidden(got[bank]) {
		t.Errorf("one with no site sees %+v", got)
	}
	if got := asked(all, "tabs.query", `[{}]`); got[news].URL == "" || got[bank].URL == "" {
		t.Errorf("one with the tabs permission sees %+v", got)
	}

	// Nor can it find a tab by what it can't see.
	for _, by := range []string{`[{"url": "https://bank.test/*"}]`, `[{"url": "<all_urls>"}]`, `[{"title": "*"}]`} {
		if got := asked(one, "tabs.query", by); got[bank].ID != 0 {
			t.Errorf("query %s found another site's tab", by)
		}
	}
	if got := asked(one, "tabs.query", `[{"url": "https://news.test/*"}]`); got[news].ID == 0 {
		t.Error("query didn't find its own site's tab by its address")
	}

	// Events tell it no more. The tab on its site goes to the other one.
	r.on(func() { r.a.Tabs.Load(news, "https://bank.test/account") })
	r.until("the page", func() bool {
		x, _ := r.a.Tabs.Get(news)
		return x.Title != "" && strings.HasSuffix(x.URL, "/account") && !x.Loading
	})
	told := map[string]bool{}
	for _, e := range r.x.ExtensionState().Events {
		if strings.HasPrefix(e.Name, "tabs.") && strings.Contains(string(e.Args), "bank.test") {
			told[e.Extension] = true
		}
	}
	if told[one] || told[none] || !told[all] {
		t.Errorf("events told of the other site: one site %v, no site %v, every tab %v", told[one], told[none], told[all])
	}
}

// A press on an extension's button, or on its item in a page's menu, lets one with activeTab see
// that tab, at that site, and no other tab; one that never asked for it sees nothing more.
func TestAPressLetsAnExtensionSeeTheTab(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	asks := r.loadAsking("Asks", `["activeTab","contextMenus"]`, `[]`)
	never := r.loadAsking("Never asks", `["contextMenus"]`, `[]`)
	r.visit("https://news.test/")
	r.show(1)
	var other engine.TabID
	r.on(func() { other = r.a.Tabs.OpenIn("https://bank.test/", false) })

	urls := func(id string) string {
		t.Helper()
		var list []struct {
			ID  engine.TabID `json:"id"`
			URL string       `json:"url"`
		}
		json.Unmarshal(r.x.Call(id, "tabs.query", `[{}]`, 0).Result, &list)
		out := []string{}
		for _, s := range list {
			if s.ID == other {
				s.URL = "other:" + s.URL
			}
			out = append(out, s.URL)
		}
		return strings.Join(out, " ")
	}
	told := func(id, event string) string {
		t.Helper()
		all := r.x.ExtensionState().Events
		for i := len(all) - 1; i >= 0; i-- {
			if all[i].Extension == id && all[i].Name == event {
				return string(all[i].Args)
			}
		}
		return ""
	}
	if got := urls(asks); got != " other:" {
		t.Fatalf("before a press it sees %q", got)
	}
	for _, id := range []string{asks, never} {
		r.on(func() { r.m.Click(1, r.a.Tabs.ActiveIn(1), id, engine.Rect{}) })
	}
	if got := urls(asks); got != "https://news.test/ other:" {
		t.Errorf("after a press on its button it sees %q", got)
	}
	if got := told(asks, "action.onClicked"); !strings.Contains(got, "https://news.test/") {
		t.Errorf("the press's own event told it %s", got)
	}
	if got := told(never, "action.onClicked"); got == "" || strings.Contains(got, "news.test") || urls(never) != " other:" {
		t.Errorf("one that never asked was told %s, and sees %q", got, urls(never))
	}

	r.visit("https://news.test/sport")
	if got := urls(asks); got != "https://news.test/sport other:" {
		t.Errorf("on the same site it sees %q", got)
	}
	// The tab's address changes as a load starts, while the page it shows is still the one pressed on.
	r.on(func() {
		r.a.Tabs.HandleNavigationStarting(r.a.Tabs.ActiveID(), 900, "https://shop.test/first")
		r.a.Tabs.HandleNavigationStarting(r.a.Tabs.ActiveID(), 900, "https://shop.test/second")
	})
	r.e.Settle()
	if got := urls(asks); got != " other:" {
		t.Errorf("on the way to another site it sees %q", got)
	}
	for _, e := range r.x.ExtensionState().Events {
		if e.Extension == asks && strings.Contains(string(e.Args), "shop.test") {
			t.Errorf("on the way to another site it was told %s %s", e.Name, e.Args)
		}
	}
	r.visit("https://shop.test/")
	if got := urls(asks); got != " other:" {
		t.Errorf("once the tab is on another site it sees %q", got)
	}

	r.x.Call(asks, "contextMenus.create", `[{"id":"look","title":"Look"}]`, 0)
	r.choose(r.rightClick(`{}`), "extension."+asks+".look")
	r.e.Settle()
	if got := told(asks, "contextMenus.onClicked"); !strings.Contains(got, `"url":"https://shop.test/"`) {
		t.Errorf("its item's event told it %s", got)
	}
	if got := urls(asks); got != "https://shop.test/ other:" {
		t.Errorf("after a choice of its item it sees %q", got)
	}
}

// An extension that asks for more while it runs has it once the person allows it, and not before;
// and its question never takes the place of another.
func TestAnExtensionAsksForMoreWhileItRuns(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	id := r.loadAsking("Asks", `["storage"]`, `[]`)
	r.visit("https://news.test/")
	sees := func() bool {
		return strings.Contains(string(r.x.Call(id, "tabs.query", `[{}]`, 0).Result), "https://news.test/")
	}
	ask := func(what string) *extensions.Question {
		r.x.FireExtension("more", id, what)
		var q *extensions.Question
		r.on(func() { q = r.m.Prompt() })
		return q
	}
	q := ask(`["https://news.test/*"]`)
	if q == nil || !q.More || len(q.Can) != 1 || sees() {
		t.Fatalf("the question is %+v, and it sees the tab: %v", q, sees())
	}
	if again := ask(`["tabs"]`); again != q {
		t.Errorf("a second question took the first's place: %+v", again)
	}
	r.on(func() { r.m.AnswerPrompt(false) })
	if sees() || r.m.Prompt() != nil {
		t.Error("it sees the tab after a no")
	}
	ask(`["https://news.test/*","bookmarks"]`)
	r.on(func() { r.m.AnswerPrompt(true) })
	if !sees() {
		t.Error("it doesn't see the tab after a yes")
	}
	r.on(func() {
		if b, _ := json.Marshal(r.m.View()); !strings.Contains(string(b), "See and change your bookmarks") {
			t.Errorf("Settings doesn't say it can: %s", b)
		}
	})
}

// A press on a button is over the tab its own window shows, whichever window came to the front last.
func TestAPressIsOverItsOwnWindowsTab(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	id := r.loadAsking("Asks", `["activeTab"]`, `[]`)
	r.visit("https://news.test/")
	r.show(1)
	var here, there engine.TabID
	r.on(func() {
		here = r.a.Tabs.ActiveIn(1)
		w, _ := r.a.NewWindow("")
		r.a.Tabs.Navigate(w, "https://bank.test/")
		there = r.a.Tabs.ActiveIn(w)
		r.a.Tabs.Focus(w)
	})
	r.until("the other window's page", func() bool {
		u, _ := r.a.Tabs.Get(there)
		return u.URL == "https://bank.test/"
	})
	r.shell(`{"t":"extensionClick","extension":"` + id + `","rect":{}}`)
	r.e.Settle()
	r.on(func() {
		if !r.x.SeesPressedTab(id, here, "https://news.test/") || r.x.SeesPressedTab(id, there, "https://bank.test/") {
			t.Error("the press was over the other window's tab")
		}
	})
}

// One that runs scripts the person gives it may once its switch in Settings is on, and one that
// never asked to has no such switch.
func TestAnExtensionRunsThePersonsScriptsOnceAllowed(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	runs := r.loadAsking("Runs scripts", `["userScripts"]`, `[]`)
	other := r.loadAsking("Another", `["storage"]`, `[]`)
	r.openSettings()
	state := func(id string) string {
		e := engine.Extension{}
		r.on(func() { e, _ = r.m.Get(id) })
		return e.UserScripts
	}
	if state(runs) != "off" || state(other) != "" {
		t.Fatalf("added, they are %q and %q", state(runs), state(other))
	}
	for _, id := range []string{runs, other} {
		r.settings(`{"t":"extensionSetUserScripts","extension":"` + id + `","on":true}`)
	}
	r.e.Settle()
	if state(runs) != "on" || state(other) != "" {
		t.Errorf("turned on, they are %q and %q", state(runs), state(other))
	}
	r.settings(`{"t":"extensionSetUserScripts","extension":"` + runs + `","on":false}`)
	r.e.Settle()
	if state(runs) != "off" {
		t.Errorf("turned off, it is %q", state(runs))
	}
}
