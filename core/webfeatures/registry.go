// Package webfeatures holds the web-features registry: one row per web feature whose
// browser side is Chrome's rather than content's, with what a page gets of it on each
// platform and why. Go embeds registry.json, GN reads it for the features the engine
// turns off (engine/web_features.gni), and the probes in tools/ read it for what each
// call should give. docs/web-features.md says how to read and change it.
package webfeatures

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

//go:embed registry.json
var registry []byte

// The statuses: what a page gets on a platform.
const (
	Works   = "works"   // does what Chrome does
	Off     = "off"     // turned off by the engine, so the API isn't there
	Quiet   = "quiet"   // rejects, answers empty or denied, or never answers
	Absent  = "absent"  // isn't there, or throws at once, without our turning it off
	Partly  = "partly"  // some of it works
	Kills   = "kills"   // content kills the page's renderer
	Unknown = "unknown" // not run, and the code doesn't settle it
)

// Platforms are the platforms each row gives a status for.
var Platforms = []string{"mac", "linux", "android"}

var statuses = []string{Works, Off, Quiet, Absent, Partly, Kills, Unknown}

// What a probe's call may give under each status.
var gives = map[string][]string{
	Works:   {"resolved"},
	Quiet:   {"resolved", "rejected", "pending"},
	Partly:  {"resolved", "rejected", "pending"},
	Off:     {"absent"},
	Absent:  {"absent"},
	Kills:   {"killed"},
	Unknown: {"resolved", "rejected", "pending", "absent"},
}

// What a row may say it needs to work as in Chrome.
var needs = []string{"stay-off", "binder", "delegate", "go-manager", "prompt", "build"}

// Groups is how many groups the ranks fall in, from everyday basics to what nobody sees; the
// settings page names them.
const Groups = 5

// Feature is one row of registry.json.
type Feature struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Rank is its place in the list a person sees, the most needed first: its group's
	// thousand (Groups of them), then its place in the group, in tens to leave room.
	Rank int `json:"rank"`
	// What says what the feature is, to someone who has never heard its name.
	What string `json:"what"`
	// Now says what a person gets of it today: "all" on every platform, then a platform's
	// own words after it. Every platform it doesn't simply work on has some.
	Now map[string]string `json:"now,omitempty"`
	// API is what a page calls, or does.
	API string `json:"api"`
	// Interface is the Mojo interface Blink asks the browser for, when there is one.
	Interface *Interface `json:"interface,omitempty"`
	// Delegate is the content method that decides it, as Class::Method.
	Delegate string `json:"delegate,omitempty"`
	// Permissions are the blink::PermissionType values that decide it.
	Permissions []string `json:"permissions,omitempty"`
	// Status is what a page gets, by platform.
	Status map[string]string `json:"status"`
	// Why says why it is so, for us; the settings page shows Now instead.
	Why   string   `json:"why"`
	Needs []string `json:"needs,omitempty"`
	// Owner is our file and function that answers for it.
	Owner string `json:"owner,omitempty"`
	// The Blink runtime features and the base features the engine turns off for it.
	// A row has them exactly when it is off.
	DisableBlinkFeatures []string `json:"disable_blink_features,omitempty"`
	DisableFeatures      []string `json:"disable_features,omitempty"`
	// Probe is what the probes call in a page.
	Probe []Probe `json:"probe,omitempty"`
	// Test names the checks that prove the status: probe:<name>, basics:<number> or
	// check:<a check's name>.
	Test []string `json:"test,omitempty"`
}

// Interface is a Mojo interface and the scopes Blink asks for it in.
type Interface struct {
	Name  string   `json:"name"`
	Scope []string `json:"scope"`
}

// Probe is one call the probes make.
type Probe struct {
	// Name is the call's name in the probes' output.
	Name string `json:"name"`
	// Call is a JavaScript expression. Throwing at once means the API isn't there;
	// otherwise its value, or the promise it gives, is the answer.
	Call string `json:"call"`
	// SeesNothing says the call has no answer a page can see, as adding a link has none.
	// The probes only check that the renderer lives.
	SeesNothing bool `json:"sees_nothing,omitempty"`
	// TapRaces says what the call gives on a tap rides a race the page can't settle: the
	// browser reads the tap's user activation as the call reaches it, on another pipe from
	// the one that tells it of the tap and of calls that used the activation up. On a tap the
	// probes only check that the renderer lives, and the call has no "<platform>_tap".
	TapRaces bool `json:"tap_races,omitempty"`
	// Expect is what the call gives, by platform, as the probes write it: absent, resolved,
	// rejected, pending or killed, then a colon and the error's name or the value's start
	// when the kind alone doesn't tell (rejected:NotAllowedError, resolved:false). A probe
	// passes when what it saw starts so. "<platform>_tap" is what it gives on a tap, where
	// that differs. "android_before_<API level>" is what it gives, on load and on a tap, on
	// Android below that level, where Chromium leaves the API out: always absent. A call with
	// sees_nothing has none.
	Expect map[string]string `json:"expect,omitempty"`
}

