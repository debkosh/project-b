#!/usr/bin/env python3
"""What putting tabs to sleep gives back, and what a tab keeps (docs/sleeping-tabs.md).

Opens tabs on local pages, each its own site so each has its own renderer, reads the memory of
every process, puts all but the shown one to sleep with the driver, and reads it again. Then it
wakes one and looks at its back list and scroll position, and asks what keeps awake a tab with
something typed, with a live WebRTC connection, and with muted sound.

    python3 tools/bench/sleep.py
    python3 tools/bench/sleep.py --tabs 20 --mb 40 --out build/bench/sleep.json

The figure is the driver's "memory": each process's private memory, on a Mac its physical
footprint, Activity Monitor's Memory column, every process counted once. macOS's own footprint
tool and top, whose MEM is that column too, are read beside it as a check. PB_BIN picks the binary.
"""

import argparse
import collections
import http.server
import json
import os
import subprocess
import sys
import tempfile
import threading
import time

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
sys.path.insert(0, os.path.dirname(__file__))
import drive_first_app as d  # noqa: E402
from memory import footprints  # noqa: E402

SETTLE = 8
PAGE = """<!doctype html><title>Page %s</title><body style="height:6000px">
<h1>Page %s</h1><input id=box><script>
const mb = Number(new URLSearchParams(location.search).get('mb') || 0);
window.held = [];
for (let i = 0; i < mb; i++) held.push(new Uint8Array(1 << 20).fill(i + 1));
</script>"""


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        name = self.path.split("?")[0].strip("/")
        body = (PAGE % (name, name)).encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *a):
        pass


def memory(app):
    """Every process, with the total, and macOS's own figure for each beside it."""
    rows = json.loads(app.cmd("memory"))
    assert rows, "the memory reading failed"
    for r in rows:
        mine, graphics = footprints(r["pid"])
        r["mac_mib"], r["mac_graphics_mib"] = mine + graphics, graphics
        r["top"] = subprocess.run(["top", "-l", "1", "-pid", str(r["pid"]), "-stats", "mem"],
                                  capture_output=True, text=True).stdout.split()[-1]
    return rows


def say(name, rows):
    kinds = collections.Counter()
    count = collections.Counter()
    for r in rows:
        k = r["kind"].split(" ")[0] + (" with tabs" if r["tabs"] else "")
        kinds[k] += r["bytes"] / 2**20
        count[k] += 1
    total = sum(kinds.values())
    print(f"{name}: {total:.0f} MiB in {len(rows)} processes; footprint tool says "
          f"{sum(r['mac_mib'] for r in rows):.0f}, {sum(r['mac_graphics_mib'] for r in rows):.0f} of it unmapped graphics")
    worst = max(rows, key=lambda r: abs(r["bytes"] / 2**20 - r["mac_mib"]))
    print(f"    furthest from the footprint tool: {worst['kind']} {worst['pid']}, "
          f"{worst['bytes'] / 2**20:.1f} against {worst['mac_mib']:.1f}, top {worst['top']}")
    one = next((r for r in rows if len(r["pages"]) == 1), None)
    if one:
        print(f"    one tab, {one['pid']}: {one['bytes'] / 2**20:.1f}, footprint {one['mac_mib']:.1f}, top {one['top']}")
    for k, v in kinds.most_common():
        print(f"    {k:24}{count[k]:4} {v:8.1f}")
    return total


def steady(app, limit=90):
    """Waits until the browser's own process stops growing: work held back until after the
    start took it from 53 to 182 MiB during the first run's sleep, or sleep did."""
    was, end = None, time.time() + limit
    while time.time() < end:
        now = sum(r["bytes"] for r in json.loads(app.cmd("memory")) if r["kind"] == "browser") / 2**20
        print(f"browser's own: {now:.0f} MiB")
        if was is not None and time.time() - app.started > 45 and abs(now - was) < 3:
            return
        was = now
        time.sleep(10)
    print("browser's own process never settled")


def awake(app, tab):
    return json.loads(app.cmd("awake", tab))


