//go:build extensions

package abi

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// No two events share a number, in Go or in the adapter's headers. Dispatch hands a number
// to the extension events first, so an extension event on a number the app's events use
// takes that event whenever the Extensions flag is on: 50 was both, and a page script's
// messages, the form script's and translate's, went to "extensions changed"
// (docs/fragility.md, "Page scripts heard as extensions changed").
func TestNoTwoEventsShareANumber(t *testing.T) {
	core := map[Event]string{}
	for id, name := range names {
		core[id] = name
	}
	t.Cleanup(func() { names = core })
	e := New()
	e.ListenExtensions(nil)
	for id := range e.more {
		if name, ok := core[id]; ok {
			t.Errorf("event %d is both %s and %s", id, name, names[id])
		}
		if !Has(int32(id)) {
			t.Errorf("event %d, %s, is not below content's hooks", id, names[id])
		}
	}

	headers, _ := filepath.Glob("../../engine/abi/*.h")
	if len(headers) == 0 {
		t.Fatal("no headers in engine/abi")
	}
	line := regexp.MustCompile(`(?m)^\s*(PB_EVENT_\w+)\s*=\s*(\d+)`)
	seen := map[string]string{}
	for _, h := range headers {
		b, err := os.ReadFile(h)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range line.FindAllStringSubmatch(string(b), -1) {
			if other, ok := seen[m[2]]; ok {
				t.Errorf("event %s is both %s and %s (%s)", m[2], other, m[1], filepath.Base(h))
			}
			seen[m[2]] = m[1]
		}
	}
}
