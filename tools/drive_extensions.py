#!/usr/bin/env python3
"""Tests extensions in the real app, built with them (no WITHOUT=extensions), through its driver.

It starts the mock store on the folder tools/fetch-extensions.sh and
tools/pack-test-extension.py fill, starts the app with that store as its store, and
installs our test extension and uBlock Origin Lite from the store's page, as the Chrome
Web Store's page installs, in a new profile, which has extensions on. Then it loads the test extension unpacked, pins and unpins,
opens the popup, and starts the app again. Settings' Import brings a test home's Chrome
extensions over from the same store, by id. Newer
versions come by themselves, and one that asks for more waits for a yes. With the Extensions flag turned off, nothing of extensions
runs, and the Flags section's switch and Relaunch turn it on. Last, in an app started as it ships, it
installs uBlock Origin Lite from the real chromewebstore.google.com. It needs the network,
for that and for the ad host uBlock Origin Lite is seen blocking. Run it from the repo root:

    PB_BIN=build/pb/project_b python3 tools/drive_extensions.py

Results go to build/real/, as tools/drive_first_app.py's do.
"""

import base64
import glob
import gzip
import hashlib
import http.server
import importlib.util
import io
import json
import os
import shutil
import socket
import struct
import subprocess
import sys
import tempfile
import threading
import time
import urllib.parse
import urllib.request
import zipfile

import drive_first_app
from drive_first_app import App, check, click, open_settings, run_parts, visit

ROOT = drive_first_app.ROOT
STORE_DIR = os.path.join(ROOT, ".tools/extensions")
WEB_STORE = "https://chromewebstore.google.com/"
TEST_ID = "oepjjojhhaclfhmopocgmdfbeiffpheh"
TEST_NAME = "Project B test extension"
UBOL_ID = "ddkjiahejlhfcafbddmgiahcphecmpfh"
UBOL_NAME = "uBlock Origin Lite"
DARK_ID = "eimadpbcbfnmbkopoojfekhnkhdbieeh"
FN_ID = "eljapbgkmlngdpckoiiibecpemleclhh"
# An address every ad blocker's default lists block outright.
AD_URL = "https://ad.doubleclick.net/ddm/ad/pb"


def new_profile(extensions=True):
    """A new profile, with extensions on as it comes, or turned off as the settings page
    saves that, and the app's own ad blocker off for the test page's site, as its panel turns it off, so what
    blocks the ad host is the extension alone."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    if not extensions:
        with open(os.path.join(profile, "flags.json"), "w") as f:
            json.dump({"extensions": ""}, f)
    with open(os.path.join(profile, "sites.json"), "w") as f:
        json.dump({PAGE.rstrip("/"): {"ads": "off"}}, f)
    return profile


def fetch_ad(app):
    """Whether a request from the shown page for the ad host gets there: "reached", or
    "blocked" when it fails or is answered by something else, as an ad blocker does."""
    app.js(f"window.pbAd='';fetch({json.dumps(AD_URL)},{{mode:'no-cors'}}).then(r=>window.pbAd=r.type==='opaque'?'reached':'blocked',()=>window.pbAd='blocked');0", page=True)
    return app.wait("window.pbAd", 30, page=True)


class Pages(http.server.BaseHTTPRequestHandler):
    """A page that asks for the ad script, as a page with ads does, and at /plain one that
    asks for nothing. At /worker.js a service worker that asks for what it is told to."""

    def do_GET(self):
        if self.path == "/worker.js":
            body = b"""onactivate = (e) => e.waitUntil(clients.claim());
onmessage = (e) => e.waitUntil(fetch(e.data, { mode: 'no-cors', signal: AbortSignal.timeout(5000) }).then(() => 'reached', (x) => x.name).then((r) => e.ports[0].postMessage(r)));"""
            self.send_response(200)
            self.send_header("Content-Type", "text/javascript")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        ad = "" if self.path.split("?")[0] == "/plain" else f'<script src="{AD_URL}"></script>'
        if self.path.split("?")[0] == "/german":
            ad = "<p>Der Zug nach Hamburg hat heute leider eine Stunde Verspätung, weil es in der Nacht stark geschneit hat. Die Reisenden warten am Bahnhof und trinken einen heißen Kaffee.</p>" * 3
        body = f"<!doctype html><meta charset=utf-8><title>Ads</title>{ad}".encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


def settings(app, expr, timeout=20):
    """Evaluates in the settings page."""
    r = app.cmd("evalsettings", expr.replace("\n", " "), timeout=timeout)
    # Nothing to evaluate in while the settings page is closed.
    return json.loads(r) if r != "" and not r.startswith("ERR") else None


def settings_wait(app, expr, timeout=20):
    deadline = time.time() + timeout
    last = None
    while time.time() < deadline:
        last = settings(app, expr)
        if last:
            return last
        time.sleep(0.05)
    raise TimeoutError(f"settings: {expr} last={last}")


def settings_point(x, y, app):
    """A point in the settings page, moved into the window by where the settings tab's page,
    the shown one, sits."""
    px, py = json.loads(app.cmd("bounds"))["reported"][:2]
    return px + x, py + y


def settings_painted(app):
    """Waits for the settings page's first paint: a press before it is lost, as page_click says.
    A switch pressed that soon stayed as it was, and nothing said why (2026-12-25)."""
    try:
        settings_wait(app, "performance.getEntriesByType('paint').length>0", 10)
    except TimeoutError as e:
        raise TimeoutError(f"the settings page never painted: {e}")


def settings_press(app, x, y, what):
    """A real click at a point in the settings page, once the place is the page's: while the
    toolbar's menu goes, it is still the shell's for a frame or two."""
    x, y = settings_point(x, y, app)
    deadline = time.time() + 5
    while (hit := app.cmd("hit", x, y)) != "page":
        if time.time() > deadline:
            raise TimeoutError(f"{what} wasn't pressed: a press there lands on {hit}, not on the settings page")
        time.sleep(0.02)
    app.cmd("click", x, y)


def settings_click(app, selector):
    """Clicks the middle of what selector finds in the settings page, after checking that
    a press there lands on it: when something else is on top, it says what. Scrolled to
    first, as one page of Settings holds more than the window shows."""
    settings_painted(app)
    x, y, on = settings(app, f"""(()=>{{const e=document.querySelector({json.dumps(selector)});e.scrollIntoView({{block:'nearest',behavior:'instant'}});const r=e.getBoundingClientRect(),x=r.x+r.width/2,y=r.y+r.height/2,
        t=document.elementFromPoint(x,y);return [x,y,e===t||e.contains(t)?'':(t?t.outerHTML.slice(0,160):'nothing')+' at '+[Math.round(x),Math.round(y)]+' of '+[innerWidth,innerHeight]]}})()""")
    if on:
        raise RuntimeError(f"{selector} is under {on}")
    settings_press(app, x, y, selector)


def settings_click_found(app, find):
    """Clicks the element the JavaScript expression find returns, once it is there: a menu
    item or a dialog's button, which the page draws a frame after it is asked for."""
    settings_painted(app)
    expr = f"(()=>{{const e=({find});if(!e)return null;e.scrollIntoView({{block:'nearest',behavior:'instant'}});const r=e.getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]}})()"
    deadline = time.time() + 5
    while (at := settings(app, expr)) is None:
        if time.time() > deadline:
            raise TimeoutError(f"nothing found by {find}")
        time.sleep(0.1)
    settings_press(app, *at, find)


def labelled(label):
    """The selector of what has this label. Its other letters, a long dash in an extension's name,
    go in as CSS writes them: JSON's \\u2014 is only u2014 in a selector, and finds nothing."""
    return '[aria-label="' + "".join(c if c.isascii() and c not in '"\\' else f"\\{ord(c):x} " for c in label) + '"]'


def remove_in_settings(app, name):
    """Removes an extension as a person does: its row's menu, Remove…, then the dialog's
    Remove, which asks first."""
    settings_click(app, labelled("Actions for " + name))
    settings_click_found(app, "[...document.querySelectorAll('[role=menuitem]')].find(b=>b.textContent.trim()==='Remove…')")
    settings_click_found(app, "[...document.querySelectorAll('dialog[open] button')].find(b=>b.textContent.trim()==='Remove')")


def menu_click(app, selector):
    """Clicks something in the extensions menu, once the window knows the menu is the
    shell's: its rectangle reaches the window a frame or two after it is drawn."""
    x, y = drive_first_app.center(app, selector)
    deadline = time.time() + 5
    while app.cmd("hit", x, y) != "shell":
        if time.time() > deadline:
            raise TimeoutError(f"{selector} never became the shell's: a press there lands on {app.cmd('hit', x, y)}")
        time.sleep(0.02)
    app.cmd("click", x, y)


def row(name):
    """An installed extension's row, or a store item's, by name."""
    return labelled(name)


# Whether the toolbar has the Extensions button.
HAS_BUTTON = "!!document.querySelector('[aria-label=Extensions]')"

INSTALLED = "[...document.querySelectorAll('section[aria-labelledby=pbx-installed] .pbx-extension')].map(e=>e.getAttribute('aria-label'))"


def open_extension_settings(app):
    """The extension manager, from the toolbar's menu, or with none installed, when there is no
    button, by the menu bar's Extensions."""
    if app.js(HAS_BUTTON):
        click(app, "[aria-label='Extensions']")
        app.wait("!!document.querySelector('.pbx-menu')")
        menu_click(app, ".pbx-manage")
    else:
        app.js(f"(chrome.send('shell',[{json.dumps(json.dumps({'t': 'run', 'text': 'app.extensions'}))}]),1)")
    # Its tab may have been behind another, with its page there all along: a press before it is
    # the one shown lands on the page in front.
    settings_wait(app, "document.visibilityState==='visible'&&!!document.querySelector('#pbx-installed')", 30)


def close_settings(app):
    """Cmd+W closes the settings tab, the active one, as it closes any tab; its page is gone
    once the driver finds none to evaluate in."""
    app.cmd("key", "cmd+w")
    deadline = time.time() + 10
    while not app.cmd("evalsettings", "1").startswith("ERR"):
        if time.time() > deadline:
            raise TimeoutError("the settings tab stayed open")
        time.sleep(0.05)


def press_too_soon(app, what, question=".pbx-prompt", answer=".pbx-prompt-buttons button:last-child"):
    """Presses a question's answer as it comes up, in the first half second, in which it takes no
    press (sdk/question.js). The shell says whether the press came that soon: one that came later
    is an answer, and tests nothing."""
    asked = f"document.querySelector({json.dumps(question)})"
    app.wait(f"!!{asked}", 60)
    app.js(f"(window.tooSoon=null,addEventListener('pointerdown',()=>{{window.tooSoon={asked}.hasAttribute('data-waiting')}},{{capture:true,once:true}}),1)")
    menu_click(app, answer)
    app.wait("window.tooSoon!==null", 5)
    if not app.js("window.tooSoon"):
        raise RuntimeError(f"{what}: the press came after the half second, so it answered")
    time.sleep(1)
    check(f"{what}: a press as the question comes up does nothing", app.js(f"!!{asked}"))


def answer_prompt(app, yes=True):
    """Waits for the prompt the shell shows over the page, answers it once it takes presses, and
    returns what it said."""
    app.wait("!!document.querySelector('.pbx-prompt')", 60)
    app.wait("document.hasFocus()", 5)  # The page had the keyboard; the question takes it.
    app.wait("!document.querySelector('.pbx-prompt[data-waiting]')", 5)
    text = app.js("document.querySelector('.pbx-prompt').innerText")
    # The answer is the last button, Add or Remove, however it is drawn; Cancel the first.
    menu_click(app, ".pbx-prompt-buttons button:" + ("last-child" if yes else "first-child"))
    app.wait("!document.querySelector('.pbx-prompt')", 20)
    return text


def install_from_store(app, extension, store=None):
    """Installs from the mock store's page, as a person does: its button, then yes."""
    visit(app, (store or STORE) + "/")
    item = f"li[data-id={extension}]"
    app.wait(f"!!document.querySelector({json.dumps(item)})", 20, page=True)
    drive_first_app.page_click(app, item + " button")
    prompt = answer_prompt(app)
    app.wait(f"document.querySelector({json.dumps(item + ' .status')}).textContent==='Installed'", 60, page=True)
    return prompt


def buttons(app):
    """The pinned buttons' labels."""
    return app.js("[...document.querySelectorAll('.pbx-action')].map(e=>e.getAttribute('aria-label'))")


def pin(app, name, on):
    click(app, "[aria-label='Extensions']")
    app.wait("!!document.querySelector('.pbx-menu')")
    menu_click(app, labelled(("Pin " if on else "Unpin ") + name))
    app.wait(f"!!document.querySelector({json.dumps(labelled(('Unpin ' if on else 'Pin ') + name))})")
    app.cmd("key", "escape")
    app.wait("!document.querySelector('.pbx-menu')")


def popup_box(app):
    return [float(v) for v in app.cmd("popup").split()]


def open_popup(app):
    """Presses the pinned button and returns the popup's box once it has its size."""
    click(app, ".pbx-action")
    deadline = time.time() + 20
    while popup_box(app)[2] <= 25 and time.time() < deadline:
        time.sleep(0.1)
    return popup_box(app)


def kept_compiled(profile, address):
    """Whether the profile keeps the script at address compiled."""
    for name in glob.glob(os.path.join(profile, "chromium", "Code Cache", "js", "*")):
        try:
            with open(name, "rb") as f:
                if address.encode() in f.read(4096):
                    return True
        except (FileNotFoundError, IsADirectoryError):
            pass
    return False


def pages_seen(app):
    """Loads a page and returns how many pages the test extension says it has counted."""
    visit(app, drive_first_app.URL_A)
    app.wait("!!document.documentElement.dataset.pbTestExtension", 30, page=True)
    return json.loads(app.js("document.documentElement.dataset.pbTestExtension", page=True))["pages"]


