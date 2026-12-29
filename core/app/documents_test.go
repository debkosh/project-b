package app_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"projectb/engine"
	"projectb/session"
	"projectb/tabs"
	"projectb/tones"
)

// Open on a downloaded PDF shows it in a tab of its own beside the active one. The tab goes by the
// file's name, its page goes nowhere, and it is no web tab: not in history, nor kept for the next
// start. Its page hears of the file only once it has spoken.
func TestAPDFOpensInATabOfItsOwn(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/files/tides.pdf")
	pdf := first(r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" }))
	open := func() tabs.Tab {
		t.Helper()
		r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, pdf["id"]))
		r.e.Settle()
		var tab tabs.Tab
		r.main(func() { tab = r.a.Tabs.Active() })
		return tab
	}
	file := (&url.URL{Scheme: "file", Path: filepath.Join(dir, "tides.pdf")}).String()
	d := open()
	if !d.Document || d.Title != "tides.pdf" || d.URL != file || len(r.sys.Opened()) != 0 {
		t.Fatalf("it opened as %+v, the OS with %v", d, r.sys.Opened())
	}
	r.main(func() {
		if got := r.e.Document(d.ID); len(got) != 0 {
			t.Errorf("its page was told %q before it spoke", got[0].Data)
		}
		r.a.DocumentMessage(d.ID, []byte(`{"t":"ready"}`), false, 0)
		if got := r.e.Document(d.ID); len(got) != 3 || got[0].Binary || got[2].Binary {
			t.Errorf("its page was told %d things, want its look and its file's name", len(got))
		}
		look := func() (l struct {
			T, Theme string
			Colours  map[string]map[string]string
		}) {
			got := r.e.Document(d.ID)
			json.Unmarshal(got[len(got)-1].Data, &l)
			return
		}
		r.a.Prefs.SetTheme("dark")
		if l := look(); l.T != "look" || l.Theme != "dark" || l.Colours["dark"]["accent"] != tones.For(r.a.Window.Color(), true)["--accent"] || l.Colours["light"]["surface"] != "#ffffff" {
			t.Errorf("a dark theme told it %+v", l)
		}
		for name, c := range look().Colours["dark"] {
			if c == "" {
				t.Errorf("no colour for %s", name)
			}
		}
		for _, u := range []string{"https://a.test/", file} {
			if got := r.a.Tabs.HandleNavigationStarting(d.ID, 1<<40, u); got != engine.NavigationBlock {
				t.Errorf("its page could go to %s: %v", u, got)
			}
		}
		if slices.ContainsFunc(r.a.Session.Last().Windows, func(w session.Window) bool {
			return slices.ContainsFunc(w.Tabs, func(k session.Tab) bool { return k.URL == file })
		}) {
			t.Error("it is kept for the next start")
		}
	})
	if again := open(); again.ID == d.ID || !again.Document {
		t.Error("the same file opened again shares a page")
	}

	// Its process ends: Reload, on the tab's own notice too, loads the page afresh, under the
	// file's address, and the page is told its file again.
	for name, reload := range map[string]func(id engine.TabID){
		"Reload":              func(engine.TabID) { r.a.Tabs.Reload() },
		"the notice's Reload": func(id engine.TabID) { r.a.Tabs.NoticeAction(id, "reload") },
		"without the cache":   func(engine.TabID) { r.a.Tabs.ReloadBypassingCache() },
	} {
		d := open()
		r.main(func() {
			r.a.DocumentMessage(d.ID, []byte(`{"t":"ready"}`), false, 0)
			r.a.PageCrashed(d.ID)
			if !r.a.Tabs.Active().Crashed {
				t.Fatal("the tab doesn't say its page crashed")
			}
			reload(d.ID)
		})
		r.e.Settle()
		r.main(func() {
			before := len(r.e.Document(d.ID))
			r.a.DocumentMessage(d.ID, []byte(`{"t":"ready"}`), false, 0)
			if now := r.a.Tabs.Active(); now.ID != d.ID || now.Crashed || now.URL != file || len(r.e.Document(d.ID)) != before+3 {
				t.Errorf("%s left it as %+v", name, now)
			}
		})
	}

	// Duplicate opens the file again: a copy of the tab would have none of what holds its page.
	d = open()
	r.main(func() {
		r.a.Tabs.Rename(d.ID, "Harbour")
		r.a.Tabs.Duplicate()
	})
	r.e.Settle()
	r.main(func() {
		if copied := r.a.Tabs.Active(); copied.ID == d.ID || !copied.Document || copied.URL != file || copied.Title != d.Title || copied.Name != "Harbour" {
			t.Errorf("Duplicate gave %+v", copied)
		}
	})
}

