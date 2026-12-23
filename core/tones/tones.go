// Package tones makes every colour of our pages and shells: one set of neutral greys, light and
// dark, and the accent, the one colour the user picks. The greys are the same whatever is
// picked, so every colour looks as clean as the next: the accent shows only on what is chosen
// or on, on a main button, and on a link (docs/design-system.md).
//
// Go sends both palettes with the accent (docs/native-shell.md), and each page or shell picks
// light or dark as the theme pref and its own system say, so a web shell and a native one
// paint the same tones from one place. Each palette is the design system's tokens by their
// CSS names.
package tones

import (
	"fmt"
	"math"
	"strconv"

	"github.com/debkosh/gulal"
)

// Palette is one theme's tokens, by name: "--accent" and so on.
type Palette map[string]string

// Both is the light and the dark palette of one accent, and the seven hues a workspace or
// group is offered, drawn for each (hues.go).
type Both struct {
	Light Palette `json:"light"`
	Dark  Palette `json:"dark"`
	Hues  []Hue   `json:"hues"`
}

// Brand is Sky, the family's look and the accent a profile starts with (docs/onboarding.md):
// the sky of the mark's bar.
const Brand = "#0ea5e9"

// None is no colour picked: ink for the accent, or the light text in dark.
const None = ""

// Of is both palettes of c, the colour picked, "#rrggbb" or None. A colour that is neither gives
// nil, as there is nothing to paint.
func Of(c string) *Both {
	if c != None && !picked.MatchString(c) {
		return nil
	}
	return &Both{Light: For(c, false), Dark: For(c, true), Hues: hues}
}

// For is one palette of the picked colour, "#rrggbb" or None: dark's, or light's.
//
// --accent is for words, icons and lines: the colour as an ink, which reads on every
// background they have. --accent-fill, with --on-accent on it, is a main button, a switch that
// is on or a badge: the colour as picked. They are two because amber words on white must be a
// dark amber, which as a button would be brown.
func For(picked string, dark bool) Palette {
	p := Neutral(dark)
	soft := map[bool]float64{false: 0.16, true: 0.24}[dark]
	wash, accent, fill, on := picked, "", "", white
	switch picked {
	case None:
		wash, accent = p["--text"], p["--text"]
		if dark {
			on = ink
		}
		fill, soft = accent, soft*0.75
	case Brand:
		// The family's own tokens (debkosh.com's assets/css/tokens.css): sky-700 with white on it
		// in light, sky-400 with the ink on it in dark.
		accent = "#0369a1"
		if dark {
			accent, on = "#38bdf8", "#0f1419"
		}
		fill = accent
	default:
		fill, on = fillOf(picked, p, dark)
		// The wash is the button's colour: navy as picked can't be seen over the dark greys.
		wash = fill
		accent = inkOf(picked, wash, p, soft, dark)
	}
	p["--accent"], p["--accent-fill"], p["--on-accent"] = accent, fill, on
	p["--accent-soft"], p["--accent-tint"] = rgba(wash, soft), rgba(wash, soft/2)
	return p
}

// Neutral is the family's greys and ink (debkosh.com's assets/css/tokens.css), without an
// accent: what the window paints itself with, whatever is picked. Its fg-3 and fg-4 carry no text: they read below 4.5:1 (docs/design-system.md).
func Neutral(dark bool) Palette {
	p := greys(dark)
	onScene(p, dark)
	return p
}

func greys(dark bool) Palette {
	if dark {
		return Palette{
			"--frame":       "#0a0a0a",
			"--frame-hover": "rgba(250, 250, 250, 0.08)",
			// The open tab on the frame: 16% of the text over it, twice the hover. The bar is
			// so near the frame that a pointed-at tab outdid it (ux, 2026-12-23).
			"--frame-open": "#303030",
			"--bar":        "#141414",
			"--surface":    "#1f1f1f",
			"--icon":       "#bfbfbf",
			"--text":       "#fafafa",
			"--muted":      "#bfbfbf",
			"--line":       "rgba(255, 255, 255, 0.1)",
			"--hover":      "rgba(255, 255, 255, 0.08)",
			"--press":      "rgba(255, 255, 255, 0.14)",
			"--danger":     danger[true],
			"--on-danger":  "#1f1f1f",
		}
	}
	return Palette{
		"--frame":       "#eceff4",
		"--frame-hover": "rgba(15, 20, 25, 0.08)",
		"--frame-open":  "#f6f8fa",
		"--bar":         "#f6f8fa",
		"--surface":     "#ffffff",
		"--icon":        "#4a5567",
		"--text":        "#0f1419",
		"--muted":       "#4a5567",
		"--line":        "rgba(15, 20, 25, 0.1)",
		"--hover":       "rgba(15, 20, 25, 0.05)",
		"--press":       "rgba(15, 20, 25, 0.1)",
		"--danger":      danger[false],
		"--on-danger":   "#ffffff",
	}
}

