#!/usr/bin/env python3
"""The basics: one check per area of the whole-browser checklist (Appendix A of the test-suite
research), on the real app, with no display needed. Each check asks for what a browser should
do, so a check fails until its area is built: the result is a map of what is missing.

Each check starts its own app with a fresh profile and pages served on this machine. A check
is ok, FAIL, or NOT WRITTEN with the reason it can't be written yet. The last line counts them.
PB_BIN picks another binary. Exit 1 if any failed.
"""
import json
import os
import re
import signal
import socket
import ssl
import subprocess
import sys
import tempfile
import threading
import time
import traceback
import http.server
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
import drive_first_app as d  # noqa: E402
import web_features  # noqa: E402
from drive_chromedriver import cdp, listening_ports, ws_open, ws_send  # noqa: E402

ROOT = d.ROOT
OUT = os.path.join(ROOT, "build/basics")
d.OUT = OUT
INPUT, VALUE, ROWS, TITLE, READY = d.INPUT, d.VALUE, d.ROWS, d.ACTIVE_ROW_TITLE, d.TAB_READY
# A page's dialog, a sign-in too, as the shell draws it.
DIALOG = "document.querySelector('[role=alertdialog]')"
# Our test list's hosts (core/blocking/testlist.txt, tools/lists/test-*.txt) are all under
# it, RFC 6761's .test, which the checks that use them map to this machine.
LISTED = "blocking.test"
LISTED_HOSTS = f"--host-resolver-rules=MAP *.{LISTED} 127.0.0.1"

results = []  # (area, name, "ok" | "FAIL" | "NOT WRITTEN", detail)
seen = []  # (Host header, path) of every request the pages' server answered


PAGE = {
    "/a": "<title>A</title><p>A",
    "/b": "<title>B</title><p>B",
    "/link": "<title>Link</title><a href=/b style='font-size:40px'>to B</a>",
    "/unload": "<title>Unload</title><body style='height:100vh' onbeforeunload='return \"stay\"'>leave?",
    "/popup": "<title>Popup</title><script>onload=()=>window.open('/b')</script>",
    "/dialog": "<title>ready</title><button id=b style='font-size:40px' onclick=\"document.title='waiting';alert('x');document.title='done'\">go</button>",
    "/file": "<title>ready</title><input id=f type=file style='font-size:40px' oncancel=\"document.title='cancelled'\" onclick=\"document.title='waiting'\">",
    "/perm": "<title>ready</title><button id=b style='font-size:40px' onclick=\"document.title='pending';Notification.requestPermission().then(r=>document.title=r)\">ask</button>",
    "/cam": "<title>ready</title><button id=b style='font-size:40px' onclick=\"document.title='pending';navigator.mediaDevices.getUserMedia({video:true}).then(()=>document.title='granted',e=>document.title=e.name)\">ask</button>",
    "/fs": "<title>ready</title><button id=b style='font-size:40px' onclick=\"document.title='pending';document.documentElement.requestFullscreen().then(()=>document.title='full',e=>document.title=e.name)\">full</button>",
    "/look": "<title>ready</title><button id=b style='font-size:40px' onclick=\"document.title='pending';this.requestPointerLock().then(()=>document.title='held',e=>document.title=e.name)\">look</button><script>document.onpointerlockchange=()=>{if(!document.pointerLockElement)document.title='free'}</script>",
    "/share": "<title>ready</title><button id=b style='font-size:40px' onclick=\"document.title='pending';navigator.mediaDevices.getDisplayMedia({video:true}).then(async s=>{v.srcObject=s;await v.play();document.title='seen '+v.videoWidth+'x'+v.videoHeight+' '+s.getVideoTracks()[0].getSettings().displaySurface},e=>document.title=e.name)\">share</button><video id=v muted></video>",
    "/spell": "<title>Spelling</title><style>input,textarea{display:block;font-size:30px;width:500px}</style><textarea id=t rows=1></textarea><input id=off spellcheck=false><input id=pw type=password><input id=pwon type=password spellcheck=true><input id=shown type=password spellcheck=true onfocus=\"this.type='text'\">",
    "/keys": "<title>Keys</title><body style='height:100vh' onkeydown='event.preventDefault()'>keys",
    "/steal": "<title>Steal</title><input id=i><script>setTimeout(()=>i.focus(),1500)</script>",
    "/download": "<title>Download</title><a id=a style='font-size:40px' href=/dl>file</a>",
    "/find": "<title>Find</title><p style='font-size:40px'>apple pear apple plum apple",
    # H.264 and AAC in MP4, the common web video: MDN's public sample, so no video is kept here.
    "/video": "<title>ready</title><video id=v muted autoplay playsinline width=320 "
              "src='https://interactive-examples.mdn.mozilla.net/media/cc0-videos/flower.mp4'></video>",
    "/cookie": "<title>Cookie</title><script>document.cookie='basics=kept; Max-Age=3600'</script>",
    "/pip": """<title>ready</title><canvas id=c width=64 height=64></canvas><video id=v muted></video>
<button id=b style='font-size:40px' onclick="go()">pip</button><script>
async function go(){document.title='pending';const x=c.getContext('2d');x.fillRect(0,0,64,64);
v.srcObject=c.captureStream();await v.play();
v.requestPictureInPicture().then(()=>document.title='pip',e=>document.title=e.name)}</script>""",
    # Our test list's pages (core/blocking/testlist.txt), served under its hosts and here.
    "/hide": "<title>Hide</title><p class=pb-test-ad id=ad>an ad<p id=plain>not an ad",
    # A class every site hides, there at the load and added a second later, for the watcher;
    # and the class hidden only on hide.blocking.test, which shows here.
    "/generic": """<title>Generic</title><p class=pb-test-generic id=g1>generic<p class=pb-test-ad id=ad>an ad elsewhere
<script>setTimeout(()=>{const p=document.createElement('p');p.className='pb-test-generic';p.id='g2';p.textContent='later';document.body.append(p)},1000)</script>""",
    # The page's own first script keeps in its title what the scriptlet had done before it.
    "/scriptlet": "<title>Scriptlet</title><script>document.title=document.documentElement.dataset.pbTestScriptlet||'not yet'</script>",
    "/unsafe": "<title>Unsafe</title><p>a page the dangerous sites' test lists name",
}


