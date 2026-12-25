package app_test

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"projectb/engine"
	"projectb/tabs"
	"slices"
	"strings"
	"testing"

	"projectb/app"
	"projectb/profiles"
	"projectb/update"
)

// downloads is the list in the last downloads message that matches.
func (r *rig) downloads(match func(list []any) bool) []any {
	r.t.Helper()
	m := r.waitFor(func(m map[string]any) bool {
		list, ok := m["downloads"].([]any)
		return m["t"] == "downloads" && ok && match(list)
	})
	return m["downloads"].([]any)
}

func first(list []any) map[string]any { return list[0].(map[string]any) }

func startDownloading(t *testing.T, profile, dir string, blocked ...string) *rig {
	return startWith(t, app.Config{ProfileDir: profile, Profiles: profiles.New(t.TempDir()), DownloadsDir: dir, BlockedHosts: blocked,
		Update: update.Config{StateDir: filepath.Join(profile, "updates")}})
}

// On a phone, the finished downloads' notifications shown as one open the Downloads page.
func TestTheDownloadsNotificationsTappedAsOneOpenTheDownloadsPage(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.main(func() { r.a.DownloadNotificationCommand(0, engine.DownloadList) })
	r.waitForTab(func(t map[string]any) bool { return t["page"] == "downloads" })
}

func TestADownloadGoesToTheFolderAndIsListed(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	list := r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	d := first(list)
	if d["name"] != "report.pdf" || d["path"] != filepath.Join(dir, "report.pdf") || d["received"] != float64(1000) {
		t.Fatalf("download = %v", d)
	}
	if _, err := os.Stat(filepath.Join(dir, "report.pdf")); err != nil {
		t.Fatalf("the file should be there: %v", err)
	}

	// The same name again is numbered.
	r.e.Fire(1, 0, "download", "https://a.test/other/report.pdf")
	list = r.downloads(func(l []any) bool { return len(l) == 2 && first(l)["state"] == "done" })
	if first(list)["name"] != "report (1).pdf" {
		t.Fatalf("the second should be numbered: %v", first(list))
	}

	// Open hands a PDF, which the engine can't show, to the OS's app for it, in no tab here,
	// and reveal asks the OS; remove leaves the file.
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, first(list)["id"]))
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"reveal"}`, first(list)["id"]))
	r.e.Settle()
	pdf := (&url.URL{Scheme: "file", Path: filepath.Join(dir, "report (1).pdf")}).String()
	if want := []string{filepath.Join(dir, "report (1).pdf")}; !slices.Equal(r.sys.Opened(), want) || slices.Contains(r.urls(), pdf) || !slices.Equal(r.sys.Shown(), want) {
		t.Fatalf("opened %v, tabs %v, shown %v", r.sys.Opened(), r.urls(), r.sys.Shown())
	}
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"remove"}`, first(list)["id"]))
	r.downloads(func(l []any) bool { return len(l) == 1 })
	if _, err := os.Stat(filepath.Join(dir, "report (1).pdf")); err != nil {
		t.Fatalf("removing it from the list keeps the file: %v", err)
	}
}

// On a phone a finished download's file goes to the shared Downloads, leaving its path
// empty: the same name again still gets a path of its own, as each download's copy there is
// found by its path (docs/fragility.md, "Delete on the older of two same-named downloads").
func TestTheSameNameAfterItsFileMovedGetsItsOwnPath(t *testing.T) {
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
	list := r.downloads(func(l []any) bool { return len(l) == 2 && first(l)["state"] == "done" })
	if first(list)["path"] != filepath.Join(dir, "report (1).pdf") {
		t.Fatalf("the second has %v, not a path of its own", first(list)["path"])
	}
}

func TestTheListOutlivesARestart(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/a.zip")
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	r.stop()

	r = startDownloading(t, profile, dir)
	defer r.stop()
	snap := r.waitFor(func(m map[string]any) bool { return m["t"] == "snapshot" })
	list, _ := snap["downloads"].([]any)
	if len(list) != 1 || first(list)["name"] != "a.zip" {
		t.Fatalf("snapshot downloads = %v", snap["downloads"])
	}
	r.shell(`{"t":"clearDownloads"}`)
	r.downloads(func(l []any) bool { return len(l) == 0 })
}

