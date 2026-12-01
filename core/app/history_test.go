package app_test

import (
	"strconv"
	"testing"
)

// A hold on Back asks for the tab's history: the shell gets every entry, oldest first,
// and the one shown, and a press on one goes there in one step, as Back pressed twice.
func TestAHeldBackListsTheTabsHistoryAndGoesToAnEntry(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.visit("https://b.test/")
	r.visit("https://c.test/")
	r.shell(`{"t":"listHistory"}`)
	m := r.waitFor(func(m map[string]any) bool { return m["t"] == "history" })
	entries, _ := m["entries"].([]any)
	var urls []string
	for _, e := range entries {
		urls = append(urls, e.(map[string]any)["url"].(string))
		if e.(map[string]any)["title"] == "" {
			t.Fatalf("an entry with no title: %v", e)
		}
	}
	if len(urls) < 3 || urls[len(urls)-3] != "https://a.test/" || urls[len(urls)-1] != "https://c.test/" || m["current"] != float64(len(urls)-1) {
		t.Fatalf("history %v, current %v", urls, m["current"])
	}
	tab := m["tab"].(float64)
	r.shell(`{"t":"goToHistory","id":` + strconv.Itoa(int(tab)) + `,"index":` + strconv.Itoa(len(urls)-3) + `}`)
	r.waitForTab(func(t map[string]any) bool { return t["url"] == "https://a.test/" && t["canGoForward"] == true })
}