def extension_checks():
    profile = new_profile()
    app = App(profile, MOCK_STORE)
    check("in a new profile the toolbar has no Extensions button", not app.js(HAS_BUTTON))

    # Before any extension, the page gets its ad script.
    visit(app, PAGE)
    check("with no extension the ad host answers", fetch_ad(app) == "reached")

    # The store is a page to visit. Its buttons install as the Chrome Web Store's do.
    prompt = install_from_store(app, TEST_ID)
    check("the install prompt names the extension and says what it can do", TEST_NAME in prompt and "Read and change what's on every site" in prompt and "storage" not in prompt, prompt)
    check("the test extension installs from the mock store's page", True)
    app.wait(HAS_BUTTON, 10)
    check("and the toolbar has the Extensions button", True)
    prompt = install_from_store(app, UBOL_ID)
    check("uBlock Origin Lite installs from the mock store's page", "Read and change what's on every site" in prompt, prompt)

    open_extension_settings(app)
    check("the extension manager opens from the toolbar's menu", True)
    check("and lists both", sorted(settings(app, INSTALLED)) == sorted([TEST_NAME, UBOL_NAME]), settings(app, INSTALLED))

    # Load unpacked, through the chooser the driver answers for the user.
    app.cmd("choose", os.path.join(ROOT, "tools/test-extension"))
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).filter(n=>n==={json.dumps(TEST_NAME)}).length===2", 30)
    check("Load unpacked adds the folder's extension beside the packaged one", True)

    # One that names no site, but runs a script in every page, says it reaches them.
    scripts = tempfile.mkdtemp(prefix="pb-scripts-")
    with open(os.path.join(scripts, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "Scripts alone", "version": "1.0", "content_scripts": [{"matches": ["https://a.example/*"], "js": ["a.js"]}]}, f)
    open(os.path.join(scripts, "a.js"), "w").close()
    app.cmd("choose", scripts)
    settings_click(app, "#pbx-load-unpacked")
    settings_wait(app, f"({INSTALLED}).includes('Scripts alone')", 30)
    settings_click(app, "[aria-label='Actions for Scripts alone']")
    settings_click_found(app, "[...document.querySelectorAll('[role=menuitem]')].find(b=>b.textContent.trim()==='Details')")
    said = settings_wait(app, "document.querySelector('.pbx-details')?.innerText")
    check("the sites an extension's scripts run in are among those it reaches", "Read and change what's on a.example" in said, said)
    remove_in_settings(app, "Scripts alone")
    settings_wait(app, f"!({INSTALLED}).includes('Scripts alone')", 20)

    # Adding one that can't be added, both ways: Settings says so, and the app runs on. A
    # package's end is cut off, one's list of its files' hashes, which the store signs, isn't
    # the store's, and a folder has no extension in it.
    bad = tempfile.mkdtemp(prefix="pb-bad-")
    package = os.path.join(bad, "cut-short.crx")
    with open(os.path.join(STORE_DIR, "crx", TEST_ID + "_1.0.crx"), "rb") as whole, open(package, "wb") as f:
        data = whole.read()
        f.write(data[:-1000])
    listed = os.path.join(bad, "wrong-list.crx")
    size = struct.unpack("<I", data[8:12])[0]
    header = data[12:12 + size] + packer().field(4, gzip.compress(b"[]"))
    with open(listed, "wb") as f:
        f.write(data[:8] + struct.pack("<I", len(header)) + header + data[12 + size:])
    for what, path, button in [("a damaged package", package, ".pbx-heading .text-button:last-child"),
                               ("a package with a list of its files the store didn't sign", listed, ".pbx-heading .text-button:last-child"),
                               ("a folder with no extension", bad, "#pbx-load-unpacked")]:
        app.cmd("choose", path)
        settings_click(app, button)
        settings_wait(app, "!!document.querySelector('[role=alert] .pbx-error')", 30)
        check(f"{what} isn't added, and Settings says so", len(settings(app, INSTALLED)) == 3, settings(app, INSTALLED))
        settings_click(app, "[role=alert] button")
        settings_wait(app, "!document.querySelector('[role=alert]')", 10)

    close_settings(app)

    # The content script runs in a page, talks to its service worker, and the worker
    # counts in storage and sets the badge through Go.
    visit(app, drive_first_app.URL_A)
    app.wait("!!document.documentElement.dataset.pbTestExtension", 30, page=True)
    answer = json.loads(app.js("document.documentElement.dataset.pbTestExtension", page=True))
    check("a content script runs and its message is answered by the service worker", answer["pages"] >= 1 and answer["tab"] > 0, answer)
    app.wait("!!document.documentElement.dataset.pbTabMessages", 20, page=True)
    back = json.loads(app.js("document.documentElement.dataset.pbTabMessages", page=True))
    check("the service worker messages the tab with tabs.sendMessage and tabs.connect", back["sent"] == back["got"] == app.js("location.href", page=True), back)
    # Extensions see every tab, a workspace's too, without being told which it is in.
    tab = int(app.cmd("opentab", "0a1b2c3d", drive_first_app.URL_A))
    app.wait("!!document.documentElement.dataset.pbTestExtension", 30, tab=tab)
    answer = json.loads(app.js("document.documentElement.dataset.pbTestExtension", tab=tab))
    check("a content script runs in a workspace's tab too, and its service worker answers", answer["tab"] == tab, answer)

    # uBlock Origin Lite blocks the ad host.
    visit(app, PAGE)
    check("uBlock Origin Lite blocks a known ad host", fetch_ad(app) == "blocked")

    # chrome.downloads.download: a row in Downloads like any other, under the name asked
    # for, its id the call's answer.
    name = "pb-extension-%d.html" % int(time.time())
    visit(app, PAGE + "?download=" + TEST_ID + "&as=" + name)
    app.wait("!!document.documentElement.dataset.pbDownload", 20, page=True)
    started = json.loads(app.js("document.documentElement.dataset.pbDownload", page=True))
    saved = []
    deadline = time.time() + 20
    while time.time() < deadline and not saved:
        try:
            with open(os.path.join(profile, "downloads.json")) as f:
                saved = [d for d in json.load(f)["downloads"] if d["name"] == name and d["state"] == "done"]
        except (OSError, ValueError, KeyError):
            pass
        time.sleep(0.3)
    check("chrome.downloads.download saves the file under the name asked for, and answers its id in Downloads",
          bool(saved) and started.get("id") == saved[0]["id"] and os.path.isfile(saved[0].get("path", "")), (started, saved))
    # The two packages the store's page installed above came before it, so they would be saved with it.
    with open(os.path.join(profile, "downloads.json")) as f:
        rows = [d["name"] for d in json.load(f)["downloads"]]
    check("and the packages of the extensions added from the store have no row there", name in rows and not any(n.endswith(".crx") for n in rows), rows)
    for d in saved:
        try:
            os.remove(d["path"])
        except OSError:
            pass
    visit(app, PAGE)

    # Pinning.
    check("no button is pinned at first", buttons(app) == [])
    pin(app, TEST_NAME, True)
    check("pinning puts the extension's button in the toolbar", buttons(app) == [TEST_NAME], buttons(app))
    app.wait("!!document.querySelector('.pbx-action .pbx-badge')", 20)
    check("the button shows the badge its service worker set", int(app.js("document.querySelector('.pbx-action .pbx-badge').textContent")) >= 1)

    # A picture of the tab the page is in.
    visit(app, PAGE + "?capture")
    app.wait("!!document.documentElement.dataset.pbCapture", 20, page=True)
    shot = json.loads(app.js("document.documentElement.dataset.pbCapture", page=True))
    check("tabs.captureVisibleTab takes a picture of the tab", shot.get("url") == "data:image/png;base64," and shot["length"] > 1000, shot)

    # The cookie stores, which ended the app while nothing answered for them.
    visit(app, PAGE + "?cookies")
    app.wait("!!document.documentElement.dataset.pbCookies", 20, page=True)
    seen = json.loads(app.js("document.documentElement.dataset.pbCookies", page=True))
    check("chrome.cookies has one store, with the tab in it", len(seen.get("stores", [])) == 1 and seen["tab"] in seen["stores"][0]["tabIds"], seen)
    visit(app, PAGE)

    # A second window: the extension opens one, finds it in front, and closes it.
    visit(app, PAGE + "?windows=" + TEST_ID)
    app.wait("!!document.documentElement.dataset.pbWindows", 20, page=True)
    seen = json.loads(app.js("document.documentElement.dataset.pbWindows", page=True))
    check("chrome.windows opens, finds and closes a second window",
          seen.get("windows") == 2 and seen["made"] != seen["own"] and seen["madeTabs"] == 1
          and seen["front"] == seen["made"] and seen["gone"] == seen["made"] and seen["left"] == 1, seen)
    visit(app, PAGE)

    # The popup: a view of its own under the button, running the extension's page.
    icon = "document.querySelector('.pbx-action img')?.src"
    first_icon = app.js(icon)
    x, y, w, h = open_popup(app)
    bx, by, bw, bh = app.js("(()=>{const r=document.querySelector('.pbx-action').getBoundingClientRect();return [r.x,r.y,r.width,r.height]})()")
    check("the popup opens under its button", w >= 240 and h > 25 and abs((x + w) - (bx + bw)) <= 1 and y >= by + bh, (x, y, w, h, bx, by, bw, bh))
    deadline = time.time() + 20
    pages = ""
    while not pages and time.time() < deadline:
        pages = json.loads(app.cmd("evalpopup", "document.getElementById('pages').textContent") or '""')
        time.sleep(0.1)
    tabs = json.loads(app.cmd("evalpopup", "[...document.querySelectorAll('li')].map(e=>e.textContent)"))
    check("the popup's page reads storage and chrome.tabs.query", int(pages) >= 1 and any(PAGE in t for t in tabs), (pages, tabs))
    app.wait(f"{icon}!=={json.dumps(first_icon)}&&{icon}.startsWith('data:image/png')", 20)
    check("the icon it draws on a canvas becomes its button's, by action.setIcon with imageData", True)
    check("the shell marks the button whose popup is open", app.js("!!document.querySelector('.pbx-action.pbx-open')"))
    # Which it is only once the browser takes it: a page that offers one it doesn't take is ended.
    script = json.loads(app.cmd("evalpopup", "document.querySelector('script').src"))
    deadline = time.time() + 20
    while not kept_compiled(profile, script) and time.time() < deadline:
        time.sleep(0.5)
    still = json.loads(app.cmd("evalpopup", "document.getElementById('pages').textContent") or '""')
    check("the popup's script is kept compiled, and the popup is still there", kept_compiled(profile, script) and still == pages, (script, still, pages))

    # A second press on the button closes the popup, and it stays closed.
    click(app, ".pbx-action")
    deadline = time.time() + 10
    while popup_box(app)[2] != 0 and time.time() < deadline:
        time.sleep(0.05)
    time.sleep(0.5)
    check("a second press on the button closes the popup", popup_box(app)[2] == 0 and not app.js("!!document.querySelector('.pbx-action.pbx-open')"), popup_box(app))
    x, y, w, h = open_popup(app)
    check("and a third opens it again", w > 25, (x, y, w, h))

    # Its button calls chrome.tabs.create.
    rows = app.js(drive_first_app.ROWS)
    px, py = json.loads(app.cmd("evalpopup", "(()=>{const r=document.getElementById('open').getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]})()"))
    app.cmd("click", x + px, y + py)
    app.wait(f"{drive_first_app.ROWS}==={rows + 1}", 20)
    check("a click in the popup reaches it, and chrome.tabs.create opens a tab", True)
    deadline = time.time() + 10
    while popup_box(app)[2] != 0 and time.time() < deadline:
        time.sleep(0.1)
    check("the popup closes when the keyboard goes elsewhere", popup_box(app)[2] == 0 and not app.js("!!document.querySelector('.pbx-action.pbx-open')"))
    # The new tab takes the keyboard for its page once it has loaded.
    app.wait(drive_first_app.TAB_READY, 30)
    app.wait("document.hasFocus()", 15, page=True)

    pin(app, TEST_NAME, False)
    check("unpinning takes the button away", buttons(app) == [])
    pin(app, UBOL_NAME, True)
    app.close()

    # Everything survives a restart: what is installed is the engine's to remember, the
    # pin is Go's.
    app = App(profile, MOCK_STORE)
    app.wait("document.querySelectorAll('.pbx-action').length===1", 30)
    check("the pin survives a restart", buttons(app) == [UBOL_NAME], buttons(app))
    visit(app, PAGE)
    check("uBlock Origin Lite still blocks after a restart", fetch_ad(app) == "blocked")
    visit(app, drive_first_app.URL_A)
    app.wait("!!document.documentElement.dataset.pbTestExtension", 30, page=True)
    check("the test extension still runs after a restart", True)

    # Disable and remove.
    open_extension_settings(app)
    check("the extension manager lists all three after a restart", sorted(settings(app, INSTALLED)) == sorted([TEST_NAME, TEST_NAME, UBOL_NAME]), settings(app, INSTALLED))
    settings_click(app, f"{row(UBOL_NAME)} .switch")
    settings_wait(app, f"!document.querySelector({json.dumps(row(UBOL_NAME) + ' .switch')}).checked")
    close_settings(app)
    app.wait("document.querySelectorAll('.pbx-action').length===0", 20)
    check("turning an extension off takes its button away", True)
    visit(app, PAGE)
    check("and it stops blocking", fetch_ad(app) == "reached")

    open_extension_settings(app)
    remove_in_settings(app, UBOL_NAME)
    settings_wait(app, f"!({INSTALLED}).includes({json.dumps(UBOL_NAME)})", 30)
    check("Remove uninstalls it", True)

    # Removing an extension takes what it stored with it: installed again, it has
    # counted no pages.
    close_settings(app)
    before = pages_seen(app)
    open_extension_settings(app)
    for left in (1, 0):
        remove_in_settings(app, TEST_NAME)
        settings_wait(app, f"({INSTALLED}).length==={left}||{left}===0&&({INSTALLED}).length===0", 30)
    close_settings(app)
    app.wait(f"!({HAS_BUTTON})", 10)
    check("with the last one removed the Extensions button goes", True)
    install_from_store(app, TEST_ID)
    after = pages_seen(app)
    check("removing an extension deletes what it stored", before >= 2 and after == 1, (before, after))
    app.close()


def import_checks():
    """Settings' Import brings Chrome · Personal's extensions over from browserdata's test
    home, which the app finds as its home ($HOME): the two the mock store has install by
    their ids with no prompt, and those the store can't have are left out, each with why.
    Then a folder chosen, Thorium's, is the browser it holds."""
    home = tempfile.mkdtemp(prefix="pb-browsers-")
    shutil.copytree(os.path.join(ROOT, "browserdata/testdata/home"), home, dirs_exist_ok=True)
    real_home = os.environ["HOME"]
    os.environ["HOME"] = home
    try:
        app = App(new_profile(), MOCK_STORE)
    finally:
        os.environ["HOME"] = real_home
    open_settings(app)
    # Import is in Profile, which the list of sections names (data-section). The page draws
    # its list a moment after it opens, so it waits for it.
    settings_wait(app, "!!document.querySelector('[data-section=\"profile\"]')", 30)
    settings_click(app, '[data-section="profile"]')
    settings_wait(app, "!!document.querySelector('[aria-label=\"From Chrome\"]')", 30)
    settings_click(app, '[aria-label="From Chrome"]')
    box = "[...document.querySelectorAll('.ui-import-choice')].find(l=>l.textContent.includes(%s))"
    settings_wait(app, "!!(" + box % "'Extensions'" + ")")
    check("Chrome · Personal offers its 2 extensions, unticked", settings(app, f"(()=>{{const l={box % repr('Extensions')};return l.textContent.includes('2')&&!l.querySelector('input').checked}})()"))
    for name in ("Bookmarks", "History", "Extensions"):
        settings_click_found(app, box % repr(name))
    settings_click_found(app, "[...document.querySelectorAll('.ui-import-wizard button')].find(b=>b.textContent.trim()==='Bring over')")
    brought = "document.querySelector('[aria-label=\"From Chrome · Personal\"]')?.innerText||''"
    settings_wait(app, f"({brought}).includes('installed')", 90)
    text = settings(app, brought)
    check("both install from the store by id", "2 extensions installed" in text and TEST_NAME in text and UBOL_NAME in text, text)
    check("those left out say why", "Old Notes left out" in text and "Manifest V2" in text and "my-extension left out" in text and "Other Store Helper left out" in text, text)
    check("with no prompt over the page", app.js("!document.querySelector('.pbx-prompt')"))
    app.cmd("capture", os.path.join(drive_first_app.OUT, "extensions-import.png"))
    # Another browser: a folder chosen, as the driver answers the system's panel, is the
    # browser it holds.
    for name in ("Bring another profile", "Another browser"):
        settings_click_found(app, "[...document.querySelectorAll('.ui-import-wizard button')].find(b=>b.textContent.trim()===%s)" % repr(name))
    app.cmd("choose", os.path.join(home, "Elsewhere/Thorium/User Data"))
    settings_click(app, '[aria-label="From another browser"]')
    settings_wait(app, "[...document.querySelectorAll('.ui-import-wizard h2')].some(h=>h.textContent.includes('Thorium'))", 20)
    check("a folder chosen through the engine's panel is the browser it holds", True)
    close_settings(app)
    open_extension_settings(app)
    check("the extension manager lists both", sorted(settings(app, INSTALLED)) == sorted([TEST_NAME, UBOL_NAME]), settings(app, INSTALLED))
    app.close()


