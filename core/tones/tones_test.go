package tones

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"testing"
)

// Every palette, light and dark, for the presets, the workspace colours and a spread of
// custom colours: testdata/tones.json, first written from the JavaScript Go took this over
// from (testdata/gen.mjs), its labels since picked by APCA, --on-frame and --frame-hover
// added, and a pale frame's light icons taken to 3:1.
func TestTheSameTonesAsTheJavaScript(t *testing.T) {
	b, err := os.ReadFile("testdata/tones.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]Both
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) < 600 {
		t.Fatalf("only %d frames", len(want))
	}
	for frame, w := range want {
		got := Of(frame)
		if !reflect.DeepEqual(got.Light, w.Light) {
			t.Errorf("%s light:\n got %v\nwant %v", frame, got.Light, w.Light)
		}
		if !reflect.DeepEqual(got.Dark, w.Dark) {
			t.Errorf("%s dark:\n got %v\nwant %v", frame, got.Dark, w.Dark)
		}
	}
}

// A colour that isn't #rrggbb has nothing to paint.
func TestNoTonesForWhatIsntAColour(t *testing.T) {
	for _, frame := range []string{"#fff", "4f9e9e00", "#4f9e9g"} {
		if Of(frame) != nil {
			t.Errorf("%q has tones", frame)
		}
	}
}

// No colour picked is a grey frame for each theme, with an accent that reads on the page:
// ink in light, the light text in dark, and what goes on it the other way round.
func TestNoColourIsGreyWithAnAccentThatReads(t *testing.T) {
	b := Of(None)
	if b == nil || b.Light["--frame"] != Frame(None, false) || b.Dark["--frame"] != Frame(None, true) || Frame(None, false) == Frame(None, true) {
		t.Fatalf("None's frames: %v", b)
	}
	for _, p := range []Palette{b.Light, b.Dark} {
		a, _ := parse(p["--accent"])
		on, _ := parse(p["--on-accent"])
		bar, _ := parse(p["--bar"])
		if contrast(a, on) < 4.5 || contrast(a, bar) < 4.5 {
			t.Errorf("%s on %s, over %s, doesn't read", p["--on-accent"], p["--accent"], p["--bar"])
		}
	}
	if Frame("#5b7fd6", true) != "#5b7fd6" {
		t.Error("a colour picked isn't its own frame in dark")
	}
}

// Every preset's primary button reads, light and dark: its label is white or the ink,
// whichever APCA says contrasts more with the frame, and reaches Lc 60 on the accent.
func TestEveryPresetsLabelReadsByAPCA(t *testing.T) {
	for _, frame := range []string{None, Brand, "#0faaaa", "#5b7fd6", "#faa804", "#d82b1f", "#384562"} {
		for _, dark := range []bool{false, true} {
			p := For(frame, dark)
			a, _ := parse(p["--accent"])
			on, _ := parse(p["--on-accent"])
			if lc := lightness(on, a); lc < readable {
				t.Errorf("%q dark=%v: %s on %s is Lc %.0f", frame, dark, p["--on-accent"], p["--accent"], lc)
			}
		}
	}
	// The mid tones WCAG 2's ratio gave the ink: white reads better on them.
	for _, frame := range []string{"#0faaaa", "#5b7fd6"} {
		if on := For(frame, false)["--on-accent"]; on != "#ffffff" {
			t.Errorf("%s light: label %s, want white", frame, on)
		}
	}
}

// Sky, the family's look, is its tokens, not the frame's tones: grey frames, sky only for
// the accent. Every text in it passes WCAG AA, 4.5:1, on the bar and on a surface: the text,
// the muted text, and the accent, which is also a link's and a quiet button's colour.
func TestSkyIsTheFamilysTokensAndItsTextPassesAA(t *testing.T) {
	b := Of(Brand)
	if b.Light["--frame"] != Frame(Brand, false) || b.Dark["--frame"] != Frame(Brand, true) || Frame(Brand, false) == Brand {
		t.Fatalf("Sky's frames: %s %s", b.Light["--frame"], b.Dark["--frame"])
	}
	for _, p := range []Palette{b.Light, b.Dark} {
		for _, bg := range []string{"--bar", "--surface"} {
			for _, text := range []string{"--text", "--muted", "--accent", "--icon"} {
				fg, _ := parse(p[text])
				back, _ := parse(p[bg])
				if c := contrast(fg, back); c < 4.5 {
					t.Errorf("%s %s on %s %s is %.2f:1", text, p[text], bg, p[bg], c)
				}
			}
		}
		a, _ := parse(p["--accent"])
		on, _ := parse(p["--on-accent"])
		if c := contrast(on, a); c < 4.5 {
			t.Errorf("%s on %s is %.2f:1", p["--on-accent"], p["--accent"], c)
		}
	}
}

