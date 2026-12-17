//go:build !android

package launcher

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"

	"github.com/debkosh/project-b/oskit/internal/portal"
	"github.com/debkosh/project-b/oskit/internal/portaltest"
)

func TestMain(m *testing.M) { os.Exit(portaltest.Run(m)) }

// fakeLauncher is the DynamicLauncher portal, whose person answers with code.
type fakeLauncher struct {
	code uint32
	no   *dbus.Error
	got  chan []any
}

// fileRule is the portal's for an entry's file (validate_desktop_file_id, and Flatpak's own for a
// name): the Flatpak's id and more parts, each starting with no digit, a "-" only in the last.
var fileRule = regexp.MustCompile(`^org\.example\.Browser(\.[A-Za-z_][A-Za-z0-9_]*)*\.[A-Za-z_-][A-Za-z0-9_-]*\.desktop$`)

func (f *fakeLauncher) PrepareInstall(sender dbus.Sender, parent, name string, icon dbus.Variant, options map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	f.got <- []any{"prepare", name, icon, options}
	if f.no != nil {
		return "/", f.no
	}
	token, _ := options["handle_token"].Value().(string)
	return portaltest.Respond(sender, token, f.code, map[string]dbus.Variant{"token": dbus.MakeVariant("a-token")}), nil
}

func (f *fakeLauncher) Install(token, file, entry string, options map[string]dbus.Variant) *dbus.Error {
	f.got <- []any{"install", token, file, entry}
	if !fileRule.MatchString(file) {
		return dbus.NewError("org.freedesktop.portal.Error.InvalidArgument", []any{"Desktop file id is not valid"})
	}
	return nil
}

func (f *fakeLauncher) Uninstall(file string, options map[string]dbus.Variant) *dbus.Error {
	f.got <- []any{"uninstall", file}
	return nil
}

