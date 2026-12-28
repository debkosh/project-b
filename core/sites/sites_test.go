package sites

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"projectb/engine"
)

type fakeTabs map[engine.TabID]string

func (f fakeTabs) URLOf(tab engine.TabID) (string, bool) { u, ok := f[tab]; return u, ok }

type answers map[engine.PermissionID][]engine.PermissionStatus

const (
	G = engine.PermissionGranted
	D = engine.PermissionDenied
	A = engine.PermissionAsk
)

func setup(t *testing.T, dir string) (*Manager, fakeTabs, answers) {
	t.Helper()
	tabs := fakeTabs{1: "https://meet.test/room", 2: "https://news.test/"}
	got := answers{}
	m := New(dir, tabs, func(id engine.PermissionID, s []engine.PermissionStatus) { got[id] = s })
	return m, tabs, got
}

func ask(m *Manager, id engine.PermissionID, tab engine.TabID, origin string, gesture bool, kinds ...string) {
	m.Request(engine.PermissionRequest{ID: id, Tab: tab, Origin: origin, Kinds: kinds, Gesture: gesture})
}

func want(t *testing.T, got answers, id engine.PermissionID, s ...engine.PermissionStatus) {
	t.Helper()
	if !reflect.DeepEqual(got[id], s) {
		t.Fatalf("request %d answered %v, want %v", id, got[id], s)
	}
}

func TestAPromptAllowedIsKeptForTheSiteAcrossARestart(t *testing.T) {
	dir := t.TempDir()
	m, _, got := setup(t, dir)
	ask(m, 1, 1, "https://meet.test", true, Camera, Microphone)
	p := m.Prompts()
	if len(p) != 1 || p[0].Tab != 1 || !reflect.DeepEqual(p[0].Kinds, []string{Camera, Microphone}) || !p[0].Once {
		t.Fatalf("prompts %+v", p)
	}
	if got[1] != nil {
		t.Fatal("answered before the person did")
	}
	m.Answer(p[0].ID, Allow)
	want(t, got, 1, G, G)
	if len(m.Prompts()) != 0 {
		t.Fatal("the prompt stayed")
	}
	again, _, got2 := setup(t, dir)
	ask(again, 2, 2, "https://meet.test", false, Camera)
	want(t, got2, 2, G)
	if s := again.Status(0, "https://meet.test", Microphone); s != G {
		t.Fatalf("status %v", s)
	}
	if len(again.Prompts()) != 0 {
		t.Fatal("a decided kind prompted")
	}
}

func TestBlockIsKeptAndDismissKeepsNothing(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	ask(m, 1, 1, "https://meet.test", true, Camera)
	m.Answer(m.Prompts()[0].ID, Block)
	want(t, got, 1, D)
	ask(m, 2, 1, "https://meet.test", true, Camera)
	want(t, got, 2, D)

	ask(m, 3, 2, "https://news.test", true, Notifications)
	p := m.Prompts()[0]
	if p.Once {
		t.Fatal("notifications offered Allow this time")
	}
	m.Answer(p.ID, Once) // not offered: ignored
	if got[3] != nil {
		t.Fatal("Allow this time answered a notifications prompt")
	}
	m.Answer(p.ID, Dismiss)
	want(t, got, 3, A)
	if s := m.Status(2, "https://news.test", Notifications); s != A {
		t.Fatalf("dismiss kept %v", s)
	}
	if len(m.Sites()) != 1 {
		t.Fatalf("sites %+v", m.Sites())
	}
}

func TestAllowThisTimeLastsUntilTheTabLeavesTheOrigin(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	ask(m, 1, 1, "https://meet.test", true, Camera)
	m.Answer(m.Prompts()[0].ID, Once)
	want(t, got, 1, G)
	ask(m, 2, 1, "https://meet.test", true, Camera)
	want(t, got, 2, G)
	if s := m.Status(2, "https://meet.test", Camera); s != A {
		t.Fatalf("another tab got this time's grant: %v", s)
	}
	m.TabChanged(1, "https://meet.test/other")
	if s := m.Status(1, "https://meet.test", Camera); s != G {
		t.Fatalf("a page of the same origin lost it: %v", s)
	}
	m.TabChanged(1, "https://elsewhere.test/")
	if s := m.Status(1, "https://meet.test", Camera); s != A {
		t.Fatalf("kept after leaving the origin: %v", s)
	}
	if len(m.Sites()) != 0 {
		t.Fatal("this time's grant was kept")
	}
}

