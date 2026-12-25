package media

/*
#include "media_android.h"
*/
import "C"

import (
	"slices"
	"unsafe"

	"github.com/debkosh/project-b/oskit/internal/jni"
)

// android is Android's runtime permissions, the camera's, the microphone's and location's, through oskit's
// Media.java: Android asks the person, and answers no at once for one refused for good.
type android struct {
	asking  asking
	returns returns
}

var the = &android{}

func init() {
	jni.OnAttach(func(env unsafe.Pointer) { C.oskit_media_register((*C.JNIEnv)(env)) })
}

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

func (a *android) Allowed(kind string) bool {
	yes := false
	jni.Do(func(env unsafe.Pointer) { yes = C.oskit_media_allowed((*C.JNIEnv)(env), code(kind)) != 0 })
	return yes
}

func (a *android) Off(kind string) bool {
	off := false
	if kind == Location {
		jni.Do(func(env unsafe.Pointer) { off = C.oskit_media_location_off((*C.JNIEnv)(env)) != 0 })
	}
	return off
}

func (a *android) Ask(kinds []string, answered func(map[string]bool)) {
	wants := func(kind string) C.int {
		if slices.Contains(kinds, kind) {
			return 1
		}
		return 0
	}
	a.asking.ask(answered, func() {
		if !jni.Do(func(env unsafe.Pointer) {
			C.oskit_media_ask((*C.JNIEnv)(env), wants(Camera), wants(Microphone), wants(Location))
		}) {
			a.asking.answer(map[string]bool{})
		}
	})
}

// OpenSettings opens the app's details in Android's settings, where every kind is, or for
// location, while that is off for the whole phone, Android's own page of it.
func (a *android) OpenSettings(kind string) {
	jni.Do(func(env unsafe.Pointer) { C.oskit_media_open_settings((*C.JNIEnv)(env), code(kind)) })
}

func (a *android) OnReturn(returned func()) { a.returns.set(returned) }

// oskitMediaAnswered is Android's answer, every kind as it stands now, on the main thread.
//
//export oskitMediaAnswered
func oskitMediaAnswered(camera, microphone, location C.int) {
	the.asking.answer(map[string]bool{Camera: camera != 0, Microphone: microphone != 0, Location: location != 0})
}

// oskitMediaReturned is the activity resuming, on the main thread.
//
//export oskitMediaReturned
func oskitMediaReturned() { the.returns.fire() }
