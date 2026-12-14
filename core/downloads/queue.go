package downloads

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"projectb/engine"
	"projectb/streams"
)

// perSite is how many downloads from one site run at once; the rest wait in the list,
// queued, and start one by one as those end (docs/daily-driver.md, "Queued"). Chromium
// opens six connections to a site on HTTP/1.1: a seventh download, or a Retry, waited unseen
// behind six for a connection while its row said nothing, and the site's pages waited with
// it. With the engine allowing twelve, six downloads leave the site's pages six of their own.
const perSite = 6

// site is what the engine counts connections by: an http(s) address's scheme, host and
// port; "" for any other, which takes no connection.
func site(address string) string {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return u.Scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port
}

// running is how many downloads from a site this run has going or starting: a stream's
// pieces come through the engine's own fetches, and a paused one keeps its connection.
func (m *Manager) running(s string) int {
	n := 0
	for _, x := range m.list {
		if x.State == "progress" && !x.Queued && x.Stream == "" && site(x.URL) == s &&
			(m.byEngine[x.engine] == x || x.retrying) {
			n++
		}
	}
	return n
}

// PageOf says the page a tab shows, the referrer a queued download starts with: a site may
// serve its files only to its own pages. Set as the app starts.
func (m *Manager) PageOf(f func(engine.TabID) string) { m.pageOf = f }

// Queue lists a page's new download as queued, and says so, when its site already has
// perSite running: the engine is then told no, so it opens no connection for it, and it
// starts over from its address once one of them ends (pump). Not one through the Save
// panel, which the person is waiting on, a stream's playlist, or one the app starts itself.
func (m *Manager) Queue(r engine.DownloadRequest) bool {
	s := site(r.URL)
	if r.Tab == 0 || r.SaveAs || s == "" || m.running(s) < perSite {
		return false
	}
	if m.fetcher != nil && streams.KindOf(r.Mime, r.URL) != streams.None {
		return false
	}
	it := &Item{ID: m.next, Name: cleanName(r.Name), URL: r.URL, State: "progress", Queued: true, Total: -1, Started: time.Now().Unix()}
	if m.pageOf != nil {
		it.Referrer = m.pageOf(r.Tab)
	}
	m.next++
	m.waits++
	it.waited = m.waits
	m.list = append([]*Item{it}, m.list...)
	m.changed()
	return true
}

// queue puts a Retry in the queue when its site is full, and says whether it did.
func (m *Manager) queue(it *Item) bool {
	s := site(it.URL)
	if s == "" || m.running(s) < perSite {
		return false
	}
	_, ours := m.byEngine[it.engine]
	it.resume = ours && it.State == "failed"
	it.State, it.Queued, it.Reason, it.Paused = "progress", true, "", false
	m.waits++
	it.waited = m.waits
	m.changed()
	return true
}

// start starts a queued one, as Retry does: one this run still has resumes where it got to.
func (m *Manager) start(it *Item) {
	it.Queued, it.retrying = false, true
	if it.resume {
		it.resume = false
		m.e.DownloadCommand(it.engine, engine.DownloadResume)
	} else {
		m.e.DownloadURL(0, it.URL, it.Referrer, false)
	}
	m.changed()
}

// pump starts the queued downloads whose sites have room, in the order they were queued.
// It runs after the engine's news, never in it: the engine takes no command from inside its
// own news.
func (m *Manager) pump() {
	var waiting []*Item
	for _, x := range m.list {
		if x.Queued {
			waiting = append(waiting, x)
		}
	}
	slices.SortFunc(waiting, func(a, b *Item) int { return a.waited - b.waited })
	for _, it := range waiting {
		if m.running(site(it.URL)) < perSite {
			m.start(it)
		}
	}
}

// pumpLater pumps once the engine's news is over.
func (m *Manager) pumpLater() {
	if m.queued() {
		m.e.Post(m.pump)
	}
}

func (m *Manager) queued() bool {
	for _, x := range m.list {
		if x.Queued {
			return true
		}
	}
	return false
}

// actQueued does what a shell asks of a queued row: Start now starts it whatever its site
// has running, still under the engine's twelve; Cancel and Remove take it out of the queue.
func (m *Manager) actQueued(it *Item, action string) {
	switch action {
	case "start":
		m.start(it)
	case "cancel":
		it.Queued, it.resume, it.State = false, false, "cancelled"
		m.save()
		m.changed()
	case "remove":
		m.drop(func(x *Item) bool { return x == it })
	case "copyLink":
		m.e.WriteClipboard(it.URL)
	}
}
