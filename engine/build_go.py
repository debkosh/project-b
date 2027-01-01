#!/usr/bin/env python3
"""Builds the Go core (core/) for the target GN builds, and writes a depfile: libcore.a, a
c-archive the Mac's main binary links, or libcore.so, which Linux's browser process loads
(engine/app/main_linux.cc) and Android's library links, built with Chromium's own clang and
the target's sysroot (the NDK's for Android, as Chromium's copy of it has no compilers).

    build_go.py <go> <out> <depfile> <target_os> <target_cpu> <the target's own arguments...>

The Mac's own arguments are its deployment target, then the build flags built in, each a Go
build tag. Linux's are clang and the sysroot, then the build flags. Android's are clang, the
NDK, the minimum SDK, the app's version, then the build flags."""

import hashlib
import json
import os
import shutil
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
import chromium_licences

# GN's names for the target, as Go names them.
GOOS = {"mac": "darwin", "linux": "linux", "android": "android"}
GOARCH = {"arm64": "arm64", "x64": "amd64"}

# Rust's names for the target, for libpbblock (core/blocking/lib).
RUST_TRIPLE = {
    ("mac", "arm64"): "aarch64-apple-darwin",
    ("mac", "x64"): "x86_64-apple-darwin",
    ("linux", "arm64"): "aarch64-unknown-linux-gnu",
    ("linux", "x64"): "x86_64-unknown-linux-gnu",
    ("android", "arm64"): "aarch64-linux-android",
}

# What Android serves of the shell's built pages, under shell/dist: our pages, the phone's
# web shell for a narrow window, and the desktop shells it lists for a wide one, the
# registry's "android": true (docs/large-screens.md). Android loads no other shell.
ANDROID_PAGES = ("settings", "downloads", "history", "bookmarks", "welcome", "report", "shell/mwshell", "shell/pbshell")


def build_libunwind(clang, sysroot, min_sdk, src, build_dir):
    """Builds libunwind.a for Android from Chromium's libunwind with its clang, into a folder of
    build_dir, which it returns; Rust's standard library links it (-lunwind)."""
    unwind = os.path.join(src, "third_party/libunwind/src")
    out = os.path.join(build_dir, "pbblock", "libunwind")
    os.makedirs(out, exist_ok=True)
    objects = []
    for name in ["Unwind-EHABI.cpp", "libunwind.cpp", "Unwind-sjlj.c", "UnwindLevel1-gcc-ext.c",
                 "UnwindLevel1.c", "UnwindRegistersRestore.S", "UnwindRegistersSave.S"]:
        extra = ["-std=c++17", "-nostdinc++", "-fno-exceptions", "-fno-rtti"] if name.endswith(".cpp") else []
        obj = os.path.join(out, name + ".o")
        subprocess.check_call([clang, "--target=aarch64-linux-android" + min_sdk, "--sysroot=" + sysroot,
                               "-c", "-O2", "-fPIC", "-funwind-tables", "-fstrict-aliasing",
                               "-D_LIBUNWIND_IS_NATIVE_ONLY", "-D_LIBUNWIND_DISABLE_VISIBILITY_ANNOTATIONS",
                               "-I" + os.path.join(unwind, "include")] + extra +
                              [os.path.join(unwind, "src", name), "-o", obj])
        objects.append(obj)
    archive = os.path.join(out, "libunwind.a")
    if os.path.exists(archive):
        os.remove(archive)
    subprocess.check_call([os.path.join(os.path.dirname(clang), "llvm-ar"), "rcs", archive] + objects)
    return out


def keep_unstripped(library, out_dir, clang):
    """Puts library's linked copy where Chromium keeps its libraries' unstripped copies,
    out_dir's lib.unstripped, which tools/build.sh takes out with the APK and release.sh keeps
    as the release's symbols, so a crash in it names its frames, matched by the build ID; then
    strips library itself, which the APK gets."""
    unstripped = os.path.join(out_dir, "lib.unstripped")
    os.makedirs(unstripped, exist_ok=True)
    shutil.copy2(library, unstripped)
    subprocess.check_call([os.path.join(os.path.dirname(os.path.abspath(clang)), "llvm-strip"),
                           "--strip-unneeded", library])


