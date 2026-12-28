package app_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"projectb/app"
	"projectb/engine"
	"projectb/profiles"
	"projectb/relaunch"
	"projectb/update"
)

// leaveRig is a rig whose tabs a test gives unsaved work.
type leaveRig struct{ *rig }

func (r leaveRig) on(f func()) {
	done := make(chan struct{})
	r.e.Post(func() { f(); close(done) })
	<-done
}

// open opens n tabs more, at https://p<i>.test/, and returns every tab.
func (r leaveRig) open(n int) (ids []engine.TabID) {
	r.visit("https://p0.test/")
	for i := 1; i <= n; i++ {
		r.shell(fmt.Sprintf(`{"t":"newTab","text":"https://p%d.test/"}`, i))
		r.waitForTab(func(t map[string]any) bool {
			return t["url"] == fmt.Sprintf("https://p%d.test/", i) && t["loading"] == false && t["title"] != ""
		})
	}
	r.on(func() { ids = r.a.Tabs.IDsIn(1) })
	return ids
}

func (r leaveRig) unsaved(how string, ids ...engine.TabID) {
	for _, id := range ids {
		r.e.Fire(1, id, "unsaved", how)
	}
	r.e.Settle()
}

// question waits for window 1's question.
func (r leaveRig) question() map[string]any {
	r.t.Helper()
	return r.waitFor(func(m map[string]any) bool { return m["t"] == "leaving" && m["leaving"] != nil })["leaving"].(map[string]any)
}

func (r leaveRig) answer(q map[string]any, leave bool) {
	r.shell(fmt.Sprintf(`{"t":"answerLeaving","id":%v,"leave":%v}`, q["id"], leave))
	r.e.Settle()
}

func (r leaveRig) tabs() (n int) {
	r.on(func() { n = len(r.a.Tabs.IDsIn(1)) })
	return
}

func names(q map[string]any, list int) (out []string) {
	for _, i := range q["lists"].([]any)[list].(map[string]any)["items"].([]any) {
		m := i.(map[string]any)
		out = append(out, m["name"].(string)+"|"+m["note"].(string))
	}
	return
}

// With nothing to lose, closing is at once: a quit, however it comes.
func TestNothingToLoseQuitsAtOnce(t *testing.T) {
	for name, quit := range map[string]func(r leaveRig){
		"Cmd+Q":            func(r leaveRig) { r.shell(`{"t":"run","text":"app.quit"}`) },
		"the Dock":         func(r leaveRig) { r.e.Post(func() { r.a.QuitAsked(false) }) },
		"the close button": func(r leaveRig) { r.e.Post(func() { r.a.WindowCloseAsked(1) }) },
		"the shell's own":  func(r leaveRig) { r.shell(`{"t":"window","text":"close"}`) },
		"Close Window":     func(r leaveRig) { r.shell(`{"t":"run","text":"window.close"}`) },
	} {
		t.Run(name, func(t *testing.T) {
			r := leaveRig{start(t, t.TempDir())}
			r.open(1)
			quit(r)
			r.e.Settle()
			if !r.e.Quit() {
				t.Fatal("the app goes on")
			}
		})
	}
}

