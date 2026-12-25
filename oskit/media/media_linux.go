//go:build !android

package media

// linux lets the app use the camera and the microphone: a Flatpak's devices are its manifest's, and the Camera portal is
// later. Ask answers, after the call that asked.
type linux struct{ returns returns }

var the = &linux{}

// New is this OS's Media.
func New() Media { return the }

func (*linux) Allowed(kind string) bool { return kind != Location }

func (*linux) Off(string) bool { return false }

func (l *linux) Ask(kinds []string, answered func(map[string]bool)) {
	allowed := map[string]bool{}
	for _, k := range kinds {
		allowed[k] = l.Allowed(k)
	}
	var a asking
	a.waiting = []func(map[string]bool){answered}
	go a.answer(allowed)
}

func (*linux) OpenSettings(string) {}

func (l *linux) OnReturn(returned func()) { l.returns.set(returned) }
