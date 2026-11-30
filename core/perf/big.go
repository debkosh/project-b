package perf

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/debkosh/project-b/browserdata"

	"projectb/bookmarks"
	"projectb/engine"
)

// Profile is how much a profile holds: what a person who has used a browser for years has.
type Profile struct {
	History   int
	Bookmarks int
	Passwords int
	// Downloads is how many finished downloads downloads.json lists.
	Downloads int
	// Sites is how many sites have a setting of their own.
	Sites int
	// Tabs is how many tabs the session has.
	Tabs int
}

// Heavy is a profile of years: 100,000 pages visited, 5,000 bookmarks and logins.
var Heavy = Profile{History: 100_000, Bookmarks: 5_000, Passwords: 5_000, Downloads: 100, Sites: 500, Tabs: 200}

// Light is a profile of a few weeks, to compare with.
var Light = Profile{History: 1_000, Bookmarks: 50, Passwords: 50, Downloads: 10, Sites: 20, Tabs: 5}

// Seed fills a new profile at dir with p, as years of use would have, and stops the app: a
// later New on dir is a start with it.
func Seed(dir string, p Profile) {
	os.MkdirAll(dir, 0o700)
	writeDownloads(dir, p.Downloads)
	writeSites(dir, p.Sites)
	r := New(dir, Options{History: p.History, Tabs: p.Tabs})
	// Bookmarks as an import brings them: the first 2,000 in one folder, as another browser's
	// Other bookmarks often holds them, the rest in folders of 100.
	var nodes []bookmarks.Node
	for f := 0; f*100 < p.Bookmarks; f++ {
		from, to := f*100, min(p.Bookmarks, (f+1)*100)
		if from < 2000 && f > 0 {
			continue
		}
		if f == 0 {
			to = min(p.Bookmarks, 2000)
		}
		folder := bookmarks.Node{Title: fmt.Sprintf("Folder %d", f)}
		for i := from; i < to; i++ {
			folder.Children = append(folder.Children, bookmarks.Node{Title: fmt.Sprintf("Bookmark %d about topic %d", i, i%89),
				URL: fmt.Sprintf("https://www.mark%d.example.org/read/%d", i%3000, i), Added: 1700000000000 + int64(i)*1000})
		}
		nodes = append(nodes, folder)
	}
	if _, err := r.A.Bookmarks.Import(bookmarks.Top, nodes); err != nil {
		panic(err)
	}
	logins := make([]browserdata.Login, p.Passwords)
	for i := range logins {
		logins[i] = browserdata.Login{Origin: fmt.Sprintf("https://login%d.example.net", i%4000), Username: fmt.Sprintf("person%d@example.com", i),
			Password: fmt.Sprintf("secret-%d", i), Created: time.Unix(1700000000+int64(i), 0)}
	}
	if added, _, skipped := r.A.Passwords.Import(logins); added != p.Passwords {
		panic(fmt.Sprintf("passwords: %d added, %d skipped", added, skipped))
	}
	// The passwords' recount and list run on goroutines of their own after an import.
	time.Sleep(time.Second)
	r.Drain()
	r.A.Stop()
}

func writeDownloads(dir string, n int) {
	type item struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		URL      string `json:"url"`
		Path     string `json:"path"`
		State    string `json:"state"`
		Received int64  `json:"received"`
		Total    int64  `json:"total"`
		Started  int64  `json:"started"`
	}
	f := struct {
		Version   int    `json:"version"`
		Next      int    `json:"next"`
		Downloads []item `json:"downloads"`
	}{Version: 1, Next: n + 1, Downloads: []item{}}
	for i := n; i >= 1; i-- {
		name := fmt.Sprintf("report-%d.pdf", i)
		f.Downloads = append(f.Downloads, item{ID: i, Name: name, URL: "https://files.example.com/" + name,
			Path: filepath.Join(dir, "Downloads", name), State: "done", Received: 123456, Total: 123456, Started: 1700000000 + int64(i)})
	}
	b, _ := json.Marshal(f)
	if err := os.WriteFile(filepath.Join(dir, "downloads.json"), b, 0o600); err != nil {
		panic(err)
	}
}

func writeSites(dir string, n int) {
	m := map[string]map[string]string{}
	for i := 0; i < n; i++ {
		m[fmt.Sprintf("https://www.site%d.example.com", i)] = map[string]string{"notifications": "block", "popups": "allow"}
	}
	b, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, "sites.json"), b, 0o600); err != nil {
		panic(err)
	}
}

// Took is one section's cost: the time from asking until Go's answer was sent, and the bytes
// sent for it, to a shell or a page of ours.
type Took struct {
	Section string
	Time    time.Duration
	Bytes   int
	// Held is the longest the main thread was held at once on the way: the ask itself, or one
	// of the jobs posted back to it, a wait on the store's worker among them.
	Held time.Duration
	// Waits is how many times the main thread waited on the store's worker.
	Waits int
}

// Wait runs what the main thread is posted until done says so, and panics after ten
// seconds: an answer that never comes is a broken measure, not a slow one.
func (r *Rig) Wait(done func() bool) {
	until := time.Now().Add(10 * time.Second)
	for !done() {
		if time.Now().After(until) {
			panic("perf: no answer in 10 s")
		}
		r.Drain()
		if done() {
			return
		}
		time.Sleep(20 * time.Microsecond)
	}
}

// Sent is the bytes sent so far to shells and to pages of ours.
func (r *Rig) Sent() int { return r.E.ShellBytes + r.E.PageBytes }

