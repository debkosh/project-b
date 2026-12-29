package app

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"projectb/commands"
	"projectb/engine"
	"projectb/shell"
	"projectb/shells"
	"projectb/tabs"
)

// A right-click in a page (docs/daily-driver.md): Go works out what can run there and sends
// it to the window's shell, which draws the menu and says which action was chosen. Go runs
// it. A window has one menu at most, and Go drops it when its tab closes, navigates or stops
// being the one shown.

// contextMenu is what a shell is sent: what the press was on, and what can run there.
type contextMenu struct {
	ID  int          `json:"id"`
	Tab engine.TabID `json:"tab"`
	engine.ContextMenu
	Actions []menuAction `json:"actions"`
	// Thumb is a phone's picture of the image pressed, a PNG data URL, once the engine
	// has fetched it: Go sends the menu again with it.
	Thumb string `json:"thumb,omitempty"`
	// url is the page's address when the menu opened, to drop it once the tab navigates.
	url string
}

// menuAction is one thing a menu can run: its id, which never changes once released, the
// title a shell shows, the group it belongs to, and a submenu's own actions.
type menuAction struct {
	ID      string       `json:"id"`
	Title   string       `json:"title"`
	Group   string       `json:"group"`
	Enabled bool         `json:"enabled"`
	Actions []menuAction `json:"actions,omitempty"`
	// Type is "checkbox", "radio" or "separator" for an extension's item that is one, with
	// Checked for its state. An extension's row has the extension's name in From and its icon, a
	// data: URL, in Icon, as its title may be anything.
	Type    string `json:"type,omitempty"`
	Checked bool   `json:"checked,omitempty"`
	Icon    string `json:"icon,omitempty"`
	From    string `json:"from,omitempty"`
}

// quoteLimit is how much of a selection a title quotes.
const quoteLimit = 24

// thumbSize is the longer side of a phone menu's picture of its image, in pixels: the head
// shows it at 40 points on a screen of density up to 3.
const thumbSize = 120

// contextMenus keeps each window's open menu.
type contextMenus struct {
	a    *App
	e    engine.Engine
	last int
	open map[engine.WindowID]*contextMenu
	// saves are the images asked of the engine and not yet saved, by path, with what to
	// do once they are; saved counts them, for the next path.
	saves map[string]func(ok bool)
	saved int
	// extensions are the extensions' rows, and runExtension runs one of them, by its id; nil
	// with no extensions.
	extensions   func(t tabs.Tab, cm engine.ContextMenu) []menuAction
	runExtension func(tab engine.TabID, cm engine.ContextMenu, id string)
}

// sharedDir is where a phone's menu puts the images it shares, copies and shows: emptied at
// each start, as what took one has read it by then.
func (c *contextMenus) sharedDir() string { return filepath.Join(c.a.dir, "shared") }

func newContextMenus(a *App, e engine.Engine) *contextMenus {
	c := &contextMenus{a: a, e: e, open: map[engine.WindowID]*contextMenu{}, saves: map[string]func(bool){}}
	if a.dir != "" {
		os.RemoveAll(c.sharedDir())
	}
	a.Tabs.OnChanged(func(t tabs.Tab) {
		if m := c.open[a.Tabs.WindowOf(t.ID)]; m != nil && m.Tab == t.ID && t.URL != m.url {
			c.drop(a.Tabs.WindowOf(t.ID))
		}
	})
	a.Tabs.OnListChanged(func() {
		for w, m := range c.open {
			if a.Tabs.WindowOf(m.Tab) != w || a.Tabs.ActiveIn(w) != m.Tab {
				c.drop(w)
			}
		}
	})
	return c
}

// shellPart takes the shell's answers.
func (c *contextMenus) shellPart() shell.Part {
	return shell.Part{
		Snapshot: func(map[string]any) {},
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			var r struct {
				ID   int    `json:"id"`
				Item string `json:"item"`
			}
			switch t {
			case "contextMenuChoose":
				json.Unmarshal(msg, &r)
				if m := c.open[w]; m != nil && m.ID == r.ID {
					c.drop(w)
					c.run(m, r.Item)
				}
			case "contextMenuClose":
				json.Unmarshal(msg, &r)
				if m := c.open[w]; m != nil && m.ID == r.ID {
					c.drop(w)
				}
			default:
				return false
			}
			return true
		},
	}
}

// show opens a menu for a right-click in tab's page, in place of any its window had.
func (c *contextMenus) show(tab engine.TabID, cm engine.ContextMenu) {
	t, ok := c.a.Tabs.Get(tab)
	w := c.a.Tabs.WindowOf(tab)
	if !ok || w == 0 {
		return
	}
	c.last++
	m := &contextMenu{ID: c.last, Tab: tab, ContextMenu: cm, Actions: c.actions(t, cm), url: t.URL}
	c.open[w] = m
	c.a.Shell.SendTo(w, map[string]any{"t": "contextMenu", "contextMenu": m})
	// A phone's sheet shows the image beside its address, once the engine has it.
	if c.phone() && cm.Media == "image" && opens(cm.Src) {
		c.saveImage(m, thumbSize, func(path string, ok bool) {
			b, err := os.ReadFile(path)
			os.Remove(path)
			if !ok || err != nil || c.open[w] != m {
				return
			}
			m.Thumb = "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
			c.a.Shell.SendTo(w, map[string]any{"t": "contextMenu", "contextMenu": m})
		})
	}
}

