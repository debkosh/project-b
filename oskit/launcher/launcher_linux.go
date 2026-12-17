//go:build !android

package launcher

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"

	"github.com/debkosh/project-b/oskit"
	"github.com/debkosh/project-b/oskit/internal/portal"
)

// On Linux an entry is a desktop file of a Flatpak's, which the DynamicLauncher portal writes
// with its icon where the desktop keeps apps, once the person has said yes to a question of the
// desktop's own. The portal makes the entry's start one of the Flatpak's. Outside a Flatpak
// there are none. The entry's windows are told from the app's by their app id, the desktop
// file's name without its ending.

const (
	dynamicLauncher = "org.freedesktop.portal.DynamicLauncher"
	launcherEntry   = "com.canonical.Unity.LauncherEntry"
	// webApp is the portal's launcher type for a site.
	webApp = uint32(2)
	// iconSide is the most the portal takes of an icon.
	iconSide = 512
)

type linux struct {
	// app is the Flatpak's id, "" outside one, and command what starts it inside.
	app, command string
	failed       func(error)
	works        func() bool
	// jobs run one after another, away from the caller: the person answers each Set.
	jobs chan func() error
}

// New returns the launchers of the Flatpak running now; appID is the Mac's. failed hears what
// went wrong with one, on a goroutine of its own.
func New(appID string, failed func(error)) Launchers {
	l := &linux{app: os.Getenv("FLATPAK_ID"), failed: failed, jobs: make(chan func() error, 64)}
	if l.app != "" {
		l.command = commandOf("/app/share/applications/" + l.app + ".desktop")
	}
	l.works = sync.OnceValue(l.supported)
	go func() {
		for job := range l.jobs {
			if err := job(); err != nil {
				l.failed(err)
			}
		}
	}()
	return l
}

// commandOf is the first word of a desktop file's Exec, the command its app starts with.
func commandOf(file string) string {
	b, _ := os.ReadFile(file)
	for line := range strings.Lines(string(b)) {
		if exec, ok := strings.CutPrefix(line, "Exec="); ok {
			command, _, _ := strings.Cut(strings.TrimSpace(exec), " ")
			return command
		}
	}
	return ""
}

func (l *linux) Works() bool { return l.works() }

// supported asks the portal whether this desktop has launchers for sites.
func (l *linux) supported() bool {
	if l.app == "" || l.command == "" {
		return false
	}
	_, p, err := portal.Desktop()
	if err != nil {
		return false
	}
	types, err := p.GetProperty(dynamicLauncher + ".SupportedLauncherTypes")
	if err != nil {
		return false
	}
	n, _ := types.Value().(uint32)
	return n&webApp != 0
}

func (l *linux) Set(e Entry, answered func(Answer)) {
	l.jobs <- func() error {
		a, err := l.set(e)
		oskit.Post(func() { answered(a) })
		return err
	}
}

func (l *linux) Remove(id string) { l.jobs <- func() error { return l.remove(id) } }

// OnOpened: an entry starts the app with its Args.
func (l *linux) OnOpened(func(string)) {}

// Window is also the name of the entry's desktop file, so it keeps to the portal's rule for that
// (flatpak_is_valid_name, from its version 1.19): the Flatpak's own id, then parts that start with
// a letter, as an id needn't.
func (l *linux) Window(id string) string { return l.app + ".app_" + id }

func (l *linux) file(id string) string { return l.Window(id) + ".desktop" }

// SetBadge tells the desktop's dock, which listens for it from any app (Unity's LauncherEntry,
// which KDE's and Ubuntu's take too).
func (l *linux) SetBadge(id string, count int64) {
	conn, _, err := portal.Desktop()
	if err == nil {
		err = conn.Emit("/com/canonical/unity/launcherentry/"+dbus.ObjectPath(id), launcherEntry+".Update",
			"application://"+l.file(id), map[string]dbus.Variant{"count": dbus.MakeVariant(count), "count-visible": dbus.MakeVariant(count > 0)})
	}
	if err != nil {
		l.failed(fmt.Errorf("the count of %s: %w", id, err))
	}
}