def mirror(src, dst, skip=()):
    """Makes dst a copy of src's files, rewriting only those whose bytes or execute bits differ,
    and returns dst. A changed file then has this moment's time and an unchanged one keeps its
    own, so ninja and cargo, which judge by time, rebuild exactly what changed: the checkout's
    own times say nothing to a build folder that several checkouts share, as out/android and
    out/pb are, and a checkout whose files are older than another's last build would keep that
    build's objects. skip names top-level folders left out, such as cargo's own target."""
    seen = set()
    for root, dirs, files in os.walk(src):
        rel = os.path.relpath(root, src)
        dirs[:] = [d for d in dirs if not (rel == "." and d in skip)]
        for name in files:
            path = os.path.normpath(os.path.join(rel, name))
            seen.add(path)
            have, want = os.path.join(dst, path), os.path.join(src, path)
            with open(want, "rb") as f:
                data = f.read()
            if os.path.isfile(have) and (os.stat(have).st_mode ^ os.stat(want).st_mode) & 0o111 == 0:
                with open(have, "rb") as f:
                    if f.read() == data:
                        continue
            os.makedirs(os.path.dirname(have), exist_ok=True)
            if os.path.lexists(have):
                os.remove(have)
            shutil.copy(want, have)
    for root, dirs, files in os.walk(dst, topdown=False):
        for name in files:
            if os.path.normpath(os.path.relpath(os.path.join(root, name), dst)) not in seen:
                os.remove(os.path.join(root, name))
        if root != dst and not os.listdir(root):
            os.rmdir(root)
    return dst


def made_elsewhere(build):
    """Says whether CMake's build folder build was made at another path, as in a copy of an out
    folder (cp -c -Rp out/pb out/sky): its cache names the folder it was made in, and CMake
    refuses a cache from another, so such a folder has to start again. Its objects would all
    rebuild anyway, as every command names the folder's path."""
    try:
        with open(os.path.join(build, "CMakeCache.txt")) as f:
            made = next((l.split("=", 1)[1].strip() for l in f if l.startswith("CMAKE_CACHEFILE_DIR:")), None)
    except OSError:
        return False
    return made is not None and os.path.realpath(made) != os.path.realpath(build)


def build_pbblock(repo, build_dir, lib_dir, target_os, target_cpu, linker=None, link_args=(),
                  unstripped=False):
    """Builds libpbblock, the blocker's library (docs/blocking.md), with cargo for the target,
    into a target folder under the build's out folder, and copies it into lib_dir, beside
    libcore: libpbblock.dylib on the Mac, with the install name @rpath/libpbblock.dylib, else
    libpbblock.so with that soname. linker and link_args are the C linker for the target and
    what it needs, as Go's cgo has them; none on the Mac, whose own linker cargo uses.
    unstripped keeps its symbols, which its release profile strips, for keep_unstripped."""
    # Built from a copy in the out folder, whose times change only with its files' bytes (mirror).
    crate = mirror(os.path.join(repo, "core", "blocking", "lib"), os.path.join(build_dir, "pbblock-src"),
                   skip=("target",))
    cargo = shutil.which("cargo") or os.path.expanduser("~/.cargo/bin/cargo")
    if not os.path.exists(cargo):
        sys.exit("engine/build_go.py: libpbblock (core/blocking/lib) needs Rust, and this machine "
                 "has no cargo, on PATH or in ~/.cargo/bin. The toolchain is pinned in "
                 "core/blocking/lib/rust-toolchain.toml; install rustup where the build runs "
                 "(the Linux container pb has none unless it was added).")
    triple = RUST_TRIPLE[(target_os, target_cpu)]
    target_dir = os.path.join(build_dir, "pbblock")
    # cargo and rustup find their toolchains in the real home, not the build's.
    env = dict(os.environ)
    env["PATH"] = os.path.dirname(cargo) + ":" + env.get("PATH", "/usr/bin:/bin")
    if target_os == "mac":
        flags = ["-Wl,-install_name,@rpath/libpbblock.dylib"]
        name = "libpbblock.dylib"
    else:
        flags = ["-Wl,-soname,libpbblock.so"] + list(link_args)
        name = "libpbblock.so"
    var = "CARGO_TARGET_" + triple.upper().replace("-", "_")
    if linker:
        env[var + "_LINKER"] = linker
    env[var + "_RUSTFLAGS"] = " ".join("-Clink-arg=" + f for f in flags)
    if unstripped:
        env["CARGO_PROFILE_RELEASE_STRIP"] = "false"
    try:
        # From the crate's folder, so rustup takes its rust-toolchain.toml.
        subprocess.check_call(
            [cargo, "build", "--release", "--locked", "--target", triple,
             "--target-dir", target_dir], cwd=crate, env=env)
    except (subprocess.CalledProcessError, OSError) as e:
        sys.exit(f"engine/build_go.py: building libpbblock (core/blocking/lib) for {triple} "
                 f"with {cargo} failed ({e}). It needs the Rust toolchain of "
                 "core/blocking/lib/rust-toolchain.toml with the target " + triple +
                 " (rustup target add " + triple + "), and the crates of Cargo.lock, which "
                 "cargo fetches; the Linux container pb has no Rust unless it was added.")
    os.makedirs(lib_dir, exist_ok=True)
    shutil.copy2(os.path.join(target_dir, triple, "release", name), os.path.join(lib_dir, name))
    return lib_dir