class Pages(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        seen.append((self.headers.get("Host", ""), self.path))
        path = self.path.split("?")[0]
        if self.path.startswith("http://"):  # Asked as a proxy.
            path = "/a"
        if path == "/hf-to":
            # A redirect to the address after ?u=, so a test's http address is no typed one.
            return self.page("", 302, [("Location", self.path.split("?u=", 1)[1])])
        if path == "/slow":
            time.sleep(4)
            return self.page("<title>Slow</title>slow")
        if path == "/auth":
            # Any username and password let the page through; none is a 401 that asks for one.
            if self.headers.get("Authorization", "").startswith("Basic "):
                return self.page("<title>Signed in</title>yes")
            return self.page("<title>Denied</title>no", 401, [("WWW-Authenticate", 'Basic realm="basics"')])
        if path == "/dl":
            return self.page("a file", 200, [("Content-Disposition", f"attachment; filename={DL_NAME}")], "text/plain")
        if path == "/blocked-image":
            return self.page(f"<title>Image</title><img src='http://{d.BLOCKED}:{PORT}/pixel'>")
        if path == "/listed-images":
            # One the test list blocks, and one under it its exception lets through.
            return self.page(f"<title>Images</title><img src='http://ads.{LISTED}:{PORT}/pixel'><img src='http://allowed.ads.{LISTED}:{PORT}/pixel'>")
        if path == "/listed-script":
            # The test list answers it with its stand-in, which marks the root as the scriptlet does.
            return self.page(f"<title>Script</title><script src='http://redirect.{LISTED}:{PORT}/script.js'></script>")
        if path == "/frames":
            # A page with a site of the malware test list in a frame, one its frame is redirected
            # to, one in a frame of a frame, and an unlisted site's, which loads.
            bad, plain = f"http://malware.{LISTED}:{PORT}/framed", f"http://plain.{LISTED}:{PORT}"
            return self.page(f"<title>Frames</title><p>the page around them<br><iframe src='{bad}?straight'></iframe>"
                             f"<iframe src='{plain}/hf-to?u={bad}?redirected'></iframe>"
                             f"<iframe src='{plain}/frame-in-frame'></iframe><iframe src='{plain}/framed?unlisted'></iframe>")
        if path == "/frame-in-frame":
            return self.page(f"<title>Inner</title><iframe src='http://malware.{LISTED}:{PORT}/framed?nested'></iframe>")
        self.page(PAGE.get(path, "<title>Pages</title>"))

    def page(self, body, status=200, headers=(), kind="text/html"):
        b = (("<!doctype html>" if kind == "text/html" else "") + body).encode()
        self.send_response(status)
        for k, v in headers:
            self.send_header(k, v)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(b)))
        self.end_headers()
        self.wfile.write(b)

    def log_message(self, *args):
        pass


def serve(server):
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server.server_port


DL_NAME = f"pb-basics-{os.getpid()}.txt"
PORT = serve(http.server.ThreadingHTTPServer(("127.0.0.1", 0), Pages))
P = f"http://127.0.0.1:{PORT}"

# The same pages over https with a self-signed certificate, for the certificate error.
_certs = tempfile.mkdtemp(prefix="pb-basics-cert-")
subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "2", "-subj", "/CN=127.0.0.1",
                "-keyout", f"{_certs}/key.pem", "-out", f"{_certs}/cert.pem"], capture_output=True, check=True)
_https = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Pages)
_ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
_ctx.load_cert_chain(f"{_certs}/cert.pem", f"{_certs}/key.pem")
_https.socket = _ctx.wrap_socket(_https.socket, server_side=True)
HTTPS = f"https://127.0.0.1:{serve(_https)}"

# HTTPS first (docs/https-first.md): secure.example.com has https, with a certificate for it the
# app is told to trust by its key (--ignore-certificate-errors-spki-list), and old.example.com
# has only http; both are this machine, their ports 80 and 443 mapped to the servers here.
subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "2", "-subj", "/CN=secure.example.com",
                "-addext", "subjectAltName=DNS:secure.example.com", "-keyout", f"{_certs}/hf-key.pem", "-out", f"{_certs}/hf-cert.pem"],
               capture_output=True, check=True)
_hf = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Pages)
_hf_ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
_hf_ctx.load_cert_chain(f"{_certs}/hf-cert.pem", f"{_certs}/hf-key.pem")
_hf.socket = _hf_ctx.wrap_socket(_hf.socket, server_side=True)
HF_PORT = serve(_hf)
_hf_spki = subprocess.run(f"openssl x509 -in {_certs}/hf-cert.pem -pubkey -noout | openssl pkey -pubin -outform der | openssl dgst -sha256 -binary | base64",
                          shell=True, capture_output=True, text=True, check=True).stdout.strip()


def closed_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


def start(extra=(), profile=None, prefs=None):
    """Starts the app on profile, a new one when None, with prefs written as its prefs.json
    first, as the person's choices are kept."""
    profile = profile or tempfile.mkdtemp(prefix="pb-basics-")
    if prefs:
        with open(os.path.join(profile, "prefs.json"), "w") as f:
            json.dump(prefs, f)
    return d.App(profile, extra)


def ready(app):
    time.sleep(0.5)


def go(app, url, wait=True):
    """Types a URL into the address bar and presses enter; waits for the load unless told not to.
    In a window with no tabs, as Standard's is at the start, the address opens one."""
    d.focus_bar(app)
    app.cmd("type", url)
    app.wait(f"{VALUE}==={json.dumps(url)}")
    app.cmd("key", "enter")
    if wait:
        loads(app)


def loads(app):
    """Waits for the load in the tab the window shows, once it shows one: the driver's page
    commands have no page before."""
    time.sleep(0.3)
    deadline = time.time() + 30
    while not json.loads(app.cmd("visible")):
        if time.time() > deadline:
            raise TimeoutError("the window never showed a tab")
        time.sleep(0.05)
    app.wait(READY, 30)
    time.sleep(0.3)


def new_tab(app, url, wait=True):
    """Opens url in a new tab as a person does on Standard, which takes New Tab: Cmd+T opens its
    command box, and the address typed there with Enter makes the tab. Waits for the load
    unless told not to."""
    n = app.js(ROWS)
    app.cmd("key", "cmd+t")
    app.wait(d.BOX_FOCUSED, 10)
    app.cmd("type", url)
    app.wait(f"{d.BOX}.value==={json.dumps(url)}")
    app.cmd("key", "enter")
    app.wait(f"{ROWS}=={n + 1}")
    if wait:
        loads(app)


def title(app):
    return app.js(TITLE)


def page_text(app):
    return app.js("document.body?document.body.innerText:''", page=True)


def devtools(profile):
    """The DevTools port the app wrote into its profile."""
    path = os.path.join(profile, "DevToolsActivePort")
    deadline = time.time() + 10
    while not os.path.exists(path):
        if time.time() > deadline:
            raise TimeoutError("no DevToolsActivePort")
        time.sleep(0.1)
    return int(open(path).read().split()[0])


def page_socket(port, url_part):
    targets = json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list"))
    target = next(t for t in targets if t["type"] == "page" and url_part in t["url"])
    return ws_open(target["webSocketDebuggerUrl"])[0]


def cdp_click(s, x, y, button="left", modifiers=0):
    for i, kind in enumerate(("mousePressed", "mouseReleased")):
        cdp(s, 10 + i, "Input.dispatchMouseEvent", {"type": kind, "x": x, "y": y, "button": button, "clickCount": 1, "modifiers": modifiers})


def middle(app, selector):
    return app.js(f"(()=>{{const r=document.querySelector({json.dumps(selector)}).getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]}})()", page=True)


# The block lists (docs/blocking.md). The app fetches the signed lists from our lists release
# after the start-up wait, compiles them and loads them. Our own test lists, catalog.json's
# group test, are there but off unless turned on.
LISTS_WAIT = 90  # Seconds the lists may take to arrive and load.
with open(os.path.join(ROOT, "core/blocking/catalog.json")) as _f:
    _CATALOGUE = json.load(_f)
# The person's choices, as prefs.json keeps them: Block ads and Warn before dangerous sites on,
# the test group's lists on and every other list off, so only ours are fetched.
TEST_LISTS = {"blockAds": True, "warnDangerous": True,
              "lists": {l["id"]: l["group"] == "test" for l in _CATALOGUE["lists"]}}
# What each of them loads as: the network blocker's group test, and each safe list on its own.
TEST_UNITS = {"test"} | {l["id"] for l in _CATALOGUE["lists"] if l["group"] == "test" and l["id"].endswith(("-malware", "-phishing"))}


def test_lists(fn):
    """Marks a check whose app starts with the test lists turned on, and which may take
    LISTS_WAIT longer than another."""
    fn.prefs = TEST_LISTS
    fn.longer = LISTS_WAIT
    return fn


