// Package background is the picture behind the new tab: what the person chose, and its drawing
// by sature (docs/wallpapers.md).
package background

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"regexp"
	"sync"
	"time"

	"github.com/debkosh/sature"
)

// Choice is what the person chose. Its maps and lists are replaced whole, never changed in place.
type Choice struct {
	// Scene is the scene's id, "" for none, the plain page.
	Scene string `json:"scene"`
	// Looks are the colours chosen for each scene, by its id: one left for another keeps its own.
	Looks map[string]Look `json:"looks"`
	// Held keeps the sun and moon where Hour, of a day of 24, and Phase, the moon's from 0, new,
	// to 1, put them; else they follow the time.
	Held  bool    `json:"held"`
	Hour  float64 `json:"hour"`
	Phase float64 `json:"phase"`
	// Moving has what can move in a scene do so for a while on each new tab.
	Moving bool `json:"moving"`
	// Behind has the scene behind the shell's bars too, blurred under a layer of the frame's
	// colour. Blur and Tint are how much of each: where their sliders are, 0 to 1.
	Behind bool    `json:"behind"`
	Blur   float64 `json:"blur"`
	Tint   float64 `json:"tint"`
}

// Look is a scene's colours, "#rrggbb" for each of its parts, "" for the scene's own.
type Look struct {
	Colours []string `json:"colours"`
	Strong  bool     `json:"strong"`
}

// Default is the plain page.
func Default() Choice {
	return Choice{Looks: map[string]Look{}, Hour: 10, Phase: 0.5, Blur: 0.5, Tint: 0.5}
}

var hex = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Clean is the choice with only what can be drawn: known scenes, a colour or "" for each part,
// and an hour and phase in their ranges.
func (c Choice) Clean() Choice {
	out := Choice{Scene: c.Scene, Looks: map[string]Look{}, Held: c.Held, Hour: within(c.Hour, 24), Phase: within(c.Phase, 1), Moving: c.Moving,
		Behind: c.Behind, Blur: within(c.Blur, 1), Tint: within(c.Tint, 1)}
	if sature.Named(c.Scene) == nil {
		out.Scene = ""
	}
	for id, l := range c.Looks {
		s := sature.Named(id)
		if s == nil {
			continue
		}
		look, any := Look{Colours: make([]string, len(s.Colours)), Strong: l.Strong}, false
		for i := range look.Colours {
			if i < len(l.Colours) && hex.MatchString(l.Colours[i]) {
				look.Colours[i], any = l.Colours[i], true
			}
		}
		if any {
			out.Looks[id] = look
		}
	}
	return out
}

func within(v, most float64) float64 {
	if !(v > 0) {
		return 0
	}
	return min(v, most)
}

func (c Choice) look(id string) sature.Look { return sature.Look(c.Looks[id]) }

// step is how often the sky moves: about a pixel or two of the sun's way across.
const step = 5 * time.Minute

// sky is where the sun and moon are at t. show has one up whatever the time: "sun" or "moon"
// while its colour is being chosen, "phase" the moon as it is while its shape is.
func (c Choice) sky(t time.Time, show string) sature.Sky {
	at := func(hour float64) sature.Sky {
		return sature.SkyAt(time.Date(t.Year(), t.Month(), t.Day(), 0, int(hour*60), 0, 0, t.Location()))
	}
	s := sature.SkyAt(t.Truncate(step))
	if c.Held {
		s = at(c.Hour)
		s.Phase = c.Phase
	}
	phase := s.Phase
	switch {
	case show == "sun" && !s.Day():
		s = at(10)
	case (show == "moon" || show == "phase") && s.Day():
		s = at(22)
	}
	s.Phase = phase
	if show == "moon" && (phase < 0.15 || phase > 0.85) {
		s.Phase = 0.5 // near new there is no moon to see
	}
	return s
}

// Ask is a picture asked for: the choice, its size in device pixels, and the scheme. Behind is 0
// for the page's own picture; for the one behind the bars, the device pixels in a point.
type Ask struct {
	Choice Choice
	W, H   int
	Dark   bool
	Show   string
	Behind float64
}

// The largest picture drawn on a side, past any screen's.
const most = 8192

// Drawer draws, one picture at a time, and keeps the last few, as a new tab asks for the
// picture the one before it had. It may be called on any goroutine.
type Drawer struct {
	mu   sync.Mutex
	keys []string
	kept map[string]Drawn
}

// Drawn is a picture: Src its data: address, "" for the plain page, and Foot the mean colour
// along its last row, "#rrggbb".
type Drawn struct{ Src, Foot string }

const keep = 4

