#!/usr/bin/env python3
"""engine/build_go.py's mirror: the copy our own library sources build from, whose files change
time only when their bytes do, whatever times the checkout gives them."""
import os
import shutil
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import build_go  # noqa: E402

failed = 0


def check(name, ok, detail=""):
    global failed
    print(("ok   " if ok else "FAIL ") + name + ("" if ok else f" -> {detail}"))
    failed += not ok


def write(path, text, when):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(text)
    os.utime(path, (when, when))


top = tempfile.mkdtemp()
src, dst = os.path.join(top, "src"), os.path.join(top, "dst")
old, older = 1_000_000_000, 900_000_000
write(os.path.join(src, "a.cpp"), "one", old)
write(os.path.join(src, "sub", "b.h"), "two", old)
write(os.path.join(src, "gone.cpp"), "three", old)
write(os.path.join(src, "target", "big.o"), "cargo's", old)
build_go.mirror(src, dst, skip=("target",))
check("the first mirror copies every file", sorted(os.listdir(dst)) == ["a.cpp", "gone.cpp", "sub"], os.listdir(dst))
check("a skipped top-level folder stays out", not os.path.exists(os.path.join(dst, "target")))
for root, _, files in os.walk(dst):
    for name in files:
        os.utime(os.path.join(root, name), (old, old))

# Another checkout: a.cpp's bytes differ but its time is older than the last build's, as a
# checkout made earlier than another's build has; gone.cpp is gone; b.h is the same.
write(os.path.join(src, "a.cpp"), "one, changed", older)
os.remove(os.path.join(src, "gone.cpp"))
os.utime(os.path.join(src, "sub", "b.h"), (older, older))
build_go.mirror(src, dst, skip=("target",))
a = os.path.join(dst, "a.cpp")
check("a changed file is rewritten with its new bytes", open(a).read() == "one, changed", open(a).read())
check("and gets a time newer than the last build, though the checkout's is older", os.stat(a).st_mtime > old, os.stat(a).st_mtime)
check("an unchanged file keeps its time, so nothing rebuilds for it", os.stat(os.path.join(dst, "sub", "b.h")).st_mtime == old)
check("a file gone from the checkout goes from the copy", not os.path.exists(os.path.join(dst, "gone.cpp")))

os.chmod(os.path.join(src, "sub", "b.h"), 0o755)
build_go.mirror(src, dst, skip=("target",))
b = os.path.join(dst, "sub", "b.h")
check("a file made executable is rewritten with its mode", os.stat(b).st_mode & 0o111 and os.stat(b).st_mtime > old)
os.remove(os.path.join(src, "sub", "b.h"))
build_go.mirror(src, dst, skip=("target",))
check("a folder left empty goes too", not os.path.exists(os.path.join(dst, "sub")))

# A build folder copied from another out folder: CMake refuses its cache, so it starts again.
here = os.path.join(top, "sky", "build")
os.makedirs(here)
with open(os.path.join(here, "CMakeCache.txt"), "w") as f:
    f.write("# This is the CMakeCache file.\nCMAKE_CACHEFILE_DIR:INTERNAL=" + os.path.join(top, "pb", "build") + "\n")
check("a build folder whose cache names another folder was made elsewhere", build_go.made_elsewhere(here))
with open(os.path.join(here, "CMakeCache.txt"), "w") as f:
    f.write("CMAKE_CACHEFILE_DIR:INTERNAL=" + here + "\n")
check("one whose cache names itself was not", not build_go.made_elsewhere(here))
check("nor one with no cache yet", not build_go.made_elsewhere(os.path.join(top, "new", "build")))

shutil.rmtree(top)
sys.exit(1 if failed else 0)
