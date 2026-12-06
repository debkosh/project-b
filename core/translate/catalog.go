package translate

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"projectb/blocking"
)

// PublicKey checks the catalogue's signature: the lists' key, which signs both releases.
var PublicKey = blocking.PublicKey

// Releases is where the models release's files are: catalog.json, its signature, and each
// model file by its name (.github/workflows/translate-models.yml).
const Releases = "https://github.com/debkosh/project-b/releases/download/translate-models/"

// Catalog is catalog.json, as tools/translatemodels writes it.
type Catalog struct {
	Format     int                  `json:"format"`
	Published  time.Time            `json:"published"`
	Directions map[string]Direction `json:"directions"`
}

// Direction is one direction's models, "ja-en": one variant for every platform, or one
// for Android and one for the rest.
type Direction struct {
	From     string    `json:"from"`
	To       string    `json:"to"`
	Variants []Variant `json:"variants"`
}

// Variant is one set of models: for "android", "desktop", or "" for both.
type Variant struct {
	Platform     string          `json:"platform"`
	Architecture string          `json:"architecture"`
	Version      string          `json:"version"`
	Files        map[string]File `json:"files"`
}

// File is one model file: the release's file, zstd, with its SHA-256 and size, and the
// name, SHA-256 and size of what it unpacks to.
type File struct {
	File         string `json:"file"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	Name         string `json:"name"`
	UnpackedSHA  string `json:"unpacked_sha256"`
	UnpackedSize int64  `json:"unpacked_size"`
}

var (
	langCode  = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z][a-z]{3})?$`)
	fileName  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,200}$`)
	sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)
	fileTypes = map[string]bool{"model": true, "lex": true, "vocab": true, "srcvocab": true, "trgvocab": true}
)

// maxModelFile bounds one file: the largest model is under 100 MB.
const maxModelFile = 400 << 20

// Verify checks that sig, catalog.json.sig, signs the catalogue's exact bytes with key,
// and only then reads it, taking only what is well formed.
func Verify(key ed25519.PublicKey, catalog, sig []byte) (*Catalog, error) {
	raw, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(sig)))
	if err != nil || len(raw) != ed25519.SignatureSize {
		return nil, errors.New("the catalogue's signature isn't one")
	}
	if !ed25519.Verify(key, catalog, raw) {
		return nil, errors.New("the catalogue isn't signed with the lists' key")
	}
	var c Catalog
	if err := json.Unmarshal(catalog, &c); err != nil {
		return nil, fmt.Errorf("the catalogue: %v", err)
	}
	if c.Format != 1 {
		return nil, fmt.Errorf("the catalogue is format %d, not 1", c.Format)
	}
	for name, d := range c.Directions {
		if !langCode.MatchString(d.From) || !langCode.MatchString(d.To) || name != d.From+"-"+d.To {
			return nil, fmt.Errorf("the catalogue's direction %q", name)
		}
		for _, v := range d.Variants {
			if v.Platform != "" && v.Platform != "android" && v.Platform != "desktop" {
				return nil, fmt.Errorf("%s: platform %q", name, v.Platform)
			}
			if _, ok := v.Files["model"]; !ok {
				return nil, fmt.Errorf("%s: no model", name)
			}
			for t, f := range v.Files {
				if !fileTypes[t] || !fileName.MatchString(f.File) || !fileName.MatchString(f.Name) ||
					!sha256Hex.MatchString(f.SHA256) || !sha256Hex.MatchString(f.UnpackedSHA) ||
					f.Size <= 0 || f.Size > maxModelFile || f.UnpackedSize <= 0 || f.UnpackedSize > maxModelFile {
					return nil, fmt.Errorf("%s: file %q", name, t)
				}
			}
		}
	}
	return &c, nil
}

// For is the variant of direction d for platform ("android" or "desktop"): the newest of
// the platform's own and those for every platform, the platform's own on a tie.
func (d Direction) For(platform string) (Variant, bool) {
	var best Variant
	found := false
	for _, v := range d.Variants {
		if v.Platform != "" && v.Platform != platform {
			continue
		}
		if !found || newer(v.Version, best.Version) || (v.Version == best.Version && v.Platform != "") {
			best, found = v, true
		}
	}
	return best, found
}

// Key names a variant's folder: its version, architecture and platform.
func (v Variant) Key() string {
	p := v.Platform
	if p == "" {
		p = "all"
	}
	return v.Version + "-" + v.Architecture + "-" + p
}

// Size is the bytes a variant downloads.
func (v Variant) Size() int64 {
	var n int64
	for _, f := range v.Files {
		n += f.Size
	}
	return n
}

func newer(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// Pivot is the language every model goes into or out of.
const Pivot = "en"

// Languages are the languages the catalogue translates both ways with English, and
// English, sorted.
func (c *Catalog) Languages() []string {
	out := []string{Pivot}
	for _, d := range c.Directions {
		if d.From != Pivot {
			continue
		}
		if _, ok := c.Directions[d.To+"-"+Pivot]; ok {
			out = append(out, d.To)
		}
	}
	sort.Strings(out)
	return out
}

// Route is the directions a translation from one language into another takes: one, or two
// through English.
func Route(from, to string) []string {
	switch {
	case from == to:
		return nil
	case from == Pivot || to == Pivot:
		return []string{from + "-" + to}
	}
	return []string{from + "-" + Pivot, Pivot + "-" + to}
}

// SplitDirection splits "zh-Hans-en" into its two languages.
func SplitDirection(d string) (string, string, bool) {
	for i := 0; i < len(d); i++ {
		if d[i] == '-' && langCode.MatchString(d[:i]) && langCode.MatchString(d[i+1:]) {
			return d[:i], d[i+1:], true
		}
	}
	return "", "", false
}

// Canonical is a page's or the system's language tag as the catalogue names it: "ja-JP" is
// "ja", "zh-TW" and "zh-Hant-HK" are "zh-Hant", "zh" and "zh-CN" "zh-Hans", "nb" and
// "no" "nb"; "" for one it can't read.
func Canonical(tag string) string {
	tag = strings.ReplaceAll(strings.TrimSpace(tag), "_", "-")
	parts := strings.Split(tag, "-")
	lang := strings.ToLower(parts[0])
	if len(lang) < 2 || len(lang) > 3 {
		return ""
	}
	for _, r := range lang {
		if r < 'a' || r > 'z' {
			return ""
		}
	}
	switch lang {
	case "zh":
		for _, p := range parts[1:] {
			switch strings.ToLower(p) {
			case "hant", "tw", "hk", "mo":
				return "zh-Hant"
			}
		}
		return "zh-Hans"
	case "no":
		return "nb"
	case "fil":
		return "tl"
	case "iw":
		return "he"
	case "in":
		return "id"
	}
	return lang
}
