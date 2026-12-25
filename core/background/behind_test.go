package background

import (
	"fmt"
	"math"
	"testing"

	"github.com/debkosh/sature"

	"projectb/tones"
)

// The bars' words read at 4.5 to 1 over every scene at the least Tint with no blur, in the
// shared frame colour. Curve's own, tinted by its Space, are held to the same worst colours in
// shell/e2e/curve-tones.cjs.
func TestTheBarsReadOverEveryScene(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := tones.Neutral(dark)
		var worst rgb
		least := 99.0
		for _, s := range sature.All() {
			under := extreme(t, s, dark, true)
			on := under.mix(ink(p["--frame"]), Choice{}.Layer(dark))
			if got := contrast(ink(p["--text"]), on); got < least {
				least, worst = got, under
			}
		}
		t.Logf("dark %v: %.2f to 1 over %.0f", dark, least, worst)
		// And on a row: one pointed at, and the open tab, in the wash of any picked colour.
		on := worst.mix(ink(p["--frame"]), Choice{}.Layer(dark))
		rows := map[string]string{"--hover": p["--hover"], "--frame-hover": p["--frame-hover"]}
		for hue := 0.0; hue < 360; hue += 15 {
			for _, strength := range []float64{0.05, 0.12, 0.2} {
				picked := sature.Hex(0.64, strength, hue)
				rows["the wash of "+picked] = tones.For(picked, dark)["--accent-soft"]
			}
		}
		for name, colour := range rows {
			var r, g, b int
			var part float64
			if _, err := fmt.Sscanf(colour, "rgba(%d, %d, %d, %f)", &r, &g, &b, &part); err != nil {
				t.Fatal(name, colour, err)
			}
			if got := contrast(ink(p["--text"]), on.mix(rgb{float64(r), float64(g), float64(b)}, part)); got < 4.5 {
				t.Errorf("dark %v: a name on %s is %.2f to 1", dark, name, got)
			}
		}
		if least < 4.5 {
			t.Errorf("dark %v: the words are %.2f to 1 over %.0f", dark, least, worst)
		}
	}
}

func TestSliders(t *testing.T) {
	for at, want := range map[float64]float64{0: 0.35, 0.25: 0.45, 0.5: 0.55, 1: 0.9} {
		if got := (Choice{Tint: at}).Layer(false); math.Abs(got-want) > 1e-9 {
			t.Errorf("Tint at %v is %v, not %v", at, got, want)
		}
	}
	for at, want := range map[float64][2]float64{0: {2000, 0}, 0.5: {250, 6.5}, 1: {250, 15}} {
		v, blur := behind(Ask{Choice: Choice{Blur: at}, W: 2000, H: 1200, Behind: 2})
		if float64(v.W) != want[0] || math.Abs(blur-want[1]) > 1e-9 || !v.Bare {
			t.Errorf("Blur at %v draws %d wide, blurred by %v; not %v", at, v.W, blur, want)
		}
	}
}

// A blur keeps a flat picture flat to its edges, and spreads a dot evenly.
func TestSoften(t *testing.T) {
	const w, h = 41, 31
	flat, dot := make([]byte, w*h*4), make([]byte, w*h*4)
	for i := range flat {
		flat[i] = 200
	}
	soften(flat, w, h, 4)
	for i, v := range flat {
		if v != 200 {
			t.Fatalf("byte %d of a flat picture is %d", i, v)
		}
	}
	for y := 14; y < 17; y++ {
		for x := 19; x < 22; x++ {
			dot[(y*w+x)*4] = 255
		}
	}
	soften(dot, w, h, 2)
	at := func(x, y int) byte { return dot[(y*w+x)*4] }
	if at(20, 15) > 120 || at(20, 15) < 40 || at(16, 15) != at(24, 15) || at(20, 11) != at(20, 19) || at(16, 15) != at(20, 11) {
		t.Errorf("a dot spreads to %d, and %d %d %d %d beside it", at(20, 15), at(16, 15), at(24, 15), at(20, 11), at(20, 19))
	}
}
