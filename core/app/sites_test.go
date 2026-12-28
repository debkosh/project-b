package app_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"projectb/engine"
	"projectb/mockengine"
)

// prompts waits for the shell to hear n open prompts, and returns them.
func (r *rig) prompts(n int) []any {
	r.t.Helper()
	m := r.waitFor(func(m map[string]any) bool {
		p, ok := m["permissionPrompts"].([]any)
		return m["t"] == "permissionPrompts" && ok && len(p) == n
	})
	return m["permissionPrompts"].([]any)
}

// answers waits for the engine to have n answers, and returns them.
func (r *rig) answers(n int) []mockengine.PermissionAnswer {
	r.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if a := r.e.PermissionAnswers(); len(a) >= n {
			return a
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.t.Fatalf("the engine has %d answers, want %d", len(r.e.PermissionAnswers()), n)
	return nil
}

// A page reads the clipboard only with the keyboard, which a press on the question takes: the
// answer gives it back, and only to a tab still in front.
func TestAnAnswerAboutTheClipboardGivesThePageTheKeyboard(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://notes.test/")
	r.e.Fire(1, 1, "permission", "clipboard-read")
	p := r.prompts(1)[0].(map[string]any)
	r.e.FocusShell(1)
	r.shell(`{"t":"permissionAnswer","id":` + jsonNumber(p["id"]) + `,"choice":"once"}`)
	if a := r.answers(1)[0]; !reflect.DeepEqual(a.Statuses, []engine.PermissionStatus{engine.PermissionGranted}) {
		t.Fatalf("answer %+v", a)
	}
	// No layout has shown the tab here, so the mock keeps the keyboard for it.
	if f := r.e.FocusWaiting(1); f != 1 {
		t.Fatalf("the keyboard goes to tab %d, want the page's", f)
	}
}

func TestAPromptReachesTheShellAndItsAnswerTheEngine(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://meet.test/room")
	r.e.Fire(1, 1, "permission", "camera,microphone")
	p := r.prompts(1)[0].(map[string]any)
	if p["origin"] != "https://meet.test" || !reflect.DeepEqual(p["kinds"], []any{"camera", "microphone"}) || p["once"] != true {
		t.Fatalf("prompt %v", p)
	}
	r.shell(`{"t":"permissionAnswer","id":` + jsonNumber(p["id"]) + `,"choice":"allow"}`)
	r.prompts(0)
	if a := r.answers(1)[0]; !reflect.DeepEqual(a.Statuses, []engine.PermissionStatus{engine.PermissionGranted, engine.PermissionGranted}) {
		t.Fatalf("answer %+v", a)
	}
	// Decided, the next request is answered with no prompt.
	r.e.Fire(1, 1, "permission", "camera")
	if a := r.answers(2)[1]; !reflect.DeepEqual(a.Statuses, []engine.PermissionStatus{engine.PermissionGranted}) {
		t.Fatalf("answer %+v", a)
	}
	open := make(chan int)
	r.e.Post(func() { open <- len(r.a.Sites.Prompts()) })
	if n := <-open; n != 0 {
		t.Fatalf("%d prompts left open", n)
	}
}

func TestAPromptGoesWhenItsTabNavigates(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://meet.test/room")
	r.e.Fire(1, 1, "permission", "notifications")
	r.prompts(1)
	r.visit("https://elsewhere.test/")
	if a := r.answers(1)[0]; !reflect.DeepEqual(a.Statuses, []engine.PermissionStatus{engine.PermissionAsk}) {
		t.Fatalf("answer %+v", a)
	}
	open := make(chan int)
	r.e.Post(func() { open <- len(r.a.Sites.Prompts()) })
	if n := <-open; n != 0 {
		t.Fatalf("%d prompts left open", n)
	}
}

func jsonNumber(v any) string { return strconv.FormatFloat(v.(float64), 'f', -1, 64) }

func TestANotificationShowsOnceItsSiteMayAndItsClickBringsItsTabForward(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://chat.test/room")
	r.e.Fire(1, 1, "notification", "before")
	r.e.Fire(1, 1, "permission", "notifications")
	p := r.prompts(1)[0].(map[string]any)
	r.shell(`{"t":"permissionAnswer","id":` + jsonNumber(p["id"]) + `,"choice":"allow"}`)
	r.answers(1)
	r.e.Fire(1, 1, "notification", "after")
	r.e.Settle()
	if got := r.sys.Notifications(); !reflect.DeepEqual(got, []string{"after"}) {
		t.Fatalf("shown %v, want only the one after Allow", got)
	}
	// Android shows a site's as one, from two.
	if g := r.sys.Notes()[0].Group; g != "https://chat.test" {
		t.Fatalf("its group is %q, want its site", g)
	}
	// Another tab is active when the person clicks it: the page gets its click, and its tab
	// comes forward.
	r.shell(`{"t":"newTab"}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && m["active"] != float64(1) })
	r.sys.Click("after")
	r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && m["active"] == float64(1) })
	if got := r.e.NotificationsClicked(); !reflect.DeepEqual(got, []mockengine.NotificationClick{{ID: "after", Workspaces: []string{""}}}) {
		t.Fatalf("the page heard clicks on %v", got)
	}
}

// A notification can outlast the run that showed it, and a click on it starts the app: the
// engine gets the click, with every workspace it may be from, and what its site closes leaves
// the system.
func TestANotificationOfAnEarlierRunIsClickedAndClosed(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "workspaces.json"), []byte(`{"version":2,"workspaces":[{"id":"","name":"Main","color":"#3470d0"},{"id":"0a1b2c3d","name":"Work","color":"#c2410c"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	r := start(t, dir)
	defer r.stop()
	const id = "p#https://chat.test/#1room"
	r.sys.Click(id)
	r.e.Settle()
	if got := r.e.NotificationsClicked(); !reflect.DeepEqual(got, []mockengine.NotificationClick{{ID: id, Workspaces: []string{"", "0a1b2c3d"}}}) {
		t.Fatalf("the engine got clicks on %v", got)
	}
	r.main(func() { r.a.NotificationClosed(id) })
	if got := r.sys.Removed(); !reflect.DeepEqual(got, []string{id}) {
		t.Fatalf("removed %v", got)
	}
}

// A notification its page closes leaves the system.
func TestANotificationThePageClosesLeavesTheSystem(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://chat.test/room")
	r.e.Fire(1, 1, "permission", "notifications")
	p := r.prompts(1)[0].(map[string]any)
	r.shell(`{"t":"permissionAnswer","id":` + jsonNumber(p["id"]) + `,"choice":"allow"}`)
	r.answers(1)
	r.e.Fire(1, 1, "notification", "n1")
	r.e.Fire(1, 1, "notificationClose", "n1")
	r.e.Settle()
	if got := r.sys.Removed(); !reflect.DeepEqual(got, []string{"n1"}) {
		t.Fatalf("removed %v", got)
	}
}
