package tabs

import (
	"slices"
	"strings"
	"testing"

	"projectb/engine"
	"projectb/mockengine"
	"projectb/sites"
)

func actionIDs(n *Notice) []string {
	var ids []string
	for _, a := range n.Actions {
		ids = append(ids, a.ID)
	}
	return ids
}

func TestAFailedLoadGetsANoticeToTryAgain(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://www.gone.test/x")
	m.HandleLoadingChanged(id, true)
	if tab, _ := m.Get(id); tab.Notice != nil {
		t.Fatalf("a notice while loading: %+v", tab.Notice)
	}
	m.HandleLoadingChanged(id, false)
	m.HandleNavigationFailed(id, 1, "https://www.gone.test/x", engine.FailNotFound, "ERR_NAME_NOT_RESOLVED")
	tab, _ := m.Get(id)
	n := tab.Notice
	if n == nil || n.Kind != "failed" || n.Title != "Can't find gone.test" || n.Detail != "ERR_NAME_NOT_RESOLVED" || len(n.Actions) != 1 || n.Actions[0].ID != "reload" || !n.Actions[0].Primary {
		t.Fatalf("notice %+v", n)
	}
	m.NoticeAction(id, "proceed") // not offered: ignored
	m.NoticeAction(id, "reload")
	if e.reloads != 1 {
		t.Fatalf("%d reloads, want only Try again's", e.reloads)
	}
	m.HandleNavigationStarting(id, 1, "https://www.gone.test/x")
	m.HandleNavigationFinished(id, 1, "https://www.gone.test/x")
	if tab, _ := m.Get(id); tab.Notice != nil {
		t.Fatalf("the notice stayed after the page loaded: %+v", tab.Notice)
	}
}

func TestACrashedPageAndABlockedOneGetTheirNotices(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://a.test/")
	m.HandleNavigationFinished(id, 1, "https://a.test/")
	m.HandlePageCrashed(id)
	if tab, _ := m.Get(id); tab.Notice == nil || tab.Notice.Kind != "crashed" || tab.Notice.Actions[0].Title != "Reload" {
		t.Fatalf("crashed: %+v", tab.Notice)
	}
	m.AddGate(func(u string) bool { return u != "https://bad.test/" })
	m.HandleHistoryChanged(id, true, false)
	m.HandleNavigationStarting(id, 1, "https://bad.test/")
	tab, _ := m.Get(id)
	if n := tab.Notice; n == nil || n.Kind != "blocked" || n.Title != "bad.test is blocked" || len(n.Actions) != 1 || n.Actions[0].ID != "back" {
		t.Fatalf("blocked: %+v", n)
	}
}

// passes is whether a notice's Details, which it must have, has the way past, Open anyway.
func passes(n *Notice) bool {
	return n.More != nil && len(n.More.Actions) == 1 && n.More.Actions[0] == NoticeAction{ID: "proceed", Title: "Open anyway"}
}

// Open anyway is in the warning's Details alone, so one press never opens the site.
func TestABadCertificateIsRefusedUntilThePersonPassesItsHost(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	bad := engine.CertificateError{URL: "https://old.test/", Reason: "expired", MainFrame: true, Passable: true}
	load := func(e engine.CertificateError) bool {
		m.HandleNavigationStarting(id, 1, e.URL)
		if m.HandleCertificateError(id, e) {
			m.HandleNavigationFinished(id, 1, e.URL)
			return true
		}
		m.HandleNavigationFailed(id, 1, e.URL, engine.FailTLS, "ERR_CERT_DATE_INVALID")
		return false
	}
	if load(bad) {
		t.Fatal("a bad certificate was let through")
	}
	tab, _ := m.Get(id)
	n := tab.Notice
	if n == nil || n.Kind != "certificate" || n.Title != "old.test's certificate has expired" || n.Detail == "" ||
		!slices.Equal(actionIDs(n), []string{"close"}) || !passes(n) {
		t.Fatalf("notice %+v", n)
	}
	// A subresource of another host with a bad certificate is refused, with no notice.
	if m.HandleCertificateError(id, engine.CertificateError{URL: "https://cdn.test/a.js", Reason: "untrusted", Passable: true}) {
		t.Fatal("a subresource's bad certificate was let through")
	}
	m.NoticeAction(id, "proceed")
	if !load(bad) {
		t.Fatal("refused after Open anyway")
	}
	if tab, _ := m.Get(id); tab.Notice != nil {
		t.Fatalf("notice after it loaded: %+v", tab.Notice)
	}
	// A site that demands a valid certificate can't be passed, and offers no Open anyway.
	strict := engine.CertificateError{URL: "https://bank.test/", Reason: "wrong-host", MainFrame: true}
	if load(strict) {
		t.Fatal("a strict site's bad certificate was let through")
	}
	tab, _ = m.Get(id)
	if n := tab.Notice; slices.Contains(actionIDs(n), "proceed") || passes(n) {
		t.Fatalf("a strict site offers Open anyway: %+v, %+v", n, n.More)
	}
	m.NoticeAction(id, "proceed")
	if load(strict) {
		t.Fatal("Open anyway, which a strict site doesn't offer, let it through")
	}
}

