package bookmarks

import (
	"strings"
	"unicode"
)

// Matching a search's words, when nothing has the text as it was typed (Search), as every
// search field in the shells and our pages does (shell/src/ui/filter.js, uFuzzy's intraMode 1), so the same slip finds a password there
// and a bookmark here: each word typed must be in the text, in any order, with one slip
// forgiven after its first letter, by the word's length as uFuzzy rules it: a number or a
// word of one or two letters exactly; three letters with two side by side traded; four with
// that or a letter added; five or more with any one, a letter changed, added or dropped, or
// two traded. A word is split where letters meet digits, as uFuzzy splits it.

// terms is the words of text, lowercased, each split where letters meet digits.
func terms(text string) []string {
	var out []string
	for _, w := range strings.Fields(strings.ToLower(text)) {
		start, digit := 0, false
		for i, r := range w {
			if d := unicode.IsDigit(r); i > start && d != digit {
				out = append(out, w[start:i])
				start = i
			}
			digit = unicode.IsDigit(r)
		}
		out = append(out, w[start:])
	}
	return out
}

// has says whether lowered text holds word, or word with the slip its length forgives.
func has(text, word string) bool {
	if strings.Contains(text, word) {
		return true
	}
	n := len(word)
	// Only plain letters slip: a number, a short word and a word in another script match
	// exactly.
	if n < 3 || !slips(word) {
		return false
	}
	for i := 0; ; {
		j := strings.IndexByte(text[i:], word[0])
		if j < 0 {
			return false
		}
		at := text[i+j+1:]
		rest := word[1:]
		if traded(at, rest) || n >= 4 && added(at, rest) || n >= 5 && (changed(at, rest) || dropped(at, rest)) {
			return true
		}
		i += j + 1
	}
}

// slips says whether a word may have a slip: ASCII, and not only digits.
func slips(word string) bool {
	letter := false
	for i := 0; i < len(word); i++ {
		c := word[i]
		if c >= 0x80 {
			return false
		}
		if c < '0' || c > '9' {
			letter = true
		}
	}
	return letter
}

// Each of these says whether at, the text after a match of the word's first letter, starts
// with w, the rest of the word, with one slip of its kind.

// traded: two letters side by side traded.
func traded(at, w string) bool {
	if len(at) < len(w) {
		return false
	}
	for k := 0; k+1 < len(w); k++ {
		if at[k] != w[k] {
			return at[k] == w[k+1] && at[k+1] == w[k] && at[k+2:len(w)] == w[k+2:]
		}
	}
	return false
}

// added: a letter added.
func added(at, w string) bool {
	if len(at) < len(w)+1 {
		return false
	}
	for k := 0; k < len(w); k++ {
		if at[k] != w[k] {
			return at[k+1:len(w)+1] == w[k:]
		}
	}
	return false
}

// changed: a letter changed.
func changed(at, w string) bool {
	if len(at) < len(w) {
		return false
	}
	for k := 0; k < len(w); k++ {
		if at[k] != w[k] {
			return at[k+1:len(w)] == w[k+1:]
		}
	}
	return false
}

// dropped: a letter dropped.
func dropped(at, w string) bool {
	n := len(w) - 1
	if len(at) < n {
		return false
	}
	for k := 0; k < n; k++ {
		if at[k] != w[k] {
			return at[k:n] == w[k+1:]
		}
	}
	// Its last letter dropped.
	return true
}
