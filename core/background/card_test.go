package background

import (
	"encoding/json"
	"math"
	"os"
	"regexp"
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

// share is a share written in the shells' own files, which hold the card's look.
func share(t *testing.T, file, pattern string) float64 {
	t.Helper()
	b, err := os.ReadFile("../../" + file)
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(pattern).FindSubmatch(b)
	if m == nil {
		t.Fatalf("%s has no %s", file, pattern)
	}
	v, _ := strconv.ParseFloat(string(m[1]), 64)
	if v > 1 {
		v /= 100
	}
	return v
}

// What the new tab's card holds reads at 4.5 to 1 over the darkest pixel any scene has in light
// and the brightest in dark, in the scene's own colours, the ready-made sets and one hue all
// through, whatever the frame's colour.
func TestTheCardReadsOverEveryScene(t *testing.T) {
	const css, kt = "shell/src/ui/background.css", "engine/android/java/dev/projectb/browser/"
	card := share(t, css, `--surface\) (\d+)%`)
	quiet := share(t, css, `--text\) (\d+)%, var\(--muted`)
	for name, other := range map[string][2]float64{
		"the icon's share":        {quiet, share(t, css, `--text\) (\d+)%, var\(--icon`)},
		"the native shell's":      {quiet, share(t, kt+"Ui.kt", `mix\(this\[t\], text, ([\d.]+)f`)},
		"the native shell's card": {card, share(t, kt+"NewTab.kt", `palette\.surface, ([\d.]+)f`)},
	} {
		if math.Abs(other[0]-other[1]) > 1e-9 {
			t.Errorf("%s is %v, the web shells' %v", name, other[1], other[0])
		}
	}

	b, err := os.ReadFile("../tones/testdata/tones.json")
	if err != nil {
		t.Fatal(err)
	}
	var frames map[string]tones.Both
	if err := json.Unmarshal(b, &frames); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, s := range sature.All() {
		for _, dark := range []bool{false, true} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				under := extreme(t, s, dark)
				for frame := range frames {
					p := tones.For(frame, dark)
					on := under.mix(ink(p["--surface"]), card)
					text := ink(p["--text"])
					for _, name := range []string{"--text", "--muted", "--icon"} {
						c := text
						if name != "--text" {
							c = ink(p[name]).mix(text, quiet)
						}
						if got := contrast(c, on); got < 4.5 {
							t.Errorf("%s, dark %v, frame %s: %s is %.2f to 1", s.ID, dark, frame, name, got)
							return
						}
					}
				}
			}()
		}
	}
	wg.Wait()
}

// extreme is the pixel hardest to read over: a scene's darkest in light, its brightest in dark.
func extreme(t *testing.T, s *sature.Scene, dark bool) rgb {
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
	if s.HasSky() {
		skies = nil
		for _, hour := range []float64{10, 17.5, 21} {
			skies = append(skies, Choice{Held: true, Hour: hour, Phase: 0.5}.sky(at, ""))
		}
	}
	var worst rgb
	most := -1.0
	for _, look := range looks {
		for _, sky := range skies {
			px, err := s.Draw(look, sature.Page(72, 144), dark, sky)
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
