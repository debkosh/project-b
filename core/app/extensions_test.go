//go:build extensions

package app_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"projectb/downloads"
	"projectb/engine"
	"projectb/extensions"
	"projectb/flags"
	"projectb/mockengine"
)

// The test extension's source, and the id tools/pack-test-extension.py's key gives it.
const (
	testExtension   = "../../tools/test-extension"
	testExtensionID = "oepjjojhhaclfhmopocgmdfbeiffpheh"
)

// extRig is the rig with the app's extension manager; the mock engine has a fake
// extension runtime.
type extRig struct {
	*rig
	x *mockengine.Engine
	m *extensions.Manager
}

func startExtensions(t *testing.T, dir string) *extRig {
	t.Helper()
	r := start(t, dir)
	return &extRig{rig: r, x: r.e, m: r.a.Extensions()}
}

// With the Extensions flag turned off, the build's extension code doesn't run, and no menu
// has a way to it.
func TestExtensionsOffRunNothing(t *testing.T) {
	dir := t.TempDir()
	flags.New(dir).Set(flags.Extensions, "")
	r := start(t, dir)
	defer r.stop()
	if r.a.Extensions() != nil {
		t.Fatal("the extension manager started with the flag off")
	}
	if inBarMenu(r, "app.extensions") {
		t.Error("the menu has Extensions with the flag off")
	}
}

// inBarMenu says whether the menu bar a shell draws has the action.
func inBarMenu(r *rig, action string) bool {
	has := make(chan bool)
	r.e.Post(func() {
		b, _ := json.Marshal(r.a.Commands.BarMenu("pbshell"))
		has <- strings.Contains(string(b), `"action":"`+action+`"`)
	})
	return <-has
}

// A new profile has extensions: the menu's Extensions opens settings at its section, the way
// in while none is installed and the shell shows no button, which counts one turned off too.
func TestExtensionsAreOnInANewProfile(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	if r.m == nil {
		t.Fatal("no extension manager in a new profile")
	}
	if !inBarMenu(r.rig, "app.extensions") {
		t.Error("the menu has no Extensions")
	}
	r.on(func() { r.a.MenuChosen("app.extensions") })
	r.until("the settings tab", func() bool { return r.a.Tabs.Active().Page == "settings" })

	installed := func(want float64, buttons int) {
		t.Helper()
		r.waitFor(func(m map[string]any) bool {
			x, ok := m["extensions"].(map[string]any)
			return ok && x["installed"] == want && len(x["buttons"].([]any)) == buttons
		})
	}
	dir, _ := filepath.Abs(testExtension)
	r.on(func() { r.x.LoadUnpackedExtension(dir) })
	installed(1, 1)
	r.on(func() { r.m.SetEnabled(r.m.Installed()[0].ID, false) })
	installed(1, 0)
	r.on(func() { r.m.Remove(r.m.Installed()[0].ID) })
	installed(0, 0)
}

// The extension manager's Chrome Web Store opens as the settings page opens any website:
// a tab beside it, in the workspace it was opened from.
func TestTheStoreOpensBesideTheSettingsTab(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	r.openSettings()
	r.settings(`{"t":"extensionOpenStore"}`)
	r.until("the store's tab", func() bool {
		in := r.a.Tabs.AllIn(1)
		return len(in) == 3 && in[1].ID == r.settingsTab && in[2].URL == "https://chromewebstore.google.com/" &&
			in[2].Workspace == in[0].Workspace && r.a.Tabs.ActiveID() == in[2].ID && in[2].Title != "" && !in[2].Loading
	})
}

// on runs fn on the main thread and waits for it.
func (r *extRig) on(fn func()) {
	done := make(chan struct{})
	r.e.Post(func() { fn(); close(done) })
	<-done
}

// until waits for cond, which runs on the main thread, to hold.
func (r *extRig) until(what string, cond func() bool) {
	r.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		var ok bool
		r.on(func() { ok = cond() })
		if ok {
			return
		}
	}
	r.t.Fatalf("timed out waiting for %s", what)
}

func (r *extRig) call(name, args string, tab engine.TabID) mockengine.Answer {
	r.t.Helper()
	a := r.x.Call(testExtensionID, name, args, tab)
	if a.Error != "" {
		r.t.Fatalf("%s%s: %s", name, args, a.Error)
	}
	return a
}

func (r *extRig) events(name string) []mockengine.Event {
	var out []mockengine.Event
	for _, e := range r.x.ExtensionState().Events {
		if e.Name == name {
			out = append(out, e)
		}
	}
	return out
}

