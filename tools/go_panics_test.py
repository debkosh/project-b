#!/usr/bin/env python3
"""tools/go_panics.py on lines as logcat -v brief gives them: which crashes of the app's
processes on a phone fail a run, and which the run asked for."""

import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from go_panics import brief, crashes, phone_crashes  # noqa: E402

APP = "dev.projectb.browser"
PAGE = APP + ":sandboxed_process0:org.chromium.content.app.SandboxedProcessService0:0"
STARTS = ["--------- beginning of events",
          "I/am_proc_start(  545): [0,30986,10208,%s,next-top-activity,{%s/.BrowserActivity}]" % (APP, APP),
          "I/am_proc_start(  545): [0,31010,99011,%s,,{%s/org.chromium.content.app.SandboxedProcessService0:0}]" % (PAGE, APP),
          "I/am_proc_start(  545): [0,31500,10150,com.android.chrome,service,{com.android.chrome/.Main}]"]


def signal(pid, name, code="code 1 (SEGV_MAPERR), fault addr 0xefefefefefefef"):
    return ["F/libc    (%d): Fatal signal 11 (SIGSEGV), %s in tid %d (%s), pid %d (%s)" % (pid, code, pid, name, pid, name),
            "F/DEBUG   (31382): pid: %d, tid: %d, name: %s  >>> %s <<<" % (pid, pid, name, APP if pid == 30986 else "com.android.chrome"),
            "F/DEBUG   (31382): backtrace:",
            "F/DEBUG   (31382):       #00 pc 0000000008ca7240  libproject_b_content.so"]


# A sandboxed renderer writes its own report, and libc says nothing.
RENDERER = ["F/DEBUG   (31010): pid: 31010, tid: 31027, name: CrRendererMain  >>> %s <<<" % PAGE,
            "F/DEBUG   (31010): signal 11 (SIGSEGV), code 1 (SEGV_MAPERR), fault addr 0x0"]
# drive_android's own screen readings: uiautomator falls over as it ends, with no process named.
UIAUTOMATOR = ["E/AndroidRuntime(22173): FATAL EXCEPTION: UiAutomation",
               "E/AndroidRuntime(22173): PID: 22173",
               "E/AndroidRuntime(22173): java.lang.RuntimeException: Bad file descriptor"]


def java(pid, process):
    return ["E/AndroidRuntime(%d): FATAL EXCEPTION: main" % pid,
            "E/AndroidRuntime(%d): Process: %s, PID: %d" % (pid, process, pid),
            "E/AndroidRuntime(%d): java.lang.IllegalStateException: no window" % pid]


CHECKCRASH = "F/chromium(31010): [1224/172853.897:FATAL:third_party/blink/common/chrome_debug_urls.cc:218] Check failed: false. "
failed = 0


def expect(what, lines, asked, want):
    global failed
    got = phone_crashes(brief(STARTS + lines), APP, asked)
    ok = len(got) == len(want) and all(w in g for w, g in zip(want, got))
    failed += not ok
    print("%s %s%s" % ("ok  " if ok else "FAIL", what, "" if ok else ": %r" % got))


expect("a quiet run passes", [], [], [])
expect("the app dead of a signal, with its stack", signal(30986, "rojectb.browser"), [], ["libproject_b_content.so"])
expect("a page's renderer dead of one, by its own report", RENDERER, [], [PAGE])
expect("uiautomator's own exception is not the app's", UIAUTOMATOR, [], [])
expect("a Java exception", java(30986, APP), [], ["IllegalStateException"])
expect("another app's crashes are its own", signal(31500, "android.chrome") + java(31500, "com.android.chrome"), [], [])
expect("a crash the run made itself passes", signal(30986, "rojectb.browser", "code 0 (SI_USER from pid 9, uid 0)"), [30986], [])
expect("and only once", signal(30986, "rojectb.browser") + STARTS + signal(30986, "rojectb.browser"), [30986], ["Fatal signal"])
expect("a renderer sent to chrome://checkcrash passes", [CHECKCRASH] + RENDERER, [], [])
expect("but not another crash beside it", [CHECKCRASH] + signal(30986, "rojectb.browser"), [], ["Fatal signal"])
blind = phone_crashes(brief(signal(30986, "rojectb.browser")), APP, [])
ok = len(blind) == 1 and "no process" in blind[0]
failed += not ok
print("%s a log with no process of ours starting fails" % ("ok  " if ok else "FAIL"))
go = [text for tag, _, text in brief(["E/Go      (30986): panic: runtime error: index out of range", "E/Go      (30986): \tmain.go:12"]) if tag == "Go"]
ok = crashes(go) == ["panic: runtime error: index out of range\n\tmain.go:12"]
failed += not ok
print("%s Go's panic is read from the same lines" % ("ok  " if ok else "FAIL"))
sys.exit(1 if failed else 0)