// A quit with unsaved pages asks once, however it comes: Stay leaves everything as it was
// and shows the first page named; the other answer quits, and no page is asked again.
func TestUnsavedPagesAskOnceBeforeAQuit(t *testing.T) {
	for name, quit := range map[string]func(r leaveRig){
		"Cmd+Q":            func(r leaveRig) { r.shell(`{"t":"run","text":"app.quit"}`) },
		"the Dock":         func(r leaveRig) { r.e.Post(func() { r.a.QuitAsked(false) }) },
		"the close button": func(r leaveRig) { r.e.Post(func() { r.a.WindowCloseAsked(1) }) },
	} {
		t.Run(name, func(t *testing.T) {
			r := leaveRig{start(t, t.TempDir())}
			ids := r.open(5)
			r.unsaved("yes", ids[1:]...)
			quit(r)
			q := r.question()
			if q["title"] != "Quit Project B?" || q["stay"] != "Stay" || q["leave"] != "Quit" {
				t.Fatalf("the question: %v", q)
			}
			l := q["lists"].([]any)[0].(map[string]any)
			if l["line"] != "Changes on these pages may not be saved:" || l["more"] != "and 2 more" || len(l["items"].([]any)) != 3 {
				t.Fatalf("the pages: %v", l)
			}
			// Again, with the question up, is nothing.
			quit(r)
			r.e.Settle()
			if r.e.Quit() || r.tabs() != 6 {
				t.Fatal("it went before the answer")
			}
			r.answer(q, false)
			var active engine.TabID
			r.on(func() { active = r.a.Tabs.ActiveIn(1) })
			if r.e.Quit() || r.tabs() != 6 || active != ids[1] {
				t.Fatalf("after Stay: quit %v, %d tabs, tab %d shown, want %d", r.e.Quit(), r.tabs(), active, ids[1])
			}
			quit(r)
			again := r.question()
			// An answer to the question before is none to this one.
			r.answer(q, true)
			if r.e.Quit() {
				t.Fatal("an old answer quit the app")
			}
			r.answer(again, true)
			if !r.e.Quit() {
				t.Fatal("the app goes on after Quit")
			}
		})
	}
}

// A page that never answers holds a quit up for two seconds at most, and what the others
// said is asked about.
func TestASilentPageCannotHoldAQuit(t *testing.T) {
	r := leaveRig{start(t, t.TempDir())}
	ids := r.open(1)
	r.unsaved("silent", ids...)
	from := time.Now()
	r.shell(`{"t":"run","text":"app.quit"}`)
	for !r.e.Quit() {
		if time.Since(from) > 4*time.Second {
			t.Fatal("the app never quit")
		}
		time.Sleep(10 * time.Millisecond)
	}

	r = leaveRig{start(t, t.TempDir())}
	ids = r.open(1)
	r.unsaved("silent", ids[0])
	r.unsaved("yes", ids[1])
	r.shell(`{"t":"run","text":"app.quit"}`)
	if got := names(r.question(), 0); len(got) != 1 {
		t.Fatalf("named: %v", got)
	}
}

// One of two windows closing asks about its own pages alone, and the app goes on.
func TestAWindowAsksAboutItsOwnPages(t *testing.T) {
	r := leaveRig{start(t, t.TempDir())}
	defer r.stop()
	ids := r.open(1)
	r.openSecondWindow()
	r.e.Post(func() { r.a.WindowCloseAsked(2) })
	r.e.Settle()
	if w := r.e.Windows(); !slices.Equal(w, []engine.WindowID{1}) {
		t.Fatalf("windows after closing one with nothing to lose: %v", w)
	}
	r.e.Fire(1, 0, "key", "newWindow")
	r.e.Settle()
	r.unsaved("yes", ids[0])
	r.e.Post(func() { r.a.WindowCloseAsked(1) })
	q := r.question()
	if q["title"] != "Close this window?" || q["leave"] != "Close window" || q["lists"].([]any)[0].(map[string]any)["line"] != "Changes on this page may not be saved:" {
		t.Fatalf("the question: %v", q)
	}
	r.answer(q, true)
	if w := r.e.Windows(); slices.Contains(w, 1) || len(w) != 1 || r.e.Quit() {
		t.Fatalf("windows after Close window: %v, quit %v", w, r.e.Quit())
	}
}

