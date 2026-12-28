// Package sites keeps each site's settings, by origin: the one place in Go a per-site
// setting lives (docs/daily-driver.md). Today they are what a page may use when it asks,
// its camera, its microphone and notifications: the engine sends each request and each read
// of one, the manager answers from the site's setting, and otherwise opens a prompt, one per
// tab at a time, for the tab's shell to draw. The settings are the profile's, kept in
// sites.json in its folder.
package sites

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"golang.org/x/net/publicsuffix"

	"projectb/engine"
	"projectb/timeline"
)

// The kinds of setting the manager knows. A kind a page asks for is named as the
// Permissions API names it.
const (
	Camera         = "camera"
	Microphone     = "microphone"
	Location       = "geolocation"
	Notifications  = "notifications"
	ClipboardWrite = "clipboard-write"
	ClipboardRead  = "clipboard-read"
	WakeLock       = "screen-wake-lock"
	Persist        = "persistent-storage"
	Sensors        = "sensors"
	// A secure page fetching an address on the local network, or on this device, as
	// Chrome's local network access asks (docs/local-network.md). LocalNetworkAccess is the
	// two together, which only the Permissions API reads.
	LocalNetwork       = "local-network"
	LoopbackNetwork    = "loopback-network"
	LocalNetworkAccess = "local-network-access"
	// Our own, which no page asks for (docs/site-features.md).
	Ads   = "ads"
	Links = "links"
	// Popups is whether a page may open a tab with no tap first: Block by default.
	Popups = "popups"
	// Sparks is whether the person's sparks run on the site's pages, all of them or none.
	Sparks = "sparks"
	// DownloadNames is how the site's downloads are named, where that isn't as Settings'
	// Name downloads has it (docs/daily-driver.md, "Naming downloads").
	DownloadNames = "download-names"
	// Downloads is a page starting a download (docs/video-streams.md), which the engine asks
	// about as a page's request: one started by a click goes, and so does the first a page
	// starts by itself; a later one with no click asks, and the answer holds for the site
	// until the app quits.
	Downloads = "automatic-downloads"
	// HTTP3 is whether the site's pages may load over HTTP/3; off, they go through the app's
	// tunnel, over TCP (docs/http3.md).
	HTTP3 = "http3"
	// Translate is whether a page of the site in a language the person doesn't read is
	// offered translation (docs/translate.md).
	Translate = "translate"
	// Desktop is whether the site's pages load as its desktop site, on Android: the desktop
	// user agent, laid out at a desktop width (docs/desktop-site.md). Kept for the site's
	// whole registrable domain, as Chrome's is.
	Desktop = "desktop-site"
	// Translate's choices.
	Offer = "offer"
	Never = "never"
)

// Kind is one kind of per-site setting, in our terms.
type Kind struct {
	Name string
	// Title is its name in settings.
	Title string
	// Requested kinds are ones a page asks for, which reach the manager from the engine.
	Requested bool
	// Askable kinds get a prompt while the site has no setting; the rest always have
	// Default.
	Askable bool
	Default engine.PermissionStatus
	// Gesture: a prompt only from a press or a key, so a page can't put one up on its own.
	Gesture bool
	// Once offers Allow this time.
	Once bool
	// Session: its answer holds for the site until the app quits, kept in no file, and
	// settings has no row for it.
	Session bool
	// Choices are the values one of our own kinds takes, in the order settings shows them;
	// Initial is its default, the first choice when it names none.
	Choices []string
	Initial string
	// Domain kinds are kept for the registrable domain of the origin set, so its every host
	// shares one value, as Chrome keeps Desktop site's.
	Domain bool
	// Android kinds are offered only there.
	Android bool
}

// initial is one of our own kinds' default.
func (k Kind) initial() string {
	if k.Initial != "" {
		return k.Initial
	}
	return k.Choices[0]
}

// The values of our own kinds.
const (
	On  = "on"
	Off = "off"
)

// AdsDefault is whether the ad blocker is on where a site has no setting: on, the owner
// decided.
const AdsDefault = On

