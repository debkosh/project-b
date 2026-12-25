package background

import (
	"fmt"
	"math"
	"strconv"
	"sync"
	"testing"

	"github.com/debkosh/sature"

	"projectb/tones"
)

type rgb [3]float64

func (c rgb) mix(to rgb, part float64) rgb {
	for i := range c {
		c[i] = c[i]*(1-part) + to[i]*part
	}
	return c
}

func (c rgb) luminance() float64 {
	for i, v := range c {
		if v /= 255; v <= 0.04045 {
			c[i] = v / 12.92
		} else {
			c[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
}

func contrast(a, b rgb) float64 {
	x, y := a.luminance(), b.luminance()
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func ink(hex string) rgb {
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		panic(err)
	}
	return rgb{float64(v >> 16), float64(v >> 8 & 255), float64(v & 255)}
}

// What the new tab's card holds reads at 4.5 to 1 over the darkest pixel any scene has in light
// and the brightest in dark, in the scene's own colours, the ready-made sets and one hue all
// through; and its icons at 3 to 1.
func TestTheCardReadsOverEveryScene(t *testing.T) {
	var wg sync.WaitGroup
	for _, s := range sature.All() {
		for _, dark := range []bool{false, true} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				under := extreme(t, s, dark, false)
				p := tones.Neutral(dark)
				var r, g, b int
				var part float64
				if _, err := fmt.Sscanf(p["--scene-card"], "rgba(%d, %d, %d, %f)", &r, &g, &b, &part); err != nil {
					t.Error(err)
					return
				}
				on := under.mix(rgb{float64(r), float64(g), float64(b)}, part)
				for name, least := range map[string]float64{"--text": 4.5, "--scene-muted": 4.5, "--scene-icon": 3} {
					if got := contrast(ink(p[name]), on); got < least {
						t.Errorf("%s, dark %v, %s is %.2f to 1", s.ID, dark, name, got)
					}
				}
			}()
		}
	}
	wg.Wait()
}

// extreme is the pixel hardest to read over: a scene's darkest in light, its brightest in dark.
// Bare is the picture behind the bars.
func extreme(t *testing.T, s *sature.Scene, dark, bare bool) rgb {
	looks := []sature.Look{{}}
	for round := range 2 {
		for _, set := range sature.Sets(round) {
			looks = append(looks, set.Look(s))
		}
	}
	for hue := 0.0; hue < 360; hue += 30 {
		look := sature.Look{Strong: true}
		for range s.Colours {
			look.Colours = append(look.Colours, sature.Hex(0.64, 0.2, hue))
		}
		looks = append(looks, look)
	}
	skies := []sature.Sky{{}}
	if s.HasSky() && !bare {
		skies = nil
		for _, hour := range []float64{10, 17.5, 21} {
			skies = append(skies, Choice{Held: true, Hour: hour, Phase: 0.5}.sky(at, ""))
		}
	}
	var worst rgb
	most := -1.0
	for _, look := range looks {
		for _, sky := range skies {
			v := sature.Page(72, 144)
			v.Bare = bare
			px, err := s.Draw(look, v, dark, sky)
			if err != nil {
				t.Error(err)
				return worst
			}
			for i := 0; i < len(px); i += 4 {
				c := rgb{float64(px[i]), float64(px[i+1]), float64(px[i+2])}
				l := c.luminance()
				if !dark {
					l = 1 - l
				}
				if l > most {
					worst, most = c, l
				}
			}
		}
	}
	return worst
}
