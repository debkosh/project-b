#!/usr/bin/env python3
"""drive_first_app.py's sitecaches on a phone or an emulator, with no test driver: a file of site
C's that a page of site A loaded is fetched again for a page of site B, once each
(docs/settings.md). The pages report themselves over adb reverse, and the app is stopped between
them, so nothing is left in a renderer's memory. That ends its connections too, which the
desktop's part looks at. With root it also reads that the script is kept compiled for each site
apart.

    python3 tools/check_site_caches_android.py <serial> [turns]

The app must be installed and past its welcome (`am start` with `--ez skip-welcome true`). It leaves its pages' tabs open. Prints ok or FAIL
per check; exit 1 if any failed."""
import http.server
import queue
import subprocess
import sys
import threading
import time

PACKAGE = "dev.projectb.browser"
# Long enough to be worth keeping compiled, and the same for every site.
SCRIPT = ("window.shared=1;" + "".join(f"function f{i}(a){{let b=a*{i};for(let c=0;c<3;c++)b+=c;return b}};f{i}(1);" for i in range(4000))).encode()
# Three visits from A: Chromium keeps a script compiled from its second or third use on.
VISITS = ("a", "a", "a", "b", "b", "b")
fetched, said = [], queue.Queue()
failures = 0


def check(name, ok, detail=""):
    global failures
    failures += not ok
    print(("ok   " if ok else "FAIL ") + name + ("" if ok else f" -> {detail}"), flush=True)


class Site(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def reply(self, body, code=200, **headers):
        self.send_response(code)
        for name, value in {"Content_Type": "text/html", "Cache_Control": "no-store", **headers}.items():
            self.send_header(name.replace("_", "-"), value)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        said.put(self.rfile.read(int(self.headers["Content-Length"])).decode())
        self.reply(b"")

    def do_GET(self):
        path, _, query = self.path.partition("?")
        here = f"http://c.localhost:{port}"
        if path.startswith("/shared-"):
            fetched.append((path, (self.headers.get("Referer") or "none").split("//")[-1].split(".")[0]))
            self.reply(SCRIPT, Content_Type="text/javascript", Cache_Control="public, max-age=86400")
        elif path == "/page":
            turn, visit = query.split("&")
            self.reply(f"<!doctype html><title>page</title><script src='{here}/shared-{turn}.js'></script>"
                       f"<script>fetch('/said',{{method:'POST',body:window.shared?'{visit}':'no script'}})</script>".encode())
        else:
            self.reply(b"", 404)


def adb(*args):
    return subprocess.run(["adb", "-s", serial, *args], capture_output=True, text=True, timeout=60).stdout


def open_page(turn, visit, site):
    """Opens the page in the app, started new, and waits until it says it has the script."""
    adb("shell", "am", "force-stop", PACKAGE)
    adb("shell", "am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", f"http://{site}.localhost:{port}/page?{turn}\\&{visit}", PACKAGE)
    # The app opens its last tabs again too, and they report as well: only this visit's own counts.
    deadline = time.time() + 90
    while said.get(timeout=max(1, deadline - time.time())) != visit:
        pass


if __name__ == "__main__":
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    serial = sys.argv[1]
    turns = int(sys.argv[2]) if len(sys.argv) > 2 else 3
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
    server.daemon_threads = True
    port = server.server_port
    threading.Thread(target=server.serve_forever, daemon=True).start()
    adb("reverse", f"tcp:{port}", f"tcp:{port}")
    try:
        for turn in range(1, turns + 1):
            name = f"{int(time.time())}-{turn}"
            for n, site in enumerate(VISITS):
                open_page(name, f"{turn}{n}", site)
                time.sleep(3)  # What is kept is written once the page has settled.
            times = [sum(f == (f"/shared-{name}.js", site) for f in fetched) for site in ("a", "b")]
            check(f"{turn}: each site's pages fetch the third site's file once, for themselves", times == [1, 1], times)
            if adb("shell", "id", "-u").strip() == "0":
                adb("shell", "am", "force-stop", PACKAGE)
                # By the name each is kept under: the address is in the compiled code too.
                key = f"_keyhttp://c.localhost:{port}/shared-{name}.js"
                kept = adb("shell", f"cd /data/data/{PACKAGE} && find . -path '*Code Cache/js*' -name '*_0' -exec grep -l '{key}' {{}} +").splitlines()
                check(f"{turn}: and the script is kept compiled for each apart", len(kept) == 2, kept)
    finally:
        adb("reverse", "--remove", f"tcp:{port}")
        adb("shell", "am", "force-stop", PACKAGE)
    print("all passed" if not failures else f"{failures} FAILED")
    sys.exit(1 if failures else 0)