// Kinds is every kind the manager knows, in the order settings lists them. A requested
// kind it doesn't know is denied without asking; adding one here is all Go needs to offer
// it (the engine names a requested one in its adapter).
var Kinds = []Kind{
	{Name: Camera, Title: "Camera", Requested: true, Askable: true, Once: true},
	{Name: Microphone, Title: "Microphone", Requested: true, Askable: true, Once: true},
	{Name: Location, Title: "Location", Requested: true, Askable: true, Once: true},
	{Name: Notifications, Title: "Notifications", Requested: true, Askable: true, Gesture: true},
	// As every browser grants it: Blink holds it to a focused page.
	{Name: ClipboardWrite, Title: "Clipboard", Requested: true, Default: engine.PermissionGranted},
	// What the person has copied, from anywhere: asked about only after a press in the page.
	{Name: ClipboardRead, Title: "Clipboard", Requested: true, Askable: true, Gesture: true, Once: true},
	// Granted without asking, as Chrome has it: the screen stays on only while the page shows,
	// and Blink gives motion to a shown page alone.
	{Name: WakeLock, Title: "Keep the screen on", Requested: true, Default: engine.PermissionGranted},
	{Name: Sensors, Title: "Motion sensors", Requested: true, Default: engine.PermissionGranted},
	// The person's own Clear data takes it all the same.
	{Name: Persist, Title: "Keep saved data", Requested: true, Default: engine.PermissionGranted},
	{Name: LocalNetwork, Title: "Local network", Requested: true, Askable: true},
	{Name: LoopbackNetwork, Title: "Apps on device", Requested: true, Askable: true},
	{Name: Downloads, Title: "Automatic downloads", Requested: true, Askable: true, Session: true},
	{Name: Ads, Title: "Ad blocker", Choices: adsChoices()},
	{Name: Links, Title: "Links to other sites", Choices: []string{Allow, Block}},
	// Allow and Block in Links' order, so the two rows' choices sit alike.
	{Name: Popups, Title: "Pop-ups", Choices: []string{Allow, Block}, Initial: Block},
	{Name: Sparks, Title: "Sparks", Choices: []string{On, Off}},
	// As Settings has it, or one of Settings' three ways for this site alone.
	{Name: DownloadNames, Title: "Name downloads", Choices: []string{AsSettings, "auto", "title", "file"}},
	// After Pop-ups' place in the site panel, before Use HTTP/3 (ux's mocks).
	{Name: Translate, Title: "Translate", Choices: []string{Offer, Never}, Initial: Offer},
	{Name: HTTP3, Title: "Use HTTP/3", Choices: []string{On, Off}},
	{Name: Desktop, Title: "Desktop site", Choices: []string{Off, On}, Domain: true, Android: true},
}

// OnAndroid is whether the app runs on Android, where the Android kinds are offered.
var OnAndroid = runtime.GOOS == "android"

// LocationHere is whether the system gives the app a position so far: on a Mac and on Android
// (docs/location.md). Elsewhere Location is refused without asking, and settings has no row for it.
var LocationHere = runtime.GOOS == "darwin" || runtime.GOOS == "android"

// DesktopDefault is whether a site with no Desktop site setting loads as its desktop site.
func DesktopDefault() bool {
	k, _ := kindOf(Desktop)
	return k.initial() == On
}

// keyOf is where origin's value of kind is kept: the origin, or for a Domain kind its
// registrable domain's https origin, which every host under it shares.
func keyOf(origin string, k Kind) string {
	if !k.Domain {
		return origin
	}
	p, err := url.Parse(origin)
	if err != nil || p.Hostname() == "" {
		return origin
	}
	return "https://" + SiteOf(p.Hostname())
}

// AsSettings is a site's value of a kind that follows the setting for every site.
const AsSettings = "default"

func adsChoices() []string {
	if AdsDefault == On {
		return []string{On, Off}
	}
	return []string{Off, On}
}

// kindOf is the kind named name, and whether the manager knows it.
func kindOf(name string) (Kind, bool) {
	i := slices.IndexFunc(Kinds, func(k Kind) bool { return k.Name == name })
	if i < 0 || name == Location && !LocationHere {
		return Kind{}, false
	}
	return Kinds[i], true
}

// Default is a requested kind's answer while nothing else decides it: for an askable kind,
// asking; for one the manager doesn't know, denied.
func Default(kind string) engine.PermissionStatus {
	k, ok := kindOf(kind)
	if !ok || !k.Requested {
		return engine.PermissionDenied
	}
	return k.Default
}

