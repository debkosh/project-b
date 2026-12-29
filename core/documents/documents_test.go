package documents

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"projectb/engine"
)

type sent struct {
	data   []byte
	binary bool
}

// fakeEngine runs what is posted when a test asks for it.
type fakeEngine struct {
	page   []byte
	sent   []sent
	posted chan func()
}

func (f *fakeEngine) CreateDocumentTab(page []byte) engine.TabID { f.page = page; return 7 }
func (f *fakeEngine) SendToDocument(_ engine.TabID, data []byte, binary bool) {
	f.sent = append(f.sent, sent{append([]byte(nil), data...), binary})
}
func (f *fakeEngine) Post(do func()) { f.posted <- do }

func open(t *testing.T, content string) (*Manager, *fakeEngine) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.pdf")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeEngine{posted: make(chan func(), 1000)}
	m := New(f)
	m.Look = func() map[string]any { return map[string]any{"theme": "dark"} }
	if _, err := m.Open(file, "a.pdf"); err != nil {
		t.Fatal(err)
	}
	return m, f
}

func say(m *Manager, presses int64, v map[string]any) {
	b, _ := json.Marshal(v)
	m.Message(7, b, false, presses)
}

func TestThePageGetsItsFileAndNothingElse(t *testing.T) {
	m, f := open(t, "hello")
	if len(f.sent) != 0 {
		t.Fatal("the page was told something before it spoke")
	}
	say(m, 0, map[string]any{"t": "ready"})
	say(m, 0, map[string]any{"t": "ready"})
	if len(f.sent) != 3 || !bytes.Contains(f.sent[0].data, []byte(`"theme":"dark"`)) || !bytes.Contains(f.sent[1].data, []byte(`"id":"save"`)) || !bytes.Contains(f.sent[2].data, []byte(`"size":5`)) {
		t.Fatalf("its look, our buttons, then one open, once: %d messages", len(f.sent))
	}
	say(m, 0, map[string]any{"t": "read", "id": 1, "from": 1, "length": 100})
	(<-f.posted)()
	if got := f.sent[len(f.sent)-1]; !got.binary || string(got.data) != "ello" {
		t.Fatalf("read past the end gave %q", got.data)
	}
	n := len(f.sent)
	for _, bad := range []map[string]any{
		{"t": "read", "id": 2, "from": -1, "length": 5},
		{"t": "read", "id": 2, "from": 0, "length": most + 1},
		{"t": "read", "id": 2, "from": 6, "length": 1},
		{"t": "read", "id": "two", "from": 0, "length": 1},
	} {
		say(m, 0, bad)
	}
	if len(f.posted) != 0 || len(f.sent) != n {
		t.Fatal("a bad read was answered")
	}
	for _, name := range []string{"../documents.go", "/etc/passwd", "", "nothing"} {
		say(m, 0, map[string]any{"t": "part", "id": 3, "name": name})
		if got := f.sent[len(f.sent)-1]; got.binary || !bytes.Contains(got.data, []byte("no such part")) {
			t.Fatalf("part %q was given", name)
		}
	}
	say(m, 0, map[string]any{"t": "part", "id": 4, "name": "pdfium.js"})
	if !f.sent[len(f.sent)-1].binary {
		t.Fatal("the viewer's own part wasn't given")
	}
}

func TestOneLinkForEachPress(t *testing.T) {
	m, _ := open(t, "x")
	var got []string
	m.OnLink = func(_ engine.TabID, u *url.URL) { got = append(got, u.String()) }
	link := map[string]any{"t": "link", "address": "https://a.test/"}
	say(m, 0, link)
	say(m, 1, link)
	say(m, 1, link)
	say(m, 2, map[string]any{"t": "link", "address": "javascript:alert(1)"})
	say(m, 3, map[string]any{"t": "link", "address": "file:///etc/passwd"})
	if len(got) != 1 {
		t.Fatalf("one press gave %q", got)
	}
	say(m, 5, link)
	if len(got) != 2 {
		t.Fatalf("the next press gave %q", got)
	}
}

