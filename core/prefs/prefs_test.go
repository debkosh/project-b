package prefs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"projectb/background"
	"reflect"
	"strings"
	"testing"
	"time"

	"projectb/tones"
)

func TestTabLayoutSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if m.TabLayout() != TabsVertical {
		t.Fatalf("default = %q", m.TabLayout())
	}
	var got []string
	m.OnTabLayoutChanged(func(l string) { got = append(got, l) })
	m.SetTabLayout("sideways")
	m.SetTabLayout(TabsHorizontal)
	m.SetTabLayout(TabsHorizontal)
	if len(got) != 1 || got[0] != TabsHorizontal {
		t.Fatalf("changes = %v", got)
	}

	// The settings are written off the main thread; Close waits for that.
	m.Close()
	if New(dir).TabLayout() != TabsHorizontal {
		t.Fatal("layout not saved")
	}
}

func TestTheFrameStartsInTheBrandColourAndOnePickedSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if m.FrameColor() != tones.Brand {
		t.Fatalf("default = %q", m.FrameColor())
	}
	var got []string
	m.OnFrameColorChanged(func(c string) { got = append(got, c) })
	m.SetFrameColor("teal")
	m.SetFrameColor("#3470d0")
	m.SetFrameColor("#3470d0")
	if len(got) != 1 || got[0] != "#3470d0" {
		t.Fatalf("changes = %v", got)
	}
	m.Close()
	if New(dir).FrameColor() != "#3470d0" {
		t.Fatal("colour not saved")
	}
}

// A template's values go through the setters, so each listener hears as of a change by
// hand; a setting the values don't hold keeps its value.
func TestApplySetsWhatTheValuesHoldThroughTheSetters(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	m.SetTheme(ThemeDark)
	var heard []string
	m.OnTabLayoutChanged(func(l string) { heard = append(heard, l) })
	m.OnFrameColorChanged(func(c string) { heard = append(heard, c) })
	m.OnThemeChanged(func(th string) { heard = append(heard, th) })
	if err := m.Apply(json.RawMessage(`{"tabLayout":"horizontal","frameColor":"#5b7fd6"}`)); err != nil {
		t.Fatal(err)
	}
	if strings.Join(heard, " ") != "horizontal #5b7fd6" {
		t.Fatalf("heard %v", heard)
	}
	m.Close()
	if got := New(dir).All(); !reflect.DeepEqual(got, Prefs{TabLayout: TabsHorizontal, FrameColor: "#5b7fd6", Theme: ThemeDark, Shell: "pbshell", PhoneShell: "mwshell", AddressBarPosition: AddressBottom, Density: DensityCompact, SwitcherView: SwitcherList, SearchEngine: "duckduckgo", Start: StartContinue, BookmarksNewTab: true, BookmarksCommandBox: true, BlockAds: true, FloatVideo: true, SleepAfter: 120, WarnDangerous: true, BlockLists: map[string]bool{}, KeepCookies: []string{}, SecureDNS: "off", DNSProvider: "cloudflare", WarnHTTP: true, NameDownloads: NamesAuto, TranslateOffer: true, TranslateRead: []string{}, TranslateAlways: []string{}, TranslateNever: []string{}, Background: background.Default()}) {
		t.Fatalf("saved %+v", got)
	}
}