def fetch_translate_sources(repo, dest):
    """Fetches libpbtranslate's sources (core/translate/lib/sources.json) into dest, each at
    its pinned commit with its patch, unless the copy there already is that commit and patch,
    which a stamp in its folder records. A parent fetched again takes its children with it,
    so they are fetched after it, in the file's order."""
    lib = os.path.join(repo, "core", "translate", "lib")
    with open(os.path.join(lib, "sources.json")) as f:
        sources = json.load(f)["sources"]
    refetched = []
    for s in sources:
        path = os.path.join(dest, s["path"])
        patch = os.path.join(lib, "patches", s["patch"]) if s.get("patch") else None
        want = s["commit"] + " " + (hashlib.sha256(open(patch, "rb").read()).hexdigest() if patch else "-")
        stamp = os.path.join(path, ".pb-source")
        inside = any(path.startswith(p + os.sep) for p in refetched)
        if not inside and os.path.exists(stamp) and open(stamp).read() == want:
            continue
        if os.path.exists(path):
            shutil.rmtree(path)
        os.makedirs(path)
        git = lambda *a: subprocess.check_call(["git", "-C", path] + list(a))
        git("init", "-q")
        git("fetch", "-q", "--depth", "1", s["url"], s["commit"])
        git("checkout", "-q", "FETCH_HEAD")
        if patch:
            git("apply", patch)
        with open(stamp, "w") as f:
            f.write(want)
        refetched.append(path)


