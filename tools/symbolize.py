#!/usr/bin/env python3
"""Turns a report's crash frames into functions, files and lines (docs/crash-and-error-reports.md).

A report's crash dumps name each frame of the thread that crashed by module and offset, as the
app ships its libraries stripped:

    #03 0x00000071a2c4f1d0 libproject_b_content.so+0x4c1f1d0 (9f2c...)

This finds each module, unstripped, in the build folders given (an Android build's
lib.unstripped, a published version's symbols folder, the Mac's or Linux's out folder), and asks Chromium's llvm-symbolizer for each
offset. A module whose build id differs from the frame's is said so, and left as it is: only
the build the report came from has the right symbols.

    python3 tools/symbolize.py report.txt out/android-arm64 [more build folders]
"""

import os
import re
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SYMBOLIZER = os.path.join(ROOT, "chromium", "src", "third_party", "llvm-build", "Release+Asserts", "bin",
                          "llvm-symbolizer")
FRAME = re.compile(r"^(\s*#\d+ 0x[0-9a-f]+ )(\S+)\+0x([0-9a-f]+)(?: \(([0-9a-f]+)\))?\s*$")


def find_module(name, folders):
    """The module's unstripped file in one of folders: in lib.unstripped first, then the Mac's
    official out folder's name.unstripped, then the name itself."""
    for folder in folders:
        for candidate in (os.path.join(folder, "lib.unstripped", name), os.path.join(folder, name + ".unstripped"),
                          os.path.join(folder, name)):
            if os.path.isfile(candidate):
                return candidate
    return None


def build_id(path):
    """The module's GNU build id, as crashpad gives it, or "" where readelf can't say."""
    try:
        out = subprocess.run(["readelf", "-n", path], capture_output=True, text=True, timeout=30).stdout
    except (OSError, subprocess.TimeoutExpired):
        return ""
    m = re.search(r"Build ID: ([0-9a-f]+)", out)
    return m.group(1) if m else ""


def main():
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    report, folders = sys.argv[1], sys.argv[2:]
    found = {}
    for line in open(report, encoding="utf-8", errors="replace"):
        line = line.rstrip("\n")
        m = FRAME.match(line)
        if not m:
            print(line)
            continue
        name, offset, want = m.group(2), m.group(3), m.group(4) or ""
        if name not in found:
            found[name] = find_module(name, folders)
        path = found[name]
        if path is None:
            print(line + "  (no unstripped " + name + " in the folders given)")
            continue
        have = build_id(path)
        if want and have and want != have:
            print(line + "  (" + name + " in the folders given is another build: " + have + ")")
            continue
        out = subprocess.run([SYMBOLIZER, "--obj=" + path, "--inlines", "--pretty-print", "0x" + offset],
                             capture_output=True, text=True).stdout.strip()
        print(line)
        for symbol in out.splitlines():
            if symbol.strip():
                print("        " + symbol.strip())


if __name__ == "__main__":
    main()
