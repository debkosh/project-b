package launcher

import "sync"

// Fake keeps the entries, for tests.
type Fake struct {
	mu      sync.Mutex
	entries map[string]Entry
	none    bool
	opened  func(string)
}

// NewFake returns a Fake with no entry.
func NewFake() *Fake { return &Fake{entries: map[string]Entry{}} }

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

func (f *Fake) Set(e Entry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries[e.ID] = e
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
