package translate

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// release serves a catalogue of the given directions, each with a model and a vocabulary
// of made-up bytes, signed with a key of its own, and counts the requests for each file.
type release struct {
	srv   *httptest.Server
	key   ed25519.PublicKey
	mu    sync.Mutex
	files map[string][]byte
	gets  map[string]int
	hold  chan struct{} // when set, model files wait on it
}

func newRelease(t *testing.T, dirs ...string) *release {
	r := &release{files: map[string][]byte{}, gets: map[string]int{}}
	pub, priv, _ := ed25519.GenerateKey(nil)
	r.key = pub
	enc, _ := zstd.NewWriter(nil)
	cat := Catalog{Format: 1, Directions: map[string]Direction{}}
	for _, d := range dirs {
		from, to, _ := SplitDirection(d)
		v := Variant{Version: "3.0", Architecture: "tiny", Files: map[string]File{}}
		for _, typ := range []string{"model", "vocab"} {
			raw := []byte(strings.Repeat(d+" "+typ+" ", 5000))
			z := enc.EncodeAll(raw, nil)
			name := d + "-" + typ + ".zst"
			r.files[name] = z
			v.Files[typ] = File{File: name, SHA256: sum(z), Size: int64(len(z)), Name: typ + ".bin", UnpackedSHA: sum(raw), UnpackedSize: int64(len(raw))}
		}
		cat.Directions[d] = Direction{From: from, To: to, Variants: []Variant{v}}
	}
	cb, _ := json.Marshal(cat)
	r.files["catalog.json"] = cb
	r.files["catalog.json.sig"] = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, cb)))
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		name := strings.TrimPrefix(req.URL.Path, "/")
		r.mu.Lock()
		r.gets[name]++
		b, ok := r.files[name]
		hold := r.hold
		r.mu.Unlock()
		if !ok {
			http.NotFound(w, req)
			return
		}
		if hold != nil && strings.HasSuffix(name, "-model.zst") {
			w.Write(b[:10])
			w.(http.Flusher).Flush()
			select {
			case <-hold:
			case <-req.Context().Done():
				return
			}
			b = b[10:]
		}
		w.Write(b)
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *release) manager(t *testing.T, dir string) *Manager {
	m := New(Setup{Dir: dir, BaseURL: r.srv.URL + "/", Key: r.key, Idle: time.Hour})
	t.Cleanup(m.Stop)
	return m
}

// A language downloads both its directions with English, with progress to the whole
// size; the page then translates, through English between two other languages, with the
// tags kept; a second download fetches nothing; Remove deletes the files.
func TestALanguageDownloadsAndTranslates(t *testing.T) {
	r := newRelease(t, "ja-en", "en-ja", "de-en", "en-de", "id-en")
	m := r.manager(t, t.TempDir())
	if _, err := m.Translate("ja", "en", []string{"x"}, false); err != ErrNotDownloaded {
		t.Fatalf("before the download: %v, want ErrNotDownloaded", err)
	}
	var last, total int64
	for _, l := range []string{"ja", "de"} {
		if err := m.Download(context.Background(), l, func(d, t int64) { last, total = d, t }); err != nil {
			t.Fatal(err)
		}
	}
	if total == 0 || last != total || total != m.DownloadSize("de") {
		t.Fatalf("progress ended at %d of %d, want the language's size %d", last, total, m.DownloadSize("de"))
	}
	if got := m.Languages(); strings.Join(got, " ") != "de en ja" {
		t.Fatalf("languages %v: Indonesian has only one direction, so isn't one", got)
	}
	if !m.Downloaded("ja") || m.Downloaded("id") || !m.Downloaded("en") {
		t.Fatal("Downloaded is wrong")
	}
	out, err := m.Translate("ja", "de", []string{`今日は <a href="#x">世界</a>`}, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := `[de] [en] 今日は <a href="#x">[de] [en] 世界</a>`; out[0] != want {
		t.Fatalf("got %q, want %q", out[0], want)
	}
	open := m.Open()
	sort.Strings(open)
	if strings.Join(open, " ") != "en-de ja-en" {
		t.Fatalf("open %v, want the two directions it went through", open)
	}

	before := r.gets["ja-en-model.zst"]
	if err := m.Download(context.Background(), "ja", nil); err != nil || r.gets["ja-en-model.zst"] != before {
		t.Fatalf("a second download fetched again (%v)", err)
	}
	if err := m.Remove("ja"); err != nil || m.Downloaded("ja") {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.store.Dir, "ja-en")); !os.IsNotExist(err) {
		t.Fatal("ja-en's folder is still there")
	}
}

