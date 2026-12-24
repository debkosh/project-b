"""Crashes in an app's output, which every real-app driver fails a run on: a nil pointer at
quit sat in gate-sy's log while every check passed (2026-12-02). Go's panics and fatal errors,
and Chromium's FATAL lines, each with the lines under it. On Android also what the system
says of a process that died: neither of those is logged for a segmentation fault or a Java
exception (docs/fragility.md, 2026-12-24)."""

import re

# The one Go panic a run asks for: check_basics' Go crash area panics over DevTools.
ASKED = ("panic: ProjectB.panic, asked for over DevTools",)

# Chromium's FATAL lines a run may have, by the file that logs them, and why.
CHROMIUM_ASKED = {
    # The crash parts crash a page's renderer on purpose, through a debug URL.
    "third_party/blink/common/chrome_debug_urls.cc": "a renderer crashed on purpose",
}

# [1202/163345.276969:FATAL:third_party/blink/common/chrome_debug_urls.cc:218] on the desktop;
# on Android the same, after logcat's own prefix.
CHROMIUM_FATAL = re.compile(r"\[[^\]]*FATAL:([^\]:(]+)")


def go_panics(lines):
    """Each Go panic or fatal error in lines, an app's output, with the stack under it. Go
    writes them at the start of a line, "panic: " or "fatal error: "."""
    lines = list(lines)
    return ["\n".join(lines[i:i + 40]) for i, line in enumerate(lines)
            if line.startswith(("panic: ", "fatal error: ")) and line not in ASKED]


def chromium_fatals(lines):
    """Each of Chromium's FATAL lines in lines, but those CHROMIUM_ASKED names, with the
    lines under it."""
    lines = list(lines)
    found = []
    for i, line in enumerate(lines):
        m = CHROMIUM_FATAL.search(line)
        if m and m.group(1) not in CHROMIUM_ASKED:
            found.append("\n".join(lines[i:i + 20]))
    return found


def crashes(lines):
    """go_panics and chromium_fatals, in that order."""
    lines = list(lines)
    return go_panics(lines) + chromium_fatals(lines)


# A line of logcat -v brief: "F/libc    (30986): Fatal signal 11 (SIGSEGV), ...".
BRIEF = re.compile(r"^[VDIWEF]/(.*?)\s*\(\s*(\d+)\): ?(.*)$")
# What an Android driver reads live from its run's start: Go's and Chromium's own lines, Android's
# word on a process that died of a signal or a Java exception, and on each process it started.
LOGCAT = ["-b", "main,system,crash,events", "-v", "brief", "-s", "Go:*", "chromium:F", "libc:F", "DEBUG:F", "AndroidRuntime:E", "am_proc_start:I"]


def brief(lines):
    """logcat -v brief's lines as (tag, pid, text), without its own headings."""
    return [(m.group(1), int(m.group(2)), m.group(3)) for m in map(BRIEF.match, lines) if m]


# A crash report's own header, under DEBUG: "pid: 4958, tid: 4975, name: CrRendererMain  >>> dev.x:sandboxed_process0 <<<".
REPORT = re.compile(r"^pid: (\d+), .*>>> (\S+) <<<")


def phone_crashes(entries, package, asked):
    """Each crash of package's processes, renderers included, that Android logged, with the lines
    under it. A signal is libc's "Fatal signal", which cuts the process's name short, so the name
    comes from am_proc_start, by pid; or the crash report's header, under DEBUG, which is all a
    sandboxed renderer leaves. A Java exception is AndroidRuntime's "FATAL EXCEPTION". asked holds
    the pids the run crashed itself, each good for one crash, and a process that logged one of
    CHROMIUM_ASKED's lines was asked to as well. A run that saw none of package's processes start
    can't tell, and says so."""
    entries, asked = list(entries), list(asked)
    ours = lambda name: name == package or name.startswith(package + ":")
    started, dead, found, seen = {}, set(), [], False
    for i, (tag, pid, text) in enumerate(entries):
        report = REPORT.match(text) if tag == "DEBUG" else None
        if tag == "am_proc_start":  # [user,pid,uid,process,type,component]
            fields = text.strip("[]").split(",")
            started[int(fields[1])] = fields[3]
            dead.discard(int(fields[1]))
            seen = seen or ours(fields[3])
        elif tag == "chromium":
            m = CHROMIUM_FATAL.search(text)
            if m and m.group(1) in CHROMIUM_ASKED:
                asked.append(pid)
        elif report or tag == "libc" and text.startswith("Fatal signal"):
            died = int(report.group(1) if report else re.search(r"\bpid (\d+)", text).group(1))
            name = report.group(2) if report else started.get(died, "")
            if died in dead or not ours(name):
                continue
            dead.add(died)
            if died in asked:
                asked.remove(died)
                continue
            stack = [t for g, _, t in entries[i + 1:i + 80] if g == "DEBUG"]
            found.append("\n".join(["%s: %s" % (name, text)] + stack[:40]))
        elif tag == "AndroidRuntime" and text.startswith("FATAL EXCEPTION"):
            under = [t for g, p, t in entries[i:i + 60] if (g, p) == (tag, pid)]
            process = re.search(r"Process: ([^,\s]+)", "\n".join(under[:3]))
            if process and ours(process.group(1)):
                found.append("\n".join(["%s: %s" % (process.group(1), under[0])] + under[1:40]))
    return found if seen else ["the log shows no process of %s starting, so a crash would go unseen" % package]
