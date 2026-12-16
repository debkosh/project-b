package mockengine

import (
	"net/url"
	"os"
	"path"
	"sync"
	"time"

	"projectb/engine"
)

// downloadSize is how many bytes a mock download has; it arrives in two halves, a
// loadDelay apart, and lands on disk as that many dots.
const downloadSize = 1000

// mockDownload is one download the mock is running.
type mockDownload struct {
	d    engine.Download
	tab  engine.TabID
	stop bool
	// stalled stops its bytes where they are, still running, as a connection that died
	// across a sleep without a word does.
	stalled bool
}

// downloads is what the mock keeps of downloads: those running, and the notices it showed.
// The files the app opens or shows are mocksystem's.
type downloads struct {
	mu      sync.Mutex
	next    engine.DownloadID
	running map[engine.DownloadID]*mockDownload
	// telling counts the listener's DownloadUpdated calls under way, and reentrant the
	// commands that came from inside one: the real engine is in the middle of telling a
	// download's observers then, and may not change the download.
	telling   int
	reentrant []engine.DownloadCommand
	notices   []engine.Download // What ShowDownload was asked to show, in order.
	// held are the downloads the app held while it asks the person, until TargetDownload.
	held    map[engine.DownloadID]heldDownload
	started []engine.Download // Each download as it started, in order.
}

func (e *Engine) dl() *downloads {
	e.downloads.mu.Lock()
	defer e.downloads.mu.Unlock()
	if e.downloads.running == nil {
		e.downloads.running = map[engine.DownloadID]*mockDownload{}
	}
	return &e.downloads
}

// heldDownload is a download the app held: what it goes on with.
type heldDownload struct {
	tab           engine.TabID
	url, referrer string
}

func (e *Engine) DownloadURL(tab engine.TabID, u, referrer string, saveAs bool) {
	e.download(tab, u, referrer, saveAs)
}

// download starts one, as a page or Save Link As does: it asks the app where it goes, a
// Save panel taking what is offered, and reports it until it is done. It comes from
// referrer, or from the tab's page when that is "", as the engine's do.
func (e *Engine) download(tab engine.TabID, u, referrer string, saveAs bool) {
	if referrer == "" && tab != 0 {
		if t := e.tabs[tab]; t != nil && t.pos >= 0 && t.pos < len(t.history) {
			referrer = t.history[t.pos]
		}
	}
	d := e.dl()
	d.mu.Lock()
	d.next++
	id := d.next
	d.mu.Unlock()
	name := "download"
	if p, err := url.Parse(u); err == nil && path.Base(p.Path) != "/" && path.Base(p.Path) != "." {
		name = path.Base(p.Path)
	}
	t := e.listener.DownloadTarget(engine.DownloadRequest{ID: id, Tab: tab, URL: u, Name: name, Mime: "application/octet-stream", SaveAs: saveAs})
	if t.Hold {
		d.mu.Lock()
		if d.held == nil {
			d.held = map[engine.DownloadID]heldDownload{}
		}
		d.held[id] = heldDownload{tab, u, referrer}
		d.mu.Unlock()
		return
	}
	e.begin(id, tab, u, referrer, t)
}

// TargetDownload goes on with a download the app held.
func (e *Engine) TargetDownload(id engine.DownloadID, t engine.DownloadTarget) {
	d := e.dl()
	d.mu.Lock()
	h, ok := d.held[id]
	delete(d.held, id)
	d.mu.Unlock()
	if ok {
		e.begin(id, h.tab, h.url, h.referrer, t)
	}
}

// begin starts a download where the app said it goes; no path refuses it.
func (e *Engine) begin(id engine.DownloadID, tab engine.TabID, u, referrer string, t engine.DownloadTarget) {
	if t.Path == "" {
		return
	}
	d := e.dl()
	m := &mockDownload{tab: tab, d: engine.Download{ID: id, Path: t.Path, URL: u, Mime: "application/octet-stream", Total: downloadSize, Referrer: referrer}}
	d.mu.Lock()
	d.running[id] = m
	d.started = append(d.started, m.d)
	d.mu.Unlock()
	e.told(m.d)
	e.step(m, downloadSize/2)
}

// step brings a download to received bytes after a while, and to done after that.
func (e *Engine) step(m *mockDownload, received int64) {
	time.AfterFunc(loadDelay, func() {
		e.Post(func() {
			if m.stop || m.stalled || m.d.Paused || m.d.State != engine.DownloadProgress {
				return
			}
			m.d.Received = received
			if received >= downloadSize {
				os.WriteFile(m.d.Path, make([]byte, downloadSize), 0o644)
				m.d.State = engine.DownloadDone
			}
			e.told(m.d)
			if m.d.State == engine.DownloadProgress {
				e.step(m, downloadSize)
			}
		})
	})
}

