package app_test

import (
	"fmt"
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