// pack writes the test extension as a package the mock runtime reads: a CRX3 with the
// id in its header and no signature, which only the real engine checks.
func pack(t *testing.T, file, version string, more ...string) {
	t.Helper()
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	entries, err := os.ReadDir(testExtension)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		data, _ := os.ReadFile(filepath.Join(testExtension, entry.Name()))
		if entry.Name() == "manifest.json" {
			data = bytes.Replace(data, []byte(`"version": "1.0"`), []byte(`"version": "`+version+`"`), 1)
			for _, p := range more {
				data = bytes.Replace(data, []byte(`"permissions": [`), []byte(`"permissions": ["`+p+`", `), 1)
			}
		}
		w, _ := z.Create(entry.Name())
		w.Write(data)
	}
	z.Close()
	id := make([]byte, 16)
	for i := range id {
		id[i] = (testExtensionID[2*i]-'a')<<4 | (testExtensionID[2*i+1] - 'a')
	}
	// Field 10000, the signed data, holding field 1, the id.
	header := append([]byte{0x82, 0xf1, 0x04, 18, 0x0a, 16}, id...)
	out := append([]byte("Cr24"), binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 3), uint32(len(header)))...)
	out = append(append(out, header...), archive.Bytes()...)
	if err := os.WriteFile(file, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

// install installs the test extension from a package file, as Install package does, and
// says yes to the prompt.
func (r *extRig) install() {
	r.t.Helper()
	r.beginInstall()
	r.on(func() { r.m.AnswerPrompt(true) })
	r.until("the install", func() bool { return len(r.m.Installed()) == 1 })
}

// beginInstall picks a package of the test extension and waits for the engine to ask.
func (r *extRig) beginInstall() {
	r.t.Helper()
	file := filepath.Join(r.t.TempDir(), "test.crx")
	pack(r.t, file, "1.0")
	r.x.FireExtension("choose", "", file)
	r.on(func() { r.m.InstallPackage(1) })
	r.until("the install prompt", func() bool { return r.m.Prompt() != nil })
}

func TestInstallAsksFirst(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.beginInstall()

	var v extensions.View
	var p extensions.Question
	r.on(func() { v, p = r.m.View(), *r.m.Prompt() })
	if p.Name != "Project B test extension" || p.Version != "1.0" || !strings.Contains(strings.Join(p.Permissions, " "), "tabs") {
		t.Fatalf("prompt: %+v", p)
	}
	if len(v.Installed) != 0 {
		t.Fatalf("installed before the answer: %d", len(v.Installed))
	}

	// The shell shows the prompt, and answers it. It asks again, as a reloaded shell would; the snapshot from its start came before the prompt.
	r.shell(`{"t":"ready"}`)
	m := r.waitFor(func(m map[string]any) bool {
		x, _ := m["extensions"].(map[string]any)
		return m["t"] == "snapshot" && x["prompt"] != nil
	})
	if p, _ := m["extensions"].(map[string]any)["prompt"].(map[string]any); p["name"] != "Project B test extension" {
		t.Fatalf("the shell's prompt: %v", m["extensions"])
	}
	// An answer is for the question it names, and does nothing to another.
	r.shell(`{"t":"extensionAnswerPrompt","question":7,"on":true}`)
	r.e.Settle()
	r.on(func() {
		if r.m.Prompt() == nil {
			t.Error("an answer to another question closed this one")
		}
	})
	r.shell(`{"t":"extensionAnswerPrompt","question":1,"on":true}`)
	r.until("the install", func() bool { return len(r.m.Installed()) == 1 })
	asking := true
	r.on(func() { v, asking = r.m.View(), r.m.Prompt() != nil })
	if e := v.Installed[0]; e.ID != testExtensionID || !e.Enabled || e.ActionPopup != "chrome-extension://"+testExtensionID+"/popup.html" {
		t.Fatalf("installed: %+v", e)
	}
	if asking || v.Error != "" {
		t.Fatalf("after the install: %+v", v)
	}
}

func TestClosingTheTabThatAskedAnswersNo(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.on(func() { r.a.Tabs.Open("https://a.example/") })
	r.on(func() { r.a.Tabs.Open("https://b.example/") })
	r.beginInstall()
	var asked, other engine.TabID
	r.on(func() {
		asked = r.a.Tabs.ActiveID()
		for _, tab := range r.a.Tabs.All() {
			if tab.ID != asked {
				other = tab.ID
			}
		}
		r.a.Tabs.Close(other)
	})
	r.on(func() {
		if r.m.Prompt() == nil {
			t.Fatal("another tab closing took the question away")
		}
		r.a.Tabs.Close(asked)
	})
	r.until("the prompt to go", func() bool { return r.m.Prompt() == nil })
	if n := len(r.m.Installed()); n != 0 {
		t.Fatalf("%d installed", n)
	}
}

// An extension that names no site reaches those its scripts run in: the question and Settings
// say so, and it still may not read tabs by them.
func TestTheSitesOfAnExtensionsScriptsAreSaid(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	dir := t.TempDir()
	manifest := `{"manifest_version": 3, "name": "Scripts alone", "version": "1.0",
		"content_scripts": [{"matches": ["https://a.example/*"], "js": ["a.js"]}, {"matches": ["https://a.example/*", "https://b.example/*"], "js": ["a.js"]}]}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	r.x.FireExtension("load", "", dir)
	r.until("the extension", func() bool { return len(r.m.Installed()) == 1 })
	r.on(func() {
		if e := r.m.Installed()[0]; strings.Join(e.Sites, " ") != "https://a.example/* https://b.example/*" || len(e.Hosts) != 0 {
			t.Fatalf("sites %q, hosts %q", e.Sites, e.Hosts)
		}
	})
}

func TestDecliningThePromptInstallsNothing(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.beginInstall()
	r.on(func() { r.m.AnswerPrompt(false) })
	r.until("the prompt to go", func() bool { return r.m.Prompt() == nil })
	r.on(func() {
		if v := r.m.View(); len(v.Installed) != 0 || v.Error != "" {
			t.Fatalf("after declining: %+v", v)
		}
	})
}

func TestLoadUnpackedAndInstallAPackageFile(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	folder, _ := filepath.Abs(testExtension)
	r.x.FireExtension("choose", "", folder)
	r.on(func() { r.m.LoadUnpacked(1) })
	r.until("the unpacked extension", func() bool { return len(r.m.Installed()) == 1 })
	r.on(func() {
		if e := r.m.Installed()[0]; !e.Unpacked || e.Path != folder || e.ID == testExtensionID {
			t.Fatalf("unpacked: %+v", e)
		}
	})

	file := filepath.Join(t.TempDir(), "test.crx")
	pack(t, file, "1.1")
	r.x.FireExtension("choose", "", file)
	r.on(func() { r.m.InstallPackage(1) })
	r.until("the install prompt", func() bool { return r.m.Prompt() != nil })
	r.on(func() { r.m.AnswerPrompt(true) })
	r.until("the packaged extension", func() bool { return len(r.m.Installed()) == 2 })
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("a package the user picked was removed: %v", err)
	}

	// Picking nothing does nothing, and a folder with no manifest is an error to show.
	r.on(func() { r.m.LoadUnpacked(1) })
	r.x.FireExtension("choose", "", t.TempDir())
	r.on(func() { r.m.LoadUnpacked(1) })
	r.until("the error", func() bool { return r.m.View().Error != "" })
	r.on(func() {
		if n := len(r.m.Installed()); n != 2 {
			t.Fatalf("%d installed", n)
		}
	})

	// Dismissed, it goes.
	r.on(func() { r.m.DismissError() })
	r.until("the error dismissed", func() bool { return r.m.View().Error == "" })
}

func TestPinsButtonsAndThePopup(t *testing.T) {
	dir := t.TempDir()
	r := startExtensions(t, dir)
	r.install()

	var buttons []extensions.Button
	r.on(func() { buttons = r.m.Buttons() })
	if len(buttons) != 1 || buttons[0].Pinned || !buttons[0].Enabled || buttons[0].Title != "Project B test extension" || !strings.HasPrefix(buttons[0].Icon, "data:image/png") {
		t.Fatalf("buttons: %+v", buttons)
	}

	r.shell(`{"t":"extensionPin","extension":"` + testExtensionID + `","on":true}`)
	m := r.waitFor(func(m map[string]any) bool {
		x, ok := m["extensions"].(map[string]any)
		if !ok || m["t"] != "extensions" || len(x["buttons"].([]any)) == 0 {
			return false
		}
		return x["buttons"].([]any)[0].(map[string]any)["pinned"] == true
	})
	if m == nil {
		t.Fatal("no pinned button")
	}
	saved, _ := os.ReadFile(filepath.Join(dir, "extensions.json"))
	if !strings.Contains(string(saved), testExtensionID) {
		t.Fatalf("the pin was not saved: %s", saved)
	}

	// A press opens the popup under the button; a second press closes it.
	click := `{"t":"extensionClick","extension":"` + testExtensionID + `","rect":{"x":900,"y":8,"w":28,"h":28}}`
	r.shell(click)
	r.until("the popup", func() bool { return r.x.ExtensionState().Popup != nil })
	if p := r.x.ExtensionState().Popup; p.URL != "chrome-extension://"+testExtensionID+"/popup.html" || p.Anchor.X != 900 || p.Anchor.W != 28 {
		t.Fatalf("popup: %+v", p)
	}
	r.shell(click)
	r.until("the popup to close", func() bool { return r.x.ExtensionState().Popup == nil && r.m.OpenPopup() == "" })

	// The user clicking elsewhere closes it too.
	r.shell(click)
	r.until("the popup", func() bool { return r.m.OpenPopup() == testExtensionID })
	r.x.FireExtension("closePopup", "", "")
	r.until("the popup to close", func() bool { return r.m.OpenPopup() == "" })

	// With no popup, a press tells the extension instead.
	r.call("action.setPopup", `[{"popup":""}]`, 0)
	r.shell(click)
	r.until("action.onClicked", func() bool { return len(r.events("action.onClicked")) == 1 })

	r.shell(`{"t":"extensionPin","extension":"` + testExtensionID + `","on":false}`)
	r.until("the unpin", func() bool { return !r.m.Pinned(testExtensionID) })

	// Removing it takes its button away.
	r.on(func() { r.m.Pin(testExtensionID, true); r.m.Remove(testExtensionID) })
	r.until("the removal", func() bool { return len(r.m.Buttons()) == 0 && len(r.m.View().Pinned) == 0 })
}

func TestDisabledExtensionHasNoButton(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.install()
	r.on(func() { r.m.SetEnabled(testExtensionID, false) })
	r.until("the button to go", func() bool { return len(r.m.Buttons()) == 0 && len(r.m.Installed()) == 1 })
	r.on(func() { r.m.SetEnabled(testExtensionID, true) })
	r.until("the button to return", func() bool { return len(r.m.Buttons()) == 1 })
}

// Extensions don't see our tabs: no call finds the settings tab, no event names it, its
// index counts only web tabs, and no extension opens one of our pages. With it active, a
// window has no active tab an extension sees, and its button's press tells it nothing.
func TestExtensionsDontSeeOurTabs(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.install()
	r.visit("https://example.com/")
	r.openSettings()
	r.call("tabs.create", `[{"url":"https://example.org/","active":false}]`, 0)
	r.until("the web tab's onCreated", func() bool { return len(r.events("tabs.onCreated")) == 1 })

	var all []map[string]any
	json.Unmarshal(r.call("tabs.query", `[{}]`, 0).Result, &all)
	if len(all) != 2 || all[0]["url"] != "https://example.com/" || all[1]["index"] != 1.0 {
		t.Fatalf("tabs.query: %v", all)
	}
	json.Unmarshal(r.call("tabs.query", `[{"active":true}]`, 0).Result, &all)
	if len(all) != 0 {
		t.Fatalf("an active tab with settings active: %v", all)
	}
	settings := itoa(r.settingsTab)
	for _, c := range []struct{ name, args string }{
		{"tabs.get", `[` + settings + `]`},
		{"tabs.update", `[` + settings + `,{"active":true}]`},
		{"tabs.remove", `[` + settings + `]`},
		{"tabs.create", `[{"url":"chrome://settings/"}]`},
		{"tabs.update", `[{"url":"chrome://settings/"}]`},
	} {
		if a := r.x.Call(testExtensionID, c.name, c.args, 0); a.Error == "" {
			t.Fatalf("%s%s found it: %s", c.name, c.args, a.Result)
		}
	}
	// With no popup, a press on its button would tell it, with the tab showing.
	r.call("action.setPopup", `[{"popup":""}]`, 0)
	r.shell(`{"t":"extensionClick","extension":"` + testExtensionID + `","rect":{"x":900,"y":8,"w":28,"h":28}}`)
	r.e.Settle()
	for _, e := range r.x.ExtensionState().Events {
		var args []struct {
			ID    engine.TabID `json:"id"`
			TabID engine.TabID `json:"tabId"`
		}
		json.Unmarshal(e.Args, &args)
		if len(args) > 0 && (args[0].ID == r.settingsTab || args[0].TabID == r.settingsTab) || e.Name == "action.onClicked" {
			t.Fatalf("an event named the settings tab: %s %s", e.Name, e.Args)
		}
	}
}

// An address an extension loads in the new tab someone is on leaves the keyboard in the shell:
// they may be in the middle of a word there. The person's own gives it to the page
// (TestAPageLoadedInANewTabHasTheKeyboard).
func TestAnExtensionsLoadInANewTabLeavesTheKeyboard(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.install()
	r.visit("https://example.com/")
	r.shell(`{"t":"newTab"}`)
	r.e.Settle()
	blank := r.activeID()
	r.call("tabs.update", `[`+itoa(blank)+`,{"url":"https://loaded.test/"}]`, 0)
	r.e.Settle()
	r.on(func() {
		if r.a.Tabs.ActiveID() != blank || r.a.Tabs.Blank(blank) {
			t.Fatalf("the address didn't load in the new tab: active %d", r.a.Tabs.ActiveID())
		}
	})
	if waits := r.e.FocusWaiting(1); waits != 0 || r.e.Focused() == blank {
		t.Fatalf("the page took the keyboard: it waits for %d, focused %d", waits, r.e.Focused())
	}
}

func TestTabsAPI(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.install()
	r.visit("https://example.com/")

	var all []map[string]any
	json.Unmarshal(r.call("tabs.query", `[{}]`, 0).Result, &all)
	if len(all) != 1 || all[0]["url"] != "https://example.com/" || all[0]["active"] != true || all[0]["windowId"] != 1.0 || all[0]["status"] != "complete" {
		t.Fatalf("tabs.query: %v", all)
	}
	first := engine.TabID(all[0]["id"].(float64))

	// A tab made in the background stays there; the events say what happened.
	var made map[string]any
	json.Unmarshal(r.call("tabs.create", `[{"url":"https://example.org/","active":false}]`, 0).Result, &made)
	second := engine.TabID(made["id"].(float64))
	if made["active"] != false || made["index"] != 1.0 {
		t.Fatalf("tabs.create: %v", made)
	}
	r.until("tabs.onCreated", func() bool { return len(r.events("tabs.onCreated")) >= 1 })
	r.until("the new tab to load", func() bool {
		for _, e := range r.events("tabs.onUpdated") {
			if strings.Contains(string(e.Args), `"status":"complete"`) && strings.Contains(string(e.Args), "example.org") {
				return true
			}
		}
		return false
	})
	json.Unmarshal(r.call("tabs.query", `[{"active":true,"currentWindow":true}]`, 0).Result, &all)
	if len(all) != 1 || engine.TabID(all[0]["id"].(float64)) != first {
		t.Fatalf("the active tab: %v", all)
	}
	for query, want := range map[string]int{
		`[{"url":"*://*.example.org/*"}]`:                   1,
		`[{"url":["https://example.com/*","*://*.org/*"]}]`: 2,
		`[{"url":"http://*/*"}]`:                            0,
		`[{"title":"*"}]`:                                   2,
		`[{"title":"no such title"}]`:                       0,
	} {
		json.Unmarshal(r.call("tabs.query", query, 0).Result, &all)
		if len(all) != want {
			t.Fatalf("tabs.query %s: %v", query, all)
		}
	}

	// A page inside the extension is named by its path.
	json.Unmarshal(r.call("tabs.create", `[{"url":"popup.html"}]`, 0).Result, &made)
	if made["url"] != "chrome-extension://"+testExtensionID+"/popup.html" {
		t.Fatalf("tabs.create with a path: %v", made)
	}
	third := engine.TabID(made["id"].(float64))

	before := len(r.events("tabs.onActivated"))
	r.call("tabs.update", `[`+itoa(second)+`,{"active":true}]`, 0)
	r.until("tabs.onActivated", func() bool { return len(r.events("tabs.onActivated")) == before+1 })
	r.on(func() {
		if r.a.Tabs.ActiveID() != second {
			t.Fatalf("active is %d, not %d", r.a.Tabs.ActiveID(), second)
		}
	})

	// getCurrent is the tab the caller's page is in, and nothing for a popup.
	var current map[string]any
	json.Unmarshal(r.call("tabs.getCurrent", `[]`, second).Result, &current)
	if engine.TabID(current["id"].(float64)) != second {
		t.Fatalf("tabs.getCurrent: %v", current)
	}
	if a := r.call("tabs.getCurrent", `[]`, 0); len(a.Result) != 0 {
		t.Fatalf("tabs.getCurrent from a popup: %s", a.Result)
	}

	r.call("tabs.remove", `[[`+itoa(second)+`,`+itoa(third)+`]]`, 0)
	r.until("tabs.onRemoved", func() bool { return len(r.events("tabs.onRemoved")) == 2 })
	if a := r.x.Call(testExtensionID, "tabs.get", `[`+itoa(second)+`]`, 0); !strings.Contains(a.Error, "No tab with id") {
		t.Fatalf("tabs.get of a closed tab: %+v", a)
	}
	if a := r.x.Call(testExtensionID, "tabs.move", `[1, {"index": 0}]`, 0); !strings.Contains(a.Error, "not available") {
		t.Fatalf("a function Go doesn't have: %+v", a)
	}

	var w map[string]any
	json.Unmarshal(r.call("windows.getCurrent", `[{"populate":true}]`, 0).Result, &w)
	if w["id"] != 1.0 || w["focused"] != true || len(w["tabs"].([]any)) != 1 {
		t.Fatalf("windows.getCurrent: %v", w)
	}
}

// A sleeping tab is discarded and unloaded to an extension, as in Chrome, and one that wakes is
// loading until its page is there: never complete before.
func TestAnExtensionHearsOfASleepingTab(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.install()
	r.visit("https://example.com/")
	first := r.activeID()
	r.shell(`{"t":"newTab"}`)
	r.waitFor(isTabs(2))
	r.lay(r.activeID())
	before := len(r.events("tabs.onUpdated"))
	heard := func() (changes []string) {
		for _, e := range r.events("tabs.onUpdated")[before:] {
			var args []json.RawMessage
			json.Unmarshal(e.Args, &args)
			if string(args[0]) == itoa(first) {
				changes = append(changes, string(args[1]))
			}
		}
		return changes
	}
	ids := func(query string) (ids []engine.TabID) {
		var all []struct{ ID engine.TabID }
		json.Unmarshal(r.call("tabs.query", query, 0).Result, &all)
		for _, t := range all {
			ids = append(ids, t.ID)
		}
		return ids
	}

	r.shell(`{"t":"sleepTab","id":` + itoa(first) + `}`)
	r.e.Settle()
	var got map[string]any
	json.Unmarshal(r.call("tabs.get", `[`+itoa(first)+`]`, 0).Result, &got)
	if got["discarded"] != true || got["status"] != "unloaded" || got["url"] != "https://example.com/" {
		t.Fatalf("tabs.get of a sleeping tab: %v", got)
	}
	for _, query := range []string{`[{"discarded":true}]`, `[{"status":"unloaded"}]`} {
		if got := ids(query); !slices.Equal(got, []engine.TabID{first}) {
			t.Fatalf("tabs.query %s: %v", query, got)
		}
	}
	if got := ids(`[{"discarded":false}]`); len(got) == 0 || slices.Contains(got, first) {
		t.Fatalf("the tabs awake: %v", got)
	}

	r.call("tabs.update", `[`+itoa(first)+`,{"active":true}]`, 0)
	r.lay(first)
	r.e.Settle()
	for _, loading := range []bool{true, false} {
		r.on(func() { r.a.Tabs.HandleLoadingChanged(first, loading) })
	}
	want := []string{`{"discarded":true,"status":"unloaded"}`, `{"discarded":false,"status":"loading"}`, `{"status":"complete"}`}
	if got := heard(); !slices.Equal(got, want) {
		t.Fatalf("tabs.onUpdated said %v, not %v", got, want)
	}
}

// Each window is one of Go's: the calls find, open, move, size and close them, and the
// events say what happened to each.
// A tab an extension opens is in the first workspace, whichever tab is active: tabs.create
// in the window in front and in one behind, and each tab of a window windows.create opens.
func TestATabAnExtensionOpensIsInTheFirstWorkspace(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "workspaces.json"), []byte(`{"version":2,"workspaces":[{"id":"0a1b2c3d","name":"Work","color":"#5b7fd6"},{"id":"","name":"Main","color":"#3470d0"}]}`), 0o600)
	r := startExtensions(t, dir)
	r.install()
	// Each window's active tab is in Main.
	var w1 engine.WindowID
	r.on(func() {
		w1 = r.a.Tabs.Front()
		r.a.Tabs.CreateIn(w1, "")
		w2, _ := r.a.NewWindow("")
		r.a.Tabs.CreateIn(w2, "")
	})
	var made map[string]any
	var ids []engine.TabID
	json.Unmarshal(r.call("tabs.create", `[{"url":"https://example.org/"}]`, 0).Result, &made)
	ids = append(ids, engine.TabID(made["id"].(float64)))
	json.Unmarshal(r.call("tabs.create", `[{"url":"https://example.net/","windowId":`+itoa(engine.TabID(w1))+`}]`, 0).Result, &made)
	ids = append(ids, engine.TabID(made["id"].(float64)))
	json.Unmarshal(r.call("windows.create", `[{"url":["https://a.test/","https://b.test/"],"populate":true}]`, 0).Result, &made)
	for _, tab := range made["tabs"].([]any) {
		ids = append(ids, engine.TabID(tab.(map[string]any)["id"].(float64)))
	}
	var in []string
	r.on(func() {
		for _, id := range ids {
			tab, _ := r.a.Tabs.Get(id)
			in = append(in, tab.Workspace+"/"+r.x.Workspace(id))
		}
	})
	if len(in) != 4 || strings.Count(strings.Join(in, " "), "0a1b2c3d/0a1b2c3d") != 4 {
		t.Fatalf("the tabs are in %q", in)
	}
}

func TestWindowsAPI(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.install()
	r.visit("https://example.com/")
	var first engine.TabID
	var w1, w2 engine.WindowID
	r.on(func() {
		first, w1 = r.a.Tabs.ActiveID(), r.a.Tabs.Front()
		w2, _ = r.a.NewWindow("https://example.org/")
	})
	r.until("windows.onFocusChanged", func() bool { return len(r.events("windows.onFocusChanged")) > 0 })
	if len(r.events("windows.onCreated")) != 1 {
		t.Fatalf("windows.onCreated: %v", r.events("windows.onCreated"))
	}
	id := func(v any) engine.WindowID { return engine.WindowID(v.(float64)) }

	var all []map[string]any
	json.Unmarshal(r.call("windows.getAll", `[{"populate":true}]`, 0).Result, &all)
	if len(all) != 2 || id(all[0]["id"]) != w1 || all[0]["focused"] != false || all[1]["focused"] != true || len(all[1]["tabs"].([]any)) != 1 {
		t.Fatalf("windows.getAll: %v", all)
	}

	// The current window is the caller's tab's, or for a popup the one in front.
	var w map[string]any
	json.Unmarshal(r.call("windows.getCurrent", `[]`, first).Result, &w)
	if id(w["id"]) != w1 {
		t.Fatalf("windows.getCurrent from a tab in the first window: %v", w)
	}
	var tabs []map[string]any
	json.Unmarshal(r.call("tabs.query", `[{"active":true,"currentWindow":true}]`, 0).Result, &tabs)
	if len(tabs) != 1 || tabs[0]["url"] != "https://example.org/" || id(tabs[0]["windowId"]) != w2 || tabs[0]["index"] != 0.0 {
		t.Fatalf("the active tab in the window in front: %v", tabs)
	}
	json.Unmarshal(r.call("tabs.query", `[{"active":true}]`, 0).Result, &tabs)
	if len(tabs) != 2 {
		t.Fatalf("each window has an active tab: %v", tabs)
	}

	// A tab made in a window behind goes there.
	var made map[string]any
	json.Unmarshal(r.call("tabs.create", `[{"url":"https://example.net/","windowId":`+itoa(engine.TabID(w1))+`}]`, 0).Result, &made)
	if id(made["windowId"]) != w1 || made["index"] != 1.0 {
		t.Fatalf("tabs.create in the first window: %v", made)
	}

	// A size and a state.
	r.call("windows.update", `[`+itoa(engine.TabID(w2))+`,{"left":10,"top":20,"width":800,"height":600}]`, 0)
	r.until("windows.onBoundsChanged", func() bool {
		got, _ := r.a.Window.Get(w2)
		return got.Bounds == engine.Rect{X: 10, Y: 20, W: 800, H: 600}
	})
	if len(r.events("windows.onBoundsChanged")) == 0 {
		t.Fatal("no windows.onBoundsChanged")
	}
	r.call("windows.update", `[`+itoa(engine.TabID(w2))+`,{"state":"maximized"}]`, 0)
	json.Unmarshal(r.call("windows.get", `[`+itoa(engine.TabID(w2))+`]`, 0).Result, &w)
	if w["state"] != "maximized" {
		t.Fatalf("windows.update to maximized: %v", w)
	}
	if a := r.x.Call(testExtensionID, "windows.update", `[`+itoa(engine.TabID(w2))+`,{"state":"minimized","left":0}]`, 0); a.Error == "" {
		t.Fatal("a place went with the minimized state")
	}

	// A tab moved into a window of its own, and that window closed.
	tab := engine.TabID(made["id"].(float64))
	json.Unmarshal(r.call("windows.create", `[{"tabId":`+itoa(tab)+`}]`, 0).Result, &w)
	w3 := id(w["id"])
	if w3 == w1 || w3 == w2 || len(w["tabs"].([]any)) != 1 {
		t.Fatalf("windows.create with a tab: %v", w)
	}
	if d, at := r.events("tabs.onDetached"), r.events("tabs.onAttached"); len(d) != 1 || len(at) != 1 ||
		string(d[0].Args) != `[`+itoa(tab)+`,{"oldPosition":1,"oldWindowId":`+itoa(engine.TabID(w1))+`}]` ||
		string(at[0].Args) != `[`+itoa(tab)+`,{"newPosition":0,"newWindowId":`+itoa(engine.TabID(w3))+`}]` {
		t.Fatalf("the move's events: %v %v", d, at)
	}
	r.call("windows.remove", `[`+itoa(engine.TabID(w3))+`]`, 0)
	r.until("windows.onRemoved", func() bool { return len(r.events("windows.onRemoved")) == 1 })
	r.until("tabs.onRemoved", func() bool { return len(r.events("tabs.onRemoved")) == 1 })
	if a := r.events("tabs.onRemoved")[0]; string(a.Args) != `[`+itoa(tab)+`,{"isWindowClosing":true,"windowId":`+itoa(engine.TabID(w3))+`}]` {
		t.Fatalf("tabs.onRemoved: %s", a.Args)
	}
	if a := r.x.Call(testExtensionID, "windows.get", `[`+itoa(engine.TabID(w3))+`]`, 0); !strings.Contains(a.Error, "No window with id") {
		t.Fatalf("windows.get of a closed window: %+v", a)
	}
}

// An extension that removes a window's last tab sees the window closing, as Chrome has it:
// a window always has a tab.
func TestAnExtensionRemovingTheLastTabClosesTheWindow(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.install()
	var tab engine.TabID
	r.on(func() { tab = r.a.Tabs.ActiveID() })
	r.call("tabs.remove", `[`+itoa(tab)+`]`, 0)
	r.until("tabs.onRemoved", func() bool { return len(r.events("tabs.onRemoved")) == 1 })
	if a := r.events("tabs.onRemoved")[0]; string(a.Args) != `[`+itoa(tab)+`,{"isWindowClosing":true,"windowId":1}]` {
		t.Fatalf("tabs.onRemoved: %s", a.Args)
	}
	r.e.Settle()
	if !r.e.Closed(1) {
		t.Fatal("the window stayed open with no tabs")
	}
}

func itoa(id engine.TabID) string {
	b, _ := json.Marshal(id)
	return string(b)
}

func TestActionAPI(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.install()
	r.visit("https://example.com/")
	var tab engine.TabID
	r.on(func() { tab = r.a.Tabs.ActiveID() })
	button := func() extensions.Button {
		var b extensions.Button
		r.on(func() { b = r.m.Buttons()[0] })
		return b
	}

	r.call("action.setBadgeText", `[{"text":"7"}]`, 0)
	r.call("action.setBadgeBackgroundColor", `[{"color":[255,0,0,255]}]`, 0)
	r.call("action.setTitle", `[{"title":"Seven"}]`, 0)
	if b := button(); b.Badge != "7" || b.BadgeColor != "#ff0000ff" || b.Title != "Seven" {
		t.Fatalf("button: %+v", b)
	}
	if a := r.call("action.getBadgeBackgroundColor", `[{}]`, 0); string(a.Result) != "[255,0,0,255]" {
		t.Fatalf("getBadgeBackgroundColor: %s", a.Result)
	}

	// What is set for one tab shows in that tab only, until it goes to another page.
	r.call("action.setBadgeText", `[{"text":"here","tabId":`+itoa(tab)+`}]`, 0)
	if b := button(); b.Badge != "here" {
		t.Fatalf("button in the tab: %+v", b)
	}
	if a := r.call("action.getBadgeText", `[{}]`, 0); string(a.Result) != `"7"` {
		t.Fatalf("getBadgeText: %s", a.Result)
	}
	r.visit("https://example.org/")
	if b := button(); b.Badge != "7" {
		t.Fatalf("button after leaving the page: %+v", b)
	}

	// A count of blocked requests shows where the tab has no text of its own.
	r.call("action.setBadgeText", `[{"text":null}]`, 0)
	r.show(float64(tab))
	r.x.Settle()
	r.x.FireExtension("blocked", testExtensionID, "3")
	r.until("the count", func() bool { return r.m.Buttons()[0].Badge == "3" })

	r.call("action.disable", `[]`, 0)
	if b := button(); b.Enabled {
		t.Fatalf("a disabled button: %+v", b)
	}
	r.call("action.enable", `[]`, 0)
	r.call("action.setIcon", `[{"icon":"data:image/png;base64,BBBB"}]`, 0)
	if b := button(); !b.Enabled || b.Icon != "data:image/png;base64,BBBB" {
		t.Fatalf("button: %+v", b)
	}
}

// chrome.downloads.download starts a download in the app's own Downloads and answers its id
// at once: the row is there from then, the file goes under the Downloads folder by the
// name asked for, and a playlist's address becomes a stream's MP4 as from anywhere
// (docs/video-streams.md).
func TestAnExtensionDownloads(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	r.install()
	// The list, on the main thread: asked from the test, or from inside until, which is on
	// it already.
	main := false
	rows := func() []downloads.Item {
		if main {
			return r.a.Downloads.List()
		}
		var l []downloads.Item
		r.on(func() { l = r.a.Downloads.List() })
		return l
	}
	row := func(id int) downloads.Item {
		for _, d := range rows() {
			if d.ID == id {
				return d
			}
		}
		return downloads.Item{}
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		r.until(what, func() bool {
			main = true
			defer func() { main = false }()
			return ok()
		})
	}
	var id int
	json.Unmarshal(r.call("downloads.download", `[{"url":"https://example.org/files/report.zip"}]`, 0).Result, &id)
	if id == 0 || row(id).URL != "https://example.org/files/report.zip" {
		t.Fatalf("answered %d, rows %+v", id, rows())
	}
	until("the download", func() bool { return row(id).State == "done" })
	dir := r.a.Downloads.Dir()
	if d := row(id); d.Name != "report.zip" || d.Path != filepath.Join(dir, "report.zip") || len(rows()) != 1 {
		t.Fatalf("%+v of %d rows", d, len(rows()))
	}
	// A name of the extension's own, in a folder under Downloads; taken, it gets a number,
	// or is written over when the extension says so.
	var kept, again, over int
	json.Unmarshal(r.call("downloads.download", `[{"url":"https://example.org/files/a.bin","filename":"kept/notes.txt"}]`, 0).Result, &kept)
	until("the named download", func() bool { return row(kept).State == "done" })
	json.Unmarshal(r.call("downloads.download", `[{"url":"https://example.org/files/b.bin","filename":"kept/notes.txt"}]`, 0).Result, &again)
	until("the same name again", func() bool { return row(again).State == "done" })
	json.Unmarshal(r.call("downloads.download", `[{"url":"https://example.org/files/c.bin","filename":"kept/notes.txt","conflictAction":"overwrite"}]`, 0).Result, &over)
	until("the same name, written over", func() bool { return row(over).State == "done" })
	if a, b, c := row(kept), row(again), row(over); a.Path != filepath.Join(dir, "kept", "notes.txt") || b.Path != filepath.Join(dir, "kept", "notes (1).txt") || c.Path != a.Path || kept == again || again == over {
		t.Fatalf("kept %q, again %q, over %q", a.Path, b.Path, c.Path)
	}
	// A playlist's address is a stream: its row goes by the MP4's name. The mock engine's
	// file is no playlist, and the row says so.
	var film int
	json.Unmarshal(r.call("downloads.download", `[{"url":"https://example.org/watch/film.m3u8","filename":"Films/night.m3u8"}]`, 0).Result, &film)
	until("the stream's row", func() bool { return row(film).State == "failed" })
	if d := row(film); d.Stream != "hls" || d.Name != "night.mp4" || d.Reason != "format" || !d.NoRetry {
		t.Fatalf("%+v", d)
	}
	// What Chrome refuses, in its words: a bad address, a name that leaves the folder.
	for args, want := range map[string]string{
		`[{"url":"notes.txt"}]`:                                        "Invalid URL",
		`[{"url":"file:///etc/passwd"}]`:                               "Invalid URL",
		`[{"url":"javascript:alert(1)"}]`:                              "Invalid URL",
		`[{"url":"https://example.org/a","filename":"../a"}]`:          "Invalid filename",
		`[{"url":"https://example.org/a","filename":"/tmp/a"}]`:        "Invalid filename",
		`[{"url":"https://example.org/a","filename":"a/../../b"}]`:     "Invalid filename",
		`[{"url":"https://example.org/a","filename":""}]`:              "Invalid filename",
		`[{"url":"https://example.org/a","conflictAction":"replace"}]`: "Invalid conflictAction",
		`[{"url":"https://example.org/a","method":"POST","body":"x"}]`: "downloads.download with a method, headers or a body is not available in Project B",
	} {
		if got := r.x.Call(testExtensionID, "downloads.download", args, 0).Error; got != want {
			t.Errorf("%s: %q, want %q", args, got, want)
		}
	}
	before := len(rows())
	if got := r.x.Call(testExtensionID, "downloads.search", `[{}]`, 0).Error; got != "downloads.search is not available in Project B" || len(rows()) != before {
		t.Errorf("downloads.search: %q", got)
	}
}

// An extension from the store is brought up to date at a check, with no prompt and its pin
// kept. A version that asks for more is off until the person allows it: turning it on asks,
// with only what is new, and no leaves it off. The one after that asks for nothing new.
func TestExtensionsFromTheStoreAreKeptUpToDate(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	store := t.TempDir()
	os.MkdirAll(filepath.Join(store, "crx"), 0o755)
	release := func(version string, more ...string) {
		pack(t, filepath.Join(store, "crx", testExtensionID+"_"+version+".crx"), version, more...)
	}
	release("1.0")
	r.on(func() {
		r.e.SetExtensionStore(store)
		r.m.InstallFromStore(testExtensionID, func(engine.InstallResult) {})
	})
	now := func() engine.Extension {
		var e engine.Extension
		r.on(func() { e, _ = r.m.Get(testExtensionID) })
		return e
	}
	r.until("the install", func() bool { return len(r.m.Installed()) == 1 })
	r.on(func() { r.m.Pin(testExtensionID, true) })

	release("1.1")
	r.on(r.e.CheckExtensionUpdates)
	if e := now(); e.Version != "1.1" || !e.Enabled || len(e.Asks) != 0 {
		t.Fatalf("after 1.1: %s, on %v, asks %q", e.Version, e.Enabled, e.Asks)
	}

	release("1.2", "nativeMessaging")
	r.on(r.e.CheckExtensionUpdates)
	if e := now(); e.Version != "1.2" || e.Enabled || len(e.Asks) != 1 || e.Asks[0] != "nativeMessaging" {
		t.Fatalf("after 1.2: %s, on %v, asks %q", e.Version, e.Enabled, e.Asks)
	}
	answered := func(want bool) {
		t.Helper()
		var w []extensions.Waiting
		r.on(func() { w = r.m.Asking() })
		if len(w) != 1 || w[0].Answered != want {
			t.Fatalf("waiting %+v; want one, answered %v", w, want)
		}
	}
	// Escape answers nothing; Keep off does, until a version asks for something else.
	answered(false)
	r.on(func() { r.m.SetEnabled(testExtensionID, true) })
	r.on(r.m.DismissPrompt)
	answered(false)
	// Nor does closing the page it was asked over.
	r.on(func() {
		r.a.Tabs.Open("https://a.example/")
		r.m.SetEnabled(testExtensionID, true)
	})
	r.on(func() { r.a.Tabs.Close(r.a.Tabs.ActiveID()) })
	r.until("the question to go", func() bool { return r.m.Prompt() == nil })
	answered(false)
	for _, yes := range []bool{false, true} {
		var p *extensions.Question
		r.on(func() { r.m.SetEnabled(testExtensionID, true) })
		r.on(func() { p = r.m.Prompt() })
		if p == nil || !p.Update || len(p.Permissions) != 1 || p.Permissions[0] != "nativeMessaging" {
			t.Fatalf("turning it on asked %+v", p)
		}
		r.on(func() { r.m.AnswerPrompt(yes) })
		if e := now(); e.Enabled != yes || (len(e.Asks) == 0) != yes {
			t.Fatalf("answered %v: on %v, asks %q", yes, e.Enabled, e.Asks)
		}
		if !yes {
			answered(true)
			release("1.3", "nativeMessaging", "clipboardRead")
			r.on(r.e.CheckExtensionUpdates)
			answered(false)
			release("1.4", "nativeMessaging")
			r.on(r.e.CheckExtensionUpdates)
			answered(true)
		}
	}

	r.on(func() { r.m.SetEnabled(testExtensionID, false) })
	release("1.5", "nativeMessaging")
	r.on(r.e.CheckExtensionUpdates)
	if e := now(); e.Version != "1.5" || e.Enabled || len(e.Asks) != 0 {
		t.Fatalf("after 1.5, turned off by the person: %s, on %v, asks %q", e.Version, e.Enabled, e.Asks)
	}
	var pinned bool
	r.on(func() { pinned = r.m.Pinned(testExtensionID) })
	if !pinned {
		t.Fatal("the updates lost its pin")
	}
}

// An install a store's page began that fails is told in the shell, by the name its question
// had, until the person has read it; Settings keeps no error of it.
func TestAStorePagesFailedInstallIsTold(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	r.beginInstall()
	r.on(func() { r.m.AnswerPrompt(true) })
	r.e.FireExtension("refuse", testExtensionID, "It couldn't be verified as coming from the store.")
	r.until("the word on it", func() bool { return r.m.Refused() != nil })
	r.on(func() {
		if got := r.m.Refused(); got.Name != "Project B test extension" || got.Why != "It couldn't be verified as coming from the store." {
			t.Errorf("told %+v", got)
		}
		if r.m.View().Error != "" {
			t.Errorf("Settings has the error %q", r.m.View().Error)
		}
		r.m.DismissRefused()
		if r.m.Refused() != nil {
			t.Error("still told after it was read")
		}
	})
}

// The question of an extension the store took down as harmful waits until the person is between
// two things: coming back to the window, or a page that wasn't in front.
func TestAHarmfulExtensionIsAskedAboutAtAGoodMoment(t *testing.T) {
	for what, moment := range map[string]func(r *extRig){
		"back to the window": func(r *extRig) { r.e.Fire(1, 0, "focus", "") },
		"a page opened":      func(r *extRig) { r.on(func() { r.a.Tabs.OpenIn("https://a.test/", true) }) },
		"the tab's next page": func(r *extRig) {
			r.on(func() { r.a.Tabs.Navigate(1, "https://b.test/") })
		},
	} {
		t.Run(what, func(t *testing.T) {
			r := startExtensions(t, t.TempDir())
			defer r.stop()
			r.install()
			r.x.FireExtension("mark", testExtensionID, "malware")
			r.until("the mark", func() bool { return r.m.HasHarmfulToTell() })
			r.on(func() {
				if r.m.Marked() != nil {
					t.Error("asked at once")
				}
				// A search field that puts what is typed in the page's address.
				// Blink shows such a move as a short load.
				tab := r.a.Tabs.Active().ID
				r.a.LoadingChanged(tab, true)
				r.a.NavigationFinished(tab, 1<<40, "https://a.test/?q=typed")
				r.a.LoadingChanged(tab, false)
				if r.m.Marked() != nil {
					t.Error("asked as the page moved within itself")
				}
			})
			moment(r)
			r.until("the question", func() bool { return r.m.Marked() != nil })
		})
	}
}

// tabs.detectLanguage gives the language the app detected, in Chrome's names, whatever it offers
// of it, and forgets it with the page.
func TestAnExtensionLearnsAPagesLanguage(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	r.install()
	var tab engine.TabID
	open := func(u string) {
		r.on(func() { r.a.Tabs.Navigate(1, u); tab = r.a.Tabs.Active().ID })
		r.until("the page", func() bool { t := r.a.Tabs.Active(); return t.URL == u && !t.Loading })
	}
	asked := func(args string) string { return string(r.call("tabs.detectLanguage", args, 0).Result) }
	want := func(lang string) {
		t.Helper()
		var got string
		for deadline := time.Now().Add(5 * time.Second); got != strconv.Quote(lang) && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			got = asked("[" + strconv.FormatInt(int64(tab), 10) + "]")
		}
		if front := asked("[null]"); got != strconv.Quote(lang) || front != got {
			t.Errorf("the language is %s, and the front tab's %s, want %q", got, front, lang)
		}
	}
	open("https://a.test/")
	want("und")
	for declared, lang := range map[string]string{"de": "de", "en": "en", "zh-TW": "zh-TW", "zh": "zh-CN"} {
		open("https://" + strings.ToLower(declared) + ".test/")
		want("und")
		r.on(func() {
			r.e.PageScriptMessage(engine.PageTranslate, engine.FormFrame{Tab: tab, Frame: "top", Document: declared, Origin: "https://a.test", Top: true}, "ready", `{"top":true,"lang":"`+declared+`","sample":""}`)
		})
		want(lang)
	}
	if a := r.x.Call(testExtensionID, "tabs.detectLanguage", "[999]", 0); a.Error != "No tab with id: 999." {
		t.Errorf("of no tab: %q", a.Error)
	}
}
