// Package app builds the components and wires them together. All hook subscriptions
// live in Start, so this one function answers "who listens to what".
package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/debkosh/project-b/browserdata"

	"projectb/blocking"
	"projectb/bookmarks"
	"projectb/commands"
	"projectb/crash"
	"projectb/documents"
	"projectb/downloads"
	"projectb/engine"
	"projectb/fetch"
	"projectb/flags"
	"projectb/history"
	"projectb/httpsfirst"
	"projectb/keys"
	"projectb/later"
	"projectb/passkeys"
	"projectb/passwords"
	"projectb/pins"
	"projectb/policy"
	"projectb/prefs"
	"projectb/profiles"
	"projectb/relaunch"
	"projectb/report"
	"projectb/session"
	"projectb/settings"
	"projectb/shell"
	"projectb/shelldata"
	"projectb/shells"
	"projectb/sites"
	"projectb/sparks"
	"projectb/store"
	"projectb/suggest"
	"projectb/sync"
	"projectb/system"
	"projectb/tabs"
	"projectb/timeline"
	"projectb/translate"
	"projectb/tunnel"
	"projectb/update"
	"projectb/webapps"
	"projectb/window"
	"projectb/workspaces"
)

// Config is what the app needs to start.
type Config struct {
	ProfileDir string
	// Profiles is the list of profiles, and Profile this copy's: its id is "" for a folder
	// named outright, which isn't listed.
	Profiles *profiles.Manager
	Profile  string
	// Made says this start made the profile: its first, which opens the welcome.
	Made bool
	// SkipWelcome is --skip-welcome: a start that would open the welcome notes it finished
	// instead, as its Skip setup does, so a test starts past it.
	SkipWelcome bool
	// Platform is the platform the keys and the pages are written for, "mac", "windows" or
	// "linux"; this one's when empty. The mock's -platform sets it for tests.
	Platform string
	// BrowserHome is the home folder whose browsers Import finds: the user's when "", a
	// test's own folder of browsers in the mock.
	BrowserHome string
	// Keychain reads a Chromium browser's passwords' key, its "<name> Safe Storage": the
	// login keychain's when nil, a test's own in the mock.
	Keychain func(service, account string) ([]byte, error)
	// KeychainItems lists the login keychain's "<name> Safe Storage" items, for a browser
	// known only by the folder the person chose: the login keychain's when nil, a test's
	// own in the mock.
	KeychainItems func() ([]browserdata.KeychainItem, error)
	// Switches are the switches the command line gives, by name: a flag's own there wins
	// over its saved value (flags.Manager.Given).
	Switches map[string]string
	// URLs are the addresses the command line names, which the first window opens as its
	// tabs at the start, in place of the blank one; ChromeDriver starts the app so.
	URLs []string
	// App is the installed app --app names, which the start opens in place of the browser's
	// windows (docs/web-apps.md). One the profile doesn't have is as none.
	App          string
	BlockedHosts []string
	// Push is a start for a site's push while the app was shut, on Android: no window opens and
	// no background job begins until Open, and without one the run leaves the profile as it was
	// (docs/web-apps.md).
	Push   bool
	Update update.Config
	// OtherCopies asks each running copy of another profile what quitting it would lose, as an
	// update relaunches them all; nil for a copy that relaunches alone. Not the main thread.
	OtherCopies func() []relaunch.Loss
	// Blocking is the block lists' library, catalogue, languages and release
	// (docs/blocking.md): the real app's libpbblock and the release's address, Plain and
	// no downloads when left zero, as in the tests and the mock. The app fills in the rest.
	Blocking blocking.Setup
	// Translate is translation's library and models release (docs/translate.md): the real
	// app's libpbtranslate and the release's address, Go's stand-in and no downloads when
	// left zero. Languages are the system's, the first the one pages are translated into.
	Translate translate.Setup
	Languages []string
	// CrashReports is the folder macOS writes its crash reports to, "" off the Mac, where
	// none is kept for the crash notice to point at.
	CrashReports string
	// DownloadsDir is where downloads go: the user's Downloads folder in the real app, and
	// a Downloads folder in the profile when it is "".
	DownloadsDir string
	// System is the OS's door (core/system): files opened, the default browser, the Dock,
	// and what a crash report says of the device. The real one in the app, mocksystem's in
	// the mock.
	System system.System
	// SleepNow and SleepLater are the sleeping tabs' clock (sleep.Env), a test's own; the real
	// one when nil.
	SleepNow   func() time.Time
	SleepLater func(d time.Duration, f func()) (stop func())
	// DeviceKey is the device key that wraps the profile's key (docs/sync.md): the keychain's
	// for a listed profile, nil for a folder named outright, which keeps a key of its own.
	DeviceKey keys.Device
}

// menuRead is what the menu reads of the front window's active tab: which tab, whether it
// loads (Stop), has a page (View Source), and can go back and forward.
type menuRead struct {
	tab                          engine.TabID
	loading, page, back, forward bool
	audible, muted               bool
}

func readOf(t tabs.Tab) menuRead {
	return menuRead{t.ID, t.Loading, t.URL != "", t.CanGoBack, t.CanGoForward, t.Audible, t.Muted}
}

// refreshMenu sends the menu again if it changed, and keeps what it read of the active
// tab, so a tab's change that leaves that alone needn't build it.
func (a *App) refreshMenu() {
	a.menuRead = readOf(a.Tabs.Active())
	a.Commands.RefreshMenu()
}