def lists_arrived(app, units=TEST_UNITS):
    """Waits for the test lists to arrive and load. Go says in the timeline as it compiles
    each unit, the safe lists, then the network group test, the catalogue's last, and only
    then hands the safe lists to the navigation gate, so a moment is given after the last."""
    since, have, errors = 0, set(), []
    deadline = time.time() + LISTS_WAIT
    while time.time() < deadline:
        entries = json.loads(app.cmd("timeline", since))["result"]["entries"] or []
        for e in entries:
            text = e.get("text", "")
            m = re.match(r"blocking: (\S+) (compiled from|loaded from) ", text)
            if m:
                have.add(m.group(1))
            elif e.get("kind") == "error" and text.startswith("blocking: "):
                errors.append(text)
            since = max(since, e.get("seq", 0))
        if units <= have:
            time.sleep(0.3)
            return
        time.sleep(0.5)
    raise TimeoutError(f"the test lists didn't load in {LISTS_WAIT} s: loaded {sorted(have)}, errors {errors[-3:]}")


def active_tab(app):
    """Go's active tab, as ProjectB.getTabs answers: its notice, its adsBlocked count."""
    r = json.loads(app.cmd("projectb", "getTabs", "{}"))["result"]
    return next((t for t in r["tabs"] if t["id"] == r["active"]), {})


def shown(app, selector):
    """Whether an element of the page is there and drawn, not display none."""
    return app.js(f"(e=>!!e&&getComputedStyle(e).display!=='none')(document.querySelector({json.dumps(selector)}))", page=True)


def wait_for(f, timeout):
    """Polls f until it is truthy or timeout seconds pass; its last answer."""
    deadline = time.time() + timeout
    while True:
        got = f()
        if got or time.time() > deadline:
            return got
        time.sleep(0.1)


# One function per area: it returns (ok, detail), or NOT WRITTEN via not_written().
class NotWritten(Exception):
    pass


def not_written(reason):
    raise NotWritten(reason)


def a01(app):
    go(app, P + "/a")
    new_tab(app, P + "/unload")
    d.page_click(app, "body")
    app.cmd("key", "cmd+w")
    time.sleep(1.5)
    return app.js(ROWS) == 2, "the tab closed without asking"


def a02(app):
    go(app, P + "/a")
    new_tab(app, P + "/slow", wait=False)
    time.sleep(0.5)
    app.cmd("key", "cmd+w")
    time.sleep(1.5)
    return app.js(ROWS) == 1, app.js(ROWS)


def a03(app):
    go(app, P + "/slow", wait=False)
    time.sleep(0.5)
    go(app, P + "/b")
    time.sleep(4.5)
    return title(app) == "B" and app.js(VALUE).endswith("/b"), (title(app), app.js(VALUE))


def a04(app):
    go(app, P + "/a")
    go(app, P + "/b")
    app.cmd("key", "cmd+[")
    time.sleep(1.5)
    back = title(app)
    app.cmd("key", "cmd+]")
    time.sleep(1.5)
    return back == "A" and title(app) == "B", (back, title(app))


def a05(app):
    go(app, P + "/link")
    s = page_socket(devtools(app.profile), "/link")
    x, y = middle(app, "a")
    cdp_click(s, x, y, modifiers=4)  # Cmd.
    time.sleep(1.5)
    return app.js(ROWS) == 2 and title(app) == "Link", (app.js(ROWS), title(app))


def a06(app):
    go(app, P + "/popup")
    time.sleep(1.5)
    return app.js(ROWS) == 1, f"{app.js(ROWS)} tabs: the popup opened without a click"


# What the shell's notice over the page says, '' with none, and its button named name, pressed.
NOTICE = "(document.querySelector('[role=alert]')||{innerText:''}).innerText"
PRESS = """(() => {{ const b = [...document.querySelectorAll('[role=alert] button')].find((b) => b.textContent.trim() === {name}); if (b) b.click(); return !!b; }})()"""


# Whether a warning's Open anyway shows: it is behind Details, whose room is kept while closed.
WAY = """[...document.querySelectorAll('[role=alert] button')].some((b) => b.textContent.trim() === 'Open anyway' && getComputedStyle(b).visibility === 'visible')"""


def way_past(app):
    """Opens the shown warning's Details and presses Open anyway in it; what is wrong, or ""."""
    if app.js(WAY):
        return "the warning shows Open anyway before its Details is opened"
    if not app.js(PRESS.format(name=json.dumps("Details"))):
        return "the warning offers no Details"
    if not wait_for(lambda: app.js(WAY), 5):
        return "the warning's Details offers no Open anyway"
    app.js(PRESS.format(name=json.dumps("Open anyway")))
    return ""


def a07(app):
    go(app, f"http://127.0.0.1:{closed_port()}/", wait=False)
    time.sleep(1.5)
    said = app.js(NOTICE)
    return "Can't reach" in said and "Try again" in said, f"the failed load shows {said!r} over an empty page"


def a08(app):
    go(app, f"http://user:secret@127.0.0.1:{PORT}/a")
    value = app.js(VALUE)
    return "secret" not in value, value


def a09(app):
    go(app, P + "/a")
    shown = app.js("!!document.querySelector('[aria-label*=secure i],[title*=secure i]')")
    return shown, "nothing in the shell says the http page isn't secure"


def a10(app):
    go(app, HTTPS + "/a", wait=False)
    time.sleep(1.5)
    said = app.js(NOTICE)
    if "certificate" not in said:
        return False, f"a self-signed certificate shows {said!r} over an empty page"
    offered = way_past(app)
    if offered:
        return False, offered
    for _ in range(30):
        if title(app) == "A":
            return app.js(NOTICE) == "", "the warning stayed over the page"
        time.sleep(0.1)
    return False, f"Open anyway left {title(app)!r}"


def a11(app):
    not_written("needs a test client certificate in the login keychain")


def a12(app):
    # The page waits while the browser asks, so its load doesn't finish until signed in.
    go(app, P + "/auth", wait=False)
    asked = "!!(" + DIALOG + "&&" + DIALOG + ".querySelector('input[type=password]'))"
    try:
        app.wait(asked, 10)
    except Exception:
        return False, f"the 401 page showed without asking for a password (title {title(app)!r})"
    d.click(app, "[role=alertdialog] input[type=text]")
    app.cmd("type", "basics")
    app.cmd("key", "tab")
    app.cmd("type", "secret")
    app.cmd("key", "enter")
    app.wait(READY, 30)
    return title(app) == "Signed in", f"signing in didn't reach the page (title {title(app)!r})"


def a13(app):
    go(app, P + "/dialog")
    d.page_click(app, "#b")
    time.sleep(1)
    return title(app) == "waiting", f"alert returned at once (title {title(app)!r})"


def a14(app):
    go(app, P + "/file")
    d.page_click(app, "#f")
    time.sleep(1.5)
    return title(app) == "waiting", f"no file chooser (title {title(app)!r})"


def a15(app):
    # Go keeps the finished downloads in the profile's downloads.json, with where each went:
    # the run's own folder, drive_first_app's DOWNLOADS, never the user's Downloads folder,
    # which waits on a macOS privacy prompt no one is there to answer.
    go(app, P + "/download")
    d.page_click(app, "#a")
    listed = os.path.join(app.profile, "downloads.json")
    deadline = time.time() + 8
    done = []
    while time.time() < deadline and not done:
        try:
            with open(listed) as f:
                done = [x for x in json.load(f)["downloads"] if x["name"].startswith(DL_NAME.split(".")[0]) and x["state"] == "done"]
        except (OSError, ValueError, KeyError):
            pass
        time.sleep(0.3)
    asked = any(p.startswith("/dl") for _, p in seen)
    return bool(done), f"no download finished{'' if asked else ', and the link was never fetched'}"


