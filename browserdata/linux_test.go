package browserdata

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	// testdata/home is a Mac's.
	goos = "darwin"
	os.Exit(m.Run())
}

// linuxHome is a Linux home made of testdata/home's profiles: Chrome's in .config, with
// its passwords as Linux seals them (testdata/linux), Firefox's in its snap's folder and
// Zen's in its Flatpak's.
func linuxHome(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	as := filepath.Join(home, "Library/Application Support")
	for from, to := range map[string]string{
		"Google/Chrome": ".config/google-chrome",
		"Firefox":       "snap/firefox/common/.mozilla/firefox",
		"zen":           ".var/app/app.zen_browser.zen/.zen",
	} {
		if err := os.CopyFS(filepath.Join(tmp, to), os.DirFS(filepath.Join(as, from))); err != nil {
			t.Fatal(err)
		}
	}
	personal := filepath.Join(tmp, ".config/google-chrome/Default")
	os.Remove(filepath.Join(personal, "Login Data For Account"))
	if err := copyFile("testdata/linux/Login Data", filepath.Join(personal, "Login Data")); err != nil {
		t.Fatal(err)
	}
	return tmp
}

// On Linux a browser's profiles are in its own folder under the home, or its Flatpak's or
// its snap's; a Mac's home has none of them.
func TestFindOnLinux(t *testing.T) {
	var got []string
	ps := map[string]Profile{}
	for _, b := range find(linuxHome(t), "linux") {
		for _, p := range b.Profiles {
			got = append(got, b.Name+" · "+p.Name)
			ps[b.ID+"/"+p.Name] = p
		}
	}
	want := []string{"Chrome · Personal", "Chrome · Work", "Firefox · default-release", "Zen · Default (release)"}
	if !slices.Equal(got, want) {
		t.Fatalf("found %q; want %q", got, want)
	}
	if c, err := ps["chrome/Personal"].Counts(); err != nil || c.Bookmarks == 0 || c.Pages == 0 || c.Passwords != 3 {
		t.Errorf("Chrome · Personal holds %+v, %v", c, err)
	}
	if c, err := ps["firefox/default-release"].Counts(); err != nil || c.Bookmarks == 0 || c.Pages == 0 || c.Passwords != 2 {
		t.Errorf("Firefox holds %+v, %v", c, err)
	}
	if bs := find(home, "linux"); len(bs) != 0 {
		t.Errorf("a Mac's home on Linux has %v", bs)
	}
	if s := support("/home/asha", "linux"); s != "/home/asha/.config" {
		t.Errorf("Linux's folder of browsers is %s", s)
	}
}

// Linux's passwords: "v10" under "peanuts", which asks for nothing, and "v11" under the
// Secret Service's item, one round.
func TestLoginsOnLinux(t *testing.T) {
	dir := filepath.Join(linuxHome(t), ".config/google-chrome/Default")
	k, _ := kindOf("chrome")
	var asked []string
	secret := func(s string) func(string, string) ([]byte, error) {
		return func(service, _ string) ([]byte, error) {
			asked = append(asked, service)
			return []byte(s), nil
		}
	}
	short := func(ls []Login) string {
		var out []string
		for _, l := range ls {
			out = append(out, l.Username+" "+l.Password)
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}
	got, err := chromiumLogins(dir, k, Keys{Secret: secret("test-secret-service")}, "linux")
	if err != nil || short(got) != "alice s3cret!, bob hunter2, gita tr0ub4dor" || !slices.Equal(asked, []string{"Chrome Safe Storage"}) {
		t.Errorf("Chrome on Linux: %q, %v, asked %q", short(got), err, asked)
	}
	if _, err := chromiumLogins(dir, k, Keys{}, "linux"); err != ErrNoSecret {
		t.Errorf("with no Secret Service: %v", err)
	}
	if l, err := chromiumLogins(dir, k, Keys{Secret: secret("not it")}, "linux"); err != ErrWrongKey {
		t.Errorf("with the wrong secret: %q, %v", short(l), err)
	}
	// The Mac's key, 1003 rounds, opens none of them.
	if l, err := chromiumLogins(dir, k, Keys{Secret: secret("test-secret-service")}, "darwin"); err == nil {
		t.Errorf("as a Mac's: %q", short(l))
	}
}
