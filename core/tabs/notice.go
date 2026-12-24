package tabs

import (
	"html"
	"net/url"
	"slices"
	"strings"

	"projectb/engine"
	"projectb/sites"
	"projectb/tones"
)

// A tab's notice (docs/daily-driver.md): what a shell draws over a page that has nothing to
// show, because it failed to load, crashed, was blocked or has a bad certificate, and what
// the person can do about it. Go words it; the shell draws it and sends back the action.

// Notice is what a tab shows in place of its page.
type Notice struct {
	// Kind is "failed", "crashed", "blocked", "certificate", "clock" (a certificate that
	// failed because this device's clock is wrong), "unsafe" or "http", a site with only
	// http (https.go).
	Kind string `json:"kind"`
	// Title is one plain sentence; Detail a second line, "" for none.
	Title   string         `json:"title"`
	Detail  string         `json:"detail,omitempty"`
	Actions []NoticeAction `json:"actions"`
	// More is what a warning's Details opens, nil for a notice with none. The way past a
	// certificate's or a dangerous site's warning is in it and nowhere else, so nobody opens
	// the site with one press (docs/cert-error-page.md).
	More *NoticeMore `json:"more,omitempty"`
}

// NoticeMore is a warning's Details: what is wrong in one or two sentences, and the way past,
// "proceed", when there is one. A certificate's has View certificate too, which is the shell's.
type NoticeMore struct {
	Text    string         `json:"text"`
	Actions []NoticeAction `json:"actions"`
}

// NoticeAction is one thing the person can do: "reload", "back", "close", "proceed",
// "details", the report of a failed load or a crash (docs/crash-and-error-reports.md),
// "http3off", HTTP/3 off for the site (docs/http3.md), "www", the site under the other name
// its certificate is for, or "datetime", the OS's date and time settings
// (docs/cert-error-page.md).
type NoticeAction struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Primary bool   `json:"primary,omitempty"`
}

// certificate is a tab's certificate error: the address that had it, why, whether the
// person may pass it, the www. name the certificate is for instead, if one, and its chain.
type certificate struct {
	url       string
	reason    string
	passable  bool
	otherHost string
	chain     []engine.Cert
}

// certificateTitles say what is wrong with a site's certificate, after its host, by reason
// (Chromium's classification, components/ssl_errors). A wrong clock and interception
// software have titles of their own, as they aren't the site's doing.
var certificateTitles = map[string]string{
	"expired":       "'s certificate has expired",
	"not-yet-valid": "'s certificate isn't valid yet",
	"untrusted":     "'s certificate isn't from an authority this device trusts",
	"wrong-host":    "'s certificate is for another site",
	"revoked":       "'s certificate was revoked",
	"weak":          "'s certificate uses weak security",
	"invalid":       "'s certificate isn't valid",
	"clock-behind":  "",
	"clock-ahead":   "",
	"interception":  "",
}

// interceptionTitle is the notice of a certificate known interception software made.
const interceptionTitle = "Software on this device is reading your secure connections"

// interceptionDetail is what it means.
const interceptionDetail = "Something installed on this device, often security or network software, is stepping into secure connections. Sites can't be checked while it does."

// clockTitles name a wrong clock, by reason.
var clockTitles = map[string]string{
	"clock-behind": "Your clock is behind",
	"clock-ahead":  "Your clock is ahead",
}

// certificateDetail is what a certificate warning means, under its title.
const certificateDetail = "This may not be the site it says it is, and what you send could be read by someone else."

// hostOf is the host a notice names for an address, without www.
func hostOf(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return u
	}
	return strings.TrimPrefix(p.Host, "www.")
}

// Danger is what the Safe Browsing lists say of a dangerous site (docs/blocking.md): Kind
// "malware" or "phishing", and the title of the list that said so. A tab has it while its
// page is one, refused or opened anyway, for the shells' Dangerous in the address field.
type Danger struct {
	Kind string `json:"kind"`
	List string `json:"list"`
}

// unsafeSite is a tab's refused dangerous site: its address and what the lists say of it.
type unsafeSite struct {
	url string
	Danger
}

