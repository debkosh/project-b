#!/usr/bin/env python3
"""Checks the installed app in the VM with real clicks and keys.

Start the VM and install a DMG first (docs/vm-testing.md); it says which of those is missing.
Run it with the VM's own Python, as tools/test.sh vm does. Prints pass or FAIL for each check
with what it measured, and saves a shot per step. Everything the app receives is real input
sent inside the VM by deskrig (screen.py); window positions are read from macOS's window list inside the VM. Where the shell draws
its controls is asked from the installed app itself, through its driver, in a launch of its
own before the checks (layout()); positions are in points.
"""

import atexit
import base64
import html
import json
import os
import re
import struct
import subprocess
import sys
import tempfile
import time
import zlib

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
import screen  # Stops here, saying so, under a Python without numpy.

import numpy as np

VM_HOME = screen.VM_HOME
TART = VM_HOME + "/bin/tart.app/Contents/MacOS/tart"
VM = screen.VM
SHOTS = os.environ.get("PB_VM_SHOTS") or time.strftime(VM_HOME + "/shots/%Y%m%d-%H%M%S")
# PB_BUNDLE_ID is for a copy of the app under an id macOS hasn't met, as on a new Mac: it keeps
# an app's answers, as to notifications, by that id.
BUNDLE_ID = os.environ.get("PB_BUNDLE_ID", "dev.projectb.browser")
APP = "/Applications/Project B.app"
SCREEN = (1440, 900)
# A new profile's colours, light, as the guest's appearance is: asked of Go's own tones
# (core/cmd/tones), not copied here, as copies outlived the brand teal and failed 11 checks
# of 0.3.9's run (2026-11-22).
def _tones():
    out = subprocess.run(["go", "run", "./cmd/tones"], cwd=os.path.join(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))), "core"),
                         capture_output=True, text=True, check=True).stdout
    palette = json.loads(out)
    rgb = lambda h: tuple(int(h.lstrip("#")[i:i + 2], 16) for i in (0, 2, 4))
    light = palette["light"]
    return [rgb(light[name]) for name in ("--frame", "--accent", "--bar", "--surface", "--icon")] + [rgb(palette["main"])]


FRAME, ACCENT, BAR, WHITE, ICON, MAIN_DOT = _tones()  # --frame, --accent, --bar, --surface, --icon (the toolbar's buttons), and Main's dot
# Standard's command box fills the page area with the bar's colour mixed 60% into --surface
# (shell/src/apps/shell/pbshell/CommandBox.vue), on a new tab. A window opens on a new tab,
# with this box in the page area; Standard takes New Tab: Cmd+T goes to the window's new tab,
# opening one when there is none, and an address typed in the box with Enter loads there.
PAGE_LOAD = 3.0
ANIMATION = 2.0
MOVE = (60, 40)

os.environ["TART_HOME"] = VM_HOME + "/tart-home"

# Checks that fail because of a bug we know about, by the check's name, with the bug. Such a
# failure is reported as "known" and doesn't fail the run; a known check that passes says so,
# so the entry can go once the bug is fixed. A new failure anywhere else fails the run.
KNOWN = {
    "a live resize keeps the page against the frame in every frame":
        "during a live resize the page runs past the frame in some frames (docs/vm-testing.md, bug 7)",
}

# The test pages, served inside the VM so no check waits on the internet. Each is one colour,
# so which page shows is plain from any part of it. Plain http, because history keeps only
# http and https pages, and the suggestions come from history.
PAGES = "/Users/admin/pb-pages"
PORT = 8765
ALPHA = f"http://127.0.0.1:{PORT}/alpha.html"
BRAVO = f"http://127.0.0.1:{PORT}/bravo.html"
CHARLIE = f"http://127.0.0.1:{PORT}/charlie.html"
DRAG_IMAGE = f"http://127.0.0.1:{PORT}/drag-image.html"
PAGE_HTML = {
    "alpha.html": "<title>Alpha</title><body style='margin:0;background:#2b6cb0;color:#fff;font:64px sans-serif'><p>Alpha</p>",
    "bravo.html": "<title>Bravo</title><body style='margin:0;background:#dd6b20;color:#fff;font:64px sans-serif'><p>Bravo</p>",
    "charlie.html": "<title>Charlie</title><body style='margin:0;background:#2f855a;color:#fff;font:64px sans-serif'><p>Charlie</p>",
    # Hides the drag's ghost image with an empty one, a common trick: content then asks for
    # a default icon that the app has to supply.
    "drag-image.html": "<title>Drag</title><body style='margin:0'><div id=d draggable=true "
                       "style='width:400px;height:300px;background:#e53e3e'></div>"
                       "<script>d.ondragstart=e=>e.dataTransfer.setDragImage(new Image(),0,0)</script>",
    # For page_drag_checks: heard is what the page was told of each drag, in order, without
    # repeats, and got is what was dropped on it. No double quotes, as below.
    "drops.html": "<title>Drops</title><style>body{margin:10px;font:28px sans-serif}"
                  "#card,#zone,#box,#field{display:block;width:400px;height:60px;margin:0 0 10px;box-sizing:border-box}"
                  "#card{background:#cde}#zone{background:#dfd}#box{background:#fed}</style>"
                  "<div id=card draggable=true>card</div><div id=zone>zone</div><input id=box type=file><input id=field>"
                  "<span id=word>Gingerbread</span><p><a id=link href=/linked.html>Link to soup</a>"
                  "<script>var heard=[],got=[];const on=(t,f)=>document.addEventListener(t,f);"
                  "const say=(e)=>{const s=e.type+' '+(e.target.id||'page');if(heard[heard.length-1]!=s)heard.push(s);"
                  "if(['dragenter','dragover','dragleave'].includes(e.type)&&(e.dataTransfer.files.length||e.dataTransfer.getData('text/plain')))heard.push('early')};"
                  "for(const t of ['dragstart','dragenter','dragover','dragleave','dragend'])on(t,say);"
                  "card.ondragstart=(e)=>e.dataTransfer.setData('text/plain','a card');"
                  "zone.ondragover=(e)=>e.preventDefault();"
                  "zone.ondrop=(e)=>{e.preventDefault();say(e);const f=e.dataTransfer.files[0];"
                  "f?f.arrayBuffer().then((b)=>got.push(f.name+' '+b.byteLength)):got.push(e.dataTransfer.getData('text/plain'))};"
                  "box.onchange=()=>got.push(box.files[0].name);field.oninput=()=>got.push(field.value)</script>",
    # Passkeys (docs/passkeys.md): make() saves one for ada and use() signs in, and the title
    # says how each ended. Written with no double quotes, as serve_pages puts it in a pair.
    "passkey.html": "<title>Passkey</title><script>"
                    "const say = (p) => p.then((s) => document.title = s, (e) => document.title = 'refused ' + e.name);"
                    "function make() { document.title = 'asking'; say(navigator.credentials.create({publicKey: {challenge: new Uint8Array(16), rp: {name: 'Passkeys'},"
                    "user: {id: new TextEncoder().encode('ada'), name: 'ada@example.com', displayName: 'Ada'},"
                    "pubKeyCredParams: [{type: 'public-key', alg: -7}], authenticatorSelection: {residentKey: 'required'}}})"
                    ".then((c) => 'made ' + c.response.getTransports().join() + ' ' + c.authenticatorAttachment)); }"
                    "function use() { document.title = 'asking'; say(navigator.credentials.get({publicKey: {challenge: new Uint8Array(16)}})"
                    ".then((c) => 'used ' + new TextDecoder().decode(c.response.userHandle))); }"
                    "</script>",
}
ROOT = "/Users/admin/.project-b"
PROFILE = f"{ROOT}/default"
# Every launch starts from a fresh profile with automatic update checks off, so no update
# notice comes up over the page in the middle of a check. The setting is in the update
# folder's amarit/settings.json (core/update): the root's update folder for a listed profile,
# a folder named outright's own updates folder.
UPDATE_OFF = '{"auto_update": false}'

results = []
finished = False
about = ""


def check(name, ok, detail=""):
    known = KNOWN.get(name)
    status = "pass" if ok else "known" if known else "FAIL"
    note = (f"  [known: {known}]" if not ok else f"  [a known bug didn't show: {known}]") if known else ""
    results.append({"name": name, "status": status, "detail": detail, "known": known})
    print(f"{status:5}  {name}: {detail}{note}", flush=True)


def counts():
    return {k: sum(r["status"] == k for r in results) for k in ("pass", "known", "FAIL")}


def report():
    """Writes summary.txt, results.json and index.html next to the shots, however the run ended."""
    if not os.path.isdir(SHOTS):
        return
    c = counts()
    verdict = ("PASSED" if finished and not c["FAIL"] else "FAILED") + \
        f": {c['pass']} passed, {c['known']} failed as known bugs, {c['FAIL']} failed" + \
        ("" if finished else ", and the checks stopped early")
    with open(SHOTS + "/summary.txt", "w") as f:
        f.write(about)
        for r in results:
            f.write(f"{r['status']:5}  {r['name']}: {r['detail']}" + (f"  [{r['known']}]" if r["known"] else "") + "\n")
        f.write(verdict + "\n")
    with open(SHOTS + "/results.json", "w") as f:
        json.dump({"verdict": verdict, "finished": finished, "counts": c, "checks": results}, f, indent=1)
    rows = "".join(f"<tr class={r['status']}><td>{r['status']}</td><td>{html.escape(r['name'])}"
                   f"<div>{html.escape(str(r['detail']))}</div>"
                   + (f"<div>known: {html.escape(r['known'])}</div>" if r["known"] else "") + "</td></tr>"
                   for r in results)
    shots = "".join(f"<figure><img src='{html.escape(n)}' loading=lazy><figcaption>{html.escape(n[:-4])}</figcaption></figure>"
                    for n in sorted(os.listdir(SHOTS)) if n.endswith(".png"))
    with open(SHOTS + "/index.html", "w") as f:
        f.write("<!doctype html><meta charset=utf-8><meta name=viewport content='width=device-width'>"
                "<title>VM checks</title><style>body{font:14px system-ui;margin:16px}td{padding:4px 8px;vertical-align:top}"
                "td div{color:#666;font-size:12px}.FAIL td:first-child{color:#c00;font-weight:bold}"
                ".known td:first-child{color:#b70}.pass td:first-child{color:#080}img{max-width:100%}"
                "figure{margin:16px 0}</style>"
                f"<h1>{html.escape(verdict)}</h1><p>{html.escape(about)}</p><table>{rows}</table>{shots}")
    print(verdict + f", shots in {SHOTS}", flush=True)


def guest(*cmd):
    return subprocess.run([TART, "exec", VM, *cmd], capture_output=True, text=True, timeout=60).stdout.strip()


def fresh_profile(path=PROFILE, wipe=ROOT):
    updates = f"{ROOT}/update" if wipe == ROOT else f"{path}/updates"
    # The welcome a first start opens over the window (docs/onboarding.md) is finished.
    guest("/bin/sh", "-c", f"rm -rf '{wipe}' && mkdir -p '{path}' '{updates}/amarit' && echo '{UPDATE_OFF}' > '{updates}/amarit/settings.json' && "
          f"echo '{{\"done\": true}}' > '{path}/welcome.json'")


