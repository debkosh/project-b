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
	// Args are what the app is started with.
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
}
