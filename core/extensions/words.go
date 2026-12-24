//go:build extensions

package extensions

import (
	"fmt"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Can is something an extension may do, in the words a person reads. Sites is every site it is
// said of, where Words has room for only some of their names.
type Can struct {
	Words string   `json:"words"`
	Sites []string `json:"sites,omitempty"`
}

// can is the words for any one of the permissions from. Once they are said, those in covers
// add nothing.
type can struct {
	words  string
	from   []string
	covers []string
}

const (
	everySite   = "Read and change what's on every site"
	pages       = "See the pages you open"
	mostVisited = "See the sites you visit most"
	blocking    = "Block content on pages"
)

// anyTab is wider than every site, and is said before the sites.
var anyTab = can{"Read and change everything in any tab, as the developer tools can", []string{"debugger"}, []string{everySite, pages, blocking}}

// cans is every other permission there are words for, the widest first (ux, 2026-12-24).
var cans = []can{
	{"Send your browsing through another server", []string{"proxy", "vpnProvider"}, nil},
	{"Talk to other apps on this computer", []string{"nativeMessaging"}, nil},
	{"Use your sign-in certificates", []string{"platformKeys", "certificateProvider"}, nil},
	{"See and delete your browsing history", []string{"history"}, []string{pages, mostVisited}},
	{pages, []string{"tabs", "webNavigation", "sessions", "favicon", "processes", "declarativeNetRequestFeedback"}, nil},
	{mostVisited, []string{"topSites"}, nil},
	{"Clear your browsing data", []string{"browsingData"}, nil},
	{"See and change your bookmarks", []string{"bookmarks"}, nil},
	{"See and change your reading list", []string{"readingList"}, nil},
	{"See, start and remove your downloads", []string{"downloads", "downloads.shelf", "downloads.ui"}, nil},
	{"Open files you've downloaded", []string{"downloads.open"}, nil},
	{"Record what's on your screen", []string{"desktopCapture"}, nil},
	{"Record what's in a tab, and its sound", []string{"tabCapture", "pageCapture"}, nil},
	{"Use your camera", []string{"videoCapture"}, nil},
	{"Use your microphone", []string{"audioCapture"}, nil},
	{"See where you are", []string{"geolocation"}, nil},
	{"Read what you've copied", []string{"clipboardRead"}, nil},
	{"Change what you've copied", []string{"clipboardWrite"}, nil},
	{"See your email address", []string{"identity.email"}, nil},
	{"See, turn off and remove your other extensions", []string{"management"}, nil},
	{"Change your privacy settings", []string{"privacy"}, nil},
	{"Change what sites are allowed to use, such as your camera and location", []string{"contentSettings"}, nil},
	{"See and arrange your tab groups", []string{"tabGroups"}, nil},
	{blocking, []string{"declarativeNetRequest", "declarativeWebRequest"}, nil},
	{"Show notifications", []string{"notifications"}, nil},
	{"Use your printers", []string{"printing", "printerProvider"}, nil},
	{"Use your scanners", []string{"documentScan"}, nil},
	{"Use USB devices", []string{"usb", "usbDevices", "hid", "u2fDevices"}, nil},
	{"Use serial devices", []string{"serial"}, nil},
	{"Use Bluetooth devices", []string{"bluetooth"}, nil},
	{"See and eject drives", []string{"system.storage"}, nil},
	{"Read aloud, and see what is read aloud", []string{"ttsEngine"}, nil},
	{"See and change your accessibility settings", []string{"accessibilityFeatures.read", "accessibilityFeatures.modify"}, nil},
	{"Change your wallpaper", []string{"wallpaper"}, nil},
}

// quiet is what a person needn't be told: it works only on the sites the extension reaches,
// which are said, or reaches nothing of theirs (docs/extensions.md has why). An update that adds only these asks nothing:
// kQuiet in engine/extensions/common/new_permissions.cc is the same list.
var quiet = []string{
	"activeTab", "alarms", "background", "contextMenus", "cookies", "declarativeContent",
	"declarativeNetRequestWithHostAccess", "devtools", "dns", "fontSettings", "gcm", "identity", "idle",
	"offscreen", "power", "publicSuffix", "runtime", "scripting", "search", "sidePanel", "storage",
	"system.cpu", "system.display", "system.memory", "tts", "unlimitedStorage", "userScripts",
	"webRequest", "webRequestAuthProvider", "webRequestBlocking",
}

// Words says what permissions let an extension do: names from a manifest and match patterns, as
// the engine lists them. The sites come first, then the widest first, and one thing covered by
// another is left out; but of an update's, all is said, as what the extension could do before
// may cover it. A permission with no words here says its name. Nothing is said of the quiet ones.
func Words(permissions []string, update bool) []Can {
	out, covered := []Can{}, []string{}
	say := func(c can) {
		if slices.Contains(covered, c.words) || !slices.ContainsFunc(c.from, func(p string) bool { return slices.Contains(permissions, p) }) {
			return
		}
		out = append(out, Can{Words: c.words})
		if !update {
			covered = append(covered, c.covers...)
		}
	}
	say(anyTab)
	sites, every, files := reach(permissions)
	switch {
	case every:
		say(can{everySite, permissions, []string{pages, blocking}})
	case len(sites) > 0:
		out = append(out, onSites(sites))
	}
	if files {
		out = append(out, Can{Words: "Read files you open in a tab"})
	}
	for _, c := range cans {
		say(c)
	}
	for _, p := range permissions {
		if strings.Contains(p, "://") || p == "<all_urls>" || slices.Contains(quiet, p) || slices.Contains(anyTab.from, p) ||
			slices.ContainsFunc(cans, func(c can) bool { return slices.Contains(c.from, p) }) {
			continue
		}
		out = append(out, Can{Words: "Another permission: " + p})
	}
	return joinDevices(out)
}

// reach is the sites the match patterns in permissions reach, by name and the widest first,
// whether they reach every site, and whether files.
func reach(permissions []string) (sites []string, every, files bool) {
	var wide []string
	for _, p := range permissions {
		scheme, rest, ok := strings.Cut(p, "://")
		host, _, _ := strings.Cut(rest, "/")
		host = strings.TrimSuffix(host, ":*")
		switch {
		case p == "<all_urls>":
			every = true
		case !ok:
		case scheme == "file":
			files = true
		case scheme != "*" && scheme != "http" && scheme != "https" && scheme != "ws" && scheme != "wss":
			// chrome://favicon and such are the browser's own.
		case host == "*":
			every = true
		default:
			name, under := strings.CutPrefix(host, "*.")
			// One as wide as every address under .com is no one site.
			if suffix, _ := publicsuffix.PublicSuffix(name); under && suffix == name {
				wide = append(wide, "every ."+name+" site")
			} else {
				sites = append(sites, strings.TrimPrefix(name, "www."))
			}
		}
	}
	slices.Sort(wide)
	slices.Sort(sites)
	return append(slices.Compact(wide), slices.Compact(sites)...), every, files
}

// onSites names up to three sites, or two and how many more, with them all.
func onSites(names []string) Can {
	const on = "Read and change what's on "
	if n := len(names); n > 3 {
		return Can{Words: fmt.Sprintf("%s%s, %s and %d more sites", on, names[0], names[1], n-2), Sites: names}
	}
	return Can{Words: on + and(names)}
}

// and is a list of names as a sentence has it.
func and(names []string) string {
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// joinDevices makes one line of those that say "Use … devices".
func joinDevices(all []Can) []Can {
	var kinds []string
	out, at := []Can{}, 0
	for _, c := range all {
		if kind, ok := strings.CutSuffix(c.Words, " devices"); ok {
			if kinds == nil {
				at = len(out)
				out = append(out, c)
			}
			kinds = append(kinds, strings.TrimPrefix(kind, "Use "))
			continue
		}
		out = append(out, c)
	}
	if kinds != nil {
		out[at].Words = "Use " + and(kinds) + " devices"
	}
	return out
}