func TestANotificationsRequestWithoutAPressGetsNoPrompt(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	ask(m, 1, 1, "https://meet.test", false, Notifications)
	want(t, got, 1, A)
	if len(m.Prompts()) != 0 {
		t.Fatal("a page put up a prompt on its own")
	}
	// Camera may ask without a press, as Meet does on load.
	ask(m, 2, 1, "https://meet.test", false, Camera)
	if len(m.Prompts()) != 1 {
		t.Fatal("camera without a press got no prompt")
	}
}

func TestClipboardWriteIsGrantedAndOtherKindsDeniedWithoutAsking(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	ask(m, 1, 1, "https://meet.test", true, ClipboardWrite, "midi")
	want(t, got, 1, G, D)
	if len(m.Prompts()) != 0 {
		t.Fatal("prompted")
	}
}

func TestTheScreenSensorsAndSavedDataAreGrantedWithoutAsking(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	ask(m, 1, 1, "https://recipe.test", false, WakeLock, Sensors, Persist)
	want(t, got, 1, G, G, G)
	if len(m.Prompts()) != 0 {
		t.Fatal("prompted")
	}
	for _, s := range Settable() {
		if s.Kind == WakeLock || s.Kind == Sensors || s.Kind == Persist {
			t.Errorf("settings has a row for %s, which nothing can change", s.Kind)
		}
	}
}

// What the person copied may be a password: a page never gets it unasked, and can't put up the
// question itself.
func TestReadingTheClipboardAsksAndOnlyFromAPress(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	const site = "https://editor.test"
	ask(m, 1, 1, site, false, ClipboardRead)
	want(t, got, 1, A)
	if len(m.Prompts()) != 0 {
		t.Fatal("a page put up the question with no press")
	}
	ask(m, 2, 0, site, true, ClipboardRead)
	want(t, got, 2, A) // a page in no tab, such as a worker's
	ask(m, 3, 1, site, true, ClipboardRead)
	p := m.Prompts()
	if len(p) != 1 || !p[0].Once {
		t.Fatalf("prompts %+v, want one that offers Allow this time", p)
	}
	m.Answer(p[0].ID, Once)
	want(t, got, 3, G)
	if s := m.Status(1, "https://ads.test", ClipboardRead); s != A {
		t.Fatalf("a frame from another site has %v, want its own question", s)
	}
	m.TabChanged(1, "https://other.test/")
	if s := m.Status(1, site, ClipboardRead); s != A {
		t.Fatalf("after the tab left, %v: Allow this time outlived its page", s)
	}
	ask(m, 4, 1, site, true, ClipboardRead)
	m.Answer(m.Prompts()[0].ID, Block)
	want(t, got, 4, D)
	m.Forget(site, ClipboardRead)
	if s := m.Status(1, site, ClipboardRead); s != A {
		t.Fatalf("forgotten in settings, %v, want asking", s)
	}
}

func TestARequestWaitsBehindItsTabsPromptAndAskOnlyForWhatIsUndecided(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	ask(m, 1, 1, "https://meet.test", true, Camera)
	ask(m, 2, 1, "https://meet.test", true, Camera, Microphone)
	ask(m, 3, 2, "https://news.test", true, Notifications)
	if n := len(m.Prompts()); n != 2 {
		t.Fatalf("%d prompts, want one per tab", n)
	}
	m.Answer(m.Prompts()[0].ID, Allow)
	want(t, got, 1, G)
	p := m.Prompts()
	if len(p) != 2 || p[1].Tab != 1 || !reflect.DeepEqual(p[1].Kinds, []string{Microphone}) {
		t.Fatalf("next prompt %+v", p)
	}
	m.Answer(p[1].ID, Block)
	want(t, got, 2, G, D)
}

