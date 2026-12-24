package relaunch

// Loss is what quitting a copy would lose, under its profile's name: its pages with unsaved
// work, and its downloads not done.
type Loss struct {
	Name      string
	Pages     int
	Downloads int
}
