package open

import (
	"os"
	"sync"

	"github.com/debkosh/project-b/oskit"
)

// Fake is an Opener for tests: it keeps what it was asked to open, and is the default browser
// when the test says, or once asked unless the test has the person say no.
type Fake struct {
	mu              sync.Mutex
	opened, shown   []string
	isDefault, deny bool
	urls            func([]string)
	// links are what OpenLink was given, and noApps whether no app takes them.
	links  []string
	noApps bool
	// gone are the files Exists says aren't there.
	gone map[string]bool
	// dateSettings is how many times OpenDateSettings ran.
	dateSettings int
}

var _ Opener = (*Fake)(nil)

func (f *Fake) OpenFile(path string) { f.mu.Lock(); f.opened = append(f.opened, path); f.mu.Unlock() }
func (f *Fake) Reveal(path string)   { f.mu.Lock(); f.shown = append(f.shown, path); f.mu.Unlock() }

// Exists says every file is there but those Delete took away.
func (f *Fake) Exists(path string) bool { f.mu.Lock(); defer f.mu.Unlock(); return !f.gone[path] }

// Read opens the file at path, which a test wrote.
func (f *Fake) Read(path string) (*os.File, error) { return os.Open(path) }

// Delete takes a file away, as the person deleting it in the OS's file manager.
func (f *Fake) Delete(path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone == nil {
		f.gone = map[string]bool{}
	}
	f.gone[path] = true
}

// Opened and Shown are the files OpenFile and Reveal were given.
func (f *Fake) Opened() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.opened...)
}
func (f *Fake) Shown() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.shown...)
}

func (f *Fake) IsDefaultBrowser() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.isDefault }

// SetDefaultBrowser makes the app the default browser or not, as the OS's settings would; Deny
// has the person say no when asked.
func (f *Fake) SetDefaultBrowser(is bool) { f.mu.Lock(); f.isDefault = is; f.mu.Unlock() }
func (f *Fake) Deny(no bool)              { f.mu.Lock(); f.deny = no; f.mu.Unlock() }

func (f *Fake) AskDefaultBrowser(answered func(bool)) {
	f.mu.Lock()
	if !f.deny {
		f.isDefault = true
	}
	is := f.isDefault
	f.mu.Unlock()
	oskit.Post(func() { answered(is) })
}

func (f *Fake) OnOpenURLs(opened func([]string)) { f.mu.Lock(); f.urls = opened; f.mu.Unlock() }

// OnReopened: the fake is never opened again.
func (f *Fake) OnReopened(func()) {}

// Hand is the OS handing the running app urls.
func (f *Fake) Hand(urls []string) {
	f.mu.Lock()
	opened := f.urls
	f.mu.Unlock()
	if opened != nil {
		oskit.Post(func() { opened(urls) })
	}
}

// OpenLink keeps link, and says an app took it unless NoApps says none here does.
func (f *Fake) OpenLink(link string, answered func(bool)) {
	f.mu.Lock()
	f.links = append(f.links, link)
	opened := !f.noApps
	f.mu.Unlock()
	oskit.Post(func() { answered(opened) })
}

// Links are the links OpenLink was given. NoApps has no app take them, as on a device with
// none for them.
func (f *Fake) Links() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.links...)
}
func (f *Fake) NoApps(none bool) { f.mu.Lock(); f.noApps = none; f.mu.Unlock() }

func (f *Fake) OpenDateSettings() { f.mu.Lock(); f.dateSettings++; f.mu.Unlock() }

// DateSettingsOpened is how many times OpenDateSettings ran.
func (f *Fake) DateSettingsOpened() int { f.mu.Lock(); defer f.mu.Unlock(); return f.dateSettings }
