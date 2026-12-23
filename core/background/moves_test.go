package background

import (
	"strings"
	"testing"
	"time"

	"github.com/debkosh/sature"
)

// Off, nothing is asked of the scene; on, each scene that says it moves does, by day or by
// night, and one that doesn't say so never does.
func TestMoves(t *testing.T) {
	at := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	for _, s := range sature.All() {
		n := 0
		for _, dark := range []bool{false, true} {
			for _, hour := range []float64{10, 21} {
				c := Choice{Scene: s.ID, Held: true, Hour: hour, Phase: 0.5}
				if off, err := Moves(Ask{Choice: c, W: 600, H: 400, Dark: dark}, 0, at); err != nil || off == nil || len(off) != 0 {
					t.Errorf("%s, off: %d move, %v", s.ID, len(off), err)
				}
				c.Moving = true
				on, err := Moves(Ask{Choice: c, W: 600, H: 400, Dark: dark}, 0, at)
				if err != nil {
					t.Error(err)
				}
				for _, m := range on {
					if !strings.HasPrefix(m.Src, "data:image/png;base64,") || len(m.Frames) < 2 || m.Wide <= 0 || m.High <= 0 {
						t.Errorf("%s: %.40s, %d frames, %v × %v", s.ID, m.Src, len(m.Frames), m.Wide, m.High)
					}
				}
				n += len(on)
			}
		}
		if (n > 0) != s.Moves() {
			t.Errorf("%s: says it moves: %v, and %d pieces did", s.ID, s.Moves(), n)
		}
	}
}

// Movement is off until it is chosen, and kept once it is.
func TestMovingIsKept(t *testing.T) {
	if Default().Moving || !(Choice{Moving: true}).Clean().Moving {
		t.Error("Movement is on at first, or lost")
	}
}