// A site's setting of a kind, and the shell's choices on a prompt.
const (
	Allow   = "allow"
	Block   = "block"
	Once    = "once"
	Dismiss = "dismiss"
)

// Prompt is a request waiting for the person, as a shell is sent it.
type Prompt struct {
	ID     int          `json:"id"`
	Tab    engine.TabID `json:"tab"`
	Origin string       `json:"origin"`
	Kinds  []string     `json:"kinds"`
	// Once says the prompt may offer Allow this time: every kind it asks for offers it.
	Once bool `json:"once"`
	// OS is set when the site is allowed but the OS itself refused Kinds, the camera, the
	// microphone or notifications: "android" or "macos", whose words the shell uses. Such a prompt answers
	// Settings, which opens the OS's settings and keeps it, or Dismiss ("Not now").
	OS string `json:"os,omitempty"`
	// OSOff says the OS has them off for every app, not only this one.
	OSOff bool `json:"osOff,omitempty"`

	req engine.PermissionRequest
	// answers are the statuses of the request's kinds decided before the prompt, by kind.
	answers map[string]engine.PermissionStatus
	// url is the tab's address without its fragment when the prompt opened: a navigation
	// away from it drops the prompt.
	url string
}

// Site is one origin's settings, as settings lists them, in the kinds' order.
type Site struct {
	Origin   string    `json:"origin"`
	Settings []Setting `json:"settings"`
}

// Setting is one kind's setting for a site: Allow or Block.
type Setting struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Value string `json:"value"`
	// Choices are one of our own kinds' values; none for one a page asks for.
	Choices []string `json:"choices,omitempty"`
	// OSOff names the OS, "android" or "macos", while it refuses the app the camera, the
	// microphone or the notifications this setting is of: the site panel says so, with the way to its settings.
	OSOff string `json:"osOff,omitempty"`
	// OSOffForAll says the OS has the kind off for every app.
	OSOffForAll bool `json:"osOffForAll,omitempty"`
}

// Tabs is what the manager reads of the tabs.
type Tabs interface {
	URLOf(tab engine.TabID) (string, bool)
}

// Manager keeps one profile's decisions and the open prompts.
type Manager struct {
	path   string
	answer func(id engine.PermissionID, statuses []engine.PermissionStatus)
	tabs   Tabs
	// sites is origin → kind → Allow or Block.
	sites map[string]map[string]string
	// session is the same for the kinds whose answer holds only until the app quits.
	session map[string]map[string]string
	// downloaded is the origin of each tab's page once it has started a download: its next
	// with no click asks.
	downloaded map[engine.TabID]string
	// open is each tab's prompt, and waiting the requests behind it, in order.
	open    map[engine.TabID]*Prompt
	waiting map[engine.TabID][]engine.PermissionRequest
	// asked is every request not answered yet, prompt or OS question, with those that joined it.
	asked map[engine.PermissionID]*asked
	// loads counts each tab's page loads, which tells a page from the same address loaded again.
	loads map[engine.TabID]int
	// once is what each tab was allowed this time: its origin, and the kinds.
	once      map[engine.TabID]onceGrant
	last      int
	onPrompts []func()
	onSites   []func()

	// osMedia is the OS's own camera, microphone and notifications permission, and osName its name for the
	// prompt's words; nil where the OS lets the app use them all.
	osMedia OS
	osName  string
	// quiet is what each tab's page was told Not now about on an OS prompt: until the tab leaves
	// the page, the OS's no to those kinds is answered denied, with no prompt.
	quiet map[engine.TabID]quiet
}

// OS is the OS's own permission for the app's camera and microphone (oskit/media) and its
// notifications (oskit/notify), which a page's need besides the site's setting, as Chrome's
// do.
type OS interface {
	Allowed(kind string) bool
	// Off says the OS has kind off for every app: letting this one use it wouldn't do.
	Off(kind string) bool
	Ask(kinds []string, answered func(allowed map[string]bool))
	OpenSettings(kind string)
}

// quiet is a page, and the kinds its tab's person said Not now to the OS's prompts about.
type quiet struct {
	url   string
	kinds []string
}

// OSKinds are the kinds the OS may keep a permission of its own for.
var OSKinds = []string{Camera, Microphone, Location, Notifications}