// App holds the managers and is the engine's listener: each function only forwards.
type App struct {
	// onWindowFocused hears of each window coming to the front, or nil.
	onWindowFocused func()
	// onBegun is the extensions' background job, nil with none: it starts with the others.
	onBegun func()
	// onStop is what the extensions still have to write as the app ends, nil with none.
	onStop func()
	// onExtensionNote takes a click on an extension's notification, and says whether it is one;
	// nil with no extensions.
	onExtensionNote func(id, action string) bool
	// menuRead is what the menu last read of the front window's active tab.
	menuRead menuRead
	// siteData is what each workspace's storage held when the engine last counted it, by
	// its id (site_data_settings.go). Main thread.
	siteData map[string][]engine.SiteData

	// choosingFolder is the window whose folder panel Save to's Change… opened, 0 for
	// none (download_folder_settings.go). Main thread.
	choosingFolder engine.WindowID
	// dns is Secure DNS as the engine has it, and its provider's last check.
	dns secureDNS
	// tunnel is the proxy the sites with HTTP/3 off go through, nil when it couldn't start.
	tunnel *tunnel.Tunnel
	// lookups are the tunnel's lookups the engine is making.
	lookups lookups

	// System is the OS's door, Config's.
	System  system.System
	Crash   *crash.Manager
	Store   *store.Store
	Tabs    *tabs.Manager
	History *history.Manager
	Suggest *suggest.Manager
	Policy  *policy.Manager
	Window  *window.Manager
	Prefs   *prefs.Manager
	// shells is the shell the windows load: the shell pref, or on Android the one the
	// window's size picks.
	shells   *shellPick
	Flags    *flags.Manager
	Update   *update.Manager
	Shell    *shell.Manager
	Commands *commands.Manager
	Settings *settings.Manager
	// Workspaces is the profile's list of workspaces, beside its prefs.
	Workspaces *workspaces.Manager
	WebApps    *webApps
	// Pins is the profile's pinned tabs, beside its workspaces.
	Pins *pins.Manager
	// ShellData is what each shell saves for the whole profile, beside its prefs.
	ShellData *shelldata.Manager
	// Downloads is the profile's downloads.
	Documents *documents.Manager
	Downloads *downloads.Manager
	// Fetches fetches addresses into files as a page would (docs/video-streams.md).
	Fetches *fetch.Manager
	// Sites is each site's settings, what it may use among them, and the prompts open for the rest.
	Sites *sites.Manager
	// HTTPAllowed is the hosts allowed over http, by workspace (https_first.go).
	HTTPAllowed *httpsfirst.Allowed
	// Sparks are the person's scripts for pages (docs/site-features.md).
	Sparks *sparks.Manager
	// Blocking is the block lists, the ad blocker's and Safe Browsing's (docs/blocking.md).
	Blocking *blocking.Manager
	// Translate is translation's models and downloads (docs/translate.md).
	Translate  *translate.Manager
	translator *translator
	// Session is the profile's windows and tabs as the last run left them, and as they are.
	Session *session.Manager
	// Bookmarks is the profile's bookmarks.
	Bookmarks *bookmarks.Manager
	// Keys is the profile's key, and the secrets it seals.
	Keys *keys.Keys
	// Passkeys are the profile's own passkeys (docs/passkeys.md).
	Passkeys *passkeys.Manager
	// Passwords are the profile's saved logins (docs/passwords.md).
	Passwords *passwords.Manager
	// Fill is filling saved logins into pages, and fillWork its queue (password_fill.go).
	Fill     *passwords.Filler
	fillWork chan func()
	// passkeysChanged counts the passkeys again for Settings, after sync wrote some.
	passkeysChanged func()
	// Sync syncs the bookmarks and history (docs/sync.md).
	Sync *sync.Manager
	// closed is the tabs and windows the person closed, newest first; quitting says the
	// app is ending, so what closes now isn't.
	closed []session.Closed
	// browserShown says this run has opened a browser window, where a start for an installed
	// app opens none.
	browserShown bool
	quitting     bool
	// unopened says the app was started for a push and no one has opened it since; open opens
	// the browser with what the start was given, or with urls (Open). Main thread.
	unopened bool
	open     func(urls []string)
	// dir is the profile's folder.
	dir string

	actions []*commands.Action
	// menus are the windows' open right-click menus.
	menus *contextMenus
	// lastFolder is where files were last chosen from for a page.
	lastFolder string
	// dialogs are the pages' dialogs waiting for an answer.
	dialogs *pageDialogs
	// leavings asks before pages with unsaved work close together (leaving.go).
	leavings *leavings
	// otherCopies asks the running copies of the other profiles (Config.OtherCopies).
	otherCopies func() []relaunch.Loss
	// sleepers puts unused tabs to sleep (sleeping.go), and tasks is the task manager.
	sleepers *sleepers
	tasks    *tasks
	// finds are the tabs' open searches.
	finds *pageFinds
	// fulls are the windows whose page fills the screen.
	fulls *pageFulls
	// thumbs asks for pictures of the tabs' pages, for a phone shell.
	thumbs *pageThumbs
	// notified is the page each notification shown on the system came from, by its id.
	notified map[string]string
	// startedIn is the window in front that each new download began in, by the engine's
	// number for it, until its first report says the list has it.
	startedIn map[engine.DownloadID]engine.WindowID
	// again holds a page's download of a file the list has already (download_again.go).
	again *downloadAgain
	// opens is the Open all each window has asked about (open_folder.go).
	opens folderOpens
	// pages are the History and Bookmarks pages shown in tabs.
	pages *ourPages
	// reports keeps each tab's failed load, and reportPages shows reports.
	reports     *report.Keeper
	reportPages *reportPages
	// welcome is the first start's welcome page (welcome.go).
	welcome *welcome
	// wasDefault is whether the app was the default browser when the system last said
	// (defaultBrowserChanged). Main thread.
	wasDefault bool
	imports    *importer
	// keyIn is which page had the keyboard at the last key press.
	keyIn engine.Surface
	// lastWindow is the id of the window made last; Go numbers them from 1.
	lastWindow engine.WindowID
	quit       func()
	profiles   *profiles.Manager
	// profile is this copy's id there, "" for a folder named outright.
	profile string
}

// starters are what a build tag adds to Start. A tagged file appends one when it loads,
// so nothing here names it; each builds its managers and wires them to the rest.
var starters []func(a *App, e engine.Engine, cfg Config)

