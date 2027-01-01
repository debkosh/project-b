#!/usr/bin/env python3
"""The licences of what the app ships beside Chromium, for Settings' "Open source licences"
(docs/licences.md): the Go modules, the shells' npm packages, the blocker's Rust crates, the
translation library's sources, the document viewer, and the files kept in this repo.

    tools/licences.py           writes core/licences/ours/ again, after a dependency changes
    tools/licences.py --check   fails when something shipped has no licence there

What is shipped is read from what the build reads: go list, package-lock.json, Cargo.lock,
core/translate/lib/sources.json, core/documents/LICENSES.txt and git's own list of files. The
texts come from the same places: Go's module cache, shell/node_modules, cargo's registry and
the translation library's sources as the Mac's release build fetched them (--translate names
another folder). The check reads no text again, so it needs none of those sources.

Chromium's own list is made by Chromium (engine/chromium_licences.py)."""

import argparse
import fnmatch
import glob
import hashlib
import json
import os
import re
import subprocess
import sys
import tomllib

ROOT = os.path.dirname(os.path.dirname(os.path.realpath(__file__)))
OURS = os.path.join(ROOT, "core/licences/ours")
LICENCE = re.compile(r"^(licen[cs]e|copying|notice|unlicense|patents)([-._].*)?$", re.I)

# Every file in the repo that someone else made and the app carries, by the name its licence has
# on the page: where it is, its home, and the file with its licence. A file of one of these
# kinds that no line names fails the check.
KINDS = ("*.woff2", "*.woff", "*.ttf", "*.otf", "*.wasm", "*.jar", "*.aar", "*.so", "*.a", "*.tgz")
FILES = [
    ("Space Grotesk", "", "https://github.com/floriankarsten/space-grotesk",
     ["shell/src/apps/shell/mnshell/fonts/space-grotesk-*.woff2"], "shell/src/apps/shell/mnshell/fonts/space-grotesk-OFL.txt"),
    ("Space Mono", "", "https://github.com/googlefonts/spacemono",
     ["shell/src/apps/shell/mnshell/fonts/space-mono-*.woff2"], "shell/src/apps/shell/mnshell/fonts/space-mono-OFL.txt"),
    ("ProcessPhoenix", "3.0.0", "https://github.com/JakeWharton/ProcessPhoenix",
     ["engine/android/third_party/process_phoenix/*"], "engine/android/third_party/process_phoenix/LICENSE"),
    ("ZXing Android Embedded", "4.3.0", "https://github.com/journeyapps/zxing-android-embedded",
     ["engine/android/third_party/zxing/zxing-android-embedded-*"], "engine/android/third_party/zxing/LICENSE"),
    ("ZXing", "3.4.1", "https://github.com/zxing/zxing",
     ["engine/android/third_party/zxing/core-*.jar"], "engine/android/third_party/zxing/LICENSE"),
    ("DuckDuckGo Autofill's field matching", "", "https://github.com/duckduckgo/duckduckgo-autofill",
     ["core/forms/page/matching.gen.js"], "core/forms/page/matching/LICENSE"),
    ("Browser logos on the import page", "", "https://commons.wikimedia.org",
     ["shell/src/ui/logos/*"], "shell/src/ui/logos/README.md"),
]
# Named by another list: the document viewer's (documents) and the shells' (npm).
ELSEWHERE = ["core/documents/viewer/*", "shell/vendor/*.tgz"]