// loadsEngine records the addresses loaded.
type loadsEngine struct {
	fakeEngine
	loaded []string
}

func (f *loadsEngine) LoadURL(_ engine.TabID, u string) { f.loaded = append(f.loaded, u) }

// A site the Safe Browsing lists name is refused, and its notice says why and which list
// said so, with Go back first; Open anyway lets its host through until the app quits and
// loads it again.
func TestADangerousSiteIsRefusedUntilThePersonOpensItAnyway(t *testing.T) {
	e := &loadsEngine{}
	m := oneWindow(e)
	id := m.Create(1)
	asked := 0
	m.SetDanger(func(u string) (Danger, bool) {
		asked++
		switch hostOf(u) {
		case "steal.test":
			return Danger{Kind: "phishing", List: "Phishing URL Blocklist"}, true
		case "harm.test":
			return Danger{Kind: "malware", List: "URLhaus filter"}, true
		}
		return Danger{}, false
	})
	m.HandleNavigationStarting(id, 1, "https://good.test/")
	m.HandleNavigationFinished(id, 1, "https://good.test/")
	m.HandleHistoryChanged(id, true, false)
	if got := m.HandleNavigationStarting(id, 2, "https://www.steal.test/login"); got != engine.NavigationBlock {
		t.Fatalf("a phishing site: %v", got)
	}
	tab, _ := m.Get(id)
	n := tab.Notice
	if n == nil || n.Kind != "unsafe" || n.Title != "steal.test may be trying to steal your information" ||
		n.Detail != "Phishing URL Blocklist lists it as a phishing site." {
		t.Fatalf("notice %+v", n)
	}
	if ids := actionIDs(n); len(ids) != 1 || ids[0] != "back" || !n.Actions[0].Primary || n.Actions[0].Title != "Go back" || !passes(n) ||
		n.More.Text != "Sites like this copy a real one to collect passwords and card numbers. If you open it, don't type anything there." {
		t.Fatalf("actions %+v, %+v", n.Actions, n.More)
	}
	if tab.Blocked {
		t.Fatal("a dangerous site is a blocked one")
	}
	if d := tab.Danger; d == nil || *d != (Danger{Kind: "phishing", List: "Phishing URL Blocklist"}) {
		t.Fatalf("the refused tab's danger %+v", d)
	}
	m.HandleNavigationStarting(id, 3, "https://harm.test/")
	if tab, _ := m.Get(id); tab.Notice == nil || tab.Notice.Title != "harm.test may harm your device" ||
		tab.Notice.More.Text != "Sites like this can put harmful software on your device. If you open it, don't download anything from it." {
		t.Fatalf("malware: %+v", tab.Notice)
	}

	m.NoticeAction(id, "proceed")
	if len(e.loaded) != 1 || e.loaded[0] != "https://harm.test/" {
		t.Fatalf("Open anyway loaded %v", e.loaded)
	}
	if got := m.HandleNavigationStarting(id, 4, "https://harm.test/other"); got != engine.NavigationProceed {
		t.Fatalf("after Open anyway: %v", got)
	}
	m.HandleNavigationFinished(id, 4, "https://harm.test/other")
	if tab, _ := m.Get(id); tab.Notice != nil {
		t.Fatalf("notice after Open anyway: %+v", tab.Notice)
	}
	// Opened anyway, its pages are still dangerous, for the address field's Dangerous.
	if tab, _ := m.Get(id); tab.Danger == nil || *tab.Danger != (Danger{Kind: "malware", List: "URLhaus filter"}) {
		t.Fatalf("danger after Open anyway: %+v", tab.Danger)
	}
	// The other host is still refused, and asked again.
	before := asked
	if got := m.HandleNavigationStarting(id, 5, "https://steal.test/"); got != engine.NavigationBlock || asked != before+1 {
		t.Fatalf("another host: %v", got)
	}
	// A site the lists don't name has none.
	m.HandleNavigationStarting(id, 6, "https://good.test/")
	if tab, _ := m.Get(id); tab.Danger != nil {
		t.Fatalf("a good site's danger %+v", tab.Danger)
	}
}