// phone says whether the shell chosen is a phone's, whose long-press sheet downloads,
// shares and copies images too.
func (c *contextMenus) phone() bool { return c.a.onPhone() }

// onPhone says whether the shell in use is a phone's.
func (a *App) onPhone() bool {
	id := a.shells.InUse()
	return slices.ContainsFunc(shells.All(), func(s shells.Shell) bool { return s.ID == id && s.Phone })
}

// saveImage asks the engine for m's image as a PNG in the shared folder, at most maxSize
// pixels on its longer side (0 keeps its size), and runs done with its path once it is
// there, or not.
func (c *contextMenus) saveImage(m *contextMenu, maxSize int, done func(path string, ok bool)) {
	c.saved++
	path := filepath.Join(c.sharedDir(), fmt.Sprintf("image-%d.png", c.saved))
	c.saves[path] = func(ok bool) { done(path, ok) }
	c.e.SaveImage(m.Tab, m.Src, path, maxSize)
}

// imageSaved runs what waited on the image at path.
func (c *contextMenus) imageSaved(path string, ok bool) {
	if done := c.saves[path]; done != nil {
		delete(c.saves, path)
		done(ok)
	}
}

func (c *contextMenus) drop(w engine.WindowID) {
	if c.open[w] == nil {
		return
	}
	delete(c.open, w)
	c.a.Shell.SendTo(w, map[string]any{"t": "contextMenu", "contextMenu": nil})
}

// actions is what can run for a press on cm in tab t's page, by group.
func (c *contextMenus) actions(t tabs.Tab, cm engine.ContextMenu) []menuAction {
	var list []menuAction
	phone := c.phone()
	add := func(group, id, title string, enabled bool) {
		list = append(list, menuAction{ID: id, Title: title, Group: group, Enabled: enabled})
	}
	if cm.Link != "" {
		if opens(cm.Link) {
			add("link", "link.newTab", "Open Link in New Tab", true)
			var others []menuAction
			for _, ws := range c.a.Workspaces.List() {
				if ws.ID != t.Workspace {
					others = append(others, menuAction{ID: "link.workspace." + ws.ID, Title: ws.Name, Group: "link", Enabled: true})
				}
			}
			if len(others) > 0 {
				list = append(list, menuAction{ID: "link.workspace", Title: "Open Link in Workspace", Group: "link", Enabled: true, Actions: others})
			}
			add("link", "link.newWindow", "Open Link in New Window", true)
		}
		add("link", "link.copy", "Copy Link", true)
		// A phone has no Save panel: its sheet downloads at once, and shares.
		switch {
		case !phone && opens(cm.Link):
			add("link", "link.saveAs", "Save Link As…", true)
		case phone:
			if strings.TrimSpace(cm.LinkText) != "" {
				add("link", "link.copyText", "Copy Link Text", true)
			}
			if opens(cm.Link) {
				add("link", "link.download", "Download Link", true)
			}
			add("link", "link.share", "Share Link", true)
		}
	}
	if cm.Src != "" && cm.Media == "image" {
		if opens(cm.Src) {
			add("image", "image.newTab", "Open Image in New Tab", true)
			if phone {
				add("image", "image.download", "Download Image", true)
				add("image", "image.copy", "Copy Image", true)
				add("image", "image.share", "Share Image", true)
			} else {
				add("image", "image.saveAs", "Save Image As…", true)
			}
		}
		add("image", "image.copyAddress", "Copy Image Address", true)
	}
	if cm.Misspelt != "" {
		for i, word := range cm.Suggestions {
			add("spelling", "spelling."+strconv.Itoa(i), word, true)
		}
		if len(cm.Suggestions) == 0 {
			add("spelling", "spelling.none", "No Suggestions", false)
		}
	}
	selected := strings.TrimSpace(cm.Selection) != ""
	if cm.Editable {
		add("edit", "edit.undo", "Undo", true)
		add("edit", "edit.redo", "Redo", true)
		add("edit", "edit.cut", "Cut", selected)
		add("edit", "edit.copy", "Copy", selected)
		add("edit", "edit.paste", "Paste", true)
		add("edit", "edit.selectAll", "Select All", true)
	} else if selected {
		add("selection", "selection.copy", "Copy", true)
	}
	if selected {
		add("selection", "selection.search", "Search for “"+quote(cm.Selection)+"”", true)
	}
	if cm.Link == "" && cm.Src == "" && !selected && !cm.Editable {
		add("page", "page.back", "Back", t.CanGoBack)
		add("page", "page.forward", "Forward", t.CanGoForward)
		add("page", "page.reload", "Reload", true)
		add("page", "page.print", "Print…", true)
	}
	if c.extensions != nil {
		list = append(list, c.extensions(t, cm)...)
	}
	// As Developer Tools in the menu bar (actions.go): a Mac's, and not for a page of ours.
	if !phone && t.Web() && c.a.Commands.Platform() == commands.Mac {
		add("inspect", "page.inspect", "Inspect", true)
	}
	return list
}

