package background

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"math"
	"time"

	"github.com/debkosh/sature"
)

// PlaySeconds is how long a scene moves on a new tab before it rests.
const PlaySeconds = 12

// Move is a small picture that moves over the scene, Wide × High in device pixels. Stay says it
// rests where it stops; any other has faded out by then. Each of Frames is at, 0 to 1 of the
// play, then x and y of its top left corner, turn in degrees, flap, its height's share, and
// opacity.
type Move struct {
	Src    string       `json:"src"`
	Wide   float64      `json:"wide"`
	High   float64      `json:"high"`
	Stay   bool         `json:"stay"`
	Frames [][6]float64 `json:"frames"`
}

// Moves is what moves over the picture asked for, from a time of the scene's own; none while
// Movement is off.
func Moves(a Ask, from float64, t time.Time) ([]Move, error) {
	s := sature.Named(a.Choice.Scene)
	if s == nil || !a.Choice.Moving || !s.Moves() || a.W < 1 || a.H < 1 || a.W > most || a.H > most {
		return []Move{}, nil
	}
	list, err := s.Play(a.Choice.look(s.ID), sature.Page(a.W, a.H), a.Dark, a.Choice.sky(t, a.Show), math.Max(0, from), PlaySeconds)
	if err != nil {
		return []Move{}, err
	}
	moves := make([]Move, len(list))
	round := func(v float64) float64 { return math.Round(v*1000) / 1000 }
	for i, m := range list {
		var b bytes.Buffer
		if err := png.Encode(&b, &image.NRGBA{Pix: m.Pix, Stride: m.W * 4, Rect: image.Rect(0, 0, m.W, m.H)}); err != nil {
			return []Move{}, err
		}
		one := Move{Src: "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()), Wide: round(m.Wide), High: round(m.High), Stay: m.Stay}
		for _, f := range m.Frames {
			one.Frames = append(one.Frames, [6]float64{math.Round(f.At*1e6) / 1e6, round(f.X), round(f.Y), round(f.Turn), round(f.Flap), round(f.Opacity)})
		}
		moves[i] = one
	}
	return moves, nil
}
