// Package crash keeps what is known about crashes. While the app runs, crash.log in the
// profile says so: it starts with the process id, and if Go crashes the runtime writes
// its own report there, the panic or fatal error and every goroutine's stack, as well as
// to stderr, whichever goroutine crashed. A clean stop deletes it. So a crash.log found
// at the next start means the last run crashed, from Go or not: it is renamed after the
// time it was last written, so no crash overwrites another, and the shell is told where
// it is and where macOS put its own report of that process. Unless the system says that
// process ended for its own reasons: Android ends an app in the background when it wants
// the memory, when it's swiped away or stopped from its app info, and leaves crash.log as
// a crash would. Only a crash, a native crash or not responding are crashes then; any other
// reason goes in the timeline, and crash.log with it. Where Android keeps no reason, before
// 11 or after the phone lost its power, its crash log says whether that process crashed.
// A desktop says nothing, and there a crash.log is left as well by a run that was killed:
// a Force Quit, a shutdown that didn't wait, the power lost. So where the system says
// nothing, only a crash that left something is one: Go's report in the log after its first
// line, a dump crashpad wrote of that process, in the profile's crashes folder, or macOS's
// own report of it. With none of them the log goes, and the timeline says so.
//
// A child process that crashes is one line in crashes.log, which is kept: when, its kind, how
// it ended, its pid, and for a renderer its page's address, whole: the person reads a report
// first and chooses whom to send it to (docs/crash-and-error-reports.md).
package crash

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"projectb/engine"
	"projectb/timeline"
)

// Manager knows whether the last run crashed.
type Manager struct {
	current  string
	children string
	last     string
	report   string
	// ended are the pids of this run's children that crashed, in turn.
	ended []int
	// System is what the platform says of itself for a report: the version, the OS and
	// the device, and on Android the app's own log. Nil says nothing.
	System func() []Section
	// More is what the app adds to a report after the processes that crashed: the newest
	// failed loads and crash dumps. Nil adds nothing.
	More func() []Section
}

// crashed are the system's reasons a process ended that are crashes (engine.ExitReason).
var crashed = map[string]bool{"crash": true, "native crash": true, "not responding": true}

// New starts this run's crash.log in dir, after keeping the last run's, if there is one,
// as crash-<time>.log, unless exitReason, why the process it names ended as the system
// keeps it, says that was no crash. reports is the folder macOS writes its crash reports to, "" on an OS that keeps none.
func New(dir, reports string, exitReason func(pid int) string) *Manager {
	m := &Manager{current: filepath.Join(dir, "crash.log"), children: filepath.Join(dir, "crashes.log")}
	if pid := loggedPID(m.current); pid != 0 {
		if why := exitReason(pid); why != "" && !crashed[why] {
			timeline.Infof("crash: the last run, pid %d, ended without crashing: %s", pid, why)
			if err := os.Remove(m.current); err != nil {
				timeline.Errorf("crash: %v", err)
			}
		} else if why != "" {
			timeline.Infof("crash: the last run, pid %d, ended: %s", pid, why)
		} else if !leftACrash(m.current, pid, filepath.Join(dir, "crashes"), reports) {
			timeline.Infof("crash: the last run, pid %d, didn't stop and left no crash: it was killed", pid)
			if err := os.Remove(m.current); err != nil {
				timeline.Errorf("crash: %v", err)
			}
		}
	}
	if info, err := os.Stat(m.current); err == nil {
		last := filepath.Join(dir, "crash-"+info.ModTime().Format("2006-01-02-150405")+".log")
		if err := os.Rename(m.current, last); err != nil {
			timeline.Errorf("crash: %v", err)
		} else {
			m.last = last
			m.report = osReport(last, info.ModTime(), reports)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		timeline.Errorf("crash: %v", err)
		return m
	}
	f, err := os.OpenFile(m.current, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		timeline.Errorf("crash: %v", err)
		return m
	}
	// The runtime keeps its own copy of the descriptor.
	defer f.Close()
	if _, err := fmt.Fprintf(f, "pid %d, started %s\n", os.Getpid(), time.Now().Format(time.DateTime)); err != nil {
		timeline.Errorf("crash: %v", err)
	}
	if err := setCrashOutput(f); err != nil {
		timeline.Errorf("crash: %v", err)
	}
	return m
}

// leftACrash says whether the run that wrote the crash log at path, process pid, left
// what a crash leaves: Go's report in the log, a dump of that process among crashpad's in
// dumps, or macOS's report of it in reports.
func leftACrash(path string, pid int, dumps, reports string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	if b, err := os.ReadFile(path); err == nil {
		if _, rest, _ := bytes.Cut(b, []byte("\n")); len(bytes.TrimSpace(rest)) > 0 {
			return true
		}
	}
	if reports != "" && osReport(path, info.ModTime(), reports) != reports {
		return true
	}
	// crashpad keeps its dumps in folders of its own under dumps. The log was last written
	// as the run started, and a dump of it is newer.
	dumped := false
	filepath.WalkDir(dumps, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(name) != ".dmp" {
			return nil
		}
		if at, err := d.Info(); err == nil && !at.ModTime().Before(info.ModTime()) && dumpPID(name) == pid {
			dumped = true
			return filepath.SkipAll
		}
		return nil
	})
	return dumped
}