// Start builds everything, on the main thread. The caller then gives the returned App
// to the engine as its listener.
func Start(e engine.Engine, cfg Config) *App {
	sites.SetNamer(e.SiteName)
	e.OpenProfile(cfg.ProfileDir)
	a := &App{passkeysChanged: func() {}, System: cfg.System, profiles: cfg.Profiles, profile: cfg.Profile, startedIn: map[engine.DownloadID]engine.WindowID{}, dir: cfg.ProfileDir}
	a.Crash = crash.New(cfg.ProfileDir, cfg.CrashReports, e.ExitReason)
	a.Crash.System = func() []crash.Section { return cfg.System.Report(cfg.Update.Version, a.Crash.Ended(3)) }
	a.Session = session.New(cfg.ProfileDir)
	a.Policy = policy.New(cfg.BlockedHosts, e.OurPage)
	e.SetBlockRules(a.Policy.BlockRules())
	st, err := store.Open(cfg.ProfileDir)
	if err != nil {
		// History and bookmarks have nowhere else to be.
		panic(err)
	}
	a.Store = st
	// The bookmarks first: the main thread waits for them, not behind history's first read
	// of history.jsonl.
	a.Bookmarks = bookmarks.New(cfg.ProfileDir, st)
	a.History = history.New(cfg.ProfileDir, st, e.Post)
	// Sync, after the tables it syncs: off the main thread, and at once when it is on.
	a.Keys = keys.New(cfg.ProfileDir, cfg.Profile, st, cfg.DeviceKey)
	a.History.OnClearAll(sync.ClearedAll)
	// The passkeys before sync, which marks their table's rows as it does the others'.
	a.Passkeys = passkeys.New(st, a.Keys, verifyPerson(cfg.System, e.Post))
	// And the saved logins, likewise.
	a.Passwords = passwords.New(st, a.Keys, checkForPassword(cfg.System, e.Post))
	a.Sync = sync.New(st, a.Keys, e.Post, append(history.Synced(), a.Bookmarks.Synced(e.Post), a.Passkeys.Synced(func() { a.passkeysChanged() }), a.Passwords.Synced())...)
	a.Suggest = suggest.New(a.History, e.Post)
	a.Workspaces = workspaces.New(cfg.ProfileDir)
	a.Pins = pins.New(cfg.ProfileDir)
	a.ShellData = shelldata.New(cfg.ProfileDir)
	if cfg.DownloadsDir == "" {
		cfg.DownloadsDir = filepath.Join(cfg.ProfileDir, "Downloads")
	}
	a.Downloads = downloads.New(e, cfg.System, cfg.ProfileDir, cfg.DownloadsDir)
	a.Fetches = fetch.New(e)
	// A download that is a streamed video's playlist is saved as one MP4, its pieces fetched
	// as from its page, in its tab's storage (docs/video-streams.md).
	a.Downloads.Streams(a.Fetches, func(tab engine.TabID) string {
		t, _ := a.Tabs.Get(tab)
		return a.Workspaces.StorageOf(t.Workspace)
	})
	// A download queued behind its site's running ones starts with its page as referrer.
	a.Downloads.PageOf(func(tab engine.TabID) string {
		t, _ := a.Tabs.Get(tab)
		return t.URL
	})
	// A download whose name says nothing is named after its page (docs/daily-driver.md,
	// "Naming downloads"), as Settings' Name downloads has it, or its site's own setting.
	a.Downloads.NameBy(func(r engine.DownloadRequest) downloads.Naming {
		page, title := a.Tabs.Shown(r.Tab)
		how := a.Prefs.All().NameDownloads
		if o := sites.Origin(page); o != "" {
			if own := a.Sites.Value(o, sites.DownloadNames); own != sites.AsSettings {
				how = own
			}
		}
		return downloads.Naming{Mode: how, Linked: downloads.LinkedTitle(r.URL), Title: title, Page: page}
	})
	// A downloaded page, image or text opens in a tab here; anything else goes to the OS.
	a.Downloads.OpenHere(func(address string) {
		if a.noWindow() {
			return
		}
		a.Window.Request(a.Tabs.Front(), engine.WindowFront)
		a.Tabs.Open(address)
	})
	a.Downloads.OpenDocument(a.openDocument)
	a.Downloads.Load()
	a.Tabs = tabs.New(e, a.Workspaces, a.Pins)
	a.Tabs.SetPhone(func() bool { return a.shells != nil && shells.Phone(a.shells.InUse()) })
	a.Tabs.SetBrowserWindow(func(front bool) engine.WindowID { return a.browserWindow(e, front) })
	a.startWebApps(e, cfg.ProfileDir)
	a.Prefs = prefs.New(cfg.ProfileDir)
	a.startSecureDNS(e)
	a.shells = newShellPick(a.Prefs, e.Post)
	a.Flags = flags.New(cfg.ProfileDir)
	a.Flags.Given(cfg.Switches)
	a.Window = window.New(e, shells.Page(a.shells.InUse()), a.Prefs.FrameColor(), themeOf(a.Prefs.Theme()), a.Tabs.Front)
	a.startDocuments(e)
	a.Tabs.OnFrontChanged(a.Window.HandleFrontChanged)
	a.Tabs.OnMoved(a.Window.HandleTabMoved)
	a.sayStart(cfg.ProfileDir)
	// A start for an installed app opens its window alone (docs/web-apps.md).
	installed, forApp := a.WebApps.Get(cfg.App)
	var first engine.WindowID
	switch {
	case cfg.Push:
		a.unopened = true
		timeline.Infof("app: started for a push, with no window")
	case forApp:
		first = a.openAppWindow(installed)
	default:
		first = a.openWindow()
	}
	// Quitting keeps the session as it was before: the windows that close as the app ends
	// aren't closed by the person.
	a.quit = func() {
		a.quitting = true
		e.AppCommand(engine.AppQuit)
	}
	// The update's notification is one of the app's own, through the OS's door.
	uc := cfg.Update
	uc.Notes = cfg.System
	a.Update = update.New(uc, e.Post, a.quit)
	// A release that didn't start three times is put back by the one before it, which this
	// start then is: it ends, and the previous release starts in its place.
	if a.Update.Settle() {
		a.quit()
	}
	a.Commands = commands.New(e, cfg.ProfileDir, func() bool { return a.Window.FullScreen(a.Tabs.Front()) })
	if cfg.Platform != "" {
		a.Commands.WriteFor(cfg.Platform)
	}
	a.Commands.RegisterList(a.profileList(cfg))
	a.Commands.RegisterList(a.workspaceList())
	a.Commands.RegisterList(a.shellList())
	a.Commands.RegisterList(a.closedList(e))
	// The shells hear the platform as the keymap names it, but Android is Android to them,
	// though its keys are Linux's: it has no window buttons or menu bar of ours.
	shellOS := a.Commands.Platform()
	if shells.OnAndroid {
		shellOS = "android"
	}
	a.Shell = shell.New(e, a.Tabs, a.Suggest, a.Window, a.Prefs, a.Update, a.Crash, a.Commands.Run, a.Commands.ShownKeys, shellOS)
	a.Commands.OnAltTap(func() { a.Shell.MenuBar(a.Tabs.Front(), false) })
	a.Shell.AddPart(a.workspaceShellPart(e))
	a.Shell.AddPart(a.pinShellPart())
	a.Shell.AddPart(a.soundShellPart(e))
	a.startFloatingVideo(e)
	a.startLeaveVideo(e)
	a.Shell.AddPart(a.menuShellPart())
	a.Shell.AddPart(a.shellDataPart())
	a.menus = newContextMenus(a, e)
	a.Shell.AddPart(a.downloadsShellPart(e))
	a.dialogs = &pageDialogs{a: a, e: e, list: []pageDialog{}, asked: map[engine.DialogID]func(bool){}}
	a.dialogs.passkeys = &passkeyCards{p: a.dialogs, waiting: map[engine.DialogID]pageDialog{}, own: map[engine.DialogID]*ownPasskey{}}
	a.Shell.AddPart(a.dialogs.shellPart())
	a.Tabs.OnClosed(a.dialogs.tabClosed)
	a.leavings = &leavings{a: a, e: e, probes: map[*probe]bool{}}
	a.otherCopies = cfg.OtherCopies
	a.Shell.AddPart(a.leavings.shellPart())
	a.Shell.OnCloseWindow(a.CloseWindow)
	a.Shell.HoldsKeyboard(a.leavings.up)
	a.Update.OnRelaunch(a.AskUpdate)
	a.finds = newPageFinds(a, e)
	a.Shell.AddPart(a.finds.shellPart())
	a.fulls = newPageFulls(a, e)
	a.Shell.OnBack(a.fulls.back)
	a.pages = newOurPages(a, e)
	a.startSleeping(e, cfg)
	a.tasks = newTasks(a, e)
	a.reports = report.NewKeeper()
	a.reportPages = newReportPages(a, e)
	a.Shell.OnCrashDetails(a.reportPages.crashDetails)
	a.thumbs = newPageThumbs(a, e)
	a.Shell.AddPart(a.thumbs.shellPart())
	a.Shell.AddPart(a.bookmarksShellPart(e))
	a.Shell.AddPart(a.backgroundShellPart(e))
	a.Shell.AddPart(a.menus.shellPart())
	a.Shell.AddPart(a.WebApps.shellPart())
	// Every action a shell can run by name, for a shell that lists them, as Curve's
	// Command Bar does.
	a.Shell.AddPart(shell.Part{
		Snapshot: func(into map[string]any) { into["actions"] = a.Commands.Titles() },
		Handle:   func(engine.WindowID, string, []byte) bool { return false },
	})
	a.Settings = settings.New(e, a.Tabs, a.Window, a.Prefs, a.Flags, a.Update, a.Commands)
	a.Settings.OnRelaunch(func() { a.askRelaunch(func() { relaunch.Self(); a.quit() }) })
	a.Settings.AddPart(a.workspaceSettingsPart(e))
	a.Settings.AddPart(a.WebApps.settingsPart())
	a.startSites(e, cfg.ProfileDir)
	a.startHTTPSFirst(cfg.ProfileDir)
	a.startBlocking(e, cfg)
	a.startTranslate(e, cfg)
	a.startHTTP3(e)
	a.startDesktopSites(e)
	// A wrong clock's notice opens the OS's date and time settings, where the OS has one
	// place for them: not Linux, whose desktop keeps its own (docs/cert-error-page.md).
	if a.System.Desktop() == "" {
		a.Tabs.OnDateSettings(a.System.OpenDateSettings)
	}
	a.Settings.AddPart(a.startSettingsPart())
	a.Settings.AddPart(a.backgroundSettingsPart())
	a.welcome = newWelcome(a, e, cfg.ProfileDir)
	a.Shell.AddPart(a.welcome.shellPart())
	a.Settings.AddPart(settings.Part{
		Snapshot: func(map[string]any) {},
		Handle: func(tab engine.TabID, t string, _ []byte) bool {
			if t != "welcomeAgain" {
				return false
			}
			a.askRelaunch(func() { a.welcome.again(); a.quit() })
			return true
		},
	})
	a.imports = newImporter(a, e, cfg.BrowserHome, cfg.Keychain, cfg.KeychainItems, func(v any) {
		a.welcome.sendAll(v)
		a.Settings.Send(v)
	})
	// What comes over from another browser or a file is kept in the profile's own logins.
	a.imports.passwords = a.Passwords
	a.Settings.AddPart(settings.Part{
		Snapshot: a.imports.snapshot,
		Handle:   func(tab engine.TabID, t string, msg []byte) bool { return a.imports.handle(tab, t, msg) },
	})
	a.Settings.AddPart(a.bookmarkSettingsPart())
	a.Settings.AddPart(a.defaultBrowserSettingsPart())
	a.Settings.AddPart(a.clearDataSettingsPart(e))
	a.Settings.AddPart(a.siteDataSettingsPart(e))
	a.Settings.AddPart(a.passkeySettingsPart(e))
	a.Settings.AddPart(a.passwordSettingsPart(e))
	a.startFilling(e)
	a.startSitePasswords(e)
	a.Settings.AddPart(a.keepCookiesSettingsPart())
	a.Settings.AddPart(a.downloadFolderSettingsPart(e, cfg.DownloadsDir))
	a.Settings.AddPart(a.secureDNSSettingsPart())
	a.Settings.AddPart(a.syncSettingsPart())
	a.Settings.AddPart(a.helpSettingsPart())
	a.Settings.AddPart(a.licencesSettingsPart())
	a.registerActions(e)

	a.Tabs.AddGate(a.Policy.IsAllowedURL)
	// History is the web's: our own tabs record nothing.
	a.Tabs.OnNavigationFinished(func(t tabs.Tab) {
		switch {
		case !t.Web():
		case t.Typed:
			a.History.AddTypedVisit(t.URL, t.Title)
		default:
			a.History.AddVisit(t.URL, t.Title)
		}
	})
	a.Tabs.OnTitleChanged(func(t tabs.Tab) {
		if t.Web() {
			a.History.UpdateTitle(t.URL, t.Title)
		}
		if t.Pin != "" && t.Error == "" {
			address, title := a.Tabs.Shown(t.ID)
			a.Pins.Titled(t.Pin, address, title, false)
		}
	})
	a.Tabs.OnChanged(a.Shell.TabChanged)
	a.Tabs.OnListChanged(a.Shell.TabsChanged)
	a.followActive(e)
	a.Tabs.OnClosed(a.Settings.TabClosed)
	a.Tabs.OnClosed(func(t tabs.Tab) {
		if t.Pin != "" && t.Error == "" {
			a.Pins.Titled(t.Pin, t.URL, t.Title, true)
			a.Pins.Iconed(t.Pin, t.URL, t.Favicon, true)
		}
	})
	a.Shell.OnMenuOpened(a.Settings.Prepare)
	a.Shell.OnKeyboard(a.shells.KeyboardChanged)
	// A window always has a tab: it closes with its last one (docs/windows.md).
	a.Tabs.OnEmpty(func(w engine.WindowID) { a.Window.Request(w, engine.WindowClose) })
	a.Window.OnControlsChanged(a.Shell.WindowControlsChanged)
	a.Window.OnColorChanged(a.Shell.WindowColorChanged)
	a.Window.OnColorChanged(a.Settings.WindowColorChanged)
	a.Prefs.OnFrameColorChanged(a.Window.SetColor)
	// The profile's colour is its accent: on its Dock icon, and in the list.
	a.System.SetDockColor(a.Prefs.FrameColor())
	a.Prefs.OnFrameColorChanged(a.System.SetDockColor)
	// A click on a notification: the update's goes to the updater, a page's to its page.
	a.System.OnNotificationClicked(func(id, action string) {
		if id == update.NoteID {
			a.Update.NoteClicked(action)
		} else if origin, ok := strings.CutPrefix(id, silentNote); ok {
			a.Settings.OpenSection(a.browserWindow(e, true), "sites/"+origin)
		} else if a.onExtensionNote != nil && a.onExtensionNote(id, action) {
			// The extension was told.
		} else if action == "" {
			a.notificationClicked(e, id)
		}
	})
	// The links and files the OS hands the app open as a second copy's do, beside the window
	// used last.
	a.System.OnOpenURLs(a.Handover)
	a.System.OnReopened(a.reopened)
	a.System.OnLauncherOpened(func(id string) { a.OpenApp(id) })
	if cfg.Profile != "" {
		a.Prefs.OnFrameColorChanged(func(c string) {
			if err := cfg.Profiles.SetColor(cfg.Profile, c); err != nil {
				timeline.Errorf("profiles: %v", err)
			}
		})
		a.Settings.AddPart(a.profileSettingsPart(cfg.Profiles, cfg.Profile))
	}
	if shells.OnAndroid {
		a.Settings.AddPart(a.androidShellPart())
	}
	// A change to the workspaces reaches every shell at once, for the dots, and every
	// settings page; the Tab menu reads the list as it opens. The engine hears which is
	// first, at start and whenever that changes, for the tabs it makes on its own.
	firstWorkspace := a.Workspaces.StorageOf(a.Workspaces.First())
	e.SetFirstWorkspace(firstWorkspace)
	a.Workspaces.OnChanged(func() {
		m := map[string]any{"t": "workspaces", "workspaces": a.workspacesShown()}
		a.Shell.Send(m)
		a.Settings.Send(m)
		if now := a.Workspaces.StorageOf(a.Workspaces.First()); now != firstWorkspace {
			firstWorkspace = now
			e.SetFirstWorkspace(now)
		}
	})
	a.startQuitErasure(e)
	// A change to the pins reaches every shell at once.
	a.Pins.OnChanged(func() { a.Shell.Send(map[string]any{"t": "pins", "pins": a.Pins.List()}) })
	a.Prefs.OnThemeChanged(func(t string) { a.Window.SetTheme(themeOf(t)) })
	a.Prefs.OnThemeChanged(a.Shell.ThemeChanged)
	a.Prefs.OnChanged(a.Shell.PrefsChanged)
	a.Prefs.OnThemeChanged(a.Settings.ThemeChanged)
	// Typed words go to the profile's search engine, from the start and after a change.
	a.Tabs.SetSearch(a.Prefs.SearchEngine().For)
	a.Prefs.OnSearchEngineChanged(func(string) { a.Tabs.SetSearch(a.Prefs.SearchEngine().For) })
	a.Prefs.OnSearchEngineChanged(a.Shell.SearchEngineChanged)
	a.Prefs.OnSearchEngineChanged(a.Settings.SearchEngineChanged)
	a.Suggest.SetSources(a.suggestSources())
	a.Shell.AddPart(a.suggestShellPart(e))
	// Another shell loads in every window at once. The old one's regions go, as after a
	// crash, and the tabs stay where they were until the new one reports.
	a.shells.OnChanged(func(id string) {
		a.Shell.ShellChanged()
		a.Window.SetPage(shells.Page(id))
	})
	a.Prefs.OnTabLayoutChanged(a.Shell.TabLayoutChanged)
	a.Prefs.OnTabLayoutChanged(a.Settings.TabLayoutChanged)
	a.Prefs.OnAddressBarPositionChanged(a.Shell.AddressBarPositionChanged)
	a.Prefs.OnAddressBarPositionChanged(a.Settings.AddressBarPositionChanged)
	a.Update.OnAutoChanged(a.Settings.AutoUpdateChanged)
	a.Update.OnChannelChanged(a.Settings.ChannelChanged)
	a.Update.OnChanged(a.Shell.UpdateChanged)
	a.Update.OnChanged(a.Settings.UpdateChanged)
	a.Commands.OnChanged(a.Settings.KeyboardChanged)
	a.Flags.OnChanged(a.Settings.FlagsChanged)
	a.Commands.OnChanged(a.Shell.KeysChanged)
	// What the menu shows enabled or checked follows the window in front: its active tab
	// and full screen, the layout, and the shell. Of a tab's changes, only those to the
	// front window's active tab that Stop, View Source, Back and Forward read can change
	// it: building the menu was most of what Go did for each of a navigation's events.
	a.Tabs.OnChanged(func(t tabs.Tab) {
		if t.ID != a.Tabs.ActiveID() {
			return
		}
		if readOf(t) != a.menuRead {
			a.refreshMenu()
		}
	})
	a.Tabs.OnListChanged(a.refreshMenu)
	a.Prefs.OnTabLayoutChanged(func(string) { a.refreshMenu() })
	a.shells.OnChanged(func(string) { a.refreshMenu() })
	// Keyboard settings lists only the shell in use's own actions.
	a.shells.OnChanged(func(string) { a.Settings.KeyboardChanged() })
	a.Window.OnControlsChanged(func(engine.WindowID, engine.Rect, float64) { a.refreshMenu() })
	a.Commands.Load()
	for _, start := range starters {
		start(a, e, cfg)
	}

	// After a crash the last run's windows come back; addresses given at the start open
	// beside them.
	a.keptClosed()
	a.open = func(urls []string) {
		if cfg.Push {
			first = a.openWindow()
			a.unopened = false
		}
		a.openFirst(e, cfg, first, installed, forApp, urls)
	}
	if !cfg.Push {
		a.open(cfg.URLs)
	}
	return a
}

