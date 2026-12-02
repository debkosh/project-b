package app

import (
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"

	"projectb/engine"
	"projectb/sites"
	"projectb/timeline"
	"projectb/tunnel"
)

// startHTTP3 starts the tunnel the sites with HTTP/3 off go through (docs/http3.md), and
// gives it and the engine their domains now and whenever a site's setting changes. A
// tunnel that can't start leaves every site on HTTP/3, as before.
func (a *App) startHTTP3(e engine.Engine) {
	t, err := tunnel.Start()
	if err != nil {
		timeline.Warnf("http3: the tunnel didn't start: %v", err)
		return
	}
	a.tunnel = t
	var now []string
	follow := func() {
		d := a.http3OffDomains()
		if now != nil && slices.Equal(d, now) {
			return
		}
		now = d
		t.SetDomains(d)
		e.SetHTTP3Off(t.Port(), d)
		timeline.Infof("http3: off for %s", strings.Join(d, ", "))
	}
	follow()
	a.Sites.OnSitesChanged(follow)
	a.Tabs.OnHTTP3Off(func(u string) {
		if o := sites.Origin(u); o != "" {
			a.Sites.Set(o, sites.HTTP3, sites.Off)
		}
	})
}

// http3OffDomains is the registrable domain of each site whose HTTP/3 is off, sorted, each
// once: a site's media often comes from a host of its own under it.
func (a *App) http3OffDomains() []string {
	d := []string{}
	for _, s := range a.Sites.Sites() {
		if a.Sites.Value(s.Origin, sites.HTTP3) != sites.Off {
			continue
		}
		if domain := domainOf(s.Origin); domain != "" && !slices.Contains(d, domain) {
			d = append(d, domain)
		}
	}
	slices.Sort(d)
	return d
}

// domainOf is origin's registrable domain, its host itself when it has none (an address or
// a name like localhost), "" for an origin that isn't https.
func domainOf(origin string) string {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if d, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return d
	}
	return host
}
