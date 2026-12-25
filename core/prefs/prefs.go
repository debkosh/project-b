// Package prefs owns the profile's settings: where the tabs go, the accent, the
// theme and the shell. They live in one small JSON file in the profile, read when the app starts and
// written when one changes. Automatic updates are the app's, not a profile's
// (core/update).
package prefs

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"projectb/background"
	"projectb/search"
	"projectb/securedns"
	"projectb/shells"
	"projectb/sleep"
	"projectb/timeline"
	"projectb/tones"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"time"
)

// Tab layouts.
const (
	TabsVertical   = "vertical"
	TabsHorizontal = "horizontal"
)

// Where a phone shell puts its address bar: at the foot, by the thumb, or on top.
const (
	AddressBottom = "bottom"
	AddressTop    = "top"
)

// How much a phone shell fits on a screen (docs/design-system.md, On a phone): Compact's
// small fixed squares and one-line rows, Tiles' big icons and two-line rows, or List's rows
// alone. It sets the new tab, the bookmark pages and the tab switcher together.
const (
	DensityCompact = "compact"
	DensityTiles   = "tiles"
	DensityList    = "list"
)

// How the phone's tab switcher shows the tabs: a grid of page pictures, or a list of rows.
const (
	SwitcherGrid = "grid"
	SwitcherList = "list"
)

// What a start opens: the windows and tabs as they were, or a window opened fresh, as the
// profile's shell opens one.
const (
	StartContinue = "continue"
	StartFresh    = "fresh"
)

// What OneShell keeps at every size: the phone shell, or the wide one.
const (
	OneShellPhone = "phone"
	OneShellWide  = "wide"
)