func TestARunningDownloadCanBeCancelled(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/big.iso")
	list := r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "progress" })
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"cancel"}`, first(list)["id"]))
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "cancelled" })
}

func TestABlockedAddressDownloadsNothing(t *testing.T) {
	dir := t.TempDir()
	r := startDownloading(t, t.TempDir(), dir, "blocked.test")
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://blocked.test/x.exe")
	r.e.Fire(1, 0, "download", "https://a.test/ok.txt")
	list := r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	if first(list)["name"] != "ok.txt" {
		t.Fatalf("only the allowed one should be listed: %v", list)
	}
}

func TestSaveLinkAsDownloadsThroughThePanel(t *testing.T) {
	dir := t.TempDir()
	r := startDownloading(t, t.TempDir(), dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.choose(r.rightClick(`{"link":"https://a.test/notes.txt"}`), "link.saveAs")
	list := r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	if first(list)["path"] != filepath.Join(dir, "notes.txt") {
		t.Fatalf("download = %v", first(list))
	}
}

// Ask where to save, Settings' switch: every download asks for the Save panel, starting at
// the folder's, not only Save Link As's.
func TestAskWhereToSaveSendsEveryDownloadThroughThePanel(t *testing.T) {
	dir := t.TempDir()
	r := startDownloading(t, t.TempDir(), dir)
	defer r.stop()
	target := func() (got engine.DownloadTarget) {
		r.main(func() {
			got = r.a.DownloadTarget(engine.DownloadRequest{ID: 1, URL: "https://a.test/x.txt", Name: "x.txt"})
		})
		return got
	}
	if got := target(); got.Prompt {
		t.Fatalf("with it off: %+v", got)
	}
	got, _ := r.openSettings()
	r.settings(`{"t":"setPref","name":"askWhereToSave","value":"true"}`)
	r.waitOn(got, func(m map[string]any) bool {
		return m["t"] == "prefs" && m["prefs"].(map[string]any)["askWhereToSave"] == true
	})
	if got := target(); !got.Prompt || got.Path != filepath.Join(dir, "x.txt") {
		t.Fatalf("with it on: %+v", got)
	}
}

func TestEachDownloadChangeIsShownBySystem(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	list := r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	r.e.Settle()
	notices := r.e.Notices()
	if len(notices) == 0 {
		t.Fatal("the system was shown nothing of the download")
	}
	if last := notices[len(notices)-1]; last.State != engine.DownloadDone || last.Path != first(list)["path"] {
		t.Fatalf("the last shown = %+v, want it done at %v", last, first(list)["path"])
	}
}

// A download that failed, as one whose connection died across the Mac's sleep, can be
// retried, from where it got to, in its own row, and its address copied.
func TestAFailedDownloadCanBeRetriedAndItsLinkCopied(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/big.iso")
	list := r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "progress" })
	id := first(list)["id"]
	r.e.Fire(1, 0, "downloadsFail", "")
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "failed" })

	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"copyLink"}`, id))
	r.e.Settle()
	if got := r.e.Clipboard(); got != "https://a.test/big.iso" {
		t.Fatalf("clipboard = %q", got)
	}
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"retry"}`, id))
	list = r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	if first(list)["id"] != id || first(list)["name"] != "big.iso" {
		t.Fatalf("the retry should finish in the same row: %v", list)
	}
}

// A failed download's Report opens the Report tab with its report: the download, why it
// failed, and the timeline's end, where a fetch that failed says why; a phone sends no other
// (docs/crash-and-error-reports.md).
func TestAFailedDownloadsReportOpensTheReportTab(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/page")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/big.iso")
	list := r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "progress" })
	id := first(list)["id"]
	r.e.Fire(1, 0, "downloadsFail", "")
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "failed" })

	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"report"}`, id))
	var report engine.TabID
	waitUntil(t, "the Report tab", func() bool {
		r.e.Post(func() { report = r.a.Tabs.PageIn(1, "report") })
		r.e.Settle()
		return report != 0
	})
	got, stop := r.e.PageFeed(report).Subscribe()
	defer stop()
	r.e.Post(func() { r.a.PageMessage(report, "report", []byte(`{"t":"ready"}`)) })
	m := r.waitOn(got, func(m map[string]any) bool { return m["t"] == "report" })
	if m["title"] != "Report: Couldn't download big.iso" {
		t.Errorf("title %v", m["title"])
	}
	text := m["text"].(string)
	for _, want := range []string{"report of a failed download", "Name: big.iso", "Address: https://a.test/big.iso", "Kind: a file", "Failed: ", "== This run's timeline, its end"} {
		if !strings.Contains(text, want) {
			t.Errorf("the report lacks %q:\n%s", want, text)
		}
	}
}

