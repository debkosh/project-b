package translate

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

// Setup is what a Manager needs.
type Setup struct {
	// Dir keeps the catalogue and the models, shared by the copy's profiles.
	Dir     string
	Library Library
	// BaseURL is the models release's address; "" fetches nothing (the mock, the tests).
	BaseURL string
	Key     ed25519.PublicKey
	Client  *http.Client
	// Platform picks each direction's variant: "android" or "desktop".
	Platform string
	// Idle closes a model unused this long; MaxOpen is how many may be open at once.
	Idle    time.Duration
	MaxOpen int
	// Every is how often the catalogue is fetched again.
	Every time.Duration
	// Catalog, when set, is the catalogue, never fetched: the mock's (Pretend).
	Catalog *Catalog
}

// Manager is translation's one object: the catalogue, the models on disk, the loaded ones,
// and the downloads in progress. Every method may be called from any goroutine; Translate
// and Download block, so never on the main thread.
type Manager struct {
	s     Setup
	store *Store

	mu        sync.Mutex
	cat       *Catalog
	open      map[string]*loaded
	downloads map[string]context.CancelFunc
	fetched   time.Time
	stopped   bool
}

// loaded is one open model, used by one translation at a time.
type loaded struct {
	use    sync.Mutex
	model  Model
	last   time.Time // under Manager.mu
	timer  *time.Timer
	closed bool // under use
}

// New makes the manager and reads the catalogue it fetched last time, if any.
func New(s Setup) *Manager {
	if s.Library == nil {
		s.Library = Fake{}
	}
	if s.Key == nil {
		s.Key = PublicKey
	}
	if s.Client == nil {
		s.Client = &http.Client{Timeout: 30 * time.Minute}
	}
	if s.Platform == "" {
		s.Platform = "desktop"
	}
	if s.Idle == 0 {
		s.Idle = 5 * time.Minute
	}
	if s.MaxOpen == 0 {
		s.MaxOpen = 2
	}
	if s.Every == 0 {
		s.Every = 24 * time.Hour
	}
	m := &Manager{s: s, store: &Store{Dir: filepath.Join(s.Dir, "models"), BaseURL: s.BaseURL, Client: s.Client},
		open: map[string]*loaded{}, downloads: map[string]context.CancelFunc{}}
	if s.Catalog != nil {
		m.cat = s.Catalog
		return m
	}
	cb, err1 := os.ReadFile(filepath.Join(s.Dir, "catalog.json"))
	sig, err2 := os.ReadFile(filepath.Join(s.Dir, "catalog.json.sig"))
	if err1 == nil && err2 == nil {
		if c, err := Verify(s.Key, cb, sig); err == nil {
			m.cat = c
		}
	}
	return m
}

// SetCatalog puts a catalogue in place of the one fetched: for the mock and the tests.
func (m *Manager) SetCatalog(c *Catalog) {
	m.mu.Lock()
	m.cat = c
	m.mu.Unlock()
}

// Catalog is the catalogue, nil before the first is fetched.
func (m *Manager) Catalog() *Catalog {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cat
}

// Refresh fetches the catalogue when the one it has is older than Every, or it has none.
func (m *Manager) Refresh(ctx context.Context) error {
	m.mu.Lock()
	if m.s.BaseURL == "" || (m.cat != nil && time.Since(m.fetched) < m.s.Every) {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()
	get := func(name string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.s.BaseURL+name, nil)
		if err != nil {
			return nil, err
		}
		resp, err := m.s.Client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %s", name, resp.Status)
		}
		return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	}
	cb, err := get("catalog.json")
	if err != nil {
		return err
	}
	sig, err := get("catalog.json.sig")
	if err != nil {
		return err
	}
	c, err := Verify(m.s.Key, cb, sig)
	if err != nil {
		return err
	}
	os.MkdirAll(m.s.Dir, 0o700)
	os.WriteFile(filepath.Join(m.s.Dir, "catalog.json"), cb, 0o600)
	os.WriteFile(filepath.Join(m.s.Dir, "catalog.json.sig"), sig, 0o600)
	m.mu.Lock()
	m.cat, m.fetched = c, time.Now()
	m.mu.Unlock()
	return nil
}

// Languages are the languages it can translate, English among them; none before the
// catalogue.
func (m *Manager) Languages() []string {
	if c := m.Catalog(); c != nil {
		return c.Languages()
	}
	return nil
}

// Detect is the language of a page's text, given the one it declares.
func (m *Manager) Detect(text, declared string) string {
	return m.s.Library.Detect(text, declared)
}

// directions are a language's two directions with English; none for English.
func directions(lang string) []string {
	if lang == Pivot {
		return nil
	}
	return []string{lang + "-" + Pivot, Pivot + "-" + lang}
}

// Downloaded says whether both of a language's directions are on disk.
func (m *Manager) Downloaded(lang string) bool {
	for _, d := range directions(lang) {
		if _, _, ok := m.store.Installed(d); !ok {
			return false
		}
	}
	return true
}

// DownloadSize is the bytes a language downloads, 0 for one the catalogue lacks.
func (m *Manager) DownloadSize(lang string) int64 {
	c := m.Catalog()
	if c == nil {
		return 0
	}
	var n int64
	for _, d := range directions(lang) {
		v, ok := c.Directions[d].For(m.s.Platform)
		if !ok {
			return 0
		}
		n += v.Size()
	}
	return n
}

// DiskSize is the bytes a language's files take.
func (m *Manager) DiskSize(lang string) int64 {
	var n int64
	for _, d := range directions(lang) {
		n += m.store.Size(d)
	}
	return n
}

