package app

import (
	"encoding/json"
	"net/url"
	"time"

	"projectb/engine"
	"projectb/httpsfirst"
	"projectb/shell"
	"projectb/timeline"
)

// HTTPS first (docs/https-first.md): every web tab's navigation to a public http address is
// tried over https first; one with only http asks first while Settings' Warn before sites
// without HTTPS is on, and loads with no word while it is off. A host loaded over http is
// allowed in its workspace for 15 days from its last visit, in the profile's https.json.

// httpsPolicy is the tabs' HTTPS first policy, the app's.
type httpsPolicy struct{ a *App }

func hostOfURL(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return p.Hostname()
}

func (p httpsPolicy) Try(workspace, u string) bool {
	return httpsfirst.Tried(u) && !p.a.HTTPAllowed.Visit(workspace, hostOfURL(u))
}

func (p httpsPolicy) Warn() bool { return p.a.Prefs.All().WarnHTTP }

// Allow keeps only an address that would be tried: one with a port of its own is never
// warned about, and allowing its host would let the host's default port by too, as Chrome
// takes care not to.
func (p httpsPolicy) Allow(workspace, u string) {
	if h := hostOfURL(u); httpsfirst.Tried(u) {
		p.a.HTTPAllowed.Allow(workspace, h)
		timeline.Infof("https first: %s allowed over http in workspace %s", h, workspaceName(workspace))
	}
}

func (p httpsPolicy) Until(workspace, u string) time.Time {
	until, ok := p.a.HTTPAllowed.Until(workspace, hostOfURL(u))
	if !ok {
		return time.Time{}
	}
	return until
}

// startHTTPSFirst reads the hosts allowed over http, in the profile folder dir, and gives
// the tabs the policy. The site panel's Remove forgets the host of a tab's page.
func (a *App) startHTTPSFirst(dir string) {
	a.HTTPAllowed = httpsfirst.New(dir)
	a.HTTPAllowed.OnChanged(a.Tabs.HTTPSChanged)
	a.Tabs.SetHTTPSFirst(httpsPolicy{a})
	a.Shell.AddPart(shell.Part{
		Snapshot: func(map[string]any) {},
		Handle: func(_ engine.WindowID, t string, msg []byte) bool {
			if t != "forgetHttpAllowed" {
				return false
			}
			var c struct {
				Tab engine.TabID `json:"tab"`
			}
			json.Unmarshal(msg, &c)
			if tab, ok := a.Tabs.Get(c.Tab); ok {
				a.HTTPAllowed.Remove(tab.Workspace, hostOfURL(tab.URL))
				timeline.Infof("https first: %s no longer allowed over http in workspace %s", hostOfURL(tab.URL), workspaceName(tab.Workspace))
			}
			return true
		},
	})
}

// allowTypedHTTP allows the host of an http address the person typed in full, as Chrome
// takes a typed scheme to be meant: it loads over http with no warning, in workspace.
func (a *App) allowTypedHTTP(workspace, u string) { httpsPolicy{a}.Allow(workspace, u) }

func (a *App) HTTPSFailed(tab engine.TabID, nav int64, u string, why engine.HTTPSWhy) bool {
	http := a.Tabs.HandleHTTPSFailed(tab, nav, u, why)
	timeline.Infof("https first: tab %d: %s failed over https (%s); over http: %v", tab, hostOfURL(u), why, http)
	return http
}