# The shell's prompt's button named name, pressed, as a person would answer it.
ALLOW = """(() => {{ const b = [...document.querySelectorAll('[role=dialog] button')].find((b) => b.textContent.trim() === {name}); if (b) b.click(); return !!b; }})()"""


def asked(app, allow):
    """Whether the page waits on a prompt in the shell, and gets its answer once allowed."""
    if title(app) != "pending":
        return False, f"no prompt, the answer was {title(app)!r}"
    if not app.js(ALLOW.format(name=json.dumps(allow))):
        return False, "the page waits, but the shell shows no prompt with " + allow
    for _ in range(30):
        if title(app) == "granted":
            return True, ""
        time.sleep(0.1)
    return False, f"{allow} answered {title(app)!r}"


def a16(app):
    go(app, P + "/perm")
    d.page_click(app, "#b")
    time.sleep(1.5)
    return asked(app, "Allow")


def a17(app):
    go(app, P + "/cam")
    d.page_click(app, "#b")
    time.sleep(1.5)
    return asked(app, "Allow this time")


def a18(app):
    go(app, P + "/fs")
    d.page_click(app, "#b")
    time.sleep(2)
    got = title(app)
    # macOS can keep the empty full-screen Space of an app that ends in full screen in front,
    # and every other window of the desktop is out of sight then.
    app.js("(document.fullscreenElement && document.exitFullscreen(), 0)", page=True)
    app.wait("!document.fullscreenElement", 5, page=True)
    time.sleep(2)
    return got == "full", f"requestFullscreen gave {got!r}"


def a54(app):
    go(app, P + "/look")
    # No press: a page can't take the mouse as it likes.
    app.js("(b.requestPointerLock().then(()=>document.title='held',e=>document.title=e.name),0)", page=True)
    time.sleep(1)
    unasked = title(app)
    d.page_click(app, "#b")
    time.sleep(1)
    held = title(app)
    app.cmd("key", "escape")
    time.sleep(1)
    return unasked != "held" and held == "held" and title(app) == "free", f"with no press {unasked!r}, after one {held!r}, after Escape {title(app)!r}"


def a55(app):
    go(app, P + "/share")
    d.page_click(app, "#b")
    time.sleep(4)
    got = title(app)
    return re.fullmatch(r"seen [1-9]\d+x[1-9]\d+ window", got) is not None, f"getDisplayMedia gave {got!r}"


def a56(app):
    # macOS's own checker, so its own words: only that it offers the plain one for "wrold".
    go(app, P + "/spell")
    rows = "[...document.querySelectorAll('[role=menu] [role^=menuitem]')].map(e=>e.textContent.trim())"
    said = []
    for field, words, wanted in (("t", "hello ", False), ("t", "wrold ", True), ("off", "wrold ", False), ("pw", "wrold ", False), ("pwon", "wrold ", False), ("shown", "wrold ", False)):
        # A press first: Blink checks no field that only a script put the cursor in.
        app.js(f"({field}.value='',{field}.style.width='',0)", page=True)
        d.page_click(app, "#" + field)
        app.cmd("type", words)
        # The checker runs once the page is idle.
        time.sleep(3)
        # On the word: a press there is on its first letters, not on the field's middle.
        app.js(f"({field}.style.width='110px',{field}.style.height='',0)", page=True)
        d.page_click(app, "#" + field, "rightclick")
        app.wait(f"{rows}.length>0", 5)
        menu = app.js(rows)
        at = next((i for i, r in enumerate(menu) if r.startswith("Undo")), None)
        above = menu[:at]
        said.append(f"{field} {words.strip()}: {above}")
        if not wanted:
            app.cmd("key", "escape")
            # A password field has rows of its own there, Generate password's.
            if {"world", "No Suggestions"} & set(above):
                return False, f"not the usual menu: {'; '.join(said)}"
        elif "world" not in above:
            return False, f"no 'world' over the usual rows: {menu}"
        else:
            app.js("([...document.querySelectorAll('[role=menu] [role^=menuitem]')].find(e=>e.textContent.trim()==='world').click(),0)")
            time.sleep(1)
            if app.js("t.value", page=True).strip() != "world":
                return False, f"'world' chosen, the field has {app.js('t.value', page=True)!r}"
        time.sleep(0.5)
    return True, "; ".join(said)


def a57(app):
    """macOS answers about a word on its own time. An answer dropped as the app ended was fatal
    to mojo (engine/browser/spelling.cc): 12 quits of 25 crashed with the answer held until 12
    to 32 ms after the quit, and 1 of 25 with nothing held. So the checker is stopped while
    a word is typed, and goes on as the app ends. It is the whole Mac's, not the app's: other apps
    get no spelling for that second."""
    checker = lambda what: subprocess.run(["killall", what, "AppleSpell"], capture_output=True)
    codes = []
    for after in (0.013, 0.013, 0.02, 0.02, 0.025, 0.03, 0.013, 0.025):
        app = start([P + "/spell"])
        app.wait("t.id==='t'", page=True)
        d.page_click(app, "#t")
        # Lets it go even if this run is killed.
        later = subprocess.Popen(["sh", "-c", "sleep 10; killall -CONT AppleSpell"])
        try:
            checker("-STOP")
            app.cmd("type", "wrold recieve ")
            time.sleep(0.8)
            app.cmd("close")
            time.sleep(after)
        finally:
            checker("-CONT")
            later.kill()
        codes.append(app.proc.wait(timeout=20))
        d.App.running.remove(app)
    return not any(codes), f"exit codes {codes}"


a57.longer = 60


def a19(app):
    # Cmd+T reaching the shell makes a new tab, with Standard's command box on it: two tabs,
    # the page's and the new one (every window has a tab, docs/todo.md, 2026-11-18).
    go(app, P + "/keys")
    d.page_click(app, "body")
    time.sleep(0.3)
    app.cmd("key", "cmd+t")
    try:
        app.wait(d.BOX_FOCUSED, 3)
    except TimeoutError:
        return False, "a page that swallows keys kept Cmd+T from opening the command box"
    return app.js(ROWS) == 2, f"Cmd+T opened the command box and {app.js(ROWS)} tabs, not 2"


def a20(app):
    go(app, P + "/steal")
    d.focus_bar(app)
    app.cmd("type", "x")
    time.sleep(2)
    app.cmd("type", "yz")
    time.sleep(0.3)
    value = app.js(VALUE)
    return value.endswith("xyz"), f"the page took focus mid-typing, the bar holds {value!r}"


def a21(app):
    go(app, P + "/a")
    window = json.loads(app.cmd("bounds"))
    page, top = app.cmd("hit", 600, 300), app.cmd("hit", app.js("window.innerWidth") - 6, d.BAR_Y)
    return page == "page" and top == "frame", (page, top, window.get("reported"))


def a22(app):
    # On a link: Go leaves a right-click on plain text to content, by design.
    go(app, P + "/link")
    s = page_socket(devtools(app.profile), "/link")
    x, y = app.js("(r => [r.x + r.width / 2, r.y + r.height / 2])(document.querySelector('a').getBoundingClientRect())", page=True)
    cdp_click(s, x, y, button="right")
    time.sleep(1)
    shown = app.js("!!document.querySelector('[role=menu]')")
    asked = json.loads(app.cmd("stats")).get("hooks", {}).get("engine.ContextMenu", 0)
    return shown, f"no menu in the shell after a right-click on a link; Go was asked {asked} time(s)"