func TestAPromptGoesWhenItsTabNavigatesOrClosesAndALateAnswerIsIgnored(t *testing.T) {
	m, tabs, got := setup(t, t.TempDir())
	ask(m, 1, 1, "https://meet.test", true, Camera)
	ask(m, 2, 1, "https://meet.test", true, Microphone)
	id := m.Prompts()[0].ID
	m.TabChanged(1, "https://meet.test/room#chat") // the same document
	if len(m.Prompts()) != 1 {
		t.Fatal("a fragment change dropped the prompt")
	}
	m.TabChanged(1, "https://meet.test/other")
	want(t, got, 1, A)
	want(t, got, 2, A)
	if len(m.Prompts()) != 0 {
		t.Fatal("the prompt stayed after the tab navigated")
	}
	m.Answer(id, Allow)
	if len(m.Sites()) != 0 {
		t.Fatal("a late answer was kept")
	}

	tabs[2] = "https://news.test/"
	ask(m, 3, 2, "https://news.test", true, Notifications)
	m.TabClosed(2)
	want(t, got, 3, A)
}

func TestForgetMakesASiteAskAgain(t *testing.T) {
	m, _, _ := setup(t, t.TempDir())
	ask(m, 1, 1, "https://meet.test", true, Camera, Microphone)
	m.Answer(m.Prompts()[0].ID, Allow)
	m.Forget("https://meet.test", Camera)
	if m.Status(0, "https://meet.test", Camera) != A || m.Status(0, "https://meet.test", Microphone) != G {
		t.Fatal("forget removed the wrong kind")
	}
	m.Forget("https://meet.test", "")
	if len(m.Sites()) != 0 {
		t.Fatalf("sites %+v", m.Sites())
	}
}

func TestOriginIsTheEnginesForm(t *testing.T) {
	for u, o := range map[string]string{
		"https://Meet.test:443/a": "https://meet.test",
		"http://localhost:8080/x": "http://localhost:8080",
		"about:blank":             "",
	} {
		if got := Origin(u); got != o {
			t.Errorf("%s: %q, want %q", u, got, o)
		}
	}
}

// Every sandboxed frame has the origin "null", whatever site it is on: an answer kept for it
// would be an answer for them all, so it is asked nothing and refused.
func TestAFrameWithNoSiteOfItsOwnIsRefused(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	m.Set("null", ClipboardRead, Allow)
	id := engine.PermissionID(0)
	for _, k := range Kinds {
		// A download after a press goes with no question, as anywhere.
		if !k.Requested || !k.Askable || k.Name == Downloads {
			continue
		}
		id++
		ask(m, id, 1, "null", true, k.Name)
		want(t, got, id, D)
	}
	if id < 5 || len(m.Prompts()) != 0 {
		t.Fatalf("%d kinds tried, prompts %+v", id, m.Prompts())
	}
}

func TestSettingsSetsAnAskableKindForASite(t *testing.T) {
	locationHere(t, false)
	m, _, got := setup(t, t.TempDir())
	m.Set("https://meet.test", Camera, Block)
	m.Set("https://meet.test", ClipboardWrite, Block) // not askable: ignored
	m.Set("https://meet.test/x", Camera, Allow)       // not an origin: ignored
	ask(m, 1, 1, "https://meet.test", true, Camera, ClipboardWrite)
	want(t, got, 1, D, G)
	m.Set("https://meet.test", Camera, "")
	if m.Status(0, "https://meet.test", Camera) != A || len(m.Sites()) != 0 {
		t.Fatalf("reset kept %+v", m.Sites())
	}
	if s := Settable(); len(s) != 13 || s[12].Kind != HTTP3 || s[12].Value != On || s[11].Kind != Translate || s[11].Value != Offer || s[10].Kind != DownloadNames || s[10].Value != AsSettings || s[3].Kind != ClipboardRead || s[4].Kind != LocalNetwork || s[5].Kind != LoopbackNetwork || s[5].Title != "Apps on device" || s[6].Kind != Ads || s[7].Kind != Links || s[8].Kind != Popups || s[8].Value != Block || s[7].Value != Allow || s[9].Kind != Sparks || s[0].Kind != Camera || s[0].Title != "Camera" {
		t.Fatalf("settable %+v", s)
	}
}

