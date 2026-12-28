package app

import (
	"encoding/json"
	"net/url"
	"slices"

	"projectb/downloads"
	"projectb/engine"
	"projectb/prefs"
	"projectb/settings"
	"projectb/shell"
	"projectb/sites"
	"projectb/sparks"
	"projectb/system"
	"projectb/tabs"
)

// Each site's settings (docs/daily-driver.md): the manager decides what a page may use,
// every shell hears the open prompts and draws those of its own tabs, and settings lists
// each site's settings and removes them.

// osOf is the OS's own permission for the app's camera, microphone and notifications, as the
// sites manager asks it. A page asks for notifications by themselves.
type osOf struct{ s system.System }

func (o osOf) Allowed(kind string) bool {
	if kind == sites.Notifications {
		return o.s.NotificationsAllowed()
	}
	return o.s.MediaAllowed(kind)
}
func (o osOf) Off(kind string) bool { return o.s.MediaOff(kind) }
func (o osOf) Ask(kinds []string, answered func(map[string]bool)) {
	if slices.Contains(kinds, sites.Notifications) {
		o.s.AskNotifications(func(yes bool) { answered(map[string]bool{sites.Notifications: yes}) })
		return
	}
	o.s.AskMedia(kinds, answered)
}
func (o osOf) OpenSettings(kind string) { o.s.OpenMediaSettings(kind) }

// tabURLs is what the sites manager reads of the tabs.
type tabURLs struct{ t *tabs.Manager }

func (u tabURLs) URLOf(tab engine.TabID) (string, bool) {
	t, ok := u.t.Get(tab)
	return t.URL, ok
}

func (a *App) startSites(e engine.Engine, dir string) {
	a.Sites = sites.New(dir, tabURLs{a.Tabs}, e.AnswerPermission)
	// A page's camera, microphone and notifications, which a site is allowed, need the OS's own
	// permission too where it keeps one: it is asked as a page first needs them.
	if name := a.System.MediaOS(); name != "" {
		a.Sites.UseOS(osOf{a.System}, name)
	}
	a.Sparks = sparks.New(dir)
	a.startSiteFeatures(e)
	// sendOpen sends every shell the settings of each site a tab is open on, set below.
	var sendOpen func()
	a.Sites.OnPromptsChanged(func() {
		a.sendPrompts()
		// What the OS lets the app use may have changed with it, which the site panel says.
		sendOpen()
	})
	// Every shell hears the settings of each site a tab is open on, for its site panel.
	var open string
	sendOpen = func() {
		o := a.openSites()
		if b, _ := json.Marshal(o); string(b) != open {
			open = string(b)
			a.Shell.Send(map[string]any{"t": "openSites", "openSites": o})
		}
	}
	// Back in front, as after the OS's settings: a page waiting on the OS gets its device if
	// the OS allows it now, and the site panel says what the OS lets the app use.
	a.System.OnMediaReturn(func() {
		a.Sites.Returned()
		sendOpen()
	})
	a.Sites.OnSitesChanged(func() {
		e.PermissionsChanged()
		a.Settings.Send(map[string]any{"t": "siteSettings", "siteSettings": a.Sites.Sites()})
		sendOpen()
	})
	// The ad blocker off on every site takes its switch out of the panel.
	a.Prefs.OnChanged(func(prefs.Prefs) { sendOpen() })
	a.Sparks.OnChanged(sendOpen)
	a.Tabs.OnChanged(func(tabs.Tab) { sendOpen() })
	a.Tabs.OnListChanged(sendOpen)
	a.Tabs.OnChanged(func(t tabs.Tab) { a.Sites.TabChanged(t.ID, t.URL) })
	a.Tabs.OnNavigationFinished(func(t tabs.Tab) { a.Sites.Committed(t.ID, t.URL) })
	a.Tabs.SetPageGuard(a.pageMay)
	// The site view's connection row follows the open pages.
	var connections string
	sendConnections := func() {
		c := a.siteConnections()
		if b, _ := json.Marshal(c); string(b) != connections {
			connections = string(b)
			a.Settings.Send(map[string]any{"t": "siteConnections", "siteConnections": c})
		}
	}
	a.Tabs.OnChanged(func(tabs.Tab) { sendConnections() })
	a.Tabs.OnListChanged(sendConnections)
	a.Tabs.OnListChanged(func() {
		for _, p := range a.Sites.Prompts() {
			if _, ok := a.Tabs.Get(p.Tab); !ok {
				a.Sites.TabClosed(p.Tab)
			}
		}
		a.againClosed()
	})
	a.Shell.AddPart(shell.Part{
		Snapshot: func(into map[string]any) {
			into["permissionPrompts"] = a.permissionPrompts()
			into["openSites"] = a.openSites()
		},
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			switch t {
			case "permissionAnswer":
				var c struct {
					ID     int    `json:"id"`
					Choice string `json:"choice"`
				}
				json.Unmarshal(msg, &c)
				// A page reads the clipboard only with the keyboard, which the question took.
				for _, p := range a.Sites.Prompts() {
					if win := a.Tabs.WindowOf(p.Tab); p.ID == c.ID && slices.Contains(p.Kinds, sites.ClipboardRead) && a.Tabs.ActiveIn(win) == p.Tab {
						e.FocusTab(win, p.Tab)
					}
				}
				a.Sites.Answer(c.ID, c.Choice)
			case "setSiteSetting":
				// A setting changed in the site panel, as Site settings changes one.
				var c struct {
					Origin string `json:"origin"`
					Kind   string `json:"kind"`
					Value  string `json:"value"`
				}
				json.Unmarshal(msg, &c)
				a.Sites.Set(c.Origin, c.Kind, c.Value)
			case "openMediaSettings":
				// The site panel's Open settings, while the OS refuses the app a kind.
				var c struct {
					Kind string `json:"kind"`
				}
				json.Unmarshal(msg, &c)
				if c.Kind == sites.Camera || c.Kind == sites.Microphone || c.Kind == sites.Location {
					a.System.OpenMediaSettings(c.Kind)
				}
			case "openSiteSettings":
				// Settings, on the site of the window's active tab: its own address.
				t, _ := a.Tabs.Get(a.Tabs.ActiveIn(w))
				if o := sites.Origin(t.URL); o != "" {
					a.Settings.OpenSection(w, "sites/"+o)
				} else {
					a.Settings.OpenSection(w, "sites")
				}
			case "openBlockedPopup":
				// The site panel's Open it: the latest pop-up the active tab's page
				// opened that Go closed.
				a.Tabs.OpenBlockedPopup(a.Tabs.ActiveIn(w))
			default:
				return false
			}
			return true
		},
	})
	a.Settings.AddPart(settings.Part{
		Snapshot: func(into map[string]any) {
			into["siteSettings"] = a.Sites.Sites()
			into["siteKinds"] = sites.Settable()
			into["siteConnections"] = a.siteConnections()
		},
		Handle: func(_ engine.TabID, t string, msg []byte) bool {
			var c struct {
				Origin string `json:"origin"`
				Kind   string `json:"kind"`
				Value  string `json:"value"`
			}
			switch t {
			case "forgetSiteSetting":
				json.Unmarshal(msg, &c)
				a.Sites.Forget(c.Origin, c.Kind)
			case "setSiteSetting":
				json.Unmarshal(msg, &c)
				a.Sites.Set(c.Origin, c.Kind, c.Value)
			default:
				return false
			}
			return true
		},
	})
}

