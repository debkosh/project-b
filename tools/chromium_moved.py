#!/usr/bin/env python3
"""What our engine uses of Chromium that another version moved, read from two source trees;
no build needed. tools/chromium-upgrade.sh check runs it before the shared tree moves
(docs/chromium-upgrade.md).

    python3 tools/chromium_moved.py <old src> <new src>

It reads every Chromium header, Java class and GN target engine/ names, and lists

  - those the new tree no longer has, with the same-named file elsewhere when there is one;
  - in the headers and classes that changed, each declaration whose own name engine/ uses
    that went, and each that reads differently now, as it was and as it is.

The second is a guess at what won't compile, not a proof: a name like Create or Start may be
another class's, and what our code reaches through a header it doesn't name isn't read.
A path neither tree has (v8 and other dependencies, in their own repositories) is counted,
not checked. Exits 1 when something we name is gone,
a file or a declaration.
"""

import collections
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.realpath(__file__)))
ENGINE = os.path.join(ROOT, "engine")
# Words before a ( that declare nothing.
NOT_NAMES = {"if", "for", "while", "switch", "return", "sizeof", "decltype", "requires", "defined", "operator"}


def engine_files():
    for root, _, files in os.walk(ENGINE):
        for n in files:
            yield os.path.join(root, n)


def read(path):
    with open(path, errors="replace") as f:
        return f.read()


def apart(src, path):
    """Whether path is in a repository of its own, which src, a copy of chromium/src alone,
    doesn't hold: its top folder isn't there, or for third_party and tools the one below."""
    top = path.split("/")[:2 if path.startswith(("third_party/", "tools/")) else 1]
    return top[0] if not os.path.isdir(os.path.join(src, *top)) else ""


def code(text):
    """text without comments and preprocessor lines."""
    text = re.sub(r"/\*.*?\*/", "", text, flags=re.S)
    return "\n".join(re.sub(r"//.*", "", s) for s in text.split("\n") if not s.lstrip().startswith("#"))


def declarations(text):
    """What text declares, by name: each function, type, enumerator and constant's set of
    declarations, each on one line with its spaces squeezed."""
    found = collections.defaultdict(set)
    for s in re.split(r"[;{}]", code(text)):
        s = re.sub(r"\s+", " ", re.sub(r"\b(public|private|protected):", " ", s)).strip().replace("( ", "(")
        if not s or s.startswith(("import ", "package ", "return ", "friend ")):
            continue
        kind = re.match(r"(?:template ?<.*?> ?)?(?:enum class|enum|class|struct|interface|using|union)\b(?: [A-Z_]+(?:\([^)]*\))?(?= ))* (\w+)", s)
        call = re.search(r"(~?\b\w+) ?\(", re.sub(r"@\w+(\([^)]*\))?|\b[A-Z][A-Z_]+\([^)]*\)", "", s))
        constant = re.search(r"\b(k[A-Z]\w+)\b", s)
        if kind:
            # A type is compared by its name: what it holds is declared on its own.
            found[kind.group(1)].add("type " + kind.group(1))
        elif call and call.group(1) not in NOT_NAMES and not re.search(r"=|^,|[.>:]$", s.split(call.group(0))[0]):
            found[call.group(1)].add(s)
        elif constant:
            for k in re.findall(r"\b(k[A-Z]\w+)\b", s):
                found[k].add(k)
    return found


