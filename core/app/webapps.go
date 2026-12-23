package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"os"
	"strconv"
	"strings"

	"github.com/debkosh/project-b/oskit/launcher"

	"projectb/engine"
	"projectb/settings"
	"projectb/shell"
	"projectb/shells"
	"projectb/sites"
	"projectb/tabs"
	"projectb/timeline"
	"projectb/webapps"
)

// Sites installed as apps (docs/web-apps.md): what the page each tab shows offers, the
// question before one is installed, with its icon fetched as the page would, and what an
// app's window is told and asks.

// webApps is the installed sites beside what the open pages offer.
type webApps struct {
	*webapps.Manager
	a *App
	e engine.Engine
	// manifests are the manifests of the pages the tabs show, those that name one.
	manifests map[engine.TabID]engine.Manifest
	// asking is the question each window shows before an app is installed.
	asking map[engine.WindowID]*installQuestion
	// fetching are the questions whose icons are on their way, by where each is saved, and
	// fetched counts them, so no two share a file.
	fetching map[string]*installQuestion
	fetched  int
	// own is the address each app's page last had of its own, which closing the bar of another
	// site goes back to.
	own map[engine.TabID]string
	// badges are the counts the apps' sites set on their icons, by app: -1 for a badge with
	// no number, none for no badge. They last while Project B runs.
	badges map[string]int64
}

// installQuestion is the question a window's shell shows before a tab's page is installed.
type installQuestion struct {
	Tab       engine.TabID `json:"tab"`
	Name      string       `json:"name"`
	Site      string       `json:"site"`
	Workspace string       `json:"workspace"`
	// Icon is the app's icon, as an address the shell can draw, "" until it has come. Drawn
	// says it can't: the shell draws one, the name's first letter on Theme, the site's colour,
	// "" for none, and sends it with the answer.
	Icon  string `json:"icon"`
	Drawn bool   `json:"drawn"`
	Theme string `json:"theme"`
	// Refused says the desktop couldn't add it: the question is now a word of that, to close.
	Refused bool `json:"refused"`

	window   engine.WindowID
	manifest engine.Manifest
	path     string
}

func (a *App) startWebApps(e engine.Engine, dir string) {
	w := &webApps{Manager: webapps.New(dir), a: a, e: e, manifests: map[engine.TabID]engine.Manifest{}, asking: map[engine.WindowID]*installQuestion{}, fetching: map[string]*installQuestion{}, badges: map[string]int64{}, own: map[engine.TabID]string{}}
	a.WebApps = w
	a.Tabs.OnClosed(func(t tabs.Tab) {
		delete(w.manifests, t.ID)
		delete(w.own, t.ID)
		w.withdraw(t.ID)
	})
	w.OnChanged(a.refreshMenu)
}

// ManifestChanged keeps the manifest of the page a tab shows, or forgets its last page's. A
// question about the last page goes with it.
func (a *App) ManifestChanged(tab engine.TabID, m engine.Manifest) {
	a.WebApps.withdraw(tab)
	if _, ok := a.Tabs.Get(tab); !ok || m.ID == "" {
		delete(a.WebApps.manifests, tab)
	} else {
		a.WebApps.manifests[tab] = m
	}
	if tab == a.Tabs.ActiveID() {
		a.refreshMenu()
	}
}

// offer is the app the page a tab shows offers, and whether it offers one. installed is the
// app itself once the tab's workspace has it. Where the OS has no icon for an app yet, as on
// Linux, no page offers one.
func (w *webApps) offer(t tabs.Tab) (m engine.Manifest, installed *webapps.App, ok bool) {
	m, ok = w.manifests[t.ID]
	if !ok || !webapps.Installable(m) || !w.a.System.HasLaunchers() {
		return engine.Manifest{}, nil, false
	}
	if a, has := w.Installed(m.ID, t.Workspace); has {
		installed = &a
	}
	return m, installed, true
}

// offered is offer for the tab in front, in a browser window: an app's window doesn't offer
// what it is.
func (w *webApps) offered() (engine.Manifest, *webapps.App, bool) {
	if w.a.inApp() {
		return engine.Manifest{}, nil, false
	}
	return w.offer(w.a.Tabs.Active())
}

// label is what the menu item says: to install the app of the page in front, or open it.
func (w *webApps) label() string {
	m, installed, ok := w.offered()
	switch {
	case !ok:
		return "Install…"
	case installed != nil:
		return "Open " + installed.Name
	case shells.OnAndroid:
		return "Add to Home screen…"
	}
	return "Install " + webapps.NameOf(m) + "…"
}

