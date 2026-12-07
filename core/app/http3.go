package app

import (
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"

	"golang.org/x/net/publicsuffix"

	"projectb/engine"
	"projectb/sites"
	"projectb/timeline"
	"projectb/tunnel"
)

// startHTTP3 runs the tunnel the sites with HTTP/3 off go through (docs/http3.md) while
// any site has it off, and gives it and the engine their domains now and whenever a site's
// setting changes: with none off the app listens on no port. A tunnel that can't start
// leaves every site on HTTP/3, as before. On the main thread, as the sites' changes are.
func (a *App) startHTTP3(e engine.Engine) {
	var now []string
	follow := func() {
		d := a.http3OffDomains()
		if now != nil && slices.Equal(d, now) {
			return
		}
		now = d
		if len(d) == 0 {
			a.stopHTTP3()
			e.SetHTTP3Off(0, d)
			timeline.Infof("http3: on for every site; the tunnel is closed")
			return
		}
		if a.tunnel == nil {
			t, err := tunnel.Start(a.resolveForTunnel(e))
			if err != nil {
				timeline.Warnf("http3: the tunnel didn't start: %v", err)
				now = nil
				return
			}
			a.tunnel = t
		}
		a.tunnel.SetDomains(d)
		e.SetHTTP3Off(a.tunnel.Port(), d)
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

// stopHTTP3 closes the tunnel, if it is open.
func (a *App) stopHTTP3() {
	if a.tunnel != nil {
		a.tunnel.Close()
		a.tunnel = nil
	}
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

// lookups are the tunnel's lookups the engine is making, each waiting by its id.
type lookups struct {
	mu      sync.Mutex
	next    int64
	waiting map[int64]chan<- lookup
}

// lookup is how one ended.
type lookup struct {
	addresses []string
	err       string
}

// resolveForTunnel is the tunnel's resolver: the engine's, with the profile's Secure DNS,
// so a site with HTTP/3 off is looked up as every other load is, never by the system's
// resolver in its place (docs/fragility.md). From the tunnel's goroutines: it asks on the
// main thread and waits for HostResolved, which the engine always sends.
func (a *App) resolveForTunnel(e engine.Engine) tunnel.Resolver {
	return func(host string) ([]netip.Addr, error) {
		done := make(chan lookup, 1)
		a.lookups.mu.Lock()
		if a.lookups.waiting == nil {
			a.lookups.waiting = map[int64]chan<- lookup{}
		}
		a.lookups.next++
		id := a.lookups.next
		a.lookups.waiting[id] = done
		a.lookups.mu.Unlock()
		e.Post(func() { e.ResolveHost(id, host) })
		got := <-done
		if got.err != "" {
			return nil, &tunnel.LookupError{Code: got.err}
		}
		var addrs []netip.Addr
		for _, s := range got.addresses {
			if ip, err := netip.ParseAddr(s); err == nil {
				addrs = append(addrs, ip)
			}
		}
		return addrs, nil
	}
}

// HostResolved hands a tunnel's lookup its answer.
func (a *App) HostResolved(id int64, addresses []string, err string) {
	a.lookups.mu.Lock()
	done := a.lookups.waiting[id]
	delete(a.lookups.waiting, id)
	a.lookups.mu.Unlock()
	if done != nil {
		done <- lookup{addresses, err}
	}
}

// tunnelFailure is a failed load's reason and error as the person should see them. A load
// through the tunnel whose host the engine couldn't look up fails in Chromium as the
// proxy's, ERR_TUNNEL_CONNECTION_FAILED, which any refusal of a proxy's becomes; it is the
// name's error, as the same load without the tunnel shows it.
func (a *App) tunnelFailure(u string, why engine.Failure, code string) (engine.Failure, string) {
	if code != "ERR_TUNNEL_CONNECTION_FAILED" || a.tunnel == nil {
		return why, code
	}
	p, err := url.Parse(u)
	if err != nil {
		return why, code
	}
	if c := a.tunnel.LookupFailed(p.Hostname()); c != "" {
		return engine.FailNotFound, c
	}
	return why, code
}
