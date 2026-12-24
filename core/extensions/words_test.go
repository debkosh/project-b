//go:build extensions

package extensions

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestWhatPermissionsLetAnExtensionDoIsInWords(t *testing.T) {
	all := func(cans []Can) string {
		var words []string
		for _, c := range cans {
			words = append(words, c.Words)
		}
		return strings.Join(words, "|")
	}
	for _, c := range []struct{ asks, says string }{
		// As the store's own ask: uBlock Origin Lite and Bitwarden.
		{"activeTab alarms declarativeNetRequest offscreen scripting storage userScripts <all_urls>", everySite},
		{"alarms clipboardRead clipboardWrite contextMenus notifications tabs webNavigation https://*/* http://*/* file:///*",
			everySite + "|Read files you open in a tab|Read what you've copied|Change what you've copied|Show notifications"},
		{"*://*/*", everySite},
		{"storage alarms", ""},
		{"tabs webNavigation", pages},
		{"tabs topSites <all_urls>", everySite + "|" + mostVisited},
		{"tabs topSites history", "See and delete your browsing history"},
		{"debugger tabs <all_urls>", anyTab.words},
		{"nativeMessaging https://a.example/* *://*.a.example/x*", "Read and change what's on a.example|Talk to other apps on this computer"},
		{"https://b.example/* https://a.example/* https://www.c.example/*", "Read and change what's on a.example, b.example and c.example"},
		{"*://*.com/* *://*.co.uk/* https://a.example/*", "Read and change what's on every .co.uk site, every .com site and a.example"},
		{"file:///* chrome://favicon/*", "Read files you open in a tab"},
		{"serial usb hid", "Use USB and serial devices"},
		{"bluetooth serial usb", "Use USB, serial and Bluetooth devices"},
		{"somethingNew", "Another permission: somethingNew"},
	} {
		if got := all(Words(strings.Fields(c.asks), false)); got != c.says {
			t.Errorf("%s\n says %q\n want %q", c.asks, got, c.says)
		}
	}

	// Past three, the first two by name and the rest a press away.
	many := Words(strings.Fields("https://d.example/* https://c.example/* https://b.example/* https://a.example/*"), false)
	if all(many) != "Read and change what's on a.example, b.example and 2 more sites" || strings.Join(many[0].Sites, " ") != "a.example b.example c.example d.example" {
		t.Errorf("four sites: %+v", many)
	}
	// An update's question says all that was added.
	if got := all(Words([]string{"tabs", "<all_urls>"}, true)); got != everySite+"|"+pages {
		t.Errorf("an update that adds tabs and every site says %q", got)
	}
}

func TestEachPermissionHasOnePlace(t *testing.T) {
	seen := slices.Clone(quiet)
	for _, c := range append([]can{anyTab}, cans...) {
		for _, p := range c.from {
			if slices.Contains(seen, p) {
				t.Errorf("%s is there twice", p)
			}
			seen = append(seen, p)
		}
	}
}

// Chromium's list of what a store's extension may ask of //extensions, and ours: a new one is
// put into words or left out on purpose. Without Chromium's checkout there is only ours.
func TestEveryPermissionTheEngineKnowsHasAPlace(t *testing.T) {
	placed := slices.Clone(quiet)
	for _, c := range append([]can{anyTab}, cans...) {
		placed = append(placed, c.from...)
	}
	type rule struct {
		Types     any      `json:"extension_types"`
		Allowlist []string `json:"allowlist"`
		Location  string   `json:"location"`
		Channel   string   `json:"channel"`
		Platforms []string `json:"platforms"`
	}
	for _, file := range []string{"../../engine/extensions/common/permission_features.json", "../../chromium/src/extensions/common/api/_permission_features.json"} {
		b, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			continue
		}
		b = regexp.MustCompile(`(?m)(^|\s)//[^"\n]*$|^\s*//.*$`).ReplaceAll(b, nil)
		b = regexp.MustCompile(`,(\s*[}\]])`).ReplaceAll(b, []byte("$1"))
		var all map[string]json.RawMessage
		if err := json.Unmarshal(b, &all); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for name, raw := range all {
			var rules []rule
			if json.Unmarshal(raw, &rules) != nil {
				rules = make([]rule, 1)
				if err := json.Unmarshal(raw, &rules[0]); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
			}
			asked := slices.ContainsFunc(rules, func(r rule) bool {
				types, _ := r.Types.([]any)
				desktop := r.Platforms == nil || slices.Contains(r.Platforms, "mac") || slices.Contains(r.Platforms, "linux")
				return (r.Types == "all" || slices.Contains(types, any("extension"))) && r.Allowlist == nil && r.Channel == "stable" && desktop &&
					!slices.Contains([]string{"component", "policy", "unpacked"}, r.Location)
			})
			if asked && !slices.Contains(placed, name) {
				t.Errorf("%s has no words, and isn't left out on purpose", name)
			}
		}
	}
}

// An update that adds only what the question leaves out would ask with nothing to show.
func TestTheEngineIsQuietAboutTheSamePermissions(t *testing.T) {
	b, err := os.ReadFile("../../engine/extensions/common/new_permissions.cc")
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`(?s)kQuiet = .*?\}\);`).FindString(string(b))
	var theirs []string
	for _, m := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(list, -1) {
		theirs = append(theirs, m[1])
	}
	ours := slices.Sorted(slices.Values(quiet))
	if !slices.Equal(theirs, ours) {
		t.Fatalf("the engine's: %q\nours: %q", theirs, ours)
	}
}
