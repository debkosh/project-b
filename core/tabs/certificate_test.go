package tabs

import (
	"slices"
	"testing"
	"time"

	"projectb/engine"
)

// at sets the time certificates are read against, for one test.
func at(t *testing.T, when time.Time) {
	was := timeNow
	timeNow = func() time.Time { return when }
	t.Cleanup(func() { timeNow = was })
}

func chainFor(host string, from, until time.Time) []engine.Cert {
	return []engine.Cert{
		{Subject: host, Issuer: "Example Issuing CA", IssuerOrg: "Example Trust", NotBefore: float64(from.Unix()), NotAfter: float64(until.Unix()),
			Serial: "0a1b", SHA256: "4a7f19c2", Key: "ecdsa", KeyBits: 256, Names: []string{host}},
		{Subject: "Example Issuing CA", SubjectOrg: "Example Trust", Issuer: "Example Root CA", NotBefore: float64(from.Unix()), NotAfter: float64(until.AddDate(5, 0, 0).Unix()),
			Serial: "02", SHA256: "aa", Key: "rsa", KeyBits: 2048},
	}
}

// loadBad has tab id ask for e's address and, refused, fail as content does.
func loadBad(m *Manager, id engine.TabID, e engine.CertificateError) bool {
	m.HandleNavigationStarting(id, 1, e.URL)
	if m.HandleCertificateError(id, e) {
		m.HandleNavigationFinished(id, 1, e.URL)
		return true
	}
	m.HandleNavigationFailed(id, 1, e.URL, engine.FailTLS, "ERR_CERT_DATE_INVALID")
	return false
}

// A secure page's certificate is the site panel's, worded: names, dates as a person reads
// them, the key, and hex in colon pairs; the chain in order, the site's own first.
func TestASecurePagesCertificateIsWordedForThePanel(t *testing.T) {
	// Late on 30 January in UTC is the 31st east of it: the date is the certificate's own.
	from, until := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC), time.Date(2027, 1, 30, 23, 59, 59, 0, time.UTC)
	at(t, time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://ok.test/")
	m.HandleNavigationFinished(id, 1, "https://ok.test/")
	m.HandleConnectionChanged(id, engine.Connection{State: engine.ConnectionSecure, Chain: chainFor("ok.test", from, until)})
	tab, _ := m.Get(id)
	c := tab.Certificate
	if c == nil || !c.Valid || c.Problem != "" || len(c.Chain) != 2 {
		t.Fatalf("certificate %+v", c)
	}
	leaf := c.Chain[0]
	want := CertView{Name: "ok.test", IssuerName: "Example Issuing CA", IssuerOrg: "Example Trust", ValidFrom: "1 November 2026", ValidUntil: "30 January 2027",
		Names: []string{"ok.test"}, Key: "ECDSA 256-bit", Serial: "0A:1B", SHA256: "4A:7F:19:C2"}
	if leaf.Name != want.Name || leaf.IssuerName != want.IssuerName || leaf.IssuerOrg != want.IssuerOrg || leaf.ValidFrom != want.ValidFrom ||
		leaf.ValidUntil != want.ValidUntil || !slices.Equal(leaf.Names, want.Names) || leaf.Key != want.Key || leaf.Serial != want.Serial ||
		leaf.SHA256 != want.SHA256 || leaf.Expired || leaf.NotYetValid {
		t.Fatalf("leaf %+v, want %+v", leaf, want)
	}
	if c.Chain[1].Name != "Example Issuing CA" || c.Chain[1].Org != "Example Trust" || c.Chain[1].Key != "RSA 2048-bit" {
		t.Fatalf("issuer %+v", c.Chain[1])
	}
	// Plain http has none.
	m.HandleNavigationStarting(id, 2, "http://plain.test/")
	m.HandleNavigationFinished(id, 2, "http://plain.test/")
	m.HandleConnectionChanged(id, engine.Connection{State: engine.ConnectionInsecure, Reason: "not-encrypted"})
	if tab, _ := m.Get(id); tab.Certificate != nil {
		t.Fatalf("http page's certificate %+v", tab.Certificate)
	}
}