// dumpPID is the process id a minidump says it is of, in its MINIDUMP_MISC_INFO stream,
// or 0 when it has none: a header, "MDMP", with how many streams it has and where their
// directory is, then each stream's type, size and place.
func dumpPID(name string) int {
	f, err := os.Open(name)
	if err != nil {
		return 0
	}
	defer f.Close()
	le := binary.LittleEndian
	head := make([]byte, 16)
	if _, err := f.ReadAt(head, 0); err != nil || string(head[:4]) != "MDMP" {
		return 0
	}
	const miscInfo, hasPID = 15, 1
	streams, at := int(le.Uint32(head[8:])), int64(le.Uint32(head[12:]))
	for i := 0; i < streams && i < 256; i++ {
		entry := make([]byte, 12)
		if _, err := f.ReadAt(entry, at+int64(i)*12); err != nil {
			return 0
		}
		if le.Uint32(entry) != miscInfo || le.Uint32(entry[4:]) < 12 {
			continue
		}
		info := make([]byte, 12)
		if _, err := f.ReadAt(info, int64(le.Uint32(entry[8:]))); err != nil || le.Uint32(info[4:])&hasPID == 0 {
			return 0
		}
		return int(le.Uint32(info[8:]))
	}
	return 0
}

// loggedPID is the process id a crash.log starts with, or 0 when there is none.
func loggedPID(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	var pid int
	if _, err := fmt.Fscanf(f, "pid %d,", &pid); err != nil {
		return 0
	}
	return pid
}

// osReport is macOS's report of the process that wrote the crash log at path, or the
// folder of reports if it hasn't written one there; "" where the OS keeps none, reports "".
func osReport(path string, since time.Time, reports string) string {
	if reports == "" {
		return ""
	}
	var pid int
	if f, err := os.Open(path); err == nil {
		fmt.Fscanf(f, "pid %d,", &pid)
		f.Close()
	}
	exe, err := os.Executable()
	if pid == 0 || err != nil {
		return reports
	}
	found, _ := filepath.Glob(filepath.Join(reports, filepath.Base(exe)+"-*.ips"))
	for _, name := range found {
		if info, err := os.Stat(name); err == nil && !info.ModTime().Before(since) && reportPID(name) == pid {
			return name
		}
	}
	return reports
}

// reportPID reads the process id from a macOS crash report: a line of JSON about the
// report, then the report, one JSON object.
func reportPID(name string) int {
	f, err := os.Open(name)
	if err != nil {
		return 0
	}
	defer f.Close()
	r := bufio.NewReader(f)
	if _, err := r.ReadString('\n'); err != nil {
		return 0
	}
	var body struct {
		PID int `json:"pid"`
	}
	json.NewDecoder(r).Decode(&body)
	return body.PID
}

// Stop says this run ends cleanly: there is no crash to report next time.
func (m *Manager) Stop() {
	if err := os.Remove(m.current); err != nil && !os.IsNotExist(err) {
		timeline.Errorf("crash: %v", err)
	}
}

// PutBack gives the last run's crash log its name again, after Stop, so the next start finds it
// as this one did.
func (m *Manager) PutBack() {
	if m.last == "" {
		return
	}
	if err := os.Rename(m.last, m.current); err != nil {
		timeline.Errorf("crash: %v", err)
	}
}

// ProcessCrashed adds a line about a child process that crashed to crashes.log.
func (m *Manager) ProcessCrashed(p engine.ProcessCrash) {
	f, err := os.OpenFile(m.children, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		timeline.Errorf("crash: %v", err)
		return
	}
	defer f.Close()
	m.ended = append(m.ended, p.PID)
	line := fmt.Sprintf("%s %s %s, exit code %d, pid %d", time.Now().Format(time.DateTime), p.Type, p.Status, p.ExitCode, p.PID)
	if p.URL != "" {
		line += ", " + p.URL
	}
	if _, err := fmt.Fprintln(f, line); err != nil {
		timeline.Errorf("crash: %v", err)
	}
}

// Ended is the pids of this run's newest n children that crashed, oldest first, for a
// report to find each one's own lines by (Android's).
func (m *Manager) Ended(n int) []int {
	if len(m.ended) > n {
		return slices.Clone(m.ended[len(m.ended)-n:])
	}
	return slices.Clone(m.ended)
}

// Last is the log of the last run's crash, or "" if it didn't crash or the notice was
// closed.
func (m *Manager) Last() string { return m.last }

// Report is macOS's report of the last run's crash, or the folder macOS keeps its
// reports in when it has none for that run yet; "" when Last is.
func (m *Manager) Report() string { return m.report }

// Dismiss forgets the last crash: the user has seen where its report is.
func (m *Manager) Dismiss() { m.last, m.report = "", "" }
