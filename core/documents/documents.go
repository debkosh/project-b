// Package documents is the app's side of a document's tab (docs/documents.md): the tab shows a
// viewer in a page the engine seals off, and everything that page says comes through here. A
// file nobody trusts runs in it, so each message is taken as the file's own words: the page gets
// the one file it was opened for and the viewer's own parts, and nothing else, and what it asks
// for happens once for each real press on it.
//
// The viewer is a library of its own, whose built files are in viewer/. Any other that keeps to
// the same messages fits here.
package documents

import (
	"embed"
	"encoding/json"
	"io"
	"maps"
	"net/url"
	"os"
	"slices"

	"projectb/engine"
	"projectb/timeline"
)

//go:embed viewer
var viewer embed.FS

// most is the longest piece of a file one read gives, and waiting how many reads may wait.
const (
	most    = 8 << 20
	waiting = 256
)

// Engine is what documents ask of the engine.
type Engine interface {
	CreateDocumentTab(page []byte) engine.TabID
	SendToDocument(tab engine.TabID, data []byte, binary bool)
	Post(func())
}

// Manager holds the documents open, by tab. Main thread.
type Manager struct {
	e    Engine
	open map[engine.TabID]*document
	// OnLink is asked to open an address the page's reader pressed. The address is an http,
	// https or mailto one, as parsed.
	OnLink func(tab engine.TabID, address *url.URL)
	// OnFailed hears that the viewer couldn't show a file, and why, in the page's words.
	OnFailed func(tab engine.TabID, why string)
	// OnAct hears a press on one of the Actions, by its id.
	OnAct func(tab engine.TabID, id string)
	// OnFound hears a search's answer: how many matches, and which is shown, from 1.
	OnFound func(tab engine.TabID, request, matches, active int)
	// Look is how the pages are drawn, as the viewer's look message has it. Set once, before a file opens.
	Look func() map[string]any
}

type document struct {
	name  string
	file  *os.File
	size  int64
	ready bool
	// reads are the pieces asked for, given one at a time.
	reads chan func()
	// spent is how many of the page's presses have had their one thing done.
	spent int64
	// given is how many bytes this load of the page has had, and load which load it is.
	given int64
	// edited is whether the page says something filled in isn't saved, and filled whether anything
	// ever was. saving takes the one file Save asked for, and coming says its bytes are the next
	// message.
	edited, filled, coming bool
	saving                 func(file []byte)
	// laid runs as the page says its pages lie ready for paper.
	laid func()
	load int
}