// A dangerous site in a tab with nothing to go back to still has a safe answer first:
// Close tab, which closes it.
func TestUnsafeNoticeWithNothingBehind(t *testing.T) {
	e := &loadsEngine{}
	m := oneWindow(e)
	id := m.Create(1)
	m.SetDanger(func(u string) (Danger, bool) {
		return Danger{Kind: "malware", List: "URLhaus filter"}, hostOf(u) == "harm.test"
	})
	if got := m.HandleNavigationStarting(id, 1, "https://harm.test/"); got != engine.NavigationBlock {
		t.Fatalf("a malware site: %v", got)
	}
	tab, _ := m.Get(id)
	n := tab.Notice
	if ids := actionIDs(n); n == nil || len(ids) != 1 || ids[0] != "close" || !n.Actions[0].Primary || n.Actions[0].Title != "Close tab" || !passes(n) {
		t.Fatalf("actions %+v", n)
	}
	m.NoticeAction(id, "close")
	if _, ok := m.Get(id); ok {
		t.Fatal("Close tab left the tab open")
	}
}

// A dangerous site is stopped in a frame of any page, the tab left as it was; opened anyway in a
// tab, it is let in the frames of its own pages, and of no other's.
func TestADangerousSiteIsStoppedInAFrame(t *testing.T) {
	m := oneWindow(&loadsEngine{})
	id := m.Create(1)
	const page, harm, steal = "https://good.test/", "https://harm.test/framed", "https://steal.test/?a=<b>"
	if got := m.HandleFrameStarting(id, page, harm); got != "" {
		t.Fatalf("with no lists: %q", got)
	}
	m.SetDanger(func(u string) (Danger, bool) {
		kind, ok := map[string]string{"harm.test": "malware", "steal.test": "phishing", "odd.test": "other"}[hostOf(u)]
		return Danger{Kind: kind, List: "a list"}, ok
	})
	m.HandleNavigationStarting(id, 1, page)
	m.HandleNavigationFinished(id, 1, page)
	for u, title := range map[string]string{
		harm: "harm.test may harm your device", steal: "steal.test may be trying to steal your information",
		"https://odd.test/": "odd.test may harm your device",
	} {
		got := m.HandleFrameStarting(id, page, u)
		if !strings.Contains(got, ">"+title+". ") || !strings.Contains(got, "Project B stopped it from loading here.") || strings.Contains(got, "<b>") {
			t.Fatalf("%s: %q", u, got)
		}
		for _, left := range []string{"TITLE", "SURFACE", "TEXT", "MUTED", "LINE", "DANGER", "TALL", "LOW", "light-dark(,"} {
			if strings.Contains(got, left) {
				t.Fatalf("%s left in %q", left, got)
			}
		}
	}
	m.HandleFrameStarting(id, page, harm)
	if tab, _ := m.Get(id); tab.Notice != nil || tab.Danger != nil || tab.FramesStopped != 4 || len(tab.StoppedSites) != 3 {
		t.Fatalf("the tab around the frames: notice %+v, danger %+v, %d stopped, of %q", tab.Notice, tab.Danger, tab.FramesStopped, tab.StoppedSites)
	}
	if got := m.HandleFrameStarting(id, page, "https://fine.test/"); got != "" {
		t.Fatalf("a site no list names: %q", got)
	}
	m.HandleNavigationStarting(id, 2, page+"next")
	m.HandleNavigationFinished(id, 2, page+"next")
	if tab, _ := m.Get(id); tab.FramesStopped != 0 || tab.StoppedSites != nil {
		t.Fatalf("the count outlived its page: %d, %q", tab.FramesStopped, tab.StoppedSites)
	}
	m.HandleNavigationStarting(id, 3, harm)
	m.NoticeAction(id, "proceed")
	if got := m.HandleFrameStarting(id, "https://harm.test/", harm); got != "" {
		t.Fatalf("opened anyway, in its own page: %q", got)
	}
	if m.HandleFrameStarting(id, page, harm) == "" || m.HandleFrameStarting(id, "https://harm.test/", steal) == "" {
		t.Fatal("opened anyway, it is let in another site's page, or lets another dangerous site in its own")
	}
}

