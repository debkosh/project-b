// Package tunnel is the app's own proxy for the sites whose HTTP/3 is off (docs/http3.md):
// a CONNECT tunnel on 127.0.0.1 that opens a TCP connection to the host it is asked for and
// passes bytes both ways. Chromium uses HTTP/3 only without a proxy, so a site the engine
// sends through it loads over TCP. TLS stays end to end; the tunnel sees only the host name.
//
// Chromium hands a proxy the name, not an address, so the tunnel looks the name up itself,
// and only through the Resolver it is given: the engine's, with the profile's Secure DNS.
// Never the system's own, which would take a site off Secure DNS when its HTTP/3 is off.
package tunnel

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// dialTimeout is how long a connection to a site may take to open.
const dialTimeout = 30 * time.Second

// Resolver looks a host's name up as the engine does, with the profile's Secure DNS, and
// returns its addresses, or a *LookupError. Any goroutine; it may block until dialTimeout.
type Resolver func(host string) ([]netip.Addr, error)

// LookupError is a name the engine couldn't look up; Code is its error, as a failed load
// names it, "ERR_NAME_NOT_RESOLVED".
type LookupError struct{ Code string }

func (e *LookupError) Error() string { return e.Code }

// Tunnel is one listener and the domains it may connect to.
type Tunnel struct {
	ln      net.Listener
	resolve Resolver
	dial    func(address string, timeout time.Duration) (net.Conn, error)

	mu      sync.Mutex
	domains []string
	// unresolved is each host whose last lookup failed, and its error.
	unresolved map[string]string
}

// Start listens on 127.0.0.1 at a port the system picks, and looks names up with resolve.
func Start(resolve Resolver) (*Tunnel, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	t := &Tunnel{ln: ln, resolve: resolve, unresolved: map[string]string{},
		dial: func(address string, timeout time.Duration) (net.Conn, error) {
			return net.DialTimeout("tcp", address, timeout)
		}}
	go t.serve()
	return t, nil
}

// LookupFailed is the error of host's last lookup, when it failed, else "". Chromium makes
// any refusal of a proxy's its own ERR_TUNNEL_CONNECTION_FAILED, so the app asks here to
// show the name's error instead, as a load without the tunnel would.
func (t *Tunnel) LookupFailed(host string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.unresolved[strings.ToLower(host)]
}

// Port is the port it listens on.
func (t *Tunnel) Port() int { return t.ln.Addr().(*net.TCPAddr).Port }

// Close stops it taking connections; those open go on until either side closes.
func (t *Tunnel) Close() error { return t.ln.Close() }

// SetDomains is every domain it may connect to: each and the hosts under it.
func (t *Tunnel) SetDomains(domains []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.domains = append([]string(nil), domains...)
}

// allowed is whether host is one of the domains or under one.
func (t *Tunnel) allowed(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, d := range t.domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func (t *Tunnel) serve() {
	for {
		c, err := t.ln.Accept()
		if err != nil {
			return
		}
		go t.handle(c)
	}
}

// handle answers one CONNECT, then passes bytes until either side closes.
func (t *Tunnel) handle(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	req, err := http.ReadRequest(r)
	if err != nil {
		reply(c, http.StatusBadRequest)
		return
	}
	if req.Method != http.MethodConnect {
		reply(c, http.StatusMethodNotAllowed)
		return
	}
	// Any port: an https address may name one, and the host is one a site's setting named.
	host, port, err := net.SplitHostPort(req.Host)
	if err != nil || !t.allowed(host) {
		reply(c, http.StatusForbidden)
		return
	}
	site, err := t.connect(host, port)
	if err != nil {
		reply(c, http.StatusBadGateway)
		return
	}
	defer site.Close()
	if _, err := io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		// What the client sent after its request, already read into r, goes first.
		io.Copy(site, r)
		closeWrite(site)
		done <- struct{}{}
	}()
	go func() {
		io.Copy(c, site)
		closeWrite(c)
		done <- struct{}{}
	}()
	<-done
	<-done
}

// connect opens a connection to host's port, at the addresses the resolver gives, in its
// order, until one answers. host is always a name: an address is no site's domain.
func (t *Tunnel) connect(host, port string) (net.Conn, error) {
	addrs, err := t.resolve(host)
	if err == nil && len(addrs) == 0 {
		err = &LookupError{Code: "ERR_NAME_NOT_RESOLVED"}
	}
	t.mu.Lock()
	if le, ok := err.(*LookupError); ok {
		t.unresolved[strings.ToLower(host)] = le.Code
	} else {
		delete(t.unresolved, strings.ToLower(host))
	}
	t.mu.Unlock()
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(dialTimeout)
	for _, a := range addrs {
		var c net.Conn
		if c, err = t.dial(net.JoinHostPort(a.String(), port), time.Until(deadline)); err == nil {
			return c, nil
		}
		if time.Now().After(deadline) {
			break
		}
	}
	return nil, err
}

// closeWrite tells the other side nothing more comes, keeping the way back open.
func closeWrite(c net.Conn) {
	if tc, ok := c.(*net.TCPConn); ok {
		tc.CloseWrite()
	}
}

func reply(c net.Conn, status int) {
	io.WriteString(c, "HTTP/1.1 "+strconv.Itoa(status)+" "+http.StatusText(status)+"\r\n\r\n")
}