# What libpbtranslate compiles, from its sources' folder: name, home, and the file with the
# licence, or the source file whose first comment is it. write compares these with what the
# build compiled, so a part Bergamot adds is named here or stops it.
M = "bergamot-translator/3rd_party/marian-dev"
T = M + "/src/3rd_party"
TRANSLATE = [
    ("Bergamot Translator", "https://github.com/browsermt/bergamot-translator", "bergamot-translator/LICENSE"),
    ("Marian", "https://github.com/browsermt/marian-dev", M + "/LICENSE.md"),
    ("ssplit-cpp", "https://github.com/browsermt/ssplit-cpp", "bergamot-translator/3rd_party/ssplit-cpp/LICENSE.md"),
    ("PCRE2", "https://github.com/PCRE2Project/pcre2", "bergamot-translator/3rd_party/ssplit-cpp/src/3rd-party/pcre2-10.39/LICENCE"),
    ("CLD2", "https://github.com/CLD2Owners/cld2", "cld2/LICENSE"),
    ("SentencePiece", "https://github.com/google/sentencepiece", T + "/sentencepiece/LICENSE"),
    ("Abseil, in SentencePiece", "https://github.com/abseil/abseil-cpp", T + "/sentencepiece/third_party/absl/LICENSE"),
    ("Darts-clone", "https://github.com/s-yata/darts-clone", T + "/sentencepiece/third_party/darts_clone/LICENSE"),
    ("esaxx", "https://github.com/hillbig/esaxx", T + "/sentencepiece/third_party/esaxx/LICENSE"),
    ("Protocol Buffers, in SentencePiece", "https://github.com/protocolbuffers/protobuf", T + "/sentencepiece/third_party/protobuf-lite/LICENSE"),
    ("intgemm", "https://github.com/kpu/intgemm", T + "/intgemm/LICENSE"),
    ("ruy", "https://github.com/google/ruy", T + "/ruy/LICENSE"),
    ("cpuinfo", "https://github.com/pytorch/cpuinfo", T + "/ruy/third_party/cpuinfo/LICENSE"),
    ("simd_utils", "https://github.com/JishinMaster/simd_utils", T + "/simd_utils/LICENSE"),
    ("yaml-cpp", "https://github.com/jbeder/yaml-cpp", T + "/yaml-cpp/LICENSE"),
    ("spdlog", "https://github.com/gabime/spdlog", T + "/spdlog/LICENSE"),
    ("CLI11", "https://github.com/CLIUtils/CLI11", T + "/CLI/LICENSE"),
    ("Pathie", "https://github.com/Quintus/pathie-cpp", T + "/pathie-cpp/LICENSE"),
    ("zstr", "https://github.com/mateidavid/zstr", T + "/zstr/LICENSE"),
    ("phf", "https://github.com/wahern/phf", T + "/phf/LICENSE"),
    ("Faiss", "https://github.com/facebookresearch/faiss", T + "/faiss/LICENSE"),
    ("mio", "https://github.com/mandreyel/mio", T + "/mio/LICENSE"),
    ("cnpy", "https://github.com/rogersce/cnpy", T + "/cnpy/LICENSE"),
    ("zlib, in Marian", "https://zlib.net", T + "/zlib/zlib.h"),
    ("umHalf", "https://github.com/acgessler/half_float", T + "/half_float/umHalf.h"),
    ("ThreadPool", "https://github.com/progschj/ThreadPool", T + "/threadpool.h"),
    ("sse_mathfun", "http://gruntthepeon.free.fr/ssemath/", T + "/sse_mathfun.h"),
    ("avx_mathfun", "http://software-lisc.fbk.eu/avx_mathfun/", T + "/avx_mathfun.h"),
]
# Marian's own, or made for it, under Marian's licence: ExceptionWithCallStack is Microsoft's,
# under the MIT licence its LICENSE.md holds for it.
MARIANS = {"any_type.h", "onnx", "ExceptionWithCallStack.h", "ExceptionWithCallStack.cpp"}


def run(args, cwd, **env):
    return subprocess.run(args, cwd=os.path.join(ROOT, cwd), env={**os.environ, **env}, check=True,
                          stdout=subprocess.PIPE, text=True).stdout


def read(path):
    with open(path, encoding="utf-8", errors="replace") as f:
        return f.read()


