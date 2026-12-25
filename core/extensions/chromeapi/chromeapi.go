//go:build extensions

// Package chromeapi answers the chrome.* calls that are about the browser itself: tabs,
// windows, action, commands, contextMenus, notifications and downloads. Chromium's extension runtime carries a call here with
// its name and its arguments as JSON, and this package answers from Go's own tabs and
// windows, in the shapes Chrome's API documents. Everything shaped by Chrome's API is in
// this package and nowhere else in core/.
package chromeapi

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"projectb/engine"
	"projectb/extensions"
	"projectb/tabs"
	"projectb/window"
)

// Chrome's API takes -2 for "the current window".
const currentWindow = -2

// The extensions see the web tabs only: our own tabs are in our pages' context, out of an
// extension's reach, as Chrome keeps its own pages (docs/windows.md). No call finds one, no
// event names one, and none opens one.

// web is the web tabs of a list, in its order.
func web(list []tabs.Tab) []tabs.Tab {
	return slices.DeleteFunc(list, func(t tabs.Tab) bool { return t.Page != "" })
}

// get is a web tab by its id.
func (a *API) get(id engine.TabID) (tabs.Tab, bool) {
	t, ok := a.tabs.Get(id)
	return t, ok && t.Page == ""
}

// ours refuses an address of one of our pages, which no extension opens.
func (a *API) ours(u string) error {
	if a.tabs.PageOf(u) != "" {
		return fmt.Errorf("Cannot open %s: it is the browser's own page.", u)
	}
	return nil
}

// Opener opens windows, as the app does, and closes one as a person does, asking first when
// its pages have unsaved work.
type Opener interface {
	NewWindow(u string) (engine.WindowID, engine.TabID)
	NewWindowWith(tab engine.TabID) engine.WindowID
	CloseWindow(w engine.WindowID)
}

// API answers calls and fires events.
type API struct {
	eng     engine.Extensions
	tabs    *tabs.Manager
	windows *window.Manager
	open    Opener
	ext     *extensions.Manager
	// downloads starts downloads (downloads.go), nil until SetDownloader.
	downloads Downloader
	// languageOf is a tab's page's language, "" while it isn't known (language.go).
	languageOf func(engine.TabID) string
	// menus are the extensions' items in a page's menu (contextmenus.go).
	menus menus
	// notes are the extensions' notifications (notifications.go).
	notes notes

	// What the extensions were last told about the tabs: each tab, the window it is in,
	// and each window's active tab.
	known    map[engine.TabID]tabs.Tab
	knownIn  map[engine.TabID]engine.WindowID
	active   map[engine.WindowID]engine.TabID
	accessed map[engine.TabID]time.Time
}

// New returns an API. The caller forwards the tab manager's changes to TabChanged and
// TabsChanged, the window manager's events to WindowEvent, and button clicks to Clicked.
func New(eng engine.Extensions, t *tabs.Manager, w *window.Manager, open Opener, ext *extensions.Manager) *API {
	return &API{
		eng: eng, tabs: t, windows: w, open: open, ext: ext,
		known: map[engine.TabID]tabs.Tab{}, knownIn: map[engine.TabID]engine.WindowID{},
		active: map[engine.WindowID]engine.TabID{}, accessed: map[engine.TabID]time.Time{},
	}
}

// call is one API function: the caller, and its arguments, each nil when left out.
type call struct {
	engine.ExtensionCall
	args []json.RawMessage
}

// arg decodes argument i into v, and says whether the caller gave it.
func (c call) arg(i int, v any) bool {
	if i >= len(c.args) || c.args[i] == nil || string(c.args[i]) == "null" {
		return false
	}
	return json.Unmarshal(c.args[i], v) == nil
}

var functions = map[string]func(a *API, c call) (any, error){}

// Call answers one call: its result as JSON, "" for none, or an error. A function this
// package doesn't have gets an error, as a call Chrome refuses does.
func (a *API) Call(c engine.ExtensionCall) (string, string) {
	f := functions[c.Name]
	if f == nil {
		return "", c.Name + " is not available in Project B"
	}
	var args []json.RawMessage
	json.Unmarshal([]byte(c.Args), &args)
	result, err := f(a, call{c, args})
	if err != nil {
		return "", err.Error()
	}
	if result == nil {
		return "", ""
	}
	b, _ := json.Marshal(result)
	return string(b), ""
}

// dispatch fires an event in one extension.
func (a *API) dispatch(id, event string, args ...any) {
	a.dispatchPress(0, id, event, args...)
}

// dispatchPress fires the event that tells an extension of a press over a tab.
func (a *API) dispatchPress(tab engine.TabID, id, event string, args ...any) {
	b, _ := json.Marshal(args)
	a.eng.DispatchExtensionEvent(id, event, string(b), tab)
}

// sees says whether an extension may read a tab's address, title and icon: by its permissions, or
// for a press of the person's there, with activeTab.
func (a *API) sees(e engine.Extension, t tabs.Tab) bool {
	return seesPage(e, t.URL) || slices.Contains(e.Permissions, "activeTab") && a.eng.SeesPressedTab(e.ID, t.ID, t.URL)
}

// seesPage says whether an extension may read the address, title and icon of a tab at an
// address, as Chromium does (GetScrubTabBehavior): with the "tabs" permission any tab's, else
// those of its own pages and of the sites its manifest's host_permissions name. The sites its
// scripts run in don't count. The engine itself, which asks with no extension for the tab a
// message came from, sees them all.
func seesPage(e engine.Extension, address string) bool {
	if e.ID == "" || slices.Contains(e.Permissions, "tabs") || strings.HasPrefix(address, "chrome-extension://"+e.ID+"/") {
		return true
	}
	// Only one loaded from a folder is allowed files, by whatever pattern.
	if strings.HasPrefix(address, "file:") && !e.Unpacked {
		return false
	}
	return slices.ContainsFunc(e.Hosts, func(p string) bool { return matchSite(p, address) })
}

// enabled is the extensions events go to.
func (a *API) enabled() []engine.Extension {
	var out []engine.Extension
	for _, e := range a.ext.Installed() {
		if e.Enabled {
			out = append(out, e)
		}
	}
	return out
}

func (a *API) caller(c call) engine.Extension {
	e, _ := a.ext.Get(c.Extension)
	return e
}
