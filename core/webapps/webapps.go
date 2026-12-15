// Package webapps owns the profile's installed sites (docs/web-apps.md): which page offers
// itself as an app, the list of those installed, and which addresses are an app's own. The
// list is one small file in the profile, webapps.json, read when the app starts and written
// when it changes; each app's icon is a PNG beside it, in the folder webapps. Windows, and an
// app's icon where the system keeps apps, are not its concern.
package webapps

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"projectb/timeline"
)

// Manifest is what a page's web app manifest says, as the engine read it: content's parser
// has checked the addresses and put the standard's defaults where the site says nothing.
type Manifest struct {
	// ID tells the app from the others of its site, whatever else in the manifest changes.
	ID        string
	Name      string
	ShortName string
	// Start is the page the app opens at, and StartGiven whether the site named it, where
	// otherwise it is the page the manifest was read on.
	Start      string
	StartGiven bool
	// Scope is the address every page of the app's starts with.
	Scope string
	// Display is how the site asks to be shown: "standalone", "minimal-ui", "fullscreen" or
	// "browser".
	Display string
	Icons   []Icon
}

// Icon is one of a manifest's icons. Size is the largest it says it has, its shorter side in
// pixels, or 0 where it says none or any, as a drawing does.
type Icon struct {
	URL  string
	Size int
	// Plain says it is for showing as it is, and not only as a mask or in one colour.
	Plain bool
}

// App is an installed site, as the file holds it.
type App struct {
	// ID is Go's, made as it is installed, and never changes: its launcher names it.
	ID string `json:"id"`
	// ManifestID is the site's own, and Workspace the workspace it was installed from, whose
	// logins it has. The two together are one app.
	ManifestID string `json:"manifestId"`
	Workspace  string `json:"workspace"`
	// Name is what the person kept or changed as they installed it.
	Name  string `json:"name"`
	Start string `json:"start"`
	Scope string `json:"scope"`
}

// file is webapps.json.
type file struct {
	Apps []App `json:"apps"`
}

// iconSize is the size the systems' largest icons are made from.
const iconSize = 512

// AppName is the name a manifest offers its app under: its name, or its short one.
func (m Manifest) AppName() string {
	if n := strings.TrimSpace(m.Name); n != "" {
		return n
	}
	return strings.TrimSpace(m.ShortName)
}

// Icon is the one an app's icon is made from: the smallest large enough, else the largest,
// and one that says no size only where none does. "" when there is none to show as it is.
func (m Manifest) Icon() string {
	var best *Icon
	for i := range m.Icons {
		c := &m.Icons[i]
		if !c.Plain || c.URL == "" {
			continue
		}
		switch {
		case best == nil,
			best.Size < iconSize && c.Size > best.Size,
			c.Size >= iconSize && c.Size < best.Size:
			best = c
		}
	}
	if best == nil {
		return ""
	}
	return best.URL
}

// Installable says whether the page at u, whose manifest is m, offers itself as an app: it
// came over https, or from this device, and its manifest names the app, the page it starts
// at, an icon, and a way to show it that isn't a browser's tab.
func Installable(u string, m Manifest) bool {
	page, err := url.Parse(u)
	if err != nil || !trusted(page) {
		return false
	}
	start, err := url.Parse(m.Start)
	if err != nil || !m.StartGiven || !sameOrigin(page, start) {
		return false
	}
	return m.ID != "" && m.AppName() != "" && m.Icon() != "" && slices.Contains([]string{"standalone", "minimal-ui", "fullscreen"}, m.Display)
}

// trusted says whether a page at u has what an app needs a secure page for, its service
// worker: https, or this device itself, where a developer runs a site.
func trusted(u *url.URL) bool {
	switch h := u.Hostname(); u.Scheme {
	case "https":
		return true
	case "http":
		return h == "localhost" || strings.HasSuffix(h, ".localhost") || h == "127.0.0.1" || h == "::1"
	}
	return false
}

func sameOrigin(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}

func port(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	return map[string]string{"http": "80", "https": "443"}[u.Scheme]
}

