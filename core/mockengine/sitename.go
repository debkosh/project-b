package mockengine

import (
	"strings"
	"unicode"

	"golang.org/x/net/idna"
)

// SiteName stands in for Chromium's IDN spoof check, which the mock doesn't have: a name
// shows in its own letters unless one of its labels mixes Latin with another script, as
// exаmple.com with a Cyrillic а does, which keeps its xn-- form. Enough for the shells'
// tests to see both answers; the real check is the engine's.
func (e *Engine) SiteName(host string) string {
	shown, err := idna.ToUnicode(host)
	if err != nil {
		return host
	}
	for _, label := range strings.Split(shown, ".") {
		if mixesScripts(label) {
			return host
		}
	}
	return shown
}

// mixesScripts says a label has Latin letters and letters of another script.
func mixesScripts(label string) bool {
	latin, other := false, false
	for _, r := range label {
		switch {
		case !unicode.IsLetter(r):
		case unicode.Is(unicode.Latin, r):
			latin = true
		default:
			other = true
		}
	}
	return latin && other
}