def import_beside_a_question_checks():
    """An import while a question of the person's own is open: the import's extensions are added
    all the same, and the question stays, to be answered."""
    home = tempfile.mkdtemp(prefix="pb-browsers-")
    shutil.copytree(os.path.join(ROOT, "browserdata/testdata/home"), home, dirs_exist_ok=True)
    real_home = os.environ["HOME"]
    os.environ["HOME"] = home
    try:
        app = App(new_profile(), MOCK_STORE)
    finally:
        os.environ["HOME"] = real_home
    open_settings(app)
    settings_wait(app, "!!document.querySelector('[data-section=\"profile\"]')", 30)
    settings_wait(app, "performance.getEntriesByType('paint').length>0", 10)
    settings_click(app, '[data-section="profile"]')
    settings_wait(app, "!!document.querySelector('[aria-label=\"From Chrome\"]')", 30)
    settings_click(app, '[aria-label="From Chrome"]')
    choice = "[...document.querySelectorAll('.ui-import-choice')].find(l=>l.textContent.includes('Extensions'))"
    settings_wait(app, f"!!({choice})")
    settings_click_found(app, choice)
    # The question, in a tab of its own; Settings, behind it, is then told by its own script.
    drive_first_app.new_tab(app, STORE + "/")
    item = f"li[data-id={FN_ID}]"
    app.wait(f"!!document.querySelector({json.dumps(item)})", 20, page=True)
    drive_first_app.page_click(app, item + " button")
    app.wait("!!document.querySelector('.pbx-prompt')", 60)
    asked = app.js("document.querySelector('.pbx-prompt').innerText")
    settings(app, "[...document.querySelectorAll('.ui-import-wizard button')].find(b=>b.textContent.trim()==='Bring over').click();0")
    settings_wait(app, "(document.querySelector('[aria-label=\"From Chrome · Personal\"]')?.innerText||'').includes('2 extensions installed')", 90)
    check("an import beside an open question adds its extensions", True)
    now = app.js("document.querySelector('.pbx-prompt')?.innerText||''")
    check("the person's own question is still there, unchanged", now == asked and store_name(FN_ID) in now, now)
    answer_prompt(app)
    app.wait(f"document.querySelector({json.dumps(item + ' .status')}).textContent==='Installed'", 60, page=True)
    open_extension_settings(app)
    want = sorted([TEST_NAME, UBOL_NAME, store_name(FN_ID)])
    settings_wait(app, f"({INSTALLED}).length===3", 20)
    check("answered yes, all three are there", sorted(settings(app, INSTALLED)) == want, settings(app, INSTALLED))
    app.close()


def workspace_checks():
    """Deleting Main, the profile's own storage, erases the sites' data there and leaves an
    extension's own: with it gone, the test extension's content script still runs in a page,
    its service worker answers, and its count in storage goes on. The window, whose only web
    tab is Main's, stays with its settings tab, which goes to Work, the first workspace left,
    and New Tab from it opens there."""
    profile = new_profile()
    with open(os.path.join(profile, "workspaces.json"), "w") as f:
        json.dump({"version": 2, "workspaces": [{"id": "", "name": "Main", "color": "#3470d0"}, {"id": "0a1b2c3d", "name": "Work", "color": "#d03434"}]}, f)
    app = App(profile, MOCK_STORE)
    install_from_store(app, TEST_ID)
    before = pages_seen(app)
    drive_first_app.delete_workspace(app, "", close=False)
    drive_first_app.erased(app, "")
    left = drive_first_app.tabs_of(app)["tabs"]
    check("deleting Main, which the window's only web tab is in, keeps the window, with its settings tab", [t.get("page") for t in left] == ["settings"], left)
    drive_first_app.new_tab(app, drive_first_app.URL_A)
    left = drive_first_app.tabs_of(app)
    check("and New Tab from it opens in Work", next(t for t in left["tabs"] if t["id"] == left["active"]).get("workspace") == "0a1b2c3d", left)
    after = pages_seen(app)
    check("with Main deleted and its storage erased, the test extension still runs and keeps its count", after > before, (before, after))
    app.close()


def sites_checks():
    """An extension with access to one site is told the address and title of tabs there, and
    not of any other. Its script on the page asks its background, which asks for every tab."""
    folder = tempfile.mkdtemp(prefix="pb-one-site-")
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "One site", "version": "1.0", "permissions": ["storage"], "host_permissions": ["http://localhost/*"], "background": {"service_worker": "background.js"},
                   "content_scripts": [{"matches": ["http://localhost/*"], "js": ["content.js"]}]}, f)
    with open(os.path.join(folder, "background.js"), "w") as f:
        f.write("chrome.runtime.onMessage.addListener((m, s, answer) => { chrome.tabs.query({}, answer); return true; });\n")
    with open(os.path.join(folder, "content.js"), "w") as f:
        f.write("chrome.runtime.sendMessage('tabs', (t) => (document.documentElement.dataset.pbTabs = JSON.stringify(t)));\n"
                "chrome.i18n.getAcceptLanguages().then((l) => (document.documentElement.dataset.pbLanguages = JSON.stringify(l)));\n"
                "(async () => { const s = chrome.storage.sync, was = (await s.get('visits')).visits ?? 0; await s.set({ visits: was + 1 });\n"
                "  const refused = await s.set({ big: 'x'.repeat(9000) }).then(() => '', (e) => e.message);\n"
                "  return { was, now: (await s.get('visits')).visits, refused }; })().catch((e) => e.message).then((r) => (document.documentElement.dataset.pbSync = JSON.stringify(r)));\n")
    profile = new_profile()
    app = App(profile)
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).includes('One site')", 30)
    close_settings(app)
    visit(app, PAGE + "plain?private")
    drive_first_app.new_tab(app, PAGE.replace("127.0.0.1", "localhost") + "plain?its-own")
    app.wait("!!document.documentElement.dataset.pbTabs", 30, page=True)
    told = json.loads(app.js("document.documentElement.dataset.pbTabs", page=True))
    check("an extension with access to one site is told of its tab there", [t.get("title") for t in told if "its-own" in t.get("url", "")] == ["Ads"], told)
    app.wait("!!document.documentElement.dataset.pbLanguages", 20, page=True)
    languages = json.loads(app.js("document.documentElement.dataset.pbLanguages", page=True))
    check("chrome.i18n.getAcceptLanguages answers", len(languages) > 0, languages)
    kept = lambda: (app.wait("!!document.documentElement.dataset.pbSync", 20, page=True), json.loads(app.js("document.documentElement.dataset.pbSync", page=True)))[1]
    first = kept()
    check("chrome.storage.sync keeps what is put in it, and refuses an item over Chrome's 8 KB", isinstance(first, dict) and (first["was"], first["now"]) == (0, 1) and "quota exceeded" in first["refused"], first)
    others = [t for t in told if "its-own" not in t.get("url", "")]
    check("and nothing of a tab on another site but that it is there", bool(others) and not any(t.get("url") or t.get("title") or t.get("favIconUrl") for t in others), others)
    app.close()
    app = App(profile)
    visit(app, PAGE.replace("127.0.0.1", "localhost") + "plain?again")
    again = kept()
    check("and has it after a restart", isinstance(again, dict) and again["was"] >= 1, again)
    app.close()


def internal_checks():
    """Extensions don't see our own tabs (docs/extensions.md): with the settings tab open
    and active, the test extension's content script, which matches every address, doesn't
    run in the settings page, and its chrome.tabs.query, which its popup shows, lists the
    web tab and not the settings tab."""
    app = App(new_profile(), MOCK_STORE)
    # The window starts on a new tab: a web tab first.
    drive_first_app.open_in(app, "", PAGE)
    install_from_store(app, TEST_ID)
    pin(app, TEST_NAME, True)
    visit(app, PAGE)
    app.wait("!!document.documentElement.dataset.pbTestExtension", 30, page=True)
    app.cmd("key", "cmd+,")
    settings_wait(app, "!!document.querySelector('h1')", 30)
    check("the content script, which matches every address, doesn't run in the settings page",
          settings(app, "document.documentElement.dataset.pbTestExtension===undefined") is True)
    open_popup(app)
    deadline = time.time() + 20
    tabs = []
    while not tabs and time.time() < deadline:
        tabs = json.loads(app.cmd("evalpopup", "[...document.querySelectorAll('li')].map(e=>e.textContent)") or "[]")
        time.sleep(0.1)
    check("its chrome.tabs.query lists the web tab, and not the settings tab", any(PAGE in t for t in tabs) and not any(t.startswith("chrome://") for t in tabs), tabs)
    app.close()


def extension_quit_checks():
    """An app that quits while a message still waits for an extension whose background never
    started ends cleanly, and keeps the cookie set just before. The extension's worker throws
    as it starts, as one that uses an API we don't have does, and its script in every page
    opens a port to it, which then waits for good."""
    folder = tempfile.mkdtemp(prefix="pb-never-starts-")
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "Never starts", "version": "1.0", "background": {"service_worker": "background.js"},
                   "content_scripts": [{"matches": ["<all_urls>"], "js": ["content.js"]}]}, f)
    with open(os.path.join(folder, "background.js"), "w") as f:
        f.write("chrome.notAnApi.onEvent.addListener(() => {});\n")
    with open(os.path.join(folder, "content.js"), "w") as f:
        f.write("chrome.runtime.connect();\ndocument.documentElement.dataset.pbNeverStarts = 'asked';\n")

    # A quit with the question before an install still open.
    app = App(new_profile(), MOCK_STORE)
    visit(app, STORE + "/")
    item = f"li[data-id={TEST_ID}]"
    app.wait(f"!!document.querySelector({json.dumps(item)})", 20, page=True)
    drive_first_app.page_click(app, item + " button")
    app.wait("!!document.querySelector('.pbx-prompt')", 60)
    app.close()
    check("the app quits cleanly while it asks whether to add an extension", app.proc.returncode == 0, f"exit {app.proc.returncode}")

    profile = new_profile()
    app = App(profile)
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).includes('Never starts')", 30)
    line = "document.querySelector('.pbx-extension[aria-label=\"Never starts\"] .pbx-line').textContent"
    try:
        said = settings_wait(app, f"{line}.includes(\"Doesn't fully work in Project B yet\")", 30)
    except TimeoutError:
        said = False
    check("Settings says an extension whose background can't start doesn't fully work", bool(said), settings(app, line))
    close_settings(app)
    visit(app, PAGE + "plain")
    app.wait("document.documentElement.dataset.pbNeverStarts==='asked'", 30, page=True)
    app.js("(document.cookie='kept=yes;max-age=86400',1)", page=True)
    # The page's port reaches the browser, and the cookie its store, well within this.
    time.sleep(1)
    app.close()
    check("the app quits cleanly while a message waits for an extension that never started", app.proc.returncode == 0, f"exit {app.proc.returncode}")
    with open(os.path.join(folder, "background.js"), "w") as f:
        f.write("chrome.runtime.onConnect.addListener(() => {});\n")
    app = App(profile)
    visit(app, PAGE + "plain")
    kept = app.js("document.cookie", page=True)
    check("and a cookie set just before the quit is there at the next start", "kept=yes" in kept, kept)
    # Its background starts now, and the page above opened a port to it.
    open_extension_settings(app)
    settings_wait(app, f"({INSTALLED}).includes('Never starts')", 30)
    time.sleep(2)  # As long as a failed start had to be told.
    check("and one whose background starts has its usual row", "fully work" not in settings(app, line), settings(app, line))
    app.close()


def update_checks():
    """An extension from the store is brought up to date soon after a start, with its pin and
    what it stored kept, and the old version's folder gone. A version that asks for more is off
    until the person allows it, over a start too. From a store of this part's own, so the
    shared one keeps its 1.0."""
    folder = tempfile.mkdtemp(prefix="pb-store-")

    def release(*version):
        subprocess.check_call([sys.executable, os.path.join(ROOT, "tools/pack-test-extension.py"), *version, "--store", folder], stdout=subprocess.DEVNULL)

    release("1.0")
    store, address = start_store(folder)
    try:
        ours = store_switches(address) + UNSIGNED
        profile = new_profile()
        versions = lambda: sorted(os.listdir(os.path.join(profile, "chromium", "Extensions", TEST_ID)))
        version = "document.querySelector('.pbx-extension .secondary')?.textContent||''"

        app = App(profile, ours)
        install_from_store(app, TEST_ID, address)
        pin(app, TEST_NAME, True)
        before = pages_seen(app)
        app.close()

        release("1.1")
        app = App(profile, ours)
        open_extension_settings(app)
        settings_wait(app, f"({version}).startsWith('1.1')", 60)
        check("soon after a start the store's newer version is installed", True)
        close_settings(app)
        check("it is on, its pin kept", app.js("document.querySelectorAll('.pbx-action').length") == 1)
        after = pages_seen(app)
        check("and what it stored", after > before, (before, after))
        deadline = time.time() + 10
        while len(versions()) > 1 and time.time() < deadline:
            time.sleep(0.2)
        check("the old version's folder is gone", len(versions()) == 1 and versions()[0].startswith("1.1"), versions())
        app.close()

        release("1.2", "nativeMessaging")
        app = App(profile, ours)
        waiting = "[aria-label='Extensions, 1 is waiting for you']"
        app.wait(f"!!document.querySelector({json.dumps(waiting)})", 60)
        check("a version that asks for more calls the person to the Extensions button", True)
        check("and is off, its button gone", app.js("document.querySelectorAll('.pbx-action').length") == 0)
        app.close()

        app = App(profile, ours)
        app.wait(f"!!document.querySelector({json.dumps(waiting)})", 10)
        check("a start later it still waits", True)

        # Settings has the keyboard when its switch asks, and the question takes it.
        click(app, waiting)
        app.wait("!!document.querySelector('.pbx-menu')")
        menu_click(app, ".pbx-manage")
        settings_wait(app, "!!document.querySelector('.pbx-extension input[role=switch]')", 30)
        settings_click(app, ".pbx-extension input[role=switch]")
        app.wait("!!document.querySelector('.pbx-prompt')")
        check("asked from Settings, the question is there once", settings(app, "document.querySelectorAll('dialog').length") == 0)
        app.wait("document.hasFocus()&&document.activeElement.textContent.trim()==='Keep off'&&document.activeElement.matches(':focus-visible')")
        app.cmd("key", "escape")
        app.wait("!document.querySelector('.pbx-prompt')")
        settings_wait(app, "document.hasFocus()", 5)
        check("Escape closes it alone, and Settings has the keyboard back", settings(app, "!document.querySelector('.pbx-extension input[role=switch]').checked"))
        close_settings(app)

        click(app, waiting)
        app.wait("!!document.querySelector('.pbx-asking')")
        menu_click(app, ".pbx-asking")
        said = answer_prompt(app)
        check("the question has only what is new", "Talk to other apps on this computer" in said and "every site" not in said, said)
        app.wait("document.querySelectorAll('.pbx-action').length===1", 20)
        check("allowed, it is on again", app.js(HAS_BUTTON))
        last = pages_seen(app)
        check("and runs, with what it stored", last > after, (after, last))
        app.close()
    finally:
        store.terminate()


