package app

import (
	"encoding/json"
	"runtime"
	"strings"
	"time"

	"projectb/crash"
	"projectb/downloads"
	"projectb/engine"
	"projectb/report"
	"projectb/securedns"
	"projectb/timeline"
	"projectb/tones"
)

// The Report page (docs/crash-and-error-reports.md): a page of ours, in a tab beside the one
// it is about, that shows a report as plain text with Copy, Save report and Share. A failed
// load's report is what the engine knew of it, with the net log's account of the request; a
// crash's is the whole crash report. The person reads it first and chooses whom to send it
// to, so it holds everything, full addresses included. A window has one Report tab, showing
// the report last asked for.

const reportPage = "report"

// reportFor is what a Report tab shows: its title and text. pending is true while the net
// log's account is still being read.
type reportFor struct {
	title, text string
	pending     bool
	// failure is the failed load it is about, nil for a crash.
	failure *report.Failure
}

type reportPages struct {
	a     *App
	e     engine.Engine
	shown map[engine.TabID]*reportFor
	// waiting are the Report tabs whose failed load waits for the net log.
	waiting []engine.TabID
}

func newReportPages(a *App, e engine.Engine) *reportPages {
	r := &reportPages{a: a, e: e, shown: map[engine.TabID]*reportFor{}}
	a.Tabs.OnDetails(r.details)
	a.Crash.More = r.more
	return r
}

// details opens the report of tab, as the person chose Details on its notice: kind is the
// notice's, "failed" or "crashed".
func (r *reportPages) details(tab engine.TabID, kind string) {
	w := r.a.Tabs.WindowOf(tab)
	if kind == "crashed" {
		r.open(w, &reportFor{title: "Report: page crashed", text: r.a.Crash.Text()})
		return
	}
	f, ok := r.a.reports.Of(tab)
	if !ok {
		return
	}
	r.open(w, &reportFor{title: "Report: " + r.a.Tabs.NoticeTitle(tab), failure: &f, pending: true,
		text: r.failureText(f, "(reading the net log)")})
}

// downloadDetails opens the report of a download that failed, from its row's Report: the
// download, the platform, and the timelines, where a fetch that failed says why with its
// network error (docs/crash-and-error-reports.md). One that isn't failed has none.
func (r *reportPages) downloadDetails(w engine.WindowID, id int) {
	for _, d := range r.a.Downloads.List() {
		if d.ID != id || d.State != "failed" {
			continue
		}
		sections := []crash.Section{{Title: "The failed download", Text: downloadText(d)}}
		if r.a.Crash.System != nil {
			sections = append(sections, r.a.Crash.System()...)
		}
		sections = append(sections, r.a.Crash.Timelines()...)
		r.open(w, &reportFor{title: "Report: Couldn't download " + d.Name, text: crash.Format("report of a failed download", sections)})
		return
	}
}

// downloadText is what a report says of a failed download.
func downloadText(d downloads.Item) string {
	kind := "a file"
	if d.Stream != "" {
		kind = "a streamed video (" + d.Stream + "), saved as one MP4"
	}
	why := whyFailed[d.Reason]
	if why == "" {
		why = "unknown"
	}
	lines := []string{
		"Name: " + d.Name,
		"Address: " + d.URL,
		"From the page: " + d.Referrer,
		"Kind: " + kind,
		"Failed: " + why + " (" + d.Reason + ")",
	}
	if d.Started > 0 {
		lines = append(lines, "Started: "+time.Unix(d.Started, 0).UTC().Format(time.DateTime)+" UTC")
	}
	return strings.Join(lines, "\n")
}

// crashDetails opens the report of the last run's crash, from the app's crash notice.
func (r *reportPages) crashDetails(w engine.WindowID) {
	r.open(w, &reportFor{title: "Crash report", text: r.a.Crash.Text()})
}

func (r *reportPages) open(w engine.WindowID, rep *reportFor) {
	for tab := range r.shown {
		if _, ok := r.a.Tabs.Get(tab); !ok {
			delete(r.shown, tab)
		}
	}
	tab := r.a.Tabs.OpenPage(w, reportPage)
	_, ready := r.shown[tab]
	r.shown[tab] = rep
	if rep.pending {
		r.waiting = append(r.waiting, tab)
		r.e.FinishNetLog()
	}
	if ready {
		r.send(tab)
	}
}

