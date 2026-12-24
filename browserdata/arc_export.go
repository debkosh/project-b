package browserdata

import (
	"fmt"
	"io"
	"net/url"
	"strings"
)

// Arc's own export, the "Arc Data Export.md" its Settings saved: what is left to someone who
// removed Arc. Its format is as Cra (github.com/crabrowser/cra) measured it on Arc 1.176.1 on
// 4 December 2026, and nothing looser is read:
//
//	# <Space>
//
//	## Favorites
//	- <address>
//
//	## <folder>
//	- <address>
//
//	### <folder inside it>
//	- <address>
//
// A blank line goes before every heading but the first, and the file ends with a newline.
// The first list holds the Favorites, the pinned tabs in no folder and the open tabs, with
// nothing to say which is which. It has no titles, no colours and no Arc profiles.

// ReadArcExport reads the Spaces of an Arc's export, all of them or, for a file that isn't
// written just so, ErrNotAFile with nothing of it. Everything comes as a Space's pinned
// tabs, titled by their addresses; a Space's ID is its name with which of that name it is,
// as Arc's isn't there. A tab with no web address is left out and counted.
func ReadArcExport(r io.Reader) (Sidebar, error) {
	b, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil {
		return Sidebar{}, err
	}
	body, ok := strings.CutSuffix(string(b), "\n")
	if !ok {
		return Sidebar{}, ErrNotAFile
	}
	var s Sidebar
	named := map[string]int{}
	// in is where a tab goes: the first list, then the folder last named, inside those over
	// it. nil right after a Space's heading, whose first list comes next. A folder on it is
	// in its parent's Children, which grows only once the folder is closed, so the pointers
	// hold.
	var in []*Bookmark
	var top Bookmark // the Space's rows
	end := func() {
		if len(s.Spaces) > 0 {
			s.Spaces[len(s.Spaces)-1].Pinned = filled(top.Children)
		}
		top = Bookmark{}
	}
	blank := true
	for _, line := range strings.Split(body, "\n") {
		if line == "" {
			if blank {
				return Sidebar{}, ErrNotAFile
			}
			blank = true
			continue
		}
		after := blank
		blank = false
		if address, ok := strings.CutPrefix(line, "- "); ok {
			if after || in == nil {
				return Sidebar{}, ErrNotAFile
			}
			if u, err := url.Parse(address); err != nil || u.Scheme == "" || strings.ContainsAny(address, " \t\r") {
				return Sidebar{}, ErrNotAFile
			}
			if !web(address) {
				s.Skipped++
				continue
			}
			f := in[len(in)-1]
			f.Children = append(f.Children, Bookmark{Title: short(address), URL: address})
			continue
		}
		name := strings.TrimLeft(line, "#")
		level := len(line) - len(name)
		name, ok := strings.CutPrefix(name, " ")
		if !ok || !after || level == 0 || strings.Contains(name, "\r") {
			return Sidebar{}, ErrNotAFile
		}
		name = strings.TrimSpace(name)
		switch {
		case level == 1:
			if len(s.Spaces) > 0 && in == nil {
				return Sidebar{}, ErrNotAFile
			}
			end()
			if name == "" {
				name = fmt.Sprintf("Space %d", len(s.Spaces)+1)
			}
			named[name]++
			s.Spaces = append(s.Spaces, Space{ID: fmt.Sprintf("%d/%s", named[name], name), Name: name})
			in = nil
		case in == nil:
			if len(s.Spaces) == 0 || line != "## Favorites" {
				return Sidebar{}, ErrNotAFile
			}
			in = []*Bookmark{&top}
		case level > len(in)+1:
			return Sidebar{}, ErrNotAFile
		default:
			if name == "" {
				name = "Folder"
			}
			in = in[:level-1]
			f := in[len(in)-1]
			f.Children = append(f.Children, Bookmark{Title: name})
			in = append(in, &f.Children[len(f.Children)-1])
		}
	}
	if blank || in == nil {
		return Sidebar{}, ErrNotAFile
	}
	end()
	return s, nil
}

// filled is rows without the folders that hold nothing, as Arc's sidebar comes over.
func filled(rows []Bookmark) []Bookmark {
	var out []Bookmark
	for _, b := range rows {
		if b.URL == "" {
			if b.Children = filled(b.Children); len(b.Children) == 0 {
				continue
			}
		}
		out = append(out, b)
	}
	return out
}

// short is a web address as a name: "example.com/page".
func short(address string) string {
	_, rest, _ := strings.Cut(address, "://")
	return strings.TrimSuffix(strings.TrimPrefix(rest, "www."), "/")
}