def navigation_checks():
    """chrome.webNavigation: an extension hears of each step of a load in a tab's page and its
    frame, in Chrome's order, of a page's own changes of address, of a tab a link opened and of a
    load that failed; and it is given a tab's frames."""
    class Site(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            body = b"<!doctype html><title>Frame</title>" if self.path == "/frame" else b"<!doctype html><title>Page</title><a target=_blank href=/other style='display:block;height:200px'>other</a><iframe src=/frame></iframe>"
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *a):
            pass

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    site = f"http://127.0.0.1:{server.server_port}/"
    folder = tempfile.mkdtemp(prefix="pb-navigation-")
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "Navigation", "version": "1.0", "permissions": ["webNavigation"], "background": {"service_worker": "background.js"},
                   "content_scripts": [{"matches": ["http://127.0.0.1/*"], "js": ["content.js"]}]}, f)
    with open(os.path.join(folder, "background.js"), "w") as f:
        f.write("""const seen = [];
for (const name of ['onBeforeNavigate', 'onCommitted', 'onDOMContentLoaded', 'onCompleted', 'onErrorOccurred', 'onReferenceFragmentUpdated', 'onHistoryStateUpdated', 'onCreatedNavigationTarget'])
  chrome.webNavigation[name].addListener((d) => seen.push({ name, ...d }), { url: [{ hostEquals: '127.0.0.1' }] });
chrome.runtime.onMessage.addListener((m, s, answer) => {
  chrome.webNavigation.getAllFrames({ tabId: s.tab.id }).then(async (frames) => answer({ tab: s.tab.id, seen, frames, top: await chrome.webNavigation.getFrame({ tabId: s.tab.id, frameId: 0 }), none: await chrome.webNavigation.getFrame({ tabId: 9999, frameId: 0 }) }));
  return true;
});
""")
    with open(os.path.join(folder, "content.js"), "w") as f:
        f.write("addEventListener('ask', () => chrome.runtime.sendMessage('seen', (a) => (document.documentElement.dataset.pbSeen = JSON.stringify(a))));\n")
    app = App(new_profile())
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).includes('Navigation')", 30)
    close_settings(app)

    def told():
        app.js("delete document.documentElement.dataset.pbSeen;dispatchEvent(new Event('ask'));0", page=True)
        app.wait("!!document.documentElement.dataset.pbSeen", 20, page=True)
        return json.loads(app.js("document.documentElement.dataset.pbSeen", page=True))

    try:
        visit(app, site)
        app.wait("document.readyState==='complete'", 20, page=True)
        answer = told()
        steps = ["onBeforeNavigate", "onCommitted", "onDOMContentLoaded", "onCompleted"]
        page = [e["name"] for e in answer["seen"] if e.get("frameId") == 0 and e["url"] == site]
        frame = [e for e in answer["seen"] if e["url"] == site + "frame"]
        check("webNavigation tells each step of a page's load, in order", page == steps, page)
        check("and of its frame's, as the page's child", [e["name"] for e in frame] == steps and all(e["frameId"] > 0 and e["parentFrameId"] == 0 for e in frame), frame)
        committed = next(e for e in answer["seen"] if e["name"] == "onCommitted" and e["url"] == site)
        check("a typed address is told as one", "from_address_bar" in committed["transitionQualifiers"] and committed["tabId"] == answer["tab"], committed)
        check("getAllFrames has the page and its frame", sorted(f["url"] for f in answer["frames"]) == [site, site + "frame"], answer["frames"])
        check("getFrame has the page, and nothing of a tab that isn't there", answer["top"]["url"] == site and answer["none"] is None, (answer["top"], answer["none"]))
        app.js("history.pushState({},'','/pushed');location.hash='part';0", page=True)
        time.sleep(1)
        moved = [(e["name"], e["url"]) for e in told()["seen"] if e["name"] in ("onHistoryStateUpdated", "onReferenceFragmentUpdated")]
        check("a page's own changes of address are told", moved == [("onHistoryStateUpdated", site + "pushed"), ("onReferenceFragmentUpdated", site + "pushed#part")], moved)
        drive_first_app.page_click(app, "a")
        drive_first_app.loaded(app, site + "other")
        app.wait("document.readyState==='complete'", 20, page=True)
        answer = told()
        new = [e["name"] for e in answer["seen"] if e["tabId"] == answer["tab"] and e["url"] == site + "other"]
        check("a link's new tab is told of before its load", new == ["onCreatedNavigationTarget"] + steps, new)
        source = next(e for e in answer["seen"] if e["name"] == "onCreatedNavigationTarget")
        check("with the tab the link is in", source["sourceTabId"] == committed["tabId"] and source["sourceFrameId"] == 0, source)
        with socket.socket() as closed:  # A port nothing listens on.
            closed.bind(("127.0.0.1", 0))
            missing = f"http://127.0.0.1:{closed.getsockname()[1]}/"
        app.js(f"(()=>{{const f=document.createElement('iframe');f.src={json.dumps(missing)};document.body.append(f);return 0}})()", page=True)
        time.sleep(2)
        failed = [e for e in told()["seen"] if e["url"] == missing]
        check("a load that failed is told with its error", [e["name"] for e in failed] == ["onBeforeNavigate", "onErrorOccurred"] and failed[1]["error"] == "net::ERR_CONNECTION_REFUSED", failed)
        app.close()
    finally:
        server.shutdown()


def menu_checks():
    """chrome.contextMenus: what an extension puts in a page's menu as it is installed shows for a
    real right click on what it is for, a choice reaches its service worker, and the items are
    there again after a restart, though it makes them once."""
    page_html = b"<!doctype html><title>Menu</title><p id=text style='height:120px;margin:0'>words</p><a id=link href=/other style='display:block;height:120px'>a link</a>"

    class Site(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(page_html)))
            self.end_headers()
            self.wfile.write(page_html)

        def log_message(self, *a):
            pass

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    site = f"http://127.0.0.1:{server.server_port}/"
    folder = tempfile.mkdtemp(prefix="pb-menus-")
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "Menus", "version": "1.0", "permissions": ["contextMenus", "storage"], "background": {"service_worker": "background.js"},
                   "content_scripts": [{"matches": ["http://127.0.0.1/*"], "js": ["content.js"]}]}, f)
    with open(os.path.join(folder, "background.js"), "w") as f:
        f.write("""chrome.runtime.onInstalled.addListener(() => {
  chrome.contextMenus.create({ id: 'link', title: 'Keep this link', contexts: ['link'] });
  chrome.contextMenus.create({ id: 'loud', title: 'Loud', type: 'checkbox', contexts: ['page'] });
  chrome.contextMenus.create({ id: 'again', title: 'Again', contexts: ['page'] }, () =>
    chrome.contextMenus.create({ id: 'again', title: 'Again' }, () => chrome.storage.local.set({ twice: chrome.runtime.lastError?.message || '' })));
});
chrome.contextMenus.onClicked.addListener(async (info, tab) => {
  const { told = [] } = await chrome.storage.local.get('told');
  await chrome.storage.local.set({ told: [...told, { ...info, tab: tab.id }] });
});
""")
    with open(os.path.join(folder, "content.js"), "w") as f:
        f.write("setInterval(async () => (document.documentElement.dataset.pbTold = JSON.stringify(await chrome.storage.local.get())), 200);\n")
    profile = new_profile()
    app = App(profile)
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).includes('Menus')", 30)
    close_settings(app)
    rows = "[...document.querySelectorAll('[role=menu] [role^=menuitem]')].map(e=>e.querySelector('.ui-menu-label').textContent)"

    def told(want):
        app.wait(f"JSON.parse(document.documentElement.dataset.pbTold||'{{}}').told?.length==={want}", 20, page=True)
        return json.loads(app.js("document.documentElement.dataset.pbTold", page=True))

    def choose(title):
        app.wait(f"(e=>e&&(e.click(),1))([...document.querySelectorAll('[role=menu] [role^=menuitem]')].find(e=>e.querySelector('.ui-menu-label').textContent==={json.dumps(title)}))")

    try:
        visit(app, site)
        drive_first_app.page_click(app, "#link", "rightclick")
        app.wait(f"{rows}.length>0", 10)
        shown = app.js(rows)
        check("a right click on a link has the extension's item, last", [r for r in shown if r != "Inspect"][-1:] == ["Keep this link"] and "Loud" not in shown, shown)
        choose("Keep this link")
        got = told(1)
        click = got["told"][0]
        check("the choice reaches its service worker, with the link", click["menuItemId"] == "link" and click["linkUrl"] == site + "other" and click["pageUrl"] == site and click["frameId"] == 0 and click["tab"] > 0, click)
        check("an id used twice is an error, not a second item", "duplicate id again" in got["twice"], got["twice"])
        drive_first_app.page_click(app, "#text", "rightclick")
        app.wait(f"{rows}.includes('Menus')", 10)
        choose("Menus")
        app.wait(f"{rows}.includes('Loud')", 10)
        choose("Loud")
        click = told(2)["told"][1]
        check("a checkbox says what it was and is", click["wasChecked"] is False and click["checked"] is True, click)
        app.close()

        app = App(profile)
        drive_first_app.loaded(app, site)
        drive_first_app.page_click(app, "#text", "rightclick")
        app.wait(f"{rows}.includes('Menus')", 10)
        choose("Menus")
        app.wait(f"{rows}.includes('Loud')", 10)
        on = app.js("[...document.querySelectorAll('[role=menu] [role=menuitemcheckbox]')].map(e=>e.getAttribute('aria-checked'))")
        check("after a restart its items are there, and the checkbox is still on", on == ["true"], on)
        app.close()
    finally:
        server.shutdown()


def press_checks():
    """activeTab: an extension that asks for no site can read a page, run a script in it and take
    its picture once its button is pressed there, not before, and no more once the tab is on
    another site. With two windows side by side the press is over its own window's tab."""
    folder = tempfile.mkdtemp(prefix="pb-press-")
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "Press", "version": "1.0", "permissions": ["activeTab", "scripting", "storage"], "action": {}, "background": {"service_worker": "background.js"}}, f)
    with open(os.path.join(folder, "background.js"), "w") as f:
        # tabs.onUpdated is how it hears of a page nobody pressed it on. What it can do goes in
        # the tab's badge, which the shell shows.
        f.write("""const look = async (tab, how) => {
  const did = async (f) => { try { return await f(); } catch (e) { return e.message.startsWith('Failed to capture') ? e.message : 'refused'; } };
  const seen = (await chrome.tabs.get(tab.id)).url ? 'seen' : 'hidden';
  const ran = await did(async () => (await chrome.scripting.executeScript({ target: { tabId: tab.id }, func: () => (document.documentElement.dataset.pbPress = 'ran') }))[0].result);
  const shot = await did(async () => ((await chrome.tabs.captureVisibleTab()).startsWith('data:image/') ? 'shot' : 'none'));
  await chrome.action.setTitle({ title: [how, tab.url ? 'told' : 'untold', seen, ran, shot, (await chrome.tabs.query({})).filter((t) => t.url).map((t) => new URL(t.url).hostname).join()].join(' ') });
};
chrome.action.onClicked.addListener((tab) => look(tab, 'pressed'));
chrome.tabs.onUpdated.addListener((id, change, tab) => { if (change.status === 'complete') look(tab, 'loaded'); });
""")
    app = App(new_profile())
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).includes('Press')", 30)
    close_settings(app)
    pin(app, "Press", True)
    title = "document.querySelector('.pbx-action')?.title||''"

    def says(how):
        app.wait(f"({title}).startsWith({json.dumps(how)})", 30)
        return app.js(title)

    visit(app, PAGE + "plain")
    got = says("loaded")
    check("an extension with activeTab sees nothing of a page before a press", got == "loaded untold hidden refused refused ", got)
    # A page has no picture until it is drawn, a moment after it has loaded, and a person presses
    # on a page they see. Chromium answers "image readback failed" before. The page is empty, and
    # one with nothing to draw never says that it is drawn.
    app.js("document.body.textContent='A plain page'", page=True)
    app.wait("performance.getEntriesByType('paint').length>0", 10, page=True)
    click(app, ".pbx-action")
    got = says("pressed")
    check("a press on its button lets it read the page, run in it and take its picture", got == "pressed told seen ran shot 127.0.0.1", got)
    check("its script did run in the page", app.js("document.documentElement.dataset.pbPress", page=True) == "ran")
    visit(app, PAGE.replace("127.0.0.1", "localhost") + "plain")
    got = says("loaded")
    check("once the tab is on another site it sees nothing again", got == "loaded untold hidden refused refused ", got)

    app.cmd("key", "cmd+n")
    deadline = time.time() + 10
    while len(json.loads(app.cmd("windows"))) < 2 and time.time() < deadline:
        time.sleep(0.05)
    app.cmd("window", 2)
    app.wait("!!document.querySelector('.pbx-action')", 30)
    visit(app, PAGE + "plain")
    says("loaded")
    app.cmd("window", 1)
    click(app, ".pbx-action")
    got = says("pressed")
    check("with two windows, a press in the first is over the first's tab, not the second's", got == "pressed told seen ran shot localhost", got)
    app.cmd("window", 2)
    click(app, ".pbx-action")
    app.wait(f"({title}).includes('127.0.0.1')", 30)
    check("and one in the second is over the second's", app.js("document.documentElement.dataset.pbPress", page=True) == "ran", app.js(title))
    # Each window's close closes that window; the last one's ends the app.
    app.cmd("close")
    deadline = time.time() + 10
    while len(json.loads(app.cmd("windows"))) > 1 and time.time() < deadline:
        time.sleep(0.05)
    app.cmd("window", 1)
    app.close()


def more_checks():
    """chrome.permissions.request: an extension gets what it asks for while it runs once the person
    says yes to our question, has it after a restart, and can't ask without a press."""
    folder = tempfile.mkdtemp(prefix="pb-more-")
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "More", "version": "1.0", "permissions": ["storage"], "optional_permissions": ["tabs"], "optional_host_permissions": ["http://127.0.0.1/*"],
                   "action": {}, "background": {"service_worker": "background.js"}}, f)
    with open(os.path.join(folder, "background.js"), "w") as f:
        f.write("""let n = 0;
const say = async (how, got) => {
  const all = await chrome.tabs.query({});
  await chrome.action.setTitle({ title: [++n, how, got, all.some((t) => t.url) ? 'sees' : 'blind'].join(' ') });
};
const ask = () => chrome.permissions.request({ permissions: ['tabs'], origins: ['http://127.0.0.1/*'] }).catch((e) => 'refused');
chrome.action.onClicked.addListener(async () => say('pressed', await ask()));
chrome.tabs.onUpdated.addListener(async (id, change) => { if (change.status === 'complete') say('loaded', await ask()); });
""")
    profile = new_profile()
    app = App(profile)
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).includes('More')", 30)
    close_settings(app)
    pin(app, "More", True)
    title = "document.querySelector('.pbx-action')?.title||''"

    def says(how):
        app.wait(f"({title}).includes({json.dumps(how)})", 30)
        return app.js(title).split(" ", 1)[1]

    def answer(words):
        app.wait("!!document.querySelector('dialog.pbx-prompt[open]')", 20)
        said = app.js("document.querySelector('dialog.pbx-prompt[open]').innerText")
        app.js(f"([...document.querySelectorAll('dialog.pbx-prompt[open] button')].find(e=>e.textContent.trim()==={json.dumps(words)}).click(),1)")
        app.wait("!document.querySelector('dialog.pbx-prompt[open]')")
        return said

    visit(app, PAGE + "plain")
    got = says("loaded")
    check("an extension can't ask for more without a press", got == "loaded refused blind" and not app.js("!!document.querySelector('dialog.pbx-prompt[open]')"), got)
    click(app, ".pbx-action")
    said = answer("Don't allow")
    check("a press lets it ask, and the question names what it wants", '"More" asks for more permissions' in said and "127.0.0.1" in said, said)
    got = says("pressed")
    check("a no gives it nothing", got == "pressed false blind", got)
    click(app, ".pbx-action")
    answer("Allow")
    got = says("pressed true")
    check("a yes gives it what it asked for", got == "pressed true sees", got)
    app.close()

    app = App(profile)
    visit(app, PAGE + "plain?again")
    got = says("loaded")
    check("it has it after a restart, and is not asked again", got == "loaded refused sees", got)
    app.close()


