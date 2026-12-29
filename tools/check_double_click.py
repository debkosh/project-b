#!/usr/bin/env python3
"""check_double_click.py <app> <layouts, comma separated> <rounds each>: real double-clicks in a test Mac on
a page that asks for the camera at the first press, with the second press where Always allow
comes up. None may be answered. Then a calm click, and calm keys, each have to answer."""
import http.server, json, os, subprocess, sys, tempfile, threading, time
os.environ["PB_BIN"] = sys.argv[1] + "/Contents/MacOS/project_b"
sys.path.insert(0, os.path.join(os.getcwd(), "tools"))
import drive_first_app as d
if subprocess.run(["/usr/sbin/sysctl", "-n", "kern.hv_vmm_present"], capture_output=True, text=True).stdout.strip() != "1":
    sys.exit("in a test Mac only")
PAGE = b"""<!doctype html><title>ready</title><body style="margin:0;height:100vh;user-select:none">press fast anywhere<script>
window.presses=0;addEventListener('mousedown',()=>{presses++;if(presses>1)return;document.title='asked';
navigator.mediaDevices.getUserMedia({video:true}).then(()=>document.title='GRANTED',e=>document.title='refused '+e.name)})</script>"""


class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200); self.send_header("Content-Type", "text/html"); self.send_header("Content-Length", str(len(PAGE))); self.end_headers(); self.wfile.write(PAGE)
    def log_message(self, *a): pass


s = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H); threading.Thread(target=s.serve_forever, daemon=True).start()
os.makedirs(d.OUT, exist_ok=True)
BUTTONS = "[...document.querySelectorAll('button')].filter(b=>/^(Always allow|Allow this time|Block|Never allow)/i.test((b.innerText||b.getAttribute('aria-label')||'').trim())&&b.getBoundingClientRect().width)"
deskrig = subprocess.Popen(["deskrig", "input"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, bufsize=1); deskrig.stdout.readline()  # "ready"


def act(line):
    deskrig.stdin.write(line + "\n"); said = deskrig.stdout.readline().strip()
    if said != "ok":
        raise RuntimeError(line + ": " + said)


def title(app): return app.js("document.title", page=True)
def asked(app): return app.js(f"{BUTTONS}.map(b=>{{const r=b.getBoundingClientRect();return [b.innerText.trim(),r.x+r.width/2,r.y+r.height/2]}})")


def fresh(app, n):
    """The page anew, by itself, as not every layout shows an address field."""
    url = f"http://127.0.0.1:{s.server_port}/{n}"
    if n in ("find", "keys"):
        app.cmd("opentab", "", url)
    else:
        app.js(f"location.href={json.dumps(url)};0", page=True)
    def there():
        try:
            return app.js(f"location.href==={json.dumps(url)}&&document.title==='ready'&&document.readyState==='complete'", page=True, timeout=4)
        except Exception:
            return False
    time.sleep(1.2)  # A page asked about while it is being replaced never answers.
    if not until(there, 30):
        raise TimeoutError("the page didn't come: " + url + " " + str(app.js("[location.href,document.title,document.readyState]", page=True)) + " " + str(d.tabs_of(app)["tabs"])[:500])
    time.sleep(1.2)


def until(f, t):
    end = time.time() + t
    while time.time() < end:
        v = f()
        if v: return v
        time.sleep(0.05)


for layout in sys.argv[2].split(","):
    d.PART = "doubles " + layout
    profile = tempfile.mkdtemp(prefix="pb-dbl-"); json.dump({"shell": layout}, open(profile + "/prefs.json", "w"))
    app = d.App(profile, ["--use-fake-device-for-media-stream"]); time.sleep(3)
    subprocess.run(["deskrig", "raise", str(app.proc.pid)], capture_output=True)
    win = json.loads(subprocess.run(["osascript", "-l", "JavaScript", "-e", 'ObjC.import("CoreGraphics");JSON.stringify(ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo($.kCGWindowListOptionOnScreenOnly,0))).filter(w=>w.kCGWindowOwnerPID==%d&&w.kCGWindowLayer==0).map(w=>w.kCGWindowBounds))' % app.proc.pid], capture_output=True, text=True).stdout)[0]
    fresh(app, "find")
    px, py, pw, ph = json.loads(app.cmd("bounds"))["reported"]
    act(f"click {win['X'] + px + pw / 2:.0f} {win['Y'] + py + ph - 40:.0f}")
    where = until(lambda: asked(app), 10); time.sleep(0.6); where = asked(app); print(layout, "window", win, "page", [px, py, pw, ph], "buttons", where, flush=True)
    allow = next(b for b in where if b[0].startswith("Always allow")); X, Y = win["X"] + allow[1], win["Y"] + allow[2]
    inside = px <= allow[1] <= px + pw and py <= allow[2] <= py + ph
    d.check(f"{layout}: the answer comes up over the page, so a double-click can reach it", inside, allow)
    bad, reached, late = [], 0, 0
    for i in range(int(sys.argv[3])):
        fresh(app, i); gap = 0.03 + (i % 10) * 0.047
        act(f"move {X:.0f} {Y:.0f}"); time.sleep(0.2)
        a = time.time(); act("down"); act("up"); time.sleep(max(0, gap - (time.time() - a))); b = time.time(); act("down"); act("up")
        time.sleep(1.2); t, q = title(app), asked(app); n = app.js("window.presses", page=True)
        reached += n == 1  # The second press was not the page's: the question took it.
        # A press later than macOS's longest double-click is a person's second click, which may answer.
        slow = b - a > 0.5; late += slow
        ok = slow or t == "asked" and len(q) >= 2
        print(f"  {i} gap {1000 * (b - a):.0f} ms{', too slow to count' if slow else ''}, page's presses {n}, page says {t!r}, question {'there' if q else 'gone'}", flush=True)
        if not ok: bad.append((i, t, len(q)))
    d.check(f"{layout}: {int(sys.argv[3]) - late} double-clicks answered nothing", not bad and late < int(sys.argv[3]), bad); print("  second presses the question took:", reached)
    fresh(app, "calm"); act("down"); act("up"); until(lambda: asked(app), 5); time.sleep(1.2); act("down"); act("up")
    d.check(f"{layout}: a calm click on Always allow answers", bool(until(lambda: title(app) == "GRANTED", 8)), title(app))
    app.close()
    profile = tempfile.mkdtemp(prefix="pb-dbl-"); json.dump({"shell": layout}, open(profile + "/prefs.json", "w"))
    app = d.App(profile, ["--use-fake-device-for-media-stream"]); time.sleep(3); subprocess.run(["deskrig", "raise", str(app.proc.pid)], capture_output=True)
    fresh(app, "keys"); act(f"move {X:.0f} {Y:.0f}"); act("down"); act("up"); act("key return"); time.sleep(0.5)
    d.check(f"{layout}: Return at once answers nothing", title(app) == "asked", title(app)); time.sleep(1.5)
    seen = []
    for _ in range(70):
        f = app.js("(document.activeElement?.innerText||'').trim()")
        if f.startswith("Always allow"): break
        act("key " + ("shift+tab" if len(sys.argv) > 4 else "tab")); time.sleep(0.12); seen.append(f[:20])
    time.sleep(0.8)  # Tab left the address field, whose list closed: the question waits its half second again.
    act("key return"); d.check(f"{layout}: calm keys answer", bool(until(lambda: title(app) == "GRANTED", 8)), (f, title(app), seen))
    app.close()
n = len(d.failures) if hasattr(d.failures, "__len__") else d.failures
print("all passed" if not n else f"{n} FAILED"); os._exit(1 if n else 0)
