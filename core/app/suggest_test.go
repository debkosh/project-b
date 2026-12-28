package app_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"projectb/store"
)

func TestTheSuggestionListAndChoosingFromIt(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	if e, _ := r.waitFor(func(m map[string]any) bool { return m["t"] == "snapshot" })["searchEngine"].(map[string]any); e["id"] != "duckduckgo" || e["name"] != "DuckDuckGo" {
		t.Fatalf("snapshot's search engine = %v", e)
	}
	r.visit("https://mail.test/")
	r.show(1)

	// Words: the visited host they start, completed; it is the tab the list is typed over,
	// which is never a tab row, so the row is the page's; then the search, with the
	// profile's engine.
	r.shell(`{"t":"suggest","id":3,"text":"mail","kinds":["address","search","tab","history","action"]}`)
	items := r.waitFor(func(m map[string]any) bool { return m["t"] == "suggestions" && m["id"] == float64(3) })["items"].([]any)
	first, second := items[0].(map[string]any), items[1].(map[string]any)
	if first["kind"] != "history" || first["inline"] != ".test" || second["kind"] != "search" || second["url"] != "https://duckduckgo.com/?q=mail" {
		t.Fatalf("items = %v", items)
	}

	// Another engine chosen in settings: the shells hear, and words go to it.
	r.e.Post(func() { r.a.Prefs.SetSearchEngine("google") })
	r.waitFor(func(m map[string]any) bool {
		e, _ := m["searchEngine"].(map[string]any)
		return m["t"] == "searchEngine" && e["name"] == "Google"
	})
	r.shell(`{"t":"navigate","text":"two words"}`)
	r.waitForTab(func(tab map[string]any) bool {
		return tab["url"] == "https://www.google.com/search?q=two+words" && tab["loading"] == false && tab["title"] != ""
	})

	// A row chosen for a new tab opens one and shows it; a tab's row shows that tab.
	r.shell(`{"t":"chooseSuggestion","row":{"kind":"history","url":"https://news.test/"},"newTab":true}`)
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 2 })
	if m["active"] == float64(1) {
		t.Fatalf("the new tab should show: %v", m)
	}
	r.waitForTab(func(tab map[string]any) bool {
		return tab["url"] == "https://news.test/" && tab["loading"] == false && tab["title"] != ""
	})
	// Typed over another tab, the first tab, on its search for two words, is a tab row.
	r.shell(`{"t":"suggest","id":4,"text":"two","kinds":["search","tab","history"]}`)
	items = r.waitFor(func(m map[string]any) bool { return m["t"] == "suggestions" && m["id"] == float64(4) })["items"].([]any)
	if row := items[1].(map[string]any); row["kind"] != "tab" || row["tab"] != float64(1) {
		t.Fatalf("over another tab, items = %v", items)
	}
	r.shell(`{"t":"chooseSuggestion","row":{"kind":"tab","tab":1}}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && m["active"] == float64(1) })
	// An action's row runs it: Duplicate Tab makes a third.
	r.shell(`{"t":"chooseSuggestion","row":{"kind":"action","action":"tab.duplicate"}}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 3 })
}