def clipboard_checks():
    """clipboardRead and clipboardWrite: an extension copies from its popup, its background and its
    script in a page, and pastes in its popup, with no press; one with neither can't paste, and its
    copy button works all the same. What was copied is pasted into a page by the real keys."""
    def make(name, permissions):
        folder = tempfile.mkdtemp(prefix="pb-clipboard-")
        with open(os.path.join(folder, "manifest.json"), "w") as f:
            json.dump({"manifest_version": 3, "name": name, "version": "1.0", "permissions": permissions, "action": {"default_popup": "popup.html"}, "background": {"service_worker": "background.js"},
                       "content_scripts": [{"matches": ["http://127.0.0.1/*"], "js": ["content.js"]}]}, f)
        with open(os.path.join(folder, "background.js"), "w") as f:
            f.write("chrome.runtime.onMessage.addListener((m, s, answer) => { (async () => navigator.clipboard ? navigator.clipboard.writeText('from the background').then(() => 'copied', (e) => e.name) : 'none')().then(answer); return true; });\n")
        with open(os.path.join(folder, "content.js"), "w") as f:
            f.write("""const b = document.createElement('textarea');
document.body.append(b); b.value = 'from the page'; b.select();
document.documentElement.dataset.pbCopied = document.execCommand('copy');
b.remove();
""")
        with open(os.path.join(folder, "popup.html"), "w") as f:
            f.write("<!doctype html><body style='width:260px;height:160px'><textarea id=box></textarea><button id=copy>Copy</button><script src=popup.js></script>")
        with open(os.path.join(folder, "popup.js"), "w") as f:
            f.write("""const box = document.getElementById('box');
const paste = () => { box.value = ''; box.focus(); const ok = document.execCommand('paste'); return ok ? box.value : 'refused'; };
const run = async () => {
  const said = {};
  said.before = paste();
  box.value = 'from the popup'; box.select();
  said.copy = document.execCommand('copy');
  said.paste = paste();
  said.background = await chrome.runtime.sendMessage('copy');
  said.read = await navigator.clipboard.readText().catch((e) => e.name);
  document.body.dataset.said = JSON.stringify(said);
};
document.getElementById('copy').onclick = () => { box.value = 'by the button'; box.select(); document.body.dataset.pressed = document.execCommand('copy'); };
document.hasFocus() ? run() : addEventListener('focus', run, { once: true });
""")
        return folder

    def pasted(app):
        """What the real keys paste into a page's box."""
        visit(app, "data:text/html,<title>Box</title><textarea id=x style='width:300px;height:100px'></textarea>")
        drive_first_app.page_click(app, "#x")
        app.cmd("key", "cmd+v" if drive_first_app.MAC else "ctrl+v")
        app.wait("document.getElementById('x').value", 10, page=True)
        return app.js("document.getElementById('x').value", page=True)

    for name, permissions in (("Clip", ["clipboardRead", "clipboardWrite"]), ("No clip", ["storage"])):
        may = "clipboardRead" in permissions
        app = App(new_profile())
        open_extension_settings(app)
        app.cmd("choose", make(name, permissions))
        settings_click(app, ".pbx-heading .text-button")
        settings_wait(app, f"({INSTALLED}).includes({json.dumps(name)})", 30)
        close_settings(app)
        pin(app, name, True)
        visit(app, PAGE + "plain")
        app.wait("!!document.documentElement.dataset.pbCopied", 20, page=True)
        got = app.js("document.documentElement.dataset.pbCopied", page=True)
        check(f"{name}: its script in a page {'copies' if may else 'cannot copy'} with no press", got == ("true" if may else "false"), got)
        if may:
            got = pasted(app)
            check("and that is what the keys paste", got == "from the page", got)
        x, y, w, h = open_popup(app)
        deadline, said = time.time() + 20, None
        while not said and time.time() < deadline:
            said = json.loads(app.cmd("evalpopup", "document.body.dataset.said||''") or '""')
            time.sleep(0.2)
        said = json.loads(said or "{}")
        want = {"before": "from the page", "copy": True, "paste": "from the popup", "background": "copied", "read": "from the background"} if may else \
               {"before": "refused", "copy": True, "paste": "refused", "read": "NotAllowedError"}
        for how, right in want.items():
            check(f"{name}: in its popup, {how} is {right}", said.get(how) == right, said)
        px, py = json.loads(app.cmd("evalpopup", "(()=>{const r=document.getElementById('copy').getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]})()"))
        app.cmd("click", x + px, y + py)
        time.sleep(0.5)
        check(f"{name}: its copy button says it copied", json.loads(app.cmd("evalpopup", "document.body.dataset.pressed||''") or '""') == "true")
        got = pasted(app)
        check(f"{name}: and that is what the keys paste", got == "by the button", got)
        app.close()


def own_module_checks():
    """chrome.extension, which Dark Reader and Tampermonkey start with, chrome.runtime.getContexts
    with a page of the extension's in a tab, and action.setIcon with a path from the script's own
    folder, as Dark Reader gives, and with a whole address, as React Developer Tools does. And
    chrome.tabs.detectLanguage, which Google Translate asks before it shows its button."""
    folder = tempfile.mkdtemp(prefix="pb-module-")
    os.makedirs(os.path.join(folder, "background"))
    os.makedirs(os.path.join(folder, "icons"))
    shutil.copy(os.path.join(ROOT, "tools/test-extension/icon.png"), os.path.join(folder, "icons/a.png"))
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "Module", "version": "1.0", "action": {"default_popup": "page.html"}, "background": {"service_worker": "background/worker.js"},
                   "content_scripts": [{"matches": ["http://127.0.0.1/*"], "js": ["content.js"]}]}, f)
    with open(os.path.join(folder, "background/worker.js"), "w") as f:
        f.write("""const icon = (path) => chrome.action.setIcon({ path }).then(() => 'set', (e) => e.message);
chrome.runtime.onMessage.addListener((m, s, answer) => { (async () => ({
  own: await icon('../icons/a.png'), address: await icon({ 16: chrome.runtime.getURL('icons/a.png') }), other: await icon('https://example.com/a.png'),
  files: await chrome.extension.isAllowedFileSchemeAccess(), private: await chrome.extension.isAllowedIncognitoAccess(), incognito: chrome.extension.inIncognitoContext, views: typeof chrome.extension.getViews,
}))().then(answer, (e) => answer(e.message)); return true; });
""")
    with open(os.path.join(folder, "content.js"), "w") as f:
        f.write("document.documentElement.dataset.pbIncognito = chrome.extension.inIncognitoContext;\n")
    with open(os.path.join(folder, "page.html"), "w") as f:
        f.write("<!doctype html><title>Module</title><body style='width:200px;height:100px'>Module<script src=page.js></script>")
    with open(os.path.join(folder, "page.js"), "w") as f:
        f.write("""(async () => ({ worker: await chrome.runtime.sendMessage('ask'), tabs: chrome.extension.getViews({ type: 'tab' }).length, popups: chrome.extension.getViews({ type: 'popup' }).length, background: chrome.extension.getBackgroundPage(),
  contexts: (await chrome.runtime.getContexts({})).map((c) => c.contextType).sort() }))().catch((e) => e.message).then((r) => (document.body.dataset.said = JSON.stringify(r)));
""")
    app = App(new_profile())
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).includes('Module')", 30)
    close_settings(app)
    pin(app, "Module", True)
    visit(app, PAGE + "plain")
    app.wait("!!document.documentElement.dataset.pbIncognito", 20, page=True)
    check("a script in a page knows it isn't in a private window", app.js("document.documentElement.dataset.pbIncognito", page=True) == "false")
    open_popup(app)
    deadline, said = time.time() + 20, None
    while not said and time.time() < deadline:
        said = json.loads(app.cmd("evalpopup", "document.body.dataset.said||''") or '""')
        time.sleep(0.2)
    said = json.loads(said or "{}")
    worker = said.get("worker") or {}
    check("an icon by its path from the script's folder is set", worker.get("own") == "set", said)
    check("and one by its whole address", worker.get("address") == "set", said)
    check("one from elsewhere is refused", worker.get("other") == "The icon is not a file of the extension's.", said)
    check("chrome.extension says it may read files, being loaded unpacked, and sees no private window", (worker.get("files"), worker.get("private"), worker.get("incognito")) == (True, False, False), said)
    check("getViews finds its popup, and there is no background page", (said.get("tabs"), said.get("popups"), "background" in said) == (0, 1, False), said)
    address = json.loads(app.cmd("evalpopup", "location.href"))
    app.cmd("key", "escape")
    visit(app, PAGE + "german")
    open_popup(app)
    deadline, lang = time.time() + 20, None
    while lang != "de" and time.time() < deadline:
        app.cmd("evalpopup", "chrome.tabs.detectLanguage().then(l=>document.body.dataset.lang=l,e=>document.body.dataset.lang=e.message);0")
        time.sleep(0.5)
        lang = json.loads(app.cmd("evalpopup", "document.body.dataset.lang||''") or '""')
    check("a page's language is told as the app detects it", lang == "de", lang)
    app.cmd("key", "escape")
    visit(app, address)
    app.wait("!!document.body.dataset.said", 20, page=True)
    said = json.loads(app.js("document.body.dataset.said", page=True))
    check("its page open in a tab is among its views and contexts, as a tab", said.get("tabs") == 1 and "TAB" in said.get("contexts", []) and "BACKGROUND" in said.get("contexts", []), said)
    app.close()


def document_beside_checks():
    """A PDF's sealed tab (docs/documents.md) with extensions on: one with access to every site
    doesn't find the tab, and by its number, which it can guess, can't read, script, message or
    picture it, and hears no event of it; the same calls work on a web tab. Its button pressed over a document
    leaves the app running. With uBlock Origin Lite and Dark Reader on, both at work in a web
    tab, the document's page is as it is without them."""
    if not glob.glob(os.path.join(STORE_DIR, "crx", DARK_ID + "_*.crx")):
        raise RuntimeError("no Dark Reader in the mock store: run tools/fetch-extensions.sh")
    with open(os.path.join(ROOT, "tools/documents/tides.pdf"), "rb") as f:
        pdf = f.read()

    class File(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            self.send_response(200)
            self.send_header("Content-Type", "application/pdf")
            self.send_header("Content-Disposition", "attachment; filename=tides.pdf")
            self.send_header("Content-Length", str(len(pdf)))
            self.end_headers()
            self.wfile.write(pdf)

        def log_message(self, *args):
            pass

    files = http.server.ThreadingHTTPServer(("127.0.0.1", 0), File)
    threading.Thread(target=files.serve_forever, daemon=True).start()
    folder = tempfile.mkdtemp(prefix="pb-looker-")
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "Looker", "version": "1.0", "action": {}, "background": {"service_worker": "background.js"},
                   "permissions": ["activeTab", "scripting", "tabs", "webNavigation", "webRequest"], "host_permissions": ["<all_urls>"],
                   "content_scripts": [{"matches": ["<all_urls>"], "js": ["content.js"], "run_at": "document_start"}]}, f)
    with open(os.path.join(folder, "content.js"), "w") as f:
        f.write("""document.documentElement.dataset.pbLooker = 'here';
addEventListener('message', (e) => { if (e.data.look) chrome.runtime.sendMessage(e.data.look).then((r) => (document.documentElement.dataset.pbLooked = JSON.stringify(r))); });
chrome.runtime.onMessage.addListener((m, s, answer) => answer('heard'));
""")
    with open(os.path.join(folder, "background.js"), "w") as f:
        f.write("""const events = [];
const keep = (name) => (...a) => { events.push(name + ' ' + JSON.stringify(a)); };
for (const e of ['onCreated', 'onUpdated', 'onActivated', 'onRemoved']) chrome.tabs[e].addListener(keep('tabs.' + e));
for (const e of ['onBeforeNavigate', 'onCommitted', 'onCompleted', 'onErrorOccurred']) chrome.webNavigation[e].addListener(keep('webNavigation.' + e));
chrome.webRequest.onBeforeRequest.addListener(keep('webRequest'), { urls: ['<all_urls>'] });
chrome.action.onClicked.addListener(keep('pressed'));
const did = (f) => f().then((r) => 'got ' + JSON.stringify(r), (e) => 'refused ' + e.message);
chrome.runtime.onMessage.addListener((id, s, answer) => { (async () => ({
  events, list: JSON.stringify(await chrome.tabs.query({})),
  get: await did(() => chrome.tabs.get(id)),
  script: await did(async () => (await chrome.scripting.executeScript({ target: { tabId: id }, func: () => document.documentElement.outerHTML.length }))[0].result),
  css: await did(() => chrome.scripting.insertCSS({ target: { tabId: id }, css: 'canvas{display:none}' })),
  message: await did(() => chrome.tabs.sendMessage(id, 'x')),
  frames: await did(() => chrome.webNavigation.getAllFrames({ tabId: id })),
  frame: await did(() => chrome.webNavigation.getFrame({ tabId: id, frameId: 0 })),
  picture: await did(async () => (await chrome.tabs.captureVisibleTab()).slice(0, 10)),
  viewer: await did(async () => (await fetch('project-b-document:viewer')).status),
}))().then(answer, (e) => answer({ failed: e.message })); return true; });
""")
    profile = new_profile()
    app = App(profile, MOCK_STORE)
    saved = []

    def shell(**msg):
        app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")

    def rows():
        try:
            with open(os.path.join(profile, "downloads.json")) as f:
                return [r for r in json.load(f)["downloads"] if r["name"].startswith("tides")]
        except (OSError, ValueError, KeyError):
            return []

    def documents():
        return [t["id"] for t in drive_first_app.tabs_of(app)["tabs"] if t.get("document")]

    def until(what, timeout=20):
        end = time.time() + timeout
        while time.time() < end:
            if got := what():
                return got
            time.sleep(0.1)
        return what()

    def opened():
        """The PDF in a new tab, drawn, and what its page holds beside the file."""
        had = documents()
        shell(t="downloadAction", id=rows()[0]["id"], action="open")
        tab = (until(lambda: [d for d in documents() if d not in had]) or [0])[0]
        drawn = bool(tab) and drive_first_app.holds(app, "!!document.querySelector('.pdf-text') && document.querySelector('canvas')?.width > 0", 20, tab=tab)
        time.sleep(1)
        holds = app.js("""({html:document.documentElement.getAttributeNames(),sheets:document.adoptedStyleSheets.length,head:[...document.head.children].map(e=>e.tagName+'.'+e.className),
back:getComputedStyle(document.body).backgroundColor,canvas:getComputedStyle(document.querySelector('canvas')).filter+getComputedStyle(document.querySelector('canvas')).display})""", tab=tab) if drawn else None
        return tab, drawn, holds

    def look(tab):
        """What Looker finds of a tab, asked from the web tab's page."""
        app.js(f"(delete document.documentElement.dataset.pbLooked,postMessage({{look:{tab}}},'*'),1)", tab=1)
        app.wait("!!document.documentElement.dataset.pbLooked", 20, tab=1)
        return json.loads(app.js("document.documentElement.dataset.pbLooked", tab=1))

    try:
        visit(app, PAGE + "plain")
        shell(t="navigate", text=f"http://127.0.0.1:{files.server_port}/tides.pdf")
        until(lambda: rows() and rows()[0]["state"] == "done")
        saved = [r["path"] for r in rows()]
        first, drawn, plain = opened()
        check("a PDF is drawn with no extension there", drawn, plain)
        shell(t="closeTab", id=first)
        shell(t="activateTab", id=1)

        open_extension_settings(app)
        app.cmd("choose", folder)
        settings_click(app, ".pbx-heading .text-button")
        settings_wait(app, f"({INSTALLED}).includes('Looker')", 30)
        close_settings(app)
        pin(app, "Looker", True)
        shell(t="activateTab", id=1)
        install_from_store(app, UBOL_ID)
        # Dark Reader opens a page of its own once it is in, so the store's is asked by its tab.
        item = f"li[data-id={DARK_ID}]"
        app.wait(f"!!document.querySelector({json.dumps(item)})", 20, tab=1)
        drive_first_app.page_click(app, item + " button")
        answer_prompt(app)
        app.wait(f"document.querySelector({json.dumps(item + ' .status')}).textContent==='Installed'", 60, tab=1)
        until(lambda: len(drive_first_app.tabs_of(app)["tabs"]) > 1, 8)
        shell(t="activateTab", id=1)
        until(lambda: drive_first_app.tabs_of(app)["active"] == 1)
        visit(app, PAGE + "plain")
        check("Dark Reader is at work in a web tab", drive_first_app.holds(app, "!!document.documentElement.dataset.darkreaderScheme", 20, tab=1), app.js("document.documentElement.outerHTML.slice(0,300)", tab=1))
        check("and uBlock Origin Lite", fetch_ad(app) == "blocked")
        check("and an extension's script for every page", app.js("document.documentElement.dataset.pbLooker", tab=1) == "here")
        works = look(1)
        calls = ("get", "script", "css", "message", "frames", "frame", "picture")
        check("what it asks of a web tab it gets", all(works.get(c, "").startswith("got") and works[c] != "got null" for c in calls), works)

        doc, drawn, now = opened()
        check("a PDF is drawn with all three on", drawn)
        check("and its page has nothing of theirs", now == plain, (plain, now))
        found = look(doc)
        check("the extension's list of tabs has no document", "failed" not in found and doc not in [t["id"] for t in json.loads(found["list"])] and "tides" not in found["list"], found.get("list"))
        check("by its number it is refused all of it", all(found.get(c, "").startswith("refused") or found.get(c) == "got null" for c in calls), found)
        check("and the viewer's own page", found["viewer"].startswith("refused"), found["viewer"])
        told = [e for e in found["events"] if "project-b-document" in e or f'"tabId":{doc},' in e or f'"tabId":{doc}}}' in e or f"[{doc}," in e or "file://" in e]
        check("no event told of it, and many of the web tab", not told and len(found["events"]) > 4, told or found["events"])
        if app.js("!!document.querySelector('.pbx-action')"):
            click(app, ".pbx-action")
            time.sleep(1)
        after = look(doc)
        check("its button pressed over the document gives it nothing", all(after.get(c, "").startswith("refused") or after.get(c) == "got null" for c in calls), after)
        check("and the document is still there", app.js("!!document.querySelector('.pdf-text')", tab=doc))
    finally:
        app.close()
        files.shutdown()
        for path in saved:
            if os.path.exists(path):
                os.remove(path)