// A tab, and a folder of pins with its open tabs, asks before it goes to another workspace,
// where its pages open again and lose what they hold. Stay leaves all of it as it was; between
// workspaces that share their storage nothing is lost, and nothing asked.
func TestGoingToAnotherWorkspaceAsksFirst(t *testing.T) {
	r := leaveRig{start(t, t.TempDir())}
	defer r.stop()
	ids := r.open(3)
	var work, same, folder string
	r.on(func() {
		w, err := r.a.Workspaces.Create("Work on a longer garden, and its wall", "#5b7fd6")
		s, _ := r.a.Workspaces.Create("Same", "#5b7fd6")
		if err != nil || r.a.Workspaces.Share(s.ID, "") != nil {
			t.Error("no workspaces")
		}
		work, same = w.ID, s.ID
	})
	r.shell(fmt.Sprintf(`{"t":"pinTab","id":%d}`, ids[1]))
	r.e.Settle()
	r.on(func() {
		x, _ := r.a.Tabs.Get(ids[1])
		f, _ := r.a.Pins.Wrap(x.Pin, "Trip")
		folder = f.ID
	})
	r.shell(fmt.Sprintf(`{"t":"pinTab","id":%d,"folder":"%s"}`, ids[2], folder))
	r.e.Settle()
	where := func() (all string) {
		r.on(func() {
			for _, x := range r.a.Tabs.AllIn(1) {
				all += fmt.Sprintf("%d %s %q %v, ", x.ID, x.URL, x.Workspace, x.Pin != "")
			}
			for _, p := range r.a.Pins.List() {
				all += fmt.Sprintf("%s %q, ", p.Title, p.Workspace)
			}
		})
		return
	}
	r.unsaved("yes", ids[0], ids[1], ids[2])
	before := where()
	tab := fmt.Sprintf(`{"t":"tabToWorkspace","id":%d,"workspace":"%s"}`, ids[0], work)
	pins := `{"t":"movePin","pin":"` + folder + `","workspace":"` + work + `"}`

	r.shell(tab)
	q := r.question()
	if q["title"] != "Reopen in Work on a longer garden…?" || q["stay"] != "Stay" || q["leave"] != "Reopen" || len(names(q, 0)) != 1 {
		t.Fatalf("a tab's question: %v", q)
	}
	r.answer(q, false)
	if now := where(); now != before {
		t.Fatalf("after Stay:\n%s\nbefore:\n%s", now, before)
	}
	r.shell(pins)
	q = r.question()
	if q["title"] != "Move to Work on a longer garden…?" || q["leave"] != "Move" || len(names(q, 0)) != 2 {
		t.Fatalf("a folder's question: %v", q)
	}
	r.answer(q, false)
	if now := where(); now != before {
		t.Fatalf("a folder after Stay:\n%s\nbefore:\n%s", now, before)
	}

	in := func(workspace string) (tabs, pins int) {
		r.on(func() {
			for _, x := range r.a.Tabs.AllIn(1) {
				if x.Workspace == workspace {
					tabs++
				}
			}
			for _, p := range r.a.Pins.List() {
				if p.Workspace == workspace {
					pins++
				}
			}
		})
		return
	}
	r.shell(`{"t":"movePin","pin":"` + folder + `","workspace":"` + same + `"}`)
	r.e.Settle()
	if n, p := in(same); n != 2 || p != 3 {
		t.Fatalf("to one that shares its storage: %d tabs, %d pins at once", n, p)
	}
	r.shell(pins)
	r.answer(r.question(), true)
	if n, p := in(work); n != 2 || p != 3 {
		t.Fatalf("after Move: %d tabs, %d pins", n, p)
	}
	r.shell(tab)
	r.answer(r.question(), true)
	if n, _ := in(work); n != 3 {
		t.Fatalf("after Reopen: %d tabs", n)
	}
}

