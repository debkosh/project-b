// Command bigprofile times each part of the Go core that reads a profile's data, with a
// profile of a few weeks (perf.Light) and one of years (perf.Heavy), side by side: the time
// from asking until Go's answer was sent, and the bytes sent for it to a shell or a page.
//
//	go run -tags sqlite_fts5 ./perf/cmd/bigprofile [-n 5]
package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"time"

	"projectb/perf"
)

func main() {
	n := flag.Int("n", 5, "runs of each profile; the median is shown")
	flag.Parse()
	light, heavy := runs(perf.Light, *n), runs(perf.Heavy, *n)
	fmt.Printf("%-28s %10s %10s %10s %10s %10s %10s %6s\n", "section", "light", "held", "bytes", "heavy", "held", "bytes", "waits")
	for i := range light {
		l, h := light[i], heavy[i]
		fmt.Printf("%-28s %10s %10s %10d %10s %10s %10d %6d\n", l.Section, ms(l.Time), ms(l.Held), l.Bytes, ms(h.Time), ms(h.Held), h.Bytes, h.Waits)
	}
}

// runs seeds p once and times its sections n times, each a start of its own, and gives each
// section's median.
func runs(p perf.Profile, n int) []perf.Took {
	dir, err := os.MkdirTemp("", "bigprofile-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	perf.Seed(dir, p)
	var all [][]perf.Took
	for range n {
		all = append(all, perf.Sections(dir))
	}
	out := all[0]
	for i := range out {
		ts, hs := []time.Duration{}, []time.Duration{}
		for _, r := range all {
			ts, hs = append(ts, r[i].Time), append(hs, r[i].Held)
		}
		slices.Sort(ts)
		slices.Sort(hs)
		out[i].Time, out[i].Held = ts[len(ts)/2], hs[len(hs)/2]
	}
	return out
}

func ms(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d)/1e6) }
