package tunnel

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// started is a tunnel whose dials all reach a local echo server, so any host name works.
func started(t *testing.T, domains ...string) (*Tunnel, *[]string) {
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
	tn, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tn.Close() })
	var dialed []string
	tn.dial = func(network, address string) (net.Conn, error) {
		dialed = append(dialed, address)
		return net.Dial(network, echo.Addr().String())
	}
	tn.SetDomains(domains)
	return tn, &dialed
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
	tn, _ := started(t)
	if got := tn.ln.Addr().(*net.TCPAddr).IP.String(); got != "127.0.0.1" {
		t.Fatalf("listens on %s", got)
	}
	if tn.Port() == 0 {
		t.Fatal("no port")
	}
}

func TestAConnectToANamedSitePassesBytesBothWays(t *testing.T) {
	tn, dialed := started(t, "example.com")
	status, c, r := ask(t, tn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n")
	if status != "200 Connection Established" {
		t.Fatalf("status %q", status)
	}
	io.WriteString(c, "hello")
	got := make([]byte, 5)
	if _, err := io.ReadFull(r, got); err != nil || string(got) != "hello" {
		t.Fatalf("echo %q, %v", got, err)
	}
	if len(*dialed) != 1 || (*dialed)[0] != "example.com:443" {
		t.Fatalf("dialed %v", *dialed)
	}
}

func TestAHostUnderANamedDomainGoesThrough(t *testing.T) {
	tn, _ := started(t, "example.com")
	for _, host := range []string{"media.example.com", "a.b.example.com", "EXAMPLE.com"} {
		if status, _, _ := ask(t, tn, "CONNECT "+host+":443 HTTP/1.1\r\nHost: "+host+":443\r\n\r\n"); status != "200 Connection Established" {
			t.Errorf("%s: %q", host, status)
		}
	}
}

func TestItRefusesWhatNoSiteNames(t *testing.T) {
	tn, dialed := started(t, "example.com")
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
	tn, _ := started(t, "example.com")
	tn.SetDomains([]string{"other.com"})
	if status, _, _ := ask(t, tn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n"); status != "403 Forbidden" {
		t.Fatalf("status %q", status)
	}
}

func TestBytesSentWithTheRequestGoFirst(t *testing.T) {
	tn, _ := started(t, "example.com")
	status, _, r := ask(t, tn, "CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\nearly")
	if status != "200 Connection Established" {
		t.Fatalf("status %q", status)
	}
	got := make([]byte, 5)
	if _, err := io.ReadFull(r, got); err != nil || string(got) != "early" {
		t.Fatalf("echo %q, %v", got, err)
	}
}
