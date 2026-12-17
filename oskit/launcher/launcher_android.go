package launcher

/*
#include <stdlib.h>
#include "launcher_android.h"
*/
import "C"

import (
	"errors"
	"sync"
	"unsafe"

	"github.com/debkosh/project-b/oskit"
	"github.com/debkosh/project-b/oskit/internal/jni"
)

// android is Android's, through oskit's Launcher.java: an icon on the Home screen, which
// Android asks the person about itself.
type android struct {
	failed func(error)

	mu     sync.Mutex
	opened func(string)
	// early is the entry opened before OnOpened, as one that started the app; "" for none.
	early string
}

var the = &android{failed: func(error) {}}

func init() {
	jni.OnAttach(func(env unsafe.Pointer) { C.oskit_launcher_register((*C.JNIEnv)(env)) })
}

// New returns Android's launchers. failed hears what went wrong with one, on the main thread.
func New(_ string, failed func(error)) Launchers {
	the.failed = failed
	return the
}

func (a *android) Works() bool {
	yes := false
	jni.Do(func(env unsafe.Pointer) { yes = C.oskit_launcher_works((*C.JNIEnv)(env)) != 0 })
	return yes
}

func (a *android) Set(e Entry, answered func(Answer)) {
	id, name, icon := C.CString(e.ID), C.CString(e.Name), C.CString(e.Icon)
	defer C.free(unsafe.Pointer(id))
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(icon))
	jni.Do(func(env unsafe.Pointer) { C.oskit_launcher_set((*C.JNIEnv)(env), id, name, icon) })
	answered(Added)
}

func (a *android) Remove(id string) {
	c := C.CString(id)
	defer C.free(unsafe.Pointer(c))
	jni.Do(func(env unsafe.Pointer) { C.oskit_launcher_remove((*C.JNIEnv)(env), c) })
}

func (a *android) OnOpened(opened func(id string)) {
	a.mu.Lock()
	a.opened = opened
	early := a.early
	a.early = ""
	a.mu.Unlock()
	if early != "" {
		oskit.Post(func() { opened(early) })
	}
}

func (a *android) Window(string) string   { return "" }
func (a *android) SetBadge(string, int64) {}

func (a *android) open(id string) {
	a.mu.Lock()
	opened := a.opened
	if opened == nil {
		a.early = id
	}
	a.mu.Unlock()
	if opened != nil {
		oskit.Post(func() { opened(id) })
	}
}

// oskitLauncherOpened is a tap on an icon, on the main thread.
//
//export oskitLauncherOpened
func oskitLauncherOpened(id *C.char) { the.open(C.GoString(id)) }

// oskitLauncherFailed is why an icon isn't as asked, on the main thread.
//
//export oskitLauncherFailed
func oskitLauncherFailed(why *C.char) { the.failed(errors.New(C.GoString(why))) }
