// Package memory says how much memory the app uses, and what for (docs/sleeping-tabs.md, "What
// the figures are"): each process of ours goes to one row, so the rows add up to the total.
package memory

import (
	"cmp"
	"slices"

	"projectb/engine"
)

// Small is what embedded content must use to have a row of its own.
const Small = 20 << 20

// Row is the memory of one tab, of several that share it, or of what several tabs embed.
type Row struct {
	Tabs  []engine.TabID
	Bytes int64
	// Embedded says it is of pages inside the tabs' pages, and Sites are theirs. The last such
	// row may be of every one under Small, with no Tabs and no Sites.
	Embedded bool
	Sites    []string
}

// Part is the memory of one part of the app itself.
type Part struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

// Usage is what the app uses, the biggest first in each list.
type Usage struct {
	// Total is every process, and Tabs what of it is the rows'.
	Total, Tabs int64
	Rows        []Row
	Own         []Part
}

// own are the names of the app's own parts, by the engine's word for a process that is no
// tab's. A renderer of none is the windows' interface, and our own pages.
var own = map[string]string{
	engine.ProcessBrowser:   "Browser",
	engine.ProcessGraphics:  "Graphics",
	engine.ProcessNetwork:   "Network",
	engine.ProcessExtension: "Extensions",
	engine.ProcessRenderer:  "Interface",
}

// Read gives each process its row. web says whether a tab is a site's, not a page of ours.
//
// A tab's own page decides: those with their pages in one process share a row, whatever else
// embeds that site. A process with embedded pages alone is its tab's, or, with several tabs',
// a row of the embedded site.
func Read(m engine.Memory, web func(engine.TabID) bool) Usage {
	var u Usage
	rows := map[engine.TabID]*Row{} // each tab's, one for tabs that share it
	var list []*Row
	add := func(r *Row) *Row {
		list = append(list, r)
		return r
	}
	type inside struct {
		p    engine.Process
		tabs []engine.TabID
	}
	var embedded []inside
	parts := map[string]int64{}
	for _, p := range m.Processes {
		u.Total += p.Bytes
		ours := func(id engine.TabID) bool { return !web(id) }
		pages := slices.DeleteFunc(slices.Clone(p.Pages), ours)
		tabs := slices.DeleteFunc(slices.Clone(p.Tabs), ours)
		switch {
		case len(tabs) == 0 && len(pages) == 0 || p.Kind == engine.ProcessExtension:
			name, ok := own[p.Kind]
			if !ok {
				name = "Other"
			}
			parts[name] += p.Bytes
		case len(pages) > 0:
			r := add(&Row{Tabs: pages, Bytes: p.Bytes})
			for _, id := range pages {
				rows[id] = r
			}
		default:
			embedded = append(embedded, inside{p, tabs})
		}
	}
	var small int64
	for _, e := range embedded {
		first := rows[e.tabs[0]]
		if first == nil && len(e.tabs) == 1 {
			first = add(&Row{Tabs: e.tabs})
			rows[e.tabs[0]] = first
		}
		if first != nil && !slices.ContainsFunc(e.tabs, func(id engine.TabID) bool { return rows[id] != first }) {
			first.Bytes += e.p.Bytes
		} else if e.p.Bytes < Small {
			small += e.p.Bytes
		} else {
			add(&Row{Tabs: e.tabs, Bytes: e.p.Bytes, Embedded: true, Sites: e.p.Sites})
		}
	}
	for _, r := range list {
		u.Rows = append(u.Rows, *r)
	}
	slices.SortStableFunc(u.Rows, func(a, b Row) int { return cmp.Compare(b.Bytes, a.Bytes) })
	if small > 0 {
		u.Rows = append(u.Rows, Row{Bytes: small, Embedded: true})
	}
	for _, r := range u.Rows {
		u.Tabs += r.Bytes
	}
	for name, bytes := range parts {
		u.Own = append(u.Own, Part{name, bytes})
	}
	slices.SortFunc(u.Own, func(a, b Part) int { return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Name, b.Name)) })
	return u
}