// set asks the person, through the desktop, and then has the entry written. One they turn down
// is no fault, and leaves the entry as it was.
func (l *linux) set(e Entry) (Answer, error) {
	icon, err := squareIcon(e.Icon)
	if err != nil {
		return Refused, fmt.Errorf("%s's icon: %w", e.Name, err)
	}
	type bytesIcon struct {
		Kind string
		Data dbus.Variant
	}
	code, got, err := portal.Request(context.Background(), func(_ *dbus.Conn, p dbus.BusObject, token string) (handle dbus.ObjectPath, err error) {
		err = p.Call(dynamicLauncher+".PrepareInstall", 0, "", e.Name, dbus.MakeVariant(bytesIcon{"bytes", dbus.MakeVariant(icon)}), map[string]dbus.Variant{
			"handle_token":  dbus.MakeVariant(token),
			"launcher_type": dbus.MakeVariant(webApp),
			// The app has asked for the name already.
			"editable_name": dbus.MakeVariant(false),
			// The question shows it.
			"target": dbus.MakeVariant(e.URL),
		}).Store(&handle)
		return handle, err
	})
	if err != nil {
		return Refused, fmt.Errorf("the desktop refused %s: %w", e.Name, err)
	}
	if code == 1 {
		return TurnedDown, nil
	}
	token, _ := got["token"].Value().(string)
	if code != 0 || token == "" {
		return Refused, fmt.Errorf("the desktop didn't add %s: it answered %d", e.Name, code)
	}
	_, p, err := portal.Desktop()
	if err == nil {
		err = p.Call(dynamicLauncher+".Install", 0, token, l.file(e.ID), l.entry(e), map[string]dbus.Variant{}).Err
	}
	if err != nil {
		return Refused, fmt.Errorf("the desktop didn't add %s: %w", e.Name, err)
	}
	return Added, nil
}

func (l *linux) remove(id string) error {
	_, p, err := portal.Desktop()
	if err != nil {
		return err
	}
	return p.Call(dynamicLauncher+".Uninstall", 0, l.file(id), map[string]dbus.Variant{}).Err
}

// entry is the desktop file, to which the portal adds the name and the icon.
func (l *linux) entry(e Entry) string {
	exec := quoted(l.command)
	for _, a := range e.Args {
		exec += " " + quoted(a)
	}
	return "[Desktop Entry]\nType=Application\nExec=" + exec +
		"\nStartupWMClass=" + l.Window(e.ID) + "\n"
}

// quoted is an argument as Exec has it: in quotes, with what is special in them escaped, then a
// percent sign doubled, and the backslashes once more, as every value in the file is read.
func quoted(arg string) string {
	arg = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`, "%", "%%").Replace(arg)
	return `"` + strings.ReplaceAll(arg, `\`, `\\`) + `"`
}

// squareIcon is the PNG at path as the portal takes one: square, on a clear ground, and no more
// than iconSide a side.
func squareIcon(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	from, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	size := from.Bounds().Size()
	side := max(size.X, size.Y)
	if side == 0 {
		return nil, errors.New("it is empty")
	}
	if size.X == size.Y && side <= iconSide {
		return b, nil
	}
	whole := image.NewRGBA(image.Rect(0, 0, side, side))
	at := image.Pt((side-size.X)/2, (side-size.Y)/2)
	draw.Draw(whole, image.Rectangle{Min: at, Max: at.Add(size)}, from, from.Bounds().Min, draw.Src)
	var out bytes.Buffer
	err = png.Encode(&out, smaller(whole, iconSide))
	return out.Bytes(), err
}

// smaller is a square picture no more than side a side: each pixel the mean of those it stands
// for.
func smaller(from *image.RGBA, side int) *image.RGBA {
	was := from.Bounds().Dx()
	if was <= side {
		return from
	}
	to := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			var sum [4]int
			n := 0
			for fy := y * was / side; fy < (y+1)*was/side; fy++ {
				for fx := x * was / side; fx < (x+1)*was/side; fx++ {
					for c, v := range from.Pix[from.PixOffset(fx, fy):][:4] {
						sum[c] += int(v)
					}
					n++
				}
			}
			for c := range sum {
				to.Pix[to.PixOffset(x, y)+c] = uint8(sum[c] / n)
			}
		}
	}
	return to
}