// run is the menu item: it opens the app of the page in front, or asks the window's shell to
// show the question, whose icon follows once it is fetched.
func (w *webApps) run() {
	m, installed, ok := w.offered()
	if !ok {
		return
	}
	if installed != nil {
		w.a.OpenApp(installed.ID)
		return
	}
	win, t := w.a.Tabs.Front(), w.a.Tabs.Active()
	w.answer(win, false, "", "")
	w.fetched++
	q := &installQuestion{Tab: t.ID, Name: webapps.NameOf(m), Site: hostOfURL(m.Start), Workspace: t.Workspace, Theme: m.Theme, window: win, manifest: m, path: w.NewIconPath(strconv.Itoa(w.fetched))}
	w.asking[win], w.fetching[q.path] = q, q
	w.show(win)
	w.e.SaveImage(t.ID, webapps.IconOf(m), q.path, 0)
}

// show tells window win's shell its question, or that there is none now.
func (w *webApps) show(win engine.WindowID) {
	w.a.Shell.SendTo(win, map[string]any{"t": "installApp", "installApp": w.asking[win]})
}

// imageSaved gives the question whose icon was saved at path its icon, or has one drawn.
func (w *webApps) imageSaved(path string, ok bool) {
	q := w.fetching[path]
	if q == nil {
		return
	}
	delete(w.fetching, path)
	if w.asking[q.window] != q {
		// Answered before it came.
		os.Remove(path)
		return
	}
	if ok {
		q.Icon = pictureAt(path)
	}
	if q.Drawn = q.Icon == ""; q.Drawn {
		timeline.Warnf("webapps: no icon at %s, so %s has its letter for one", webapps.IconOf(q.manifest), q.Name)
	}
	w.show(q.window)
}

// pngAddress starts a PNG as an address.
const pngAddress = "data:image/png;base64,"

// pictureAt is the PNG at path as an address a page of ours can draw, or "" for none.
func pictureAt(path string) string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return ""
	}
	return pngAddress + base64.StdEncoding.EncodeToString(b)
}

// saveDrawn keeps the icon a shell drew, a PNG as a data address, at path, and says whether it
// is one.
func saveDrawn(path, icon string) bool {
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(icon, pngAddress))
	if err == nil {
		_, err = png.DecodeConfig(bytes.NewReader(b))
	}
	if err == nil {
		err = os.WriteFile(path, b, 0o600)
	}
	if err != nil {
		timeline.Errorf("webapps: the icon the shell drew: %v", err)
	}
	return err == nil
}

// answer ends window win's question: with install it makes the page an app called name, in
// its tab's workspace, and the tab becomes the app's window. drawn is the icon the shell drew,
// where the question asked for one.
func (w *webApps) answer(win engine.WindowID, install bool, name, drawn string) {
	q := w.asking[win]
	if q != nil && q.Refused {
		install = false
	}
	if q == nil || install && q.Icon == "" && !(q.Drawn && saveDrawn(q.path, drawn)) {
		return
	}
	delete(w.asking, win)
	w.show(win)
	if !install {
		os.Remove(q.path)
		return
	}
	// Another window may have installed it while this one asked.
	if app, has := w.Installed(q.manifest.ID, q.Workspace); has {
		os.Remove(q.path)
		w.a.OpenApp(app.ID)
		return
	}
	app := w.Make(q.manifest, q.Workspace, name, q.path)
	w.setLauncher(app, func(became launcher.Answer) { w.installed(q, app, became) })
}

// installed goes on once the OS has said what became of an app's icon. Only with its icon is the
// app installed, and the tab that asked, still on its page, becomes its window. One the desktop
// refused leaves nothing, and the window that asked says so.
func (w *webApps) installed(q *installQuestion, app webapps.App, became launcher.Answer) {
	_, has := w.Installed(app.ManifestID, app.Workspace)
	_, open := w.a.Tabs.Get(q.Tab)
	onPage := open && w.manifests[q.Tab].ID == app.ManifestID
	if became != launcher.Added || has {
		if became == launcher.Added {
			// Asked for twice, and added by the first.
			w.a.System.RemoveLauncher(app.ID)
		}
		w.Drop(app)
		// The tab may be in another window by now.
		if win := w.a.Tabs.WindowOf(q.Tab); became == launcher.Refused && onPage && w.asking[win] == nil {
			q.window, q.Refused = win, true
			w.asking[win] = q
			w.show(win)
		}
		return
	}
	w.Add(app)
	switch {
	case !onPage:
	case shells.OnAndroid:
		w.a.Tabs.MakeAppPage(q.Tab, app.ID)
	default:
		w.a.Tabs.MoveToApp(q.Tab, w.a.openAppWindow(app))
	}
}

