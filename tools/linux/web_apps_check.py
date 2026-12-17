#!/usr/bin/env python3
"""A site installed as an app on a Linux desktop, and pushes (docs/web-apps.md), with the Flatpak
installed:

    python3 tools/linux/web_apps_check.py apps|push

apps is the desktop's own question, the desktop file and icon the portal writes, the app's
window, its count's signal, a start from its icon with Project B closed, a rename turned down, and
removing. Run in the desktop's session, as its user, by tools/linux/check_web_apps.py on the Mac, which
takes the pictures: "SHOT <name>" on stdout asks for one and waits for a line on stdin. push is
tools/check_push.py in the installed app.

The desktop's question is answered through the accessibility tree, as a person's click does.
"""
import glob
import json
import os
import shutil
import subprocess
import sys
import threading
import time

APP = "io.github.sudiptadeb.project_b"
HOME = os.path.expanduser("~")
OWN = os.path.join(HOME, ".var/app", APP)
DATA = os.path.join(OWN, "data/project-b")
SCRATCH = os.path.join(OWN, "pb-check")
shutil.rmtree(DATA, ignore_errors=True)
shutil.rmtree(SCRATCH, ignore_errors=True)
os.makedirs(SCRATCH)
os.environ["TMPDIR"] = SCRATCH
wrapper = os.path.join(SCRATCH, "flatpak-app")
with open(wrapper, "w") as f:
    f.write(f'#!/bin/sh\nexec flatpak run {APP} "$@"\n')
os.chmod(wrapper, 0o755)
os.environ["PB_BIN"] = wrapper

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
import check_web_apps as w  # noqa: E402
from check_web_apps import check, d, until  # noqa: E402

d.OUT = os.path.join(SCRATCH, "out")
os.makedirs(d.OUT, exist_ok=True)

import gi  # noqa: E402

gi.require_version("Atspi", "2.0")
from gi.repository import Atspi, Gio, GLib  # noqa: E402

ENTRIES = os.path.join(HOME, ".local/share/applications")
counts = []


def shot(name):
    time.sleep(1)
    print(f"SHOT {name}", flush=True)
    sys.stdin.readline()


def listen():
    """Keeps every count the session bus carries to the docks."""
    monitor = subprocess.Popen(["dbus-monitor", "--session", "type='signal',interface='com.canonical.Unity.LauncherEntry'"], stdout=subprocess.PIPE, text=True)
    threading.Thread(target=lambda: counts.extend(iter(monitor.stdout.readline, "")), daemon=True).start()
    return monitor


def accessible(on=None):
    """Whether the session has accessibility on, which Qt's dialogs wait for before they are in the
    tree; with on, sets it."""
    bus = Gio.bus_get_sync(Gio.BusType.SESSION, None)
    call = lambda method, args: bus.call_sync("org.a11y.Bus", "/org/a11y/bus", "org.freedesktop.DBus.Properties", method, args, None, 0, 5000, None)  # noqa: E731
    if on is not None:
        call("Set", GLib.Variant("(ssv)", ("org.a11y.Status", "IsEnabled", GLib.Variant("b", on))))
    return call("Get", GLib.Variant("(ss)", ("org.a11y.Status", "IsEnabled"))).unpack()[0]


def desktop_windows():
    """The windows of the desktop's portal, as accessibility has them."""
    desk = Atspi.get_desktop(0)
    for i in range(desk.get_child_count()):
        app = desk.get_child_at_index(i)
        if app is not None and "portal" in (app.get_name() or "").lower():
            yield app


def inside(node, depth=0):
    yield node
    if depth < 25:
        for i in range(node.get_child_count()):
            child = node.get_child_at_index(i)
            if child is not None:
                yield from inside(child, depth + 1)


ADDS = ("Create", "Add", "Install")


def question(name):
    """The desktop's question whether to add the app called name: its buttons by their words, and
    all it says. Nothing for any other question of the desktop's, which is not ours to answer."""
    for app in desktop_windows():
        buttons, says = {}, []
        for node in inside(app):
            try:
                text = node.get_name() or ""
                if node.get_role() in (Atspi.Role.PUSH_BUTTON,) and text:
                    buttons[text] = node
                if (field := node.get_text_iface()) is not None:
                    text += " " + Atspi.Text.get_text(field, 0, Atspi.Text.get_character_count(field))
                says.append(text.strip())
            except Exception:  # noqa: BLE001 - a node gone while it is read
                continue
        if buttons:
            print("the desktop says:", [t for t in says if t], flush=True)
            if any(name in t for t in says) and "Cancel" in buttons and any(n in buttons for n in ADDS):
                return buttons
    return None


