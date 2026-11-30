// Command seed fills a new profile folder with years of use, perf.Heavy by default, for the
// mock engine (core/cmd/dev -profile) or the app to start with.
//
//	go run -tags sqlite_fts5 ./perf/cmd/seed -dir /path/to/profile [-light]
package main

import (
	"flag"
	"fmt"
	"os"

	"projectb/perf"
)

func main() {
	dir := flag.String("dir", "", "the profile folder, new or empty")
	light := flag.Bool("light", false, "a profile of a few weeks instead")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "seed: -dir is needed")
		os.Exit(2)
	}
	p := perf.Heavy
	if *light {
		p = perf.Light
	}
	perf.Seed(*dir, p)
	fmt.Printf("seed: %+v in %s\n", p, *dir)
}
