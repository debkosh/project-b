package tabs

import (
	"strings"
	"testing"
	"time"

	"projectb/engine"
)

// fakeHTTPS is an HTTPS first policy: every http address is tried but an allowed host's.
type fakeHTTPS struct {
	warn    bool
	allowed map[string]bool // workspace + " " + host
}

func (p *fakeHTTPS) Try(ws, u string) bool { return !p.allowed[ws+" "+hostOf(u)] }
func (p *fakeHTTPS) Warn() bool            { return p.warn }
func (p *fakeHTTPS) Allow(ws, u string)    { p.allowed[ws+" "+hostOf(u)] = true }
func (p *fakeHTTPS) Until(ws, u string) time.Time {
	if p.allowed[ws+" "+hostOf(u)] {
		return time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	}
	return time.Time{}
}

// A web tab's http navigation is tried over https first; its https address and our pages
// are let through as they are.
func TestAnHTTPNavigationIsTriedOverHTTPSFirst(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	if got := m.HandleNavigationStarting(id, 1, "http://plain.example.com/menu"); got != engine.NavigationProceed {
		t.Fatalf("with no policy: %v", got)
	}
	m.SetHTTPSFirst(&fakeHTTPS{warn: true, allowed: map[string]bool{}})
	if got := m.HandleNavigationStarting(id, 2, "http://plain.example.com/menu"); got != engine.NavigationUpgrade {
		t.Fatalf("an http address: %v", got)
	}
	if got := m.HandleNavigationStarting(id, 2, "https://plain.example.com/menu"); got != engine.NavigationProceed {
		t.Fatalf("its https try: %v", got)
	}
	if tab, _ := m.Get(id); tab.URL != "https://plain.example.com/menu" {
		t.Fatalf("the field shows %q while it tries https", tab.URL)
	}
	m.AddGate(func(u string) bool { return !strings.Contains(u, "bad.example.com") })
	if got := m.HandleNavigationStarting(id, 3, "http://bad.example.com/"); got != engine.NavigationBlock {
		t.Fatalf("a blocked http address: %v", got)
	}
}

// With the warning on, a site with only http is stopped and its notice asks: Go back first,
// Continue to site, which allows its host in the tab's workspace and loads it over http.
func TestASiteWithOnlyHTTPAsksFirst(t *testing.T) {
	e := &loadsEngine{}
	m := oneWindow(e)
	p := &fakeHTTPS{warn: true, allowed: map[string]bool{}}
	m.SetHTTPSFirst(p)
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://good.example.com/")
	m.HandleNavigationFinished(id, 1, "https://good.example.com/")
	m.HandleHistoryChanged(id, true, false)

	m.HandleNavigationStarting(id, 2, "http://www.old.example.com/menu")
	m.HandleNavigationStarting(id, 2, "https://www.old.example.com/menu")
	if m.HandleHTTPSFailed(id, 2, "http://www.old.example.com/menu", engine.HTTPSCertificate) {
		t.Fatal("loaded over http with the warning on")
	}
	tab, _ := m.Get(id)
	n := tab.Notice
	if tab.URL != "http://www.old.example.com/menu" || n == nil || n.Kind != "http" || n.Title != "old.example.com doesn't support a secure connection" ||
		n.Detail != "Others on this network could see or change what you send and what the site shows you. On public Wi-Fi, it's safest to visit later." {
		t.Fatalf("%q notice %+v", tab.URL, n)
	}
	if ids := actionIDs(n); len(ids) != 2 || ids[0] != "back" || !n.Actions[0].Primary || ids[1] != "proceed" || n.Actions[1].Title != "Continue to site" || n.Actions[1].Primary {
		t.Fatalf("actions %+v", n.Actions)
	}
	// The blocked load's failure, which follows, leaves the notice as it is.
	m.HandleLoadingChanged(id, false)
	m.HandleNavigationFailed(id, 2, "http://www.old.example.com/menu", engine.FailBlocked, "ERR_BLOCKED_BY_CLIENT")
	if tab, _ := m.Get(id); tab.Notice == nil || tab.Notice.Kind != "http" {
		t.Fatalf("after the failure: %+v", tab.Notice)
	}

	m.NoticeAction(id, "proceed")
	if len(e.loaded) != 1 || e.loaded[0] != "http://www.old.example.com/menu" || p.Try(tab.Workspace, "http://www.old.example.com/") {
		t.Fatalf("Continue loaded %v, allowed %v", e.loaded, p.allowed)
	}
	if got := m.HandleNavigationStarting(id, 3, "http://www.old.example.com/menu"); got != engine.NavigationProceed {
		t.Fatalf("after Continue: %v", got)
	}
	m.HandleNavigationFinished(id, 3, "http://www.old.example.com/menu")
	tab, _ = m.Get(id)
	if tab.Notice != nil || tab.HTTPAllowedUntil != time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC).UnixMilli() {
		t.Fatalf("after Continue: notice %+v, until %d", tab.Notice, tab.HTTPAllowedUntil)
	}
}