def a23(app):
    port = devtools(app.profile)
    version = json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/version"))
    s = ws_open(version["webSocketDebuggerUrl"])[0]
    r = cdp(s, 1, "Target.createBrowserContext")
    return "result" in r, r.get("error")


def a24(app):
    go(app, P + "/cookie")
    app.close()
    again = start(profile=app.profile)
    try:
        ready(again)
        go(again, P + "/a")
        cookie = again.js("document.cookie", page=True)
    finally:
        again.close()
    return "basics=kept" in cookie, repr(cookie)


def a25(app):
    go(app, P + "/a")
    app.js("location.href='chrome://shell/pbshell/'", page=True)
    time.sleep(1.5)
    href = app.js("location.href", page=True)
    return not href.startswith("chrome://shell"), href


def a26(app):
    seen.clear()
    go(app, "http://proxied.test/a")
    time.sleep(0.5)
    through = [p for _, p in seen if p.startswith("http://proxied.test")]
    return bool(through), "the request didn't go through --proxy-server"


def a27(app):
    seen.clear()
    go(app, P + "/blocked-image")
    time.sleep(1.5)
    leaked = [h for h, _ in seen if h.startswith(d.BLOCKED)]
    return not leaked, f"an image from the blocked host {d.BLOCKED} was fetched"


def unsafe_site(app, kind, says):
    """A page our test list for kind names: Go refuses it before any request and the tab's
    notice is unsafe, "<host> <says>", with Go back, or Close tab where there is nothing to go
    back to; the shell shows it, and
    the Open anyway in its Details loads the page. Nothing is sent anywhere: the lists are on the device."""
    lists_arrived(app)
    go(app, P + "/a")
    host = f"{kind}.{LISTED}"
    seen.clear()
    go(app, f"http://{host}:{PORT}/unsafe", wait=False)
    notice = wait_for(lambda: active_tab(app).get("notice"), 10) or {}
    asked = [p for h, p in seen if h.startswith(host)]
    if notice.get("kind") != "unsafe":
        return False, f"{host} opened with no warning: notice {notice}, the server was asked for {asked}"
    if asked:
        return False, f"the warning came after the page's server was asked for {asked}"
    actions = [(a["id"], bool(a.get("primary"))) for a in notice["actions"]]
    if not (notice["title"].startswith(host) and notice["title"].endswith(says)) or actions not in ([("back", True)], [("close", True)]) or [a["id"] for a in (notice.get("more") or {}).get("actions", [])] != ["proceed"]:
        return False, f"the notice is {notice['title']!r} with {actions}"
    said = wait_for(lambda: app.js(NOTICE), 5)
    if notice["title"] not in said:
        return False, f"Go's notice is {notice['title']!r}, the shell shows {said!r}"
    offered = way_past(app)
    if offered:
        return False, f"{offered}: {said!r}"
    opened = wait_for(lambda: title(app) == "Unsafe" and not active_tab(app).get("notice"), 15)
    return opened and any(h.startswith(host) for h, _ in seen), f"Open anyway left {title(app)!r}, notice {active_tab(app).get('notice')}"


@test_lists
def a28(app):
    return unsafe_site(app, "malware", " may harm your device")


def listed_frames(app, units):
    """A page with a site our malware test list names in a frame, straight, by a redirect and in
    a frame of a frame: none is asked for, the frames beside them load, and the page around them
    stays, with no notice of the tab's. Once the person opened the site anyway in a tab, its
    frames load in its own pages, and are still stopped in another site's."""
    lists_arrived(app, units)
    seen.clear()
    go(app, P + "/frames")
    framed = lambda host: sorted(p.split("?", 1)[1] for h, p in seen if h.startswith(host) and p.startswith("/framed?"))
    bad, plain = f"malware.{LISTED}", f"plain.{LISTED}"
    if not wait_for(lambda: framed(plain) == ["unlisted"] and any(p == "/frame-in-frame" for _, p in seen), 15):
        return False, f"the frames of a site no list names didn't load: {seen}"
    time.sleep(2)
    if framed(bad):
        return False, f"{bad} was loaded in frames: {framed(bad)}"
    if title(app) != "Frames" or active_tab(app).get("notice"):
        return False, f"the page around them went: {title(app)!r}, notice {active_tab(app).get('notice')}"
    go(app, f"http://{bad}:{PORT}/unsafe", wait=False)
    if not wait_for(lambda: active_tab(app).get("notice"), 10) or not app.js(PRESS.format(name=json.dumps("Open anyway"))):
        return False, f"no warning with Open anyway in a tab: {active_tab(app).get('notice')}"
    wait_for(lambda: title(app) == "Unsafe", 15)
    seen.clear()
    go(app, f"http://{bad}:{PORT}/frames")
    if not wait_for(lambda: framed(bad) == ["nested", "redirected", "straight"], 15):
        return False, f"opened anyway in a tab, the frames loaded in its own page are {framed(bad)}"
    seen.clear()
    go(app, P + "/frames")
    if not wait_for(lambda: framed(plain) == ["unlisted"] and any(p == "/frame-in-frame" for _, p in seen), 15):
        return False, f"the second time, the frames of a site no list names didn't load: {seen}"
    time.sleep(2)
    return not framed(bad), f"opened anyway in a tab, it was loaded in another site's page: {framed(bad)}"


@test_lists
def a51(app):
    return listed_frames(app, TEST_UNITS)


def a52(app):
    return listed_frames(app, TEST_UNITS - {"test"})


a52.prefs, a52.longer = TEST_LISTS | {"blockAds": False}, LISTS_WAIT


def listed_downloads(app):
    """The downloads list as downloads.json has it, newest first: (what it says, its address)."""
    for root, _, files in os.walk(app.profile):
        if "downloads.json" in files:
            with open(os.path.join(root, "downloads.json")) as f:
                return [(x.get("stopped") or x["state"], x["url"]) for x in json.load(f)["downloads"]]
    return []


