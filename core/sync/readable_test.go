package sync_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// shortest is how long a word looked for has to be. An item's sealed parts are random base64,
// where one of four letters turns up by itself: "asha" did, in a sealed key, and failed a run.
const shortest = 10

// readable says which of the words the server can read in an item, and where, or "". It looks
// at the item as it is sent, and at each of its strings that is base64, standard or URL-safe,
// padded or not: a word left unsealed in one isn't there as itself.
func readable(item any, words ...string) string {
	raw, err := json.Marshal(item)
	if err != nil {
		return "nothing, as it can't be sent: " + err.Error()
	}
	for _, w := range words {
		if len(w) < shortest {
			return fmt.Sprintf("%q by chance, as it is shorter than %d", w, shortest)
		}
		if strings.Contains(string(raw), w) {
			return fmt.Sprintf("%q: %s", w, raw)
		}
	}
	var sent any
	if err := json.Unmarshal(raw, &sent); err != nil {
		return "nothing, as it isn't JSON: " + err.Error()
	}
	return encoded(sent, words)
}

// encoded looks for the words in what the strings of a sent item decode to.
func encoded(v any, words []string) string {
	switch v := v.(type) {
	case map[string]any:
		for name, part := range v {
			if found := encoded(part, words); found != "" {
				return name + ", " + found
			}
		}
	case []any:
		for _, part := range v {
			if found := encoded(part, words); found != "" {
				return found
			}
		}
	case string:
		plain, err := base64.RawStdEncoding.DecodeString(strings.NewReplacer("-", "+", "_", "/").Replace(strings.TrimRight(v, "=")))
		if err != nil {
			return ""
		}
		for _, w := range words {
			if strings.Contains(string(plain), w) {
				return fmt.Sprintf("%q in base64: %s", w, v)
			}
		}
	}
	return ""
}

// What the tests of a sealed item rest on: a word is found as itself, and in each kind of
// base64, in a list or a part of a part; what is sealed has none; and a word so short that
// chance could write it is refused.
func TestReadableFindsAWord(t *testing.T) {
	const word = "asha.fernandez"
	// Two bytes before it that need both of the letters the two alphabets write differently, and
	// a length that leaves padding.
	planted := []byte("\xfb\xff" + word)
	item := func(box any) map[string]any {
		return map[string]any{"collection": "logins", "private": map[string]any{"box": box}}
	}
	for name, box := range map[string]any{
		"as itself":                    "x " + word,
		"in standard base64":           base64.StdEncoding.EncodeToString(planted),
		"in it with no padding":        base64.RawStdEncoding.EncodeToString(planted),
		"in URL-safe base64":           base64.URLEncoding.EncodeToString(planted),
		"in it with no padding either": base64.RawURLEncoding.EncodeToString(planted),
		"in a list":                    []any{1, base64.StdEncoding.EncodeToString(planted)},
		"in bytes":                     planted,
	} {
		if readable(item(box), "mail.example", word) == "" {
			t.Errorf("a word %s isn't found", name)
		}
	}

	s := newServer(t)
	a := newProfile(t)
	a.startSync(s)
	if err := a.connect(s.bearer(), "tok", "pass phrase"); err != nil {
		t.Fatal(err)
	}
	items := s.items("tok")
	if len(items) == 0 {
		t.Fatal("the server has no sealed key to look at")
	}
	for _, it := range items {
		if found := readable(it, word, "pass phrase"); found != "" {
			t.Errorf("a sealed item is said to hold %s", found)
		}
	}
	if readable(items[0], "asha") == "" {
		t.Error("a word of four letters is looked for")
	}
}