// unsafeTitles say what a dangerous site may do, after its host, by kind.
var unsafeTitles = map[string]string{
	"malware":  " may harm your device",
	"phishing": " may be trying to steal your information",
}

// unsafeMore is what a dangerous site's Details says, by kind.
var unsafeMore = map[string]string{
	"malware":  "Sites like this can put harmful software on your device. If you open it, don't download anything from it.",
	"phishing": "Sites like this copy a real one to collect passwords and card numbers. If you open it, don't type anything there.",
}

// openAnyway is the way past a warning.
var openAnyway = NoticeAction{ID: "proceed", Title: "Open anyway"}

// SetDanger gives the tabs the question each web tab's navigation asks, after the policy's
// gates: whether its address is a dangerous site's. One is refused, and the tab's notice
// says so, unless the person chose to open its host anyway since the app started.
func (m *Manager) SetDanger(f func(url string) (Danger, bool)) { m.danger = f }

// isDangerous asks the question for tab t's navigation to u, and keeps a yes for its
// notice. Either way t's Danger is what the lists say of u: a host opened anyway keeps
// what they said of it, as Not secure stays after a certificate is passed.
func (m *Manager) isDangerous(t *Tab, u string) bool {
	if m.danger == nil {
		return false
	}
	if d, ok := m.passedUnsafe[hostOf(u)]; ok {
		t.Danger, t.passing = &d, hostOf(u)
		return false
	}
	d, ok := m.dangerOf(u)
	if !ok {
		return false
	}
	m.unsafe[t.ID] = &unsafeSite{url: address(u), Danger: d}
	t.Danger = &d
	return true
}

// dangerOf is what the lists say of u, of a kind there are words for.
func (m *Manager) dangerOf(u string) (Danger, bool) {
	d, ok := m.danger(u)
	if ok && unsafeTitles[d.Kind] == "" {
		d.Kind = "malware"
	}
	return d, ok
}

// HandleFrameStarting answers the engine about a frame that goes to u inside tab id's page, whose
// address is page: "" lets it, and a dangerous site gets the page the frame shows instead, the
// page around it staying as it is; the tab counts it, for the site panel. A site the person opened anyway in a tab was accepted there
// alone: its frames load in its own pages, and stay stopped in any other's.
func (m *Manager) HandleFrameStarting(id engine.TabID, page, u string) string {
	t := m.tabs[id]
	if t == nil || m.danger == nil {
		return ""
	}
	host := hostOf(u)
	if _, ok := m.passedUnsafe[host]; ok && host == hostOf(page) {
		return ""
	}
	d, ok := m.dangerOf(u)
	if !ok {
		return ""
	}
	name := sites.Name(host)
	t.FramesStopped++
	if short := nameEnd(name, 30); !slices.Contains(t.StoppedSites, short) {
		t.StoppedSites = append(slices.Clone(t.StoppedSites), short)
	}
	m.changed(t)
	return framePage(name, unsafeTitles[d.Kind])
}

// DangerousFile says whether a download of these addresses, its own and those it was redirected
// through, is a dangerous site's: which of them is, and what that site may do, in the notice's
// words. A
// site opened anyway in a tab gives its files to its own pages, page being the address of the one
// that asked, and to the tab id that went to it, as when what was opened is the file itself.
func (m *Manager) DangerousFile(id engine.TabID, page string, addresses ...string) (address, title string, dangerous bool) {
	if m.danger == nil {
		return "", "", false
	}
	for _, u := range addresses {
		host := hostOf(u)
		if _, ok := m.passedUnsafe[host]; ok && (host == hostOf(page) || m.tabs[id] != nil && m.tabs[id].passing == host) {
			continue
		}
		if d, ok := m.dangerOf(u); ok {
			return u, nameEnd(sites.Name(host), 60) + unsafeTitles[d.Kind], true
		}
	}
	return "", "", false
}

