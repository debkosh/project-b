// Package tones makes every colour of our pages and shells from the one frame colour Go
// owns, light or dark, so any frame colour looks coherent in both. Light: the bar and
// surfaces are the frame mixed far toward white, icons a little toward black, and further for
// a pale frame. Dark: the bar and surfaces are a near-black with a trace of the frame, icons
// and the accent the frame lifted toward white. The frame itself stays the colour the user
// picked, as the window paints it.
//
// Go sends both palettes with the frame colour (docs/native-shell.md), and each page or
// shell picks light or dark as the theme pref and its own system say, so a web shell and a
// native one paint the same tones from one place. Each palette is the design system's
// tokens by their CSS names (docs/design-system.md).
package tones

import (
	"fmt"
	"math"
	"strconv"

	"github.com/debkosh/gulal"
)

// Palette is one theme's tokens, by name: "--accent" and so on.
type Palette map[string]string

// Both is the light and the dark palette of one frame colour, and the seven hues a
// workspace or group is offered, drawn for each (hues.go).
type Both struct {
	Light Palette `json:"light"`
	Dark  Palette `json:"dark"`
	Hues  []Hue   `json:"hues"`
}

// Brand is Sky, the family's look and the frame a profile starts with (docs/onboarding.md):
// not a palette made from a frame colour but the family's own tokens (brand), its neutral
// greys and ink with sky for the accent. As a colour, it is the sky of the mark's bar.
const Brand = "#0ea5e9"

// None is no colour picked: a light grey frame,
// or a dark grey one in dark, and ink for the accent, the frame being too pale, or too
// dark, to read as one.
const None = ""

// The frames of None, light and dark.
const (
	noneLight = "#dcdee2"
	noneDark  = "#3a3f4a"
)

// The frames of Brand, light and dark: the family's neutral greys.
const (
	brandLight = "#eceff4"
	brandDark  = "#0a0a0a"
)

// Frame is the colour the window paints for frame, light or dark: frame itself, or one of
// None's greys or Brand's.
func Frame(frame string, dark bool) string {
	switch {
	case frame == Brand && dark:
		return brandDark
	case frame == Brand:
		return brandLight
	case frame != None:
		return frame
	case dark:
		return noneDark
	}
	return noneLight
}

// Of is both palettes of frame, "#rrggbb" or None. A frame that is neither gives nil, as
// there is nothing to paint.
func Of(frame string) *Both {
	if _, ok := parse(frame); !ok && frame != None {
		return nil
	}
	light, dark := For(frame, false), For(frame, true)
	return &Both{Light: light, Dark: dark, Hues: hues(light, dark, frame)}
}

// For is one palette of frame, "#rrggbb" or None: dark's, or light's.
func For(frame string, dark bool) Palette {
	switch frame {
	case None:
		return none(dark)
	case Brand:
		return brand(dark)
	}
	c, _ := parse(frame)
	toward := func(target [3]float64, t float64) string { return hex(mix(c, target, t)) }
	faint := func(a string) string {
		return fmt.Sprintf("rgba(%d, %d, %d, %s)", int(c[0]), int(c[1]), int(c[2]), a)
	}
	base := c
	if dark {
		base = mix(c, all(255), 0.2)
	}
	accent, onAccent := labelled(base)
	onFrame, onFrameHover := hex(inkOn(c)), frameHover(c, inkOn(c))
	if dark {
		bar := mix(c, [3]float64{27, 28, 30}, 0.88)
		open := bar
		// A dark frame lies near the dark bar, so the pointed-at tab would look more open than
		// the open one: there they are Sky's, 8% and 16% of the label's colour (ux).
		if label := inkOn(c); apart(c, bar) <= apart(c, washed(c, onFrameHover)) {
			onFrameHover = fmt.Sprintf("rgba(%d, %d, %d, 0.08)", int(label[0]), int(label[1]), int(label[2]))
			open = mix(c, label, 0.16)
		}
		return Palette{
			"--frame":       frame,
			"--on-frame":    onFrame,
			"--frame-hover": onFrameHover,
			"--accent":      hex(accent),
			"--on-accent":   hex(onAccent),
			"--frame-open":  hex(open),
			"--bar":         hex(bar),
			"--surface":     toward([3]float64{40, 42, 45}, 0.9),
			"--icon":        toward(all(255), 0.55),
			"--accent-soft": faint("0.34"),
			"--accent-tint": faint("0.2"),
			"--text":        "#e8eaed",
			"--muted":       "#9aa0a6",
			"--line":        "rgba(255, 255, 255, 0.12)",
			"--hover":       "rgba(255, 255, 255, 0.08)",
			"--press":       "rgba(255, 255, 255, 0.14)",
			"--danger":      danger[true],
			"--on-danger":   "#1f1f1f",
		}
	}
	bar := mix(c, all(255), 0.87)
	return Palette{
		"--frame":       frame,
		"--on-frame":    onFrame,
		"--frame-hover": onFrameHover,
		"--accent":      hex(accent),
		"--on-accent":   hex(onAccent),
		"--frame-open":  hex(bar),
		"--bar":         hex(bar),
		"--surface":     "#ffffff",
		"--icon":        hex(iconOn(bar, c)),
		"--accent-soft": faint("0.18"),
		"--accent-tint": faint("0.1"),
		"--text":        "#1f1f1f",
		"--muted":       "#5c6270",
		"--line":        "rgba(15, 20, 25, 0.1)",
		"--hover":       "rgba(255, 255, 255, 0.6)",
		"--press":       "rgba(0, 0, 0, 0.08)",
		"--danger":      danger[false],
		"--on-danger":   "#ffffff",
	}
}