// One cancelled, or failed in an earlier run, starts over as a new download of its address,
// in the same row and under the same name.
func TestACancelledDownloadStartsOverOnRetry(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/big.iso")
	list := r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "progress" })
	id := first(list)["id"]
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"cancel"}`, id))
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "cancelled" })
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"retry"}`, id))
	list = r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	if first(list)["id"] != id || first(list)["name"] != "big.iso" {
		t.Fatalf("the retry should finish in the same row, by its name: %v", list)
	}
}

// A download that is a stream's playlist is dropped from the engine once it is read, but
// never from inside the engine's news of it: the engine is telling the download's observers
// then, and taking the download away under them crashed the app (2026-11-27). No command
// the app gives a download comes from inside its news.
func TestNoDownloadCommandComesFromInsideADownloadsNews(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	// The mock engine's file is no playlist: the row fails, the playlist read and dropped.
	r.e.Fire(1, 0, "download", "https://a.test/watch/film.m3u8")
	d := first(r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "failed" }))
	if d["name"] != "film.mp4" || d["reason"] != "format" || d["noRetry"] != true {
		t.Fatalf("the stream's row: %v", d)
	}
	// And the everyday ones: cancelled, tried again, removed while it runs.
	r.e.Fire(1, 0, "download", "https://a.test/big.iso")
	id := first(r.downloads(func(l []any) bool { return len(l) == 2 && first(l)["state"] == "progress" }))["id"]
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"cancel"}`, id))
	r.downloads(func(l []any) bool { return first(l)["state"] == "cancelled" })
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"retry"}`, id))
	r.downloads(func(l []any) bool { return first(l)["state"] == "progress" })
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"remove"}`, id))
	r.downloads(func(l []any) bool { return len(l) == 1 })
	r.e.Settle()
	if got := r.e.ReentrantDownloadCommands(); len(got) != 0 {
		t.Fatalf("commands given from inside a download's news: %v", got)
	}
}

// Retry starts one over from the page it came from, as the first time: a site may serve its
// files only to its own pages, and the engine has forgotten a cancelled one.
func TestARetryComesFromThePageTheDownloadCameFrom(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/video")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://files.b.test/v.mp4")
	list := r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "progress" })
	id := first(list)["id"]
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"cancel"}`, id))
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "cancelled" })
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"retry"}`, id))
	r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	started := r.e.Started()
	if len(started) != 2 || started[1].URL != "https://files.b.test/v.mp4" || started[1].Referrer != "https://a.test/video" {
		t.Fatalf("the retry should come from the page the download came from: %+v", started)
	}
}

// A download a tab of the window in front begins tells that window's shell, after the list
// that has it, so it can show the download begin; one begun in a window behind tells none.
func TestADownloadBegunInTheWindowInFrontIsAnnounced(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	r.e.Fire(1, 0, "download", "https://a.test/files/report.pdf")
	listed := false
	m := r.waitFor(func(m map[string]any) bool {
		if l, ok := m["downloads"].([]any); ok && m["t"] == "downloads" && len(l) == 1 {
			listed = true
		}
		return m["t"] == "downloadStarted"
	})
	if !listed || m["id"] != float64(1) {
		t.Fatalf("downloadStarted = %v, after the list: %v", m, listed)
	}

	second := r.openSecondWindow()
	r.e.Fire(1, 0, "download", "https://a.test/files/other.pdf")
	r.waitFor(func(m map[string]any) bool {
		if m["t"] == "downloadStarted" {
			t.Fatalf("window 1, behind, heard %v", m)
		}
		l, ok := m["downloads"].([]any)
		return m["t"] == "downloads" && ok && len(l) == 2 && first(l)["state"] == "done"
	})
	for {
		select {
		case b := <-second:
			if strings.Contains(string(b), `"downloadStarted"`) {
				t.Fatalf("window 2 heard %s", b)
			}
			continue
		default:
		}
		break
	}
}

// The Report page's Save report keeps a crash report as a finished download: copied into the
// folder, listed as the app's own with no address, shown by the system as a finished
// download, handed on to be published, and told to the window as a download that began
// there.
func TestASavedReportIsAFinishedDownload(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)

	r.shell(`{"t":"crashDetails"}`)
	var report engine.TabID
	waitUntil(t, "the Report tab", func() bool {
		r.e.Post(func() { report = r.a.Tabs.PageIn(1, "report") })
		r.e.Settle()
		return report != 0
	})
	r.e.Post(func() { r.a.PageMessage(report, "report", []byte(`{"t":"save"}`)) })
	list := r.downloads(func(l []any) bool { return len(l) == 1 })
	d := first(list)
	name, _ := d["name"].(string)
	if !strings.HasPrefix(name, "project-b-report-") || d["path"] != filepath.Join(dir, name) || d["state"] != "done" ||
		d["url"] != "" || d["from"] != "Crash report" {
		t.Fatalf("download = %v", d)
	}
	if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !strings.Contains(string(b), "Project B crash report") {
		t.Fatalf("the report should be in the folder: %v", err)
	}
	r.waitFor(func(m map[string]any) bool { return m["t"] == "downloadStarted" && m["id"] == d["id"] })
	r.e.Settle()
	if r.e.Published() != d["path"] {
		t.Fatalf("published %q, want %v", r.e.Published(), d["path"])
	}
	if n := r.e.Notices(); len(n) != 1 || n[0].State != engine.DownloadDone || n[0].Path != d["path"] {
		t.Fatalf("the system was shown %+v", n)
	}

	// It has no address to copy or retry.
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"copyLink"}`, d["id"]))
	r.e.Settle()
	if got := r.e.Clipboard(); got != "" {
		t.Fatalf("clipboard = %q", got)
	}
}

