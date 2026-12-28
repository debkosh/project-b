package main

// contentSwitches are what Android adds to content's command line: the profile's flags.
// Content's own signal handling stays as it is.
func contentSwitches() []string { return flagSwitches() }
