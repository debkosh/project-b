package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"projectb/downloads"
	"projectb/engine"
)

// A page that fails to load offers Details, which opens the Report tab beside it: the
// failed load in full, the net log's account of its request, and the app's version; Copy
// puts it on the clipboard and Save report keeps it in Downloads
// (docs/crash-and-error-reports.md).
func TestDetailsOpensAFailedLoadsReport(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	netLog := filepath.Join(t.TempDir(), "netlog.json")
	os.WriteFile(netLog, []byte(`{"constants": {"logEventTypes": {"REQUEST_ALIVE": 1}, "logSourceType": {"URL_REQUEST": 1}, "logEventPhase": {"PHASE_BEGIN": 1}},
	 "events": [{"time": "5", "type": 1, "phase": 1, "source": {"id": 4, "type": 1}, "params": {"url": "https://x.test/a?q=1"}}]}`), 0o600)
	r.e.SetNetLog(netLog)
	r.visit("https://x.test/a?q=1")
	r.e.Fire(1, 1, "fail", "other ERR_QUIC_PROTOCOL_ERROR")
	tab := r.waitForTab(func(tab map[string]any) bool { return notice(tab) != nil })
	actions := notice(tab)["actions"].([]any)
	if d := actions[len(actions)-1].(map[string]any); d["id"] != "details" || d["title"] != "Details" || d["primary"] == true {
		t.Fatalf("the last action %v", d)
	}
	r.shell(`{"t":"noticeAction","id":1,"action":"details"}`)
	var report engine.TabID
	waitUntil(t, "the Report tab", func() bool {
		r.e.Post(func() { report = r.a.Tabs.PageIn(1, "report") })
		r.e.Settle()
		return report != 0
	})
	got, stop := r.e.PageFeed(report).Subscribe()
	defer stop()
	say := func(msg string) { r.e.Post(func() { r.a.PageMessage(report, "report", []byte(msg)) }) }
	say(`{"t":"ready"}`)
	m := r.waitOn(got, func(m map[string]any) bool { return m["t"] == "report" && m["pending"] == false })
	text := m["text"].(string)
	for _, want := range []string{"Report: Can't reach x.test", "https://x.test/a?q=1", "ERR_QUIC_PROTOCOL_ERROR (-356)", "HTTP/3 over QUIC", "URL_REQUEST 4  REQUEST_ALIVE begin", "== Version"} {
		if !strings.Contains(m["title"].(string)+"\n"+text, want) {
			t.Errorf("the report lacks %q:\n%s", want, text)
		}
	}
	say(`{"t":"copy"}`)
	waitUntil(t, "the copy", func() bool { return r.e.Clipboard() == text })
	say(`{"t":"save"}`)
	waitUntil(t, "the saved report", func() bool {
		var list []downloads.Item
		r.e.Post(func() { list = r.a.Downloads.List() })
		r.e.Settle()
		for _, d := range list {
			if d.State == "done" && strings.HasPrefix(d.Name, "project-b-report-") {
				b, _ := os.ReadFile(d.Path)
				return string(b) == text
			}
		}
		return false
	})
}

// A crashed page's Details opens the whole crash report, with the newest failed loads and
// the engine's crash dumps.
func TestACrashedPagesDetailsIsTheCrashReport(t *testing.T) {
	r := start(t, t.TempDir())
	defer r.stop()
	r.e.SetCrashDumps("renderer, SIGTRAP\nLOG_FATAL: Check failed: Unable to find resource: 47513")
	r.visit("https://x.test/")
	r.e.Fire(1, 1, "fail", "refused ERR_CONNECTION_RESET")
	r.waitForTab(func(tab map[string]any) bool { return notice(tab) != nil })
	r.visit("https://y.test/")
	r.e.Fire(1, 1, "crash", "")
	r.waitForTab(func(tab map[string]any) bool { return notice(tab) != nil && notice(tab)["kind"] == "crashed" })
	r.shell(`{"t":"noticeAction","id":1,"action":"details"}`)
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
	text := m["text"].(string)
	for _, want := range []string{"Project B crash report", "ERR_CONNECTION_RESET", "https://x.test/", "Unable to find resource: 47513"} {
		if !strings.Contains(text, want) {
			t.Errorf("the crash report lacks %q:\n%s", want, text)
		}
	}
	if m["title"] != "Report: page crashed" {
		t.Errorf("title %v", m["title"])
	}
}