// run does what action id of menu m says.
func (c *contextMenus) run(m *contextMenu, id string) {
	if _, ok := c.a.Tabs.Get(m.Tab); !ok || !m.has(id) {
		return
	}
	tab, _ := c.a.Tabs.Get(m.Tab)
	home := tab.Workspace
	edit := func(cmd engine.EditCommand) {
		// The menu may have taken the keyboard: the page gets it back first.
		c.e.FocusTab(c.a.Tabs.WindowOf(m.Tab), m.Tab)
		c.e.Edit(cmd)
	}
	switch {
	case strings.HasPrefix(id, "spelling."):
		if i, err := strconv.Atoi(strings.TrimPrefix(id, "spelling.")); err == nil {
			// As in edit: the page gets the keyboard back first.
			c.e.FocusTab(c.a.Tabs.WindowOf(m.Tab), m.Tab)
			c.e.ReplaceMisspelling(m.Tab, m.Suggestions[i])
		}
	case strings.HasPrefix(id, "extension."):
		// What it opens may want the keyboard; until then the page has it back.
		c.e.FocusTab(c.a.Tabs.WindowOf(m.Tab), m.Tab)
		c.runExtension(m.Tab, m.ContextMenu, id)
	case id == "link.newTab":
		c.a.Tabs.OpenFrom(m.Tab, m.Link, home, false)
	case id == "link.newWindow":
		c.a.NewWindowWith(c.a.Tabs.OpenFrom(m.Tab, m.Link, home, false))
	case strings.HasPrefix(id, "link.workspace."):
		c.a.Tabs.OpenIntoWorkspace(m.Tab, m.Link, strings.TrimPrefix(id, "link.workspace."))
	case id == "link.copy":
		c.e.WriteClipboard(m.Link)
	case id == "link.copyText":
		c.e.WriteClipboard(strings.TrimSpace(m.LinkText))
	case id == "link.download":
		c.e.DownloadURL(m.Tab, m.Link, "", false)
	case id == "link.share":
		c.e.ShareText(c.a.Tabs.WindowOf(m.Tab), m.Link)
	case id == "image.download":
		c.e.DownloadURL(m.Tab, m.Src, "", false)
	case id == "image.copy":
		c.saveImage(m, 0, func(path string, ok bool) {
			if ok {
				c.e.CopyImage(path)
			}
		})
	case id == "image.share":
		w := c.a.Tabs.WindowOf(m.Tab)
		c.saveImage(m, 0, func(path string, ok bool) {
			if ok {
				c.e.ShareFile(w, path, engine.Rect{})
			}
		})
	case id == "link.saveAs":
		c.e.DownloadURL(m.Tab, m.Link, "", true)
	case id == "image.saveAs":
		c.e.DownloadURL(m.Tab, m.Src, "", true)
	case id == "image.newTab":
		c.a.Tabs.OpenFrom(m.Tab, m.Src, home, false)
	case id == "image.copyAddress":
		c.e.WriteClipboard(m.Src)
	case id == "selection.copy":
		c.e.WriteClipboard(m.Selection)
	case id == "selection.search":
		c.a.Tabs.OpenFrom(m.Tab, c.a.Tabs.SearchURL(m.Selection), home, true)
	case id == "edit.undo":
		edit(engine.EditUndo)
	case id == "edit.redo":
		edit(engine.EditRedo)
	case id == "edit.cut":
		edit(engine.EditCut)
	case id == "edit.copy":
		edit(engine.EditCopy)
	case id == "edit.paste":
		edit(engine.EditPaste)
	case id == "edit.selectAll":
		edit(engine.EditSelectAll)
	case id == "page.back":
		c.a.Tabs.GoBackIn(m.Tab)
	case id == "page.forward":
		c.a.Tabs.GoForwardIn(m.Tab)
	case id == "page.reload":
		c.a.Tabs.ReloadTab(m.Tab, false)
	case id == "page.print":
		c.a.print(c.e, m.Tab)
	case id == "page.inspect":
		c.a.openTools(m.Tab)
		c.e.InspectMenuTarget(m.Tab)
	}
}

// has says whether the menu offered action id, enabled.
func (m *contextMenu) has(id string) bool {
	var find func([]menuAction) bool
	find = func(list []menuAction) bool {
		for _, a := range list {
			if a.ID == id && a.Enabled && a.Actions == nil || find(a.Actions) {
				return true
			}
		}
		return false
	}
	return find(m.Actions)
}

// opens says whether a tab can load u: a web page, a file, or data, not script or mail.
func opens(u string) bool {
	p, err := url.Parse(u)
	if err != nil {
		return false
	}
	switch p.Scheme {
	case "http", "https", "file", "data", "blob":
		return true
	}
	return false
}

// quote is the start of a selection or a name, on one line, for a title.
func quote(s string) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > quoteLimit {
		return strings.TrimRight(string(r[:quoteLimit]), " ,") + "…"
	}
	return string(r)
}