// Has says whether the address u is one of the app's own: its scope's origin, and a path
// that starts with the scope's, as the standard has it.
func (a App) Has(u string) bool {
	scope, err := url.Parse(a.Scope)
	if err != nil {
		return false
	}
	page, err := url.Parse(u)
	if err != nil || !sameOrigin(scope, page) {
		return false
	}
	return strings.HasPrefix(path(page), path(scope))
}

func path(u *url.URL) string {
	if p := u.EscapedPath(); p != "" {
		return p
	}
	return "/"
}

// Manager owns the list.
type Manager struct {
	dir       string
	list      []App
	onChanged []func()
}

// New returns a manager for the list in the profile folder dir, read here.
func New(dir string) *Manager {
	m := &Manager{dir: dir}
	var f file
	if b, err := os.ReadFile(m.path()); err == nil {
		if err := json.Unmarshal(b, &f); err != nil {
			timeline.Errorf("webapps: %s: %v", m.path(), err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		timeline.Errorf("webapps: %v", err)
	}
	m.list = f.Apps
	return m
}

func (m *Manager) path() string { return filepath.Join(m.dir, "webapps.json") }

// IconPath is where the icon of the app called id is kept, a PNG.
func (m *Manager) IconPath(id string) string { return filepath.Join(m.dir, "webapps", id+".png") }

// OnChanged calls f whenever the list changes.
func (m *Manager) OnChanged(f func()) { m.onChanged = append(m.onChanged, f) }

// List returns a copy of the installed apps, in the order they were installed.
func (m *Manager) List() []App { return slices.Clone(m.list) }

// Get is the app called id.
func (m *Manager) Get(id string) (App, bool) {
	if i := m.index(id); i >= 0 {
		return m.list[i], true
	}
	return App{}, false
}

// Installed is the app a manifest's id has in a workspace.
func (m *Manager) Installed(manifestID, workspace string) (App, bool) {
	i := slices.IndexFunc(m.list, func(a App) bool { return a.ManifestID == manifestID && a.Workspace == workspace })
	if i < 0 {
		return App{}, false
	}
	return m.list[i], true
}

// Install adds the app of a manifest to the list, for a workspace, under name, or under the
// manifest's own for "". The caller has checked it is Installable and not Installed, and saves
// its icon at IconPath.
func (m *Manager) Install(f Manifest, workspace, name string) App {
	if name = strings.TrimSpace(name); name == "" {
		name = f.AppName()
	}
	b := make([]byte, 8)
	rand.Read(b)
	a := App{ID: hex.EncodeToString(b), ManifestID: f.ID, Workspace: workspace, Name: name, Start: f.Start, Scope: f.Scope}
	m.list = append(m.list, a)
	m.changed()
	return a
}

// SetName renames an app. An empty name leaves it as it is.
func (m *Manager) SetName(id, name string) {
	i := m.index(id)
	if name = strings.TrimSpace(name); i < 0 || name == "" || m.list[i].Name == name {
		return
	}
	m.list[i].Name = name
	m.changed()
}

// Remove takes an app off the list, and its icon with it. The site's data stays, which Sites
// clears.
func (m *Manager) Remove(id string) {
	i := m.index(id)
	if i < 0 {
		return
	}
	m.list = slices.Delete(m.list, i, i+1)
	if err := os.Remove(m.IconPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		timeline.Warnf("webapps: %v", err)
	}
	m.changed()
}

func (m *Manager) index(id string) int {
	return slices.IndexFunc(m.list, func(a App) bool { return a.ID == id })
}

func (m *Manager) changed() {
	m.save()
	for _, f := range m.onChanged {
		f()
	}
}

func (m *Manager) save() {
	b, _ := json.MarshalIndent(file{Apps: m.list}, "", "  ")
	// A new file renamed over the old, so no reader and no crash sees half of one.
	tmp := m.path() + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		timeline.Errorf("webapps: %v", err)
		return
	}
	if err := os.Rename(tmp, m.path()); err != nil {
		timeline.Errorf("webapps: %v", err)
	}
}
