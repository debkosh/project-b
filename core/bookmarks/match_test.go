package bookmarks

import (
	"slices"
	"testing"
)

// The search's words match as the shells' search fields do (ui/filter.js, uFuzzy's
// intraMode 1): each word in any order, with the one slip its length forgives after its
// first letter, and numbers and short words exactly.
func TestASearchForgivesASlipAsTheSearchFieldsDo(t *testing.T) {
	text := "bookmark 4999 about topic 7 https://www.mark1999.example.org/read/4999"
	for _, c := range []struct {
		word string
		want bool
	}{
		{"bookmark", true},
		{"bookmar", true},   // still being typed
		{"bokmark", true},   // five or more: a letter dropped,
		{"boookmark", true}, // added,
		{"bookmarc", true},  // changed,
		{"bookmrak", true},  // or two traded
		{"vookmark", false}, // never the first letter
		{"bkomrak", false},  // nor two slips
		{"tpic", true},      // four: a letter the text has more, "topic"
		{"topci", true},     // or two traded
		{"topx", false},     // but not one changed
		{"rae", true},       // three: two traded, "read"
		{"orh", false},      // but not one changed, "org"
		{"ab", true},        // two exactly
		{"ba", false},
		{"4999", true}, // numbers exactly
		{"4998", false},
		{"zxq", false},
	} {
		if got := has(text, c.word); got != c.want {
			t.Errorf("has(%q) = %v, want %v", c.word, got, c.want)
		}
	}
	if got := terms("Site42.example Bookmark4999"); !slices.Equal(got, []string{"site", "42", ".example", "bookmark", "4999"}) {
		t.Errorf("terms = %q", got)
	}
}