// What sits on the frame itself, as Fox's tabs do, reads there. The greys of Sky and None are
// not their accents, so --on-accent, which Fox used, all but vanished on them; and a picked
// frame is not lifted in dark as its accent is. A picked frame stays as it is, so there it is
// the better of white and the ink by APCA: every preset at Lc 60 or more, as any label, and
// any other colour at 50 (docs/design-system.md; ux, 2026-12-23).
func TestOnFrameReadsOnTheFrame(t *testing.T) {
	for _, frame := range []string{Brand, None} {
		for _, dark := range []bool{false, true} {
			p := For(frame, dark)
			on, _ := parse(p["--on-frame"])
			f, _ := parse(p["--frame"])
			if c := contrast(on, f); c < 4.5 || p["--on-frame"] != p["--text"] {
				t.Errorf("%q dark=%v: %s on %s is %.2f:1, the text %s", frame, dark, p["--on-frame"], p["--frame"], c, p["--text"])
			}
		}
	}
	// A teal an older profile keeps and the lowest of the colours in testdata, then the presets,
	// from the list Settings offers, so a new one is held to a label's Lc 60 too.
	least := map[string]float64{"#0faaaa": 50, "#a5a5a5": 50, "#cc9999": 50}
	for _, p := range presets(t) {
		if p != Brand {
			least[p] = readable
		}
	}
	for frame, least := range least {
		for _, dark := range []bool{false, true} {
			p := For(frame, dark)
			on, _ := parse(p["--on-frame"])
			f, _ := parse(p["--frame"])
			best := math.Max(lightness(white, f), lightness(ink, f))
			if lc := lightness(on, f); lc < best || lc < least {
				t.Errorf("%s dark=%v: %s is Lc %.0f, the better is %.0f, the least %.0f", frame, dark, p["--on-frame"], lc, best, least)
			}
		}
	}
}

// Icons stand out on the bar, 3:1 or more, whatever the frame, light and dark: on a white
// frame Reload and the menu were 1.5:1 in light (ux, 2026-12-24).
func TestIconsStandOutOnTheBar(t *testing.T) {
	check := func(frame string) {
		for _, dark := range []bool{false, true} {
			p := For(frame, dark)
			icon, _ := parse(p["--icon"])
			bar, _ := parse(p["--bar"])
			if c := contrast(icon, bar); c < 3 {
				t.Errorf("%q dark=%v: %s on %s is %.2f:1", frame, dark, p["--icon"], p["--bar"], c)
			}
		}
	}
	check(Brand)
	check(None)
	for i := range 4096 {
		check(fmt.Sprintf("#%02x%02x%02x", i>>8*17, i>>4&15*17, i&15*17))
	}
}