// framePage is the page a refused frame shows: the warning's mark, the notice's title, name and
// what it may do, and that we stopped it, light or dark as the page around it. It has nothing to
// press, as that page can lay its own over a frame. A low frame has the words beside the mark, a
// small one three words, or the mark alone; a screen reader has them all at any size.
func framePage(name, may string) string {
	light, dark := tones.Neutral(false), tones.Neutral(true)
	both := func(token string) string { return "light-dark(" + light[token] + "," + dark[token] + ")" }
	return strings.NewReplacer("TITLE", html.EscapeString(name+may), "TALL", breaking(nameEnd(name, 60))+may, "LOW", breaking(nameEnd(name, 32))+may,
		"SURFACE", both("--surface"), "TEXT", both("--text"), "MUTED", both("--muted"), "LINE", both("--line"), "DANGER", both("--danger")).Replace(frameHTML)
}

// nameEnd is a name of at most most letters: a longer one loses its start, as in the address
// field, so its end says whose it is, from a dot or a hyphen where one is near.
func nameEnd(name string, most int) string {
	letters := []rune(name)
	if len(letters) <= most {
		return name
	}
	end := string(letters[len(letters)-most+1:])
	if i := strings.IndexAny(end, ".-"); i >= 0 && i < len(end)/2 {
		end = end[i:]
	}
	return "…" + end
}

// breaking is name as HTML that goes to a new line after a dot or a hyphen first.
func breaking(name string) string {
	return strings.NewReplacer(".", ".<wbr>", "-", "-<wbr>").Replace(html.EscapeString(name))
}

const frameHTML = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="color-scheme" content="light dark"><title>TITLE</title><style>
html,body{height:100%;margin:0}
body{display:flex;flex-direction:column;align-items:center;justify-content:center;gap:8px;box-sizing:border-box;padding:12px;overflow:hidden;border:1px solid LINE;background:SURFACE;color:TEXT;font:.875rem/1.25rem system-ui,sans-serif;text-align:center}
svg{flex:none;width:24px;height:24px;color:DANGER}
div{max-width:24rem;overflow-wrap:anywhere}p{margin:0}
.by{margin-top:8px;color:MUTED;font-size:.75rem;line-height:1rem}
.all{position:absolute;clip-path:inset(50%);width:1px;height:1px;overflow:hidden}
.low,.small{display:none}
@media (max-width:239px),(max-height:159px){body{padding:2px 8px;font-size:.75rem;line-height:1rem}.tall{display:none}}
@media (min-width:240px) and (max-height:159px){body{flex-direction:row;text-align:start}div{max-width:40rem}.low{display:block}.by{margin-top:0}}
@media (max-width:299px) and (max-height:99px){.by{display:none}}
@media (max-width:239px),(max-height:55px){.low,.by{display:none}.small{display:block}}
@media (max-height:79px){body{flex-direction:row;text-align:start}}
@media (max-width:99px),(max-width:159px) and (max-height:79px),(max-height:35px){body{padding:0}div{display:none}}
@media (max-width:31px),(max-height:31px){svg{display:none}}
</style><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3 2 20h20L12 3zM12 10v4M12 17v.01"/></svg><p class="all">TITLE. Project B stopped it from loading here.</p><div aria-hidden="true"><p class="tall">TALL</p><p class="low">LOW</p><p class="small">Dangerous site stopped</p><p class="by">Project B stopped it from loading here.</p></div></html>`