// With nothing typed, a phone's new tab page asks for the tabs closed lately; choosing a
// closed one reopens it, as Recently Closed does.
func TestNothingTypedOffersClosedTabsAndReopensOne(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.shell(`{"t":"newTab"}`)
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 2 })
	b := m["active"].(float64)
	r.visit("https://b.test/")
	r.shell(`{"t":"newTab"}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 3 })
	r.visit("https://c.test/")
	r.shell(fmt.Sprintf(`{"t":"closeTab","id":%v}`, b))
	r.waitFor(func(m map[string]any) bool { return m["t"] == "tabs" && len(m["tabs"].([]any)) == 2 })

	r.shell(`{"t":"suggest","id":9,"text":"","kinds":["closed"]}`)
	items := r.waitFor(func(m map[string]any) bool { return m["t"] == "suggestions" && m["id"] == float64(9) })["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %v", items)
	}
	closed := items[0].(map[string]any)
	if closed["kind"] != "closed" || closed["url"] != "https://b.test/" || closed["title"] != "Mock b.test" || closed["detail"] != "b.test" {
		t.Fatalf("closed row = %v", closed)
	}

	r.shell(`{"t":"chooseSuggestion","row":{"kind":"closed","url":"https://b.test/"}}`)
	r.waitFor(func(m map[string]any) bool { return m["t"] == "paint" && m["span"] == "tab.reopen" })
	r.onMain(func() {
		in1 := r.a.Tabs.AllIn(1)
		if len(in1) != 3 || in1[1].URL != "https://b.test/" || r.a.Tabs.ActiveIn(1) != in1[1].ID {
			t.Errorf("after choosing the closed row: %+v, active %v", in1, r.a.Tabs.ActiveIn(1))
		}
		if len(r.a.Commands.ListItems("recentlyClosed")) != 0 {
			t.Error("Recently Closed still lists what came back")
		}
	})
}

// The first row of the list for the tab's own address, typed again, reloads the page, in any
// shell whose Enter takes that row; loaded as a new address, one with a #part only scrolled.
// Forward tells the two apart here: the mock engine drops it at a load, not at a reload.
// Another address still loads.
func TestChoosingTheSameAddressReloads(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/doc")
	r.visit("https://b.test/")
	at := func(u string, forward bool) {
		r.t.Helper()
		r.waitForTab(func(tab map[string]any) bool {
			return tab["url"] == u && tab["loading"] == false && tab["canGoForward"] == forward
		})
	}
	r.shell(`{"t":"back"}`)
	at("https://a.test/doc", true)
	r.shell(`{"t":"chooseSuggestion","row":{"kind":"address","url":"https://a.test/doc","typed":true}}`)
	r.waitForTab(func(tab map[string]any) bool { return tab["loading"] == true })
	at("https://a.test/doc", true)
	r.shell(`{"t":"chooseSuggestion","row":{"kind":"address","url":"https://c.test/","typed":true}}`)
	at("https://c.test/", false)
}

// An address typed and entered, or chosen from a list for typed text, is a typed one once it
// loads; typed words, a link and a row of the list for nothing typed are not.
func TestTypedAddressesAreRecorded(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	loaded := func(u string) {
		r.t.Helper()
		r.waitForTab(func(tab map[string]any) bool {
			return tab["url"] == u && tab["loading"] == false && strings.HasPrefix(tab["title"].(string), "Mock")
		})
	}
	r.shell(`{"t":"navigate","text":"typed.test","typed":true}`)
	loaded("https://typed.test")
	r.shell(`{"t":"navigate","text":"two words","typed":true}`)
	loaded("https://duckduckgo.com/?q=two+words")
	r.visit("https://clicked.test/")
	r.shell(`{"t":"chooseSuggestion","row":{"kind":"history","url":"https://chosen.test/","typed":true}}`)
	loaded("https://chosen.test/")
	r.shell(`{"t":"chooseSuggestion","row":{"kind":"history","url":"https://top.test/"}}`)
	loaded("https://top.test/")
	r.shell(`{"t":"newTab","text":"new.test","typed":true}`)
	loaded("https://new.test")
	var got []string
	r.a.Store.Wait(func(tx *store.Tx) error {
		rows, err := tx.Query(`SELECT url FROM typed ORDER BY url`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var u string
			rows.Scan(&u)
			got = append(got, u)
		}
		return nil
	})
	if strings.Join(got, " ") != "https://chosen.test/ https://new.test https://typed.test" {
		t.Fatalf("typed = %v", got)
	}
}

// The phone's new tab can take a site out of history, every page of it: its suggestions
// then offer nothing of that site, and still offer the others.
func TestForgetSiteTakesASiteOutOfHistory(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://example.com/docs")
	r.visit("https://example.com/blog")
	r.visit("https://other.test/")
	if len(r.suggestions("exam")) == 0 {
		t.Fatal("example.com should be suggested before it is forgotten")
	}
	r.shell(`{"t":"forgetSite","url":"https://example.com/docs"}`)
	deadline := time.Now().Add(5 * time.Second)
	for len(r.suggestions("exam")) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("example.com still suggested: %v", r.suggestions("exam"))
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(r.suggestions("other")) == 0 {
		t.Fatal("other.test should still be suggested")
	}
}

// A phone's field: the shell says how many rows it has room for, and its page's row shares
// the page's address to the system's share sheet and copies it.
func TestAPhoneFieldsRowsAndItsPageRow(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	for i := range 8 {
		r.visit(fmt.Sprintf("https://site%d.test/", i))
	}
	r.shell(`{"t":"suggest","id":4,"text":"site","kinds":["search","history"],"rows":5}`)
	items := r.waitFor(func(m map[string]any) bool { return m["t"] == "suggestions" && m["id"] == float64(4) })["items"].([]any)
	if len(items) != 5 || items[4].(map[string]any)["kind"] != "search" {
		t.Fatalf("five rows, the search last: %v", items)
	}
	r.shell(`{"t":"shareText","text":"https://site1.test/"}`)
	r.e.Settle()
	if got := r.e.SharedText(); got != "https://site1.test/" {
		t.Fatalf("shared = %q", got)
	}
	r.shell(`{"t":"copyText","text":"https://site2.test/"}`)
	r.e.Settle()
	if got := r.e.Clipboard(); got != "https://site2.test/" {
		t.Fatalf("clipboard = %q", got)
	}
}

// Paste and go's target is the row the copied text makes, an address or a search, on one
// line; nothing copied, or a whole document, makes none. In a workspace given, the row opens
// in a tab of its own there.
func TestPasteAndGoSaysWhatItWouldOpen(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	target := func(copied string) any {
		r.t.Helper()
		r.sys.SetCopiedText(copied, false)
		r.shell(`{"t":"pasteTarget"}`)
		return r.waitFor(func(m map[string]any) bool { return m["t"] == "pasteTarget" })["row"]
	}
	for _, none := range []string{"", " \n ", strings.Repeat("word ", 4000)} {
		if row := target(none); row != nil {
			t.Fatalf("%.20q copied: target %v, want none", none, row)
		}
	}
	for copied, want := range map[string]string{
		" recipes.test/soup\n": "address https://recipes.test/soup",
		"http://plain.test/":   "address http://plain.test/",
		"leek\nsoup":           "search https://duckduckgo.com/?q=leek+soup",
	} {
		row, _ := target(copied).(map[string]any)
		if got := fmt.Sprint(row["kind"], " ", row["url"]); got != want {
			t.Errorf("%q copied: target %s, want %s", copied, got, want)
		}
	}

	// Another app's copy is read only as the person chooses Paste and go.
	r.sys.SetCopiedText("recipes.test/soup", true)
	for _, read := range []bool{false, true} {
		r.shell(fmt.Sprintf(`{"t":"pasteTarget","read":%v}`, read))
		m := r.waitFor(func(m map[string]any) bool { return m["t"] == "pasteTarget" })
		if m["unread"] == read || (m["row"] != nil) != read {
			t.Errorf("another app's copy, read %v: %v", read, m)
		}
	}

	r.shell(`{"t":"createWorkspace","text":"Work","color":"#5b7fd6"}`)
	all := r.waitFor(func(m map[string]any) bool { w, ok := m["workspaces"].([]any); return ok && len(w) == 2 })["workspaces"].([]any)
	work := all[1].(map[string]any)["id"].(string)
	r.visit("https://first.test/")
	r.shell(fmt.Sprintf(`{"t":"chooseSuggestion","row":{"kind":"address","url":"http://plain.test/","typed":true},"newTab":true,"workspace":%q}`, work))
	r.waitForTab(func(tab map[string]any) bool { return tab["url"] == "http://plain.test/" && tab["workspace"] == work })
}

// "move work" typed offers Move Tab to Work first, which opens the tab's page again there; with
// Main the only workspace there is nowhere to move it.
func TestMoveTabToAWorkspaceIsAnActionOfTheList(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	typed := func(text string) []any {
		r.shell(`{"t":"suggest","id":9,"kinds":["search","action"],"text":"` + text + `"}`)
		return r.waitFor(func(m map[string]any) bool { return m["t"] == "suggestions" })["items"].([]any)
	}
	if rows := typed("move main"); rows[0].(map[string]any)["kind"] != "search" {
		t.Fatalf("with Main alone the rows are %v", rows)
	}
	var work string
	r.onMain(func() {
		w, err := r.a.Workspaces.Create("Work", "#5b7fd6")
		if err != nil {
			t.Error(err)
		}
		work = w.ID
	})
	rows := typed("move work")
	row := rows[0].(map[string]any)
	if row["title"] != "Move Tab to Work" || row["place"] != "Work" || row["color"] == "" || row["note"] != "Opens the page again there" || rows[1].(map[string]any)["kind"] != "search" {
		t.Fatalf("rows = %v", rows)
	}
	b, _ := json.Marshal(map[string]any{"t": "chooseSuggestion", "row": row})
	r.shell(string(b))
	r.waitForTab(func(tab map[string]any) bool { return tab["url"] == "https://a.test/" && tab["workspace"] == work })
}
