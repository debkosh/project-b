#!/usr/bin/env python3
"""A site installed as an app on a Linux desktop, and pushes to one (docs/web-apps.md). Run on
the Mac, in a slot from the tester, with the VM running and the branch committed:

    python3 tools/linux/check_web_apps.py --target <vm> --bundle <app.flatpak> [--refuses] [--only apps|push]

It installs the bundle for the VM's user, runs web_apps_check.py in the desktop's session, for the
icon and then for pushes, takes the pictures it asks for into build/linux-web-apps/<target>/, and
takes the app, its data and its own folder away again. --refuses is for a desktop that can't add icons, as Ubuntu 24.04's."""
import argparse
import base64
import os
import subprocess
import sys
import tempfile
import time

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
APP = "io.github.sudiptadeb.project_b"
GUEST = "$HOME/pb-web-apps"


def deskrig(*args, timeout=120):
    return subprocess.run(["deskrig", "--target", target, *args], capture_output=True, timeout=timeout)


def run(script, timeout=120, must=True):
    r = deskrig("run", "--", "sh", "-c", script, timeout=timeout)
    if must and r.returncode:
        raise RuntimeError(f"{script[:80]}: {r.stderr.decode(errors='replace')[-600:]}")
    return r.stdout.decode(errors="replace")


def send(data, path):
    """Writes data to a file on the VM. deskrig hands no stdin on to one, so it goes in the
    commands themselves, in parts that fit Linux's 128 KB for one argument."""
    text = base64.b64encode(data).decode()
    run(f": > {path}")
    for i in range(0, len(text), 100_000):
        run(f"printf %s {text[i:i + 100_000]} | base64 -d >> {path}")
    if run(f"wc -c < {path}").strip() != str(len(data)):
        raise RuntimeError(f"{path} isn't whole")


def ready():
    """What the VM must have, and that nobody's app is in the way."""
    said = run(f"""
      . /etc/os-release; echo "$PRETTY_NAME, $XDG_CURRENT_DESKTOP, $XDG_SESSION_TYPE" >&2
      flatpak info {APP} >/dev/null 2>&1 && echo "an app is installed already"
      test -e {GUEST} && echo "{GUEST} is there already"
      for c in flatpak dbus-monitor python3 gdbus; do command -v $c >/dev/null || echo "no $c"; done
      python3 -c 'import gi; gi.require_version("Atspi", "2.0"); from gi.repository import Atspi, Gio; Gio.DesktopAppInfo' 2>/dev/null || echo "no Atspi or DesktopAppInfo for Python"
      gdbus call --session --dest org.a11y.Bus --object-path /org/a11y/bus --method org.freedesktop.DBus.Properties.Get \\
        org.a11y.Status IsEnabled >/dev/null 2>&1 || echo "no accessibility bus (at-spi2-core)"
      gdbus call --session --dest org.freedesktop.portal.Desktop --object-path /org/freedesktop/portal/desktop \\
        --method org.freedesktop.DBus.Properties.Get org.freedesktop.portal.DynamicLauncher SupportedLauncherTypes 2>&1 | grep -q uint32 || echo "no launcher portal"
      true""")
    print(run(". /etc/os-release; echo \"$PRETTY_NAME, $XDG_CURRENT_DESKTOP, $XDG_SESSION_TYPE, WAYLAND_DISPLAY=$WAYLAND_DISPLAY\"; ls $XDG_RUNTIME_DIR | grep wayland").strip(), flush=True)
    if said.strip():
        sys.exit("FAILED the VM isn't ready: " + said.strip())


def sender():
    """tools/webpush for the VM, as its command's bytes."""
    with tempfile.TemporaryDirectory() as made:
        path = os.path.join(made, "webpush")
        subprocess.run(["go", "build", "-ldflags=-s -w", "-o", path, os.path.join(ROOT, "tools/webpush/main.go")], check=True,
                       env={**os.environ, "GOOS": "linux", "GOARCH": "arm64", "CGO_ENABLED": "0"})
        with open(path, "rb") as f:
            return f.read()


