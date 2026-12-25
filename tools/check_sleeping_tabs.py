#!/usr/bin/env python3
"""Sleeping tabs and the task manager in the real app (docs/sleeping-tabs.md): a tab put to sleep
gives its memory back and its process ends, and comes back where it was; and a tab with something
typed, in the page or in a frame, sound, a call or a download says it stays awake. The task
manager's own page is what reads all of it, as a person does. PB_BIN picks the app; tools/test.sh
app runs it. Prints ok or FAIL per check; exit 1 if any failed. About a minute."""
import http.server
import json
import os
import sys
import tempfile
import threading
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import drive_first_app as d  # noqa: E402

MB = 80
PAGES = {
    "plain": "<input type=checkbox id=tick><select id=pick><option>one<option>two</select>"
             "<script>window.held=[];for(let i=0;i<%d;i++)held.push(new Uint8Array(1<<20).fill(i+1))</script>" % MB,
    "typed": "<input id=box>",
    "framed": "<iframe id=f src=/typed style='width:400px;height:200px'></iframe>",
    "sound": "<p>sound</p>",
    "call": "<p>call</p>",
    "file": "<a id=a href=/slow>file</a>",
    "beside": "<p>beside</p>",
}
NAME = "pb-sleep-check-%d.bin" % os.getpid()
over = threading.Event()


class Server(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        name = self.path.strip("/")
        if name == "slow":  # Downloads for as long as the check runs.
            self.send_response(200)
            self.send_header("Content-Type", "application/octet-stream")
            self.send_header("Content-Disposition", 'attachment; filename="%s"' % NAME)
            self.send_header("Content-Length", str(1 << 24))
            self.end_headers()
            try:
                while not over.wait(0.3):
                    self.wfile.write(b"x" * 1000)
            except OSError:
                pass
            return
        if name not in PAGES:
            self.send_error(404)
            return
        data = (f"<!doctype html><title>Page {name}</title><link rel=icon href=\"data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 16 16'><rect width='16' height='16' fill='teal'/></svg>\">"
                f"<body style='height:6000px'><h1>{name}</h1>{PAGES[name]}").encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, *args):
        pass


server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Server)
server.daemon_threads = True
threading.Thread(target=server.serve_forever, daemon=True).start()
os.makedirs(d.OUT, exist_ok=True)
print("--- part sleeping_tabs", flush=True)
app = d.App(tempfile.mkdtemp(prefix="pb-sleep-"))


def tell(message):
    app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(message))}]),1)")


def comes(test, timeout=20):
    """Waits for test to be true, and gives what it last was. A page that went meanwhile is no
    answer: one asked just as its tab wakes is swapped for the loaded one, so ask with a short
    timeout there, and it is asked again."""
    end, last = time.time() + timeout, None
    while time.time() < end:
        try:
            last = test()
        except (RuntimeError, TimeoutError) as e:
            last = None
            print(f"note {e}", flush=True)
        if last:
            break
        time.sleep(0.3)
    return last


def state(tab):
    return next((t for t in d.tabs_of(app)["tabs"] if t["id"] == tab), {})


def open_page(name):
    """Each on a host of its own, so each has a process of its own."""
    tab = int(app.cmd("opentab", "", f"http://{name}.localhost:{server.server_port}/{name}"))
    app.wait(f"document.readyState==='complete'&&document.title==='Page {name}'", tab=tab)
    # Shown and the active one before it is pressed: Go hears of it first, then the window does.
    if not comes(lambda: d.tabs_of(app)["active"] == tab and str(tab) in app.cmd("visible")):
        raise TimeoutError(f"{name} never showed")
    return tab


def rows():
    """The task manager's rows by their tab's name: the second line and the figure."""
    return app.js("Object.fromEntries([...document.querySelectorAll('li.tab')].map(r=>[r.getAttribute('aria-label'),"
                  "[r.querySelector('.note')?.textContent||'',r.querySelector('.amount').textContent]]))", tab=tasks)


def total():
    return app.js("document.querySelector('.total')?.textContent||''", tab=tasks)


def in_mb(text):
    n, _, unit = text.partition(" ")
    return float(n) * (1024 if unit == "GB" else 1)


def press(name, what):
    """A press on a row's button, by the page's own click."""
    app.js(f"([...document.querySelectorAll('li.tab')].find(r=>r.getAttribute('aria-label')==={json.dumps(name)}).querySelector({json.dumps(what)}).click(),1)", tab=tasks)