// Pointed at, a label on the frame stays at Lc 50 or more, whatever the frame. Sky, None
// and a frame too near the dark bar take 8% of the label's colour and every other frame 16%: the label's where it has the room,
// as every preset has, else white or black, away from the label.
func TestTheFramesHoverLeavesItsLabelReadable(t *testing.T) {
	b, err := os.ReadFile("testdata/tones.json")
	if err != nil {
		t.Fatal(err)
	}
	var frames map[string]Both
	if err := json.Unmarshal(b, &frames); err != nil {
		t.Fatal(err)
	}
	near := map[string]bool{None: true, Brand: true}
	for _, p := range presets(t) {
		near[p] = true
	}
	for f := range near {
		frames[f] = Both{}
	}
	away := 0
	for frame := range frames {
		for _, dark := range []bool{false, true} {
			p := For(frame, dark)
			on, _ := parse(p["--on-frame"])
			f, _ := parse(p["--frame"])
			var wash [3]float64
			var a float64
			if _, err := fmt.Sscanf(p["--frame-hover"], "rgba(%f, %f, %f, %f)", &wash[0], &wash[1], &wash[2], &a); err != nil {
				t.Fatalf("%q dark=%v: --frame-hover %s: %v", frame, dark, p["--frame-hover"], err)
			}
			share := 0.16
			if frame == None || frame == Brand || p["--frame-open"] != p["--bar"] {
				share = 0.08
			}
			rest, over := lightness(on, f), lightness(on, mix(f, wash, a))
			if over < 50 || a != share {
				t.Errorf("%q dark=%v: %s under %s is Lc %.1f", frame, dark, p["--frame-hover"], p["--on-frame"], over)
			}
			if wash != on {
				away++
				if near[frame] || over <= rest || lightness(on, mix(f, on, a)) >= 50 {
					t.Errorf("%q dark=%v: %s goes away from %s, Lc %.1f from %.1f", frame, dark, p["--frame-hover"], p["--on-frame"], over, rest)
				}
			}
		}
	}
	if away == 0 {
		t.Error("no frame's hover went away from its label: #cc9999's should")
	}
}

// Fox's open tab stands out from the strip more than a pointed-at one, for every colour, light
// and dark, and its name reads. In Sky's dark and on dark picked frames it was the bar, nearer
// the frame than the hover, so the tab under the pointer looked like the open one (ux,
// 2026-12-23). In light the open tab may be the nearer only where it is lighter than the strip
// and the pointed-at one darker, so the two can't be taken for each other; on #ffffff nothing
// is lighter, and its shadow alone shows it.
func TestTheOpenTabStandsOutMoreThanAPointedAtOne(t *testing.T) {
	b, err := os.ReadFile("testdata/tones.json")
	if err != nil {
		t.Fatal(err)
	}
	var frames map[string]Both
	if err := json.Unmarshal(b, &frames); err != nil {
		t.Fatal(err)
	}
	for _, f := range append(presets(t), None, Brand) {
		frames[f] = Both{}
	}
	for r := 0; r < 256; r += 17 {
		for g := 0; g < 256; g += 17 {
			for b := 0; b < 256; b += 17 {
				frames[fmt.Sprintf("#%02x%02x%02x", r, g, b)] = Both{}
			}
		}
	}
	lifted := 0
	for frame := range frames {
		for _, dark := range []bool{false, true} {
			p := For(frame, dark)
			strip, _ := parse(p["--frame"])
			open, ok := parse(p["--frame-open"])
			text, _ := parse(p["--text"])
			if !ok {
				t.Fatalf("%q dark=%v: --frame-open is %q", frame, dark, p["--frame-open"])
			}
			pointed := washed(strip, p["--frame-hover"])
			more := apart(strip, open) > apart(strip, pointed)
			opposite := !dark && luminance(open) > luminance(strip) && luminance(pointed) < luminance(strip)
			if !more && !opposite && (dark || p["--frame"] != "#ffffff") {
				t.Errorf("%q dark=%v: on %s the open tab %s is %.3f away, the pointed-at %s %.3f", frame, dark, p["--frame"], p["--frame-open"], apart(strip, open), hex(pointed), apart(strip, pointed))
			}
			if c, lc := contrast(text, open), lightness(text, open); c < 4.5 || lc < readable {
				t.Errorf("%q dark=%v: %s on the open tab %s is %.2f:1, Lc %.1f", frame, dark, p["--text"], p["--frame-open"], c, lc)
			}
			if p["--frame-open"] != p["--bar"] {
				lifted++
				if !dark {
					t.Errorf("%q light: the open tab is %s, not the bar's %s", frame, p["--frame-open"], p["--bar"])
				}
			}
		}
	}
	if lifted < 2 {
		t.Error("no dark frame's open tab was lifted off the bar")
	}
}

// presets are the frame colours Settings offers but None, from its own list, so a new one is
// held to what they are.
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