// Settings is an OS prompt's answer: open the OS's settings, the prompt staying until the OS
// allows or the person says Not now (Dismiss).
const Settings = "settings"

// UseOS has what OSKinds a site is granted checked with the OS too, which is named name in
// the prompt ("android", "macos"). Set once, as the app starts.
func (m *Manager) UseOS(o OS, name string) { m.osMedia, m.osName = o, name }

// Returned is the app back in front, as after the OS's settings: an OS prompt whose kinds the
// OS now allows answers its page granted.
func (m *Manager) Returned() {
	if m.osMedia == nil {
		return
	}
	for _, p := range m.Prompts() {
		if p.OS == "" {
			continue
		}
		if !slices.ContainsFunc(p.Kinds, func(k string) bool { return !m.osMedia.Allowed(k) }) {
			m.close(m.open[p.Tab], engine.PermissionGranted)
		} else if off := slices.ContainsFunc(p.Kinds, m.osMedia.Off); off != p.OSOff {
			// Location turned on for the phone, say, and still not for the app: the other words.
			m.open[p.Tab].OSOff = off
			m.changed()
		}
	}
}

// asked is a request with no answer yet, its page, and the same request made again meanwhile.
type asked struct {
	req  engine.PermissionRequest
	url  string
	load int
	same []engine.PermissionRequest
}

type onceGrant struct {
	origin string
	kinds  map[string]bool
}

// New reads the decisions kept in the profile folder dir. answer is how a request's
// statuses go back to the engine.
func New(dir string, t Tabs, answer func(engine.PermissionID, []engine.PermissionStatus)) *Manager {
	m := &Manager{
		path:       filepath.Join(dir, "sites.json"),
		answer:     answer,
		tabs:       t,
		sites:      map[string]map[string]string{},
		session:    map[string]map[string]string{},
		downloaded: map[engine.TabID]string{},
		open:       map[engine.TabID]*Prompt{},
		waiting:    map[engine.TabID][]engine.PermissionRequest{},
		asked:      map[engine.PermissionID]*asked{},
		loads:      map[engine.TabID]int{},
		once:       map[engine.TabID]onceGrant{},
		quiet:      map[engine.TabID]quiet{},
	}
	b, err := os.ReadFile(m.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		timeline.Errorf("permissions: %v", err)
	default:
		if err := json.Unmarshal(b, &m.sites); err != nil {
			timeline.Errorf("permissions: %s: %v", m.path, err)
			m.sites = map[string]map[string]string{}
		}
		// A kind no longer known goes, as each spark's own switch did when one switch for
		// all of them took its place.
		for origin, kinds := range m.sites {
			for k := range kinds {
				if _, ok := kindOf(k); !ok {
					delete(kinds, k)
				}
			}
			if len(kinds) == 0 {
				delete(m.sites, origin)
			}
		}
	}
	return m
}

// OnPromptsChanged calls f whenever a prompt opens or goes.
func (m *Manager) OnPromptsChanged(f func()) { m.onPrompts = append(m.onPrompts, f) }

// OnSitesChanged calls f whenever a decision is kept or removed.
func (m *Manager) OnSitesChanged(f func()) { m.onSites = append(m.onSites, f) }

// Status is a kind's state for origin in tab's page, 0 for a page in no tab, such as a
// worker's: what a page reads, and what answers a request with no prompt.
func (m *Manager) Status(tab engine.TabID, origin, kind string) engine.PermissionStatus {
	if kind == LocalNetworkAccess {
		return both(m.Status(tab, origin, LocalNetwork), m.Status(tab, origin, LoopbackNetwork))
	}
	k, ok := kindOf(kind)
	if !ok || !k.Requested || !k.Askable {
		return Default(kind)
	}
	// No site to ask about.
	if origin == "null" {
		return engine.PermissionDenied
	}
	decided := m.sites[origin][kind]
	if k.Session {
		decided = m.session[origin][kind]
	}
	switch decided {
	case Allow:
		return engine.PermissionGranted
	case Block:
		return engine.PermissionDenied
	}
	if g, ok := m.once[tab]; ok && tab != 0 && g.origin == origin && g.kinds[kind] {
		return engine.PermissionGranted
	}
	return engine.PermissionAsk
}