// Themes: the shell and the window follow the system's light or dark, or stay one.
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// Prefs is every setting, as the file holds them.
type Prefs struct {
	TabLayout  string `json:"tabLayout"`
	FrameColor string `json:"frameColor"`
	Theme      string `json:"theme"`
	// Shell is the id of the shell every window loads; on Android, a wide window's.
	Shell string `json:"shell"`
	// PhoneShell is the id of the shell a narrow window loads on Android.
	PhoneShell string `json:"phoneShell"`
	// OneShell keeps one of the two at every size on Android: OneShellPhone or
	// OneShellWide; "" lets the window's size choose. docs/large-screens.md.
	OneShell string `json:"oneShell,omitempty"`
	// AddressBarPosition is AddressBottom or AddressTop. Only the Mobile shell reads it.
	AddressBarPosition string `json:"addressBarPosition"`
	// AddressSiteOnly has every shell's address bar show only the site's name at rest, not
	// the whole address. docs/settings.md.
	AddressSiteOnly bool `json:"addressSiteOnly"`
	// SuggestionsFromTop has a phone's address bar at the foot list its suggestions from the
	// top of the screen down, the best first, not from the bar up. docs/settings.md.
	SuggestionsFromTop bool `json:"suggestionsFromTop"`
	// Density is DensityCompact, DensityTiles or DensityList; SwitcherView, SwitcherGrid or
	// SwitcherList, follows it when it changes and can be changed alone from the switcher.
	// Only the Mobile shells read them.
	Density      string `json:"density"`
	SwitcherView string `json:"switcherView"`
	// SearchEngine is the id of the engine typed words are searched with (package search).
	SearchEngine string `json:"searchEngine"`
	// Start is what a start opens: StartContinue or StartFresh.
	Start string `json:"start"`
	// Where bookmarks show, each on or off: on the new tab page, beside the tabs (the
	// sidebar, or the Mobile shell's switcher) and in the command box (the Mobile shell's
	// address, while it is empty). docs/bookmark-folders.md.
	BookmarksNewTab     bool `json:"bookmarksNewTab"`
	BookmarksSidebar    bool `json:"bookmarksSidebar"`
	BookmarksCommandBox bool `json:"bookmarksCommandBox"`
	// BookmarksBar puts a bar of bookmarks over every page, BookmarksBarFolder's: a
	// folder's id, "" for the top. A shell shows the top when the folder is gone.
	BookmarksBar       bool   `json:"bookmarksBar"`
	BookmarksBarFolder string `json:"bookmarksBarFolder"`
	// BlockAds is the ad blocker on every site: off, it keeps no page's requests from
	// anything, whatever a site's own switch says, and the site panel has no switch.
	// docs/site-features.md.
	BlockAds bool `json:"blockAds"`
	// FloatVideo: a video playing with sound floats in a small window when the person leaves
	// its tab (docs/popout-video.md).
	FloatVideo bool `json:"floatVideo"`
	// SleepAfter is how many minutes a tab goes unused before it sleeps, one of sleep.Choices,
	// 0 for never (docs/sleeping-tabs.md).
	SleepAfter int `json:"sleepAfter"`
	// WarnDangerous is Safe Browsing: a site the dangerous sites' lists name is refused, with
	// a warning, before it opens; off, nothing is asked and those lists aren't downloaded.
	// BlockLists is the block lists the person turned on or off, by id, only where that
	// differs from the catalogue's default, so a list it adds later takes its own.
	// docs/blocking.md.
	WarnDangerous bool            `json:"warnDangerous"`
	BlockLists    map[string]bool `json:"lists"`
	// AskWhereToSave sends every download through the Save panel, as Save Link As does,
	// rather than straight to the downloads folder. docs/daily-driver.md.
	AskWhereToSave bool `json:"askWhereToSave"`
	// ShowMenuBar keeps the shell's menu bar over the window, off the Mac (Linux, Windows);
	// off, Alt alone shows it for a moment.
	ShowMenuBar bool `json:"showMenuBar"`
	// ClearCookiesOnQuit erases every workspace's cookies and site storage as the app
	// quits, but the sites' in KeepCookies, registrable domains, sorted. A desktop's: a
	// phone's app has no quit of its own. docs/settings.md.
	ClearCookiesOnQuit bool     `json:"clearCookiesOnQuit"`
	KeepCookies        []string `json:"keepCookies"`
	// DownloadFolder is the folder downloads are saved in, a whole path, "" for the
	// Downloads folder. A desktop's. docs/settings.md.
	DownloadFolder string `json:"downloadFolder"`
	// SecureDNS is where the profile's lookups go (package securedns): Off, Automatic or
	// Secure; DNSProvider the provider's id, securedns.Custom for DNSCustom's template.
	// docs/secure-dns.md.
	SecureDNS   string `json:"secureDns"`
	DNSProvider string `json:"dnsProvider"`
	DNSCustom   string `json:"dnsCustom"`
	// WarnHTTP asks before a site with only http loads; off, it loads with no word. Every
	// http site is tried over https first either way. docs/https-first.md.
	WarnHTTP bool `json:"warnHttp"`
	// NameDownloads is how a download is named (docs/daily-driver.md, "Naming downloads"):
	// "auto", its own name unless that looks random, "title", after the page's title and
	// its own name, or "file", always its own name.
	NameDownloads string `json:"nameDownloads"`
	// UpdateNoticed is the release whose one-time notice the person has seen, so the shell
	// shows a ready release's notice once in a profile, not at every start. docs/updates.md.
	UpdateNoticed string `json:"updateNoticed,omitempty"`
	// DefaultNudgeAway is whether the person put away Settings' card that says the app
	// isn't the default browser: it stays away until the app has been the default and
	// stopped being it. docs/settings.md.
	DefaultNudgeAway bool `json:"defaultNudgeAway,omitempty"`
	// TranslateOffer offers to translate a page in a language the person doesn't read, into
	// TranslateInto, "" for the system's language. TranslateRead are the languages they read,
	// never offered, none for the system's alone; TranslateAlways are translated as they
	// load, TranslateNever never offered. Languages as core/translate names them.
	// docs/translate.md.
	TranslateOffer  bool     `json:"translateOffer"`
	TranslateInto   string   `json:"translateInto"`
	TranslateRead   []string `json:"translateRead"`
	TranslateAlways []string `json:"translateAlways"`
	TranslateNever  []string `json:"translateNever"`
	// Background is the picture behind the new tab. docs/wallpapers.md.
	Background background.Choice `json:"background"`
}

// Defaults are the settings before the user changes any.
func Defaults() Prefs {
	return Prefs{TabLayout: TabsVertical, FrameColor: tones.Brand, Theme: ThemeSystem, Shell: shells.Default(), PhoneShell: shells.DefaultPhone(), AddressBarPosition: AddressBottom, Density: DensityCompact, SwitcherView: SwitcherList, SearchEngine: search.Default, Start: StartContinue,
		BookmarksNewTab: true, BookmarksCommandBox: true, BlockAds: true, FloatVideo: true, SleepAfter: int(sleep.Default / time.Minute), WarnDangerous: true, BlockLists: map[string]bool{}, KeepCookies: []string{},
		SecureDNS: securedns.Off, DNSProvider: securedns.Default, WarnHTTP: true, NameDownloads: NamesAuto,
		TranslateOffer: true, TranslateRead: []string{}, TranslateAlways: []string{}, TranslateNever: []string{},
		Background: background.Default()}
}

// How downloads are named: NameDownloads' values, as core/downloads has them.
const (
	NamesAuto  = "auto"
	NamesTitle = "title"
	NamesFile  = "file"
)

func isNaming(v string) bool { return v == NamesAuto || v == NamesTitle || v == NamesFile }

func isTheme(t string) bool { return t == ThemeSystem || t == ThemeLight || t == ThemeDark }