// A running download has no Retry: one asked for does nothing, as any action that doesn't
// fit a row's state. Cancelled, its Retry starts it over in the same row.
func TestARunningDownloadIgnoresRetry(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/big.iso")
	r.e.Fire(1, 0, "downloadsStall", "")
	list := r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "progress" })
	id := first(list)["id"]
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"retry"}`, id))
	r.e.Settle()
	if n := len(r.e.Started()); n != 1 {
		t.Fatalf("a retry of a running download started %d downloads, want the one", n)
	}
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"cancel"}`, id))
	list = r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "cancelled" })
	if first(list)["id"] != id {
		t.Fatalf("Retry should have left the running row as it was, then Cancel ended it: %v", list)
	}
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"retry"}`, id))
	list = r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" })
	if first(list)["id"] != id || first(list)["name"] != "big.iso" {
		t.Fatalf("the retry should finish in the same row: %v", list)
	}
}

// Open takes what the engine shows itself, a page, to a tab of the app's own, and anything
// else, a zip, to the OS's app for it (oskit/open).
func TestOpenShowsAPageHereAndHandsAZipToTheOS(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.e.Fire(1, 0, "download", "https://a.test/files/notes.html")
	page := first(r.downloads(func(l []any) bool { return len(l) == 1 && first(l)["state"] == "done" }))
	r.e.Fire(1, 0, "download", "https://a.test/files/photos.zip")
	zip := first(r.downloads(func(l []any) bool { return len(l) == 2 && first(l)["state"] == "done" }))

	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, page["id"]))
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"open"}`, zip["id"]))
	r.e.Settle()
	html := (&url.URL{Scheme: "file", Path: filepath.Join(dir, "notes.html")}).String()
	if !slices.Contains(r.urls(), html) {
		t.Fatalf("the page didn't open in a tab: %v", r.urls())
	}
	if want := []string{filepath.Join(dir, "photos.zip")}; !slices.Equal(r.sys.Opened(), want) {
		t.Fatalf("the OS opened %v; want only the zip", r.sys.Opened())
	}
}