def go_modules():
    """Each Go module the core links on any platform: {(name, version): its packages' folders}."""
    found = {}
    for goos in ("darwin", "linux", "android"):
        out = run(["go", "list", "-mod=mod", "-tags", "sqlite_fts5", "-deps", "-f",
                   "{{with .Module}}{{if and (not .Main) (not .Replace)}}{{.Path}}\t{{.Version}}\t{{.Dir}}\t{{$.Dir}}{{end}}{{end}}",
                   "./cmd/lib"], "core", GOOS=goos, GOARCH="arm64", CGO_ENABLED="1")
        for line in filter(None, out.splitlines()):
            path, version, top, folder = line.split("\t")
            found.setdefault((path, version), (top, set()))[1].add(folder)
    return found


def npm_packages():
    """Each npm package the shells are built on, those only the build uses left out."""
    lock = json.loads(read(os.path.join(ROOT, "shell/package-lock.json")))["packages"]
    return {(k.split("node_modules/")[-1], v["version"]): k for k, v in lock.items() if k and not v.get("dev")}


def crates():
    """Each crate libpbblock is built from, on any platform."""
    cargo = os.path.expanduser("~/.cargo/bin")
    out = run(["cargo", "tree", "--locked", "-e", "normal", "--prefix", "none", "--target", "all",
               "--format", "{p}\t{l}\t{r}"], "core/blocking/lib", PATH=cargo + ":" + os.environ["PATH"])
    found = {}
    for line in out.splitlines():
        package, licence, home = (line + "\t\t").split("\t")[:3]
        name, version = package.split()[:2]
        if name != "pbblock":
            found[(name, version[1:])] = (licence, home.removesuffix(" (*)"))
    return found


def viewer_parts():
    """Each part of the document viewer, from its own file: {name: licence}."""
    text = read(os.path.join(ROOT, "core/documents/LICENSES.txt"))
    bar = "=" * 78
    names = [n for n in text.split(bar)[0].split("\n\n")[1].splitlines() if n]
    pieces = re.split(rf"^{bar}\n(.+)\n{bar}\n", text, flags=re.M)
    found = dict(zip(pieces[1::2], (t.strip("\n") for t in pieces[2::2])))
    if list(found) != names:
        sys.exit("FAIL core/documents/LICENSES.txt names parts it has no licence for, or the other way round: "
                 + ", ".join(sorted(set(names) ^ set(found))))
    return found


def pins():
    return {s["path"]: s["commit"] for s in json.loads(read(os.path.join(ROOT, "core/translate/lib/sources.json")))["sources"]}


def rust_version():
    return tomllib.loads(read(os.path.join(ROOT, "core/blocking/lib/rust-toolchain.toml")))["toolchain"]["channel"]


def unnamed_files():
    """Files in the repo that someone else made, as their kind says, and no line above names."""
    tracked = run(["git", "ls-files", "-co", "--exclude-standard", "shell", "core", "engine", "oskit", "browserdata"], ".").splitlines()
    named = [p for f in FILES for p in f[3]] + ELSEWHERE
    others = [f for f in tracked if "/testdata/" not in f and
              (any(fnmatch.fnmatch(f, k) for k in KINDS) or "/third_party/" in f or "/ui/logos/" in f)]
    return [f for f in others if not any(fnmatch.fnmatch(f, p) for p in named)
            and not re.search(r"/third_party/[^/]+/(README\.md|LICENSE)$", f)]


def shipped():
    """Everything the app ships that the page must name, as (where from, name, version)."""
    names = {("Go", *k) for k in go_modules()}
    names |= {("npm", *k) for k in npm_packages()}
    names |= {("Rust", *k) for k in crates()}
    names |= {("viewer", n, "") for n in viewer_parts()}
    names |= {("translate", t[0], "") for t in TRANSLATE}
    names |= {("file", f[0], f[1]) for f in FILES}
    names |= {("toolchain", "Go", ""), ("toolchain", "Rust's standard library", rust_version())}
    return names


def files_licences(folder):
    return [os.path.join(folder, n) for n in sorted(os.listdir(folder)) if LICENCE.match(n) and os.path.isfile(os.path.join(folder, n))]


