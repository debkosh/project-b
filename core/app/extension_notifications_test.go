//go:build extensions

package app_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"projectb/system"
)

// noteRig is an extension that asked to show notifications, and one that didn't.
type noteRig struct {
	*extRig
	id, other string
}

func startNotes(t *testing.T) *noteRig {
	r := &noteRig{extRig: startExtensions(t, t.TempDir())}
	r.id = r.loadAsking("Notes", `["notifications"]`, `[]`)
	r.other = r.loadAsking("Another", `["storage"]`, `[]`)
	return r
}

// ask calls a function for the extension: its result as JSON, or the error.
func (r *noteRig) ask(name, args string) string {
	r.t.Helper()
	a := r.x.Call(r.id, "notifications."+name, args, 0)
	if a.Error != "" {
		return "error: " + a.Error
	}
	return string(a.Result)
}

func (r *noteRig) last() system.Notification {
	r.t.Helper()
	notes := r.sys.Notes()
	if len(notes) == 0 {
		r.t.Fatal("nothing shown")
	}
	return notes[len(notes)-1]
}

const basic = `{"type":"basic","iconUrl":"i.png","title":"Saved","message":"One more"}`

func TestAnExtensionShowsItsNotificationsUnderItsName(t *testing.T) {
	r := startNotes(t)
	defer r.stop()
	if got := r.ask("create", `["a",{"type":"basic","iconUrl":"i.png","title":"Saved","message":"One more","contextMessage":"In work","buttons":[{"title":"Open"},{"title":"Undo"},{"title":"Third"}]}]`); got != `"a"` {
		t.Fatalf("create = %s", got)
	}
	n := r.last()
	if n.Title != "Saved" || n.Subtitle != "Notes" || n.Body != "One more\nIn work" || !n.Closes {
		t.Errorf("shown as %+v", n)
	}
	if want := []system.NoteAction{{ID: "0", Label: "Open"}, {ID: "1", Label: "Undo"}}; !slices.Equal(n.Actions, want) {
		t.Errorf("its buttons are %+v, want %+v", n.Actions, want)
	}
	// With no id it gets one, each another.
	one, two := r.ask("create", `[null,`+basic+`]`), r.ask("create", `[null,`+basic+`]`)
	if len(one) < 12 || one == two || strings.HasPrefix(one, "error") {
		t.Errorf("ids made for it: %s and %s", one, two)
	}
	var all map[string]bool
	json.Unmarshal([]byte(r.ask("getAll", `[]`)), &all)
	if len(all) != 3 || !all["a"] {
		t.Errorf("getAll = %v", all)
	}
}

func TestAListAndAProgressAreInTheWords(t *testing.T) {
	r := startNotes(t)
	defer r.stop()
	r.ask("create", `["l",{"type":"list","iconUrl":"i","title":"Two new","message":"m","items":[{"title":"Ann","message":"Hello"},{"title":"Bo","message":"Bye"}]}]`)
	if n := r.last(); n.Body != "Ann - Hello\nBo - Bye" {
		t.Errorf("a list is %q", n.Body)
	}
	r.ask("create", `["p",{"type":"progress","iconUrl":"i","title":"Copying","message":"3 files","progress":10}]`)
	if got := r.ask("update", `["p",{"progress":60}]`); got != "true" {
		t.Errorf("update = %s", got)
	}
	if n := r.last(); n.Title != "60% - Copying" || n.Body != "3 files" {
		t.Errorf("updated, it is %q %q", n.Title, n.Body)
	}
	shown := len(r.sys.Notes())
	if got := r.ask("update", `["none",{"title":"x"}]`); got != "false" || len(r.sys.Notes()) != shown {
		t.Errorf("an update of one not shown = %s", got)
	}
}

func TestWhatChromeRefusesOfANotificationIsRefused(t *testing.T) {
	r := startNotes(t)
	defer r.stop()
	r.ask("create", `["a",`+basic+`]`)
	shown := len(r.sys.Notes())
	with := func(more string) string { return `["b",` + strings.TrimSuffix(basic, "}") + "," + more + "}]" }
	for args, want := range map[string]string{
		`["b",{"type":"basic","title":"t","message":"m"}]`:                                 "required properties",
		with(`"priority":-1`):                                                              "Low-priority",
		with(`"progress":5`):                                                               "non-progress",
		with(`"imageUrl":"x"`):                                                             "type != image",
		with(`"items":[{"title":"a","message":"b"}]`):                                      "type != list",
		`["b",{"type":"list","iconUrl":"i","title":"t","message":"m"}]`:                    "type != list",
		`["b",{"type":"progress","iconUrl":"i","title":"t","message":"m","progress":101}]`: "0 to 100",
		`["` + strings.Repeat("x", 501) + `",` + basic + `]`:                               "500 characters",
	} {
		if got := r.ask("create", args); !strings.Contains(got, want) {
			t.Errorf("create(%.80s) = %s, want an error with %q", args, got, want)
		}
	}
	if got := r.ask("update", `["a",{"progress":5}]`); !strings.Contains(got, "non-progress") {
		t.Errorf("a progress on a basic one: %s", got)
	}
	if n := len(r.sys.Notes()); n != shown {
		t.Errorf("%d were shown all the same", n-shown)
	}
}

