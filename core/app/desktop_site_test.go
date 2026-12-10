package app_test

import (
	"slices"
	"testing"
	"time"

	"projectb/sites"
)

// On Android, the menu's Desktop site keeps the site's choice for its whole domain, hands
// the engine the domain, and loads the page the other way; pressed again, it puts both back
// (docs/desktop-site.md).
func TestDesktopSiteSwitchesThePageAndKeepsTheSite(t *testing.T) {
	was := sites.OnAndroid
	sites.OnAndroid = true
	t.Cleanup(func() { sites.OnAndroid = was })
	r := start(t, t.TempDir())
	defer r.stop()
	sent := func() (s []string) {
		r.onMain(func() { s = slices.Clone(r.e.DesktopSites()) })
		return
	}
	waitSent := func(want string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			s := sent()
			if len(s) > 0 && s[len(s)-1] == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("the engine had %q, want %q last", s, want)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	waitSent("off")
	r.visit("https://m.news.example.co.uk/")

	r.shell(`{"t":"run","text":"page.desktopSite"}`)
	r.waitForTab(func(t map[string]any) bool { return t["desktop"] == true })
	waitSent("off example.co.uk")
	var v string
	r.onMain(func() { v = r.a.Sites.Value("https://www.example.co.uk", sites.Desktop) })
	if v != sites.On {
		t.Fatalf("another host of the domain has %q", v)
	}

	r.shell(`{"t":"run","text":"page.desktopSite"}`)
	r.waitForTab(func(t map[string]any) bool { return t["desktop"] == nil })
	waitSent("off")
}