// Closing a group and Close Other Tabs ask once for all their tabs. A phone's group asks
// either way.
func TestTabsClosingTogetherAskOnce(t *testing.T) {
	r := leaveRig{start(t, t.TempDir())}
	defer r.stop()
	ids := r.open(4)
	r.unsaved("yes", ids[1], ids[2])
	r.shell(fmt.Sprintf(`{"t":"closeTabs","ids":[%d,%d,%d]}`, ids[1], ids[2], ids[3]))
	q := r.question()
	if q["title"] != "Close 3 tabs?" || q["leave"] != "Close tabs" || len(names(q, 0)) != 2 || r.tabs() != 5 {
		t.Fatalf("the question: %v, %d tabs", q, r.tabs())
	}
	r.answer(q, true)
	if r.tabs() != 2 {
		t.Fatalf("%d tabs after Close tabs", r.tabs())
	}

	group := func(n int) (id string) {
		r.on(func() {
			first := r.a.Tabs.Create(1)
			for range n - 1 {
				r.a.Tabs.CreateWith(first, "https://g.test/", false)
			}
			tab, _ := r.a.Tabs.Get(first)
			id = tab.Group
		})
		return
	}
	r.shell(`{"t":"closeGroup","group":"` + group(2) + `"}`)
	r.e.Settle()
	if r.tabs() != 2 {
		t.Fatalf("%d tabs: a group with nothing to lose didn't close at once", r.tabs())
	}
	r.shell(`{"t":"closeGroup","ask":true,"group":"` + group(2) + `"}`)
	q = r.question()
	if q["title"] != "Close 2 tabs?" || q["stay"] != "Cancel" || len(q["lists"].([]any)) != 0 {
		t.Fatalf("a phone's question: %v", q)
	}
	r.answer(q, false)
	if r.tabs() != 4 {
		t.Fatalf("%d tabs after Cancel", r.tabs())
	}
	// A phone's window is never without a tab: with its last group a new tab opens first, and
	// not before the answer.
	var last string
	r.on(func() {
		all := r.a.Tabs.IDsIn(1)
		tab, _ := r.a.Tabs.Get(all[3])
		last = tab.Group
		r.a.Tabs.Close(all[0])
		r.a.Tabs.Close(all[1])
	})
	r.shell(`{"t":"closeGroup","ask":true,"spare":"","group":"` + last + `"}`)
	q = r.question()
	if r.tabs() != 2 {
		t.Fatalf("%d tabs before the answer", r.tabs())
	}
	r.answer(q, true)
	if r.tabs() != 1 || r.e.Quit() {
		t.Fatalf("%d tabs after the last group closed, quit %v", r.tabs(), r.e.Quit())
	}
}

// A download not done is asked about when the app would end, and not when tabs close.
func TestADownloadIsAskedAboutAtAQuit(t *testing.T) {
	r := leaveRig{start(t, t.TempDir())}
	ids := r.open(1)
	r.e.Fire(1, 0, "downloadsStall", "")
	r.e.Fire(1, 0, "download", "https://p1.test/big.zip")
	r.e.Settle()
	r.e.Fire(1, 0, "downloadsStall", "")
	r.e.Settle()
	r.shell(fmt.Sprintf(`{"t":"closeTabs","ids":[%d]}`, ids[0]))
	r.e.Settle()
	if r.tabs() != 1 {
		t.Fatal("closing a tab asked about a download")
	}
	r.shell(`{"t":"run","text":"app.quit"}`)
	q := r.question()
	l := q["lists"].([]any)[0].(map[string]any)
	if l["kind"] != "downloads" || l["line"] != "This download will stop:" || len(l["items"].([]any)) != 1 {
		t.Fatalf("the question: %v", q)
	}
	r.answer(q, true)
	if !r.e.Quit() {
		t.Fatal("the app goes on after Quit")
	}
}

