package app

import (
	"slices"
	"strings"

	"projectb/engine"
	"projectb/sites"
	"projectb/tabs"
)

// Desktop site, on Android (docs/desktop-site.md): Go keeps each site's choice, the engine
// loads each page the way its site's choice says, and the menu's Desktop site switches the
// page shown, as Chrome on Android's does.

// startDesktopSites gives the engine the sites loaded the other way from the default, now
// and whenever a site's setting changes. On the main thread, as the sites' changes are.
func (a *App) startDesktopSites(e engine.Engine) {
	if !sites.OnAndroid {
		return
	}
	var now []string
	follow := func() {
		d := a.Sites.DesktopDomains()
		if now != nil && slices.Equal(d, now) {
			return
		}
		now = d
		e.SetDesktopSites(sites.DesktopDefault(), d)
	}
	follow()
	a.Sites.OnSitesChanged(follow)
}

// toggleDesktopSite is the menu's Desktop site: the site's setting becomes the other way
// from how the page shown was loaded, and the page loads again that way, as Chrome's does
// (ChromeActivity, request_desktop_site_id).
func (a *App) toggleDesktopSite(e engine.Engine) {
	t := a.Tabs.Active()
	if !desktopSiteable(t) {
		return
	}
	on := !t.Desktop
	a.Sites.Set(sites.Origin(t.URL), sites.Desktop, map[bool]string{true: sites.On, false: sites.Off}[on])
	e.SetDesktopSite(t.ID, on)
}

// desktopSiteable is a tab whose page can load as its desktop site: a web page, not one of
// ours, as Chrome hides the item on its own pages.
func desktopSiteable(t tabs.Tab) bool {
	return t.Page == "" && (strings.HasPrefix(t.URL, "https://") || strings.HasPrefix(t.URL, "http://"))
}