// noticeOf is t's notice now, nil while its page has something to show or is loading.
func (m *Manager) noticeOf(t *Tab) *Notice {
	u := m.unsafe[t.ID]
	if u != nil && u.url != t.URL {
		u = nil
	}
	h := m.httpOnly[t.ID] != "" && m.httpOnly[t.ID] == t.URL
	if t.URL == "" || t.Loading || !(t.Crashed || t.Blocked || t.Error != "" || u != nil || h) {
		return nil
	}
	// The name the person reads; hostOf stays the key of what they passed.
	host := sites.Name(hostOf(t.URL))
	back := NoticeAction{ID: "back", Title: "Go back"}
	n := &Notice{Actions: []NoticeAction{}}
	c := m.certificates[t.ID]
	switch {
	case u != nil:
		n.Kind, n.Title, n.Detail = "unsafe", host+unsafeTitles[u.Kind], u.List+" lists it as a "+u.Kind+" site."
		back.Primary = true
	case h:
		n.Kind, n.Title, n.Detail = "http", host+httpTitle, httpDetail
		back.Primary = true
	case t.Blocked:
		n.Kind, n.Title = "blocked", host+" is blocked"
		back.Primary = true
	case t.Crashed:
		n.Kind, n.Title = "crashed", "This page crashed"
		n.Actions = append(n.Actions, NoticeAction{ID: "reload", Title: "Reload", Primary: true})
	case c != nil && c.url == t.URL && clockTitles[c.reason] != "":
		// The site can't be checked until the clock is right; the way out is to set it.
		n.Kind, n.Title = "clock", clockTitles[c.reason]
		n.Detail = "This device says it's " + date(timeNow()) + ", so " + host + "'s secure connection can't be checked. Set the right date and time, then try again."
		if m.onDateSettings != nil {
			n.Actions = append(n.Actions, NoticeAction{ID: "datetime", Title: "Set date and time", Primary: true})
		}
		n.Actions = append(n.Actions, NoticeAction{ID: "reload", Title: "Try again", Primary: m.onDateSettings == nil})
		return n
	case c != nil && c.url == t.URL && c.reason == "interception":
		n.Kind, n.Title, n.Detail = "certificate", interceptionTitle, interceptionDetail
		back.Primary = true
	case c != nil && c.url == t.URL && c.otherHost != "":
		// The certificate is for the site's www. name or the name without it: going there is
		// the safe way on.
		n.Kind, n.Title = "certificate", host+certificateTitles[c.reason]
		n.Detail = "It's for " + sites.Name(c.otherHost) + ". This could be a mistake by the site, or someone pretending to be it."
		n.Actions = append(n.Actions, NoticeAction{ID: "www", Title: "Go to " + sites.Name(c.otherHost), Primary: true})
	case c != nil && c.url == t.URL:
		n.Kind, n.Title, n.Detail = "certificate", host+certificateTitles[c.reason], certificateDetail
		back.Primary = true
	default:
		n.Kind, n.Detail = "failed", t.ErrorCode
		switch t.Error {
		case engine.FailNotFound:
			n.Title = "Can't find " + host
		case engine.FailOffline:
			n.Title = "No internet connection"
		case engine.FailTimeout:
			n.Title = host + " took too long to answer"
		case engine.FailProxy:
			n.Title = "The proxy isn't answering"
		case engine.FailTLS:
			n.Title = "Can't connect securely to " + host
		default:
			n.Title = "Can't reach " + host
		}
		n.Actions = append(n.Actions, NoticeAction{ID: "reload", Title: "Try again", Primary: true})
		// A QUIC failure can be the network's, which HTTP/3 off for the site avoids
		// (docs/http3.md).
		if strings.HasPrefix(t.ErrorCode, "ERR_QUIC_") && m.onHTTP3Off != nil && strings.HasPrefix(t.URL, "https://") {
			n.Actions = append(n.Actions, NoticeAction{ID: "http3off", Title: "Turn off HTTP/3 for this site"})
		}
	}
	if t.CanGoBack {
		n.Actions = append(n.Actions, back)
	} else if n.Kind == "unsafe" || n.Kind == "certificate" {
		// A warning always has a safe answer first: with nothing to go back to, as in a tab a
		// link opened, the tab closes, as Chrome's Back to safety does.
		n.Actions = append(n.Actions, NoticeAction{ID: "close", Title: "Close tab", Primary: len(n.Actions) == 0})
	}
	switch n.Kind {
	case "unsafe":
		n.More = &NoticeMore{Text: unsafeMore[u.Kind], Actions: []NoticeAction{openAnyway}}
	case "certificate":
		n.More = c.more(hostOf(t.URL))
	}
	if n.Kind == "http" {
		n.Actions = append(n.Actions, NoticeAction{ID: "proceed", Title: "Continue to site"})
	}
	if (n.Kind == "failed" || n.Kind == "crashed") && m.onDetails != nil {
		n.Actions = append(n.Actions, NoticeAction{ID: "details", Title: "Details"})
	}
	return n
}