// both is the local network kinds' status as one, as Chrome's
// LocalNetworkAccessCompatPermissionContext has it: the one decided where the other asks,
// else denied where either is, else what both are.
func both(local, loopback engine.PermissionStatus) engine.PermissionStatus {
	switch {
	case local != engine.PermissionAsk && loopback == engine.PermissionAsk:
		return local
	case loopback != engine.PermissionAsk && local == engine.PermissionAsk:
		return loopback
	case local == engine.PermissionDenied || loopback == engine.PermissionDenied:
		return engine.PermissionDenied
	}
	return local
}

// Request takes a page's request: answered at once when every kind is decided, else a
// prompt for the rest, or a wait behind the tab's prompt. The same request again from the same
// page gets the first one's answer, as Chrome has it: Chromium drops a request for the location
// as its page is hidden, and makes it again as the page is back.
func (m *Manager) Request(r engine.PermissionRequest) {
	u, _ := m.tabs.URLOf(r.Tab)
	for _, a := range m.asked {
		if r.Tab != 0 && a.req.Tab == r.Tab && a.req.Origin == r.Origin && a.url == page(u) && a.load == m.loads[r.Tab] &&
			slices.Equal(a.req.Kinds, r.Kinds) && !slices.Contains(r.Kinds, Downloads) {
			a.same = append(a.same, r)
			return
		}
	}
	m.asked[r.ID] = &asked{req: r, url: page(u), load: m.loads[r.Tab]}
	m.decide(r)
}

func (m *Manager) decide(r engine.PermissionRequest) {
	answers := map[string]engine.PermissionStatus{}
	var ask []string
	for _, k := range r.Kinds {
		if k == Downloads && m.downloadGoes(r) {
			answers[k] = engine.PermissionGranted
			continue
		}
		s := m.Status(r.Tab, r.Origin, k)
		// A page in no tab has nowhere to show a prompt, and some kinds need a press.
		if s == engine.PermissionAsk && (r.Tab == 0 || (gesture(k) && !r.Gesture)) {
			answers[k] = engine.PermissionAsk
			continue
		}
		if s == engine.PermissionAsk {
			if !slices.Contains(ask, k) {
				ask = append(ask, k)
			}
			continue
		}
		answers[k] = s
	}
	if len(ask) == 0 {
		m.reply(r, answers)
		return
	}
	if m.open[r.Tab] != nil {
		m.waiting[r.Tab] = append(m.waiting[r.Tab], r)
		return
	}
	u, _ := m.tabs.URLOf(r.Tab)
	m.last++
	p := &Prompt{ID: m.last, Tab: r.Tab, Origin: r.Origin, Kinds: ask, req: r, answers: answers, url: page(u)}
	p.Once = true
	for _, k := range ask {
		kind, _ := kindOf(k)
		p.Once = p.Once && kind.Once
	}
	m.open[r.Tab] = p
	m.changed()
}

// downloadGoes says a download a tab's page starts goes with no question: one started by a
// click, and the first the page starts, as Chrome has it. Either way the page has had its
// one: the next with no click is for the site's answer, or a prompt.
func (m *Manager) downloadGoes(r engine.PermissionRequest) bool {
	if r.Tab == 0 {
		return r.Gesture
	}
	first := m.downloaded[r.Tab] != r.Origin
	m.downloaded[r.Tab] = r.Origin
	return r.Gesture || first
}

// Committed is a tab showing another page: on another origin, its page's first download is
// still to come, and a question about the last page's downloads goes. Such a question
// outlives TabChanged, since a link that becomes a download changes the tab's address for a
// moment and nothing else.
func (m *Manager) Committed(tab engine.TabID, u string) {
	m.loads[tab]++
	if o, ok := m.downloaded[tab]; ok && Origin(u) != o {
		delete(m.downloaded, tab)
	}
	if p := m.open[tab]; p != nil && p.downloads() && Origin(u) != p.Origin {
		m.dropTab(tab)
	}
}

// downloads says the prompt asks about a page's downloads.
func (p *Prompt) downloads() bool { return slices.Contains(p.Kinds, Downloads) }

