package licences

import (
	"net/url"
	"slices"
	"strings"
	"testing"
)

// Every part listed has a name and a licence to read, and a home that is a web address or
// none; and the list holds one of each kind of thing we ship. That it holds all of them is
// tools/licences.py --check's.
func TestEveryPartHasItsLicence(t *testing.T) {
	all := All()
	for _, p := range append(slices.Clone(all.Ours), all.Chromium...) {
		if p.Name == "" || strings.TrimSpace(Text(p.ID)) == "" {
			t.Errorf("%q (%s) has no licence", p.Name, p.ID)
		}
		if u, err := url.Parse(p.URL); p.URL != "" && (err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http") {
			t.Errorf("%q has the home %q", p.Name, p.URL)
		}
		if Home(p.ID) != p.URL {
			t.Errorf("%q has two homes, %q and %q", p.Name, p.URL, Home(p.ID))
		}
	}
	for _, name := range []string{"Go", "vue", "svelte", "adblock", "Bergamot Translator", "pdfium", "Space Mono", "ZXing"} {
		if !slices.ContainsFunc(all.Ours, func(p Part) bool { return p.Name == name }) {
			t.Errorf("%s isn't listed", name)
		}
	}
	if len(all.Chromium) > 0 && !strings.Contains(Home("chromium"), "/refs/tags/1") {
		t.Errorf("Chromium's source is at %q", Home("chromium"))
	}
}

// An id from a page reads a licence and nothing else of the app's.
func TestTextKeepsToTheLicences(t *testing.T) {
	for _, id := range []string{"", "ours", "ours/", "ours/-1", "ours/99999", "ours/../parts.json", "chromium/99999", "/1", "other/1"} {
		if got := Text(id); got != "" {
			t.Errorf("Text(%q) = %q", id, got[:min(len(got), 40)])
		}
		if got := Home(id); got != "" && id != "ours" {
			t.Errorf("Home(%q) = %q", id, got)
		}
	}
}
