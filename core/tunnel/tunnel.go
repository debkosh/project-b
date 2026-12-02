// Package tunnel is the app's own proxy for the sites whose HTTP/3 is off (docs/http3.md):
// a CONNECT tunnel on 127.0.0.1 that opens a TCP connection to the host it is asked for and
// passes bytes both ways. Chromium uses HTTP/3 only without a proxy, so a site the engine
// sends through it loads over TCP. TLS stays end to end; the tunnel sees only the host name.
package tunnel

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// dialTimeout is how long a connection to a site may take to open.
const dialTimeout = 30 * time.Second

// Tunnel is one listener and the domains it may connect to.
type Tunnel struct {
	ln   net.Listener
	dial func(network, address string) (net.Conn, error)

	mu      sync.Mutex
	domains []string
}

// Start listens on 127.0.0.1 at a port the system picks.
func Start() (*Tunnel, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	t := &Tunnel{ln: ln, dial: func(network, address string) (net.Conn, error) {
		return net.DialTimeout(network, address, dialTimeout)
	}}
	go t.serve()
	return t, nil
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
	host, _, err := net.SplitHostPort(req.Host)
	if err != nil || !t.allowed(host) {
		reply(c, http.StatusForbidden)
		return
	}
	site, err := t.dial("tcp", req.Host)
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

// closeWrite tells the other side nothing more comes, keeping the way back open.
func closeWrite(c net.Conn) {
	if tc, ok := c.(*net.TCPConn); ok {
		tc.CloseWrite()
	}
}

func reply(c net.Conn, status int) {
	io.WriteString(c, "HTTP/1.1 "+strconv.Itoa(status)+" "+http.StatusText(status)+"\r\n\r\n")
}