// Answer is the person's choice on prompt id: Allow, Once, Block or Dismiss. An answer to a
// prompt no longer open is ignored.
func (m *Manager) Answer(id int, choice string) {
	p := m.byID(id)
	if p == nil {
		return
	}
	if p.OS != "" {
		switch choice {
		case Settings:
			kind := p.Kinds[0]
			if slices.Contains(p.Kinds, Camera) {
				kind = Camera
			}
			m.osMedia.OpenSettings(kind)
		case Dismiss:
			// One of another page went as the tab left it, so the kinds are all this page's.
			m.quiet[p.Tab] = quiet{p.url, append(m.quiet[p.Tab].kinds, p.Kinds...)}
			m.close(p, engine.PermissionDenied)
		}
		return
	}
	var s engine.PermissionStatus
	switch choice {
	case Allow:
		s = engine.PermissionGranted
		m.keep(p.Origin, p.Kinds, Allow)
	case Once:
		if !p.Once {
			return
		}
		s = engine.PermissionGranted
		g := m.once[p.Tab]
		if g.origin != p.Origin {
			g = onceGrant{origin: p.Origin, kinds: map[string]bool{}}
		}
		for _, k := range p.Kinds {
			g.kinds[k] = true
		}
		m.once[p.Tab] = g
	case Block:
		s = engine.PermissionDenied
		m.keep(p.Origin, p.Kinds, Block)
	case Dismiss:
		s = engine.PermissionAsk
	default:
		return
	}
	m.close(p, s)
}

