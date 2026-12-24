package tones

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/debkosh/gulal"
)

// ratio is WCAG 2's contrast of two colours, and lc APCA's lightness contrast.
var (
	wcag  = gulal.New(gulal.Options{Contrast: "wcag2"})
	apca  = gulal.New(gulal.Options{})
	ratio = wcag.Contrast
	lc    = apca.Contrast
)

// A colour that isn't #rrggbb has nothing to paint.
func TestNoTonesForWhatIsntAColour(t *testing.T) {
	for _, c := range []string{"#fff", "4f9e9e00", "#4f9e9g"} {
		if Of(c) != nil {
			t.Errorf("%q has tones", c)
		}
	}
}

// Whatever is picked, everything but the accent is the same grey, and has no tint.
func TestOnlyTheAccentIsTheColourPicked(t *testing.T) {
	for _, c := range colours(t) {
		for _, dark := range []bool{false, true} {
			p, grey := For(c, dark), Neutral(dark)
			if len(p) != len(grey)+5 {
				t.Errorf("%q dark=%v: %d tokens, %d of them grey", c, dark, len(p), len(grey))
			}
			for name, v := range grey {
				if p[name] != v {
					t.Errorf("%q dark=%v: %s is %s, not %s", c, dark, name, p[name], v)
				}
			}
		}
	}
}

// The greys' words and icons read on the bar and on a surface, 4.5:1.
func TestTheGreysRead(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := Neutral(dark)
		for _, bg := range []string{"--bar", "--surface", "--frame", "--frame-open"} {
			for _, fg := range []string{"--text", "--muted", "--icon"} {
				if r := ratio(p[fg], p[bg]); r < 4.5 {
					t.Errorf("dark=%v: %s on %s is %.2f:1", dark, fg, bg, r)
				}
			}
		}
	}
}

// Words in the accent read, 4.5:1 and Lc 60, on the bar and a surface, and on a chosen option
// there, which has the accent's wash under it, soft or tint: for every preset, light and dark,
// and for the hardest colours to pick. Sky's dark accent is the family's token, sky-400, which
// is held to 4.5:1 alone. Seven of the eight presets' pairs fell short (ux, 2026-12-24).
func TestWordsOnAChosenOptionRead(t *testing.T) {
	for _, c := range colours(t) {
		for _, dark := range []bool{false, true} {
			p := For(c, dark)
			from, soft := p["--accent-fill"], map[bool]float64{false: 0.16, true: 0.24}[dark]
			switch c {
			case Brand:
				from = Brand
			case None:
				soft *= 0.75
			}
			if p["--accent-soft"] != rgba(from, soft) || p["--accent-tint"] != rgba(from, soft/2) {
				t.Fatalf("%q dark=%v: the washes are %s and %s", c, dark, p["--accent-soft"], p["--accent-tint"])
			}
			for _, bg := range []string{"--bar", "--surface"} {
				for _, wash := range []float64{0, soft / 2, soft} {
					under := washed(p[bg], from, wash)
					for _, words := range []string{"--accent", "--text"} {
						family := c == Brand && dark && words == "--accent"
						if r, l := ratio(p[words], under), lc(p[words], under); r < 4.5 || l < readable && !family {
							t.Errorf("%q dark=%v: %s %s on %s with %.2f of the accent, %s, is %.2f:1, Lc %.0f", c, dark, words, p[words], bg, wash, under, r, l)
						}
					}
				}
			}
		}
	}
}

// In dark the chosen row or tab is 1.2:1 or more on the bar, for every preset. Slate, navy over
// near-black, was 1.06 and looked like the rows beside it (ux, 2026-12-24). In light it is the
// tint's hue that shows.
func TestAChosenRowShowsInDark(t *testing.T) {
	for _, c := range append(presets(t), None) {
		p := For(c, true)
		from, soft := p["--accent-fill"], 0.24
		switch c {
		case Brand:
			from = Brand
		case None:
			soft *= 0.75
		}
		under := washed(p["--bar"], from, soft)
		if r := ratio(under, p["--bar"]); p["--accent-soft"] != rgba(from, soft) || r < 1.2 {
			t.Errorf("%q: a chosen row, %s, is %.2f:1 on the bar", c, under, r)
		}
	}
}

