#!/usr/bin/env python3
"""serve.py <folder> [port]: the test update server, on this machine's own address only. It
serves <folder>/releases.json and the files beside it at the path readdress.py's copies ask
for, and logs each request with its time in <folder>/requests.log."""
import http.server, os, sys, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from readdress import NEW
ROOT = os.path.abspath(sys.argv[1]); PORT = int(sys.argv[2]) if len(sys.argv) > 2 else 8177
BASE = NEW.decode().split("8177", 1)[1].rsplit("/", 1)[0] + "/"
LOG = open(os.path.join(ROOT, "requests.log"), "a", buffering=1)
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        name = self.path.split("?")[0]
        path = os.path.join(ROOT, os.path.basename(name))
        ok = name.startswith(BASE) and os.path.isfile(path) and name == BASE + os.path.basename(name)
        LOG.write(f"{time.strftime('%H:%M:%S')} {200 if ok else 404} {name} range={self.headers.get('Range')}\n")
        if not ok:
            return self.send_error(404)
        size, start = os.path.getsize(path), 0
        r = self.headers.get("Range", "")
        if r.startswith("bytes=") and r.endswith("-"):
            start = min(int(r[6:-1]), size)
        self.send_response(206 if start else 200)
        if start:
            self.send_header("Content-Range", f"bytes {start}-{size-1}/{size}")
        self.send_header("Content-Length", str(size - start)); self.end_headers()
        with open(path, "rb") as f:
            f.seek(start)
            while b := f.read(1 << 20):
                self.wfile.write(b)
    def log_message(self, *a): pass
http.server.ThreadingHTTPServer(("127.0.0.1", PORT), H).serve_forever()
