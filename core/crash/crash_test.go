package crash

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"projectb/engine"
)

// noReason is a system that keeps no reason a process ended, as macOS.
func noReason(int) string { return "" }

// crashIn is set when the test binary runs as the program that crashes.
const crashIn = "PROJECTB_CRASH_IN"

func TestMain(m *testing.M) {
	if dir := os.Getenv(crashIn); dir != "" {
		New(dir, "", noReason)
		go func() {
			panic("a goroutine went wrong")
		}()
		select {}
	}
	os.Exit(m.Run())
}

// crashOnce runs this test binary as a program that panics in a goroutine, with dir as
// its profile, and returns its pid.
func crashOnce(t *testing.T, dir string) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), crashIn+"="+dir)
	if err := cmd.Run(); err == nil {
		t.Fatal("the program didn't crash")
	}
	return cmd.ProcessState.Pid()
}

func TestAGoCrashIsReportedAtTheNextStartAndKept(t *testing.T) {
	dir, reports := t.TempDir(), t.TempDir()
	if New(dir, reports, noReason).Last() != "" {
		t.Fatal("a first start reports a crash")
	}

	pid := crashOnce(t, dir)
	b, err := os.ReadFile(filepath.Join(dir, "crash.log"))
	if err != nil {
		t.Fatal(err)
	}
	log := string(b)
	if !strings.HasPrefix(log, fmt.Sprintf("pid %d, started ", pid)) || !strings.Contains(log, "panic: a goroutine went wrong") || !strings.Contains(log, "crash_test.go") {
		t.Fatalf("crash.log = %q", log)
	}

	m := New(dir, reports, noReason)
	last := m.Last()
	if !strings.HasPrefix(filepath.Base(last), "crash-") {
		t.Fatalf("last = %q", last)
	}
	if b, _ := os.ReadFile(last); string(b) != log {
		t.Fatalf("%s holds %q", last, b)
	}
	if m.Report() != reports {
		t.Fatalf("with no report from macOS, report = %q", m.Report())
	}
	m.Dismiss()
	if m.Last() != "" || m.Report() != "" {
		t.Fatal("dismissed, still reported")
	}

	// A start after a clean stop reports nothing, and the kept log stays.
	m.Stop()
	if New(dir, reports, noReason).Last() != "" {
		t.Fatal("a clean stop reports a crash")
	}
	if _, err := os.Stat(last); err != nil {
		t.Fatal(err)
	}
}

// minidump is a crashpad dump of process pid, as far as its process id: the header, one
// stream in its directory, and that stream, MINIDUMP_MISC_INFO.
func minidump(pid int) []byte {
	le := binary.LittleEndian
	b := append([]byte("MDMP"), make([]byte, 28+12+12)...)
	le.PutUint32(b[8:], 1)   // streams
	le.PutUint32(b[12:], 32) // the directory
	le.PutUint32(b[32:], 15) // MiscInfoStream
	le.PutUint32(b[36:], 12)
	le.PutUint32(b[40:], 44)
	le.PutUint32(b[44:], 12)
	le.PutUint32(b[48:], 1) // MINIDUMP_MISC1_PROCESS_ID
	le.PutUint32(b[52:], uint32(pid))
	return b
}