// A file that isn't the catalogue's is thrown away and the language isn't downloaded; a
// catalogue signed with another key is refused.
func TestOnlyCheckedFilesAndCataloguesAreTaken(t *testing.T) {
	r := newRelease(t, "ja-en", "en-ja")
	r.files["en-ja-vocab.zst"] = append([]byte{}, r.files["ja-en-vocab.zst"]...)
	m := r.manager(t, t.TempDir())
	if err := m.Download(context.Background(), "ja", nil); err == nil || !strings.Contains(err.Error(), "catalogue names") {
		t.Fatalf("a wrong file: %v", err)
	}
	if m.Downloaded("ja") {
		t.Fatal("a language with a wrong file counts as downloaded")
	}
	entries, _ := os.ReadDir(filepath.Join(m.store.Dir, "en-ja"))
	if len(entries) != 0 {
		t.Fatalf("the failed download left %v", entries)
	}

	other, _, _ := ed25519.GenerateKey(nil)
	m2 := New(Setup{Dir: t.TempDir(), BaseURL: r.srv.URL + "/", Key: other})
	defer m2.Stop()
	if err := m2.Refresh(context.Background()); err == nil || m2.Catalog() != nil {
		t.Fatalf("a catalogue signed with another key was taken (%v)", err)
	}
}

// Cancel stops a download midway, and leaves nothing behind.
func TestADownloadCancels(t *testing.T) {
	r := newRelease(t, "ja-en", "en-ja")
	r.hold = make(chan struct{})
	defer close(r.hold)
	m := r.manager(t, t.TempDir())
	started := make(chan struct{})
	var once sync.Once
	errc := make(chan error, 1)
	go func() {
		errc <- m.Download(context.Background(), "ja", func(d, t int64) { once.Do(func() { close(started) }) })
	}()
	<-started
	m.Cancel("ja")
	select {
	case err := <-errc:
		if err != ErrCancelled {
			t.Fatalf("got %v, want ErrCancelled", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the download didn't stop")
	}
	if m.Downloaded("ja") {
		t.Fatal("a cancelled language counts as downloaded")
	}
}

// At most MaxOpen models are open, the least recently used closing first, and a model
// unused for Idle closes; a translation after either opens it again.
func TestModelsCloseWhenIdleOrCrowded(t *testing.T) {
	r := newRelease(t, "ja-en", "en-ja", "de-en", "en-de")
	m := New(Setup{Dir: t.TempDir(), BaseURL: r.srv.URL + "/", Key: r.key, Idle: 200 * time.Millisecond})
	defer m.Stop()
	for _, l := range []string{"ja", "de"} {
		if err := m.Download(context.Background(), l, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"ja-en", "en-de", "de-en"} {
		from, to, _ := SplitDirection(d)
		if _, err := m.Translate(from, to, []string{"x"}, false); err != nil {
			t.Fatal(err)
		}
	}
	open := m.Open()
	sort.Strings(open)
	if strings.Join(open, " ") != "de-en en-de" {
		t.Fatalf("open %v, want the two used last", open)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(m.Open()) > 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if len(m.Open()) != 0 {
		t.Fatalf("still open after the idle time: %v", m.Open())
	}
	if out, err := m.Translate("de", "en", []string{"x"}, false); err != nil || out[0] != "[en] x" {
		t.Fatalf("after closing: %v %v", out, err)
	}
}

func TestCanonicalAndDetect(t *testing.T) {
	for in, want := range map[string]string{"ja-JP": "ja", "zh-TW": "zh-Hant", "zh-Hant-HK": "zh-Hant", "zh": "zh-Hans",
		"zh_CN": "zh-Hans", "no": "nb", "in": "id", "EN-us": "en", "x": "", "": ""} {
		if got := Canonical(in); got != want {
			t.Errorf("Canonical(%q) = %q, want %q", in, got, want)
		}
	}
	f := Fake{}
	for text, want := range map[string]string{"これは日本語です": "ja", "自行车是一种车": "zh-Hans", "Das ist der Hund und die Katze": "de",
		"Ini adalah sepeda yang bagus dan murah": "id", "12345": ""} {
		if got := f.Detect(text, ""); got != want {
			t.Errorf("Detect(%q) = %q, want %q", text, got, want)
		}
	}
	if f.Detect("anything", "ja-JP") != "ja" {
		t.Error("the declared language isn't taken")
	}
}

// A translation from Japanese into English has a space between its sentences, which the
// engine joins with Japanese's nothing; one into Japanese, and one from German, are left
// as they are.
func TestSentencesFromJapaneseAreSpaced(t *testing.T) {
	m := New(Pretend(t.TempDir(), []string{"ja", "de"}, nil))
	m.s.Library = spacer{}
	got, err := m.Translate("ja", "en", []string{`Bring an umbrella.The weather "clears."Then <b i="0">Monday</b>.`}, true)
	if err != nil || got[0] != `Bring an umbrella. The weather "clears." Then <b i="0">Monday</b>.` {
		t.Fatalf("ja to en: %q %v", got, err)
	}
	for _, d := range [][2]string{{"en", "ja"}, {"de", "en"}} {
		got, err = m.Translate(d[0], d[1], []string{"One.Two"}, false)
		if err != nil || got[0] != "One.Two" {
			t.Fatalf("%s to %s: %q %v", d[0], d[1], got, err)
		}
	}
}

// spacer is a library whose models give back what they are given.
type spacer struct{}

func (spacer) Detect(string, string) string { return "" }
func (spacer) Open(string) (Model, error)   { return same{}, nil }

type same struct{}

func (same) Translate(b []string, _ bool) ([]string, error) { return append([]string(nil), b...), nil }
func (same) Close()                                         {}