def first_comment(path):
    """The comment with the copyright at the top of a source file, without its marks."""
    comment = next(c for c in re.findall(r"/\*.*?\*/", read(path), re.S) if "opyright" in c)
    return "\n".join(re.sub(r"^ \* ?", "", line) for line in comment[2:-2].splitlines()).strip("\n")


def same_as(licence, authors, known):
    """The text of a licence a package names and holds no file of: another package's file of the
    same one, or the MIT licence with its authors."""
    if "MIT" in licence:
        mit = read(os.path.join(ROOT, "LICENSE"))
        return re.sub(r"^Copyright .*$", "Copyright (c) " + (", ".join(authors) or "its authors"), mit, count=1, flags=re.M)
    return known[licence]


def compiled_parts(src):
    """The folders of Marian's 3rd_party the build compiled from, from its own record."""
    ninja = os.path.join(src, "../../../../third_party/ninja/ninja")
    deps = run([ninja, "-C", os.path.join(src, "../build"), "-t", "deps"], ".")
    return {m for m in re.findall(r"marian-dev/src/3rd_party/([^/\s]+)", deps)}


def write(src):
    parts, texts = [], {}

    def add(origin, name, version, url, text):
        text = text.replace("\r\n", "\n").strip("\n") + "\n"
        if len(text) < 40:
            sys.exit(f"FAIL {name} {version}: its licence is empty")
        key = hashlib.sha256(text.encode()).hexdigest()[:16] + ".txt"
        texts[key] = text
        parts.append({"name": name, "version": version, "url": url, "text": key, "from": origin})

    def joined(paths, name):
        if not paths:
            sys.exit(f"FAIL {name} has no licence file: say in tools/licences.py where its licence is")
        return "\n\n".join(dict.fromkeys(read(p).strip("\n") for p in paths))

    for (name, version), (top, folders) in go_modules().items():
        paths = []
        for folder in sorted(folders | {top}):
            while len(folder) >= len(top):
                paths += files_licences(folder)
                folder = os.path.dirname(folder)
        add("Go", name, version, "https://pkg.go.dev/" + name, joined(dict.fromkeys(paths), name))
    goroot = run(["go", "env", "GOROOT"], "core").strip()
    add("toolchain", "Go", "", "https://go.dev", read(next(p for p in (goroot + "/LICENSE", goroot + "/../LICENSE") if os.path.exists(p))))

    for (name, version), folder in npm_packages().items():
        folder = os.path.join(ROOT, "shell", folder)
        package = json.loads(read(folder + "/package.json"))
        if package["version"] != version:
            sys.exit(f"FAIL shell/node_modules has {name} {package['version']}, not the lock's {version}: tools/shell-npm-ci.sh")
        author = package.get("author", "")
        author = author.get("name", "") if isinstance(author, dict) else re.sub(r"\s*[<(].*", "", author)
        paths = files_licences(folder)
        add("npm", name, version, "https://www.npmjs.com/package/" + name,
            joined(paths, name) if paths else same_as(package["license"], [author] if author else [], {}))

    registry = glob.glob(os.path.expanduser("~/.cargo/registry/src/*"))
    bare, known = [], {}
    for (name, version), (licence, home) in crates().items():
        folder = next(d for d in (f"{r}/{name}-{version}" for r in registry) if os.path.isdir(d))
        url = home or "https://crates.io/crates/" + name
        paths = files_licences(folder)
        # Where a crate offers the MIT licence among others, that is the one we take it under.
        mit = [p for p in paths if "MIT" in os.path.basename(p).upper()]
        if not paths:
            authors = tomllib.loads(read(folder + "/Cargo.toml"))["package"].get("authors", [])
            bare.append((name, version, url, licence, [re.sub(r"\s*<.*", "", a) for a in authors]))
            continue
        text = joined(mit if mit and "OR" in licence.upper().replace("/", " OR ").split() else paths, name)
        known.setdefault(licence, text)
        add("Rust", name, version, url, text)
    known["Apache-2.0"] = read(os.path.join(ROOT, "engine/android/third_party/zxing/LICENSE"))
    for name, version, url, licence, authors in bare:
        add("Rust", name, version, url, same_as(licence, authors, known))
    rust = os.path.expanduser(f"~/.rustup/toolchains/{rust_version()}-aarch64-apple-darwin/share/doc/rust")
    rust_texts = [p for p in (rust + "/COPYRIGHT", rust + "/LICENSE-MIT", rust + "/LICENSE-APACHE") if os.path.exists(p)]
    add("toolchain", "Rust's standard library", rust_version(), "https://www.rust-lang.org",
        joined(rust_texts, "Rust") if rust_texts else same_as("MIT", ["The Rust Project Contributors"], {}))

    for name, text in viewer_parts().items():
        add("viewer", name, "", "", text)

    for path, commit in pins().items():
        stamp = os.path.join(src, path, ".pb-source")
        if not os.path.exists(stamp) or read(stamp).split()[0] != commit:
            sys.exit(f"FAIL {src} doesn't have {path} at {commit}: build the Mac's release build first, or name one with --translate")
    listed = {p[len(T) + 1:].split("/")[0] for _, _, p in TRANSLATE if p.startswith(T)} | MARIANS
    missing = compiled_parts(src) - listed
    if missing:
        sys.exit("FAIL libpbtranslate compiles parts tools/licences.py doesn't name: " + ", ".join(sorted(missing)))
    for name, url, path in TRANSLATE:
        full = os.path.join(src, path)
        add("translate", name, "", url, first_comment(full) if path.endswith(".h") else read(full))

    for name, version, url, _, licence in FILES:
        add("file", name, version, url, read(os.path.join(ROOT, licence)))

    parts.sort(key=lambda p: (p["name"].lower().lstrip("@"), p["version"]))
    os.makedirs(OURS + "/texts", exist_ok=True)
    for old in os.listdir(OURS + "/texts"):
        if old not in texts:
            os.remove(os.path.join(OURS, "texts", old))
    for key, text in texts.items():
        with open(os.path.join(OURS, "texts", key), "w") as f:
            f.write(text)
    with open(OURS + "/parts.json", "w") as f:
        f.write('{"pins": ' + json.dumps(pins()) + ',\n"parts": [\n'
                + ",\n".join(json.dumps(p, ensure_ascii=False) for p in parts) + "\n]}\n")
    print(f"ok   {len(parts)} parts, {len(texts)} texts, {sum(len(t) for t in texts.values()) // 1024} KB, in core/licences/ours")


