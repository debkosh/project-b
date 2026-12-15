package webapps

import (
	"os"
	"reflect"
	"testing"

	"projectb/engine"
)

func recipes() engine.Manifest {
	return engine.Manifest{
		Page: "https://recipes.example/soup",
		ID:   "https://recipes.example/", Name: "Recipes", Start: "https://recipes.example/home?from=app", StartGiven: true,
		Scope: "https://recipes.example/", Display: "standalone",
		Icons: []engine.ManifestIcon{{URL: "https://recipes.example/192.png", Size: 192, Plain: true}},
	}
}

func TestOnlyASiteThatOffersItselfIsInstallable(t *testing.T) {
	if !Installable(recipes()) {
		t.Fatal("a site with all an app needs isn't installable")
	}
	for what, change := range map[string]func(*engine.Manifest){
		"no name":                    func(m *engine.Manifest) { m.Name = " " },
		"no start page of its own":   func(m *engine.Manifest) { m.StartGiven = false },
		"a start page on another":    func(m *engine.Manifest) { m.Start = "https://elsewhere.example/" },
		"no icon":                    func(m *engine.Manifest) { m.Icons = nil },
		"only a mask for an icon":    func(m *engine.Manifest) { m.Icons[0].Plain = false },
		"a page for a browser's tab": func(m *engine.Manifest) { m.Display = "browser" },
	} {
		m := recipes()
		change(&m)
		if Installable(m) {
			t.Errorf("installable with %s", what)
		}
	}
	short := recipes()
	short.Name, short.ShortName = "", "Cook"
	if !Installable(short) || NameOf(short) != "Cook" {
		t.Error("a short name alone doesn't do")
	}
}

func TestAnAppNeedsHTTPSOrThisDevice(t *testing.T) {
	for origin, want := range map[string]bool{
		"https://recipes.example": true, "http://recipes.example": false,
		"http://localhost:8080": true, "http://127.0.0.1:8080": true, "http://[::1]:8080": true,
		"http://localhost.example": false, "file://": false,
	} {
		m := recipes()
		m.Page, m.Start = origin+"/", origin+"/home"
		if got := Installable(m); got != want {
			t.Errorf("%s: %v", origin, got)
		}
	}
}

func TestTheIconIsTheSmallestLargeEnough(t *testing.T) {
	icon := func(u string, size int) engine.ManifestIcon {
		return engine.ManifestIcon{URL: u, Size: size, Plain: true}
	}
	for want, icons := range map[string][]engine.ManifestIcon{
		"512":     {icon("192", 192), icon("1024", 1024), icon("512", 512)},
		"256":     {icon("drawing", 0), icon("256", 256), icon("48", 48)},
		"drawing": {icon("drawing", 0), {URL: "mask", Size: 512}},
		"":        nil,
	} {
		if got := IconOf(engine.Manifest{Icons: icons}); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestAnAppHasTheAddressesOfItsScope(t *testing.T) {
	a := App{Scope: "https://example.com/mail/"}
	for u, want := range map[string]bool{
		"https://example.com/mail/":            true,
		"https://example.com:443/mail/inbox?x": true,
		"https://example.com/mailbox":          false,
		"https://example.com/":                 false,
		"http://example.com/mail/":             false,
		"https://mail.example.com/mail/":       false,
		"https://example.com.evil.test/mail/":  false,
		"about:blank":                          false,
	} {
		if got := a.Has(u); got != want {
			t.Errorf("%s: %v", u, got)
		}
	}
	if !(App{Scope: "https://example.com"}).Has("https://example.com/any") {
		t.Error("a scope with no path isn't the whole site")
	}
}

// png is an icon saved for an app about to be installed.
func png(t *testing.T, m *Manager) string {
	t.Helper()
	icon := m.NewIconPath("1")
	if err := os.WriteFile(icon, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	return icon
}

func TestTheListIsKeptAcrossARestart(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	changes := 0
	m.OnChanged(func() { changes++ })
	main := m.Install(recipes(), "", "", png(t, m))
	work := m.Install(recipes(), "ab12", " Work recipes ", png(t, m))
	if main.ID == work.ID || main.Name != "Recipes" || work.Name != "Work recipes" {
		t.Fatalf("installed %+v and %+v", main, work)
	}
	m.SetName(main.ID, "Cooking")
	m.SetName(main.ID, "  ")
	if changes != 3 {
		t.Fatalf("%d changes heard, want 3", changes)
	}

	again := New(dir)
	if !reflect.DeepEqual(again.List(), m.List()) {
		t.Fatalf("kept %+v, want %+v", again.List(), m.List())
	}
	if a, ok := again.Installed(recipes().ID, ""); !ok || a.ID != main.ID || a.Name != "Cooking" {
		t.Fatalf("Main's is %+v", a)
	}
	if a, ok := again.Installed(recipes().ID, "ab12"); !ok || a.ID != work.ID {
		t.Fatalf("the workspace's is %+v", a)
	}
	if _, ok := again.Installed(recipes().ID, "cd34"); ok {
		t.Fatal("another workspace has it")
	}
}

func TestRemoveTakesTheIconToo(t *testing.T) {
	m := New(t.TempDir())
	a := m.Install(recipes(), "", "", png(t, m))
	icon := m.IconPath(a.ID)
	if b, err := os.ReadFile(icon); err != nil || string(b) != "png" {
		t.Fatalf("its icon is %q, %v", b, err)
	}
	m.Remove(a.ID)
	if _, ok := m.Get(a.ID); ok || len(m.List()) != 0 {
		t.Fatal("it is still listed")
	}
	if _, err := os.Stat(icon); !os.IsNotExist(err) {
		t.Fatalf("its icon is still there: %v", err)
	}
	m.Remove(a.ID)
}
