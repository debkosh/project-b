#!/usr/bin/env python3
"""A site installed as an app (docs/web-apps.md), in the real app on a Mac: its menu item and
question, the window its tab moves to with no reload, the display mode it hears, badges from the
page and its service worker, a second start through the icon's own script, offline, a start of
the app alone, and removing.

No display is needed: everything goes through the app's driver. It puts one real app in
~/Applications, called "PB Test Recipes", and takes it away again however it ends. PB_BIN picks
another binary. What only a person's desktop can show is not here: the icon opened from
Applications, how it looks, and the Dock.
"""
import glob
import http.server
import json
import os
import plistlib
import shutil
import struct
import subprocess
import sys
import tempfile
import threading
import time
import zlib

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
import drive_first_app as d  # noqa: E402
from drive_first_app import App, check  # noqa: E402

d.OUT = os.path.join(d.ROOT, "build/web-apps")
NAME = "PB Test Recipes"


def png(size, rgb):
    """A square PNG of one colour."""
    chunk = lambda kind, b: struct.pack(">I", len(b)) + kind + b + struct.pack(">I", zlib.crc32(kind + b))
    row = b"\0" + bytes(rgb) * size
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(row * size)) + chunk(b"IEND", b"")


MANIFEST = {"name": NAME, "start_url": "/?app", "scope": "/", "display": "standalone", "theme_color": "#c2410c",
            "icons": [{"src": "/icon.png", "sizes": "512x512", "type": "image/png"}]}
PAGE = ("<!doctype html><title>Recipes</title><link rel=manifest href=/manifest.json>"
        "<a id=out target=_blank href=/plain>Another page</a>"
        "<script>navigator.serviceWorker.register('/sw.js')</script>")
WORKER = """
oninstall = (e) => { skipWaiting(); e.waitUntil(caches.open('v1').then((c) => c.addAll(['/', '/?app']))); };
onactivate = (e) => e.waitUntil(clients.claim());
onfetch = (e) => e.respondWith(fetch(e.request).catch(() => caches.match(e.request)));
onmessage = (e) => e.waitUntil(navigator.setAppBadge(e.data));
"""


class Site(http.server.BaseHTTPRequestHandler):
    down = False  # A site that can't be reached: every connection closes with no answer.
    seen = []

    def do_GET(self):
        if Site.down:
            self.close_connection = True
            return
        Site.seen.append(self.path)
        kind, body = {
            "/manifest.json": ("application/manifest+json", json.dumps(MANIFEST).encode()),
            "/icon.png": ("image/png", png(512, (0xC2, 0x41, 0x0C))),
            "/sw.js": ("text/javascript", WORKER.encode()),
            "/plain": ("text/html", b"<!doctype html><title>Plain</title>plain"),
        }.get(self.path, ("text/html", PAGE.encode()))
        self.send_response(200)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
threading.Thread(target=server.serve_forever, daemon=True).start()
SITE = f"http://127.0.0.1:{server.server_port}/"
ELSEWHERE = f"http://localhost:{server.server_port}/plain"


def until(test, timeout=15):
    """Polls test until it is truthy, and returns its last answer."""
    deadline = time.time() + timeout
    while not (got := test()) and time.time() < deadline:
        time.sleep(0.1)
    return got


def windows(app):
    """Each window, by the driver: its tabs are the ones whose pages it shows, so an empty
    new tab is not among them. browser_tabs has those too."""
    return json.loads(app.cmd("windows"))


def browser_tabs(app, own):
    """Go's tabs but the one in the app's window, own: its list has every window's."""
    theirs = [t for w in windows(app) if w["id"] == own for t in w["tabs"]]
    return [t for t in d.tabs_of(app)["tabs"] if t["id"] not in theirs]


def menu_item(app):
    """The File menu's item for installing or opening the page's app, or ""."""
    items = next(m for m in json.loads(app.cmd("menu")) if m["title"] == "File")["items"]
    return next((i["title"] for i in items if i != "-" and NAME in i["title"]), "")


def press(app, element, what):
    """Clicks the shell's element, a JavaScript expression, once it shows."""
    app.wait(f"!!{element}", 10)
    x, y = app.js(f"(()=>{{const r={element}.getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]}})()")
    return d.click_at(app, x, y, what)


def button(role, word):
    return f"[...document.querySelectorAll('[role={role}] button')].find(b=>b.textContent.trim()==={json.dumps(word)}&&!b.disabled)"


def icon_app(app_id):
    """The app in ~/Applications whose identifier ends in app_id, or ""."""
    for p in glob.glob(os.path.expanduser("~/Applications/*.app/Contents/Info.plist")):
        try:
            with open(p, "rb") as f:
                if plistlib.load(f).get("CFBundleIdentifier") == f"dev.projectb.browser.app.{app_id}":
                    return os.path.dirname(os.path.dirname(p))
        except (OSError, plistlib.InvalidFileException):
            continue
    return ""


