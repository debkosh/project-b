package launcher

import (
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func setup(t *testing.T) (*mac, Entry) {
	t.Helper()
	icon := filepath.Join(t.TempDir(), "icon.png")
	f, err := os.Create(icon)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 192, 192))); err != nil {
		t.Fatal(err)
	}
	m := &mac{dir: filepath.Join(t.TempDir(), "Applications"), appID: "test.browser", executable: "/Applications/Bob's Browser.app/Contents/MacOS/browser"}
	return m, Entry{ID: "p1.a1", Name: "Recipes", Icon: icon, Args: []string{"--app=a1"}}
}

// names are the folder's entries, hidden ones too.
func names(t *testing.T, m *mac) []string {
	t.Helper()
	list, err := os.ReadDir(m.dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range list {
		out = append(out, e.Name())
	}
	return out
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestAnEntryIsASignedAppThatMacOSReads(t *testing.T) {
	m, e := setup(t)
	e.Name = `Tom & "Jo's" </string> $(x)`
	must(t, m.set(e))
	got := names(t, m)
	if len(got) != 1 {
		t.Fatalf("made %v", got)
	}
	app := filepath.Join(m.dir, got[0])
	must(t, run("/usr/bin/codesign", "--verify", "--strict", app))
	plist := filepath.Join(app, "Contents", "Info.plist")
	out, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleName", "raw", plist).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != e.Name {
		t.Fatalf("the name reads %q, %v", out, err)
	}
}

// The script's words reach open as they were given, whatever is in them.
func TestTheScriptOpensTheAppWithTheArguments(t *testing.T) {
	m, e := setup(t)
	e.Args = []string{"--root=/Users/o'neil/a b", "--app=$(touch x)"}
	run := func(script string) []string {
		out, err := exec.Command("/bin/sh", "-c", script).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return strings.Split(strings.TrimSpace(string(out)), "\n")
	}
	asWords := strings.NewReplacer("exec /usr/bin/open", "printf '%s\\n' open", "/usr/bin/open", "false")
	if got, want := run(asWords.Replace(m.script(e))), append([]string{"open", "-n", "-b", "test.browser", "--args"}, e.Args...); !slices.Equal(got, want) {
		t.Fatalf("moved, it runs %q", got)
	}
	if got, want := run(strings.ReplaceAll(m.script(e), "/usr/bin/open", "printf '%s\\n' open")), append([]string{"open", "-n", "-a", "/Applications/Bob's Browser.app", "--args"}, e.Args...); !slices.Equal(got, want) {
		t.Fatalf("it runs %q", got)
	}
	m.executable = "/tmp/build/browser"
	if got := m.script(e); !strings.HasPrefix(got, "#!/bin/sh\nexec '/tmp/build/browser' '--root=") {
		t.Fatalf("a build runs %q", got)
	}
}

func TestSettingAgainRenamesAndRemoveTakesItAway(t *testing.T) {
	m, e := setup(t)
	must(t, m.set(e))
	other := e
	other.ID, other.Name = "p1.a2", "Maps"
	must(t, m.set(other))
	e.Name = "Cook"
	must(t, m.set(e))
	if got := names(t, m); !slices.Equal(got, []string{"Cook.app", "Maps.app"}) {
		t.Fatalf("renamed: %v", got)
	}
	// Renamed in Finder, it is still found.
	must(t, os.Rename(filepath.Join(m.dir, "Cook.app"), filepath.Join(m.dir, "Dinner.app")))
	must(t, m.remove(e.ID))
	must(t, m.remove(e.ID))
	if got := names(t, m); !slices.Equal(got, []string{"Maps.app"}) {
		t.Fatalf("removed: %v", got)
	}
}

func TestAnAppThePersonHasStaysTheirs(t *testing.T) {
	m, e := setup(t)
	theirs := filepath.Join(m.dir, "Recipes.app")
	must(t, os.MkdirAll(theirs, 0o755))
	must(t, m.set(e))
	must(t, m.set(e))
	if got := names(t, m); !slices.Equal(got, []string{"Recipes 2.app", "Recipes.app"}) {
		t.Fatalf("made %v", got)
	}
	must(t, m.remove(e.ID))
	if got := names(t, m); !slices.Equal(got, []string{"Recipes.app"}) {
		t.Fatalf("left %v", got)
	}
}

func TestANameStaysInTheFolder(t *testing.T) {
	m, _ := setup(t)
	for name, want := range map[string]string{
		"../../etc":              "-..-etc.app",
		".hidden":                "hidden.app",
		"a/b:c\n":                "a-b-c.app",
		"...":                    "App.app",
		strings.Repeat("é", 300): strings.Repeat("é", 60) + ".app",
	} {
		if got, err := m.place(name); err != nil || got != filepath.Join(m.dir, want) {
			t.Errorf("%q goes to %q, %v, want %q", name, got, err, want)
		}
	}
}

func TestAnIconThatCannotBeReadLeavesNothing(t *testing.T) {
	m, e := setup(t)
	garbage := filepath.Join(t.TempDir(), "icon.png")
	must(t, os.WriteFile(garbage, []byte("<html>"), 0o644))
	for _, icon := range []string{"/nowhere.png", garbage} {
		e.Icon = icon
		if err := m.set(e); err == nil {
			t.Fatalf("no error for %s", icon)
		}
	}
	if got := names(t, m); len(got) != 0 {
		t.Fatalf("left %v", got)
	}
}