def java_sources(src):
    """Chromium's Java and Kotlin sources by class name, for the folders both trees have."""
    found = {}
    for top in ("base", "build", "components", "content", "device", "media", "mojo", "net", "services", "ui", "url"):
        for root, _, files in os.walk(os.path.join(src, top)):
            if "/java" not in root and "/src" not in root:
                continue
            for n in files:
                if n.endswith((".java", ".kt")):
                    p = os.path.relpath(os.path.join(root, n), src)
                    m = re.search(r"(org/chromium/.*)\.(?:java|kt)$", p)
                    if m:
                        found[m.group(1).replace("/", ".")] = p
    return found


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    old, new = sys.argv[1:]
    words, headers, classes, targets = set(), {}, {}, {}
    for path in engine_files():
        where = os.path.relpath(path, ROOT)
        if path.endswith((".cc", ".h", ".mm", ".java", ".kt", ".mojom")):
            text = read(path)
            words.update(re.findall(r"\w+", code(text)))
            for h in re.findall(r'^\s*#(?:include|import) "([^"]+/[^"]+)"', text, re.M):
                headers.setdefault(h, where)
            for c in re.findall(r"^import (?:static )?(org\.chromium\.[\w.]+?)(?:\.[a-z_A-Z]\w*)?;?$", text, re.M):
                classes.setdefault(c, where)
            for c in re.findall(r"^import (?:static )?(org\.chromium\.[\w.]+);?$", text, re.M):
                classes.setdefault(c, where)
        elif path.endswith((".gn", ".gni")):
            for t in re.findall(r'"//([\w/.-]+(?::[\w.-]+)?)"', re.sub(r"#.*", "", read(path))):
                targets.setdefault(t, where)

    gone, went, reads, unseen = [], [], [], collections.Counter()

    def compare(path, now):
        a, b = declarations(read(os.path.join(old, path))), declarations(read(os.path.join(new, now)))
        for name in sorted(set(a) & words):
            if name not in b:
                went.append("%s: %s" % (now, sorted(a[name])[0][:200]))
            elif a[name] - b[name] and "(" in "".join(a[name]):
                reads.append((now, sorted(a[name] - b[name]), sorted(b[name] - a[name])))

    for h, where in sorted(headers.items()):
        if h.startswith("project_b/"):
            continue
        # A generated header is checked through what it is generated from.
        source = re.sub(r"\.mojom(-\w+)*\.h$", ".mojom", h)
        was, now = (os.path.exists(os.path.join(t, source)) for t in (old, new))
        if was and now:
            compare(source, source)
        elif was and apart(new, source):
            unseen[apart(new, source)] += 1
        elif was:
            gone.append("%s (%s)" % (source, where))
        else:
            unseen["generated or a dependency's"] += 1

    if classes:
        was, now = java_sources(old), java_sources(new)
        for c, where in sorted(classes.items()):
            if c in was and c in now:
                compare(was[c], now[c])
            elif c in was:
                gone.append("%s (%s)" % (c, where))

    for t, where in sorted(targets.items()):
        folder, _, name = t.partition(":")
        if folder.startswith("project_b"):
            continue
        if apart(new, folder):
            unseen[apart(new, folder)] += 1
            continue
        if folder.endswith((".gni", ".gn", ".py")):
            if os.path.exists(os.path.join(old, folder)) and not os.path.exists(os.path.join(new, folder)):
                gone.append("//%s (%s)" % (t, where))
            continue
        name = name or os.path.basename(folder)
        files = [os.path.join(x, folder, "BUILD.gn") for x in (old, new)]
        pattern = r'\(\s*"%s"\s*\)' % re.escape(name)
        if os.path.exists(files[0]) and re.search(pattern, read(files[0])):
            if not os.path.exists(files[1]) or not re.search(pattern, read(files[1])):
                gone.append("//%s (%s)" % (t, where))

    print("engine/ names %d Chromium headers, %d Java classes and %d GN targets." % (
        sum(not h.startswith("project_b/") for h in headers), len(classes), len(targets)))
    if unseen:
        print("Not checked: " + ", ".join("%d %s" % (n, k) for k, n in unseen.most_common()) + ".")
    print("\nDeclarations that read differently, of names engine/ uses:")
    for path, a, b in reads:
        print("  " + path)
        for s in a:
            print("    - " + s[:240])
        for s in b:
            print("    + " + s[:240])
    print("  none" if not reads else "")
    print("Names engine/ uses that the header no longer declares:")
    for s in went:
        print("  " + s)
    print("  none" if not went else "")
    print("Gone:")
    for g in gone:
        print("  " + g)
    print("  none" if not gone else "  Find where each went in the new tree.")
    return 1 if gone or went else 0


if __name__ == "__main__":
    sys.exit(main())
