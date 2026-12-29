// Command dev runs the real managers on the mock engine, with no Chromium. The browser
// tab is the OS window: the window page at / holds the shell, and a page for each tab its
// layout shows, a mock page or one of ours, in frames where the real window holds views
// (window.html). The shell and our pages, such as settings, are the real app's,
// unchanged; the server plays the engine's side of their channel (webui.js).
package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"projectb/translate"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/debkosh/project-b/browserdata"
	"github.com/debkosh/project-b/oskit/launcher"

	"projectb/app"
	"projectb/commands"
	"projectb/engine"
	"projectb/flags"
	"projectb/keys"
	"projectb/later"
	"projectb/mockengine"
	"projectb/mocksystem"
	"projectb/prefs"
	"projectb/profiles"
	"projectb/shells"
	"projectb/sites"
	"projectb/system"
	"projectb/tabs"
	"projectb/timeline"
)

//go:embed mock_page.html window.html webui.js
var pages embed.FS

// routes are what a build tag adds to the server for its tests.
var routes []func(mux *http.ServeMux, e *mockengine.Engine)

// rootOf is the root -root names, else the profile folder's: the mock's profile is a
// folder named outright, as --user-data-dir names one.
func rootOf(root, profile string) string {
	if root != "" {
		return root
	}
	return filepath.Dir(profile)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8765", "listen address; port 0 takes a free one, which the server prints")
	shellDir := flag.String("shell", "../shell/dist", "the built pages, one folder each")
	home, _ := os.UserHomeDir()
	profile := flag.String("profile", filepath.Join(home, ".project-b", "dev"), "profile directory")
	root := flag.String("root", "", "the folder of the profile list the Profiles menu reads; the profile's own folder's by default")
	id := flag.String("id", "", "the id -profile has in the list in -root, for a listed profile; none for a folder named outright")
	pick := flag.Bool("picker", false, "start as a copy that picks its profile from the list in -root, and becomes the one picked")
	block := flag.String("block", "", "comma-separated blocked hosts")
	browserHome := flag.String("browsers", "", "the home folder whose browsers Import finds, the user's by default")
	keychain := flag.String("keychain", "", "the secret the login keychain gives for any browser's passwords, in place of the Mac's keychain")
	keychainItems := flag.String("keychain-items", "", "with -keychain, the comma-separated names whose \"<name> Safe Storage\" items the keychain lists, none by default")
	passwordStore := flag.Bool("password-store", false, "let an import bring passwords into the profile's saved logins: off unless asked, as the tests' made-up browsers have passwords, and bringing them without -keychain would ask the Mac's own keychain")
	platform := flag.String("platform", "", "the platform the keys and the pages are written for, mac, windows, linux or android; this one's by default")
	skipWelcome := flag.Bool("skip-welcome", false, "a start that would open the welcome notes it finished instead, as its Skip setup does")
	// The updater runs for real against a manifest when given a version to be, the bundle
	// it is "installed" as, and the manifest. Without a version it stays off, as it does
	// for a binary running from a build directory. The mock has no signing key, so it
	// checks only the version the bundle says it is.
	version := flag.String("version", "", "the version this build is")
	releases := flag.String("releases", "", "the release manifest URL or path")
	appPath := flag.String("app", "", "the installed bundle to replace on relaunch")
	// A test can add flags of its own, in registry.json's form, to see every type drawn.
	moreFlags := flag.String("flags", "", "a file of flags to add to the registry's")
	use := flag.String("use", "", "the shell the profile has chosen, by its id, as if the settings page had chosen it before this start")
	// A sync server of its own, for the tests of Settings' Sync, which sync trusts.
	withSyncServer := flag.Bool("sync-server", false, "run a sync server over https, which sync trusts, its store beside the profile; /mock/sync says its address")
	// A Linux desktop's keyring that gives no device key, as a locked or broken GNOME keyring,
	// for the tests of what the pages say then.
	keyringLocked := flag.Bool("keyring-locked", false, "the desktop's keyring gives no device key (keys.ErrKeyring), as a locked or broken one on Linux")
	flag.Parse()
	// The mock engine's app waits for nothing after a start, as the tests that drive it don't.
	later.Wait = 0
	// As on Android, the window's size picks the shell (docs/large-screens.md).
	shells.OnAndroid = *platform == "android"
	if *platform == "android" {
		commands.OS = "android" // So the menu has Android's own entries (commands.Node's Only).
	}
	var syncSrv *syncServer
	if *withSyncServer {
		syncSrv = startSyncServer(filepath.Join(filepath.Dir(*profile), "sync-server.db"))
	}
	if *use != "" && !shells.Has(*use) {
		log.Fatalf("-use: no shell %q in core/shells/registry.json", *use)
	}
	if *moreFlags != "" {
		b, err := os.ReadFile(*moreFlags)
		if err == nil {
			var rows []flags.Flag
			if rows, err = flags.Parse(b); err == nil {
				flags.All = append(flags.All, rows...)
			}
		}
		if err != nil {
			log.Fatalf("-flags: %v", err)
		}
	}

	// An Android build leaves its build flags' code out, so none is on there by default; a
	// test's flags.json still turns one on.
	if *platform == "android" {
		for i := range flags.All {
			if flags.All[i].Build {
				flags.All[i].Default = ""
			}
		}
	}

	// The shell is the profile's choice before the app starts, so the app starts as it does
	// for a profile that chose it.
	if *use != "" && !*pick {
		p := prefs.New(*profile)
		if shells.OnAndroid && shells.Phone(*use) {
			p.SetPhoneShell(*use)
		} else {
			p.SetShell(*use)
		}
		// Saves are written in the background; Close waits for this one, so the app reads it.
		p.Close()
	}
	e := mockengine.New()
	e.NoControls = *platform != "" && *platform != "mac"
	sys := mocksystem.New(e.Post)
	sites.LocationHere = *platform != "linux"
	// The OS keeps its own camera and microphone permission, allowing both until a test's
	// mediaOS fire refuses them.
	if *platform == "android" {
		sys.SetMediaOS("android")
	} else if *platform != "linux" {
		sys.SetMediaOS("macos")
	}
	if *platform == "linux" {
		sys.SetDesktop("gnome")          // The desktop the Linux pages' words are checked on.
		sys.SetDefaultBrowserStale(true) // As the Flatpak, it reads the default at start.
		sys.SetPersonCheck(false)        // Linux has no check of the person.
	}
	// The flags saved in the profile reach the engine at launch, as the real engine's
	// command line, so one turned on in settings takes effect on Relaunch, as it does there.
	e.SetSwitches(flags.New(*profile).Switches())
	list := profiles.New(rootOf(*root, *profile))
	// A listed profile's update state is the root's, as in the real app; the mock starts no
	// copies of itself, so a relaunch restarts this one alone.
	start := func(dir, id string) *app.App {
		updates := filepath.Join(dir, "updates")
		if id != "" {
			updates = filepath.Join(list.Root(), "update")
		}
		return app.Start(e, app.Config{
			ProfileDir:    dir,
			Profiles:      list,
			Profile:       id,
			BlockedHosts:  strings.Split(*block, ","),
			SkipWelcome:   *skipWelcome,
			Platform:      keymapOf(*platform),
			BrowserHome:   *browserHome,
			Keychain:      keychainOf(*keychain, *keychainItems),
			KeychainItems: keychainItemsOf(*keychain, *keychainItems),
			System:        sys,
			Update:        devUpdate(*version, *releases, updates, *appPath),
			CrashReports:  crashReports(home, *platform),
			DeviceKey:     lockedKeyring(*keyringLocked),
			// Japanese, German and French are on disk, Spanish can't download: Fake
			// translates (docs/translate.md).
			Translate: translate.Pretend(translateDir(list, dir, id), []string{"ja", "de", "fr"}, []string{"es"}),
			Languages: []string{"en"},
		})
	}
	// The app, or the picker in a picker copy, which opens a profile by naming it on
	// /mock/regions, as the mock starts no copies of itself.
	var a *app.App
	var p *app.Picker
	var opened atomic.Value
	opened.Store("")
	started := make(chan struct{})
	e.Post(func() {
		if *pick {
			p = app.StartPicker(e, list, func(id string) { opened.Store(id) })
			e.SetListener(p)
		} else {
			a = start(*profile, *id)
			mockDangerous(a)
			if !*passwordStore {
				a.UsePasswordStore(nil)
			}
			e.SetListener(a)
		}
		close(started)
	})
	go e.Run()
	<-started

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		done := make(chan struct{})
		e.Post(func() {
			if a != nil {
				a.Stop()
			}
			close(done)
		})
		<-done
		os.Exit(0)
	}()

	// Each window is an OS window page of its own, at /?window=<id>, window 1 at plain /.
	// It passes its id on to every page and feed it holds, and every route below takes it
	// the same way, 1 when it names none.
	mux := http.NewServeMux()
	// The OS window, at / and at a path npm run dev's server sends on to this one.
	mux.HandleFunc("GET /{$}", serve("window.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /mock/window", serve("window.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /mock/webui.js", serve("webui.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("POST /mock/window/size", func(w http.ResponseWriter, r *http.Request) {
		width, err1 := strconv.ParseFloat(r.FormValue("w"), 64)
		height, err2 := strconv.ParseFloat(r.FormValue("h"), 64)
		if err1 != nil || err2 != nil {
			http.Error(w, "w and h are numbers", http.StatusBadRequest)
			return
		}
		e.Resize(windowOf(r), width, height)
	})
	sends := sendOrder{post: e.Post, next: map[string]int{}, held: map[string]map[int]func(){}}
	// When a page's own clock started, its performance.timeOrigin in ms of wall time, which
	// the real engine gives the timeline as the page's document starts.
	mux.HandleFunc("POST /mock/origin", func(w http.ResponseWriter, r *http.Request) {
		ms, err := strconv.ParseFloat(r.FormValue("t"), 64)
		if err != nil {
			http.Error(w, "t is a number", http.StatusBadRequest)
			return
		}
		page := r.FormValue("page")
		sends.run(r, func() { timeline.PageOrigin(page, timeline.FromWall(time.UnixMicro(int64(ms*1000)))) })
	})
	// Each shell, at /shell/<id>/, as the real app has it at chrome://shell/<id>/.
	mux.HandleFunc("GET /shell/{id}/", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		http.StripPrefix("/shell/"+id+"/", webUI(filepath.Join(*shellDir, "shell", id))).ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /shell/events", func(w http.ResponseWriter, r *http.Request) { stream(w, r, &e.Feeds(windowOf(r)).Shell) })
	mux.HandleFunc("POST /shell/send", func(w http.ResponseWriter, r *http.Request) {
		msg, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		win := windowOf(r)
		sends.run(r, func() {
			// As in the real engine, a page whose window closed speaks to no one, and only
			// a window's own page is its shell.
			if e.Open(win) && e.PageOf(win).Shell() != "" {
				a.ShellMessage(win, msg)
			}
		})
	})
	// The picker page, in a picker copy: what the engine sends a window's page reaches it.
	mux.Handle("GET /picker/", http.StripPrefix("/picker/", webUI(filepath.Join(*shellDir, "picker"))))
	mux.HandleFunc("GET /picker/events", func(w http.ResponseWriter, r *http.Request) { stream(w, r, &e.Feeds(windowOf(r)).Shell) })
	mux.HandleFunc("POST /picker/send", func(w http.ResponseWriter, r *http.Request) {
		msg, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		win := windowOf(r)
		sends.run(r, func() {
			if e.Open(win) && e.PageOf(win) == engine.PagePicker {
				p.PickerMessage(win, msg)
			}
		})
	})
	// Our pages in tabs, each an app of its own as in the real app: its channel is the
	// tab's, /<page>/?tab=<id>.
	for _, page := range tabs.Pages {
		mux.Handle("GET /"+page+"/", http.StripPrefix("/"+page+"/", webUI(filepath.Join(*shellDir, page))))
		mux.HandleFunc("GET /"+page+"/events", func(w http.ResponseWriter, r *http.Request) { stream(w, r, e.PageFeed(tabOf(r))) })
		mux.HandleFunc("POST /"+page+"/send", func(w http.ResponseWriter, r *http.Request) {
			msg, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			tab := tabOf(r)
			sends.run(r, func() {
				// As in the real engine, only a tab of ours speaks on its page's channel.
				if e.Internal(tab) {
					a.PageMessage(tab, engine.Page(page), msg)
				}
			})
		})
	}
	// A tab's picture, as the engine serves chrome://thumb/<tab> to our pages; the query, its
	// revision, is ignored.
	mux.HandleFunc("GET /mock/thumb/{tab}", func(w http.ResponseWriter, r *http.Request) {
		tab, _ := strconv.ParseInt(r.PathValue("tab"), 10, 64)
		b, ok := e.ThumbnailImage(engine.TabID(tab))
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(b)
	})
	mux.HandleFunc("GET /mock/page", serve("mock_page.html", "text/html; charset=utf-8"))
	// Each mock page is one slot of its window's, ?slot=<n>, and hears its slot's state, the
	// last one first.
	mux.HandleFunc("GET /mock/events", func(w http.ResponseWriter, r *http.Request) {
		win := windowOf(r)
		slot, _ := strconv.Atoi(r.URL.Query().Get("slot"))
		// The page asks from another host's address (mock_page.html).
		w.Header().Set("Access-Control-Allow-Origin", "*")
		stream(w, r, &e.Feeds(win).Page, func() []byte { return e.PageState(win, slot) })
	})
	// What the window page holds and how it hit-tests: the state now, then each change.
	mux.HandleFunc("GET /mock/window/events", func(w http.ResponseWriter, r *http.Request) {
		win := windowOf(r)
		stream(w, r, &e.Feeds(win).Window, func() []byte { return e.WindowState(win) })
	})
	// What a page or the user does: kind, its value, and the tab whose page it is in, or
	// none for the first one the window shows.
	mux.HandleFunc("POST /mock/fire", func(w http.ResponseWriter, r *http.Request) {
		tab, _ := strconv.ParseInt(r.FormValue("tab"), 10, 64)
		// The OS's check of the person, which the mock system plays: how every check ends
		// from now on (verified, denied or noScreenLock), hold to make checks wait as the
		// OS's sheet does, and answer with a verdict after it to end the oldest waiting.
		// The device has a QR scanner, a phone's, which reads the value given, or which the
		// person leaves when none is. Before the settings page opens, as its snapshot says
		// whether there is one.
		if r.FormValue("kind") == "scanner" {
			sys.SetScanner(r.FormValue("value"))
			return
		}
		// The text copied, for Paste and go, here or in another app; none for an empty clipboard.
		if kind := r.FormValue("kind"); kind == "clipboard" || kind == "clipboardTheirs" {
			sys.SetCopiedText(r.FormValue("value"), kind == "clipboardTheirs")
			return
		}
		// A press on what the open scanner says of the code it read, main or other; and how
		// the OS answers about Bluetooth: on, refused or off.
		if r.FormValue("kind") == "scanPress" {
			sys.PressScan(r.FormValue("value") == "other")
			return
		}
		if r.FormValue("kind") == "bluetooth" {
			sys.SetBluetooth(map[string]system.Bluetooth{"refused": system.BluetoothRefused, "off": system.BluetoothOff, "none": system.BluetoothNone}[r.FormValue("value")])
			return
		}
		// Whether the app can see a security key: none for no, as in the Flatpak.
		if r.FormValue("kind") == "securityKey" {
			sys.SetSecurityKey(r.FormValue("value") != "none")
			return
		}
		if r.FormValue("kind") == "personCheck" {
			verdicts := map[string]system.Verdict{"verified": system.Verified, "denied": system.Denied, "noScreenLock": system.NoScreenLock}
			switch what, verdict, _ := strings.Cut(r.FormValue("value"), " "); what {
			case "hold":
				sys.HoldChecks(true)
			case "answer":
				sys.HoldChecks(false)
				sys.AnswerCheck(verdicts[verdict])
			default:
				sys.SetVerdict(verdicts[what])
			}
			return
		}
		// A tap on an icon of the Home screen: an installed site's by its id, or with none the
		// app's own.
		if r.FormValue("kind") == "icon" {
			if id := r.FormValue("value"); id != "" {
				e.Post(func() { sys.Launchers.Open(id) })
			} else {
				sys.Reopen()
			}
			return
		}
		// What becomes of the next installed sites' icons: "added", "turnedDown" or "refused", as
		// a Linux desktop answers (oskit/launcher).
		if r.FormValue("kind") == "iconAnswer" {
			sys.Launchers.SetAnswer(map[string]launcher.Answer{"turnedDown": launcher.TurnedDown, "refused": launcher.Refused}[r.FormValue("value")])
			return
		}
		// The OS's own camera, microphone and notifications permission, which the mock system plays: "refuse"
		// and the kinds it refuses ("refuse camera", "refuse" for none), "return", the app back
		// in front as after the OS's settings, and "unasked", its notifications not asked for
		// yet, as on a new phone.
		if r.FormValue("kind") == "mediaOS" {
			what, rest, _ := strings.Cut(r.FormValue("value"), " ")
			switch what {
			case "refuse":
				sys.SetMediaRefused(strings.Fields(rest)...)
			case "off": // For every app: "off geolocation".
				sys.SetMediaOff(rest)
			case "return":
				sys.Return()
			case "unasked":
				sys.NotificationsUnasked()
			}
			return
		}
		// A bookmark sync can't send, as it is over what one item may hold: "add" makes it,
		// "remove" takes it away again. For the row sync sets aside (docs/sync.md).
		if r.FormValue("kind") == "bigBookmark" {
			big := "https://example.com/" + strings.Repeat("x", 2<<20)
			gone := r.FormValue("value") == "remove"
			e.Post(func() {
				if a == nil {
					return
				}
				if gone {
					a.Bookmarks.RemoveURL(big)
				} else {
					a.Bookmarks.Add("Too big to send", big)
				}
			})
			return
		}
		// Saved logins, as an import brings them: a JSON list of {Origin, Username, Password}.
		if r.FormValue("kind") == "logins" {
			var logins []browserdata.Login
			if err := json.Unmarshal([]byte(r.FormValue("value")), &logins); err != nil || a == nil {
				http.Error(w, "logins: a JSON list of {Origin, Username, Password}", http.StatusBadRequest)
				return
			}
			a.Passwords.Import(logins)
			return
		}
		// A frame's page script telling Go something, as an engine would carry it: a JSON
		// {world, frame: {frame, document, origin, top, crossOrigin, opaque, secure, x, y},
		// kind, payload}, for the tab named or the window's active one. world is
		// engine.PageForms, the form script's, when left out.
		if r.FormValue("kind") == "form" {
			var m struct {
				Frame struct {
					Frame, Document, Origin          string
					Top, CrossOrigin, Opaque, Secure bool
					X, Y                             float64
				} `json:"frame"`
				World   int             `json:"world"`
				Kind    string          `json:"kind"`
				Payload json.RawMessage `json:"payload"`
			}
			if err := json.Unmarshal([]byte(r.FormValue("value")), &m); err != nil {
				http.Error(w, "form: a JSON {world, frame, kind, payload}", http.StatusBadRequest)
				return
			}
			win := windowOf(r)
			e.Post(func() {
				id := engine.TabID(tab)
				if id == 0 && a != nil {
					id = a.Tabs.ActiveIn(win)
				}
				f := m.Frame
				e.PageScriptMessage(m.World, engine.FormFrame{Tab: id, Frame: f.Frame, Document: f.Document, Origin: f.Origin, Top: f.Top, CrossOrigin: f.CrossOrigin, Opaque: f.Opaque, Secure: f.Secure, X: f.X, Y: f.Y}, m.Kind, string(m.Payload))
			})
			return
		}
		e.Fire(windowOf(r), engine.TabID(tab), r.FormValue("kind"), r.FormValue("value"))
	})
	mux.HandleFunc("GET /mock/regions", func(w http.ResponseWriter, r *http.Request) {
		win := windowOf(r)
		l := e.Layout(win)
		shell, drag := []engine.Rect{}, []engine.Rect{}
		for _, g := range l.Regions {
			if g.Area == engine.AreaDrag {
				drag = append(drag, g.Rect)
			} else {
				shell = append(shell, g.Rect)
			}
		}
		// Go's own state of the window: its tabs in order, the active one, and its settings
		// tab, 0 for none, and the settings tab made ahead, out of sight, as a phone's menu opens;
		// and its Report tab, 0 for none.
		goTabs, active, settings, prepared, report := []tabs.Tab{}, engine.TabID(0), engine.TabID(0), engine.TabID(0), engine.TabID(0)
		done := make(chan struct{})
		e.Post(func() {
			if a != nil && e.Open(win) {
				goTabs, active = a.Tabs.AllIn(win), a.Tabs.ActiveIn(win)
				settings = firstOf(goTabs, "settings")
				prepared = a.Tabs.Prepared(win, "settings")
				report = firstOf(goTabs, "report")
			}
			close(done)
		})
		<-done
		out := map[string]any{"tabs": goTabs, "active": active, "settings": settings, "prepared": prepared, "report": report, "regions": shell, "drag": drag, "bounds": mockengine.Page(l), "visible": append([]engine.VisibleTab{}, l.Tabs...), "closed": e.Closed(win), "quit": e.Quit(), "windows": e.Windows(), "hidden": e.Hidden(win), "windowColor": l.FrameColor, "shownColor": e.ShownColor(), "frameWidth": l.FrameWidth, "footColor": l.FootColor, "page": e.PageOf(win), "shell": e.PageOf(win).Shell(), "focused": e.Focused(), "focusWaiting": e.FocusWaiting(win), "leftApp": e.Left(), "dock": sys.DockColor(), "dockBadge": sys.DockBadge(), "opened": opened.Load(), "menu": e.Menu(), "edits": e.Edits(), "permissions": e.PermissionAnswers(), "notifications": sys.Notifications(), "notificationsAllowed": sys.NotificationsAllowed(), "clipboard": e.Clipboard(), "secretCopied": sys.Secret(), "scanPanel": sys.ScanPanel(), "openedFiles": sys.Opened(), "shown": sys.Shown(), "dialogAnswers": e.DialogAnswers(), "passkeyAnswers": e.PasskeyAnswers(), "dateSettings": sys.DateSettingsOpened(), "personChecks": sys.Checks(), "personChecksCancelled": sys.CancelledChecks(), "window": e.Reported(win), "shared": e.Shared(), "deleted": e.Deleted(), "sharedText": e.SharedText(), "copiedImage": e.CopiedImage(), "savedImages": e.SavedImages(), "published": e.Published(), "findsStopped": e.FindsStopped()}
		// What Go sent to page scripts: each {world, tab, frame, document, kind, payload}.
		sent := []map[string]any{}
		for _, s := range e.PagesSent() {
			sent = append(sent, map[string]any{"world": s.World, "tab": s.To.Tab, "frame": s.To.Frame, "document": s.To.Document, "kind": s.Kind, "payload": json.RawMessage(s.Payload)})
		}
		out["formsSent"] = sent
		if q := r.URL.Query(); q.Has("x") {
			x, _ := strconv.ParseFloat(q.Get("x"), 64)
			y, _ := strconv.ParseFloat(q.Get("y"), 64)
			out["hit"] = mockengine.AreaNames[l.At(x, y)]
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
	// A link another app sends, url, as the Mac and Android hand one over.
	mux.HandleFunc("POST /mock/open", func(w http.ResponseWriter, r *http.Request) {
		u := r.FormValue("url")
		e.Post(func() {
			if a != nil {
				a.Handover([]string{u})
			}
		})
	})
	if syncSrv != nil {
		mux.HandleFunc("/mock/sync", syncSrv.control)
	}
	osRoutes(mux, e, func() *app.App { return a })
	for _, add := range routes {
		add(mux, e)
	}

	// The address it got, which a test that asked for port 0 reads from this line.
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("mock engine on http://%s", l.Addr())
	log.Fatal(http.Serve(l, mux))
}

// serve answers with one of the server's own pages.
func serve(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, _ := pages.ReadFile(name)
		w.Header().Set("Content-Type", contentType)
		w.Write(b)
	}
}

// pageCSP is the policy the engine serves our pages with (engine/browser/shell_page.cc,
// GetContentSecurityPolicy), so a page that breaks it breaks here too, and connect-src
// for the mock's own way to Go, which the engine's pages don't have. The tabs' pictures,
// chrome://thumb in the engine's shell policy, are this server's own here.
const pageCSP = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"font-src 'self'; require-trusted-types-for 'script'; trusted-types vue svelte-trusted-html; connect-src 'self'"

// webUI serves one of our pages' folders as the real app's WebUI does, with what the
// engine gives the page, chrome.send and the call back, in its index.html before the
// page's own scripts, and with the engine's policy.
func webUI(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "" && r.URL.Path != "index.html" {
			files.ServeHTTP(w, r)
			return
		}
		b, err := os.ReadFile(filepath.Join(dir, "index.html"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		b = bytes.Replace(b, []byte("</head>"), []byte("<script src=\"/mock/webui.js\"></script>\n</head>"), 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", pageCSP)
		w.Write(b)
	})
}

// tabOf is the tab a request for one of our pages is for: its tab parameter.
func tabOf(r *http.Request) engine.TabID {
	tab, _ := strconv.ParseInt(r.URL.Query().Get("tab"), 10, 64)
	return engine.TabID(tab)
}

// windowOf is the window a request is for: its window parameter, or 1.
func windowOf(r *http.Request) engine.WindowID {
	if w, err := strconv.ParseInt(r.URL.Query().Get("window"), 10, 64); err == nil {
		return engine.WindowID(w)
	}
	return 1
}

// stream sends a feed to the browser as server-sent events, after now's message if it is
// given and there is one: it is read once subscribed, so no change falls between it and
// the feed.
func stream(w http.ResponseWriter, r *http.Request, f *mockengine.Feed, now ...func() []byte) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no streaming", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	msgs, stop := f.Subscribe()
	defer stop()
	fmt.Fprint(w, ": connected\n\n")
	for _, msg := range now {
		if b := msg(); b != nil {
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
	}
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case m := <-msgs:
			fmt.Fprintf(w, "data: %s\n\n", m)
			flusher.Flush()
		}
	}
}

// keymapOf is the keymap a platform follows: Android follows Linux's, as on a phone, where
// Go names the platform by its keymap (commands.OS); the shells still hear Android.
func keymapOf(platform string) string {
	if platform == "android" {
		return "linux"
	}
	return platform
}

// crashReports is the folder macOS writes its crash reports to, or "" for -platform linux,
// which keeps none, as the app on Linux has.
func crashReports(home, platform string) string {
	if platform == "linux" {
		return ""
	}
	return filepath.Join(home, "Library/Logs/DiagnosticReports")
}

// lockedKeyring is -keyring-locked's device key, which never gives one; nil, a folder's own
// key, otherwise.
func lockedKeyring(locked bool) keys.Device {
	if !locked {
		return nil
	}
	return func(bool) ([]byte, error) { return nil, keys.ErrKeyring }
}

// mockDangerous makes the hosts the test lists name dangerous sites
// (tools/lists/test-malware.txt, test-phishing.txt), as the lists manager would once it had
// them: the mock downloads no lists. They are refused while Warn before dangerous sites is
// on, so the shells' tests see the unsafe notice and Dangerous in the address field.
func mockDangerous(a *app.App) {
	lists := map[string]tabs.Danger{
		"malware.blocking.test":  {Kind: "malware", List: "Project B test: malware"},
		"phishing.blocking.test": {Kind: "phishing", List: "Project B test: phishing"},
		// A name in its own letters, münchen, and a lookalike, exаmple with a Cyrillic а, for the
		// notice's name as the engine gives it (docs/ux-guide.md, "Site names").
		"xn--mnchen-3ya.blocking.test": {Kind: "phishing", List: "Project B test: phishing"},
		"xn--exmple-4nf.blocking.test": {Kind: "phishing", List: "Project B test: phishing"},
	}
	a.Tabs.SetDanger(func(u string) (tabs.Danger, bool) {
		p, err := url.Parse(u)
		if err != nil || !a.Prefs.All().WarnDangerous {
			return tabs.Danger{}, false
		}
		d, ok := lists[p.Hostname()]
		return d, ok
	})
}

// sendOrder runs a page's sends in the order the page made them. webui.js makes them one at
// a time, and on its pagehide the one on its way and those still waiting all at once, as the
// engine takes a send before chrome.send returns and a reload loses none; those may arrive in
// any order, so each names its load of the page and its place in line (load and n), and runs
// on the engine's loop after the ones before it, once: the one on its way may come twice. A
// request without them, a test's own, runs as it comes.
type sendOrder struct {
	post func(func())
	next map[string]int
	held map[string]map[int]func()
}

func (o *sendOrder) run(r *http.Request, f func()) {
	load := r.URL.Query().Get("load")
	n, err := strconv.Atoi(r.URL.Query().Get("n"))
	if load == "" || err != nil {
		o.post(f)
		return
	}
	o.post(func() {
		if o.held[load] == nil {
			o.held[load] = map[int]func(){}
		}
		if _, twice := o.held[load][n]; twice || n < o.next[load] {
			return
		}
		o.held[load][n] = f
		for {
			g, ok := o.held[load][o.next[load]]
			if !ok {
				break
			}
			delete(o.held[load], o.next[load])
			o.next[load]++
			g()
		}
	})
}

// translateDir is where the app keeps translation's models, as core/app has it.
func translateDir(list *profiles.Manager, dir, id string) string {
	if id != "" {
		return filepath.Join(list.Root(), "translate")
	}
	return filepath.Join(dir, "translate")
}

// firstOf is the first tab of one of our pages in list, in any workspace, or 0.
func firstOf(list []tabs.Tab, page string) engine.TabID {
	for _, t := range list {
		if t.Page == page {
			return t.ID
		}
	}
	return 0
}