// A download whose name says nothing is named after better text (docs/daily-driver.md,
// "Naming downloads"): the title its link carries, else its page's title; its ending stays
// its own, and its row keeps the name its server gave it. Settings' Name downloads chooses
// the way, and a site's own setting goes before it.
func TestADownloadWithARandomNameIsNamedAfterItsPage(t *testing.T) {
	profile, dir := t.TempDir(), t.TempDir()
	r := startDownloading(t, profile, dir)
	defer func() { r.stop() }()
	r.visit("https://films.test/watch/big-buck-bunny")
	r.show(1)
	r.e.Fire(1, 0, "title", "Big Buck Bunny - Films")
	n := 0
	get := func(address string) map[string]any {
		t.Helper()
		n++
		r.e.Fire(1, 0, "download", address)
		return first(r.downloads(func(l []any) bool { return len(l) == n && first(l)["state"] == "done" }))
	}
	// A name that says something stays, with nothing kept beside it.
	if d := get("https://cdn.test/files/holiday-in-goa.zip"); d["name"] != "holiday-in-goa.zip" || d["original"] != nil {
		t.Fatalf("a name that says something: %v", d)
	}
	// A random one is named after the page's title, its own ending kept.
	if d := get("https://cdn.test/files/9f86d081884c7d65.zip"); d["name"] != "Big Buck Bunny - Films.zip" || d["original"] != "9f86d081884c7d65.zip" || d["path"] != filepath.Join(dir, "Big Buck Bunny - Films.zip") {
		t.Fatalf("a random name: %v", d)
	}
	// The same again is numbered, as any name taken is.
	if d := get("https://cdn.test/files/1697040000.zip"); d["name"] != "Big Buck Bunny - Films (1).zip" || d["original"] != "1697040000.zip" {
		t.Fatalf("the same title again: %v", d)
	}
	// The title its link carries goes first, and only its name is taken from it.
	if d := get("https://cdn.test/files/video.bin#pb-download=" + url.PathEscape("Trailer: one/two.exe")); d["name"] != "Trailer one two.exe.bin" || d["original"] != "video.bin" {
		t.Fatalf("a title in the link: %v", d)
	}
	// The plain link still downloads, and is named by the page.
	if d := get("https://cdn.test/files/master.bin#pb-download"); d["name"] != "Big Buck Bunny - Films.bin" {
		t.Fatalf("a plain #pb-download: %v", d)
	}

	// Cancelled and tried again, it starts over under the name it had, not its server's.
	r.e.Fire(1, 0, "download", "https://cdn.test/files/0f3a9c2e7b1d4f68.iso")
	n++
	running := first(r.downloads(func(l []any) bool { return len(l) == n && first(l)["state"] == "progress" }))
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"cancel"}`, running["id"]))
	r.downloads(func(l []any) bool { return first(l)["state"] == "cancelled" })
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"retry"}`, running["id"]))
	if d := first(r.downloads(func(l []any) bool { return len(l) == n && first(l)["state"] == "done" })); d["id"] != running["id"] || d["name"] != "Big Buck Bunny - Films.iso" || d["original"] != "0f3a9c2e7b1d4f68.iso" {
		t.Fatalf("tried again: %v", d)
	}

	// Settings: File's own name never renames; Title and file name always does.
	r.settings(`{"t":"setPref","name":"nameDownloads","value":"file"}`)
	if d := get("https://cdn.test/files/a1b2c3d4e5f6.zip"); d["name"] != "a1b2c3d4e5f6.zip" || d["original"] != nil {
		t.Fatalf("File's own name: %v", d)
	}
	r.settings(`{"t":"setPref","name":"nameDownloads","value":"title"}`)
	if d := get("https://cdn.test/files/notes.txt"); d["name"] != "Big Buck Bunny - Films – notes.txt" || d["original"] != "notes.txt" {
		t.Fatalf("Title and file name: %v", d)
	}
	r.settings(`{"t":"setPref","name":"nameDownloads","value":"sometimes"}`)
	if got := r.a.Prefs.All().NameDownloads; got != "title" {
		t.Fatalf("a way that isn't one was kept: %q", got)
	}
	// The site's own setting goes before Settings', for that site alone.
	r.settings(`{"t":"setSiteSetting","origin":"https://films.test","kind":"download-names","value":"file"}`)
	if d := get("https://cdn.test/files/0001.zip"); d["name"] != "0001.zip" || d["original"] != nil {
		t.Fatalf("the site's own File's own name: %v", d)
	}
	r.settings(`{"t":"setSiteSetting","origin":"https://films.test","kind":"download-names","value":"auto"}`)
	if d := get("https://cdn.test/files/0002.zip"); d["name"] != "Big Buck Bunny - Films (2).zip" {
		t.Fatalf("the site's own Automatic: %v", d)
	}
	r.settings(`{"t":"setSiteSetting","origin":"https://films.test","kind":"download-names","value":"default"}`)
	if d := get("https://cdn.test/files/0003.zip"); d["name"] != "Big Buck Bunny - Films – 0003.zip" {
		t.Fatalf("back to Settings' way: %v", d)
	}
	// Kept: the row's original name outlives a restart.
	r.stop()
	r = startDownloading(t, profile, dir)
	again := r
	var kept string
	for _, d := range again.a.Downloads.List() {
		if d.Name == "Big Buck Bunny - Films.zip" {
			kept = d.Original
		}
	}
	if kept != "9f86d081884c7d65.zip" || again.a.Prefs.All().NameDownloads != "title" {
		t.Fatalf("kept %q, %q", kept, again.a.Prefs.All().NameDownloads)
	}
}

