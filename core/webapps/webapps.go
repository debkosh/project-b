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

	"projectb/engine"
	"projectb/timeline"
)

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
	// Theme is the site's colour, "#rrggbb", or "" when it named none.
	Theme string `json:"theme,omitempty"`
}

// file is webapps.json.
type file struct {
	Apps []App `json:"apps"`
}

// iconSize is the size the systems' largest icons are made from.
const iconSize = 512

// NameOf is the name a manifest offers its app under: its name, or its short one.
func NameOf(m engine.Manifest) string {
	if n := strings.TrimSpace(m.Name); n != "" {
		return n
	}
	return strings.TrimSpace(m.ShortName)
}

// IconOf is the one an app's icon is made from: the smallest large enough, else the largest,
// and one that says no size only where none does. "" when there is none to show as it is.
func IconOf(m engine.Manifest) string {
	var best *engine.ManifestIcon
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

// Installable says whether the page m is of offers itself as an app: it came over https, or from this device, and its manifest names the app, the page it starts
// at, an icon, and a way to show it that isn't a browser's tab.
func Installable(m engine.Manifest) bool {
	page, err := url.Parse(m.Page)
	if err != nil || !trusted(page) {
		return false
	}
	start, err := url.Parse(m.Start)
	if err != nil || !m.StartGiven || !sameOrigin(page, start) {
		return false
	}
	return m.ID != "" && NameOf(m) != "" && IconOf(m) != "" && slices.Contains([]string{"standalone", "minimal-ui", "fullscreen"}, m.Display)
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

// Under says whether the app starts under scope, a service worker's, so the worker is its.
func (a App) Under(scope string) bool { return App{Scope: scope}.Has(a.Start) }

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

// NewIconPath is where to save the icon of an app about to be installed, by a name of the
// caller's, in a folder made here. Install moves it.
func (m *Manager) NewIconPath(name string) string {
	dir := filepath.Join(m.dir, "webapps")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		timeline.Errorf("webapps: %v", err)
	}
	return filepath.Join(dir, "new-"+name+".png")
}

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

// Make is the app of a manifest, for a workspace, under name, or under the manifest's own for "",
// and takes the PNG at icon as its icon. It is on the list once Added; Drop forgets one that won't
// be. The caller has checked it is Installable.
func (m *Manager) Make(f engine.Manifest, workspace, name, icon string) App {
	if name = strings.TrimSpace(name); name == "" {
		name = NameOf(f)
	}
	b := make([]byte, 8)
	rand.Read(b)
	a := App{ID: hex.EncodeToString(b), ManifestID: f.ID, Workspace: workspace, Name: name, Start: f.Start, Scope: f.Scope, Theme: f.Theme}
	if err := os.Rename(icon, m.IconPath(a.ID)); err != nil {
		timeline.Errorf("webapps: %s's icon: %v", a.Name, err)
	}
	return a
}

// Add puts an app made by Make on the list. The caller has checked its site isn't Installed.
func (m *Manager) Add(a App) {
	m.list = append(m.list, a)
	m.changed()
}

// Drop takes the icon of an app made by Make away, when it isn't to be added.
func (m *Manager) Drop(a App) {
	if err := os.Remove(m.IconPath(a.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		timeline.Warnf("webapps: %v", err)
	}
}

// Install makes the app of a manifest and adds it.
func (m *Manager) Install(f engine.Manifest, workspace, name, icon string) App {
	a := m.Make(f, workspace, name, icon)
	m.Add(a)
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
	m.Drop(m.list[i])
	m.list = slices.Delete(m.list, i, i+1)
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