// Open opens the browser in an app started for a push, as a start with urls would have: the
// person opened it while the push was handled. Once it has a window, or had one, it does nothing.
func (a *App) Open(urls []string) {
	if !a.unopened {
		return
	}
	timeline.Infof("app: opened while it handles a push")
	a.open(urls)
}

// Unopened says the app was started for a push and no one has opened it since.
func (a *App) Unopened() bool { return a.unopened }

// openFirst is the end of a start: what its first window shows, the session kept from then on,
// and the background jobs.
func (a *App) openFirst(e engine.Engine, cfg Config, first engine.WindowID, installed webapps.App, forApp bool, urls []string) {
	restored := !forApp && a.restore(e, first)
	// The welcome opens over the window in front, after what the start opens; finishing it
	// makes the tab a start would have made.
	welcomed := !forApp && a.welcome.due(cfg.Made)
	if welcomed && cfg.SkipWelcome {
		a.welcome.skip()
		welcomed = false
	}
	if forApp {
		a.Tabs.OpenApp(first, installed.Workspace, installed.Start)
	}
	switch {
	case len(urls) > 0:
		a.Tabs.Open(urls...)
	case !restored && !welcomed && !forApp:
		a.Tabs.Create(first)
	}
	if welcomed {
		w := a.Tabs.Front()
		if w == 0 {
			w = first
		}
		a.welcome.openWhole(w)
	}
	a.keepSession(e)
	// The background jobs wait for the start to be over, all for the one wait
	// (docs/startup.md): asked for after Begin, which drops an app before's.
	later.Begin(e.Post)
	later.Run(a.Update.Start)
	later.Run(a.Sync.Wanted)
	later.Run(a.Blocking.Start)
	if a.onBegun != nil {
		later.Run(a.onBegun)
	}
	later.Run(func() {
		e.CheckPushes()
		a.Sites.OnSitesChanged(e.CheckPushes)
	})
	later.Run(func() { go a.translator.refresh() })
}