// A certificate that failed is the panel's while its notice shows, with the problem, and
// stays so once the person opens the site anyway.
func TestAFailedCertificateIsShownBeforeAndAfterOpenAnyway(t *testing.T) {
	from, until := time.Date(2015, 4, 9, 12, 0, 0, 0, time.UTC), time.Date(2015, 4, 12, 23, 59, 59, 0, time.UTC)
	at(t, time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	bad := engine.CertificateError{URL: "https://old.test/", Reason: "expired", MainFrame: true, Passable: true, Chain: chainFor("old.test", from, until)}
	if loadBad(m, id, bad) {
		t.Fatal("let through")
	}
	tab, _ := m.Get(id)
	if c := tab.Certificate; c == nil || c.Valid || c.Problem != "Expired on 12 April 2015" || !c.Chain[0].Expired {
		t.Fatalf("with the notice: %+v", c)
	}
	m.NoticeAction(id, "proceed")
	if !loadBad(m, id, bad) {
		t.Fatal("refused after Open anyway")
	}
	m.HandleConnectionChanged(id, engine.Connection{State: engine.ConnectionInsecure, Reason: "certificate", Chain: bad.Chain})
	tab, _ = m.Get(id)
	if c := tab.Certificate; c == nil || c.Valid || c.Problem != "Expired on 12 April 2015" {
		t.Fatalf("opened anyway: %+v", c)
	}
}

// A wrong clock is the device's, not the site's: its own notice, with the date the device
// says, Set date and time and Try again, and no Open anyway even where content would allow
// one. Without settings to open, as on Linux, Try again is the primary.
func TestAWrongClockHasItsOwnNoticeAndNoOpenAnyway(t *testing.T) {
	at(t, time.Date(2025, 1, 3, 9, 0, 0, 0, time.Local))
	m := oneWindow(&fakeEngine{})
	opened := 0
	m.OnDateSettings(func() { opened++ })
	id := m.Create(1)
	e := engine.CertificateError{URL: "https://example.test/", Reason: "clock-behind", MainFrame: true, Passable: true}
	if loadBad(m, id, e) {
		t.Fatal("let through")
	}
	tab, _ := m.Get(id)
	n := tab.Notice
	want := "This device says it's 3 January 2025, so example.test's secure connection can't be checked. Set the right date and time, then try again."
	if n == nil || n.Kind != "clock" || n.Title != "Your clock is behind" || n.Detail != want || !slices.Equal(actionIDs(n), []string{"datetime", "reload"}) || !n.Actions[0].Primary {
		t.Fatalf("notice %+v", n)
	}
	m.NoticeAction(id, "datetime")
	if opened != 1 {
		t.Fatalf("date settings opened %d times", opened)
	}
	// Passing a clock error is never offered, nor done.
	m.NoticeAction(id, "proceed")
	if loadBad(m, id, e) {
		t.Fatal("a wrong clock's error was passed")
	}
	m.OnDateSettings(nil)
	e.Reason = "clock-ahead"
	loadBad(m, id, e)
	tab, _ = m.Get(id)
	if n := tab.Notice; n.Title != "Your clock is ahead" || !slices.Equal(actionIDs(n), []string{"reload"}) || !n.Actions[0].Primary {
		t.Fatalf("without settings: %+v", n)
	}
}

// A certificate for the site's www. name offers that name first, the safe way on; Go back
// and Open anyway follow, and the www. action loads the same path there.
func TestAWrongHostOffersTheNameItsCertificateIsFor(t *testing.T) {
	e := &loadsEngine{}
	m := oneWindow(e)
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://start.test/")
	m.HandleNavigationFinished(id, 1, "https://start.test/")
	m.HandleHistoryChanged(id, false, false)
	bad := engine.CertificateError{URL: "https://example.test/a?b=1", Reason: "wrong-host", MainFrame: true, Passable: true, OtherHost: "www.example.test"}
	m.HandleHistoryChanged(id, true, false)
	loadBad(m, id, bad)
	tab, _ := m.Get(id)
	n := tab.Notice
	if n == nil || n.Title != "example.test's certificate is for another site" ||
		n.Detail != "It's for www.example.test. This could be a mistake by the site, or someone pretending to be it." ||
		!slices.Equal(actionIDs(n), []string{"www", "back", "proceed"}) || n.Actions[0].Title != "Go to www.example.test" || !n.Actions[0].Primary || n.Actions[1].Primary {
		t.Fatalf("notice %+v", n)
	}
	m.NoticeAction(id, "www")
	if len(e.loaded) == 0 || e.loaded[len(e.loaded)-1] != "https://www.example.test/a?b=1" {
		t.Fatalf("loaded %v", e.loaded)
	}
}

// Chromium's other reasons each have their words; interception software's notice names the
// software, not the site, and can't be passed.
func TestChromiumsReasonsAreWorded(t *testing.T) {
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	for reason, title := range map[string]string{
		"not-yet-valid": "new.test's certificate isn't valid yet",
		"untrusted":     "new.test's certificate isn't from an authority this device trusts",
		"weak":          "new.test's certificate uses weak security",
		"interception":  "Software on this device is reading your secure connections",
		"something":     "new.test's certificate isn't valid",
	} {
		loadBad(m, id, engine.CertificateError{URL: "https://new.test/", Reason: reason, MainFrame: true, Passable: reason != "interception"})
		tab, _ := m.Get(id)
		if tab.Notice == nil || tab.Notice.Kind != "certificate" || tab.Notice.Title != title {
			t.Errorf("%s: %+v", reason, tab.Notice)
		}
		if reason == "interception" && slices.Contains(actionIDs(tab.Notice), "proceed") {
			t.Errorf("interception offers Open anyway")
		}
	}
}

// A certificate that fails after a secure page is the failed one, not the page's before it;
// and a load that fails for another reason leaves no certificate behind. A date is the
// certificate's own, in UTC, wherever the device is: 12 April ends on the 13th in India.
func TestTheCertificateShownIsTheAddresssOwn(t *testing.T) {
	was := time.Local
	time.Local = time.FixedZone("IST", 5*3600+1800)
	t.Cleanup(func() { time.Local = was })
	at(t, time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	m.HandleNavigationStarting(id, 1, "https://ok.test/")
	m.HandleNavigationFinished(id, 1, "https://ok.test/")
	m.HandleConnectionChanged(id, engine.Connection{State: engine.ConnectionSecure, Chain: chainFor("ok.test", time.Now().AddDate(0, -1, 0), time.Now().AddDate(0, 2, 0))})
	expired := chainFor("old.test", time.Date(2015, 4, 9, 12, 0, 0, 0, time.UTC), time.Date(2015, 4, 12, 23, 59, 59, 0, time.UTC))
	loadBad(m, id, engine.CertificateError{URL: "https://old.test/", Reason: "expired", MainFrame: true, Passable: true, Chain: expired})
	tab, _ := m.Get(id)
	if c := tab.Certificate; c == nil || c.Chain[0].Name != "old.test" || c.Problem != "Expired on 12 April 2015" || c.Chain[0].ValidUntil != "12 April 2015" {
		t.Fatalf("after a secure page, the failed certificate: %+v", c)
	}
	m.HandleNavigationStarting(id, 2, "https://ok.test/")
	m.HandleNavigationFinished(id, 2, "https://ok.test/")
	m.HandleConnectionChanged(id, engine.Connection{State: engine.ConnectionSecure, Chain: chainFor("ok.test", time.Now().AddDate(0, -1, 0), time.Now().AddDate(0, 2, 0))})
	m.HandleNavigationStarting(id, 3, "https://down.test/")
	m.HandleNavigationFailed(id, 3, "https://down.test/", engine.FailUnreachable, "ERR_CONNECTION_REFUSED")
	if tab, _ := m.Get(id); tab.Certificate != nil {
		t.Fatalf("a failed load kept the page before's certificate: %+v", tab.Certificate)
	}
}
