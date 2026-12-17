package launcher

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// On the Mac an entry is a small app in ~/Applications, where Launchpad and Spotlight find it:
// a script that opens the app with the entry's arguments, and the icon. It is made here, so it
// has no quarantine and macOS opens it with no question. It is signed ad hoc, with no identity,
// as a browser's are, so that what keeps a list of apps by signature takes it.

type mac struct {
	dir, appID, executable string
	failed                 func(error)
	// jobs run one after another, away from the caller: sips and codesign take a tenth of a
	// second.
	jobs chan func() error
}

func (m *mac) Works() bool { return true }

// New returns the launchers of the app running now, whose bundle identifier is appID. failed
// hears what went wrong with one, on a goroutine of its own.
func New(appID string, failed func(error)) Launchers {
	home, err := os.UserHomeDir()
	if err != nil {
		failed(err)
	}
	executable, err := os.Executable()
	if err != nil {
		failed(err)
	}
	m := &mac{dir: filepath.Join(home, "Applications"), appID: appID, executable: executable, failed: failed, jobs: make(chan func() error, 64)}
	go func() {
		for job := range m.jobs {
			if err := job(); err != nil {
				m.failed(err)
			}
		}
	}()
	return m
}

func (m *mac) Set(e Entry, answered func(Answer)) {
	m.jobs <- func() error { return m.set(e) }
	answered(Added)
}
func (m *mac) Remove(id string) { m.jobs <- func() error { return m.remove(id) } }

// OnOpened: an entry starts the app with its Args.
func (m *mac) OnOpened(func(string)) {}

func (m *mac) Window(string) string   { return "" }
func (m *mac) SetBadge(string, int64) {}

func (m *mac) bundleID(id string) string { return m.appID + ".app." + id }

// find is the entry called id's app, by its identifier, as the person may have renamed it in
// Finder; "" for none.
func (m *mac) find(id string) (string, error) {
	plists, err := filepath.Glob(filepath.Join(m.dir, "*.app", "Contents", "Info.plist"))
	if err != nil {
		return "", err
	}
	for _, p := range plists {
		if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte("<string>"+m.bundleID(id)+"</string>")) {
			return filepath.Dir(filepath.Dir(p)), nil
		}
	}
	return "", nil
}

func (m *mac) remove(id string) error {
	app, err := m.find(id)
	if err != nil || app == "" {
		return err
	}
	return os.RemoveAll(app)
}

func (m *mac) set(e Entry) error {
	// Made whole beside its place, under a name Finder hides, and moved there once signed.
	made := filepath.Join(m.dir, "."+m.bundleID(e.ID))
	if err := os.RemoveAll(made); err != nil {
		return err
	}
	defer os.RemoveAll(made)
	for _, d := range []string{"MacOS", "Resources"} {
		if err := os.MkdirAll(filepath.Join(made, "Contents", d), 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(made, "Contents", "Info.plist"), m.plist(e), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(made, "Contents", "MacOS", "launch"), []byte(m.script(e)), 0o755); err != nil {
		return err
	}
	// sips says it did well with a picture it can't read, and makes nothing.
	icon := filepath.Join(made, "Contents", "Resources", "AppIcon.icns")
	if err := run("/usr/bin/sips", "-s", "format", "icns", "-z", "512", "512", e.Icon, "--out", icon); err != nil {
		return err
	}
	if _, err := os.Stat(icon); err != nil {
		return fmt.Errorf("no icon of %s: %v", e.Icon, err)
	}
	if err := run("/usr/bin/codesign", "--force", "--sign", "-", made); err != nil {
		return err
	}
	if err := m.remove(e.ID); err != nil {
		return err
	}
	place, err := m.place(e.Name)
	if err != nil {
		return err
	}
	return os.Rename(made, place)
}

// place is a path for an app called name that nothing has: an app the person has by that name
// stays theirs.
func (m *mac) place(name string) (string, error) {
	// A slash parts folders, and Finder shows a colon as one. A name that starts with a dot
	// hides the app.
	name = strings.TrimLeft(strings.Map(func(r rune) rune {
		switch {
		case r == '/' || r == ':':
			return '-'
		case r < ' ' || r == 0x7f:
			return -1
		}
		return r
	}, name), ". ")
	if r := []rune(name); len(r) > 60 {
		name = strings.TrimSpace(string(r[:60]))
	}
	if name == "" {
		name = "App"
	}
	for n := 1; ; n++ {
		p := filepath.Join(m.dir, name+".app")
		if n > 1 {
			p = filepath.Join(m.dir, fmt.Sprintf("%s %d.app", name, n))
		}
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
			return p, nil
		} else if err != nil {
			return "", err
		}
	}
}

// plist says the launcher has no Dock icon and no menu of its own while it runs, which is a
// moment, and which processor it is for: macOS offers to install Rosetta for a script's app
// that doesn't say.
func (m *mac) plist(e Entry) []byte {
	arch := map[string]string{"arm64": "arm64", "amd64": "x86_64"}[runtime.GOARCH]
	var name bytes.Buffer
	xml.EscapeText(&name, []byte(e.Name))
	return fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleIdentifier</key><string>%s</string>
  <key>CFBundleName</key><string>%s</string>
  <key>CFBundleDisplayName</key><string>%[2]s</string>
  <key>CFBundleExecutable</key><string>launch</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleVersion</key><string>1</string>
  <key>LSArchitecturePriority</key><array><string>%s</string></array>
  <key>LSUIElement</key><true/>
</dict>
</plist>
`, m.bundleID(e.ID), name.String(), arch)
}

// script opens the app where it is now, or wherever macOS knows it to be once it has moved. A
// new copy is asked for, as macOS gives arguments only to one it starts: the app hands them to
// the copy that runs. An executable in no bundle, a build's, is run itself.
func (m *mac) script(e Entry) string {
	var args strings.Builder
	for _, a := range e.Args {
		args.WriteString(" " + quote(a))
	}
	bundle, _, in := strings.Cut(m.executable, ".app/Contents/MacOS/")
	if !in {
		return "#!/bin/sh\nexec " + quote(m.executable) + args.String() + "\n"
	}
	return "#!/bin/sh\n" +
		"/usr/bin/open -n -a " + quote(bundle+".app") + " --args" + args.String() + " ||\n" +
		"  exec /usr/bin/open -n -b " + quote(m.appID) + " --args" + args.String() + "\n"
}

// quote is s as one word of a shell's.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func run(name string, args ...string) error {
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %v: %s", filepath.Base(name), err, bytes.TrimSpace(out))
	}
	return nil
}