@test_lists
def a53(app):
    """A file of a site our malware test list names isn't saved, however its download starts. One
    the person starts from a link (Option-click), straight, redirected to the site or through it,
    is listed as stopped. A page can't start one itself: its own link with the download attribute,
    pressed by its script, once or ten times, redirected to the site or through it, in a frame
    too, or a link to a new tab, saves nothing, and the tab's or the frame's notice stands for it.
    Opened anyway in a tab, the site's file is saved."""
    lists_arrived(app)
    bad, plain = f"http://malware.{LISTED}:{PORT}", f"http://plain.{LISTED}:{PORT}"
    to = lambda name: f"{plain}/hf-to?u={bad}/dl?{name}"
    through = f"{plain}/hf-to?u={bad}/hf-to?u={plain}/dl?through"
    link = lambda href, more="": f"<title>Get</title><a id=a href='{href}' style='font-size:40px' {more}>file</a>"
    saved = lambda: [x for x in listed_downloads(app) if not x[0].endswith(" may harm your device")]
    for name, href in (("straight", f"{bad}/dl?straight"), ("redirected", to("redirected")), ("through", through)):
        PAGE["/get-" + name] = link(href)
        go(app, f"{plain}/get-{name}")
        before = len(listed_downloads(app))
        x, y = middle(app, "a")
        cdp_click(page_socket(devtools(app.profile), f"/get-{name}"), x, y, modifiers=1)  # Option.
        if not wait_for(lambda: len(listed_downloads(app)) > before, 10) or saved():
            return False, f"Option-click, {name}: the list says {listed_downloads(app)}"
    rows = len(listed_downloads(app))
    press = "<script>setTimeout(()=>{for(let i=0;i<%d;i++)a.click()},300)</script>"
    for name, body in (
        ("once", link(to("once"), "download") + press % 1),
        ("ten", link(to("ten"), "download") + press % 10),
        ("page-through", link(through, "download") + press % 1),
        ("framed", f"<title>Get</title>page<iframe src='{plain}/get-once'></iframe>"),
        ("new-tab", link(f"{bad}/dl?new-tab", "target=_blank")),
    ):
        PAGE["/get-" + name] = body
        go(app, f"{plain}/get-{name}", wait=False)
        if name == "new-tab":
            loads(app)
            d.page_click(app, "#a")
        # A page's second download with no press asks first, and none starts till it's answered:
        # allowed here, so that only the lists stand in its way.
        allowed = wait_for(lambda: app.js(ALLOW.format(name=json.dumps("Allow"))), 2)
        time.sleep(4)
        now = active_tab(app)
        print(f"             {name}: {'asked first, allowed, ' if allowed else ''}notice {(now.get('notice') or {}).get('title')!r}, at {now.get('url')!r}, {len(listed_downloads(app)) - rows} new rows", flush=True)
        if saved() or len(listed_downloads(app)) != rows:
            return False, f"a page's own, {name}: the list says {listed_downloads(app)}"
        if name != "framed" and (now.get("notice") or {}).get("kind") != "unsafe":
            return False, f"a page's own, {name}: no notice says why, the tab is at {now.get('url')!r}"
    # From a page with no notice, so that the one answered is this address's, not the last one's.
    go(app, f"{plain}/a")
    go(app, f"{bad}/dl?accepted", wait=False)
    if not wait_for(lambda: (t := active_tab(app)).get("url", "").endswith("accepted") and (t.get("notice") or {}).get("kind") == "unsafe", 10) or not app.js(PRESS.format(name=json.dumps("Open anyway"))):
        return False, "the file's own address in a tab gave no warning with Open anyway"
    return bool(wait_for(lambda: [x for x in saved() if x[0] == "done"], 15)), f"Open anyway didn't save the file: the tab {active_tab(app)}, asked {[p for _, p in seen if 'accepted' in p]}, the list {listed_downloads(app)}"


def https_first(app, warn):
    """HTTPS first, from a redirect, as a link reaches a site: http://secure.example.com/a
    lands on its https address; http://old.example.com/a, with only http, stops on the http
    notice, Go back first, whose Continue to site loads it over http, its host kept for 15
    days, or with the warning off loads over http with no notice and is kept the same."""
    go(app, P + "/a")
    seen.clear()
    go(app, f"{P}/hf-to?u=http://secure.example.com/a")
    secure = wait_for(lambda: (t := active_tab(app)).get("url") == "https://secure.example.com/a" and not t.get("loading"), 15)
    if not secure or title(app) != "A" or ("secure.example.com", "/a") not in seen:
        return False, f"a site with https: {active_tab(app).get('url')!r}, title {title(app)!r}, asked {seen}"
    go(app, f"{P}/hf-to?u=http://old.example.com/a", wait=False)
    if warn:
        notice = wait_for(lambda: active_tab(app).get("notice"), 15) or {}
        actions = [(a["id"], bool(a.get("primary"))) for a in notice.get("actions", [])]
        if notice.get("kind") != "http" or notice.get("title") != "old.example.com doesn't support a secure connection" or actions != [("back", True), ("proceed", False)]:
            return False, f"a site with only http: notice {notice}, at {active_tab(app).get('url')!r}"
        said = wait_for(lambda: app.js(NOTICE), 5)
        if notice["title"] not in said:
            return False, f"Go's notice is {notice['title']!r}, the shell shows {said!r}"
        if not app.js(PRESS.format(name=json.dumps("Continue to site"))):
            return False, f"the shell's warning offers no Continue to site: {said!r}"
    # Its page committed, not only the address moved to it: the title is the page's.
    loaded = wait_for(lambda: (t := active_tab(app)).get("url") == "http://old.example.com/a" and not t.get("loading") and not t.get("notice")
                      and t.get("httpAllowedUntil") and t.get("connection") == "insecure" and title(app) == "A", 15)
    if not loaded or title(app) != "A":
        return False, f"over http: {active_tab(app)}, title {title(app)!r}"
    kept = json.load(open(os.path.join(app.profile, "https.json")))
    return any("old.example.com" in hosts for hosts in kept.values()), f"https.json is {kept}"


def a49(app):
    return https_first(app, warn=True)


def a50(app):
    return https_first(app, warn=False)


a50.prefs = {"warnHttp": False}


def a29(app):
    go(app, P + "/a")
    send = app.js("typeof (window.chrome&&window.chrome.send)", page=True)
    return send == "undefined", f"chrome.send is {send} in a page"


def a30(app):
    go(app, P + "/a")
    app.cmd("crashpage")
    time.sleep(1)
    app.cmd("key", "cmd+r")
    time.sleep(2)
    return app.js("document.title", page=True) == "A", "the crashed tab didn't come back on reload"


def a31(app):
    """A Go panic crashes the app and is in crash.log. ProjectB.panic, our own DevTools
    command, panics inside Go's hook as a bug would."""
    version = json.load(urllib.request.urlopen(f"http://127.0.0.1:{devtools(app.profile)}/json/version"))
    s = ws_open(version["webSocketDebuggerUrl"])[0]
    # Standard starts with no tab, so the list is empty, but it answers.
    tabs = cdp(s, 1, "ProjectB.getTabs")
    if "tabs" not in tabs.get("result", {}):
        return False, f"ProjectB.getTabs gave {tabs}"
    crashed = time.time()
    ws_send(s, json.dumps({"id": 2, "method": "ProjectB.panic", "params": {}}))
    try:
        code = app.proc.wait(timeout=10)
    except subprocess.TimeoutExpired:
        return False, "the app carried on after a panic"
    d.App.running.remove(app)
    crash = open(os.path.join(app.profile, "crash.log")).read()
    if not os.environ.get("PB_KEEP_CRASH"):  # drive_first_app's plant_reopen_question wants it
        d.forget_planned_crash(crashed)
    return code != 0 and "panic: ProjectB.panic" in crash, f"exit code {code}, crash.log {crash[:120]!r}"


def a32(app):
    go(app, P + "/a")
    new_tab(app, P + "/b")
    time.sleep(1)
    app.proc.kill()
    app.proc.wait()
    d.App.running.remove(app)
    again = start(profile=app.profile)
    try:
        ready(again)
        time.sleep(1)
        rows = again.js(ROWS)
    finally:
        again.close()
    return rows == 2, f"after a crash the app came back with {rows} tab(s)"


def a33(app):
    go(app, P + "/slow", wait=False)
    time.sleep(0.5)
    app.cmd("close")
    try:
        code = app.proc.wait(timeout=5)
    except subprocess.TimeoutExpired:
        return False, "still running 5 s after closing with a load in flight"
    d.App.running.remove(app)
    return code == 0, f"exit code {code}"


def a34(app):
    r = subprocess.run(["go", "-C", os.path.join(ROOT, "core"), "test", "./update"], capture_output=True, text=True)
    return r.returncode == 0, r.stdout[-200:]


def a35(app):
    unnamed = app.js("""[...document.querySelectorAll('button,[role=button],input,[role=tab]')]
        .filter(e=>!(e.getAttribute('aria-label')||e.getAttribute('title')||e.textContent.trim()||e.getAttribute('placeholder')))
        .map(e=>e.outerHTML.slice(0,60))""")
    return not unnamed, unnamed


def a36(app):
    go(app, P + "/pip")
    d.page_click(app, "#b")
    time.sleep(2)
    return title(app) == "pip", f"picture-in-picture gave {title(app)!r}"


