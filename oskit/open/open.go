// Package open is opening what the app has in the OS's own apps: a file in the app for its
// type, a file shown in the file manager, and whether the app is the default browser, which
// the OS hands links to.
package open

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"sync"

	"github.com/debkosh/project-b/oskit"
)

// Opener is the OS's way to open things.
type Opener interface {
	// OpenFile opens the file in the OS's app for it. Reveal shows it in the file manager:
	// Finder on the Mac, the Downloads app on a phone, the desktop's file manager on Linux.
	OpenFile(path string)
	Reveal(path string)
	// Exists says whether a file the app saved is still there: a path, in the file system; on
	// Android a content:// address, by its row in the shared store, which a file deleted in
	// the Files app or any other takes away. What the OS won't say counts as there.
	Exists(path string) bool
	// Read opens a file the app saved for reading: a path, in the file system; on Android a
	// content:// address too, from the shared store.
	Read(path string) (*os.File, error)
	// IsDefaultBrowser says whether the app is the default browser now. AskDefaultBrowser asks
	// the OS to make it so, which asks the person: macOS's question, Android's sheet; Linux has
	// no way, and answers no. answered runs once, through oskit.Post.
	IsDefaultBrowser() bool
	AskDefaultBrowser(answered func(isDefault bool))
	// OnOpenURLs is how links and files the OS hands a running app reach it. Set once, as the
	// app starts. Linux hands them on the command line instead, and calls it never.
	OnOpenURLs(opened func(urls []string))
	// OnReopened is how the app hears it was opened again while it runs, with nothing to open:
	// on the Mac from its Dock icon, Finder or Spotlight, where no second copy starts. macOS
	// brings the app's windows forward itself. On Android it is a tap on the app's own icon.
	// Linux calls it never. Set once, as the app starts.
	OnReopened(reopened func())
	// OpenLink hands a link that isn't the web's to the app the OS has for it: tel:, mailto:,
	// geo:, another app's own scheme, and on Android an intent: link, which names the app and
	// what it opens. answered says whether an app took it, through oskit.Post. Android starts
	// only what a link may start, never the app itself, and a web address in an intent: link
	// only in an app that isn't a browser. The Mac and Linux have no intent: links, and answer
	// false; Linux's portal takes any other and asks the person itself when nothing opens it,
	// so it answers true once the portal has the link.
	OpenLink(link string, answered func(opened bool))
	// OpenDateSettings opens the OS's date and time settings, for a clock that is wrong:
	// System Settings' Date & Time on the Mac, Android's Date & time. Linux has no one place
	// for them, and does nothing.
	OpenDateSettings()
}

// waits are OpenLink's answers to come, by a number that goes to the OS and comes back with
// its answer.
type waits struct {
	mu   sync.Mutex
	last int64
	by   map[int64]func(bool)
}

func (w *waits) add(answered func(bool)) int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.by == nil {
		w.by = map[int64]func(bool){}
	}
	w.last++
	w.by[w.last] = answered
	return w.last
}

// answer runs the answer waiting under id once, through oskit.Post.
func (w *waits) answer(id int64, v bool) {
	w.mu.Lock()
	answered := w.by[id]
	delete(w.by, id)
	w.mu.Unlock()
	if answered != nil {
		oskit.Post(func() { answered(v) })
	}
}

// links holds OnOpenURLs' func, and the links that came before it, as a link that started the
// app.
type links struct {
	mu     sync.Mutex
	opened func([]string)
	early  [][]string
}

func (l *links) set(opened func([]string)) {
	l.mu.Lock()
	l.opened = opened
	early := l.early
	l.early = nil
	l.mu.Unlock()
	for _, urls := range early {
		oskit.Post(func() { opened(urls) })
	}
}

func (l *links) open(urls []string) {
	l.mu.Lock()
	opened := l.opened
	if opened == nil {
		l.early = append(l.early, urls)
	}
	l.mu.Unlock()
	if opened != nil {
		oskit.Post(func() { opened(urls) })
	}
}

// isIntent says whether link is an intent: link, Android's alone.
func isIntent(link string) bool { return strings.HasPrefix(strings.ToLower(link), "intent:") }

// onDisk is Exists for a path in the file system: false only when it is gone.
func onDisk(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}
