//go:build extensions

package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// menuRow is an action of a menu sent to a shell.
type menuRow struct {
	ID, Title, Group, Type, Icon, From string
	Enabled, Checked                   bool
	Actions                            []menuRow
}

// extensionRows are the extensions' rows of the menu a right-click on what spec says opens.
func (r *extRig) extensionRows(spec string) (map[string]any, []menuRow) {
	r.t.Helper()
	menu := r.rightClick(spec)
	b, _ := json.Marshal(menu["actions"])
	var rows []menuRow
	json.Unmarshal(b, &rows)
	return menu, slices.DeleteFunc(rows, func(m menuRow) bool { return m.Group != "extension" })
}

// menuWords are rows as a person reads them: a submenu's in brackets, a line as -, * for one that is
// on and ! for one that can't be chosen.
func menuWords(rows []menuRow) string {
	var out []string
	for _, m := range rows {
		s := m.Title
		if m.Type == "separator" {
			s = "-"
		} else if !m.Enabled {
			s += "!"
		}
		if m.Checked {
			s += "*"
		}
		if m.Actions != nil {
			s += "[" + menuWords(m.Actions) + "]"
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

func (r *extRig) refused(name, args, want string) {
	r.t.Helper()
	if a := r.x.Call(testExtensionID, name, args, 0); !strings.Contains(a.Error, want) {
		r.t.Errorf("%s(%s) = %q, want an error with %q", name, args, a.Error, want)
	}
}

func (r *extRig) create(items ...string) {
	r.t.Helper()
	for _, item := range items {
		r.call("contextMenus.create", "["+item+"]", 0)
	}
}

func TestAnExtensionsItemsShowForWhatWasPressed(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	r.install()
	r.visit("https://a.test/")
	r.show(1)
	shown := func(spec, want string) {
		t.Helper()
		if _, rows := r.extensionRows(spec); menuWords(rows) != want {
			t.Errorf("a press on %s shows %q, want %q", spec, menuWords(rows), want)
		}
	}
	shown(`{}`, "")

	// One item is the extension's row itself, for a page when it doesn't say.
	r.create(`{"id":"page","title":"Save && &read"}`)
	shown(`{}`, "Save & read")
	shown(`{"link":"https://b.test/"}`, "")

	r.create(
		`{"id":"words","title":"Look up %s","contexts":["selection"]}`,
		`{"id":"link","title":"Keep link","contexts":["link"],"targetUrlPatterns":["https://*.b.test/*"]}`,
		`{"id":"image","title":"Keep picture","contexts":["image"]}`,
		`{"id":"frame","title":"Keep frame","contexts":["frame"]}`,
		`{"id":"field","title":"Fill","contexts":["editable"]}`,
		`{"id":"here","title":"Only here","contexts":["all"],"documentUrlPatterns":["https://elsewhere.test/*"]}`,
		`{"id":"button","title":"On the button","contexts":["action"]}`,
	)
	shown(`{"selection":"two  words"}`, "Look up two words")
	shown(`{"link":"https://x.b.test/1"}`, "Keep link")
	shown(`{"link":"https://c.test/"}`, "")
	shown(`{"src":"https://a.test/i.png","media":"image"}`, "Keep picture")
	shown(`{"editable":true}`, "Fill")
	shown(`{"subframe":true,"frameUrl":"https://f.test/","frameId":7}`, "Project B test extension[Save & read, Keep frame]")
	shown(`{"selection":"x","subframe":true,"frameUrl":"https://elsewhere.test/a","frameId":7}`, "Project B test extension[Look up x, Keep frame, Only here]")

	// Off, or gone, its items are too; on again they are back.
	r.on(func() { r.m.SetEnabled(testExtensionID, false) })
	shown(`{}`, "")
	r.on(func() { r.m.SetEnabled(testExtensionID, true) })
	shown(`{}`, "Save & read")
	r.call("contextMenus.removeAll", `[]`, 0)
	shown(`{}`, "")
}

func TestAnExtensionsItemsUnderItems(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	r.install()
	r.visit("https://a.test/")
	r.show(1)
	shown := func(want string) {
		t.Helper()
		if _, rows := r.extensionRows(`{}`); menuWords(rows) != want {
			t.Errorf("the menu shows %q, want %q", menuWords(rows), want)
		}
	}
	r.create(
		`{"id":"top","title":"Vault"}`,
		`{"id":"fill","title":"Fill","parentId":"top"}`,
		`{"id":"one","title":"One","parentId":"fill"}`,
		`{"id":"two","title":"Two","parentId":"fill","enabled":false}`,
		`{"id":"line","type":"separator","parentId":"top"}`,
		`{"id":"copy","title":"Copy","parentId":"top"}`,
	)
	// A submenu's own submenu is in it, named.
	shown("Vault[Fill › One, Fill › Two!, -, Copy]")
	r.call("contextMenus.update", `["fill",{"enabled":false}]`, 0)
	shown("Vault[Fill › One!, Fill › Two!, -, Copy]")
	r.call("contextMenus.update", `["copy",{"visible":false}]`, 0)
	r.call("contextMenus.update", `["one",{"parentId":"top","title":"First"}]`, 0)
	shown("Vault[Fill › Two!, -, First]")
	r.refused("contextMenus.update", `["top",{"parentId":"two"}]`, "child")
	r.refused("contextMenus.update", `["top",{"parentId":"line"}]`, "must have type")
	r.call("contextMenus.remove", `["fill"]`, 0)
	r.refused("contextMenus.remove", `["two"]`, "Cannot find menu item with id two")
	r.refused("contextMenus.remove", `[4]`, "Cannot find menu item with id 4")
	shown("Vault[-, First]")

	r.refused("contextMenus.create", `[{"id":"top","title":"Again"}]`, "duplicate id top")
	r.refused("contextMenus.create", `[{"generatedId":1,"title":"No id"}]`, "must pass an id")
	r.refused("contextMenus.create", `[{"id":"x"}]`, "must have a title")
	r.refused("contextMenus.create", `[{"id":"x","title":"X","onclick":{}}]`, "onclick")
	r.refused("contextMenus.create", `[{"id":"x","title":"X","parentId":"none"}]`, "Cannot find menu item with id none")
	r.refused("contextMenus.create", `[{"id":"x","title":"X","documentUrlPatterns":["nonsense"]}]`, "Invalid url pattern 'nonsense'")
	shown("Vault[-, First]")
}

func TestAnExtensionHearsWhichItemWasChosen(t *testing.T) {
	dir := t.TempDir()
	r := startExtensions(t, dir)
	r.install()
	r.visit("https://a.test/")
	r.show(1)
	r.create(
		`{"id":"loud.er","type":"checkbox","title":"Loud","contexts":["all"]}`,
		`{"id":"red","type":"radio","title":"Red","contexts":["all"]}`,
		`{"id":"blue","type":"radio","title":"Blue","contexts":["all"]}`,
	)
	const press = `{"link":"https://b.test/","src":"https://a.test/i.png","media":"image","selection":"hi","frameUrl":"https://f.test/","frameId":7,"subframe":true}`
	pick := func(item, before string) map[string]any {
		t.Helper()
		menu, rows := r.extensionRows(press)
		if menuWords(rows) != "Project B test extension["+before+"]" {
			t.Fatalf("the menu shows %q, want %q", menuWords(rows), before)
		}
		had := len(r.events("contextMenus.onClicked"))
		r.choose(menu, "extension."+testExtensionID+"."+item)
		r.e.Settle()
		all := r.events("contextMenus.onClicked")
		if len(all) != had+1 {
			t.Fatalf("%d events for one choice", len(all)-had)
		}
		var args []map[string]any
		json.Unmarshal(all[had].Args, &args)
		if len(args) != 2 || args[1]["url"] != "https://a.test/" {
			t.Fatalf("told %s", all[had].Args)
		}
		return args[0]
	}
	info := pick("loud.er", "Loud, Red*, Blue")
	for key, want := range map[string]any{
		"menuItemId": "loud.er", "linkUrl": "https://b.test/", "srcUrl": "https://a.test/i.png", "mediaType": "image", "selectionText": "hi",
		"pageUrl": "https://a.test/", "frameUrl": "https://f.test/", "frameId": 7.0, "editable": false, "wasChecked": false, "checked": true,
	} {
		if info[key] != want {
			t.Errorf("%s is %v, want %v", key, info[key], want)
		}
	}
	if info := pick("blue", "Loud*, Red*, Blue"); info["wasChecked"] != false || info["checked"] != true {
		t.Errorf("a radio item: %v", info)
	}
	r.call("contextMenus.update", `["blue",{"checked":false}]`, 0) // One always stays chosen.

	// Kept for the next run, as the extension makes them only once. The mock engine forgets what
	// is installed, and knows one loaded from a folder at once, by an id of its own.
	r.stop()
	const folderID = "kpeidhfcobkhmkkbjopjbingpgceeppm"
	file := filepath.Join(dir, "extension-menus.json")
	kept, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(file, []byte(strings.ReplaceAll(string(kept), testExtensionID, folderID)), 0o600)
	r = startExtensions(t, dir)
	defer r.stop()
	r.x.FireExtension("load", "", testExtension)
	r.until("the folder's extension", func() bool { _, ok := r.m.Get(folderID); return ok })
	r.visit("https://a.test/")
	r.show(1)
	if _, rows := r.extensionRows(press); menuWords(rows) != "Project B test extension[Loud*, Red, Blue*]" {
		t.Errorf("after a restart the menu shows %q", menuWords(rows))
	}
}

// A row says which extension it is from, whatever its title, and one whose background didn't start
// has none.
func TestAnExtensionsRowSaysWhoseItIs(t *testing.T) {
	r := startExtensions(t, t.TempDir())
	defer r.stop()
	r.install()
	r.visit("https://a.test/")
	r.show(1)
	r.create(`{"id":"copy","title":"Copy Link"}`)
	if _, rows := r.extensionRows(`{}`); len(rows) != 1 || rows[0].Title != "Copy Link" || rows[0].From != "Project B test extension" {
		t.Errorf("the rows are %+v", rows)
	}
	r.x.FireExtension("failed", testExtensionID, "1")
	r.e.Settle()
	if _, rows := r.extensionRows(`{}`); len(rows) != 0 {
		t.Errorf("one that didn't start has %+v", rows)
	}
}