def a37(app):
    app.cmd("resize", 1000, 700)
    time.sleep(1)
    width = app.js("innerWidth")
    return width == 1000, width


def a38(app):
    not_written("needs a captive portal simulator; Chrome's detection is its own //chrome code")


def a39(app):
    ports = listening_ports(app.proc.pid)
    file = os.path.exists(os.path.join(app.profile, "DevToolsActivePort"))
    return not ports and not file, (ports, file)


def a40(app):
    go(app, P + "/find")
    app.cmd("key", "cmd+f")
    bar = "document.querySelector('[role=search][aria-label=\\'Find in page\\']')"
    app.wait(f"document.activeElement && document.activeElement.getAttribute('aria-label') === 'Find in page'", 5)
    app.cmd("type", "apple")
    count = lambda: app.js(f"({bar} || {{}}).textContent || ''")
    try:
        app.wait(f"({bar} || {{}}).textContent.includes('1 of 3')", 5)
    except TimeoutError:
        return False, f"typing apple didn't show 1 of 3: the bar says {count()!r}"
    app.cmd("key", "enter")
    try:
        app.wait(f"({bar} || {{}}).textContent.includes('2 of 3')", 5)
    except TimeoutError:
        return False, f"Enter didn't move to 2 of 3: the bar says {count()!r}"
    app.cmd("key", "escape")
    time.sleep(0.5)
    return not app.js(f"!!{bar}"), "Escape left the find bar open"


def a41(app):
    go(app, P + "/video")
    can = app.js("document.getElementById('v').canPlayType('video/mp4; codecs=avc1.42E01E')", page=True)
    try:
        app.wait("(v => v.currentTime > 0.5 && v.readyState === 4 && !v.error)(document.getElementById('v'))", 15, page=True)
        played = True
    except TimeoutError:
        played = False
    error = app.js("(e => e && e.code)(document.getElementById('v').error)", page=True)
    return can in ("probably", "maybe") and played, f"canPlayType {can!r}, played {played}, error {error}"


@test_lists
def a42(app):
    return unsafe_site(app, "phishing", " may be trying to steal your information")


def listed_images(app):
    """Loads a page with an image from ads.blocking.test, which the test list blocks, and one
    from allowed.ads.blocking.test, which its exception lets through, once the lists are in:
    whether each was fetched, and the tab's blocked count."""
    lists_arrived(app)
    seen.clear()
    go(app, P + "/listed-images")
    count = wait_for(lambda: active_tab(app).get("adsBlocked", 0), 5)
    fetched = lambda host: any(h.startswith(host) for h, _ in seen)
    return fetched(f"ads.{LISTED}"), fetched(f"allowed.ads.{LISTED}"), count


@test_lists
def a43(app):
    blocked, _, count = listed_images(app)
    return not blocked and count >= 1, f"the image from ads.{LISTED} was {'fetched' if blocked else 'blocked'}, and the tab counts {count} blocked"


@test_lists
def a44(app):
    blocked, allowed, _ = listed_images(app)
    return allowed and not blocked, f"allowed.ads.{LISTED} fetched {allowed}, ads.{LISTED} fetched {blocked}"


@test_lists
def a45(app):
    # The script's own host is never asked: the stand-in runs in its place.
    lists_arrived(app)
    seen.clear()
    go(app, P + "/listed-script")
    asked = any(h.startswith(f"redirect.{LISTED}") for h, _ in seen)
    ran = app.js("document.documentElement.dataset.pbTestScriptlet||''", page=True)
    return not asked and ran == "ran", f"redirect.{LISTED} was asked {asked}, the stand-in's mark is {ran!r}"


@test_lists
def a46(app):
    lists_arrived(app)
    go(app, f"http://hide.{LISTED}:{PORT}/hide")
    if not wait_for(lambda: not shown(app, "#ad"), 3) or not shown(app, "#plain"):
        return False, f"on hide.{LISTED}, .pb-test-ad shows {shown(app, '#ad')} and the plain paragraph {shown(app, '#plain')}"
    go(app, P + "/generic")
    # The second is added a second after the load, so the watcher sees it later.
    gone = wait_for(lambda: not shown(app, "#g1") and app.js("!!document.getElementById('g2')", page=True) and not shown(app, "#g2"), 5)
    return gone and shown(app, "#ad"), f"on {P}, .pb-test-generic shows {shown(app, '#g1')} and once added later {shown(app, '#g2')}; .pb-test-ad, hidden only on hide.{LISTED}, shows {shown(app, '#ad')}"


@test_lists
def a47(app):
    lists_arrived(app)
    go(app, f"http://scriptlet.{LISTED}:{PORT}/scriptlet")
    ran = app.js("document.documentElement.dataset.pbTestScriptlet||''", page=True)
    first = app.js("document.title", page=True)
    return ran == "ran" and first == "ran", f"the root's data-pb-test-scriptlet is {ran!r}, and the page's first script saw {first!r}"


@test_lists
def a48(app):
    # The site panel's switch, as it sends it; sites.json keeps it once Go has it, and Go has
    # then told the engine.
    lists_arrived(app)
    origin = f"http://hide.{LISTED}:{PORT}"
    go(app, origin + "/hide")
    if not wait_for(lambda: not shown(app, "#ad"), 3):
        return False, "with the blocker on, .pb-test-ad already shows"
    app.js(f"(chrome.send('shell',[{json.dumps(json.dumps({'t': 'setSiteSetting', 'origin': origin, 'kind': 'ads', 'value': 'off'}))}]),1)")

    def kept():
        try:
            return json.load(open(os.path.join(app.profile, "sites.json"))).get(origin, {}).get("ads") == "off"
        except (OSError, ValueError):
            return False
    if not wait_for(kept, 10):
        return False, f"Go never kept ads off for {origin}"
    # Each reload is a fresh page, which the renderers then load with the blocker off.
    for _ in range(3):
        app.cmd("key", "cmd+r")
        loads(app)
        if shown(app, "#ad"):
            return True, ""
    return False, f"with the site's blocker off, .pb-test-ad stays hidden after three reloads"