// profileList is the Profiles menu's list: every profile, with a tick on this one.
// Choosing one starts a copy of the app on it, which hands over to the copy already
// running on it, if any.
func (a *App) profileList(cfg Config) commands.List {
	return commands.List{
		ID: "profiles",
		Items: func() []commands.ListItem {
			list, err := cfg.Profiles.List()
			if err != nil {
				timeline.Errorf("profiles: %v", err)
			}
			var items []commands.ListItem
			for _, p := range list {
				items = append(items, commands.ListItem{Key: p.ID, Title: p.Name, Checked: p.ID == cfg.Profile})
			}
			return items
		},
		Choose: func(id string) { relaunch.Copy("--root="+cfg.Profiles.Root(), "--profile="+id) },
	}
}

// androidShellPart is Android's choice of shell, in General: Android has no Profile
// section or View menu, the desktop's two places for it. It offers the phone shells for a
// narrow window, the desktop shells Android lists for a wide one, and keeping one of the
// two at every size.
func (a *App) androidShellPart() settings.Part {
	list := func(of []shells.Shell) []map[string]any {
		out := []map[string]any{}
		for _, s := range of {
			out = append(out, map[string]any{"id": s.ID, "name": s.Name, "native": s.Native})
		}
		return out
	}
	view := func() map[string]any {
		return map[string]any{
			"phone": a.Prefs.PhoneShell(), "phones": list(shells.Phones()),
			"wide": a.Prefs.Shell(), "wides": list(shells.Listed()),
			"one": a.Prefs.OneShell(),
		}
	}
	a.Prefs.OnShellChanged(func() { a.Settings.Send(map[string]any{"t": "androidShells", "androidShells": view()}) })
	return settings.Part{
		Snapshot: func(into map[string]any) { into["androidShells"] = view() },
		Handle: func(_ engine.TabID, t string, msg []byte) bool {
			var c struct {
				Text string `json:"text"`
			}
			json.Unmarshal(msg, &c)
			switch t {
			case "setShell":
				a.Prefs.SetShell(c.Text)
			case "setPhoneShell":
				a.Prefs.SetPhoneShell(c.Text)
			case "setOneShell":
				a.Prefs.SetOneShell(c.Text)
			default:
				return false
			}
			return true
		},
	}
}