def check(out, part, refuses):
    """Runs the guest half's part, taking each picture it asks for, and returns its exit code. A deskrig
    run on GNOME has no WAYLAND_DISPLAY, which the desktop's own apps and the driver go by."""
    run(f"""cd {GUEST}/src && rm -f ../in ../guest.log && mkfifo ../in && {{ nohup sh -c 'exec sleep 1200 > ../in' >/dev/null 2>&1 </dev/null &
      {{ [ -n "$WAYLAND_DISPLAY" ] || ! [ -S "$XDG_RUNTIME_DIR/wayland-0" ] || export WAYLAND_DISPLAY=wayland-0; }}
      PB_REFUSES={int(refuses)} PB_WEBPUSH={GUEST}/webpush nohup sh -c 'timeout 600 python3 -u tools/linux/web_apps_check.py {part} < ../in; echo "GUEST $?"' > ../guest.log 2>&1 </dev/null & }}""")
    seen, ends = 0, time.time() + 660
    while time.time() < ends:
        lines = run(f"cat {GUEST}/guest.log").split("\n")[:-1]
        for line in lines[seen:]:
            print(line, flush=True)
            if line.startswith("SHOT "):
                deskrig("shot", os.path.join(out, line.split()[1] + ".png"), timeout=60)
                run(f"echo > {GUEST}/in")
            if line.startswith("GUEST "):
                return int(line.split()[1])
        seen = len(lines)
        time.sleep(1)
    print("FAILED the check didn't end in 11 minutes", flush=True)
    return 1


def main():
    global target
    p = argparse.ArgumentParser()
    p.add_argument("--target", required=True)
    p.add_argument("--bundle", required=True)
    p.add_argument("--refuses", action="store_true")
    p.add_argument("--only", choices=["apps", "push"])
    a = p.parse_args()
    target = a.target
    if target == "local":
        sys.exit("not on a person's own desktop")
    ready()
    out = os.path.join(ROOT, "build/linux-web-apps", target)
    os.makedirs(out, exist_ok=True)
    for old in os.listdir(out):
        os.remove(os.path.join(out, old))
    parts = [a.only] if a.only else ["apps", "push"]
    code = 1
    try:
        print("=== install", flush=True)
        r = deskrig("install", a.bundle, timeout=900)
        if r.returncode:
            raise RuntimeError("install: " + r.stderr.decode(errors="replace")[-600:])
        print("=== copy the check in", flush=True)
        src = subprocess.run(["git", "-C", ROOT, "archive", "--format=tar.gz", "HEAD", "CHROMIUM_VERSION", "tools", "core/webfeatures"],
                             capture_output=True, check=True).stdout
        run(f"mkdir {GUEST} {GUEST}/src")
        send(src, f"{GUEST}/src.tar.gz")
        run(f"tar -xzf {GUEST}/src.tar.gz -C {GUEST}/src")
        if "push" in parts:
            send(sender(), f"{GUEST}/webpush")
            run(f"chmod +x {GUEST}/webpush")
        # GNOME starts in its overview of the windows, which Escape leaves.
        deskrig("key", "esc")
        codes = []
        for part in parts:
            print(f"=== check {part}", flush=True)
            codes.append(check(out, part, a.refuses))
            with open(os.path.join(out, f"{part}.log"), "w") as f:
                f.write(run(f"cat ~/.var/app/{APP}/pb-check/out/app.log", must=False))
            run("pkill -f '[s]leep 1200'", must=False)
        code = max(codes)
    finally:
        print("=== take it all away", flush=True)
        print(run(f"""flatpak kill {APP} 2>/dev/null
          pkill -f '[s]leep 1200'
          for where in --user --system; do flatpak $where info {APP} >/dev/null 2>&1 && flatpak $where uninstall -y --noninteractive --delete-data {APP}; done
          rm -rf "${{HOME:?}}/pb-web-apps"
          flatpak info {APP} >/dev/null 2>&1 && echo "STILL INSTALLED"
          ls ~/.local/share/applications | grep {APP}; flatpak remotes --columns=name,url; true""", timeout=300, must=False), flush=True)
    print(f"ENDED exit {code}", flush=True)
    sys.exit(code)


if __name__ == "__main__":
    main()
