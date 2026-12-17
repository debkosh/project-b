// Package launcher puts icons of an app's own where the OS keeps its apps: each starts the app
// with arguments of its own, as a browser's installed sites do.
package launcher

// Entry is one icon.
type Entry struct {
	// ID tells the entry from the app's others: letters and digits.
	ID string
	// Name is what the person sees, in any letters.
	Name string
	// URL is the site it opens, which Linux's question shows.
	URL string
	// Icon is a PNG's path, square.
	Icon string
	// Args are what the app is started with, except on Android (OnOpened).
	Args []string
}

// Answer is what became of an entry Set was given.
type Answer int

const (
	Added Answer = iota
	// TurnedDown is the person saying no to the desktop's question.
	TurnedDown
	// Refused is the desktop unable to add it, which failed (New) hears the reason of.
	Refused
)

// Launchers are the app's entries on this OS.
type Launchers interface {
	// Works says whether there are any on this OS: where not, Set only fails.
	Works() bool
	// Set adds the entry, or changes the one of its ID. answered hears what became of it. On
	// Linux the desktop asks the person, so it runs later, on oskit's main thread, and an entry
	// that wasn't Added is as it was before. The Mac asks nothing, and Android doesn't tell of a
	// no: there it hears Added before Set returns.
	Set(e Entry, answered func(Answer))
	// Remove takes the entry called id away.
	Remove(id string)
	// OnOpened sets what hears, on oskit's main thread, that the person opened the entry called
	// id on Android, which starts no app with Args: it brings the one that runs to the front.
	// One opened before, as it started the app, is heard then. Elsewhere it is never called.
	OnOpened(opened func(id string))
	// Window is the app id a window of the entry called id has on Linux, by which the desktop
	// shows it under the entry's icon and not the app's. Elsewhere it is "".
	Window(id string) string
	// SetBadge shows count on the icon of the entry called id, where the desktop does that, as
	// KDE's and Ubuntu's do on Linux, or nothing for 0. The Mac's entries have no icon of their
	// own while they run, and Android's launcher counts an app's notifications itself.
	SetBadge(id string, count int64)
}
