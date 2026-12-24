//go:build extensions

package chromeapi

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"projectb/engine"
	"projectb/tabs"
	"projectb/timeline"
)

// chrome.contextMenus: an extension's items in the right-click menu of a page. An extension
// makes them once, as it is installed, and expects them from then on, so they are kept in the
// profile, in extension-menus.json. The rules, for which items show and what a press tells, are
// Chrome's (context_menu_helpers.cc and menu_manager.cc).

const (
	// maxMenuItems is how many items an extension can have.
	maxMenuItems = 1000
	// maxMenuTitle and maxMenuSelection are how long a title may be, and the selection in one.
	maxMenuTitle     = 75
	maxMenuSelection = 50
	// menuSaveDelay is the wait before the items are written: an extension makes many at once.
	menuSaveDelay = time.Second
)

// menuItem is one item. A menu's items are in the order they show, whatever their parents. Those
// only for the extension's button ("action") or for a tab's menu ("tab") are kept and not shown.
type menuItem struct {
	ID        string   `json:"id"`
	Parent    string   `json:"parent,omitempty"`
	Type      string   `json:"type"`
	Title     string   `json:"title,omitempty"`
	Contexts  []string `json:"contexts"`
	Documents []string `json:"documents,omitempty"`
	Targets   []string `json:"targets,omitempty"`
	Checked   bool     `json:"checked,omitempty"`
	Hidden    bool     `json:"hidden,omitempty"`
	Disabled  bool     `json:"disabled,omitempty"`
}

// extensionMenu is an extension's items. They are those of one version: the next one makes its
// own as it is installed.
type extensionMenu struct {
	Version string      `json:"version"`
	Items   []*menuItem `json:"items"`
}

func (m *extensionMenu) item(id string) *menuItem {
	if i := slices.IndexFunc(m.Items, func(x *menuItem) bool { return x.ID == id }); i >= 0 {
		return m.Items[i]
	}
	return nil
}

func (m *extensionMenu) children(parent string) []*menuItem {
	var out []*menuItem
	for _, x := range m.Items {
		if x.Parent == parent {
			out = append(out, x)
		}
	}
	return out
}

// under says whether item id is ancestor or below it.
func (m *extensionMenu) under(id, ancestor string) bool {
	for id != "" {
		if id == ancestor {
			return true
		}
		id = m.item(id).Parent
	}
	return false
}

// run is the radio items beside x with nothing else between: one of them is always chosen.
func (m *extensionMenu) run(x *menuItem) []*menuItem {
	list := m.children(x.Parent)
	from := slices.Index(list, x)
	to := from
	for from > 0 && list[from-1].Type == "radio" {
		from--
	}
	for to < len(list) && list[to].Type == "radio" {
		to++
	}
	return list[from:to]
}

// pick chooses radio item x, and no other beside it.
func (m *extensionMenu) pick(x *menuItem) {
	for _, r := range m.run(x) {
		r.Checked = r == x
	}
}

// settle leaves one item chosen in each run of radio items under parent: the last that was, or
// the first when none was.
func (m *extensionMenu) settle(parent string) {
	list := m.children(parent)
	for i := 0; i < len(list); {
		if list[i].Type != "radio" {
			i++
			continue
		}
		run := m.run(list[i])
		chosen := run[0]
		for _, r := range run {
			if r.Checked {
				chosen = r
			}
		}
		m.pick(chosen)
		i += len(run)
	}
}

// menus are all extensions' items, by extension.
type menus struct {
	path string
	// post runs a function on the main thread.
	post func(func())
	by   map[string]*extensionMenu
	save *time.Timer
}

// KeepMenus says where the profile is, and brings back the items kept in it.
func (a *API) KeepMenus(dir string, post func(func())) {
	a.menus = menus{path: filepath.Join(dir, "extension-menus.json"), post: post, by: map[string]*extensionMenu{}}
	if b, err := os.ReadFile(a.menus.path); err == nil {
		if err := json.Unmarshal(b, &a.menus.by); err != nil {
			timeline.Errorf("extensions: %s: %v", a.menus.path, err)
		}
	}
}

// DropMenus forgets the items of extensions that are gone.
func (a *API) DropMenus() {
	for id := range a.menus.by {
		if _, ok := a.ext.Get(id); !ok {
			delete(a.menus.by, id)
			a.saveMenus()
		}
	}
}