// ErrCancelled is a download's answer when it was cancelled.
var ErrCancelled = errors.New("cancelled")

// Download fetches both of a language's directions with English, those not already on
// disk at the catalogue's version, reporting bytes done of the total to progress. It
// blocks until done, failed or cancelled (Cancel); a language already downloading answers
// at once with an error.
func (m *Manager) Download(ctx context.Context, lang string, progress func(done, total int64)) error {
	if err := m.Refresh(ctx); err != nil && m.Catalog() == nil {
		return fmt.Errorf("the list of languages: %v", err)
	}
	c := m.Catalog()
	if c == nil {
		return errors.New("no list of languages yet")
	}
	type job struct {
		dir string
		v   Variant
	}
	var jobs []job
	var total int64
	for _, d := range directions(lang) {
		v, ok := c.Directions[d].For(m.s.Platform)
		if !ok {
			return fmt.Errorf("no models for %s", d)
		}
		if _, have, ok := m.store.Installed(d); ok && have.Key() == v.Key() {
			continue
		}
		jobs = append(jobs, job{d, v})
		total += v.Size()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m.mu.Lock()
	if _, busy := m.downloads[lang]; busy || m.stopped {
		m.mu.Unlock()
		return errors.New("already downloading")
	}
	m.downloads[lang] = cancel
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.downloads, lang)
		m.mu.Unlock()
	}()
	var done int64
	for _, j := range jobs {
		err := m.store.Download(ctx, j.dir, j.v, func(n int64) {
			if progress != nil {
				progress(done+n, total)
			}
		})
		if ctx.Err() != nil {
			return ErrCancelled
		}
		if err != nil {
			return err
		}
		done += j.v.Size()
		m.closeModel(j.dir)
	}
	if progress != nil {
		progress(total, total)
	}
	return nil
}

// Cancel stops a language's download.
func (m *Manager) Cancel(lang string) {
	m.mu.Lock()
	cancel := m.downloads[lang]
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Remove deletes a language's files, closing its models first.
func (m *Manager) Remove(lang string) error {
	for _, d := range directions(lang) {
		m.closeModel(d)
		if err := m.store.Remove(d); err != nil {
			return err
		}
	}
	return nil
}

// Translate translates blocks from one language into another, through English when
// neither is English. It loads the models it needs and keeps them open until Idle passes
// unused; ErrNotDownloaded when one isn't on disk.
func (m *Manager) Translate(from, to string, blocks []string, html bool) ([]string, error) {
	for _, d := range Route(from, to) {
		var out []string
		for {
			l, err := m.model(d)
			if err != nil {
				return nil, err
			}
			l.use.Lock()
			if l.closed {
				// Closed between finding it and taking it: open it again.
				l.use.Unlock()
				continue
			}
			out, err = l.model.Translate(blocks, html)
			l.use.Unlock()
			if err != nil {
				return nil, err
			}
			break
		}
		blocks = out
	}
	if unspaced(from) && !unspaced(to) {
		for i, b := range blocks {
			blocks[i] = sentenceGap.ReplaceAllString(b, "$1 $2")
		}
	}
	return blocks, nil
}

// unspaced is whether a language's text puts nothing between sentences: a translation
// from it joins its sentences with nothing either, "go out.The weather", which a space
// mends for a language that has them.
func unspaced(lang string) bool {
	return lang == "ja" || lang == "zh-Hans" || lang == "zh-Hant"
}

// sentenceGap is a sentence's end, with any closing quote or bracket, run into the next
// sentence's capital.
var sentenceGap = regexp.MustCompile(`([.!?]["'”’)]?)(\p{Lu})`)

// model is a direction's open model, opening it, and closing the least used other when
// MaxOpen are open.
func (m *Manager) model(d string) (*loaded, error) {
	m.mu.Lock()
	if l, ok := m.open[d]; ok {
		l.timer.Reset(m.s.Idle)
		l.last = time.Now()
		m.mu.Unlock()
		return l, nil
	}
	m.mu.Unlock()
	folder, _, ok := m.store.Installed(d)
	if !ok {
		return nil, ErrNotDownloaded
	}
	model, err := m.s.Library.Open(folder)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if l, ok := m.open[d]; ok {
		// Another translation opened it meanwhile.
		m.mu.Unlock()
		model.Close()
		return l, nil
	}
	for len(m.open) >= m.s.MaxOpen {
		oldest := ""
		for k, l := range m.open {
			if oldest == "" || l.last.Before(m.open[oldest].last) {
				oldest = k
			}
		}
		m.dropLocked(oldest)
	}
	l := &loaded{model: model, last: time.Now()}
	l.timer = time.AfterFunc(m.s.Idle, func() { m.closeModel(d) })
	m.open[d] = l
	m.mu.Unlock()
	return l, nil
}

func (m *Manager) closeModel(d string) {
	m.mu.Lock()
	m.dropLocked(d)
	m.mu.Unlock()
}

// dropLocked takes a model out of the open ones and closes it once no translation is using
// it.
func (m *Manager) dropLocked(d string) {
	l, ok := m.open[d]
	if !ok {
		return
	}
	delete(m.open, d)
	l.timer.Stop()
	go func() {
		l.use.Lock()
		l.model.Close()
		l.closed = true
		l.use.Unlock()
	}()
}

// Open says which directions are loaded, for the tests.
func (m *Manager) Open() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for d := range m.open {
		out = append(out, d)
	}
	return out
}

// Stop cancels the downloads and closes every model.
func (m *Manager) Stop() {
	m.mu.Lock()
	m.stopped = true
	for _, c := range m.downloads {
		c()
	}
	for d := range m.open {
		m.dropLocked(d)
	}
	m.mu.Unlock()
}