def dock_label(app):
    """The count on the app's Dock icon, as the Mac's launch services have it, or None where
    they have no such app: a session with no desktop may keep no Dock."""
    ask = lambda *a: subprocess.run(["/usr/bin/lsappinfo", *a], capture_output=True, text=True, timeout=10).stdout.strip()
    app_number = ask("find", f"pid={app.proc.pid}")
    return ask("info", "-only", "StatusLabel", app_number.split()[0]) if app_number else None


def check_badge(name, app, test):
    """A check of the Dock's label, or a line that says it can't be seen from here."""
    got = until(lambda: (label := dock_label(app)) is None or test(label), 10)
    label = dock_label(app)
    if label is None:
        print(f"skip {name} (no Dock in this session)", flush=True)
    else:
        check(name, bool(got), label)


def installed(profile):
    try:
        with open(os.path.join(profile, "webapps.json")) as f:
            return json.load(f).get("apps") or []
    except OSError:
        return []


def web_app_checks():
    """Installing a site, its window, and removing it."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    ids = set()
    try:
        install_and_use(profile, ids)
    finally:
        Site.down = False
        for app_id in ids | {a["id"] for a in installed(profile)}:
            if path := icon_app(app_id):
                shutil.rmtree(path)


def install_and_use(profile, ids):
    app = App(profile)
    d.visit(app, SITE)
    tab = d.tabs_of(app)["active"]
    app.wait("navigator.serviceWorker.controller&&1", page=True)
    app.js("window.kept=42", page=True)
    check("a site that offers itself has Install in the File menu", until(lambda: menu_item(app) == f"Install {NAME}…"), menu_item(app))
    check("in a tab it isn't told it runs as an app", app.js("matchMedia('(display-mode: standalone)').matches", page=True) is False)
    app.cmd("choosemenu", "File", f"Install {NAME}…")
    app.wait("!!document.querySelector('[role=dialog] img.icon')?.naturalWidth")
    asked = app.js("[...document.querySelectorAll('[role=dialog]')].map(e=>e.getAttribute('aria-label')||e.innerText)")
    check("the question names it, with the site's icon", any(NAME in a for a in asked), asked)
    loads = Site.seen.count("/")
    press(app, button("dialog", "Install"), "Install")

    # A window is there a moment before it shows its tab, so each wait is for the tab.
    got = until(lambda: len(now := windows(app)) == 2 and now[1]["tabs"] == [tab] and now)
    check("Install opens a window with the tab itself in it", bool(got), windows(app))
    kept = browser_tabs(app, got[1]["id"]) if got else []
    check("and the browser's window has a new tab in its place", [t["url"] for t in kept] == [""], (kept, got))
    listed = until(lambda: installed(profile)) or []
    ids.update(a["id"] for a in listed)
    check("it is in the profile's list, once", [a["name"] for a in listed] == [NAME], listed)
    if not got or not listed:
        raise RuntimeError("nothing was installed, so there is nothing more to check")
    app_id, window = listed[0]["id"], got[1]["id"]
    app.cmd("window", window)
    app.wait("document.querySelector('header.bar .name')?.textContent===" + json.dumps(NAME))
    check("the page went on with no reload", app.js("window.kept", tab=tab) == 42 and Site.seen.count("/") == loads, Site.seen)
    check("and is told it runs as an app", until(lambda: app.js("matchMedia('(display-mode: standalone)').matches", tab=tab)) is True)
    check("the bar shows no address on the app's own site", app.js("!document.querySelector('header.bar .host')"))

    made = until(lambda: icon_app(app_id))
    check("its icon is in Applications, by its name", os.path.basename(made or "") == f"{NAME}.app", made)
    signed = subprocess.run(["/usr/bin/codesign", "--verify", "--strict", made], capture_output=True, text=True) if made else None
    check("and macOS takes its signature", bool(signed) and signed.returncode == 0, signed and signed.stderr)

    # The badge, from the page and from its service worker.
    app.js("navigator.setAppBadge(3)&&1", tab=tab)
    check_badge("the page's count is on the Dock icon", app, lambda label: '"3"' in label)
    app.js("navigator.serviceWorker.controller.postMessage(5)||1", tab=tab)
    check_badge("and its service worker's count", app, lambda label: '"5"' in label)
    app.js("navigator.clearAppBadge()&&1", tab=tab)
    check_badge("cleared, it goes", app, lambda label: '"5"' not in label)

    # Another site in the app's window, and back.
    # As if from a press: Back leaves out a page its site left with none, as Chromium has it.
    app.js(f"location.href={json.dumps(ELSEWHERE)},1", tab=tab, tapped=True)
    shown = until(lambda: app.js("document.querySelector('header.bar .host')?.textContent||''"))
    check("on another site the bar shows its address", (shown or "").startswith("localhost"), shown)
    press(app, "document.querySelector('header.bar [aria-label=Back]:not([disabled])')", "Back")
    check("Back returns to the app, and the address goes", until(lambda: app.js("!document.querySelector('header.bar .host')")))
    app.wait("document.title==='Recipes'&&document.readyState==='complete'", tab=tab)

    # A link to a new tab goes to the browser's window.
    app.js("document.getElementById('out').click()", tab=tab, tapped=True)
    browser = got[0]["id"]
    plain = lambda: [t["id"] for t in d.tabs_of(app)["tabs"] if t["url"] == SITE + "plain"]
    check("a link that opens a new tab opens it in the browser's window",
          until(lambda: len(plain()) == 1 and [w["tabs"] for w in windows(app)] == [plain(), [tab]]), (plain(), windows(app)))

    # The icon's own script, as macOS runs it, with Project B running.
    launch = os.path.join(made, "Contents", "MacOS", "launch")
    ran = subprocess.run([launch], capture_output=True, text=True, timeout=60)
    time.sleep(1)
    check("its icon, while its window is open, opens no other", ran.returncode == 0 and len(windows(app)) == 2, (ran.returncode, ran.stderr[-300:], windows(app)))
    app.cmd("window", window)
    app.cmd("choosemenu", "File", "Close Window")
    check("the app's window closes by itself", until(lambda: [w["id"] for w in windows(app)] == [browser]), windows(app))
    app.cmd("window", browser)
    before = d.tabs_of(app)["tabs"]
    subprocess.run([launch], capture_output=True, timeout=60)
    again = until(lambda: len(now := windows(app)) == 2 and now[1]["tabs"] and now)
    check("its icon opens it again, in a window of its own", bool(again), windows(app))
    if again:
        app.wait("location.href===" + json.dumps(SITE + "?app") + "&&document.readyState==='complete'", tab=again[1]["tabs"][0])
        check("at the page the site starts its app at", True)

    # Offline, from the icon with Project B closed: only the app opens.
    d.press_quit(app)
    check("Cmd+Q ends the app cleanly", app.proc.wait(timeout=30) == 0)
    App.running.remove(app)
    Site.down = True
    app = App(profile, [f"--app={app_id}"])
    alone = until(lambda: (now := windows(app)) and now[0]["tabs"] and now)
    if not alone:
        raise RuntimeError(f"the app's window never showed its page: {windows(app)}")
    own, page = alone[0]["id"], alone[0]["tabs"][0]
    named = until(lambda: app.js("document.querySelector('header.bar .name')?.textContent||''"))
    time.sleep(2)  # A browser window that shouldn't come has had its time to.
    check("started for the app alone, only its window opens", named == NAME and len(windows(app)) == 1, (named, windows(app)))
    title = until(lambda: app.js("document.title", tab=page))
    check("offline, its page shows", title == "Recipes", (title, app.js("location.href", tab=page)))
    Site.down = False
    subprocess.run([d.BIN, f"--user-data-dir={profile}"], capture_output=True, timeout=60)
    addresses = lambda tabs: [t["url"] for t in tabs if t["url"]]
    back = until(lambda: len(windows(app)) == 2 and addresses(browser_tabs(app, own)) == [SITE + "plain"])
    check("Project B opened then, the browser's window is back with its tabs", bool(back), (before, browser_tabs(app, own), windows(app)))

    # Removing it, from its own menu.
    app.cmd("window", own)
    d.click(app, "header.bar [aria-label=Menu]")
    d.click_menu_item(app, f"Remove {NAME}")
    app.wait("!!document.querySelector('[role=alertdialog]')")
    check("Remove asks first", app.js("document.querySelector('[role=alertdialog] .words').textContent").startswith("You stay signed in to 127.0.0.1"),
          app.js("document.querySelector('[role=alertdialog] .words').textContent"))
    press(app, button("alertdialog", "Remove"), "Remove")
    check("removed, its window goes", until(lambda: own not in [w["id"] for w in windows(app)]), windows(app))
    check("and its icon and its place in the list", until(lambda: not icon_app(app_id) and not installed(profile)), (icon_app(app_id), installed(profile)))
    app.cmd("window", windows(app)[0]["id"])
    d.press_quit(app)
    check("and the app ends cleanly", app.proc.wait(timeout=30) == 0)
    App.running.remove(app)


if __name__ == "__main__":
    os.makedirs(d.OUT, exist_ok=True)
    d.run_parts([web_app_checks])
