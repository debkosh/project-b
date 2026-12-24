#!/usr/bin/env python3
"""readdress.py <file in> <file out>: a copy of the Mac's project_b or Android's libcore.so that
asks 127.0.0.1:8177 for its update manifest. Only that one string changes, at the same length.
The copy must be signed again, is for the test machines, and is never published."""
import sys
OLD = b"https://github.com/debkosh/project-b/releases/download/channels/releases.json"
HEAD, TAIL = b"http://127.0.0.1:8177/", b"/releases.json"
NEW = HEAD + b"t" * (len(OLD) - len(HEAD) - len(TAIL)) + TAIL
assert len(NEW) == len(OLD)
if __name__ == "__main__":
    data = open(sys.argv[1], "rb").read()
    assert data.count(OLD) == 1, f"the address is there {data.count(OLD)} times"
    out = data.replace(OLD, NEW)
    assert len(out) == len(data) and sum(a != b for a, b in zip(data, out)) <= len(OLD)
    open(sys.argv[2], "wb").write(out)
    print(NEW.decode())
