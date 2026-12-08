package app_test

import (
	"fmt"
	"testing"

	"projectb/tabs"
)

// A folder's Open all (docs/bookmark-folders.md, Open all): under sixteen bookmarks they
// open at once, the first here or in a new tab, as a group named after the folder when
// asked so. From sixteen on nothing opens: the shell is asked first, with the count in the
// words, and only its answer to that question opens them.
func TestOpenAllAsksFirstOfABigFolder(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	on := func(f func()) {
		done := make(chan struct{})
		r.e.Post(func() { f(); close(done) })
		<-done
	}
	// A folder of n bookmarks, the first in place /1.
	folder := func(title string, n int) (id string) {
		on(func() {
			f, err := r.a.Bookmarks.NewFolder("", title)
			if err != nil {
				t.Error(err)
			}
			id = f.ID
			for i := n; i >= 1; i-- {
				b, _ := r.a.Bookmarks.Add("", fmt.Sprintf("https://%s.test/%d", title, i))
				if err := r.a.Bookmarks.Save(b.ID, b.Title, id); err != nil {
					t.Error(err)
				}
			}
		})
		return id
	}
	now := func() (all []tabs.Tab, groups []tabs.Group) {
		on(func() { all, groups = r.a.Tabs.AllIn(1), r.a.Tabs.GroupsIn(1) })
		return
	}
	ask := func() map[string]any {
		return r.waitFor(func(m map[string]any) bool { return m["t"] == "openFolderAsk" })["openFolderAsk"].(map[string]any)
	}

	small := folder("few", 3)
	r.shell(fmt.Sprintf(`{"t":"openFolder","bookmark":%q,"here":true}`, small))
	on(func() {})
	all, groups := now()
	if len(all) != 3 || all[0].URL != "https://few.test/1" || all[2].URL != "https://few.test/3" || len(groups) != 0 {
		t.Fatalf("Open all of three, here: %d tabs, first %q, %d groups", len(all), all[0].URL, len(groups))
	}
	r.shell(fmt.Sprintf(`{"t":"openFolder","bookmark":%q,"asGroup":true}`, small))
	on(func() {})
	all, groups = now()
	if len(all) != 6 || len(groups) != 1 || groups[0].Name != "few" || len(groups[0].Tabs) != 3 || all[0].Group != "" {
		t.Fatalf("Open all in a group of three, in a new tab: %d tabs, groups %+v", len(all), groups)
	}

	// Sixteen: the question, and nothing opened.
	big := folder("many", 16)
	r.shell(fmt.Sprintf(`{"t":"openFolder","bookmark":%q}`, big))
	q := ask()
	if q["title"] != "Open 16 bookmarks?" || q["line"] != "Each opens in a new tab." || q["yes"] != "Open all" || q["count"] != 16.0 {
		t.Fatalf("the question of sixteen: %v", q)
	}
	if all, _ = now(); len(all) != 6 {
		t.Fatalf("%d tabs before the answer", len(all))
	}
	// Cancel drops it, and its answer given again opens nothing.
	r.shell(fmt.Sprintf(`{"t":"openFolderAnswer","id":%v,"open":false}`, q["id"]))
	r.shell(fmt.Sprintf(`{"t":"openFolderAnswer","id":%v,"open":true}`, q["id"]))
	on(func() {})
	if all, _ = now(); len(all) != 6 {
		t.Fatalf("%d tabs after Cancel", len(all))
	}
	// An answer to a question never asked opens nothing; the one asked opens them all.
	r.shell(fmt.Sprintf(`{"t":"openFolder","bookmark":%q,"asGroup":true}`, big))
	q = ask()
	if q["title"] != "Open 16 bookmarks in a group?" || q["line"] != "They open as a new tab group." {
		t.Fatalf("the question of sixteen in a group: %v", q)
	}
	r.shell(fmt.Sprintf(`{"t":"openFolderAnswer","id":%v,"open":true}`, q["id"].(float64)+1))
	on(func() {})
	if all, _ = now(); len(all) != 6 {
		t.Fatalf("%d tabs after an answer to another question", len(all))
	}
	r.shell(fmt.Sprintf(`{"t":"openFolderAnswer","id":%v,"open":true}`, q["id"]))
	on(func() {})
	all, groups = now()
	if len(all) != 22 || len(groups) != 2 || groups[1].Name != "many" || len(groups[1].Tabs) != 16 {
		t.Fatalf("after Open all: %d tabs, groups %+v", len(all), groups)
	}
}
