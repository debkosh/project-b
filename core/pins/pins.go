// Package pins owns the profile's pinned tabs. A pin is a saved place in a workspace: an
// address, with its page's title and icon (Titled, Iconed). A pin outlives the tabs
// open for it: closing one keeps the pin, and after a restart, which restores no tabs, it
// has none until it is opened. Only unpinning it, or deleting its workspace, removes it.
// The list is one small file in the profile, pins.json beside workspaces.json, read when
// the app starts and written when it changes: each pin's id, which Go makes and never
// changes, its workspace, address, title and icon, in the order pinned, a new pin after
// the others of its workspace. Which tab is open for a pin is the tabs' (tabs.Tab.Pin).
//
// Pins go in folders, and folders in folders. A folder is a row of the same list, with no
// address, and what is in it comes straight after it, so the list is the order they show in.
package pins

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"projectb/timeline"
)

// Pin is one pin, as the file holds it.
type Pin struct {
	ID        string `json:"id"`
	Workspace string `json:"workspace"`
	URL       string `json:"url"`
	Title     string `json:"title"`
	// Favicon is a data: URL, or "" when the page had none.
	Favicon string `json:"favicon"`
	// Folder is the id of the folder it is in, "" at the top level.
	Folder string `json:"folder,omitempty"`
	// Named says the person gave it its title, which then stands in place of its tab's.
	Named bool `json:"named,omitempty"`
	// IsFolder says it is a folder, its name in Title, and Closed that what is in it is hidden.
	IsFolder bool `json:"isFolder,omitempty"`
	Closed   bool `json:"closed,omitempty"`
}

// Manager owns the list.
type Manager struct {
	path      string
	list      []Pin
	onChanged []func()
}

