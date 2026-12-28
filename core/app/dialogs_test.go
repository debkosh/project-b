package app_test

import (
	"fmt"
	"strings"
	"testing"

	"projectb/engine"
	"projectb/mockengine"
	"projectb/timeline"
)

func (r *rig) dialogs(match func(list []any) bool) []any {
	r.t.Helper()
	m := r.waitFor(func(m map[string]any) bool {
		list, ok := m["dialogs"].([]any)
		return m["t"] == "dialogs" && (ok || m["dialogs"] == nil) && match(list)
	})
	list, _ := m["dialogs"].([]any)
	return list
}

func TestAPageDialogWaitsForTheShellsAnswer(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	r.e.Fire(1, 0, "prompt", "Your name?")
	d := r.dialogs(func(l []any) bool { return len(l) == 1 })[0].(map[string]any)
	if d["kind"] != "prompt" || d["title"] != "mock.test says" || d["message"] != "Your name?" || d["defaultText"] != "mock" || d["ok"] != "OK" || d["cancel"] != "Cancel" {
		t.Fatalf("dialog = %v", d)
	}
	r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%v,"ok":true,"text":"Ada"}`, d["id"]))
	r.dialogs(func(l []any) bool { return len(l) == 0 })
	// A second answer to the same one does nothing.
	r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%v,"ok":false}`, d["id"]))
	r.e.Settle()
	if got := r.e.DialogAnswers(); len(got) != 1 || got[0] != (mockengine.DialogAnswer{ID: 1, OK: true, Text: "Ada"}) {
		t.Fatalf("answers = %v", got)
	}

	r.e.Fire(1, 0, "alert", "Hello")
	a := r.dialogs(func(l []any) bool { return len(l) == 1 })[0].(map[string]any)
	if a["cancel"] != "" {
		t.Fatalf("an alert has only OK: %v", a)
	}
	r.e.Fire(1, 0, "beforeunload", "")
	l := r.dialogs(func(l []any) bool { return len(l) == 2 })
	if b := l[1].(map[string]any); b["title"] != "Leave site?" || b["ok"] != "Leave" {
		t.Fatalf("leave-page = %v", b)
	}

	// The page navigating drops its dialogs, unanswered.
	r.shell(`{"t":"navigate","text":"https://b.test/"}`)
	r.dialogs(func(l []any) bool { return len(l) == 0 })
	r.waitForTab(func(tab map[string]any) bool {
		return tab["url"] == "https://b.test/" && tab["loading"] == false && tab["title"] != ""
	})
	if got := r.e.DialogAnswers(); len(got) != 1 {
		t.Fatalf("dropped dialogs get no answer: %v", got)
	}
}

// A page asking whether to leave has its tab brought to the front, where the shells draw the
// question: a tab closed from behind another only stayed, with nothing said. An alert doesn't.
func TestAPageAskingToLeaveIsShown(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.shell(`{"t":"newTab","text":"https://b.test/"}`)
	r.waitForTab(func(t map[string]any) bool { return t["url"] == "https://b.test/" && t["loading"] == false })
	b := r.activeID()
	active := func() (id engine.TabID) {
		r.e.Post(func() { id = r.a.Tabs.ActiveIn(1) })
		r.e.Settle()
		return id
	}
	r.e.Fire(1, 1, "alert", "Hello")
	r.dialogs(func(l []any) bool { return len(l) == 1 })
	if got := active(); int(got) != int(b) {
		t.Fatalf("after an alert behind it, tab %d is active, want %d", got, b)
	}
	r.e.Fire(1, 1, "beforeunload", "")
	r.dialogs(func(l []any) bool { return len(l) == 2 })
	if got := active(); got != 1 {
		t.Fatalf("tab %d is active, want 1, whose page asks", got)
	}
}

// Several tabs that ask at once ask one after another, oldest first, and the last to stay is
// the one in front.
func TestTabsAskingToLeaveAskOneAfterAnother(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	for _, u := range []string{"https://b.test/", "https://c.test/"} {
		r.shell(`{"t":"newTab","text":"` + u + `"}`)
		r.waitForTab(func(t map[string]any) bool { return t["url"] == u && t["loading"] == false })
	}
	now := r.tabsNow(1)
	front := func(want engine.TabID, when string) {
		t.Helper()
		var got engine.TabID
		r.e.Post(func() { got = r.a.Tabs.ActiveIn(1) })
		r.e.Settle()
		if got != want {
			t.Fatalf("%s, tab %d is active, want %d", when, got, want)
		}
	}
	r.e.Fire(1, now[0].ID, "beforeunload", "")
	r.e.Fire(1, now[1].ID, "beforeunload", "")
	l := r.dialogs(func(l []any) bool { return len(l) == 2 })
	front(now[0].ID, "with two asking")
	r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%v,"ok":false}`, l[0].(map[string]any)["id"]))
	r.dialogs(func(l []any) bool { return len(l) == 1 })
	front(now[1].ID, "the first answered")
	r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%v,"ok":false}`, l[1].(map[string]any)["id"]))
	r.dialogs(func(l []any) bool { return len(l) == 0 })
	front(now[1].ID, "both kept")
}