// The accent, frameColor in the file, is "#rrggbb", as a colour input gives it.
var frameColor = regexp.MustCompile(`^(#[0-9a-f]{6})?$`)

// A version, as a release manifest names one: what UpdateNoticed may hold.
var version = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}$`)

// A bookmark folder's id is 16 hex digits (core/bookmarks), "" being the top.
var folderID = regexp.MustCompile(`^([0-9a-f]{16})?$`)

// Manager owns the settings.
type Manager struct {
	path         string
	prefs        Prefs
	onLayout     []func(string)
	onFrameColor []func(string)
	onTheme      []func(string)
	onShell      []func()
	onAddress    []func(string)
	onDensity    []func(density, switcherView string)
	onSearch     []func(string)
	onChanged    []func(Prefs)
	// writes hands the settings, as JSON, to the writer, which writes them off the main
	// thread as history's does. At most one copy waits: a newer one takes its place. Nil
	// until the first change, so a manager made only to read starts nothing.
	writes chan []byte
	done   chan struct{}
}

// New returns a manager with the settings saved under dir, or the defaults. A setting the
// file doesn't hold, or holds a value for that isn't one, keeps its default. The file is a
// few bytes, so it is read right here.
func New(dir string) *Manager {
	m := &Manager{path: filepath.Join(dir, "prefs.json"), prefs: Defaults()}
	if b, err := os.ReadFile(m.path); err == nil {
		s := Defaults()
		// The switcher's view, left out, follows the density the file has.
		s.SwitcherView = ""
		if json.Unmarshal(b, &s) == nil {
			if s.TabLayout != TabsVertical && s.TabLayout != TabsHorizontal {
				s.TabLayout = TabsVertical
			}
			if !frameColor.MatchString(s.FrameColor) {
				s.FrameColor = Defaults().FrameColor
			}
			if !slices.Contains(sleep.Choices, time.Duration(s.SleepAfter)*time.Minute) {
				s.SleepAfter = Defaults().SleepAfter
			}
			if !isTheme(s.Theme) {
				s.Theme = ThemeSystem
			}
			if s.AddressBarPosition != AddressBottom && s.AddressBarPosition != AddressTop {
				s.AddressBarPosition = AddressBottom
			}
			if !isDensity(s.Density) {
				s.Density = DensityCompact
			}
			if s.SwitcherView != SwitcherGrid && s.SwitcherView != SwitcherList {
				s.SwitcherView = switcherFor(s.Density)
			}
			if s.Start != StartContinue && s.Start != StartFresh {
				s.Start = StartContinue
			}
			if !isNaming(s.NameDownloads) {
				s.NameDownloads = NamesAuto
			}
			if _, ok := search.Get(s.SearchEngine); !ok {
				s.SearchEngine = search.Default
			}
			if !shells.Fits(s.Shell) {
				s.Shell = Defaults().Shell
			}
			if !shells.FitsPhone(s.PhoneShell) {
				s.PhoneShell = Defaults().PhoneShell
			}
			if s.OneShell != OneShellPhone && s.OneShell != OneShellWide {
				s.OneShell = ""
			}
			if !folderID.MatchString(s.BookmarksBarFolder) {
				s.BookmarksBarFolder = ""
			}
			s.KeepCookies = keptSites(s.KeepCookies)
			s.BlockLists = blockLists(s.BlockLists)
			if !securedns.IsMode(s.SecureDNS) {
				s.SecureDNS = securedns.Off
			}
			if !securedns.IsProvider(s.DNSProvider) {
				s.DNSProvider = securedns.Default
			}
			if s.DNSCustom != "" && !securedns.Valid(s.DNSCustom) {
				s.DNSCustom = ""
			}
			if s.DNSProvider == securedns.Custom && s.DNSCustom == "" {
				s.DNSProvider = securedns.Default
			}
			if !isFolder(s.DownloadFolder) {
				s.DownloadFolder = ""
			}
			s.Background = s.Background.Clean()
			m.prefs = s
		}
	}
	return m
}

// All returns a copy of every setting.
func (m *Manager) All() Prefs {
	p := m.prefs
	p.BlockLists = maps.Clone(p.BlockLists)
	return p
}

// TabLayout says where the tabs go: TabsVertical or TabsHorizontal.
func (m *Manager) TabLayout() string { return m.prefs.TabLayout }

// OnTabLayoutChanged subscribes to the tab layout changing.
func (m *Manager) OnTabLayoutChanged(f func(string)) { m.onLayout = append(m.onLayout, f) }

// SetTabLayout changes where the tabs go. Anything but the two layouts is ignored.
func (m *Manager) SetTabLayout(layout string) {
	if layout != TabsVertical && layout != TabsHorizontal || layout == m.prefs.TabLayout {
		return
	}
	m.prefs.TabLayout = layout
	m.save()
	for _, f := range m.onLayout {
		f(layout)
	}
	m.changed()
}

// FrameColor is the accent the user picked, "#rrggbb", or tones.None for
// none picked, which paints it grey. The shell's other tones derive from it.
func (m *Manager) FrameColor() string { return m.prefs.FrameColor }

// OnFrameColorChanged subscribes to the accent changing.
func (m *Manager) OnFrameColorChanged(f func(string)) {
	m.onFrameColor = append(m.onFrameColor, f)
}

// SetFrameColor changes the accent. Anything but "#rrggbb" or tones.None is ignored.
func (m *Manager) SetFrameColor(color string) {
	if !frameColor.MatchString(color) || color == m.prefs.FrameColor {
		return
	}
	m.prefs.FrameColor = color
	m.save()
	for _, f := range m.onFrameColor {
		f(color)
	}
	m.changed()
}

// Theme is ThemeSystem, ThemeLight or ThemeDark.
func (m *Manager) Theme() string { return m.prefs.Theme }

// OnThemeChanged subscribes to the theme changing.
func (m *Manager) OnThemeChanged(f func(string)) { m.onTheme = append(m.onTheme, f) }

// SetTheme changes the theme. Anything but the three themes is ignored.
func (m *Manager) SetTheme(theme string) {
	if !isTheme(theme) || theme == m.prefs.Theme {
		return
	}
	m.prefs.Theme = theme
	m.save()
	for _, f := range m.onTheme {
		f(theme)
	}
	m.changed()
}

// Shell is the id of the shell every window loads; on Android, a wide window's.
func (m *Manager) Shell() string { return m.prefs.Shell }

// PhoneShell is the id of the shell a narrow window loads on Android.
func (m *Manager) PhoneShell() string { return m.prefs.PhoneShell }

// OneShell is OneShellPhone or OneShellWide when one shell stays at every size, else "".
func (m *Manager) OneShell() string { return m.prefs.OneShell }

// OnShellChanged subscribes to any of the three changing.
func (m *Manager) OnShellChanged(f func()) { m.onShell = append(m.onShell, f) }

// SetShell changes the shell. Anything but the id of a shell this device loads is ignored.
func (m *Manager) SetShell(id string) {
	if shells.Fits(id) {
		m.setShell(&m.prefs.Shell, id)
	}
}

// SetPhoneShell changes a narrow window's shell. Anything but a phone shell's id is
// ignored.
func (m *Manager) SetPhoneShell(id string) {
	if shells.FitsPhone(id) {
		m.setShell(&m.prefs.PhoneShell, id)
	}
}

// SetOneShell keeps the phone shell or the wide one at every size, or with "" lets the
// size choose again. Anything else is ignored.
func (m *Manager) SetOneShell(one string) {
	if one == "" || one == OneShellPhone || one == OneShellWide {
		m.setShell(&m.prefs.OneShell, one)
	}
}

func (m *Manager) setShell(pref *string, v string) {
	if *pref == v {
		return
	}
	*pref = v
	m.save()
	for _, f := range m.onShell {
		f()
	}
	m.changed()
}

// SearchEngine is the engine typed words are searched with.
func (m *Manager) SearchEngine() search.Engine {
	e, _ := search.Get(m.prefs.SearchEngine)
	return e
}

// OnSearchEngineChanged subscribes to another engine being chosen, by its id.
func (m *Manager) OnSearchEngineChanged(f func(string)) { m.onSearch = append(m.onSearch, f) }

// SetSearchEngine chooses the engine by its id. An id that isn't one is ignored.
func (m *Manager) SetSearchEngine(id string) {
	if _, ok := search.Get(id); !ok || id == m.prefs.SearchEngine {
		return
	}
	m.prefs.SearchEngine = id
	m.save()
	for _, f := range m.onSearch {
		f(id)
	}
	m.changed()
}

// AddressBarPosition is where a phone shell puts its address bar: AddressBottom or
// AddressTop.
func (m *Manager) AddressBarPosition() string { return m.prefs.AddressBarPosition }

// OnAddressBarPositionChanged subscribes to the address bar moving.
func (m *Manager) OnAddressBarPositionChanged(f func(string)) {
	m.onAddress = append(m.onAddress, f)
}

// SetAddressBarPosition moves the address bar. Anything but the two positions is ignored.
func (m *Manager) SetAddressBarPosition(at string) {
	if at != AddressBottom && at != AddressTop || at == m.prefs.AddressBarPosition {
		return
	}
	m.prefs.AddressBarPosition = at
	m.save()
	for _, f := range m.onAddress {
		f(at)
	}
	m.changed()
}

func isDensity(d string) bool {
	return d == DensityCompact || d == DensityTiles || d == DensityList
}

// switcherFor is the switcher's view a density gives: Tiles' grid, else the list.
func switcherFor(density string) string {
	if density == DensityTiles {
		return SwitcherGrid
	}
	return SwitcherList
}

// Density is how much a phone shell fits on a screen.
func (m *Manager) Density() string { return m.prefs.Density }

// SwitcherView is how the phone's tab switcher shows the tabs.
func (m *Manager) SwitcherView() string { return m.prefs.SwitcherView }

// OnDensityChanged subscribes to the density or the switcher's view changing.
func (m *Manager) OnDensityChanged(f func(density, switcherView string)) {
	m.onDensity = append(m.onDensity, f)
}

// SetDensity sets the density, and the switcher's view to match it. Anything but the three
// densities is ignored.
func (m *Manager) SetDensity(d string) {
	if !isDensity(d) || d == m.prefs.Density && m.prefs.SwitcherView == switcherFor(d) {
		return
	}
	m.prefs.Density, m.prefs.SwitcherView = d, switcherFor(d)
	m.densityChanged()
}

// SetSwitcherView sets the switcher's view alone. Anything but grid or list is ignored.
func (m *Manager) SetSwitcherView(v string) {
	if v != SwitcherGrid && v != SwitcherList || v == m.prefs.SwitcherView {
		return
	}
	m.prefs.SwitcherView = v
	m.densityChanged()
}

func (m *Manager) densityChanged() {
	m.save()
	for _, f := range m.onDensity {
		f(m.prefs.Density, m.prefs.SwitcherView)
	}
	m.changed()
}

// Start is what a start opens: StartContinue or StartFresh.
func (m *Manager) Start() string { return m.prefs.Start }

// SetStart sets what a start opens. Anything but the two is ignored.
func (m *Manager) SetStart(start string) {
	if start != StartContinue && start != StartFresh || start == m.prefs.Start {
		return
	}
	m.prefs.Start = start
	m.save()
	m.changed()
}

// SetBookmarks turns where bookmarks show on or off: at is "newTab", "sidebar",
// "commandBox" or "bar". Anything else is ignored.
func (m *Manager) SetBookmarks(at string, on bool) {
	var p *bool
	switch at {
	case "newTab":
		p = &m.prefs.BookmarksNewTab
	case "sidebar":
		p = &m.prefs.BookmarksSidebar
	case "commandBox":
		p = &m.prefs.BookmarksCommandBox
	case "bar":
		p = &m.prefs.BookmarksBar
	}
	if p == nil || *p == on {
		return
	}
	*p = on
	m.save()
	m.changed()
}

// SetBookmarksBarFolder sets the folder the bookmarks bar shows: its id, "" for the top.
// Anything that isn't a folder's id is ignored.
func (m *Manager) SetBookmarksBarFolder(id string) {
	if !folderID.MatchString(id) || id == m.prefs.BookmarksBarFolder {
		return
	}
	m.prefs.BookmarksBarFolder = id
	m.save()
	m.changed()
}

// SetSecureDNS sets the mode, the provider and, for securedns.Custom, its template, all
// together, as Settings changes them. A mode or provider that isn't one, or a custom
// template that isn't valid, changes nothing.
func (m *Manager) SetSecureDNS(mode, provider, custom string) {
	if !securedns.IsMode(mode) || !securedns.IsProvider(provider) {
		return
	}
	if provider == securedns.Custom && !securedns.Valid(custom) {
		return
	}
	if provider != securedns.Custom {
		custom = m.prefs.DNSCustom
	}
	if mode == m.prefs.SecureDNS && provider == m.prefs.DNSProvider && custom == m.prefs.DNSCustom {
		return
	}
	m.prefs.SecureDNS, m.prefs.DNSProvider, m.prefs.DNSCustom = mode, provider, custom
	m.save()
	m.changed()
}

// SecureDNSTemplate is the template lookups go to, "" when Secure DNS is Off.
func (m *Manager) SecureDNSTemplate() string {
	if m.prefs.SecureDNS == securedns.Off {
		return ""
	}
	return securedns.Template(m.prefs.DNSProvider, m.prefs.DNSCustom)
}

// SetFloatVideo sets whether a video floats when the person leaves its tab.
func (m *Manager) SetFloatVideo(on bool) { m.setSwitch(&m.prefs.FloatVideo, on) }

// SetSleepAfter sets how many minutes a tab goes unused before it sleeps, one of
// sleep.Choices; any other is ignored.
func (m *Manager) SetSleepAfter(minutes int) {
	if minutes == m.prefs.SleepAfter || !slices.Contains(sleep.Choices, time.Duration(minutes)*time.Minute) {
		return
	}
	m.prefs.SleepAfter = minutes
	m.save()
	m.changed()
}

// SetBlockAds turns the ad blocker on or off on every site.
func (m *Manager) SetBlockAds(on bool) { m.setSwitch(&m.prefs.BlockAds, on) }

// SetWarnDangerous turns Safe Browsing on or off.
func (m *Manager) SetWarnDangerous(on bool) { m.setSwitch(&m.prefs.WarnDangerous, on) }

// SetWarnHTTP turns the warning before a site with only http on or off.
func (m *Manager) SetWarnHTTP(on bool) { m.setSwitch(&m.prefs.WarnHTTP, on) }

// SetBlockLists keeps the lists the person turned on or off, by id: only those that
// differ from the catalogue's default, which the caller knows.
func (m *Manager) SetBlockLists(lists map[string]bool) {
	lists = blockLists(lists)
	if maps.Equal(lists, m.prefs.BlockLists) {
		return
	}
	m.prefs.BlockLists = lists
	m.save()
	m.changed()
}

// blockLists is a copy of lists, none named "".
func blockLists(lists map[string]bool) map[string]bool {
	out := maps.Clone(lists)
	if out == nil {
		return map[string]bool{}
	}
	delete(out, "")
	return out
}

// SetAddressSiteOnly turns on or off showing only the site's name in the address bar.
func (m *Manager) SetAddressSiteOnly(on bool) { m.setSwitch(&m.prefs.AddressSiteOnly, on) }

// SetSuggestionsFromTop turns on or off listing suggestions from the top down over a phone's
// address bar at the foot.
func (m *Manager) SetSuggestionsFromTop(on bool) { m.setSwitch(&m.prefs.SuggestionsFromTop, on) }

// SetShowMenuBar turns the menu bar always shown on or off.
func (m *Manager) SetShowMenuBar(on bool) { m.setSwitch(&m.prefs.ShowMenuBar, on) }

// SetAskWhereToSave turns on or off asking where each download goes.
func (m *Manager) SetAskWhereToSave(on bool) { m.setSwitch(&m.prefs.AskWhereToSave, on) }

// Background is the picture behind the new tab.
func (m *Manager) Background() background.Choice { return m.prefs.Background }

// SetBackground sets the picture behind the new tab, keeping of the choice what can be drawn.
func (m *Manager) SetBackground(c background.Choice) {
	c = c.Clean()
	if reflect.DeepEqual(c, m.prefs.Background) {
		return
	}
	m.prefs.Background = c
	m.save()
	m.changed()
}

// SetNameDownloads sets how downloads are named. Anything but the three ways is ignored.
func (m *Manager) SetNameDownloads(how string) {
	if !isNaming(how) || how == m.prefs.NameDownloads {
		return
	}
	m.prefs.NameDownloads = how
	m.save()
	m.changed()
}

// SetDownloadFolder saves downloads in a folder, a whole path, from now on, or in the
// Downloads folder for "".
func (m *Manager) SetDownloadFolder(dir string) {
	if !isFolder(dir) || dir == m.prefs.DownloadFolder {
		return
	}
	m.prefs.DownloadFolder = dir
	m.save()
	m.changed()
}

// isFolder reports whether a download folder is one: "" or a whole path.
func isFolder(dir string) bool { return dir == "" || filepath.IsAbs(dir) }

// SetUpdateNoticed records that the person has seen the notice of a ready release, by its
// version. Anything that isn't a version is ignored.
func (m *Manager) SetUpdateNoticed(v string) {
	if !version.MatchString(v) || v == m.prefs.UpdateNoticed {
		return
	}
	m.prefs.UpdateNoticed = v
	m.save()
	m.changed()
}

// SetDefaultNudgeAway puts away Settings' card about the default browser, or lets it show
// again.
func (m *Manager) SetDefaultNudgeAway(away bool) { m.setSwitch(&m.prefs.DefaultNudgeAway, away) }

// SetClearCookiesOnQuit turns on or off erasing cookies and site storage as the app quits.
func (m *Manager) SetClearCookiesOnQuit(on bool) { m.setSwitch(&m.prefs.ClearCookiesOnQuit, on) }

// KeepCookies keeps a site's cookies and storage as the app quits, or stops keeping them.
func (m *Manager) KeepCookies(site string, keep bool) {
	list := slices.DeleteFunc(slices.Clone(m.prefs.KeepCookies), func(s string) bool { return s == site })
	if keep && site != "" {
		list = append(list, site)
	}
	m.setKeepCookies(list)
}

func (m *Manager) setKeepCookies(list []string) {
	list = keptSites(list)
	if slices.Equal(list, m.prefs.KeepCookies) {
		return
	}
	m.prefs.KeepCookies = list
	m.save()
	m.changed()
}

// keptSites is a list of kept sites as the file keeps it: each once, sorted, none empty.
func keptSites(list []string) []string {
	out := slices.DeleteFunc(slices.Clone(list), func(s string) bool { return s == "" })
	slices.Sort(out)
	if out == nil {
		return []string{}
	}
	return slices.Compact(out)
}

// SetTranslateOffer turns translation's offer on or off.
func (m *Manager) SetTranslateOffer(on bool) { m.setSwitch(&m.prefs.TranslateOffer, on) }

// SetTranslateInto sets the language pages are translated into, "" for the system's.
func (m *Manager) SetTranslateInto(lang string) {
	if lang == m.prefs.TranslateInto || len(lang) > 16 {
		return
	}
	m.prefs.TranslateInto = lang
	m.save()
	m.changed()
}

// SetTranslateLanguages sets the languages read, always translated and never offered. A
// language is in one list at most: always wins over never, and read over both.
func (m *Manager) SetTranslateLanguages(read, always, never []string) {
	read = langList(read, nil)
	always = langList(always, read)
	never = langList(never, append(slices.Clone(read), always...))
	p := &m.prefs
	if slices.Equal(read, p.TranslateRead) && slices.Equal(always, p.TranslateAlways) && slices.Equal(never, p.TranslateNever) {
		return
	}
	p.TranslateRead, p.TranslateAlways, p.TranslateNever = read, always, never
	m.save()
	m.changed()
}

// langList is a list of languages as the file keeps it: each once, sorted, none empty or
// in not.
func langList(list, not []string) []string {
	out := slices.DeleteFunc(slices.Clone(list), func(s string) bool { return s == "" || len(s) > 16 || slices.Contains(not, s) })
	slices.Sort(out)
	out = slices.Compact(out)
	if out == nil {
		return []string{}
	}
	return out
}

// setSwitch sets a setting that is on or off, and says so when it changed.
func (m *Manager) setSwitch(p *bool, on bool) {
	if on == *p {
		return
	}
	*p = on
	m.save()
	m.changed()
}

// OnChanged subscribes to any setting changing, with them all as they are now.
func (m *Manager) OnChanged(f func(Prefs)) { m.onChanged = append(m.onChanged, f) }

// changed tells OnChanged's subscribers, after a setting's own have heard.
func (m *Manager) changed() {
	for _, f := range m.onChanged {
		f(m.prefs)
	}
}

// Set sets one setting by its name in the file, through its own setter, so a value that
// setter refuses changes nothing. It says whether name is a setting.
func (m *Manager) Set(name, value string) bool {
	switch name {
	case "tabLayout":
		m.SetTabLayout(value)
	case "frameColor":
		m.SetFrameColor(value)
	case "theme":
		m.SetTheme(value)
	case "shell":
		m.SetShell(value)
	case "phoneShell":
		m.SetPhoneShell(value)
	case "oneShell":
		m.SetOneShell(value)
	case "addressBarPosition":
		m.SetAddressBarPosition(value)
	case "addressSiteOnly":
		if value == "true" || value == "false" {
			m.SetAddressSiteOnly(value == "true")
		}
	case "suggestionsFromTop":
		if value == "true" || value == "false" {
			m.SetSuggestionsFromTop(value == "true")
		}
	case "density":
		m.SetDensity(value)
	case "switcherView":
		m.SetSwitcherView(value)
	case "bookmarksNewTab", "bookmarksSidebar", "bookmarksCommandBox", "bookmarksBar":
		if value != "true" && value != "false" {
			return true
		}
		m.SetBookmarks(bookmarkPlaces[name], value == "true")
	case "bookmarksBarFolder":
		m.SetBookmarksBarFolder(value)
	case "blockAds":
		if value == "true" || value == "false" {
			m.SetBlockAds(value == "true")
		}
	case "floatVideo":
		if value == "true" || value == "false" {
			m.SetFloatVideo(value == "true")
		}
	case "sleepAfter":
		if n, err := strconv.Atoi(value); err == nil {
			m.SetSleepAfter(n)
		}
	case "warnDangerous":
		if value == "true" || value == "false" {
			m.SetWarnDangerous(value == "true")
		}
	case "warnHttp":
		if value == "true" || value == "false" {
			m.SetWarnHTTP(value == "true")
		}
	case "translateOffer":
		if value == "true" || value == "false" {
			m.SetTranslateOffer(value == "true")
		}
	case "translateInto":
		m.SetTranslateInto(value)
	case "askWhereToSave":
		if value == "true" || value == "false" {
			m.SetAskWhereToSave(value == "true")
		}
	case "nameDownloads":
		m.SetNameDownloads(value)
	case "background":
		c := background.Default()
		if json.Unmarshal([]byte(value), &c) == nil {
			m.SetBackground(c)
		}
	case "showMenuBar":
		if value == "true" || value == "false" {
			m.SetShowMenuBar(value == "true")
		}
	case "downloadFolder":
		m.SetDownloadFolder(value)
	case "clearCookiesOnQuit":
		if value == "true" || value == "false" {
			m.SetClearCookiesOnQuit(value == "true")
		}
	case "updateNoticed":
		m.SetUpdateNoticed(value)
	case "defaultNudgeAway":
		if value == "true" || value == "false" {
			m.SetDefaultNudgeAway(value == "true")
		}
	case "secureDns":
		m.SetSecureDNS(value, m.prefs.DNSProvider, m.prefs.DNSCustom)
	case "dnsProvider":
		m.SetSecureDNS(m.prefs.SecureDNS, value, m.prefs.DNSCustom)
	case "dnsCustom":
		m.SetSecureDNS(m.prefs.SecureDNS, securedns.Custom, value)
	default:
		return false
	}
	return true
}

// bookmarkPlaces is SetBookmarks' name for each pref.
var bookmarkPlaces = map[string]string{"bookmarksNewTab": "newTab", "bookmarksSidebar": "sidebar", "bookmarksCommandBox": "commandBox", "bookmarksBar": "bar"}

// Apply sets each setting values holds, in the form the file has them, through its own
// setter, so every listener hears of it as of a change by hand. A setting values doesn't
// hold keeps its value. A profile reset to a template takes the template's values so.
func (m *Manager) Apply(values json.RawMessage) error {
	p := m.prefs
	if err := json.Unmarshal(values, &p); err != nil {
		return err
	}
	m.SetTabLayout(p.TabLayout)
	m.SetFrameColor(p.FrameColor)
	m.SetTheme(p.Theme)
	m.SetShell(p.Shell)
	m.SetPhoneShell(p.PhoneShell)
	m.SetOneShell(p.OneShell)
	m.SetAddressBarPosition(p.AddressBarPosition)
	m.SetAddressSiteOnly(p.AddressSiteOnly)
	m.SetSuggestionsFromTop(p.SuggestionsFromTop)
	m.SetDensity(p.Density)
	m.SetSwitcherView(p.SwitcherView)
	m.SetSearchEngine(p.SearchEngine)
	m.SetStart(p.Start)
	m.SetBookmarks("newTab", p.BookmarksNewTab)
	m.SetBookmarks("sidebar", p.BookmarksSidebar)
	m.SetBookmarks("commandBox", p.BookmarksCommandBox)
	m.SetBookmarks("bar", p.BookmarksBar)
	m.SetBookmarksBarFolder(p.BookmarksBarFolder)
	m.SetBlockAds(p.BlockAds)
	m.SetFloatVideo(p.FloatVideo)
	m.SetSleepAfter(p.SleepAfter)
	m.SetWarnDangerous(p.WarnDangerous)
	m.SetBlockLists(p.BlockLists)
	m.SetAskWhereToSave(p.AskWhereToSave)
	m.SetNameDownloads(p.NameDownloads)
	m.SetClearCookiesOnQuit(p.ClearCookiesOnQuit)
	m.setKeepCookies(p.KeepCookies)
	m.SetDownloadFolder(p.DownloadFolder)
	m.SetSecureDNS(p.SecureDNS, p.DNSProvider, p.DNSCustom)
	m.SetWarnHTTP(p.WarnHTTP)
	m.SetTranslateOffer(p.TranslateOffer)
	m.SetTranslateInto(p.TranslateInto)
	m.SetTranslateLanguages(p.TranslateRead, p.TranslateAlways, p.TranslateNever)
	m.SetBackground(p.Background)
	return nil
}

// save hands the settings to the writer, starting it on the first change.
func (m *Manager) save() {
	b, _ := json.Marshal(m.prefs)
	if m.writes == nil {
		m.writes = make(chan []byte, 1)
		m.done = make(chan struct{})
		go m.writer(m.writes, m.done)
	}
	select {
	case <-m.writes:
	default:
	}
	m.writes <- b
}

// Close writes what is waiting and stops the writer. A change after it starts another.
func (m *Manager) Close() {
	if m.writes == nil {
		return
	}
	close(m.writes)
	<-m.done
	m.writes = nil
}

func (m *Manager) writer(writes <-chan []byte, done chan<- struct{}) {
	defer close(done)
	for b := range writes {
		m.write(b)
	}
}

func (m *Manager) write(b []byte) {
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		timeline.Errorf("prefs: %v", err)
		return
	}
	// A new file renamed over the old, so no reader and no crash sees half of one.
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		timeline.Errorf("prefs: %v", err)
		return
	}
	if err := os.Rename(tmp, m.path); err != nil {
		timeline.Errorf("prefs: %v", err)
	}
}
