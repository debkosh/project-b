package app_test

import (
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

// HTTP/3 off per site (docs/http3.md): the engine hears the tunnel's port and no domains at
// start; a site turned off in Settings reaches it as its registrable domain, once however
// many of its hosts are off; turned on again, the domain goes; and the tunnel listens on the
// port the engine was given.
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
	if s := sent(); len(s) != 1 || len(strings.Fields(s[0])) != 1 {
		t.Fatalf("at start the engine had %v", s)
	}
	port := last()[0]
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 5*time.Second)
	if err != nil {
		t.Fatalf("the tunnel isn't at %s: %v", port, err)
	}
	c.Close()
	set := func(origin, value string) {
		r.settings(fmt.Sprintf(`{"t":"setSiteSetting","origin":%q,"kind":"http3","value":%q}`, origin, value))
	}
	set("https://www.video.example.co.uk", "off")
	set("https://cdn.video.example.co.uk", "off")
	set("http://plain.test", "off")
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Equal(last(), []string{port, "example.co.uk"}) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := last(); !slices.Equal(got, []string{port, "example.co.uk"}) {
		t.Fatalf("the engine had %v", sent())
	}
	set("https://www.video.example.co.uk", "on")
	set("https://cdn.video.example.co.uk", "on")
	deadline = time.Now().Add(5 * time.Second)
	for len(last()) != 1 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := last(); !slices.Equal(got, []string{port}) {
		t.Fatalf("turned on again, the engine had %v", sent())
	}
}