func TestOurOwnKindsKeepOnlyWhatIsntTheirDefault(t *testing.T) {
	locationHere(t, false)
	m, _, _ := setup(t, t.TempDir())
	o := "https://news.test"
	if m.Value(o, Ads) != On || m.Value(o, Links) != Allow || m.Value(o, Sparks) != On {
		t.Fatalf("defaults %q %q", m.Value(o, Ads), m.Value(o, Links))
	}
	m.Set(o, Ads, Off)
	m.Set(o, Links, Block)
	m.Set(o, Sparks, Off)
	m.Set(o, Links, "sideways")    // not a choice: ignored
	m.Set(o, "spark:ab12cd34", On) // no such kind: ignored
	if m.Value(o, Ads) != Off || m.Value(o, Links) != Block || m.Value(o, Sparks) != Off {
		t.Fatalf("set %+v", m.Sites())
	}
	got := m.SettingsOf(o)
	if got[6].Value != Off || got[7].Value != Block || got[0].Value != "" {
		t.Fatalf("settings of %+v", got)
	}
	m.Set(o, Ads, On)
	m.Set(o, Links, Allow)
	m.Set(o, Sparks, On)
	if len(m.Sites()) != 0 {
		t.Fatalf("the defaults are kept: %+v", m.Sites())
	}
}

// A site is one registrable domain, over http or https: subdomains are one site, two
// domains under a public suffix are two, and the blank page is none.
func TestSameSiteIsOneRegistrableDomain(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"https://narto-drama.com/x", "https://www.narto-drama.com/y", true},
		{"http://news.example.co.uk/", "https://shop.example.co.uk/", true},
		{"https://example.co.uk/", "https://other.co.uk/", false},
		{"https://a.github.io/", "https://b.github.io/", false},
		{"http://localhost:8765/", "http://localhost:9000/", true},
		{"http://localhost:8765/", "http://127.0.0.1:8765/", false},
		{"https://shop.test/", "about:blank", false},
		{"https://shop.test/", "", false},
	} {
		if got := SameSite(c.a, c.b); got != c.same {
			t.Errorf("%s and %s: %v, want %v", c.a, c.b, got, c.same)
		}
	}
}

// Links to other sites is Allow or Block; a site kept at New tab, which it no longer
// offers, reads as Allow.
func TestLinksIsAllowOrBlock(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "sites.json"), []byte(`{"https://shop.test":{"links":"newtab"}}`), 0o600)
	m, _, _ := setup(t, dir)
	if v := m.Value("https://shop.test", Links); v != Allow {
		t.Fatalf("a kept New tab reads %q", v)
	}
	m.Set("https://shop.test", Links, "newtab")
	if v := m.Value("https://shop.test", Links); v != Allow {
		t.Fatalf("New tab set reads %q", v)
	}
}

// Each spark's own switch for a site, which one switch for all of them replaced, goes when
// the settings are read, and a site with nothing else goes with it.
func TestEachSparksOwnSwitchGoes(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "sites.json"), []byte(`{"https://a.test":{"spark:ab12cd34":"off"},"https://b.test":{"spark:ab12cd34":"off","ads":"off"}}`), 0o600)
	m, _, _ := setup(t, dir)
	if s := m.Sites(); len(s) != 1 || s[0].Origin != "https://b.test" || len(s[0].Settings) != 1 || m.Value("https://b.test", Sparks) != On {
		t.Fatalf("%+v", s)
	}
}

// A page's downloads (docs/video-streams.md): its first with no click goes, a later one with
// no click asks, and one started by a click goes. The answer holds for the site, in every
// tab, until the app quits: it is kept in no file, and settings has no row for it.
func TestAPagesDownloadsWithNoClickAskAfterTheFirst(t *testing.T) {
	dir := t.TempDir()
	m, tabs, got := setup(t, dir)
	const news = "https://news.test"
	ask(m, 1, 2, news, false, Downloads)
	want(t, got, 1, G)
	if len(m.Prompts()) != 0 {
		t.Fatal("the first download asked")
	}
	ask(m, 2, 2, news, false, Downloads)
	p := m.Prompts()
	if len(p) != 1 || p[0].Tab != 2 || p[0].Origin != news || !reflect.DeepEqual(p[0].Kinds, []string{Downloads}) || p[0].Once || got[2] != nil {
		t.Fatalf("the second with no click: prompts %+v, answered %v", p, got[2])
	}
	// One started by a click goes meanwhile; it waits behind no question.
	ask(m, 3, 2, news, true, Downloads)
	want(t, got, 3, G)
	// A link that becomes a download changes the tab's address for a moment: the question stays.
	m.TabChanged(2, "https://cdn.test/file.zip")
	m.TabChanged(2, "https://news.test/")
	if len(m.Prompts()) != 1 {
		t.Fatal("the question went with the download's own address")
	}
	m.Answer(p[0].ID, Dismiss)
	want(t, got, 2, A)
	// Closed with no answer, the next asks again; Block then holds, with no question.
	ask(m, 4, 2, news, false, Downloads)
	p = m.Prompts()
	if len(p) != 1 {
		t.Fatalf("prompts %+v", p)
	}
	m.Answer(p[0].ID, Block)
	want(t, got, 4, D)
	ask(m, 5, 2, news, false, Downloads)
	want(t, got, 5, D)
	// A click still downloads on a blocked site, and so does another tab's first.
	ask(m, 6, 2, news, true, Downloads)
	want(t, got, 6, G)
	tabs[3] = "https://news.test/other"
	ask(m, 7, 3, news, false, Downloads)
	want(t, got, 7, G)
	ask(m, 8, 3, news, false, Downloads)
	want(t, got, 8, D)
	if len(m.Sites()) != 0 {
		t.Fatalf("the answer was kept as a setting: %+v", m.Sites())
	}
	for _, s := range Settable() {
		if s.Kind == Downloads {
			t.Fatal("settings offers it")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "sites.json")); err == nil {
		t.Fatal("the answer went into sites.json")
	}
	// After a quit, the site asks again.
	again, _, got2 := setup(t, dir)
	ask(again, 1, 2, news, false, Downloads)
	ask(again, 2, 2, news, false, Downloads)
	if len(again.Prompts()) != 1 || got2[2] != nil {
		t.Fatal("the answer outlived the app")
	}
}

