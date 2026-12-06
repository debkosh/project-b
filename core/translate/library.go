// Package translate translates pages on the device (docs/translate.md): the models'
// catalogue, their downloads and files, which are loaded, and the library that detects a
// page's language and translates its blocks. The library is libpbtranslate in the app
// (core/translate/native, the pbtranslate build tag), and Fake, in Go, for the tests and
// the mock; nothing else here knows which.
package translate

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// Library detects languages and opens models.
type Library interface {
	// Detect is the language of a page's text, "ja" or "zh-Hant", given the language the
	// page declares ("" for none); "" when it can't tell.
	Detect(text, declared string) string
	// Open loads one direction's models from their folder, as Store keeps them.
	Open(dir string) (Model, error)
}

// Model is one direction's loaded models.
type Model interface {
	// Translate translates blocks, each a block's text or, with html, its inner HTML,
	// whose tags come back around the words they were around. It blocks while it works:
	// never call it on the main thread. Safe from one goroutine at a time.
	Translate(blocks []string, html bool) ([]string, error)
	Close()
}

// Fake is a library in Go for the tests and the mock. Detect takes the declared language,
// else tells Japanese, Korean, Chinese, Russian and Arabic by their scripts, else "" for
// Latin text it can't tell apart, except a text whose words are mostly in fakeWords'.
// Its models put "[to] " before each block's text and each element's text, and keep the
// tags, so a test can see what was translated and that links stay.
type Fake struct{}

var fakeWords = map[string]string{"der": "de", "und": "de", "ist": "de", "les": "fr", "est": "fr", "yang": "id", "dan": "id", "the": "en", "and": "en", "is": "en"}

func (Fake) Detect(text, declared string) string {
	if declared != "" {
		return Canonical(declared)
	}
	var kana, hangul, han, cyr, arabic, letters int
	for _, r := range text {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana):
			kana++
		case unicode.Is(unicode.Hangul, r):
			hangul++
		case unicode.Is(unicode.Han, r):
			han++
		case unicode.Is(unicode.Cyrillic, r):
			cyr++
		case unicode.Is(unicode.Arabic, r):
			arabic++
		}
		if unicode.IsLetter(r) {
			letters++
		}
	}
	switch {
	case letters == 0:
		return ""
	case kana > 0 && kana+han > letters/2:
		return "ja"
	case hangul > letters/2:
		return "ko"
	case han > letters/2:
		return "zh-Hans"
	case cyr > letters/2:
		return "ru"
	case arabic > letters/2:
		return "ar"
	}
	votes := map[string]int{}
	for _, w := range strings.Fields(strings.ToLower(text)) {
		if l, ok := fakeWords[strings.Trim(w, ".,;:!?")]; ok {
			votes[l]++
		}
	}
	best, n := "", 0
	for l, v := range votes {
		if v > n || (v == n && l < best) {
			best, n = l, v
		}
	}
	return best
}

// Open takes a folder whose models a Store wrote; its direction is the folder's parent's
// name, "ja-en".
func (Fake) Open(dir string) (Model, error) {
	if _, err := os.Stat(filepath.Join(dir, readyName)); err != nil {
		return nil, errors.New("no models in " + dir)
	}
	d := filepath.Base(filepath.Dir(dir))
	_, to, ok := SplitDirection(d)
	if !ok {
		return nil, errors.New("no direction in " + dir)
	}
	return &fakeModel{to: to}, nil
}

type fakeModel struct{ to string }

// fakePart is a tag or a run of text between tags.
var fakePart = regexp.MustCompile(`<[^>]*>|[^<]+`)

func (m *fakeModel) Translate(blocks []string, html bool) ([]string, error) {
	out := make([]string, len(blocks))
	for i, b := range blocks {
		if !html {
			out[i] = "[" + m.to + "] " + b
			continue
		}
		out[i] = fakePart.ReplaceAllStringFunc(b, func(s string) string {
			if strings.HasPrefix(s, "<") || !strings.ContainsFunc(s, unicode.IsLetter) {
				return s
			}
			lead := s[:len(s)-len(strings.TrimLeft(s, " \n\t"))]
			return lead + "[" + m.to + "] " + strings.TrimLeft(s, " \n\t")
		})
	}
	return out, nil
}

func (m *fakeModel) Close() {}
