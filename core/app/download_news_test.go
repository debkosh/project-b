package app

import (
	"fmt"
	"testing"

	"projectb/downloads"
)

func TestDownloadNews(t *testing.T) {
	old := downloads.Item{ID: 1, Name: "old.zip", State: "done"}
	n := newDownloadNews([]downloads.Item{old})
	said := func(list []downloads.Item, offer bool) []string {
		var out []string
		for _, m := range n.changed(list, offer) {
			w := wordsOf(m)
			if ask, _ := m["ask"].(string); ask != "" {
				w += " / " + ask
			}
			out = append(out, m["state"].(string)+": "+w)
		}
		return out
	}
	big := downloads.Item{ID: 2, Name: "big.bin", State: "progress"}
	// The first start offers notifications, with Allow only; one already there is not told.
	got := said([]downloads.Item{big, old}, true)
	if len(got) != 1 || got[0] != "progress: Downloading big.bin / Show progress in notifications?" {
		t.Fatalf("a first start said %q", got)
	}
	if got := said([]downloads.Item{big, old}, true); len(got) != 0 {
		t.Fatalf("nothing new said %q", got)
	}
	small := downloads.Item{ID: 3, Name: "small.bin", State: "progress"}
	news := n.changed([]downloads.Item{small, big, old}, false)
	if len(news) != 1 || wordsOf(news[0]) != "small.bin" {
		t.Fatalf("a start once offered said %v", news)
	}
	// A running one is its name alone, with Pause and Cancel only: Retry is for one that failed.
	if got := fmt.Sprint(news[0]["actions"]); got != "[{pause Pause} {cancel Cancel}]" {
		t.Fatalf("a running download's bar has %s", got)
	}
	paused := downloads.Item{ID: 5, Name: "paused.bin", State: "progress", Paused: true}
	if news := n.changed([]downloads.Item{paused, small, big, old}, false); len(news) != 1 || fmt.Sprint(news[0]["actions"]) != "[{resume Resume} {cancel Cancel}]" {
		t.Fatalf("a paused download's bar has %v", news)
	}
	big.State, small.State, small.Reason = "done", "failed", "server"
	got = said([]downloads.Item{small, big, old}, false)
	if len(got) != 2 || got[0] != "done: big.bin downloaded" || got[1] != "failed: Couldn't download small.bin: the server refused it" {
		t.Fatalf("an end and a failure, oldest first, said %q", got)
	}
	// A stream that can't be saved says why as any failure does, and one that trying again
	// can't help has no Retry.
	film := downloads.Item{ID: 9, Name: "film.mp4", State: "progress", Stream: "hls"}
	said([]downloads.Item{film, small, big, old}, false)
	film.State, film.Reason = "failed", "live"
	if got := said([]downloads.Item{film, small, big, old}, false); len(got) != 1 || got[0] != "failed: Couldn't download film.mp4: live videos can't be saved yet" {
		t.Fatalf("a live stream said %q", got)
	}
	film.State = "progress"
	said([]downloads.Item{film, small, big, old}, false)
	film.State, film.Reason, film.NoRetry = "failed", "protected", true
	news = n.changed([]downloads.Item{film, small, big, old}, false)
	if len(news) != 1 || wordsOf(news[0]) != "Couldn't download film.mp4: this video is protected" || fmt.Sprint(news[0]["actions"]) != "[]" {
		t.Fatalf("a protected stream said %v", news)
	}
	// One whose link expired, its server answering 403 or 410, says to reload the page, and
	// has no Retry: the same address can't work again.
	film.State = "progress"
	said([]downloads.Item{film, small, big, old}, false)
	film.State, film.Reason, film.NoRetry = "failed", "expired", true
	news = n.changed([]downloads.Item{film, small, big, old}, false)
	if len(news) != 1 || wordsOf(news[0]) != "Couldn't download film.mp4: link expired, reload the page" || fmt.Sprint(news[0]["actions"]) != "[]" {
		t.Fatalf("an expired stream said %v", news)
	}
	report := downloads.Item{ID: 4, Name: "crash.log", From: "Crash report", State: "done"}
	if got := said([]downloads.Item{report, small, big, old}, false); len(got) != 1 || got[0] != "done: Crash report saved to Downloads" {
		t.Fatalf("a file the app kept said %q", got)
	}
	small.State = "progress"
	said([]downloads.Item{report, small, big, old}, false)
	small.State = "cancelled"
	if got := said([]downloads.Item{report, small, big, old}, false); len(got) != 1 || got[0] != "gone: " {
		t.Fatalf("a cancel said %q", got)
	}
}

// One whose network went says what it waits for, with Resume and Cancel, and its going on
// again says its name, both quiet: they change a bar that shows it and bring none up, nor the
// offer of notifications. A failure after waiting is news as any is.
func TestAWaitingDownloadsNewsIsQuiet(t *testing.T) {
	film := downloads.Item{ID: 1, Name: "film.mp4", State: "progress"}
	n := newDownloadNews(nil)
	one := func(offer bool) map[string]any {
		t.Helper()
		news := n.changed([]downloads.Item{film}, offer)
		if len(news) != 1 {
			t.Fatalf("%+v said %v", film, news)
		}
		return news[0]
	}
	if m := one(false); m["quiet"] != nil {
		t.Fatalf("a start is quiet: %v", m)
	}
	for waits, words := range map[string]string{"wifi": "Waiting for Wi-Fi: film.mp4", "network": "Waiting for network: film.mp4"} {
		film.WaitsFor = waits
		if m := one(true); wordsOf(m) != words || m["quiet"] != true || fmt.Sprint(m["actions"]) != "[{resume Resume} {cancel Cancel}]" {
			t.Fatalf("waiting for %s said %v", waits, m)
		}
		film.WaitsFor = ""
		if m := one(true); wordsOf(m) != "film.mp4" || m["quiet"] != true || m["ask"] != nil {
			t.Fatalf("going on said %v", m)
		}
	}
	film.WaitsFor = "wifi"
	one(false)
	film.State, film.WaitsFor, film.Reason = "failed", "", "connection"
	if m := one(false); m["quiet"] != nil || wordsOf(m) != "Couldn't download film.mp4: the connection stopped" {
		t.Fatalf("failing after waiting said %v", m)
	}
}

func wordsOf(m map[string]any) string {
	w, _ := m["words"].(string)
	return w
}

// The same dangerous file asked for again is refused in the row it had, and said again.
func TestAFileStoppedAgainIsSaidAgain(t *testing.T) {
	d := downloads.Item{ID: 1, Name: "a.zip", State: "failed", Stopped: "harm.test may harm your device", Started: 100}
	n := newDownloadNews([]downloads.Item{d})
	if got := n.changed([]downloads.Item{d}, false); len(got) != 0 {
		t.Fatalf("told with nothing new: %v", got)
	}
	d.Started = 105
	got := n.changed([]downloads.Item{d}, false)
	if len(got) != 1 || got[0]["words"] != "Download stopped: dangerous site" || got[0]["state"] != "failed" {
		t.Fatalf("stopped again: %v", got)
	}
	if got := n.changed([]downloads.Item{d}, false); len(got) != 0 {
		t.Fatalf("told twice: %v", got)
	}
}
