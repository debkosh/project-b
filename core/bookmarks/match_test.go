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

// A bookmark that has what was typed as it was typed hides those that only have its words, a
// page at a time too, and in one folder whatever another holds.
func TestASearchPutsTheTextAsTypedFirst(t *testing.T) {
	m := open(t, t.TempDir())
	for _, b := range [][2]string{{"Page A", "http://localhost/a"}, {"Page B", "http://localhost/b"}, {"Page A again", "http://localhost/c"}} {
		if _, err := m.Add(b[0], b[1]); err != nil {
			t.Fatal(err)
		}
	}
	titles := func(text string, from, limit int) (out []string, more bool) {
		found, more := m.Search(text, "", from, limit)
		for _, e := range found {
			out = append(out, e.Title)
		}
		slices.Sort(out)
		return out, more
	}
	if got, more := titles("PAGE a ", 0, 10); !slices.Equal(got, []string{"Page A", "Page A again"}) || more {
		t.Errorf("page a: %q, more %v", got, more)
	}
	first, more := titles("page a", 0, 1)
	second, end := titles("page a", 1, 1)
	if len(first) != 1 || !more || len(second) != 1 || end || first[0] == second[0] {
		t.Errorf("page a, one at a time: %q more %v, %q more %v", first, more, second, end)
	}
	if got, _ := titles("a pgae", 0, 10); len(got) != 3 {
		t.Errorf("a pgae, which none has as typed: %q, want all three by its words", got)
	}
}