// BadgeSet keeps the count a site set on its app's icon: the apps in its storage that the
// page, or the service worker, is of. A site that isn't installed has no icon to badge.
func (a *App) BadgeSet(b engine.Badge) {
	for _, app := range a.WebApps.List() {
		if a.Workspaces.StorageOf(app.Workspace) == b.Workspace && (b.Worker && app.Under(b.URL) || !b.Worker && app.Has(b.URL)) {
			a.WebApps.setBadge(app.ID, b.Count)
		}
	}
}

// setBadge sets an app's count: on its own icon, where the OS does that, and on the Mac's Dock
// icon, which has all the apps' together, as they have no icon of their own there while they run.
// A badge with no number shows there as a dot, when no other has one, and on an app's own icon
// not at all: no desktop has a mark for it.
func (w *webApps) setBadge(id string, count int64) {
	if count == 0 {
		delete(w.badges, id)
	} else {
		w.badges[id] = count
	}
	w.a.System.SetLauncherBadge(id, max(count, 0))
	var sum int64
	label := ""
	for _, n := range w.badges {
		label = "•"
		// Past 99 the sum no longer shows, so a count of any size can't overflow it.
		sum += min(max(n, 0), 100)
	}
	switch {
	case sum > 99:
		label = "99+"
	case sum > 0:
		label = strconv.FormatInt(sum, 10)
	}
	w.a.System.SetDockBadge(label)
}

// setLauncher gives an app its icon among the OS's own apps, or changes it: it starts Project B
// on this profile with the app's id.
func (w *webApps) setLauncher(app webapps.App, answered func(launcher.Answer)) {
	args := []string{"--user-data-dir=" + w.a.dir}
	if w.a.profile != "" {
		args = []string{"--root=" + w.a.profiles.Root(), "--profile=" + w.a.profile}
	}
	w.a.System.SetLauncher(launcher.Entry{ID: app.ID, Name: app.Name, URL: app.Start, Icon: w.IconPath(app.ID), Args: append(args, "--app="+app.ID)}, answered)
}

// rename gives an app another name once its icon has it. On Linux the desktop asks about that too.
func (w *webApps) rename(id, name string) {
	app, ok := w.Get(id)
	if name = strings.TrimSpace(name); !ok || name == "" || name == app.Name {
		return
	}
	app.Name = name
	w.setLauncher(app, func(became launcher.Answer) {
		if became == launcher.Added {
			w.SetName(id, name)
		}
	})
}

// withdraw takes back a question about the page a tab no longer shows.
func (w *webApps) withdraw(tab engine.TabID) {
	for win, q := range w.asking {
		if q.Tab == tab {
			w.answer(win, false, "", "")
		}
	}
}

// remove takes an app away, its window with it.
func (w *webApps) remove(id string) {
	if page := w.a.Tabs.AppPage(id); page != 0 {
		w.a.Tabs.Close(page)
	} else if win := w.a.appWindow(id); win != 0 {
		w.a.Window.Request(win, engine.WindowClose)
	}
	w.Remove(id)
	w.a.System.RemoveLauncher(id)
	w.setBadge(id, 0)
}

// removeWorkspace takes a deleted workspace's apps away, whose logins went with it.
func (w *webApps) removeWorkspace(id string) {
	for _, a := range w.List() {
		if a.Workspace == id {
			w.remove(a.ID)
		}
	}
}

// paint gives Android's status and navigation bars the colour of the site whose app the one
// window shows.
func (w *webApps) paint() {
	if app, ok := w.Get(w.a.Tabs.AppIn(w.a.Tabs.Front())); ok {
		w.a.Window.ShowApp(app.Theme)
	} else {
		w.a.Window.LeaveApp()
	}
}

// inWindow is what an app's window is told of its app: its name, its site, and whether its page is
// another site's, whose address the window's bar then shows. Nil in a browser window.
func (w *webApps) inWindow(win engine.WindowID) any {
	app, ok := w.Get(w.a.Tabs.AppIn(win))
	if !ok {
		return nil
	}
	t, _ := w.a.Tabs.Get(w.a.Tabs.ActiveIn(win))
	told := map[string]any{"id": app.ID, "name": app.Name, "site": hostOfURL(app.Start), "away": t.URL != "" && !app.Has(t.URL)}
	if t.App != "" {
		// The one window's: its page is in no list of the shell's tabs.
		told["tab"], told["theme"] = t, app.Theme
	}
	return told
}

