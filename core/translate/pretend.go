package translate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Pretend is the mock's translation: a catalogue of the languages in have and in more, each
// both ways with English, whose have are on disk in dir as Fake's models, and whose more
// aren't, and can't be downloaded, as there is no release. Fake translates with them.
func Pretend(dir string, have, more []string) Setup {
	cat := &Catalog{Format: 1, Directions: map[string]Direction{}}
	file := File{File: "x.zst", SHA256: strings.Repeat("0", 64), Size: 1 << 20, Name: "model.bin",
		UnpackedSHA: strings.Repeat("0", 64), UnpackedSize: 1 << 20}
	v := Variant{Version: "1.0", Architecture: "fake", Files: map[string]File{"model": file}}
	for i, l := range append(append([]string{}, have...), more...) {
		for _, d := range directions(l) {
			from, to, _ := SplitDirection(d)
			cat.Directions[d] = Direction{From: from, To: to, Variants: []Variant{v}}
			if i < len(have) {
				folder := filepath.Join(dir, "models", d, v.Key())
				os.MkdirAll(folder, 0o700)
				b, _ := json.Marshal(v)
				os.WriteFile(filepath.Join(folder, readyName), b, 0o600)
			}
		}
	}
	return Setup{Dir: dir, Catalog: cat}
}
