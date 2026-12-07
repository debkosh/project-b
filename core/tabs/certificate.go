package tabs

import (
	"strconv"
	"strings"
	"time"

	"projectb/engine"
)

// A tab's certificate (docs/cert-error-page.md): what the site panel and a phone's site sheet
// show of an https page's certificate, and of one that failed, in words and as the shells
// show them. Go words it from the chain the engine reads; a shell only lays it out.

// Certificate is a tab's page's certificate: whether it is valid, the problem in a few words
// when it isn't ("Expired on 12 April 2015"), and its chain, the site's own first, then
// each that issued the one before, up to the root.
type Certificate struct {
	Valid   bool       `json:"valid"`
	Problem string     `json:"problem,omitempty"`
	Chain   []CertView `json:"chain"`
}

// CertView is one certificate of a chain, worded: whom it is for and who issued it, each a
// name and an organisation; its dates, and whether it is out of them now; the DNS names it
// covers; its key ("ECDSA 256-bit"); and its serial number and SHA-256 fingerprint as hex
// pairs with colons, as certificate viewers show them.
type CertView struct {
	Name        string   `json:"name"`
	Org         string   `json:"org,omitempty"`
	IssuerName  string   `json:"issuerName"`
	IssuerOrg   string   `json:"issuerOrg,omitempty"`
	ValidFrom   string   `json:"validFrom"`
	ValidUntil  string   `json:"validUntil"`
	Expired     bool     `json:"expired,omitempty"`
	NotYetValid bool     `json:"notYetValid,omitempty"`
	Names       []string `json:"names,omitempty"`
	Key         string   `json:"key,omitempty"`
	Serial      string   `json:"serial"`
	SHA256      string   `json:"sha256"`
}

// certificateProblems say what is wrong with a certificate the person passed, by reason, in
// the site panel's row under "Certificate not valid". "expired" and "not-yet-valid" name the
// date instead (problemOf).
var certificateProblems = map[string]string{
	"clock-behind": "This device's clock is behind",
	"clock-ahead":  "This device's clock is ahead",
	"untrusted":    "Not from an authority this device trusts",
	"wrong-host":   "Issued for another site",
	"revoked":      "Revoked by its issuer",
	"weak":         "Uses weak security",
	"interception": "Made by software on this device",
	"invalid":      "Not valid",
}

// timeNow is the time a certificate's dates are read against; tests set it.
var timeNow = time.Now

// certificateOf words chain for the site panel. reason is the certificate error the page had,
// "" when it had none.
func certificateOf(chain []engine.Cert, reason string) *Certificate {
	if len(chain) == 0 {
		return nil
	}
	c := &Certificate{Valid: reason == "", Chain: make([]CertView, 0, len(chain))}
	at := timeNow()
	for _, e := range chain {
		from, until := unix(e.NotBefore), unix(e.NotAfter)
		v := CertView{
			Name:        e.Subject,
			Org:         e.SubjectOrg,
			IssuerName:  e.Issuer,
			IssuerOrg:   e.IssuerOrg,
			ValidFrom:   day(from),
			ValidUntil:  day(until),
			Expired:     at.After(until),
			NotYetValid: at.Before(from),
			Names:       e.Names,
			Key:         keyOf(e.Key, e.KeyBits),
			Serial:      hexPairs(e.Serial),
			SHA256:      hexPairs(e.SHA256),
		}
		if v.Name == "" && len(e.Names) > 0 {
			v.Name = e.Names[0]
		}
		c.Chain = append(c.Chain, v)
	}
	if !c.Valid {
		c.Problem = problemOf(reason, c.Chain[0])
	}
	return c
}

// problemOf is what is wrong with leaf, by the error's reason.
func problemOf(reason string, leaf CertView) string {
	switch reason {
	case "expired":
		return "Expired on " + leaf.ValidUntil
	case "not-yet-valid":
		return "Not valid until " + leaf.ValidFrom
	}
	if p := certificateProblems[reason]; p != "" {
		return p
	}
	return certificateProblems["invalid"]
}

func unix(s float64) time.Time { return time.Unix(int64(s), 0) }

// day is a certificate's date as a person reads it, "12 April 2015": in UTC, as the
// certificate states it and other viewers print it, so it doesn't move a day with the zone.
func day(t time.Time) string { return t.UTC().Format("2 January 2006") }

// date is today as the clock notice says it.
func date(t time.Time) string { return t.Format("2 January 2006") }

func keyOf(kind string, bits int) string {
	name := strings.ToUpper(kind)
	if name == "" {
		return ""
	}
	if bits > 0 {
		name += " " + strconv.Itoa(bits) + "-bit"
	}
	return name
}

// hexPairs writes hex as viewers do, upper case in pairs with colons: "4A:7F:19".
func hexPairs(hex string) string {
	hex = strings.ToUpper(hex)
	var b strings.Builder
	for i := 0; i+1 < len(hex); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(hex[i : i+2])
	}
	return b.String()
}

// certificateFor is t's certificate as the site panel shows it: the one its page loaded
// with, or, while its notice is a certificate's, the one that failed.
func (m *Manager) certificateFor(t *Tab) *Certificate {
	if c := m.certificates[t.ID]; c != nil && c.url == t.URL && len(c.chain) > 0 {
		return certificateOf(c.chain, c.reason)
	}
	// The chain the engine reported is the page's only while the tab is still at its address:
	// a load that fails leaves the last page's behind.
	if !strings.HasPrefix(t.URL, "https://") || t.chainURL != t.URL {
		return nil
	}
	if t.Connection == "secure" {
		return certificateOf(t.chain, "")
	}
	reason := ""
	if t.insecureReason == "certificate" {
		// Passed: the reason it had when the person chose Open anyway.
		if reason = m.passed[hostOf(t.URL)]; reason == "" {
			reason = "invalid"
		}
	}
	return certificateOf(t.chain, reason)
}

// sameChain says whether two chains are the same certificates.
func sameChain(a, b []engine.Cert) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].SHA256 != b[i].SHA256 {
			return false
		}
	}
	return true
}
