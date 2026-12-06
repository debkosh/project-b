//go:build !pbtranslate

package main

import "projectb/translate"

// translateLibrary is Go's stand-in in a build without libpbtranslate, as go test's is: the
// app is always built with the pbtranslate tag (engine/build_go.py).
func translateLibrary() translate.Library { return translate.Fake{} }