// A phone keeps a download as a shared copy with a content:// address: Open shows it here from
// that address too, and so does its duplicate. One that can't be read goes to the OS.
func TestAPhonesSharedPDFOpensHere(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/files/tides.pdf")
	pdf := first(r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" }))
	const address = "content://media/external/downloads/42"
	r.main(func() { r.a.Downloads.Published(pdf["path"].(string), address) })
	open := func() tabs.Tab {
		t.Helper()
		r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, pdf["id"]))
		r.e.Settle()
		var tab tabs.Tab
		r.main(func() { tab = r.a.Tabs.Active() })
		return tab
	}
	if d := open(); d.Document || !slices.Equal(r.sys.Opened(), []string{address}) {
		t.Fatalf("one that can't be read opened as %+v, the OS with %v", d, r.sys.Opened())
	}
	r.sys.Share(address, pdf["path"].(string))
	d := open()
	if !d.Document || d.URL != address || d.Title != "tides.pdf" {
		t.Fatalf("it opened as %+v", d)
	}
	r.main(func() { r.a.Tabs.Duplicate() })
	r.e.Settle()
	r.main(func() {
		if c := r.a.Tabs.Active(); c.ID == d.ID || !c.Document || c.URL != address {
			t.Errorf("its duplicate is %+v", c)
		}
	})
}