def answer(yes, picture, name):
    """Waits for the desktop's question about name, has its picture taken, and presses Cancel, or
    for yes the button that adds it. Returns the words of the buttons there were."""
    buttons = until(lambda: question(name), 20)
    shot(picture)
    if not buttons:
        desk = Atspi.get_desktop(0)
        print("in the accessibility tree:", [a.get_name() for i in range(desk.get_child_count()) if (a := desk.get_child_at_index(i))], flush=True)
        raise RuntimeError("the desktop didn't ask about " + name + ", or asks something else: nothing was pressed")
    press = next(buttons[n] for n in ADDS if n in buttons) if yes else buttons["Cancel"]
    press.get_action_iface().do_action(0)
    check("its question goes", until(lambda: not question(name), 10) is True)
    return sorted(buttons)


def entry(app_id):
    return os.path.join(ENTRIES, f"{APP}.app_{app_id}.desktop")


def read(path):
    try:
        with open(path) as f:
            return f.read()
    except OSError:
        return ""


def value(path, key):
    return next((line.split("=", 1)[1] for line in read(path).splitlines() if line.startswith(key + "=")), "")


def listed():
    for path in glob.glob(os.path.join(DATA, "**/webapps.json"), recursive=True):
        with open(path) as f:
            return json.load(f).get("apps") or []
    return []


def copies(arg):
    out = subprocess.run(["pgrep", "-af", "/app/project-b/project_b"], capture_output=True, text=True).stdout
    return [line for line in out.splitlines() if arg in line and "--type=" not in line]


def run(app, action):
    try:
        app.js(f"chrome.send('shell', [{json.dumps(json.dumps({'t': 'run', 'text': action}))}]), 1")
    except RuntimeError as e:
        if not (action == "app.quit" and "ERR gone" in str(e)):
            raise


def settings(app, msg):
    """Sends Settings' page's message msg, with Settings open."""
    run(app, "app.settings")
    until(lambda: app.cmd("evalsettings", "!!document.querySelector('h1')") == "true")
    app.cmd("evalsettings", f"chrome.send('settings', [{json.dumps(json.dumps(msg))}]), 1")


def quit_app(app):
    """Quits as the menu does: on Wayland the driver's keys don't reach the app."""
    run(app, "app.quit")
    app.proc.wait(timeout=30)
    d.App.running.remove(app)


def counted(n):
    """Whether the docks were told the count n since the last look."""
    return until(lambda: f"int64 {n}" in "".join(counts), 10)


def refused(app):
    """What a desktop that can't add icons leaves: our word of it, and nothing else."""
    told = until(lambda: app.js("document.querySelector('[role=alertdialog]')?.innerText || ''"), 20) or ""
    check("the window says the desktop couldn't add it", "Couldn\u2019t install" in told and "This desktop wouldn\u2019t add it" in told, told)
    shot("2-refused")
    check("the desktop asked nothing", not question(w.NAME))
    w.press(app, w.button("alertdialog", "Close"), "Close")
    check("Close closes it", until(lambda: not app.js("!!document.querySelector('[role=alertdialog]')"), 10) is True)
    files = glob.glob(f"{ENTRIES}/{APP}.app_*") + glob.glob(os.path.join(DATA, "**/webapps/*"), recursive=True)
    check("nothing is installed, and no file is left", not listed() and not files, (listed(), files))
    check("the site is still in its tab", len(w.windows(app)) == 1, w.windows(app))
    quit_app(app)