// shellPart is what the shells and the apps' windows hear and ask of apps.
func (w *webApps) shellPart() shell.Part {
	tell := func(win engine.WindowID) {
		w.a.Shell.SendTo(win, map[string]any{"t": "webApp", "webApp": w.inWindow(win)})
	}
	w.a.Tabs.OnChanged(func(t tabs.Tab) {
		if app, ok := w.Get(t.App); ok && app.Has(t.URL) {
			w.own[t.ID] = t.URL
		}
		if win := w.a.Tabs.WindowOf(t.ID); w.a.Tabs.AppIn(win) != "" {
			tell(win)
		}
	})
	if shells.OnAndroid {
		// An app's page comes and goes in the one window.
		w.a.Tabs.OnListChanged(func() {
			for _, win := range w.a.Tabs.Windows() {
				tell(win)
			}
			w.paint()
		})
	}
	w.OnChanged(func() {
		for _, win := range w.a.Tabs.Windows() {
			if w.a.Tabs.AppIn(win) != "" {
				tell(win)
			}
		}
	})
	return shell.Part{
		Snapshot: func(into map[string]any) {
			win := w.a.Shell.Snapshotting()
			into["webApp"], into["installApp"] = w.inWindow(win), w.asking[win]
		},
		Handle: func(win engine.WindowID, t string, msg []byte) bool {
			var c struct {
				Install bool   `json:"install"`
				Name    string `json:"name"`
				Icon    string `json:"icon"`
			}
			json.Unmarshal(msg, &c)
			tab := w.a.Tabs.ActiveIn(win)
			switch t {
			case "installAnswer":
				w.answer(win, c.Install, c.Name, c.Icon)
			case "webAppToTab":
				// The app's page goes on in a tab, and its window, left with none, closes.
				if w.a.Tabs.AppIn(win) != "" {
					to := w.a.browserWindow(w.e, true)
					w.a.Tabs.Move(tab, to, len(w.a.Tabs.AllIn(to)))
				}
			case "webAppReturn":
				if app, ok := w.Get(w.a.Tabs.AppIn(win)); ok {
					u := w.own[tab]
					if u == "" {
						u = app.Start
					}
					w.a.Tabs.Load(tab, u)
				}
			case "webAppSite":
				// Site settings is the app's own site's, wherever its page has gone.
				if app, ok := w.Get(w.a.Tabs.AppIn(win)); ok {
					w.a.Settings.OpenSection(win, "sites/"+sites.Origin(app.Start))
				}
			case "webAppRemove":
				w.remove(w.a.Tabs.AppIn(win))
			default:
				return false
			}
			return true
		},
	}
}

// shownApp is an installed app as Settings' Apps lists it.
type shownApp struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Site      string `json:"site"`
	Workspace string `json:"workspace"`
	Icon      string `json:"icon"`
}

func (w *webApps) shown() []shownApp {
	out := []shownApp{}
	for _, a := range w.List() {
		out = append(out, shownApp{ID: a.ID, Name: a.Name, Site: hostOfURL(a.Start), Workspace: a.Workspace, Icon: pictureAt(w.IconPath(a.ID))})
	}
	return out
}

// settingsPart is Settings' Apps: the installed apps, to open, rename, see the site settings
// of and remove.
func (w *webApps) settingsPart() settings.Part {
	w.OnChanged(func() { w.a.Settings.Send(map[string]any{"t": "apps", "apps": w.shown()}) })
	return settings.Part{
		Snapshot: func(into map[string]any) { into["apps"] = w.shown() },
		Handle: func(tab engine.TabID, t string, msg []byte) bool {
			var c struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}
			json.Unmarshal(msg, &c)
			switch t {
			case "openApp":
				w.a.OpenApp(c.ID)
			case "renameApp":
				w.rename(c.ID, c.Name)
			case "appSite":
				if app, ok := w.Get(c.ID); ok {
					w.a.Settings.OpenSection(w.a.Tabs.WindowOf(tab), "sites/"+sites.Origin(app.Start))
				}
			case "removeApp":
				w.remove(c.ID)
			default:
				return false
			}
			return true
		},
	}
}