def serve_pages():
    """Writes the test pages into the VM and serves them there, on its own loopback."""
    files = " ".join(f"&& printf '%s' \"{page}\" > {PAGES}/{name}" for name, page in PAGE_HTML.items())
    guest("/bin/sh", "-c", f"mkdir -p {PAGES} {files}")
    guest("/usr/bin/pkill", "-f", f"http.server {PORT}")
    # tart exec waits for everything it started, so the server is a child of this run instead,
    # for as long as it lasts.
    server = subprocess.Popen([TART, "exec", VM, "/usr/bin/python3", "-m", "http.server", str(PORT),
                               "--bind", "127.0.0.1", "--directory", PAGES],
                              stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    atexit.register(server.terminate)
    for _ in range(50):
        if guest("/usr/bin/curl", "-fs", ALPHA):
            return
        time.sleep(0.2)
    sys.exit(f"the test pages aren't served at {ALPHA} in the VM")


pages_checked = 0.0


def pages_alive():
    """Serves the test pages again if their server has gone. It lives as long as the one tart
    exec that started it, and in a Stable run's vm group it went mid-run, under three emulator
    drives, and every later page read "ERR_CONNECTION_REFUSED" (2026-11-26). It looks at most
    every 10 s, and says when it had to start it again, so a repeat shows in the log."""
    global pages_checked
    if time.time() - pages_checked < 10:
        return
    pages_checked = time.time()
    if not guest("/usr/bin/curl", "-fs", "--max-time", "5", ALPHA):
        print("note: the test page server in the VM had gone; serving the pages again", flush=True)
        serve_pages()


WINDOWS = """
ObjC.import("CoreGraphics");
const all = ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo(1, 0)));
JSON.stringify(all.filter(w => w.kCGWindowLayer == 0 && ["Project B", "project_b"].includes(w.kCGWindowOwnerName))
    .map(w => w.kCGWindowBounds));
"""


# A left-button drag from (x1, y1) by (dx, dy) in screen points, in 20 steps, posted inside
# the VM with each event's movement set. The window server moves a window by those
# movements; Screen Sharing's pointer events carry movements that lose part of a drag, so
# over it even Terminal's title bar moved only some of the way.
DRAG = """
ObjC.import("CoreGraphics");
ObjC.import("Foundation");
function run(argv) {
  const [x1, y1, dx, dy] = argv.map(Number);
  const post = (type, x, y, mx, my) => {
    const e = $.CGEventCreateMouseEvent($(), type, $.CGPointMake(x, y), $.kCGMouseButtonLeft);
    $.CGEventSetIntegerValueField(e, $.kCGMouseEventDeltaX, mx);
    $.CGEventSetIntegerValueField(e, $.kCGMouseEventDeltaY, my);
    $.CGEventPost($.kCGHIDEventTap, e);
  };
  post($.kCGEventMouseMoved, x1, y1, 0, 0);
  $.NSThread.sleepForTimeInterval(0.3);
  post($.kCGEventLeftMouseDown, x1, y1, 0, 0);
  $.NSThread.sleepForTimeInterval(0.2);
  let x = x1, y = y1;
  for (let i = 1; i <= 20; i++) {
    const nx = Math.round(x1 + dx * i / 20), ny = Math.round(y1 + dy * i / 20);
    post($.kCGEventLeftMouseDragged, nx, ny, nx - x, ny - y);
    x = nx;
    y = ny;
    $.NSThread.sleepForTimeInterval(0.02);
  }
  $.NSThread.sleepForTimeInterval(0.2);
  post($.kCGEventLeftMouseUp, x, y, 0, 0);
}
"""


def drag(x1, y1, x2, y2):
    guest("/usr/bin/osascript", "-l", "JavaScript", "-e", DRAG, *map(str, (x1, y1, x2 - x1, y2 - y1)))


def window():
    """The app's largest window as (x, y, w, h), or None."""
    found = json.loads(guest("/usr/bin/osascript", "-l", "JavaScript", "-e", WINDOWS) or "[]")
    if not found:
        return None
    w = max(found, key=lambda b: b["Width"] * b["Height"])
    return (w["X"], w["Y"], w["Width"], w["Height"])


def window_or_stop(name):
    """The app's window, for a check that needs one. With none, the app has quit or crashed
    and nothing after this can run: the check fails and the run ends with its count."""
    win = window()
    if win is None:
        check(name, False, "no window: the app is gone, so the checks after this can't run")
        sys.exit(1)
    return win


def set_window(box):
    """Puts the window back between checks. Done inside the VM: it isn't what's being tested."""
    x, y, w, h = box
    guest("/usr/bin/osascript", "-e",
          f'tell application "System Events" to tell (first process whose bundle identifier is "{BUNDLE_ID}") to tell window 1\n'
          f"set position to {{{x}, {y}}}\n"
          f"set size to {{{w}, {h}}}\n"
          "end tell")
    time.sleep(0.4)
    if window() != box:
        sys.exit(f"couldn't put the window back at {box}: it's at {window()}, so nothing after this would mean anything")


def crop(img, x, y, w, h):
    s = desk.scale
    return img[int(y * s):int((y + h) * s), int(x * s):int((x + w) * s)]


def near(img, colour, tolerance=16):
    return np.all(np.abs(img.astype(np.int16) - np.array(colour, dtype=np.int16)) <= tolerance, axis=2)


def changed(a, b):
    """The share of pixels that differ between two crops of the same size."""
    if a.shape != b.shape or a.size == 0:
        return 1.0
    return float(np.mean(np.any(np.abs(a.astype(np.int16) - b.astype(np.int16)) > 16, axis=2)))


def shot(name):
    return desk.shot(f"{SHOTS}/{name}.png")


def lights(img, win):
    """The window buttons' (middle x, middle y, width) in window points, from their colours.

    Dimmed buttons don't match, so this also says the window is the active one.
    """
    box = crop(img, win[0], win[1], 140, 48).astype(np.int16)
    r, g, b = box[..., 0], box[..., 1], box[..., 2]
    found = {}
    for name, mask in (("close", (r > 200) & (g < 130) & (b < 130)),
                       ("min", (r > 200) & (g > 150) & (b < 110)),
                       ("zoom", (g > 150) & (r < 120) & (b < 120))):
        ys, xs = np.nonzero(mask)
        if len(xs) < 20:
            return None
        found[name] = ((xs.min() + xs.max() + 1) / 2 / desk.scale, (ys.min() + ys.max() + 1) / 2 / desk.scale,
                       (xs.max() - xs.min() + 1) / desk.scale)
    return found


def field_middle(img, win, x):
    """The address field's vertical middle in window points: the first run of white at column x.

    Only the first run, because a white page can start right below the field. The field is
    pure white (--surface), and the bar of no colour picked is within 5 of it (BAR), so
    only white within 2 counts.
    """
    ys = np.nonzero(near(crop(img, win[0] + x, win[1], 1, 90), WHITE, 2)[:, 0])[0]
    if len(ys) == 0:
        return None
    last = ys[np.argmax(np.diff(ys, append=ys[-1] + 2) > 1)]
    return (ys[0] + last + 1) / 2 / desk.scale


CAL = "/tmp/pb-layout"  # In the guest: the driver's pipe, its output and a throwaway profile.


def driven(where, profile, args=None):
    """Opens the installed app with its driver (--pb-driver, as tools/drive_first_app.py uses
    it), on a profile of its own, or with args in its place, keeping the driver's pipe and the
    app's output in where in the guest. Returns ask(*parts), which sends one driver command
    and returns its answer, once the app says it's ready."""
    guest("/bin/sh", "-c", f"rm -rf {where}; mkdir -p {where} && mkfifo {where}/fifo")
    if args is None:
        fresh_profile(profile, profile)
        args = [f"--user-data-dir={profile}"]
    guest("/usr/bin/open", "-n", "--stdout", f"{where}/out", "--stderr", f"{where}/err", APP, "--args",
          f"--pb-driver={where}/fifo", *args)
    asked = [0]

    def reply(key, timeout=30):
        end = time.time() + timeout
        while time.time() < end:
            for line in guest("/bin/cat", f"{where}/out").splitlines():
                if line.startswith(f"PBDRIVER {key} "):
                    return line[len(f"PBDRIVER {key} "):]
            time.sleep(0.3)
        sys.exit(f"the app's driver didn't answer {key}; its output: {guest('/bin/cat', f'{where}/out', f'{where}/err')[-2000:]}")

    def ask(*parts):
        asked[0] += 1
        guest("/bin/sh", "-c", 'printf "%s\\n" "$1" > "$2"', "sh", " ".join([str(asked[0]), *parts]), f"{where}/fifo")
        return reply(asked[0])

    reply("start")
    # The app prints app.ready once the shell shows Go's state: docs/logging.md.
    end = time.time() + 30
    while not re.search(r" mark +go +app\.ready$", guest("/bin/cat", f"{where}/err"), re.M):
        if time.time() > end:
            sys.exit(f"the app never said it was ready; its output: {guest('/bin/cat', f'{where}/out', f'{where}/err')[-2000:]}")
        time.sleep(0.3)
    return ask


def layout():
    """Where the shell draws everything the checks click, in both tab layouts, asked from the
    installed app through its driver.

    A launch of its own, with its own profile, so the checks after it still start from a fresh
    app. Returns the shell's rectangles as (x, y, w, h) in window points from the top left for
    the window size it opened at, with two tabs open, and AppKit's own report of the window
    buttons and the page ("bounds"). "gap" is the toolbar's gap between the address field and
    the button after it.
    """
    ask = driven(CAL, f"{CAL}/profile")

    def js(expr):
        return json.loads(ask("eval", expr) or "null")

    def until(expr):
        end = time.time() + 15
        while not js(expr):
            if time.time() > end:
                sys.exit(f"the shell never showed {expr}")
            time.sleep(0.3)
        time.sleep(0.5)  # The shell's regions follow a frame later.

    def measure():
        found = js("(()=>{const r=e=>{if(!e)return null;const b=e.getBoundingClientRect();return [b.x,b.y,b.width,b.height]};"
                   "const q=s=>r(document.querySelector(s));"
                   "return {w:innerWidth,h:innerHeight,field:q('form.field'),back:q('[aria-label=Back]'),"
                   "forward:q('[aria-label=Forward]'),toggle:q('[aria-label$=sidebar]'),layout:q('button.layout'),"
                   "menu:q('[aria-label=Menu]'),sidebar:q('nav.sidebar'),strip:q('.strip'),"
                   "gap:(()=>{const f=document.querySelector('form.field').getBoundingClientRect(),"
                   "n=document.querySelector('form.field').nextElementSibling.getBoundingClientRect();"
                   "return [f.right,f.y,n.left-f.right,f.height]})(),"
                   "tabs:[...document.querySelectorAll('[role=tab]')].map(r)}})()")
        for _ in range(50):  # The shown page's bounds, once it shows.
            bounds = ask("bounds")
            if bounds.startswith("{"):
                break
            time.sleep(0.2)
        found["bounds"] = json.loads(bounds)
        return found

    # The driver opens the two beside the window's new tab, as a page opens one.
    # Real pages: Standard shows no page for a new tab, and the bounds speak of the shown page.
    ask("opentab", "", ALPHA)
    ask("opentab", "", BRAVO)
    until("document.querySelectorAll('[role=tab]').length===3")
    side = measure()
    js("document.querySelector('button.layout').click()")
    until("!!document.querySelector('.strip')")
    top = measure()
    # Settings… in the ☰ menu, where region_checks clicks it with no driver to ask.
    js("document.querySelector('[aria-label=Menu]').click()")
    until(f"!!{SETTINGS_ITEM}")
    top["settingsItem"] = js(f"{RECT}({SETTINGS_ITEM})")
    ask("close")
    for _ in range(50):
        if guest("/usr/bin/pgrep", "-x", "project_b") == "":
            break
        time.sleep(0.2)
    guest("/usr/bin/killall", "project_b")
    return side, top


def middle(r):
    return r[0] + r[2] / 2, r[1] + r[3] / 2


def click_on(r, win=None, right=False):
    """Clicks the middle of a shell rectangle in a window, home by default. right keeps its
    distance from the window's right edge instead of its left, for controls that sit there."""
    win = win or home
    x, y = middle(r)
    if right:
        # macOS posts banners at the top right at any time (Tips, background activity), over
        # the controls there; a click would land on the banner.
        desk.dismiss_notifications()
    desk.click(win[0] + (win[2] - (V["w"] - x) if right else x), win[1] + y)


def launch():
    """Opens the app the way Finder does. Returns seconds to the shell's first paint, or None."""
    pages_alive()
    start = time.time()
    guest("/usr/bin/open", APP)
    need = 80000 * desk.scale * desk.scale  # About half the window's pale shell.
    while time.time() - start < 60:
        if near(desk.image(), BAR, 8).sum() > need:
            return time.time() - start
        time.sleep(0.01)
    return None


def quit_app():
    desk.key("cmd+q")
    for _ in range(50):
        if guest("/usr/bin/pgrep", "-x", "project_b") == "":
            return True
        time.sleep(0.2)
    guest("/usr/bin/killall", "project_b")
    return False


def drags(name, x, y, home, expect="moves the window"):
    """expect is "moves the window", "resizes the window" for the edges AppKit keeps for
    itself, or "leaves the window alone"."""
    win = window_or_stop(f"dragging {name} {expect}")
    drag(win[0] + x, win[1] + y, win[0] + x + MOVE[0], win[1] + y + MOVE[1])
    time.sleep(0.6)
    now = window()
    moved, resized = (now[0] - win[0], now[1] - win[1]), (now[2] - win[2], now[3] - win[3])
    if expect == "moves the window":
        ok = abs(moved[0] - MOVE[0]) <= 3 and abs(moved[1] - MOVE[1]) <= 3 and resized == (0, 0)
    elif expect == "leaves the window alone":
        ok = moved == (0, 0) and resized == (0, 0)
    else:
        ok = resized != (0, 0)
    check(f"dragging {name} {expect}", ok, f"moved {moved}, resized {resized}")
    set_window(home)


def zooms(name, x, y, home):
    """Zoom grows both ways. Double-clicking a window edge grows just one, so it doesn't count."""
    win = window_or_stop(f"double-clicking {name} zooms")
    desk.dbl(win[0] + x, win[1] + y)
    time.sleep(ANIMATION)
    now = window()
    check(f"double-clicking {name} zooms", now[2] > win[2] and now[3] > win[3], f"size {win[2:]} to {now[2:]}")
    set_window(home)


def selects_text(home):
    """Dragging across text in the address field selects it and leaves the window alone."""
    click_on(V["field"])
    time.sleep(0.4)
    desk.type("select these words")
    time.sleep(0.3)
    win = window_or_stop("dragging across the address field selects text, not the window")
    text = V["field"][0] + 12  # The input's padding.
    drag(win[0] + text + 10, win[1] + TOP, win[0] + text + 90, win[1] + TOP)
    time.sleep(0.6)
    now = window()
    shot("address-field-drag")
    check("dragging across the address field selects text, not the window", now == win, f"window moved from {win} to {now}")
    desk.key("esc")
    desk.key("esc")
    time.sleep(0.3)
    set_window(home)


def shown_green_button(name):
    """In full screen, shows the hidden title bar with the pointer, as a person would.

    Returns where its green button is, or None.
    """
    desk.move(SCREEN[0] / 2, 40, 0.2)
    desk.move(SCREEN[0] / 2, 0, 2.0)
    img = desk.image()
    shot("fullscreen-reveal-" + name)
    box = crop(img, 0, 0, 160, 120).astype(np.int16)
    ys, xs = np.nonzero((box[..., 1] > 150) & (box[..., 0] < 120) & (box[..., 2] < 120))
    if len(xs) < 20:
        return None
    return (xs.min() + xs.max() + 1) / 2 / desk.scale, (ys.min() + ys.max() + 1) / 2 / desk.scale


def leave_full_screen(name):
    """Clicks the green button in the shown title bar. Returns whether there was one."""
    green = shown_green_button(name)
    if green is None:
        return False
    desk.click(*green)
    time.sleep(ANIMATION)
    # Resting on the green button opens macOS's Move & Resize menu, which takes the next click.
    desk.move(SCREEN[0] / 2, SCREEN[1] / 2, 1.0)
    return True


def layout_click_works(win, on_top):
    """Clicks the layout button and, once the tabs move, clicks it again to put them back.

    Returns how many seconds the tabs took to move, or None if they didn't within 5 s.
    """
    def strip():
        # The sidebar's place: the bar colour with the tabs on the side, the page with them on top.
        return float(np.mean(near(crop(desk.image(), win[0] + 8, win[1] + 300, 180, 200), BAR)))

    first, then = (T, V) if on_top else (V, T)
    before = strip()
    click_on(first["layout"], win, right=True)
    start = time.time()
    while time.time() - start < 5:
        if abs(strip() - before) > 0.5:
            took = time.time() - start
            time.sleep(0.5)
            click_on(then["layout"], win, right=True)
            time.sleep(1)
            return took
        time.sleep(0.1)
    return None


def full_screen(name, enter, home, first_control, on_top=False):
    enter()
    time.sleep(ANIMATION)
    win = window()
    shot("fullscreen-" + name)
    img = desk.image()
    entered = win is not None and win[2:] == SCREEN
    check(f"{name} enters full screen", entered, f"window {win}")
    if not entered:
        if win != home:
            set_window(home)
        return
    check(f"{name}: window buttons hide", lights(img, win) is None)
    moved = near(crop(img, 8, 6, 24, 24), first_control).sum()
    check(f"{name}: controls move into the buttons' space", moved > 10, f"{moved} pixels of the first control at the far left")
    clicked = leave_full_screen(name)
    win = window()
    img = desk.image()
    shot("fullscreen-exit-" + name)
    # macOS puts the window back where it last placed it itself, which can be the zoomed
    # frame rather than where these checks moved it, so any window frame counts.
    check(f"{name}: the green button in the shown title bar brings the window back",
          clicked and win is not None and win[2:] != SCREEN and lights(img, win) is not None, f"window {win}")
    if win is not None and win[2:] != SCREEN:
        # Coming back to a frame other than the one it left from has left the shell deaf to
        # clicks, or slow to take them.
        took = layout_click_works(win, on_top)
        check(f"{name}: after leaving, the shell takes a click within 1 s", took is not None and took <= 1,
              f"the tabs moved {took:.1f} s after the click" if took is not None
              else f"the layout button did nothing in 5 s, window {win}")
        if took is None:
            # Start the app again from a fresh profile, so the checks after this still mean
            # something: a click that lands even later would move the tabs for the next launch.
            quit_app()
            fresh_profile()
            launch()
            time.sleep(1.5)
            if on_top:
                click_on(V["layout"], right=True)
                time.sleep(1)
    if window() is not None and window()[2:] == SCREEN:
        # Leave without the green button, so the checks after this still mean something.
        guest("/usr/bin/osascript", "-e",
              f'tell application "System Events" to tell (first process whose bundle identifier is "{BUNDLE_ID}") '
              'to set value of attribute "AXFullScreen" of window 1 to false')
        time.sleep(ANIMATION)
    if window() != home:
        set_window(home)


def missing():
    """What the checks still need before they can run, or None."""
    if not os.path.exists(TART):
        return "Tart and the VM aren't set up: run tools/vm/setup.sh once"
    if subprocess.run(["pgrep", "-f", f"tart run .* {VM}$"], capture_output=True).returncode != 0:
        return ("the VM isn't running: run tools/vm/start.sh. macOS only starts it after someone has logged in "
                "at this Mac's desktop since the last boot")
    if not guest("/bin/ls", "-d", APP):
        return "Project B isn't installed in the VM: run tools/vm/install-dmg.sh <path or URL of a DMG>"
    return None


def until(get, ok, limit=PAGE_LOAD + 5):
    """get() once ok() holds of it, or as it is after the limit. Checks of whether something
    works wait for their result this way, so a slow step fails only its own "within" check:
    only the checks named "within" time things.
    Waiting also keeps a late input from landing on the step after its own."""
    end = time.time() + limit
    now = get()
    while not ok(now) and time.time() < end:
        time.sleep(0.2)
        now = get()
    return now


def windows():
    """Every window of the app, as (x, y, w, h), in the window server's order, front first."""
    found = json.loads(guest("/usr/bin/osascript", "-l", "JavaScript", "-e", WINDOWS) or "[]")
    return [(w["X"], w["Y"], w["Width"], w["Height"]) for w in found]


def titles():
    """The windows' titles, front first, as System Events reads them: each is its shown tab's."""
    names = guest("/usr/bin/osascript", "-e",
                  f'tell application "System Events" to tell (first process whose bundle identifier is "{BUNDLE_ID}") '
                  "to get name of every window")
    return [n.strip() for n in names.split(",")] if names else []


def window_menu():
    """The items of the app's Window menu, by title."""
    names = guest("/usr/bin/osascript", "-e",
                  f'tell application "System Events" to tell (first process whose bundle identifier is "{BUNDLE_ID}") '
                  'to get name of every menu item of menu "Window" of menu bar 1')
    return [n.strip() for n in names.split(",")] if names else []


def go_to(url):
    """Cmd+L in the window in front, then the address, which a new tab, as a window starts on,
    loads in place."""
    pages_alive()
    desk.key("cmd+l")
    time.sleep(0.4)
    desk.type(url)
    desk.key("return")


def new_tab(url):
    """New Tab the user's way on Standard: Cmd+T goes to a new tab with the command box,
    focused, and url typed there with Enter loads in it."""
    pages_alive()
    desk.key("cmd+t")
    time.sleep(0.4)
    desk.type(url)
    desk.key("return")


def shell_drawn():
    """Whether the app's own window shows the shell: the bar's colour, and dark text and icons
    past the window buttons, which macOS draws. The bar's colour alone is a blank window's too."""
    win = window()
    if win is None:
        return False
    box = crop(desk.image(), win[0] + 90, win[1], win[2] - 90, win[3])
    return float(np.mean(near(box, BAR, 8))) > 0.3 and int((box.max(axis=2) < 120).sum()) > 300 * desk.scale ** 2


def window_checks():
    """Several windows, with the real keyboard and mouse: Cmd+N, keys and commands going to the
    window clicked, a second start's URL and a link macOS opens with the app in the window used
    last, the Window menu's list and
    Cmd+`, Cmd+W on a window's last tab closing it, and the app quitting with its last window. Which window shows what is read from
    the windows' titles, each its shown tab's."""
    guest("/usr/bin/killall", "project_b")
    fresh_profile()
    time.sleep(1)
    launch()
    drawn = until(shell_drawn, bool, 30)
    shot("started")
    check("the app draws its shell in its window", drawn)
    time.sleep(1.5)
    first = window_or_stop("the app starts with one window")
    desk.key("cmd+n")
    both = until(windows, lambda w: len(w) == 2)
    check("Cmd+N makes a second window", len(both) == 2, str(both))
    if len(both) != 2:
        return
    second = next(w for w in both if w != first)
    check("the second window opens a little down and right of the first, the same size",
          0 < second[0] - first[0] <= 60 and 0 < second[1] - first[1] <= 60 and second[2:] == first[2:],
          f"first {first}, second {second}")
    # Where each window shows whichever is in front: the left edge of the first, which the
    # second never covers, and the right edge of the second, which the first never does.
    step = second[0] - first[0]
    in_first = (first[0] + step / 2, first[1] + first[3] / 2)
    in_second = (second[0] + second[2] - step / 2, second[1] + second[3] / 2)

    desk.click(*in_first)
    time.sleep(0.4)
    go_to(ALPHA)
    until(titles, lambda t: "Alpha" in t)
    desk.click(*in_second)
    time.sleep(0.4)
    go_to(BRAVO)
    now = until(titles, lambda t: sorted(t) == ["Alpha", "Bravo"])
    check("Cmd+L and typing go to the window clicked", sorted(now) == ["Alpha", "Bravo"], str(now))
    shot("two-windows")

    desk.click(*in_first)
    until(titles, lambda t: t[:1] == ["Alpha"])
    guest("/usr/bin/open", "-n", APP, "--args", CHARLIE)
    now = until(titles, lambda t: sorted(t) == ["Bravo", "Charlie"], 15)
    check("a second start's URL opens in a new tab in the window used last, in front", now[:1] == ["Charlie"] and
          sorted(now) == ["Bravo", "Charlie"], str(now))
    shot("handed-over")

    # A link macOS opens with the app, as its default browser does: macOS hands it to the
    # running copy, not a second start (Info.plist's URL types), which opens it the same way.
    # Its tab closes again, so what follows finds the windows as they were.
    guest("/usr/bin/open", "-a", APP, ALPHA)
    now = until(titles, lambda t: t[:1] == ["Alpha"], 15)
    check("a link macOS opens with the app opens in a new tab in the window used last", now[:1] == ["Alpha"], str(now))
    desk.key("cmd+w")
    until(titles, lambda t: t[:1] == ["Charlie"])

    # What macOS gives an app with several windows: the Window menu's list, and Cmd+`.
    menu = window_menu()
    check("the Window menu lists both windows", "Charlie" in menu and "Bravo" in menu, str(menu))
    desk.key("cmd+`")
    now = until(titles, lambda t: t[:1] == ["Bravo"])
    check("Cmd+` brings the other window to the front", now[:1] == ["Bravo"], str(now))

    # Cmd+W on a window's last tab closes the window.
    desk.click(*in_second)
    until(titles, lambda t: t[:1] == ["Bravo"])
    desk.key("cmd+w")
    now = until(windows, lambda w: len(w) == 1)
    check("Cmd+W on a window's last tab closes the window", len(now) == 1 and until(titles, lambda t: t == ["Charlie"]) == ["Charlie"],
          f"{now} {titles()}")
    desk.key("cmd+shift+w")
    gone = until(lambda: guest("/usr/bin/pgrep", "-x", "project_b"), lambda p: p == "", 10) == ""
    check("closing the last window quits", gone)
    if not gone:
        guest("/usr/bin/killall", "project_b")


DRAG_RED = (229, 62, 62)  # drag-image.html's box.


def drag_image_checks():
    """A page that hides its drag image with an empty one keeps the app running when its box
    is dragged with the real mouse. Up to 0.2.59 the app aborted: content fell back to a
    default icon, and ours was empty."""
    guest("/usr/bin/killall", "project_b")
    fresh_profile()
    time.sleep(1)
    launch()
    time.sleep(1.5)
    window_or_stop("the app starts for the drag check")
    go_to(DRAG_IMAGE)
    until(titles, lambda t: t[:1] == ["Drag"])
    box = until(lambda: np.argwhere(near(desk.image(), DRAG_RED, 12)), lambda found: len(found) > 1000)
    if box is None or len(box) <= 1000:
        check("the drag check's box shows", False, "no red box on screen")
        return
    y, x = box.mean(axis=0) / desk.scale
    drag(int(x), int(y), int(x) + 150, int(y) + 120)
    time.sleep(2)
    shot("drag-image")
    alive = guest("/usr/bin/pgrep", "-x", "project_b") != "" and window() is not None
    check("dragging a box whose page hides the drag image with an empty one leaves the app running", alive,
          "" if alive else "the app is gone")
    if not alive:
        return
    quit_app()


PULLED = "/Users/admin/Desktop/pb-pulled.png"  # The file page_drag_checks drags from the desktop.
PULLED_RGB = (214, 0, 170)


def pull(*points, cancel=False):
    """A drag as a hand makes it, through points on the screen: macOS starts one only after a
    few points of movement with the button held, and a page hears of it as it moves. cancel
    presses Esc before the button is let go."""
    desk.move(*map(int, points[0]), 0.3)
    desk.press()
    time.sleep(0.4)
    for (x1, y1), (x2, y2) in zip(points, points[1:]):
        for i in range(1, 26):
            desk.move(int(x1 + (x2 - x1) * i / 25), int(y1 + (y2 - y1) * i / 25), 0.03)
        time.sleep(0.4)
    if cancel:
        desk.key("escape")
        time.sleep(0.5)
    desk.release()
    time.sleep(0.8)


def write_pulled():
    """Puts the file to drag on the guest's desktop, a plain picture whose icon is easy to find
    by its colour, and returns its size."""
    raw = b"".join(b"\0" + bytes(PULLED_RGB) * 256 for _ in range(256))
    chunk = lambda k, d: struct.pack(">I", len(d)) + k + d + struct.pack(">I", zlib.crc32(k + d))
    png = (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 256, 256, 8, 2, 0, 0, 0))
           + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))
    guest("/bin/sh", "-c", f"echo {base64.b64encode(png).decode()} | /usr/bin/base64 -d > {PULLED}")
    return len(png)