// A download whose connection dropped is resumed by the engine itself, which asks again
// where it goes: it goes on into its own file, under its own name, with no question. It was
// taken for a new download of a file already downloading: the person was asked "already
// downloading", any answer cancelled it, and one let through went to "name (1)".
func TestAResumedDownloadKeepsItsFileAndIsNotAskedAbout(t *testing.T) {
	dir := t.TempDir()
	r := startDownloading(t, t.TempDir(), dir)
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	req := engine.DownloadRequest{ID: 7, Tab: 1, URL: "https://a.test/film.mp4", Name: "film.mp4"}
	var first, again engine.DownloadTarget
	r.main(func() {
		first = r.a.DownloadTarget(req)
		r.a.DownloadUpdated(engine.Download{ID: 7, Path: first.Path, URL: req.URL, State: engine.DownloadProgress, Received: 100, Total: 1000})
		again = r.a.DownloadTarget(req)
	})
	if first.Path != filepath.Join(dir, "film.mp4") {
		t.Fatalf("its first target: %+v", first)
	}
	if again.Hold || again.Prompt || again.Path != first.Path {
		t.Fatalf("resumed, its target = %+v; want %s again, with no question", again, first.Path)
	}
}

// A seventh download from one site waits in the list, queued, with no connection, and
// starts once one of the six ends, from its page; another site's goes at once. A Retry on a
// full site queues too, behind the ones queued before it, and Start now starts it whatever
// its site has running. The engine gave a seventh nothing until one of six connections
// freed, and its row and a Retry's said nothing all that while.
func TestASeventhDownloadFromOneSiteIsQueuedUntilOneEnds(t *testing.T) {
	dir := t.TempDir()
	r := startDownloading(t, t.TempDir(), dir)
	defer r.stop()
	r.visit("https://a.test/page")
	r.show(1)
	run := func(id engine.DownloadID, u string) engine.DownloadTarget {
		var got engine.DownloadTarget
		r.main(func() {
			req := engine.DownloadRequest{ID: id, Tab: 1, URL: u, Name: path.Base(u)}
			if got = r.a.DownloadTarget(req); got.Path != "" {
				r.a.DownloadUpdated(engine.Download{ID: id, Path: got.Path, URL: u, State: engine.DownloadProgress, Received: 1, Total: 1000})
			}
		})
		return got
	}
	fail := func(id engine.DownloadID, u string) {
		r.main(func() {
			r.a.DownloadUpdated(engine.Download{ID: id, Path: filepath.Join(dir, path.Base(u)), URL: u, State: engine.DownloadFailed, Reason: "connection", Received: 1, Total: 1000})
		})
		r.e.Settle()
	}
	row := func(u string) func([]any) map[string]any {
		return func(l []any) map[string]any {
			for _, d := range l {
				if d := d.(map[string]any); d["url"] == u {
					return d
				}
			}
			return nil
		}
	}
	started := func(u string) (engine.Download, bool) {
		for _, d := range r.e.Started() {
			if d.URL == u {
				return d, true
			}
		}
		return engine.Download{}, false
	}
	for i := 1; i <= 6; i++ {
		if got := run(engine.DownloadID(i), fmt.Sprintf("https://a.test/f%d.bin", i)); got.Path == "" {
			t.Fatalf("download %d of a.test: %+v; want it to go", i, got)
		}
	}
	// One of them fails, and another takes its place: six run.
	fail(6, "https://a.test/f6.bin")
	if got := run(9, "https://a.test/f9.bin"); got.Path == "" {
		t.Fatalf("a sixth again: %+v; want it to go", got)
	}
	if got := run(7, "https://a.test/f7.bin"); got.Path != "" || got.Hold {
		t.Fatalf("a seventh from a.test: %+v; want the engine told no", got)
	}
	if got := run(8, "https://b.test/g.bin"); got.Path == "" {
		t.Fatalf("one from b.test meanwhile: %+v; want it to go", got)
	}
	seventh := row("https://a.test/f7.bin")
	list := r.downloads(func(l []any) bool { d := seventh(l); return d != nil && d["queued"] == true })
	if d := seventh(list); d["state"] != "progress" || d["name"] != "f7.bin" {
		t.Fatalf("its row: %v; want f7.bin, queued", d)
	}

	// Retry of the one that failed queues behind it.
	failed := row("https://a.test/f6.bin")(list)["id"]
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"retry"}`, failed))
	r.downloads(func(l []any) bool {
		d := row("https://a.test/f6.bin")(l)
		return d["queued"] == true && d["state"] == "progress"
	})
	r.e.Settle()
	if _, ok := started("https://a.test/f7.bin"); ok {
		t.Fatal("the seventh started while six ran")
	}

	// One of the six ends: the seventh starts, from its page, in its own row; the Retry waits.
	fail(1, "https://a.test/f1.bin")
	d, ok := started("https://a.test/f7.bin")
	if !ok || d.Referrer != "https://a.test/page" {
		t.Fatalf("once one ended, the seventh started as %+v (%v); want it from https://a.test/page", d, ok)
	}
	list = r.downloads(func(l []any) bool { d := seventh(l); return d != nil && d["queued"] == nil })
	rows := 0
	for _, d := range list {
		if d.(map[string]any)["url"] == "https://a.test/f7.bin" {
			rows++
		}
	}
	if rows != 1 || row("https://a.test/f6.bin")(list)["queued"] != true {
		t.Fatalf("the seventh has %d rows, the Retry %v; want one row, and the Retry still queued", rows, row("https://a.test/f6.bin")(list))
	}

	// Start now starts the Retry.
	r.shell(fmt.Sprintf(`{"t":"downloadAction","id":%v,"action":"start"}`, failed))
	r.downloads(func(l []any) bool { return row("https://a.test/f6.bin")(l)["queued"] == nil })
}

// A download from a dangerous site, or redirected through one, is refused before it is saved, by
// whatever began it, and listed as stopped, which the window hears as a download that starts.
func TestADangerousSitesDownloadIsStoppedAndListed(t *testing.T) {
	r := startDownloading(t, t.TempDir(), t.TempDir())
	defer r.stop()
	r.visit("https://a.test/")
	r.show(1)
	r.main(func() {
		r.a.Tabs.SetDanger(func(u string) (tabs.Danger, bool) {
			return tabs.Danger{Kind: "malware", List: "a list"}, strings.HasPrefix(u, "https://harm.test/")
		})
	})
	ask := func(q engine.DownloadRequest) (got engine.DownloadTarget) {
		r.main(func() { got = r.a.DownloadTarget(q) })
		return got
	}
	if got := ask(engine.DownloadRequest{ID: 1, Tab: 1, URL: "https://a.test/ok.zip", Name: "ok.zip"}); got.Path == "" {
		t.Fatal("a file no list names was refused")
	}
	for id, q := range []engine.DownloadRequest{
		{Tab: 1, URL: "https://harm.test/a.zip"},
		{URL: "https://harm.test/b.zip"},
		{Tab: 1, URL: "https://a.test/c.zip", Through: []string{"https://a.test/get", "https://harm.test/on"}},
	} {
		q.ID, q.Name = engine.DownloadID(id+2), path.Base(q.URL)
		if got := ask(q); got.Path != "" || got.Hold {
			t.Fatalf("%+v goes to %+v", q, got)
		}
	}
	list := r.downloads(func(l []any) bool { return len(l) == 3 })
	for _, d := range list {
		if d := d.(map[string]any); d["stopped"] != "harm.test may harm your device" || d["state"] != "failed" || d["noRetry"] != true {
			t.Fatalf("listed as %v", d)
		}
	}
	if d := first(list); d["url"] != "https://a.test/get" || d["via"] != "https://harm.test/on" {
		t.Fatalf("the one redirected through it: %v", d)
	}
}
