package app

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/debkosh/project-b/browserdata"

	"projectb/timeline"
	"projectb/tones"
	"projectb/workspaces"
)

// Bringing Arc's Spaces over (docs/moving-from-arc.md): each becomes a workspace, with the
// profile's Favorites, its pinned tabs as pins and its open tabs as tabs that load once
// first shown. A pin is in no folder yet, so a folder's come one after another in its place.

// broughtSpaces is what Spaces brought: their workspaces' names, how many Favorites, pins
// and open tabs, how many of those were here already, and how many of Arc's rows aren't web
// pages, which stay there.
type broughtSpaces struct {
	Spaces    []string `json:"spaces"`
	Favorites int      `json:"favorites"`
	Pinned    int      `json:"pinned"`
	Open      int      `json:"open"`
	Already   int      `json:"already"`
	Skipped   int      `json:"skipped"`
}

func (im *importer) addSpaces(s browserdata.Sidebar) broughtSpaces {
	got := broughtSpaces{Spaces: []string{}, Skipped: s.Skipped}
	if len(s.Spaces) == 0 {
		return got
	}
	favorites, over := s.Favorites, []browserdata.Bookmark(nil)
	if len(favorites) > maxFavorites {
		favorites, over = favorites[:maxFavorites], favorites[maxFavorites:]
	}
	got.Favorites = len(favorites)
	in := make([]string, 0, len(s.Spaces)) // the workspaces they went in
	im.a.Tabs.Batch(func() {
		for i, sp := range s.Spaces {
			ws, ok := im.spaceFor(sp, i, in)
			if !ok {
				continue
			}
			in = append(in, ws.ID)
			got.Spaces = append(got.Spaces, ws.Name)
			pinned := browserdata.Tabs(sp.Pinned)
			if i == 0 {
				pinned = append(slices.Clone(over), pinned...)
			}
			im.addPins(ws.ID, pinned, &got)
			im.addOpen(ws.ID, browserdata.Tabs(sp.Open), &got)
		}
	})
	im.addFavorites(in, favorites)
	timeline.Infof("imports: spaces %q, %d favorites, %d pinned, %d open, %d here already, %d left out", got.Spaces, got.Favorites, got.Pinned, got.Open, got.Already, got.Skipped)
	return got
}

// spaceFor is the workspace the Space at i goes in: the one of its name, unless another
// Space of this import has taken it, else a new one. In a profile with nothing in it yet
// the first takes Main's place, as the welcome's first starter does.
func (im *importer) spaceFor(sp browserdata.Space, i int, taken []string) (workspaces.Workspace, bool) {
	ws := im.a.Workspaces
	base := sp.Name
	if base == "" {
		base = "Space " + strconv.Itoa(i+1)
	}
	name, n := base, 1
	for {
		at := slices.IndexFunc(ws.List(), func(w workspaces.Workspace) bool { return strings.EqualFold(w.Name, name) })
		if at < 0 {
			break
		}
		if w := ws.List()[at]; !slices.Contains(taken, w.ID) {
			return w, true
		}
		n++
		name = base + " " + strconv.Itoa(n)
	}
	color := sp.Color
	if color == "" {
		var used []string
		for _, w := range ws.List() {
			used = append(used, w.Color)
		}
		color = tones.Next(used)
	}
	if i == 0 && im.untouched() {
		im.a.welcome.name("", workspaces.Workspace{Name: name, Color: color})
		return ws.List()[0], true
	}
	w, err := ws.Create(name, color)
	if err != nil {
		timeline.Warnf("imports: space %q: %v", name, err)
		return w, false
	}
	return w, true
}

// untouched says the profile has Main alone, as a new one has it, with no pin and no page.
func (im *importer) untouched() bool {
	list := im.a.Workspaces.List()
	if len(list) != 1 || list[0].ID != "" || list[0].Name != "Main" || len(im.a.Pins.List()) > 0 {
		return false
	}
	for _, t := range im.a.Tabs.All() {
		if t.Page == "" && t.URL != "" {
			return false
		}
	}
	return true
}

// addPins pins each address the workspace has no pin of.
func (im *importer) addPins(ws string, tabs []browserdata.Bookmark, got *broughtSpaces) {
	here := map[string]bool{}
	for _, p := range im.a.Pins.List() {
		if p.Workspace == ws {
			here[p.URL] = true
		}
	}
	for _, b := range tabs {
		if here[b.URL] {
			got.Already++
			continue
		}
		here[b.URL] = true
		im.a.Pins.Add(ws, b.URL, b.Title, "")
		got.Pinned++
	}
}

// addOpen opens each address the workspace has no tab at, in the window in front, behind
// its active tab.
func (im *importer) addOpen(ws string, open []browserdata.Bookmark, got *broughtSpaces) {
	here := map[string]bool{}
	for _, t := range im.a.Tabs.All() {
		if t.Workspace == ws {
			here[t.URL] = true
		}
	}
	for _, b := range open {
		if here[b.URL] {
			got.Already++
			continue
		}
		here[b.URL] = true
		im.a.Tabs.Restore(im.a.Tabs.Front(), ws, b.URL, b.Title, false)
		got.Open++
	}
}

// maxFavorites is how many Favorites a Space holds in Curve (MAX_FAVORITES in its
// arshell.svelte.js).
const maxFavorites = 12

// addFavorites adds to Curve's Favorites in each workspace, up to as many as it holds. They
// are Curve's own data, which Go otherwise never reads: this and Curve agree on its shape.
func (im *importer) addFavorites(in []string, add []browserdata.Bookmark) {
	if len(add) == 0 || len(in) == 0 {
		return
	}
	type favorite struct {
		URL     string `json:"url"`
		Title   string `json:"title"`
		Favicon string `json:"favicon"`
	}
	const curve = "arshell"
	all := map[string]json.RawMessage{}
	json.Unmarshal(im.a.ShellData.Get(curve), &all)
	if all == nil {
		all = map[string]json.RawMessage{}
	}
	favorites := map[string][]favorite{}
	json.Unmarshal(all["favorites"], &favorites)
	if favorites == nil {
		favorites = map[string][]favorite{}
	}
	for _, ws := range in {
		for _, b := range add {
			if len(favorites[ws]) < maxFavorites && !slices.ContainsFunc(favorites[ws], func(f favorite) bool { return f.URL == b.URL }) {
				favorites[ws] = append(favorites[ws], favorite{URL: b.URL, Title: b.Title})
			}
		}
	}
	all["favorites"], _ = json.Marshal(favorites)
	data, _ := json.Marshal(all)
	if err := im.a.ShellData.Set(curve, data); err != nil {
		timeline.Errorf("imports: favorites: %v", err)
		return
	}
	if im.a.shells.InUse() == curve {
		im.a.Shell.Send(map[string]any{"t": "profileData", "profileData": json.RawMessage(data)})
	}
}