// The colour hardest to read over in any of the new tab's scenes (docs/wallpapers.md): the
// darkest in light, the brightest in dark. core/background's test holds them to the scenes.
var worst = map[bool]string{false: "#be46b7", true: "#eedbc5"}

var wcag2 = gulal.New(gulal.Options{Contrast: "wcag2"})

// onScene adds the tokens of the card the new tab sits on over a scene: the card, the surface
// a little see-through; its muted words, in dark nearer the text's colour, as muted reads at
// 2.6:1 over a bright sunset; and its icons, moved toward the text's only as far as 3:1 needs.
func onScene(p Palette, dark bool) {
	const part = 0.82
	muted, icon := p["--muted"], p["--icon"]
	if dark {
		muted = washed(muted, p["--text"], 0.7)
	}
	card := washed(worst[dark], p["--surface"], part)
	for to := 0.05; to <= 1 && wcag2.Contrast(icon, card) < 3.05; to += 0.05 {
		icon = washed(p["--icon"], p["--text"], to)
	}
	p["--scene-card"], p["--scene-muted"], p["--scene-icon"] = rgba(p["--surface"], part), muted, icon
}

// on is gulal for colours on one of our backgrounds, light or dark, its labels white or the ink.
// Its inks reach Lc 64, a little over readable, which is 4.5:1 for every hue too.
func on(background string, dark bool) *gulal.Env {
	scheme := "light"
	if dark {
		scheme = "dark"
	}
	return gulal.New(gulal.Options{Scheme: scheme, Background: background, Text: readable + 4, Inks: []string{white, ink}})
}

// inkOf is the picked colour as words: gulal's ink for a chosen option as it is painted, the
// soft wash over whichever of the bar and the surface leaves it less room. So it
// reads there, Lc 60, and all the more on the two themselves.
func inkOf(picked, wash string, p Palette, soft float64, dark bool) string {
	under := p["--bar"]
	if dark {
		under = p["--surface"]
	}
	return on(washed(under, wash, soft), dark).Adapt(picked, gulal.AdaptOptions{Keep: true}).Ink()
}

// fillOf is the picked colour as a button, and the label on it: the colour itself where it
// shows on the surface and its label reads. One that is lost there, as navy is in dark and
// yellow in light, or sits where neither label reads, is gulal's solid for it.
func fillOf(picked string, p Palette, dark bool) (fill, label string) {
	g := on(p["--surface"], dark)
	label = g.Swatch(picked, gulal.SwatchOptions{}).Ink
	if g.Contrast(picked, p["--surface"]) >= shows && g.Contrast(label, picked) >= readable {
		return picked, label
	}
	s := g.Adapt(picked, gulal.AdaptOptions{Keep: true}).Solid()
	return s.Background, s.Ink
}

const (
	white = "#ffffff"
	ink   = "#1f1f1f"
	// readable is the APCA lightness contrast a label must reach: Lc 60, the level we hold
	// every label to (docs/design-system.md).
	readable = 60
	// shows is APCA's least for anything to be seen at all, Lc 15.
	shows = 15
)

func channels(css string) (c [3]float64) {
	for i := range c {
		v, _ := strconv.ParseUint(css[1+2*i:3+2*i], 16, 8)
		c[i] = float64(v)
	}
	return c
}

// rgba is a "#rrggbb" colour at an alpha, as CSS.
func rgba(css string, alpha float64) string {
	c := channels(css)
	return fmt.Sprintf("rgba(%d, %d, %d, %s)", int(c[0]), int(c[1]), int(c[2]), strconv.FormatFloat(alpha, 'g', 3, 64))
}

// washed is what a colour at an alpha makes of the one under it.
func washed(under, over string, alpha float64) string {
	u, o := channels(under), channels(over)
	var c [3]int
	for i := range c {
		c[i] = int(math.Round(u[i] + (o[i]-u[i])*alpha))
	}
	return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
}