// A flood of reads waits in a queue with an end, and one still under way as the tab closes is
// told to nobody.
func TestReadsEndWithTheTab(t *testing.T) {
	m, f := open(t, "hello")
	for i := range 20000 {
		say(m, 0, map[string]any{"t": "read", "id": i, "from": 0, "length": 5})
	}
	m.Closed(7)
	m.Closed(7)
	before := len(f.sent)
	for len(f.posted) > 0 {
		(<-f.posted)()
	}
	say(m, 0, map[string]any{"t": "read", "id": 1, "from": 0, "length": 5})
	if len(f.sent) != before {
		t.Fatal("a closed document was still answered")
	}
}

// A page that asks without end is given its file and the viewer's parts twice over and no more,
// and a load afresh starts the count again. An answer of the load before isn't the new one's.
func TestEachLoadGetsSoMuchAndNoMore(t *testing.T) {
	m, f := open(t, "hello")
	m.Loading(7)
	given := func() (n int) {
		for range 100 {
			say(m, 0, map[string]any{"t": "part", "id": 1, "name": "pdfium.wasm"})
		}
		for _, s := range f.sent {
			if s.binary {
				n += len(s.data)
			}
		}
		f.sent = nil
		return n
	}
	first := given()
	if first == 0 || first > 2*(5+most) {
		t.Fatalf("a page had %d bytes", first)
	}
	if again := given(); again != 0 {
		t.Fatalf("and then %d more", again)
	}
	m.Loading(7)
	if got := given(); got != first {
		t.Fatalf("loaded afresh it had %d, at first %d", got, first)
	}

	m.Loading(7)
	say(m, 0, map[string]any{"t": "read", "id": 1, "from": 0, "length": 5})
	late := <-f.posted
	m.Loading(7)
	late()
	if len(f.sent) != 0 {
		t.Fatal("the new page heard the old one's answer")
	}
	m.LookChanged()
	if len(f.sent) != 0 {
		t.Fatal("a page that hasn't spoken was told a look")
	}
	say(m, 0, map[string]any{"t": "ready"})
	if len(f.sent) != 3 {
		t.Fatal("the new page wasn't told its look and its file")
	}
	m.LookChanged()
	if len(f.sent) != 4 {
		t.Fatal("a new look didn't reach the page")
	}
}

// Bytes the page made are taken only as the one answer to a save we asked for, right after it says they
// come, and never from the load before.
func TestThePagesBytesAreTakenOnceForASave(t *testing.T) {
	m, f := open(t, "hello")
	var got []string
	save := func() { m.Save(7, func(b []byte) { got = append(got, string(b)) }) }
	give := func(b string) {
		say(m, 0, map[string]any{"t": "saved", "bytes": true})
		m.Message(7, []byte(b), true, 0)
	}
	save()
	give("before it is ready")
	say(m, 0, map[string]any{"t": "ready"})
	give("unasked")
	save()
	if last := f.sent[len(f.sent)-1]; string(last.data) != `{"t":"save"}` {
		t.Fatalf("a save says %s", last.data)
	}
	m.Message(7, []byte("unannounced"), true, 0)
	say(m, 0, map[string]any{"t": "saved", "bytes": true})
	say(m, 0, map[string]any{"t": "shown"})
	m.Message(7, []byte("not right after"), true, 0)
	if len(got) != 0 {
		t.Fatalf("taken: %q", got)
	}
	give("one")
	give("two")
	save()
	m.Loading(7)
	say(m, 0, map[string]any{"t": "ready"})
	give("for the page before")
	if len(got) != 1 || got[0] != "one" {
		t.Fatalf("taken: %q", got)
	}
}

func TestAButtonOfOursNeedsAPress(t *testing.T) {
	m, _ := open(t, "x")
	var got []string
	m.OnAct = func(_ engine.TabID, id string) { got = append(got, id) }
	say(m, 0, map[string]any{"t": "act", "id": "save"})
	say(m, 1, map[string]any{"t": "act", "id": "nothing"})
	say(m, 1, map[string]any{"t": "act", "id": "save"})
	say(m, 1, map[string]any{"t": "act", "id": "open"})
	if len(got) != 1 || got[0] != "save" {
		t.Fatalf("one press gave %q", got)
	}
}