// message is what the page may say; a field it gives another kind of value stops the message.
type message struct {
	T       string `json:"t"`
	ID      int64  `json:"id"`
	From    int64  `json:"from"`
	Length  int64  `json:"length"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Why     string `json:"why"`
	Bytes   bool   `json:"bytes"`
	Edited  bool   `json:"edited"`
	N       int    `json:"n"`
	Of      int    `json:"of"`
}

// Action is a button of ours the viewer draws: its icon is download, print or open.
type Action struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Icon  string `json:"icon"`
}

// Actions are the buttons every document has.
var Actions = []Action{{ID: "save", Title: "Save a copy", Icon: "download"}, {ID: "print", Title: "Print…", Icon: "print"}, {ID: "open", Title: "Open in another app", Icon: "open"}}

// New makes the manager.
func New(e Engine) *Manager {
	return &Manager{e: e, open: map[engine.TabID]*document{}}
}

// Open makes the engine's tab for the file f, called name, and closes f with it. The caller gives
// it a place and loads it.
func (m *Manager) Open(f *os.File, name string) (engine.TabID, error) {
	page, err := viewer.ReadFile("viewer/viewer.html")
	if err != nil {
		f.Close()
		return 0, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return 0, err
	}
	d := &document{name: name, file: f, size: info.Size(), reads: make(chan func(), waiting)}
	go func() {
		for read := range d.reads {
			read()
		}
		f.Close()
	}()
	tab := m.e.CreateDocumentTab(page)
	m.open[tab] = d
	return tab, nil
}

// Loading says a tab's page loads, or loads afresh: it may ask for its file again.
func (m *Manager) Loading(tab engine.TabID) {
	if d := m.open[tab]; d != nil {
		d.ready, d.given = false, 0
		d.edited, d.filled, d.coming, d.saving, d.laid = false, false, false, nil, nil
		d.load++
	}
}

// Closed forgets a tab's document.
func (m *Manager) Closed(tab engine.TabID) {
	if d := m.open[tab]; d != nil {
		delete(m.open, tab)
		close(d.reads)
	}
}

// Message takes what the page of a document's tab says: JSON or bytes, with how many presses
// the page has had, as the engine counts them.
func (m *Manager) Message(tab engine.TabID, data []byte, binary bool, presses int64) {
	d := m.open[tab]
	if d == nil {
		return
	}
	coming := d.coming
	d.coming = false
	if binary {
		if got := d.saving; coming && got != nil {
			d.saving = nil
			got(data)
		}
		return
	}
	// Its id is one of the Actions', where any other message's is a number.
	var act struct{ T, ID string }
	if json.Unmarshal(data, &act) == nil && act.T == "act" {
		if slices.ContainsFunc(Actions, func(a Action) bool { return a.ID == act.ID }) && d.press(presses) {
			m.OnAct(tab, act.ID)
		}
		return
	}
	var msg message
	if json.Unmarshal(data, &msg) != nil {
		return
	}
	switch msg.T {
	case "ready":
		if !d.ready {
			d.ready = true
			m.look(tab)
			m.send(tab, map[string]any{"t": "actions", "actions": Actions})
			m.send(tab, map[string]any{"t": "open", "name": d.name, "type": "", "size": d.size})
		}
	case "read":
		m.read(tab, d, msg)
	case "part":
		b, err := viewer.ReadFile("viewer/" + msg.Name)
		if err == nil && !d.give(int64(len(b))) {
			return
		}
		if err != nil {
			m.send(tab, map[string]any{"t": "bytes", "id": msg.ID, "error": "no such part"})
			return
		}
		m.bytes(tab, msg.ID, b)
	case "shown":
		d.edited, d.filled = msg.Edited, d.filled || msg.Edited
	case "found":
		if msg.N >= 0 && msg.N <= msg.Of {
			m.OnFound(tab, int(msg.ID), msg.Of, msg.N)
		}
	case "printable":
		if ready := d.laid; ready != nil {
			d.laid = nil
			ready()
		}
	case "saved":
		d.coming = msg.Bytes && d.saving != nil
	case "link":
		u, err := url.Parse(msg.Address)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") || !d.press(presses) {
			return
		}
		if m.OnLink != nil {
			m.OnLink(tab, u)
		}
	case "failed":
		timeline.Warnf("documents: tab %d can't show its file", tab)
		if m.OnFailed != nil {
			m.OnFailed(tab, msg.Why)
		}
	}
}

// Edited says whether a tab's document has something filled in that isn't saved, in its page's word.
func (m *Manager) Edited(tab engine.TabID) bool { return m.open[tab] != nil && m.open[tab].edited }

// Filled says whether anything was filled in since its page loaded, saved or not.
func (m *Manager) Filled(tab engine.TabID) bool { return m.open[tab] != nil && m.open[tab].filled }

// Save asks a tab's page for its file with what was filled in. got has the page's bytes once, as a
// file nobody trusts may have written them; not at all when the page doesn't answer, is loaded afresh or is asked again.
func (m *Manager) Save(tab engine.TabID, got func(file []byte)) {
	if d := m.open[tab]; d != nil && d.ready {
		d.saving = got
		m.send(tab, map[string]any{"t": "save"})
	}
}

// Is says whether tab is a document's.
func (m *Manager) Is(tab engine.TabID) bool { return m.open[tab] != nil }

// Find has a tab's page look for text: step 0 is a new search, 1 the next match and -1 the one before.
// Empty text takes the marks away. OnFound gets the answer, with request.
func (m *Manager) Find(tab engine.TabID, request int, text string, step int) {
	if d := m.open[tab]; d != nil && d.ready {
		m.send(tab, map[string]any{"t": "find", "id": request, "text": text, "step": step})
	}
}

// Paper asks a tab's page to lay its pages out for paper, and laid runs once it says they are.
func (m *Manager) Paper(tab engine.TabID, laid func()) {
	if d := m.open[tab]; d != nil && d.ready {
		d.laid = laid
		m.send(tab, map[string]any{"t": "print", "here": true})
	}
}

// Kept tells the page its saved file is stored, so only what is filled in after it isn't.
func (m *Manager) Kept(tab engine.TabID) {
	if m.open[tab] != nil {
		m.send(tab, map[string]any{"t": "kept"})
	}
}

// press spends the page's presses so far, and says whether there was one to spend.
func (d *document) press(presses int64) bool {
	fresh := presses > d.spent
	d.spent = presses
	return fresh
}

// give counts n more bytes for the page, and says whether it may have them. What a page asks
// for waits in memory until it takes it, and one that never does could ask for ever: each load
// gets its file and the viewer's parts twice over, as Try again in the page opens them once more.
func (d *document) give(n int64) bool {
	if d.given+n > 2*(d.size+most) {
		return false
	}
	d.given += n
	return true
}

// read gives a piece of the file, off the main thread, one at a time.
func (m *Manager) read(tab engine.TabID, d *document, msg message) {
	if msg.From < 0 || msg.Length < 0 || msg.Length > most || msg.From > d.size {
		return
	}
	length, load := min(msg.Length, d.size-msg.From), d.load
	if !d.give(length) {
		return
	}
	select {
	case d.reads <- func() {
		b := make([]byte, length)
		n, err := d.file.ReadAt(b, msg.From)
		m.e.Post(func() {
			switch {
			case m.open[tab] != d || d.load != load:
			case err != nil && err != io.EOF:
				m.send(tab, map[string]any{"t": "bytes", "id": msg.ID, "error": "the file can't be read"})
			default:
				m.bytes(tab, msg.ID, b[:n])
			}
		})
	}:
	default:
	}
}

// LookChanged draws the documents open afresh, as Look says now.
func (m *Manager) LookChanged() {
	for tab, d := range m.open {
		if d.ready {
			m.look(tab)
		}
	}
}

func (m *Manager) look(tab engine.TabID) {
	v := map[string]any{"t": "look"}
	maps.Copy(v, m.Look())
	m.send(tab, v)
}

func (m *Manager) send(tab engine.TabID, v map[string]any) {
	b, err := json.Marshal(v)
	if err != nil {
		timeline.Errorf("documents: %v", err)
		return
	}
	m.e.SendToDocument(tab, b, false)
}

// bytes answers a read or a part: the message, then its bytes.
func (m *Manager) bytes(tab engine.TabID, id int64, b []byte) {
	m.send(tab, map[string]any{"t": "bytes", "id": id, "bytes": true})
	m.e.SendToDocument(tab, b, true)
}