// On a system that keeps no reason, a run that didn't stop and whose log has only its
// first line crashed if crashpad wrote a dump of that process since; another process's
// dump, a renderer's, or an older one of a process with the same id, says nothing of it.
func TestARunThatDidNotStopIsACrashWithACrashpadDump(t *testing.T) {
	started := time.Now().Add(-time.Hour)
	for _, c := range []struct {
		name    string
		pid     int
		at      time.Time
		crashed bool
	}{{"its own dump", 4242, started.Add(time.Minute), true}, {"a renderer's dump", 4243, started.Add(time.Minute), false}, {"an older run's dump", 4242, started.Add(-time.Minute), false}} {
		dir := t.TempDir()
		log := filepath.Join(dir, "crash.log")
		if err := os.WriteFile(log, []byte("pid 4242, started 2026-11-18 20:43:59\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		dump := filepath.Join(dir, "crashes", "pending", "1.dmp")
		if err := os.MkdirAll(filepath.Dir(dump), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dump, minidump(c.pid), 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(log, started, started)
		os.Chtimes(dump, c.at, c.at)
		if got := New(dir, "", noReason).Last() != ""; got != c.crashed {
			t.Errorf("%s: crashed = %v, want %v", c.name, got, c.crashed)
		}
	}
}

// macOS's report of another process says nothing of a run that was killed.
func TestARunThatWasKilledIsNoCrashBesideAnotherProcesssReport(t *testing.T) {
	dir, reports := t.TempDir(), t.TempDir()
	New(dir, reports, noReason)
	exe, _ := os.Executable()
	body := fmt.Sprintf("{\"app_name\":\"x\"}\n{\n  \"pid\" : %d\n}\n", os.Getpid()+1)
	if err := os.WriteFile(filepath.Join(reports, filepath.Base(exe)+"-2026-11-10-100000.ips"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if m := New(dir, reports, noReason); m.Last() != "" || m.Report() != "" {
		t.Fatalf("killed, yet last = %q, report = %q", m.Last(), m.Report())
	}
	if kept, _ := filepath.Glob(filepath.Join(dir, "crash-*.log")); len(kept) != 0 {
		t.Fatalf("kept %v", kept)
	}
}

func TestARunThatDidNotStopIsACrashWithMacOSReport(t *testing.T) {
	dir, reports := t.TempDir(), t.TempDir()
	New(dir, reports, noReason)
	// macOS names its report after the process and puts the pid in the report itself,
	// after one line about the report.
	exe, _ := os.Executable()
	write := func(name string, pid int) string {
		path := filepath.Join(reports, filepath.Base(exe)+"-"+name+".ips")
		body := fmt.Sprintf("{\"app_name\":\"x\"}\n{\n  \"pid\" : %d,\n  \"procName\" : \"x\"\n}\n", pid)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("2026-11-10-100000", os.Getpid()+1)
	ours := write("2026-11-10-100001", os.Getpid())

	m := New(dir, reports, noReason)
	if m.Last() == "" {
		t.Fatal("a run that didn't stop isn't reported")
	}
	if m.Report() != ours {
		t.Fatalf("report = %q, want %q", m.Report(), ours)
	}
}

func TestAChildProcessCrashIsALineAndNoNotice(t *testing.T) {
	dir := t.TempDir()
	m := New(dir, "", noReason)
	m.ProcessCrashed(engine.ProcessCrash{Type: "renderer", Status: "crashed", ExitCode: 11, PID: 42, URL: "https://p.test:8080/search?q=private#x"})
	m.ProcessCrashed(engine.ProcessCrash{Type: "GPU", Status: "crashed", ExitCode: 11, PID: 43})
	if got := m.Ended(1); !slices.Equal(got, []int{43}) {
		t.Fatalf("Ended(1) = %v", got)
	}
	if got := m.Ended(3); !slices.Equal(got, []int{42, 43}) {
		t.Fatalf("Ended(3) = %v", got)
	}
	m.Stop()
	if New(dir, "", noReason).Last() != "" {
		t.Fatal("a child's crash brings up the notice")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "crashes.log"))
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[0], " renderer crashed, exit code 11, pid 42, https://p.test:8080/search?q=private#x") || !strings.HasSuffix(lines[1], " GPU crashed, exit code 11, pid 43") {
		t.Fatalf("crashes.log = %q", b)
	}
}

// A crash.log Android's reason says was no crash, as a background app ended for memory or
// one swiped away, or with no reason kept, no crash in Android's crash log, is no crash:
// no notice, and the log goes. A crash, a native crash or not responding still is. A run
// the system says nothing of, as a desktop doesn't, that left only its log's first line
// was killed, and is no crash either.
func TestAProcessTheSystemEndedIsNoCrash(t *testing.T) {
	for _, c := range []struct {
		why     string
		crashed bool
	}{{"low memory", false}, {"user requested", false}, {"other", false}, {"no crash logged", false}, {"crash", true}, {"native crash", true}, {"not responding", true}, {"", false}} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "crash.log"), []byte("pid 4242, started 2026-11-18 20:43:59\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		var asked int
		m := New(dir, "", func(pid int) string { asked = pid; return c.why })
		if asked != 4242 {
			t.Errorf("%q: asked about pid %d, not the log's 4242", c.why, asked)
		}
		if got := m.Last() != ""; got != c.crashed {
			t.Errorf("%q: crashed = %v, want %v", c.why, got, c.crashed)
		}
		kept, _ := filepath.Glob(filepath.Join(dir, "crash-*.log"))
		if (len(kept) == 1) != c.crashed {
			t.Errorf("%q: kept %v", c.why, kept)
		}
	}
}
