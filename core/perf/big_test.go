package perf

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// A profile of years is as quick as one of weeks (docs/benchmarks.md, "A profile of years"):
// each part of Go that reads the profile's data, timed with perf.Heavy and perf.Light, the
// median of five starts each. A section's time with Heavy stays within four times Light's
// and 3 ms more, so what grows with the data fails, while a busy machine, which slows both
// alike, doesn't; and so does the longest the main thread is held at once on the way. And
// what each sends to a shell or a page stays near Light's, except the
// lists a page shows whole, each held to a size per item.
func TestABigProfileIsAsQuick(t *testing.T) {
	light, heavy := medians(t, Light), medians(t, Heavy)
	// The lists still sent whole, and what each item may take: the shells' bookmark tree, at
	// start and on each change, the Bookmarks page's, every saved login for Settings'
	// Passwords, which searches them all, and the sites Settings lists.
	whole := map[string]int{
		"start-up":               300*Heavy.Bookmarks + 300*Heavy.Tabs,
		"bookmarks page":         300 * Heavy.Bookmarks,
		"bookmark a page (star)": 300 * Heavy.Bookmarks,
		"settings: passwords":    200 * Heavy.Passwords,
		"settings page":          300 * Heavy.Sites,
	}
	// Reading every login, off the main thread: held to its own time.
	own := map[string]time.Duration{"settings: passwords": 50 * time.Millisecond}
	var report strings.Builder
	failed := false
	for i, l := range light {
		h := heavy[i]
		limit := 4*l.Time + 3*time.Millisecond
		if d, ok := own[h.Section]; ok {
			limit = d
		}
		bytes := 2*l.Bytes + 64<<10
		if n, ok := whole[h.Section]; ok {
			bytes = n + 64<<10
		}
		// The longest the main thread was held at once: the lists still sent whole are marshalled
		// on it, held to 10 ms, and so is their time, most of which is that marshalling. Held to
		// a small profile's, a star's 1.1 MB tree, 3 to 4 ms, passed or failed by how busy the Mac
		// was.
		held := 4*l.Held + 2*time.Millisecond
		if _, ok := whole[h.Section]; ok {
			held = max(held, 10*time.Millisecond)
			limit = max(limit, 10*time.Millisecond)
		}
		bad := ""
		// The main thread waits on the store's worker once, for the bookmarks at start, and
		// nowhere else: each wait is a hold that grows with the data.
		if waits := map[bool]int{true: 1}[h.Section == "start-up"]; h.Waits > waits {
			bad += fmt.Sprintf(" waited on the store %d times, more than %d", h.Waits, waits)
		}
		if h.Held > held {
			bad += fmt.Sprintf(" held the main thread over %v", held.Round(time.Microsecond))
		}
		if h.Time > limit {
			bad += fmt.Sprintf(" slower than %v", limit.Round(time.Microsecond))
		}
		if h.Bytes > bytes {
			bad += fmt.Sprintf(" more than %d bytes", bytes)
		}
		failed = failed || bad != ""
		fmt.Fprintf(&report, "%-30s %10v %10v %9d %10v %10v %9d%s\n", h.Section, l.Time.Round(time.Microsecond), l.Held.Round(time.Microsecond), l.Bytes,
			h.Time.Round(time.Microsecond), h.Held.Round(time.Microsecond), h.Bytes, bad)
	}
	if failed {
		t.Errorf("with a profile of years, a section is slow or sends too much:\n%-30s %10s %10s %9s %10s %10s %9s\n%s", "section", "weeks", "held", "bytes", "years", "held", "bytes", report.String())
	} else {
		t.Logf("\n%s", report.String())
	}
}

// medians seeds a profile of p and gives each section's median time of five starts.
func medians(t *testing.T, p Profile) []Took {
	dir := t.TempDir()
	Seed(dir, p)
	var runs [][]Took
	for range 5 {
		runs = append(runs, Sections(dir))
	}
	out := runs[0]
	for i := range out {
		var ts, hs []time.Duration
		for _, r := range runs {
			ts, hs = append(ts, r[i].Time), append(hs, r[i].Held)
		}
		slices.Sort(ts)
		slices.Sort(hs)
		out[i].Time, out[i].Held = ts[len(ts)/2], hs[len(hs)/2]
	}
	return out
}