// measure times ask until the first message of type t reaches a shell or a page.
func (r *Rig) measure(section, t string, ask func()) Took {
	got := false
	want := []byte(`"t":"` + t + `"`)
	keep, keepPage := r.E.Keep, r.E.KeepPage
	seen := func(msg []byte) {
		if bytes.Contains(msg, want) {
			got = true
		}
	}
	r.E.Keep = func(_ engine.WindowID, msg []byte) { seen(msg) }
	r.E.KeepPage = func(_ engine.TabID, msg []byte) { seen(msg) }
	defer func() { r.E.Keep, r.E.KeepPage = keep, keepPage }()
	b0 := r.Sent()
	r.held, r.waits = 0, 0
	t0 := time.Now()
	ask()
	asked := time.Since(t0)
	r.Wait(func() bool { return got })
	return Took{Section: section, Time: time.Since(t0), Bytes: r.Sent() - b0, Held: max(asked, r.held), Waits: r.waits}
}

// Sections times each part of the app that reads the profile's data, as a person meets it.
func Sections(dir string) []Took {
	var out []Took
	var r *Rig
	{
		b0 := 0
		t0 := time.Now()
		r = New(dir, Options{})
		// Start: the store opened, the session's tabs, the first window's shell told everything.
		// All of it on the main thread, as app.Start is.
		took := time.Since(t0)
		out = append(out, Took{Section: "start-up", Time: took, Bytes: r.Sent() - b0, Held: took, Waits: r.waits})
	}
	defer r.A.Stop()
	// Whatever start left to the worker, such as sync's first look, before the rest is timed.
	r.Drain()
	r.measure("settle", "suggestions", func() {
		r.A.ShellMessage(1, []byte(`{"t":"suggest","id":1,"text":"","kinds":["closed"]}`))
	})
	kinds := `["address","search","tab","history","bookmark"]`
	for _, text := range []string{"s", "si", "sit", "site4", "site42.example", "topic 3", "mark1", "zzqx"} {
		out = append(out, r.measure("address field: "+text, "suggestions", func() {
			r.A.ShellMessage(1, fmt.Appendf(nil, `{"t":"suggest","id":2,"text":%q,"kinds":%s}`, text, kinds))
		}))
	}
	out = append(out, r.measure("new tab: top sites", "suggestions", func() {
		r.A.ShellMessage(1, []byte(`{"t":"suggest","id":3,"text":"","kinds":["history"]}`))
	}))
	out = append(out, r.measure("new tab: closed tabs", "suggestions", func() {
		r.A.ShellMessage(1, []byte(`{"t":"suggest","id":4,"text":"","kinds":["closed"]}`))
	}))
	page := r.A.Tabs.ActiveIn(1)
	// As ours opens: the Bookmarks page does without the whole tree, asking for the folder it
	// shows, the top first.
	for _, p := range []engine.Page{"history", "bookmarks", "downloads"} {
		out = append(out, r.measure(string(p)+" page", "snapshot", func() {
			r.A.PageMessage(page, p, []byte(`{"t":"ready","without":["bookmarks"]}`))
		}))
		if p == "bookmarks" {
			out = append(out, r.measure("bookmarks page: a folder", "bookmarkFolder", func() {
				r.A.PageMessage(page, p, []byte(`{"t":"showFolders","folders":[""]}`))
			}))
			out = append(out, r.measure("bookmarks page: search", "bookmarkSearch", func() {
				r.A.PageMessage(page, p, []byte(`{"t":"bookmarkSearch","id":1,"text":"topic 3"}`))
			}))
			// A slip in a word that finds one: every bookmark read, each with the slips tried.
			out = append(out, r.measure("bookmarks page: a slip", "bookmarkSearch", func() {
				r.A.PageMessage(page, p, []byte(`{"t":"bookmarkSearch","id":2,"text":"bokmark 4999 abuot"}`))
			}))
		}
	}
	out = append(out, r.measure("history page: search", "items", func() {
		r.A.PageMessage(page, "history", []byte(`{"t":"search","text":"topic 3"}`))
	}))
	out = append(out, r.measure("history page: more", "items", func() {
		r.A.PageMessage(page, "history", []byte(`{"t":"more","before":1700050000}`))
	}))
	// As ours opens: it does without the bookmarks, reading their folders.
	out = append(out, r.measure("settings page", "snapshot", func() { r.A.PageMessage(page, "settings", []byte(`{"t":"ready","without":["bookmarks"]}`)) }))
	out = append(out, r.measure("settings: passwords", "passwords", func() {
		r.A.PageMessage(page, "settings", []byte(`{"t":"passwordsList","fresh":true}`))
	}))
	out = append(out, r.measure("bookmark a page (star)", "bookmarks", func() {
		// An address not bookmarked yet: a star on one that is changes nothing.
		r.A.ShellMessage(1, fmt.Appendf(nil, `{"t":"bookmark","title":"New one","url":"https://new.example.com/%d"}`, time.Now().UnixNano()))
	}))
	// A tab in the middle, or the first when that one is shown, as a restored session may.
	all := r.A.Tabs.AllIn(1)
	to := all[len(all)/2].ID
	if to == r.A.Tabs.ActiveIn(1) {
		to = all[0].ID
	}
	out = append(out, r.measure("switch tab", "tabs", func() { r.Activate(1, to) }))
	{
		b0 := r.Sent()
		t0 := time.Now()
		r.A.DownloadUpdated(engine.Download{ID: 1, URL: "https://files.example.com/big.iso", Path: filepath.Join(dir, "big.iso"),
			State: engine.DownloadProgress, Received: 1000, Total: 100000})
		r.Drain()
		took := time.Since(t0)
		out = append(out, Took{Section: "a download's progress", Time: took, Bytes: r.Sent() - b0, Held: took})
	}
	return out
}