// With nothing to go back to, Continue to site is the notice's one answer, and not filled.
func TestHTTPNoticeWithNothingBehind(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	m.SetHTTPSFirst(&fakeHTTPS{warn: true, allowed: map[string]bool{}})
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "http://old.example.com/")
	m.HandleHTTPSFailed(id, 1, "http://old.example.com/", engine.HTTPSTimeout)
	tab, _ := m.Get(id)
	if n := tab.Notice; n == nil || len(n.Actions) != 1 || n.Actions[0].ID != "proceed" || n.Actions[0].Primary {
		t.Fatalf("notice %+v", n)
	}
}

// With the warning off, a site with only http loads over http with no word, and its host is
// allowed.
func TestWithTheWarningOffASiteWithOnlyHTTPLoads(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	p := &fakeHTTPS{allowed: map[string]bool{}}
	m.SetHTTPSFirst(p)
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "http://old.example.com/")
	tab, _ := m.Get(id)
	if !m.HandleHTTPSFailed(id, 1, "http://old.example.com/", engine.HTTPSError) || p.Try(tab.Workspace, "http://old.example.com/") {
		t.Fatalf("not loaded over http, allowed %v", p.allowed)
	}
	m.HandleNavigationFinished(id, 1, "http://old.example.com/")
	if tab, _ := m.Get(id); tab.Notice != nil || tab.URL != "http://old.example.com/" {
		t.Fatalf("%q notice %+v", tab.URL, tab.Notice)
	}
}

// An http address is never secure: while the address is a site with only http, under its
// notice or loading after Continue to site, the https page still shown before it doesn't
// lend it its connection; Go back to that page is secure again, with no word from the
// engine, whose page never changed.
func TestAnHTTPAddressIsNeverSecure(t *testing.T) {
	m := oneWindow(&loadsEngine{})
	m.SetHTTPSFirst(&fakeHTTPS{warn: true, allowed: map[string]bool{}})
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://good.example.com/")
	m.HandleNavigationFinished(id, 1, "https://good.example.com/")
	m.HandleConnectionChanged(id, engine.Connection{State: engine.ConnectionSecure})
	m.HandleNavigationStarting(id, 2, "http://old.example.com/")
	m.HandleNavigationStarting(id, 2, "https://old.example.com/")
	m.HandleHTTPSFailed(id, 2, "http://old.example.com/", engine.HTTPSTimeout)
	if tab, _ := m.Get(id); tab.Connection != "insecure" || tab.ConnectionNote == "" {
		t.Fatalf("under the notice: %q %q", tab.Connection, tab.ConnectionNote)
	}
	m.NoticeAction(id, "proceed")
	m.HandleNavigationStarting(id, 3, "http://old.example.com/")
	if tab, _ := m.Get(id); tab.URL != "http://old.example.com/" || tab.Notice != nil || tab.Connection != "insecure" {
		t.Fatalf("after Continue, before it commits: %q %+v %q", tab.URL, tab.Notice, tab.Connection)
	}
	m.HandleNavigationFinished(id, 4, "https://good.example.com/")
	if tab, _ := m.Get(id); tab.Connection != "secure" {
		t.Fatalf("back on the https page: %q", tab.Connection)
	}
}