def build_pbtranslate(repo, build_dir, lib_dir, target_os, target_cpu, cc=None, cxx_flags=(), link_args=()):
    """Builds libpbtranslate, translation's library (docs/translate.md), with CMake: Bergamot's
    own build, with core/translate/lib as its subdirectory, from the pinned sources fetched
    into a folder under the build's out folder. It copies the library into lib_dir, beside
    libcore, as build_pbblock does. cc is the C compiler, Chromium's clang, with cxx_flags its
    target and sysroot, for Linux and Android; the Mac's own on the Mac."""
    cmake = shutil.which("cmake") or next((p for p in (os.path.expanduser("~/.local/bin/cmake"),
                                                     "/opt/homebrew/bin/cmake", "/usr/local/bin/cmake")
                                           if os.path.exists(p)), None)
    if not cmake:
        sys.exit("engine/build_go.py: libpbtranslate (core/translate/lib) needs CMake 3.5 or later, and "
                 "this machine has none, on PATH, in ~/.local/bin or Homebrew's. On the Mac: brew install cmake. In the Android and Linux container "
                 "pb: apt-get install cmake, the package tools/android-content-fetch.sh installs.")
    work = os.path.join(build_dir, "pbtranslate")
    src = os.path.join(work, "src")
    fetch_translate_sources(repo, src)
    # Our own sources from a copy whose times change only with their bytes (mirror); Bergamot's
    # come fetched again whenever their pin or patch changes.
    lib = mirror(os.path.join(repo, "core", "translate", "lib"), os.path.join(work, "lib"))
    ninja = os.path.abspath(os.path.join(build_dir, "../../third_party/ninja/ninja"))
    args = [cmake, "-S", os.path.join(src, "bergamot-translator"), "-B", os.path.join(work, "build"),
            "-G", "Ninja", "-DCMAKE_MAKE_PROGRAM=" + ninja,
            "-DCMAKE_POLICY_VERSION_MINIMUM=3.5", "-DCMAKE_BUILD_TYPE=Release",
            "-DCOMPILE_TESTS=OFF", "-DCOMPILE_UNIT_TESTS=OFF", "-DSSPLIT_COMPILE_LIBRARY_ONLY=ON",
            "-DSSPLIT_USE_INTERNAL_PCRE2=ON", "-DUSE_MKL=OFF", "-DCMAKE_C_STANDARD=11", "-DCMAKE_C_EXTENSIONS=ON",
            "-DCMAKE_POSITION_INDEPENDENT_CODE=ON",
            # The sources are ours, pinned: Bergamot's build would otherwise fetch every
            # submodule it names, tests and GPU libraries among them.
            "-DGIT_SUBMODULE=OFF",
            "-DPBTR_DIR=" + lib, "-DPBTR_CLD2=" + os.path.join(src, "cld2")]
    # The matrix code: ruy on arm64; on x64, intgemm, which picks the CPU's instructions as it runs.
    args.append("-DBUILD_ARCH=" + ("armv8-a" if target_cpu == "arm64" else "x86-64"))
    env = dict(os.environ)
    # PCRE2, which ssplit builds as a project of its own, reads this too.
    env["CMAKE_POLICY_VERSION_MINIMUM"] = "3.5"
    if target_os == "mac":
        # The Mac's own architecture: Marian's architecture check knows no "arm64" by that
        # name, and the app builds for the machine it builds on.
        args += ["-DCMAKE_OSX_DEPLOYMENT_TARGET=" + os.environ.get("MACOSX_DEPLOYMENT_TARGET", "")]
        name = "libpbtranslate.dylib"
    else:
        # A toolchain file, not settings on the command line: Bergamot's dependencies build
        # PCRE2 as a project of its own, which is handed the toolchain file alone, and Marian
        # sets CMAKE_CXX_FLAGS itself, so the target and sysroot go in CMake's own settings.
        # Linux to CMake on Android too: its Android mode looks for a whole NDK, which
        # Chromium's copy isn't.
        target = next(f.split("=", 1)[1] for f in cxx_flags if f.startswith("--target="))
        sysroot = next(f.split("=", 1)[1] for f in cxx_flags if f.startswith("--sysroot="))
        flags = " ".join(f for f in cxx_flags if not f.startswith(("--target=", "--sysroot=")))
        tools = os.path.dirname(cc)
        lines = [
            ("CMAKE_SYSTEM_NAME", "Linux"),
            ("CMAKE_SYSTEM_PROCESSOR", {"arm64": "aarch64", "x64": "x86_64"}[target_cpu]),
            ("CMAKE_C_COMPILER", cc), ("CMAKE_CXX_COMPILER", os.path.join(tools, "clang++")),
            ("CMAKE_C_COMPILER_TARGET", target), ("CMAKE_CXX_COMPILER_TARGET", target),
            ("CMAKE_SYSROOT", sysroot),
            # Chromium's LLVM has no llvm-ranlib; llvm-ar writes the archives' index itself.
            ("CMAKE_AR", os.path.join(tools, "llvm-ar")),
            ("CMAKE_C_ARCHIVE_FINISH", ""), ("CMAKE_CXX_ARCHIVE_FINISH", ""),
            ("CMAKE_C_FLAGS_INIT", flags), ("CMAKE_CXX_FLAGS_INIT", flags),
            ("CMAKE_SHARED_LINKER_FLAGS_INIT", " ".join(link_args)),
            ("CMAKE_EXE_LINKER_FLAGS_INIT", " ".join(link_args)),
            ("CMAKE_FIND_ROOT_PATH_MODE_PROGRAM", "NEVER"),
            ("CMAKE_FIND_ROOT_PATH_MODE_LIBRARY", "ONLY"),
            ("CMAKE_FIND_ROOT_PATH_MODE_INCLUDE", "ONLY"),
        ]
        if target_os == "android":
            # Android's C library holds pthreads, which CMake's probe for Threads misses.
            lines.append(("CMAKE_HAVE_LIBC_PTHREAD", "1"))
        toolchain = os.path.join(work, "toolchain.cmake")
        text = "".join(f'set({k} "{v}")\n' for k, v in lines)
        old = open(toolchain).read() if os.path.exists(toolchain) else None
        if old != text:
            # CMake keeps the compilers of its first configure: a new toolchain needs a
            # build folder of its own.
            shutil.rmtree(os.path.join(work, "build"), ignore_errors=True)
            os.makedirs(work, exist_ok=True)
            with open(toolchain, "w") as f:
                f.write(text)
        args += ["-DCMAKE_TOOLCHAIN_FILE=" + toolchain,
                 # Bergamot's own Android settings key on the NDK's toolchain file, which
                 # Chromium's copy of the NDK lacks; this says what they would.
                 "-DANDROID=" + ("ON" if target_os == "android" else "OFF")]
        name = "libpbtranslate.so"
    if made_elsewhere(os.path.join(work, "build")):
        shutil.rmtree(os.path.join(work, "build"))
    try:
        subprocess.check_call(args, env=env)
        subprocess.check_call([cmake, "--build", os.path.join(work, "build"), "--target", "pbtranslate",
                               "--parallel", str(os.cpu_count() or 8)], env=env)
    except (subprocess.CalledProcessError, OSError) as e:
        sys.exit(f"engine/build_go.py: building libpbtranslate (core/translate/lib) for {target_os} "
                 f"{target_cpu} failed ({e}); the sources are in {src}, the build in {work}/build.")
    os.makedirs(lib_dir, exist_ok=True)
    shutil.copy2(os.path.join(work, "build", "pbtranslate", name), os.path.join(lib_dir, name))
    return lib_dir