def pulled_icons():
    """The middles, in points, of the patches of that file's colour on the screen, its icon's and
    any copy's, once there is one."""
    def patches():
        cell = int(8 * desk.scale)
        img = near(desk.image(), PULLED_RGB, 12)
        h, w = (n // cell * cell for n in img.shape)
        counts = img[:h, :w].reshape(h // cell, cell, w // cell, cell).sum(axis=(1, 3))
        left = {(int(y), int(x)) for y, x in np.argwhere(counts > cell)}
        found = []
        while left:
            patch = [left.pop()]
            for y, x in patch:  # It grows as its neighbours are found.
                beside = {(y + a, x + b) for a in (-1, 0, 1) for b in (-1, 0, 1)} & left
                left -= beside
                patch += beside
            weights = [int(counts[at]) for at in patch]
            if sum(weights) > 200:
                y, x = np.average(patch, axis=0, weights=weights)
                found.append(((x + 0.5) * 8, (y + 0.5) * 8))
        return found
    return until(patches, bool, 20)


def desktop_clear(shell):
    """No window of Finder's on the screen, and the app in front. As TextEdit ends macOS puts the
    next app in front, and Finder's comes with its windows: one that opens at each start lay over
    the page's boxes and took the file (docs/fragility.md)."""
    until(lambda: guest("/usr/bin/pgrep", "-x", "TextEdit"), lambda pid: not pid, 15)
    front = lambda which: guest("/usr/bin/osascript", "-e", f'tell application "System Events" to set frontmost of ({which}) to true')
    theirs = lambda: [w[2:] for w in desk.target.windows() if w[0] == "Finder"]
    front('first process whose name is "Finder"')
    time.sleep(0.5)
    if theirs():
        desk.key("cmd+alt+w")  # Close All.
    left = until(theirs, lambda ws: not ws, 10)
    front(f'first process whose bundle identifier is "{BUNDLE_ID}"')
    ours = lambda first: first[:1] in (["Project B"], ["project_b"])
    first = until(lambda: [w[0] for w in desk.target.windows()], ours, 10)
    check(f"{shell}: before a file is dragged no Finder window is open, and the app is in front", not left and ours(first),
          f"Finder's windows {left}, front to back {first}")


def file_at(shell, drag):
    """Where the file's icon is, found anew before each drag, with a shot; None if it doesn't
    show, or a second does, which fails a check: a copy was let go somewhere it shows."""
    icons = pulled_icons()
    name = f"page-drags-{shell}-file-{drag}"
    shot(name)
    if len(icons) != 1:
        check(f"{shell}: the file's icon shows once, before file drag {drag}", False, f"by its colour at {icons}, see {name}")
        return None
    return icons[0]


NOTE = (860, 500)  # Where open_note puts the note, beside the page's boxes.


def open_note(word):
    """TextEdit with one word in it, in front of the app's window, clear of the page's boxes."""
    guest("/bin/sh", "-c", f"printf '%s' '{word}' > /tmp/pb-note.txt")
    guest("/usr/bin/open", "-a", "TextEdit", "/tmp/pb-note.txt")
    tell = lambda what: guest("/usr/bin/osascript", "-e", f'tell application "System Events" to {what}')
    count = lambda: int(tell('get count of windows of process "TextEdit"') or 0)
    until(count, bool, 15)
    time.sleep(2)
    # An empty document may open as well, and lies over the page until it is moved.
    for i in range(1, count() + 1):
        tell(f'tell process "TextEdit" to set position of window {i} to {{{NOTE[0]}, {NOTE[1]}}}')
        tell(f'tell process "TextEdit" to set size of window {i} to {{420, 260}}')
    tell('tell process "TextEdit" to perform action "AXRaise" of (first window whose name contains "pb-note")')
    time.sleep(0.5)


def page_drag_checks(shell="pbshell"):
    """What a person drags onto a page arrives there, and nowhere else: within the page, and a
    file from the desktop. Up to 0.3.18 the shell's view took every drag on a Mac."""
    size = write_pulled()
    try:
        ask, js = on_shell(shell)
        win = window_or_stop(f"{shell} starts for the drag checks")
        # Two tabs of the same page: the one behind must hear nothing.
        behind, front = (ask("opentab", "", f"http://127.0.0.1:{PORT}/drops.html") for _ in range(2))
        page = lambda expr, tab=front: json.loads(ask("evaltab", tab, expr) or "null")
        shown = until(lambda: json.loads(ask("visible")), lambda v: [str(t["tab"]) for t in v] == [front])
        until(lambda: page("document.readyState==='complete'&&!!window.heard"), bool)
        frame = shown[0]["frame"]

        def at(name):
            x, y = middle(page(f"{RECT}({name})"))
            return win[0] + frame[0] + min(x, 120), win[1] + frame[1] + y

        def dropped(name, want, *points, cancel=False):
            page("(heard.length=got.length=0)")
            pull(*points, cancel=cancel)
            got = until(lambda: page("got"), bool, 3)
            heard = page("heard")
            check(f"{shell}: {name}", got == want and "early" not in heard, f"the page got {got} and heard {heard}")

        dropped("a card dragged within a page lands", ["a card"], at("card"), at("zone"))
        side = (win[0] + frame[0] / 2, win[1] + win[3] * 0.7)
        if frame[0] > 100:  # The shells with a sidebar.
            dropped("a card taken over our own controls and back lands once", ["a card"], at("card"), side, at("zone"))
            dropped("a card let go over our own controls lands nowhere", [], at("card"), side)
        if shell == "pbshell":  # Its tabs moved by the system's drag once, with their number as text.
            row = lambda t: js(f"{RECT}(document.querySelector('[role=tab][data-tab=\"{t}\"]'))")
            on = lambda t: (win[0] + middle(row(t))[0], win[1] + middle(row(t))[1])
            order = lambda: js("[...document.querySelectorAll('[role=tab]')].map(e=>e.dataset.tab)")
            for place in ("field", "zone"):  # The zone takes whatever is dropped, and notes it.
                dropped(f"a tab let go over a page's {place} isn't dropped there", [], on(front), at(place))
                check(f"{shell}: and the page heard nothing of the tab, over its {place}", page("heard") == [], f"it heard {page('heard')}")
            x, y = on(behind)
            pull(on(front), (x, y - row(behind)[3] / 3))  # A row's top quarter is the place before it.
            now = until(order, lambda o: o.index(front) < o.index(behind), 5)
            check(f"{shell}: a tab dragged onto another moves before it", now.index(front) < now.index(behind), f"the order is {now}")
            # A page can give a drag any text, the number of a tab of ours too.
            page(f"(card.ondragstart=(e)=>e.dataTransfer.setData('text/plain','{behind}'),1)")
            dropped("a page's drag that names a tab of ours moves none", [], at("card"), (on(front)[0], on(front)[1] - row(front)[3] / 3))
            check(f"{shell}: and the tabs stay in their order", order() == now, f"the order is {order()}")
            page("(card.ondragstart=(e)=>e.dataTransfer.setData('text/plain','a card'),1)")
        x, y = at("word")
        desk.dbl(int(x), int(y))
        dropped("a word dragged into a field is put there", ["Gingerbread"], (x, y), at("field"))

        page("(field.value='',window.mouse=[],['mousedown','mouseup','click'].forEach((t)=>document.addEventListener(t,()=>mouse.push(t))),"
             "document.addEventListener('mousemove',(e)=>window.held=e.buttons),1)")
        x, y = at("word")
        desk.dbl(int(x), int(y))
        # This and the click after it pass on 0.3.17 too, whose pages heard no drag: they guard
        # PBDropView, which stands before the page, and prove nothing of the fault it mended.
        dropped("a word whose drag Esc ends, let go over a field, isn't put there", [], (x, y), at("field"), cancel=True)
        page("(mouse.length=0,1)")
        x, y = at("zone")
        desk.click(int(x), int(y))
        mouse = until(lambda: page("mouse"), lambda m: "click" in m, 3)
        check(f"{shell}: and the next click presses, lets go and clicks, with no button held before it",
              mouse == ["mousedown", "mouseup", "click"] and page("held") == 0, f"{mouse}, buttons held {page('held')}")

        if shell == "pbshell":  # Once is enough for another app.
            open_note("Cinnamon")
            desk.dbl(NOTE[0] + 25, NOTE[1] + 40)
            time.sleep(0.5)
            shot("page-drags-note")
            dropped("a word from another app is put in a field", ["Cinnamon"], (NOTE[0] + 25, NOTE[1] + 40), at("field"))
            guest("/usr/bin/pkill", "-9", "-x", "TextEdit")

        desktop_clear(shell)
        if not (icon := file_at(shell, 1)):
            return
        dropped("a file from the desktop lands on a page's drop area", [f"pb-pulled.png {size}"], icon, at("zone"))
        if not (icon := file_at(shell, 2)):
            return
        dropped("a file from the desktop fills an upload box", ["pb-pulled.png"], icon, at("box"))
        if not (icon := file_at(shell, 3)):
            return
        tabs = lambda: js("document.querySelectorAll('[role=tab]').length")
        before = tabs()
        dropped("a file let go over our own controls opens nothing", [], icon, side if frame[0] > 100 else (win[0] + win[2] / 2, win[1] + 10))
        after = tabs()
        check(f"{shell}: and no tab opens for it", before == after, f"{before} tabs, then {after}")
        # As in Chrome: where a page takes no files, the file opens beside it, in a new tab.
        if not (icon := file_at(shell, 4)):
            return
        pull(icon, at("link"))
        shown = until(lambda: json.loads(ask("visible")), lambda v: v and str(v[0]["tab"]) != front, 5)
        opened = page("location.href", str(shown[0]["tab"]))
        check(f"{shell}: a file let go where the page takes none opens in a tab of its own",
              opened == f"file://{PULLED}" and page("location.pathname") == "/drops.html" and tabs() == after + 1,
              f"{opened}, {tabs()} tabs")
        if shell == "pbshell":
            one = len(windows())
            pull(on(front), (win[0] / 2, win[1] + win[3] / 2))
            two = until(lambda: len(windows()), lambda n: n == one + 1, 5)
            check(f"{shell}: a tab let go outside the window gets a window of its own", two == one + 1, f"{one} windows, then {two}")
        heard = page("heard", behind)
        check(f"{shell}: the tab behind heard nothing of it all", heard == [], f"it heard {heard}")
        shot(f"page-drags-{shell}")
        quit_app()
    finally:
        guest("/bin/rm", "-f", PULLED)


def pane_drag_checks(shell="tmshell"):
    """A file let go over one of two pages side by side lands on that one alone, whichever is
    the active one: the terminal shell's panes, or a split of Standard's or Curve's (docs/split-view.md)."""
    size = write_pulled()
    try:
        ask, js = on_shell(shell)
        win = window_or_stop(f"{shell} starts for the drags onto panes")
        url = f"http://127.0.0.1:{PORT}/drops.html"
        if shell == "tmshell":
            go_to(url)
            until(titles, lambda t: t == ["Drops"])
            split = js(f"{RECT}(document.querySelector('[aria-label=\"Split right\"]'))")
            desk.click(win[0] + middle(split)[0], win[1] + middle(split)[1])
            until(lambda: js("document.querySelectorAll('.pane:has(.page)').length"), lambda n: n == 2, 10)
            go_to(url)
        else:
            one, two = (ask("opentab", "", url) for _ in range(2))
            asked = json.dumps(json.dumps({"t": "splitTab", "id": int(two), "with": int(one), "side": "right"}))
            js(f"(chrome.send('shell',[{asked}]),1)")
            until(lambda: json.loads(ask("visible")), lambda v: {str(t["tab"]) for t in v} == {one, two}, 10)
        page = lambda tab, expr: json.loads(ask("evaltab", tab, expr) or "null")
        frames = {str(v["tab"]): v["frame"] for v in json.loads(ask("visible"))}
        for tab in frames:
            until(lambda: page(tab, "document.readyState==='complete'&&!!window.heard"), bool)
        active = str(js("document.querySelector('[role=tab][aria-selected=true]').dataset.tab"))
        icon = file_at(shell, 1)
        if len(frames) != 2 or active not in frames or not icon:
            check(f"{shell}: two panes and the file show", False, f"panes {list(frames)}, active {active}, the icon at {icon}")
            return
        other = next(tab for tab in frames if tab != active)
        for name, tab, rest in (("the pane that isn't active", other, active), ("the active pane", active, other)):
            for each in frames:
                page(each, "(heard.length=got.length=0)")
            x, y = middle(page(tab, f"{RECT}(zone)"))
            pull(icon, (win[0] + frames[tab][0] + min(x, 120), win[1] + frames[tab][1] + y))
            got = until(lambda: page(tab, "got"), bool, 3)
            check(f"{shell}: a file let go over {name} lands there, and not on the other",
                  got == [f"pb-pulled.png {size}"] and page(rest, "got") == [], f"it got {got}, the other {page(rest, 'got')}")
        shot(f"page-drags-panes-{shell}")
        quit_app()
    finally:
        guest("/bin/rm", "-f", PULLED)


MOVED = "/tmp/pb-move"  # In the guest: the driver's pipe and output, and a profile, for move_checks.
ALPHA_RGB = (43, 108, 176)  # alpha.html's colour.


def move_checks():
    """A tab moved to the other window arrives there still showing its page. The move is
    Go's, asked for through the driver's own DevTools command, ProjectB.moveTab. Alpha's is
    typed in the address field of the new tab the app starts on, and Bravo's in the command
    box of the new tab Cmd+T opens."""
    guest("/usr/bin/killall", "project_b")
    ask = driven(MOVED, f"{MOVED}/profile")
    window_or_stop("the app starts with one window")
    go_to(ALPHA)
    until(titles, lambda t: t == ["Alpha"])
    alpha = json.loads(ask("projectb", "getTabs", "{}"))["result"]["active"]
    new_tab(BRAVO)
    until(titles, lambda t: t == ["Bravo"])
    desk.key("cmd+n")
    until(windows, lambda w: len(w) == 2)
    shot("move-before")
    ask("projectb", "moveTab", json.dumps({"tab": alpha, "window": 2, "index": 0}))
    now = until(titles, lambda t: sorted(t) == ["Alpha", "Bravo"])
    front = windows()[0]
    middle_of_page = crop(desk.image(), front[0] + front[2] / 2, front[1] + front[3] / 2, 40, 40)
    shot("move-after")
    check("a tab moved to the other window arrives there showing its page",
          now[:1] == ["Alpha"] and float(np.mean(near(middle_of_page, ALPHA_RGB))) > 0.9, str(now))
    desk.key("cmd+q")
    until(lambda: guest("/usr/bin/pgrep", "-x", "project_b"), lambda p: p == "", 10)


STATE = "/tmp/pb-state"  # In the guest: the driver's pipe and output, and a profile, for state_checks.


def state_checks():
    """A window's frame and state on a real screen, as Go asks for and reads them through
    the driver's own DevTools commands: bounds set and read back, and Cmd+M minimising it,
    which its tab is told as hidden."""
    guest("/usr/bin/killall", "project_b")
    ask = driven(STATE, f"{STATE}/profile")
    window_or_stop("the app starts with one window")
    # The driver opens the one Cmd+M hides, beside the window's new tab.
    tab = ask("opentab", "", ALPHA)
    windows_of_go = lambda: json.loads(ask("projectb", "getWindows", "{}"))["result"]["windows"]
    ask("projectb", "setWindowBounds", json.dumps({"window": 1, "bounds": {"x": 200, "y": 150, "w": 900, "h": 600}}))
    now = until(windows, lambda w: w == [(200, 150, 900, 600)])
    check("a window's frame goes on screen where Go asks", now == [(200, 150, 900, 600)], str(now))
    seen = until(windows_of_go, lambda w: w[0]["bounds"] == {"x": 200, "y": 150, "w": 900, "h": 600})
    check("and Go reads back where it is", seen[0]["bounds"] == {"x": 200, "y": 150, "w": 900, "h": 600}, str(seen))
    desk.key("cmd+m")
    seen = until(windows_of_go, lambda w: w[0]["state"] == "minimised")
    hidden = until(lambda: json.loads(ask("evaltab", tab, "document.visibilityState")), lambda v: v == "hidden")
    check("Cmd+M minimises the window, Go reads it so, and its tab is told it is hidden",
          seen[0]["state"] == "minimised" and hidden == "hidden", f"{seen} {hidden}")
    guest("/usr/bin/killall", "project_b")


WORK = (91, 127, 214)  # The Work template's frame colour, #5b7fd6.

# The Dock's items for the running copies of the app, each as (x, y, w, h). Its recent
# apps keep items for copies that quit. Each is asked by its place in the Dock: asked by
# name, items of the same name all answer as the first.
DOCK = """
const list = Application("System Events").processes["Dock"].lists[0];
const out = [];
for (let k = 0; k < list.uiElements.length; k++) {
  const item = list.uiElements.at(k);
  if (item.name() === "Project B" && item.attributes.byName("AXIsApplicationRunning").value()) {
    out.push([...item.position(), ...item.size()]);
  }
}
JSON.stringify(out);
"""


def dock_icons():
    return json.loads(guest("/usr/bin/osascript", "-l", "JavaScript", "-e", DOCK) or "[]")


def in_front(script):
    """Asks System Events about the app in front, which is the copy whose window is."""
    return guest("/usr/bin/osascript", "-e",
                 f"tell application \"System Events\" to tell (first process whose frontmost is true) to {script}")


def open_menu(title):
    """Clicks a menu's title in the menu bar, as a person does, and leaves it open."""
    x, y, w, h = map(float, in_front(f'get {{position, size}} of menu bar item "{title}" of menu bar 1').split(","))
    desk.click(x + w / 2, y + h / 2)
    time.sleep(0.6)


def menu_items(title):
    """The items an open menu shows, by title, and the one with a tick."""
    menu = f'menu "{title}" of menu bar item "{title}" of menu bar 1'
    names = [n.strip() for n in in_front(f"get name of every menu item of {menu}").split(",")]
    marks = [m.strip() for m in in_front(f'get value of attribute "AXMenuItemMarkChar" of every menu item of {menu}').split(",")]
    ticked = [n for n, m in zip(names, marks) if m not in ("", "missing value")]
    return [n for n in names if n != "missing value"], ticked


def profile_checks():
    """Two profiles on a real screen: the Profiles menu's list as it opens, with a tick on the
    copy's own, and each profile's copy its own app in the Dock, with a dot in its profile's
    colour. Work is listed the way New Profile lists one, and opened the way the menu does,
    as a copy of its own."""
    guest("/usr/bin/killall", "project_b")
    fresh_profile()
    time.sleep(1)
    launch()
    time.sleep(1.5)
    window_or_stop("the app starts on its first profile")
    open_menu("Profiles")
    items, ticked = menu_items("Profiles")
    shot("p3-profiles-menu")
    check("the Profiles menu lists the profiles, with a tick on this one, then Profiles…",
          items == ["Personal", "Profiles…"] and ticked == ["Personal"], f"{items} {ticked}")
    desk.key("escape")

    root = "/Users/admin/.project-b"
    listed = json.loads(guest("/bin/cat", f"{root}/profiles.json"))
    listed["profiles"].append({"id": "work", "name": "Work", "color": "#5b7fd6", "template": "Work"})
    guest("/bin/sh", "-c", f"mkdir -p {root}/work && printf '%s' \"$1\" > {root}/profiles.json && "
          f"printf '%s' '{{\"frameColor\":\"#5b7fd6\",\"tabLayout\":\"horizontal\"}}' > {root}/work/prefs.json",
          "sh", json.dumps(listed))
    guest("/usr/bin/open", "-n", APP, "--args", f"--root={root}", "--profile=work")
    two = until(lambda: guest("/usr/bin/pgrep", "-x", "project_b").split(), lambda p: len(p) == 2, 20)
    until(windows, lambda w: len(w) == 2)
    time.sleep(2)
    icons = dock_icons()
    shot("p3-dock")
    img = desk.image()
    corner = lambda x, y, w, h: crop(img, x + w / 2, y + h / 2, w / 2, h / 2)
    dots = [float(np.mean(near(corner(*i), WORK, 6))) for i in icons]
    check("two profiles run at once, each its own app in the Dock", len(two) == 2 and len(icons) == 2, f"{two} {icons}")
    check("Work's Dock icon has a dot in its colour, and Personal's, with none picked, has none",
          len(dots) == 2 and sorted(d > 0.02 for d in dots) == [False, True], str(dots))
    open_menu("Profiles")
    items, ticked = menu_items("Profiles")
    shot("p3-profiles-menu-work")
    check("in Work's copy, the Profiles menu lists both, with the tick on Work",
          items == ["Personal", "Work", "Profiles…"] and ticked == ["Work"], f"{items} {ticked}")
    desk.key("escape")
    guest("/usr/bin/killall", "project_b")


WORK_DOT = (194, 65, 12)  # The colour workspace_checks gives Work.
WORK_ID, SHOPPING_ID = "0a1b2c3d", "4e5f6a7b"  # The workspaces the workspace checks list.


def new_tab_in(workspace):
    """Tab, New Tab in Workspace, then a workspace by name, by real clicks. Returns the names
    the submenu listed."""
    open_menu("Tab")
    item = 'menu item "New Tab in Workspace" of menu "Tab" of menu bar item "Tab" of menu bar 1'
    x, y, w, h = map(float, in_front(f"get {{position, size}} of {item}").split(","))
    desk.click(x + w / 2, y + h / 2)
    time.sleep(0.6)
    names = [n.strip() for n in in_front(f'get name of every menu item of menu "New Tab in Workspace" of {item}').split(",")]
    x, y, w, h = map(float, in_front(f'get {{position, size}} of menu item "{workspace}" of menu "New Tab in Workspace" of {item}').split(","))
    desk.click(x + w / 2, y + h / 2)
    time.sleep(1)
    return [n for n in names if n != "missing value"]


def workspace_checks():
    """Workspaces on a real screen. A fresh profile has only Main and its tabs show no dot.
    A list in the old format, without Main, gets Main at the top, and Tab, New Tab in
    Workspace lists all three, read as the menu opens. With three, the first tab shows Main's
    dot, and a tab opened in Work shows Work's, with the tabs on the side and on top."""
    guest("/usr/bin/killall", "project_b")
    fresh_profile()
    launch()
    time.sleep(1.5)
    win = window_or_stop("the app starts on its first profile")
    # The app starts on a new tab: the page the checks look at is typed in its address field.
    go_to(ALPHA)
    until(titles, lambda t: t == ["Alpha"])
    # Main's dot is the frame's own teal now: the sidebar's crop starts past the frame band,
    # which is that colour too, and matches within 8, as the toolbar's icons (ICON) are about
    # 20 from it.
    dot = near(crop(desk.image(), win[0] + 12, win[1] + 40, 208, 200), MAIN_DOT, 8).sum()
    check("a fresh profile's tab shows no workspace dot", dot <= 4, f"{dot} pixels of Main's colour")
    guest("/usr/bin/killall", "project_b")
    until(lambda: guest("/usr/bin/pgrep", "-x", "project_b"), lambda p: p == "", 10)
    listed = {"workspaces": [{"id": WORK_ID, "name": "Work", "color": "#c2410c"}, {"id": SHOPPING_ID, "name": "Shopping", "color": "#7c3aed"}]}
    guest("/bin/sh", "-c", f"printf '%s' \"$1\" > {PROFILE}/workspaces.json", "sh", json.dumps(listed))
    launch()
    time.sleep(1.5)
    win = window_or_stop("the app starts on its first profile")
    go_to(ALPHA)
    until(titles, lambda t: t == ["Alpha"])
    sidebar = crop(desk.image(), win[0] + 12, win[1] + 40, 208, 200)
    check("with three workspaces, the first tab shows Main's dot", near(sidebar, MAIN_DOT, 8).sum() > 4)
    names = new_tab_in("Work")
    shot("p4-dots-side")
    check("Tab, New Tab in Workspace lists Main and the profile's workspaces", names == ["Main", "Work", "Shopping"], str(names))
    sidebar = crop(desk.image(), win[0], win[1] + 40, 220, 200)
    check("a tab opened in Work shows Work's dot, with the tabs on the side", near(sidebar, WORK_DOT, 24).sum() > 4)
    open_menu("View")
    x, y, w, h = map(float, in_front('get {position, size} of menu item "Tabs on Top" of menu "View" of menu bar item "View" of menu bar 1').split(","))
    desk.click(x + w / 2, y + h / 2)
    time.sleep(1)
    shot("p4-dots-top")
    strip = crop(desk.image(), win[0], win[1], win[2], 40)
    check("and with the tabs on top", near(strip, WORK_DOT, 24).sum() > 4)
    guest("/usr/bin/killall", "project_b")


WSDEL = "/tmp/pb-wsdel"  # In the guest: the driver's pipe and output, for workspace_delete_checks.


def workspace_delete_checks():
    """Deleting a workspace in Settings, Workspaces, by real clicks: its row's menu ends with
    Delete… in red, a dialog asks first and names its open tabs, and Delete closes them while
    settings stays open. Deleting the workspace that holds all a window's tabs keeps the
    window with its settings tab. With one workspace left, Delete… can't be chosen. The driver
    only finds the controls; that storage is erased is checked in tools/drive_first_app.py."""
    guest("/usr/bin/killall", "project_b")
    profile = f"{WSDEL}-profile"  # Beside WSDEL, which driven() empties.
    fresh_profile(profile, profile)
    listed = {"version": 2, "workspaces": [{"id": "", "name": "Main", "color": "#3470d0"},
                                           {"id": WORK_ID, "name": "Work", "color": "#c2410c"},
                                           {"id": SHOPPING_ID, "name": "Shopping", "color": "#7c3aed"}]}
    guest("/bin/sh", "-c", f"printf '%s' \"$1\" > {profile}/workspaces.json", "sh", json.dumps(listed))
    ask = driven(WSDEL, profile, [f"--user-data-dir={profile}"])
    js = lambda expr: json.loads(ask("eval", expr) or "null")

    def settings(expr):
        answer = ask("evalsettings", expr)
        return None if answer.startswith("ERR") else json.loads(answer or "null")

    win = window_or_stop("the app starts with its driver")
    tabs = lambda: js("document.querySelectorAll('[role=tab]').length")
    # Main's loads in the new tab the window starts on.
    go_to(ALPHA)
    until(titles, lambda t: t == ["Alpha"])
    until(tabs, lambda n: n == 1)
    new_tab_in("Work")
    new_tab_in("Work")
    check("two tabs opened in Work, beside Main's", until(tabs, lambda n: n == 3) == 3, str(tabs()))

    # Settings is a tab: its page's points start where the window's page view does.
    def click(finder):
        r = until(lambda: settings(f"(e=>e&&{RECT}(e))({finder})"), bool, 10)
        if not r:
            check(f"settings shows {finder}", False)
            sys.exit(1)
        # Bounds report the focused tab's page, the settings tab's once it has the keyboard.
        x0, y0, w0, _ = until(lambda: json.loads(ask("bounds"))["reported"], lambda b: b[2] > 0, 10)
        desk.click(win[0] + x0 + r[0] + r[2] / 2, win[1] + y0 + r[1] + r[3] / 2)
        time.sleep(0.6)

    row = lambda ws: json.dumps(f'[data-workspace="{ws}"]')
    actions = lambda name: f"document.querySelector('[aria-label=\"Actions for {name}\"]')"
    delete_item = "[...document.querySelectorAll('[role=menuitem]')].find(b=>b.textContent.trim()==='Delete…')"
    open_settings(js, win)
    # Workspaces, in the list of sections, shows its section.
    click("(e=>(e&&e.scrollIntoView({block:'center'}),e))(document.querySelector('[data-section=\"workspaces\"]'))")
    click(actions("Work"))
    items = settings("[...document.querySelectorAll('[role=menuitem]')].map(b=>b.textContent.trim())") or []
    colour = settings(f"(e=>e&&getComputedStyle(e).color)({delete_item})") or ""
    rgb = [int(n) for n in re.findall(r"\d+", colour)[:3]]
    shot("p4-workspace-menu")
    check("a workspace's menu ends with Delete…, in red",
          items[-1:] == ["Delete…"] and len(rgb) == 3 and rgb[0] > 150 and rgb[1] < 110 and rgb[2] < 110, f"{items} {colour}")
    click(delete_item)
    asked = until(lambda: settings("(d=>d&&d.textContent.replace(/\\s+/g,' ').trim())(document.querySelector('dialog[open]'))"), bool, 10) or ""
    shot("p4-workspace-delete")
    check("Delete… asks first, naming its open tabs",
          "Delete Work?" in asked and "Its 2 open tabs close, and its cookies and site data are erased." in asked, asked)
    click("[...document.querySelectorAll('dialog[open] button')].find(b=>b.textContent.trim()==='Delete')")
    gone = until(lambda: settings(f"!document.querySelector({row(WORK_ID)})"), bool, 10)
    # Main's tab and the settings tab are left.
    check("Delete removes it and closes its tabs, with settings still open", gone and until(tabs, lambda n: n == 2) == 2, f"{gone} {tabs()}")

    click(actions("Main"))
    click(delete_item)
    click("[...document.querySelectorAll('dialog[open] button')].find(b=>b.textContent.trim()==='Delete')")
    gone = until(lambda: settings(f"!document.querySelector({row('')})"), bool, 10)
    shot("p4-workspace-last")
    check("deleting the workspace that held all of a window's web tabs keeps the window, with its settings tab",
          gone and len(windows()) == 1 and until(tabs, lambda n: n == 1) == 1, f"{gone} {windows()} {tabs()}")

    click(actions("Shopping"))
    off = settings(f"(e=>!!e&&(e.disabled||e.getAttribute('aria-disabled')==='true'))({delete_item})")
    click(delete_item)
    check("with one workspace left, Delete… can't be chosen",
          off and not settings("!!document.querySelector('dialog[open]')") and settings(f"!!document.querySelector({row(SHOPPING_ID)})"), str(off))
    guest("/usr/bin/killall", "project_b")


WEBAPPS = "/tmp/pb-webapps"  # In the guest: the driver's pipe and output, for web_app_checks.
RECIPES = f"http://127.0.0.1:{PORT}/recipes/"
GUEST_APPS = "/Users/admin/Applications"
# A press anywhere on the page sets the app's count.
RECIPES_FILES = {
    "index.html": "<!doctype html><title>Today's recipes</title><link rel=manifest href=manifest.json>"
                  "<body style='margin:0;background:#7c3aed;color:#fff;font:64px sans-serif'><p>Recipes</p>"
                  "<script>document.onclick = () => navigator.setAppBadge(3).then(() => document.title = 'Counted', e => document.title = e.name)</script>",
    "manifest.json": json.dumps({"name": "Recipes", "start_url": "./", "scope": "./", "display": "standalone", "theme_color": "#c2410c",
                                 "icons": [{"src": "icon.png", "sizes": "512x512", "type": "image/png"}]}),
}

# The count on the running Project B's Dock icon, and how many icons of it run there.
DOCK_COUNT = """
const list = Application("System Events").processes["Dock"].lists[0];
const out = [];
for (let k = 0; k < list.uiElements.length; k++) {
  const item = list.uiElements.at(k);
  if (item.name() === "Project B" && item.attributes.byName("AXIsApplicationRunning").value()) {
    let label = "";
    try { label = item.attributes.byName("AXStatusLabel").value() || ""; } catch (e) {}
    out.push(label);
  }
}
JSON.stringify(out);
"""


# What macOS's notification centre shows: each element's texts and its middle.
NOTICES = """
const out = [];
function walk(e, depth) {
  let kids = [];
  try { kids = e.uiElements(); } catch (x) {}
  for (const k of kids) {
    const get = f => { try { return String(f() || ""); } catch (x) { return ""; } };
    try {
      const p = k.position(), s = k.size();
      out.push([[get(k.name), get(k.description), get(k.value)], p[0] + s[0] / 2, p[1] + s[1] / 2]);
    } catch (x) {}
    if (depth < 14) walk(k, depth + 1);
  }
}
try { for (const w of Application("System Events").processes["NotificationCenter"].windows()) walk(w, 0); } catch (x) {}
JSON.stringify(out);
"""


def allow_notifications():
    """Answers macOS's question whether Project B may notify, if it asks now, as a person does:
    the pointer over it, Options, Allow. Returns whether it asked and Allow was clicked, which
    says nothing of what macOS took it for: notifications-allow.png shows the menu clicked, and
    the count after it is the proof. The owner allows this in the VMs (2026-12-15), for
    notifications only."""
    def at(text):
        for texts, x, y in json.loads(guest("/usr/bin/osascript", "-l", "JavaScript", "-e", NOTICES) or "[]"):
            if text in texts:
                return x, y

    asked = until(lambda: at("“Project B” Notifications"), bool, 8)
    if not asked:
        return False
    desk.move(asked[0] - 4, asked[1] - 2)
    desk.move(*asked)
    for word in ("Options", "Allow"):
        # The banner and its menu move into place: a place read on the way there is another's.
        time.sleep(1)
        where = until(lambda: at(word), bool, 5)
        shot(f"notifications-{word.lower()}")
        if not where:
            return False
        desk.click(*where)
    time.sleep(1)
    shot("notifications-after")
    return True


def click_notice(text, from_list=False):
    """Clicks the notification that has text, and returns where it was: "a banner", or, from_list
    or once the banner has gone, "Notification Center", which a click on the menu bar's clock
    opens; "" when it was in neither."""
    def at():
        for texts, x, y in json.loads(guest("/usr/bin/osascript", "-l", "JavaScript", "-e", NOTICES) or "[]"):
            if any(text in t for t in texts):
                return x, y

    def rests():
        """Where it is once it has slid into place: macOS takes a banner away after some five
        seconds, but not from under the pointer."""
        where = until(at, bool, 10)
        if where:
            desk.move(where[0] - 4, where[1] - 2)
            desk.move(*where)
            time.sleep(1)
        return where and at()

    where = until(at, bool, 30)
    if where and from_list:
        # Out of the banner's way, so that it goes by itself: closed, it would leave the list too.
        desk.move(SCREEN[0] / 2, SCREEN[1] / 2)
        until(at, lambda found: not found, 15)
    elif where:
        where = rests()
    place = "a banner"
    if from_list or not where:
        place = "Notification Center"
        # Left open by an earlier click in it, the clock's first click closes it.
        for _ in range(2):
            desk.click(SCREEN[0] - 60, 14)
            time.sleep(1)
            where = rests()
            if where:
                break
    shot(f"notice-{text.split()[0].lower()}")
    if where:
        desk.click(*where)
        time.sleep(1.5)
        # An app's notifications lie in a stack, the newest on top, which the first click opens.
        if at() and (where := rests()):
            desk.click(*where)
            place += ", on a stack"
    return place if where else ""


ALERTS = "/tmp/pb-alerts"  # In the guest: the driver's pipe and output, for alert_checks.
PUSH = "/tmp/pb-push"  # And for push_checks.
KITCHEN = f"http://127.0.0.1:{PORT}/kitchen/"
# The page is titled by what its own workspace's storage holds, so the one a click opens says
# which workspace it is in.
KITCHEN_FILES = {
    "index.html": """<!doctype html><title>Kitchen</title><h1>Kitchen</h1><script>
      document.title = (location.hash ? 'Order ' + location.hash.slice(1) : 'Kitchen') + ' in ' + (localStorage.who || 'nowhere');
      async function alertAs(who, text, order) {
        localStorage.who = who;
        await navigator.serviceWorker.register('sw.js');
        await (await navigator.serviceWorker.ready).showNotification('Kitchen', {body: text, tag: order});
        return 'shown';
      }
      async function subscribe(who, key) {
        localStorage.who = who;
        await navigator.serviceWorker.register('sw.js');
        const worker = await navigator.serviceWorker.ready;
        return JSON.stringify(await worker.pushManager.subscribe({userVisibleOnly: true, applicationServerKey: key}));
      }
      function run(job) {
        window.answer = '';
        job.then((v) => (window.answer = v), (e) => (window.answer = 'failed: ' + e));
        return 1;
      }</script>""",
    "sw.js": """oninstall = () => skipWaiting();
      onactivate = (e) => e.waitUntil(clients.claim());
      onpush = (e) => { const {text, order} = e.data.json(); e.waitUntil(registration.showNotification('Kitchen', {body: text, tag: order})); };
      onnotificationclick = (e) => { e.notification.close(); e.waitUntil(clients.openWindow('./#' + e.notification.tag)); };""",
}


def kitchen_open(where):
    """Starts the app with its driver, on a profile with the workspace Work in which the kitchen's
    site may notify, and returns the driver's ask."""
    guest("/usr/bin/killall", "project_b")
    for name, text in KITCHEN_FILES.items():
        guest("/bin/sh", "-c", f"mkdir -p {PAGES}/kitchen && printf '%s' \"$1\" > {PAGES}/kitchen/{name}", "sh", text)
    fresh_profile()
    # The first start makes the profile that --profile names.
    launch()
    time.sleep(1.5)
    window_or_stop("the app starts on its first profile")
    guest("/usr/bin/killall", "project_b")
    until(lambda: guest("/usr/bin/pgrep", "-x", "project_b"), lambda p: p == "", 10)
    for name, kept in (("sites.json", {f"http://127.0.0.1:{PORT}": {"notifications": "allow"}}),
                       ("workspaces.json", {"workspaces": [{"id": WORK_ID, "name": "Work", "color": "#c2410c"}]})):
        guest("/bin/sh", "-c", f"printf '%s' \"$1\" > {PROFILE}/{name}", "sh", json.dumps(kept))
    ask = driven(where, None, [f"--root={ROOT}", "--profile=default"])
    window_or_stop("the app starts with its driver")
    return ask


def kitchen_page(ask, workspace, job):
    """Runs job on the kitchen's page in workspace, then takes the page to another site, and
    returns what the job said."""
    tab = ask("opentab", workspace, KITCHEN)
    page = lambda expr: json.loads((got := ask("evaltab", tab, expr)) and not got.startswith("ERR") and got or "null")
    until(lambda: page("typeof alertAs"), lambda t: t == "function", 15)
    page(f"run({job})")
    said = until(lambda: page("window.answer"), bool, 60)
    page(f"location.href='http://localhost:{PORT}/alpha.html',1")
    until(lambda: page("location.hostname"), lambda h: h == "localhost", 10)
    return said


def alert_checks():
    """A site's service worker shows a notification, with the packaged app, and a real click on it
    opens the page its click handler asks for, in the site's workspace: from Main on the banner,
    and from another workspace in Notification Center's list. Then the same from the list once
    Project B has quit, which the click starts."""
    ask = kitchen_open(ALERTS)

    def alert(workspace, who, text, order):
        return kitchen_page(ask, workspace, f"alertAs({json.dumps(who)}, {json.dumps(text)}, {json.dumps(order)})")

    def leave():
        """Cmd+Q, after a click on the page: Notification Center, left open, would have the keys."""
        desk.click(SCREEN[0] / 2, SCREEN[1] / 2)
        time.sleep(1)
        return quit_app()

    # macOS asks at an app id's first notification; answered, it may have let that one go by.
    said = alert("", "Main", "The kitchen opens", "41")
    asked = allow_notifications()
    desk.dismiss_notifications()
    # Words of this run's own: Notification Center keeps an earlier run's in its list.
    now = time.strftime("%H:%M:%S")
    for workspace, who, text, order in (("", "Main", f"Soup is ready at {now}", "42"), (WORK_ID, "Work", f"Bread is ready at {now}", "43")):
        said = alert(workspace, who, text, order)
        clicked = click_notice(text, from_list=who != "Main")
        check(f"a notification from a site in {who} is there to click", bool(clicked),
              f"found in {clicked or 'neither place'}; the page said {said}; macOS {'asked, and Allow was clicked' if asked else 'asked nothing'}")
        opened = until(titles, lambda t: f"Order {order} in {who}" in t, 15) if clicked else []
        shot(f"alert-clicked-{who.lower()}")
        check(f"and a click on it opens the page its service worker asks for, in {who}", f"Order {order} in {who}" in opened, str(opened))

    for workspace, who, text, order in (("", "Main", f"Tea is ready at {now}", "44"), (WORK_ID, "Work", f"Cake is ready at {now}", "45")):
        said = alert(workspace, who, text, order)
        time.sleep(1)
        ended = leave()
        clicked = ended and click_notice(text, from_list=True)
        check(f"a notification from a site in {who} is still there to click once Project B has quit", bool(clicked), f"found in {clicked or 'neither place'}; the page said {said}; quit by Cmd+Q: {ended}")
        opened = until(titles, lambda t: f"Order {order} in {who}" in t, 30) if clicked else []
        shot(f"alert-clicked-after-quit-{who.lower()}")
        check(f"and a click on it starts Project B, which opens its page in {who}", f"Order {order} in {who}" in opened, str(opened))
        if who == "Main":
            leave()
            ask = driven(ALERTS, None, [f"--root={ROOT}", "--profile=default"])
            window_or_stop("the app starts with its driver again")
    guest("/usr/bin/killall", "project_b")


def push_checks():
    """A push to a site with no page of its own open, with the packaged app, from Main and from
    another workspace (docs/web-apps.md): macOS shows its notification, and a real click on that
    opens the page its service worker asks for, in the site's workspace. Pushes go through
    Google's service. What needs no desktop is in tools/check_push.py."""
    sender = os.path.join(tempfile.mkdtemp(prefix="pb-webpush-"), "webpush")
    subprocess.run(["go", "build", "-o", sender, os.path.join(os.path.dirname(os.path.realpath(__file__)), "../webpush/main.go")], check=True)
    run = lambda *a: subprocess.run([sender, *a], capture_output=True, text=True, timeout=60, check=True).stdout.strip()
    private, public = run("key").split()
    ask = kitchen_open(PUSH)

    def send(to, text, order):
        return run("send", private, to["endpoint"], to["keys"]["p256dh"], to["keys"]["auth"], json.dumps({"text": text, "order": order}))

    sites = []
    for workspace, who in (("", "Main"), (WORK_ID, "Work")):
        said = kitchen_page(ask, workspace, f"subscribe({json.dumps(who)}, {json.dumps(public)})")
        subscribed = bool(said) and said.startswith("{")
        check(f"a site in {who} subscribes", subscribed, str(said))
        if subscribed:
            sites.append((who, json.loads(said)))
    if not sites:
        return
    # macOS asks at an app id's first notification; answered, it may have let that one go by.
    # The first push after Project B signs in to the service can take some ten seconds.
    send(sites[0][1], "The kitchen opens", "51")
    until(lambda: guest("/usr/bin/osascript", "-l", "JavaScript", "-e", NOTICES), lambda seen: "“Project B” Notifications" in seen or "The kitchen opens" in seen, 30)
    asked = allow_notifications()
    desk.dismiss_notifications()
    # Words of this run's own: Notification Center keeps an earlier run's in its list.
    now = time.strftime("%H:%M:%S")
    for (who, to), text, order in zip(sites, (f"Soup is ready at {now}", f"Bread is ready at {now}"), ("52", "53")):
        sent = send(to, text, order)
        clicked = click_notice(text)
        check(f"a push to a site in {who} is shown as a notification, with no page of the site's open", bool(clicked),
              f"found in {clicked or 'neither place'}; the push service said {sent}; macOS {'asked, and Allow was clicked' if asked else 'asked nothing'}")
        opened = until(titles, lambda t: f"Order {order} in {who}" in t, 15) if clicked else []
        shot(f"push-clicked-{who.lower()}")
        check(f"and a click on it opens the page its service worker asks for, in {who}", f"Order {order} in {who}" in opened, str(opened))
    guest("/usr/bin/killall", "project_b")


def recipes_icon():
    """The site's icon, 512px: a white plate on orange."""
    y, x = np.mgrid[:512, :512]
    plate = (x - 256) ** 2 + (y - 256) ** 2 < 130 ** 2
    rows = np.where(plate[..., None], 255, np.array([0xC2, 0x41, 0x0C])).astype(np.uint8)
    chunk = lambda kind, b: struct.pack(">I", len(b)) + kind + b + struct.pack(">I", zlib.crc32(kind + b))
    raw = b"".join(b"\0" + r.tobytes() for r in rows)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 512, 512, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(raw, 9)) + chunk(b"IEND", b""))