// shellList is View, Shell: every shell the user can choose, with a tick on the one in use.
// Choosing one makes it the profile's, and every window loads it.
func (a *App) shellList() commands.List {
	return commands.List{
		ID: "shells",
		Items: func() []commands.ListItem {
			var items []commands.ListItem
			for _, s := range shells.Listed() {
				items = append(items, commands.ListItem{Key: s.ID, Title: s.Name, Checked: s.ID == a.shells.InUse()})
			}
			return items
		},
		Choose: a.Prefs.SetShell,
	}
}

// openWindow makes a window with no tabs, a little down and right of the window in
// front, and puts it in front.
func (a *App) openWindow() engine.WindowID {
	near := a.Tabs.Front()
	a.lastWindow++
	w := a.lastWindow
	a.Window.Open(w, near)
	a.Tabs.AddWindow(w)
	return w
}

// NewWindow opens a window with one tab, in the first workspace, and returns both: a new
// tab, or one loading u when it isn't "".
func (a *App) NewWindow(u string) (engine.WindowID, engine.TabID) {
	w := a.anotherWindow(a.WebApps.e)
	if u == "" {
		return w, a.Tabs.Create(w)
	}
	// The new window is in front, where OpenIn opens.
	return w, a.Tabs.OpenIn(u, true)
}

// NewWindowWith opens a window holding a tab moved out of its window, with no tab of its
// own, and returns it. A tab that is its window's only one has a window already: it stays,
// and that window is the one returned.
func (a *App) NewWindowWith(tab engine.TabID) engine.WindowID {
	if w := a.Tabs.WindowOf(tab); len(a.Tabs.AllIn(w)) == 1 {
		return w
	}
	w := a.openWindow()
	a.Tabs.Move(tab, w, 0)
	return w
}

// Stop flushes what's pending and says the run ended cleanly. Call it on the way out.
func (a *App) Stop() {
	timeline.Infof("app: stopping; the windows and tabs are kept in %s", filepath.Join(a.dir, "session.json"))
	later.Stop()
	if a.onStop != nil {
		a.onStop()
	}
	a.Update.Close()
	a.Sync.Stop()
	a.Blocking.Stop()
	a.Translate.Stop()
	a.Store.Close()
	a.Session.Close()
	a.Prefs.Close()
	a.Crash.Stop()
	// No one saw the notice of the run before: the next start has it to show.
	if a.unopened {
		a.Crash.PutBack()
	}
	a.stopHTTP3()
}

func (a *App) ShellMessage(w engine.WindowID, msg []byte) { a.Shell.Handle(w, msg) }

func (a *App) NavigationStarting(tab engine.TabID, nav int64, url string) engine.Navigation {
	return a.Tabs.HandleNavigationStarting(tab, nav, url)
}