// saveMenus writes the items once no more have come for a moment.
func (a *API) saveMenus() {
	if a.menus.save == nil {
		a.menus.save = time.AfterFunc(menuSaveDelay, func() { a.menus.post(a.WriteMenus) })
		return
	}
	a.menus.save.Reset(menuSaveDelay)
}

// WriteMenus writes the items now, if any wait to be.
func (a *API) WriteMenus() {
	if a.menus.save == nil {
		return
	}
	a.menus.save.Stop()
	a.menus.save = nil
	b, _ := json.Marshal(a.menus.by)
	if err := os.WriteFile(a.menus.path, append(b, '\n'), 0o600); err != nil {
		timeline.Errorf("extensions: %v", err)
	}
}

// menuOf is an extension's items, none when they are another version's.
func (a *API) menuOf(e engine.Extension) *extensionMenu {
	m := a.menus.by[e.ID]
	if m == nil || m.Version != e.Version {
		m = &extensionMenu{Version: e.Version}
		a.menus.by[e.ID] = m
	}
	return m
}

// menuProperties is what create and update take. An update names only what changes.
type menuProperties struct {
	ID        *string          `json:"id"`
	Type      string           `json:"type"`
	Title     *string          `json:"title"`
	Checked   *bool            `json:"checked"`
	Contexts  []string         `json:"contexts"`
	Visible   *bool            `json:"visible"`
	Enabled   *bool            `json:"enabled"`
	Documents *[]string        `json:"documentUrlPatterns"`
	Targets   *[]string        `json:"targetUrlPatterns"`
	Parent    json.RawMessage  `json:"parentId"`
	OnClick   *json.RawMessage `json:"onclick"`
}

var (
	errMenuTitle   = errors.New("All menu items except for separators must have a title")
	errMenuChecked = errors.New(`Only items with type "radio" or "checkbox" can be checked`)
	errMenuOnClick = errors.New("Extensions using event pages or Service Workers cannot pass an onclick parameter to chrome.contextMenus.create. Instead, use the chrome.contextMenus.onClicked event.")
	errMenuID      = errors.New("Extensions using event pages or Service Workers must pass an id parameter to chrome.contextMenus.create")
)

// menuID reads an item's id as a call gives it. Every item of ours has a string for one; a
// number, which Chrome gives an item made without an id, names none.
func menuID(raw json.RawMessage) (string, bool) {
	var id string
	return id, json.Unmarshal(raw, &id) == nil
}

func noMenuItem(raw json.RawMessage) error {
	id, ok := menuID(raw)
	if !ok {
		id = string(raw)
	}
	return fmt.Errorf("Cannot find menu item with id %s", id)
}

// parent finds the item p names as the parent.
func (m *extensionMenu) parent(raw json.RawMessage) (string, error) {
	id, ok := menuID(raw)
	x := m.item(id)
	if !ok || x == nil {
		return "", noMenuItem(raw)
	}
	if x.Type != "normal" {
		return "", errors.New(`Parent items must have type "normal"`)
	}
	return id, nil
}

// set gives x what p says, all but its parent; x is unchanged when p can't be.
func (x *menuItem) set(p menuProperties) error {
	next := *x
	next.Type = cmp.Or(p.Type, x.Type)
	if p.Title != nil {
		next.Title = *p.Title
	}
	if next.Title == "" && next.Type != "separator" {
		return errMenuTitle
	}
	if p.Contexts != nil {
		if slices.Contains(p.Contexts, "launcher") {
			return errors.New("Only packaged apps are allowed to use 'launcher' context")
		}
		next.Contexts = p.Contexts
	}
	for _, patterns := range []struct {
		from *[]string
		to   *[]string
	}{{p.Documents, &next.Documents}, {p.Targets, &next.Targets}} {
		if patterns.from == nil {
			continue
		}
		for _, pattern := range *patterns.from {
			if !validPattern(pattern) {
				return fmt.Errorf("Invalid url pattern '%s'", pattern)
			}
		}
		*patterns.to = *patterns.from
	}
	if p.Visible != nil {
		next.Hidden = !*p.Visible
	}
	if p.Enabled != nil {
		next.Disabled = !*p.Enabled
	}
	*x = next
	return nil
}