// A link pressed in a document asks first, showing the address it would open, its host first; yes opens
// that address in a web tab beside, and no, the tab closed or a second press meanwhile, nothing.
func TestALinkInAPDFAsksFirst(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/files/tides.pdf")
	pdf := first(r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" }))
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, pdf["id"]))
	r.e.Settle()
	var doc tabs.Tab
	r.main(func() { doc = r.a.Tabs.Active() })
	pressed := int64(0)
	press := func(address string) map[string]any {
		t.Helper()
		pressed++
		b, _ := json.Marshal(map[string]string{"t": "link", "address": address})
		var asked []any
		r.main(func() {
			r.a.DocumentMessage(doc.ID, b, false, pressed)
			b, _ := json.Marshal(r.a.Dialogs())
			json.Unmarshal(b, &asked)
		})
		if len(asked) == 0 {
			return nil
		}
		return asked[0].(map[string]any)
	}
	answer := func(d map[string]any, yes bool) {
		r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%v,"ok":%v}`, d["id"], yes))
		r.e.Settle()
	}
	var active engine.TabID
	list := func() (all []tabs.Tab) {
		r.main(func() { all, active = r.a.Tabs.All(), r.a.Tabs.ActiveID() })
		return
	}

	for _, c := range []struct{ pressed, host, opens string }{
		{"https://tides.test/more?a=1#b", "tides.test", "https://tides.test/more?a=1#b"},
		{"https://bank.test@evil.test/x", "evil.test", "https://evil.test/x"},
		{"https://b\u00fccher.test/\u202egro", "b\u00fccher.test", "https://xn--bcher-kva.test/%E2%80%AEgro"},
		{"http://127.0.0.1:8080/?q=\u202eabc", "127.0.0.1:8080", "http://127.0.0.1:8080/?q=%E2%80%AEabc"},
	} {
		before := len(list())
		d := press(c.pressed)
		if d == nil || d["message"] != c.host+"\n\n"+c.opens || d["host"] != c.host || d["title"] != "Open this link?" {
			t.Fatalf("%s asks %v", c.pressed, d)
		}
		if again := press("https://other.test/"); again["message"] != d["message"] || len(list()) != before {
			t.Fatalf("a second press while it asks: %v, %d tabs", again, len(list()))
		}
		answer(d, false)
		if len(list()) != before {
			t.Fatalf("%s: no opened a tab", c.pressed)
		}
		answer(press(c.pressed), true)
		now := list()
		at := slices.IndexFunc(now, func(x tabs.Tab) bool { return x.ID == doc.ID })
		if len(now) != before+1 || now[at+1].URL != c.opens || now[at+1].Document || active != now[at+1].ID {
			t.Fatalf("%s: yes made %+v", c.pressed, now)
		}
	}
	long := "https://tides.test/?" + strings.Repeat("a", 1000)
	if d := press(long); !strings.HasSuffix(d["message"].(string), "a\u2026 and 720 more characters") {
		t.Errorf("a long one asks %v", d["message"])
	} else {
		answer(d, false)
	}
	for _, bad := range []string{"https:///x", "javascript:alert(1)", "file:///etc/passwd", "https://a.test\\@b.test/", "project-b://settings"} {
		if d := press(bad); d != nil {
			t.Errorf("%s asks %v", bad, d)
		}
	}
	answer(press("mailto:sea@tides.test?subject=High"), true)
	if got := r.sys.Handed(); !slices.Equal(got, []string{"mailto:sea@tides.test?subject=High"}) {
		t.Errorf("the mail app got %v", got)
	}
	d := press("https://tides.test/")
	r.main(func() { r.a.Tabs.Close(doc.ID) })
	r.e.Settle()
	before := len(list())
	answer(d, true)
	if len(list()) != before {
		t.Error("its answer after the tab closed opened a tab")
	}
}

// An address typed in a document's tab, a bookmark or a suggestion chosen there, opens in a web tab beside
// it, as its own tab goes nowhere. Its own address typed again loads its page afresh.
func TestAnAddressTypedInAPDFsTabOpensBeside(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/files/tides.pdf")
	pdf := first(r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" }))
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, pdf["id"]))
	r.e.Settle()
	var doc tabs.Tab
	r.main(func() { doc = r.a.Tabs.Active() })
	r.shell(`{"t":"navigate","text":"https://b.test/"}`)
	r.e.Settle()
	r.main(func() {
		all := r.a.Tabs.All()
		at := slices.IndexFunc(all, func(x tabs.Tab) bool { return x.ID == doc.ID })
		if at < 0 || at+1 >= len(all) || all[at].URL != doc.URL || !all[at].Document || all[at+1].URL != "https://b.test/" || all[at+1].Document || r.a.Tabs.ActiveID() != all[at+1].ID {
			t.Fatalf("typed there, it made %+v", all)
		}
		r.a.Tabs.Activate(doc.ID)
		r.a.DocumentMessage(doc.ID, []byte(`{"t":"ready"}`), false, 0)
	})
	b, _ := json.Marshal(map[string]string{"t": "navigate", "text": doc.URL})
	r.shell(string(b))
	r.e.Settle()
	r.main(func() {
		before := len(r.e.Document(doc.ID))
		r.a.DocumentMessage(doc.ID, []byte(`{"t":"ready"}`), false, 0)
		if r.a.Tabs.ActiveID() != doc.ID || len(r.e.Document(doc.ID)) != before+3 {
			t.Error("its own address typed again didn't give its page the file afresh")
		}
	})
}

// What was filled in and isn't saved is asked about before the tab closes, is loaded afresh, or the app
// quits. A saved copy is a new file in Downloads, and with it nothing is left to ask.
func TestAFilledInPDFAsksBeforeItGoes(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/files/tides.pdf")
	pdf := first(r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" }))
	var doc tabs.Tab
	open := func() {
		r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, pdf["id"]))
		r.e.Settle()
		r.main(func() { doc = r.a.Tabs.Active() })
	}
	says := func(m string) { r.main(func() { r.a.DocumentMessage(doc.ID, []byte(m), false, 0) }) }
	asked := func() (all []map[string]any) {
		r.e.Settle()
		r.main(func() {
			b, _ := json.Marshal(r.a.Dialogs())
			json.Unmarshal(b, &all)
		})
		return
	}
	answer := func(d map[string]any, yes bool) {
		r.shell(fmt.Sprintf(`{"t":"answerDialog","id":%v,"ok":%v}`, d["id"], yes))
		r.e.Settle()
	}
	there := func() (yes bool) {
		r.main(func() { _, yes = r.a.Tabs.Get(doc.ID) })
		return
	}
	run := func(action string) { r.shell(`{"t":"run","text":"` + action + `"}`) }

	open()
	says(`{"t":"ready"}`)
	run("tab.close")
	if d := asked(); len(d) != 0 || there() {
		t.Fatalf("with nothing filled in, closing it asks %v", d)
	}

	open()
	says(`{"t":"ready"}`)
	says(`{"t":"shown","edited":true}`)
	run("tab.close")
	d := asked()
	if len(d) != 1 || d[0]["title"] != "Close this file?" || d[0]["message"] != "What you filled in isn't saved. To keep it, stay and save a copy." || d[0]["kind"] != "beforeunload" || !there() {
		t.Fatalf("closing it asks %v", d)
	}
	answer(d[0], false)
	if !there() || len(asked()) != 0 {
		t.Fatal("Stay didn't keep it")
	}
	for _, again := range []string{"nav.reload", "nav.reloadHard"} {
		run(again)
		if d = asked(); len(d) != 1 || d[0]["title"] != "Reload this file?" {
			t.Fatalf("%s asks %v", again, d)
		}
		answer(d[0], false)
	}
	r.show(float64(doc.ID))
	r.choose(r.rightClick(`{}`), "page.reload")
	if d = asked(); len(d) != 1 || d[0]["title"] != "Reload this file?" {
		t.Fatalf("the right-click's Reload asks %v", d)
	}
	before := 0
	r.main(func() { before = len(r.e.Document(doc.ID)) })
	r.main(func() { r.a.DocumentMessage(doc.ID, []byte(`{"t":"link","address":"https://tides.test/"}`), false, 1) })
	if d = asked(); len(d) != 1 {
		t.Fatalf("a link pressed while it asks: %v", d)
	}
	answer(d[0], true)
	says(`{"t":"ready"}`)
	r.main(func() {
		if len(r.e.Document(doc.ID)) != before+3 {
			t.Error("Reload at yes didn't give a fresh page the file")
		}
	})
	says(`{"t":"shown","edited":true}`)
	r.main(func() { r.a.DocumentMessage(doc.ID, []byte(`{"t":"link","address":"https://tides.test/"}`), false, 2) })
	run("tab.close")
	if d = asked(); len(d) != 1 || d[0]["title"] != "Close this file?" {
		t.Fatalf("closing it with a link's question up asks %v", d)
	}
	answer(d[0], false)
	if lost := r.a.Loss(); lost.Pages != 1 {
		t.Fatalf("a quit would lose %+v", lost)
	}

	// One that fails says so, and it stays unsaved.
	failed := func(why string) {
		t.Helper()
		if d := asked(); len(d) != 1 || d[0]["kind"] != "alert" || d[0]["title"] != "Couldn't save a copy" || d[0]["message"] != why || d[0]["cancel"] != "" {
			t.Fatalf("a save that failed says %v", d)
		} else {
			answer(d[0], true)
		}
		if len(asked()) != 0 {
			t.Fatal("OK didn't put it away")
		}
	}
	folder := filepath.Dir(pdf["path"].(string))
	os.Chmod(folder, 0o555)
	run("document.save")
	r.e.Settle()
	says(`{"t":"saved","type":"application/pdf","bytes":true}`)
	r.main(func() { r.a.DocumentMessage(doc.ID, []byte("%PDF-1.7 filled"), true, 0) })
	os.Chmod(folder, 0o755)
	failed("The file couldn't be written to Downloads.")
	r.main(func() {
		r.a.SaveFailed(doc.ID, &os.PathError{Op: "write", Path: "tides.pdf", Err: syscall.ENOSPC})
	})
	failed("There's no space left.")
	// With the question before it closes up, or a link's, it takes that one's place, and the file stays.
	for _, ask := range []func(){
		func() { run("tab.close") },
		func() {
			r.main(func() { r.a.DocumentMessage(doc.ID, []byte(`{"t":"link","address":"https://tides.test/"}`), false, 3) })
		},
	} {
		ask()
		if d := asked(); len(d) != 1 || d[0]["kind"] == "alert" {
			t.Fatalf("nothing was asked first: %v", d)
		}
		r.main(func() { r.a.SaveFailed(doc.ID, syscall.ENOSPC) })
		failed("There's no space left.")
		if !there() {
			t.Fatal("a save that failed closed the file")
		}
	}
	if lost := r.a.Loss(); lost.Pages != 1 {
		t.Fatalf("after a save that failed a quit would lose %+v", lost)
	}

	// On a phone the system's temporary folder is one the app may not write in.
	t.Setenv("TMPDIR", "/nowhere")
	run("document.save")
	r.e.Settle()
	says(`{"t":"saved","type":"application/pdf","bytes":true}`)
	r.main(func() { r.a.DocumentMessage(doc.ID, []byte("%PDF-1.7 filled"), true, 0) })
	list := r.downloads(func(l []any) bool { return len(l) == 2 })
	copied := first(list)
	if b, err := os.ReadFile(copied["path"].(string)); copied["name"] != "tides - filled in.pdf" || err != nil || string(b) != "%PDF-1.7 filled" {
		t.Fatalf("saved as %v, %q, %v", copied, b, err)
	}
	r.main(func() {
		all := r.e.Document(doc.ID)
		if string(all[len(all)-1].Data) != `{"t":"kept"}` {
			t.Errorf("the page wasn't told its file is stored: %s", all[len(all)-1].Data)
		}
	})
	says(`{"t":"shown","edited":false}`)
	run("document.openOutside")
	r.e.Settle()
	if got := r.sys.Opened(); !slices.Equal(got, []string{pdf["path"].(string)}) {
		t.Errorf("the system opened %v", got)
	}

	run("document.save")
	r.e.Settle()
	says(`{"t":"saved","bytes":true}`)
	r.main(func() { r.a.DocumentMessage(doc.ID, []byte("<script>"), true, 0) })
	r.main(func() {
		if n := len(r.a.Downloads.List()); n != 2 {
			t.Errorf("what was no PDF was kept: %d downloads", n)
		}
	})

	failed("The file couldn't be written to Downloads.")

	says(`{"t":"shown","edited":true}`)
	run("tab.close")
	answer(asked()[0], true)
	if there() {
		t.Error("Close kept it")
	}
}

// Opened from a tab in a group, a document joins the group, beside it.
func TestAPDFOpenedFromAGroupJoinsIt(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.shell(`{"t":"newTab","text":"https://b.test/"}`)
	r.e.Settle()
	r.main(func() {
		ids := r.a.Tabs.IDsIn(1)
		r.a.Tabs.CreateGroup(ids, "", "")
		r.a.Tabs.Activate(ids[0])
	})
	r.e.Fire(1, 0, "download", "https://a.test/files/tides.pdf")
	pdf := first(r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" }))
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, pdf["id"]))
	r.e.Settle()
	r.main(func() {
		all := r.a.Tabs.All()
		if len(all) != 3 || !all[1].Document || all[0].Group == "" || all[1].Group != all[0].Group || all[2].Group != all[0].Group {
			t.Errorf("the group is %+v", all)
		}
	})
}
