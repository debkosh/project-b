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
// first shown.

// broughtSpaces is what Spaces brought: their workspaces' names, how many Favorites, pins,
// folders of them and open tabs, how many of those were here already, and how many items
// stay in Arc (browserdata.Sidebar).
type broughtSpaces struct {
	Spaces    []string `json:"spaces"`
	Favorites int      `json:"favorites"`
	Pinned    int      `json:"pinned"`
	Folders   int      `json:"folders"`
	Open      int      `json:"open"`
	Already   int      `json:"already"`
	Skipped   int      `json:"skipped"`
}

// fromArcFile is what Spaces from an Arc's export file came from, before the Space's ID.
const fromArcFile = "arc-file/"

// addSpaces adds a sidebar's Spaces, each remembered as from with its ID. Those that are
// together, as one Arc profile's are, share cookies and site data.
func (im *importer) addSpaces(from string, together bool, s browserdata.Sidebar) broughtSpaces {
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
			ws, ok := im.spaceFor(from, together, sp, i)
			if !ok {
				continue
			}
			in = append(in, ws.ID)
			got.Spaces = append(got.Spaces, ws.Name)
			pinned := sp.Pinned
			if i == 0 {
				pinned = append(slices.Clone(over), pinned...)
			}
			im.addPins(ws.ID, "", pinned, &got)
			im.addOpen(ws.ID, browserdata.Tabs(sp.Open), &got)
		}
	})
	im.addFavorites(in, favorites)
	im.a.welcome.sendAll(map[string]any{"t": "workspaces", "workspaces": im.a.Workspaces.List()})
	timeline.Infof("imports: spaces into workspaces %q, %d favorites, %d pinned, %d open, %d here already, %d left out", in, got.Favorites, got.Pinned, got.Open, got.Already, got.Skipped)
	return got
}

// spaceFor is the workspace the Space at i goes in: the one it came to before, else a new
// one. Together with the others from there it shares cookies and site data with them, as an
// Arc profile's Spaces do, and with no other workspace. In a profile with nothing in it yet the first takes
// Main's place, as the welcome's first starter does.
func (im *importer) spaceFor(from string, together bool, sp browserdata.Space, i int) (workspaces.Workspace, bool) {
	ws := im.a.Workspaces
	kin, has := "", false
	for _, w := range ws.List() {
		if w.From == from+sp.ID {
			return w, true
		}
		if together && !has && strings.HasPrefix(w.From, from) {
			kin, has = w.ID, true
		}
	}
	name := sp.Name
	for n := 2; slices.ContainsFunc(ws.List(), func(w workspaces.Workspace) bool { return strings.EqualFold(w.Name, name) }); n++ {
		name = sp.Name + " " + strconv.Itoa(n)
	}
	color := sp.Color
	if color == "" {
		var used []string
		for _, w := range ws.List() {
			used = append(used, w.Color)
		}
		color = tones.Next(used)
	}
	var w workspaces.Workspace
	if i == 0 && im.untouched() {
		w = workspaces.Workspace{Name: name, Color: color}
		im.a.welcome.name("", w)
	} else {
		var err error
		if w, err = ws.Create(name, color); err != nil {
			timeline.Warnf("imports: space %d: %v", i+1, err)
			return w, false
		}
	}
	ws.SetFrom(w.ID, from+sp.ID)
	if has {
		ws.Share(w.ID, kin)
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

// addPins pins each address the workspace has no pin of, in the folder in, "" for the top
// level. A folder goes in the one of its name there, or in a new one.
func (im *importer) addPins(ws, in string, rows []browserdata.Bookmark, got *broughtSpaces) {
	here, folders := map[string]bool{}, map[string]string{}
	for _, p := range im.a.Pins.List() {
		if p.Workspace == ws && p.IsFolder && p.Folder == in {
			folders[p.Title] = p.ID
		} else if p.Workspace == ws {
			here[p.URL] = true
		}
	}
	for _, b := range rows {
		if b.Folder() {
			id, ok := folders[b.Title]
			if !ok {
				f, err := im.a.Pins.AddFolder(ws, b.Title, in)
				if err != nil {
					timeline.Warnf("imports: a folder of pinned tabs: %v", err)
					continue
				}
				id = f.ID
				got.Folders++
			}
			im.addPins(ws, id, b.Children, got)
			continue
		}
		if here[b.URL] {
			got.Already++
			continue
		}
		here[b.URL] = true
		p := im.a.Pins.Add(ws, b.URL, b.Title, "")
		if b.Named {
			im.a.Pins.Rename(p.ID, b.Title)
		}
		if in != "" {
			im.a.Pins.Move(p.ID, ws, in, "")
		}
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