def faults(have, want, texts, unnamed, pinned):
    """What is wrong with the list have, for what is shipped, want: one line each."""
    listed = {(p["from"], p["name"], p["version"]) for p in have["parts"]}
    out = [f"{name} {version} ({origin}) is shipped and its licence isn't listed".replace("  ", " ") for origin, name, version in sorted(want - listed)]
    out += [f"{name} {version} ({origin}) is listed and no longer shipped".replace("  ", " ") for origin, name, version in sorted(listed - want)]
    out += [f"{p['name']} has no licence text ({p['text']})" for p in have["parts"] if not texts.get(p["text"], "").strip()]
    out += [f"{f} is someone else's and tools/licences.py doesn't name it" for f in unnamed]
    if have["pins"] != pinned:
        out.append("the translation library's sources moved (core/translate/lib/sources.json) and its licences weren't read again")
    return out


def check():
    texts = {n: read(os.path.join(OURS, "texts", n)) for n in os.listdir(OURS + "/texts")}
    have = json.loads(read(OURS + "/parts.json"))
    wrong = faults(have, shipped(), texts, unnamed_files(), pins())
    for line in wrong:
        print("FAIL " + line)
    if wrong:
        sys.exit("FAIL run tools/licences.py and commit core/licences/ours (docs/licences.md)")
    print(f"ok   the licence of each of {len(have['parts'])} shipped parts is listed")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--translate", default=os.path.join(ROOT, "chromium/src/out/rel/pbtranslate/src"))
    args = parser.parse_args()
    check() if args.check else write(os.path.realpath(args.translate))
