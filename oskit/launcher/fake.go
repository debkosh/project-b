package launcher

import "sync"

// Fake keeps the entries, for tests.
type Fake struct {
	mu      sync.Mutex
	entries map[string]Entry
	none    bool
	answer  Answer
	opened  func(string)
	badges  map[string]int64
}

// NewFake returns a Fake with no entry.
func NewFake() *Fake { return &Fake{entries: map[string]Entry{}, badges: map[string]int64{}} }

// SetNone makes it an OS with no launchers, or one with them again.
func (f *Fake) SetNone(none bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.none = none
}

func (f *Fake) Works() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.none
}

// SetAnswer is what becomes of each entry from now on.
func (f *Fake) SetAnswer(a Answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answer = a
}

func (f *Fake) Set(e Entry, answered func(Answer)) {
	f.mu.Lock()
	a := f.answer
	if a == Added {
		f.entries[e.ID] = e
	}
	f.mu.Unlock()
	answered(a)
}

func (f *Fake) Remove(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.entries, id)
}

func (f *Fake) OnOpened(opened func(id string)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = opened
}

// Window is as Linux's, for an app called app.
func (f *Fake) Window(id string) string { return "app.app." + id }

func (f *Fake) SetBadge(id string, count int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.badges[id] = count
}

// Badge is the count SetBadge last gave the entry called id.
func (f *Fake) Badge(id string) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.badges[id]
}

// Open is the person opening the entry called id on Android.
func (f *Fake) Open(id string) {
	f.mu.Lock()
	opened := f.opened
	f.mu.Unlock()
	opened(id)
}

// Get is the entry called id.
func (f *Fake) Get(id string) (Entry, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.entries[id]
	return e, ok
}