// A dangerous site's file is refused by its own address or one it was redirected through; opened
// anyway in a tab, the site gives its files to its own pages and to the tab that went to it.
func TestADangerousSitesFile(t *testing.T) {
	m := oneWindow(&loadsEngine{})
	id, other := m.Create(1), m.Create(1)
	const page, harm = "https://good.test/", "https://harm.test/a.zip"
	m.SetDanger(func(u string) (Danger, bool) {
		return Danger{Kind: "malware", List: "a list"}, hostOf(u) == "harm.test"
	})
	for _, addresses := range [][]string{{harm}, {page, harm}, {harm, page}} {
		if via, why, bad := m.DangerousFile(id, page, addresses...); !bad || via != harm || why != "harm.test may harm your device" {
			t.Fatalf("%v: %q %q %v", addresses, via, why, bad)
		}
	}
	if _, _, bad := m.DangerousFile(id, page, page+"b.zip"); bad {
		t.Fatal("a file no list names is refused")
	}
	m.HandleNavigationStarting(id, 1, harm)
	m.NoticeAction(id, "proceed")
	m.HandleNavigationStarting(id, 2, harm)
	for _, c := range []struct {
		tab    engine.TabID
		page   string
		refuse bool
	}{{id, "", false}, {other, "https://harm.test/", false}, {other, page, true}, {0, "", true}} {
		if _, _, bad := m.DangerousFile(c.tab, c.page, harm); bad != c.refuse {
			t.Errorf("opened anyway, for tab %d on %q: refused %v", c.tab, c.page, bad)
		}
	}
	m.HandleNavigationStarting(id, 3, page)
	if _, _, bad := m.DangerousFile(id, page, harm); !bad {
		t.Fatal("the tab went on to another site and still gets the file")
	}
}

// A long name loses its start, never the end that says whose it is.
func TestALongNameKeepsItsEnd(t *testing.T) {
	for name, want := range map[string]string{
		"phishing.example":                    "phishing.example",
		"a-rather-long-name.phishing.example": "…-name.phishing.example",
		strings.Repeat("a", 40) + ".example":  "…" + strings.Repeat("a", 15) + ".example",
	} {
		if got := nameEnd(name, 24); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestAQUICFailureOffersHTTP3OffForItsSite(t *testing.T) {
	e := &fakeEngine{}
	m := oneWindow(e)
	var off []string
	m.OnHTTP3Off(func(u string) { off = append(off, u) })
	id := m.Create(1)
	fail := func(u, code string) *Notice {
		m.HandleNavigationStarting(id, 1, u)
		m.HandleNavigationFailed(id, 1, u, engine.FailUnreachable, code)
		tab, _ := m.Get(id)
		return tab.Notice
	}
	n := fail("https://media.quic.test/v", "ERR_QUIC_PROTOCOL_ERROR")
	if ids := actionIDs(n); len(ids) != 2 || ids[0] != "reload" || ids[1] != "http3off" || n.Actions[1].Primary || n.Actions[1].Title != "Turn off HTTP/3 for this site" {
		t.Fatalf("notice %+v", n)
	}
	m.NoticeAction(id, "http3off")
	if len(off) != 1 || off[0] != "https://media.quic.test/v" || e.reloads != 1 {
		t.Fatalf("off %v, %d reloads", off, e.reloads)
	}
	for u, code := range map[string]string{
		"https://tcp.test/":  "ERR_CONNECTION_REFUSED",
		"http://plain.test/": "ERR_QUIC_PROTOCOL_ERROR",
	} {
		if ids := actionIDs(fail(u, code)); len(ids) != 1 {
			t.Errorf("%s %s: %v", u, code, ids)
		}
	}
}

// A notice names a site as every shell does, by the engine's name for it: in its own letters,
// or its xn-- form for a lookalike (docs/ux-guide.md, "Site names").
func TestANoticeNamesASiteByTheEnginesName(t *testing.T) {
	sites.SetNamer(mockengine.New().SiteName)
	defer sites.SetNamer(nil)
	for address, want := range map[string]string{
		"https://www.xn--mnchen-3ya.example/": "Can't find münchen.example",
		"https://xn--exmple-4nf.com/":         "Can't find xn--exmple-4nf.com",
	} {
		m := oneWindow(&fakeEngine{})
		id := m.Create(1)
		m.HandleNavigationStarting(id, 1, address)
		m.HandleNavigationFailed(id, 1, address, engine.FailNotFound, "ERR_NAME_NOT_RESOLVED")
		if tab, _ := m.Get(id); tab.Notice == nil || tab.Notice.Title != want {
			t.Errorf("%s: notice %+v, want %q", address, tab.Notice, want)
		}
	}
}
