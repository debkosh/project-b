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
	fmt.Printf("%-28s %10s %10s %10s %10s\n", "section", "light", "bytes", "heavy", "bytes")
	for i := range light {
		fmt.Printf("%-28s %10s %10d %10s %10d\n", light[i].Section, ms(light[i].Time), light[i].Bytes, ms(heavy[i].Time), heavy[i].Bytes)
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
		ts := []time.Duration{}
		for _, r := range all {
			ts = append(ts, r[i].Time)
		}
		slices.Sort(ts)
		out[i].Time = ts[len(ts)/2]
	}
	return out
}

func ms(d time.Duration) string { return fmt.Sprintf("%.2f ms", float64(d)/1e6) }
