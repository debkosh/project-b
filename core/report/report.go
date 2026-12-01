// Package report keeps what the app knows of each failed load and says it as text, for
// the report a page's Details and Save report show (docs/crash-and-error-reports.md): the
// error, the addresses on the way, the connection, the name lookup, the time of each step,
// and the net log's own account of the request. The person reads it first and chooses
// whom to send it to, so it holds everything, full addresses included.
package report

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"projectb/engine"
)

// Failure is one failed load of a tab's.
type Failure struct {
	Tab    engine.TabID
	URL    string
	Why    engine.Failure
	Code   string
	Detail engine.LoadDetail
	At     time.Time
}

// recent is how many failed loads a crash report lists.
const recent = 5

// Keeper keeps each tab's last failed load, and the newest few of all.
type Keeper struct {
	mu     sync.Mutex
	byTab  map[engine.TabID]Failure
	newest []Failure
}

func NewKeeper() *Keeper { return &Keeper{byTab: map[engine.TabID]Failure{}} }

// Failed keeps f, unless it is a load that ended with nothing to show and no failure named
// (a download, a stop, a 204).
func (k *Keeper) Failed(f Failure) {
	if f.Why == "" && f.Code == "" {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.byTab[f.Tab] = f
	k.newest = append(k.newest, f)
	if len(k.newest) > recent {
		k.newest = k.newest[len(k.newest)-recent:]
	}
}

// Of is tab's last failed load.
func (k *Keeper) Of(tab engine.TabID) (Failure, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	f, ok := k.byTab[tab]
	return f, ok
}

// Newest is the newest failed loads, oldest first.
func (k *Keeper) Newest() []Failure {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]Failure(nil), k.newest...)
}

// Text is a failed load as lines: what failed and how, then each step. secureDNS is the
// profile's Secure DNS as the person set it, "Off" or the mode and the provider's host.
func (f Failure) Text(secureDNS string) string {
	var b strings.Builder
	d := f.Detail
	line := func(name, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%-12s %s\n", name+":", value)
		}
	}
	line("Address", f.URL)
	line("When", f.At.UTC().Format("2006-01-02 15:04:05.000")+" UTC")
	code := f.Code
	if d.Code != 0 {
		code = fmt.Sprintf("%s (%d)", code, d.Code)
	}
	line("Error", code)
	line("Kind", string(f.Why))
	if len(d.Chain) > 1 {
		line("Redirects", strings.Join(d.Chain[:len(d.Chain)-1], "\n             -> ")+"\n             -> "+d.Chain[len(d.Chain)-1])
	}
	line("Protocol", protocol(d.Connection))
	line("Connected", d.Socket)
	if d.DNSError != "" {
		dns := d.DNSError
		if d.DNSSecure {
			dns += ", from secure DNS"
		}
		line("Name lookup", dns)
	}
	line("Secure DNS", secureDNS)
	line("Certificate", strings.Join(d.Certificate, ", "))
	if len(d.Steps) > 0 {
		b.WriteString("Steps:\n")
		for _, s := range d.Steps {
			fmt.Fprintf(&b, "  %9.1f ms  %s\n", s.Ms, s.Name)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// protocol says what the engine's name for a connection means: QUIC or TCP, and which HTTP.
func protocol(c string) string {
	switch {
	case c == "":
		return ""
	case strings.HasPrefix(c, "h3"), strings.Contains(strings.ToLower(c), "quic"):
		return c + ", HTTP/3 over QUIC"
	case c == "h2":
		return c + ", HTTP/2 over TCP"
	case strings.HasPrefix(c, "http/1"):
		return c + ", over TCP"
	}
	return c
}