func picture(t *testing.T, w, h int) string {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range m.Pix {
		m.Pix[i] = 255
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "icon.png")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// An entry is asked for with its name and icon, and once the person says yes it is written as a
// desktop file named for the Flatpak, which starts it with the entry's arguments. One they turn
// down is written nowhere and is no fault. Remove takes it away.
func TestTheLauncherPortal(t *testing.T) {
	portaltest.Need(t)
	f := &fakeLauncher{got: make(chan []any, 4)}
	if err := portaltest.Desktop.Export(f, portal.Path, dynamicLauncher); err != nil {
		t.Fatal(err)
	}
	if _, err := prop.Export(portaltest.Desktop, portal.Path, prop.Map{dynamicLauncher: {"SupportedLauncherTypes": {Value: uint32(3)}}}); err != nil {
		t.Fatal(err)
	}
	next := func() []any {
		t.Helper()
		select {
		case c := <-f.got:
			return c
		case <-time.After(5 * time.Second):
			t.Fatal("the portal was asked nothing")
			return nil
		}
	}
	t.Setenv("FLATPAK_ID", "org.example.Browser")
	failed := make(chan error, 4)
	l := New("", func(err error) { failed <- err }).(*linux)
	if l.Works() {
		t.Fatal("works with no command to start the app with")
	}
	l.command = "browser"
	if !l.supported() {
		t.Fatal("the portal has launchers for sites, and it says not")
	}

	e := Entry{ID: "12ab", Name: "Recipes", URL: "https://recipes.test/", Icon: picture(t, 64, 64), Args: []string{"--root=/home/a b", `--app=100%"$`}}
	answers := make(chan Answer, 1)
	set := func() { l.Set(e, func(a Answer) { answers <- a }) }
	became := func(want Answer) {
		t.Helper()
		select {
		case got := <-answers:
			if got != want {
				t.Fatalf("it became %d, want %d", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no answer")
		}
	}
	set()
	ask := next()
	options, _ := ask[3].(map[string]dbus.Variant)
	if ask[0] != "prepare" || ask[1] != "Recipes" || options["launcher_type"].Value() != uint32(2) || options["editable_name"].Value() != false || options["target"].Value() != "https://recipes.test/" {
		t.Fatalf("asked %v", ask)
	}
	icon, _ := ask[2].(dbus.Variant).Value().([]any)
	if len(icon) != 2 || icon[0] != "bytes" {
		t.Fatalf("the icon is %v", ask[2].(dbus.Variant).Signature())
	}
	want := "[Desktop Entry]\nType=Application\n" +
		`Exec="browser" "--root=/home/a b" "--app=100%%\\"\\$"` +
		"\nStartupWMClass=org.example.Browser.app_12ab\n"
	if got := next(); got[0] != "install" || got[1] != "a-token" || got[2] != "org.example.Browser.app_12ab.desktop" || got[3] != want {
		t.Fatalf("installed %q, want %q", got, want)
	}

	became(Added)

	f.code = 1
	set()
	next()
	became(TurnedDown)
	l.Remove("12ab")
	if got := next(); got[0] != "uninstall" || got[1] != "org.example.Browser.app_12ab.desktop" {
		t.Fatalf("after a no, %v, want only the remove", got)
	}
	select {
	case err := <-failed:
		t.Fatal(err)
	default:
	}

	// Ubuntu 24.04's answer to every icon (docs/web-apps.md).
	f.no = dbus.NewError("org.freedesktop.portal.Error.InvalidArgument", []any{"Dynamic launcher icon failed validation"})
	set()
	next()
	became(Refused)
	if err := <-failed; !strings.Contains(err.Error(), "icon failed validation") {
		t.Fatalf("refused for %v", err)
	}
}

// A count goes out as the signal docks listen for, naming the entry's desktop file, and is
// hidden again at 0.
func TestTheBadge(t *testing.T) {
	portaltest.Need(t)
	if err := portaltest.Desktop.AddMatchSignal(dbus.WithMatchInterface(launcherEntry)); err != nil {
		t.Fatal(err)
	}
	signals := make(chan *dbus.Signal, 4)
	portaltest.Desktop.Signal(signals)
	defer portaltest.Desktop.RemoveSignal(signals)
	l := &linux{app: "org.example.Browser", failed: func(err error) { t.Error(err) }}
	for _, count := range []int64{3, 0} {
		l.SetBadge("12ab", count)
		select {
		case s := <-signals:
			says, _ := s.Body[1].(map[string]dbus.Variant)
			if s.Body[0] != "application://org.example.Browser.app_12ab.desktop" || says["count"].Value() != count || says["count-visible"].Value() != (count > 0) {
				t.Fatalf("%d is told as %v", count, s.Body)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no signal")
		}
	}
}

func TestCommandOf(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.desktop")
	if err := os.WriteFile(file, []byte("[Desktop Entry]\nName=A\nExec=browser %U\nIcon=a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := commandOf(file); got != "browser" {
		t.Fatalf("%q", got)
	}
	if got := commandOf(file + "none"); got != "" {
		t.Fatalf("%q with no file", got)
	}
}

// A wide picture is made square on a clear ground, and a large one is made to fit.
func TestSquareIcon(t *testing.T) {
	for _, c := range []struct{ w, h, side int }{{64, 64, 64}, {64, 48, 64}, {1024, 1024, 512}, {700, 350, 512}} {
		b, err := squareIcon(picture(t, c.w, c.h))
		if err != nil {
			t.Fatal(err)
		}
		m, err := png.Decode(bytes.NewReader(b))
		if err != nil || m.Bounds().Dx() != c.side || m.Bounds().Dy() != c.side {
			t.Fatalf("%dx%d is %v, %v", c.w, c.h, m.Bounds(), err)
		}
		if _, _, _, a := m.At(c.side/2, c.side/2).RGBA(); a != 0xffff {
			t.Fatalf("%dx%d has no picture in its middle", c.w, c.h)
		}
		if _, _, _, a := m.At(c.side/2, 0).RGBA(); (a == 0) != (c.w > c.h) {
			t.Fatalf("%dx%d at its top has alpha %d", c.w, c.h, a)
		}
	}
	if _, err := squareIcon(filepath.Join(t.TempDir(), "none.png")); err == nil || !strings.Contains(err.Error(), "no such file") {
		t.Fatalf("no picture: %v", err)
	}
}