func init() {
	functions["contextMenus.create"] = func(a *API, c call) (any, error) {
		var p menuProperties
		c.arg(0, &p)
		m := a.menuOf(a.caller(c))
		switch {
		case p.ID == nil:
			return nil, errMenuID
		case len(m.Items) >= maxMenuItems:
			return nil, fmt.Errorf("An extension can create a maximum of %d menu items.", maxMenuItems)
		case *p.ID == "" || m.item(*p.ID) != nil:
			return nil, fmt.Errorf("Cannot create item with duplicate id %s", *p.ID)
		case p.OnClick != nil:
			return nil, errMenuOnClick
		}
		x := &menuItem{ID: *p.ID, Type: "normal", Contexts: []string{"page"}}
		if err := x.set(p); err != nil {
			return nil, err
		}
		if given(p.Parent) {
			parent, err := m.parent(p.Parent)
			if err != nil {
				return nil, err
			}
			x.Parent = parent
		}
		x.Checked = p.Checked != nil && *p.Checked && (x.Type == "checkbox" || x.Type == "radio")
		m.Items = append(m.Items, x)
		if x.Checked && x.Type == "radio" {
			m.pick(x)
		}
		m.settle(x.Parent)
		a.saveMenus()
		return nil, nil
	}

	functions["contextMenus.update"] = func(a *API, c call) (any, error) {
		m := a.menuOf(a.caller(c))
		var raw json.RawMessage
		var p menuProperties
		c.arg(0, &raw)
		c.arg(1, &p)
		id, ok := menuID(raw)
		x := m.item(id)
		if !ok || x == nil {
			return nil, noMenuItem(raw)
		}
		if p.OnClick != nil {
			return nil, errMenuOnClick
		}
		if t := cmp.Or(p.Type, x.Type); p.Checked != nil && *p.Checked && t != "checkbox" && t != "radio" {
			return nil, errMenuChecked
		}
		parent := x.Parent
		if given(p.Parent) {
			var err error
			if parent, err = m.parent(p.Parent); err != nil {
				return nil, err
			}
			if m.under(parent, id) {
				return nil, errors.New("Cannot make an item a child of itself or of an item under it")
			}
		}
		if err := x.set(p); err != nil {
			return nil, err
		}
		if was := x.Parent; parent != was {
			// It goes last in its new place.
			x.Parent = parent
			i := slices.Index(m.Items, x)
			m.Items = append(slices.Delete(m.Items, i, i+1), x)
			m.settle(was)
		}
		switch {
		case x.Type != "checkbox" && x.Type != "radio":
			x.Checked = false
		case p.Checked != nil && x.Type == "checkbox":
			x.Checked = *p.Checked
		case p.Checked != nil && *p.Checked: // One of the radio items stays chosen, so none is unchosen.
			m.pick(x)
		}
		m.settle(x.Parent)
		a.saveMenus()
		return nil, nil
	}

	functions["contextMenus.remove"] = func(a *API, c call) (any, error) {
		m := a.menuOf(a.caller(c))
		var raw json.RawMessage
		c.arg(0, &raw)
		id, ok := menuID(raw)
		x := m.item(id)
		if !ok || x == nil {
			return nil, noMenuItem(raw)
		}
		gone := map[string]bool{}
		for _, y := range m.Items {
			gone[y.ID] = m.under(y.ID, id)
		}
		m.Items = slices.DeleteFunc(m.Items, func(y *menuItem) bool { return gone[y.ID] })
		m.settle(x.Parent)
		a.saveMenus()
		return nil, nil
	}

	functions["contextMenus.removeAll"] = func(a *API, c call) (any, error) {
		a.menuOf(a.caller(c)).Items = nil
		a.saveMenus()
		return nil, nil
	}
}

func given(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "null" }

// MenuRow is one row of an extension's part of a page's menu.
type MenuRow struct {
	// ID is the item's, "" for the row an extension with several items has for them.
	ID    string
	Title string
	// Type is the item's: "normal", "checkbox", "radio" or "separator".
	Type    string
	Checked bool
	Enabled bool
	Rows    []MenuRow
}

// ExtensionRow is an extension's row in a page's menu.
type ExtensionRow struct {
	Extension engine.Extension
	MenuRow
}

