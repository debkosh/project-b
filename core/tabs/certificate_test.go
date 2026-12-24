package tabs

import (
	"slices"
	"strings"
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
		!slices.Equal(actionIDs(n), []string{"www", "back"}) || !passes(n) || n.Actions[0].Title != "Go to www.example.test" || !n.Actions[0].Primary || n.Actions[1].Primary {
		t.Fatalf("notice %+v", n)
	}
	if n.More.Text != certificateAdvice {
		t.Errorf("its Details says %q, which the first page says already", n.More.Text)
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
		if reason == "interception" && passes(tab.Notice) {
			t.Errorf("interception offers Open anyway")
		}
	}
}

// The Details of a certificate's warning say what is wrong with it, by reason, from the
// certificate, then what to be careful of; with no way past, that the site can't be opened.
func TestTheDetailsSayWhatIsWrong(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	at(t, now)
	const care = " If you open the site, don't type a password or a card number there."
	const never = " This site can't be opened until its certificate is put right."
	const check = " If this device's date is wrong, put it right first."
	cert := func(from, until time.Time) engine.Cert {
		return engine.Cert{NotBefore: float64(from.Unix()), NotAfter: float64(until.Unix())}
	}
	named := func(names ...string) engine.Cert { return engine.Cert{Subject: "Common Name", Names: names} }
	long := strings.Repeat("a", 30) + ".shop.example.com"
	for _, c := range []struct {
		name, reason string
		leaf         engine.Cert
		strict       bool
		want         string
	}{
		{"expired", "expired", cert(now.AddDate(-12, 0, 0), time.Date(2015, 4, 12, 23, 59, 59, 0, time.UTC)), false, "It expired on 12 April 2015." + care},
		{"just expired", "expired", cert(now.AddDate(-1, 0, 0), now.Add(-30*time.Hour)), false, "It expired on 23 December 2026." + check + care},
		{"expired three days ago", "expired", cert(now.AddDate(-1, 0, 0), now.Add(-72*time.Hour)), false, "It expired on 21 December 2026." + care},
		{"early", "not-yet-valid", cert(time.Date(2027, 4, 12, 0, 0, 0, 0, time.UTC), now.AddDate(2, 0, 0)), false, "It isn't valid until 12 April 2027." + check + care},
		{"wrong host", "wrong-host", named("other.example.com", "third.example.com"), false, "It was issued for other.example.com, not site.test." + care},
		{"wrong host, one old name", "wrong-host", named(), false, "It was issued for Common Name, not site.test." + care},
		{"wrong host, no name", "wrong-host", engine.Cert{SHA256: "00"}, false, "It was issued for another site." + care},
		{"wrong host, a long name", "wrong-host", named(long), false, "It was issued for …" + long[len(long)-39:] + ", not site.test." + care},
		{"wrong host, strict", "wrong-host", named("other.example.com"), true, "It was issued for other.example.com, not site.test." + never},
		{"untrusted", "untrusted", engine.Cert{Issuer: "Example Root"}, false, "It was issued by Example Root, which this device doesn't know." + care},
		{"untrusted, no name", "untrusted", engine.Cert{SHA256: "00"}, false, "This device doesn't know who issued it." + care},
		{"untrusted, a long name", "untrusted", engine.Cert{Issuer: strings.Repeat("b", 60)}, false, "It was issued by " + strings.Repeat("b", 39) + "…, which this device doesn't know." + care},
		{"untrusted, a name that turns the text", "untrusted", engine.Cert{Issuer: "Good\u202e \nRoot\x07"}, false, "It was issued by Good Root, which this device doesn't know." + care},
		{"weak", "weak", engine.Cert{}, false, "It's signed in an old way that can be forged." + care},
		{"invalid", "invalid", engine.Cert{}, false, "It has a mistake in it, so it can't be checked." + care},
		{"revoked", "revoked", engine.Cert{}, true, "Whoever issued it has cancelled it." + never},
		{"interception", "interception", engine.Cert{}, true, "Sites can't be opened securely until that software is removed or put right."},
	} {
		m := oneWindow(&fakeEngine{})
		id := m.Create(1)
		loadBad(m, id, engine.CertificateError{URL: "https://site.test/", Reason: c.reason, MainFrame: true, Passable: !c.strict, Chain: []engine.Cert{c.leaf}})
		tab, _ := m.Get(id)
		if n := tab.Notice; n == nil || n.More == nil || n.More.Text != c.want || passes(n) == c.strict {
			t.Errorf("%s: %+v, more %+v", c.name, n, n.More)
		}
	}
	// With no certificate to read, only what to be careful of.
	m := oneWindow(&fakeEngine{})
	id := m.Create(1)
	loadBad(m, id, engine.CertificateError{URL: "https://site.test/", Reason: "expired", MainFrame: true, Passable: true})
	if tab, _ := m.Get(id); tab.Notice.More.Text != care[1:] {
		t.Errorf("no certificate: %+v", tab.Notice.More)
	}
	// A wrong clock has no Details: its page says what to do.
	loadBad(m, id, engine.CertificateError{URL: "https://site.test/", Reason: "clock-behind", MainFrame: true, Passable: true})
	if tab, _ := m.Get(id); tab.Notice.Kind != "clock" || tab.Notice.More != nil {
		t.Errorf("a wrong clock: %+v", tab.Notice)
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
