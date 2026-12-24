package browserdata

import (
	"reflect"
	"strings"
	"testing"
)

const arcExport = `# Work

## Favorites
- https://mail.example.com/
- https://www.example.com/docs?a=1#b
- arc://boosts

## Projects
- https://example.com/plan

### Specs

#### Drafts
- https://example.com/draft

## Favorites
- https://example.com/kept

## Empty

# Work

## Favorites

# Home

## Favorites
- https://example.org/
`

// Arc's own export comes over as it lays things out: the first list, then the folders, one
// in the other. A folder may be named Favorites too, and two Spaces the same.
func TestArcExport(t *testing.T) {
	s, err := ReadArcExport(strings.NewReader(arcExport))
	if err != nil {
		t.Fatal(err)
	}
	tab := func(title, url string) Bookmark { return Bookmark{Title: title, URL: url} }
	want := Sidebar{Skipped: 1, Spaces: []Space{
		{ID: "1/Work", Name: "Work", Pinned: []Bookmark{
			tab("mail.example.com", "https://mail.example.com/"),
			tab("example.com/docs?a=1#b", "https://www.example.com/docs?a=1#b"),
			{Title: "Projects", Children: []Bookmark{
				tab("example.com/plan", "https://example.com/plan"),
				{Title: "Specs", Children: []Bookmark{{Title: "Drafts", Children: []Bookmark{tab("example.com/draft", "https://example.com/draft")}}}},
			}},
			{Title: "Favorites", Children: []Bookmark{tab("example.com/kept", "https://example.com/kept")}},
		}},
		{ID: "2/Work", Name: "Work"},
		{ID: "1/Home", Name: "Home", Pinned: []Bookmark{tab("example.org", "https://example.org/")}},
	}}
	if !reflect.DeepEqual(s, want) {
		t.Fatalf("got  %+v\nwant %+v", s, want)
	}
}

// A file that isn't written just as Arc's brings nothing.
func TestNotAnArcExport(t *testing.T) {
	change := func(old, new string) string {
		if !strings.Contains(arcExport, old) {
			t.Fatalf("the export has no %q", old)
		}
		return strings.Replace(arcExport, old, new, 1)
	}
	for name, text := range map[string]string{
		"an empty file":                "",
		"a blank one":                  "\n",
		"notes":                        "# Notes\n\nSome words.\n",
		"cut short in an address":      arcExport[:len(arcExport)-8],
		"cut short after a Space":      "# Work\n",
		"a Space with no first list":   change("# Work\n\n## Favorites\n- https://mail", "# Work\n\n## Tabs\n- https://mail"),
		"a Space, then another":        change("# Home\n", "# Then\n\n# Home\n"),
		"a list before any Space":      "## Favorites\n- https://example.com/\n",
		"a title on the whole":         "# Arc Data Export\n\n" + arcExport,
		"links with titles":            change("- https://example.com/plan", "- [Plan](https://example.com/plan)"),
		"a nested list":                change("- https://example.com/plan", "  - https://example.com/plan"),
		"another bullet":               change("- https://example.com/plan", "* https://example.com/plan"),
		"no blank line":                change("\n\n## Projects", "\n## Projects"),
		"two blank lines":              change("\n\n## Projects", "\n\n\n## Projects"),
		"a blank line in a list":       change("- https://example.com/plan", "\n- https://example.com/plan"),
		"a heading a level too deep":   change("### Specs", "#### Specs"),
		"a heading with no space":      change("## Projects", "##Projects"),
		"words where an address goes":  change("https://example.com/plan", "example plan"),
		"Windows' line ends":           strings.ReplaceAll(arcExport, "\n", "\r\n"),
		"a mark before the first line": "\ufeff" + arcExport,
	} {
		if s, err := ReadArcExport(strings.NewReader(text)); err != ErrNotAFile || !reflect.DeepEqual(s, Sidebar{}) {
			t.Errorf("%s: %+v, %v", name, s, err)
		}
	}
}
