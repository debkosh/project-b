package sites

import (
	"encoding/json"
	"testing"

	"projectb/mockengine"
)

// The mock engine's answers: münchen.example in its own letters, exаmple.com (a Cyrillic а)
// kept as it is.
const (
	unicodeHost   = "xn--mnchen-3ya.example"
	lookalikeHost = "xn--exmple-4nf.com"
)

func TestNameAsksTheEngineOnlyForAnXnHost(t *testing.T) {
	asked := 0
	SetNamer(func(h string) string { asked++; return mockengine.New().SiteName(h) })
	defer SetNamer(nil)
	for in, want := range map[string]string{
		unicodeHost:           "münchen.example",
		unicodeHost + ":8443": "münchen.example:8443",
		lookalikeHost:         lookalikeHost,
		"example.com":         "example.com",
		"":                    "",
	} {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
	Name(unicodeHost)
	if asked != 2 {
		t.Errorf("the engine was asked %d times, want once for each xn-- host", asked)
	}
}

func TestWithNamesAddsOnlyTheNamesThatDiffer(t *testing.T) {
	SetNamer(mockengine.New().SiteName)
	defer SetNamer(nil)
	msg := []byte(`{"t":"tabs","tabs":[{"url":"https://www.` + unicodeHost + `/a/xn--b"},{"url":"https://` + lookalikeHost + `/"}]}`)
	var got struct {
		T     string            `json:"t"`
		Names map[string]string `json:"names"`
	}
	if err := json.Unmarshal(WithNames(msg), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"www." + unicodeHost: "www.münchen.example"}
	if got.T != "tabs" || len(got.Names) != 1 || got.Names["www."+unicodeHost] != want["www."+unicodeHost] {
		t.Errorf("names = %v, want %v", got.Names, want)
	}
	plain := []byte(`{"t":"tab","tab":{"url":"https://example.com/"}}`)
	if out := WithNames(plain); string(out) != string(plain) {
		t.Errorf("a message with no xn-- changed: %s", out)
	}
}

func TestWithNamesWithNoNamerChangesNothing(t *testing.T) {
	SetNamer(nil)
	msg := []byte(`{"t":"tab","url":"https://` + unicodeHost + `/"}`)
	if out := WithNames(msg); string(out) != string(msg) {
		t.Errorf("got %s", out)
	}
}

func TestAddressNamesOnlyItsHost(t *testing.T) {
	SetNamer(func(h string) string { return mockengine.New().SiteName(h) })
	defer SetNamer(nil)
	for in, want := range map[string]string{
		"https://" + unicodeHost + "/a?q=xn--mnchen-3ya.example#b": "https://münchen.example/a?q=xn--mnchen-3ya.example#b",
		"http://" + unicodeHost + ":8080":                          "http://münchen.example:8080",
		"https://user@" + unicodeHost + "/":                        "https://user@münchen.example/",
		"https://" + lookalikeHost + "/":                           "https://" + lookalikeHost + "/",
		"https://example.com/xn--a":                                "https://example.com/xn--a",
		"about:blank":                                              "about:blank",
	} {
		if got := Address(in); got != want {
			t.Errorf("Address(%q) = %q, want %q", in, got, want)
		}
	}
}