def web_app_checks():
    """A site installed as an app (docs/web-apps.md), with the packaged app and real clicks and
    keys: the question and its name field, the app's window and the browser's keys in it, the
    count on the Dock, its icon opened from Applications with Project B running and not, and
    Rename and Remove in Settings. What needs no desktop is in tools/check_web_apps.py."""
    apps = lambda: guest("/bin/ls", GUEST_APPS).splitlines()
    running = lambda: guest("/usr/bin/pgrep", "-x", "project_b").split()
    counts_shown = lambda: json.loads(guest("/usr/bin/osascript", "-l", "JavaScript", "-e", DOCK_COUNT) or "[]")
    guest("/usr/bin/killall", "project_b")
    for name in ("Recipes", "My Recipes", "Dinner"):
        guest("/bin/rm", "-rf", f"{GUEST_APPS}/{name}.app")
    for name, text in RECIPES_FILES.items():
        guest("/bin/sh", "-c", f"mkdir -p {PAGES}/recipes && printf '%s' \"$1\" > {PAGES}/recipes/{name}", "sh", text)
    guest("/bin/sh", "-c", f"printf '%s' \"$1\" | /usr/bin/base64 -D > {PAGES}/recipes/icon.png", "sh", base64.b64encode(recipes_icon()).decode())
    fresh_profile()
    launch()
    time.sleep(1.5)
    window_or_stop("the app starts on its first profile")
    go_to(RECIPES)
    until(titles, lambda t: t == ["Today's recipes"])
    time.sleep(1)

    # Installing: File, Install Recipes…, a new name typed over the one offered, Enter.
    open_menu("File")
    items, _ = menu_items("File")
    check("File has Install Recipes…", "Install Recipes…" in items, str(items))
    if "Install Recipes…" not in items:
        desk.key("escape")
        sys.exit(1)
    x, y, w, h = map(float, in_front('get {position, size} of menu item "Install Recipes…" of menu "File" of menu bar item "File" of menu bar 1').split(","))
    desk.click(x + w / 2, y + h / 2)
    time.sleep(1.5)
    shot("wa-question")
    desk.type("My Recipes")
    time.sleep(0.4)
    shot("wa-question-typed")
    desk.key("return")
    two = until(windows, lambda w: len(w) == 2, 15)
    check("Enter installs it, in a window of its own", len(two) == 2, str(two))
    made = until(apps, lambda a: "My Recipes.app" in a, 15)
    check("under the name typed over the one offered", "My Recipes.app" in made, str(made))
    time.sleep(1.5)
    shot("wa-window")

    # The browser's keys in the app's window, which is in front.
    shown = lambda: titles()[:1]
    check("the app's window is in front", shown() == ["Today's recipes"], str(titles()))
    desk.key("cmd+l")
    time.sleep(0.5)
    desk.type(ALPHA)
    desk.key("return")
    time.sleep(2)
    check("Cmd+L and an address do nothing in it", "Alpha" not in titles() and len(windows()) == 2, str(titles()))
    desk.key("cmd+f")
    time.sleep(1)
    shot("wa-find")
    front = windows()[0]
    desk.click(front[0] + front[2] / 2, front[1] + front[3] / 2)
    check("a press on the page reaches it, and its setAppBadge is kept", until(shown, lambda t: t == ["Counted"]) == ["Counted"], str(titles()))
    # macOS asks once for a VM's life, so a later run meets it answered.
    asked = allow_notifications()
    counted = until(counts_shown, lambda c: c == ["3"])
    check("a press on the page sets its count on the Dock icon", counted == ["3"],
          f"{counted}; macOS {'asked to allow notifications, and Allow was clicked' if asked else 'asked nothing'}")
    shot("wa-dock-count")

    # Its icon, opened as a double-click does.
    icon = f"{GUEST_APPS}/My Recipes.app"
    guest("/usr/bin/open", icon)
    time.sleep(3)
    check("its icon, with its window open, opens no other and no second Project B", len(windows()) == 2 and len(running()) == 1 and len(counts_shown()) == 1,
          f"{windows()} {running()} {counts_shown()}")
    desk.key("cmd+w")
    one = until(windows, lambda w: len(w) == 1)
    check("Cmd+W closes the app's window", len(one) == 1, str(titles()))
    guest("/usr/bin/open", icon)
    two = until(windows, lambda w: len(w) == 2, 15)
    check("its icon opens it again, with Project B running", len(two) == 2 and len(running()) == 1 and until(shown, lambda t: t == ["Today's recipes"]) == ["Today's recipes"],
          f"{titles()} {running()}")
    guest("/usr/bin/open", GUEST_APPS)
    time.sleep(2)
    shot("wa-applications")
    guest("/usr/bin/osascript", "-e", 'tell application "System Events" to set frontmost of (first process whose bundle identifier is "%s") to true' % BUNDLE_ID)
    time.sleep(1)
    check("Cmd+Q ends the app", quit_app())
    guest("/usr/bin/open", icon)
    until(windows, lambda w: len(w) >= 1, 30)
    time.sleep(3)  # A browser window that shouldn't come has had its time to.
    shot("wa-alone")
    check("its icon, with Project B closed, opens the app alone", titles() == ["Today's recipes"] and len(running()) == 1, f"{titles()} {running()}")
    guest("/usr/bin/open", APP)
    two = until(windows, lambda w: len(w) == 2, 15)
    check("Project B opened then brings the browser's window", len(two) == 2 and len(running()) == 1, f"{titles()} {running()}")
    guest("/usr/bin/killall", "project_b")
    until(running, lambda p: p == [], 15)

    # Settings, Apps: Rename and Remove. The driver only finds the controls.
    ask = driven(WEBAPPS, None, [f"--root={ROOT}", "--profile=default"])
    js = lambda expr: json.loads(ask("eval", expr) or "null")

    def settings(expr):
        answer = ask("evalsettings", expr)
        return None if answer.startswith("ERR") else json.loads(answer or "null")

    win = window_or_stop("the app starts with its driver")

    # Settings is a tab: its page's points start where the window's page view does.
    def click(finder):
        r = until(lambda: settings(f"(e=>e&&{RECT}(e))({finder})"), bool, 10)
        if not r:
            check(f"settings shows {finder}", False)
            sys.exit(1)
        x0, y0, _, _ = until(lambda: json.loads(ask("bounds"))["reported"], lambda b: b[2] > 0, 10)
        desk.click(win[0] + x0 + r[0] + r[2] / 2, win[1] + y0 + r[1] + r[3] / 2)
        time.sleep(0.6)

    item = lambda word: f"[...document.querySelectorAll('[role=menuitem]')].find(b=>b.textContent.trim()==='{word}')"
    press = lambda word: f"[...document.querySelectorAll('dialog[open] button')].find(b=>b.textContent.trim()==='{word}')"
    names = lambda: settings("[...document.querySelectorAll('[data-app] .name')].map(e=>e.textContent)")
    # open_settings measures from V, which only a whole run has.
    desk.dismiss_notifications()
    click_on(js(f"{RECT}(document.querySelector('[aria-label=Menu]'))"), win)
    click_on(until(lambda: js(f"(e=>e&&{RECT}(e))({SETTINGS_ITEM})"), bool, 10), win)
    click("(e=>(e&&e.scrollIntoView({block:'center'}),e))(document.querySelector('[data-section=\"apps\"]'))")
    check("Settings, Apps lists it", until(names, bool, 10) == ["My Recipes"], str(names()))
    shot("wa-settings")
    click("document.querySelector('[aria-label=\"Actions for My Recipes\"]')")
    click(item("Rename…"))
    desk.type("Dinner")
    desk.key("return")
    renamed = until(apps, lambda a: "Dinner.app" in a and "My Recipes.app" not in a, 15)
    check("Rename there renames its icon too", "Dinner.app" in renamed and "My Recipes.app" not in renamed and names() == ["Dinner"], f"{renamed} {names()}")
    shot("wa-settings-renamed")
    click("document.querySelector('[aria-label=\"Actions for Dinner\"]')")
    click(item("Remove…"))
    shot("wa-settings-remove")
    click(press("Remove"))
    left = until(apps, lambda a: "Dinner.app" not in a, 15)
    check("Remove there takes away its icon and its row", "Dinner.app" not in left and until(names, lambda n: n == []) == [], f"{left} {names()}")
    guest("/usr/bin/killall", "project_b")