// Prompts is the open prompts, in the order they opened.
func (m *Manager) Prompts() []Prompt {
	list := []Prompt{}
	for _, p := range m.open {
		list = append(list, *p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	return list
}

// Sites is every origin with a decision, by origin.
func (m *Manager) Sites() []Site {
	list := []Site{}
	for o, values := range m.sites {
		site := Site{Origin: o, Settings: []Setting{}}
		for _, k := range Kinds {
			if v, ok := values[k.Name]; ok {
				site.Settings = append(site.Settings, Setting{Kind: k.Name, Title: k.Title, Value: v, Choices: k.Choices})
			}
		}
		list = append(list, site)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Origin < list[j].Origin })
	return list
}

// Set keeps value as origin's setting of kind, or forgets it for "": Allow or Block for a
// kind that can be asked about, one of its choices for one of ours, where its default is
// forgetting. The rest have their default.
func (m *Manager) Set(origin, kind, value string) {
	k, ok := kindOf(kind)
	if !ok || Origin(origin) != origin || origin == "" {
		return
	}
	origin = keyOf(origin, k)
	if len(k.Choices) > 0 {
		switch {
		case value == "" || value == k.initial():
			m.Forget(origin, kind)
		case slices.Contains(k.Choices, value):
			m.keep(origin, []string{kind}, value)
		}
		return
	}
	if !k.Askable || k.Session {
		return
	}
	switch value {
	case "":
		m.Forget(origin, kind)
	case Allow, Block:
		m.keep(origin, []string{kind}, value)
	}
}

// Value is origin's value of one of our own kinds: what it keeps, or the kind's default.
func (m *Manager) Value(origin, kind string) string {
	k, ok := kindOf(kind)
	if !ok || len(k.Choices) == 0 {
		return ""
	}
	// A value no longer among the kind's choices, as New tab of Links, reads as its default.
	if v, ok := m.sites[keyOf(origin, k)][kind]; ok && slices.Contains(k.Choices, v) {
		return v
	}
	return k.initial()
}

// SettingsOf is origin's value of each kind settings can set, in order, "" where it has
// none.
func (m *Manager) SettingsOf(origin string) []Setting {
	list := Settable()
	for i := range list {
		if len(list[i].Choices) > 0 {
			list[i].Value = m.Value(origin, list[i].Kind)
		} else {
			list[i].Value = m.sites[origin][list[i].Kind]
		}
	}
	return list
}

// Settable is the kinds settings can set for a site, in order: each one's name and title.
func Settable() []Setting {
	list := []Setting{}
	for _, k := range Kinds {
		if k.Android && !OnAndroid || k.Name == Location && !LocationHere {
			continue
		}
		if k.Askable && !k.Session || len(k.Choices) > 0 {
			s := Setting{Kind: k.Name, Title: k.Title, Choices: k.Choices}
			if len(k.Choices) > 0 {
				s.Value = k.initial()
			}
			list = append(list, s)
		}
	}
	return list
}

// Forget removes the decision for origin's kind, or every one of origin's with kind "".
// The site asks again next time.
func (m *Manager) Forget(origin, kind string) {
	if k, ok := kindOf(kind); ok {
		origin = keyOf(origin, k)
	}
	kinds := m.sites[origin]
	if kinds == nil {
		return
	}
	if kind == "" {
		delete(m.sites, origin)
	} else {
		delete(kinds, kind)
		if len(kinds) == 0 {
			delete(m.sites, origin)
		}
	}
	m.save()
}

// TabChanged drops the tab's prompt when it left the page that asked, and what it was
// allowed this time when it left the origin.
func (m *Manager) TabChanged(tab engine.TabID, u string) {
	if g, ok := m.once[tab]; ok && Origin(u) != g.origin {
		delete(m.once, tab)
	}
	if q, ok := m.quiet[tab]; ok && page(u) != q.url {
		delete(m.quiet, tab)
	}
	if p := m.open[tab]; p != nil && !p.downloads() && page(u) != p.url {
		m.dropTab(tab)
	}
}

// TabClosed answers the tab's prompts as dismissed and forgets the tab.
func (m *Manager) TabClosed(tab engine.TabID) {
	delete(m.once, tab)
	delete(m.quiet, tab)
	delete(m.downloaded, tab)
	m.dropTab(tab)
	delete(m.loads, tab)
}

func (m *Manager) dropTab(tab engine.TabID) {
	waiting := m.waiting[tab]
	delete(m.waiting, tab)
	for _, r := range waiting {
		m.reply(r, dismissed(r))
	}
	if p := m.open[tab]; p != nil {
		s := engine.PermissionAsk
		if p.OS != "" {
			s = engine.PermissionDenied
		}
		m.close(p, s)
	}
}

func dismissed(r engine.PermissionRequest) map[string]engine.PermissionStatus {
	a := map[string]engine.PermissionStatus{}
	for _, k := range r.Kinds {
		a[k] = engine.PermissionAsk
	}
	return a
}

// close answers p's kinds with s, and takes the next request waiting in its tab.
func (m *Manager) close(p *Prompt, s engine.PermissionStatus) {
	delete(m.open, p.Tab)
	for _, k := range p.Kinds {
		p.answers[k] = s
	}
	if p.OS != "" {
		m.send(p.req, p.answers)
	} else {
		m.reply(p.req, p.answers)
	}
	m.changed()
	if next := m.waiting[p.Tab]; len(next) > 0 {
		m.waiting[p.Tab] = next[1:]
		if len(next) == 1 {
			delete(m.waiting, p.Tab)
		}
		m.decide(next[0])
	}
}

// reply answers r with answers, once the OS has allowed what the site was granted of its
// camera, microphone and notifications: what it refuses becomes an OS prompt on the tab, or after Not now on
// that page, denied.
func (m *Manager) reply(r engine.PermissionRequest, answers map[string]engine.PermissionStatus) {
	var need []string
	if m.osMedia != nil {
		for _, k := range r.Kinds {
			if slices.Contains(OSKinds, k) && answers[k] == engine.PermissionGranted && !slices.Contains(need, k) && !m.osMedia.Allowed(k) {
				need = append(need, k)
			}
		}
	}
	if len(need) == 0 {
		m.send(r, answers)
		return
	}
	u, _ := m.tabs.URLOf(r.Tab)
	at := page(u)
	if q := m.quiet[r.Tab]; q.url == at {
		said := func(k string) bool { return slices.Contains(q.kinds, k) }
		answers = deny(answers, slices.DeleteFunc(slices.Clone(need), func(k string) bool { return !said(k) }))
		if need = slices.DeleteFunc(need, said); len(need) == 0 {
			m.send(r, answers)
			return
		}
	}
	m.osMedia.Ask(need, func(allowed map[string]bool) {
		var refused []string
		for _, k := range need {
			if !allowed[k] {
				refused = append(refused, k)
			}
		}
		u, ok := m.tabs.URLOf(r.Tab)
		switch {
		case len(refused) == 0:
			m.send(r, answers)
		case !ok || page(u) != at || m.open[r.Tab] != nil:
			// The tab is gone or left the page, or shows another prompt meanwhile: the page gets
			// its denial.
			m.send(r, deny(answers, refused))
		default:
			m.last++
			m.open[r.Tab] = &Prompt{ID: m.last, Tab: r.Tab, Origin: r.Origin, Kinds: refused, OS: m.osName, OSOff: slices.ContainsFunc(refused, m.osMedia.Off), req: r, answers: answers, url: page(u)}
			m.changed()
		}
	})
}

// deny is answers with kinds denied.
func deny(answers map[string]engine.PermissionStatus, kinds []string) map[string]engine.PermissionStatus {
	out := maps.Clone(answers)
	for _, k := range kinds {
		out[k] = engine.PermissionDenied
	}
	return out
}

// send answers r with answers, to the engine, and those that joined it.
func (m *Manager) send(r engine.PermissionRequest, answers map[string]engine.PermissionStatus) {
	statuses := make([]engine.PermissionStatus, len(r.Kinds))
	for i, k := range r.Kinds {
		statuses[i] = answers[k]
	}
	a := m.asked[r.ID]
	delete(m.asked, r.ID)
	m.answer(r.ID, statuses)
	if a != nil {
		for _, same := range a.same {
			m.answer(same.ID, statuses)
		}
	}
}

func (m *Manager) byID(id int) *Prompt {
	for _, p := range m.open {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (m *Manager) keep(origin string, kinds []string, decision string) {
	kept := false
	for _, k := range kinds {
		into := m.sites
		if kind, _ := kindOf(k); kind.Session {
			into = m.session
		} else {
			kept = true
		}
		if into[origin] == nil {
			into[origin] = map[string]string{}
		}
		into[origin][k] = decision
	}
	if kept {
		m.save()
	}
}

func (m *Manager) save() {
	b, err := json.MarshalIndent(m.sites, "", "  ")
	if err == nil {
		// A new file renamed over the old, so no crash leaves half of one.
		tmp := m.path + ".tmp"
		if err = os.WriteFile(tmp, append(bytes.TrimSpace(b), '\n'), 0o600); err == nil {
			err = os.Rename(tmp, m.path)
		}
	}
	if err != nil {
		timeline.Errorf("permissions: %v", err)
	}
	for _, f := range m.onSites {
		f()
	}
}

func (m *Manager) changed() {
	for _, f := range m.onPrompts {
		f()
	}
}

// page is an address without its fragment: a change of fragment stays in the document.
func page(u string) string {
	if i := strings.IndexByte(u, '#'); i >= 0 {
		return u[:i]
	}
	return u
}

// Origin is an address's origin as the engine writes one: scheme, host, and a port that
// isn't the scheme's own.
func Origin(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return ""
	}
	host := strings.ToLower(p.Host)
	if (p.Scheme == "https" && p.Port() == "443") || (p.Scheme == "http" && p.Port() == "80") {
		host = strings.TrimSuffix(host, ":"+p.Port())
	}
	o := p.Scheme + "://" + host
	return o
}

func gesture(kind string) bool {
	k, _ := kindOf(kind)
	return k.Gesture
}

// SameSite says whether two addresses are on one site: the same registrable domain, by the
// public suffix list (a.example.co.uk and b.example.co.uk are; example.co.uk and
// other.co.uk aren't), over http or https alike. The blank page, or an address with no
// host, is no site's.
func SameSite(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil || ua.Hostname() == "" || ub.Hostname() == "" {
		return false
	}
	return SiteOf(ua.Hostname()) == SiteOf(ub.Hostname())
}

// SiteOf is a host's site, its registrable domain, as the Public Suffix List has it.
func SiteOf(host string) string {
	host = strings.ToLower(host)
	if d, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return d
	}
	// An address, localhost, or a suffix itself is its own site.
	return host
}

// DesktopDomains is the registrable domains whose Desktop site isn't the default, sorted:
// the engine asks for their pages the other way.
func (m *Manager) DesktopDomains() []string {
	k, _ := kindOf(Desktop)
	d := []string{}
	for key, values := range m.sites {
		if v, ok := values[Desktop]; ok && v != k.initial() {
			if p, err := url.Parse(key); err == nil && p.Hostname() != "" {
				d = append(d, p.Hostname())
			}
		}
	}
	slices.Sort(d)
	return d
}
