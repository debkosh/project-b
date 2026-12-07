// Package httpsfirst is HTTPS first's part in Go (docs/https-first.md): which http
// navigations the engine tries over https first, and the hosts a person allowed over http,
// each workspace's own, for 15 days from their last visit, as Chrome keeps them. The list is
// the profile's, kept in https.json in its folder.
package httpsfirst

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"projectb/timeline"
)

// Keep is how long a host stays allowed after its last visit: Chrome's
// kHTTPSFirstModeBypassExpirationInSeconds.
const Keep = 15 * 24 * time.Hour

// Tried is whether an http address is tried over https first: one on the public internet,
// asked for on the default port. Not localhost, an IP address, a name of one label
// (router), nor one under a suffix no public certificate can have (.local, .internal,
// .test), and not one with a port of its own, as Chromium's HTTPS-Upgrades leaves them; the
// engine checks the same with Chromium's own rules.
func Tried(u string) bool {
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "http" || p.Port() != "" && p.Port() != "80" {
		return false
	}
	return Public(p.Hostname())
}

// Public is whether host could have a public certificate, as Tried has it.
func Public(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return false
	}
	// A suffix the list doesn't know comes back as the last label, not ICANN's.
	suffix, icann := publicsuffix.PublicSuffix(host)
	return icann || strings.Contains(suffix, ".")
}

// Allowed is the hosts allowed over http, by workspace ("" the profile's own storage).
type Allowed struct {
	path string
	// hosts is workspace → host → the Unix time it was last allowed or visited.
	hosts     map[string]map[string]int64
	now       func() time.Time
	onChanged []func()
}

// New reads the list kept in the profile folder dir.
func New(dir string) *Allowed {
	a := &Allowed{path: filepath.Join(dir, "https.json"), hosts: map[string]map[string]int64{}, now: time.Now}
	b, err := os.ReadFile(a.path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		timeline.Errorf("https first: %v", err)
	default:
		if err := json.Unmarshal(b, &a.hosts); err != nil {
			timeline.Errorf("https first: %s: %v", a.path, err)
			a.hosts = map[string]map[string]int64{}
		}
	}
	return a
}

// SetClock is for tests: the list's time.
func (a *Allowed) SetClock(now func() time.Time) { a.now = now }

// OnChanged calls f whenever a host is allowed, removed or lapses.
func (a *Allowed) OnChanged(f func()) { a.onChanged = append(a.onChanged, f) }

func key(host string) string { return strings.TrimSuffix(strings.ToLower(host), ".") }

// Until is the day host stops being allowed in workspace, and whether it is allowed now.
func (a *Allowed) Until(workspace, host string) (time.Time, bool) {
	at, ok := a.hosts[workspace][key(host)]
	if !ok {
		return time.Time{}, false
	}
	until := time.Unix(at, 0).Add(Keep)
	return until, a.now().Before(until)
}

// Visit is whether host is allowed in workspace, and keeps it allowed for Keep from now
// when it is, as Chrome renews a host still in use. A host whose time is up goes.
func (a *Allowed) Visit(workspace, host string) bool {
	_, ok := a.Until(workspace, host)
	switch {
	case ok && a.now().Unix()-a.hosts[workspace][key(host)] >= int64(time.Hour.Seconds()):
		// Renewed at most hourly, so a site's every page doesn't rewrite the file.
		a.hosts[workspace][key(host)] = a.now().Unix()
		a.save()
	case !ok && a.hosts[workspace][key(host)] != 0:
		a.Remove(workspace, host)
	}
	return ok
}

// Allow allows host over http in workspace from now. A host no public certificate can
// have is never warned about, and isn't kept.
func (a *Allowed) Allow(workspace, host string) {
	if !Public(host) {
		return
	}
	if a.hosts[workspace] == nil {
		a.hosts[workspace] = map[string]int64{}
	}
	a.hosts[workspace][key(host)] = a.now().Unix()
	a.save()
}

// Remove forgets host in workspace: its next visit is tried over https again.
func (a *Allowed) Remove(workspace, host string) {
	if _, ok := a.hosts[workspace][key(host)]; !ok {
		return
	}
	delete(a.hosts[workspace], key(host))
	if len(a.hosts[workspace]) == 0 {
		delete(a.hosts, workspace)
	}
	a.save()
}

// Clear forgets every host allowed or visited since the Unix time since, every one for 0,
// as Clear browsing data's site data does.
func (a *Allowed) Clear(since int64) {
	gone := false
	for ws, hosts := range a.hosts {
		for h, at := range hosts {
			if at >= since {
				delete(hosts, h)
				gone = true
			}
		}
		if len(hosts) == 0 {
			delete(a.hosts, ws)
		}
	}
	if gone {
		a.save()
	}
}

// Forget drops a deleted workspace's hosts.
func (a *Allowed) Forget(workspace string) {
	if _, ok := a.hosts[workspace]; ok {
		delete(a.hosts, workspace)
		a.save()
	}
}

func (a *Allowed) save() {
	b, err := json.MarshalIndent(a.hosts, "", "  ")
	if err == nil {
		// A new file renamed over the old, so no crash leaves half of one.
		tmp := a.path + ".tmp"
		if err = os.WriteFile(tmp, append(bytes.TrimSpace(b), '\n'), 0o600); err == nil {
			err = os.Rename(tmp, a.path)
		}
	}
	if err != nil {
		timeline.Errorf("https first: %v", err)
	}
	for _, f := range a.onChanged {
		f()
	}
}