try:
    plain = open_page("plain")
    app.js("(document.getElementById('tick').checked=true,scrollTo(0,3000),1)", tab=plain)
    typed = open_page("typed")
    d.page_click(app, "#box")
    app.cmd("type", "half")
    app.wait("document.getElementById('box').value==='half'", tab=typed)
    framed = open_page("framed")
    app.wait("document.getElementById('f').contentDocument?.readyState==='complete'&&!!document.getElementById('f').contentDocument.getElementById('box')", tab=framed)
    d.page_click(app, "#f")
    app.js("(document.getElementById('f').contentWindow.focus(),document.getElementById('f').contentDocument.getElementById('box').focus(),1)", tab=framed)
    app.cmd("type", "half")
    app.wait("document.getElementById('f').contentDocument.getElementById('box').value==='half'", tab=framed)
    sound = open_page("sound")
    app.js("(()=>{const c=window.c=new AudioContext(),o=c.createOscillator(),g=c.createGain();g.gain.value=0.02;o.connect(g).connect(c.destination);o.start();return 1})()", tab=sound, tapped=True)
    call = open_page("call")
    app.js("(()=>{const a=window.a=new RTCPeerConnection(),b=window.b=new RTCPeerConnection();"
           "a.onicecandidate=e=>e.candidate&&b.addIceCandidate(e.candidate);b.onicecandidate=e=>e.candidate&&a.addIceCandidate(e.candidate);"
           "a.createDataChannel('x');a.createOffer().then(o=>a.setLocalDescription(o)).then(()=>b.setRemoteDescription(a.localDescription))"
           ".then(()=>b.createAnswer()).then(o=>b.setLocalDescription(o)).then(()=>a.setRemoteDescription(b.localDescription));return 1})()", tab=call)
    file = open_page("file")
    d.page_click(app, "#a")
    open_page("beside")

    print("task manager:", app.cmd("choosemenu", "Window", "Task Manager"), flush=True)
    tasks = comes(lambda: next((t["id"] for t in d.tabs_of(app)["tabs"] if t.get("page") == "tasks"), None))
    d.check("Task Manager opens from the menu", tasks)
    d.check("and has a total", comes(total), total())
    told = {
        "Page typed": "You typed something there, so it stays awake",
        "Page framed": "You typed something there, so it stays awake",
        "Page sound": "Playing, so it stays awake",
        "Page call": "In a call, so it stays awake",
        "Page file": "Downloading, so it stays awake",
    }
    for name, note in told.items():
        now = comes(lambda: rows().get(name, ["no row"])[0] == note, 10)
        d.check(f"{name}: {note}", now, rows().get(name))
    d.check("Page plain, with nothing to lose, doesn't", "awake" not in rows()["Page plain"][0], rows()["Page plain"])
    before, had = in_mb(total()), rows()["Page plain"][1]
    d.check(f"the {MB} MB a page holds show in its row", in_mb(had) >= MB, had)
    app.js("(document.querySelector('.fold').click(),1)", tab=tasks)
    parts = comes(lambda: app.js("[...document.querySelectorAll('.part .name')].map(e=>e.textContent)", tab=tasks))
    d.check("Project B itself opens to its parts", parts and {"Browser", "Graphics", "Interface"} <= set(parts), parts)
    app.js("(document.getElementById('own-parts').scrollIntoView({block:'end'}),1)", tab=tasks)
    time.sleep(0.5)  # Until it is on screen, for the picture alone.
    print(app.cmd("capture", os.path.join(d.OUT, "task-manager.png")), flush=True)

    press("Page plain", ".sleep")
    d.check("Sleep puts a tab to sleep", comes(lambda: state(plain).get("asleep")), state(plain))
    d.check("its row says Sleeping, its process gone", comes(lambda: rows()["Page plain"][1] == "Sleeping"), rows().get("Page plain"))
    d.check("and the total falls by most of what it held", comes(lambda: before - in_mb(total()) >= MB / 2), f"{before:.0f} to {total()}")
    d.check("it keeps its title and its icon", state(plain).get("title") == "Page plain" and state(plain).get("favicon"), state(plain))
    tell({"t": "activateTab", "id": plain})
    d.check("shown again, it loads", comes(lambda: app.js("document.readyState==='complete'&&document.wasDiscarded&&document.title==='Page plain'", tab=plain, timeout=3)) and not state(plain).get("asleep"), state(plain))
    d.check("where it was scrolled to", comes(lambda: app.js("scrollY===3000", tab=plain), 5), app.js("scrollY", tab=plain))
    d.check("with its box still ticked", comes(lambda: app.js("document.getElementById('tick').checked", tab=plain), 5))

    # Something typed is asked about first, and Cancel loses nothing.
    tell({"t": "activateTab", "id": tasks})
    comes(lambda: rows().get("Page typed"))
    press("Page typed", ".sleep")
    d.check("Sleep with something typed asks first", d.holds(app, f"({d.LEAVING}?.textContent||'').includes('What you typed there will be lost.')"))
    print(app.cmd("capture", os.path.join(d.OUT, "sleep-question.png")), flush=True)
    app.js(f"({d.LEAVING}.querySelector('.stay').click(),1)")
    time.sleep(1)
    d.check("and Cancel keeps it", not state(typed).get("asleep") and app.js("document.getElementById('box').value", tab=typed) == "half", state(typed))
except Exception as e:  # Said as a failure, and the app still closes.
    d.check("the check ran to its end", False, f"{type(e).__name__}: {e}")
over.set()
app.close()
for left in (NAME, NAME + ".crdownload", NAME + ".part"):
    try:
        os.remove(os.path.join(d.DOWNLOADS, left))
    except OSError:
        pass
d.check_app_logs()
print("\nall passed" if d.failures == 0 else f"\n{d.failures} FAILED", flush=True)
sys.exit(1 if d.failures else 0)
