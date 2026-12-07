package app_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

// HTTP/3 off per site (docs/http3.md): at start, with no site off, the engine hears port 0
// and the app listens on no port; a site turned off in Settings reaches it as its
// registrable domain, once however many of its hosts are off, with the port of a tunnel that
// listens there; turned on again, the domain goes, and so does the tunnel.
func TestASiteWithHTTP3OffReachesTheEngineByItsDomain(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	sent := func() (s []string) {
		r.onMain(func() { s = slices.Clone(r.e.HTTP3Off()) })
		return
	}
	last := func() []string {
		s := sent()
		return strings.Fields(s[len(s)-1])
	}
	if s := sent(); len(s) != 1 || s[0] != "0" {
		t.Fatalf("at start the engine had %v", s)
	}
	set := func(origin, value string) {
		r.settings(fmt.Sprintf(`{"t":"setSiteSetting","origin":%q,"kind":"http3","value":%q}`, origin, value))
	}
	set("https://www.video.example.co.uk", "off")
	set("https://cdn.video.example.co.uk", "off")
	set("http://plain.test", "off")
	deadline := time.Now().Add(5 * time.Second)
	for len(last()) != 2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	got := last()
	if len(got) != 2 || got[0] == "0" || got[1] != "example.co.uk" {
		t.Fatalf("the engine had %v", sent())
	}
	port := got[0]
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 5*time.Second)
	if err != nil {
		t.Fatalf("the tunnel isn't at %s: %v", port, err)
	}
	c.Close()
	set("https://www.video.example.co.uk", "on")
	set("https://cdn.video.example.co.uk", "on")
	deadline = time.Now().Add(5 * time.Second)
	for len(last()) != 1 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := last(); !slices.Equal(got, []string{"0"}) {
		t.Fatalf("turned on again, the engine had %v", sent())
	}
	if c, err := net.DialTimeout("tcp", "127.0.0.1:"+port, time.Second); err == nil {
		c.Close()
		t.Fatalf("turned on again, the tunnel still listens at %s", port)
	}
}

// A site with HTTP/3 off goes through the tunnel, which looks its name up through the
// engine, with the profile's Secure DNS, and never the system's resolver
// (docs/fragility.md): the mock engine answers 127.0.0.1 for a .test name, which no system
// resolver has. A name the engine can't find fails the load as the name's error, as it
// would without the tunnel, not as the proxy's.
func TestTheTunnelLooksSitesUpThroughTheEngine(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	echo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		for {
			c, err := echo.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	for _, o := range []string{"https://www.site.test", "https://www.gone.invalid"} {
		r.settings(fmt.Sprintf(`{"t":"setSiteSetting","origin":%q,"kind":"http3","value":"off"}`, o))
	}
	var port string
	waitUntil(t, "the tunnel for both sites", func() bool {
		var s []string
		r.onMain(func() { s = slices.Clone(r.e.HTTP3Off()) })
		got := strings.Fields(s[len(s)-1])
		if len(got) == 3 {
			port = got[0]
		}
		return len(got) == 3
	})
	ask := func(hostPort string) (string, net.Conn) {
		c, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(10 * time.Second))
		io.WriteString(c, "CONNECT "+hostPort+" HTTP/1.1\r\nHost: "+hostPort+"\r\n\r\n")
		line, _ := bufio.NewReader(c).ReadString('\n')
		return strings.TrimSpace(line), c
	}
	_, echoPort, _ := net.SplitHostPort(echo.Addr().String())
	status, c := ask("www.site.test:" + echoPort)
	c.Close()
	if status != "HTTP/1.1 200 Connection Established" {
		t.Fatalf("a name the engine looked up: %q", status)
	}
	status, c = ask("www.gone.invalid:443")
	c.Close()
	if status != "HTTP/1.1 502 Bad Gateway" {
		t.Fatalf("a name the engine couldn't look up: %q", status)
	}
	r.visit("https://www.gone.invalid/")
	r.e.Fire(1, 1, "fail", "proxy ERR_TUNNEL_CONNECTION_FAILED")
	tab := r.waitForTab(func(tab map[string]any) bool { return tab["errorCode"] != nil })
	if tab["error"] != "not-found" || tab["errorCode"] != "ERR_NAME_NOT_RESOLVED" {
		t.Fatalf("the tab shows %v %v", tab["error"], tab["errorCode"])
	}
}