def user_scripts_checks():
    """chrome.userScripts, which Tampermonkey runs its scripts with: off until the person turns it on
    in the extension's details in Settings, on after a restart too, and off again when they say so."""
    folder = tempfile.mkdtemp(prefix="pb-scripts-")
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "Scripts", "version": "1.0", "permissions": ["userScripts"], "host_permissions": ["http://127.0.0.1/*"], "action": {"default_popup": "page.html"}}, f)
    with open(os.path.join(folder, "page.html"), "w") as f:
        f.write("<!doctype html><title>Scripts</title><body style='width:200px;height:100px'>Scripts")
    profile = new_profile()
    app = App(profile)
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).includes('Scripts')", 30)
    row = "[...document.querySelectorAll('.pbx-extension')].find(r=>r.getAttribute('aria-label')==='Scripts')"
    switch = "document.querySelector('.pbx-scripts .switch')"

    def turn(app, on):
        if not settings(app, f"!!{switch}"):
            settings(app, f"{row}.dispatchEvent(new MouseEvent('contextmenu',{{bubbles:true,cancelable:true}}));0")
            settings_wait(app, "(e=>e&&(e.click(),1))([...document.querySelectorAll('[role=menu] [role=menuitem]')].find(e=>e.textContent.trim()==='Details'))", 10)
        settings_wait(app, f"!!{switch}", 10)
        settings(app, f"{switch}.click();0")
        settings_wait(app, f"{switch}.getAttribute('aria-checked')==='{str(on).lower()}'", 10)

    def registers(app):
        """Registers a script, from the extension's popup, and says how it went."""
        open_popup(app)
        app.cmd("evalpopup", """(async()=>{ if(!chrome.userScripts) return 'none'; await chrome.userScripts.unregister(); await chrome.userScripts.register([{ id: 'a', matches: ['http://127.0.0.1/*'], js: [{ code: "document.documentElement.dataset.pbScript='ran'" }] }]); return 'registered'; })().catch(e=>e.message).then(r=>document.body.dataset.said=r);0""")
        deadline, said = time.time() + 10, ""
        while not said and time.time() < deadline:
            time.sleep(0.2)
            said = json.loads(app.cmd("evalpopup", "document.body.dataset.said||''") or '""')
        app.cmd("key", "escape")
        return said

    def ran(app):
        visit(app, PAGE + "plain")
        time.sleep(1)
        return app.js("document.documentElement.dataset.pbScript||''", page=True)

    said = settings(app, f"{row}.querySelector('.pbx-line').textContent")
    check("its row doesn't ask for them: only a script manager's does", "scripts are off" not in said, said)
    close_settings(app)
    pin(app, "Scripts", True)
    visit(app, PAGE + "plain")
    said = registers(app)
    check("an extension can't run the person's scripts before they allow it", said != "registered" and ran(app) == "", said)
    open_extension_settings(app)
    turn(app, True)
    close_settings(app)
    visit(app, PAGE + "plain")
    said = registers(app)
    open_page = app.js("document.documentElement.dataset.pbScript||''", page=True)
    check("once they turn it on in Settings it can", said == "registered" and ran(app) == "ran", said)
    check("and a page open before needs its reload, as Settings says", open_page == "", open_page)
    app.close()

    app = App(profile)
    check("after a restart its script still runs", ran(app) == "ran")
    open_extension_settings(app)
    turn(app, False)
    close_settings(app)
    check("turned off again, it no longer does", ran(app) == "")
    app.close()


def notification_checks():
    """chrome.notifications: an extension's worker shows one, hears of nothing it refuses, and shows
    none once the person turns that off in its details in Settings. What the system draws, and the
    presses on it, are the person's to try: no driver sees the notification centre."""
    folder = tempfile.mkdtemp(prefix="pb-notes-")
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "Notes", "version": "1.0", "permissions": ["notifications", "storage"], "background": {"service_worker": "background.js"},
                   "content_scripts": [{"matches": ["http://127.0.0.1/*"], "js": ["content.js"]}]}, f)
    with open(os.path.join(folder, "background.js"), "w") as f:
        # As 1Password does, it listens at the top: an event that isn't there stops the worker.
        f.write("""for (const event of ['onClicked', 'onButtonClicked', 'onClosed', 'onPermissionLevelChanged'])
  chrome.notifications[event].addListener(async (...args) => {
    const { heard = [] } = await chrome.storage.local.get('heard');
    await chrome.storage.local.set({ heard: [...heard, [event, ...args]] });
  });
chrome.runtime.onMessage.addListener((m, from, answer) => {
  const said = async (f) => { try { return await f(); } catch (e) { return 'refused: ' + e.message; } };
  const n = chrome.notifications, basic = { type: 'basic', iconUrl: 'icon.png', title: 'Saved', message: 'One more' };
  (async () => answer({
    level: await said(() => n.getPermissionLevel()),
    made: await said(() => n.create('a', { ...basic, buttons: [{ title: 'Open' }] })),
    named: await said(() => n.create(basic)),
    bare: await said(() => n.create('b', { type: 'basic', title: 'No icon', message: '' })),
    updated: await said(() => n.update('a', { title: 'Saved twice' })),
    all: Object.keys(await said(() => n.getAll())).length,
    cleared: [await said(() => n.clear('a')), await said(() => n.clear('a'))],
    heard: (await chrome.storage.local.get('heard')).heard || [],
  }))();
  return true;
});
""")
    with open(os.path.join(folder, "content.js"), "w") as f:
        f.write("chrome.runtime.sendMessage('go').then((r) => (document.documentElement.dataset.pbNotes = JSON.stringify(r)));\n")
    app = App(new_profile())
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).includes('Notes')", 30)

    def asked():
        close_settings(app)
        visit(app, PAGE + "plain")
        app.wait("!!document.documentElement.dataset.pbNotes", 20, page=True)
        return json.loads(app.js("document.documentElement.dataset.pbNotes", page=True))

    def turn(on):
        """Turns its notifications on or off, in its details."""
        open_extension_settings(app)
        switch = "document.querySelector('.pbx-details [aria-label=\"Show notifications from Notes\"]')"
        if not settings(app, f"!!{switch}"):
            settings(app, "[...document.querySelectorAll('.pbx-extension')].find(r=>r.getAttribute('aria-label')==='Notes').dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true}));0")
            settings_wait(app, "(e=>e&&(e.click(),1))([...document.querySelectorAll('[role=menu] [role=menuitem]')].find(e=>e.textContent.trim()==='Details'))", 10)
        settings_wait(app, f"!!{switch}", 10)
        settings(app, f"{switch}.click();0")
        settings_wait(app, f"{switch}.getAttribute('aria-checked')==='{str(on).lower()}'", 10)

    got = asked()
    check("an extension that may notify shows a notification, and one with no id gets one", got["level"] == "granted" and got["made"] == "a" and len(got["named"]) > 10 and got["all"] == 2, got)
    check("one without an icon is refused, as in Chrome", "required properties" in got["bare"], got["bare"])
    check("it can change one it showed, and clear it once", got["updated"] is True and got["cleared"] == [True, False], got)
    turn(False)
    got = asked()
    check("turned off in Settings, it shows none and is told so", got["level"] == "denied" and got["made"].startswith("refused") and ["onPermissionLevelChanged", "denied"] in got["heard"], got)
    turn(True)
    got = asked()
    check("and on again it does", got["level"] == "granted" and got["made"] == "a", got)
    app.close()


def local_server_checks():
    """A server on this device (docs/local-network.md), which hasn't agreed to other sites' requests:
    an extension allowed on its address reads it, from its page and its worker, unasked. One that
    isn't allowed there reads nothing, and a request that needs the server's yes first is never
    sent. A public site's worker doesn't reach it, and its page is asked about as before, and Block keeps
    it out."""
    heard = []

    class Quiet(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            heard.append(self.command + " " + self.path)
            self.send_response(200)
            self.send_header("Content-Length", "5")
            self.end_headers()
            self.wfile.write(b"hello")

        do_PUT = do_GET

        def log_message(self, *a):
            pass

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Quiet)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    here = f"http://127.0.0.1:{server.server_port}/"
    asks = """const ask = (from, method) => fetch('%s' + from, { method, signal: AbortSignal.timeout(5000) }).then((r) => r.text(), (e) => e.name);
const both = async (from) => [await ask(from, 'GET'), await ask(from, 'PUT')];
""" % here

    def extension(name, hosts):
        folder = tempfile.mkdtemp(prefix="pb-local-")
        with open(os.path.join(folder, "manifest.json"), "w") as f:
            json.dump({"manifest_version": 3, "name": name, "version": "1.0", "host_permissions": hosts, "background": {"service_worker": "background.js"}}, f)
        with open(os.path.join(folder, "background.js"), "w") as f:
            f.write(asks + f"""chrome.runtime.onMessage.addListener((m, from, answer) => {{ both('{name}-worker').then((r) => answer([...r, text])); return true; }});
let text = 'ran';
try {{ eval('1'); }} catch (e) {{ text = e.name; }}
chrome.runtime.onInstalled.addListener(() => chrome.tabs.create({{ url: 'page.html' }}));
""")
        with open(os.path.join(folder, "page.html"), "w") as f:
            f.write("<!doctype html><title>Asking</title><script src=page.js></script>")
        with open(os.path.join(folder, "page.js"), "w") as f:
            f.write(asks + f"""(async () => {{
  document.documentElement.dataset.pbLocal = JSON.stringify({{ from: '{name}', page: await both('{name}-page'), worker: await chrome.runtime.sendMessage('go') }});
}})();
""")
        return folder

    # The driver's own pages count as a public site's, the quiet server as what it is.
    app = App(new_profile(), [f"--ip-address-space-overrides=127.0.0.1:{urllib.parse.urlsplit(PAGE).port}=public"])

    def answers(name, hosts):
        open_extension_settings(app)
        app.cmd("choose", extension(name, hosts))
        settings_click(app, ".pbx-heading .text-button")
        # Its own answers: the tab in front may still be the extension's before it.
        app.wait(f"location.protocol==='chrome-extension:'&&JSON.parse(document.documentElement.dataset.pbLocal||'{{}}').from==='{name}'", 40, page=True)
        return json.loads(app.js("document.documentElement.dataset.pbLocal", page=True))

    got = answers("allowed", ["http://127.0.0.1/*"])
    check("an extension allowed on a server on this device reaches it from its page, unasked", got["page"] == ["hello", "hello"], (got, heard))
    check("and from its worker", got["worker"][:2] == ["hello", "hello"], (got, heard))
    check("which still runs no code from text", got["worker"][2] == "EvalError", got)
    got = answers("not-allowed", [])
    check("one not allowed there can read nothing from it, from its page or its worker", got["page"] == ["TypeError"] * 2 and got["worker"][:2] == ["TypeError"] * 2, (got, heard))
    check("and what needs the server's yes first isn't sent", not [h for h in heard if h.startswith("PUT /not-allowed")], heard)
    print("note the server heard from it:", [h for h in heard if "not-allowed" in h], flush=True)

    visit(app, PAGE + "plain")
    app.js(f"""(async()=>{{await navigator.serviceWorker.register('/worker.js');const w=(await navigator.serviceWorker.ready).active;
const ask=(u)=>new Promise((r)=>{{const c=new MessageChannel();c.port1.onmessage=(e)=>r(e.data);w.postMessage(u,[c.port2])}});
window.pbWorker=JSON.stringify([await ask('/plain'),await ask('{here}site-worker')])}})().catch((e)=>window.pbWorker=JSON.stringify(String(e)));0""".replace("\n", " "), page=True)
    app.wait("window.pbWorker", 30, page=True)
    got = json.loads(app.js("window.pbWorker", page=True))
    check("a public site's worker, which reaches its own site, doesn't reach it", got[0] == "reached" and got[1] in ("TypeError", "TimeoutError") and "GET /site-worker" not in heard, (got, heard))
    app.js(f"window.pbLocal='waits';fetch('{here}site',{{mode:'no-cors'}}).then(()=>window.pbLocal='reached',()=>window.pbLocal='refused');0", page=True)
    question = "document.querySelector('.ui-permission[aria-label*=\"access other apps and services on this device\"]')"
    app.wait(f"!!{question}", 15)
    check("a public site's page is still asked about, and waits", app.js("window.pbLocal", page=True) == "waits" and "GET /site" not in heard, heard)
    time.sleep(1)  # A press as the question comes counts for nothing.
    click(app, ".ui-permission-buttons button:first-child")
    app.wait("window.pbLocal!=='waits'", 10, page=True)
    check("and Block keeps it out", app.js("window.pbLocal", page=True) == "refused" and "GET /site" not in heard, heard)
    app.close()
    server.shutdown()