// none is None's palette: its grey's, with ink for the accent and its washes in light, and
// in dark the light text's, as a grey accent would not read.
func none(dark bool) Palette {
	p := For(Frame(None, dark), dark)
	f, _ := parse(Frame(None, dark))
	text, _ := parse(p["--text"])
	p["--frame"], p["--on-frame"] = hex(f), p["--text"]
	// Half a picked frame's: on a grey, 16% outdoes the active tab (ux, 2026-12-23).
	p["--frame-hover"] = fmt.Sprintf("rgba(%d, %d, %d, 0.08)", int(text[0]), int(text[1]), int(text[2]))
	if dark {
		p["--accent"], p["--on-accent"] = "#e7eaf2", "#1f1f1f"
		p["--accent-soft"], p["--accent-tint"] = "rgba(231, 234, 242, 0.16)", "rgba(231, 234, 242, 0.08)"
		return p
	}
	p["--accent"], p["--on-accent"] = "#23272f", "#ffffff"
	p["--icon"] = "#4a4f58"
	p["--accent-soft"], p["--accent-tint"] = "rgba(35, 39, 47, 0.12)", "rgba(35, 39, 47, 0.06)"
	return p
}

// brand is Brand's palette: the family's tokens (debkosh.com's assets/css/tokens.css), its
// greys for the frame, bar and surfaces, its ink and fg-2 for text, and for the accent the
// sky its text reads in. Sky itself, #0ea5e9, is 2.8:1 on white, too pale for text or a
// control's edge, so light's accent is sky-700, 5.9:1 with white on it, and dark's the
// family's sky-400 with the ink on it, 8.6:1. Its fg-3 and fg-4 carry no text: they read
// below 4.5:1 (docs/design-system.md).
func brand(dark bool) Palette {
	if dark {
		return Palette{
			"--frame":       brandDark,
			"--on-frame":    "#fafafa",
			"--frame-hover": "rgba(250, 250, 250, 0.08)",
			"--accent":      "#38bdf8",
			"--on-accent":   "#0f1419",
			// The open tab on the frame: 16% of the text over it, twice the hover. The bar is
			// so near the frame that a pointed-at tab outdid it (ux, 2026-12-23).
			"--frame-open":  "#303030",
			"--bar":         "#141414",
			"--surface":     "#1f1f1f",
			"--icon":        "#bfbfbf",
			"--accent-soft": "rgba(14, 165, 233, 0.24)",
			"--accent-tint": "rgba(14, 165, 233, 0.12)",
			"--text":        "#fafafa",
			"--muted":       "#bfbfbf",
			"--line":        "rgba(255, 255, 255, 0.1)",
			"--hover":       "rgba(255, 255, 255, 0.08)",
			"--press":       "rgba(255, 255, 255, 0.14)",
			"--danger":      danger[true],
			"--on-danger":   "#1f1f1f",
		}
	}
	return Palette{
		"--frame":       brandLight,
		"--on-frame":    "#0f1419",
		"--frame-hover": "rgba(15, 20, 25, 0.08)",
		"--accent":      "#0369a1",
		"--on-accent":   "#ffffff",
		"--frame-open":  "#f6f8fa",
		"--bar":         "#f6f8fa",
		"--surface":     "#ffffff",
		"--icon":        "#4a5567",
		"--accent-soft": "rgba(14, 165, 233, 0.16)",
		"--accent-tint": "rgba(14, 165, 233, 0.08)",
		"--text":        "#0f1419",
		"--muted":       "#4a5567",
		"--line":        "rgba(15, 20, 25, 0.1)",
		"--hover":       "rgba(15, 20, 25, 0.05)",
		"--press":       "rgba(15, 20, 25, 0.1)",
		"--danger":      danger[false],
		"--on-danger":   "#ffffff",
	}
}

