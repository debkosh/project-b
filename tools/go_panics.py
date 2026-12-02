"""Crashes in an app's output, which every real-app driver fails a run on: a nil pointer at
quit sat in gate-sy's log while every check passed (2026-12-02). Go's panics and fatal errors,
and Chromium's FATAL lines, each with the lines under it."""

import re

# The one Go panic a run asks for: check_basics' Go crash area panics over DevTools.
ASKED = ("panic: ProjectB.panic, asked for over DevTools",)

# Chromium's FATAL lines a run may have, by the file that logs them, and why.
CHROMIUM_ASKED = {
    # The crash parts crash a page's renderer on purpose, through a debug URL.
    "third_party/blink/common/chrome_debug_urls.cc": "a renderer crashed on purpose",
    # Dangling pointers found at exit: platforms' to fix. Remove this line once it lands.
    "base/allocator/partition_alloc_support.cc": "dangling pointers at exit, platforms' to fix",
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