// A main button shows on the page and its label reads, for any colour, and it is the colour
// picked wherever that does both: in light every preset, amber too.
func TestAButtonShowsAndItsLabelReads(t *testing.T) {
	for _, c := range colours(t) {
		for _, dark := range []bool{false, true} {
			p := For(c, dark)
			fill, on := p["--accent-fill"], p["--on-accent"]
			if l := lc(on, fill); l < readable {
				t.Errorf("%q dark=%v: %s on %s is Lc %.0f", c, dark, on, fill, l)
			}
			if l := lc(fill, p["--surface"]); l < shows {
				t.Errorf("%q dark=%v: a %s button on %s is Lc %.0f", c, dark, fill, p["--surface"], l)
			}
		}
	}
	for _, c := range presets(t) {
		if got := For(c, false)["--accent-fill"]; c != Brand && got != c {
			t.Errorf("%s light: the button is %s", c, got)
		}
	}
}

// Fox's open tab stands out from its strip at least as much as a pointed-at one: in dark, the
// bar did not (ux, 2026-12-23).
func TestTheOpenTabStandsOutMoreThanAPointedAtOne(t *testing.T) {
	p := Neutral(true)
	pointed := washed(p["--frame"], p["--text"], 0.08)
	if p["--frame-hover"] != rgba(p["--text"], 0.08) || ratio(p["--frame-open"], p["--frame"]) <= ratio(pointed, p["--frame"]) {
		t.Errorf("on %s the open tab is %s, the pointed-at %s", p["--frame"], p["--frame-open"], pointed)
	}
}

// Every fill's label sits on --accent-fill: on --accent, amber's dark words' colour in light,
// the label would not read.
func TestNoLabelSitsOnTheAccentsWordsColour(t *testing.T) {
	rule := regexp.MustCompile(`\{[^{}]*\}`)
	files, labels := 0, 0
	err := walk("../../shell/src", func(path, text string) {
		files++
		for _, r := range rule.FindAllString(text, -1) {
			if !regexp.MustCompile(`[^-]color: var\(--on-accent\)`).MatchString(r) {
				continue
			}
			labels++
			if regexp.MustCompile(`background(-color)?: var\(--accent\)`).MatchString(r) {
				t.Errorf("%s: a label on --accent, not --accent-fill: %s", path, r)
			}
		}
	})
	if err != nil || files < 100 || labels < 10 {
		t.Fatalf("read %d files with %d labels: %v", files, labels, err)
	}
}

// colours are None, every preset, a teal and a green that left little room, and 216 across the
// whole cube.
func colours(t *testing.T) []string {
	out := append(presets(t), None, "#0faaaa", "#2e9d5b")
	for i := range 216 {
		out = append(out, fmt.Sprintf("#%02x%02x%02x", i/36*51, i/6%6*51, i%6*51))
	}
	return out
}

// presets are the accents Settings offers but None, from its own list, so a new one is held to
// what they are.
func presets(t *testing.T) []string {
	t.Helper()
	js, err := os.ReadFile("../../shell/src/ui/colours.js")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range regexp.MustCompile(`color: '(#[0-9a-f]{6})'`).FindAllSubmatch(js, -1) {
		out = append(out, string(m[1]))
	}
	if len(out) < 5 {
		t.Fatalf("only %d presets in colours.js", len(out))
	}
	return out
}

func walk(dir string, each func(path, text string)) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		path := dir + "/" + e.Name()
		if e.IsDir() {
			err = walk(path, each)
		} else if regexp.MustCompile(`\.(vue|svelte|css)$`).MatchString(path) {
			var b []byte
			if b, err = os.ReadFile(path); err == nil {
				each(path, string(b))
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}
