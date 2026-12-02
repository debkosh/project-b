#!/usr/bin/env python3
"""Checks that memory crossing between the Go core and the adapter goes back to the allocator
that made it (engine/abi/pb_abi.h, docs/fragility.md, "A crash report freed by the wrong
allocator"). On Android the content library's malloc is Chromium's own allocator and Go's is
the C library's, and each one's free aborts on the other's pointer. So:

- Go frees what a PBEngineCalls function returned with that table's free_string, never C.free:
  a variable assigned from a C call given e.calls must not reach C.free.
- The adapter frees what Go returned with PBGoCalls' free, Go().free, never free(): the only
  bare free() in the adapter is its own free_string, CallFreeString.

engine/android/*.c is left out: it builds into its own small library, whose malloc is the C
library's, as Go's is. Run with --self-test to see each rule catch what it is for.
"""

import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# The adapter's own frees, by file: the one function that frees what the adapter made.
ADAPTER_FREES = {"engine/browser/engine.cc": "CallFreeString"}

GO_FROM_ENGINE = re.compile(r"\b(\w+)\s*:?=\s*C\.\w+\(\s*e\.calls\b")
GO_C_FREE = re.compile(r"\bC\.free\(\s*unsafe\.Pointer\(\s*(\w+)\s*\)\s*\)")
CC_FREE = re.compile(r"(?<![\w.>:])(?:std::)?free\(")
CC_FUNCTION = re.compile(r"^[A-Za-z_][\w:<>,\s\*&]*?\b(\w+)\([^;]*$")


def go_problems(path, text):
    """Each C.free in a Go function of a pointer a PBEngineCalls function returned."""
    out = []
    # A function at a time: from one top-level func to the next.
    for chunk in re.split(r"(?m)^func ", text):
        from_engine = set(GO_FROM_ENGINE.findall(chunk))
        for m in GO_C_FREE.finditer(chunk):
            if m.group(1) in from_engine:
                out.append("%s: C.free of %s, which the adapter made: free it with free_string" % (path, m.group(1)))
    return out


def cc_problems(path, text):
    """Each bare free() in the adapter outside its own free_string."""
    out = []
    allowed = ADAPTER_FREES.get(path)
    function = None
    for n, line in enumerate(text.splitlines(), 1):
        if not line.startswith((" ", "\t", "}", "#", "/")):
            m = CC_FUNCTION.match(line)
            if m:
                function = m.group(1)
        code = line.split("//")[0]
        if CC_FREE.search(code) and function != allowed:
            out.append("%s:%d: free() in the adapter: free Go's memory with Go().free, "
                       "and keep the adapter's own in std::string or std::unique_ptr" % (path, n))
    return out


def check_tree():
    problems = []
    for top, ext, check in (("core", (".go",), go_problems),
                            ("engine", (".cc", ".mm", ".h"), cc_problems)):
        for folder, dirs, files in os.walk(os.path.join(ROOT, top)):
            dirs[:] = [d for d in dirs if d not in ("vendor", "node_modules", "testdata")
                       and os.path.relpath(os.path.join(folder, d), ROOT) not in ("engine/android", "engine/abi")]
            for name in files:
                if not name.endswith(ext) or name.endswith("_test.go"):
                    continue
                path = os.path.join(folder, name)
                rel = os.path.relpath(path, ROOT)
                with open(path, encoding="utf-8", errors="replace") as f:
                    problems += check(rel, f.read())
    return problems


def self_test():
    bad_go = '''func (e *nativeEngine) CrashDumps(newest int) string {
\ttext := C.call_crash_dumps(e.calls, C.int32_t(newest))
\tdefer C.free(unsafe.Pointer(text))
\treturn C.GoString(text)
}
'''
    good_go = '''func (e *nativeEngine) WriteClipboard(text string) {
\tcs := C.CString(text)
\tdefer C.free(unsafe.Pointer(cs))
\tC.call_write_clipboard(e.calls, cs, C.size_t(len(text)))
}
'''
    bad_cc = '''void Stats() {
  char* go = Go().go_stats();
  std::string go_stats(go);
  free(go);
}
'''
    good_cc = '''void CallFreeString(char* s) {
  free(s);
}
'''
    results = [
        ("Go's C.free of the adapter's string is caught", len(go_problems("x.go", bad_go)) == 1),
        ("Go's C.free of its own C.CString passes", go_problems("x.go", good_go) == []),
        ("the adapter's free() of Go's string is caught", len(cc_problems("x.cc", bad_cc)) == 1),
        ("the adapter's own free_string passes", cc_problems("engine/browser/engine.cc", good_cc) == []),
    ]
    for name, ok in results:
        print("%s %s" % ("ok  " if ok else "FAIL", name))
    return all(ok for _, ok in results)


def main():
    ok = self_test()
    problems = check_tree()
    for p in problems:
        print("FAIL " + p)
    if not problems:
        print("ok   no memory crosses between Go and the adapter to the wrong free")
    return 0 if ok and not problems else 1


if __name__ == "__main__":
    sys.exit(main())