// Allow lets every later download of the site go, the ones waiting behind the question too;
// a page on another origin has its own first, and a question goes when its tab shows
// another site's page.
func TestAllowedDownloadsGoAndAnotherPageStartsAfresh(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	const news = "https://news.test"
	ask(m, 1, 2, news, false, Downloads)
	ask(m, 2, 2, news, false, Downloads)
	ask(m, 3, 2, news, false, Downloads)
	if got[2] != nil || got[3] != nil {
		t.Fatal("answered before the person did")
	}
	m.Answer(m.Prompts()[0].ID, Allow)
	want(t, got, 2, G)
	want(t, got, 3, G)
	ask(m, 4, 2, news, false, Downloads)
	want(t, got, 4, G)
	// The tab goes to another site: its first goes, its second asks, and leaving drops that.
	m.Committed(2, "https://shop.test/")
	ask(m, 5, 2, "https://shop.test", false, Downloads)
	want(t, got, 5, G)
	ask(m, 6, 2, "https://shop.test", false, Downloads)
	if len(m.Prompts()) != 1 {
		t.Fatal("the second on the new site didn't ask")
	}
	m.Committed(2, "https://shop.test/basket")
	if len(m.Prompts()) != 1 {
		t.Fatal("the question went with a page of the same site")
	}
	m.Committed(2, "https://news.test/")
	want(t, got, 6, A)
	if len(m.Prompts()) != 0 {
		t.Fatal("the question stayed on another site's page")
	}
	// A reload of the page is the same site's: no new first.
	m.Committed(2, "https://shop.test/")
	ask(m, 7, 2, "https://shop.test", false, Downloads)
	want(t, got, 7, G)
	m.Committed(2, "https://shop.test/")
	ask(m, 8, 2, "https://shop.test", false, Downloads)
	if len(m.Prompts()) != 1 {
		t.Fatal("a reload gave the page another download with no click")
	}
}

// How a site's downloads are named: as Settings has it unless the site has a way of its own.
func TestASitesOwnWayOfNamingDownloads(t *testing.T) {
	dir := t.TempDir()
	m, _, _ := setup(t, dir)
	const films = "https://films.test"
	if v := m.Value(films, DownloadNames); v != AsSettings {
		t.Fatalf("with no setting: %q", v)
	}
	m.Set(films, DownloadNames, "title")
	m.Set(films, DownloadNames, "whenever") // not one of its ways: ignored
	if v := m.Value(films, DownloadNames); v != "title" || m.Value("https://other.test", DownloadNames) != AsSettings {
		t.Fatalf("set to title: %q", v)
	}
	again, _, _ := setup(t, dir)
	if v := again.Value(films, DownloadNames); v != "title" {
		t.Fatalf("after a restart: %q", v)
	}
	again.Set(films, DownloadNames, AsSettings)
	if len(again.Sites()) != 0 {
		t.Fatalf("back as Settings has it, it kept %+v", again.Sites())
	}
}

