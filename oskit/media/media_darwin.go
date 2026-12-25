package media

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AVFoundation -framework AppKit -framework CoreLocation
#include "media_darwin.h"
*/
import "C"

import "slices"

// mac is macOS's Privacy & Security, through AVCaptureDevice and CLLocationManager: it asks the person once for each
// kind, then answers from the settings.
type mac struct {
	asking  asking
	returns returns
}

var the = &mac{}

// New is this OS's Media.
func New() Media { return the }

func code(kind string) C.int {
	switch kind {
	case Microphone:
		return 1
	case Location:
		return 2
	}
	return 0
}

func (m *mac) Allowed(kind string) bool { return C.oskit_media_allowed(code(kind)) != 0 }

func (m *mac) Off(kind string) bool {
	return kind == Location && C.oskit_media_location_services() == 0
}

func (m *mac) Ask(kinds []string, answered func(map[string]bool)) {
	m.asking.ask(answered, func() {
		yes := func(kind string) C.int {
			if slices.Contains(kinds, kind) {
				return 1
			}
			return 0
		}
		C.oskit_media_ask(yes(Camera), yes(Microphone), yes(Location))
	})
}

func (m *mac) OpenSettings(kind string) { C.oskit_media_open_settings(code(kind)) }

func (m *mac) OnReturn(returned func()) {
	m.returns.set(returned)
	C.oskit_media_watch_return()
}

// oskitMediaAnswered is macOS's answer, every kind as they stand now, on the main thread.
//
//export oskitMediaAnswered
func oskitMediaAnswered(camera, microphone, location C.int) {
	the.asking.answer(map[string]bool{Camera: camera != 0, Microphone: microphone != 0, Location: location != 0})
}

// oskitMediaReturned is the app becoming active, on the main thread.
//
//export oskitMediaReturned
func oskitMediaReturned() { the.returns.fire() }