func TestAPressOnAnExtensionsNotificationReachesItAlone(t *testing.T) {
	r := startNotes(t)
	defer r.stop()
	r.ask("create", `["a:1",`+strings.TrimSuffix(basic, "}")+`,"buttons":[{"title":"Open"}]}]`)
	id := r.last().ID
	r.sys.Click(id)
	r.sys.ClickAction(id, "0")
	r.sys.ClickAction(id, system.NoteClosed)
	r.e.Settle()
	var got []string
	for _, e := range r.x.ExtensionState().Events {
		if strings.HasPrefix(e.Name, "notifications.") {
			if e.Extension != r.id {
				t.Errorf("%s went to another extension", e.Name)
			}
			got = append(got, strings.TrimPrefix(e.Name, "notifications.")+string(e.Args))
		}
	}
	if want := []string{`onClicked["a:1"]`, `onButtonClicked["a:1",0]`, `onClosed["a:1",true]`}; !slices.Equal(got, want) {
		t.Errorf("it heard %q, want %q", got, want)
	}
	if got := r.ask("getAll", `[]`); got != "{}" {
		t.Errorf("closed, it is still listed: %s", got)
	}
}

func TestClearTakesANotificationOffTheSystem(t *testing.T) {
	r := startNotes(t)
	defer r.stop()
	r.ask("create", `["a",`+basic+`]`)
	id := r.last().ID
	if got := r.ask("clear", `["a"]`); got != "true" || !slices.Contains(r.sys.Removed(), id) {
		t.Errorf("clear = %s, removed %q", got, r.sys.Removed())
	}
	if got := r.ask("clear", `["a"]`); got != "false" {
		t.Errorf("cleared twice = %s", got)
	}
}

func TestAnExtensionsNotificationsCanBeTurnedOff(t *testing.T) {
	r := startNotes(t)
	defer r.stop()
	r.openSettings()
	state := func(id string) string {
		s := ""
		r.on(func() {
			for _, row := range r.m.View().Installed {
				if row.ID == id {
					s = row.Notifications
				}
			}
		})
		return s
	}
	if state(r.id) != "on" || state(r.other) != "" {
		t.Fatalf("added, they are %q and %q", state(r.id), state(r.other))
	}
	set := func(on string) {
		for _, id := range []string{r.id, r.other} {
			r.settings(`{"t":"extensionSetNotifications","extension":"` + id + `","on":` + on + `}`)
		}
		r.e.Settle()
	}
	r.ask("create", `["a",`+basic+`]`)
	id, shown := r.last().ID, len(r.sys.Notes())
	set("false")
	if state(r.id) != "off" || state(r.other) != "" {
		t.Errorf("turned off, they are %q and %q", state(r.id), state(r.other))
	}
	if !slices.Contains(r.sys.Removed(), id) {
		t.Error("the one it showed stayed")
	}
	if got := r.ask("create", `["b",`+basic+`]`); !strings.HasPrefix(got, "error") || len(r.sys.Notes()) != shown {
		t.Errorf("off, create = %s, with %d shown", got, len(r.sys.Notes())-shown)
	}
	if got := r.ask("getPermissionLevel", `[]`); got != `"denied"` {
		t.Errorf("off, its level is %s", got)
	}
	r.sys.Click(id)
	set("true")
	if got := r.ask("create", `["b",`+basic+`]`); got != `"b"` {
		t.Errorf("on again, create = %s", got)
	}
	var heard []string
	for _, e := range r.x.ExtensionState().Events {
		if strings.HasPrefix(e.Name, "notifications.") {
			heard = append(heard, e.Name+string(e.Args))
		}
	}
	if want := []string{`notifications.onPermissionLevelChanged["denied"]`, `notifications.onPermissionLevelChanged["granted"]`}; !slices.Equal(heard, want) {
		t.Errorf("it heard %q, want %q", heard, want)
	}
	r.on(func() { r.m.SetEnabled(r.id, false) })
	r.e.Settle()
	if !slices.Contains(r.sys.Removed(), r.last().ID) {
		t.Error("the extension is off, and its notification stayed")
	}
}
