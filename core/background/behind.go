package background

import (
	"math"

	"github.com/debkosh/sature"
)

// between is a slider's value at a place on it, 0 to 1: least at one end, most at the other and
// start in the middle, where it is until it is moved.
func between(at, least, start, most float64) float64 {
	if at < 0.5 {
		return least + (start-least)*at*2
	}
	return start + (most-start)*(at*2-1)
}

// Layer is how much of the frame's colour lies over the scene behind the bars. The least keeps
// the bars' words readable over every scene with no blur (behind_test.go).
func (c Choice) Layer(dark bool) float64 {
	if dark {
		return between(c.Tint, 0.3, 0.4, 0.9)
	}
	return between(c.Tint, 0.35, 0.55, 0.9)
}

// behind is the view drawn behind the bars and how far it is blurred, in that view's pixels. A
// blurred picture is drawn smaller, by as much as nobody can see, and so in less time.
func behind(a Ask) (sature.View, float64) {
	blur := between(a.Choice.Blur, 0, 26, 60) * a.Behind
	by := math.Floor(min(max(blur/5, 1), 8))
	v := sature.Page(max(1, int(float64(a.W)/by)), max(1, int(float64(a.H)/by)))
	v.Bare = true
	return v, blur / by
}

// soften blurs a picture of w × h by about a Gaussian of that deviation: three box blurs each
// way, the edge's pixels going on past it.
func soften(px []byte, w, h int, blur float64) {
	r := int(math.Round((math.Sqrt(4*blur*blur+1) - 1) / 2))
	if r < 1 {
		return
	}
	line := make([]byte, 4*max(w, h))
	for range 3 {
		for y := range h {
			box(px[y*w*4:], line, w, 4, r)
		}
		for x := range w {
			box(px[x*4:], line, h, w*4, r)
		}
	}
}

// box gives each of n pixels, step bytes apart, the mean of those within r of it.
func box(px, line []byte, n, step, r int) {
	for i := range n {
		copy(line[i*4:i*4+4], px[i*step:])
	}
	for c := range 3 {
		at := func(i int) int { return int(line[4*min(max(i, 0), n-1)+c]) }
		sum, wide := 0, 2*r+1
		for i := -r; i <= r; i++ {
			sum += at(i)
		}
		for i := range n {
			px[i*step+c] = byte((sum + r) / wide)
			sum += at(i+r+1) - at(i-r)
		}
	}
}
