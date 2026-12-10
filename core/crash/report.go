package crash

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"projectb/timeline"
)

// Section is one titled part of a crash report.
type Section struct {
	Title, Text string
}

// Text is the crash report, plain text the user can read and then hand on: what the
// platform says of itself (System: the version, the OS and the device, and on Android the
// app's own log), the last run's crash log and the system's report of it, the child
// processes that crashed, what More adds (the newest failed loads and crash dumps), and
// the ends of this run's and the last run's timelines. Nothing leaves the device unless
// the user shares it.
func (m *Manager) Text() string {
	var sections []Section
	if m.System != nil {
		sections = append(sections, m.System()...)
	}
	if m.last != "" {
		sections = append(sections, Section{"The last run's crash log, " + filepath.Base(m.last), tail(m.last, 400)})
		if m.report != "" {
			sections = append(sections, Section{"The system's report of it, " + m.report, tail(m.report, 200)})
		}
	}
	sections = append(sections, Section{"Processes that crashed (crashes.log)", tail(m.children, 50)})
	if m.More != nil {
		sections = append(sections, m.More()...)
	}
	sections = append(sections, m.Timelines()...)
	return Format("crash report", sections)
}

// Timelines are the ends of this run's and the last run's timelines, as every report ends.
func (m *Manager) Timelines() []Section {
	dir := filepath.Dir(m.current)
	return []Section{
		{"This run's timeline, its end", tail(filepath.Join(dir, "timeline.log"), 300)},
		{"The last run's timeline, its end", tail(filepath.Join(dir, "timeline.previous.log"), 200)},
	}
}

// Format is a report: its heading, with the time in UTC, then each section under its
// title. Go on Android has no time zone, and a report goes to other people.
func Format(what string, sections []Section) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Project B %s, %s UTC\n", what, time.Now().UTC().Format(time.DateTime))
	for _, s := range sections {
		text := strings.TrimRight(s.Text, "\n")
		if text == "" {
			text = "(none)"
		}
		fmt.Fprintf(&b, "\n== %s\n%s\n", s.Title, text)
	}
	return b.String()
}

// WriteReport writes the crash report to a file in the profile's reports folder, and
// returns its path.
func (m *Manager) WriteReport() (string, error) { return m.Save(m.Text()) }

// Save writes a report's text to a new file in the profile's reports folder, and returns
// its path.
func (m *Manager) Save(text string) (string, error) {
	reports := filepath.Join(filepath.Dir(m.current), "reports")
	if err := os.MkdirAll(reports, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(reports, "project-b-report-"+time.Now().UTC().Format("2006-01-02-150405.000")+"Z.txt")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return "", err
	}
	timeline.Mark("crash.report")
	return path, nil
}

// tail is the last n lines of the file at path, "" when there is none. A folder, as the
// system's report can be while it has none for the run yet, is no file.
func tail(path string, n int) string {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = append([]string{fmt.Sprintf("(the last %d of %d lines)", n, len(lines))}, lines[len(lines)-n:]...)
	}
	return strings.Join(lines, "\n")
}