// The shell is a shell's id, standard by default; one the registry doesn't have keeps the
// default, as a value that isn't one does for every setting.
func TestTheShellIsAShellsIDAndSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if m.Shell() != "pbshell" {
		t.Fatalf("default = %q", m.Shell())
	}
	var got []string
	m.OnShellChanged(func() { got = append(got, m.Shell()) })
	m.SetShell("no-such-shell")
	m.SetShell("mnshell")
	m.SetShell("mnshell")
	m.Close()
	if len(got) != 1 || got[0] != "mnshell" || New(dir).Shell() != "mnshell" {
		t.Fatalf("changes %v, saved %q", got, New(dir).Shell())
	}
	if err := m.Apply(json.RawMessage(`{"shell":"pbshell"}`)); err != nil || m.Shell() != "pbshell" || len(got) != 2 {
		t.Fatalf("apply: %v, shell %q, changes %v", err, m.Shell(), got)
	}
	m.Close()
	if err := os.WriteFile(filepath.Join(dir, "prefs.json"), []byte(`{"shell":"gone"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if New(dir).Shell() != "pbshell" {
		t.Fatalf("a shell that isn't one loads as %q", New(dir).Shell())
	}
}

// The address bar is at the foot by default, moves to the top and back, and a position
// that isn't one keeps the default.
func TestTheAddressBarPosition(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	var got []string
	m.OnAddressBarPositionChanged(func(at string) { got = append(got, at) })
	m.SetAddressBarPosition("middle")
	m.SetAddressBarPosition(AddressTop)
	m.SetAddressBarPosition(AddressTop)
	m.Close()
	if m.AddressBarPosition() != AddressTop || len(got) != 1 || New(dir).AddressBarPosition() != AddressTop {
		t.Fatalf("changes %v, saved %q", got, New(dir).AddressBarPosition())
	}
	if err := os.WriteFile(filepath.Join(dir, "prefs.json"), []byte(`{"addressBarPosition":"side"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if New(dir).AddressBarPosition() != AddressBottom {
		t.Fatalf("a position that isn't one loads as %q", New(dir).AddressBarPosition())
	}
}

// The density is Compact at first, with the switcher a list; a density sets the switcher's
// view to match, the switcher's view changes alone, and values that aren't ones change
// nothing and load as the defaults.
func TestTheDensity(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if m.Density() != DensityCompact || m.SwitcherView() != SwitcherList {
		t.Fatalf("at first %q, %q", m.Density(), m.SwitcherView())
	}
	var got []string
	m.OnDensityChanged(func(d, v string) { got = append(got, d+" "+v) })
	m.SetDensity("roomy")
	m.SetSwitcherView("carousel")
	m.SetDensity(DensityTiles)
	m.SetSwitcherView(SwitcherList)
	m.SetSwitcherView(SwitcherList)
	m.SetDensity(DensityTiles)
	m.Close()
	if want := []string{"tiles grid", "tiles list", "tiles grid"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("changes %v, want %v", got, want)
	}
	if n := New(dir); n.Density() != DensityTiles || n.SwitcherView() != SwitcherGrid {
		t.Fatalf("saved %q, %q", n.Density(), n.SwitcherView())
	}
	if err := os.WriteFile(filepath.Join(dir, "prefs.json"), []byte(`{"density":"roomy","switcherView":"carousel"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := New(dir); n.Density() != DensityCompact || n.SwitcherView() != SwitcherList {
		t.Fatalf("values that aren't ones load as %q, %q", n.Density(), n.SwitcherView())
	}
	if err := os.WriteFile(filepath.Join(dir, "prefs.json"), []byte(`{"density":"tiles"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := New(dir); n.Density() != DensityTiles || n.SwitcherView() != SwitcherGrid {
		t.Fatalf("a density without a switcher's view loads as %q, %q", n.Density(), n.SwitcherView())
	}
}

// The release whose notice was seen is none at first, a version set by name as a shell's
// setPref does, anything else ignored, and it survives a restart.
func TestTheUpdateNoticed(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	changes := 0
	m.OnChanged(func(Prefs) { changes++ })
	if m.All().UpdateNoticed != "" {
		t.Fatalf("default %q", m.All().UpdateNoticed)
	}
	if !m.Set("updateNoticed", "0.3.7") {
		t.Fatal("updateNoticed is no pref")
	}
	m.Set("updateNoticed", "0.3.7")
	m.Set("updateNoticed", "")
	m.Set("updateNoticed", "0.3.8 <b>")
	m.Close()
	if m.All().UpdateNoticed != "0.3.7" || changes != 1 || New(dir).All().UpdateNoticed != "0.3.7" {
		t.Fatalf("changes %d, now %q, saved %q", changes, m.All().UpdateNoticed, New(dir).All().UpdateNoticed)
	}
}

// Bookmarks show on the new tab page and in the command box by default, not beside the tabs
// nor in a bar. Each turns on and off by name, as a shell's setPref does, the bar's folder
// is a folder's id or the top, and they survive a restart.
func TestWhereBookmarksShow(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if p := m.All(); !p.BookmarksNewTab || p.BookmarksSidebar || !p.BookmarksCommandBox || p.BookmarksBar || p.BookmarksBarFolder != "" {
		t.Fatalf("defaults %+v", p)
	}
	changes := 0
	m.OnChanged(func(Prefs) { changes++ })
	for _, set := range [][2]string{{"bookmarksSidebar", "true"}, {"bookmarksNewTab", "false"}, {"bookmarksBar", "true"},
		{"bookmarksBar", "yes"}, {"bookmarksBarFolder", "0123456789abcdef"}, {"bookmarksBarFolder", "../x"}} {
		if !m.Set(set[0], set[1]) {
			t.Fatalf("%s is no pref", set[0])
		}
	}
	m.Close()
	p := New(dir).All()
	if changes != 4 || p.BookmarksNewTab || !p.BookmarksSidebar || !p.BookmarksCommandBox || !p.BookmarksBar || p.BookmarksBarFolder != "0123456789abcdef" {
		t.Fatalf("%d changes, saved %+v", changes, p)
	}
	if err := os.WriteFile(filepath.Join(dir, "prefs.json"), []byte(`{"bookmarksBarFolder":"nope"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := New(dir).All(); p.BookmarksBarFolder != "" || !p.BookmarksNewTab {
		t.Fatalf("a folder that isn't an id loads as %+v", p)
	}
}

// The ad blocker is on every site by default; off is kept, and a file from before it was a
// pref has it on. Ask where to save is off by default, and set by name.
func TestBlockAdsAndAskWhereToSave(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if !m.All().BlockAds {
		t.Fatal("the ad blocker is off by default")
	}
	if m.All().AskWhereToSave || !m.Set("askWhereToSave", "true") || !m.All().AskWhereToSave {
		t.Fatalf("askWhereToSave: %+v", m.All())
	}
	if !m.Set("blockAds", "false") || m.All().BlockAds {
		t.Fatalf("blockAds false: %+v", m.All())
	}
	m.Set("blockAds", "no")
	m.Close()
	if New(dir).All().BlockAds {
		t.Fatal("off wasn't kept")
	}
	if err := os.WriteFile(filepath.Join(dir, "prefs.json"), []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !New(dir).All().BlockAds {
		t.Fatal("a file without it turns it off")
	}
}

// The search engine is one of the list's, DuckDuckGo by default, and survives a restart.
func TestTheSearchEngineIsOneOfTheList(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if m.SearchEngine().ID != "duckduckgo" {
		t.Fatalf("default = %+v", m.SearchEngine())
	}
	var heard []string
	m.OnSearchEngineChanged(func(id string) { heard = append(heard, id) })
	m.SetSearchEngine("nobody")
	m.SetSearchEngine("google")
	m.SetSearchEngine("google")
	if strings.Join(heard, " ") != "google" {
		t.Fatalf("heard %v", heard)
	}
	m.Close()
	if got := New(dir).SearchEngine(); got.Name != "Google" || got.For("a b") != "https://www.google.com/search?q=a+b" {
		t.Fatalf("after a restart: %+v", got)
	}
}

// A change is on disk at once, written by the writer as soon as it hears of it, not only
// when Close waits for it: an app killed without Stop, as Android's often is, keeps it.
func TestAChangeReachesTheDiskWithoutClose(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	defer m.Close()
	m.SetTheme(ThemeDark)
	deadline := time.Now().Add(time.Second)
	for New(dir).Theme() != ThemeDark {
		if time.Now().After(deadline) {
			t.Fatal("the change wasn't on disk a second later")
		}
		time.Sleep(time.Millisecond)
	}
}

// Secure DNS starts Off with Cloudflare chosen for when it's turned on; a mode or provider
// that isn't one, or a custom template that isn't valid, changes nothing, and a custom one
// is kept when another provider is chosen. docs/secure-dns.md.
func TestSecureDNSKeepsOnlyWhatChromiumTakes(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if p := m.All(); p.SecureDNS != "off" || p.DNSProvider != "cloudflare" || m.SecureDNSTemplate() != "" {
		t.Fatalf("%+v", p)
	}
	m.Set("secureDns", "automatic")
	if m.SecureDNSTemplate() != "https://chrome.cloudflare-dns.com/dns-query" {
		t.Fatal(m.SecureDNSTemplate())
	}
	m.Set("secureDns", "sometimes")
	m.Set("dnsProvider", "nobody")
	m.Set("dnsCustom", "http://dns.example/q")
	if p := m.All(); p.SecureDNS != "automatic" || p.DNSProvider != "cloudflare" || p.DNSCustom != "" {
		t.Fatalf("%+v", p)
	}
	m.Set("dnsCustom", "https://dns.example/q{?dns}")
	m.Set("secureDns", "secure")
	if m.SecureDNSTemplate() != "https://dns.example/q{?dns}" {
		t.Fatal(m.SecureDNSTemplate())
	}
	m.Set("dnsProvider", "google")
	if p := m.All(); p.DNSCustom != "https://dns.example/q{?dns}" || m.SecureDNSTemplate() != "https://dns.google/dns-query{?dns}" {
		t.Fatalf("%+v", p)
	}
	m.Close()
	if p := New(dir).All(); p.SecureDNS != "secure" || p.DNSProvider != "google" || p.DNSCustom != "https://dns.example/q{?dns}" {
		t.Fatalf("saved %+v", p)
	}
	os.WriteFile(filepath.Join(dir, "prefs.json"), []byte(`{"secureDns":"x","dnsProvider":"custom","dnsCustom":"ftp://a"}`), 0o600)
	if p := New(dir).All(); p.SecureDNS != "off" || p.DNSProvider != "cloudflare" || p.DNSCustom != "" {
		t.Fatalf("bad file %+v", p)
	}
}

// Safe Browsing is on by default, and the block lists the person changed are kept, as they
// set them, and come back at the next start.
func TestWarnDangerousAndTheBlockListsAreKept(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if p := m.All(); !p.WarnDangerous || len(p.BlockLists) != 0 {
		t.Fatalf("defaults %v %v", p.WarnDangerous, p.BlockLists)
	}
	m.Set("warnDangerous", "false")
	m.SetBlockLists(map[string]bool{"easylist": false, "fanboy-annoyance": true, "": true})
	all := m.All()
	all.BlockLists["easylist"] = true // a copy: the manager's own stays as set
	m.Close()
	p := New(dir).All()
	if p.WarnDangerous || !reflect.DeepEqual(p.BlockLists, map[string]bool{"easylist": false, "fanboy-annoyance": true}) {
		t.Fatalf("after a start %v %v", p.WarnDangerous, p.BlockLists)
	}
}

// Settings' card about the default browser is there at first, put away by name as the
// page's setPref does, and away after a restart.
func TestTheDefaultNudgePutAway(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if m.All().DefaultNudgeAway {
		t.Fatal("away at first")
	}
	if !m.Set("defaultNudgeAway", "true") {
		t.Fatal("defaultNudgeAway is no pref")
	}
	m.Set("defaultNudgeAway", "yes")
	m.Close()
	if !m.All().DefaultNudgeAway || !New(dir).All().DefaultNudgeAway {
		t.Fatalf("now %v, saved %v", m.All().DefaultNudgeAway, New(dir).All().DefaultNudgeAway)
	}
}

// The address bar shows the whole address by default; showing only the site's name is set
// by name, a word other than true or false changes nothing, and it is kept.
func TestAddressSiteOnly(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if m.All().AddressSiteOnly {
		t.Fatal("the address bar shows only the site's name by default")
	}
	if !m.Set("addressSiteOnly", "true") || !m.All().AddressSiteOnly {
		t.Fatalf("addressSiteOnly true: %+v", m.All())
	}
	m.Set("addressSiteOnly", "yes")
	if !m.All().AddressSiteOnly {
		t.Fatal("a word other than true or false turned it off")
	}
	m.Close()
	if !New(dir).All().AddressSiteOnly {
		t.Fatal("on wasn't kept")
	}
}

// Suggestions go up from a bar at the foot by default; from the top down is set by name, a
// word other than true or false changes nothing, and it is kept.
func TestSuggestionsFromTop(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	if m.All().SuggestionsFromTop {
		t.Fatal("suggestions list from the top by default")
	}
	if !m.Set("suggestionsFromTop", "true") || !m.All().SuggestionsFromTop {
		t.Fatalf("suggestionsFromTop true: %+v", m.All())
	}
	m.Set("suggestionsFromTop", "yes")
	if !m.All().SuggestionsFromTop {
		t.Fatal("a word other than true or false turned it off")
	}
	m.Close()
	if !New(dir).All().SuggestionsFromTop {
		t.Fatal("on wasn't kept")
	}
}