def main():
    go, out, depfile, target_os, target_cpu = sys.argv[1:6]
    rest = sys.argv[6:]
    repo = os.path.dirname(os.path.dirname(os.path.realpath(__file__)))
    build_dir = os.getcwd()
    # Inside the source tree the repo is reached through src/project_b.
    link = os.path.relpath(os.path.join(build_dir, "../../project_b"), build_dir)
    dist = os.path.join(repo, "core", "shellfiles", "dist")
    version_file = os.path.join(build_dir, "../../chrome/VERSION")
    parts = dict(line.strip().split("=", 1) for line in open(version_file) if "=" in line)
    chromium = ".".join(parts[k] for k in ("MAJOR", "MINOR", "BUILD", "PATCH"))
    # Chromium's licences, which its own build made first, go inside Go too (core/licences).
    chromium_licences.pack(os.path.join(build_dir, "gen", "components", "resources", "about_credits.html"), chromium,
                           os.path.join(repo, "core", "licences", "chromium", "credits.zip"))

    env = dict(os.environ)
    env.update({
        "CGO_ENABLED": "1",
        "GOOS": GOOS[target_os],
        "GOARCH": GOARCH[target_cpu],
        "GOCACHE": os.path.join(build_dir, "gocache"),
        "GOFLAGS": "-mod=mod",
        "PATH": os.path.dirname(go) + ":/usr/bin:/bin",
    })
    if target_os in ("mac", "linux"):
        # Chromium's version is for --version, which Go prints (core/cmd/lib PBInit).
        deps = [os.path.relpath(version_file, build_dir)]
        shutil.rmtree(dist)
        # Each build flag the build has is a Go build tag of the same name.
        tags = ["sqlite_fts5"]
        mode = "c-archive"
        ldflags = "-X main.chromiumVersion=" + chromium
    if target_os == "mac":
        deployment_target, built = rest[0], rest[1:]
        tags += built
        # The shell's pages, which ninja built into shell/ first, go inside Go
        # (core/shellfiles): the app carries no folder of them.
        shutil.copytree(os.path.join(build_dir, "shell"), dist, ignore=shutil.ignore_patterns(".*"))
        deps.append(os.path.join("shell", ".stamp"))
        env.update({
            "CGO_CFLAGS": f"-mmacosx-version-min={deployment_target} -O2",
            "CGO_LDFLAGS": f"-mmacosx-version-min={deployment_target}",
            "MACOSX_DEPLOYMENT_TARGET": deployment_target,
        })
        # Beside libcore.a, where the main binary's link and the bundle take it.
        os.environ["MACOSX_DEPLOYMENT_TARGET"] = deployment_target
        pbblock = build_pbblock(repo, build_dir, os.path.dirname(os.path.join(build_dir, out)),
                                target_os, target_cpu)
        env["CGO_LDFLAGS"] += " -L" + pbblock
        build_pbtranslate(repo, build_dir, pbblock, target_os, target_cpu)
    elif target_os == "linux":
        clang, sysroot, built = rest[0], rest[1], rest[2:]
        tags += built
        # The shell's pages, all of shell/dist, which tools/build.sh linux built on the Mac
        # (the container has no Node), as for Android.
        shell_dist = os.path.join(repo, "shell", "dist")
        shutil.copytree(shell_dist, dist, ignore=shutil.ignore_patterns(".*"))
        for root, _, files in os.walk(shell_dist):
            deps += [os.path.join(link, os.path.relpath(os.path.join(root, name), repo))
                     for name in files]
        # The release this build is, for --version, About and the release notes.
        version_path = os.path.join(repo, "VERSION")
        ldflags += " -X main.version=" + open(version_path).read().strip()
        deps.append(os.path.join(link, "VERSION"))
        triple = {"arm64": "aarch64-linux-gnu", "x64": "x86_64-linux-gnu"}[target_cpu]
        env.update({
            "CC": " ".join([os.path.abspath(clang), "--target=" + triple,
                            "--sysroot=" + os.path.abspath(sysroot)]),
            "CGO_CFLAGS": "-O2",
            "HOME": build_dir,
        })
        # Beside libcore.so, which finds it there by its rpath.
        pbblock = build_pbblock(
            repo, build_dir, os.path.dirname(os.path.join(build_dir, out)), target_os, target_cpu,
            linker=os.path.abspath(clang),
            link_args=["--target=" + triple, "--sysroot=" + os.path.abspath(sysroot), "-fuse-ld=lld"])
        env["CGO_LDFLAGS"] = "-L" + pbblock + " -Wl,-rpath,$ORIGIN"
        build_pbtranslate(repo, build_dir, pbblock, target_os, target_cpu, cc=os.path.abspath(clang),
                          cxx_flags=["--target=" + triple, "--sysroot=" + os.path.abspath(sysroot)],
                          link_args=["-fuse-ld=lld"])
        mode = "c-shared"
        ldflags += " -extldflags '-fuse-ld=lld -Wl,-soname,libcore.so'"
    else:
        clang, ndk, min_sdk, version, built_in = *rest[:4], rest[4:]
        # The phone's part of shell/dist, which tools/build.sh android built: the APK
        # carries no folder of them.
        built = os.path.join(repo, "shell", "dist")
        shutil.rmtree(dist)
        deps = []
        for folder in ANDROID_PAGES:
            shutil.copytree(os.path.join(built, folder), os.path.join(dist, folder))
            for root, _, files in os.walk(os.path.join(built, folder)):
                deps += [os.path.join(link, os.path.relpath(os.path.join(root, name), repo))
                         for name in files]
        sysroot = os.path.join(os.path.abspath(ndk), "toolchains/llvm/prebuilt/linux-x86_64/sysroot")
        env.update({
            "CC": " ".join([os.path.abspath(clang), "--target=aarch64-linux-android" + min_sdk,
                            "--sysroot=" + sysroot]),
            "HOME": build_dir,
        })
        # Beside libcore.so, in the APK's lib/arm64-v8a, with 16 KB pages as libcore's. Rust's
        # standard library links libunwind, which Chromium's copy of the NDK doesn't have for
        # Android: it is built here from Chromium's own libunwind, as Chromium builds it
        # (buildtools/third_party/libunwind), with Chromium's clang.
        runtime = [build_libunwind(os.path.abspath(clang), sysroot, min_sdk,
                                   os.path.abspath(os.path.join(ndk, "../../..")), build_dir)]
        pbblock = build_pbblock(
            repo, build_dir, os.path.dirname(os.path.join(build_dir, out)), target_os, target_cpu,
            linker=os.path.abspath(clang),
            link_args=["--target=aarch64-linux-android" + min_sdk, "--sysroot=" + sysroot,
                       "-fuse-ld=lld", "-Wl,-z,max-page-size=16384", "-Wl,--build-id"] +
                      ["-L" + d for d in runtime],
            unstripped=True)
        keep_unstripped(os.path.join(pbblock, "libpbblock.so"), os.path.dirname(os.path.join(build_dir, out)),
                        clang)
        env["CGO_LDFLAGS"] = "-L" + pbblock
        # Its C++ runtime is the NDK's libc++, linked into it, with the same libunwind.
        build_pbtranslate(repo, build_dir, pbblock, target_os, target_cpu, cc=os.path.abspath(clang),
                          cxx_flags=["--target=aarch64-linux-android" + min_sdk, "--sysroot=" + sysroot],
                          link_args=["-fuse-ld=lld", "-Wl,-z,max-page-size=16384", "-static-libstdc++",
                                     "-Wl,--build-id"] + ["-L" + d for d in runtime])
        # Both libraries keep their symbols (keep_unstripped), the APK's copies 7 MB smaller
        # for libpbtranslate. libcore.so needs neither, as Go names its own frames.
        keep_unstripped(os.path.join(pbblock, "libpbtranslate.so"),
                        os.path.dirname(os.path.join(build_dir, out)), clang)
        tags = ["sqlite_fts5"] + built_in
        mode = "c-shared"
        # Phones with 16 KB memory pages refuse libraries aligned for 4 KB. The soname is how
        # the library that links this one finds it at runtime: without it, it would record the
        # build-time path.
        ldflags = ("-s -w -X main.version=" + version +
                   " -extldflags '-fuse-ld=lld --unwindlib=none"
                   " -Wl,-z,max-page-size=16384 -Wl,-soname,libcore.so'")
    open(os.path.join(dist, ".keep"), "w").close()
    # The blocker's library and translation's, built above (core/blocking/native,
    # core/translate/native).
    tags += ["pbblock", "pbtranslate"]

    # sqlite_fts5 always: the store's search needs SQLite's FTS5 (docs/store.md).
    subprocess.check_call(
        [go, "build", "-buildmode=" + mode, "-trimpath", "-tags", ",".join(tags),
         "-ldflags", ldflags, "-o", os.path.join(build_dir, out), "./cmd/lib"],
        cwd=os.path.join(repo, "core"), env=env)

    deps.append(os.path.join(link, "engine/abi/pb_abi.h"))
    # core, and the modules of their own that core's go.mod replaces: browserdata and oskit.
    for module in ("core", "browserdata", "oskit"):
        top = os.path.join(repo, module)
        for root, _, files in os.walk(top):
            # Test data, and oskit's demo app, which core doesn't link and whose built bundle
            # is no input of the library.
            parts = os.path.relpath(root, top).split(os.sep)
            if {"testdata", "demo"} & set(parts):
                continue
            # libpbblock's own build folder, cargo's.
            if module == "core" and parts[:3] == ["blocking", "lib", "target"]:
                continue
            # Each folder too: a Go file added or removed changes its folder's time, and ninja,
            # which knows only the files that were there last time, would keep the old library.
            deps.append(os.path.join(link, module, os.path.relpath(root, top)))
            for name in files:
                rust = module == "core" and parts[:2] == ["blocking", "lib"] and name.endswith((".rs", ".toml", ".lock"))
                # The blocker's watcher, which Go embeds (core/blocking/page).
                watcher = module == "core" and parts[:2] == ["blocking", "page"] and name.endswith(".js")
                # Translation's library and the pins and patches it builds from.
                translate = module == "core" and parts[:2] == ["translate", "lib"]
                # The translate script, which Go embeds (core/translate/page).
                translate = translate or (module == "core" and parts[:2] == ["translate", "page"] and name.endswith(".js"))
                if (rust or watcher or translate or name.endswith((".go", ".mod", ".json", ".c", ".h", ".m"))
                        and not name.endswith("_test.go")):
                    rel = os.path.relpath(os.path.join(root, name), top)
                    deps.append(os.path.join(link, module, rel))
    with open(depfile, "w") as f:
        f.write(out + ": " + " ".join(sorted(deps)) + "\n")


if __name__ == "__main__":
    main()