// MenuRows is what the extensions that are on add to the menu of a press on cm in a tab's page:
// a row each, by title, an extension's only item, or its name with its items under it. Our own
// pages have none.
func (a *API) MenuRows(t tabs.Tab, cm engine.ContextMenu) []ExtensionRow {
	if t.Page != "" {
		return nil
	}
	page := cmp.Or(cm.FrameURL, t.URL)
	var out []ExtensionRow
	for _, e := range a.enabled() {
		// One whose background didn't start would never hear of a choice.
		if a.menus.by[e.ID] == nil || e.Failed {
			continue
		}
		rows := a.menuOf(e).rows("", cm, page)
		switch {
		case len(rows) == 0 || !slices.ContainsFunc(rows, func(r MenuRow) bool { return r.Type != "separator" }):
		case len(rows) == 1 && rows[0].Type == "normal":
			out = append(out, ExtensionRow{e, rows[0]})
		default:
			out = append(out, ExtensionRow{e, MenuRow{Title: e.Name, Type: "normal", Enabled: true, Rows: rows}})
		}
	}
	slices.SortStableFunc(out, func(x, y ExtensionRow) int {
		return strings.Compare(strings.ToLower(x.Title), strings.ToLower(y.Title))
	})
	return out
}

// rows are the items under parent that a press on cm shows, in a frame at address page.
func (m *extensionMenu) rows(parent string, cm engine.ContextMenu, page string) []MenuRow {
	var out []MenuRow
	for _, x := range m.children(parent) {
		if x.Hidden || !x.fits(cm, page) {
			continue
		}
		r := MenuRow{ID: x.ID, Title: menuTitle(x.Title, cm.Selection), Type: x.Type, Checked: x.Checked, Enabled: !x.Disabled}
		if x.Type == "normal" {
			r.Rows = m.rows(x.ID, cm, page)
		}
		out = append(out, r)
	}
	return out
}

// fits says whether an item is for a press on cm, in a frame at address page.
func (x *menuItem) fits(cm engine.ContextMenu, page string) bool {
	matches := func(patterns []string, address string) bool {
		return len(patterns) == 0 || slices.ContainsFunc(patterns, func(p string) bool { return matchURL(p, address) })
	}
	is := func(context string) bool { return slices.Contains(x.Contexts, context) }
	media := cm.Media == "image" || cm.Media == "video" || cm.Media == "audio"
	switch {
	case !matches(x.Documents, page):
		return false
	case is("all"),
		cm.Selection != "" && is("selection"),
		cm.Editable && is("editable"),
		cm.Subframe && is("frame"),
		cm.Link != "" && is("link") && matches(x.Targets, cm.Link),
		media && is(cm.Media) && matches(x.Targets, cm.Src):
		return true
	}
	// "page" is a press on nothing else.
	return is("page") && cm.Link == "" && cm.Selection == "" && !cm.Editable && cm.Media == ""
}

// menuTitle is an item's title as it shows: %s is the selection, and & marks a key, which our
// menus don't have, && being an & itself.
func menuTitle(title, selection string) string {
	title = strings.NewReplacer("&&", "&", "&", "").Replace(title)
	return cut(strings.ReplaceAll(title, "%s", cut(strings.Join(strings.Fields(selection), " "), maxMenuSelection)), maxMenuTitle)
}

func cut(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return strings.TrimSpace(string(r[:most-1])) + "…"
	}
	return s
}

// MenuChosen tells an extension that its item was chosen from the menu of a press on cm in a
// tab's page.
func (a *API) MenuChosen(id, item string, tab engine.TabID, cm engine.ContextMenu) {
	t, ok := a.get(tab)
	e, _ := a.ext.Get(id)
	if !ok || !e.Enabled {
		return
	}
	m := a.menuOf(e)
	x := m.item(item)
	if x == nil {
		return
	}
	info := map[string]any{"menuItemId": x.ID, "editable": cm.Editable, "pageUrl": t.URL, "frameId": cm.FrameID}
	for key, value := range map[string]string{"parentMenuItemId": x.Parent, "linkUrl": cm.Link, "srcUrl": cm.Src, "frameUrl": cm.FrameURL, "selectionText": cm.Selection} {
		if value != "" {
			info[key] = value
		}
	}
	if cm.Media == "image" || cm.Media == "video" || cm.Media == "audio" {
		info["mediaType"] = cm.Media
	}
	if x.Type == "checkbox" || x.Type == "radio" {
		info["wasChecked"] = x.Checked
		if x.Type == "radio" {
			m.pick(x)
		} else {
			x.Checked = !x.Checked
		}
		info["checked"] = x.Checked
		a.saveMenus()
	}
	a.eng.PressExtension(id, tab)
	a.dispatchPress(tab, id, "contextMenus.onClicked", info, a.tabFor(e, t))
}