func parse(frame string) ([3]float64, bool) {
	var c [3]float64
	if len(frame) != 7 || frame[0] != '#' {
		return c, false
	}
	for i := range c {
		v, err := strconv.ParseUint(frame[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return c, false
		}
		c[i] = float64(v)
	}
	return c, true
}

func all(v float64) [3]float64 { return [3]float64{v, v, v} }

func hex(c [3]float64) string {
	return fmt.Sprintf("#%02x%02x%02x", int(c[0]), int(c[1]), int(c[2]))
}

// mix is a colour moved a fraction t of the way to target, rounded as JavaScript's
// Math.round does, half up. The product is rounded on its own, as JavaScript rounds it: Go
// may otherwise fuse the multiply and the add (an FMA on arm64), and a value that lands on
// a half then rounds the other way.
func mix(from, target [3]float64, t float64) [3]float64 {
	var out [3]float64
	for i := range from {
		step := float64((target[i] - from[i]) * t)
		out[i] = math.Floor(from[i] + step + 0.5)
	}
	return out
}

var (
	white = all(255)
	ink   = [3]float64{31, 31, 31}
)

// inkOn is what reads on bg: white or the ink, whichever gulal picks by APCA
// (docs/design-system.md). WCAG 2's ratio picks the ink on mid tones such as a teal or a mid
// blue, where white reads better to the eye.
func inkOn(bg [3]float64) [3]float64 {
	if inks.Swatch(hex(bg), gulal.SwatchOptions{Inks: []string{hex(white), hex(ink)}}).Ink == hex(white) {
		return white
	}
	return ink
}

// labelled is the accent and what goes on it, a primary button's words or a badge's count,
// by inkOn. The label must reach readable, Lc 60. A few colours sit where neither
// does: those move away from the label, in small steps, until it reads. The rest keep the
// accent they had.
func labelled(base [3]float64) (accent, onAccent [3]float64) {
	onAccent = inkOn(base)
	away := all(255)
	if onAccent == white {
		away = all(0)
	}
	accent = base
	for t := 0.02; lightness(onAccent, accent) < readable; t += 0.02 {
		accent = mix(base, away, t)
	}
	return accent, onAccent
}

// frameHover is the wash under what is pointed at on a picked frame: 16% of its label's
// colour. Where that would take the label under Lc 50, as it brings the frame nearer the
// label, it goes as far the other way: white under the ink, black under white
// (docs/design-system.md).
func frameHover(frame, label [3]float64) string {
	wash := label
	if lightness(label, mix(frame, label, 0.16)) < readableHovered {
		wash = all(255)
		if label == white {
			wash = all(0)
		}
	}
	return fmt.Sprintf("rgba(%d, %d, %d, 0.16)", int(wash[0]), int(wash[1]), int(wash[2]))
}

// washed is what a wash, "rgba(r, g, b, a)", makes of the colour under it.
func washed(under [3]float64, wash string) [3]float64 {
	var c [3]float64
	var a float64
	fmt.Sscanf(wash, "rgba(%f, %f, %f, %f)", &c[0], &c[1], &c[2], &a)
	return mix(under, c, a)
}

// apart is how far two colours are from each other to the eye: their distance in OKLab.
func apart(a, b [3]float64) float64 {
	p, q := oklab(a), oklab(b)
	return math.Hypot(p[0]-q[0], math.Hypot(p[1]-q[1], p[2]-q[2]))
}

func oklab(c [3]float64) [3]float64 {
	v := linear(c)
	l := math.Cbrt(0.4122214708*v[0] + 0.5363325363*v[1] + 0.0514459929*v[2])
	m := math.Cbrt(0.2119034982*v[0] + 0.6806995451*v[1] + 0.1073969566*v[2])
	s := math.Cbrt(0.0883024619*v[0] + 0.2817188376*v[1] + 0.6299787005*v[2])
	return [3]float64{
		0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// readableHovered is what a label on the frame must reach while pointed at.
const readableHovered = 50

// iconOn is light's icons on the bar: the frame a little toward black, and for a pale frame
// as much further as they need to stand out, WCAG's 3:1 for what isn't text.
func iconOn(bar, frame [3]float64) [3]float64 {
	icon := mix(frame, all(0), 0.16)
	for t := 0.18; contrast(icon, bar) < 3; t += 0.02 {
		icon = mix(frame, all(0), t)
	}
	return icon
}

// readable is the APCA lightness contrast a label must reach: Lc 60, the level we hold
// every label to (docs/design-system.md).
const readable = 60

// inks is gulal with its defaults, APCA, used only to pick and measure a label.
var inks = gulal.New(gulal.Options{})

// lightness is APCA's lightness contrast, Lc, of text on bg, as gulal measures it.
func lightness(text, bg [3]float64) float64 { return inks.Contrast(hex(text), hex(bg)) }

// contrast is WCAG 2's contrast ratio of two colours, from their relative luminance.
func contrast(a, b [3]float64) float64 {
	hi, lo := luminance(a), luminance(b)
	if lo > hi {
		hi, lo = lo, hi
	}
	return (hi + 0.05) / (lo + 0.05)
}

func luminance(c [3]float64) float64 {
	l := linear(c)
	return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
}

// linear is a colour's red, green and blue as amounts of light, each 0 to 1.
func linear(c [3]float64) [3]float64 {
	var l [3]float64
	for i, v := range c {
		s := v / 255
		if s <= 0.03928 {
			l[i] = s / 12.92
		} else {
			l[i] = math.Pow((s+0.055)/1.055, 2.4)
		}
	}
	return l
}