// Picture is the picture asked for.
func (d *Drawer) Picture(a Ask, t time.Time) (Drawn, error) {
	s := sature.Named(a.Choice.Scene)
	if s == nil {
		return Drawn{}, nil
	}
	if a.W < 1 || a.H < 1 || a.W > most || a.H > most {
		return Drawn{}, fmt.Errorf("background: no picture is %d × %d", a.W, a.H)
	}
	sky := a.Choice.sky(t, a.Show)
	if !s.HasSky() || a.Behind > 0 {
		sky = sature.Sky{}
	}
	look := a.Choice.look(s.ID)
	v, blur := sature.Page(a.W, a.H), 0.0
	if a.Behind > 0 {
		v, blur = behind(a)
	}
	key := fmt.Sprint(s.ID, look, v, a.Dark, sky, blur)
	d.mu.Lock()
	defer d.mu.Unlock()
	if p, ok := d.kept[key]; ok {
		return p, nil
	}
	p, err := draw(s, look, v, a.Dark, sky, blur)
	if err != nil {
		return Drawn{}, err
	}
	if d.kept == nil {
		d.kept = map[string]Drawn{}
	}
	if len(d.keys) == keep {
		delete(d.kept, d.keys[0])
		d.keys = d.keys[1:]
	}
	d.keys, d.kept[key] = append(d.keys, key), p
	return p, nil
}

func draw(s *sature.Scene, look sature.Look, v sature.View, dark bool, sky sature.Sky, blur float64) (Drawn, error) {
	px, err := s.Draw(look, v, dark, sky)
	if err != nil {
		return Drawn{}, err
	}
	w := v.X1 - v.X0
	soften(px, w, v.H, blur)
	var b bytes.Buffer
	// JPEG: a full window's PNG is ten times the size and takes over a second to make.
	if err := jpeg.Encode(&b, &image.RGBA{Pix: px, Stride: w * 4, Rect: image.Rect(0, 0, w, v.H)}, &jpeg.Options{Quality: 92}); err != nil {
		return Drawn{}, err
	}
	return Drawn{"data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.Bytes()), mean(px[(v.H-1)*w*4:])}, nil
}

// mean is the colour a row of pixels has over all.
func mean(row []byte) string {
	var sum [3]int
	for i := 0; i < len(row); i += 4 {
		for c := range sum {
			sum[c] += int(row[i+c])
		}
	}
	n := len(row) / 4
	return fmt.Sprintf("#%02x%02x%02x", sum[0]/n, sum[1]/n, sum[2]/n)
}

// Part is a part of a scene with a colour of its own: its name, the scene's own colour for it,
// and as a picker shows it now.
type Part struct {
	Label string `json:"label"`
	Own   string `json:"own"`
	Shown string `json:"shown"`
}

// Scene is a scene to choose: Sky says it has a sun and moon, Moves that something in it can move.
type Scene struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Sky   bool   `json:"sky"`
	Moves bool   `json:"moves"`
	Thumb string `json:"thumb"`
	Parts []Part `json:"parts"`
}

// Set is a ready-made look for the chosen scene, and as a picker shows its colours.
type Set struct {
	Look
	Shown []string `json:"shown"`
}

// Choices is what the panel offers for a choice: every scene in its own colours or those chosen
// for it, w × h in device pixels, by day in light and by night in dark; and the ready-made sets,
// six more for each round, none for the plain page.
func Choices(c Choice, dark bool, round, w, h int) ([]Scene, []Set, error) {
	v := sature.Page(min(max(w, 1), 512), min(max(h, 1), 512))
	v.Small = true
	hour := 10.0
	if dark {
		hour = 21
	}
	sky := Choice{Held: true, Hour: hour, Phase: 0.35}.sky(time.Date(2026, 3, 21, 0, 0, 0, 0, time.UTC), "")
	var scenes []Scene
	for _, s := range sature.All() {
		look := c.look(s.ID)
		thumb, err := draw(s, look, v, dark, sky, 0)
		if err != nil {
			return nil, nil, err
		}
		one := Scene{ID: s.ID, Name: s.Name, Sky: s.HasSky(), Moves: s.Moves(), Thumb: thumb.Src}
		for i, shown := range s.Swatches(look, dark) {
			one.Parts = append(one.Parts, Part{Label: s.Colours[i].Label, Own: s.Colours[i].Value, Shown: shown})
		}
		scenes = append(scenes, one)
	}
	sets := []Set{}
	if s := sature.Named(c.Scene); s != nil {
		for _, set := range sature.Sets(int(math.Abs(float64(round)))) {
			look := set.Look(s)
			sets = append(sets, Set{Look: Look(look), Shown: s.Swatches(look, dark)})
		}
	}
	return scenes, sets, nil
}