// FrameStarting refuses a frame that goes to a dangerous site (tabs/notice.go).
func (a *App) FrameStarting(tab engine.TabID, page, url string) string {
	return a.Tabs.HandleFrameStarting(tab, page, url)
}

// AppLink is a page's link that isn't the web's, pressed: one of the app's own, which
// OpenAppLink takes in the tab's window, or another app's, which goes to that app
// (openOutside). A tab no window holds is gone.
func (a *App) AppLink(tab engine.TabID, url string) {
	w := a.Tabs.WindowOf(tab)
	switch {
	case w == 0:
	case isAppLink(url):
		a.OpenAppLink(w, url)
	default:
		a.openOutside(tab, url)
	}
}

func (a *App) NavigationFinished(tab engine.TabID, nav int64, url string) {
	a.Tabs.HandleNavigationFinished(tab, nav, url)
}

func (a *App) NavigationFailed(tab engine.TabID, nav int64, url string, why engine.Failure, code string, d engine.LoadDetail) {
	why, code = a.tunnelFailure(url, why, code)
	a.keepFailure(tab, url, why, code, d)
	a.Tabs.HandleNavigationFailed(tab, nav, url, why, code)
}

// HistoryListed gives the tab's window's shell the history it asked for with
// listHistory: the entries, oldest first, and the one shown.
func (a *App) HistoryListed(tab engine.TabID, entries []engine.HistoryEntry, current int) {
	if w := a.Tabs.WindowOf(tab); w != 0 {
		a.Shell.SendTo(w, map[string]any{"t": "history", "tab": tab, "entries": entries, "current": current})
	}
}

func (a *App) NetLogFinished(path string) { a.reportPages.netLogFinished(path) }

func (a *App) HistoryChanged(tab engine.TabID, canGoBack, canGoForward bool) {
	a.Tabs.HandleHistoryChanged(tab, canGoBack, canGoForward)
}

func (a *App) TitleChanged(tab engine.TabID, title string) { a.Tabs.HandleTitleChanged(tab, title) }

func (a *App) LoadingChanged(tab engine.TabID, loading bool) {
	a.Tabs.HandleLoadingChanged(tab, loading)
}

func (a *App) ContextMenu(tab engine.TabID, m engine.ContextMenu) {
	a.menus.show(tab, m)
}

// ImageSaved is for whichever asked: each knows its own paths.
func (a *App) ImageSaved(path string, ok bool) {
	a.menus.imageSaved(path, ok)
	a.WebApps.imageSaved(path, ok)
}

// Fetched is how a fetch of the engine's ended, for whoever asked.
func (a *App) Fetched(f engine.Fetched) { a.Fetches.Fetched(f) }

func (a *App) ScrollDirectionChanged(tab engine.TabID, down bool) {
	a.Shell.ScrollDirectionChanged(tab, down)
}

func (a *App) LoadProgressChanged(tab engine.TabID, progress float64) {
	a.Tabs.HandleLoadProgressChanged(tab, progress)
}

func (a *App) PageCrashed(tab engine.TabID)              { a.Tabs.HandlePageCrashed(tab) }
func (a *App) MemoryRead(m engine.Memory)                { a.tasks.heard(m) }
func (a *App) TabSound(tab engine.TabID, s engine.Sound) { a.Tabs.HandleSound(tab, s) }
func (a *App) DesktopSite(tab engine.TabID, on bool)     { a.Tabs.HandleDesktopSite(tab, on) }

func (a *App) CertificateError(tab engine.TabID, e engine.CertificateError) bool {
	return a.Tabs.HandleCertificateError(tab, e)
}

func (a *App) ConnectionChanged(tab engine.TabID, c engine.Connection) {
	a.Tabs.HandleConnectionChanged(tab, c)
}

func (a *App) FaviconChanged(tab engine.TabID, dataURL string) {
	a.Tabs.HandleFaviconChanged(tab, dataURL)
	if t, _ := a.Tabs.Get(tab); t.Pin != "" && t.Error == "" {
		address, _ := a.Tabs.Shown(tab)
		a.Pins.Iconed(t.Pin, address, dataURL, false)
	}
}

func (a *App) TabOpened(opener, tab engine.TabID, url, workspace string, foreground, newWindow, tapped bool) {
	// A tab nothing opened goes in the window in front, which a new one is.
	if newWindow {
		a.anotherWindow(a.WebApps.e)
	}
	var near string
	if o, ok := a.Tabs.Get(opener); ok {
		near = o.Workspace
	}
	a.Tabs.HandleTabOpened(opener, tab, url, a.Workspaces.In(workspace, near), foreground, tapped)
}

func (a *App) TabFocused(tab engine.TabID) { a.Tabs.HandleTabFocused(tab) }

func (a *App) CloseRequested(tab engine.TabID) { a.Tabs.HandleCloseRequested(tab) }

// ActivateRequested shows a tab in its window, and brings the window to the front.
func (a *App) ActivateRequested(tab engine.TabID) {
	a.Tabs.Activate(tab)
	a.Window.Request(a.Tabs.WindowOf(tab), engine.WindowFront)
}

// Handover is the request of a copy started on this profile while this one runs, and the
// links and files the system hands the app: the window used last comes to the front, and each
// URL opens in a new tab there, but a project-b: link, which OpenAppLink takes.
func (a *App) Handover(urls []string) {
	timeline.Infof("a copy started on this profile handed over %d URLs", len(urls))
	if a.noWindow() {
		return
	}
	w := a.Tabs.Front()
	// A copy started for nothing in particular, and what another app hands over, want the
	// browser, not the app's window that may be in front.
	if a.inApp() {
		w = a.browserWindow(a.WebApps.e, true)
		if len(urls) == 0 && a.Tabs.ActiveIn(w) == 0 {
			a.Tabs.Create(w)
		}
	}
	a.Window.Request(w, engine.WindowFront)
	var pages []string
	for _, u := range urls {
		if isAppLink(u) {
			a.OpenAppLink(w, u)
		} else {
			pages = append(pages, u)
		}
	}
	a.Tabs.FromApp(func() { a.Tabs.Open(pages...) })
}

// reopened is Project B opened from the Dock or Finder while it runs. The Mac brings its
// windows forward itself, the one used last in front, which may be an installed app's: they
// share the Dock icon. With only apps open the browser is wanted, as at a start. On Android its
// own icon was tapped, and an app's page gives way to the browser.
func (a *App) reopened() {
	if len(a.Tabs.BrowserWindows()) == 0 || shells.OnAndroid && a.inApp() {
		a.Handover(nil)
	}
}