// HandleCertificateError answers the engine about a certificate error on a request of
// tab's: true lets it through. A page's own address is refused, and the tab's notice then
// says why, unless the person passed this host's errors before; anything else a page
// loads is let through only from a host they passed.
func (m *Manager) HandleCertificateError(id engine.TabID, e engine.CertificateError) bool {
	host := hostOf(e.URL)
	if e.Passable && m.passed[host] != "" {
		return true
	}
	if t := m.tabs[id]; t != nil && e.MainFrame {
		reason := e.Reason
		if _, ok := certificateTitles[reason]; !ok {
			reason = "invalid"
		}
		// A wrong clock fails every site; passing one would only move the failure on.
		passable := e.Passable && clockTitles[reason] == ""
		other := ""
		if reason == "wrong-host" {
			other = e.OtherHost
		}
		m.certificates[id] = &certificate{url: address(e.URL), reason: reason, passable: passable, otherHost: other, chain: e.Chain}
	}
	return false
}

// NoticeAction does what the person chose on a tab's notice. One the notice doesn't offer
// is ignored.
func (m *Manager) NoticeAction(id engine.TabID, action string) {
	t := m.tabs[id]
	if t == nil || t.Notice == nil || !t.Notice.offers(action) {
		return
	}
	switch action {
	case "details":
		m.onDetails(id, t.Notice.Kind)
	case "reload":
		m.eng.Reload(id)
	case "http3off":
		// The engine has the new list once onHTTP3Off returns, so the reload goes over TCP.
		m.onHTTP3Off(t.URL)
		m.eng.Reload(id)
	case "back":
		m.eng.GoBack(id)
	case "close":
		m.Close(id)
	case "proceed":
		// A site with only http is allowed in the tab's workspace, kept for 15 days, and its
		// address loads again, now over http.
		if t.Notice.Kind == "http" {
			u := m.httpOnly[id]
			m.httpsFirst.Allow(t.Workspace, u)
			m.loadURL(id, u)
			return
		}
		// This host passes until the app quits; kept nowhere.
		if t.Notice.Kind == "unsafe" {
			// The refused navigation left no entry of its own to reload, so its address
			// loads again.
			u := m.unsafe[id]
			m.passedUnsafe[hostOf(u.url)] = u.Danger
			m.loadURL(id, u.url)
			return
		}
		c := m.certificates[id]
		m.passed[hostOf(c.url)] = c.reason
		m.eng.Reload(id)
	case "www":
		m.loadURL(id, withHost(m.certificates[id].url, m.certificates[id].otherHost))
	case "datetime":
		m.onDateSettings()
	}
}

// NoticeTitle is the sentence tab's notice says, "" when it shows none.
func (m *Manager) NoticeTitle(id engine.TabID) string {
	if t := m.tabs[id]; t != nil && t.Notice != nil {
		return t.Notice.Title
	}
	return ""
}

// OnDetails says who opens a tab's report, as the person chose Details on its notice: kind
// is the notice's, "failed" or "crashed". Without it, no notice offers Details.
func (m *Manager) OnDetails(f func(tab engine.TabID, kind string)) { m.onDetails = f }

// OnDateSettings says who opens the OS's date and time settings, as the person chose on a
// wrong clock's notice. Without it, the notice offers only Try again.
func (m *Manager) OnDateSettings(f func()) { m.onDateSettings = f }

// withHost is u with its host changed to host, its path and query kept.
func withHost(u, host string) string {
	p, err := url.Parse(u)
	if err != nil {
		return u
	}
	if port := p.Port(); port != "" {
		host += ":" + port
	}
	p.Host = host
	return p.String()
}

// OnHTTP3Off says who turns HTTP/3 off for the site of url, as the person chose on a QUIC
// failure's notice. Without it, no notice offers it.
func (m *Manager) OnHTTP3Off(f func(url string)) { m.onHTTP3Off = f }

// offers says whether the notice has an action, on its page or in its Details.
func (n *Notice) offers(id string) bool {
	has := func(a NoticeAction) bool { return a.ID == id }
	return slices.ContainsFunc(n.Actions, has) || n.More != nil && slices.ContainsFunc(n.More.Actions, has)
}