// openSite is what a shell's site panel shows of one site: each kind it can set, with the
// site's value ("" for a permission it hasn't set), and the sparks its open pages match.
type openSite struct {
	Settings []sites.Setting `json:"settings"`
	// Sparks is the names of the sparks that are on and match a page of the site's open,
	// which its one switch for sparks runs or not.
	Sparks []string `json:"sparks"`
}

// openSites is, by origin, each site a web tab is open on. With the ad blocker off on every
// site, a site's own switch for it means nothing, and isn't there.
func (a *App) openSites() map[string]openSite {
	out := map[string]openSite{}
	for _, t := range a.Tabs.All() {
		o := sites.Origin(t.URL)
		if t.Page != "" || o == "" {
			continue
		}
		site, ok := out[o]
		if !ok {
			list := a.Sites.SettingsOf(o)
			if !a.Prefs.All().BlockAds {
				list = slices.DeleteFunc(list, func(s sites.Setting) bool { return s.Kind == sites.Ads })
			}
			if os := a.System.MediaOS(); os != "" {
				for i, s := range list {
					if s.Value == sites.Allow && slices.Contains(sites.OSKinds, s.Kind) && !(osOf{a.System}).Allowed(s.Kind) {
						list[i].OSOff, list[i].OSOffForAll = os, a.System.MediaOff(s.Kind)
					}
				}
			}
			site = openSite{Settings: list, Sparks: []string{}}
		}
		site.Sparks = a.sparksAt(t.URL, site.Sparks)
		out[o] = site
	}
	return out
}

func (a *App) PermissionRequested(r engine.PermissionRequest) { a.Sites.Request(r) }

func (a *App) PermissionStatusOf(tab engine.TabID, origin, kind string) engine.PermissionStatus {
	return a.Sites.Status(tab, origin, kind)
}

