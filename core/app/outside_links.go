package app

import (
	"net/url"
	"regexp"
	"strings"

	"projectb/engine"
)

// openOutside hands a page's pressed link to another app, as a browser does: tel: to the
// phone app, mailto: to mail, geo: and a maps site's intent: link to the maps app
// (docs/outside-links.md). When no app takes it, the tab loads what the link gives for a
// device without that app (outsideFallback), or, for an app it names, that app's page in the
// store: the store's app first, then the store's site in the tab.
func (a *App) openOutside(tab engine.TabID, link string) {
	a.System.OpenLink(link, func(opened bool) {
		if opened {
			return
		}
		web, app := outsideFallback(link)
		switch {
		case web != "":
			a.Tabs.Load(tab, web)
		case app != "":
			a.System.OpenLink("market://details?id="+app, func(opened bool) {
				if !opened {
					a.Tabs.Load(tab, "https://play.google.com/store/apps/details?id="+app)
				}
			})
		}
	})
}

// appPackage is an Android package's name, as an intent: link names its app.
var appPackage = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)

// outsideFallback reads what an intent: link gives for a device with no app for it, as Chrome
// reads one: web, its S.browser_fallback_url, when that is an http or https address; else app,
// the package it names. Nothing for any other link: a tel: or a mailto: no app takes stays
// unopened.
func outsideFallback(link string) (web, app string) {
	if !strings.HasPrefix(strings.ToLower(link), "intent:") {
		return "", ""
	}
	_, fragment, _ := strings.Cut(link, "#Intent;")
	fragment, _, _ = strings.Cut(fragment, ";end")
	for part := range strings.SplitSeq(fragment, ";") {
		key, value, _ := strings.Cut(part, "=")
		switch key {
		case "S.browser_fallback_url":
			if v, err := url.PathUnescape(value); err == nil {
				if u, err := url.Parse(v); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
					web = v
				}
			}
		case "package":
			if appPackage.MatchString(value) {
				app = value
			}
		}
	}
	if web != "" {
		return web, ""
	}
	return "", app
}
