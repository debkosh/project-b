package app

import (
	"fmt"
	"strings"

	"projectb/commands"
	"projectb/engine"
	"projectb/flags"
	"projectb/prefs"
	"projectb/relaunch"
	"projectb/shells"
)

// registerActions gives every action its title and the one manager call it makes. Which
// keys run them and where they sit in the menu is the commands manager's business.
func (a *App) registerActions(e engine.Engine) {
	add := func(id, title string, run func()) *commands.Action {
		act := &commands.Action{ID: id, Title: title, Run: run}
		a.actions = append(a.actions, act)
		return act
	}
	a.actions = append(a.actions, copyActions(e, a.askQuit, func(r engine.WindowRequest) { a.Window.Request(a.Tabs.Front(), r) })...)
	add("app.settings", "Settings…", func() { a.Settings.Open(a.Tabs.Front()) })
	// Settings at its Extensions section, the way to the first one: the shells' Extensions
	// button shows only once there is one. In no menu while extensions are off or not built.
	add("app.extensions", "Extensions", func() { a.Settings.OpenSection(a.Tabs.Front(), "extensions") }).Absent = func() bool { return !a.Flags.IsOn(flags.Extensions) }
	// The menu bar with its first menu open, F10 off the Mac; Alt alone shows it too.
	add("app.menuBar", "Open the Menu Bar", func() { a.Shell.MenuBar(a.Tabs.Front(), true) })
	add("app.checkUpdate", "Check for Updates…", func() {
		a.Settings.OpenSection(a.Tabs.Front(), "about")
		a.Update.CheckNow()
	})
	add("history.show", "Show All History", func() { a.Tabs.OpenPage(a.Tabs.Front(), "history") })
	add("bookmarks.show", "Bookmark Manager", func() { a.Tabs.OpenPage(a.Tabs.Front(), "bookmarks") })
	add("downloads.show", "Downloads", func() { a.Tabs.OpenPage(a.Tabs.Front(), "downloads") })
	phone := shells.OnAndroid // Once: a test changes it while an app runs.
	add("tasks.show", "Task Manager", func() { a.Tabs.OpenPage(a.Tabs.Front(), tasksPage) }).Absent = func() bool { return phone }
	// Cmd+D bookmarks the page into the folder last saved in, and the star's panel shows,
	// to change its name or folder (docs/bookmark-folders.md).
	bookmark := add("bookmarks.toggle", "Bookmark This Page…", func() {
		t := a.Tabs.Active()
		a.bookmarkPage(e, a.Tabs.Front(), t.Title, t.URL)
	})
	bookmark.Enabled = func() bool { return a.Tabs.Active().URL != "" && !a.inApp() && !a.Tabs.Active().Document }
	add("profile.picker", "Profiles…", func() { relaunch.Copy("--root="+a.profiles.Root(), "--picker") })

	add("tab.new", "New Tab", func() { a.Shell.Interaction(a.Tabs.Front(), "tab.new", func() { a.Tabs.Create(a.Tabs.Front()) }) })
	// An installed app's window has no address field, no find bar and one tab, so what is
	// about those is off while it is in front (docs/web-apps.md).
	browsing := func() bool { return !a.inApp() }
	add("address.focus", "Open Location…", func() { a.Shell.FocusAddressBar(a.Tabs.Front()) }).Enabled = browsing
	printing := add("page.print", "Print…", func() { a.print(e, a.Tabs.ActiveID()) })
	printing.Enabled = func() bool { return a.Tabs.Active().URL != "" }
	// A document's own (docs/documents.md), on no other tab.
	reading := func() bool { return a.Tabs.Active().Document }
	add("document.save", "Save a Copy", func() { a.saveDocument(a.Tabs.ActiveID()) }).Absent = func() bool { return !reading() }
	add("document.openOutside", "Open in Another App", func() { a.openDocumentOutside(a.Tabs.ActiveID()) }).Absent = func() bool { return !reading() }
	// Install Recipes… on a page that offers itself as an app, or Open Recipes once it is
	// one; no menu has it on any other page (docs/web-apps.md).
	install := add("app.install", "Install This Site…", a.WebApps.run)
	install.Label = a.WebApps.label
	install.Enabled = func() bool { _, _, ok := a.WebApps.offered(); return ok }
	install.Absent = func() bool { _, _, ok := a.WebApps.offered(); return !ok }
	add("find.open", "Find…", func() { a.finds.open(a.Tabs.Front()) }).Enabled = browsing
	desktop := add("page.desktopSite", "Desktop site", func() { a.toggleDesktopSite(e) })
	desktop.Enabled = func() bool { return desktopSiteable(a.Tabs.Active()) }
	desktop.Checked = func() bool { return a.Tabs.Active().Desktop }
	add("scan.code", "Scan QR code", a.scan).Absent = func() bool { return !a.System.CanScanCode() }
	add("find.next", "Find Next", func() { a.finds.step(a.Tabs.Front(), true) }).Enabled = browsing
	add("find.previous", "Find Previous", func() { a.finds.step(a.Tabs.Front(), false) }).Enabled = browsing
	add("window.new", "New Window", func() { a.NewWindow("") })
	add("window.close", "Close Window", func() { a.CloseWindow(a.Tabs.Front()) })
	add("tab.close", "Close Tab", func() { a.Shell.CloseTab(a.Tabs.Front()) })

	side := add("view.tabsSide", "Tabs on Side", func() { a.Shell.SwitchTabLayout(prefs.TabsVertical) })
	side.Checked = func() bool { return a.Prefs.TabLayout() == prefs.TabsVertical }
	top := add("view.tabsTop", "Tabs on Top", func() { a.Shell.SwitchTabLayout(prefs.TabsHorizontal) })
	top.Checked = func() bool { return a.Prefs.TabLayout() == prefs.TabsHorizontal }
	// Each shell's own actions, as the registry lists them. One runs only while its shell
	// is the profile's, and asks the shell in front to run it; with another shell on, its
	// keys go on to the page.
	for _, s := range shells.All() {
		for _, sa := range s.Actions {
			act := add(sa.ID, sa.Title, func() { a.Shell.Action(a.Tabs.Front(), sa.ID) })
			act.Enabled = func() bool { return a.shells.InUse() == s.ID && !a.inApp() }
			act.Shell = s.Name
		}
	}

	stop := add("nav.stop", "Stop", a.Tabs.Stop)
	stop.Enabled = func() bool { return a.Tabs.Active().Loading }
	add("nav.reload", "Reload This Page", a.Tabs.Reload)
	add("nav.reloadHard", "Force Reload This Page", a.Tabs.ReloadBypassingCache)
	full := add("view.fullScreen", "Full Screen", func() { a.Window.Request(a.Tabs.Front(), engine.WindowFullScreen) })
	full.Checked = func() bool { return a.Window.FullScreen(a.Tabs.Front()) }
	add("view.zoomReset", "Actual Size", a.Tabs.ZoomReset)
	add("view.zoomIn", "Zoom In", a.Tabs.ZoomIn)
	add("view.zoomOut", "Zoom Out", a.Tabs.ZoomOut)
	// The source is the page fetched again, with the cookies of the tab's workspace.
	source := add("dev.viewSource", "View Source", func() { a.Tabs.OpenFor(a.Tabs.ActiveID(), e.ViewSourceURL(a.Tabs.Active().URL)) })
	// A page's source is already its own: there is no source of it to view.
	source.Enabled = func() bool {
		if a.Tabs.Active().Document {
			return false
		}
		u := a.Tabs.Active().URL
		return u != "" && !strings.HasPrefix(u, "view-source:")
	}

	// Chromium's own, in a tab beside the one they are for, for sites alone: a page of
	// ours can do more than a site, and isn't for looking into (docs/devtools.md).
	tools := add("dev.tools", "Developer Tools", func() { a.openTools(a.Tabs.ActiveID()) })
	tools.Enabled = func() bool { t := a.Tabs.Active(); return t.URL != "" && t.Web() }
	tools.Absent = func() bool { return a.Commands.Platform() != commands.Mac }

	// F6 moves between the shell and the active tab's page, whichever had the keyboard.
	nextPane := func() {
		if a.keyIn == engine.SurfaceShell {
			e.FocusTab(a.Tabs.Front(), a.Tabs.ActiveID())
		} else {
			a.Shell.FocusAddressBar(a.Tabs.Front())
		}
	}
	add("focus.nextPane", "Focus Next Pane", nextPane)
	add("focus.previousPane", "Focus Previous Pane", nextPane)

	back := add("nav.back", "Back", a.Tabs.Back)
	back.Enabled = func() bool { return a.Tabs.Active().CanGoBack }
	forward := add("nav.forward", "Forward", a.Tabs.Forward)
	forward.Enabled = func() bool { return a.Tabs.Active().CanGoForward }

	add("tab.next", "Select Next Tab", func() { a.Tabs.ActivateNext(false) })
	add("tab.previous", "Select Previous Tab", func() { a.Tabs.ActivateNext(true) })
	// Held like the OS's app switcher: each press goes one tab further back in recent
	// order, and letting go of the modifier settles on the tab it reached.
	recent := add("tab.recentNext", "Select Recent Tab", func() { a.Tabs.CycleRecent(false) })
	recent.Release = a.Tabs.EndCycle
	recentBack := add("tab.recentPrevious", "Select Recent Tab Backward", func() { a.Tabs.CycleRecent(true) })
	recentBack.Release = a.Tabs.EndCycle
	reopen := add("tab.reopenClosed", "Reopen Closed Tab", func() { a.reopen(e, 0) })
	reopen.Enabled = func() bool { return len(a.closed) > 0 }
	add("tab.duplicate", "Duplicate Tab", a.Tabs.Duplicate).Enabled = func() bool { return !a.inApp() }
	// The address of the page in front, as it is: never one of our pages', which opens nowhere else.
	add("tab.copyAddress", "Copy Address", func() {
		e.WriteClipboard(a.Tabs.Active().URL)
		a.Shell.SendTo(a.Tabs.Front(), map[string]any{"t": "toast", "text": "Address copied"})
	}).Enabled = func() bool { t := a.Tabs.Active(); return t.URL != "" && t.Page == "" && !a.inApp() }
	add("tab.rename", "Rename Tab…", func() { a.dialogs.rename(a.Tabs.Front(), a.Tabs.ActiveID()) }).Enabled = func() bool { t := a.Tabs.Active(); return t.URL != "" && t.Pin == "" && !a.inApp() }
	// Pin Tab, which reads Unpin Tab on a pinned tab.
	pin := add("tab.pin", "Pin Tab", a.togglePin)
	pin.Enabled = func() bool { t := a.Tabs.Active(); return t.Pin != "" || pinnable(t) && !a.inApp() }
	pin.Label = func() string {
		if a.Tabs.Active().Pin != "" {
			return "Unpin Tab"
		}
		return "Pin Tab"
	}
	// Mute Tab, which reads Unmute Tab on a muted one: nothing to mute on a silent tab.
	mute := add("tab.mute", "Mute Tab", func() { a.mute(e, a.Tabs.ActiveID(), !a.Tabs.Active().Muted) })
	mute.Enabled = func() bool { t := a.Tabs.Active(); return t.Audible || t.Muted }
	mute.Label = func() string {
		if a.Tabs.Active().Muted {
			return "Unmute Tab"
		}
		return "Mute Tab"
	}
	add("tab.moveToNewWindow", "Move Tab to New Window", func() { a.NewWindowWith(a.Tabs.ActiveID()) }).Enabled = browsing
	for i := range 8 {
		add(fmt.Sprintf("tab.select%d", i+1), fmt.Sprintf("Tab %d", i+1), func() { a.Tabs.ActivateAt(i) })
	}
	add("tab.selectLast", "Last Tab", a.Tabs.ActivateLast)

	// An action a shell takes is the shell's to run while that shell is the profile's:
	// Go tells the shell in front, and the action's span ends when the shell has drawn
	// what it does.
	byID := map[string]*commands.Action{}
	for _, act := range a.actions {
		byID[act.ID] = act
	}
	for _, s := range shells.All() {
		for _, id := range s.Takes {
			act, ok := byID[id]
			if !ok {
				panic(fmt.Sprintf("shells: registry.json: %s takes %q, which is no action", s.ID, id))
			}
			run := act.Run
			act.Run = func() {
				if a.shells.InUse() != s.ID || a.inApp() {
					run()
					return
				}
				w := a.Tabs.Front()
				a.Shell.Interaction(w, id, func() { a.Shell.Action(w, id) })
			}
		}
	}

	for _, act := range a.actions {
		a.Commands.Register(*act)
	}
}