// All is every row, in the file's order.
var All = mustParse(registry)

// Parse reads rows in registry.json's form, refusing a key it doesn't know and a row
// that doesn't hold together.
func Parse(b []byte) ([]Feature, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var rows []Feature
	if err := d.Decode(&rows); err != nil {
		return nil, err
	}
	ids, probes, ranks := map[string]bool{}, map[string]bool{}, map[int]string{}
	for _, f := range rows {
		if ids[f.ID] {
			return nil, fmt.Errorf("%q is used twice", f.ID)
		}
		ids[f.ID] = true
		if other, ok := ranks[f.Rank]; ok {
			return nil, fmt.Errorf("%s has rank %d, as %s has", f.ID, f.Rank, other)
		}
		ranks[f.Rank] = f.ID
		for _, p := range f.Probe {
			if probes[p.Name] {
				return nil, fmt.Errorf("%s: probe %q is used twice", f.ID, p.Name)
			}
			probes[p.Name] = true
		}
		if err := f.check(); err != nil {
			return nil, fmt.Errorf("%s: %w", f.ID, err)
		}
	}
	return rows, nil
}

func mustParse(b []byte) []Feature {
	rows, err := Parse(b)
	if err != nil {
		panic("registry.json: " + err.Error())
	}
	return rows
}

var (
	idPattern      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	featurePattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	basicsPattern  = regexp.MustCompile(`^basics:[1-9][0-9]*$`)
	expectPattern  = regexp.MustCompile(`^(absent|resolved|rejected|pending|killed)(:.+)?$`)
	beforePattern  = regexp.MustCompile(`^android_before_[1-9][0-9]*$`)
)

func (f *Feature) check() error {
	if !idPattern.MatchString(f.ID) {
		return fmt.Errorf("an id is lower case words joined by -")
	}
	if f.Name == "" || f.What == "" || f.API == "" || f.Why == "" {
		return fmt.Errorf("name, what, api and why are required")
	}
	if g := f.group(); g < 1 || g > Groups {
		return fmt.Errorf("rank %d isn't in a group: 1000 to %d999", f.Rank, Groups)
	}
	if len(f.Status) != len(Platforms) {
		return fmt.Errorf("status gives one for each of %v", Platforms)
	}
	off := 0
	for _, p := range Platforms {
		s, ok := f.Status[p]
		if !ok || !slices.Contains(statuses, s) {
			return fmt.Errorf("status for %s is one of %v", p, statuses)
		}
		if s == Off {
			off++
		}
	}
	for p, now := range f.Now {
		if p != "all" && !slices.Contains(Platforms, p) || now == "" {
			return fmt.Errorf("now gives words for all or one of %v, not %q", Platforms, p)
		}
	}
	for _, p := range Platforms {
		if f.Status[p] != Works && f.now(p) == "" {
			return fmt.Errorf("now says what a person gets on %s, where it is %s", p, f.Status[p])
		}
	}
	switched := len(f.DisableBlinkFeatures) + len(f.DisableFeatures)
	if switched > 0 && off != len(Platforms) {
		return fmt.Errorf("the features it turns off are off on every platform, so its status is off on each")
	}
	if switched == 0 && off > 0 {
		return fmt.Errorf("off says which features turn it off")
	}
	for _, name := range append(append([]string{}, f.DisableBlinkFeatures...), f.DisableFeatures...) {
		if !featurePattern.MatchString(name) {
			return fmt.Errorf("%q isn't a feature's name", name)
		}
	}
	if f.Interface != nil {
		if f.Interface.Name == "" || len(f.Interface.Scope) == 0 {
			return fmt.Errorf("an interface has a name and its scopes")
		}
		for _, s := range f.Interface.Scope {
			if !slices.Contains([]string{"frame", "service_worker", "dedicated_worker", "shared_worker"}, s) {
				return fmt.Errorf("scope %q isn't frame, service_worker, dedicated_worker or shared_worker", s)
			}
		}
	}
	if f.Delegate != "" && !strings.Contains(f.Delegate, "::") {
		return fmt.Errorf("a delegate is Class::Method")
	}
	for _, n := range f.Needs {
		if !slices.Contains(needs, n) {
			return fmt.Errorf("needs %q isn't one of %v", n, needs)
		}
	}
	for _, p := range f.Probe {
		if p.Name == "" || p.Call == "" {
			return fmt.Errorf("a probe has a name and a call")
		}
		if err := f.checkExpect(p); err != nil {
			return fmt.Errorf("probe %s: %w", p.Name, err)
		}
	}
	for _, t := range f.Test {
		switch {
		case strings.HasPrefix(t, "probe:"):
			if !f.hasProbe(strings.TrimPrefix(t, "probe:")) {
				return fmt.Errorf("%s names no probe of this row", t)
			}
		case strings.HasPrefix(t, "basics:"):
			if !basicsPattern.MatchString(t) {
				return fmt.Errorf("%s isn't basics:<number>", t)
			}
		case strings.HasPrefix(t, "check:"):
			if strings.TrimPrefix(t, "check:") == "" {
				return fmt.Errorf("check: names a check")
			}
		default:
			return fmt.Errorf("a test is probe:, basics: or check:, not %q", t)
		}
	}
	return nil
}