// netLogFinished puts the net log's account into each report waiting for it.
func (r *reportPages) netLogFinished(path string) {
	for _, tab := range r.waiting {
		rep := r.shown[tab]
		if rep == nil || !rep.pending {
			continue
		}
		excerpt := "(no net log is kept)"
		if path != "" {
			urls := rep.failure.Detail.Chain
			if len(urls) == 0 {
				urls = []string{rep.failure.URL}
			}
			excerpt = report.Excerpt(path, urls)
		}
		rep.text, rep.pending = r.failureText(*rep.failure, excerpt), false
		r.send(tab)
	}
	r.waiting = nil
}

// failureText is a failed load's whole report.
func (r *reportPages) failureText(f report.Failure, excerpt string) string {
	sections := []crash.Section{
		{Title: "The failed load", Text: f.Text(r.secureDNS())},
		{Title: "The net log's account of it", Text: excerpt},
	}
	if r.a.Crash.System != nil {
		sections = append(sections, r.a.Crash.System()...)
	}
	return crash.Format("report of a failed load", sections)
}

// secureDNS is the profile's Secure DNS as the person set it: Off, or its mode and
// provider's host.
func (r *reportPages) secureDNS() string {
	if r.a.dns.template == "" {
		return "Off"
	}
	return r.a.dns.mode + ", " + securedns.Host(r.a.dns.template)
}

// more is what a crash report adds after the processes that crashed: the newest failed
// loads, and the engine's crash dumps read as text.
func (r *reportPages) more() []crash.Section {
	var failed string
	for _, f := range r.a.reports.Newest() {
		failed += f.Text(r.secureDNS()) + "\n\n"
	}
	return []crash.Section{
		{Title: "The newest failed loads, oldest first", Text: failed},
		{Title: "Crash dumps, the newest three (crashpad)", Text: r.e.CrashDumps(3)},
	}
}

func (r *reportPages) send(tab engine.TabID) {
	rep := r.shown[tab]
	// Linux has no share sheet of ours.
	b, err := json.Marshal(map[string]any{"t": "report", "title": rep.title, "text": rep.text, "pending": rep.pending, "share": runtime.GOOS != "linux"})
	if err != nil {
		timeline.Errorf("report page: %v", err)
		return
	}
	r.e.SendToPage(tab, b)
}

// handle is a message from a Report page.
func (r *reportPages) handle(tab engine.TabID, msg []byte) {
	var m struct {
		T string `json:"t"`
	}
	if err := json.Unmarshal(msg, &m); err != nil {
		timeline.Warnf("report page: bad message: %v", err)
		return
	}
	if m.T == "timeline" {
		timeline.FromPage(reportPage, msg)
		return
	}
	rep := r.shown[tab]
	switch m.T {
	case "ready":
		b, _ := json.Marshal(map[string]any{"t": "snapshot", "theme": r.a.Prefs.Theme(), "tones": tones.Of(r.a.Window.Color())})
		r.e.SendToPage(tab, b)
		if rep == nil {
			// A Report tab restored or reloaded with nothing asked of it.
			r.shown[tab] = &reportFor{title: "Report", text: "This report is no longer kept. Choose Details again on the page it was about."}
		}
		r.send(tab)
	case "copy":
		if rep != nil {
			r.e.WriteClipboard(rep.text)
		}
	case "share":
		if rep != nil {
			r.e.ShareText(r.a.Tabs.WindowOf(tab), rep.text)
		}
	case "save":
		if rep == nil {
			return
		}
		// The Downloads list says where it came from.
		from := "Crash report"
		if rep.failure != nil {
			from = "Report of a failed load"
		}
		path, err := r.a.Crash.Save(rep.text)
		if err == nil {
			var id int
			if id, err = r.a.Downloads.Keep(path, from); err == nil {
				r.a.Shell.SendTo(r.a.Tabs.WindowOf(tab), map[string]any{"t": "downloadStarted", "id": id})
			}
		}
		if err != nil {
			timeline.Errorf("report page: %v", err)
		}
	case "close":
		r.a.Tabs.CloseToRecent(tab)
	}
}

// keepFailure is a failed load, kept for its report.
func (a *App) keepFailure(tab engine.TabID, u string, why engine.Failure, code string, d engine.LoadDetail) {
	a.reports.Failed(report.Failure{Tab: tab, URL: u, Why: why, Code: code, Detail: d, At: time.Now()})
}
