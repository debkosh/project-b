package shells

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"projectb/sites"
)

// A page waits until its question is answered, so a kind Go can ask about that a shell doesn't
// draw leaves the page waiting for good, with nothing on the screen: the native Mobile shell
// had no camera, microphone or notifications (docs/fragility.md, "The native layout never
// asked"). Go's askable kinds, the web shells' words (sdk/sites.js) and the native shell's
// (MobileNativeShell.kt) are the same list, in the same words.
func TestEveryShellDrawsEveryQuestionGoAsks(t *testing.T) {
	var asked []string
	for _, k := range sites.Kinds {
		if k.Askable {
			asked = append(asked, k.Name)
		}
	}
	slices.Sort(asked)

	web := between(t, "../../shell/src/sdk/sites.js", "export function permissionAsk(", "\n}\n")
	var drawn []string
	for _, m := range regexp.MustCompile(`includes\('([^']+)'\)`).FindAllStringSubmatch(web, -1) {
		drawn = append(drawn, m[1])
	}
	slices.Sort(drawn)
	if !slices.Equal(drawn, asked) {
		t.Errorf("Go asks about %v, sites.js permissionAsk has words for %v", asked, drawn)
	}

	native := between(t, "../../engine/android/java/dev/projectb/browser/MobileNativeShell.kt", "private val askKinds = linkedMapOf(", "\n    )\n")
	drawn = nil
	for _, m := range regexp.MustCompile(`"([^"]+)" to "([^"]+)"`).FindAllStringSubmatch(native, -1) {
		drawn = append(drawn, m[1])
		if !strings.Contains(web, "'"+m[2]+"'") {
			t.Errorf("the native shell says %q for %s, which sites.js doesn't", m[2], m[1])
		}
	}
	slices.Sort(drawn)
	if !slices.Equal(drawn, asked) {
		t.Errorf("Go asks about %v, the native Mobile shell has words for %v", asked, drawn)
	}
}

// between is what a file has from the first from to the next to.
func between(t *testing.T, file, from, to string) string {
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), from)
	part, _, ended := strings.Cut(rest, to)
	if !ok || !ended {
		t.Fatalf("%s has no %q", file, from)
	}
	return part
}
