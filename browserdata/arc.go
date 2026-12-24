package browserdata

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Arc's sidebar. Arc keeps its Spaces, Favorites, pinned tabs, folders and open tabs for all
// its profiles in one file, StorableSidebar.json, in the folder above its profiles'. The
// format is undocumented; this reads what several importers agree on. Swift writes a
// dictionary there as a flat list, a key then its value, over and over.

// ErrArcSidebar is what a sidebar that isn't built as this expects returns, with nothing of
// it: the format is undocumented, and what is wrong with one row may be wrong with them all.
// An item of a kind this doesn't know, in one that is, is left out alone and counted. What
// the error says of the place names nothing of the person's.
var ErrArcSidebar = errors.New("browserdata: Arc's sidebar can't be read")

func unread(where string) error { return fmt.Errorf("%w: %s", ErrArcSidebar, where) }

// Sidebar is what Arc's sidebar shows for one profile. A tab is a Bookmark, as is a folder,
// which has no URL.
type Sidebar struct {
	// Favorites are the icons on top, which every Space of the profile shows.
	Favorites []Bookmark `json:"favorites"`
	Spaces    []Space    `json:"spaces"`
	// Skipped is how many items stay in Arc: Easels, Notes, Arc's own pages, tabs with no web
	// address, and any kind this doesn't know, with what is in it.
	Skipped int `json:"skipped"`
}

// Space is one Space: its name, "Space 2" for a second one never named, its emoji and its colour, each ""
// when it has none, its pinned tabs with their folders, and its open tabs below them. Its ID
// is Arc's, which a new name leaves as it was.
type Space struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Emoji  string     `json:"emoji,omitempty"`
	Color  string     `json:"color,omitempty"` // "#rrggbb"
	Pinned []Bookmark `json:"pinned"`
	Open   []Bookmark `json:"open"`
}

type arcItem struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"` // the name the person gave it, or a folder's
	Children []string `json:"childrenIds"`
	// Data has one key, its kind: "tab", "list" for a folder, "splitView", "tabGroup",
	// "itemContainer", "easel" and others.
	Data map[string]json.RawMessage `json:"data"`
}

// arcProfile is whose a Space or a set of Favorites is: the default profile's, or the one
// in the folder custom names.
type arcProfile struct {
	Custom *struct {
		P struct {
			Dir string `json:"directoryBasename"`
		} `json:"_0"`
	} `json:"custom"`
}

func (p arcProfile) dir() string {
	if p.Custom == nil {
		return "Default"
	}
	return p.Custom.P.Dir
}

type arcColor struct{ Red, Green, Blue float64 }

type arcSpace struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	Containers []json.RawMessage `json:"containerIDs"`
	Profile    arcProfile        `json:"profile"`
	Custom     struct {
		Icon struct {
			Emoji string `json:"emoji_v2"`
		} `json:"iconType"`
		Theme struct {
			Background struct {
				Single struct {
					S struct {
						Style struct {
							Color struct {
								C struct {
									Single *struct {
										S struct {
											Color arcColor `json:"color"`
										} `json:"_0"`
									} `json:"blendedSingleColor"`
									Gradient *struct {
										G struct {
											Colors []arcColor `json:"baseColors"`
										} `json:"_0"`
									} `json:"blendedGradient"`
								} `json:"_0"`
							} `json:"color"`
						} `json:"style"`
					} `json:"_0"`
				} `json:"single"`
			} `json:"background"`
		} `json:"windowTheme"`
	} `json:"customInfo"`
}

func (s arcSpace) color() string {
	c := s.Custom.Theme.Background.Single.S.Style.Color.C
	switch {
	case c.Single != nil:
		return c.Single.S.Color.hex()
	case c.Gradient != nil && len(c.Gradient.G.Colors) > 0:
		return c.Gradient.G.Colors[0].hex()
	}
	return ""
}

// hex is the colour in sRGB; Arc keeps a wide-gamut one as parts under 0 or over 1.
func (c arcColor) hex() string {
	part := func(v float64) int { return int(min(max(v, 0), 1)*255 + 0.5) }
	return fmt.Sprintf("#%02x%02x%02x", part(c.Red), part(c.Green), part(c.Blue))
}

// Sidebar is what Arc's sidebar holds for this profile, all of it or an error. A browser
// that isn't Arc, and an Arc with no sidebar file, has an empty one.
func (p Profile) Sidebar() (Sidebar, error) {
	if p.Browser != "arc" {
		return Sidebar{}, nil
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(p.Dir)), "StorableSidebar.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Sidebar{}, nil
	}
	if err != nil {
		return Sidebar{}, err
	}
	return arcSidebar(b, filepath.Base(p.Dir))
}

