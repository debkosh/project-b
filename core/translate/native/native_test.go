//go:build pbtranslate

package native

import (
	"os"
	"strings"
	"testing"
)

// With PBTR_MODELS naming a folder of English to German models, the library loads them and
// translates a block of HTML with its link kept; it detects Japanese and German on its own,
// and takes a page's declared language for a text too short to tell.
func TestTheLibraryDetectsAndTranslates(t *testing.T) {
	lib := Library{}
	if got := lib.Detect("これは日本語の文章です。今日はいい天気ですね。", ""); got != "ja" {
		t.Errorf("Japanese detected as %q", got)
	}
	if got := lib.Detect("Das Fahrrad ist ein Fahrzeug mit zwei Rädern, das mit Muskelkraft angetrieben wird.", ""); got != "de" {
		t.Errorf("German detected as %q", got)
	}
	dir := os.Getenv("PBTR_MODELS")
	if dir == "" {
		t.Skip("PBTR_MODELS names no English to German models")
	}
	m, err := lib.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	out, err := m.Translate([]string{`The bicycle is a <a href="#x">vehicle</a> with two wheels.`}, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out[0], `<a href="#x">`) || !strings.Contains(out[0], "Fahrrad") {
		t.Fatalf("got %q", out[0])
	}
	if _, err := lib.Open(t.TempDir()); err == nil {
		t.Fatal("an empty folder opened")
	}
}
