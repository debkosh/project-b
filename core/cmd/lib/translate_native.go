//go:build pbtranslate

package main

import (
	"projectb/translate"
	pbtranslate "projectb/translate/native"
)

// translateLibrary is libpbtranslate, which engine/build_go.py builds beside libcore and asks
// for with the pbtranslate build tag.
func translateLibrary() translate.Library { return pbtranslate.Library{} }