def main():
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("--tabs", type=int, default=20)
    p.add_argument("--mb", type=int, default=40, help="what each page's script holds")
    p.add_argument("--out")
    a = p.parse_args()
    os.makedirs(d.OUT, exist_ok=True)
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    port = server.server_port
    res, bad = {}, []

    def check(ok, what):
        print(("ok    " if ok else "FAIL  ") + what)
        if not ok:
            bad.append(what)

    app = d.App(tempfile.mkdtemp(prefix="pb-sleep-"))
    try:
        steady(app)
        res["start"] = memory(app)
        say("after start", res["start"])

        tabs = []
        for i in range(a.tabs):
            url = f"http://site{i}.localhost:{port}/first?mb={a.mb}"
            tab = int(app.cmd("opentab", "", url))
            app.wait("document.readyState == 'complete' && location.pathname == '/first'", tab=tab)
            tabs.append(tab)
        back, typed, shown = tabs[0], tabs[1], tabs[-1]
        # A back list and a place on the page, for the tab that wakes.
        app.js(f"location.href = '/second?mb={a.mb}'", tab=back)
        app.wait("document.readyState == 'complete' && location.pathname == '/second'", tab=back)
        app.js("scrollTo(0, 3000)", tab=back)
        app.wait("scrollY == 3000", tab=back)
        time.sleep(SETTLE)
        res["open"] = memory(app)
        before = say(f"{a.tabs} tabs open", res["open"])
        pids = {t: [r["pid"] for r in res["open"] if t in r["tabs"]] for t in tabs}
        for t in tabs[:-1]:
            why = awake(app, t)
            if why:
                print(f"    tab {t} would stay awake: {why}")

        for t in tabs[:-1]:
            answer = app.cmd("sleeptab", t)
            if answer != "ok":
                check(False, f"tab {t} slept ({answer})")
        time.sleep(SETTLE)
        res["asleep"] = memory(app)
        after = say(f"{a.tabs - 1} asleep, 1 shown", res["asleep"])
        print(f"given back: {before - after:.0f} MiB, {(before - after) / (a.tabs - 1):.1f} a tab")
        left = {r["pid"] for r in res["asleep"]}
        alive = [t for t in tabs[:-1] if set(pids[t]) & left]
        check(not alive, f"every slept tab's process ended (still there: {alive})")
        check(set(pids[shown]) <= left, "the shown tab kept its process")

        # Go shows the tab, as a press on its row does, and content loads it again.
        d.click(app, f"[data-tab='{back}'], [data-id='{back}']") if app.js(
            f"!!document.querySelector(\"[data-tab='{back}'], [data-id='{back}']\")") else \
            app.cmd("showtabs", back, 300, 60, 700, 600)
        app.wait("document.readyState == 'complete' && location.pathname == '/second'", tab=back, timeout=20)
        time.sleep(1)
        check(app.js("scrollY", tab=back) == 3000, f"scroll came back ({app.js('scrollY', tab=back)} of 3000)")
        check(app.js("document.wasDiscarded", tab=back), "the page was told it had been discarded")
        app.js("history.back()", tab=back)
        app.wait("location.pathname == '/first'", tab=back, timeout=20)
        check(True, "Back went to the page before")

        # What keeps a tab awake, each in a tab opened after, which then goes behind another.
        def one(name, do, want):
            t = int(app.cmd("opentab", "", f"http://{name}.localhost:{port}/{name}"))
            app.wait("document.readyState == 'complete'", tab=t)
            do(t)
            time.sleep(1)
            int(app.cmd("opentab", "", f"http://over.localhost:{port}/over"))
            time.sleep(2)
            why = awake(app, t)
            check(want in why if want else not why, f"{name}: {why}, expected {want or 'nothing'}")
            res[name] = why

        def type_in(t):
            app.js("document.getElementById('box').focus()", tab=t)
            for c in "half":
                app.cmd("key", c)
            app.wait("document.getElementById('box').value == 'half'", tab=t)

        def call(t):
            # Never connected: a page with no microphone gets .local addresses, which didn't
            # resolve in the first run. Chromium counts a tab in a call from its first connection.
            app.js("(() => { const a = window.a = new RTCPeerConnection(), b = window.b = new RTCPeerConnection();"
                   " a.onicecandidate = e => e.candidate && b.addIceCandidate(e.candidate);"
                   " b.onicecandidate = e => e.candidate && a.addIceCandidate(e.candidate);"
                   " a.createDataChannel('x');"
                   " a.createOffer().then(o => a.setLocalDescription(o)).then(() => b.setRemoteDescription(a.localDescription))"
                   ".then(() => b.createAnswer()).then(o => b.setLocalDescription(o)).then(() => a.setRemoteDescription(b.localDescription));"
                   " return true })()", tab=t)
            app.wait("a.iceGatheringState == 'complete'", tab=t)

        def sound(t):
            app.js("(() => { const c = window.c = new AudioContext(), o = c.createOscillator(), g = c.createGain();"
                   " g.gain.value = 0.01; o.connect(g).connect(c.destination); o.start(); return true })()", tab=t, tapped=True)

        # One site embedded in three tabs of three other sites.
        hosts = [int(app.cmd("opentab", "", f"http://host{i}.localhost:{port}/host")) for i in range(3)]
        for t in hosts:
            app.wait("document.readyState == 'complete'", tab=t)
            app.js(f"(() => {{ const f = document.createElement('iframe'); f.src = 'http://embed.localhost:{port}/embed';"
                   " f.onload = () => window.embedded = true; document.body.prepend(f); return true })()", tab=t)
            app.wait("window.embedded", tab=t)
        time.sleep(2)
        res["embeds"] = memory(app)
        shared = [r for r in res["embeds"] if len(r["tabs"]) > 1]
        print(f"processes in several tabs: {[(r['tabs'], r['pages'], round(r['bytes'] / 2**20, 1)) for r in shared]}")

        one("idle", lambda t: None, None)
        one("typed", type_in, "typed")
        one("call", call, "call")
        one("sound", sound, "playing")

        def muted(t):
            sound(t)
            time.sleep(1)
            app.cmd("mutetab", t)
            time.sleep(4)  # Past the two seconds content keeps a stopped sound as playing.

        one("muted", muted, "playing")
    finally:
        app.close()
        if a.out:
            os.makedirs(os.path.dirname(a.out) or ".", exist_ok=True)
            with open(a.out, "w") as f:
                json.dump(res, f, indent=1)
    print(f"RESULT={'fail ' + str(len(bad)) if bad else 'ok'}")
    sys.exit(bool(bad))


if __name__ == "__main__":
    main()