func TestASiteSignInIsADialogAnsweredWithAPassword(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	r.e.Fire(1, 0, "signin", "Staff only")
	d := r.dialogs(func(l []any) bool { return len(l) == 1 })[0].(map[string]any)
	if d["kind"] != "signin" || d["title"] != "Sign in" || d["message"] != "secure.mock.test asks for a username and password." || d["realm"] != "Staff only" || d["host"] != "secure.mock.test" || d["insecure"] != nil || d["ok"] != "Sign in" {
		t.Fatalf("sign-in = %v", d)
	}
	r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%v,"ok":true,"text":"ada","password":"secret"}`, d["id"]))
	r.dialogs(func(l []any) bool { return len(l) == 0 })
	r.e.Settle()
	if got := r.e.DialogAnswers(); len(got) != 1 || got[0].Text != "ada:secret" || !got[0].OK {
		t.Fatalf("answers = %v", got)
	}
}

// A sign-in's password crosses from the shell to the engine and is written down nowhere:
// not in the timeline, and not in what the shells are sent.
func TestASignInPasswordLeavesNoTrace(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	_, from := timeline.Since(0)

	const password = "pw-7f3a9c-never-logged"
	r.e.Fire(1, 0, "signin", "Staff only")
	d := r.dialogs(func(l []any) bool { return len(l) == 1 })[0].(map[string]any)
	r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%v,"ok":true,"text":"ada","password":%q}`, d["id"], password))
	// A malformed answer, which the shell drops with a warning, carries none of it either.
	r.shell(`{"t":"answerDialog","id":"` + password + `"}`)
	sent := r.dialogs(func(l []any) bool { return len(l) == 0 })
	r.e.Settle()
	if fmt.Sprint(sent) != "[]" {
		t.Fatalf("dialogs = %v", sent)
	}
	entries, _ := timeline.Since(from)
	// The timeline is being kept: the malformed answer's warning is in it.
	if !strings.Contains(fmt.Sprintf("%+v", entries), "bad message") {
		t.Fatalf("the warning should be in the timeline: %+v", entries)
	}
	for _, e := range entries {
		if strings.Contains(fmt.Sprintf("%+v", e), password) {
			t.Fatalf("the timeline holds the password: %+v", e)
		}
	}
}

// Rename Tab asks over the page in front, whichever tab it names, and shows or wakes no other.
func TestRenameTabAsksOverThePageInFrontAndTakesTheAnswer(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.shell(`{"t":"newTab","text":"https://b.test/"}`)
	r.waitForTab(func(tab map[string]any) bool { return tab["id"] == float64(2) && tab["title"] == "Mock b.test" })
	asked := func(tab float64, now string) string {
		t.Helper()
		d := r.dialogs(func(l []any) bool { return len(l) == 1 })[0].(map[string]any)
		if d["kind"] != "prompt" || d["title"] != "Rename tab" || d["tab"] != tab || d["defaultText"] != now || d["ok"] != "Rename" {
			t.Fatalf("dialog = %v", d)
		}
		return fmt.Sprintf("%.0f", d["id"])
	}
	named := func(want string) {
		t.Helper()
		r.e.Settle()
		r.onMain(func() {
			if tab, _ := r.a.Tabs.Get(1); tab.Name != want {
				t.Fatalf("the tab's name is %q, not %q", tab.Name, want)
			}
			if r.a.Tabs.ActiveIn(1) != 2 {
				t.Fatal("renaming a tab behind showed it")
			}
		})
	}
	answer := func(id, name string, ok bool) {
		r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%s,"ok":%v,"text":%q}`, id, ok, name))
		r.dialogs(func(l []any) bool { return len(l) == 0 })
	}
	for _, s := range []struct {
		now, typed string
		ok         bool
		want       string
	}{
		{"Mock a.test", "Mock a.test", true, ""},
		{"Mock a.test", "Rota", true, "Rota"},
		{"Rota", "Else", false, "Rota"},
		{"Rota", "Mock a.test", true, ""},
		{"Mock a.test", "Rota", true, "Rota"},
		{"Rota", "", true, ""},
	} {
		r.shell(`{"t":"askTabName","id":1}`)
		answer(asked(2, s.now), s.typed, s.ok)
		named(s.want)
	}

	// The action asks about the tab in front, and asking of another takes its place.
	r.shell(`{"t":"run","text":"tab.rename"}`)
	asked(2, "Mock b.test")
	r.shell(`{"t":"askTabName","id":1}`)
	r.dialogs(func(l []any) bool { return len(l) == 0 })
	asked(2, "Mock a.test")
	r.shell(`{"t":"closeTab","id":1}`)
	r.dialogs(func(l []any) bool { return len(l) == 0 })
	if got := r.e.DialogAnswers(); len(got) != 0 {
		t.Fatalf("the engine heard %v", got)
	}
}