def checks():
    app = d.App(None, ["--root="])
    d.visit(app, w.SITE)
    tab = d.tabs_of(app)["active"]
    app.wait("navigator.serviceWorker.controller&&1", page=True)
    run(app, "app.install")
    asked = until(lambda: app.js("!!document.querySelector('[role=dialog] img.icon')?.naturalWidth"))
    check("a page that offers itself can be installed, so the desktop has launchers", bool(asked))
    if not asked:
        raise RuntimeError("no question, so nothing to install")
    shot("1-our-question")
    w.press(app, w.button("dialog", "Install"), "Install")
    if os.environ.get("PB_REFUSES") == "1":
        refused(app)
        return
    words = answer(True, "2-the-desktop-asks", w.NAME)
    check("the desktop asks too", len(words) > 1, words)
    installed = until(listed) or []
    check("it is in the profile's list, once", [a["name"] for a in installed] == [w.NAME], installed)
    app_id = installed[0]["id"]
    file = entry(app_id)
    check("the desktop has its file", bool(until(lambda: read(file), 10)), glob.glob(ENTRIES + "/*"))
    print(read(file), flush=True)
    check("by its name", value(file, "Name") == w.NAME, value(file, "Name"))
    check("with the window's app id in it", value(file, "StartupWMClass") == f"{APP}.app_{app_id}", value(file, "StartupWMClass"))
    icon = value(file, "Icon")
    check("and an icon that is there", os.path.isfile(icon) or bool(glob.glob(f"{HOME}/.local/share/icons/**/{icon}.*", recursive=True)), icon)
    # A window has the tab once it shows its page, a moment after it opens.
    windows = until(lambda: len(now := w.windows(app)) == 2 and now[1]["tabs"] and now) or w.windows(app)
    check("the tab is in a window of its own", len(windows) == 2 and windows[1]["tabs"] == [tab], windows)
    shot("3-its-window")

    app.js("navigator.setAppBadge(3)&&1", tab=tab)
    check("its count reaches the desktop, for its own file", counted(3) and f"application://{APP}.app_{app_id}.desktop" in "".join(counts), "".join(counts)[-600:])
    shot("4-its-count")
    counts.clear()
    app.js("navigator.clearAppBadge()&&1", tab=tab)
    check("and goes again", counted(0), "".join(counts)[-600:])

    quit_app(app)
    check("Project B ends", until(lambda: not copies(""), 20), copies(""))
    w.Site.seen.clear()
    # As the desktop's app grid starts it: found by its name among the desktop's apps.
    icon_entry = Gio.DesktopAppInfo.new(os.path.basename(file))
    launched = icon_entry is not None and icon_entry.launch([], None)
    check("its icon starts it, with Project B closed", until(lambda: "/?app" in w.Site.seen, 40), (launched, w.Site.seen, copies("")))
    check("as the app alone", bool(copies(f"--app={app_id}")), copies(""))
    time.sleep(4)
    shot("5-from-its-icon")
    subprocess.run(["flatpak", "kill", APP], capture_output=True)
    until(lambda: not copies(""), 20)

    app = d.App(None, ["--root="])
    settings(app, {"t": "renameApp", "id": app_id, "name": "PB Other Recipes"})
    words = answer(False, "6-a-rename-asks", "PB Other Recipes")
    check("a rename asks again", len(words) > 1, words)
    time.sleep(2)
    check("turned down, the icon and the list keep its name", value(file, "Name") == w.NAME and [a["name"] for a in listed()] == [w.NAME], (value(file, "Name"), listed()))
    settings(app, {"t": "removeApp", "id": app_id})
    check("removed, its file goes", until(lambda: not os.path.lexists(file), 10) and not listed(), (glob.glob(ENTRIES + "/*"), listed()))
    shot("7-removed")
    with open(os.path.join(d.OUT, "app.log")) as f:
        trouble = [line.strip() for line in f if "launcher:" in line]
    check("the app logs no launcher trouble", not trouble, trouble[:5])
    quit_app(app)


if sys.argv[1] == "push":
    import check_push

    d.OUT = os.path.join(SCRATCH, "out")  # check_push names one of its own.
    d.NETLOGS = os.path.join(SCRATCH, "netlogs")  # Where the sandbox can write them.
    check_push.stop = quit_app

    def push_checks():  # By this name: the hosts it may reach go by it.
        check_push.push_checks()
        logs = glob.glob(os.path.join(d.NETLOGS, "*.json"))
        check("the app's net logs are there to be read", len(logs) == len(d.App.started) and all(map(os.path.getsize, logs)), logs)

    d.run_parts([push_checks])  # Exits.

monitor = listen()
was = accessible()
try:
    if not was:
        print("accessibility was off in this session; on for the check:", accessible(True), flush=True)
    checks()
except Exception as e:  # noqa: BLE001
    check("the check ran to its end", False, repr(e))
    shot("stopped")
finally:
    if not was:
        print("accessibility is", "on" if accessible(False) else "off again", flush=True)
    monitor.terminate()
    subprocess.run(["flatpak", "kill", APP], capture_output=True)
    for left in glob.glob(f"{ENTRIES}/{APP}.app_*.desktop"):
        print("left behind, and taken away:", left, flush=True)
        os.remove(left)
    print(f"{d.failures} FAILED" if d.failures else "all passed", flush=True)
sys.exit(1 if d.failures else 0)