// told tells the app a download's news. Main thread.
func (e *Engine) told(d engine.Download) {
	e.downloads.telling++
	defer func() { e.downloads.telling-- }()
	e.listener.DownloadUpdated(d)
}

// ReentrantDownloadCommands are the commands the app gave from inside a download's news,
// which the real engine must never be given. Any goroutine.
func (e *Engine) ReentrantDownloadCommands() []engine.DownloadCommand {
	d := e.dl()
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]engine.DownloadCommand{}, d.reentrant...)
}

func (e *Engine) DownloadCommand(id engine.DownloadID, c engine.DownloadCommand) {
	d := e.dl()
	d.mu.Lock()
	if d.telling > 0 {
		d.reentrant = append(d.reentrant, c)
	}
	m := d.running[id]
	d.mu.Unlock()
	failed := m != nil && m.d.State == engine.DownloadFailed
	waiting := m != nil && (m.d.State == engine.DownloadWaiting || m.d.State == engine.DownloadWaitingWiFi)
	if m == nil || m.d.State != engine.DownloadProgress && !waiting && c != engine.DownloadRemove && !(failed && c == engine.DownloadResume) {
		return
	}
	switch c {
	case engine.DownloadCancel:
		m.d.State = engine.DownloadCancelled
	case engine.DownloadPause:
		m.d.Paused = true
	case engine.DownloadResume:
		// A failed or waiting one picks up where it got to, as content resumes one.
		m.d.Paused, m.d.State, m.d.Reason = false, engine.DownloadProgress, ""
		e.step(m, downloadSize)
	case engine.DownloadRemove:
		m.stop = true
		d.mu.Lock()
		delete(d.running, id)
		d.mu.Unlock()
		return
	}
	e.told(m.d)
}

// stallDownloads stops every running download's bytes where they are, still running.
func (e *Engine) stallDownloads() {
	d := e.dl()
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, m := range d.running {
		if m.d.State == engine.DownloadProgress {
			m.stalled = true
		}
	}
}

// stepStalled brings every stalled running download's bytes on by n, still stalled, short of
// its end: a slow connection, a step at a time, for its speed and time left.
func (e *Engine) stepStalled(n int64) {
	e.Post(func() {
		d := e.dl()
		d.mu.Lock()
		var stepped []engine.Download
		for _, m := range d.running {
			if m.stalled && m.d.State == engine.DownloadProgress && !m.d.Paused {
				m.d.Received = min(m.d.Received+n, downloadSize-1)
				stepped = append(stepped, m.d)
			}
		}
		d.mu.Unlock()
		for _, s := range stepped {
			e.told(s)
		}
	})
}

// failDownloads fails every running download where it got to, as the engine does to one
// whose connection died, across a sleep, once content's own resumes gave up.
func (e *Engine) failDownloads() {
	d := e.dl()
	d.mu.Lock()
	var failing []*mockDownload
	for _, m := range d.running {
		if m.d.State == engine.DownloadProgress {
			m.d.State, m.d.Reason = engine.DownloadFailed, "connection"
			failing = append(failing, m)
		}
	}
	d.mu.Unlock()
	for _, m := range failing {
		e.told(m.d)
	}
}

// loseNetwork makes every running download wait for a network, for Wi-Fi alone when wifi, as
// a phone's engine does when its network goes.
func (e *Engine) loseNetwork(wifi bool) {
	d := e.dl()
	d.mu.Lock()
	var waiting []engine.Download
	for _, m := range d.running {
		if m.d.State == engine.DownloadProgress && !m.d.Paused {
			m.d.State, m.stalled = engine.DownloadWaiting, true
			if wifi {
				m.d.State = engine.DownloadWaitingWiFi
			}
			waiting = append(waiting, m.d)
		}
	}
	d.mu.Unlock()
	for _, w := range waiting {
		e.told(w)
	}
}

// findNetwork runs every waiting download again, still short of its end, as the engine does
// once there is a network.
func (e *Engine) findNetwork() {
	d := e.dl()
	d.mu.Lock()
	var going []engine.Download
	for _, m := range d.running {
		if m.d.State == engine.DownloadWaiting || m.d.State == engine.DownloadWaitingWiFi {
			m.d.State = engine.DownloadProgress
			going = append(going, m.d)
		}
	}
	d.mu.Unlock()
	for _, g := range going {
		e.told(g)
	}
}

func (e *Engine) ShowDownload(id int, n engine.Download) {
	d := e.dl()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.notices = append(d.notices, n)
}

// Notices is what ShowDownload was asked to show, in order.
func (e *Engine) Notices() []engine.Download {
	d := e.dl()
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]engine.Download(nil), d.notices...)
}

// Started is each download as it started, in order: its address and the page it came from.
func (e *Engine) Started() []engine.Download {
	d := e.dl()
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]engine.Download(nil), d.started...)
}