// New returns a manager for the list in the profile folder dir, read here.
func New(dir string) *Manager {
	m := &Manager{path: filepath.Join(dir, "pins.json"), list: []Pin{}}
	if b, err := os.ReadFile(m.path); err == nil {
		if err := json.Unmarshal(b, &m.list); err != nil {
			timeline.Errorf("pins: %s: %v", m.path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		timeline.Errorf("pins: %v", err)
	}
	return m
}

// List returns a copy of the pins, in their order.
func (m *Manager) List() []Pin { return append([]Pin{}, m.list...) }

// Get returns a pin by its id.
func (m *Manager) Get(id string) (Pin, bool) {
	if i := m.Index(id); i >= 0 {
		return m.list[i], true
	}
	return Pin{}, false
}

// Index is where a pin is in the order, or -1 when there is no such pin.
func (m *Manager) Index(id string) int {
	return slices.IndexFunc(m.list, func(p Pin) bool { return p.ID == id })
}

// OnChanged subscribes to a pin or folder being made, changed, moved or removed.
func (m *Manager) OnChanged(f func()) { m.onChanged = append(m.onChanged, f) }

// Add makes a pin of an address in a workspace, after that workspace's other pins, with an
// id Go makes: eight hex digits.
func (m *Manager) Add(workspace, url, title, favicon string) Pin {
	p := Pin{ID: m.newID(), Workspace: workspace, URL: url, Title: title, Favicon: favicon}
	m.list = slices.Insert(m.list, m.last(workspace), p)
	m.changed()
	return p
}

// last is where a new row at the end of a workspace's top level goes.
func (m *Manager) last(workspace string) int {
	at := len(m.list)
	for i, q := range m.list {
		if q.Workspace == workspace {
			at = i + 1
		}
	}
	return at
}

// end is where the row at i ends: after all that is in it, for a folder.
func (m *Manager) end(i int) int {
	in := map[string]bool{m.list[i].ID: true}
	for i++; i < len(m.list) && in[m.list[i].Folder]; i++ {
		in[m.list[i].ID] = true
	}
	return i
}

// With is a pin, or a folder and all that is in it, by their ids.
func (m *Manager) With(id string) (ids []string) {
	if i := m.Index(id); i >= 0 {
		for _, p := range m.list[i:m.end(i)] {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

// folder is where the folder id is in the list.
func (m *Manager) folder(id string) (int, error) {
	if i := m.Index(id); i >= 0 && m.list[i].IsFolder {
		return i, nil
	}
	return -1, errors.New("no folder " + id)
}

// AddFolder makes an open folder in a workspace, last in the folder in, or at the top level
// for "".
func (m *Manager) AddFolder(workspace, name, in string) (Pin, error) {
	at := m.last(workspace)
	if in != "" {
		i, err := m.folder(in)
		if err != nil {
			return Pin{}, err
		}
		if m.list[i].Workspace != workspace {
			return Pin{}, errors.New("folder " + in + " is in another workspace")
		}
		at = m.end(i)
	}
	f := Pin{ID: m.newID(), Workspace: workspace, Title: name, Folder: in, IsFolder: true}
	m.list = slices.Insert(m.list, at, f)
	m.changed()
	return f, nil
}

// Wrap makes an open folder in a row's place, with the row in it.
func (m *Manager) Wrap(id, name string) (Pin, error) {
	i := m.Index(id)
	if i < 0 {
		return Pin{}, errors.New("no pin " + id)
	}
	f := Pin{ID: m.newID(), Workspace: m.list[i].Workspace, Title: name, Folder: m.list[i].Folder, IsFolder: true}
	m.list[i].Folder = f.ID
	m.list = slices.Insert(m.list, i, f)
	m.changed()
	return f, nil
}

// Rename gives a pin or a folder a name of the person's.
func (m *Manager) Rename(id, name string) error {
	i := m.Index(id)
	name = strings.TrimSpace(name)
	if i < 0 || name == "" {
		return errors.New("no pin " + id + ", or no name")
	}
	m.list[i].Title, m.list[i].Named = name, !m.list[i].IsFolder
	m.changed()
	return nil
}

// Titled tells of a pin's page showing at an address with a title: as it shows, and again,
// left, as its tab closes. A pin with no title yet takes it at once, and one with a title
// when its tab closes, so a count of unread mail that changes doesn't write the file each
// time. The title of another page, such as a sign-in page the pin's led to, isn't the pin's,
// and one that is only the address tells nothing. A name the person gave stays.
func (m *Manager) Titled(id, address, title string, left bool) {
	i := m.Index(id)
	if i < 0 {
		return
	}
	p := &m.list[i]
	if p.IsFolder || p.Named || p.Title == title || plain(address) != plain(p.URL) || untitled(title, p.URL) || !left && !untitled(p.Title, p.URL) {
		return
	}
	p.Title = title
	m.changed()
}

// Iconed tells of the icon of a pin's page at an address, as Titled does of its title: a pin
// with none takes it at once, and one with an icon takes a later one when its tab closes. A
// page with no icon leaves the pin's as it was.
func (m *Manager) Iconed(id, address, favicon string, left bool) {
	i := m.Index(id)
	if i < 0 || favicon == "" {
		return
	}
	p := &m.list[i]
	if p.IsFolder || p.Favicon == favicon || plain(address) != plain(p.URL) || !left && p.Favicon != "" {
		return
	}
	p.Favicon = favicon
	m.changed()
}

// untitled says whether a title tells no more than the address u.
func untitled(title, u string) bool {
	t, u := plain(strings.TrimSpace(title)), plain(u)
	site := u
	if i := strings.IndexAny(u, "/?#"); i >= 0 {
		site = u[:i]
	}
	return t == "" || t == u || t == site
}

// plain is an address with what sites change on their own left out: http or https, www. and
// a last slash.
func plain(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	return strings.TrimSuffix(strings.TrimPrefix(u, "www."), "/")
}

// SetClosed closes a folder or opens it.
func (m *Manager) SetClosed(id string, closed bool) error {
	i, err := m.folder(id)
	if err != nil {
		return err
	}
	if m.list[i].Closed != closed {
		m.list[i].Closed = closed
		m.changed()
	}
	return nil
}

// Move puts a pin, or a folder with all that is in it, in a workspace, its own or another:
// into the folder in, or at the top level for "", before the row before, or last for "". A
// folder can't go into itself. That there is such a workspace is the caller's to see.
func (m *Manager) Move(id, workspace, in, before string) error {
	i := m.Index(id)
	if i < 0 {
		return errors.New("no pin " + id)
	}
	if before == id {
		return errors.New("a row can't go before itself")
	}
	row := slices.Clone(m.list[i:m.end(i)])
	rest := &Manager{list: slices.Delete(slices.Clone(m.list), i, i+len(row))}
	at := rest.last(workspace)
	if in != "" {
		f, err := rest.folder(in) // one inside the row isn't in the rest
		if err != nil {
			return err
		}
		if rest.list[f].Workspace != workspace {
			return errors.New("folder " + in + " is in another workspace")
		}
		at = rest.end(f)
	}
	if before != "" {
		if at = rest.Index(before); at < 0 || rest.list[at].Folder != in || rest.list[at].Workspace != workspace {
			return errors.New("row " + before + " isn't in folder " + in)
		}
	}
	row[0].Folder = in
	for j := range row {
		row[j].Workspace = workspace
	}
	m.list = slices.Insert(rest.list, at, row...)
	m.changed()
	return nil
}

// RemoveFolder takes a folder out of the list; what is in it moves out to where it was.
func (m *Manager) RemoveFolder(id string) error {
	i, err := m.folder(id)
	if err != nil {
		return err
	}
	out := m.list[i].Folder
	m.list = slices.Delete(m.list, i, i+1)
	for j := range m.list {
		if m.list[j].Folder == id {
			m.list[j].Folder = out
		}
	}
	m.changed()
	return nil
}

// Remove takes a pin out of the list. A folder goes by RemoveFolder.
func (m *Manager) Remove(id string) error {
	i := m.Index(id)
	if i < 0 || m.list[i].IsFolder {
		return errors.New("no pin " + id)
	}
	m.list = slices.Delete(m.list, i, i+1)
	m.changed()
	return nil
}

// RemoveWorkspace takes a workspace's pins out of the list, as the workspace is deleted.
func (m *Manager) RemoveWorkspace(workspace string) {
	n := len(m.list)
	m.list = slices.DeleteFunc(m.list, func(p Pin) bool { return p.Workspace == workspace })
	if len(m.list) != n {
		m.changed()
	}
}

func (m *Manager) newID() string {
	for {
		b := make([]byte, 4)
		rand.Read(b)
		if id := hex.EncodeToString(b); m.Index(id) < 0 {
			return id
		}
	}
}

func (m *Manager) changed() {
	m.save()
	for _, f := range m.onChanged {
		f()
	}
}

func (m *Manager) save() {
	b, _ := json.MarshalIndent(m.list, "", "  ")
	// A new file renamed over the old, so no reader and no crash sees half of one.
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		timeline.Errorf("pins: %v", err)
		return
	}
	if err := os.Rename(tmp, m.path); err != nil {
		timeline.Errorf("pins: %v", err)
	}
}
