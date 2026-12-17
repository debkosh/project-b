// Package launcher puts icons of an app's own where the OS keeps its apps: each starts the app
// with arguments of its own, as a browser's installed sites do.
package launcher

// Entry is one icon.
type Entry struct {
	// ID tells the entry from the app's others: letters, digits, dots and hyphens.
	ID string
	// Name is what the person sees, in any letters.
	Name string
	// Icon is a PNG's path, square.
	Icon string
	// Args are what the app is started with, except on Android (OnOpened).
	Args []string
}

// Launchers are the app's entries on this OS.
type Launchers interface {
	// Works says whether there are any on this OS: where not, Set only fails.
	Works() bool
	// Set adds the entry, or changes the one of its ID.
	Set(e Entry)
	// Remove takes the entry called id away.
	Remove(id string)
	// OnOpened sets what hears, on oskit's main thread, that the person opened the entry called
	// id on Android, which starts no app with Args: it brings the one that runs to the front.
	// One opened before, as it started the app, is heard then. Elsewhere it is never called.
	OnOpened(opened func(id string))
}