// A page reaching the local network or this device asks with no press, as Chrome's local
// network access does; neither offers Allow this time, and each is kept apart.
func TestTheLocalNetworkKindsAskAndAreKeptApart(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	ask(m, 1, 1, "https://meet.test", false, LocalNetwork)
	p := m.Prompts()
	if len(p) != 1 || !reflect.DeepEqual(p[0].Kinds, []string{LocalNetwork}) || p[0].Once {
		t.Fatalf("prompts %+v", p)
	}
	m.Answer(p[0].ID, Allow)
	want(t, got, 1, G)
	if s := m.Status(1, "https://meet.test", LoopbackNetwork); s != A {
		t.Fatalf("loopback %v after the local network was allowed", s)
	}
	ask(m, 2, 1, "https://meet.test", false, LoopbackNetwork)
	m.Answer(m.Prompts()[0].ID, Block)
	want(t, got, 2, D)
}

// local-network-access, the two as one for the Permissions API, reads as Chrome's compat
// context: the decided one where the other asks, denied where either is, else theirs.
func TestLocalNetworkAccessReadsBothKinds(t *testing.T) {
	for _, c := range []struct {
		local, loopback string
		want            engine.PermissionStatus
	}{
		{"", "", A},
		{Allow, "", G},
		{"", Block, D},
		{Allow, Allow, G},
		{Allow, Block, D},
		{Block, Allow, D},
	} {
		m, _, _ := setup(t, t.TempDir())
		m.Set("https://meet.test", LocalNetwork, c.local)
		m.Set("https://meet.test", LoopbackNetwork, c.loopback)
		if s := m.Status(1, "https://meet.test", LocalNetworkAccess); s != c.want {
			t.Errorf("local %q loopback %q: %v, want %v", c.local, c.loopback, s, c.want)
		}
	}
}

// fakeOS is the OS's own permission: what it allows, and what was asked of it.
type fakeOS struct {
	allowed map[string]bool
	grants  bool
	asked   [][]string
	opened  []string
	off     string // The kind it has off for every app.
}

func (o *fakeOS) Allowed(kind string) bool { return o.allowed[kind] }
func (o *fakeOS) Off(kind string) bool     { return o.off == kind }
func (o *fakeOS) Ask(kinds []string, answered func(map[string]bool)) {
	o.asked = append(o.asked, kinds)
	for _, k := range kinds {
		o.allowed[k] = o.grants
	}
	answered(o.allowed)
}
func (o *fakeOS) OpenSettings(kind string) { o.opened = append(o.opened, kind) }

func locationHere(t *testing.T, here bool) {
	was := LocationHere
	LocationHere = here
	t.Cleanup(func() { LocationHere = was })
}

// A site asks for location as for the camera, on a Mac and Android; elsewhere it is refused with no
// question, and settings has no row for it (docs/location.md).
func TestASiteAsksForLocationWhereTheSystemHasIt(t *testing.T) {
	locationHere(t, false)
	m, _, got := setup(t, t.TempDir())
	m.Set("https://meet.test", Location, Allow)
	ask(m, 1, 1, "https://meet.test", true, Location)
	want(t, got, 1, D)
	if slices.ContainsFunc(Settable(), func(s Setting) bool { return s.Kind == Location }) {
		t.Fatal("settings has Location where no site may ask")
	}

	LocationHere = true
	if s := Settable(); s[1].Kind != Microphone || s[2].Kind != Location || s[2].Title != "Location" || s[3].Kind != Notifications {
		t.Fatalf("settable %+v", s)
	}
	mac := &fakeOS{allowed: map[string]bool{}, grants: true}
	m.UseOS(mac, "macos")
	ask(m, 2, 1, "https://meet.test", false, Location)
	p := m.Prompts()
	if len(p) != 1 || !p[0].Once || len(mac.asked) != 0 {
		t.Fatalf("prompts %+v, macOS asked %v", p, mac.asked)
	}
	m.Answer(p[0].ID, Once)
	want(t, got, 2, G)
	if !reflect.DeepEqual(mac.asked, [][]string{{Location}}) {
		t.Fatalf("macOS was asked %v", mac.asked)
	}
	ask(m, 3, 1, "https://meet.test", true, "geolocation-approximate")
	want(t, got, 3, D)
}

