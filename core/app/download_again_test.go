package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"projectb/downloads"
)

// list is the downloads list now, read on the main thread.
func (r *rig) list() []downloads.Item {
	var l []downloads.Item
	r.main(func() { l = r.a.Downloads.List() })
	return l
}

// againPrompt is the held download's prompt in the last permissionPrompts message that has
// one for the tab, as the shells get it.
func (r *rig) againPrompt(tab float64) map[string]any {
	r.t.Helper()
	var p map[string]any
	r.waitFor(func(m map[string]any) bool {
		if m["t"] != "permissionPrompts" {
			return false
		}
		list, _ := m["permissionPrompts"].([]any)
		for _, x := range list {
			if x, _ := x.(map[string]any); x != nil && x["tab"] == tab && x["again"] != nil {
				p = x
				return true
			}
		}
		return false
	})
	return p
}

// noPrompts waits for a permissionPrompts message with none.
func (r *rig) noPrompts() {
	r.t.Helper()
	r.waitFor(func(m map[string]any) bool {
		list, ok := m["permissionPrompts"].([]any)
		return m["t"] == "permissionPrompts" && ok && len(list) == 0
	})
}

// A page's download of a file the list has, done and still there, waits while the tab's
// prompt asks: Open opens that file and saves nothing again, Download again saves a
// numbered copy, as before (docs/daily-driver.md, "Downloaded already").
func TestADownloadedFileIsAskedAboutBeforeASecondCopy(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })

	// The same address, another fragment: asked, and nothing is saved meanwhile.
	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf#page=2")
	p := r.againPrompt(1)
	again := p["again"].(map[string]any)
	if again["name"] != "report.pdf" || again["running"] != false || fmt.Sprint(p["kinds"]) != "[download-again]" {
		t.Fatalf("prompt = %v", p)
	}
	r.shell(fmt.Sprintf(`{"t":"downloadAgain","id":%v,"choice":"open"}`, p["id"]))
	r.noPrompts()
	r.e.Settle()
	if got := r.list(); len(got) != 1 {
		t.Fatalf("Open should save nothing again: %v", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "report (1).pdf")); err == nil {
		t.Fatal("Open should save no copy")
	}

	// Download again saves the copy, numbered.
	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	p = r.againPrompt(1)
	r.shell(fmt.Sprintf(`{"t":"downloadAgain","id":%v,"choice":"again"}`, p["id"]))
	list := r.downloads(func(l []any) bool { return len(l) == 2 && first(l)["state"] == "done" })
	if first(list)["name"] != "report (1).pdf" {
		t.Fatalf("Download again should save a numbered copy: %v", first(list))
	}

	// Dismissed, as by Escape, nothing is saved.
	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	p = r.againPrompt(1)
	r.shell(fmt.Sprintf(`{"t":"downloadAgain","id":%v,"choice":"dismiss"}`, p["id"]))
	r.noPrompts()
	r.e.Settle()
	if got := r.list(); len(got) != 2 {
		t.Fatalf("Dismiss should save nothing: %v", got)
	}
}

// A file deleted since, or one the list doesn't have, downloads with no question.
func TestADeletedFileDownloadsAgainWithNoQuestion(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	if err := os.Remove(filepath.Join(dir, "report.pdf")); err != nil {
		t.Fatal(err)
	}
	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	r.downloads(func(l []any) bool { return len(l) == 2 && first(l)["state"] == "done" })
}

// A tab closing with its question open drops the held download.
func TestAHeldDownloadGoesWithItsTab(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	r.againPrompt(1)
	r.e.Fire(1, 0, "key", "closeTab")
	r.noPrompts()
	r.e.Settle()
	if got := r.list(); len(got) != 1 {
		t.Fatalf("the held download should go with its tab: %v", got)
	}
}