// NotificationShown shows a page's notification on the system when its site may notify,
// under the site's host, and keeps the page it came from, for its click.
func (a *App) NotificationShown(n engine.Notification) bool {
	if a.Sites.Status(0, n.Origin, sites.Notifications) != engine.PermissionGranted {
		return false
	}
	if a.notified == nil {
		a.notified = map[string]string{}
	}
	a.notified[n.ID] = n.Page
	a.System.ShowNotification(system.Notification{ID: n.ID, Group: n.Origin, Title: n.Title, Subtitle: hostShown(n.Origin), Body: n.Body})
	return true
}

// hostShown is the host of a site's origin as a notification names it.
func hostShown(origin string) string {
	if u, err := url.Parse(origin); err == nil && u.Hostname() != "" {
		return sites.Name(u.Hostname())
	}
	return origin
}

// silentNote begins the id of the app's own notification about a site's silent pushes; the
// site's origin follows, for a click that starts the app.
const silentNote = "silent-pushes:"

// SilentPushes tells the person that a site runs unseen; a click opens its page in Settings,
// Sites, where its notifications can be blocked, which ends its pushes.
func (a *App) SilentPushes(origin string) {
	a.System.ShowNotification(system.Notification{
		ID:    silentNote + origin,
		Group: "silent-pushes",
		Title: hostShown(origin) + " is working in the background",
		Body:  "It was sent three messages and showed you nothing. Open its settings to stop it.",
	})
}

// NotificationClosed takes a notification its page or service worker closed off the system,
// where one of an earlier run's may still be.
func (a *App) NotificationClosed(id string) {
	delete(a.notified, id)
	a.System.RemoveNotification(id)
}

// notificationClicked is a click on a notification the system showed: e fires the page's
// click event, then the tab that showed it comes to the front, the one at its page's address,
// or else the first on its site. A service worker's has no page; its own click handler opens
// one, as the web does it, also when the notification is an earlier run's and its click started
// the app.
func (a *App) notificationClicked(e engine.Engine, id string) {
	page := a.notified[id]
	delete(a.notified, id)
	e.ClickNotification(id, a.storageIDs())
	if page == "" {
		return
	}
	var found engine.TabID
	for _, w := range a.Tabs.Windows() {
		for _, t := range a.Tabs.AllIn(w) {
			if t.URL == page {
				a.ActivateRequested(t.ID)
				return
			}
			if found == 0 && sites.Origin(t.URL) == sites.Origin(page) {
				found = t.ID
			}
		}
	}
	if found != 0 {
		a.ActivateRequested(found)
	}
}

// siteConnection is how a site's open pages reached it, for its site view, and what the
// dangerous sites' lists say of it, for the view's first row.
type siteConnection struct {
	Connection string       `json:"connection"`
	Note       string       `json:"note,omitempty"`
	Danger     *tabs.Danger `json:"danger,omitempty"`
}

// siteConnections is, by origin, how the open pages of each site reached them: insecure
// when any of them did, and why; and dangerous when the lists name any of them.
func (a *App) siteConnections() map[string]siteConnection {
	out := map[string]siteConnection{}
	for _, t := range a.Tabs.All() {
		o := sites.Origin(t.URL)
		if o == "" || t.Connection == "" && t.Danger == nil {
			continue
		}
		c := out[o]
		if t.Connection != "" && c.Connection != "insecure" {
			c.Connection, c.Note = t.Connection, t.ConnectionNote
		}
		if t.Danger != nil {
			c.Danger = t.Danger
		}
		out[o] = c
	}
	return out
}

// pageMay is the page guard (docs/site-features.md). A pop-up, a tab a page opens with no
// tap first, goes only where its opener's site has Pop-ups at Allow. Then Links to other
// sites: a page's navigation, in its own tab or a tab it opened, may go to its own site
// whatever the setting, and anywhere under Allow; under Block, nowhere else, the blank page
// included, but a link saved as a download in its own tab.
func (a *App) pageMay(n tabs.PageNavigation) bool {
	o := sites.Origin(n.From)
	if n.Untapped && (o == "" || a.Sites.Value(o, sites.Popups) != sites.Allow) {
		return false
	}
	if o == "" || a.Sites.Value(o, sites.Links) != sites.Block {
		return true
	}
	// A link the engine saves as a download (#pb-download), as the Video downloader's
	// Download is, leaves nothing: the page stays, and its file, on another site as a
	// video's often is, is saved. A tab the page opens for one still goes by the rule.
	if n.Opener == 0 && downloads.Forced(n.To) {
		return true
	}
	return sites.SameSite(n.From, n.To)
}