// A Mac's logout asks about unsaved pages, naming the downloads too, and never about a
// download alone. Stay refuses the logout and Quit doesn't. With a question up already, the
// logout's takes its place.
func TestALogoutAsksAboutUnsavedPagesOnly(t *testing.T) {
	logout := func(r leaveRig) { r.e.Post(func() { r.a.QuitAsked(true) }) }
	download := func(r leaveRig) {
		r.e.Fire(1, 0, "downloadsStall", "")
		r.e.Fire(1, 0, "download", "https://p1.test/big.zip")
		r.e.Settle()
	}
	r := leaveRig{start(t, t.TempDir())}
	r.open(1)
	download(r)
	logout(r)
	r.e.Settle()
	if !r.e.Quit() || r.e.Refused() != 0 {
		t.Fatalf("a download alone: quit %v, refused %d", r.e.Quit(), r.e.Refused())
	}

	r = leaveRig{start(t, t.TempDir())}
	ids := r.open(1)
	r.unsaved("yes", ids[0])
	download(r)
	logout(r)
	q := r.question()
	if len(q["lists"].([]any)) != 2 {
		t.Fatalf("the question: %v", q)
	}
	if r.e.Refused() != 0 {
		t.Fatal("refused before the answer")
	}
	r.answer(q, false)
	if r.e.Quit() || r.e.Refused() != 1 {
		t.Fatalf("after Stay: quit %v, refused %d", r.e.Quit(), r.e.Refused())
	}
	// Cmd+Q's question is up as the logout comes.
	r.shell(`{"t":"run","text":"app.quit"}`)
	r.answer(r.question(), false)
	r.shell(`{"t":"run","text":"app.quit"}`)
	old := r.question()
	logout(r)
	q = r.question()
	if q["id"] == old["id"] || r.e.Refused() != 1 {
		t.Fatalf("with a question up: %v after %v, refused %d", q["id"], old["id"], r.e.Refused())
	}
	r.answer(old, true)
	if r.e.Quit() {
		t.Fatal("the answer to the question before quit the app")
	}
	r.answer(q, true)
	if !r.e.Quit() || r.e.Refused() != 1 {
		t.Fatalf("after Quit: quit %v, refused %d", r.e.Quit(), r.e.Refused())
	}
}

// One that finished has nothing to stop.
func TestAFinishedDownloadIsNotAskedAbout(t *testing.T) {
	r := leaveRig{start(t, t.TempDir())}
	r.open(1)
	r.e.Fire(1, 0, "download", "https://p1.test/small.zip")
	r.e.Settle()
	state := ""
	for until := time.Now().Add(10 * time.Second); state != "done" && time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		r.on(func() {
			if l := r.a.Downloads.List(); len(l) == 1 {
				state = l[0].State
			}
		})
	}
	if state != "done" {
		t.Fatalf("the download is %q", state)
	}
	r.shell(`{"t":"run","text":"app.quit"}`)
	r.e.Settle()
	if !r.e.Quit() {
		t.Fatal("a finished download held the quit")
	}
}

// Before an update relaunches every profile's copy, what the others would lose is counted
// under their names.
func TestAnotherProfilesPagesAreCounted(t *testing.T) {
	dir := t.TempDir()
	r := leaveRig{startWith(t, app.Config{ProfileDir: dir, Profiles: profiles.New(t.TempDir()), Update: update.Config{StateDir: dir + "/updates"},
		OtherCopies: func() []relaunch.Loss { return []relaunch.Loss{{Name: "Work", Pages: 2, Downloads: 1}} }})}
	defer r.stop()
	r.open(0)
	ran := false
	r.on(func() { r.a.AskUpdate(func() { ran = true }) })
	q := r.question()
	lists := q["lists"].([]any)
	other := func(i int) any {
		return lists[i].(map[string]any)["others"].([]any)[0].(map[string]any)["name"]
	}
	if q["title"] != "Relaunch Project B?" || q["leave"] != "Relaunch" || len(lists) != 2 || other(0) != "2 pages in Work" || other(1) != "1 download in Work" {
		t.Fatalf("the question: %v", q)
	}
	r.answer(q, true)
	if r.on(func() {}); !ran {
		t.Fatal("Relaunch didn't")
	}
}

// Another copy asking hears what a quit here would lose, and nobody is asked.
func TestLossIsCountedForAnotherCopy(t *testing.T) {
	r := leaveRig{start(t, t.TempDir())}
	defer r.stop()
	ids := r.open(2)
	r.unsaved("yes", ids[0], ids[2])
	if l := r.a.Loss(); l.Pages != 2 || l.Downloads != 0 {
		t.Fatalf("the loss: %+v", l)
	}
}