// arcSidebar reads the file b for the profile in the folder named dir.
func arcSidebar(b []byte, dir string) (Sidebar, error) {
	var f struct {
		Sidebar struct {
			Containers []json.RawMessage `json:"containers"`
		} `json:"sidebar"`
	}
	if json.Unmarshal(b, &f) != nil {
		return Sidebar{}, unread("the file")
	}
	if len(f.Sidebar.Containers)%2 != 0 {
		return Sidebar{}, unread("its containers")
	}
	// The containers are keyed: "global" is the sidebar, the rest Little Arc windows'.
	for key, value := range pairs(f.Sidebar.Containers) {
		var k struct {
			Global *struct{} `json:"global"`
		}
		if json.Unmarshal(key, &k) != nil || k.Global == nil {
			continue
		}
		var c struct {
			Items   []json.RawMessage `json:"items"`
			Spaces  []json.RawMessage `json:"spaces"`
			TopApps []json.RawMessage `json:"topAppsContainerIDs"`
		}
		if json.Unmarshal(value, &c) != nil || len(c.Items)%2 != 0 || len(c.Spaces)%2 != 0 || len(c.TopApps)%2 != 0 ||
			c.Items == nil || c.Spaces == nil || c.TopApps == nil {
			return Sidebar{}, unread("its lists")
		}
		r := arcReader{items: map[string]arcItem{}, taken: map[string]bool{}}
		for _, raw := range pairs(c.Items) {
			var it arcItem
			if json.Unmarshal(raw, &it) == nil {
				r.items[it.ID] = it
			}
		}
		var s Sidebar
		for owner, id := range pairs(c.TopApps) {
			var p arcProfile
			if json.Unmarshal(owner, &p) != nil {
				return Sidebar{}, unread("whose Favorites are")
			}
			if p.dir() == dir {
				s.Favorites = append(s.Favorites, Tabs(r.rows(text(id)))...)
			}
		}
		for _, raw := range pairs(c.Spaces) {
			var a arcSpace
			if json.Unmarshal(raw, &a) != nil {
				return Sidebar{}, unread("a Space")
			}
			if a.Profile.dir() != dir {
				continue
			}
			sp := Space{ID: a.ID, Name: strings.TrimSpace(a.Title), Emoji: a.Custom.Icon.Emoji, Color: a.color()}
			if sp.Name == "" {
				sp.Name = fmt.Sprintf("Space %d", len(s.Spaces)+1)
			}
			held := false
			for role, id := range pairs(a.Containers) {
				switch text(role) {
				case "pinned":
					sp.Pinned, held = r.rows(text(id)), true
				case "unpinned":
					sp.Open, held = r.rows(text(id)), true
				}
			}
			if !held {
				return Sidebar{}, unread("where a Space's tabs are")
			}
			s.Spaces = append(s.Spaces, sp)
		}
		if r.tabs > 0 && r.addressed == 0 {
			r.unread = "the tabs' addresses"
		}
		if r.unread != "" {
			return Sidebar{}, unread(r.unread)
		}
		s.Skipped = r.skipped
		return s, nil
	}
	return Sidebar{}, unread("no sidebar in it")
}

type arcReader struct {
	items   map[string]arcItem
	taken   map[string]bool
	skipped int
	unread  string // what couldn't be read, or ""
	// How many tabs there are, and how many have an address, of any sort: none at all means
	// Arc keeps them elsewhere.
	tabs, addressed int
}

// take takes the item id out, once: ok is false for one taken already, and for one that
// isn't there or couldn't be read, which unread then says.
func (r *arcReader) take(id string) (it arcItem, ok bool) {
	if r.taken[id] {
		return it, false
	}
	if it, ok = r.items[id]; !ok {
		r.unread = "a row"
	}
	r.taken[id] = true
	return it, ok
}

// rows are the rows of a folder or container, in the order Arc shows them. Each is taken
// out as it is read, so none comes twice and a loop ends. A split's tabs, and a tab group's,
// come one after another in its place; a folder with nothing to bring is left out.
func (r *arcReader) rows(id string) []Bookmark {
	parent, _ := r.take(id)
	return r.children(parent)
}

func (r *arcReader) children(parent arcItem) []Bookmark {
	if parent.Children == nil {
		r.unread = "what is in a row"
	}
	var out []Bookmark
	for _, c := range parent.Children {
		it, ok := r.take(c)
		if !ok {
			continue
		}
		tab, isTab := it.Data["tab"]
		_, isFolder := it.Data["list"]
		_, isSplit := it.Data["splitView"]
		_, isGroup := it.Data["tabGroup"] // Tidy Tabs' among the open tabs
		switch {
		case isTab:
			var t struct {
				URL   json.RawMessage `json:"savedURL"`
				Title string          `json:"savedTitle"`
			}
			if json.Unmarshal(tab, &t) != nil {
				r.unread = "a tab"
				continue
			}
			r.tabs++
			url := text(t.URL)
			if url != "" {
				r.addressed++
			}
			if !web(url) {
				r.skipped++
				continue
			}
			title := it.Title
			if title == "" {
				title = t.Title
			}
			out = append(out, Bookmark{Title: title, URL: url, Named: it.Title != ""})
		case isFolder:
			if in := r.children(it); len(in) > 0 {
				name := it.Title
				if name == "" {
					name = "Folder"
				}
				out = append(out, Bookmark{Title: name, Children: in})
			}
		case isSplit, isGroup:
			out = append(out, r.children(it)...)
		case len(it.Data) == 0:
			r.unread = "what kind a row is"
		default:
			r.leave(it)
		}
	}
	return out
}

// leave leaves out an item of a kind that doesn't come over, and what is in it.
func (r *arcReader) leave(it arcItem) {
	r.skipped++
	for _, c := range it.Children {
		if in, ok := r.take(c); ok {
			r.leave(in)
		}
	}
}

// Tabs are the tabs in rows and in their folders, in order, in no folder.
func Tabs(rows []Bookmark) []Bookmark {
	var out []Bookmark
	for _, b := range rows {
		if b.Folder() {
			out = append(out, Tabs(b.Children)...)
		} else {
			out = append(out, b)
		}
	}
	return out
}

// pairs goes over a dictionary as Swift writes it: a key, then its value.
func pairs(list []json.RawMessage) func(func(key, value json.RawMessage) bool) {
	return func(yield func(key, value json.RawMessage) bool) {
		for i := 0; i+1 < len(list); i += 2 {
			if !yield(list[i], list[i+1]) {
				return
			}
		}
	}
}

// text is a JSON string, or "" for anything else.
func text(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}