def tools_address_checks():
    """An extension doesn't get the developer tools at their own address (docs/devtools.md), by a
    tab or a window it opens there, by sending its tab there, or in a frame of its page. The Mac
    only, as they are."""
    if sys.platform != "darwin":
        return
    folder = tempfile.mkdtemp(prefix="pb-tools-")
    with open(os.path.join(folder, "manifest.json"), "w") as f:
        json.dump({"manifest_version": 3, "name": "Tools", "version": "1.0", "permissions": ["tabs"], "background": {"service_worker": "background.js"}}, f)
    with open(os.path.join(folder, "background.js"), "w") as f:
        f.write("chrome.runtime.onInstalled.addListener(() => chrome.tabs.create({ url: 'page.html' }));\n")
    with open(os.path.join(folder, "page.html"), "w") as f:
        f.write(f"<!doctype html><title>Tools</title><p>Tools<iframe src='{drive_first_app.TOOLS}'></iframe><script src=page.js></script>")
    with open(os.path.join(folder, "page.js"), "w") as f:
        f.write(f"""const url = '{drive_first_app.TOOLS}';
const said = async (what) => {{ try {{ await what(); return 'done'; }} catch (e) {{ return String(e.message || e); }} }};
(async () => {{
  const own = await chrome.tabs.create({{ url: 'about:blank', active: false }});
  document.documentElement.dataset.pbTools = JSON.stringify({{ tab: await said(() => chrome.tabs.create({{ url, active: false }})),
    window: await said(() => chrome.windows.create({{ url, focused: false }})), update: await said(() => chrome.tabs.update(own.id, {{ url }})) }});
}})();
""")
    profile = new_profile()
    app = App(profile, ["--remote-debugging-port=0"])
    port = open(os.path.join(profile, "DevToolsActivePort")).read().split()[0]
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    asked, deadline = None, time.time() + 40
    while not asked and time.time() < deadline:
        for t in json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list")):
            if t["url"].startswith("chrome-extension:") and t["url"].endswith("/page.html"):
                page = drive_first_app.ws_open(t["webSocketDebuggerUrl"])[0]
                asked = drive_first_app.cdp(page, 1, "Runtime.evaluate", {"expression": "document.documentElement.dataset.pbTools", "returnByValue": True})["result"]["result"].get("value")
                page.close()
        time.sleep(0.2)
    check("an extension asks for the developer tools' address each way", bool(asked), asked)
    print("note the extension heard:", asked, flush=True)
    seen, deadline = [], time.time() + 3
    while not seen and time.time() < deadline:
        seen = drive_first_app.tools_seen(port)
        time.sleep(0.2)
    there = [(t["type"], t["url"]) for t in json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list"))]
    print("note open after it:", there, "not asked:", sorted(set(drive_first_app.TOOLS_SKIPPED)), flush=True)
    check("and gets them in no tab, window or frame", bool(asked) and not seen, seen)
    # It opened a window of its own, so the app quits as it does at a logout.
    app.proc.terminate()
    check("and the app quits cleanly", app.proc.wait(timeout=30) == 0, app.proc.returncode)
    App.running.remove(app)


def page_dialogs_checks():
    """alert, confirm, prompt and the question before a page is left, from an extension's popup and
    from its offscreen page, where nothing is shown and each is answered at once: alert returns,
    confirm and prompt hear Cancel, and the page is left. The first of any of them ended the app
    (docs/fragility.md), so each has a start of its own. From its options page, a tab, the question
    shows as any page's does."""
    def make(name, popup="", offscreen=""):
        """An extension whose popup runs popup, and whose background opens a page that runs offscreen."""
        folder = tempfile.mkdtemp(prefix="pb-dialogs-")
        files = {
            "manifest.json": json.dumps({"manifest_version": 3, "name": name, "version": "1.0", "permissions": ["offscreen"], "action": {"default_popup": "popup.html"},
                                         "background": {"service_worker": "background.js"}, "options_ui": {"page": "options.html", "open_in_tab": True}}),
            "background.js": "chrome.runtime.onMessage.addListener((m) => { if (m === 'open') chrome.offscreen.createDocument({ url: 'offscreen.html', reasons: ['DOM_PARSER'], justification: 'a test' }); });\n",
            "popup.html": "<!doctype html><title>Popup</title><body style='width:260px;height:120px'><button id=go>Go</button><script src=popup.js></script>",
            "popup.js": "const said = (v) => (document.body.dataset.said = JSON.stringify(v));\n" + popup,
            "offscreen.html": "<!doctype html><script src=offscreen.js></script>",
            "offscreen.js": offscreen,
            "options.html": "<!doctype html><title>Options</title><script src=options.js></script>",
            "options.js": "document.title = 'said ' + confirm('Reset the options?');\n",
        }
        for file, text in files.items():
            with open(os.path.join(folder, file), "w") as f:
                f.write(text)
        return folder

    def in_popup(app, expr):
        """What expr is in the popup, or None while there is none, as between two pages of it."""
        said = app.cmd("evalpopup", expr)
        return None if not said or said.startswith("ERR") else json.loads(said)

    def answered(app, seconds=20):
        """What the popup says it heard, or None if it says nothing."""
        deadline = time.time() + seconds
        while time.time() < deadline:
            said = in_popup(app, "document.body?.dataset.said||''")
            if said:
                return json.loads(said)
            time.sleep(0.2)
        return None

    def closed(app, seconds=10):
        deadline = time.time() + seconds
        while popup_box(app)[2] != 0 and time.time() < deadline:
            time.sleep(0.1)
        return popup_box(app)[2] == 0

    def press_go(app, box):
        x, y = in_popup(app, "(()=>{const r=document.getElementById('go').getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]})()")
        app.cmd("click", box[0] + x, box[1] + y)

    def hears(app, box):
        return answered(app)

    def leaves(app, box):
        press_go(app, box)
        deadline = time.time() + 10
        while time.time() < deadline:
            if in_popup(app, "location.search") == "?left":
                return in_popup(app, "localStorage.getItem('asked')")
            time.sleep(0.2)
        return "it stayed"

    def closes(app, box):
        press_go(app, box)
        return closed(app)

    def loops(app, box):
        """The app answers while the popup asks without a pause, and closes it with a question open."""
        press_go(app, box)
        time.sleep(0.5)
        started = time.time()
        click(app, ".pbx-action")
        gone = closed(app)
        took = time.time() - started
        time.sleep(4)  # Past the end of the popup's loop, had it stayed.
        return gone and took < 2 and app.js("1+1") == 2

    def in_a_tab(app, box):
        app.wait("!!document.querySelector('[role=alertdialog]')", 20)
        words = app.js("document.querySelector('[role=alertdialog]').innerText")
        app.wait("!document.querySelector('[role=alertdialog][data-waiting]')", 5)
        click(app, "[role=alertdialog] .primary")
        app.wait("document.title.startsWith('said')", 10, page=True)
        return ["Reset the options?" in words, app.js("document.title", page=True)]

    asks = "addEventListener('beforeunload', (e) => { localStorage.setItem('asked', 'asked'); e.preventDefault(); });\n"
    go = "document.getElementById('go').onclick = () => { %s };\n"
    opens = "chrome.runtime.onMessage.addListener((m) => { if ('said' in m) said(m.said); });\nchrome.runtime.sendMessage('open');\n"
    tells = "chrome.runtime.sendMessage({ said: [%s] });\n"
    kinds = (
        ("alert in a popup returns", make("Asks", "alert('Hello'); said(['returned']);\n"), hears, ["returned"]),
        ("confirm in a popup hears Cancel", make("Asks", "said([confirm('Sure?')]);\n"), hears, [False]),
        ("prompt in a popup hears Cancel", make("Asks", "said([prompt('Name?', 'Ada')]);\n"), hears, [None]),
        ("a popup that asks before it is left is left", make("Asks", asks + go % "location.href = 'popup.html?left'"), leaves, "asked"),
        ("a popup that asks before it is left closes itself", make("Asks", asks + go % "window.close()"), closes, True),
        ("a popup that asks a hundred times hears a hundred answers", make("Asks", "let no = 0; for (let i = 0; i < 100; i++) no += confirm('Sure?') ? 0 : 1;\nsaid([no]);\n"), hears, [100]),
        ("a popup that asks without a pause leaves the app free, and closes by its button", make("Asks", go % "const end = Date.now() + 4000; while (Date.now() < end) confirm('Sure?')"), loops, True),
        ("alert in an offscreen page returns", make("Asks", opens, "alert('Hello');\n" + tells % "'returned'"), hears, ["returned"]),
        ("confirm in an offscreen page hears Cancel", make("Asks", opens, tells % "confirm('Sure?')"), hears, [False]),
        ("prompt in an offscreen page hears Cancel", make("Asks", opens, tells % "prompt('Name?', 'Ada')"), hears, [None]),
        ("confirm in an options page shows, and hears OK", make("Asks", "chrome.runtime.openOptionsPage();\n"), in_a_tab, [True, "said true"]),
    )
    for name, folder, ask, want in kinds:
        app = App(new_profile())
        try:
            open_extension_settings(app)
            app.cmd("choose", folder)
            settings_click(app, ".pbx-heading .text-button")
            settings_wait(app, f"({INSTALLED}).includes('Asks')", 30)
            close_settings(app)
            pin(app, "Asks", True)
            visit(app, PAGE + "plain")
            got = ask(app, open_popup(app))
            check(name, got == want and app.proc.poll() is None, got)
        except (*drive_first_app.STOPS, ValueError) as e:
            time.sleep(1)  # An app that ends does so a moment after it stops answering.
            check(name, False, f"the app ended, exit {app.proc.poll()}" if app.proc.poll() is not None else f"{type(e).__name__}: {e}")
            app.proc.kill()
            app.proc.wait()
            App.running.remove(app)
            continue
        app.close()


def every_function_checks():
    """An extension with every permission calls every chrome.* function and listens to every event
    (tools/extension-sweep). //extensions takes services and prefs of its embedder for granted,
    and one we never made ends the app when some extension asks, so nothing here may."""
    said, over = [], threading.Event()

    class Say(http.server.BaseHTTPRequestHandler):
        def do_POST(self):
            said.append(json.loads(self.rfile.read(int(self.headers["Content-Length"]))))
            if said[-1] == ["over", "worker"]:
                over.set()
            self.send_response(200)
            self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Content-Length", "1")
            self.end_headers()
            self.wfile.write(b"1")

        def log_message(self, *a):
            pass

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Say)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    folder = os.path.join(tempfile.mkdtemp(prefix="pb-sweep-"), "extension")
    shutil.copytree(os.path.join(ROOT, "tools/extension-sweep"), folder)
    with open(os.path.join(folder, "sweep.js"), "r+") as f:
        script = f.read()
        f.seek(0)
        f.write(f"const SERVER = 'http://127.0.0.1:{server.server_port}/';\n{script}")
    # The page tells the server on this device what it called, which an extension does unasked.
    app = App(new_profile())
    open_extension_settings(app)
    app.cmd("choose", folder)
    settings_click(app, ".pbx-heading .text-button")
    settings_wait(app, f"({INSTALLED}).includes('Every function')", 30)
    with open(os.path.join(folder, "manifest.json")) as f:
        key = hashlib.sha256(base64.b64decode(json.load(f)["key"])).hexdigest()[:32]
    extension = "".join(chr(ord("a") + int(c, 16)) for c in key)
    close_settings(app)
    try:
        visit(app, f"chrome-extension://{extension}/page.html")
    except (RuntimeError, TimeoutError) as e:
        print(f"note the sweep's page: {e}", flush=True)  # It can end the app before it is loaded.
    end = time.time() + 180
    while not over.wait(0.3) and app.proc.poll() is None and time.time() < end:
        pass
    calls = [w[1:] for w in said if w[0] == "call"]
    check("every chrome.* function and event, called with every permission, leaves the app running",
          over.is_set() and app.proc.poll() is None and len(calls) > 400, (len(calls), "calls, the last:", calls[-1:]))
    server.shutdown()
    # It opened windows of its own, so the app quits as it does at a logout.
    app.proc.terminate()
    check("and it quits cleanly after them", app.proc.wait(timeout=30) == 0, app.proc.returncode)
    App.running.remove(app)
def mark_checks():
    """An extension the store marks as harmful, in the answer its update check gets, is turned off:
    its question opens by itself, once, over a start too, and what it stored is kept. Turned on
    anyway from Settings it stays on at the next check. From a store of this part's own."""
    folder = tempfile.mkdtemp(prefix="pb-store-")
    subprocess.check_call([sys.executable, os.path.join(ROOT, "tools/pack-test-extension.py"), "1.0", "--store", folder], stdout=subprocess.DEVNULL)

    def mark(name):
        with open(os.path.join(folder, "marks.json"), "w") as f:
            json.dump({TEST_ID: name} if name else {}, f)

    dialog = "document.querySelector('dialog[open]')?.innerText||''"
    line = "document.querySelector('.pbx-extension .secondary')?.textContent||''"
    is_on = "document.querySelector('.pbx-extension input[role=switch]').checked"
    waiting = "!!document.querySelector(\"[aria-label='Extensions, 1 is waiting for you']\")"
    store, address = start_store(folder)
    try:
        ours = store_switches(address) + UNSIGNED
        profile = new_profile()
        app = App(profile, ours)
        install_from_store(app, TEST_ID, address)
        before = pages_seen(app)
        app.close()

        mark("_malware")
        with urllib.request.urlopen(f"{address}/update?" + urllib.parse.urlencode({"x": f"id={TEST_ID}&v=1.0"}), timeout=10) as answer:
            if b"_malware" not in answer.read():
                raise RuntimeError("the mock store doesn't say its marks: PB_EXTSTORE is one built before them, so build core/cmd/extstore again")
        app = App(profile, ours)
        app.wait(waiting, 60)
        check("one the store marks as harmful is off, and doesn't ask over the page in front", app.js(dialog) == "", app.js(dialog))
        app.js("history.pushState(null,'','?typed=1')", page=True)
        app.wait(f"{drive_first_app.VALUE}.endsWith('?typed=1')", 10)
        time.sleep(1)
        check("nor as that page moves within itself", app.js(dialog) == "", app.js(dialog))
        visit(app, PAGE + "plain")
        app.wait(f"({dialog}).includes('took it down as harmful')", 20)
        said = app.js(dialog)
        check("it asks as the next page opens", "was turned off" in said and "Turn on anyway" not in said, said)
        app.cmd("key", "escape")
        app.wait(f"!({dialog})&&{waiting}")
        check("Escape leaves it calling from the Extensions button", True)
        app.close()

        app = App(profile, ours)
        app.wait(waiting, 10)
        time.sleep(15)  # Past the check for updates, soon after a start.
        visit(app, PAGE + "plain")
        check("a start later it still waits, and asks nothing by itself", app.js(waiting) and app.js(dialog) == "", app.js(dialog))
        open_extension_settings(app)
        check("Settings says why it is off", settings(app, line) == "Turned off: the store says it's harmful" and not settings(app, is_on), settings(app, line))
        settings_click(app, ".pbx-extension input[role=switch]")
        press_too_soon(app, "Turn on anyway", "dialog[open]", ".pbx-anyway")
        check("and leaves it off", not settings(app, is_on))
        app.wait("!!document.querySelector('dialog[open]:not([data-waiting])')", 5)
        menu_click(app, ".pbx-anyway")
        settings_wait(app, is_on, 10)
        check("turned on anyway, it is on", True)
        app.close()

        app = App(profile, ours)
        time.sleep(15)
        open_extension_settings(app)
        check("the same mark leaves it on at the next check", settings(app, is_on) and settings(app, line) == "The store says it's harmful", settings(app, line))
        close_settings(app)
        after = pages_seen(app)
        check("with what it stored", after > before, (before, after))
        app.close()

        mark("")
        app = App(profile, ours)
        open_extension_settings(app)
        settings_wait(app, f"({line}).startsWith('1.0')", 60)
        check("a mark taken back takes the words away", settings(app, is_on))
        app.close()
    finally:
        store.terminate()


def packer():
    """tools/pack-test-extension.py, whose name no import can say."""
    spec = importlib.util.spec_from_file_location("pack_test_extension", os.path.join(ROOT, "tools/pack-test-extension.py"))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


# What the installer's reason is for each package below, as the log has it.
WHY = {
    "changed by a byte": "CRX_SIGNATURE_VERIFICATION_FAILED",
    "signed with another key": "CRX_REQUIRED_PROOF_MISSING",
    "without the store's signature": "CRX_REQUIRED_PROOF_MISSING",
}


def packages(crx, key):
    """What is made of one of the store's packages, each with a name for why it's wrong: a byte
    of it changed, signed whole with another key, and with the store's signature taken out,
    its developer's still good."""
    data = open(crx, "rb").read()
    size = struct.unpack("<I", data[8:12])[0]
    header, archive = data[12:12 + size], data[12 + size:]

    def number(b, i):
        value = shift = 0
        while True:
            value |= (b[i] & 127) << shift
            i, shift = i + 1, shift + 7
            if b[i - 1] < 128:
                return value, i

    # The header's fields as they are: 2 and 3 are proofs, RSA's and ECDSA's. A proof's field
    # 1 is its key, whose hash says whose it is; this is the store's (kPublisherKeyHash).
    kept, stores, i = b"", 0, 0
    while i < len(header):
        start = i
        tag, i = number(header, i)
        length, i = number(header, i)
        field, i = header[i:i + length], i + length
        if tag >> 3 in (2, 3):
            _, at = number(field, 0)
            n, at = number(field, at)
            if hashlib.sha256(field[at:at + n]).hexdigest().startswith("61f7f2a6bfcf74cd"):
                stores += 1
                continue
        kept += header[start:i]
    assert stores == 1, f"{crx} has {stores} of the store's signatures"

    # A byte in the middle of its biggest file, so its manifest still reads.
    with zipfile.ZipFile(io.BytesIO(archive)) as z:
        biggest = max(z.infolist(), key=lambda f: f.compress_size)
    at = biggest.header_offset + 30 + len(biggest.filename) + biggest.compress_size // 2
    changed = archive[:at] + bytes([archive[at] ^ 1]) + archive[at + 1:]

    whole = lambda header, archive: b"Cr24" + struct.pack("<II", 3, len(header)) + header + archive
    return {
        "changed by a byte": whole(header, changed),
        "signed with another key": packer().sign(archive, key)[0],
        "without the store's signature": whole(kept, archive),
    }


