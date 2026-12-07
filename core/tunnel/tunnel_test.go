package tunnel

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

// echoServer is a local server that sends back what it gets.
func echoServer(t *testing.T) net.Listener {
	t.Helper()
	echo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { echo.Close() })
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	return echo
}

// started is a tunnel whose resolver answers every name with 192.0.2.1, a documentation
// address, and whose dials all reach a local echo server, so any host name works. It
// returns what was looked up and what was dialed.
func started(t *testing.T, domains ...string) (tn *Tunnel, asked, dialed *[]string) {
	t.Helper()
	echo := echoServer(t)
	var looked, dials []string
	tn, err := Start(func(host string) ([]netip.Addr, error) {
		looked = append(looked, host)
		return []netip.Addr{netip.MustParseAddr("192.0.2.1")}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tn.Close() })
	tn.dial = func(address string, timeout time.Duration) (net.Conn, error) {
		dials = append(dials, address)
		return net.Dial("tcp", echo.Addr().String())
	}
	tn.SetDomains(domains)
	return tn, &looked, &dials
}

// ask sends request to the tunnel and answers its status line and the connection.
func ask(t *testing.T, tn *Tunnel, request string) (string, net.Conn, *bufio.Reader) {
	t.Helper()
	c, err := net.Dial("tcp", tn.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(c, request)
	r := bufio.NewReader(c)
	resp, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	return resp.Status, c, r
}

func TestItListensOnTheDeviceAlone(t *testing.T) {
	tn, _, _ := started(t)
	if got := tn.ln.Addr().(*net.TCPAddr).IP.String(); got != "127.0.0.1" {
		t.Fatalf("listens on %s", got)
	}
	if tn.Port() == 0 {
		t.Fatal("no port")
	}
}

func TestAConnectToANamedSitePassesBytesBothWays(t *testing.T) {
	tn, asked, dialed := started(t, "example.com")
	status, c, r := ask(t, tn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
	if status != "200 Connection Established" {
		t.Fatalf("status %q", status)
	}
	io.WriteString(c, "hello")
	got := make([]byte, 5)
	if _, err := io.ReadFull(r, got); err != nil || string(got) != "hello" {
		t.Fatalf("echo %q, %v", got, err)
	}
	// The name went to the resolver, and the connection to the address it gave.
	if len(*asked) != 1 || (*asked)[0] != "example.com" || len(*dialed) != 1 || (*dialed)[0] != "192.0.2.1:443" {
		t.Fatalf("asked %v, dialed %v", *asked, *dialed)
	}
}

func TestAHostUnderANamedDomainGoesThrough(t *testing.T) {
	tn, _, _ := started(t, "example.com")
	for _, host := range []string{"media.example.com", "a.b.example.com", "EXAMPLE.com"} {
		if status, _, _ := ask(t, tn, "CONNECT "+host+":443 HTTP/1.1\r\nHost: "+host+":443\r\n\r\n"); status != "200 Connection Established" {
			t.Errorf("%s: %q", host, status)
		}
	}
}

func TestItRefusesWhatNoSiteNames(t *testing.T) {
	tn, _, dialed := started(t, "example.com")
	for request, want := range map[string]string{
		"CONNECT other.com:443 HTTP/1.1\r\nHost: other.com:443\r\n\r\n": "403 Forbidden",
		"CONNECT notexample.com:443 HTTP/1.1\r\nHost: x\r\n\r\n":        "403 Forbidden",
		"CONNECT example.com HTTP/1.1\r\nHost: example.com\r\n\r\n":     "403 Forbidden",
		"GET http://example.com/ HTTP/1.1\r\nHost: example.com\r\n\r\n": "405 Method Not Allowed",
		"not a request\r\n\r\n": "400 Bad Request",
	} {
		if status, _, _ := ask(t, tn, request); status != want {
			t.Errorf("%q: %q, want %q", strings.SplitN(request, "\r", 2)[0], status, want)
		}
	}
	if len(*dialed) != 0 {
		t.Fatalf("dialed %v", *dialed)
	}
}

func TestANewListReplacesTheOld(t *testing.T) {
	tn, _, _ := started(t, "example.com")
	tn.SetDomains([]string{"other.com"})
	if status, _, _ := ask(t, tn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n"); status != "403 Forbidden" {
		t.Fatalf("status %q", status)
	}
}

func TestBytesSentWithTheRequestGoFirst(t *testing.T) {
	tn, _, _ := started(t, "example.com")
	status, _, r := ask(t, tn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\nearly")
	if status != "200 Connection Established" {
		t.Fatalf("status %q", status)
	}
	got := make([]byte, 5)
	if _, err := io.ReadFull(r, got); err != nil || string(got) != "early" {
		t.Fatalf("echo %q, %v", got, err)
	}
}

// The tunnel looks a name up only through its resolver, never the system's: here a name
// the system can't have, .invalid, which the resolver answers with the echo server's
// address. A tunnel that dialed the name would ask the system and fail; before the fix it
// did, so a site with HTTP/3 off left Secure DNS (docs/fragility.md).
func TestItLooksNamesUpOnlyThroughItsResolver(t *testing.T) {
	echo := echoServer(t)
	at := echo.Addr().(*net.TCPAddr)
	tn, err := Start(func(host string) ([]netip.Addr, error) {
		if host != "site.invalid" {
			return nil, &LookupError{Code: "ERR_NAME_NOT_RESOLVED"}
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tn.Close() })
	tn.SetDomains([]string{"site.invalid"})
	hostPort := net.JoinHostPort("site.invalid", strconv.Itoa(at.Port))
	status, c, r := ask(t, tn, "CONNECT "+hostPort+" HTTP/1.1\r\nHost: "+hostPort+"\r\n\r\n")
	if status != "200 Connection Established" {
		t.Fatalf("status %q", status)
	}
	io.WriteString(c, "hello")
	got := make([]byte, 5)
	if _, err := io.ReadFull(r, got); err != nil || string(got) != "hello" {
		t.Fatalf("echo %q, %v", got, err)
	}
}

// A name the resolver can't look up isn't dialed, by any other way, and the tunnel keeps
// its error for the app to show; a later lookup that works clears it.
func TestANameThatDoesntResolveKeepsTheEnginesError(t *testing.T) {
	tn, _, dialed := started(t, "example.com")
	fail := true
	tn.resolve = func(host string) ([]netip.Addr, error) {
		if fail {
			return nil, &LookupError{Code: "ERR_NAME_NOT_RESOLVED"}
		}
		return []netip.Addr{netip.MustParseAddr("192.0.2.1")}, nil
	}
	if status, _, _ := ask(t, tn, "CONNECT media.example.com:443 HTTP/1.1\r\nHost: media.example.com:443\r\n\r\n"); status != "502 Bad Gateway" {
		t.Fatalf("status %q", status)
	}
	if len(*dialed) != 0 {
		t.Fatalf("dialed %v", *dialed)
	}
	if got := tn.LookupFailed("Media.example.com"); got != "ERR_NAME_NOT_RESOLVED" {
		t.Fatalf("LookupFailed %q", got)
	}
	if got := tn.LookupFailed("example.com"); got != "" {
		t.Fatalf("another host's LookupFailed %q", got)
	}
	fail = false
	if status, _, _ := ask(t, tn, "CONNECT media.example.com:443 HTTP/1.1\r\nHost: media.example.com:443\r\n\r\n"); status != "200 Connection Established" {
		t.Fatalf("status %q", status)
	}
	if got := tn.LookupFailed("media.example.com"); got != "" {
		t.Fatalf("LookupFailed after a lookup that worked %q", got)
	}
}

// When an address doesn't answer, the next one the resolver gave is tried.
func TestTheNextAddressIsTriedWhenOneDoesntAnswer(t *testing.T) {
	tn, _, _ := started(t, "example.com")
	echo := echoServer(t)
	tn.resolve = func(string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("192.0.2.2")}, nil
	}
	var dials []string
	tn.dial = func(address string, timeout time.Duration) (net.Conn, error) {
		dials = append(dials, address)
		if strings.HasPrefix(address, "[2001:db8::1]") {
			return nil, errors.New("no route")
		}
		return net.Dial("tcp", echo.Addr().String())
	}
	if status, _, _ := ask(t, tn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n"); status != "200 Connection Established" {
		t.Fatalf("status %q", status)
	}
	if strings.Join(dials, " ") != "[2001:db8::1]:443 192.0.2.2:443" {
		t.Fatalf("dialed %v", dials)
	}
}