PASSKEYS = "/tmp/pb-passkeys"  # In the guest: the driver's pipe and output, for passkey_checks.


def passkey_checks():
    """Our own passkeys from end to end on the real engine (docs/passkeys.md, Our own
    passkeys), where the person can be played: the VM has no Touch ID, so macOS's own sheet
    asks for the account's password, which is typed into it. A page's make is offered
    Project B; Enter on Save brings macOS's sheet, and the password makes the passkey, which
    the page reads as a platform one; a sign-in shows it as a row with the keyboard on it,
    Enter and the password sign in, and the page gets its user handle; Escape at macOS's
    sheet refuses the page. Run it on a VM of its own: it
    writes to the VM's keychain."""
    # The account's password: the base image's own, which is public, unless the VM has another.
    password = os.environ.get("PB_VM_PASSWORD", "admin")
    guest("/usr/bin/killall", "project_b")
    profile = f"{PASSKEYS}-profile"
    ask = driven(PASSKEYS, profile)
    js = lambda expr: json.loads(ask("eval", expr) or "null")
    page = lambda expr: json.loads(ask("evalpage", expr) or "null")
    window_or_stop("the app starts with its driver")
    card = "document.querySelector('[role=alertdialog]')"
    named = lambda title: until(lambda: js(f"{card}?.getAttribute('aria-label')"), lambda t: t == title, 15) == title
    words = lambda: js(f"{card}?.querySelector('p')?.textContent.trim()")
    gone = lambda: until(lambda: js(f"!{card}"), bool, 15)
    ended = lambda: until(lambda: page("document.title"), lambda t: (t or "").startswith(("made", "used", "refused")), 30)

    def person(says_yes=True):
        """macOS's sheet for the check, once it is up: the password and Return, or Escape."""
        time.sleep(3)
        if says_yes:
            desk.type(password)
            desk.key("return")
        else:
            desk.key("escape")

    go_to(f"http://localhost:{PORT}/passkey.html")
    until(titles, lambda t: t == ["Passkey"])
    page("make()")
    check("a page making a passkey is offered Project B first", named("Create a passkey") and words() == "Save a passkey for localhost in Project B?", f"{words()}")
    shot("passkey-save")
    time.sleep(0.7)  # the card takes no press in its first half second (sdk/question.js)
    desk.key("return")
    check("Enter saves: the card goes while macOS checks the person", bool(gone()))
    time.sleep(3)
    shot("passkey-macos-sheet")
    check("and the page waits for the person", page("document.title") == "asking", str(page("document.title")))
    person()
    made = ended()
    check("the Mac's password makes the passkey, which the page reads as this device's", made == "made hybrid,internal platform", str(made))

    page("use()")
    check("signing in shows the passkey here, under the site", named("Sign in to localhost"), str(js(f"{card}?.textContent")))
    rows = js(f"[...({card}?.querySelectorAll('button.account')||[])].map(b=>b.textContent.replace(/\\s+/g,' ').trim())")
    focused = js("document.activeElement?.className")
    shot("passkey-own")
    check("as one row, with the keyboard on it", len(rows or []) == 1 and "Ada" in rows[0] and "account" in (focused or ""), f"{rows} {focused}")
    time.sleep(0.7)
    desk.key("return")
    gone()
    person()
    used = ended()
    check("Enter and the password sign in: the page gets the passkey's user handle", used == "used ada", str(used))

    page("use()")
    named("Sign in to localhost")
    time.sleep(0.7)
    desk.key("return")
    gone()
    person(says_yes=False)
    refused = ended()
    check("Escape at macOS's sheet refuses the page", refused == "refused NotAllowedError", str(refused))

    guest("/usr/bin/killall", "project_b")


PASSWORDS = "/tmp/pb-passwords"  # In the guest: the driver's pipe and output, for password_checks.


def password_checks():
    """Saved passwords from end to end on the real engine (docs/passwords.md), where the
    person can be played: a passwords file is handed to Settings' Import as a person's pick
    is, and comes over into the profile's own logins, sealed under a key the VM's keychain
    wraps; Settings' Passwords lists it with no password; Show, on its row, brings macOS's
    own sheet, and the account's password shows it; Copy, the check still holding for the
    page, brings no sheet and puts the password on the pasteboard with the concealed and
    transient types beside it, which clipboard managers and history leave out; and a
    username is copied from the row's menu with no sheet and neither type. Run it on a VM of its own: it writes to the VM's keychain and its clipboard."""
    password = os.environ.get("PB_VM_PASSWORD", "admin")
    secret = "correct-horse-battery"
    guest("/usr/bin/killall", "project_b")
    profile = f"{PASSWORDS}-profile"
    ask = driven(PASSWORDS, profile)
    js = lambda expr: json.loads(ask("eval", expr) or "null")

    def settings(expr):
        answer = ask("evalsettings", expr)
        return None if answer.startswith("ERR") else json.loads(answer or "null")

    def person():
        """macOS's sheet for the check, once it is up: the password and Return."""
        time.sleep(3)
        desk.type(password)
        desk.key("return")

    # What the general pasteboard holds, by its types, and its text. The types are asked of
    # NSPasteboard itself: AppleScript's "clipboard info" leaves out a type it has no class
    # for, as the two marks are.
    types = lambda: guest("/usr/bin/osascript", "-l", "JavaScript", "-e", "ObjC.import('AppKit'); ObjC.deepUnwrap($.NSPasteboard.generalPasteboard.types).join(' ')")
    pasted = lambda: guest("/usr/bin/pbpaste")
    button = lambda label: f"document.querySelector('[aria-label=\"{label}\"]')"
    text = lambda: settings("document.querySelector('[aria-label=Passwords]')?.innerText.replace(/\\s+/g, ' ') || ''") or ""

    window_or_stop("the app starts with its driver")
    js("document.querySelector('[aria-label=Menu]').click()")
    until(lambda: js(f"!!{SETTINGS_ITEM}"), bool, 10)
    js(f"{SETTINGS_ITEM}.click()")
    until(lambda: settings("!!document.querySelector('.nav [data-parts~=import]')"), bool, 15)
    settings("(document.querySelector('.nav [data-parts~=import]').click(), 1)")
    until(lambda: settings("!!document.querySelector('input[aria-label=\"Passwords file\"]')"), bool, 15)
    csv = f"Title,URL,Username,Password,Notes,OTPAuth\\nmail,https://mail.example.org/,asha@example.org,{secret},,\\n"
    settings("(() => { const input = document.querySelector('input[aria-label=\"Passwords file\"]'); const files = new DataTransfer(); "
             f"files.items.add(new File(['{csv}'], 'Passwords.csv', {{type: 'text/csv'}})); input.files = files.files; "
             "input.dispatchEvent(new Event('change', {bubbles: true})); return 1; })()")
    came = until(lambda: settings("document.querySelector('[aria-label=Import]')?.innerText.replace(/\\s+/g, ' ') || ''") or "", lambda t: "1 password" in t, 30)
    check("a passwords file comes over into the profile's own logins", "1 password" in came, came[-200:])
    shot("passwords-imported")

    settings("(document.querySelector('.nav [data-parts~=passwords]').click(), 1)")
    row = "[...document.querySelectorAll('.row')].find(r => r.textContent.includes('Passwords') && r.textContent.includes('1 password'))"
    check("Settings' Passwords row counts it", bool(until(lambda: settings(f"!!{row}"), bool, 15)))
    settings(f"({row}.querySelector('button').click(), 1)")
    listed = until(text, lambda t: "mail.example.org" in t, 15)
    check("Settings' Passwords lists it by its site and username, with no password", "mail.example.org asha@example.org" in listed and secret not in listed, listed)
    until(lambda: settings(f"!!{button('Show the password for mail.example.org')}"), bool, 10)
    shot("passwords-list")

    settings(f"({button('Show the password for mail.example.org')}.click(), 1)")
    time.sleep(3)
    shot("passwords-macos-sheet")
    check("Show waits for macOS's own check, the password still hidden", secret not in text(), text())
    person()
    shown = until(text, lambda t: secret in t, 20)
    check("and the Mac's password shows it", secret in shown, shown)
    shot("passwords-shown")

    guest("/bin/sh", "-c", "printf nothing | /usr/bin/pbcopy")
    # The check holds for the page: no sheet comes, and nothing is typed into one. A sheet
    # that came all the same would keep the password off the pasteboard, and fail this.
    settings(f"({button('Copy the password for mail.example.org')}.click(), 1)")
    copied = until(text, lambda t: "Password copied" in t, 20)
    check("Copy, the check still holding, asks nothing again and says the password is copied", "Password copied" in copied, copied)
    kinds = until(types, lambda t: "ConcealedType" in t, 10)
    check("the password is on the pasteboard, with the concealed and transient types beside it",
          pasted() == secret and "org.nspasteboard.ConcealedType" in kinds and "org.nspasteboard.TransientType" in kinds, f"{pasted()!r} {kinds}")

    before = len(text())
    settings(f"({button('More for mail.example.org, asha@example.org')}.click(), 1)")
    item = "[...document.querySelectorAll('[role=menuitem]')].find(b => b.textContent.trim() === 'Copy username')"
    until(lambda: settings(f"!!{item}"), bool, 10)
    settings(f"({item}.click(), 1)")
    plain = until(pasted, lambda t: t == "asha@example.org", 10)
    kinds = types()
    check("a username is copied from the row's menu with no check, and neither type", plain == "asha@example.org" and "public.utf8-plain-text" in kinds and "nspasteboard" not in kinds and before > 0, f"{plain!r} {kinds}")
    shot("passwords-copied")

    guest("/usr/bin/killall", "project_b")


UPGRADE = "/tmp/pb-upgrade"  # In the guest: the driver's pipe and output, for upgrade_checks.


