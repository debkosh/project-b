package sites

import (
	"bytes"
	"encoding/json"
	"net"
	"regexp"
	"strings"
	"sync"
)

// A site's name, as every shell shows it (docs/ux-guide.md, "Site names"): the engine's
// answer for the host, in its own letters when Chromium's spoof check passes and in its
// xn-- form when it could pass for another site's. Go and the shells never decode a name
// themselves; they show the one Name gives.
var names = struct {
	sync.Mutex
	ask  func(host string) string
	seen map[string]string
}{seen: map[string]string{}}

// SetNamer gives Name the engine's answer, Engine.SiteName, once at start. Until then, and
// in a test that never sets it, a name stays as the address has it.
func SetNamer(ask func(host string) string) {
	names.Lock()
	defer names.Unlock()
	names.ask, names.seen = ask, map[string]string{}
}

// Name is the name a host shows by, with its port if it has one. Only a host with an xn--
// label can show otherwise, so no other host reaches the engine. Any goroutine.
func Name(host string) string {
	if !strings.Contains(strings.ToLower(host), "xn--") {
		return host
	}
	name, port := host, ""
	if h, p, err := net.SplitHostPort(host); err == nil {
		name, port = h, p
	}
	names.Lock()
	defer names.Unlock()
	if names.ask == nil {
		return host
	}
	shown, ok := names.seen[name]
	if !ok {
		shown = names.ask(name)
		names.seen[name] = shown
	}
	if port != "" {
		return shown + ":" + port
	}
	return shown
}

// Address is an address as a list shows it whole: its host by its Name, the rest as it is,
// as the shells' shownAddress does. An address with no host is given back as it is.
func Address(u string) string {
	at := strings.Index(u, "://")
	if at < 0 || !strings.Contains(strings.ToLower(u), "xn--") {
		return u
	}
	start := at + 3
	end := start + strings.IndexAny(u[start:]+"/", "/?#")
	if i := strings.LastIndexByte(u[start:end], '@'); i >= 0 {
		start += i + 1
	}
	return u[:start] + Name(u[start:end]) + u[end:]
}

// idnHost is a run of a host's letters with an xn-- label in it, as an address in a message
// has one.
var idnHost = regexp.MustCompile(`(?i)[a-z0-9.-]*xn--[a-z0-9.-]*`)

// WithNames is msg, one JSON object for a shell or one of our pages, with "names" added
// when it holds a host with an xn-- label: each such host, lower case, to the name it shows
// by, for those whose name differs. A shell looks a host up there and shows it as it is when
// it isn't there (shell/src/names.js). A message with no xn-- in it, nearly all of them, is
// given back as it is.
func WithNames(msg []byte) []byte {
	// Chromium writes a host in lower case; an address typed in capitals still has XN--.
	if !bytes.Contains(msg, []byte("xn--")) && !bytes.Contains(msg, []byte("XN--")) || len(msg) < 2 || msg[len(msg)-1] != '}' {
		return msg
	}
	shown := map[string]string{}
	for _, m := range idnHost.FindAll(msg, -1) {
		host := strings.Trim(strings.ToLower(string(m)), ".-")
		if name := Name(host); name != host {
			shown[host] = name
		}
	}
	if len(shown) == 0 {
		return msg
	}
	b, _ := json.Marshal(shown)
	out := append([]byte{}, msg[:len(msg)-1]...)
	if len(bytes.TrimSpace(out)) > 1 {
		out = append(out, ',')
	}
	out = append(out, `"names":`...)
	out = append(out, b...)
	return append(out, '}')
}
