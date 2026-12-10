package sites

import (
	"slices"
	"testing"
)

// Desktop site is kept for the site's registrable domain, as Chrome keeps it: set on one
// host, every host under the domain has it, the engine hears the domain, and setting it back
// to the default removes it. Settings offers it on Android alone.
func TestDesktopSiteIsKeptForTheWholeDomain(t *testing.T) {
	m, _, _ := setup(t, t.TempDir())
	m.Set("https://m.example.co.uk", Desktop, On)
	if v := m.Value("https://www.example.co.uk", Desktop); v != On {
		t.Fatalf("another host of the domain has %q", v)
	}
	if v := m.Value("https://other.co.uk", Desktop); v != Off {
		t.Fatalf("another domain has %q", v)
	}
	if d := m.DesktopDomains(); !slices.Equal(d, []string{"example.co.uk"}) {
		t.Fatalf("the engine hears %v", d)
	}
	m.Set("https://www.example.co.uk", Desktop, Off)
	if d := m.DesktopDomains(); len(d) != 0 || len(m.Sites()) != 0 {
		t.Fatalf("set back to the default, it stays: %v %v", d, m.Sites())
	}

	was := OnAndroid
	defer func() { OnAndroid = was }()
	OnAndroid = false
	if slices.ContainsFunc(Settable(), func(s Setting) bool { return s.Kind == Desktop }) {
		t.Fatal("settings offers Desktop site off Android")
	}
	OnAndroid = true
	if !slices.ContainsFunc(Settable(), func(s Setting) bool { return s.Kind == Desktop && s.Value == Off }) {
		t.Fatal("settings doesn't offer Desktop site, off, on Android")
	}
}