def upgrade_checks():
    """An existing profile's sealed data across an update, on the Mac's own device key: the
    other parts each start the app on a folder of its own (--user-data-dir), which wraps its
    key in folder.key and never touches the keychain. Here the installed build starts on its
    listed profile as a person's first start does, a login comes over into it, sealed under a
    key the login keychain's "Project B" / "device key" item wraps; then PB_UPGRADE_TO, a later
    build, goes in place of it as an update does, and starts on the same profile; and the login
    still opens: Show, its sheet answered, gives the password. The keychain asks to allow the
    new build at its first read of the device key, at the start with sync on or after Show's
    sheet with it off, and is answered there as a person does. Run it on a VM of its own: it
    writes to the VM's keychain."""
    password = os.environ.get("PB_VM_PASSWORD", "admin")
    newer = os.environ.get("PB_UPGRADE_TO", "")
    if not newer:
        screen.refuse("upgrade needs PB_UPGRADE_TO, the DMG to update to")
    secret = "upgrade-keeps-this"
    site = "upgrade.example.org"
    item = lambda: guest("/bin/sh", "-c", "security find-generic-password -s 'Project B' -a 'device key' >/dev/null 2>&1 && echo yes")
    guest("/usr/bin/killall", "project_b")
    guest("/bin/sh", "-c", "security delete-generic-password -s 'Project B' -a 'device key' >/dev/null 2>&1; true")
    fresh_profile()  # The listed profile's folder, the welcome finished, and no other.

    def started():
        """The installed app on its listed profile, as Finder starts it, with its driver; the
        keychain's allow sheet, if it asks, answered as a person does."""
        ask = driven(UPGRADE, None, [f"--root={ROOT}"])
        settings = lambda expr: (lambda a: None if a.startswith("ERR") else json.loads(a or "null"))(ask("evalsettings", expr))
        js = lambda expr: json.loads(ask("eval", expr) or "null")
        window_or_stop("the app starts on its listed profile")
        js("document.querySelector('[aria-label=Menu]').click()")
        until(lambda: js(f"!!{SETTINGS_ITEM}"), bool, 10)
        js(f"{SETTINGS_ITEM}.click()")
        until(lambda: settings("!!document.querySelector('.nav [data-parts~=import]')"), bool, 15)
        return ask, settings

    def keychain_sheet():
        """macOS's "wants to access key … in your keychain" sheet, as (x, y, w, h), or None."""
        found = json.loads(guest("/usr/bin/osascript", "-l", "JavaScript", "-e", WINDOWS.replace('["Project B", "project_b"]', '["SecurityAgent"]').replace("w.kCGWindowLayer == 0 && ", "")) or "[]")
        sheets = [(w["X"], w["Y"], w["Width"], w["Height"]) for w in found if w["Width"] > 300]
        return sheets[0] if sheets else None

    def asked_keychain():
        """Answers macOS's keychain sheet as a person updating does: the login password, and
        Always Allow, so the new build isn't asked again at each read (Allow lets one read
        through, and the sheet came back at the next, 2026-11-22)."""
        sheet = until(keychain_sheet, bool, 8)
        if not sheet:
            return False
        time.sleep(1)
        shot("upgrade-keychain-asks")
        desk.type(password)
        # Always Allow, the sheet's left button: 147 and 149 points into the 434 by 180 sheet.
        at = (sheet[0] + sheet[2] * 147 // 434, sheet[1] + sheet[3] * 149 // 180)
        print(f"  the keychain's sheet at {sheet}; Always Allow clicked at {at}", flush=True)
        desk.click(*at)
        time.sleep(1)
        shot("upgrade-keychain-answered")
        until(keychain_sheet, lambda s: s is None, 10)
        return True

    # Which build is installed, by its version and its binary's checksum: a release
    # candidate carries the last release's version until it is published.
    build = lambda: (guest("/usr/bin/defaults", "read", f"{APP}/Contents/Info", "CFBundleShortVersionString"),
                     guest("/sbin/md5", "-q", f"{APP}/Contents/MacOS/project_b"))
    before, was = build()

    def acl(when):
        """The device key item's access entries, as the keychain keeps them: which builds may
        read it, by partition (cdhash: or teamid:) and by app, printed for whoever reads the run."""
        dump = guest("/bin/sh", "-c", "security dump-keychain -a ~/Library/Keychains/login.keychain-db 2>/dev/null")
        items = dump.split("keychain: ")
        mine = next((i for i in items if '"svce"<blob>="Project B"' in i and '"acct"<blob>="device key"' in i), "")
        lines = [l.strip() for l in mine.splitlines() if re.search(r"entry|description|applications|authorizations|Partition|cdhash|teamid|apple|\d+: ", l)]
        print(f"  the device key's access entries, {when}:\n    " + "\n    ".join(lines[:60]), flush=True)
        return mine
    ask, settings = started()
    settings("(document.querySelector('.nav [data-parts~=import]').click(), 1)")
    until(lambda: settings("!!document.querySelector('input[aria-label=\"Passwords file\"]')"), bool, 15)
    csv = f"Title,URL,Username,Password,Notes,OTPAuth\\nsite,https://{site}/,asha@example.org,{secret},,\\n"
    settings("(() => { const input = document.querySelector('input[aria-label=\"Passwords file\"]'); const files = new DataTransfer(); "
             f"files.items.add(new File(['{csv}'], 'Passwords.csv', {{type: 'text/csv'}})); input.files = files.files; "
             "input.dispatchEvent(new Event('change', {bubbles: true})); return 1; })()")
    came = until(lambda: settings("document.querySelector('[aria-label=Import]')?.innerText.replace(/\\s+/g, ' ') || ''") or "", lambda t: "1 password" in t, 30)
    check(f"{before} on its listed profile takes a login in", "1 password" in came, came[-200:])
    check("and its key is wrapped by the login keychain's device key, not a folder's", item() == "yes" and not guest("/bin/ls", f"{PROFILE}/folder.key"),
          guest("/bin/ls", PROFILE))
    shot("upgrade-before")
    acl(f"made by {before}")
    # Quit as a person does: a kill would leave the next start a crash notice over the page.
    ask("close")
    if until(lambda: guest("/usr/bin/pgrep", "-x", "project_b"), lambda p: p == "", 15) != "":
        guest("/usr/bin/killall", "project_b")

    subprocess.run(["deskrig", "--target", VM, "install", newer], check=True, capture_output=True, timeout=600)
    after, now = build()
    check(f"the newer build ({after}, {now[:8]}) goes in place of {before} ({was[:8]})", now != "" and now != was, f"{was} -> {now}")

    ask, settings = started()
    # A start with sync on reads the device key; with it off nothing reads it until a password
    # is shown, so the keychain asks then instead, after Show's own sheet (70660038).
    asked = asked_keychain()
    check(f"{after}'s start, with sync off, asks the keychain nothing", not asked)
    settings("(document.querySelector('.nav [data-parts~=passwords]').click(), 1)")
    row = "[...document.querySelectorAll('.row')].find(r => r.textContent.includes('Passwords') && r.textContent.includes('1 password'))"
    listed = until(lambda: settings(f"!!{row}"), bool, 20)
    check(f"{after} on the same profile still has the login", bool(listed))
    if listed:
        settings(f"({row}.querySelector('button').click(), 1)")
        show = f"document.querySelector('[aria-label=\"Show the password for {site}\"]')"
        until(lambda: settings(f"!!{show}"), bool, 15)
        settings(f"({show}.click(), 1)")
        time.sleep(3)
        desk.type(password)  # Show's own sheet: the account's password, as password_checks' person.
        desk.key("return")
        if not asked:
            asked = asked_keychain()
            print(f"  at Show, the keychain {'asked to allow the new build, and was answered' if asked else 'asked nothing'}", flush=True)
        text = lambda: settings("document.querySelector('[aria-label=Passwords]')?.innerText.replace(/\\s+/g, ' ') || ''") or ""
        shown = until(text, lambda t: secret in t, 20)
        check("and its password opens, the key unwrapped by the same device key", secret in shown, shown[-200:])
        shot("upgrade-after")
        acl("after Always Allow for the newer build")
    guest("/usr/bin/killall", "project_b")


PICK = "/tmp/pb-pick"  # In the guest: the picker's driver pipe and output, for picker_checks.


def picker_checks():
    """The picker on a real screen: a copy started to pick shows it in a window of its own,
    and New Profile, by real clicks and typing, makes a profile from a template and opens it
    in a copy of its own as the picker copy quits. The picker copy is started with its
    driver only to find its controls."""
    guest("/usr/bin/killall", "project_b")
    fresh_profile()
    launch()
    time.sleep(1.5)
    window_or_stop("the app starts on its first profile")
    guest("/usr/bin/killall", "project_b")
    until(lambda: guest("/usr/bin/pgrep", "-x", "project_b"), lambda p: p == "", 10)
    ask = driven(PICK, None, ["--root=/Users/admin/.project-b", "--picker"])
    js = lambda expr: json.loads(ask("eval", expr) or "null")
    rows = until(lambda: js("[...document.querySelectorAll('.row')].map(r => r.textContent.trim())"), lambda r: r == ["Personal"])
    picker = window_or_stop("a picker copy opens a window")
    check("a picker copy opens a window of its own holding the picker, which lists the profiles",
          len(windows()) == 1 and rows == ["Personal"] and js("location.href") == "chrome://picker/", f"{windows()} {rows}")
    rect = lambda selector: js(f"(b => [b.x, b.y, b.width, b.height])(document.querySelector({json.dumps(selector)}).getBoundingClientRect())")
    click_on(rect(".new-button"), picker)
    until(lambda: js("!!document.querySelector('input[aria-label=Name]')"), bool)
    click_on(rect("input[aria-label=Name]"), picker)
    desk.type("Office")
    js("(s => (s.value = 'Work', s.dispatchEvent(new Event('change')), 1))(document.querySelector('select'))")
    time.sleep(0.4)
    shot("p3-picker")
    check("New Profile asks for a name and a template", js("document.querySelector('input[aria-label=Name]').value") == "Office")
    click_on(rect("button.primary"), picker)
    root = "/Users/admin/.project-b"
    listed = until(lambda: json.loads(guest("/bin/cat", f"{root}/profiles.json") or "{}").get("profiles", []), lambda p: len(p) == 2)
    office = [p for p in listed if p["name"] == "Office"]
    opened = until(lambda: guest("/usr/bin/pgrep", "-f", "--", f"--profile={office[0]['id'] if office else ''}"), bool, 20)
    # The picker copy is gone once the Dock holds the one app.
    icons = until(dock_icons, lambda d: len(d) == 1, 20)
    until(windows, lambda w: len(w) == 1)
    time.sleep(2)
    shot("p3-picker-opened")
    check("Create lists the profile, from the template, and opens it in a copy of its own as the picker copy quits",
          len(office) == 1 and office[0]["color"] == "#5b7fd6" and opened != "" and len(icons) == 1,
          f"{listed} {opened} {icons}")
    guest("/usr/bin/killall", "project_b")


UPD = "/tmp/pb-update"  # In the guest: the Personal copy's driver pipe and output, for update_checks.
MANIFEST = "https://github.com/debkosh/project-b/releases/latest/download/releases.json"


def app_version():
    return guest("/usr/bin/defaults", "read", APP + "/Contents/Info", "CFBundleShortVersionString")


def copies():
    """The running copies of the app, as {pid: command line}, helpers left out."""
    found = {}
    for line in guest("/bin/ps", "-axo", "pid=,command=").splitlines():
        pid, _, command = line.strip().partition(" ")
        if "/Contents/MacOS/project_b" in command and "--type=" not in command:
            found[pid] = command
    return found


def save_update_logs():
    """What the copies wrote, beside the shots: the driven copy's output, and each profile's
    timeline.log, which holds every copy's update and relaunch lines."""
    for name, path in [("personal-out.txt", f"{UPD}/out"), ("personal-err.txt", f"{UPD}/err")]:
        with open(os.path.join(SHOTS, name), "w") as f:
            f.write(guest("/bin/cat", path))
    for folder in guest("/bin/sh", "-c", f"ls -d {ROOT}/*/ 2>/dev/null").split():
        name = os.path.basename(folder.rstrip("/"))
        text = guest("/bin/sh", "-c", f"cat {folder}timeline.log* 2>/dev/null")
        if text:
            with open(os.path.join(SHOTS, f"timeline-{name}.log"), "w") as f:
                f.write(text)
    # The updater's folder as the run left it: the download, what was unpacked and its state.
    guest("/bin/sh", "-c", f"cd {ROOT} && /usr/bin/tar czf /tmp/pb-update.tgz update")
    with open(os.path.join(SHOTS, "update.tgz"), "wb") as f:
        f.write(subprocess.run([TART, "exec", VM, "/bin/cat", "/tmp/pb-update.tgz"], capture_output=True, timeout=120).stdout)


def update_checks(retry=False):
    """An update, end to end, from the release installed to the one the release manifest
    calls stable, the way the app does it for a person: with automatic updates on and two
    profiles open, each in a copy of its own, the update is found, downloaded and staged, and
    Relaunch in the bubble quits both copies, puts the new release in /Applications, and
    starts each profile again on it. It needs a later release than the one installed, and the
    VM to reach github.com. The Personal copy has the driver, only to find and press the
    bubble's button, with the driver's click, which is routed as AppKit routes a click.

    With retry, the stable release starts out refused, as a download that failed its checks
    leaves it: the automatic rounds hold it, and Check for updates in Settings, General tries
    it again, and the update goes on from there."""
    before = app_version()
    manifest = json.loads(guest("/usr/bin/curl", "-sSL", "--max-time", "30", MANIFEST) or "{}")
    after = manifest.get("channels", {}).get("stable", "")
    number = lambda v: tuple(int(p) for p in v.split(".")) if re.fullmatch(r"\d+(\.\d+)*", v) else ()
    if not number(after) or number(after) <= number(before):
        screen.refuse(f"can't run the update checks: {before} is installed and the manifest's stable "
                      f"release is {after or 'unreadable'}. They need a later release to update to.")
    guest("/usr/bin/killall", "project_b")
    fresh_profile()
    launch()
    time.sleep(1.5)
    window_or_stop("the app starts on its first profile")
    guest("/usr/bin/killall", "project_b")
    until(lambda: copies(), lambda c: not c, 10)
    listed = json.loads(guest("/bin/cat", f"{ROOT}/profiles.json"))
    personal = listed["profiles"][0]["id"]
    listed["profiles"].append({"id": "work", "name": "Work", "color": "#5b7fd6", "template": "Work"})
    guest("/bin/sh", "-c", f"mkdir -p {ROOT}/work && printf '%s' \"$1\" > {ROOT}/profiles.json && "
          f"mkdir -p {ROOT}/update/amarit && echo '{{\"auto_update\": true}}' > {ROOT}/update/amarit/settings.json", "sh", json.dumps(listed))
    if retry:
        # amarit's state, which Reject writes when a download fails its checks.
        guest("/bin/sh", "-c", f"mkdir -p {ROOT}/update/amarit && printf '%s' \"$1\" > {ROOT}/update/amarit/state.json",
              "sh", json.dumps({"rejected": after}))
    guest("/usr/bin/open", "-n", APP, "--args", f"--root={ROOT}", "--profile=work")
    ask = driven(UPD, None, [f"--root={ROOT}", f"--profile={personal}"])
    js = lambda expr: json.loads(ask("eval", expr) or "null")
    old = until(copies, lambda c: len(c) == 2, 20)
    check(f"{before} runs two profiles, each in a copy of its own", len(old) == 2, str(old))
    # A round a minute, then the download and its checks.
    # The release ready: its one-time notice from 0.3.7 on (docs/updates.md), the bubble before
    # it and once the notice is put away; each names the release, and has Relaunch.
    offer = "(document.querySelector('.update-notice') || document.querySelector('.update.ready'))"
    button = "(document.querySelector('.update-notice .primary') || document.querySelector('.update.ready button'))"
    if retry:
        held = until(lambda: js(f"{button}?.textContent.trim() || ''"), bool, 100)
        check(f"a refused {after} is held through the automatic rounds", held == "", held)
        js("document.querySelector('[aria-label=Menu]').click()")
        until(lambda: js(f"!!{SETTINGS_ITEM}"), bool, 10)
        js(f"{SETTINGS_ITEM}.click()")
        # Check for updates is in About from 0.3.7 on, in the status line before it.
        ask("evalsettings", "((b) => (b && b.click(), 1))(document.querySelector('.nav [data-section=about]'))")
        # After a refused release the button says Try again; otherwise Check for updates.
        find = "[...document.querySelectorAll('button')].find(b => ['Check for updates', 'Try again'].includes(b.textContent.trim()))"
        shown = until(lambda: json.loads(ask("evalsettings", f"!!{find}") or "false"), bool, 15)
        check("Settings shows Check for updates, or Try again after a refused release", shown)
        ask("evalsettings", f"({find}.click(), 1)")
        shot("u0-checked")
        # Closed again, so the bubble's button is the shell's to press.
        desk.key("cmd+w")  # Settings is a tab, closed like any.
    offered = until(lambda: js(f"{offer}?.textContent.trim() || ''"), bool, 600)
    shot("u1-ready")
    check(f"Check for updates tries the refused {after} again: it is downloaded and offered" if retry else
          f"with automatic updates on, {after} is found, downloaded and offered", after in offered, offered)
    x, y = js(f"(b => [b.x + b.width / 2, b.y + b.height / 2])({button}.getBoundingClientRect())")
    ask("click", str(round(x)), str(round(y)))
    installed = until(app_version, lambda v: v == after, 120)
    new = until(copies, lambda c: len(c) == 2 and not set(c) & set(old), 60)
    profiles = sorted(re.search(r"--profile=(\S+)", c).group(1) for c in new.values() if "--profile=" in c)
    check(f"Relaunch puts {after} in /Applications", installed == after, f"{installed}")
    check("and quits both copies, then starts each profile again, Personal and Work",
          len(new) == 2 and not set(new) & set(old) and profiles == sorted([personal, "work"]), f"{old} -> {new}")
    until(windows, lambda w: len(w) == 2, 30)
    time.sleep(2)
    shot("u2-relaunched")
    check("each profile's copy comes back with a window", len(windows()) == 2, str(windows()))
    guest("/usr/bin/killall", "project_b")


if why := missing():
    screen.refuse(f"can't run the VM checks: {why}. See docs/vm-testing.md.")
os.makedirs(SHOTS, exist_ok=True)

# Start clean: nothing running, no profile, so the tabs start on the side.
guest("/usr/bin/killall", "project_b")
fresh_profile()
time.sleep(1)
# The checks of several windows time nothing, and a release's launch check is these alone: they
# must run with this Mac's screen locked.
desk = screen.Screen(inside=sys.argv[1:] == ["windows"])
print(f"display {desk.width}x{desk.height}, shots in {SHOTS}", flush=True)
# The VM's window on this Mac at another shape than the VM's screen shows black beside or under
# the picture, and every point read from it is then off.
edges = desk.image()[:, :, :3]
if any(int(edge.max()) < 12 for edge in (edges[-3:], edges[:, :3], edges[:, -3:])):
    screen.refuse(f"the VM's window on this Mac isn't the shape of the VM's screen: black at an edge of its "
                  f"{desk.width}x{desk.height} picture. Resize the window to the screen's size and run again.")
about = (f"Real pixels: the macOS {guest('/usr/bin/sw_vers', '-productVersion')} VM ({VM})'s screen, {'shots taken in it' if desk.inside else 'from its window on this Mac'}\n"
         f"by deskrig, {time.strftime('%Y-%m-%d %H:%M')}, not composites. Project B "
         f"{guest('/usr/bin/defaults', 'read', APP + '/Contents/Info', 'CFBundleVersion')} from /Applications.\n")
with open(SHOTS + "/ABOUT.txt", "w") as f:
    f.write(about)
atexit.register(report)
serve_pages()
shot("desktop")
# After a boot the image's login item leaves an "App Background Activity" notice at the top
# right, over the window's right end. deskrig closes such banners.
desk.dismiss_notifications()
time.sleep(1)

# "check.py windows" runs only the checks of several windows.
# "check.py profiles" runs only the checks of several profiles.
# The Show window regions flag's colours, docs/windows.md.
REGION_COLOURS = {"drag": (37, 99, 235), "shell": (220, 38, 38), "page": (22, 163, 74),
                  "window buttons": (168, 85, 247)}


def outlines(win):
    """How many pixels of each kind's outline colour the window shows."""
    box = crop(desk.image(), *win)
    return {name: int(near(box, rgb, 24).sum()) for name, rgb in REGION_COLOURS.items()}


def region_checks():
    """--pb-show-regions outlines each kind of region in its colour, in both layouts and over
    the settings tab, and the window drags and takes clicks just as it does without them."""
    global V, home, PX, PY, W, H, TOP, NEUTRAL
    V, T = layout()
    fresh_profile()
    guest("/usr/bin/open", APP, "--args", "--pb-show-regions")
    until(window, bool, 30)
    time.sleep(2)
    home = window_or_stop("the app opens with the regions flag")
    PX, PY, W, H = home
    TOP = middle(V["field"])[1]
    NEUTRAL = (PX + W / 2, PY + H / 2)
    # The app starts on a new tab, with no page: the address typed loads one there.
    go_to(ALPHA)
    until(titles, lambda t: t == ["Alpha"])
    time.sleep(1)
    shot("regions-side")
    seen = outlines(home)
    for name in ("drag", "shell", "page", "window buttons"):
        check(f"the {name} outlines show, tabs on the side", seen[name] > 20, str(seen))

    L = lights(desk.image(), home)
    check("the window buttons are visible under their outline", L is not None, str(L))
    if L is None:
        sys.exit("no window buttons found: the window isn't active")
    for place in (("the gap right of the buttons", L["zoom"][0] + L["zoom"][2] / 2 + 4, 14),
                  ("the end of the top row", W - 6, TOP), ("the top frame edge", W / 2, 2)):
        drags(*place, home)
    drags("the empty sidebar", 100, H - 40, home, "leaves the window alone")
    # With the tabs on top, the strip is the frame's colour across the top row: the click
    # went through the outlines to the shell.
    click_on(V["layout"], right=True)
    need = 400 * 30 * 0.5 * desk.scale * desk.scale
    strip = lambda: int(near(crop(desk.image(), PX + 400, PY + 10, W - 500, 30), FRAME, 12).sum())
    check("a click reaches the shell's layout button: the tabs move to the top",
          until(strip, lambda n: n > need, 5) > need, f"frame-coloured pixels in the top row {strip()}")
    time.sleep(1)
    shot("regions-top")
    seen = outlines(home)
    for name in ("drag", "shell", "page"):
        check(f"the {name} outlines show, tabs on top", seen[name] > 20, str(seen))

    click_on(T["menu"], right=True)
    time.sleep(0.5)
    click_on(T["settingsItem"], right=True)
    time.sleep(1.5)
    shot("regions-settings")
    seen = outlines(home)
    check("the settings tab is outlined as a page", seen["page"] > 20, str(seen))
    quit_app()


SHELLS = "/tmp/pb-shells"  # In the guest: the driver's pipe and output, and a profile, for shell_checks.


def on_shell(shell, *args):
    """Opens the app with its driver on a fresh profile whose shell pref names shell, with args. Returns
    the driver's ask and js, which evaluates in the shell and decodes the answer."""
    guest("/usr/bin/killall", "project_b")
    profile = f"{SHELLS}-profile"  # Beside SHELLS, which driven() empties.
    fresh_profile(profile, profile)
    guest("/bin/sh", "-c", f"printf '%s' \"$1\" > {profile}/prefs.json", "sh", json.dumps({"shell": shell}))
    ask = driven(SHELLS, profile, [f"--user-data-dir={profile}", *args])
    return ask, lambda expr: json.loads(ask("eval", expr) or "null")


RECT = "(e=>{const b=e.getBoundingClientRect();return [b.x,b.y,b.width,b.height]})"
# Settings… in the standard shell's ☰ menu, the menu bar's menus (docs/menus-shortcuts.md,
# "The shell's menu"), which has no Settings button of its own.
SETTINGS_ITEM = "[...document.querySelectorAll('[role=menuitem]')].find(e=>e.textContent.trim().startsWith('Settings…'))"


def open_settings(js, win=None):
    """Opens settings by real clicks, as a person does in the standard shell: ☰, then Settings…."""
    click_on(js(f"{RECT}(document.querySelector('[aria-label=Menu]'))"), win, right=True)
    click_on(until(lambda: js(f"(e=>e&&{RECT}(e))({SETTINGS_ITEM})"), bool, 10), win, right=True)


def shell_checks():
    """The terminal and fox shells on a real screen (docs/shells.md): the terminal shell splits
    a pane by its title bar's button and a click in each page gives that page the keyboard;
    the fox shell opens a tab from its strip and opens its menu. In both, a drag on the
    strip's empty end moves the window and a double-click there zooms."""
    ask, js = on_shell("tmshell")
    win = window_or_stop("the app starts on the terminal shell")
    check("the app starts on the terminal shell", js("location.pathname") == "/tmshell/", js("location.href"))
    go_to(ALPHA)
    until(titles, lambda t: t == ["Alpha"])
    split = js(f"{RECT}(document.querySelector('[aria-label=\"Split right\"]'))")
    desk.click(win[0] + middle(split)[0], win[1] + middle(split)[1])
    panes = until(lambda: js("document.querySelectorAll('.pane:has(.page)').length"), lambda n: n == 2, 10)
    check("a click on Split right splits the pane in two", panes == 2, f"{panes} panes")
    go_to(BRAVO)
    until(titles, lambda t: t == ["Bravo"])
    shot("terminal-split")
    pages = js("[...document.querySelectorAll('.pane:has(.page)')].map(p=>({tab:+p.querySelector('.title').dataset.pane,"
               f"page:{RECT}(p.querySelector('.page'))}}))")
    for pane in pages:
        x, y = middle(pane["page"])
        desk.click(win[0] + x, win[1] + y)
        tab = pane["tab"]
        focused = until(lambda: json.loads(ask("evaltab", str(tab), "document.hasFocus()") or "false"), bool, 5)
        active = js("+document.querySelector('[role=tab][aria-selected=true]').dataset.tab")
        check(f"a click in pane {tab}'s page gives it the keyboard and makes it active", focused and active == tab,
              f"focus {focused}, active {active}")
    rest = js(f"{RECT}(document.querySelector('.strip .rest'))")
    end = ("the terminal strip's empty end", rest[0] + rest[2] - 20, middle(rest)[1])
    drags(*end, win)
    zooms(*end, win)
    quit_app()

    ask, js = on_shell("fxshell")
    win = window_or_stop("the app starts on the fox shell")
    check("the app starts on the fox shell", js("location.pathname") == "/fxshell/", js("location.href"))
    new_tab = js(f"{RECT}(document.querySelector('.new-tab'))")
    desk.click(win[0] + middle(new_tab)[0], win[1] + middle(new_tab)[1])
    tabs = until(lambda: js("document.querySelectorAll('[role=tab]').length"), lambda n: n == 2, 10)
    check("a click on New Tab opens a second tab", tabs == 2, f"{tabs} tabs")
    go_to(BRAVO)
    until(titles, lambda t: t == ["Bravo"])
    menu = js(f"{RECT}(document.querySelector('[aria-label=Menu]'))")
    desk.click(win[0] + middle(menu)[0], win[1] + middle(menu)[1])
    opened = until(lambda: js("!!document.querySelector('.menu[role=menu]')"), bool, 5)
    shot("fox-menu")
    check("a click on the menu button opens the menu", opened)
    desk.key("escape")
    desk.click(win[0] + middle(menu)[0], win[1] + middle(menu)[1])
    until(lambda: js("!document.querySelector('.menu[role=menu]')"), bool, 5)
    rest = js(f"{RECT}(document.querySelector('.strip .rest'))")
    end = ("the fox strip's empty end", rest[0] + rest[2] - 20, middle(rest)[1])
    drags(*end, win)
    zooms(*end, win)
    shot("fxshell")
    quit_app()

    for shell in ("mnshell",):
        basic_shell_checks(shell)


def named(name, role="button"):
    """A shell control's rectangle, found by its role and the start of its name, as
    docs/shells.md's rule 12 names the basic controls."""
    tag = {"button": "button,[role=button]", "tab": "[role=tab]"}[role]
    return (f"(()=>{{const e=[...document.querySelectorAll('{tag}')].find(e=>/^{name}\\b/.test(e.getAttribute('aria-label')||e.textContent.trim()));"
            f"if(!e)return null;const b=e.getBoundingClientRect();return [b.x,b.y,b.width,b.height]}})()")


def basic_shell_checks(shell):
    """What every listed shell does on a real screen, found by role and name only: it
    starts, New Tab opens a tab, a click in the page gives it the keyboard, and the top
    row's empty space drags the window and zooms it."""
    ask, js = on_shell(shell)
    win = window_or_stop(f"the app starts on the {shell} shell")
    check(f"the app starts on the {shell} shell", js("location.pathname") == f"/{shell}/", js("location.href"))
    new_tab = js(named("New Tab"))
    check(f"{shell}: a New Tab button is there", new_tab is not None)
    if new_tab is None:
        quit_app()
        return
    desk.click(win[0] + middle(new_tab)[0], win[1] + middle(new_tab)[1])
    tabs = until(lambda: js("document.querySelectorAll('[role=tab]').length"), lambda n: n == 2, 10)
    check(f"{shell}: a click on New Tab opens a second tab", tabs == 2, f"{tabs} tabs")
    go_to(BRAVO)
    until(titles, lambda t: t == ["Bravo"])
    shot(f"{shell}")
    active = js("+document.querySelector('[role=tab][aria-selected=true]').dataset.tab")
    desk.click(win[0] + win[2] / 2, win[1] + win[3] / 2)
    focused = until(lambda: json.loads(ask("evaltab", str(active), "document.hasFocus()") or "false"), bool, 5)
    check(f"{shell}: a click in the page gives it the keyboard", focused)
    # The top row's empty space, found from the right as the window says a press there
    # moves it.
    spot = next(((x, y) for y in (10, 17, 24) for x in range(int(win[2]) - 30, int(win[2]) // 2, -8)
                 if ask("press", str(x), str(y)) in ("moves", "titlebar")), None)
    check(f"{shell}: the top row has empty space that drags", spot is not None)
    if spot:
        place = (f"the {shell} shell's top row", *spot)
        drags(*place, win)
        zooms(*place, win)
    quit_app()


# Every name, text and value in the app's front window, as a screen reader finds them.
FOUND_BY_AX = """
const p = Application("System Events").processes.whose({bundleIdentifier: "%s"})[0];
const all = p.windows[0].entireContents(), said = [];
for (const e of all) {
  const one = [];
  for (const what of ["role", "title", "description", "value"]) {
    try { const v = e[what](); if (typeof v === "string" && v) one.push(v); } catch (x) {}
  }
  said.push(one.join(" | "));
}
JSON.stringify(said);
""" % BUNDLE_ID


UNIVERSAL_ACCESS = "/Users/admin/Library/Preferences/com.apple.universalaccess.plist"
# Presses Use VoiceOver in the welcome, if it is there, and says so.
USE_VOICEOVER = """
tell application "System Events"
  repeat with p in (every process whose name contains "VoiceOver")
    repeat with w in windows of p
      if exists button "Use VoiceOver" of w then
        click button "Use VoiceOver" of w
        return "pressed"
      end if
    end repeat
  end repeat
end tell
return ""
"""


def voiceover_checks():
    """VoiceOver finds the shell, a page and a site's question, turned on with the app already
    open and running before the app starts, and with it off Chromium keeps nothing for it.
    The mode is asked of the app's driver first: reading the window through accessibility, as
    System Events does, is itself an ask Chromium answers (engine/browser/mac_app.mm)."""
    running = lambda: guest("/usr/bin/pgrep", "-x", "VoiceOver") != ""

    def voiceover(on):
        """Turns it on or off. Cmd+F5 is dropped in a VM where it is off, so it is started by
        macOS's own starter, which needs the setting. The first time in a VM it opens on a
        welcome, over everything, which is answered as a person does."""
        setting = ["/usr/bin/defaults", "write", "com.apple.universalaccess", "voiceOverOnOffKey", "-bool"]
        if on and not running():
            guest(*setting, "true")
            subprocess.run(["deskrig", "run", "--", "/System/Library/CoreServices/VoiceOver.app/Contents/MacOS/VoiceOverStarter"],
                           capture_output=True, timeout=60)
            until(running, bool, 20)
            welcomed = until(lambda: guest("/usr/bin/osascript", "-e", USE_VOICEOVER), bool, 8)
            if welcomed:
                print("note: VoiceOver's welcome was answered", flush=True)
        elif not on and running():
            guest("/usr/bin/pkill", "-x", "VoiceOver")
            guest(*setting, "false")
            # macOS writes a setting to its file seconds after it is set, and the file to the
            # disk later still. A VM stopped before that has VoiceOver on again at its next
            # start, for whoever comes then.
            saved = until(lambda: guest("/usr/bin/plutil", "-extract", "voiceOverOnOffKey", "raw", UNIVERSAL_ACCESS), lambda v: v.strip() in ("false", "0"), 30)
            guest("/bin/sync")
            check("VoiceOver is off for the VM's next start too", saved.strip() in ("false", "0"), saved)
        return until(running, lambda now: now == on, 20) == on

    def found(wanted):
        """Those of wanted that the front window doesn't have, and how much it has."""
        def missing():
            said = json.loads(guest("/usr/bin/osascript", "-l", "JavaScript", "-e", FOUND_BY_AX) or "[]")
            return [w for w in wanted if not any(re.search(w, s) for s in said)], len(said)
        return until(missing, lambda m: not m[0], 20)

    def caption(name, wanted):
        """What VoiceOver says, from the caption it draws on the screen: whether a line has
        wanted in one of a few shots, as the caption goes on to how to press a button, and the
        lines read. The dialog's own words are on the screen too, so wanted is one line of both
        the button and the words, which only the caption has."""
        names = [f"{name}-{i}" for i in range(6)]
        for n in names:
            shot(n)
            time.sleep(0.3)
        said = []
        for n in names:
            read = subprocess.run(["swift", os.path.join(os.path.dirname(os.path.abspath(__file__)), "words.swift"),
                                   f"{SHOTS}/{n}.png"], capture_output=True, text=True, timeout=120)
            if read.returncode:
                sys.exit(f"no text read from a picture: {read.stderr[-300:]}")
            lines = read.stdout.splitlines()
            if any(re.search(wanted, line) for line in lines):
                return True, lines
            said += [line for line in lines if "button" in line and line not in said]
        return False, said

    def pressed_too_soon(shell, js, title):
        """VoiceOver's own press on a site's question in its first half second, which must
        answer nothing and be told, and its press after that, which must answer. A key from
        this Mac can take longer than half a second to arrive, so the half second is started
        again, as a resize starts it, until the app has the press."""
        focused = lambda: js("(document.activeElement?.innerText||'').trim()") or ""
        for _ in range(70):
            if focused().startswith("Always allow"):
                break
            desk.key("tab")
            time.sleep(0.3)
        check(f"{shell}: Tab brings VoiceOver to Always allow", focused().startswith("Always allow"), focused())
        time.sleep(2)  # VoiceOver's cursor follows the keyboard.
        armed = js("(()=>{window.early=0;const again=setInterval(()=>dispatchEvent(new Event('resize')),100);"
                   "addEventListener('click',()=>{early++;clearInterval(again)},{capture:true,once:true});return 'armed'})()")
        if armed != "armed":
            sys.exit(f"{shell}: the question's half second isn't being started again: {armed}")
        time.sleep(0.3)
        desk.key("ctrl+option+space")
        came = until(lambda: js("early"), bool, 5)
        time.sleep(1)
        told = js("[...document.querySelectorAll('[aria-live]')].map(e=>e.textContent).filter(Boolean)")
        shot(f"voiceover-{shell}-early")
        waits = js("[...document.querySelectorAll('button')].some(b=>/^Always allow/.test(b.innerText.trim())&&b.getBoundingClientRect().width)")
        check(f"{shell}: VoiceOver's press in the question's first half second answers nothing",
              came and waits and "camera on" not in title(), f"press came: {came}, question still there: {waits}, page: {title()}")
        check(f"{shell}: and it is told so", any("Too soon" in t for t in told), told)
        desk.key("ctrl+option+space")
        answered = until(title, lambda t: "camera on" in t, 6)
        check(f"{shell}: its next press answers", "camera on" in answered, answered)

    if not voiceover(False):
        sys.exit("VoiceOver is on in the VM and doesn't go off")
    try:
        for shell in ("pbshell", "arshell"):
            ask, js = on_shell(shell, "--use-fake-device-for-media-stream")  # A VM has no camera to ask for.
            mode = lambda: json.loads(ask("stats"))["accessibility"]
            window_or_stop(f"{shell}: the app starts with VoiceOver off")
            tab = ask("opentab", "", ALPHA)  # Its answer is Go's id for the tab.
            time.sleep(PAGE_LOAD)  # Asked while its page is being replaced, a tab never answers.
            off = mode()
            check(f"{shell}: with VoiceOver off Chromium keeps no accessibility tree", off == "", off)
            check(f"{shell}: VoiceOver comes on with the app open", voiceover(True))
            on = until(mode, lambda m: "kScreenReader" in m, 10)
            check(f"{shell}: and Chromium turns to a screen reader's needs", "kScreenReader" in on, on)
            missing, count = found(["AXButton.*New Tab", "\\| Address", "AXWebArea", "AXStaticText.*Alpha"])
            check(f"{shell}: it finds New Tab, the address field and the page's words", not missing,
                  f"not found: {missing}, of {count} things")
            ask("evaltab", tab, "navigator.mediaDevices.getUserMedia({video:true}).then(()=>document.title='camera on').catch(()=>0);1")
            missing, count = found(["AXButton.*(Block|Never allow)"])
            shot(f"voiceover-{shell}")
            check(f"{shell}: it finds a site's question", not missing, f"not found: {missing}, of {count} things")
            pressed_too_soon(shell, js, lambda: ask("evaltab", tab, "document.title"))
            # A page of its own, as the first has the camera on now.
            tab = ask("opentab", "", ALPHA)
            time.sleep(PAGE_LOAD)
            for kind in ("alert", "confirm"):
                ask("evaltab", tab, f"setTimeout(()=>{{document.title='said '+{kind}('Dinner is ready')}},500);1")
                until(lambda: js("!!document.querySelector('[role=alertdialog]')"), bool, 10)
                heard, lines = caption(f"voiceover-{shell}-{kind}", "OK.*Dinner is ready")
                check(f"{shell}: VoiceOver says what a page's {kind} says, with its button", heard, lines)
                js("[...document.querySelectorAll('[role=alertdialog] button')].pop().click()")
                until(lambda: js("!document.querySelector('[role=alertdialog]')"), bool, 10)
            # A page asks before it is left only once a person has pressed in it. Stay has the
            # keyboard there, so Stay is what the words are said with.
            ask("evaltab", tab, "window.onbeforeunload=(e)=>e.preventDefault();1")
            win = window_or_stop(f"{shell}: the window with a page to leave")
            desk.click(win[0] + win[2] / 2, win[1] + win[3] / 2)
            time.sleep(1)
            desk.key("cmd+w")
            asked = until(lambda: js("document.querySelector('[role=alertdialog]')?.getAttribute('aria-label')==='Leave site?'"), bool, 10)
            heard, lines = caption(f"voiceover-{shell}-leave", "Stay.*Changes you made")
            check(f"{shell}: VoiceOver says what Leave site? says, with Stay", asked and heard, lines)
            js("[...document.querySelectorAll('[role=alertdialog] button')].find((b)=>b.textContent.trim()==='Stay')?.click()")
            until(lambda: js("!document.querySelector('[role=alertdialog]')"), bool, 10)
            # Or the quit would ask too.
            ask("evaltab", tab, "window.onbeforeunload=null;1")
            voiceover(False)
            after = until(mode, lambda m: "kScreenReader" not in m, 10)
            check(f"{shell}: Chromium drops a screen reader's needs once VoiceOver is off", "kScreenReader" not in after, after)
            quit_app()
        voiceover(True)
        ask, js = on_shell("pbshell")
        ask("opentab", "", ALPHA)  # The driver's stats are of a page.
        time.sleep(PAGE_LOAD)
        started = json.loads(ask("stats"))["accessibility"]
        check("the app started with VoiceOver on has its needs from the start", "kScreenReader" in started, started)
        quit_app()
    finally:
        voiceover(False)


# "check.py voiceover" runs only the checks of what VoiceOver finds.
if sys.argv[1:] == ["voiceover"]:
    voiceover_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py shells" runs only the checks of the shells besides the standard one.
if sys.argv[1:] == ["shells"]:
    shell_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py regions" runs only the checks of the Show window regions flag.
if sys.argv[1:] == ["regions"]:
    region_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py drags" runs only the drags onto pages, in the shells named after it or in these.
if sys.argv[1:2] == ["drags"]:
    for name in sys.argv[2:] or ["pbshell", "arshell"]:
        page_drag_checks(name)
    for name in sys.argv[2:] or ["tmshell", "pbshell", "arshell"]:
        if name in ("tmshell", "pbshell", "arshell"):
            pane_drag_checks(name)
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

if sys.argv[1:] == ["profiles"]:
    profile_checks()
    picker_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py update" runs only the update from the installed release to the manifest's stable
# one; it is never part of a whole run, as it needs a later release and the internet.
if sys.argv[1:] in (["update"], ["update-retry"]):
    try:
        update_checks(retry=sys.argv[1:] == ["update-retry"])
    finally:
        save_update_logs()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py passkeys" runs only our own passkeys, on a VM of its own.
if sys.argv[1:] == ["passkeys"]:
    passkey_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py passwords" runs only the checks of saved passwords, on a VM of its own as the
# passkeys' are.
if sys.argv[1:] == ["passwords"]:
    password_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py upgrade" runs only the update of a listed profile's sealed data, on a VM of its
# own, from the installed build to PB_UPGRADE_TO.
if sys.argv[1:] == ["upgrade"]:
    upgrade_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py workspaces" runs only the checks of workspaces.
if sys.argv[1:] == ["workspaces"]:
    workspace_checks()
    workspace_delete_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py alerts" runs only the check of a click on a site's notification, in two workspaces.
if sys.argv[1:] == ["alerts"]:
    alert_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py push" runs only the check of a push's notification and a click on it.
if sys.argv[1:] == ["push"]:
    push_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# "check.py webapps" runs only the checks of a site installed as an app.
if sys.argv[1:] == ["webapps"]:
    web_app_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

if sys.argv[1:] == ["windows"]:
    window_checks()
    move_checks()
    state_checks()
    finished = True
    sys.exit(1 if counts()["FAIL"] else 0)

# First paint: the first launch of an install, then three more.
paints = []
for i in range(4):
    paints.append(launch())
    time.sleep(1.5)
    shot(f"launch-{i}")
    if not quit_app():
        print(f"Cmd+Q left the app running on launch {i}", flush=True)
    time.sleep(1)
print("first paint, seconds: " + ", ".join("none" if p is None else f"{p:.2f}" for p in paints), flush=True)
check("first paint under 5 s", all(p is not None and p < 5 for p in paints), str(paints))

# Where everything is, from the app itself, then the app the checks drive.
V, T = layout()
print(f"from the driver, tabs on the side: {json.dumps(V)}", flush=True)
print(f"from the driver, tabs on top: {json.dumps(T)}", flush=True)
launch()
time.sleep(1.5)

# The window and its buttons.
home = window()
check("window is on screen", home is not None and home[2] > 400, f"window {home}")
if home is None:
    sys.exit("no window, nothing else can run")
W, H = home[2], home[3]
PX, PY = home[0], home[1]
if (W, H) != (V["w"], V["h"]):
    sys.exit(f"the window opened at {W}x{H}, but the driver measured {V['w']}x{V['h']}")
img = desk.image()
sampled = img[int((PY + H / 2) * desk.scale), int((PX + 100) * desk.scale)]
print(f"sidebar colour on screen {sampled.tolist()}, the shell asks for {list(BAR)}", flush=True)
L = lights(img, home)
check("window buttons are visible", L is not None, str(L))
if L is None:
    sys.exit("no window buttons found: the window isn't active, or the colours need calibrating")
buttons = (L["close"][0] - L["close"][2] / 2, L["zoom"][0] + L["zoom"][2] / 2)
B = V["bounds"]
check(f"window buttons are drawn where AppKit says, x {B['buttonsStart']} to {B['buttonsEnd']}, middle y {B['buttonsMiddleY']}",
      abs(buttons[0] - B["buttonsStart"]) <= 1 and abs(buttons[1] - B["buttonsEnd"]) <= 1
      and abs(L["close"][1] - B["buttonsMiddleY"]) <= 1, f"x {buttons[0]} to {buttons[1]}, y {L['close'][1]}")
TOP = middle(V["field"])[1]
check("window buttons' middle is the top row's", abs(B["buttonsMiddleY"] - TOP) <= 1,
      f"buttons y {B['buttonsMiddleY']}, the address field's middle {TOP}")
FIELD_Y = field_middle(img, home, middle(V["field"])[0])
check("window buttons centre on the address field", FIELD_Y is not None and abs(FIELD_Y - L["close"][1]) <= 1,
      f"buttons y {L['close'][1]}, field y {FIELD_Y}")
check("the shell's first control starts 8 points after the buttons", V["toggle"][0] == B["buttonsEnd"] + 8,
      f"the sidebar button at x {V['toggle'][0]}, buttons end at {B['buttonsEnd']}")
PX0, PY0, PW, PH = B["reported"]
PAGE_V = (PX0 + 36, PY0 + 12, PW - 56, PH - 32)  # An inside part of the page, tabs on the side.
NEUTRAL = (PX + W / 2, PY + H / 2)


def page(box=PAGE_V, limit=15):
    """The page once it has stopped changing for half a second, or as it is after the limit."""
    desk.move(*NEUTRAL, 0.3)
    last, since, end = None, time.time(), time.time() + limit
    while time.time() < end:
        now = crop(desk.image(), PX + box[0], PY + box[1], box[2], box[3])
        if last is None or changed(last, now) > 0.001:
            last, since = now, time.time()
        elif time.time() - since >= 0.5:
            break
        time.sleep(0.1)
    return last


def still():
    return window() == home


def address():
    """The address field's text, as pixels. Which page is showing, without depending on how far
    the page has drawn: a first visit can wait seconds on fonts for some of its languages."""
    desk.move(*NEUTRAL, 0.3)
    return crop(desk.image(), PX + V["field"][0] + 8, PY + TOP - 7, 400, 14)


def field_focused():
    """Whether the address field shows its focus ring: 1 point of the accent just outside it."""
    f = V["field"]
    return int(near(crop(desk.image(), PX + f[0] - 1, PY + f[1] - 1, f[2] + 2, f[3] + 2), ACCENT, 40).sum()) > 300


def type_address(text):
    """Clicks the address field, waits for it to take focus, and goes to text."""
    pages_alive()
    click_on(V["field"])
    until(field_focused, bool, 5)
    desk.type(text)
    desk.key("return")


# Real clicks at title-bar height, tabs on the side.
blank = page()
type_address(ALPHA)
example = until(page, lambda p: changed(blank, p) > 0.001)
example_at = address()
shot("vertical-example")
check("a click reaches the address bar", changed(blank, example) > 0.001 and still(), f"page changed {changed(blank, example):.3f}")

img = desk.image()
sidebar_bar = float(np.mean(near(crop(img, PX + 8, PY + 300, 180, 200), BAR)))
edge = float(np.mean(near(crop(img, PX + 1, PY + 100, 2, H - 200), FRAME)))
page_bar = float(np.mean(near(crop(img, PX + PAGE_V[0], PY + PAGE_V[1], PAGE_V[2], PAGE_V[3]), BAR, 4)))
check("tabs on the side: shell draws over the page", sidebar_bar > 0.9 and edge > 0.9 and page_bar < 0.2,
      f"sidebar {sidebar_bar:.2f}, frame {edge:.2f}, shell colour in page {page_bar:.2f}")

type_address(BRAVO)
iana = until(page, lambda p: changed(example, p) > 0.001)
iana_at = address()
check("a second page loads", changed(example, iana) > 0.001 and changed(example_at, iana_at) > 0.01,
      f"page changed {changed(example, iana):.3f}, address {changed(example_at, iana_at):.3f}")

click_on(V["back"])
back = until(address, lambda a: changed(a, example_at) < 0.01)
shot("after-back")
check("a click reaches the back button", changed(back, example_at) < 0.01 and still(), f"address differs from the first page's by {changed(back, example_at):.3f}")
click_on(V["forward"])
forward = until(address, lambda a: changed(a, iana_at) < 0.01)
check("a click reaches the forward button", changed(forward, iana_at) < 0.01 and still(), f"address differs from the second page's by {changed(forward, iana_at):.3f}")

# Suggestions: Cmd+L from the page, type, pick one with a real click over the page.
desk.click(*NEUTRAL)
time.sleep(0.3)
SUGGESTED = (V["field"][0] + 70, V["field"][1] + V["field"][3] - 8, 400, 60)  # Where the list opens.


def suggested():
    return crop(desk.image(), PX + SUGGESTED[0], PY + SUGGESTED[1], SUGGESTED[2], SUGGESTED[3])


before = suggested()
desk.key("cmd+l")
until(field_focused, bool, 5)
desk.type("alph")
listed = until(suggested, lambda l: changed(before, l) > 0.05, 5)
time.sleep(0.5)  # The list can still be growing.
shot("suggestions")
check("Cmd+L and typing shows suggestions over the page", changed(before, listed) > 0.05, f"changed {changed(before, listed):.3f}")
# History's Alpha: the first row searches what was typed, and a History heading comes between.
# Rows start 6 below the field, inside the list's 1 border and 4 padding, and are 32 high;
# Alpha's middle is 60 below the search row's.
desk.click(PX + middle(V["field"])[0], PY + V["field"][1] + V["field"][3] + 6 + 1 + 4 + 16 + 60)
picked = until(address, lambda a: changed(a, example_at) < 0.01)
check("a click picks a suggestion", changed(picked, example_at) < 0.01, f"address differs from the first page's by {changed(picked, example_at):.3f}")

# Tabs by key, compared by what the sidebar shows.
SIDE = (V["sidebar"][0] + 4, V["sidebar"][1] + 4, 180, 300)


def side():
    desk.move(*NEUTRAL, 0.3)
    return crop(desk.image(), PX + SIDE[0], PY + SIDE[1], SIDE[2], SIDE[3])


def page_area():
    return crop(desk.image(), PX + PAGE_V[0], PY + PAGE_V[1], PAGE_V[2], PAGE_V[3])


# Standard takes New Tab: Cmd+T goes to a new tab, with the command box in the page area,
# and an address typed in the box with Enter loads there. The box fills the page area, so
# how much of it differs from the page before is how much of it the box covers.
under = page_area()


def boxed():
    """How much of the page area the command box has changed."""
    return changed(under, page_area())


one = side()
first_title = titles()
desk.key("cmd+t")
start = time.time()
while boxed() <= 0.5 and time.time() - start < 5:
    time.sleep(0.05)
took = time.time() - start
opened = boxed() > 0.5
shot("command-box")
check("Cmd+T opens the command box within 0.5 s", opened and took <= 0.5,
      f"the box showed after {took:.2f} s" if opened else "no box after 5 s")
two = until(side, lambda n: changed(one, n) > 0.005, 5)
check("on a new tab, which the sidebar lists", changed(one, two) > 0.005, f"the sidebar changed {changed(one, two):.3f}")
time.sleep(0.4)
desk.type(CHARLIE)
desk.key("return")
now = until(titles, lambda t: t[:1] == ["Charlie"], 10)
check("an address typed in the box with Enter loads in the new tab", now[:1] == ["Charlie"], str(now))
time.sleep(0.5)
two = side()
shot("two-tabs")
# With the tabs on the side a new tab is the first in the list: Charlie, then the first page.
click_on(V["tabs"][1])
shown = until(address, lambda a: changed(a, example_at) < 0.01)
check("a click reaches a tab in the sidebar", changed(shown, example_at) < 0.01, f"address differs from the first page's by {changed(shown, example_at):.3f}")
click_on(V["tabs"][0])
until(address, lambda a: changed(a, example_at) >= 0.01)
new_tab(BRAVO)
until(side, lambda n: changed(two, n) > 0.005, 5)
desk.key("cmd+w")
check("Cmd+W closes a tab", changed(until(side, lambda n: changed(n, two) < 0.05, 5), two) < 0.05,
      f"differs from two tabs {changed(side(), two):.3f}")
new_tab(BRAVO)
until(side, lambda n: changed(two, n) > 0.005, 5)
desk.key("cmd+w")
desk.key("cmd+w")
# By the window's title, its shown tab's: Charlie once one is closed, the first page once both
# are. The sidebar's pictures of one tab and of two are too alike to go by alone: with another
# tab left than the first page, one read as two, and a Cmd+W too many closed the window. Beside
# the title they still say which of the two it looks like, a fixed threshold being too coarse.
now = until(titles, lambda t: t == first_title, 5)
like_one = lambda n: changed(n, one) < 0.05 and changed(n, one) < changed(n, two) / 4
left = until(side, like_one, 5)
shot("cmd-w-twice")
check("Cmd+W twice fast closes two tabs", now == first_title and like_one(left),
      f"the window shows {now}, the first page is {first_title}; differs from one tab {changed(left, one):.3f}, from two tabs {changed(left, two):.3f}")
if now == ["Charlie"]:
    # Charlie and the first page left: close Charlie, so the checks below start from one tab.
    # Never otherwise, because Cmd+W on the last tab leaves the window with none.
    desk.key("cmd+w")
    time.sleep(1)

# Dragging and double-clicking, tabs on the side. The top row drags wherever it has no
# control, the toolbar's gaps too; the sidebar never does. The outer 3 points of the left and
# right edges are AppKit's resize zone. The address field flexes, so the toolbar's gap keeps
# its distance from the window's right edge.
gap = L["zoom"][0] + L["zoom"][2] / 2 + 4
TOP_EDGE = ("the top frame edge", W / 2, 2)
SIDE_GAP = ("the toolbar's gap after the address field", W - (V["w"] - middle(V["gap"])[0]), middle(V["gap"])[1])
RESIZE_EDGES = (("the left edge", 1, H / 2), ("the right edge", W - 1, H / 2))
SIDE_PLACES = (("the gap right of the buttons", gap, 14), ("the end of the top row", W - 6, TOP))
for place in SIDE_PLACES + (TOP_EDGE, SIDE_GAP):
    drags(*place, home)
drags("the empty sidebar", 100, H - 40, home, "leaves the window alone")
for place in RESIZE_EDGES:
    drags(*place, home, "resizes the window")
selects_text(home)
for place in SIDE_PLACES + (SIDE_GAP,):
    zooms(*place, home)

# Full screen, both ways in.
full_screen("green button", lambda: desk.click(PX + L["zoom"][0], PY + L["zoom"][1]), home, ICON)
full_screen("Ctrl+Cmd+F", lambda: desk.key("ctrl+cmd+f"), home, ICON)

# Resizing, on a page of one colour so its edges can be measured in every frame.
PINK = (255, 0, 255)
click_on(V["field"])
time.sleep(0.4)
desk.type("data:text/html,<body bgcolor=fuchsia>")
desk.key("return")
time.sleep(PAGE_LOAD)
desk.move(*NEUTRAL, 0.3)


def page_box():
    """The page's bounds on screen in points, from its colour, or None."""
    ys, xs = np.nonzero(near(desk.image(), PINK, 10))
    if len(xs) == 0:
        return None
    s = desk.scale
    return (xs.min() / s, ys.min() / s, (xs.max() + 1) / s, (ys.max() + 1) / s)




def slot(win):
    """Where the page belongs in a window."""
    return (win[0] + INSET[0], win[1] + INSET[1], win[0] + win[2] - INSET[2], win[1] + win[3] - INSET[3])


def page_timeline(action, seconds):
    """Runs action and records the page's bounds for that long, timed from when action
    returns. Returns them and the window after.

    A resize from outside goes through tart exec and System Events, which take 0.25 to 0.8 s
    to answer, and answer once the window has its new size, so the clock starts then."""
    action()
    start = time.time()
    boxes = []
    while time.time() - start < seconds:
        desk.wait_frame(0.2)
        boxes.append((time.time() - start, page_box()))
    return boxes, window()


def in_place_at(boxes, win):
    """When the page took its place in win for good, or None."""
    want, at = slot(win), None
    for t, box in boxes:
        if box is not None and all(abs(a - b) <= 1 for a, b in zip(box, want)):
            at = t if at is None else at
        else:
            at = None
    return at


def resize_from_outside(w, h):
    guest("/usr/bin/osascript", "-e",
          f'tell application "System Events" to tell (first process whose bundle identifier is "{BUNDLE_ID}") '
          f"to set size of window 1 to {{{w}, {h}}}")


# Typed keys can wait seconds behind the page (see the Cmd+T check), so give it time.
HOME_PAGE, end = None, time.time() + 10
while HOME_PAGE is None and time.time() < end:
    time.sleep(0.2)
    HOME_PAGE = page_box()
check("the one-colour test page loads", HOME_PAGE is not None)


def resizing():
    # A live resize by the corner: in every frame the page should end where the frame starts.
    x1, y1 = PX + W - 2, PY + H - 2
    desk.move(x1, y1, 0.4)
    desk.press()
    time.sleep(0.2)
    torn = []
    for i in range(1, 31):
        desk.move(x1 + 8 * i, y1 + 3 * i, 0.0)
        desk.wait_frame(1.0)
        box = page_box()
        # The frame's right end on one row, looking no further right than the pointer: the
        # desktop picture can have the frame's colour in it.
        row = np.nonzero(near(crop(desk.image(), PX, PY + 300, x1 + 8 * i + 10 - PX, 1), FRAME, 12)[0])[0]
        frame_right = PX + (row.max() + 1) / desk.scale if len(row) else None
        if i == 15:
            shot("live-resize")
        if box is None or frame_right is None or not 0 <= frame_right - box[2] <= INSET[2]:
            torn.append((i, box, frame_right))
        time.sleep(0.03)
    desk.release()
    time.sleep(0.6)
    check("a live resize keeps the page against the frame in every frame", not torn, f"{len(torn)} of 30 frames off: {torn[:3]}")
    set_window(home)

    # A resize from outside the app, as window managers and tiling do: there's no animation.
    set_window((PX, PY, W - 200, H - 150))
    time.sleep(1.5)
    boxes, win = page_timeline(lambda: resize_from_outside(W, H), 4)
    at = in_place_at(boxes, win)
    shot("resized-from-outside")
    check("after a resize from outside the app, the page fills its new place within 0.5 s",
          at is not None and at <= 0.5, f"in place after {at} s, window {win}, page at 0.2 s {next((b for t, b in boxes if t >= 0.2), None)}")
    set_window(home)

    # Zoom, and back.
    boxes, win = page_timeline(lambda: desk.dbl(PX + gap, PY + 14), 4)
    at = in_place_at(boxes, win)
    check("after zoom, the page fills its new place within 2 s", at is not None and at <= 2, f"in place after {at} s, window {win}")
    boxes, win = page_timeline(lambda: desk.dbl(win[0] + gap, win[1] + 14), 4)
    at = in_place_at(boxes, win)
    check("after zooming back, the page fills its place within 2 s", at is not None and at <= 2, f"in place after {at} s, window {win}")
    set_window(home)

    # Leaving full screen.
    desk.click(PX + L["zoom"][0], PY + L["zoom"][1])
    time.sleep(ANIMATION)
    target = shown_green_button("resize")
    if target is not None:
        boxes, win = page_timeline(lambda: desk.click(*target), 5)
        desk.move(SCREEN[0] / 2, SCREEN[1] / 2, 1.0)  # Off the green button, as in leave_full_screen.
        at = in_place_at(boxes, win)
        shot("after-full-screen")
        check("after leaving full screen, the page fills its place within 2 s", at is not None and at <= 2,
              f"in place after {at} s, window {win}, page at 1 s {next((b for t, b in boxes if t >= 1), None)}")
    else:
        check("after leaving full screen, the page fills its place within 2 s", False, "no green button to leave by")
    if window() != home:
        guest("/usr/bin/osascript", "-e",
              f'tell application "System Events" to tell (first process whose bundle identifier is "{BUNDLE_ID}") '
              'to set value of attribute "AXFullScreen" of window 1 to false')
        time.sleep(ANIMATION)
    set_window(home)


if HOME_PAGE is not None:
    INSET = (HOME_PAGE[0] - PX, HOME_PAGE[1] - PY, PX + W - HOME_PAGE[2], PY + H - HOME_PAGE[3])
    print(f"the page sits at {HOME_PAGE}, inset {INSET} from the window", flush=True)
    resizing()
set_window(home)


# Tabs on top, from a new launch: leaving full screen above has left the shell deaf to
# clicks (docs/vm-testing.md, bug 2), and nothing below should fail for that.
quit_app()
fresh_profile()
time.sleep(1)
launch()
time.sleep(1.5)
if window() != home:
    set_window(home)
type_address(ALPHA)
until(address, lambda a: changed(a, example_at) < 0.01)


def tabs_on_top(img):
    """Whether the tabs are on top: the sidebar's place shows the page, not the bar colour. The
    strip along the top is the bar colour in both layouts, so it can't tell them apart."""
    return float(np.mean(near(crop(img, PX + 8, PY + 300, 180, 200), BAR))) < 0.2


def switch_layout(rect, to_top, name):
    """Clicks the layout button and waits up to 5 s for the tabs to move, timing it, so a
    click the app takes late fails only this check and not the ones after it."""
    click_on(rect, right=True)
    start = time.time()
    while time.time() - start < 5 and tabs_on_top(desk.image()) != to_top:
        time.sleep(0.1)
    took = time.time() - start
    moved = tabs_on_top(desk.image()) == to_top
    check(f"the layout button {name} within 1 s", moved and took <= 1,
          f"the tabs moved {took:.1f} s after the click" if moved else "the tabs didn't move in 5 s")
    time.sleep(1)


switch_layout(V["layout"], True, "puts the tabs on top")
start = time.time()
while time.time() - start < 5 and float(np.mean(near(crop(desk.image(), PX + 8, PY + 300, 180, 200), BAR))) >= 0.2:
    time.sleep(0.1)
took = time.time() - start
check("after the tabs move to the top, the sidebar is gone within 1 s", took <= 1, f"gone after {took:.1f} s")
shot("horizontal")
img = desk.image()
strip = float(np.mean(near(crop(img, PX + W - 200, PY + 6, 150, 20), BAR)))
gone = float(np.mean(near(crop(img, PX + 8, PY + 300, 180, 200), BAR)))
check("the layout button puts the tabs on top", strip > 0.9 and gone < 0.2, f"strip {strip:.2f}, shell colour where the sidebar was {gone:.2f}")
PX0, PY0, PW, PH = T["bounds"]["reported"]
PAGE_H = (PX0 + 56, PY0 + 12, PW - 112, PH - 32)  # An inside part of the page, tabs on top.
content = float(np.mean(near(crop(img, PX + PAGE_H[0], PY + PAGE_H[1], PAGE_H[2], PAGE_H[3]), BAR, 4)))
edge = float(np.mean(near(crop(img, PX + 1, PY + 100, 2, H - 200), FRAME)))
check("tabs on top: shell draws over the page", strip > 0.9 and edge > 0.9 and content < 0.2, f"frame {edge:.2f}, shell colour in page {content:.2f}")
print(f"tabs on top: window buttons {lights(img, home)}", flush=True)

def page_until(want, limit=PAGE_LOAD + 5):
    """The page, tabs on top, once want(page) holds, or as it is after the limit. A click or key
    that lands late (timed by the layout checks) mustn't land on a later step, so each step waits
    for its own result before the next, and a late one can't land on the step after it."""
    end = time.time() + limit
    now = page(PAGE_H)
    while not want(now) and time.time() < end:
        time.sleep(0.3)
        now = page(PAGE_H)
    return now


on_top = page(PAGE_H)
desk.key("cmd+t")
boxed_top = page_until(lambda p: changed(on_top, p) > 0.5)
check("Cmd+T opens the command box, tabs on top", changed(on_top, boxed_top) > 0.5)
desk.type(CHARLIE)
desk.key("return")
# On top a new tab is the last in the strip.
second_tab = page_until(lambda p: changed(on_top, p) > 0.001 and changed(boxed_top, p) > 0.5)
click_on(T["tabs"][0])
check("a click reaches a tab at title-bar height", changed(page_until(lambda p: changed(p, on_top) < 0.01), on_top) < 0.01 and still())
click_on(T["tabs"][1])
page_until(lambda p: changed(p, second_tab) < 0.01)
desk.key("cmd+w")
page_until(lambda p: changed(p, on_top) < 0.01)
click_on(T["field"])
time.sleep(0.4)
desk.type(BRAVO)
desk.key("return")
check("a click reaches the address bar, tabs on top", changed(page_until(lambda p: changed(p, on_top) > 0.001), on_top) > 0.001 and still())
click_on(T["back"])
check("a click reaches the back button, tabs on top", changed(page_until(lambda p: changed(p, on_top) < 0.01), on_top) < 0.01 and still())

STRIP = ("the empty strip", W - (T["w"] - T["strip"][0] - T["strip"][2]) - 60, middle(T["strip"])[1])
TOP_GAP = ("the toolbar's gap after the address field, under the strip", W - (T["w"] - middle(T["gap"])[0]), middle(T["gap"])[1])
for place in (STRIP, TOP_EDGE, TOP_GAP):
    drags(*place, home)
for place in RESIZE_EDGES:
    drags(*place, home, "resizes the window")
zooms(*STRIP, home)
zooms(*TOP_GAP, home)
full_screen("tabs on top, green button", lambda: desk.click(PX + L["zoom"][0], PY + L["zoom"][1]), home, BAR, on_top=True)

switch_layout(T["layout"], False, "brings the tabs back to the side")
start = time.time()
while time.time() - start < 5 and float(np.mean(near(crop(desk.image(), PX + 8, PY + 300, 180, 200), BAR))) <= 0.9:
    time.sleep(0.1)
took = time.time() - start
check("after the tabs move back to the side, the sidebar shows within 1 s", took <= 1, f"shown after {took:.1f} s")
shot("back-to-vertical")
img = desk.image()
check("the layout button brings the tabs back to the side", float(np.mean(near(crop(img, PX + 8, PY + 300, 180, 200), BAR))) > 0.9)

check("Cmd+Q ends the app", quit_app())
window_checks()
move_checks()
state_checks()
drag_image_checks()
page_drag_checks()
page_drag_checks("arshell")
pane_drag_checks()
pane_drag_checks("pbshell")
pane_drag_checks("arshell")
profile_checks()
picker_checks()
workspace_checks()
workspace_delete_checks()
shell_checks()
voiceover_checks()
finished = True
sys.exit(1 if counts()["FAIL"] else 0)
