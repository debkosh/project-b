package open

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>
#include "open_darwin.h"
*/
import "C"

import (
	"os"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/debkosh/project-b/oskit"
)

// mac is the Mac's: NSWorkspace opens and reveals, and is asked about and set as the default
// browser, which macOS asks the person; NSApp's delegate takes the links macOS hands the app.
type mac struct {
	asking oskit.Question
	links  links
	opens  waits
	again  atomic.Pointer[func()]
}

var the = &mac{}

// New is this OS's Opener.
func New() Opener { return the }

func withPath(path string, call func(*C.char)) {
	c := C.CString(path)
	defer C.free(unsafe.Pointer(c))
	call(c)
}

func (m *mac) OpenFile(path string)               { withPath(path, func(c *C.char) { C.oskit_open_file(c) }) }
func (m *mac) Reveal(path string)                 { withPath(path, func(c *C.char) { C.oskit_open_reveal(c) }) }
func (m *mac) Exists(path string) bool            { return onDisk(path) }
func (m *mac) Read(path string) (*os.File, error) { return os.Open(path) }

// dateSettings is System Settings' Date & Time.
const dateSettings = "x-apple.systempreferences:com.apple.Date-Time-Settings.extension"

func (m *mac) OpenDateSettings() { m.OpenLink(dateSettings, func(bool) {}) }

// OpenLink: macOS has no intent: links, which no app takes.
func (m *mac) OpenLink(link string, answered func(bool)) {
	id := m.opens.add(answered)
	if isIntent(link) {
		m.opens.answer(id, false)
		return
	}
	withPath(link, func(c *C.char) { C.oskit_open_link(C.longlong(id), c) })
}

// oskitOpenLinkOpened is macOS's answer to OpenLink id, on the main thread.
//
//export oskitOpenLinkOpened
func oskitOpenLinkOpened(id C.longlong, opened C.int) { the.opens.answer(int64(id), opened != 0) }

func (m *mac) IsDefaultBrowser() bool { return C.oskit_open_is_default_browser() != 0 }

func (m *mac) AskDefaultBrowser(answered func(bool)) {
	m.asking.Ask(answered, func() { C.oskit_open_ask_default_browser() })
}

func (m *mac) OnOpenURLs(opened func(urls []string)) {
	m.links.set(opened)
	C.oskit_open_receive_links()
}

func (m *mac) OnReopened(reopened func()) {
	m.again.Store(&reopened)
	C.oskit_open_receive_links()
}

// oskitOpenReopened is macOS opening the app while it runs, on the main thread.
//
//export oskitOpenReopened
func oskitOpenReopened() {
	if reopened := the.again.Load(); reopened != nil {
		oskit.Post(*reopened)
	}
}

// oskitOpenDefaultBrowser is macOS's answer to AskDefaultBrowser, on the main thread.
//
//export oskitOpenDefaultBrowser
func oskitOpenDefaultBrowser(yes C.int) { the.asking.Answer(yes != 0) }

// oskitOpenURLs is the links and files macOS hands the app, one per line, on the main thread.
//
//export oskitOpenURLs
func oskitOpenURLs(urls *C.char) { the.links.open(strings.Split(C.GoString(urls), "\n")) }