// A link from another app opens under the question, which keeps the keyboard: a key pressed
// then went to the page behind it.
func TestALinkFromOutsideLeavesTheKeyboardToTheQuestion(t *testing.T) {
	r := leaveRig{start(t, t.TempDir())}
	defer r.stop()
	ids := r.open(1)
	r.unsaved("yes", ids[0])
	r.on(func() { r.a.QuitAsked(false) })
	q := r.question()
	r.on(func() { r.a.Handover([]string{"https://outside.test/"}) })
	r.waitForTab(func(t map[string]any) bool { return t["url"] == "https://outside.test/" && t["loading"] == false })
	var outside engine.TabID
	r.on(func() { outside = r.a.Tabs.ActiveIn(1) })
	if slices.Contains(ids, outside) {
		t.Fatal("the link's tab isn't shown")
	}
	focus := func() { r.shell(fmt.Sprintf(`{"t":"focusTab","id":%d}`, outside)); r.e.Settle() }
	focus()
	if r.e.Focused() == outside || r.e.FocusWaiting(1) == outside {
		t.Fatal("its page took the keyboard from the question")
	}
	r.answer(q, false)
	r.shell(fmt.Sprintf(`{"t":"activateTab","id":%d}`, outside))
	focus()
	if r.e.Focused() != outside && r.e.FocusWaiting(1) != outside {
		t.Fatal("answered, the page can't have it")
	}
}

// Settings' Delete… hears which of the workspace's pages have unsaved work.
func TestDeletingAWorkspaceNamesItsUnsavedPages(t *testing.T) {
	r := leaveRig{start(t, t.TempDir())}
	defer r.stop()
	ids := r.open(1)
	r.unsaved("yes", ids[1])
	page, _ := r.openSettings()
	r.settings(`{"t":"askWorkspace","id":""}`)
	m := r.waitOn(page, func(m map[string]any) bool { return m["t"] == "workspaceLoss" })["workspaceLoss"].(map[string]any)
	if m["id"] != "" || len(names(m, 0)) != 1 {
		t.Fatalf("the loss: %v", m)
	}
}

// Typed by name, both take the way the menus do: a move of a page that would lose something asks
// first, and Reopen Closed Tab brings the tab back.
func TestActionsTypedByNameAskAndReopen(t *testing.T) {
	r := leaveRig{start(t, t.TempDir())}
	defer r.stop()
	ids := r.open(1)
	var work string
	r.on(func() {
		w, err := r.a.Workspaces.Create("Work", "#5b7fd6")
		if err != nil {
			t.Error(err)
		}
		work = w.ID
	})
	choose := func(text, title string) {
		t.Helper()
		r.shell(`{"t":"suggest","id":9,"kinds":["search","action"],"text":"` + text + `"}`)
		row := r.waitFor(func(m map[string]any) bool { return m["t"] == "suggestions" })["items"].([]any)[0].(map[string]any)
		if row["title"] != title {
			t.Fatalf("%q puts %v first, want %q", text, row["title"], title)
		}
		b, _ := json.Marshal(map[string]any{"t": "chooseSuggestion", "row": row})
		r.shell(string(b))
	}
	at := func() (workspace, url string) {
		r.on(func() { x, _ := r.a.Tabs.Get(r.a.Tabs.ActiveID()); workspace, url = x.Workspace, x.URL })
		return
	}
	r.shell(fmt.Sprintf(`{"t":"activateTab","id":%d}`, ids[0]))
	r.e.Settle()
	r.unsaved("yes", ids[0])
	_, url := at()
	choose("move work", "Move Tab to Work")
	q := r.question()
	if q["title"] != "Reopen in Work?" {
		t.Fatalf("the question: %v", q)
	}
	r.answer(q, false)
	if w, u := at(); w != "" || u != url {
		t.Fatalf("after Stay the tab is in %q at %s", w, u)
	}
	choose("move work", "Move Tab to Work")
	r.answer(r.question(), true)
	r.waitForTab(func(tab map[string]any) bool { return tab["url"] == url && tab["workspace"] == work })
	r.e.Settle()

	r.shell(fmt.Sprintf(`{"t":"closeTab","id":%d}`, ids[1]))
	r.e.Settle()
	choose("reopen closed tab", "Reopen Closed Tab")
	r.e.Settle()
	if n := r.tabs(); n != 2 {
		t.Fatalf("%d tabs after reopening, want 2", n)
	}
}