def signature_checks():
    """A package from the store is held to the store's own signature: the app started as it
    ships, but for where the store is. uBlock Origin Lite's packages are the real store's, as
    tools/fetch-extensions.sh fetched them. Its newer one, made wrong in three ways, isn't
    installed by the store's page, which the shell says, nor as an update, which leaves the
    one installed on. As the store made it, it installs both ways; the update needs two of its
    versions, which that script gathers as the store moves on, and is skipped with one."""
    crx = sorted(glob.glob(os.path.join(STORE_DIR, "crx", UBOL_ID + "_*.crx")), key=lambda f: [int(n) for n in f[:-4].rsplit("_", 1)[1].split(".")])
    old, new = crx[0], crx[-1]
    version = lambda f: f[:-4].rsplit("_", 1)[1]
    folder = tempfile.mkdtemp(prefix="pb-store-")
    os.makedirs(os.path.join(folder, "crx"))

    def offer(v, package):
        name = f"crx/{UBOL_ID}_{v}.crx"
        with open(os.path.join(folder, name), "wb") as f:
            f.write(package)
        with open(os.path.join(folder, "catalogue.json"), "w") as f:
            json.dump([{"id": UBOL_ID, "name": UBOL_NAME, "version": v, "description": "", "size": len(package), "crx": name, "icon": ""}], f)

    good = {f: open(f, "rb").read() for f in (old, new)}
    offer(version(old), good[old])
    store, address = start_store(folder)
    try:
        wrong = packages(new, os.path.join(ROOT, "tools/test-extension.pem"))
        here = store_switches(address)
        app = App(new_profile(), here)
        for how, package in wrong.items():
            offer(version(new), package)
            visit(app, address + "/")
            item = f"li[data-id={UBOL_ID}]"
            app.wait(f"!!document.querySelector({json.dumps(item)})", 20, page=True)
            drive_first_app.page_click(app, item + " button")
            answer_prompt(app)
            app.wait("!!document.querySelector('dialog[open]')", 60)
            said = app.js("document.querySelector('dialog[open]').innerText")
            check(f"a package {how} isn't installed, and the shell says it couldn't be verified",
                  "couldn't be verified" in said and UBOL_NAME in said and not app.js(HAS_BUTTON), said)
            menu_click(app, "dialog[open] button")
            app.wait("!document.querySelector('dialog[open]')")
        app.close()

        profile = new_profile()
        offer(version(old), good[old])
        app = App(profile, here)
        install_from_store(app, UBOL_ID, address)
        check("the store's own package installs", app.js(HAS_BUTTON))
        app.close()
        shown = "document.querySelector('.pbx-extension .secondary')?.textContent||''"
        log = os.path.join(drive_first_app.OUT, "app.log")
        for how, package in wrong.items():
            # The store calls it 9999, so it is an update whichever version is installed.
            offer("9999", package)
            start = os.path.getsize(log)
            app = App(profile, here)
            deadline = time.time() + 60
            line = ""
            while not line and time.time() < deadline:
                time.sleep(0.5)
                with open(log, errors="replace") as f:
                    f.seek(start)
                    line = next((l for l in f if "the version before stays" in l and UBOL_ID in l), "")
            open_extension_settings(app)
            settings_wait(app, f"({shown}).startsWith({json.dumps(version(old))})", 20)
            on = settings(app, "document.querySelector('.pbx-extension [role=switch]').checked")
            check(f"an update {how} is refused, with why in the log, and the version installed stays on",
                  WHY[how] in line and on, (line, on))
            app.close()
        if old == new:
            print("SKIP the store's own newer package: one version of it is fetched", flush=True)
        else:
            offer(version(new), good[new])
            app = App(profile, here)
            open_extension_settings(app)
            settings_wait(app, f"({shown}).startsWith({json.dumps(version(new))})", 60)
            check("the store's own newer package is installed", True)
            app.close()
    finally:
        store.terminate()


def flag_off_checks():
    """The same build with the Extensions flag turned off: the code is there and none of it runs."""
    profile = new_profile(extensions=False)
    app = App(profile, MOCK_STORE)
    check("with the flag off the toolbar has no extensions button", not app.js(HAS_BUTTON))
    visit(app, STORE + "/")
    app.wait("!!document.querySelector('li[data-id]')", 20, page=True)
    check("and the store's page has no store API", app.js("!(window.chrome&&chrome.webstorePrivate)", page=True))

    # Settings, Flags: the switch saves it, and Relaunch starts the app again on the same
    # profile, with the same arguments.
    open_settings(app)
    settings_wait(app, "!!document.querySelector('.nav')", 30)
    settings(app, "document.querySelector('[data-section=flags]').click()")
    settings_wait(app, "!!document.querySelector('section[aria-label=Flags]')")
    settings_click(app, "section[aria-label=Flags] [role=switch]")
    relaunch = "[...document.querySelectorAll('button')].find(b=>b.textContent.trim()==='Relaunch')"
    settings_wait(app, f"!!{relaunch}")
    with open(os.path.join(profile, "flags.json")) as f:
        check("the Extensions switch puts the flag back to its default, on, and Relaunch shows", json.load(f) == {})
    settings_click_found(app, relaunch)
    app.proc.wait(timeout=30)
    App.running.remove(app)
    again = []
    deadline = time.time() + 30
    while not again and time.time() < deadline:
        time.sleep(0.5)
        ps = subprocess.run(["pgrep", "-f", "--", f"--user-data-dir={profile} "], capture_output=True, text=True).stdout.split()
        again = [int(p) for p in ps if int(p) != app.proc.pid]
    check("Relaunch ends the app and starts it again on the same profile", len(again) == 1, again)
    for pid in again:
        os.kill(pid, 15)


def web_store_checks():
    """The app as it ships, with no store named: the store is the Chrome Web Store."""
    app = App(new_profile())
    visit(app, PAGE)
    check("with no extension the ad host answers", fetch_ad(app) == "reached")

    # The extension manager's way to the store.
    open_extension_settings(app)
    settings_click(app, "section[aria-labelledby=pbx-store] button")
    app.wait(f"{drive_first_app.ROWS}===3&&{drive_first_app.VALUE}.startsWith({json.dumps(WEB_STORE)})", 30)
    check("the extension manager opens the Chrome Web Store in a tab beside the settings tab, which stays", app.cmd("evalsettings", "1") == "1")

    # uBlock Origin Lite's page there, and its own "Add to Chrome".
    visit(app, f"{WEB_STORE}detail/ublock-origin-lite/{UBOL_ID}")
    app.wait(f"!!({store_button('add')})", 60, page=True)
    check("the store's page has the store's API", app.js("!!chrome.webstorePrivate", page=True))
    check("the store's button says Add to Project B", "Add to Project B" in button_words(app, "add"), button_words(app, "add"))
    check("the store's banner asking to switch to Chrome is hidden", app.js("!document.querySelector('button[jsname=oGfC5c]')?.checkVisibility()", page=True))
    click_store_button(app, "add")
    press_too_soon(app, "Add to Chrome")
    prompt = answer_prompt(app)
    check("Add to Chrome asks through our prompt, with the store's manifest", UBOL_NAME in prompt and "Read and change what's on every site" in prompt, prompt)
    app.wait(f"!!({store_button('remove')})", 120, page=True)
    check("the package downloads and installs, and the store's page sees it", True)
    check("the store's button then says Remove from Project B", "Remove from Project B" in button_words(app, "remove"), button_words(app, "remove"))

    pin(app, UBOL_NAME, True)
    check("uBlock Origin Lite from the Chrome Web Store has its button", buttons(app) == [UBOL_NAME], buttons(app))
    visit(app, PAGE)
    check("and blocks a known ad host", fetch_ad(app) == "blocked")

    # Its own popup, which asks its service worker about the page in the tab.
    x, y, w, h = open_popup(app)
    check("its popup opens", w >= 200 and h > 25, (x, y, w, h))
    host = urllib.parse.urlsplit(PAGE).hostname
    deadline = time.time() + 20
    text = ""
    while host not in text and time.time() < deadline:
        text = json.loads(app.cmd("evalpopup", "document.body.innerText") or '""')
        time.sleep(0.2)
    check("and shows the page's host, from its service worker", host in text, text[:200])
    click(app, ".pbx-action")

    # Its "Remove from Chrome" asks first; Cancel keeps it.
    visit(app, f"{WEB_STORE}detail/ublock-origin-lite/{UBOL_ID}")
    app.wait(f"!!({store_button('remove')})", 60, page=True)
    click_store_button(app, "remove")
    prompt = answer_prompt(app, yes=False)
    check("Remove from Chrome asks first", f'Remove "{UBOL_NAME}"?' in prompt, prompt)
    time.sleep(1)
    check("and Cancel keeps it", buttons(app) == [UBOL_NAME] and app.js(f"!!({store_button('remove')})", page=True), buttons(app))
    click_store_button(app, "remove")
    press_too_soon(app, "Remove from Chrome")
    answer_prompt(app)
    app.wait(f"!!({store_button('add')})", 30, page=True)
    check("Remove removes it, and the store's page sees it", buttons(app) == [], buttons(app))
    app.close()


def limit(name, works, detail=""):
    """A limitation we know of: reported, and not a failure, until it works. Then it fails, so
    the test is turned into a check and docs/extensions.md is brought up to date."""
    if works:
        check(name + " (listed as not working: make this a check)", False)
    else:
        print("known " + name + ("" if detail == "" else " -> " + str(detail)), flush=True)


def store_name(extension):
    """An extension's name as the mock store has it, which is the name the app shows: a
    store version can rename itself, as Fonts Ninja 9.0.8 became "Fonts Ninja - Font Finder
    & Identifier", so its name is read, never written here."""
    with open(os.path.join(STORE_DIR, "catalogue.json")) as f:
        return next(e["name"] for e in json.load(f) if e["id"] == extension)


def fonts_ninja_checks():
    """Fonts Ninja: a button with no popup, which messages the page."""
    name = store_name(FN_ID)
    app = App(new_profile(), MOCK_STORE)
    install_from_store(app, FN_ID)
    pin(app, name, True)
    # Its button is labelled by its action's title, not by its name: the profile's one pin.
    pinned = buttons(app)
    check("Fonts Ninja's button is pinned, the only one", len(pinned) == 1, pinned)
    button = pinned[0] if pinned else name
    visit(app, PAGE)
    # Its button has no popup: the service worker sends the page "fn-activate" with
    # tabs.sendMessage, and the content script opens its panel, in a closed shadow root
    # of an element of its own.
    panel = "document.querySelector('fn-ninja-root')?.getBoundingClientRect().height>0"
    time.sleep(2)  # its content script runs at document_idle
    check("Fonts Ninja's panel is closed at first", not app.js(panel, page=True))
    # Clicked again when the panel doesn't come: under a full run's load the content script
    # can still be on its way after 2 s, and a message sent before it is there reaches nothing
    # (a flake in 0.2.99's run). It says how many clicks it took.
    clicks = 0
    for clicks in (1, 2, 3):
        click(app, ".pbx-action" + labelled(button))
        try:
            app.wait(panel, 5, page=True)
            break
        except TimeoutError:
            continue
    opened = bool(app.js(panel, page=True))
    if opened and clicks > 1:
        print(f"note: Fonts Ninja's panel opened at click {clicks}", flush=True)
    check("its button opens its panel on the page, by tabs.sendMessage", opened, f"after {clicks} clicks")
    app.close()


def store_button(kind):
    """The Chrome Web Store's Add or Remove button, found by the words it was written with."""
    words = "add to chrome" if kind == "add" else "remove from chrome"
    return f"[...document.querySelectorAll('button')].find(b=>b.innerText.trim().toLowerCase()==={json.dumps(words)})"


def button_words(app, kind):
    """What the button shows, which is what our style sheet puts after its own words."""
    return app.js(f"getComputedStyle({store_button(kind)}.querySelector('span[jsname=V67aGc]'),'::after').content", page=True)


def click_store_button(app, kind):
    # Google's "Sign in" callout, an iframe under its account bar, can lie over the
    # buttons and take the click. It comes and goes as Google decides, so it goes, and the
    # click waits until the button itself is under the point.
    b = store_button(kind)
    app.js(f"{b}.scrollIntoView({{block:'center'}});0", page=True)
    time.sleep(0.5)
    app.wait(f"(()=>{{document.querySelectorAll('iframe[name=callout]').forEach(f=>f.parentElement.remove());"
             f"const b={b};const r=b.getBoundingClientRect();return document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('button')===b}})()",
             10, page=True)
    x, y = app.js(f"(()=>{{const r={b}.getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]}})()", page=True)
    px, py = json.loads(app.cmd("bounds"))["reported"][:2]
    app.cmd("click", px + x, py + y)


# Our test extension can't have the store's signature, which only the store makes.
UNSIGNED = ["--pb-unsigned-store"]
# The parts that install our test extension from the mock store. An official build ignores that
# switch, so they can't run there.
NEED_UNSIGNED = [extension_checks, import_checks, import_beside_a_question_checks, workspace_checks, internal_checks, update_checks, mark_checks, document_beside_checks]


def store_switches(address):
    return [f"--apps-gallery-url={address}", f"--apps-gallery-download-url={address}/download/%s"]


def start_store(folder):
    """Starts the mock store on a folder, and returns it and its address. It listens on a port
    of its own and says where once it does. On a fixed port, a second run at once, in this
    checkout or another, found the first's store there and used it, until the first ended and
    took its store with it."""
    # Built first, so the process started is the store itself and stops when told to.
    # Linux's headless container has no Go, and gets it built (tools/linux/headless.sh).
    store_bin = os.environ.get("PB_EXTSTORE") or os.path.join(ROOT, "build/e2e/extstore")
    if "PB_EXTSTORE" not in os.environ:
        subprocess.check_call(["go", "build", "-o", store_bin, "./cmd/extstore"], cwd=os.path.join(ROOT, "core"))
    store = subprocess.Popen([store_bin, "-dir", folder, "-addr", "127.0.0.1:0"], stdout=subprocess.PIPE, text=True)
    listening = store.stdout.readline()
    if " at http://" not in listening:
        sys.exit("the mock store didn't start")
    return store, listening.split(" at ")[1].strip().rstrip("/")


if __name__ == "__main__":
    os.makedirs(drive_first_app.OUT, exist_ok=True)
    if not os.path.exists(os.path.join(STORE_DIR, "catalogue.json")):
        print("no mock store in .tools/extensions: run tools/fetch-extensions.sh and tools/pack-test-extension.py", file=sys.stderr)
        sys.exit(2)
    # The store's copy of the test extension is packed again from tools/test-extension, so
    # a package older than the checks can't pass them without running what they test.
    subprocess.check_call([sys.executable, os.path.join(ROOT, "tools/pack-test-extension.py")], stdout=subprocess.DEVNULL)
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Pages)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    PAGE = f"http://127.0.0.1:{server.server_port}/"
    store, STORE = start_store(STORE_DIR)
    # What makes the mock store the browser's store: its page gets the store's API, and
    # packages are fetched from it.
    MOCK_STORE = store_switches(STORE) + UNSIGNED
    try:
        # Parts by name, such as "fonts_ninja", or all of them.
        parts = [extension_checks, import_checks, import_beside_a_question_checks, workspace_checks, sites_checks, navigation_checks, menu_checks, press_checks, more_checks, clipboard_checks, own_module_checks, document_beside_checks, user_scripts_checks, notification_checks, page_dialogs_checks, local_server_checks, tools_address_checks, internal_checks, every_function_checks, extension_quit_checks, update_checks, mark_checks, signature_checks, flag_off_checks, fonts_ninja_checks, web_store_checks]
        names = [p.__name__.removesuffix("_checks") for p in parts]
        # Several names matched no part, and a run of nothing said "all passed" (2026-12-29).
        unknown = [a for a in sys.argv[1:] if a not in names]
        if unknown:
            sys.exit(f"no part {', '.join(unknown)}; the parts are: {', '.join(names)}")
        parts = [p for p, name in zip(parts, names) if not sys.argv[1:] or name in sys.argv[1:]]
        app = App(new_profile())
        official = app.cmd("official") == "1"
        app.close()
        not_run = [p for p in parts if official and p in NEED_UNSIGNED]
        run_parts([p for p in parts if p not in not_run], [p.__name__.removesuffix("_checks") for p in not_run],
                  "which need a build that isn't official: the test extension has no store signature")
    finally:
        store.terminate()
