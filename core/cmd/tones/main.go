// Prints the light and dark palettes Go makes for an accent (core/tones), as JSON, so
// a check outside Go compares a screen with the colours the app paints rather than copies of
// them, which a colour change leaves behind (tools/vm/check.py).
//
//	go run ./cmd/tones              # a new profile's accent, tones.Brand
//	go run ./cmd/tones -accent ''    # no colour picked
package main

import (
	"encoding/json"
	"flag"
	"log"
	"os"
	"strconv"

	"projectb/tones"
	"projectb/workspaces"
)

func main() {
	accent := flag.String("accent", tones.Brand, `"#rrggbb", or "" for no colour picked`)
	flag.Parse()
	both := tones.Of(*accent)
	if both == nil {
		log.Fatalf("not an accent: %q", *accent)
	}
	// Main's dot as the shell paints it in light: a hue as its mark on the bar, a picked
	// colour as it is.
	main := workspaces.MainColor
	for _, h := range both.Hues {
		if strconv.Itoa(h.Hue) == main {
			main = h.Light
		}
	}
	out := map[string]any{"frame": both.Light["--accent"], "light": both.Light, "dark": both.Dark, "main": main}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		log.Fatal(err)
	}
}