// themeOf is the window's theme for a theme pref.
func themeOf(t string) engine.Theme {
	switch t {
	case prefs.ThemeLight:
		return engine.ThemeLight
	case prefs.ThemeDark:
		return engine.ThemeDark
	}
	return engine.ThemeSystem
}

// Key hands a key press to the commands manager, which decides what it runs.
func (a *App) Key(k engine.Key, phase engine.KeyPhase, in engine.Surface) bool {
	if a.noWindow() {
		return false
	}
	a.keyIn = in
	// Escape leaves a page's full screen before the page sees it.
	if phase == engine.KeyBeforePage && a.fulls.key(k) {
		return true
	}
	// The key press the window put on the timeline has reached us.
	timeline.End("input.key")
	return a.Commands.Key(k, phase)
}

func (a *App) ModsChanged(m engine.Mods) { a.Commands.ModsChanged(m) }

func (a *App) MenuChosen(action string) {
	if a.noWindow() {
		return
	}
	a.Commands.Run(action)
}

// noWindow says the last window has closed, which quits: the app is ending, and what still
// arrives on a later turn, a key, a menu's item, a link handed over or a download to open,
// has no window to act in and is left undone. So it is in a start for a push until Open, which
// what wants a window calls first.
func (a *App) noWindow() bool { return a.Tabs.Front() == 0 }

func (a *App) MenuList(name string) engine.Menu { return a.Commands.ListItems(name) }

func (a *App) OSBindings(byTitle map[string]engine.Key) { a.Commands.OSBindings(byTitle) }

// DocumentMessage is a document's page's.
func (a *App) DocumentMessage(tab engine.TabID, data []byte, binary bool, presses int64) {
	a.Documents.Message(tab, data, binary, presses)
}

// PageMessage hands a message from a page of ours to that page's manager.
func (a *App) PageMessage(tab engine.TabID, page engine.Page, msg []byte) {
	switch page {
	case "settings":
		a.Settings.Handle(tab, msg)
	case "history", "bookmarks", "downloads":
		a.pages.handle(tab, page, msg)
	case tasksPage:
		a.tasks.handle(tab, msg)
	case reportPage:
		a.reportPages.handle(tab, msg)
	case welcomePage:
		a.welcome.handle(tab, msg)
	default:
		timeline.Warnf("app: a message from %q, which isn't a page of ours", page)
	}
}

// PickerMessage is the picker's, which a copy with a profile never shows.
func (a *App) PickerMessage(engine.WindowID, []byte) {}

func (a *App) WindowChanged(w engine.WindowID, s engine.WindowState) {
	a.Window.HandleWindowChanged(w, s)
	a.fulls.windowChanged(w, s)
	a.shells.WindowChanged(s)
}

func (a *App) ShellCrashed(w engine.WindowID) {
	a.Window.HandleShellCrashed(w)
	a.Shell.HandleShellCrashed(w)
}

// WindowClosed forgets the window and closes its tabs. Closing the last window quits.
func (a *App) WindowClosed(w engine.WindowID) {
	a.windowClosing(w)
	a.leavings.windowGone(w)
	a.Shell.WindowClosed(w)
	a.Window.Close(w)
	a.Tabs.RemoveWindow(w)
	if len(a.Tabs.Windows()) == 0 {
		a.quit()
		return
	}
	a.refreshMenu()
}

// WindowFocused puts the window in front: commands and the menu follow it.
func (a *App) WindowFocused(w engine.WindowID) {
	a.Commands.WindowFocused()
	a.Tabs.Focus(w)
	a.refreshMenu()
	a.defaultBrowserChanged()
	if a.onWindowFocused != nil {
		a.onWindowFocused()
	}
}

func (a *App) ProcessCrashed(p engine.ProcessCrash) { a.Crash.ProcessCrashed(p) }

// DownloadTarget refuses a download from an address policy blocks; the list says where
// the rest go, through the Save panel when Settings' Ask where to save is on. One a tab of
// the window in front began is noted, so that window's shell hears it start.
// A page's download of a file the list already has waits while the person is asked.
// A dangerous site's is refused, and says so in the list (docs/blocking.md).
func (a *App) DownloadTarget(r engine.DownloadRequest) engine.DownloadTarget {
	if !a.Policy.IsAllowedURL(r.URL) {
		return engine.DownloadTarget{}
	}
	page, _ := a.Tabs.Shown(r.Tab)
	if r.Tab == 0 {
		page = a.Downloads.PageOfRow(r)
	}
	if via, why, bad := a.Tabs.DangerousFile(r.Tab, page, append(slices.Clone(r.Through), r.URL)...); bad {
		id := a.Downloads.Refuse(r, via, why)
		if w := a.Tabs.WindowOf(r.Tab); w != 0 && w == a.Tabs.Front() {
			a.Shell.SendTo(w, map[string]any{"t": "downloadStarted", "id": id})
		}
		return engine.DownloadTarget{}
	}
	// One the engine resumes goes on in its own file: it repeats nothing.
	if path, ok := a.Downloads.Resuming(r); ok {
		return engine.DownloadTarget{Path: path}
	}
	// Its site has its six running: the engine is told no, and it waits in the list.
	if a.Downloads.Queue(r) {
		return engine.DownloadTarget{}
	}
	if a.holdRepeat(r) {
		return engine.DownloadTarget{Hold: true}
	}
	return a.downloadTarget(r)
}

// downloadTarget is where a download goes, now or once the person has said to download it
// again.
func (a *App) downloadTarget(r engine.DownloadRequest) engine.DownloadTarget {
	a.sleepers.saves(r.Tab)
	t := a.Downloads.Target(r)
	// A stream's playlist is the app's to read, wherever its MP4 goes: no panel asks of it.
	t.Prompt = !a.Downloads.IsStream(r.ID) && (t.Prompt || t.Path != "" && a.Prefs.All().AskWhereToSave)
	if w := a.Tabs.WindowOf(r.Tab); t.Path != "" && w != 0 && w == a.Tabs.Front() {
		a.startedIn[r.ID] = w
	}
	return t
}

// DownloadUpdated takes a download's news. The first news of one begun in the window in
// front tells that window's shell, after the list that has it, with downloadStarted, so a
// shell can show the download begin (Standard opens its Downloads panel).
func (a *App) DownloadUpdated(d engine.Download) {
	id := a.Downloads.Updated(d)
	if w, ok := a.startedIn[d.ID]; ok {
		delete(a.startedIn, d.ID)
		timeline.Mark("download.started")
		a.Shell.SendTo(w, map[string]any{"t": "downloadStarted", "id": id})
	}
}
