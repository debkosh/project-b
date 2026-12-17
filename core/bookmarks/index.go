package bookmarks

import (
	"cmp"
	"slices"
	"strings"
)

// index is the tree by folder, for a shell that asks for a folder at a time
// (docs/bookmark-folders.md, "A folder at a time"): made once after each change, so no
// answer reads the whole tree, and shared until the next.
type index struct {
	// children is what each folder holds, in their places; ordered what it holds as the
	// shells' inFolder has it, its folders first, then its bookmarks.
	children, ordered map[string][]Entry
	urls              map[string]bool
	folders           []Folder
	// text is each bookmark's title and address, lowercased, for Search: made at the first
	// search after a change.
	text map[string]string
}

// Folder is a folder as a shell lists it: where it is, how many bookmarks it holds, in it
// and in its folders, and the first four, for its tile: its own first, Own of them, then
// its folders'.
type Folder struct {
	ID     string `json:"id"`
	Parent string `json:"parent"`
	Title  string `json:"title"`
	Place  string `json:"place"`
	Count  int    `json:"count"`
	Sites  []Site `json:"sites"`
	Own    int    `json:"own"`
}

// Site is a bookmark on a folder's tile.
type Site struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

func (m *Manager) indexed() *index {
	if m.tree != nil {
		return m.tree
	}
	x := &index{children: map[string][]Entry{}, ordered: map[string][]Entry{}, urls: map[string]bool{}}
	all := append([]Entry{}, m.entries...)
	slices.SortStableFunc(all, func(a, b Entry) int { return cmp.Compare(a.Place, b.Place) })
	for _, e := range all {
		x.children[e.Parent] = append(x.children[e.Parent], e)
		if e.Kind == KindBookmark {
			x.urls[e.URL] = true
		}
	}
	for parent, es := range x.children {
		var folders, marks []Entry
		for _, e := range es {
			if e.Kind == KindFolder {
				folders = append(folders, e)
			} else {
				marks = append(marks, e)
			}
		}
		x.ordered[parent] = append(folders, marks...)
	}
	// Counts and sites, from each folder down; a loop in the tree, which none makes, ends.
	var walk func(id string, seen map[string]bool) (int, []Site, int)
	walk = func(id string, seen map[string]bool) (int, []Site, int) {
		if seen[id] {
			return 0, nil, 0
		}
		seen[id] = true
		n, sites := 0, []Site{}
		for _, e := range x.ordered[id] {
			if e.Kind == KindBookmark {
				n++
				if len(sites) < 4 {
					sites = append(sites, Site{URL: e.URL, Title: e.Title})
				}
			}
		}
		own := len(sites)
		for _, e := range x.ordered[id] {
			if e.Kind == KindFolder {
				c, s, _ := walk(e.ID, seen)
				n += c
				for _, u := range s {
					if len(sites) < 4 {
						sites = append(sites, u)
					}
				}
			}
		}
		return n, sites, own
	}
	for _, e := range all {
		if e.Kind == KindFolder {
			n, sites, own := walk(e.ID, map[string]bool{})
			x.folders = append(x.folders, Folder{ID: e.ID, Parent: e.Parent, Title: e.Title, Place: e.Place, Count: n, Sites: sites, Own: own})
		}
	}
	n, sites, own := walk(Top, map[string]bool{})
	x.folders = append([]Folder{{ID: Top, Count: n, Sites: sites, Own: own}}, x.folders...)
	m.tree = x
	return x
}

// FolderList is every folder, the top first as id "", each with its count and first
// sites, then the rest in their places. Shared until the next change.
func (m *Manager) FolderList() []Folder { return m.indexed().folders }

// Children is what folder id holds, in their places, folders and bookmarks mixed; none for
// a folder that isn't there. Shared until the next change.
func (m *Manager) Children(id string) []Entry {
	if es := m.indexed().children[id]; es != nil {
		return es
	}
	return []Entry{}
}

// Search is up to limit bookmarks in folder id and the folders in it, "" for all, whose
// title or address holds text as it is typed, or when none there does, every word of it, each
// with the slip the search fields forgive (match.go), in the order the shells list a folder's bookmarks: each folder's own folders
// first, then its bookmarks; from skips the first found. more says there are others after
// them. No text finds every one.
func (m *Manager) Search(text, id string, from, limit int) (found []Entry, more bool) {
	x := m.indexed()
	words := terms(text)
	if len(words) > 0 && x.text == nil {
		x.text = map[string]string{}
		for _, es := range x.children {
			for _, e := range es {
				if e.Kind == KindBookmark {
					x.text[e.ID] = strings.ToLower(e.Title + "\n" + e.URL)
				}
			}
		}
	}
	typed := strings.ToLower(strings.TrimSpace(text))
	matches := func(e Entry) bool { return holds(x.text[e.ID], words) }
	found = []Entry{}
	n := 0
	var walk func(id string, seen map[string]bool) bool
	walk = func(id string, seen map[string]bool) bool {
		if seen[id] {
			return true
		}
		seen[id] = true
		for _, e := range x.ordered[id] {
			if e.Kind == KindFolder {
				if !walk(e.ID, seen) {
					return false
				}
				continue
			}
			if !matches(e) {
				continue
			}
			if n++; n <= from {
				continue
			}
			if len(found) == limit {
				more = true
				return false
			}
			found = append(found, e)
		}
		return true
	}
	// Those that have it as typed, when any does, hide the rest.
	if len(words) > 0 {
		loosely, start, most := matches, from, limit
		matches = func(e Entry) bool { return strings.Contains(x.text[e.ID], typed) }
		from, limit = 0, 1
		walk(id, map[string]bool{})
		exact := len(found) > 0
		found, more, n, from, limit = []Entry{}, false, 0, start, most
		if !exact {
			matches = loosely
		}
	}
	walk(id, map[string]bool{})
	return found, more
}

// holds is whether text, a bookmark's, has every word.
func holds(text string, words []string) bool {
	for _, w := range words {
		if !has(text, w) {
			return false
		}
	}
	return true
}
