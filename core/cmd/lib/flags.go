//go:build !android

package main

import "projectb/flags"

// flagSwitches are the profile's flags as switches for content (docs/flags.md): none in the
// picker's copy, which has no profile and no tabs.
func flagSwitches() []string {
	if profile.Pick {
		return nil
	}
	return flags.New(profile.Dir).Switches()
}