func TestLocationOffForTheWholeMacIsSaidSo(t *testing.T) {
	locationHere(t, true)
	for _, off := range []string{"", Location} {
		m, _, _ := setup(t, t.TempDir())
		m.UseOS(&fakeOS{allowed: map[string]bool{}, off: off}, "macos")
		m.Set("https://meet.test", Location, Allow)
		ask(m, 1, 1, "https://meet.test", true, Location)
		if p := m.Prompts(); len(p) != 1 || p[0].OS != "macos" || p[0].OSOff != (off != "") {
			t.Fatalf("off %q: prompts %+v", off, p)
		}
	}
}

// Location off for the phone, turned on there, and still refused to the app: the question says
// the app's settings now, and once those allow it the page has it.
func TestLocationTurnedOnForThePhoneButNotTheApp(t *testing.T) {
	locationHere(t, true)
	m, _, got := setup(t, t.TempDir())
	phone := &fakeOS{allowed: map[string]bool{}, off: Location}
	m.UseOS(phone, "android")
	m.Set("https://meet.test", Location, Allow)
	ask(m, 1, 1, "https://meet.test", true, Location)
	if p := m.Prompts(); len(p) != 1 || !p[0].OSOff {
		t.Fatalf("prompts %+v", p)
	}
	phone.off = ""
	m.Returned()
	if p := m.Prompts(); len(p) != 1 || p[0].OSOff {
		t.Fatalf("turned on for the phone: prompts %+v", p)
	}
	phone.allowed[Location] = true
	m.Returned()
	want(t, got, 1, G)
}

func TestNotificationsASiteMayShowNeedTheOSToo(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	phone := &fakeOS{allowed: map[string]bool{}, grants: true}
	m.UseOS(phone, "android")
	ask(m, 1, 2, "https://news.test", true, Notifications)
	if len(phone.asked) != 0 {
		t.Fatal("the OS was asked before the person allowed the site")
	}
	m.Answer(m.Prompts()[0].ID, Allow)
	want(t, got, 1, G)
	if !reflect.DeepEqual(phone.asked, [][]string{{Notifications}}) {
		t.Fatalf("the OS was asked %v", phone.asked)
	}

	// Turned off in the OS's settings, and refused again: the page waits behind the OS's
	// prompt, whose settings button opens the notifications' own, until the app is back with
	// them on.
	phone.allowed[Notifications], phone.grants = false, false
	ask(m, 2, 2, "https://news.test", true, Notifications)
	p := m.Prompts()
	if len(p) != 1 || p[0].OS != "android" || !reflect.DeepEqual(p[0].Kinds, []string{Notifications}) {
		t.Fatalf("prompts %+v", p)
	}
	m.Answer(p[0].ID, Settings)
	if !reflect.DeepEqual(phone.opened, []string{Notifications}) || got[2] != nil {
		t.Fatalf("opened %v, answered %v", phone.opened, got[2])
	}
	phone.allowed[Notifications] = true
	m.Returned()
	want(t, got, 2, G)
}

// Not now is about what its prompt asked for: the camera's keeps the camera quiet on the page,
// and what the page asks for next still reaches the OS.
func TestNotNowKeepsQuietOnlyWhatItWasAbout(t *testing.T) {
	m, _, got := setup(t, t.TempDir())
	phone := &fakeOS{allowed: map[string]bool{}}
	m.UseOS(phone, "android")
	for _, k := range []string{Camera, Notifications} {
		m.Set("https://news.test", k, Allow)
	}
	ask(m, 1, 2, "https://news.test", true, Camera)
	m.Answer(m.Prompts()[0].ID, Dismiss)
	want(t, got, 1, D)
	phone.grants = true
	ask(m, 2, 2, "https://news.test", true, Notifications)
	want(t, got, 2, G)
	ask(m, 3, 2, "https://news.test", true, Camera)
	want(t, got, 3, D)

	// Not now to a second one on the page keeps both quiet.
	phone.allowed[Notifications], phone.grants = false, false
	ask(m, 4, 2, "https://news.test", true, Notifications)
	m.Answer(m.Prompts()[0].ID, Dismiss)
	asked := len(phone.asked)
	ask(m, 5, 2, "https://news.test", true, Notifications)
	ask(m, 6, 2, "https://news.test", true, Camera)
	want(t, got, 5, D)
	want(t, got, 6, D)
	if len(phone.asked) != asked || len(m.Prompts()) != 0 {
		t.Fatalf("asked %v, prompts %v", phone.asked, m.Prompts())
	}
}
