package background

import (
	"bytes"
	"encoding/base64"
	"image/jpeg"
	"reflect"
	"strings"
	"testing"
	"time"
)

var at = time.Date(2026, 12, 23, 10, 2, 0, 0, time.UTC)

func ranges() Choice { c := Default(); c.Scene = "ranges"; return c }

func picture(t *testing.T, d *Drawer, a Ask, when time.Time) string {
	t.Helper()
	p, err := d.Picture(a, when)
	if err != nil {
		t.Fatal(err)
	}
	return p.Src
}

func TestTheFootIsTheLastRowsMean(t *testing.T) {
	if got := mean([]byte{0, 10, 255, 255, 100, 20, 255, 255}); got != "#320fff" {
		t.Fatal(got)
	}
}

func TestPictureIsTheSizeAsked(t *testing.T) {
	src := picture(t, &Drawer{}, Ask{Choice: ranges(), W: 300, H: 200}, at)
	b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(src, "data:image/jpeg;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || c.Width != 300 || c.Height != 200 {
		t.Fatalf("%v, %v", c, err)
	}
}

func TestPlainDrawsNothing(t *testing.T) {
	if src := picture(t, &Drawer{}, Ask{Choice: Default(), W: 300, H: 200}, at); src != "" {
		t.Fatal(src[:40])
	}
}

// The sky moves every five minutes: a picture asked for again before that is the one kept.
func TestPictureMovesWithTheTime(t *testing.T) {
	d := &Drawer{}
	a := Ask{Choice: ranges(), W: 300, H: 200}
	first := picture(t, d, a, at)
	picture(t, d, a, at.Add(time.Minute))
	if len(d.keys) != 1 {
		t.Fatalf("drew %d times in five minutes", len(d.keys))
	}
	if picture(t, d, a, at.Add(time.Hour)) == first {
		t.Fatal("an hour on, the sun is where it was")
	}
	a.Choice.Held, a.Choice.Hour = true, 9
	if held := picture(t, d, a, at); held != picture(t, d, a, at.Add(3*time.Hour)) {
		t.Fatal("held, the sun moved")
	}
	for i := range 5 {
		a.W = 300 + i
		picture(t, d, a, at)
	}
	if len(d.keys) != keep || len(d.kept) != keep {
		t.Fatalf("keeps %d", len(d.kept))
	}
}

func TestShowHasItUp(t *testing.T) {
	night := at.Add(12 * time.Hour)
	if c := ranges(); c.sky(at, "moon").Moon < 0 || c.sky(night, "sun").Sun < 0 || c.sky(night, "moon").Moon < 0 {
		t.Fatal("not up")
	}
	c := ranges()
	c.Held, c.Phase = true, 0
	if p := c.sky(at, "moon").Phase; p != 0.5 {
		t.Fatalf("a new moon can't be seen: phase %v", p)
	}
}

func TestClean(t *testing.T) {
	c := Choice{Scene: "gone", Hour: 30, Phase: -1, Looks: map[string]Look{
		"gone":   {Colours: []string{"#ffffff"}},
		"ranges": {Colours: []string{"red", "#ff0000", "", "", "#00ff00"}, Strong: true},
		"dunes":  {Colours: []string{"", ""}, Strong: true},
	}}
	want := Choice{Hour: 24, Looks: map[string]Look{"ranges": {Colours: []string{"", "#ff0000", "", ""}, Strong: true}}}
	if got := c.Clean(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestChoices(t *testing.T) {
	scenes, sets, err := Choices(ranges(), true, 0, 112, 84)
	if err != nil || len(scenes) != 17 || len(sets) != 6 {
		t.Fatalf("%d scenes, %d sets, %v", len(scenes), len(sets), err)
	}
	if s := scenes[0]; s.ID != "ranges" || !s.Sky || len(s.Parts) != 4 || s.Parts[0].Label != "Sky" || !strings.HasPrefix(s.Thumb, "data:") {
		t.Fatalf("%+v", s)
	}
	if len(sets[0].Shown) != 4 || len(sets[0].Colours) != 4 {
		t.Fatalf("%+v", sets[0])
	}
	if _, sets, _ = Choices(Default(), false, 0, 112, 84); len(sets) != 0 {
		t.Fatal("the plain page has sets")
	}
}