// checkExpect holds a probe's expect to its row: what the call gives on each platform, given
// for each, and allowed by the row's status there.
func (f *Feature) checkExpect(p Probe) error {
	if p.SeesNothing {
		if len(p.Expect) > 0 {
			return fmt.Errorf("a call with sees_nothing expects nothing")
		}
		return nil
	}
	for key, e := range p.Expect {
		if beforePattern.MatchString(key) {
			if !strings.HasPrefix(e, "absent") || !expectPattern.MatchString(e) {
				return fmt.Errorf("expect %s is what Android below that level leaves out: absent, not %q", key, e)
			}
			continue
		}
		platform := strings.TrimSuffix(key, "_tap")
		if p.TapRaces && platform != key {
			return fmt.Errorf("a call with tap_races expects nothing on a tap, not %s", key)
		}
		if !slices.Contains(Platforms, platform) {
			return fmt.Errorf("expect %q isn't a platform, a platform's _tap or android_before_<API level>", key)
		}
		m := expectPattern.FindStringSubmatch(e)
		if m == nil {
			return fmt.Errorf("expect %s %q isn't absent, resolved, rejected, pending or killed, with what follows a colon", key, e)
		}
		if s := f.Status[platform]; !slices.Contains(gives[s], m[1]) {
			return fmt.Errorf("expect %s is %s, which %s on %s doesn't give", key, m[1], s, platform)
		}
	}
	for _, platform := range Platforms {
		if _, ok := p.Expect[platform]; !ok {
			return fmt.Errorf("expect says what it gives on %s", platform)
		}
	}
	return nil
}

func (f *Feature) group() int { return f.Rank / 1000 }

func (f *Feature) now(platform string) string {
	return strings.TrimSpace(f.Now["all"] + " " + f.Now[platform])
}

func (f *Feature) hasProbe(name string) bool {
	for _, p := range f.Probe {
		if p.Name == name {
			return true
		}
	}
	return false
}

// Platform is the platform this runs on, as the rows name it. Linux answered "mac", so
// Settings on Linux showed the Mac's statuses.
func Platform() string {
	switch runtime.GOOS {
	case "android", "linux":
		return runtime.GOOS
	}
	return "mac"
}

// Row is what the settings page shows of a feature: what it is, and what a person gets of
// it on this platform.
type Row struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Group  int    `json:"group"`
	What   string `json:"what"`
	Status string `json:"status"`
	Now    string `json:"now,omitempty"`
}

// View is every row for this platform, the most needed first.
func View() []Row { return view(All, Platform()) }

func view(all []Feature, platform string) []Row {
	all = slices.Clone(all)
	slices.SortFunc(all, func(a, b Feature) int { return a.Rank - b.Rank })
	rows := make([]Row, 0, len(all))
	for _, f := range all {
		rows = append(rows, Row{ID: f.ID, Name: f.Name, Group: f.group(), What: f.What, Status: f.Status[platform], Now: f.now(platform)})
	}
	return rows
}