// copyActions are the actions every copy has, whether it is on a profile or picking one:
// the app's own, text editing, and what the window in front's buttons do, which request
// asks of it.
func copyActions(e engine.Engine, quit func(), request func(engine.WindowRequest)) []*commands.Action {
	var out []*commands.Action
	add := func(id, title string, run func()) {
		out = append(out, &commands.Action{ID: id, Title: title, Run: run})
	}
	add("app.about", "About Project B", func() { e.AppCommand(engine.AppAbout) })
	add("app.hide", "Hide Project B", func() { e.AppCommand(engine.AppHide) })
	add("app.hideOthers", "Hide Others", func() { e.AppCommand(engine.AppHideOthers) })
	add("app.showAll", "Show All", func() { e.AppCommand(engine.AppShowAll) })
	add("app.quit", "Quit Project B", quit)
	for _, c := range []struct {
		id, title string
		cmd       engine.EditCommand
	}{
		{"edit.undo", "Undo", engine.EditUndo},
		{"edit.redo", "Redo", engine.EditRedo},
		{"edit.cut", "Cut", engine.EditCut},
		{"edit.copy", "Copy", engine.EditCopy},
		{"edit.paste", "Paste", engine.EditPaste},
		{"edit.pasteAndMatchStyle", "Paste and Match Style", engine.EditPasteAndMatchStyle},
		{"edit.delete", "Delete", engine.EditDelete},
		{"edit.selectAll", "Select All", engine.EditSelectAll},
	} {
		add(c.id, c.title, func() { e.Edit(c.cmd) })
	}
	add("window.minimize", "Minimize", func() { request(engine.WindowMinimise) })
	add("window.zoom", "Zoom", func() { request(engine.WindowZoom) })
	add("window.bringAllToFront", "Bring All to Front", func() { e.AppCommand(engine.AppBringAllToFront) })
	return out
}
