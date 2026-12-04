package tones

import (
	"sync"

	"github.com/debkosh/gulal"
)

// Tile is a site's letter tile on one background: its fill, its border, and its letter in the
// tile's own hue.
type Tile struct {
	Background string `json:"background"`
	Border     string `json:"border"`
	Letter     string `json:"letter"`
}

// SiteTiles is a site's tiles where a phone shell draws them: on the bar, small, as the new
// tab's squares are, and on the surface, small and large, as the rows' and the cards' are.
type SiteTiles struct {
	Bar          Tile `json:"bar"`
	Surface      Tile `json:"surface"`
	SurfaceLarge Tile `json:"surfaceLarge"`
}

// envKey is one gulal environment's makings.
type envKey struct {
	frame string
	dark  bool
	where string
	small bool
}

var (
	envsMu sync.Mutex
	envs   = map[envKey]*gulal.Env{}
)

// siteEnv is the environment the web shells' tint.js makes for colours on where, "bar" or
// "surface", of frame's palette: its scheme, that background, the frame as the accent but for
// None, away from --danger, and a small tile's letter held to Lc 75 as body text is.
func siteEnv(frame string, dark bool, where string, small bool) *gulal.Env {
	k := envKey{frame, dark, where, small}
	envsMu.Lock()
	defer envsMu.Unlock()
	if e := envs[k]; e != nil {
		return e
	}
	p := For(frame, dark)
	o := gulal.Options{Scheme: "light", Background: p["--"+where], Avoid: []string{p["--danger"]}}
	if dark {
		o.Scheme = "dark"
	}
	if frame != None {
		o.Accent = p["--frame"]
	}
	if small {
		o.Text = 75
	}
	e := gulal.New(o)
	envs[k] = e
	return e
}

// SiteTilesOf is host's tiles in frame's palette, light or dark: the same colours the web
// shells' siteTile gives (shell/src/ui/tint.js), as both take them from gulal's FromText of
// the host, in lower case without www.
func SiteTilesOf(frame string, dark bool, host string) SiteTiles {
	tile := func(where string, small bool) Tile {
		s := siteEnv(frame, dark, where, small).FromText(host).Soft()
		return Tile{Background: s.Background, Border: s.Border, Letter: s.Tonal}
	}
	return SiteTiles{Bar: tile("bar", true), Surface: tile("surface", true), SurfaceLarge: tile("surface", false)}
}
