// Package licences is what Settings' "Open source licences" lists (docs/licences.md): every
// part the app is made of, with its licence. Ours, in ours/, are written by tools/licences.py
// and kept in the repo; Chromium's, chromium/credits.zip, are made by the build
// (engine/chromium_licences.py), which a build that isn't published may be without. Both are
// the same files: parts.json, and the texts it names.
package licences

import (
	"archive/zip"
	"bytes"
	"embed"
	"encoding/json"
	"io/fs"
	"strconv"
	"strings"
)

//go:embed ours all:chromium
var files embed.FS

// The source code of the app, and of Chromium at the version it is built on.
const (
	source         = "https://github.com/debkosh/project-b"
	chromiumSource = "https://chromium.googlesource.com/chromium/src/+/refs/tags/"
)

// Part is one part of the app. ID asks for its licence (Text) and its home (Home).
type Part struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	URL     string `json:"url,omitempty"`
}

// List is every part: ours, and Chromium's, none in a build made without them.
type List struct {
	Ours     []Part `json:"ours"`
	Chromium []Part `json:"chromium"`
}

// kept is a parts.json. Chromium is the version of Chromium its parts are of.
type kept struct {
	Chromium string `json:"chromium"`
	Parts    []struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		URL     string `json:"url"`
		Text    string `json:"text"`
	} `json:"parts"`
}

// open is one of the two sets of files, "ours" or "chromium", and its parts.json. They are
// read again each time they are asked for, as few people open the page.
func open(name string) (fs.FS, kept) {
	var from fs.FS
	switch name {
	case "ours":
		from, _ = fs.Sub(files, "ours")
	case "chromium":
		b, err := files.ReadFile("chromium/credits.zip")
		if err != nil {
			return nil, kept{}
		}
		if from, err = zip.NewReader(bytes.NewReader(b), int64(len(b))); err != nil {
			return nil, kept{}
		}
	default:
		return nil, kept{}
	}
	var k kept
	b, err := fs.ReadFile(from, "parts.json")
	if err != nil || json.Unmarshal(b, &k) != nil {
		return nil, kept{}
	}
	return from, k
}

// All is the whole list, without the texts.
func All() List { return List{Ours: parts("ours"), Chromium: parts("chromium")} }

func parts(name string) []Part {
	_, k := open(name)
	out := make([]Part, len(k.Parts))
	for i, p := range k.Parts {
		out[i] = Part{ID: name + "/" + strconv.Itoa(i), Name: p.Name, Version: p.Version, URL: p.URL}
	}
	return out
}

// Text is the licence of the part with this id, "" when there is none.
func Text(id string) string {
	name, at, _ := strings.Cut(id, "/")
	from, k := open(name)
	i, err := strconv.Atoi(at)
	if err != nil || i < 0 || i >= len(k.Parts) {
		return ""
	}
	b, _ := fs.ReadFile(from, "texts/"+k.Parts[i].Text)
	return string(b)
}

// Home is the home page of the part with this id; for "ours" alone the app's own source code,
// and for "chromium" the source of the Chromium it is built on. "" when there is none.
func Home(id string) string {
	name, at, one := strings.Cut(id, "/")
	_, k := open(name)
	if !one {
		switch {
		case name == "ours":
			return source
		case k.Chromium != "":
			return chromiumSource + k.Chromium
		}
		return ""
	}
	i, err := strconv.Atoi(at)
	if err != nil || i < 0 || i >= len(k.Parts) {
		return ""
	}
	return k.Parts[i].URL
}