AREAS = [
    (1, "window lifecycle: a page's beforeunload asks before its tab closes", a01, ()),
    (2, "tab lifecycle: a tab closes while it is still loading", a02, ()),
    (3, "engine ordering: a second navigation during a pending load wins", a03, ()),
    (4, "navigation: back and forward", a04, ()),
    (5, "link dispositions: Cmd+click opens a background tab", a05, ("--remote-debugging-port=0",)),
    (6, "popups: window.open without a click is blocked", a06, ()),
    (7, "load state: a failed load shows an error page", a07, ()),
    (8, "URL display: the address bar hides a URL's password", a08, ()),
    (9, "site identity: an http page is marked not secure", a09, ()),
    (10, "certificate errors: a bad certificate shows a warning page", a10, ()),
    (11, "client certificates: the user picks one", a11, ()),
    (12, "HTTP auth: a 401 asks for a password", a12, ()),
    (13, "JavaScript dialogs: alert waits for the user", a13, ()),
    (14, "file chooser: clicking a file input opens a chooser", a14, ()),
    (15, "downloads: an attachment link saves a file", a15, ()),
    (16, "permissions: a notification request asks the user", a16, ()),
    (17, "camera: getUserMedia asks the user", a17, ("--use-fake-device-for-media-stream",)),
    (18, "page fullscreen: requestFullscreen after a click works", a18, ()),
    (19, "keyboard: Cmd+T reaches the shell when a page swallows keys, and opens a new tab with Standard's command box", a19, ()),
    (20, "focus: a page can't take focus from the address bar while typing", a20, ()),
    (21, "hit-testing: the page and the top row's empty space", a21, ()),
    (22, "context menu: right-click on a link shows a menu", a22, ("--remote-debugging-port=0",)),
    (23, "profiles and contexts: a second browser context", a23, ("--remote-debugging-port=0",)),
    (24, "cookies: a persistent cookie survives a restart", a24, ()),
    (25, "internal pages: a tab can't navigate to chrome://shell/pbshell/", a25, ()),
    (26, "proxy: --proxy-server carries the request", a26, ("--proxy-server=PROXY",)),
    (27, "URL policy: a blocked host's image isn't fetched", a27, ("--host-resolver-rules=MAP blocked.test 127.0.0.1",)),
    (28, "Safe Browsing: a site the malware test list names warns before it is asked, and Open anyway opens it", a28, (LISTED_HOSTS,)),
    (29, "shell bridge: pages have no chrome.send", a29, ()),
    (30, "renderer crash: a crashed tab comes back on reload", a30, ()),
    (31, "Go-side faults: a panic crashes the app and is logged", a31, ("--remote-debugging-port=0",)),
    (32, "session restore: the tabs come back after a crash", a32, ()),
    (33, "shutdown: closing with a load in flight exits cleanly", a33, ()),
    (34, "updates: the updater's own tests", a34, ()),
    (35, "accessibility: every shell control has a name", a35, ()),
    (36, "picture-in-picture: a video enters it", a36, ()),
    (37, "window bounds: a resize reaches the shell", a37, ()),
    (38, "captive portals", a38, ()),
    (39, "DevTools: off unless the switch is given", a39, ()),
    (40, "find in page: Cmd+F counts the matches and Enter moves to the next", a40, ()),
    (41, "video: an H.264 MP4 plays", a41, ()),
    (42, "Safe Browsing: a site the phishing test list names warns before it is asked, and Open anyway opens it", a42, (LISTED_HOSTS,)),
    (43, "block lists: an image the test list blocks isn't fetched, and the tab counts it", a43, (LISTED_HOSTS,)),
    (44, "block lists: an image the test list's exception lets through is fetched", a44, (LISTED_HOSTS,)),
    (45, "block lists: a script the test list redirects is answered with its stand-in", a45, (LISTED_HOSTS,)),
    (46, "block lists: page parts hidden, on their host and on any site, those added later too", a46, (LISTED_HOSTS,)),
    (47, "block lists: the test list's scriptlet runs before the page's own scripts", a47, (LISTED_HOSTS,)),
    (48, "block lists: with the site's blocker off, its page parts show", a48, (LISTED_HOSTS,)),
    (49, "HTTPS first: an http link to a site with https lands on it; a site with only http warns, and Continue to site opens it", a49, ("HF_RULES",)),
    (50, "HTTPS first: with the warning off, a site with only http opens over http with no warning", a50, ("HF_RULES",)),
    (51, "Safe Browsing: a site the malware test list names doesn't load in a frame, straight, redirected or in a frame's frame; opened anyway in a tab, it does in its own pages alone", a51, (LISTED_HOSTS,)),
    (52, "Safe Browsing: nor with Block ads off", a52, (LISTED_HOSTS,)),
    (53, "Safe Browsing: a file of a site the malware test list names isn't saved, and the list says it was stopped", a53, (LISTED_HOSTS, "--remote-debugging-port=0")),
    (54, "mouse look: a page holds the mouse after a press, not before, and Escape frees it", a54, ()),
    (55, "screen sharing: a page gets the window picked in macOS's own picker", a55, ("--use-fake-native-screen-capture-picker",)),
    (56, "spelling: a right click on a misspelt word offers macOS's words over the usual rows, and one chosen takes its place; none in a password field, or one the page turned it off for", a56, ()),
    (57, "spelling: the app ends cleanly with macOS's answer about a word still to come", a57, ()),
]


STUCK = 60  # Seconds a check may take before its area is marked stuck.


def attempt(fn, extra, out):
    extra = [e.replace("PROXY", f"127.0.0.1:{PORT}") for e in extra]
    if "HF_RULES" in extra:
        extra = [e for e in extra if e != "HF_RULES"] + [
            f"--host-resolver-rules=MAP secure.example.com:443 127.0.0.1:{HF_PORT}, MAP secure.example.com:80 127.0.0.1:{PORT}, "
            f"MAP old.example.com:80 127.0.0.1:{PORT}, MAP old.example.com:443 127.0.0.1:{closed_port()}",
            f"--ignore-certificate-errors-spki-list={_hf_spki}"]
    try:
        app = None
        if fn not in (a11, a34, a38, a57):
            app = start(extra, prefs=getattr(fn, "prefs", None))
            app.profile = app.proc.args[1].split("=", 1)[1]
            ready(app)
        ok, detail = fn(app)
        out[:] = ["ok" if ok else "FAIL", detail]
    except NotWritten as e:
        out[:] = ["NOT WRITTEN", str(e)]
    except Exception as e:  # A check that stops early is a failure of its area.
        out[:] = ["FAIL", f"{type(e).__name__}: {e}"]
        traceback.print_exc(file=LOG)


def run(area, name, fn, extra):
    out = []
    t = threading.Thread(target=attempt, args=(fn, extra, out), daemon=True)
    t.start()
    stuck = STUCK + getattr(fn, "longer", 0)
    t.join(stuck)
    if t.is_alive() or not out:
        out = ["FAIL", f"stuck for {stuck} s"]
    # Every app the check started and left running is closed, or killed if it won't close.
    for app in list(d.App.running):
        try:
            app.close()
        except Exception:
            app.proc.kill()
            app.proc.wait()
            if app in d.App.running:
                d.App.running.remove(app)
    status, detail = out
    results.append((area, name, status, detail))
    shown = "" if status == "ok" else f" -> {detail}"
    print(f"{status:<11} {area:>2} {name}{shown}", flush=True)


def registry_disagrees(results):
    """Each web-features row that names a basics check (core/webfeatures/registry.json) and
    says otherwise than it found on this platform: a check that works under a row that says
    the feature doesn't, or one that fails under a row that says it works. Partly and unknown
    rows take either. A row's basics:N was only checked for its spelling, and ten checks
    worked under rows that said quiet or absent."""
    platform = "linux" if d.LINUX else "mac"
    found = {area: status for area, _, status, _ in results}
    wrong = []
    for row in web_features.load():
        status = row["status"][platform]
        for t in row.get("test", []):
            if not t.startswith("basics:") or found.get(int(t[7:])) not in ("ok", "FAIL"):
                continue
            ok = found[int(t[7:])] == "ok"
            if (ok and status not in ("works", "partly", "unknown")) or (not ok and status == "works"):
                wrong.append(f"{row['id']} is {status} on {platform}, but basics {t[7:]} {'works' if ok else 'fails'}")
    return wrong


if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    LOG = open(os.path.join(OUT, "basics.log"), "w")
    only = {int(a) for a in sys.argv[1:]}
    for area, name, fn, extra in AREAS:
        if not only or area in only:
            run(area, name, fn, extra)
    counts = {s: sum(1 for r in results if r[2] == s) for s in ("ok", "FAIL", "NOT WRITTEN")}
    print(f"\nbasics: {counts['ok']} of {len(results)} areas work, {counts['FAIL']} missing, {counts['NOT WRITTEN']} not written yet", flush=True)
    wrong = registry_disagrees(results)
    for w in wrong:
        print(f"REGISTRY   {w}", flush=True)
    d.check_app_logs()
    sys.exit(1 if counts["FAIL"] or wrong or d.failures else 0)
