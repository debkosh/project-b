package app

import (
	"projectb/engine"
	"projectb/shells"
	"projectb/timeline"
	"projectb/webapps"
)

// An installed app's window and the browser's windows beside it (docs/web-apps.md). An app
// opens on its own, so the browser may have no window while one is open. Its windows are then
// as they are after a quit: the session keeps them, and they come back as at a start once
// something needs a browser window.

// pageApp is the page that covers an app's window, the same whichever shell the profile uses.
var pageApp = engine.ShellPage("app")

// OpenApp shows the installed app called id: its window, brought to the front, or a new one
// at its start page. On Android, which has one window, it is its page there
// (tabs/onewindow.go). It says whether there is such an app.
func (a *App) OpenApp(id string) bool {
	if a.noWindow() {
		return true
	}
	app, ok := a.WebApps.Get(id)
	if !ok {
		timeline.Warnf("webapps: no app %s to open", id)
		return false
	}
	if shells.OnAndroid {
		if page := a.Tabs.AppPage(id); page != 0 {
			a.Tabs.Activate(page)
		} else {
			a.Tabs.OpenAppPage(a.Tabs.Front(), id, app.Workspace, app.Start)
		}
		return true
	}
	if w := a.appWindow(id); w != 0 {
		a.Window.Request(w, engine.WindowFront)
		return true
	}
	a.Tabs.OpenApp(a.openAppWindow(app), app.Workspace, app.Start)
	return true
}

// appWindow is the open window of the app called id, or 0.
func (a *App) appWindow(id string) engine.WindowID {
	for _, w := range a.Tabs.Windows() {
		if a.Tabs.AppIn(w) == id {
			return w
		}
	}
	return 0
}

// openAppWindow makes an app's window, with no tab yet, and puts it in front.
func (a *App) openAppWindow(app webapps.App) engine.WindowID {
	near := a.Tabs.Front()
	a.lastWindow++
	w := a.lastWindow
	a.Window.OpenOwn(w, near, pageApp)
	if id := a.System.LauncherWindow(app.ID); id != "" {
		a.WebApps.e.SetWindowApp(w, id)
	}
	a.Tabs.AddAppWindow(w, app.ID)
	return w
}

// inApp says the window in front is an installed app's, where what is about tabs and the
// address field has nothing to act on.
func (a *App) inApp() bool { return a.Tabs.AppIn(a.Tabs.Front()) != "" }

// browserWindow is the browser window used last, brought to the front when front. With only
// apps open it opens one, with the windows and tabs the session keeps where a start would
// bring them back, and with no tab otherwise.
func (a *App) browserWindow(e engine.Engine, front bool) engine.WindowID {
	if ws := a.Tabs.BrowserWindows(); len(ws) > 0 {
		if front {
			a.Tabs.LeaveApp(ws[0])
			a.Window.Request(ws[0], engine.WindowFront)
		}
		return ws[0]
	}
	w := a.openWindow()
	a.restore(e, w)
	return w
}

// anotherWindow is openWindow for a window beside the browser's others. With only apps open
// those the session keeps come back first, or it would be saved over them.
func (a *App) anotherWindow(e engine.Engine) engine.WindowID {
	if len(a.Tabs.BrowserWindows()) > 0 {
		return a.openWindow()
	}
	if w := a.browserWindow(e, true); a.Tabs.ActiveIn(w) == 0 {
		return w
	}
	w := a.openWindow()
	// After restore's own, which brings one of those to the front.
	e.Post(func() { a.Window.Request(w, engine.WindowFront) })
	return w
}
