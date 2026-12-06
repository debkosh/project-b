// Package page is the translate script, which a carrier runs in each frame of a web page,
// in a world of its own (translate.js; docs/translate.md, "What the page script does").
package page

import _ "embed"

//go:embed translate.js
var Script string
