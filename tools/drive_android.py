#!/usr/bin/env python3
"""Drives the real Android app on an emulator: real touches, real keys, real screenshots.

Where to touch comes from the app itself: Android's accessibility tree, which content
fills with the shell's controls by their labels, the settings page and the shown page,
each with its place on the screen. Nothing here is a fixed position, so a change to the
shell's layout needs no new numbers. A small local web server is the oracle for what the
page received, and the app's own store.db for what the managers kept. Results and
screenshots go to build/android-drive-content.

    amarit start project-b-emu          # the emulator; docs/android.md says how it was made
    tools/test.sh android               # or: python3 tools/drive_android.py
    python3 tools/drive_android.py links_to_other_sites   # only the parts named

ADB_SERIAL picks another device than emulator-5600, and PB_APK another APK than
build/android/project-b-content.apk. The APK is installed over what is there and the
app's data is cleared.
"""
import atexit
import glob
import hashlib
import http.server
import json
import mimetypes
import os
import random
import re
import select
import shlex
import shutil
import socket
import sqlite3
import subprocess
import sys
import threading
import struct
import tempfile
import time
import traceback
import urllib.parse
import xml.etree.ElementTree as ET
import zipfile
import zlib

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
from go_panics import LOGCAT, brief, crashes, phone_crashes  # noqa: E402
import links_page  # noqa: E402
import mp4_length  # noqa: E402
import test_certs  # noqa: E402
import web_features  # noqa: E402

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
# The small streams core/streams' tests save, served to the phone (stream_download).
STREAMS = os.path.join(ROOT, "core", "streams", "testdata")
SDK = os.path.expanduser("~/Library/Android/sdk")
ADB = [SDK + "/platform-tools/adb", "-s", os.environ.get("ADB_SERIAL", "emulator-5600")]
APK = os.environ.get("PB_APK") or ROOT + "/build/android/project-b-content.apk"
PACKAGE = "dev.projectb.browser"
ACTIVITY = ".BrowserActivity"
# The app's name, as the launcher and the recent apps show it.
APP_NAME = "Project B"
PROFILE = "app_project_b/profile"
OUT = os.environ.get("OUT", ROOT + "/build/android-drive-content")
FIELD = "android.widget.EditText"  # The address field is the shell's only text field.

PAGES = {
    "/a": "<title>Page A</title><a href=/b style='display:block;height:200px;font-size:40px'>to b</a>",
    # A page that starts two downloads by itself, the second a while after the first
    # (page_downloads_ask).
    # Its query, when it has one, goes in the files' names: /two-files?x gives pb-ask-one-x.zip.
    "/two-files": "<title>Two files</title><script>var x=location.search.slice(1);x=x?'-'+x:'';"
                  "location.href='/dl/pb-ask-one'+x+'.zip';"
                  "setTimeout(function(){location.href='/dl/pb-ask-two'+x+'.zip'},3000)</script>two files",
    "/b": "<title>Page B \U0001F642</title>b",
    # Links to other apps (links_to_other_apps): a phone number, and an intent: link to an app
    # no phone has, whose fallback is /b; and a page whose own script goes to a phone number.
    # Not under /a: typing /a completes to the page of history visited most that starts so,
    # and when that was /apps-script, the_page_renderer_dies and holds loaded it (gate-ol).
    "/phone": "<title>Apps</title><a href='tel:+15550100' style='display:block;height:200px;font-size:40px'>call</a>"
             "<a href='intent://x#Intent;scheme=pbnoapp;package=dev.projectb.noapp;"
             "S.browser_fallback_url=http%3A%2F%2Flocalhost%3A{port}%2Fb;end'"
             " style='display:block;height:200px;font-size:40px'>no app</a>",
    "/phone-script": "<title>Apps script</title><script>location.href='tel:+15550100'</script>script",
    # A chat link as a shop's "WhatsApp us" is one: the page it opens goes to the app's link
    # from its script as it loads, as api.whatsapp.com/send does with whatsapp://send.
    "/chat-link": "<title>Shop</title><a href='/chat-opens' style='display:block;height:200px;font-size:40px'>chat us</a>",
    "/chat-opens": "<title>Chat</title><script>addEventListener('load',function(){location.href='tel:+15550102'})</script>chat",
    "/c": "<title>Page C</title>c",
    "/tap": "<title>Tap</title><button style='position:fixed;left:0;top:0;width:100%;height:200px'"
            " onclick=\"fetch('/tapped')\">tap</button>",
    "/tall": "<title>Tall</title><div style='height:5000px'>tall</div>"
             "<script>onscroll=()=>fetch('/scrolled?y='+Math.round(scrollY))</script>",
    # A field and a tall page, which says where it is and what its field holds once it has
    # loaded, as it comes back after Android ends its renderer in the background
    # (a_page_ended_in_the_background); and that a swipe scrolled it.
    "/held": "<title>Held</title><input id=q style='width:100%;height:200px;font-size:40px'>"
             "<div style='height:5000px'>held</div>"
             "<script>onscroll=()=>fetch('/moved');var say=()=>fetch('/state?y='+Math.round(scrollY)+'&v='+encodeURIComponent(q.value));"
             "addEventListener('load',()=>{setTimeout(say,1000);setTimeout(say,3000)})</script>",
    # A phone page, sized to the device by its viewport meta, which says the width it was laid
    # out at and whether its client hints say mobile (desktop_site_both_ways). Two paths on
    # one site, neither the start of the other or of what it fetches.
    "/vw": "<meta name=viewport content='width=device-width,initial-scale=1'><title>Width</title><p>width"
           "<script>addEventListener('load',()=>setTimeout(()=>fetch('/layout-width?p=vw&w='+innerWidth+'&m='+(navigator.userAgentData||{}).mobile),300))</script>",
    "/other-vw": "<meta name=viewport content='width=device-width,initial-scale=1'><title>Other width</title><p>other"
                 "<script>addEventListener('load',()=>setTimeout(()=>fetch('/layout-width?p=other&w='+innerWidth+'&m='+(navigator.userAgentData||{}).mobile),300))</script>",
    "/busy": "<title>Busy</title><button style='width:100%;height:200px' onclick='for(;;);'>busy</button>",
    "/form": "<title>Form</title><form method=post action=http://blocked.test/>"
             "<button style='width:100%;height:200px'>post</button></form>",
    "/input": "<title>Input</title><form action=/typed><input name=q autofocus "
              "style='width:100%;height:200px;font-size:40px'></form>",
    "/typed": "<title>Typed</title>typed",
    # Tells its scale as it changes, as a pinch changes it.
    "/pinch": "<meta name=viewport content='width=device-width, initial-scale=1'><title>Pinch</title>"
              "<p style='font-size:20px'>Pinch me</p>"
              "<script>visualViewport.onresize = () => fetch('/said?scale=' + visualViewport.scale.toFixed(2))</script>",
    "/words": "<title>Words</title><p style='font-size:40px'>Some words to hold a finger on, " + "words " * 200,
    "/to-blocked": None,
}

# Web APIs whose browser side is Chrome's: each call of the web-features registry
# (core/webfeatures/registry.json). When the browser has no binder for the interface one asks
# for, content kills the asking renderer for a bad message, as DuckDuckGo's search did on
# Android with getInstalledRelatedApps. The registry leaves out the ones that open a system
# picker over the app, since the picker would take the touches meant for the next part.
REGISTRY_APIS = web_features.probes()
# And some whose browser side is content's own, so they aren't in the registry: called so
# that a page using them is seen to keep its renderer too.
CONTENT_APIS = {
    "battery": "navigator.getBattery()",
    "topics": "document.browsingTopics()",
    "sharedStorage": "sharedStorage.set('a', 'b')",
    "adAuction": "navigator.runAdAuction({})",
    "interestGroup": "navigator.joinAdInterestGroup({})",
    "privateToken": "document.hasPrivateToken('https://example.com')",
    "launchQueue": "launchQueue.setConsumer(() => {})",
    "webgpu": "navigator.gpu.requestAdapter()",
    "pressure": "new PressureObserver(() => {}).observe('cpu')",
    "handwriting": "navigator.createHandwritingRecognizer({languages: ['en']})",
    "barcode": "new BarcodeDetector().detect(new ImageData(1, 1))",
    "face": "new FaceDetector().detect(new ImageData(1, 1))",
    "text": "new TextDetector().detect(new ImageData(1, 1))",
}
WEB_APIS = dict([(probe["name"], probe["call"]) for _, probe in REGISTRY_APIS] + list(CONTENT_APIS.items()))

# Calls every one of them when the page loads and again on a tap, which some need, waiting at most
# 2 s for each, then says what each gave; and says again a moment later, so a renderer killed
# after it answered still shows.
PAGES["/apis"] = ("<title>APIs</title><button style='position:fixed;inset:0;width:100%;height:100%'>apis</button><script>"
                  "const calls = {" + ",".join("%s: () => %s" % kv for kv in WEB_APIS.items()) + "};"
                  "const outcome = " + web_features.OUTCOME + ";"
                  "function run(when) {"
                  " const names = Object.keys(calls);"
                  " Promise.all(names.map(name => outcome(calls[name])))"
                  " .then(seen => fetch('/apis-ran?' + when + '&seen=' + encodeURIComponent(JSON.stringify("
                  "Object.fromEntries(names.map((name, i) => [name, seen[i]]))))))"
                  " .then(() => setTimeout(() => fetch('/apis-alive?' + when), 3000)) }"
                  "run('load'); document.querySelector('button').onclick = () => run('tap')</script>")

# A <usermedia> element, as Google's search page shows for its voice search, which Chromium
# 158 has on by default: Blink reads its words from the app's resources as it lays one out,
# and without them the renderer aborted ("Unable to find resource: 47513"). Says a moment
# later that it lives, and whether Blink knows the element.
PAGES["/usermedia"] = ("<title>User media</title><usermedia></usermedia>"
                       "<script>setTimeout(() => fetch('/usermedia-alive?' + typeof HTMLUserMediaElement), 3000)</script>")
# Images with no words of their own, which a screen reader asks Chromium to describe, from
# its accessibility strings; says a moment later that the page lives.
PAGES["/images"] = ("<title>Images</title>" + "".join(
    "<img width=160 height=120 src=\"data:image/svg+xml,%%3Csvg xmlns='http://www.w3.org/2000/svg'%%3E%%3Crect width='160' height='120' fill='%%23%s'/%%3E%%3C/svg%%3E\">" % c
    for c in ("c33", "3c3", "33c")) + "<script>setTimeout(() => fetch('/images-alive'), 3000)</script>")

served = []
# Each request's time and path, which no part clears: go() reads it to say where a typed
# address went.
asked_at = []
# The /own/ files asked for from anywhere but their page.
refused = []
# Each request's host and path, for Links to other sites, which serves two sites.
seen = []
# Each request's user agent.
agents = []
results = []


def tides_pdf():
    """The documents' made-up guide to the tides, whose words the viewer shows."""
    with open(ROOT + "/tools/documents/tides.pdf", "rb") as f:
        return f.read()


class Server(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path.startswith("http://"):
            # Asked as the phone's proxy, as blocking's test hosts are: the address's path.
            asked_for = urllib.parse.urlsplit(self.path)
            self.path = asked_for.path + ("?" + asked_for.query if asked_for.query else "")
        served.append(self.path)
        asked_at.append((time.time(), self.path))
        seen.append(self.headers.get("Host", "").split(":")[0] + self.path)
        agents.append(self.headers.get("User-Agent", ""))
        path = self.path.split("?")[0]
        if path in ("/leave", "/leave-redirect"):
            # Links to other sites (tools/links_page.py): the other site is this server as
            # 127.0.0.1, which isn't localhost's site.
            other = "http://127.0.0.1:%d" % self.server.server_port
            if path == "/leave-redirect":
                self.send_response(302)
                self.send_header("Location", other + "/r9")
                self.end_headers()
                return
            data = links_page.page(other).encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Length", str(len(data)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(data)
            return
        if path == "/signin" and self.headers.get("Authorization") != "Basic YWRhOnNlY3JldA==":  # ada:secret
            self.send_response(401)
            self.send_header("WWW-Authenticate", 'Basic realm="Staff only"')
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        if path == "/signin":
            body = "<title>Signed in</title><p>signed in"
            data = body.encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        if path in ("/notify-worker.js", "/push-worker.js"):
            data = (ALERTS_WORKER if path == "/notify-worker.js" else PUSH_WORKER).encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/javascript")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        # A file only for the press page, as a site's own files can be: asked for from
        # anywhere else, with no Referer or another, it is refused.
        if path.startswith("/own/"):
            if not self.headers.get("Referer", "").endswith("/press"):
                refused.append(path)
                self.send_response(403)
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            path = ("/pic/" if path.endswith(".png") else "/dl/") + path[5:]
        if path.startswith("/dl/"):
            data = tides_pdf() if path.endswith(".pdf") else b"Project B download check\n"
            self.send_response(200)
            # Its own name's type, as a server's is: the phone's shared Downloads takes a file
            # under a name that fits its type.
            self.send_header("Content-Type", mimetypes.guess_type(path[4:])[0] or "application/octet-stream")
            self.send_header("Content-Disposition", 'attachment; filename="%s"' % path[4:])
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        # A streamed video whose link has expired: its playlist comes, every piece answers 403,
        # as a video host's do once the token in their address is spent.
        if path.startswith("/gone/"):
            listed = path.endswith(".m3u8")
            data = open(os.path.join(STREAMS, "ts", "index.m3u8"), "rb").read() if listed else b""
            self.send_response(200 if listed else 403)
            if listed:
                self.send_header("Content-Type", "application/vnd.apple.mpegurl")
                self.send_header("Content-Disposition", 'attachment; filename="pb-gone.m3u8"')
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        # Whole each time: a clip this short needs no ranges.
        if path == "/film.webm":
            data = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "media/film.webm"), "rb").read()
            self.send_response(200)
            self.send_header("Content-Type", "video/webm")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        if path.startswith("/pic/"):
            data = PICTURE
            self.send_response(200)
            self.send_header("Content-Type", "image/png")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        # A big file that comes slowly, a quarter of a megabyte each half second, for a
        # download that runs long enough to be paused, resumed and cancelled.
        # A download that can resume, as most can: 40 MB over about a minute, with ranges and
        # an ETag, each request's first byte kept (download_waits_for_its_network).
        if path.startswith("/ranged/"):
            size, span = len(RANGED), re.match(r"bytes=(\d+)-", self.headers.get("Range", ""))
            at = int(span.group(1)) if span else 0
            ranged_from.append(at)
            self.send_response(206 if span else 200)
            self.send_header("Content-Type", "application/octet-stream")
            self.send_header("Content-Disposition", 'attachment; filename="%s"' % path[8:])
            self.send_header("Accept-Ranges", "bytes")
            self.send_header("ETag", '"ranged"')
            if span:
                self.send_header("Content-Range", "bytes %d-%d/%d" % (at, size - 1, size))
            self.send_header("Content-Length", str(size - at))
            self.end_headers()
            try:
                for start in range(at, size, 250000):
                    self.wfile.write(RANGED[start:start + 250000])
                    self.wfile.flush()
                    time.sleep(0.35)
            except OSError:
                pass  # Its network went, or the app stopped.
            return
        # A server that breaks: 1 MB of the file, then every connection closed with no answer,
        # until BREAKS is cleared (download_gives_up_on_a_server).
        if path.startswith("/breaks/"):
            span = re.match(r"bytes=(\d+)-", self.headers.get("Range", ""))
            at = int(span.group(1)) if span else 0
            broken_from.append(at)
            if BREAKS.is_set() and len(broken_from) > 1:
                self.close_connection = True
                return
            part = RANGED[:4000000]
            self.send_response(206 if span else 200)
            self.send_header("Content-Type", "application/octet-stream")
            self.send_header("Content-Disposition", 'attachment; filename="%s"' % path[8:])
            self.send_header("Accept-Ranges", "bytes")
            self.send_header("ETag", '"breaks"')
            if span:
                self.send_header("Content-Range", "bytes %d-%d/%d" % (at, len(part) - 1, len(part)))
            self.send_header("Content-Length", str(len(part) - at))
            self.end_headers()
            try:
                self.wfile.write(part[at:at + 1000000] if BREAKS.is_set() else part[at:])
            except OSError:
                pass
            if BREAKS.is_set():
                # A reset, as a server that dies gives: an orderly end would be a short file.
                self.connection.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, struct.pack("ii", 1, 0))
                self.close_connection = True
            return
        if path.startswith("/slow/"):
            chunk = b"x" * 250000
            self.send_response(200)
            self.send_header("Content-Type", "application/octet-stream")
            self.send_header("Content-Disposition", 'attachment; filename="%s"' % path[6:])
            self.send_header("Content-Length", str(len(chunk) * 240))
            self.end_headers()
            try:
                for _ in range(240):
                    self.wfile.write(chunk)
                    self.wfile.flush()
                    time.sleep(0.5)
            except OSError:
                BROKEN.add(path[6:])  # Cancelled, or the app stopped.
            return
        # A streamed video, core/streams' test streams (docs/video-streams.md): /stream/ as
        # they are, /slowstream/ with each piece held back until the driver lets them go
        # (PIECES_GO), so the stream is still running when the app's screen has gone.
        if path.startswith("/stream/") or path.startswith("/slowstream/"):
            name = path.split("/", 2)[2]
            file = os.path.normpath(os.path.join(STREAMS, name))
            if not file.startswith(STREAMS) or not os.path.isfile(file):
                self.send_response(404)
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            with open(file, "rb") as f:
                data = f.read()
            if path.startswith("/slowstream/") and not file.endswith(".m3u8"):
                PIECES_GO.wait(120)
            self.send_response(200)
            self.send_header("Content-Type", "application/vnd.apple.mpegurl" if file.endswith(".m3u8") else "application/octet-stream")
            if file.endswith(".m3u8"):
                # A name of its own, so the MP4 keeps it: one that says nothing, as "index",
                # is named after the page instead (docs/daily-driver.md, "Naming downloads").
                self.send_header("Content-Disposition", 'attachment; filename="pb-film.m3u8"')
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            try:
                self.wfile.write(data)
            except OSError:
                pass
            return
        if path == "/to-blocked":
            self.send_response(302)
            self.send_header("Location", "http://blocked.test/")
            self.end_headers()
            return
        body = PAGES.get(path)
        # A web app manifest goes as it is: HTML before it, and it isn't JSON.
        if path.endswith(".json") and body:
            data = body.encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/manifest+json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
            return
        head = "<!doctype html><meta charset=utf-8><meta name=viewport content='width=device-width'>"
        data = (head + (body or "")).encode()
        self.send_response(200 if body else 404)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        # So that back and forward show up here instead of being answered from the cache.
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, *args):
        pass


def png(width, height):
    """A PNG of a colour ramp, width by height, for a page's picture."""
    rows = b"".join(b"\x00" + bytes(c for x in range(width) for c in (255 * x // width, 120, 255 * y // height))
                   for y in range(height))
    chunk = lambda kind, data: struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b""))


PICTURE = png(96, 64)

# A long press's targets: a link, a picture and a linked picture, each a third of the screen,
# and a field that says what is pasted in it.
PAGES["/press"] = ("<title>Press</title><style>body{margin:0;font-size:32px}a,img{display:block;height:25vh;width:100%}"
                   "a{line-height:25vh}img{object-fit:cover}#p{height:15vh;border:2px solid #888}</style>"
                   "<a href=/own/pb-press-link.txt>The press file</a>"
                   "<img src=/own/pb-press-pic.png alt='A picture'>"
                   "<a href=/b><img src=/pic/pb-press-linked.png alt='A linked picture'></a>"
                   "<div id=p contenteditable>paste here</div><script>"
                   "p.onpaste=e=>{const f=[...e.clipboardData.items].find(i=>i.kind=='file')?.getAsFile();"
                   "fetch('/pasted?type='+(f?f.type:'none')+'&size='+(f?f.size:0))}</script>")
# A field that says what text is pasted in it, and a button that reads the clipboard by script.
PAGES["/paste-here"] = ("<title>Paste here</title><style>body{margin:0;font-size:32px}a,button{display:block;height:20vh;width:100%;font-size:32px}"
                        "#p{height:20vh;border:2px solid #888}</style>"
                        "<a href=/b>Words to copy</a><div id=p contenteditable role=textbox aria-label='Paste field'></div>"
                        "<button id=read>Read it</button><script>"
                        "p.onpaste=e=>{fetch('/pasted-text?'+encodeURIComponent(e.clipboardData.getData('text/plain')))};"
                        "read.onclick=()=>navigator.clipboard.readText().then(t=>fetch('/read-text?'+encodeURIComponent(t)),e=>fetch('/read-text?'+e.name))</script>")

# A page that asks each of its dialogs from a tap, and says what it got back.
# A checked switch and a checked checkbox, for what a screen reader hears of them.
PAGES["/switches"] = ("<title>Switches</title><h1>Switches</h1>"
                      "<button role=switch aria-checked=true aria-label='Ad blocker'>x</button> "
                      "<input type=checkbox aria-label='Box' checked>"
                      # Named three more ways a page names a control, each of which Android 16
                      # once got only as a supplemental description, which TalkBack never says.
                      "<p><label><input type=checkbox role=switch checked> Wrapped</label></p>"
                      "<p><span id=lb>By id</span> <button role=switch aria-checked=false aria-labelledby=lb>y</button></p>"
                      "<p><label for=f>Field</label> <input id=f></p>")
# A site that offers itself for the Home screen (docs/web-apps.md), its colour a light one, which
# the status bar's icons must be dark on. Its page has a link within it, one to a new tab and one
# to another site, each a third of the screen.
PAGES["/recipes.json"] = json.dumps({"name": "Recipes", "start_url": "/recipes", "scope": "/recipes", "display": "standalone", "theme_color": "#f2c14e",
                                     "icons": [{"src": "/pic/icon.png", "sizes": "512x512", "type": "image/png"}]})
PAGES["/recipes"] = ("<title>Recipes</title><link rel=manifest href=/recipes.json><style>body{margin:0;font-size:28px}a{display:block;height:30vh}</style>"
                     "<a href=/recipes/soup>soup</a><a href=/b target=_blank>blog</a><a href='http://127.0.0.1:{port}/recipes-signin'>sign in</a>")
PAGES["/recipes/soup"] = "<title>Soup</title><h1>the soup page</h1>"
PAGES["/recipes-signin"] = "<title>Sign in</title><h1>the sign-in page</h1>"
# Pop-ups (docs/site-features.md, Pop-ups): one the page opens on its own as it loads, and one
# a tap opens.
PAGES["/popups"] = ("<title>Popups</title><button id=tap style='display:block;width:100%;height:40vh;font-size:40px'>tap to open</button><script>"
                    "tap.onclick = () => window.open('/popped-tapped');"
                    "setTimeout(() => window.open('/popped-untapped'), 300)</script>")
PAGES["/popped-tapped"] = "<title>Popped</title><p>popped"
PAGES["/popped-untapped"] = "<title>Popped</title><p>popped"
# A page that plays a quiet tone from a tap, and stops at the next, for a tab's sound mark.
for _name in ("one", "two"):
    PAGES["/seen-" + _name] = "<title>Seen %s</title><h1>Seen</h1><script>document.onvisibilitychange=()=>fetch('/told-%s-'+document.visibilityState)</script>" % (_name, _name)
PAGES["/tone"] = ("<title>Tone</title><button id=b style='display:block;width:100%;height:60vh;font-size:40px'>play</button><script>"
                  "let c;b.onclick=async()=>{if(c){await c.close();c=null;b.textContent='play';return fetch('/tone-off')}"
                  "c=new AudioContext();const o=c.createOscillator(),g=c.createGain();g.gain.value=.1;"
                  "o.connect(g).connect(c.destination);o.start();await c.resume();b.textContent='stop';fetch('/tone-on')}</script>")
# A video playing aloud at a tap on the page, which says twice a second that it plays on. A tap
# below it asks for picture-in-picture by hand, and says how that ended.
PAGES["/beside-film"] = "<title>Beside</title><h1>Another page</h1><p>Some words to read here.</p><input aria-label=note style='width:90%;height:48px'>"
PAGES["/film"] = ("<title>Film</title><video id=v src=/film.webm loop playsinline style='width:100%;display:block'></video>"
                  "<button id=b style='width:100%;height:20vh;font-size:40px'>play</button><button id=p style='width:100%;height:20vh;font-size:40px'>small</button><a href=/b style='display:block;height:12vh;font-size:40px'>A link</a><input aria-label=Comment style='width:100%;height:8vh;font-size:40px'><script>"
                  "b.onclick=()=>v.paused?v.play():v.pause();v.onplay=()=>fetch('/film-play');v.onpause=()=>fetch('/film-pause');"
                  "p.onclick=()=>v.requestPictureInPicture().then(()=>'ok',(e)=>e.name).then((w)=>fetch('/film-small-'+w));"
                  "setInterval(()=>{if(!v.paused)fetch('/film-on?'+v.currentTime)},500)</script>")
PAGES["/tone-two"] = PAGES["/tone"].replace("Tone", "Second tone", 1)
# A page that says whether it hears it is online, as it loads and at each change.
PAGES["/online"] = ("<title>Online</title><p>online</p><script>"
                    "const say = (w) => fetch('/said?' + w + '=' + navigator.onLine);"
                    "say('online-load'); ononline = onoffline = () => say('online-change');</script>")
# A page with unsaved work: its beforeunload asks before it goes, once a person has used it.
PAGES["/unsaved"] = ("<title>Unsaved</title><style>button{display:block;width:100%;height:60vh;font-size:40px}</style>"
                     "<button id=w>unsaved work</button><script>"
                     "w.onclick = () => fetch('/said?used=1');"
                     "onbeforeunload = e => e.preventDefault();</script>")
# The same, and it asks for a name once /now says so.
PAGES["/later"] = PAGES["/unsaved"].replace("</script>", "const t = setInterval(async () => {"
                     "if (!(await (await fetch('/now')).text()).includes('ask')) return;"
                     "clearInterval(t); fetch('/said?name=' + prompt('Name?', '')); }, 500);</script>")
PAGES["/now"] = "wait"
PAGES["/dialogs"] = ("<title>Dialogs</title><style>button{display:block;width:100%;height:30vh;font-size:40px}</style>"
                     "<button id=c>confirm</button><button id=p>prompt</button><button id=al>alert</button><script>"
                     "const say = (what, v) => fetch('/said?' + what + '=' + encodeURIComponent(String(v)));"
                     "c.onclick = () => say('confirm', confirm('Go on?'));"
                     "p.onclick = () => say('prompt', prompt('Name?', ''));"
                     "al.onclick = () => { alert('Hello'); say('alert', 'closed'); };</script>")


# Passkeys (docs/passkeys.md): make saves one for ada, use signs in with whichever the person
# chooses, and each tells the server how it ended.
# The downloads under /slow/ whose app stopped reading before the end.
BROKEN = set()

PAGES["/passkey"] = ("<title>Passkey</title><style>button{display:block;width:100%;height:30vh;font-size:40px}</style>"
                     "<button id=m>make</button><button id=u>use</button><script>"
                     "const say = (what, p) => p.then((v) => v, (e) => 'refused ' + e.name).then((v) => fetch('/said?' + what + '=' + encodeURIComponent(v)));"
                     "m.onclick = () => say('make', navigator.credentials.create({publicKey: {challenge: new Uint8Array(16), rp: {name: 'Passkeys'},"
                     "user: {id: new TextEncoder().encode('ada'), name: 'ada@example.com', displayName: 'Ada'},"
                     "pubKeyCredParams: [{type: 'public-key', alg: -7}], authenticatorSelection: {residentKey: 'required'}}})"
                     ".then((c) => 'made ' + c.response.getTransports().join() + ' ' + c.response.getPublicKeyAlgorithm() + ' ' + (c.response.getPublicKey() ? 'key' : 'nokey')));"
                     "u.onclick = () => say('use', navigator.credentials.get({publicKey: {challenge: new Uint8Array(16)}})"
                     ".then((c) => 'used ' + new TextDecoder().decode(c.response.userHandle)));</script>")

PAGES["/passkey-one"] = PAGES["/passkey"].replace("<button id=u>", "<button id=u style=display:none>")


# A sign-in (docs/password-autofill.md): an email and a password, big enough to tap, which
# tells the server what they hold once both hold something. Not at /signin, which is the
# server's own path for a sign-in over HTTP, answered before these pages; and with no "Sign in"
# among its words, which is how screen_parts knows the shell's own sign-in dialog.
PAGES["/login"] = ("<title>A login form</title><style>input{display:block;width:90%;height:12vh;font-size:40px;margin:4vh auto}</style>"
                    "<form onsubmit='event.preventDefault()'><input id=e name=email type=email><input id=p name=password type=password></form><script>"
                    "document.addEventListener('input', () => e.value && p.value && fetch('/said?filled=' + encodeURIComponent(e.value + ' ' + p.value)));</script>")
# The same sign-in, whose form goes through: its button first, clear of the keyboard, and a
# tap on it sends the form and takes the tab on to a page with no sign-in. Its path doesn't
# begin as /login does: the address field would complete /login to it once it was visited.
PAGES["/onward"] = ("<title>A login form that goes on</title><style>input,button{display:block;width:90%;height:9vh;font-size:40px;margin:3vh auto}</style>"
                       "<form onsubmit=\"event.preventDefault(); location.href='/signed-in'\"><button id=go>Go on</button>"
                       "<input id=e name=email type=email><input id=p name=password type=password></form>")
PAGES["/signed-in"] = "<title>Signed in</title><p>signed in"
# A sign-up, for a generated password (docs/password-autofill.md, recommendation 7): an email,
# a new password and its confirm field. The server is told the length of what the two hold
# once they hold the same, which a pick of a generated password does.
PAGES["/create-account"] = ("<title>Create an account</title><style>input{display:block;width:90%;height:9vh;font-size:40px;margin:3vh auto}</style>"
                            "<h1>Create an account</h1><form onsubmit='event.preventDefault()'><input id=e name=email type=email autocomplete=username>"
                            "<input id=p name=new-password type=password autocomplete=new-password><input id=c name=confirm-password type=password autocomplete=new-password></form><script>"
                            "document.addEventListener('input', () => p.value && p.value === c.value && fetch('/said?generated=' + p.value.length));</script>")


# A page's camera (docs/media-permissions.md): a tap asks for it, and the page tells the server
# how it ended, the stream's track or the error's name.
# Asks for the camera at the first touch, before the finger is up, as a page that wants the
# second tap to land on Allow would (question_wait).
# Asks for the camera 2 s after a tap on it.
PAGES["/asks-soon"] = ("<title>Soon</title><body style='margin:0;height:100vh'>press<script>"
                       "addEventListener('pointerdown', () => setTimeout(() => navigator.mediaDevices.getUserMedia({video: true})"
                       ".then((s) => { s.getTracks().forEach((t) => t.stop()); return 'ok'; }, (e) => e.name)"
                       ".then((v) => fetch('/said?soon=' + encodeURIComponent(v))), 2000), {once: true});</script>")
# A link that asks for the camera as a finger comes down on it, and tells of its hold.
PAGES["/asks-held"] = ("<title>Held</title><a id=a href=/b style='position:fixed;inset:0;font-size:40px'>hold</a><script>"
                       "a.addEventListener('pointerdown', () => navigator.mediaDevices.getUserMedia({video: true})"
                       ".then((s) => { s.getTracks().forEach((t) => t.stop()); return 'ok'; }, (e) => e.name)"
                       ".then((v) => fetch('/said?held=' + encodeURIComponent(v))), {once: true});"
                       "addEventListener('contextmenu', () => fetch('/said?menu'));</script>")
PAGES["/quick"] = ("<title>Quick</title><body style='margin:0;height:100vh'>press<script>"
                   "let asked; addEventListener('pointerdown', () => { if (asked) return; asked = 1; fetch('/said?quick=asked');"
                   "navigator.mediaDevices.getUserMedia({video: true}).then("
                   "(s) => { s.getTracks().forEach((t) => t.stop()); return 'ok'; }, (e) => e.name)"
                   ".then((v) => fetch('/said?quick=' + encodeURIComponent(v))); });</script>")


PAGES["/camera"] = ("<title>Camera</title><button id=c style='position:fixed;inset:0;width:100%;height:100%;font-size:40px'>camera</button><script>"
                    "c.onclick = () => navigator.mediaDevices.getUserMedia({video: true}).then("
                    "(s) => { s.getTracks().forEach((t) => t.stop()); return 'ok'; }, (e) => e.name)"
                    ".then((v) => fetch('/said?camera=' + encodeURIComponent(v)));</script>")


# A site's questions (native_site_questions): a tap asks for what the address names, the camera,
# the microphone or both (video, audio, videoaudio), or notifications (alerts), and
# the page tells the server how it ended, with the address's own tag. One ending in -hidden asks by
# itself, 3 s after its tab is left, and tells the server as it does.
PAGES["/asks"] = ("<title>Asks</title><button id=c style='position:fixed;inset:0;width:100%;height:100%;font-size:40px'>ask</button><script>"
                  "const q = location.search.slice(1), what = q.split('-')[0]; document.title = 'Asks ' + what;"
                  "const ask = { alerts: () => Notification.requestPermission() };"
                  "const media = () => navigator.mediaDevices.getUserMedia({video: what.includes('video'), audio: what.includes('audio')})"
                  ".then((s) => { s.getTracks().forEach((t) => t.stop()); return 'ok'; }, (e) => e.name);"
                  "c.onclick = () => (ask[what] || media)().then((v) => fetch('/said?asks=' + q + '-' + v));"
                  "if (q.endsWith('-hidden')) document.addEventListener('visibilitychange', () => setTimeout(() => { fetch('/asking?' + q); c.onclick(); }, 3000), {once: true});</script>")


# A page's position (page_location): a tap asks for it afresh, and the page tells the server what it
# heard, the place and how sure Android was, or the error's number. It asks for high accuracy, which
# has Android use its GPS; one at an address with "plain" doesn't, as most sites don't.
PAGES["/where"] = ("<title>Where</title><button id=c style='position:fixed;inset:0;width:100%;height:100%;font-size:40px'>where</button><script>"
                   "c.onclick = () => new Promise((r) => navigator.geolocation.getCurrentPosition("
                   "(p) => r(['at', p.coords.latitude, p.coords.longitude, p.coords.accuracy].join('_')), (e) => r('refused' + e.code), {maximumAge: 0, timeout: 180000, enableHighAccuracy: !location.search.includes('plain')}))"
                   ".then((v) => fetch('/said?where=' + location.search.slice(1) + '=' + v));</script>")


# A page's own message and its camera question at one tap: the message at once, or 2 s later, over
# the question. The page tells the server how each ended.
PAGES["/both"] = ("<title>Both</title><button id=c style='position:fixed;inset:0;width:100%;height:100%;font-size:40px'>both</button><script>"
                  "const q = location.search.slice(1), say = () => { const yes = confirm('Go on?'); fetch('/said?both=' + q + '-' + yes); };"
                  "c.onclick = () => { navigator.mediaDevices.getUserMedia({video: true}).then((s) => { s.getTracks().forEach((t) => t.stop()); return 'ok'; }, (e) => e.name)"
                  ".then((v) => fetch('/said?camera=' + q + '-' + v)); q.startsWith('later') ? setTimeout(say, 2000) : q.startsWith('under') ? setTimeout(say, 6000) : say(); };</script>")


# A field being typed in as the page asks for the camera, 2 s after the field is tapped. Its text
# and where the caret stands go to the server at each letter, and the answer as it comes.
PAGES["/typing-asks"] = ("<title>Typing</title><input id=c value=hello style='position:fixed;inset:0;width:100%;height:100%;font-size:40px'><script>"
                         "c.addEventListener('click', () => { c.setSelectionRange(2, 2); setTimeout(() => navigator.mediaDevices.getUserMedia({video: true})"
                         ".then(() => 'ok', (e) => e.name).then((v) => fetch('/said?typing-answer=' + v)), 2000); }, {once: true});"
                         "c.oninput = () => fetch('/said?typed=' + c.value + '-' + c.selectionStart);</script>")


# A page's notifications (docs/daily-driver.md, Notifications): a tap asks for them, its
# service worker shows one, and a click on that opens /note-opened, as a chat's does.
PAGES["/notify"] = ("<title>Alerts</title><button id=c style='position:fixed;inset:0;width:100%;height:100%;font-size:40px'>alerts</button><script>"
                    "c.onclick = async () => { const p = await Notification.requestPermission(); let v = p;"
                    "if (p === 'granted') try { await navigator.serviceWorker.register('/notify-worker.js');"
                    "const r = await navigator.serviceWorker.ready;"
                    "await r.showNotification('Alert from the page', {body: 'Its words', tag: 'alert'}); v = 'shown'; }"
                    "catch (e) { v = e.name; } fetch('/said?alerts=' + v); };</script>")
# The same for a site in a workspace of its own, whose storage alone has the name it keeps.
PAGES["/work-alerts"] = PAGES["/notify"].replace("async () => {", "async () => { localStorage.who = 'Work';")
# The same, showing two.
PAGES["/two-alerts"] = PAGES["/notify"].replace("await r.showNotification(", "await r.showNotification('An earlier alert', {body: 'Shown first', tag: 'earlier'}); await r.showNotification(")
PAGES["/note-opened"] = ("<title>Alert page</title><h1>Opened by the alert</h1>"
                         "<script>fetch('/said?opened-in=' + (localStorage.who || 'Main'))</script>")
ALERTS_WORKER = ("addEventListener('notificationclick', (e) => { e.notification.close();"
                 "e.waitUntil(clients.openWindow('/note-opened').then((w) => fetch('/said?opened=' + !!w), (x) => fetch('/said?opened=' + x.name))); });")
# A site's pushes (pushes): its page subscribes with the run's key, in KEY's place. Its worker tells the
# site as it begins, works as long as it is told, and shows a notification unless told not to. Its
# scope is its own: with page_notifications' worker in charge of the same one, the first push went
# to that worker, which ignores it.
PUSH_PAGE = ("<title>Pushes</title><button id=c style='position:fixed;inset:0;width:100%;height:100%;font-size:40px'>push</button><script>"
                  "c.onclick = async () => { let v; try { await Notification.requestPermission();"
                  "await navigator.serviceWorker.register('/push-worker.js', {scope: '/push'}); const r = await navigator.serviceWorker.ready;"
                  "v = JSON.stringify(await r.pushManager.subscribe({userVisibleOnly: true, applicationServerKey: 'KEY'}));"
                  "} catch (e) { v = 'failed: ' + e; } fetch('/said?push=' + encodeURIComponent(v)); };</script>")
PUSH_WORKER = ("onpush = (e) => e.waitUntil((async () => { const m = e.data.json(); await fetch('/said?begun=' + m.text);"
               "await new Promise((r) => setTimeout(r, m.work));"
               "if (!m.silent) await registration.showNotification('Push', {body: m.text, tag: m.text}); await fetch('/said?got=' + m.text + '&online=' + navigator.onLine); })());"
               "onnotificationclick = (e) => { e.notification.close(); e.waitUntil(clients.openWindow('/note-opened')); };")


# A page that fills the screen at a tap, as a video's full screen does, and says when it has
# and how big it is then, in device pixels. Its one colour is the screen's wherever it shows.
# A file input over the whole page, which says which file it got, or that the picker closed.
PAGES["/upload"] = ("<title>Upload</title><input type=file id=f style='position:fixed;inset:0;width:100%;height:100%;opacity:0'><script>"
                    "f.onchange = () => fetch('/said?file=' + encodeURIComponent([...f.files].map(x => x.name + ':' + x.size).join(',')));"
                    "f.oncancel = () => fetch('/said?cancelled');</script>")
# The same for a whole folder, which says each file's place in it and size.
PAGES["/upload-folder"] = PAGES["/upload"].replace("type=file", "type=file webkitdirectory").replace("x.name + ", "x.webkitRelativePath + ").replace(".map(", ".sort((a, b) => a.name < b.name ? -1 : 1).map(")
PAGES["/full"] = ("<title>Full</title><button id=f style='position:fixed;inset:0;width:100%;height:100%;font-size:40px;border:0;background:#2e9d5b;color:#fff'>full</button><script>"
                  "let n = 0;"
                  "const size = () => document.fullscreenElement && fetch('/full-size?' + Math.round(visualViewport.width * devicePixelRatio) + 'x' + Math.round(visualViewport.height * devicePixelRatio) + 'x' + ++n);"
                  "f.onclick = () => document.documentElement.requestFullscreen().then(() => fetch('/full-on')).then(size);"
                  "visualViewport.onresize = size;"
                  "document.onfullscreenchange = () => document.fullscreenElement || fetch('/full-off');</script>")


# The Downloads page with five files, as the phone drew it, kept as it rendered (its
# styles inlined): with multisampled raster on a phone it left tiles undrawn, its header's
# among them, though Chrome drew it whole.
PAGES["/paint"] = open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "android-paint-page.html")).read().replace("<!doctype html>", "")


# /ranged/'s file, no two parts of it alike, and where each request for it began.
RANGED = b"".join(hashlib.sha256(b"%d" % n).digest() for n in range(40000000 // 32))
ranged_from = []
# The same for /breaks/, whose server breaks while BREAKS is set.
broken_from = []
BREAKS = threading.Event()
# Set when /slowstream/'s pieces may come (stream_download).
PIECES_GO = threading.Event()
server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Server)
threading.Thread(target=server.serve_forever, daemon=True).start()
PORT = server.server_port
BASE = "localhost:%d" % PORT
PAGES["/phone"] = PAGES["/phone"].replace("{port}", str(PORT))
PAGES["/recipes"] = PAGES["/recipes"].replace("{port}", str(PORT))


# Every adb call has a time limit: one screencap that never returned held a run for seven
# hours (2026-12-03). The longest call, installing the APK, takes under two minutes.
ADB_TIMEOUT = 300


def adb_run(args, timeout=ADB_TIMEOUT, **kw):
    """adb with args, as subprocess.run; one that hasn't returned in timeout seconds is killed
    and raises TimeoutError, which ends the part it is in as a failure."""
    try:
        return subprocess.run(ADB + list(args), timeout=timeout, **kw)
    except subprocess.TimeoutExpired:
        raise TimeoutError("adb %s gave no answer in %ds" % (" ".join(args), timeout))


def adb(*args):
    if "uiautomator" in args:
        # Android lets one program at a time read the screen, so the kept one makes way.
        screen_reader_stop()
    try:
        return adb_run(args, capture_output=True, text=True, errors="replace").stdout
    finally:
        if ACTS.intersection(args):
            SCREEN_READER["acted"] = time.time()


# The program that reads the screen for the run (ScreenReader.java), started at the first look.
SCREEN_READER = {"process": None, "jar": None, "talkback": False, "acted": 0}
# How long nothing on screen may have changed before a look, in milliseconds.
STILL = 300
# The commands that change what is on screen, for SETTLE.
ACTS = {"input", "statusbar", "am", "emu", "settings"}
# How long after a tap or a key the first look comes, in seconds: a sheet still on its way out
# takes the next tap, and Android isn't told of a web page's own animations.
SETTLE = 0.7


def screen_reader_stop():
    process, SCREEN_READER["process"] = SCREEN_READER["process"], None
    if process is not None:
        process.stdin.close()
        try:
            process.wait(5)
        except subprocess.TimeoutExpired:
            process.kill()


atexit.register(screen_reader_stop)


def screen_reader_line(process, wait):
    """One line of the reader's, or b"" if it ended or gave none in wait seconds."""
    return process.stdout.readline() if select.select([process.stdout], [], [], wait)[0] else b""


def screen_reader_start():
    """The reader, running. Raises where it can't be built or doesn't start."""
    if SCREEN_READER["jar"] is None:
        # Once a run: one that fails isn't tried again.
        SCREEN_READER["jar"] = ""
        newest = lambda pattern: max(glob.glob(os.path.join(SDK, pattern)), key=lambda f: [int(n) for n in re.findall(r"\d+", f)])
        with tempfile.TemporaryDirectory() as classes:
            subprocess.run(["javac", "-nowarn", "--release", "11", "-cp", newest("platforms/android-*/android.jar"), "-d", classes,
                            os.path.join(os.path.dirname(os.path.abspath(__file__)), "ScreenReader.java")], check=True, capture_output=True, timeout=60)
            jar = os.path.join(classes, "reader.jar")
            subprocess.run([newest("build-tools/*/d8"), "--min-api", "29", "--output", jar, os.path.join(classes, "ScreenReader.class")], check=True, capture_output=True, timeout=60)
            adb_run(["push", jar, "/data/local/tmp/pb-screen-reader.jar"], capture_output=True, check=True)
        SCREEN_READER["jar"] = "/data/local/tmp/pb-screen-reader.jar"
    if not SCREEN_READER["jar"]:
        raise OSError("not built")
    process = subprocess.Popen(ADB + ["shell", "-T", "CLASSPATH=/system/framework/uiautomator.jar:%s exec app_process /system/bin ScreenReader" % SCREEN_READER["jar"]],
                               stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, bufsize=0)
    if screen_reader_line(process, 15).strip() != b"ready":
        process.kill()
        SCREEN_READER["jar"] = ""
        raise OSError("didn't start, so uiautomator reads the screen in this run")
    return process


def screen_xml():
    """What Android has on screen, as uiautomator's XML; without </hierarchy> while it can't be
    read. With TalkBack on, by uiautomator itself, as a reader that stays keeps TalkBack silent."""
    if not SCREEN_READER["talkback"]:
        for _ in range(2):
            if SCREEN_READER["jar"] == "":
                break
            try:
                if SCREEN_READER["process"] is None:
                    SCREEN_READER["process"] = screen_reader_start()
                process = SCREEN_READER["process"]
                time.sleep(max(0, SCREEN_READER["acted"] + SETTLE - time.time()))
                process.stdin.write(b"%d\n" % STILL)
                lines = []
                while (line := screen_reader_line(process, 20)) not in (b"", b".\n"):
                    lines.append(line)
                if line:
                    return b"".join(lines).decode("utf-8", "replace")
            except (OSError, ValueError, subprocess.SubprocessError) as e:
                print("note: the kept screen reader: %s" % e, flush=True)
            screen_reader_stop()
    return adb("exec-out", "uiautomator", "dump", "/dev/tty")


def shot(name):
    """A picture of the screen as name.png; it is evidence, so one that can't be taken says so
    and the run goes on."""
    with open("%s/%s.png" % (OUT, name), "wb") as f:
        try:
            adb_run(["exec-out", "screencap", "-p"], timeout=60, stdout=f)
        except TimeoutError as e:
            print("no picture %s: %s" % (name, e), flush=True)


def until(condition, timeout=15):
    """Waits for condition to give something other than None or False, and returns it. When
    time runs out it returns None."""
    deadline = time.time() + timeout
    while True:
        value = condition()
        if value is not None and value is not False:
            return value
        if time.time() > deadline:
            return None
        time.sleep(0.1)


def still(find_node, timeout=20, hold=0.6):
    """Waits for a node to show and then to stay where it is, and returns it, or None. A bar
    over the foot of the page moves as the keyboard comes and goes, and a tap aimed at where a
    chip was a moment ago lands on the keyboard or the page."""
    deadline = time.time() + timeout
    last = None
    while time.time() < deadline:
        node = find_node()
        at = node.get("bounds") if node is not None else None
        if at is not None and at == last:
            return node
        last = at
        time.sleep(hold)
    return None


def asked(path, timeout=15):
    """Waits until the page has asked the local server for a path that starts this way."""
    return until(lambda: any(s.startswith(path) for s in served), timeout)


# What is on the screen, asked from the app. Content gives Android's accessibility tree one
# WebView per page it shows: the shell and the shown tab's page. Settings is a tab of ours, so
# while it is the shown tab its page is "settings" too, as the shell then offers Close Settings.
# A node's attributes are Android's: class, text, content-desc (an aria-label), focused,
# selected, and bounds in device pixels.
PASSKEY_TITLES = ("Create a passkey", "Set a screen lock first", "Already saved")

PARTS = {
    # The shell, or, while a page's dialog or the Custom colour sheet shows, it alone, as a
    # modal dialog hides the rest of the shell from the tree: a page dialog's title, Go's
    # words, ends in " says" or is Sign in. A modal sheet of the shell's own is known by a
    # label only it has: the Custom colour sheet by its Deepest shade, as Settings' frame
    # colours also have a "Custom colour" swatch.
    # A passkey request's card is a page dialog too, titled by its step.
    "shell": lambda labels: "Menu" in labels or "Deepest" in labels or any(l.endswith(" says") or " says. " in l or l == "Sign in" or l in PASSKEY_TITLES or l.startswith("Sign in to ") for l in labels),
    "page": lambda labels: "Menu" not in labels,
}
# A WebView's own text is its document's title. Every shell's is "Project B"
# (shell/src/apps/shell/*/index.html) and no page of ours has it, so it tells the shell even
# while the soft keyboard has put the toolbar, and Menu with it, aside; and Settings on a phone
# is titled Settings, its Close Settings being in that toolbar.
SHELL_TITLE = "Project B"


def screen_parts():
    """The parts on screen now, by name. Empty while Android can't read the screen, as during
    an animation, or before content has built its tree."""
    out = screen_xml()
    if "</hierarchy>" not in out:
        return {}
    root = ET.fromstring(out[:out.rindex("</hierarchy>") + len("</hierarchy>")])
    parts = {}
    for view in root.iter("node"):
        # A native shell's root view says so by its class (docs/native-shell.md); its
        # controls carry the same labels a shell page's do.
        if view.get("class") == "dev.projectb.browser.NativeShell":
            parts["shell"] = view
        elif view.get("class") == "android.webkit.WebView":
            labels = {n.get("content-desc") for n in view.iter("node")} | {n.get("text") for n in view.iter("node")}
            # Settings is titled so, and stays a page while its own Custom colour sheet shows.
            name = "shell" if view.get("text") == SHELL_TITLE else "page" if view.get("text") == "Settings" else next(name for name, test in PARTS.items() if test(labels))
            # The shell under a page in full screen draws nothing, so it reads as a page too:
            # the page is the one with words in it, or failing that more in it, as a page with
            # only a field. Words under the view, not its own: its own text is its document's
            # title, which the shell has too.
            def weight(v):
                inside = list(v.iter("node"))[1:]
                said = {n.get("content-desc") for n in inside} | {n.get("text") for n in inside}
                return (not said <= {None, ""}, len(inside))
            if name in parts and weight(parts[name]) >= weight(view):
                continue
            parts[name] = view
    shell = parts.get("shell")
    if "page" in parts and shell is not None and (parts["page"].get("text") == "Settings" or any(n.get("content-desc") == "Close Settings" for n in shell.iter("node"))):
        parts["settings"] = parts["page"]
    return parts


def close_settings():
    """Closes the settings tab by the shell's close in the address's place, as any tab of ours."""
    press("Close Settings")
    until(lambda: "settings" not in screen_parts())


def page_part():
    """The page's own node, waited for: a page asked for a moment ago may not be drawn yet."""
    return until(lambda: screen_parts().get("page"))


def find(part, **want):
    """The first node in a part of the screen whose attributes are all as wanted, or None.
    A wanted value is the attribute's text, or a function of it. label is content-desc,
    kind is class."""
    names = {"label": "content-desc", "kind": "class"}
    view = screen_parts().get(part)
    for node in view.iter("node") if view is not None else ():
        if all(v(node.get(names.get(k, k))) if callable(v) else node.get(names.get(k, k)) == v for k, v in want.items()):
            return node
    return None


def first(*finds):
    """The node the first of finds gives, each a function giving a node or None, or None. A node
    with no children is false, so `find(...) or find(...)` passes over the one it found."""
    for f in finds:
        node = f()
        if node is not None:
            return node
    return None


def see(part, timeout=20, **want):
    """Waits for such a node to show, and returns it."""
    node = until(lambda: find(part, **want), timeout)
    if node is None:
        raise TimeoutError("never showed in the %s: %s" % (part, want))
    return node


def box(node):
    """A node's place on the screen: left, top, right, bottom. A node that isn't there ends the
    part as a step whose screen never came, not as the driver's own crash."""
    if node is None:
        raise TimeoutError("a node the step needed isn't on the screen")
    return tuple(map(int, re.findall(r"\d+", node.get("bounds"))))


def middle(node):
    left, top, right, bottom = box(node)
    return (left + right) // 2, (top + bottom) // 2


def tap(point):
    adb("shell", "input", "tap", str(point[0]), str(point[1]))


# A question's answers take no press in its first half second, once its sheet has slid up
# (sdk/question.js, Wait.kt).
QUESTION_WAIT = 0.5


def answer(node):
    """Taps an answer of a question, as someone who has read it does: when it takes presses. The
    node shows once the sheet is at rest or nearly, so the wait is counted from now, the last of
    the slide on top."""
    time.sleep(QUESTION_WAIT + 0.4)
    tap(middle(node))


def open_details(timeout=10):
    """Opens a warning's Details (docs/cert-error-page.md), where alone its View certificate and
    Open anyway are, and waits until they take presses; answers whether it had one."""
    details = until(lambda: named("shell", "Details"), timeout)
    if details is None:
        return False
    tap(middle(details))
    time.sleep(QUESTION_WAIT + 0.4)
    return True


def finger(point, ms=150):
    """A tap as a finger makes it, down for a moment before it is up. `input tap` is up at
    once, before anything the touch set off has moved what is under it: it filled from a chip
    that a finger missed nearly every time (docs/fragility.md, "A tap on a saved login's chip
    lost")."""
    adb("shell", "input", "swipe", str(point[0]), str(point[1]), str(point[0]), str(point[1]), str(ms))


def quick_taps(point, seconds, first=None, then=""):
    """Taps at a point one straight after another for some seconds, in one command on the phone,
    after one at first if given, with then, more of its shell's words, at the end. Returns the
    longest time between two in ms, and how many there were."""
    one = "input tap %d %d; date +%%s%%N; "
    out = adb("shell", (one % first if first else "") + "timeout %s sh -c 'while :; do %sdone'; " % (seconds, one % point) + then)
    at = [int(t) for t in out.split()]
    return max(((b - a) // 1000000 for a, b in zip(at, at[1:])), default=9999), len(at)


def press(label):
    """Taps one of the shell's controls, found by its label."""
    tap(middle(see("shell", label=label)))


def menu(label):
    """Taps an item of the Mobile shell's menu sheet, which the ⋯ button opens. A tap the
    shell missed, as it can while it draws again after the GPU process died, is tried once
    more."""
    for _ in range(3):
        press("Menu")
        if until(lambda: find("shell", label=label), 5) is not None:
            break
    # The sheet slides up: an item found while it moves is tapped where it was, which can be
    # another item by then (Find in page opened Bookmarks). Its place twice the same first.
    where = lambda: (lambda n: n.get("bounds") if n is not None else None)(find("shell", label=label))
    last = None
    for _ in range(20):
        now = where()
        if now is not None and now == last:
            break
        last = now
        time.sleep(0.15)
    press(label)


def keyboard_away():
    """Puts away the keyboard a new tab the person asked for brings up, as Back does, for what
    is under it."""
    until(keyboard_shown, 10)
    key(4)
    until(lambda: not keyboard_shown(), 5)


def new_tab():
    """A new tab from the menu, its page whole: its address has the keyboard, put away."""
    menu("New Tab")
    keyboard_away()


def copy_link(row="Copy link"):
    """Copy link, or another row that copies, in the sheet shown, and the system's own card for what was copied gone: from
    Android 13 it lies over the bar at the foot for some seconds, and a hold there went to its
    Quick Share."""
    tap(middle(see_named("shell", row)))
    until(lambda: named("shell", row) is None, 5)
    card = lambda: "ClipboardOverlay" in adb("shell", "dumpsys", "window", "windows")
    if until(card, 3):
        until(lambda: not card(), 20)


def said(part, *words):
    """The first node in a part whose label or text has every one of words: a row of two lines
    is one name to Android, put together its own way in each shell."""
    has = lambda t: all(w in (t or "") for w in words)
    return first(lambda: find(part, label=has), lambda: find(part, text=has))


def tabs_page_field():
    """The Tabs page's field in the bar, or None: the one field there, beside the page's Grid
    button. Its name is checked where uiautomator gives a web field's, from Android 16 on."""
    field = find("shell", kind=FIELD)
    if field is None or named("shell", "Grid") is None:
        return None
    told = any("Search tabs or visit a site" in v for v in field.attrib.values())
    return field if told or int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0) < 36 else None


def host(address):
    """An address's host, without www., which the Mobile shell's address pill shows at rest,
    alone or in the whole address."""
    return re.sub(r"^https?://(www\.)?", "", address).split("/")[0]


def key(code):
    adb("shell", "input", "keyevent", str(code))


def type_text(text):
    adb("shell", "input", "text", text.replace(" ", "%s"))


def type_address(text):
    """Types in the address field. On Android 17 a key at a time, as fast as a quick typist:
    its Gboard takes the field's completion away by an old count of it, and letters of one
    `input text` burst went with it, so a drive opened another address (docs/fragility.md, "An
    address typed in a burst lost letters"). Each key is its own command, all in one shell."""
    if int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0) < 37:
        return type_text(text)
    keys = " ".join(shlex.quote(c.replace(" ", "%s")) for c in text)
    adb("shell", 'for c in %s; do input text "$c"; done' % keys)


def type_in_tabs_field(text, tries=3):
    """Types text in the Tabs page's field, which has the keyboard, and reads it back: Android
    10's Gboard now and then put a burst's first letter in twice, "llocalhost" (gate-ps,
    2026-12-18), and once a last one, "/cl". A field that shows otherwise is emptied, with
    End and as many Deletes as it holds, and typed again; a note line says so. It returns
    what the field shows at the end."""
    for attempt in range(tries):
        type_text(text)
        got = until(lambda: (lambda f: f is not None and f.get("text") == text)(tabs_page_field()), 3)
        field = tabs_page_field()
        now = field.get("text") if field is not None else None
        if got:
            return now
        print("note  type_in_tabs_field(%r): the field showed %r; typed again" % (text, now), flush=True)
        key(123)  # End
        adb("shell", "input", "keyevent", *(["67"] * (len(now or "") + 2)))
        until(lambda: (lambda f: f is not None and not f.get("text"))(tabs_page_field()), 3)
    return now


def type_in_bar(text):
    """Taps the address field and types, waiting for the field to have the keyboard and
    then to show what was typed."""
    field = see("shell", kind=FIELD)
    left, top, right, bottom = box(field)
    if bottom - top < 8:
        # Android 10's uiautomator cuts every box at the screen's height less its bars, and takes
        # a faked cutout off twice, in its own Settings and launcher too: a bar at the foot reads
        # as a line at its own top. It is drawn whole, 48dp down from there.
        bottom = top + 48 * int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) // 160
    tap(((left + right) // 2, (top + bottom) // 2))
    see("shell", kind=FIELD, focused="true")
    type_address(text)
    return see("shell", kind=FIELD, text=lambda shown: shown.lower().startswith(text.lower()))


def go(text):
    """Types text in the address field and presses Enter. When it is one of this server's
    addresses and the server isn't asked for it within 10 s, a note line says what the field
    showed at Enter and what the server was asked for instead, without holding the part up:
    download_again's third ask went once to /a, the field's completion, while the field had
    shown the whole typed address, and nothing in the log said where Enter had gone
    (emu-16k, 2026-12-03)."""
    shown = type_in_bar(text).get("text")
    since = time.time()
    key(66)
    if not text.startswith(BASE + "/"):
        return
    path = text[len(BASE):]

    def watch():
        time.sleep(10)
        after = [p for t, p in asked_at if t >= since]
        if not any(p.startswith(path) for p in after):
            print("note  go(%s): the server wasn't asked for it within 10 s of Enter; the field showed %r at Enter; asked since: %s"
                  % (text, shown, after[:6]), flush=True)
    threading.Thread(target=watch, daemon=True).start()


def page_top():
    """A point just inside the top of the shown page, right under the shell's rows."""
    left, top, right, _ = box(see("page"))
    return (left + right) // 2, top + 10


def install_apk(apk):
    """Installs apk over the app, -d letting an older one go over a newer, as comparing
    releases needs, never incremental: adb picks it on some emulators, and the app then dies
    of SIGBUS in libproject_b_content.so at every start, as its library pages arrive late.
    The app is stopped first. Android 17 updates a running app by putting a placeholder in its
    task and starting the app again once the update is in; the next part's clear_data killed
    that start, and its own start came while that process went and never attached: gate-sf's
    settings_keeps_its_size, after update_on_the_phone's reinstall, 2026-11-28."""
    adb("shell", "am", "force-stop", PACKAGE)
    return adb("install", "-r", "-d", "--no-incremental", apk)


def clear_data():
    """The app's data cleared, then its automatic updates turned off, as a person can in
    Settings: a test build older than the published release found that release at its first
    check and downloaded it mid-run, and its notification and update bar moved what the parts
    read (downloads' tap opened the group's summary; keyboard_bars and page_full_screen read
    the page 170 px short), 2026-11-26. update_on_the_phone and update_notification clear the
    data themselves (update_ready), so they update as a new profile does."""
    adb("shell", "pm", "clear", PACKAGE)
    if not updates_off():
        print("note  the app's automatic updates are still on: this phone gives neither run-as nor su", flush=True)


def updates_off():
    """Whether the file that turns automatic updates off is in the app's data, written there as
    the app, or as root where the app is a signed build: run-as refuses those, and its refusal
    went unread until relaunch_on_the_phone installed a newer Dev, 2026-12-25."""
    folder, file = "app_project_b/profile/updates/amarit", "app_project_b/profile/updates/amarit/settings.json"
    write = "mkdir -p %s && echo '{\"auto_update\":false}' > %s && cat %s" % (folder, file, file)
    if "false" in adb("shell", "run-as %s sh -c %s 2>&1" % (PACKAGE, shlex.quote(write))):
        return True
    as_root = "cd /data/data/%s && %s && chown -R $(stat -c %%u:%%g .) app_project_b && chcon -R $(ls -Zd . | cut -d' ' -f1) app_project_b" % (PACKAGE, write)
    return "false" in adb("shell", "su 0 sh -c %s 2>&1" % shlex.quote(as_root))


def start_app(args):
    """am start with args. After the app's data is cleared Android goes on removing its old
    task, and once ended the app started meanwhile with it, 42 ms in: am start then waits for
    good (emu-5600, 2026-12-25). Ended with that reason, and only then, it is started again."""
    removed = lambda: sum(PACKAGE + "," in line and "remove task" in line for line in adb("logcat", "-d", "-b", "events", "-s", "am_kill").splitlines())
    before = removed()
    try:
        adb_run(args, timeout=60, capture_output=True)
    except TimeoutError:
        if removed() == before:
            raise
        print("note  Android ended the app as it started, removing the task of the one before; started again", flush=True)
        adb(*args)


def launch(block=""):
    adb("shell", "am", "force-stop", PACKAGE)
    # A notification shade left pulled down, by a person or a probe, covers the app and takes
    # every touch: emu-37's whole run failed at its first step so, 2026-11-21.
    adb("shell", "cmd", "statusbar", "collapse")
    # Android takes the app zygote down a few seconds after a force stop. A start inside that window
    # reused the dying zygote once and hung for good, so wait it out. Killing it ourselves is worse:
    # the system never makes another, and no renderer starts.
    until(lambda: PACKAGE + "_zygote" not in adb("shell", "ps", "-A", "-o", "NAME"))
    # Tabs come back at start, and one of our pages (Downloads, Settings) has no address field
    # to type in: each part starts fresh, on a web tab, as it expects.
    adb("shell", "rm", "-f", "/data/data/%s/%s/session.json" % (PACKAGE, PROFILE))
    # The first start after the app's data was cleared would open the welcome over the
    # screen (docs/onboarding.md): each part starts past it, as its Skip setup does.
    args = ["shell", "am", "start", "-W", "-n", PACKAGE + "/" + ACTIVITY, "--ez", "skip-welcome", "true"]
    if block:
        args += ["--es", "block", block]
    start_app(args)
    # Content starts in the background, so the window shows before the shell does.
    see("shell", timeout=60, label="Menu")
    # The shell asked for is the one that loaded: the native one's root view is its own, the
    # web one's a WebView. Setting the wrong pref once left every native part on the web
    # shell, passing while testing the wrong one.
    native = until(lambda: screen_parts().get("shell")).get("class") == "dev.projectb.browser.NativeShell"
    if native != (asked_shell == "mkshell"):
        # A TimeoutError, as a screen that never came: the part fails and the run goes on.
        raise TimeoutError("asked for the %s shell, and the %s one loaded" % (asked_shell or "phone's own", "native" if native else "web"))
    # A run that ended in a kill leaves a notice over the top of the page. It is shell, so
    # it would take the touches meant for the page.
    # The Mobile shell's has Dismiss.
    dismiss = lambda: first(lambda: find("shell", label="Close"), lambda: find("shell", text="Dismiss"))
    notice = dismiss()
    if notice is not None:
        tap(middle(notice))
        until(lambda: dismiss() is None)


def processes():
    """The device's processes as (pid, name)."""
    return [tuple(line.split()) for line in adb("shell", "ps", "-A", "-o", "PID,NAME").splitlines() if len(line.split()) == 2]


def store_rows(query, *args):
    """The rows a query gives on the app's store.db (docs/store.md), none while there is no
    store: the database and its WAL are copied off the device and read here."""
    folder = os.path.join(OUT, "store")
    os.makedirs(folder, exist_ok=True)
    for suffix in ("", "-wal"):
        with open(os.path.join(folder, "store.db" + suffix), "wb") as f:
            adb_run(["exec-out", "cat", "/data/data/%s/%s/store.db%s" % (PACKAGE, PROFILE, suffix)], stdout=f)
    # The index of the WAL is made again from the copy.
    if os.path.exists(os.path.join(folder, "store.db-shm")):
        os.remove(os.path.join(folder, "store.db-shm"))
    db = sqlite3.connect(os.path.join(folder, "store.db"))
    try:
        return db.execute(query, args).fetchall()
    except sqlite3.Error:
        return []
    finally:
        db.close()


def history():
    """Go's history, each address with its title."""
    return dict(store_rows("SELECT url, title FROM history"))


def visited(url):
    return url in history()


def history_title(url):
    return history().get(url)


def children():
    """The app's child processes as (pid, process name), from what the system knows it bound.
    Only live ones: the system can keep a service's record of a process long gone, such as one
    stopped and killed by a test, across later runs of the app."""
    alive = {pid for pid, _ in processes()}
    out = []
    pending = False
    for line in adb("shell", "dumpsys", "activity", "services", PACKAGE).splitlines():
        if "ServiceRecord{" in line:
            pending = (PACKAGE + "/" in line) and "ProcessService" in line
        elif pending and "app=ProcessRecord{" in line:
            pid, name = line.split("ProcessRecord{")[1].split()[1].split(":", 1)
            if pid in alive:
                out.append((pid, name.split("/")[0]))
            pending = False
    return out


def go_library_mappings(pid):
    """How many executable mappings of libcore.so a process has. Android either unpacks a library
    to a file or maps it straight from the APK, where it shows as a stretch of the APK."""
    start, end = go_library_span()
    count = 0
    for line in adb("shell", "cat", "/proc/%s/maps" % pid).splitlines():
        parts = line.split()
        if len(parts) < 6 or "r-xp" not in parts[1] or PACKAGE + "-" not in parts[5]:
            continue
        if parts[5].endswith("/libcore.so"):
            count += 1
        elif parts[5].endswith("base.apk") and start <= int(parts[2], 16) < end:
            count += 1
    return count


def go_library_span():
    """Where lib/arm64-v8a/libcore.so sits in the APK, from the zip's own directory."""
    with zipfile.ZipFile(APK) as z:
        info = z.getinfo("lib/arm64-v8a/libcore.so")
    # The stored data begins just after the local header, a few hundred bytes at most.
    return info.header_offset, info.header_offset + 4096 + info.file_size


def check(name, ok, detail=""):
    results.append((name, bool(ok), detail))
    print("%s  %s  %s" % ("ok  " if ok else "FAIL", name, detail), flush=True)


def status(url, word):
    """Waits for the address pill to show url's host, alone or in the whole address, then
    says whether the shell marks it with this word: Blocked, Failed or Crashed."""
    see("shell", kind=FIELD, text=lambda shown: host(url) in (shown or ""))
    return until(lambda: find("shell", text=word) is not None)


# The app's processes the run crashed itself, which the check at its end lets pass.
CRASHED = []


def crash_the_app():
    """Ends the app's own process as a segmentation fault does."""
    pid = adb("shell", "pidof", PACKAGE).strip().split()[0]
    CRASHED.append(int(pid))
    adb("shell", "kill", "-SEGV", pid)


def alive():
    return PACKAGE in [name for _, name in processes()]


def turn(rotation):
    """Turns the phone and waits for the page to have the new shape."""
    adb("shell", "settings", "put", "system", "accelerometer_rotation", "0")
    adb("shell", "settings", "put", "system", "user_rotation", str(rotation))

    def turned():
        page = find("page")
        if page is None:
            return False
        left, top, right, bottom = box(page)
        return (right - left > bottom - top) == (rotation == 1)

    return until(turned)


def url(path):
    return "http://%s%s" % (BASE, path)


def browsing():
    """Pages, tabs, settings, touches and the gate, in one sitting."""
    launch(block="blocked.test")
    shot("01-opens-empty")

    # Type a URL.
    go(BASE + "/a")
    check("typing a URL loads it", asked("/a"))
    check("the visit reached Go's history", until(lambda: visited(url("/a"))))
    # Chromium takes its version from the app's on Android unless the app hands it its own
    # (docs/fragility.md, "A Dev build that never started"): sites were told Chrome/0.0.0.0.
    major = open(os.path.join(ROOT, "CHROMIUM_VERSION")).read().split(".")[0]
    check("pages are told Chromium's own version, Chrome/%s" % major, agents and "Chrome/%s." % major in agents[-1], agents[-1:])
    shot("02-page-a")

    # A tap on the page belongs to the page.
    tap(middle(see("page", label="to b")))
    check("a tap on a link in the page reaches the page", asked("/b"))
    shot("03-link-tapped")

    # Back, forward, reload through the shell's menu sheet.
    served.clear()
    menu("Back")
    check("back returns to the page before", asked("/a"), str(served))
    served.clear()
    menu("Forward")
    check("forward returns to the page after", asked("/b"), str(served))
    served.clear()
    menu("Reload")
    check("reload asks the server again", asked("/b"), str(served))
    check("an emoji in a title reaches Go whole", until(lambda: history_title(url("/b")) == "Page B \U0001F642"),
          repr(history_title(url("/b"))))

    # Tabs: New Tab is in the menu, the count opens the switcher, a card per tab. A new tab
    # asked for shows the new tab page, its address focused and the keyboard up
    # (docs/daily-driver.md, A new tab).
    menu("New Tab")
    see("shell", text="Frequently visited")
    check("a new tab shows the new tab page, its address focused and the keyboard up",
          until(lambda: keyboard_shown() and find("shell", kind=FIELD, focused="true") is not None, 10) is True)
    shot("06a-new-tab")
    go(BASE + "/c")
    check("New Tab in the menu opens a tab", asked("/c"))
    press("Tabs")
    check("the count opens the switcher, a card per tab", until(lambda: find("shell", label="Close Page C")) is not None and
          find("shell", label="Close Page B \U0001F642") is not None)
    shot("06b-switcher")
    served.clear()
    tap(middle(see("shell", text="Page B \U0001F642")))
    check("a tap on a card shows that tab", until(lambda: find("page", text="b")) is not None and find("shell", label="Close Page C") is None)

    # Settings is a tab of ours: its title and a close where the address goes.
    menu("Settings")
    check("the settings button opens settings as a tab, its title where the address goes",
          until(lambda: find("settings", text=SETTINGS_LIST)) is not None and find("shell", text="Settings") is not None and
          find("shell", label="Address", kind=FIELD) is None)
    shot("06c-settings")
    menu("Settings")
    check("settings again shows the same tab", until(lambda: find("settings", text=SETTINGS_LIST)) is not None)
    close_settings()
    check("its close closes the settings tab", "settings" not in screen_parts())

    # Suggestions come from history, shown over the page.
    go(BASE + "/c")
    asked("/c")
    type_in_bar("page")
    shot("07-suggestions")
    served.clear()
    tap(middle(see("shell", text=lambda shown: shown.startswith("Page A"))))
    check("a tap on a suggestion loads it", asked("/a"), str(served))
    shot("08-suggestion-tapped")

    # The phone's back key follows the same path as the shell's button.
    served.clear()
    key(4)
    check("the phone's back key goes back", asked("/c"), str(served))
    shot("09-back-key")

    # Touch routing: a tap and a scroll in the page area go to the page, not the shell above it.
    go(BASE + "/tap")
    asked("/tap")
    served.clear()
    tap(page_top())
    check("a tap just below the shell's rows reaches the page", asked("/tapped"), str(served))
    go(BASE + "/tall")
    asked("/tall")
    served.clear()
    left, top, right, bottom = box(see("page"))
    across, high = (left + right) // 2, bottom - top
    adb("shell", "input", "swipe", str(across), str(top + high * 3 // 4), str(across), str(top + high // 4), "300")
    check("a swipe scrolls the page under the shell", asked("/scrolled"), str(served[:3]))
    shot("10-scrolled")
    check("scrolling down, the shell's bars give the page their room", until(lambda: box(see("page"))[3] > bottom + 100) is not None,
          "%d then %d" % (bottom, box(see("page"))[3]))
    shot("10a-bars-away")
    adb("shell", "input", "swipe", str(across), str(top + high // 4), str(across), str(top + high * 3 // 4), "300")
    check("scrolling back up brings them back", until(lambda: box(see("page"))[3] == bottom) is not None, "%d then %d" % (bottom, box(see("page"))[3]))

    # Typing into a page goes through the keyboard to the page, not the shell.
    go(BASE + "/input")
    asked("/input")
    served.clear()
    tap(middle(see("page", kind=FIELD)))
    see("page", kind=FIELD, focused="true")
    type_text("hello")
    key(66)
    # Android 16's keyboard capitalises the first letter, as it would for a person.
    check("the keyboard types into a page", until(lambda: any("q=hello" in s.lower() for s in served)), str(served))
    shot("10b-typed-into-page")

    # Holding a finger on text starts a selection, and the app lives through it.
    go(BASE + "/words")
    asked("/words")
    left, top, _, _ = box(see("page", text=lambda shown: shown.startswith("Some words")))
    adb("shell", "input", "swipe", str(left + 100), str(top + 30), str(left + 100), str(top + 30), "900")
    check("selecting text in a page doesn't kill the app", alive())
    shot("10c-text-selected")
    key(4)

    # The phone turns: the page follows, and a tap in the new layout still lands.
    go(BASE + "/tap")
    asked("/tap")
    check("the page follows the phone into landscape", turn(1))
    shot("10d-landscape")
    served.clear()
    tap(page_top())
    check("a tap lands in the page in landscape", asked("/tapped"), str(served))
    turn(0)

    # A gate says no: for a typed URL, for a redirect and for a form's POST.
    go("blocked.test")
    check("a blocked host is marked Blocked and never joins history",
          status("https://blocked.test/", "Blocked") and not visited("https://blocked.test/"))
    shot("11-blocked")
    go(BASE + "/to-blocked")
    check("a redirect to a blocked host is stopped", status("http://blocked.test/", "Blocked") and not visited("http://blocked.test/"))
    shot("12-redirect-blocked")
    go(BASE + "/form")
    asked("/form")
    tap(page_top())
    check("a form posted to a blocked host is stopped", status("http://blocked.test/", "Blocked"))
    shot("13-post-to-blocked-host")

    # A load that fails stays out of history.
    go("https://nothing.invalid/")
    check("a failed load is marked Failed and never joins history",
          status("https://nothing.invalid/", "Failed") and not visited("https://nothing.invalid/"))
    shot("14-failed")


def long_press(point):
    adb("shell", "input", "swipe", str(point[0]), str(point[1]), str(point[0]), str(point[1]), "1000")


def small_targets(part="shell"):
    """A part's controls on screen smaller than 48dp either way, Android's least for a finger,
    by their labels."""
    density = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160
    view = screen_parts().get(part)
    small = []
    for node in view.iter("node") if view is not None else ():
        if node.get("clickable") != "true":
            continue
        left, top, right, bottom = box(node)
        if min(right - left, bottom - top) < 48 * density - 2:
            small.append("%s %dx%ddp" % (node.get("content-desc") or node.get("text") or node.get("class"),
                                         (right - left) / density, (bottom - top) / density))
    return small


def mobile_shell():
    """The Mobile shell's own: the back key closes each of its sheets; a long press on a link
    opens its sheet, whose In group gathers the tabs in the strip behind the page being
    read; and each screen in light and dark, for the owner."""
    launch()
    go(BASE + "/a")
    asked("/a")
    small = small_targets()
    check("every control of the toolbar is 48dp or more each way", not small, ", ".join(small))
    press("Tabs")
    see("shell", label="Close Page A")
    small = small_targets()
    check("every control of the switcher is 48dp or more each way", not small, ", ".join(small))
    key(4)
    check("the back key closes the switcher", bool(until(lambda: find("shell", label="Close Page A") is None)))
    press("Menu")
    see("shell", label="Settings")
    key(4)
    check("the back key closes the menu", bool(until(lambda: find("shell", label="Settings") is None)))
    tap(middle(see("shell", kind=FIELD)))
    see("shell", kind=FIELD, focused="true")
    key(4)  # The keyboard goes first.
    key(4)
    check("the back key ends editing the address", bool(until(lambda: find("shell", kind=FIELD, focused="true") is None)))

    long_press(middle(see("page", label="to b")))
    item = see_named("shell", "In group")
    check("a long press on a link opens the shell's sheet, with In group", item is not None)
    shot("20-link-menu")
    key(4)
    check("the back key closes it", bool(until(lambda: named("shell", "In group") is None)))
    served.clear()
    long_press(middle(see("page", label="to b")))
    tap(middle(see_named("shell", "In group")))
    check("In group opens the link behind the page, and the strip shows the group",
          asked("/b") and until(lambda: find("shell", label=lambda l: (l or "").startswith("Group "))) is not None
          and find("page", label="to b") is not None)
    shot("21-strip")
    # The active tile's × badge is a target 32dp wide and 20 tall on purpose, so the tile keeps
    # its size and its centre stays a plain tap (ux); every other control of the strip is 48.
    # Its box is the node's, which Android 10 reports 3px taller than 17 for the same drawn badge
    # (22dp at 420dpi, gate-kd), so each side may be 3dp over: still far from the old 32dp square.
    small = [t for t in small_targets() if not t.startswith("Close ")]
    check("every control of the group strip is 48dp or more each way, but the active tile's ×", not small, ", ".join(small))
    badge = find("shell", label=lambda l: (l or "").startswith("Close "))
    density = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160
    check("the active tile's × is a target 32dp wide and 20 tall", badge is not None and abs((box(badge)[2] - box(badge)[0]) / density - 32) < 3
          and abs((box(badge)[3] - box(badge)[1]) / density - 20) < 3, badge.get("bounds") if badge is not None else "none")
    if badge is not None:
        closer = badge.get("content-desc")
        tap(middle(see("shell", label=closer[len("Close "):])))
        time.sleep(1)
        check("a tap on the active tile's centre keeps its tab", find("shell", label=closer) is not None)
    tap(middle(see("shell", label="Go to Page B \U0001F642")))
    check("a tap on a favicon in the strip shows that tab", until(lambda: find("page", text="b")) is not None)

    # Each screen in light and dark, the theme chosen in settings.
    for scheme in ("light", "dark"):
        menu("Settings")
        settings_section("Appearance", "Theme")
        tap(middle(see("settings", text=scheme.capitalize())))
        close_settings()
        time.sleep(1)
        shot("30-page-" + scheme)
        press("Tabs")
        until(tabs_page_field)
        shot("31-switcher-" + scheme)
        key(4)
        press("Menu")
        see("shell", label="Settings")
        shot("32-menu-" + scheme)
        key(4)
        tap(middle(see("shell", kind="android.widget.Button", label=lambda l: (l or "").startswith("Group "))))
        # The group sheet's ⋮ is named Group options: the native shell's by its content-desc, the
        # web shell's by its text, as Chromium names a button that opens a menu (aria-haspopup).
        options = lambda: first(lambda: find("shell", label="Group options"), lambda: find("shell", text="Group options"))
        until(options)
        shot("33-group-" + scheme)
        tap(middle(until(options)))
        see("shell", text="Ungroup")
        check(scheme + ": the group sheet's ⋮ gives Rename, Colour, Ungroup and Close group",
              all(find("shell", text=n) is not None for n in ("Rename", "Colour", "Ungroup")) and find("shell", text=starts("Close group")) is not None)
        shot("33-group-menu-" + scheme)
        # The back key closes the menu, or, in the native shell, the sheet with it.
        key(4)
        if until(lambda: find("shell", text="Ungroup") is None) is not None and options() is not None:
            key(4)
        type_in_bar("page")
        see("shell", text=lambda shown: (shown or "").startswith("Page"))
        shot("34-suggestions-" + scheme)
        key(4)
        key(4)
    menu("Settings")
    settings_section("Appearance", "Theme")
    tap(middle(see("settings", text="System")))
    close_settings()
    # The × badge on the active tile in the strip closes its tab; the group keeps its last
    # tab, so the strip stays where it is (docs/groups.md).
    closing = see("shell", label=lambda l: (l or "").startswith("Close Page"), kind="android.widget.Button")
    gone = closing.get("content-desc")
    tap(middle(closing))
    check("the × on the active tile in the strip closes its tab, and the group stays with its last tab",
          until(lambda: find("shell", label=gone) is None) is not None
          and find("shell", label=lambda l: (l or "").startswith("Group ")) is not None, gone)


def custom_colour():
    """Settings' accent colours on a phone: their + opens our Custom colour sheet, not Android's
    picker, with Hue, five shades and Hex; a shade shows at once, and the back key closes the
    sheet keeping it, Settings still open (docs/design-system.md, On a phone). The group sheet
    offers the seven hues alone, behind its ⋮ (mobile_shell)."""
    launch()
    go(BASE + "/a")
    asked("/a")
    menu("Settings")
    settings_section("Appearance", "Theme")
    # The accent it had, to give back after.
    presets = ("None", "Sky", "Blue", "Amber", "Red", "Slate")
    had = find("settings", label=lambda l: l in presets, checked="true")
    tap(middle(see("settings", label="Custom colour")))
    check("its + opens the Custom colour sheet, with Hue, five shades and Hex",
          until(lambda: named("settings", "Hue")) is not None and named("settings", "Deepest") is not None and named("settings", "Hex") is not None,
          ", ".join(n for n in ("Hue", "Deepest", "Hex") if named("settings", n) is None))
    small = small_targets("settings")
    check("every control of the Custom colour sheet is 48dp or more each way", not small, ", ".join(small))
    shot("41-custom-colour")
    tap(middle(see("settings", label="Deep")))
    time.sleep(0.5)
    key(4)
    check("the back key closes it, and Settings stays",
          until(lambda: find("settings", label="Hue") is None) is not None and find("settings", text="Theme") is not None)
    shot("42-accent-custom")
    if had is not None:
        tap(middle(see("settings", label=had.get("content-desc"))))
    close_settings()


def profile_file(name, data):
    """Writes one of the profile's files, while the app is stopped, as the app's own: the next
    start reads it."""
    adb("shell", "am", "force-stop", PACKAGE)
    folder = "/data/data/%s/%s" % (PACKAGE, PROFILE)
    if name == "bookmarks.json":
        # The store reads bookmarks.json only as it makes its tables, at the first start
        # without a store.db (docs/store.md): the store goes, history with it, so it does.
        adb("shell", "rm", "-f", folder + "/store.db", folder + "/store.db-wal", folder + "/store.db-shm")
    local = os.path.join(OUT, name)
    with open(local, "w") as f:
        json.dump(data, f)
    adb("shell", "mkdir", "-p", folder)
    adb("push", local, folder + "/" + name)
    owner = adb("shell", "stat", "-c", "%u:%g", "/data/data/" + PACKAGE).strip()
    adb("shell", "chown", "-R", owner, "/data/data/%s/app_project_b" % PACKAGE)
    # And its SELinux label, the app's categories: a push over a file kept the label of the
    # install that made it, and after an uninstall and install (an upgrade check's) the new
    # app was denied its own bookmarks.json and prefs.json, with no table made and nothing
    # bookmarked, until a reboot relabelled them (2026-11-23). The label is the app's data
    # folder's, which the system keeps right. restorecon looks the categories up instead, and
    # on emu-16k it gave an earlier install's: the app was denied the files it was given, and
    # bookmark_star's folders never came (2026-11-26). ls -Z, not stat -c %C: Android 10's
    # stat prints "?" for it, and chcon to that left the folder unlabeled and the app aborting.
    label = adb("shell", "ls", "-Zd", "/data/data/" + PACKAGE).split()[0]
    if not label.startswith("u:object_r:"):
        raise RuntimeError("the app's data folder has no label to copy: " + label)
    adb("shell", "chcon", "-R", label, "/data/data/%s/app_project_b" % PACKAGE)


def profile_json(name):
    """One of the profile's JSON files, or {} while there is none."""
    out = adb("shell", "cat", "/data/data/%s/%s/%s" % (PACKAGE, PROFILE, name))
    try:
        return json.loads(out)
    except ValueError:
        return {}


# The phone shell use_shell asked for, which launch checks loaded: '' for the phone's own.
asked_shell = ""


def use_shell(shell):
    """Makes shell the phone's at the next start, '' for its own. A phone-sized window loads
    the phoneShell pref, not shell, which is the wide window's (docs/large-screens.md)."""
    global asked_shell
    asked_shell = shell
    prefs = profile_json("prefs.json")
    prefs.pop("phoneShell", None)
    if shell:
        prefs["phoneShell"] = shell
    profile_file("prefs.json", prefs)


def named(part, name, **want):
    """The first node in a part whose label or text is name, as a web shell's button can be
    named by its words alone and a native one by its label. Android 10 adds a native switch's
    state to its text, "Movement OFF"; from 11 on the state stands apart."""
    switch = {"kind": "android.widget.Switch", **want, "text": lambda t: t in (name + " ON", name + " OFF")}
    return first(lambda: find(part, label=name, **want), lambda: find(part, text=name, **want), lambda: find(part, **switch))


def see_named(part, name, timeout=20):
    """Waits for a node named name to show, by its label or its text, and returns it."""
    node = until(lambda: named(part, name), timeout)
    if node is None:
        raise TimeoutError("never showed in the %s: %s" % (part, name))
    return node


def again_if_asked():
    """Taps Download again on the question a download of an address the app's list has
    already asks (docs/daily-driver.md, "Downloaded already"), if it shows, and answers None,
    for an until() waiting on a download that may repeat an earlier part's: a phone's shared
    copy always counts as still there."""
    node = named("shell", "Download again")
    if node is not None:
        answer(node)
    return None


def bookmark_star():
    """The phone's star, in both Mobile shells, the web one and the native one
    (docs/bookmark-folders.md): the menu's Bookmark bookmarks the page into the folder last
    saved in and shows its sheet; Enter in the name saves it with the folder chosen; the back
    key closes it as it was; on a bookmarked page the star is on, and Remove takes it away."""
    for shell in ("mwshell", "mkshell"):
        # Two folders, the second in the first, and the first the one last saved in.
        profile_file("bookmarks.json", {"version": 2, "last": "f1", "entries": [
            {"id": "f1", "parent": "", "kind": "folder", "title": "Reading", "added": 1, "modified": 1, "place": "a"},
            {"id": "f2", "parent": "f1", "kind": "folder", "title": "Recipes", "added": 1, "modified": 1, "place": "a"}]})
        use_shell(shell)
        try:
            launch()
            go(BASE + "/a")
            see("page", label="to b")
            menu("Bookmark")
            see("shell", text="Bookmarked")
            saved = lambda: [{"parent": parent, "title": title} for parent, title in
                             store_rows("SELECT parent, title FROM bookmarks WHERE url = ?", "http://" + BASE + "/a")]
            # The folder chosen, by its name; checked only in the native shell's tree, as the
            # tree a web page gives Android without a screen reader on carries no checked state.
            chosen = {"checked": "true"} if shell == "mkshell" else {"kind": "android.widget.RadioButton"}
            check(shell + ": the menu's Bookmark bookmarks the page into the folder last saved in, and shows its sheet",
                  until(lambda: [e["parent"] for e in saved()] == ["f1"]) is not None
                  and until(lambda: named("shell", "Reading", **chosen)) is not None, saved())
            shot("40-bookmark-" + shell)
            small = small_targets()
            check(shell + ": every control of the bookmark sheet is 48dp or more each way", not small, ", ".join(small))
            key(4)
            check(shell + ": the back key closes it, the bookmark kept",
                  until(lambda: find("shell", text="Bookmarked") is None) is not None and len(saved()) == 1)

            menu("Edit bookmark")
            see("shell", text="Edit bookmark")
            tap(middle(see_named("shell", "Bookmarks")))
            name = see("shell", kind=FIELD, text="Page A")
            tap(middle(name))
            see("shell", kind=FIELD, text="Page A", focused="true")
            key(123)  # The end of the name.
            type_text(" kept")
            see("shell", kind=FIELD, text="Page A kept")
            key(66)
            check(shell + ": on a bookmarked page the star is on, and Enter in the name saves the name and the folder chosen",
                  until(lambda: [(e["title"], e["parent"]) for e in saved()] == [("Page A kept", "")]) is not None
                  and until(lambda: find("shell", text="Edit bookmark") is None) is not None, saved())

            menu("Edit bookmark")
            tap(middle(see_named("shell", "Remove")))
            check(shell + ": Remove takes the bookmark away", until(lambda: not saved()) is not None, saved())
            press("Menu")
            check(shell + ": and the star is off again", see("shell", label="Bookmark") is not None)
            key(4)
        except TimeoutError:
            stopped_here("bookmark_star", "bookmark_star-" + shell)
            raise
        finally:
            use_shell("")


def folder_hold():
    """A held bookmark folder on the new tab page, in both Mobile shells, the web one and the
    native one (docs/shells.md, What a hold gives): Delete takes an empty one away; Open all
    opens a folder's own bookmarks, the first here and the rest behind it, and Open all in a
    group opens them in a group named after it, and of sixteen asks first; Delete on a folder that holds things asks first too; Move to… lists the folders it can go into,
    not itself nor one it holds, and Move puts it in the one chosen; a folder with nowhere
    else to go has no Move to…; and Rename names it."""
    for shell in ("mwshell", "mkshell"):
        # Reading holds Recipes and two bookmarks; Later and Empty are beside it at the top.
        folder = lambda id, parent, title, place: {"id": id, "parent": parent, "kind": "folder", "title": title, "added": 1, "modified": 1, "place": place}
        mark = lambda id, parent, title, path, place: {"id": id, "parent": parent, "kind": "bookmark", "title": title, "url": url(path), "added": 1, "modified": 1, "place": place}
        profile_file("bookmarks.json", {"version": 2, "last": "", "entries": [
            folder("f1", "", "Reading", "a"), folder("f2", "f1", "Recipes", "a"), mark("b1", "f1", "Page A", "/a", "b"), mark("b2", "f1", "Page B", "/b", "c"),
            folder("f3", "", "Later", "b"), folder("f4", "", "Empty", "c"),
            # Sixteen bookmarks, the count Open all asks first from, in a folder inside Later.
            folder("f5", "f3", "Many", "a")] + [mark("m%d" % i, "f5", "Stop %d" % i, "/a?stop=%d" % i, "a%02d" % i) for i in range(16)]})
        use_shell(shell)
        try:
            launch()
            new_tab()
            folders = lambda: {id: (parent, title) for id, parent, title in store_rows("SELECT id, parent, title FROM bookmarks WHERE kind = 'folder'")}
            rows = lambda *names: all(named("shell", n) is not None for n in names)
            places = lambda: [n.get("content-desc") or n.get("text") for n in (lambda v: v.iter("node") if v is not None else ())(screen_parts().get("shell"))
                              if n.get("class") == "android.widget.RadioButton"]

            long_press(middle(see_named("shell", "Empty")))
            check(shell + ": a held folder gives Rename, Move to… and Delete",
                  until(lambda: rows("Rename", "Move to…", "Delete")) is not None, "the shell says %s" % shown_words("shell")[:300])
            shot("41-hold-folder-" + shell)
            small = small_targets()
            check(shell + ": every row of the folder's sheet is 48dp or more each way", not small, ", ".join(small))
            tap(middle(see_named("shell", "Delete")))
            check(shell + ": Delete takes an empty folder away", until(lambda: "f4" not in folders()) is not None, folders())

            # Open all and Open all in a group, of a folder with bookmarks of its own.
            long_press(middle(see_named("shell", "Reading")))
            check(shell + ": a held folder with bookmarks of its own gives Open all and Open all in a group too",
                  until(lambda: rows("Open all", "Open all in a group", "Rename", "Move to…", "Delete")) is not None, "the shell says %s" % shown_words("shell")[:300])
            shot("41-hold-folder-open-all-" + shell)
            served.clear()
            tap(middle(see_named("shell", "Open all")))
            check(shell + ": Open all opens its bookmarks, the first here and the rest behind it, in no group",
                  asked("/a") and asked("/b") and until(lambda: find("page", label="to b")) is not None
                  and find("shell", label=lambda l: (l or "").startswith("Group ")) is None, str(served))
            new_tab()
            long_press(middle(see_named("shell", "Reading")))
            served.clear()
            tap(middle(see_named("shell", "Open all in a group")))
            group = lambda: first(lambda: find("shell", label=lambda l: (l or "").startswith("Group Reading")), lambda: find("shell", text=lambda l: (l or "").startswith("Group Reading")))
            check(shell + ": Open all in a group opens them in a group named after the folder",
                  asked("/a") and asked("/b") and until(group) is not None, "%s; the shell says %s" % (served, shown_words("shell")[:300]))
            shot("41-folder-group-" + shell)
            new_tab()

            long_press(middle(see_named("shell", "Reading")))
            tap(middle(see_named("shell", "Move to…")))
            see_named("shell", "Move “Reading” to")
            check(shell + ": Move to… lists the folders it can go into, not itself nor one it holds",
                  until(lambda: places() == ["Bookmarks", "Later", "Many"]) is not None, places())
            shot("41-move-folder-" + shell)
            small = small_targets()
            check(shell + ": every control of the Move to sheet is 48dp or more each way", not small, ", ".join(small))
            # Move waits for a folder other than the one it is in: a tap on it before one is
            # chosen moves nothing and leaves the sheet up.
            tap(middle(see_named("shell", "Move")))
            time.sleep(1)
            check(shell + ": Move does nothing while the folder it is in is the one chosen",
                  named("shell", "Move “Reading” to") is not None and folders().get("f1", ("?",))[0] == "", folders())
            tap(middle(see("shell", kind="android.widget.RadioButton", **({"label": "Later"} if shell == "mkshell" else {"text": "Later"}))))
            tap(middle(see_named("shell", "Move")))
            check(shell + ": Move puts the folder in the one chosen",
                  until(lambda: folders().get("f1", ("",))[0] == "f3") is not None
                  and until(lambda: named("shell", "Move “Reading” to") is None) is not None, folders())

            long_press(middle(see_named("shell", "Later")))
            see_named("shell", "Rename")
            check(shell + ": a folder with nowhere else to go has no Move to…", named("shell", "Move to…") is None, "the shell says %s" % shown_words("shell")[:300])
            tap(middle(see_named("shell", "Rename")))
            see("shell", kind=FIELD, focused="true", label=lambda l: l != "Address")
            key(123)
            for _ in range(8):
                key(67)
            type_text("Soon")
            key(66)
            check(shell + ": Rename names the folder", until(lambda: folders().get("f3", ("", ""))[1] == "Soon") is not None, folders())

            # A big folder's Open all asks first, in Go's words, and only its Open all opens them
            # (docs/bookmark-folders.md, Open all). Many is inside the folder now named Soon.
            new_tab()
            tap(middle(see_named("shell", "Soon")))
            long_press(middle(see_named("shell", "Many")))
            served.clear()
            tap(middle(see_named("shell", "Open all")))
            # The question is each shell's own small dialog, over the shell or over the sheet
            # that asked: found by its words anywhere on screen, the last so named, as a
            # sheet's row under it can say the same as its button.
            def asks(words):
                out = screen_xml()
                if "</hierarchy>" not in out:
                    return None
                root = ET.fromstring(out[:out.rindex("</hierarchy>") + len("</hierarchy>")])
                # The native shell's question is in the shell's own window, over a sheet that
                # can have a row of the same name: its words are looked for inside it.
                inside = [n for n in root.iter("node") if n.get("class") == "android.app.AlertDialog"]
                found = [n for n in (inside[-1] if inside else root).iter("node") if words in (n.get("text"), n.get("content-desc"))]
                return found[-1] if found else None
            check(shell + ": Open all of sixteen bookmarks asks first, in Go's words, and opens nothing",
                  until(lambda: asks("Open 16 bookmarks?")) is not None and asks("Each opens in a new tab.") is not None and not served, str(served))
            shot("41-open-all-ask-" + shell)
            tap(middle(asks("Cancel")))
            time.sleep(1)
            check(shell + ": Cancel opens nothing", asks("Open 16 bookmarks?") is None and not served, str(served))
            long_press(middle(see_named("shell", "Many")))
            tap(middle(see_named("shell", "Open all")))
            until(lambda: asks("Open 16 bookmarks?"))
            tap(middle(asks("Open all")))
            check(shell + ": its Open all opens them", until(lambda: len([s for s in served if s.startswith("/a?stop=")]) >= 16, 40) is not None, str(served))

            # Delete on a folder that holds things asks first, in the shell's own dialog, the
            # sheet under it: the back key is Cancel, and its Delete takes the folder away.
            new_tab()
            long_press(middle(see_named("shell", "Soon")))
            tap(middle(see_named("shell", "Delete")))
            check(shell + ": Delete on a folder that holds things asks first", until(lambda: asks("Delete Soon and all it holds?")) is not None, "the shell says %s" % shown_words("shell")[:300])
            small = small_targets()
            check(shell + ": the question's buttons are 48dp or more each way", not small, ", ".join(small))
            shot("41-delete-ask-" + shell)
            adb("shell", "input", "keyevent", "4")
            time.sleep(1)
            check(shell + ": the back key is Cancel: the folder stays", asks("Delete Soon and all it holds?") is None and "f3" in folders(), folders())

            # Both questions in dark too, for the owner: the theme chosen in settings, then the
            # phone's own again. Left on Light, it kept every later part's dark from the app.
            if asks("Delete") is not None:
                adb("shell", "input", "keyevent", "4")
            menu("Settings")
            settings_section("Appearance", "Theme")
            tap(middle(see("settings", text="Dark")))
            close_settings()
            new_tab()
            long_press(middle(see_named("shell", "Soon")))
            tap(middle(see_named("shell", "Delete")))
            until(lambda: asks("Delete Soon and all it holds?"))
            shot("41-delete-ask-dark-" + shell)
            tap(middle(asks("Cancel")))
            time.sleep(1)
            if asks("Delete") is not None:
                adb("shell", "input", "keyevent", "4")
            tap(middle(see_named("shell", "Soon")))
            long_press(middle(see_named("shell", "Many")))
            tap(middle(see_named("shell", "Open all")))
            until(lambda: asks("Open 16 bookmarks?"))
            shot("41-open-all-ask-dark-" + shell)
            tap(middle(asks("Cancel")))
            menu("Settings")
            settings_section("Appearance", "Theme")
            tap(middle(see("settings", text="System")))
            close_settings()
            new_tab()
            if asks("Delete") is None:
                long_press(middle(see_named("shell", "Soon")))
            tap(middle(see_named("shell", "Delete")))
            until(lambda: asks("Delete Soon and all it holds?"))
            tap(middle(asks("Delete")))
            check(shell + ": its Delete takes the folder and all it holds away", until(lambda: not folders()) is not None, folders())
        except TimeoutError:
            stopped_here("folder_hold", "folder_hold-" + shell)
            raise
        finally:
            use_shell("")


def settings_ahead():
    """Settings made ahead as the menu opens, in both Mobile shells, the web one and the native
    one (docs/windows.md): the menu opening starts the settings page out of sight, no tab to
    the person, neither counted, nor a card in the switcher, nor on screen; the menu's
    Settings then shows that page, already started."""
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        try:
            launch()
            go(BASE + "/a")
            see("page", label="to b")
            timeline_marks = lambda: adb("logcat", "-d", "-s", "ProjectB")
            adb("logcat", "-c")
            press("Menu")
            see("shell", label="Settings")
            check(shell + ": the menu opening starts the settings page out of sight, none on screen",
                  until(lambda: "settings.prepare" in timeline_marks() and "settings.ready" in timeline_marks()) is not None
                  and "settings" not in screen_parts())
            key(4)
            until(lambda: find("shell", label="Settings") is None)
            press("Tabs")
            check(shell + ": the switcher has a card for the page's tab and none for settings",
                  until(lambda: find("shell", label="Close Page A")) is not None and find("shell", label="Close Settings") is None)
            key(4)
            until(lambda: find("shell", label="Close Page A") is None)
            menu("Settings")
            check(shell + ": the menu's Settings shows that page, its tab the one made ahead",
                  until(lambda: find("settings", text=SETTINGS_LIST)) is not None and "settings.open.prepared_ready" in timeline_marks())
            close_settings()
            check(shell + ": and its close closes it", "settings" not in screen_parts())
        except TimeoutError:
            stopped_here("settings_ahead", "settings_ahead-" + shell)
            raise
        finally:
            use_shell("")


def native_cold_starts():
    """The native Mobile shell started cold five times, each start shown with the app still
    running and no crash in the log. Go can make the window inside BrowserWindow.start, so the
    shell is made and says ready before start has handed Java the native window; that message
    hit an assertion and the app died at start on Android 10 (settings_ahead, 2026-11-30)."""
    use_shell("mkshell")
    try:
        died = []
        for n in range(5):
            adb("logcat", "-c")
            try:
                launch()
            except TimeoutError:
                died.append(n)
                continue
            if not alive() or "FATAL EXCEPTION" in adb("logcat", "-d", "-b", "crash"):
                died.append(n)
        check("the native Mobile shell starts cold five times, and the app runs on each", not died, died)
    finally:
        use_shell("")


def in_front():
    """Whether the app's window is the one Android shows."""
    return PACKAGE in adb("shell", "dumpsys", "window", "displays").split("mCurrentFocus", 1)[-1].split("\n", 1)[0]


def back_key_chain():
    """The phone's back key goes back in the page, then closes a tab with no history, the tab
    used before it showing, down to the last tab, whose closing closes the app."""
    launch()
    go(BASE + "/a")
    asked("/a")
    tap(middle(see("page", label="to b")))
    asked("/b")
    menu("New Tab")
    see("shell", text="Frequently visited")
    go(BASE + "/c")
    asked("/c")
    served.clear()
    # Back until the tab is gone: the first may only put the keyboard away, and the new tab's
    # blank page may be in its history.
    for _ in range(3):
        if until(lambda: find("page", text="b"), 2) is not None:
            break
        key(4)
    check("back on a tab with no history closes it, and the tab used before it shows",
          until(lambda: find("page", text="b")) is not None)
    served.clear()
    key(4)
    check("back in that tab goes back in its page", asked("/a"), str(served))
    key(4)
    check("back on the last tab, with no history, closes it, and so the app", until(lambda: not in_front()) is not None)


def in_workspace(name, path):
    """Opens a page in a new tab of a workspace, from the Tabs page: its chip, then the field."""
    press("Tabs")
    tap(middle(see_named("shell", name)))
    tap(middle(until(tabs_page_field, 10)))
    until(keyboard_shown, 10)
    type_in_tabs_field(BASE + path)
    tap(middle(until(lambda: said("shell", "Visit in a new tab"), 10)))
    asked(path)


def our_pages_in_workspaces():
    """Our own pages as tabs like any other (docs/windows.md), in both Mobile shells: Settings
    opened in two workspaces is a tab in each; a workspace deleted from its own Settings leaves
    the person in it, in the workspace left, and closes its website's tab; Settings' card dropped
    on a website's makes a group of the two; and after a restart a group of website tabs is
    back whole, with no Settings."""
    kept = profile_json("workspaces.json")
    cards = lambda: sorted(n.get("content-desc")[6:] for n in screen_parts().get("shell", ET.Element("x")).iter("node")
                           if (n.get("content-desc") or "").startswith("Close "))

    def grouped(other):
        """Whether the shell shows a group of two, and Page A and other as the strip's tiles, the
        one shown by its close. The group is named twice, by its card and by the strip."""
        shown = {n.get("content-desc") or n.get("text") for n in screen_parts().get("shell", ET.Element("x")).iter("node")}
        return "Group 2 tabs" in shown and all({"Go to " + t, "Close " + t} & shown for t in ("Page A", other))

    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        work_listed("Main")
        try:
            launch()
            go(BASE + "/a")
            asked("/a")
            menu("Settings")
            until(lambda: settings_text(SETTINGS_LIST))
            served.clear()
            # Not /b, which the field completes to a /both… visited before.
            in_workspace("Work", "/b?work")
            menu("Settings")
            until(lambda: settings_text(SETTINGS_LIST))
            press("Tabs")
            check(shell + ": Settings opened in Work is a tab there, beside its website's",
                  until(lambda: cards() == ["Page B \U0001F642", "Settings"], 10) is True, cards())
            tap(middle(see_named("shell", "Main")))
            check(shell + ": and the one opened in Main is in Main still", until(lambda: cards() == ["Page A", "Settings"], 10) is True, cards())
            tap(middle(see_named("shell", "Work")))
            until(lambda: "Page B \U0001F642" in cards(), 10)
            tap(middle(see("shell", text="Settings")))

            settings_section("Workspaces", starts("New workspace"))
            tap(middle(see_named("settings", "Actions for Work")))
            tap(middle(see_named("settings", "Delete…")))
            until(lambda: said("settings", "Delete Work?"), 10)
            tap(middle(see_named("settings", "Delete")))
            gone = until(lambda: named("settings", "Actions for Main") is not None and named("settings", "Actions for Work") is None, 10)
            check(shell + ": Work deleted from its own Settings leaves the person in Settings", gone is True and find("shell", label="Close Settings") is not None)
            shot("73-workspace-deleted-" + shell)
            press("Tabs")
            check(shell + ": both Settings are in Main then, and Work's website tab is closed",
                  until(lambda: cards() == ["Page A", "Settings", "Settings"], 10) is True, cards())
            tap(middle(see("shell", label="Close Settings")))
            until(lambda: cards() == ["Page A", "Settings"], 10)

            tap(middle(see_named("shell", "Grid")))
            drag_card("Settings", "Page A")()
            check(shell + ": Settings' card dropped on a website's makes a group of the two", until(lambda: grouped("Settings"), 10) is True, shown_words("shell")[:300])
            shot("74-settings-in-a-group-" + shell)
            launch()  # Forgets the session, for a group of website tabs alone.
            go(BASE + "/a")
            asked("/a")
            menu("New Tab")
            go(BASE + "/c")
            asked("/c")
            menu("Settings")
            until(lambda: settings_text(SETTINGS_LIST))
            press("Tabs")
            tap(middle(see_named("shell", "Grid")))
            drag_card("Page A", "Page C")()
            until(lambda: grouped("Page C"), 10)
            leave_app()
            adb("shell", "am", "force-stop", PACKAGE)
            until(lambda: PACKAGE + "_zygote" not in adb("shell", "ps", "-A", "-o", "NAME"))
            start_app(["shell", "am", "start", "-W", "-n", PACKAGE + "/" + ACTIVITY, "--ez", "skip-welcome", "true"])
            see("shell", timeout=60, label="Menu")
            tabs = profile_json("session.json")["windows"][0]
            press("Tabs")
            check(shell + ": after a restart the group of two website tabs is back, and no Settings",
                  until(lambda: grouped("Page C"), 15) is True and "Settings" not in cards()
                  and sorted(host(t["url"]) + "/" + t["url"].rsplit("/", 1)[1] for t in tabs["tabs"] if t.get("group")) == sorted([host(BASE) + "/a", host(BASE) + "/c"]),
                  (shown_words("shell")[:300], tabs))
            shot("75-group-after-a-restart-" + shell)
        except TimeoutError:
            stopped_here("our_pages_in_workspaces", "our_pages_in_workspaces-" + shell)
            raise
        finally:
            use_shell("")
            workspaces_back(kept)


def closing_stays_in_a_workspace():
    """Closing the tab shown goes to another of its workspace while there is one, whatever lies
    between them in the window's list, and to another workspace's only after its last. The list
    here is a in Main, b in Work, c in Main: closing a went to b."""
    kept = profile_json("workspaces.json")
    work_listed("Main")
    card = lambda name: find("shell", label="Close " + name) is not None

    def close_card(name):
        # The switcher stays open after a close.
        if not card(name):
            press("Tabs")
        tap(middle(see("shell", label="Close " + name)))
        until(lambda: find("shell", label="Close " + name) is None, 10)

    try:
        launch()
        go(BASE + "/a")
        asked("/a")
        served.clear()
        # Not /b, which the field completes to a /both… visited before, asked for as it seems.
        in_workspace("Work", "/b?work")
        served.clear()
        in_workspace("Main", "/c")
        press("Tabs")
        until(lambda: card("Page A") and card("Page C"), 10)
        check("the switcher shows Main's two tabs, not Work's", card("Page A") and card("Page C") and not card("Page B \U0001F642"))
        tap(middle(see("shell", text="Page A")))
        until(lambda: find("page", label="to b"), 10)
        close_card("Page A")
        check("closing the tab shown stays in its workspace, on its other tab", until(lambda: card("Page C"), 10) and not card("Page B \U0001F642"))
        shot("closing-in-a-workspace")
        close_card("Page C")
        check("closing the workspace's last goes to the other workspace's tab", until(lambda: card("Page B \U0001F642"), 10) is True)
    finally:
        workspaces_back(kept)


def leave():
    """Closing a tab whose page has unsaved work asks first, as Chrome does: its card's close
    in the tab switcher shows "Leave site?", Stay keeps the tab, and Leave closes it. The
    close went straight to the engine, so the tab and its work went without a word. In both Mobile
    shells one press of the back key takes the question away and leaves the switcher up."""
    for shell, name in (("mkshell", "native"), ("mwshell", "web")):
        use_shell(shell)
        try:
            launch()
            served.clear()
            go(BASE + "/a")
            asked("/a")
            menu("New Tab")
            see("shell", text="Frequently visited")
            go(BASE + "/unsaved")
            asked("/unsaved")
            # A page's beforeunload asks only once a person has used it.
            tap(middle(see("page", text="unsaved work")))
            asked("/said?used=1")
            cards = lambda: [n.get("content-desc") for n in screen_parts().get("shell", ET.Element("x")).iter("node")
                             if (n.get("content-desc") or "").startswith("Close ")]
            press("Tabs")
            until(cards, 5)
            before = cards()
            press("Close Unsaved")
            shown = until(lambda: find("shell", text="Leave site?"), 10)
            shot("50-leave-site-" + shell)
            check(name + ": closing a tab whose page has unsaved work asks Leave site? first", shown is not None, before)
            key(4)
            until(lambda: find("shell", text="Leave site?") is None, 10)
            time.sleep(1)
            check(name + ": the back key takes the question away, not the switcher behind it", shown is not None and find("shell", text="Leave site?") is None and "Close Unsaved" in cards(), (before, cards()))
            if not cards():
                press("Tabs")
                until(cards, 5)
            press("Close Unsaved")
            shown = until(lambda: find("shell", text="Leave site?"), 10)
            if shown is not None:
                tap(middle(see("shell", text="Stay")))
                until(lambda: find("shell", text="Leave site?") is None, 10)
            time.sleep(1)
            if not cards():
                press("Tabs")
                until(cards, 5)
            check(name + ": and Stay keeps the tab", shown is not None and "Close Unsaved" in cards(), (before, cards()))
            press("Close Unsaved")
            left = until(lambda: find("shell", text="Leave site?"), 10) is not None
            if left:
                tap(middle(see("shell", text="Leave")))
            if not cards():
                press("Tabs")
            check(name + ": and Leave closes it", left and until(lambda: cards() and "Close Unsaved" not in cards(), 10) is not None, cards())
            key(4)
            go(BASE + "/a")
            asked("/a")
        finally:
            use_shell("")


def group_with_unsaved_work(page="/unsaved"):
    """Starts with a group of two tabs, one a page with unsaved work, and its sheet's ⋮ open.
    Returns where Close group is."""
    launch()
    # Not /a, which the field completes to an /asks… visited before.
    go(BASE + "/a?group")
    long_press(middle(see_named("page", "to b")))
    tap(middle(see_named("shell", "In group")))
    see("shell", label=starts("Go to "))
    served.clear()
    go(BASE + page)
    asked(page)
    # A page's beforeunload asks only once a person has used it.
    tap(middle(see("page", text="unsaved work")))
    asked("/said?used=1")
    tap(middle(see("shell", kind="android.widget.Button", label=starts("Group "))))
    options = until(lambda: named("shell", "Group options"), 10)
    tap(middle(options))
    return middle(until(lambda: find("shell", text=starts("Close group")), 10))


def leave_group():
    """Closing a group with unsaved work asks once, naming the page, in both Mobile shells: the
    back key and Cancel keep every tab, and Close tabs closes them (docs/leave-site.md)."""
    for shell, name in (("mkshell", "native"), ("mwshell", "web")):
        use_shell(shell)
        try:
            at = group_with_unsaved_work()
            grouped = lambda: find("shell", label=starts("Go to ")) is not None
            tap(at)
            shown = until(lambda: named("shell", "Close 2 tabs?"), 10)
            shot("50-leave-group-" + shell)
            words = shown_words("shell")
            check(name + ": closing a group with unsaved work asks, naming the page and its site",
                  shown is not None and "may not be saved" in str(words) and "Unsaved" in str(words) and "localhost" in str(words), str(words)[:400])
            # One press each: the question, and the sheet it was asked from stays.
            key(4)
            check(name + ": the back key takes the question away, and its sheet and both tabs stay",
                  until(lambda: named("shell", "Close 2 tabs?") is None, 10) and until(lambda: named("shell", "Group options"), 10) is not None, shown_words("shell")[:300])
            key(4)
            check(name + ": the next closes the sheet, with both tabs there", until(lambda: named("shell", "Group options") is None and grouped(), 10) is not None, shown_words("shell")[:300])
            tap(middle(see("shell", kind="android.widget.Button", label=starts("Group "))))
            tap(middle(until(lambda: named("shell", "Group options"), 10)))
            tap(middle(until(lambda: find("shell", text=starts("Close group")), 10)))
            tap(middle(see_named("shell", "Close tabs")))
            check(name + ": and Close tabs closes them", until(lambda: not grouped() and find("page", text="unsaved work") is None, 10) is not None)
            shot("50-leave-group-closed-" + shell)
        finally:
            use_shell("")


def leave_behind():
    """Closing a tab that is behind another, with unsaved work in its page, brings it to the front
    and asks, in both Mobile shells: from the group's sheet, where the shell goes to the group's
    next tab first, and from the tab switcher, for two such tabs closed one after the other. It
    asked behind the tab shown, so nothing was seen and the tab only stayed (docs/fragility.md)."""
    asks = lambda: find("shell", text="Leave site?") is not None
    front = lambda path: said("shell", path) is not None

    def answer(word):
        tap(middle(see("shell", text=word)))
        until(lambda: not asks(), 10)
        time.sleep(1)

    def tab_with_work(path):
        menu("New Tab")
        see("shell", text="Frequently visited")
        served.clear()
        go(BASE + path)
        asked(path)
        # A page's beforeunload asks only once a person has used it.
        tap(middle(see("page", text="unsaved work")))
        asked("/said?used=1")

    def close_in_sheet():
        """The x of the open tab's row in the group's sheet; the strip under it has one too."""
        if named("shell", "Group options") is None:
            tap(middle(see("shell", kind="android.widget.Button", label=starts("Group "))))
            see_named("shell", "Group options")
            time.sleep(1)
        at = [middle(n) for n in screen_parts()["shell"].iter("node") if "Close Unsaved" in (n.get("content-desc"), n.get("text"))]
        tap(max(at))

    for shell, name in (("mkshell", "native"), ("mwshell", "web")):
        use_shell(shell)
        try:
            group_with_unsaved_work()
            key(4)
            time.sleep(1)
            for word in ("Stay", "Leave"):
                close_in_sheet()
                for n in range(3):
                    shot("52-behind-%s-%s-%d" % (word, shell, n))
                shown = until(asks, 8) is not None
                shot("52-behind-%s-%s-asks" % (word, shell))
                check("%s, group's sheet: the open tab's x asks, over the sheet (%s next)" % (name, word), shown, shown_words("shell")[:300])
                if not shown:
                    break
                answer(word)
                if word == "Leave":
                    # Web's sheet hides the bar from Android, with the address in it.
                    until(lambda: named("shell", "Close Unsaved") is None, 5)
                    key(4)
                    until(lambda: named("shell", "Group options") is None, 5)
                kept = find("page", text="unsaved work") is not None
                check("%s, group's sheet: %s" % (name, "Stay keeps it, in front" if word == "Stay" else "Leave closes it, and the group's other tab is in front"),
                      kept if word == "Stay" else not kept and until(lambda: front("/b"), 10) is not None, shown_words("shell")[:300])
            # Two tabs behind the one shown, both with unsaved work, closed one after the other.
            launch()
            tab_with_work("/unsaved?one")
            tab_with_work("/unsaved?two")
            menu("New Tab")
            see("shell", text="Frequently visited")
            go(BASE + "/c")
            asked("/c")
            press("Tabs")
            cards = lambda: [middle(n) for n in screen_parts()["shell"].iter("node") if n.get("content-desc") == "Close Unsaved"]
            both = until(lambda: len(cards()) == 2 and cards(), 10) or []
            check(name + ", switcher: both tabs are there", len(both) == 2, shown_words("shell")[:300])
            # One right after the other: the second x may be under the first's question by then.
            for at in both:
                tap(at)
            shown = until(asks, 8) is not None
            shot("52-behind-switcher-" + shell)
            check(name + ", switcher: a tab behind asks, and it is seen", shown, shown_words("shell")[:300])
            answers = 0
            while asks() and answers < 3:
                answer("Leave")
                answers += 1
            print(name, "switcher:", answers, "asked,", len(cards()), "of 2 cards left", flush=True)
            check(name + ", switcher: every tab whose x was taken has asked, and goes once left", answers >= 1 and len(cards()) == 2 - answers, (answers, cards()))
            shot("52-behind-switcher-after-" + shell)
            for _ in range(2 - answers):
                if not cards():
                    press("Tabs")
                    until(cards, 5)
                tap(cards()[0])
                until(asks, 8)
                answer("Leave")
        finally:
            use_shell("")


def page_dialogs():
    """A page's confirm, prompt and alert show in the shell, and its answer reaches the page;
    the back key answers no; a site's sign-in takes a username and password."""
    launch()
    go(BASE + "/dialogs")
    asked("/dialogs")
    served.clear()
    tap(middle(see("page", text="confirm")))
    see("shell", text="Go on?")
    shot("23-confirm")
    tap(middle(see("shell", text="OK")))
    check("a confirm shows in the shell, and OK answers the page yes", asked("/said?confirm=true"), str(served))
    tap(middle(see("page", text="confirm")))
    see("shell", text="Go on?")
    key(4)
    check("the back key answers it no", asked("/said?confirm=false"), str(served))
    tap(middle(see("page", text="prompt")))
    see("shell", kind=FIELD, focused="true", label=lambda l: l != "Address")
    type_text("Ada")
    tap(middle(see("shell", text="OK")))
    check("a prompt takes text from the keyboard, already in its field", asked("/said?prompt=Ada"), str(served))
    tap(middle(see("page", text="alert")))
    see("shell", text="Hello")
    tap(middle(see("shell", text="OK")))
    check("an alert shows and OK lets the page go on", asked("/said?alert=closed"), str(served))
    go(BASE + "/signin")
    see("shell", text="Username")
    shot("24-sign-in")
    type_text("ada")
    tap(middle(see("shell", password="true")))
    type_text("secret")
    tap(middle(see("shell", text="Sign in", kind=lambda k: k != FIELD, clickable="true")))
    check("a site's sign-in takes a username and password, and the page loads",
          until(lambda: find("page", text="signed in")) is not None)
    # Leave a plain page, as the next part's start restores this tab, and a signed-in page
    # restored asks for the sign-in again.
    go(BASE + "/a")
    asked("/a")


def message_over_question():
    """A page's message and its camera question together, whichever comes first, in both Mobile
    shells: the message takes a tap, and then the question does. In web Mobile, with the message
    first, neither took one (docs/fragility.md). So too where the phone turns dark meanwhile, which
    draws an open sheet anew: the question's stays under the message, for TalkBack as well."""
    def ground():
        """How light the bar at the top of the screen is, 0 to 255, at its left edge."""
        raw = adb_run(["exec-out", "screencap"], timeout=60, capture_output=True).stdout
        i = 16 + (10 * int.from_bytes(raw[0:4], "little") + 4) * 4
        return sum(raw[i:i + 3]) // 3

    adb("shell", "pm", "grant", PACKAGE, "android.permission.CAMERA")
    adb("shell", "cmd", "appops", "set", "--uid", PACKAGE, "CAMERA", "foreground")
    for shell, name in (("mwshell", "web"), ("mkshell", "native")):
        use_shell(shell)
        try:
            for order in ("at-once", "later", "dark"):
                tag = order + "-" + shell
                launch()
                go(BASE + "/both?" + tag)
                asked("/both?" + tag)
                served.clear()
                tap(middle(page_part()))
                ok = middle(see("shell", text="OK"))
                # Both are up by now, whichever came first.
                time.sleep(2)
                if order == "dark":
                    adb("shell", "cmd", "uimode", "night", "yes")
                    time.sleep(2)
                    check("%s, dark: the app has gone dark, the message up" % name, ground() < 90, ground())
                    ok = middle(see("shell", text="OK"))
                    check("%s, dark: the message alone is in reach, not the question under it" % name, named("shell", "Allow this time") is None, shown_words("shell")[:300])
                shot("51-both-%s" % tag)
                tap(ok)
                check("%s, %s: a tap answers the message" % (name, order), asked("/said?both=" + tag + "-true"), str(served))
                allow = until(lambda: named("shell", "Allow this time"), 10)
                check("%s, %s: the question is next" % (name, order), allow is not None and not asked("/said?camera=" + tag, 1), shown_words("shell")[:300])
                time.sleep(1)
                if allow is not None:
                    tap(middle(allow))
                check("%s, %s: and takes a tap" % (name, order), asked("/said?camera=" + tag + "-ok"), str(served))
        finally:
            adb("shell", "cmd", "uimode", "night", "no")
            use_shell("")


def page_out_of_reach():
    """Nothing behind what lies over the page can be reached with a screen reader, in both Mobile
    shells, for as long as it is up: the menu, a site's question, a page's message, one over the
    other, the new tab page and a notice in the page's place. Each time the page is back once that
    is gone, after a turn of the phone and a return from the background too. Read from Android's
    tree, so no TalkBack is needed: compressed, as the whole one lists what a screen reader is kept
    from as well."""
    def seen(title):
        """Whether the page so titled, or with None any page, is in the tree. None while the
        screen can't be read."""
        out = adb("exec-out", "uiautomator", "dump", "--compressed", "/dev/tty")
        if "</hierarchy>" not in out:
            return None
        views = [n for n in ET.fromstring(out[:out.rindex("</hierarchy>") + len("</hierarchy>")]).iter("node")]
        return any(n.get("class") == "android.webkit.WebView" and (n.get("text") == title if title else n.get("text") != SHELL_TITLE) for n in views)

    def hidden(name, what):
        # Looked at twice, some seconds apart: it was hidden as the sheet opened and back in reach
        # a moment later, once the shell had told its layout.
        gone = until(lambda: seen(None) is False, 5)
        time.sleep(3)
        check("%s: %s, the page behind is out of a screen reader's reach, and stays so" % (name, what), gone is not None and until(lambda: seen(None) is False, 5) is not None)

    def back(name, title, what):
        check("%s: %s, the page is in reach again" % (name, what), until(lambda: seen(title) is True, 8) is not None)

    adb("shell", "pm", "grant", PACKAGE, "android.permission.CAMERA")
    adb("shell", "cmd", "appops", "set", "--uid", PACKAGE, "CAMERA", "foreground")
    rotation = {k: adb("shell", "settings", "get", "system", k).strip() for k in ("accelerometer_rotation", "user_rotation")}
    try:
        for shell, name in (("mkshell", "native"), ("mwshell", "web")):
            use_shell(shell)
            never_answered()
            go(BASE + "/dialogs?reach-" + shell)
            asked("/dialogs?reach-" + shell)
            back(name, "Dialogs", "with nothing over it")
            press("Menu")
            hidden(name, "the menu open")
            if shell == "mwshell":
                # Any other web view counts as the page, so the shell's own must be known by its name.
                check(name + ": the shell's own view is in the tree as " + SHELL_TITLE, until(lambda: seen(SHELL_TITLE) is True, 8) is not None)
            # Not turn(): it waits for the page's new shape, and the page is out of the tree.
            adb("shell", "settings", "put", "system", "accelerometer_rotation", "0")
            adb("shell", "settings", "put", "system", "user_rotation", "1")
            time.sleep(3)
            hidden(name, "the menu open and the phone turned")
            adb("shell", "settings", "put", "system", "user_rotation", "0")
            time.sleep(3)
            key(3)
            time.sleep(2)
            adb("shell", "am", "start", "-W", "-n", PACKAGE + "/" + ACTIVITY)
            time.sleep(2)
            if named("shell", "New Tab") is not None:
                hidden(name, "the menu open and the app back from the background")
                key(4)
            back(name, "Dialogs", "the menu closed after that")
            # Two sheets, one after the other: the menu twice, and then the bookmark's in its place.
            press("Menu")
            see_named("shell", "New Tab")
            key(4)
            until(lambda: named("shell", "New Tab") is None, 5)
            menu("Bookmark")
            see("shell", text="Bookmarked")
            hidden(name, "a second sheet in the menu's place")
            tap(middle(see_named("shell", "Remove")))
            back(name, "Dialogs", "both sheets gone")
            for way in ("1", "0"):
                adb("shell", "settings", "put", "system", "user_rotation", way)
                time.sleep(3)
                back(name, "Dialogs", "the phone turned with nothing open" if way == "1" else "and turned back")
            tap(middle(see("page", text="confirm")))
            see("shell", text="OK")
            hidden(name, "a page's message up")
            tap(middle(see("shell", text="OK")))
            back(name, "Dialogs", "the message answered")
            tag = "reach-" + shell
            go(BASE + "/both?" + tag)
            asked("/both?" + tag)
            tap(middle(see("page", text="both")))
            see("shell", text="OK")
            hidden(name, "a message over a site's question")
            tap(middle(see("shell", text="OK")))
            block = see_named("shell", "Block")
            hidden(name, "the question alone")
            answer(block)
            back(name, "Both", "the question answered")
            # A new tab's own page lies where the page is, and a notice for a page that didn't load.
            new_tab()
            hidden(name, "a new tab in front")
            go(BASE + "/dialogs?again-" + shell)
            asked("/dialogs?again-" + shell)
            back(name, "Dialogs", "a page opened in it")
            go("http://127.0.0.1:81/refused")
            see_named("shell", "Details")
            hidden(name, "a notice in the page's place")
            go(BASE + "/dialogs?after-" + shell)
            asked("/dialogs?after-" + shell)
            back(name, "Dialogs", "a page opened after one that didn't load")
    finally:
        for k, v in rotation.items():
            adb("shell", "settings", "put", "system", k, v)
        forget_answers()  # Its question is answered with Block.
        use_shell("")


def in_front_now():
    """The window Android shows in front: its package and activity."""
    return adb("shell", "dumpsys", "window", "displays").split("mCurrentFocus", 1)[-1].split("\n", 1)[0]


def in_recents():
    """Whether the app has a task in the recent apps. Android 10 writes a task's app as
    A=<package>, later ones as A=<uid>:<package>."""
    said = adb("shell", "dumpsys", "activity", "recents")
    return re.search(r"Recent #\d+: Task\w*\{[^\n]*A=(\d+:)?" + re.escape(PACKAGE) + r"[ }]", said) is not None


def recent_cards():
    """The cards in the recent apps on screen, each a (node, title) pair, the title None where
    the launcher names none, as Android 10's. Empty while the screen can't be read."""
    out = screen_xml()
    if "</hierarchy>" not in out:
        return []
    root = ET.fromstring(out[:out.rindex("</hierarchy>") + len("</hierarchy>")])
    cards = []
    for node in root.iter("node"):
        rid = node.get("resource-id", "")
        if rid.endswith(":id/task_view_single") or (rid.endswith(":id/snapshot") and not cards_hold(cards, node)):
            titles = [t.get("text") or t.get("content-desc") for t in node.iter("node") if t.get("resource-id", "").endswith(":id/icon_title")]
            cards.append((node, titles[0] if titles else None))
    return cards


def cards_hold(cards, node):
    """Whether node lies inside one of the cards already found."""
    l, t, r, b = box(node)
    return any(cl <= l and ct <= t and r <= cr and b <= cb for cl, ct, cr, cb in (box(c) for c, _ in cards))


def swipe_away():
    """Swipes the app away from the recent apps, as a person closes it, and makes sure it went.
    Android 17's launcher may open the recent apps at their oldest end, with another app's card
    in the middle, a slow drag there springs back, and with other emulators busy its dismissal
    may be dropped: the swipe took another app's card, or none, and the app ran on in front of
    nothing, so a check of what it does once closed passed or failed for an app that was never
    closed. The recent apps are opened from Home, so that the app's card is its picture, not
    the app still drawing under it, whose dismissal Android 17 dropped again and again; its
    card is found by the app's name where the launcher names cards, else it is the one in the
    middle, as on Android 10, whose recent apps open on the app; it is flicked, and the whole
    is done again while the app is still among the recent apps. Android 17's launcher may take
    the flick, log that it commits the dismissal, cancel it and keep the card, most often on
    the first flick after the app started and every time for a minute under load (gate-cr).
    After four dropped flicks, on Android 12 and later, whose tasks are root tasks, the app's
    task is removed by its id, the same removal for the app: its screen ends, its process and
    a running download stay, and it says so in the part's output."""
    flicked = False
    for _ in range(4):
        # A slow launcher can take the task away only after the wait below: 6.1 s, on 2026-12-24.
        if flicked and not in_recents():
            return
        adb("shell", "input", "keyevent", "KEYCODE_HOME")
        time.sleep(1)
        adb("shell", "input", "keyevent", "KEYCODE_APP_SWITCH")
        card = None
        for _ in range(12):
            # The recent apps still opening or scrolling: the cards move between two reads.
            cards = until(lambda: recent_cards(), 10) or []
            time.sleep(1)
            again = recent_cards()
            if not cards or [box(c) for c, _ in cards] != [box(c) for c, _ in again]:
                if flicked and not in_recents():
                    return
                continue
            named = [c for c, title in again if title == APP_NAME]
            if named:
                card = named[0]
                break
            if all(title is None for _, title in again):
                card = next((c for c, _ in again if box(c)[0] < 540 < box(c)[2]), None)
                break
            # The newest card is at the end away from Clear all.
            adb("shell", "input", "swipe", "900", "1100", "100", "1100", "150")
        if card is None:
            continue
        x, y = middle(card)
        adb("shell", "input", "swipe", str(x), str(y), str(x), "50", "120")
        flicked = True
        if until(lambda: not in_recents(), 6):
            return
    if flicked and not in_recents():
        return
    said = adb("shell", "dumpsys", "activity", "recents")
    task = re.search(r"Recent #\d+: Task\w*\{\S+ #(\d+) [^\n]*A=\d+:" + re.escape(PACKAGE) + r"[ }]", said)
    if task and int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0) >= 31:
        print(f"      no real swipe: the launcher dropped four flicks, so task {task.group(1)} was removed by its id", flush=True)
        adb("shell", "am", "stack", "remove", task.group(1))
        if until(lambda: not in_recents(), 6):
            return
    raise TimeoutError("the app's card never left the recent apps")


def download_outlives_screen():
    """A download outlives the app's screen, as Chrome's does: swiped away from the recent
    apps mid-download, the app runs on with no screen and the file still arrives; opened
    again meanwhile, it shows its tabs as they were; once the download is done, with no
    screen, the app ends (docs/daily-driver.md, Downloads). Swiping it away ended the
    process at once, and the download with it."""
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    launch()
    name = "pb-outlive-%d.bin" % int(time.time())
    go(BASE + "/a")
    asked("/a")
    go(BASE + "/slow/" + name)
    until(lambda: (notification_of(name) or "") != "", 15)
    swipe_away()
    time.sleep(5)
    pid = adb("shell", "pidof", PACKAGE).strip()
    check("swiped away mid-download, the app runs on with no screen", bool(pid) and "BrowserActivity" not in in_front_now(), in_front_now())
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/" + ACTIVITY)
    back = until(lambda: find("page", text="to b"), 20)
    check("opened again mid-download, it shows its tab as it was, in the same process",
          back is not None and adb("shell", "pidof", PACKAGE).strip() == pid, adb("shell", "pidof", PACKAGE).strip() + " was " + pid)
    swipe_away()
    stored = until(lambda: name in adb("shell", "ls", "/sdcard/Download/"), 150)
    check("swiped away again, the file still reaches the phone's Downloads", stored is not None)
    ended = until(lambda: not adb("shell", "pidof", PACKAGE).strip(), 30)
    check("and with the download done and no screen, the app ends", ended is not None)
    adb("shell", "rm", "-f", "/sdcard/Download/" + name)


def stream_download():
    """A streamed video saves as one MP4 on a phone (docs/video-streams.md): a playlist's
    address, gone to, lands in the phone's Downloads as an MP4 under the playlist's name,
    with picture and sound and its stream's length, and its notification says Downloaded;
    the playlist itself never reaches the phone's Downloads. And a stream outlives the app's
    screen as a running download does: swiped away while its pieces come, the app runs on
    with no screen, the MP4 still arrives, and then the app ends."""
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    files = lambda: adb("shell", "ls", "-1", "/sdcard/Download/").splitlines()

    def clear_films():
        # Through the media index, by path, and its rows with them: rm left an earlier run's
        # rows, pb-film.mp4 and "pb-film (1).mp4", with no file, and on Android 10 the next
        # copy of that name never reached Downloads, though Go said it was done (gate-rw,
        # emu-29, 2026-12-14). Then any file the index never had.
        adb("shell", "content", "delete", "--uri", "content://media/external/file",
            "--where", shlex.quote("_data LIKE '/storage/emulated/0/Download/pb-film%'"))
        for stale in [f for f in files() if f.startswith("pb-film")]:
            adb("shell", "rm", "-f", shlex.quote("/sdcard/Download/" + stale))

    clear_films()
    launch()
    go(BASE + "/a")
    asked("/a")
    go(BASE + "/stream/ts/index.m3u8")
    check("a playlist's address keeps the page where it was", until(lambda: find("page", text="to b")) is not None)
    stored = until(lambda: "pb-film.mp4" in files(), 40)
    check("the stream reaches the phone's Downloads as one MP4, under its playlist's name", stored is not None, files()[-8:])
    check("and its playlist doesn't", not any(f.startswith("pb-film") and not f.endswith(".mp4") for f in files()), files()[-8:])
    said = until(lambda: (notification_of("pb-film.mp4") or "").startswith("Downloaded") or None, 15)
    check("its notification says it is downloaded", said is not None, str(notification_of("pb-film.mp4")))
    local = os.path.join(OUT, "stream-pb-film.mp4")
    adb("pull", "/sdcard/Download/pb-film.mp4", local)
    got = mp4_length.read(local) if os.path.isfile(local) else {}
    check("the MP4 has picture and sound, its index first, and is as long as its stream, 4 seconds",
          got.get("tracks") == ["vide", "soun"] and got.get("index_first") and abs(got.get("seconds", 0) - 4.0) < 0.15, got)
    menu("Downloads")
    row = until(lambda: find("page", text=lambda t: (t or "").startswith("pb-film.mp4")))
    check("the Downloads page lists it by the MP4's name", row is not None)
    press("Close Downloads")
    clear_films()

    # Its pieces held back until the app has been swiped away and seen running on. They came
    # five seconds each, and four at a time the stream was saved in 10 s, while Android 17's
    # swipe away took 20 s on a busy emulator: the app, its download over, rightly ended with
    # its screen, and the check failed for an app that had done as it should.
    PIECES_GO.clear()
    try:
        launch()
        go(BASE + "/a")
        asked("/a")
        go(BASE + "/slowstream/fmp4/index.m3u8")
        # Its name may be numbered, as "pb-film (1).mp4", when Android still holds an earlier one.
        until(lambda: "pb-film" in adb("shell", "dumpsys", "notification", "--noredact"), 15)
        swipe_away()
        time.sleep(3)
        pid = adb("shell", "pidof", PACKAGE).strip()
        check("swiped away while a stream's pieces come, the app runs on with no screen", bool(pid) and "BrowserActivity" not in in_front_now(), in_front_now())
    finally:
        PIECES_GO.set()
    stored = until(lambda: any(re.fullmatch(r"pb-film( \(\d+\))?\.mp4", f) for f in files()), 60)
    check("and the MP4 still reaches the phone's Downloads", stored is not None, files()[-8:])
    ended = until(lambda: not adb("shell", "pidof", PACKAGE).strip(), 30)
    check("and with the stream saved and no screen, the app ends", ended is not None)
    clear_films()


def notification_sub(name):
    """The line beside the app's name on the download notification for the file name, which
    shows with it folded, or None."""
    text = adb("shell", "dumpsys", "notification", "--noredact")
    for record in text.split("NotificationRecord(")[1:]:
        if "pkg=" + PACKAGE in record and "android.title=String (%s)" % name in record:
            said = re.search(r"android\.subText=String \(([^)]*)\)", record)
            return said.group(1) if said else ""
    return None


def notification_icon(name):
    """The small icon of the download notification for the file name, as Android keeps it, or
    None."""
    text = adb("shell", "dumpsys", "notification", "--noredact")
    for record in text.split("NotificationRecord(")[1:]:
        if "pkg=" + PACKAGE in record and "android.title=String (%s)" % name in record:
            said = re.search(r"icon=Icon\(([^)]*)\)", record)
            return said.group(1) if said else ""
    return None


def notification_of(name):
    """The download notification for the file name, its title and text as Android keeps them,
    or None."""
    text = adb("shell", "dumpsys", "notification", "--noredact")
    for record in text.split("NotificationRecord(")[1:]:
        if "pkg=" + PACKAGE in record and "android.title=String (%s)" % name in record:
            said = re.search(r"android\.text=String \(([^)]*)\)", record)
            return said.group(1) if said else ""
    return None


def page_downloads_ask():
    """A page's downloads with no tap ask after its first (docs/video-streams.md), in both
    Mobile shells, the web one and the native one: the first goes; the second waits on a
    sheet, "site wants to download several files", and Allow lets it go."""
    files = lambda: adb("shell", "ls", "-1", "/sdcard/Download/").splitlines()
    # A file rm takes away keeps its row in Android's media store, so the next one of that
    # name lands as "name (1)": either counts.
    has = lambda stem: any(re.fullmatch(re.escape(stem) + r"( \(\d+\))?\.zip", f) for f in files())
    asked = lambda: [f for f in files() if f.startswith("pb-ask-")]
    for shell in ("mwshell", "mkshell"):
        for stale in [f for f in files() if f.startswith("pb-ask-")]:
            delete_shared(stale)
        use_shell(shell)
        try:
            launch()
            # Names of this shell's own: the app's list keeps the other shell's run's, or an
            # earlier drive's, after rm, and the same address would ask "already downloaded"
            # first. The site's "several files" took the tab's one question 3 s later and hid
            # it, so the native shell's first download waited on Allow, 3 runs of 3 after the
            # web shell's (emu-16k, 2026-12-03).
            tag = "%s-%d" % (shell, int(time.time()))
            one, two = "pb-ask-one-" + tag, "pb-ask-two-" + tag
            go(BASE + "/two-files?" + tag)
            first = until(lambda: has(one) or None, 20)
            check(shell + ": a page's first download with no tap goes", first is not None, asked())
            asks = until(lambda: find("shell", text=lambda t: "wants to download several files" in (t or "")) or
                         find("shell", label=lambda t: "wants to download several files" in (t or "")), 20)
            check(shell + ": its second asks first, on a sheet: site wants to download several files",
                  asks is not None and not has(two), asked())
            shot("28-downloads-ask-" + shell)
            if asks is not None:
                answer(see_named("shell", "Allow"))
            second = until(lambda: has(two) or None, 20)
            check(shell + ": Allow lets it go, and the sheet goes",
                  second is not None and until(lambda: find("shell", text=lambda t: "wants to download several files" in (t or "")) is None, 10) is not None, asked())
        finally:
            use_shell("")
            for stale in [f for f in files() if f.startswith("pb-ask-")]:
                delete_shared(stale)


def delete_shared(name):
    """Deletes a file in the phone's shared Downloads as the Files app does, through the media
    store, so its row goes with it: rm leaves the row, and Android goes on saying it is there.
    It asks by the file's path, as restart-emulators.sh does: a row's own address refuses an
    adb that runs as root, "UID 0 has no associated package"."""
    path = "/storage/emulated/0/Download/" + name
    out = adb("shell", "content", "delete", "--uri", "content://media/external/file",
              "--where", shlex.quote("_data='%s'" % path.replace("'", "''")))
    if out.strip():
        print("note  delete_shared(%s): %s" % (name, out.strip().splitlines()[0]), flush=True)


def download_again():
    """A page's download of a file the list has already asks first (docs/daily-driver.md,
    "Downloaded already"), in both Mobile shells, the web one and the native one: the same
    address again shows a sheet, "<name> is already downloaded" with Download again and Open,
    and saves nothing meanwhile; Download again saves a numbered copy; the back key saves
    nothing; once its copies are deleted, as the Files app deletes them, it downloads again
    with no question."""
    files = lambda: adb("shell", "ls", "-1", "/sdcard/Download/").splitlines()
    for shell in ("mwshell", "mkshell"):
        name = "pb-again-%s-%d.zip" % (shell, int(time.time()))
        stem = name[:-4]
        copies = lambda: [f for f in files() if re.fullmatch(re.escape(stem) + r"( \(\d+\))?\.zip", f)]
        use_shell(shell)
        try:
            launch()
            go(BASE + "/dl/" + name)
            check(shell + ": the first download goes", until(lambda: len(copies()) == 1 or None, 20) is not None, copies())
            go(BASE + "/dl/" + name)
            title = name + " is already downloaded"
            asks = until(lambda: find("shell", text=lambda t: title in (t or "")) or find("shell", label=lambda t: title in (t or "")), 20)
            check(shell + ": the same address again asks first: " + title, asks is not None, copies())
            check(shell + ": with Download again and Open", asks is not None and named("shell", "Download again") is not None and named("shell", "Open") is not None)
            time.sleep(2)
            check(shell + ": and saves nothing while it asks", len(copies()) == 1, copies())
            shot("29-download-again-" + shell)
            if asks is not None:
                answer(see_named("shell", "Download again"))
            check(shell + ": Download again saves a second copy, and the sheet goes",
                  until(lambda: len(copies()) == 2 or None, 20) is not None and
                  until(lambda: find("shell", text=lambda t: title in (t or "")) is None, 10) is not None, copies())
            # Asked again, it names the newest copy, the one Download again saved.
            title = stem + " (1).zip is already downloaded"
            go(BASE + "/dl/" + name)
            asks = until(lambda: find("shell", text=lambda t: title in (t or "")) or find("shell", label=lambda t: title in (t or "")), 20)
            check(shell + ": asked again, about the newest copy: " + title, asks is not None, copies())
            shot("29-download-again-third-" + shell)
            key(4)
            gone = until(lambda: find("shell", text=lambda t: title in (t or "")) is None and find("shell", label=lambda t: title in (t or "")) is None, 10)
            time.sleep(2)
            shot("29-download-again-back-" + shell)
            check(shell + ": the back key closes it and saves nothing", gone is not None and len(copies()) == 2, copies())
            # Deleted as the Files app deletes, through the media store, not rm, which leaves
            # its row: the file is gone, and the same address downloads with no question.
            for f in copies():
                delete_shared(f)
            check(shell + ": its copies deleted in the media store, they're gone", until(lambda: not copies() or None, 10) is not None, copies())
            go(BASE + "/dl/" + name)
            asked = lambda: find("shell", text=lambda t: "is already downloaded" in (t or "")) or find("shell", label=lambda t: "is already downloaded" in (t or ""))
            saved = until(lambda: len(copies()) == 1 or asked() or None, 20)
            shot("29-download-again-deleted-" + shell)
            check(shell + ": then the same address downloads again with no question", saved is True, "%s; asked: %s" % (copies(), asked() is not None))
            if asked() is not None:
                key(4)
        finally:
            use_shell("")
            for stale in [f for f in files() if f.startswith("pb-again-")]:
                delete_shared(stale)


def new_tab_and_downloads():
    """In both Mobile shells, the web one and the native one: the bar's New tab, between the
    address and the tab count, makes a new tab and goes while the address is edited; and the
    new tab page, once there is a download, has a Downloads row naming it, which opens the
    Downloads page."""
    files = lambda: adb("shell", "ls", "-1", "/sdcard/Download/").splitlines()
    # first(), not "or": a node with no children is false, as the web row's text node is.
    named = lambda name: first(lambda: find("shell", text=lambda t: name in (t or "")), lambda: find("shell", label=lambda l: name in (l or "")))

    # The bar's own: a New tab level with the tab count, left of it. The web new tab page is a
    # region named New tab too, so the bar's is told by where it is.
    def plus():
        tabs = find("shell", label="Tabs")
        if tabs is None:
            return None
        _, top, right, bottom = box(tabs)
        for node in screen_parts()["shell"].iter("node"):
            if node.get("content-desc") == "New tab":
                l, t, r, b = box(node)
                if t < (top + bottom) // 2 < b and r <= right and b - t < 200:
                    return node
        return None

    # The new tab with no download yet, for its picture: only on a phone whose list is empty,
    # as at a run's start; an earlier part's downloads give it the row.
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        try:
            launch()
            # Started on an empty tab, the new tab shows whole with New tab in the bar and no
            # keyboard (docs/ux-guide.md, "Starting on a new tab brings up no keyboard"); the
            # native shell gave the address the keyboard, hiding New tab.
            button = until(plus, 30)
            check(shell + ": started on an empty tab, New tab shows and no keyboard",
                  button is not None and not keyboard_shown(), "New tab %s, keyboard %s" % (button is not None, keyboard_shown()))
            if button is not None:
                tap(middle(button))
                keyboard_away()
                until(lambda: find("shell", text="Frequently visited"), 10)
                if find("shell", text=lambda t: (t or "").startswith("Downloads")) is None and find("shell", label=lambda l: (l or "").startswith("Downloads")) is None:
                    shot("68-new-tab-empty-" + shell)
                else:
                    print("note  %s: the list has downloads already, so no picture of the new tab without one" % shell, flush=True)
        finally:
            use_shell("")

    for shell in ("mwshell", "mkshell"):
        name = "pb-ntdl-%s-%d.zip" % (shell, int(time.time()))
        slow = "pb-ntdl-slow-%s-%d.bin" % (shell, int(time.time()))
        use_shell(shell)
        try:
            launch()
            go(BASE + "/a")
            see("page", label="to b")
            go(BASE + "/dl/" + name)
            check(shell + ": a download goes", until(lambda: name in files() or None, 20) is not None, files())
            button = until(plus, 10)
            check(shell + ": the bar has a New tab button left of the tab count", button is not None)
            if button is None:
                continue
            shot("69-bar-new-tab-" + shell)
            # On http, Not secure is at the pill's start, after the warning and before the host,
            # as the web shell's site mark is; it was at the pill's end in the native one.
            words = find("shell", text="Not secure")
            field = find("shell", label=lambda l: (l or "").startswith("Address"))
            if shell == "mkshell":
                check(shell + ": on http, Not secure is before the host",
                      words is not None and field is not None and box(words)[2] <= box(field)[0] + 1,
                      (words.get("bounds") if words is not None else None, field.get("bounds") if field is not None else None))
            tap(middle(button))
            check(shell + ": it makes a new tab, its page shown",
                  until(lambda: find("page", label="to b") is None and find("shell", text="Frequently visited"), 10) is not None)
            keyboard_away()
            row = until(lambda: named(name), 10)
            check(shell + ": the new tab has a Downloads row naming the download", row is not None)
            shot("70-new-tab-downloads-" + shell)
            tap(middle(see("shell", kind=FIELD)))
            check(shell + ": while the address is edited, New tab goes",
                  until(lambda: plus() is None and keyboard_shown(), 10) is True)
            shot("71-bar-editing-" + shell)
            key(4)
            until(lambda: not keyboard_shown(), 5)
            if row is not None:
                row = until(lambda: named(name), 10)
                tap(middle(row))
                check(shell + ": a tap on it opens the Downloads page, the pill its title and close",
                      until(lambda: find("shell", label="Close Downloads"), 20) is not None)
                shot("72-downloads-from-new-tab-" + shell)
            # A running one, a slow file's, is the one the row names, with how far it has got.
            launch()
            go(BASE + "/a")
            see("page", label="to b")
            go(BASE + "/slow/" + slow)
            asked("/slow/" + slow, 10)
            time.sleep(3)
            button = until(plus, 10)
            if button is not None:
                tap(middle(button))
                keyboard_away()
            # The row: the node whose words have the name and the percent, the web row's text or
            # label and the native row's label; the native file label's text has the name alone.
            whole = lambda w: slow in (w or "") and re.search(r" · \d+%$", w or "") is not None
            running = until(lambda: first(lambda: find("shell", text=whole), lambda: find("shell", label=whole)), 10)
            words = ((running.get("text") or "") + (running.get("content-desc") or "")) if running is not None else ""
            check(shell + ": with one running, the row names it and how far it has got", re.search(r" · \d+%$", words) is not None, words)
            # The native percent is a label of its own, whole on the screen after the cut name.
            # The web row is one node to Android, its spans folded into its words, so here only
            # its box is on the screen; mwshell.cjs checks the web percent's own box.
            right = screen_size()[0]
            if shell == "mkshell":
                # The name takes the width "Downloads" leaves, as the web row's does: its label
                # starts just after the word, not 170dp from the row's end.
                title = find("shell", text="Downloads")
                file = find("shell", text=lambda t: slow in (t or "") and "%" not in (t or ""))
                check(shell + ": the name takes the row's free width, starting just after Downloads",
                      title is not None and file is not None and 0 <= box(file)[0] - box(title)[2] <= 48,
                      (title.get("bounds") if title is not None else None, file.get("bounds") if file is not None else None))
                percent = find("shell", text=lambda t: re.match(r"^ · \d+%$", t or "") is not None)
                check(shell + ": a long name is cut, its percent whole after it",
                      percent is not None and running is not None and box(running)[0] < box(percent)[0] < box(percent)[2] <= right,
                      (percent.get("text"), percent.get("bounds")) if percent is not None else words)
            else:
                check(shell + ": the row, its percent in its label, is whole on the screen",
                      running is not None and 0 <= box(running)[0] < box(running)[2] <= right,
                      (words, running.get("bounds")) if running is not None else "")
            shot("73-new-tab-download-running-" + shell)
        finally:
            adb("shell", "am", "force-stop", PACKAGE)
            use_shell("")
            for stale in [f for f in files() if "pb-ntdl-" in f]:
                delete_shared(stale)


def stream_expired():
    """A streamed video whose pieces answer 403, as a host's do once its link has expired
    (docs/video-streams.md): its row on the Downloads page says "Failed: link expired, reload
    the page", with no Retry."""
    launch()
    go(BASE + "/gone/ts/index.m3u8")
    said = until(lambda: (notification_of("pb-gone.mp4") or "") or None, 20)
    menu("Downloads")
    row = until(lambda: find("page", text=lambda t: "link expired, reload the page" in (t or "")), 30)
    check("an expired stream's row says: Failed: link expired, reload the page", row is not None, str(said))
    check("with no Retry", find("page", label="Retry") is None and find("page", text="Retry") is None)
    shot("30-stream-expired")


def downloads():
    """A file the page downloads goes to the phone's Downloads, with a notification that
    says so and opens it at a tap; the menu's Downloads opens the Downloads page, which lists
    it, Open opens a zip in another app, and Show in Downloads opens the phone's Downloads app;
    a restart doesn't download it again; and Open shows a text file in a tab of the app's own,
    as the engine shows it itself."""
    # Its files are named by the time, and it leaves none behind: name (1) and the text file
    # stay to the end of its checks, and a check that stops it early leaves name too.
    name = "pb-check-%d.zip" % int(time.time())
    again = name.replace(".zip", " (1).zip")
    text = "pb-text-%d.txt" % int(time.time())
    try:
        adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
        launch()
        go(BASE + "/a")
        asked("/a")
        go(BASE + "/dl/" + name)
        check("a download keeps the page where it was", until(lambda: find("page", text="to b")) is not None)
        stored = until(lambda: name in adb("shell", "ls", "/sdcard/Download/"), 20)
        check("the file reaches the phone's Downloads", stored is not None, adb("shell", "ls", "/sdcard/Download/")[-200:])
        said = until(lambda: (notification_of(name) or "").startswith("Downloaded") or None, 10)
        check("a notification says it is downloaded", said is not None, str(notification_of(name)))
        menu("Downloads")
        row = until(lambda: find("page", text=lambda t: (t or "").startswith(name)))
        check("the menu's Downloads opens the Downloads page, which lists it by its name", row is not None)
        check("and the pill says Downloads, with a close", find("shell", label="Close Downloads") is not None)
        shot("25-downloads")
        # A tap on the row opens the file (docs/design-system.md, "On a phone").
        tap(middle(row))
        # A window other than ours, once Android has one in front: the chooser, or the app.
        opened = until(lambda: "Window{" in in_front_now() and "BrowserActivity" not in in_front_now(), 10)
        check("a tap on its row hands the file to another app", opened is not None, in_front_now())
        shot("26-downloads-open")
        key(4)
        until(lambda: "BrowserActivity" in in_front_now(), 10)
        # Everything else is in its ⋮, a sheet of actions.
        sheet_item = lambda label: (tap(middle(see("page", label="Actions for " + name))), see_named("page", label))[1]
        tap(middle(sheet_item("Show in Downloads")))
        shown = until(lambda: "documentsui" in in_front_now().lower() or "downloads" in in_front_now().lower(), 10)
        check("Show in Downloads, in its ⋮, opens the phone's Downloads app", shown is not None, in_front_now())
        shot("27-downloads-shown")
        key(4)
        until(lambda: "BrowserActivity" in in_front_now(), 10)
        tap(middle(sheet_item("Share")))
        shared = until(lambda: "chooser" in in_front_now().lower() or "intentresolver" in in_front_now().lower(), 10)
        check("and Share hands its copy in the phone's Downloads to the share sheet", shared is not None, in_front_now())
        shot("27b-downloads-share")
        key(4)
        until(lambda: "BrowserActivity" in in_front_now(), 10)
        press("Close Downloads")
        # A tap on the notification opens the file, as Open does.
        adb("shell", "cmd", "statusbar", "expand-notifications")
        time.sleep(1)
        dump = screen_xml()
        at = re.search(r'text="%s"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"' % re.escape(name), dump)
        if at:
            a, b, c, e = map(int, at.groups())
            tap(((a + c) // 2, (b + e) // 2))
        opened = until(lambda: "Window{" in in_front_now() and "BrowserActivity" not in in_front_now() and "NotificationShade" not in in_front_now(), 10)
        check("a tap on the notification opens the file", at is not None and opened is not None, in_front_now())
        key(4)
        adb("shell", "cmd", "statusbar", "collapse")
        # The same name again, which the phone's Downloads has now: Android takes it only under
        # the next free name, and once refused it outright, which closed the app.
        until(lambda: "BrowserActivity" in in_front_now(), 10)
        go(BASE + "/dl/" + name)
        # The app asks first, as its list has that address: Download again.
        title = name + " is already downloaded"
        question = until(lambda: find("shell", text=lambda t: title in (t or "")) or find("shell", label=lambda t: title in (t or "")), 20)
        check("the same address again asks first", question is not None)
        if question is not None:
            answer(see_named("shell", "Download again"))
        stored = until(lambda: again in adb("shell", "ls", "/sdcard/Download/"), 20)
        check("the same name again reaches the phone's Downloads as name (1), and the app keeps running",
              stored is not None and alive(), adb("shell", "ls", "/sdcard/Download/")[-200:])
        # The tab is still at the page it showed, so a restart loads that, not the download.
        served.clear()
        launch()
        time.sleep(3)
        check("a restart doesn't download it again", not any(s.startswith("/dl/") for s in served), str(served))
        # On the Downloads page again: Delete, from its ⋮, last, as it takes the file away.
        menu("Downloads")
        see("page", text=lambda t: (t or "").startswith(name))
        # Delete, asked first, deletes it, and only it: the same name's later copy, name (1),
        # stays (docs/fragility.md, "Delete on the older of two same-named downloads").
        tap(middle(sheet_item("Delete")))
        tap(middle(see("page", text="Delete", kind="android.widget.Button")))
        files = lambda: adb("shell", "ls", "-1", "/sdcard/Download/").splitlines()
        check("Delete deletes it from the phone's Downloads, and the list", until(lambda: name not in files() and find("page", label="Actions for " + name) is None, 10) is not None,
              [f for f in files() if f.startswith(name[:-len(".zip")])])
        check("and leaves the same name's later copy", again in files() and find("page", label="Actions for " + again) is not None,
              [f for f in files() if f.startswith(name[:-len(".zip")])])
        # A text file the engine shows itself: Open, a tap on its row, shows it in a tab here.
        press("Close Downloads")
        go(BASE + "/dl/" + text)
        until(lambda: text in adb("shell", "ls", "/sdcard/Download/"), 20)
        menu("Downloads")
        tap(middle(see("page", text=lambda t: (t or "").startswith(text))))
        shown = until(lambda: find("page", text=lambda t: "Project B download check" in (t or "")), 15)
        page = screen_parts().get("page")
        check("Open shows a text file in a tab of the app's own", shown is not None and "BrowserActivity" in in_front_now(),
              (in_front_now(), sorted(screen_parts()), [t for t in (n.get("text") for n in (page.iter("node") if page is not None else ())) if t][:8]))
    finally:
        for left in (name, again, text):
            delete_shared(left)


def open_pdf(name):
    """Downloads the made-up guide as name and opens it from the Downloads page, as Open does.
    Gives when its row was tapped."""
    go(BASE + "/dl/" + name)
    check("the PDF reaches the phone's Downloads", until(lambda: name in adb("shell", "ls", "/sdcard/Download/"), 20) is not None)
    menu("Downloads")
    row = see("page", text=lambda t: (t or "").startswith(name))
    since = time.time()
    tap(middle(row))
    return since


def documents():
    """A downloaded PDF opens in a tab here (docs/documents.md), from its shared copy, in both Mobile
    shells: its words show, no other app opens, nothing downloads it again, and back at a web
    tab the page works as before. One deleted since goes to the OS, as any file that can't be read."""
    files = lambda: adb("shell", "ls", "-1", "/sdcard/Download/").splitlines()
    saved = []
    try:
        for shell in ("mwshell", "mkshell"):
            use_shell(shell)
            launch()
            go(BASE + "/a")
            see("page", label="to b")
            name = "pb-tides-%s-%d.pdf" % (shell, int(time.time()))
            saved.append(name)
            since = open_pdf(name)
            drawn = until(lambda: find("page", text=lambda t: "Tides, Explained" in (t or "")), 20)
            took = time.time() - since
            check(shell + ": Open shows a PDF's words in a tab here", drawn is not None, (in_front_now(), shown_words("page")[:300]))
            print("note  %s: a PDF of %d KB drawn %.1f s after the tap, on an emulator" % (shell, len(tides_pdf()) // 1024, took), flush=True)
            shot("29-document-" + shell)
            check(shell + ": and no other app opens", "BrowserActivity" in in_front_now(), in_front_now())
            check(shell + ": the bar says the file's name", first(lambda: find("shell", text=lambda t: name in (t or "")), lambda: find("shell", label=lambda t: name in (t or ""))) is not None, shown_words("shell")[:300])
            time.sleep(2)
            mine = [f for f in files() if f.startswith(name[:-len(".pdf")])]
            check(shell + ": nor is it downloaded again", mine == [name], mine)
            go(BASE + "/b")
            check(shell + ": an address typed in its tab opens in a web tab", asked("/b", 10) and until(lambda: find("page", text=lambda t: "Tides, Explained" in (t or "")) is None or None, 10) is not None, shown_words("shell")[:300])
            key(4)
            if until(lambda: find("page", text=lambda t: "Tides, Explained" in (t or "")), 10) is None:
                menu("Downloads")
                tap(middle(see("page", text=lambda t: (t or "").startswith(name))))
                until(lambda: find("page", text=lambda t: "Tides, Explained" in (t or "")), 20)
            # Save a copy puts a second file in the phone's Downloads, the first left as it is.
            copy = name[:-len(".pdf")] + " (1).pdf"
            saved.append(copy)
            press("Menu")
            prints = see("shell", label="Print…")
            check(shell + ": its menu can print it", prints.get("enabled") == "true", prints.attrib)
            key(4)
            until(lambda: find("shell", label="Print…") is None or None, 5)
            menu("Save a copy")
            check(shell + ": Save a copy puts a copy in the phone's Downloads", until(lambda: copy in files() or None, 15) is not None,
                  [f for f in files() if f.startswith(name[:-len(".pdf")])])
            sizes = lambda: [adb("shell", "stat -c %%s '/sdcard/Download/%s'" % f).strip() for f in (name, copy)]
            check(shell + ": and it holds the whole file", until(lambda: sizes() == [str(len(tides_pdf()))] * 2 or None, 10) is not None, sizes())
            # A link in it asks first, with the whole address; back answers no.
            address = "https://example.com/tides"
            link = lambda: first(lambda: find("page", label=address), lambda: find("page", text=address), lambda: find("page", tooltip=address))
            asks = lambda: address in shown_words("shell") and "Open this link?" in shown_words("shell")
            if drawn is None or until(link, 10) is None:
                check(shell + ": its link can be pressed", False, shown_words("page")[:300])
                continue
            tap(middle(link()))
            check(shell + ": a link in it asks, with its address", until(lambda: asks() or None, 10) is not None, shown_words("shell")[:300])
            shot("29c-document-link-" + shell)
            key(4)
            check(shell + ": back opens nothing", until(lambda: not asks() or None, 5) is not None and find("page", text=lambda t: "Tides, Explained" in (t or "")) is not None, shown_words("shell")[:300])
            tap(middle(link()))
            until(lambda: asks() or None, 10)
            answer(see_named("shell", "Open"))
            check(shell + ": Open shows it in a tab here", until(lambda: "example.com" in shown_words("shell") and find("page", text=lambda t: "Tides, Explained" in (t or "")) is None or None, 20) is not None, shown_words("shell")[:300])
    finally:
        use_shell("")
        for left in saved:
            delete_shared(left)


def page_camera():
    """A page's camera (docs/media-permissions.md): Go asks the site in its sheet, then
    Android for the app's own permission, the first time an allowed site needs it, and the
    page gets the emulator's camera; refused at Android's question, the sheet says so in
    Android's words, and Not now denies the page."""
    camera = "android.permission.CAMERA"
    adb("shell", "pm", "revoke", PACKAGE, camera)
    adb("shell", "pm", "clear-permission-flags", PACKAGE, camera, "user-set", "user-fixed")
    try:
        never_answered()
        go(BASE + "/camera")
        asked("/camera")
        tap(middle(page_part()))
        site = until(lambda: find("shell", text="Always allow"), 15)
        check("a page asking for the camera brings the site's question, as a sheet", site is not None and find("shell", text=lambda t: "wants to use your camera" in (t or "")) is not None)
        shot("50-camera-site")
        if site is None:
            return
        answer(site)
        allow_ids = ["com.android.permissioncontroller:id/permission_allow_foreground_only_button",
                     "com.android.permissioncontroller:id/permission_allow_button"]
        question = until(lambda: next((n for n in (system_node(**{"resource-id": i}) for i in allow_ids) if n is not None), None), 15)
        check("allowed there, Android asks for the app's own camera permission", question is not None, in_front_now())
        shot("51-camera-android")
        if question is not None:
            tap(middle(question))
        check("and allowed there too, the page gets the camera", asked("/said?camera=ok", 20), str(served[-5:]))

        # Refused at Android's question, which Android 10 always asks again (it has no
        # permission flags to fix a refusal with): the sheet says why.
        adb("shell", "am", "force-stop", PACKAGE)
        adb("shell", "pm", "revoke", PACKAGE, camera)
        launch()
        go(BASE + "/camera")
        asked("/camera")
        tap(middle(page_part()))
        refused = lambda: find("shell", text=lambda t: (t or "").startswith("Android hasn't let Project B use your camera"))
        refuse_android_question(refused)
        said = until(refused, 15)
        check("Android refusing it, the sheet says so in Android's words, with Open settings and Not now",
              said is not None and find("shell", text="Open settings") is not None and find("shell", text="Not now") is not None)
        shot("52-camera-refused")
        if said is not None:
            answer(find("shell", text="Not now"))
        check("and Not now denies the page", asked("/said?camera=NotAllowedError", 15), str(served[-5:]))
    except TimeoutError:
        stopped_here("page_camera")
        raise
    finally:
        # The next part to ask, and the next run, see the site's question and Android's again.
        forget_answers()
        for p in (camera, "android.permission.RECORD_AUDIO"):
            adb("shell", "pm", "clear-permission-flags", PACKAGE, p, "user-set", "user-fixed")
            adb("shell", "pm", "revoke", PACKAGE, p)


def worker_scripts():
    """For each workspace whose sites have stored a service worker's script: how many scripts
    content's index of them lists, None with no index yet, and how many are stored."""
    out = adb("shell", "cd /data/data/%s/%s/chromium && find . -type d -name ScriptCache | while read -r d; do "
              "echo \"$(xxd -p -s 20 -l 8 \"$d/index-dir/the-real-index\" 2>/dev/null)|$(ls \"$d\" | grep -c '_0$')\"; done" % (PACKAGE, PROFILE))
    rows = [line.strip().split("|") for line in out.splitlines() if "|" in line]
    return [(int.from_bytes(bytes.fromhex(listed), "little") if listed else None, int(stored)) for listed, stored in rows]


def leave_app():
    """Home, as a person leaves the app, after a site stored its service worker and before a
    force stop: content saves its index of the stored scripts as the app leaves the screen, or
    20 seconds after one is stored. A stop before that can leave an index without the script,
    which every later start trusts: the worker can't start, and a tap on its notification opens
    nothing (docs/fragility.md, "A site's service worker lost when the app ends on screen")."""
    adb("shell", "input", "keyevent", "KEYCODE_HOME")
    saved = until(lambda: (lambda rows: rows and all(stored and listed == stored for listed, stored in rows))(worker_scripts()), 10)
    check("the app left, every stored service worker is in its index", saved is not None, str(worker_scripts()))


def alert_in_another_workspace():
    """A site in a workspace other than Main, allowed as page_notifications left it: a tap on its
    service worker's notification opens the page its click handler asks for, in that workspace."""
    kept = profile_json("workspaces.json")
    work_listed("Work")
    try:
        launch()
        served.clear()
        go(BASE + "/work-alerts")
        asked("/work-alerts")
        tap(middle(page_part()))
        check("a site in another workspace shows one too", asked("/said?alerts=shown", 20), str(served[-5:]))
        adb("shell", "cmd", "statusbar", "expand-notifications")
        note = until(lambda: system_node(text="Alert from the page"), 10)
        if note is not None:
            tap(middle(note))
        check("and a tap on it opens its page, in that workspace", asked("/said?opened-in=Work", 15), str(served[-5:]))
        shot("57-alerts-another-workspace")
        leave_app()
    finally:
        adb("shell", "cmd", "statusbar", "collapse")
        workspaces_back(kept)


def work_listed(first):
    """Lists Work beside Main, first first: a fresh web tab goes in the first one listed."""
    listed = [{"id": "0a1b2c3d", "name": "Work", "color": "#c2410c"}, {"id": "", "name": "Main", "color": "#3470d0"}]
    profile_file("workspaces.json", {"version": 2, "workspaces": sorted(listed, key=lambda w: w["name"] != first)})


def long_sheets():
    """A sheet with more than the screen holds scrolls to its last row: the menu's Workspaces with
    twenty, whose last is chosen, and the menu itself on a phone held sideways."""
    kept = profile_json("workspaces.json")
    names = ["Work %d" % n for n in range(1, 21)]
    height = lambda: box(screen_parts()["shell"])[3]

    def reach(name):
        """The row named name, all of it on the screen, after swipes up where it isn't yet."""
        for _ in range(6):
            row = named("shell", name)
            if row is not None and box(row)[3] <= height() and box(row)[3] - box(row)[1] > 20:
                return row
            left, _, right, bottom = box(screen_parts()["shell"])
            adb("shell", "input", "swipe", str((left + right) // 2), str(bottom * 3 // 4), str((left + right) // 2), str(bottom * 2 // 5), "400")
            time.sleep(1)
        return None

    try:
        profile_file("workspaces.json", {"version": 2, "workspaces": [{"id": "", "name": "Main", "color": "#3470d0"}] + [{"id": "0a1b2c%02x" % n, "name": name, "color": "#c2410c"} for n, name in enumerate(names)]})
        for shell, kind in (("mkshell", "native"), ("mwshell", "web")):
            use_shell(shell)
            launch()
            menu("Workspaces")
            see_named("shell", names[0])
            time.sleep(1)
            shot("long-sheets-%s" % kind)
            last = reach(names[-1])
            shot("long-sheets-%s-end" % kind)
            check("the %s menu's Workspaces scrolls to the last of twenty" % kind, last is not None)
            if last is not None:
                tap(middle(last))
                check("and a tap there closes it, chosen", until(lambda: named("shell", names[-1]) is None, 10))
            launch()
            turn(1)
            press("Menu")
            time.sleep(1)
            shot("long-sheets-%s-sideways" % kind)
            check("the %s menu scrolls to Settings on a phone held sideways" % kind, reach("Settings") is not None)
            shot("long-sheets-%s-sideways-end" % kind)
            turn(0)
    finally:
        adb("shell", "settings", "put", "system", "user_rotation", "0")
        workspaces_back(kept)
        use_shell("")


def workspaces_back(kept):
    if kept:
        profile_file("workspaces.json", kept)
    else:
        adb("shell", "am", "force-stop", PACKAGE)
        adb("shell", "rm", "-f", "/data/data/%s/%s/workspaces.json" % (PACKAGE, PROFILE))


def alerts_after_the_app():
    """A notification left in the shade by an app since swiped away: a tap on it starts the app,
    which opens the page its site's click handler asks for, in its workspace. The site is open in
    Main and in Work and tags its notifications, so both have the same id, and the first one's is
    still kept, its notification having gone with the app's force stop: the last one shown is the
    one tapped."""
    kept = profile_json("workspaces.json")
    pages = {"Main": "/notify", "Work": "/work-alerts"}
    try:
        for before, last in (("Work", "Main"), ("Main", "Work")):
            for workspace in (before, last):
                work_listed(workspace)
                launch()
                served.clear()
                go(BASE + pages[workspace])
                asked(pages[workspace])
                tap(middle(page_part()))
                if not asked("/said?alerts=shown", 20):
                    check("a site in %s shows one" % workspace, False, str(served[-5:]))
                    return
            # Swiped away within a second or two, the app hadn't kept whose the notification is,
            # and the tap opened Main's page for Work's (2026-12-28).
            time.sleep(3)
            swipe_away()
            closed = until(lambda: not adb("shell", "pidof", PACKAGE).strip(), 30)
            check("swiped away after a site in %s showed one, the app has ended" % last, closed is not None)
            if not closed:
                return
            served.clear()
            adb("shell", "cmd", "statusbar", "expand-notifications")
            note = until(lambda: system_node(text="Alert from the page"), 10)
            check("and the notification is still in the shade", note is not None)
            if note is not None:
                tap(middle(note))
            check("a tap on it starts the app, which opens its page in %s" % last, asked("/said?opened-in=" + last, 30), str(served[-5:]))
            time.sleep(1)
            shot("58-alerts-after-the-app-" + last.lower())
    finally:
        adb("shell", "cmd", "statusbar", "collapse")
        workspaces_back(kept)


def pushes():
    """A site's pushes, through Google Play services, with the app in front, swiped away, and
    opened or swiped away while it handles one (docs/web-apps.md). It needs a phone with Play
    services, and the internet, so it runs only when named. Play services registers the site with
    Google and brings the pushes, and tools/webpush sends them from here, made-up words under a
    new key each run. Nothing checks which hosts the app itself reaches: tools/net_hosts.py reads
    the net log drive_first_app.py keeps, and an Android run keeps none."""
    sender = os.path.join(OUT, "webpush")
    subprocess.run(["go", "build", "-o", sender, ROOT + "/tools/webpush/main.go"], check=True)
    run = lambda *a: subprocess.run([sender, *a], capture_output=True, text=True, timeout=60).stdout.strip()
    private, public = run("key").split()
    pid = lambda: adb("shell", "pidof", PACKAGE).strip()
    ended = lambda: until(lambda: not pid(), 40) is not None
    session = lambda: adb("shell", "cat", "/data/data/%s/%s/session.json" % (PACKAGE, PROFILE))
    start = "am start -n %s/%s" % (PACKAGE, ACTIVITY)
    PAGES["/pushes"] = PUSH_PAGE.replace("KEY", public)
    home = BASE + "/pushes"
    forget_notifications()
    adb("logcat", "-c")
    launch()
    try:
        go(home)
        asked("/pushes")
        tap(middle(page_part()))
        site = until(lambda: find("shell", text="Allow"), 15)
        if site is not None:
            answer(site)
        question = until(lambda: system_node(**{"resource-id": "com.android.permissioncontroller:id/permission_allow_button"}), 15)
        if question is not None:
            tap(middle(question))
        asked("/said?push=", 60)
        said = urllib.parse.unquote(next((s for s in served if s.startswith("/said?push=")), "/said?push=nothing")[11:])
        check("a site subscribes", said.startswith("{"), said[:300])
        if not said.startswith("{"):
            return
        to = json.loads(said)

        def send(text, work=0, silent=False):
            served.clear()
            return run("send", private, to["endpoint"], to["keys"]["p256dh"], to["keys"]["auth"], json.dumps({"text": text, "work": work, "silent": silent}))

        def push(text, **how):
            """Sends one, and says what Google answered and how long until its worker was done."""
            since = time.time()
            answer = send(text, **how)
            done = asked("/said?got=" + text, 60)
            return done, "%s, %.1f s" % (answer, time.time() - since)

        def shut():
            swipe_away()
            if not ended():
                raise TimeoutError("swiped away, the app never ended")

        def opened(when, text):
            """The app, opened when a push was being handled, is whole, and the push's notification is there."""
            see("shell", timeout=60, label="Menu")
            check("opened %s, the app has its page back" % when, asked("/pushes", 20), str(served[-5:]))
            check("and the push still shows its notification", until(lambda: notification_of_push(text), 30) is not None)
            time.sleep(4)
            check("and the app stays", "BrowserActivity" in in_front_now() and bool(pid()) and find("shell", label="Menu") is not None, in_front_now())

        done, how = push("front")
        check("with the app in front, a push reaches its worker", done, how)
        check("and shows its notification", until(lambda: notification_of_push("front"), 10) is not None)

        shut()
        kept = session()
        done, how = push("shut")
        check("with the app shut, one starts it and reaches its worker", done, how)
        check("which hears it is online", "/said?got=shut&online=true" in served, str(served[-3:]))
        check("and shows its notification", until(lambda: notification_of_push("shut"), 10) is not None)
        check("and the app ends again", ended(), pid())
        check("its session as it was", session() == kept)
        served.clear()
        adb("shell", "cmd", "statusbar", "expand-notifications")
        note = until(lambda: system_node(text="shut"), 10)
        if note is not None:
            tap(middle(note))
        check("a tap on it opens the page its worker asks for", asked("/note-opened", 30), str(served[-5:]))
        shot("59-push-opened")
        # The page of the subscription alone, for the checks of what comes back.
        launch()
        go(home)
        asked("/pushes")
        time.sleep(1)

        shut()
        phone = subprocess.Popen(ADB + ["shell", "while ! pidof %s > /dev/null; do sleep 0.02; done; %s" % (PACKAGE, start)], stdout=subprocess.DEVNULL)
        send("early", work=1000)
        phone.wait(60)
        opened("as a push starts it", "early")

        shut()
        send("middle", work=4000)
        asked("/said?begun=middle", 60)
        adb("shell", start)
        opened("while the worker runs", "middle")

        # The app ends a second after its last push.
        for wait in (0.7, 0.9, 1.0, 1.1, 1.3):
            shut()
            push("late%d" % (wait * 10))
            time.sleep(wait)
            adb("shell", start)
            opened("%.1f s after the worker ended" % wait, "late%d" % (wait * 10))

        shut()
        send("link", work=4000)
        asked("/said?begun=link", 60)
        adb("shell", "am", "start", "-a", "android.intent.action.VIEW", "-d", url("/a"), PACKAGE)
        check("a link opened while a push is handled opens its page", asked("/a", 30), str(served[-5:]))
        check("beside the page that was there", asked("/pushes", 20), str(served[-5:]))

        launch()
        send("swiped", work=9000)
        asked("/said?begun=swiped", 60)
        swipe_away()
        # Android ends the worker's process with the app's screen, and the push with it.
        check("swiped away while the worker runs, the app ends", ended(), pid())
        done, how = push("next")
        check("and the next push comes as ever", done, how)
        ended()

        for n in (1, 2):
            push("silent%d" % n, silent=True)
            ended()
        told = lambda: notification_of("localhost is working in the background")
        check("two pushes that show nothing bring no notice", told() is None)
        push("silent3", silent=True)
        check("the third does", until(told, 10) is not None)
        ended()
        adb("shell", "cmd", "statusbar", "expand-notifications")
        shot("60-push-silent")
        note = until(lambda: system_node(text="localhost is working in the background"), 10)
        if note is not None:
            tap(middle(note))
        check("and a tap on it opens the site's settings", until(lambda: find("settings", text=lambda t: "localhost" in (t or "")), 30) is not None)
        shot("61-push-silent-settings")

        launch()
        crash_the_app()
        ended()
        done, how = push("crashed")
        check("after a crash, a push comes as ever", done, how)
        ended()
        adb("shell", start)
        notice = until(lambda: find("shell", text=lambda t: (t or "").startswith("Project B crashed last time")), 20)
        check("and the next opening still tells of the crash", notice is not None)
        shot("62-push-after-crash")
    except TimeoutError:
        stopped_here("pushes")
        raise
    finally:
        with open(OUT + "/pushes.log", "w") as f:
            f.write(adb("logcat", "-d", "-v", "time", "-s", "cr_pb.push:*", "GCMDriver:*", "AndroidRuntime:E"))
        adb("shell", "am", "broadcast", "-a", "android.intent.action.CLOSE_SYSTEM_DIALOGS")
        adb("shell", "cmd", "statusbar", "collapse")
        forget_notifications()
        clear_data()


def notification_of_push(text):
    """Whether Android has the notification the push text showed: its title is every push's."""
    said = adb("shell", "dumpsys", "notification", "--noredact")
    return any("pkg=" + PACKAGE in r and re.search(r"android\.text=String \(%s\)" % re.escape(text), r) for r in said.split("NotificationRecord(")[1:]) or None


def page_notifications():
    """A page's notifications: Go asks the site in its sheet, then Android 13 and later ask for
    the app itself; the page's service worker shows one in the shade, under the site's name,
    and a tap on it opens the page its click handler asks for. Refused by Android, the sheet
    says so in Android's words, and Not now denies the page. Before Android 13 an app needs no
    leave, so there the site's question is the only one."""
    asks = int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0) >= 33
    leave = "android.permission.POST_NOTIFICATIONS"
    forget_notifications()
    launch()
    try:
        go(BASE + "/notify")
        asked("/notify")
        tap(middle(page_part()))
        site = until(lambda: find("shell", text="Allow"), 15)
        check("a page asking for notifications brings the site's question, as a sheet",
              site is not None and find("shell", text=lambda t: "wants to show notifications" in (t or "")) is not None)
        shot("53-alerts-site")
        if site is None:
            return
        answer(site)
        if asks:
            question = until(lambda: system_node(**{"resource-id": "com.android.permissioncontroller:id/permission_allow_button"}), 15)
            check("allowed there, Android asks for the app's own notifications", question is not None, in_front_now())
            if question is not None:
                tap(middle(question))
        check("and the page's service worker shows one", asked("/said?alerts=shown", 20), str(served[-5:]))

        adb("shell", "cmd", "statusbar", "expand-notifications")
        note = until(lambda: system_node(text="Alert from the page"), 10)
        check("it is in the shade, with its words", note is not None and system_node(text="Its words") is not None)
        shot("54-alerts-shade")
        if note is not None:
            tap(middle(note))
        check("a tap on it opens the page its service worker asks for",
              asked("/said?opened=true", 15) and any(s.startswith("/note-opened") for s in served), str(served[-5:]))
        check("with the app in front", until(lambda: "BrowserActivity" in in_front_now(), 10) is not None, in_front_now())
        check("and it has gone from the shade", until(lambda: not notification_of("Alert from the page"), 10) is not None)
        shot("55-alerts-opened")
        leave_app()
        alert_in_another_workspace()
        alerts_after_the_app()
        if not asks:
            return

        # Refused at Android's question, the site still allowed: the sheet says why.
        forget_notifications()
        served.clear()
        launch()
        go(BASE + "/notify")
        asked("/notify")
        tap(middle(page_part()))
        refused = lambda: find("shell", text="Android hasn't let Project B show notifications")
        refuse_android_question(refused)
        said = until(refused, 15)
        check("Android refusing it, the sheet says so in Android's words, with Open settings and Not now",
              said is not None and find("shell", text="Open settings") is not None and find("shell", text="Not now") is not None)
        shot("56-alerts-refused")
        if said is not None:
            answer(find("shell", text="Not now"))
        check("and Not now denies the page", asked("/said?alerts=denied", 15), str(served[-5:]))
    except TimeoutError:
        stopped_here("page_notifications")
        raise
    finally:
        adb("shell", "cmd", "statusbar", "collapse")
        # The next part, and the next run, see the site's question and Android's again.
        forget_notifications()
        kept = profile_json("sites.json")
        if kept.pop("http://" + BASE, None) is not None:
            profile_file("sites.json", kept)


def question_wait():
    """A double tap on a page that asks at its first touch doesn't answer the question that comes
    up under the finger, in both Mobile shells (sdk/question.js, Wait.kt): two taps at one place,
    where Always allow comes up, from a double tap's gap to half a second apart, and three in a
    row; then a calm tap answers, every time. Before it had its half second, 11 of 14 gave the
    site the camera."""
    rounds = int(os.environ.get("QUESTION_ROUNDS", "1"))
    for shell in ("mwshell", "mkshell"):
        adb("shell", "pm", "grant", PACKAGE, "android.permission.CAMERA")
        # Once revoked, as page_camera does, Android 10 leaves this at ignore after the grant,
        # and refuses the camera itself.
        adb("shell", "cmd", "appops", "set", "--uid", PACKAGE, "CAMERA", "foreground")
        kept = profile_json("sites.json")
        if kept.pop("http://" + BASE, None) is not None:
            profile_file("sites.json", kept)
        use_shell(shell)
        try:
            launch()

            def page():
                """The page, loaded anew, so its first touch asks."""
                go(BASE + "/quick")
                see("page", text="press")
                time.sleep(1.5)
                del served[:]

            page()
            left, top, right, _ = box(page_part())
            tap(((left + right) // 2, top + 200))
            place = middle(see_named("shell", "Always allow"))
            key(4)
            until(lambda: named("shell", "Always allow") is None)
            gone, slow, gaps = [], [], (0, 0.05, 0.1, 0.1, 0.15, 0.15, 0.2, 0.2, 0.25, 0.25, 0.3, 0.3, 0.35, 0.35)
            tries = (gaps + ("three",)) * rounds
            for n, gap in enumerate(tries):
                page()
                one = "input tap %d %d; date +%%s%%N; " % place
                ends = adb("shell", one + "sleep 0.1; " + one + "sleep 0.2; " + one if gap == "three" else one + "sleep %s; " % gap + one).split()
                # How far apart they really were: starting input takes a while of its own, and
                # took a 0.45 s gap to 645 ms on Android 10, which is no double tap.
                apart = max((int(b) - int(a)) // 1000000 for a, b in zip(ends, ends[1:]))
                time.sleep(1.5)
                said = [p for p in served if p.startswith("/said?quick=") and p != "/said?quick=asked"]
                up = named("shell", "Always allow") is not None
                answered = said or "/said?quick=asked" not in served or not up
                if apart > 500:
                    slow.append((apart, bool(answered)))
                elif answered:
                    gone.append((gap, apart, served[:]))
                    shot("55-question-wait-%s-%d" % (shell, n))
                # With no question, Back would close the tab, and the app with it.
                if up:
                    key(4)
                    until(lambda: named("shell", "Always allow") is None)
                else:
                    # Always allow is kept, and the site wouldn't ask again.
                    adb("shell", "am", "force-stop", PACKAGE)
                    kept = profile_json("sites.json")
                    kept.pop("http://" + BASE, None)
                    profile_file("sites.json", kept)
                    launch()
            judged = len(tries) - len(slow)
            check("%s: %d double or triple taps, half a second apart at most, on a page that asks at the first touch leave the question unanswered" % (shell, judged),
                  not gone and judged >= len(tries) * 2 // 3, "answered %s; too slow to be one, in ms, and whether it answered: %s" % (gone, slow))
            missed = []
            for n in range(3):
                # Allowed this time lasts while the app runs: each starts it anew.
                launch()
                page()
                tap(place)
                answer(see_named("shell", "Allow this time"))
                if not asked("/said?quick=ok", 8):
                    missed.append((n, served[:]))
            check(shell + ": a calm tap on an answer works the first time, 3 of 3", not missed, missed)
        except TimeoutError:
            stopped_here("question_wait", "question_wait-" + shell)
            raise
        finally:
            use_shell("")
            adb("shell", "pm", "revoke", PACKAGE, "android.permission.CAMERA")


def question_redrawn():
    """A site's question open in native Mobile as the phone goes dark or light is drawn again
    (Sheet.replaces) and is a question still: a double tap on Allow this time as it comes in its new
    colours answers nothing, a calm tap after it answers the first time, and so does one with no
    early tap before it, the page hearing one answer. The question before was past its half second,
    so one that kept that, or none, would be answered by the double tap.

    Android fades the old colours out over the new ones, and drops a touch meanwhile without a
    word to the app (from Android 12). A first tap dropped starts no half second again, so the
    second is then counted from the change itself: one try answered rightly, just over half a
    second after it, and was called a fault (2026-12-25). The taps wait for the fade, and most
    must have reached the app."""
    night = lambda on: adb("shell", "cmd", "uimode", "night", "yes" if on else "no")
    wide = screen_size()[0]
    up = lambda: named("shell", "Allow this time")
    said = lambda: [p for p in served if p.startswith("/said?quick=") and p != "/said?quick=asked"]
    adb("shell", "pm", "grant", PACKAGE, "android.permission.CAMERA")
    adb("shell", "cmd", "appops", "set", "--uid", PACKAGE, "CAMERA", "foreground")
    kept = profile_json("sites.json")
    if kept.pop("http://" + BASE, None) is not None:
        profile_file("sites.json", kept)
    use_shell("mkshell")
    same, gone, slow, lost, dead, more, dropped = [], [], [], [], [], [], []
    tries = (0, 0.1, 0.2, 0.3, None, 0, 0.1, 0.2, 0.3, None)
    try:
        for n, gap in enumerate(tries):
            dark = n % 2 == 0
            night(not dark)
            launch()
            go(BASE + "/quick")
            see("page", text="press")
            time.sleep(1.5)
            del served[:]
            left, top, right, _ = box(page_part())
            tap(((left + right) // 2, top + 200))
            see_named("shell", "Allow this time")
            time.sleep(1.5)  # at rest, and past its half second
            place = middle(up())
            left, top, _, bottom = box(named("shell", "Block"))
            # The sheet's own ground, left of Block's word: a pixel of four bytes after the
            # picture's 16. The phone looks and taps by itself, as adb's way there and back is
            # most of the half second.
            pixel = "$(screencap | tail -c +%d | head -c 4 | od -An -tx1)" % (17 + ((top + bottom) // 2 * wide + left + 20) * 4)
            one = "input tap %d %d; date +%%s%%N; " % place
            since = adb("shell", "date '+%m-%d %H:%M:%S.000'").strip()
            out = adb("shell", "was=%s; last=$(date +%%s%%N); cmd uimode night %s >/dev/null; n=0; " % (pixel, "yes" if dark else "no")
                      + "while [ $n -lt 60 ]; do t=$(date +%%s%%N); [ \"%s\" = \"$was\" ] || break; last=$t; n=$((n+1)); done; " % pixel
                      # The fade is over once two pictures in a row have the same colour.
                      + "now=; k=0; while [ $k -lt 6 ]; do p=%s; [ \"$p\" = \"$now\" ] && break; now=$p; k=$((k+1)); done; echo $n $last; " % pixel
                      + ("" if gap is None else one + "sleep %s; " % gap + one)).split()
            if int(out[0]) >= 60:
                same.append(n)
            time.sleep(1.5)
            if gap is not None:
                # From the last picture in the old colours, so never less than it really was: to
                # the first tap and on to the second, or all the way where the first was dropped.
                at = [int(t) for t in out[1:]]
                drops = adb("logcat", "-d", "-T", since, "-s", "InputDispatcher").count("Dropping untrusted touch")
                if drops:
                    dropped.append(n)
                    at = [at[0], at[-1]]
                apart = max((b - a) // 1000000 for a, b in zip(at, at[1:]))
                if drops > 1 or apart > 500:
                    slow.append((n, apart, bool(said())))
                elif said():
                    gone.append((n, gap, apart, served[:]))
            shot("55-question-redrawn-%d" % n)
            if said():
                continue
            if up() is None:
                lost.append((n, served[:]))
                continue
            answer(up())
            if not asked("/said?quick=ok", 8):
                dead.append((n, served[:]))
                continue
            time.sleep(1.5)
            if len(said()) != 1 or up() is not None:
                more.append((n, served[:]))
        taps = len([g for g in tries if g is not None])
        check("native: a question open as the phone goes dark or light is drawn in the new colours, %d of %d" % (len(tries), len(tries)), not same, same)
        check("native: and is still there", not lost, lost)
        # Only taps the app has seen count as refused: with one of a try's two dropped it saw one.
        single = len([n for n in dropped if n not in [t[0] for t in slow]])
        check("native: %d double taps and %d single ones within half a second of that answer nothing" % (taps - len(slow) - single, single),
              not gone and len(slow) <= taps // 2, "answered %s; too slow to count, in ms, and whether it answered: %s" % (gone, slow))
        check("native: and most of them reached the app, both taps", len(dropped) <= taps // 2, "Android dropped a tap in %d of %d tries: %s" % (len(dropped), taps, dropped))
        check("native: a calm tap on it then answers the first time", not dead and not lost, dead + lost)
        check("native: and the page hears one answer, with no question left", not more, more)
    except TimeoutError:
        stopped_here("question_redrawn")
        raise
    finally:
        night(False)
        use_shell("")
        adb("shell", "pm", "revoke", PACKAGE, "android.permission.CAMERA")


def question_wait_again():
    """A question that waited under a page's message starts its half second again as the message
    closes, in both Mobile shells: a tap where Allow this time comes to be, from a double tap's gap
    after the tap that answered the message, answers nothing, and a calm one does. A site can
    have both up at once, and its question's half second had long gone under the message.

    So too with the message first. The page can't ask while its message holds it, so the question
    comes up just after the tap on OK, and the next one can land on the bar before it, where it
    must not dismiss the question (Android 17, 2026-12-25)."""
    adb("shell", "pm", "grant", PACKAGE, "android.permission.CAMERA")
    adb("shell", "cmd", "appops", "set", "--uid", PACKAGE, "CAMERA", "foreground")
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        try:
            for order, words in (("under", "under it"), ("first", "after it")):
                place = None
                gone, slow, calm = [], [], []
                for n, gap in enumerate((None, 0, 0.02, 0.05, 0.1, 0.15, 0.2, 0.25)):
                    tag = "%s%d-%s" % (order, n, shell)
                    # Allowed this time lasts while the app runs: each starts it anew.
                    launch()
                    go(BASE + "/both?" + tag)
                    asked("/both?" + tag)
                    served.clear()
                    tap(middle(page_part()))
                    if order == "under":
                        place = middle(see_named("shell", "Allow this time"))
                    ok = middle(see("shell", text="OK"))
                    time.sleep(2)
                    one = "input tap %d %d; date +%%s%%N; "
                    if place is None or gap is None:
                        tap(ok)
                    else:
                        a, b = adb("shell", one % ok + "sleep %s; " % gap + one % place).split()
                        apart = (int(b) - int(a)) // 1000000
                        time.sleep(1.5)
                        answered = [p for p in served if p.startswith("/said?camera=")] or named("shell", "Allow this time") is None
                        if apart > 500:
                            slow.append((apart, bool(answered)))
                        elif answered:
                            gone.append((gap, apart, served[:]))
                            shot("55-question-again-%s-%s-%d" % (shell, order, n))
                        if answered:
                            continue
                    if not asked("/said?both=" + tag + "-true"):
                        calm.append((n, "the message", served[:]))
                    place = middle(see_named("shell", "Allow this time"))
                    time.sleep(1)
                    tap(place)
                    if not asked("/said?camera=" + tag + "-ok", 8):
                        calm.append((n, "the question", served[:]))
                judged = 7 - len(slow)
                check("%s: a question %s: %d taps where its answer is, half a second at most after a page's message is answered, leave it unanswered" % (shell, words, judged),
                      not gone and judged >= 4, "answered %s; too slow to be one, in ms, and whether it answered: %s" % (gone, slow))
                check("%s: a question %s: a calm tap answers the message, and then the question, every time" % (shell, words), not calm, calm)
        finally:
            use_shell("")
    adb("shell", "pm", "revoke", PACKAGE, "android.permission.CAMERA")


def question_under_a_press():
    """A site's question that comes up while a finger is down on native Mobile's menu button isn't
    dismissed as the finger lifts, and a calm tap answers it. The menu opened then, which closes a
    question."""
    adb("shell", "pm", "grant", PACKAGE, "android.permission.CAMERA")
    adb("shell", "cmd", "appops", "set", "--uid", PACKAGE, "CAMERA", "foreground")
    use_shell("mkshell")
    try:
        launch()
        go(BASE + "/asks-soon")
        page, menu = middle(page_part()), middle(see_named("shell", "Menu"))
        served.clear()
        # The page asks 2 s after its tap. The phone does it all by itself, as adb's way there
        # and back takes long, and says how long after the tap the finger was down.
        a, b = adb("shell", "date +%%s%%N; input tap %d %d; input motionevent DOWN %d %d; date +%%s%%N; sleep 4; input motionevent UP %d %d" % (page + menu + menu)).split()
        down = (int(b) - int(a)) // 1000000
        time.sleep(1.5)
        said = [p for p in served if p.startswith("/said?soon=")]
        up = named("shell", "Allow this time")
        check("native: a question that comes up as a finger is on the menu's button is still there once it lifts",
              up is not None and not said and down < 1900, "%s; the finger was down %d ms after the page's tap" % (served, down))
        shot("55-question-under-a-press")
        if up is not None:
            answer(up)
            check("native: and a calm tap answers it", asked("/said?soon=ok", 8), str(served))
    finally:
        use_shell("")
        adb("shell", "pm", "revoke", PACKAGE, "android.permission.CAMERA")


def question_under_a_hold():
    """A site's question that comes up while a link is held isn't dismissed by the link's menu, in
    both Mobile shells: native Mobile opens none, and web Mobile's, once closed, leaves the
    question. A calm tap answers it."""
    adb("shell", "pm", "grant", PACKAGE, "android.permission.CAMERA")
    adb("shell", "cmd", "appops", "set", "--uid", PACKAGE, "CAMERA", "foreground")
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        try:
            lost, calm = [], []
            # Three times, as the question can come up after the menu on a slow phone.
            for n in range(3):
                launch()
                go(BASE + "/asks-held?%d-%s" % (n, shell))
                page = middle(page_part())
                served.clear()
                long_press(page)
                held = asked("/said?menu", 5)
                time.sleep(1.5)
                if shell == "mwshell" and named("shell", "Allow this time") is None:
                    key(4)
                    time.sleep(1)
                up = named("shell", "Allow this time")
                shot("55-question-under-a-hold-%s-%d" % (shell, n))
                if not held or up is None or any(p.startswith("/said?held=") for p in served):
                    lost.append((n, served[:]))
                    continue
                answer(up)
                if not asked("/said?held=ok", 8):
                    calm.append((n, served[:]))
            check(shell + ": a question that comes up as a link is held is still there, 3 of 3", not lost, lost)
            check(shell + ": and a calm tap answers it", not calm and len(lost) < 3, calm)
        finally:
            use_shell("")
    adb("shell", "pm", "revoke", PACKAGE, "android.permission.CAMERA")


def native_site_questions():
    """What a site can ask a person for, in the native Mobile shell, which drew none of it once
    and left the page waiting (docs/fragility.md, "The native layout never asked"): the camera,
    the microphone, both, and notifications. Each is asked for on a sheet with the web Mobile
    shell's words and choices, Block first and the primary last. Block tells the page no, and so do
    the back key, a swipe down and a tap outside, which keep nothing, so the site may ask again. A
    tab's question shows with its own tab only. Allowing it goes on to Android's own question:
    allowed there too, the page gets it; refused there, the sheet says so, and Not now tells the
    page no. Open settings leaves the sheet waiting, and turned on there, the page gets it. The
    location is page_location's."""
    media = {"video": ("camera", ["CAMERA"]), "audio": ("microphone", ["RECORD_AUDIO"]), "videoaudio": ("camera and microphone", ["CAMERA", "RECORD_AUDIO"])}
    allow_ids = ["com.android.permissioncontroller:id/permission_allow_foreground_only_button", "com.android.permissioncontroller:id/permission_allow_button"]
    asks_alerts = int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0) >= 33
    origin = "http://" + BASE
    turn = [0]

    def fresh():
        """The app stopped, the site never answered, and Android never asked."""
        adb("shell", "am", "force-stop", PACKAGE)
        for leave in ("CAMERA", "RECORD_AUDIO"):
            adb("shell", "pm", "revoke", PACKAGE, "android.permission." + leave)
            adb("shell", "pm", "clear-permission-flags", PACKAGE, "android.permission." + leave, "user-set", "user-fixed")
        forget_notifications()
        kept = profile_json("sites.json")
        if kept.pop(origin, None) is not None:
            profile_file("sites.json", kept)

    def ask(what):
        """The page opened and pressed; gives how it said it ended, once it has."""
        turn[0] += 1
        tag = "%s-%d" % (what, turn[0])
        launch()
        go(BASE + "/asks?" + tag)
        asked("/asks?" + tag)
        tap(middle(page_part()))
        said = "/said?asks=" + tag + "-"
        return lambda timeout=15: until(lambda: next((s[len(said):] for s in served if s.startswith(said)), None), timeout)

    def question(words):
        return until(lambda: find("shell", text=lambda t: words in (t or "")), 15)

    def gone(words):
        return until(lambda: find("shell", text=lambda t: words in (t or "")) is None, 10) is True

    def buttons(names):
        """Whether the sheet's buttons are these, from the top down."""
        nodes = [named("shell", n) for n in names]
        tops = [box(n)[1] for n in nodes if n is not None]
        return len(tops) == len(names) and tops == sorted(tops)

    def allow_android(count):
        """Android's own question allowed, one for each of count; gives how many came."""
        for i in range(count):
            yes = until(lambda: next((n for n in (system_node(**{"resource-id": x}) for x in allow_ids) if n is not None), None), 15)
            if yes is None:
                return i
            tap(middle(yes))
            time.sleep(1)
        return count

    def closed_other_ways(words):
        """A swipe down on the sheet and a tap outside it are no answer, as the back key is: the
        page hears no, nothing is kept, and the same page may ask again."""
        dp = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160
        fresh()
        ask("video")
        no = lambda: sum(s.endswith("-NotAllowedError") for s in served)
        for way in ("a swipe down", "a tap outside"):
            before, sheet = no(), question(words)
            if sheet is None:
                check("native: %s closes the question" % way, False, "no question came: " + shown_words("shell")[:300])
                return
            time.sleep(1)
            left, top, right, bottom = box(question(words))
            across = (left + right) // 2
            if way == "a swipe down":
                adb("shell", "input", "swipe", str(across), str(int(top - 14 * dp)), str(across), str(int(top + 260 * dp)), "250")
            else:
                tap((across, int(top - 250 * dp)))
            check("native: %s tells the page no, and keeps nothing for the site" % way,
                  until(lambda: no() == before + 1) is not None and gone(words) and origin not in profile_json("sites.json"), str(served[-5:]))
            tap(middle(page_part()))
            check("native: and after %s the site asks again" % way, question(words) is not None, shown_words("shell")[:300])
        key(4)

    def two_tabs():
        """A tab left behind asks for the camera while the tab shown asks for the microphone: only
        the shown tab's question is on the screen, and the other's comes with its tab."""
        camera, microphone = "wants to use your camera", "wants to use your microphone"
        there = lambda words: find("shell", text=lambda t: words in (t or "")) is not None
        fresh()
        launch()
        go(BASE + "/asks?video-behind-hidden")
        asked("/asks?video-behind-hidden")
        menu("New Tab")
        go(BASE + "/asks?audio-front")
        asked("/asks?audio-front")
        tap(middle(page_part()))
        question(microphone)
        behind = asked("/asking?video-behind-hidden", 30)
        time.sleep(3)
        check("native: a tab left behind asks, and the shown tab's question stays", bool(behind) and there(microphone) and not there(camera), shown_words("shell")[:300])
        answer(see_named("shell", "Block"))
        check("native: answered, the other tab's isn't shown over this one", gone(microphone) and until(lambda: there(camera), 4) is None and
              not any(s.startswith("/said?asks=video-behind") for s in served), str(served[-5:]))
        press("Tabs")
        tap(middle(see_named("shell", "Asks video")))
        check("native: it comes with its own tab", question(camera) is not None, shown_words("shell")[:300])
        key(4)
        check("native: whose page gets its answer", asked("/said?asks=video-behind-hidden-NotAllowedError"), str(served[-5:]))

    use_shell("mkshell")
    try:
        for what, (name, leaves) in media.items():
            words = "wants to use your " + name
            fresh()
            said = ask(what)
            shown = question(words)
            check("native: a page asking for the %s brings the site's question" % name, shown is not None, shown_words("shell")[:300])
            shot("native-ask-" + what)
            if shown is None:
                continue
            check("native: its answers are Block, Always allow and Allow this time, in that order", buttons(["Block", "Always allow", "Allow this time"]), shown_words("shell")[:300])
            answer(see_named("shell", "Block"))
            check("native: Block tells the page no, and the sheet goes", said() == "NotAllowedError" and gone(words), str(served[-5:]))

            # In dark: an open sheet keeps the colours it was made with.
            fresh()
            adb("shell", "cmd", "uimode", "night", "yes")
            said = ask(what)
            if question(words) is not None:
                shot("native-ask-dark-" + what)
                key(4)
            check("native: the back key tells the page no too", said() == "NotAllowedError" and gone(words), str(served[-5:]))
            adb("shell", "cmd", "uimode", "night", "no")
            check("native: and nothing is kept for the site", origin not in profile_json("sites.json"), str(profile_json("sites.json")))
            if what == "video":
                closed_other_ways(words)

            fresh()
            said = ask(what)
            question(words)
            answer(see_named("shell", "Allow this time"))
            came = allow_android(len(leaves))
            check("native: allowed this time, Android asks for the app's own %s" % name, came == len(leaves), "%d of %d; %s" % (came, len(leaves), in_front_now()))
            check("native: and allowed there too, the page gets the %s" % name, said(20) == "ok", str(served[-5:]))

            fresh()
            said = ask(what)
            question(words)
            answer(see_named("shell", "Always allow"))
            refused = "Android hasn't let Project B use your " + name
            for _ in leaves:
                refuse_android_question(lambda: find("shell", text=refused))
                time.sleep(1)
            check("native: Android refusing it, the sheet says so, with Not now and Open settings",
                  question(refused) is not None and buttons(["Not now", "Open settings"]), shown_words("shell")[:300])
            shot("native-refused-" + what)
            if what == "video":
                answer(see_named("shell", "Open settings"))
                check("native: Open settings opens Android's", until(lambda: "settings" in in_front_now(), 10) is not None, in_front_now())
                key(4)
                check("native: back from there with nothing turned on, the sheet still waits", question(refused) is not None and said(1) is None, shown_words("shell")[:300])
                answer(see_named("shell", "Open settings"))
                until(lambda: "settings" in in_front_now(), 10)
                # What its Allow sets. pm's grant alone leaves Android 10 refusing the camera to an
                # app it calls allowed, as its app op stays at ignore after a Deny.
                adb("shell", "pm", "grant", PACKAGE, "android.permission.CAMERA")
                adb("shell", "cmd", "appops", "set", "--uid", PACKAGE, "CAMERA", "foreground")
                key(4)
                check("native: and turned on there, the page gets the camera and the sheet goes", said(20) == "ok" and gone(refused), str(served[-5:]))
            else:
                answer(see_named("shell", "Not now"))
                check("native: and Not now tells the page no", said() == "NotAllowedError" and gone(refused), str(served[-5:]))

        words = "wants to show notifications"
        fresh()
        said = ask("alerts")
        shown = question(words)
        check("native: a page asking for notifications brings the site's question, with Block and Allow",
              shown is not None and buttons(["Block", "Allow"]) and named("shell", "Allow this time") is None, shown_words("shell")[:300])
        shot("native-ask-alerts")
        if shown is not None:
            answer(see_named("shell", "Block"))
            check("native: Block tells the page no", said() == "denied" and gone(words), str(served[-5:]))
            fresh()
            said = ask("alerts")
            question(words)
            answer(see_named("shell", "Allow"))
            if asks_alerts:
                check("native: allowed there, Android asks for the app's own notifications", allow_android(1) == 1, in_front_now())
            check("native: and allowed there too, the page may show them", said(20) == "granted", str(served[-5:]))
        if shown is not None and asks_alerts:
            fresh()
            said = ask("alerts")
            question(words)
            answer(see_named("shell", "Allow"))
            refused = "Android hasn't let Project B show notifications"
            refuse_android_question(lambda: find("shell", text=refused))
            check("native: Android refusing them, the sheet says so, with Not now and Open settings",
                  question(refused) is not None and buttons(["Not now", "Open settings"]), shown_words("shell")[:300])
            shot("native-refused-alerts")
            answer(see_named("shell", "Not now"))
            check("native: and Not now tells the page no", said() == "denied" and gone(refused), str(served[-5:]))

        two_tabs()
    except TimeoutError:
        stopped_here("native_site_questions")
        raise
    finally:
        adb("shell", "cmd", "uimode", "night", "no")
        fresh()
        use_shell("")


def page_location():
    """A page asks where the person is (docs/location.md), in both Mobile shells, with a made-up
    position given to the emulator. The site's question has the camera's three answers; Block
    tells the page no. Allowed, Android asks for the app's own location: the page then gets the
    position, precise or, from Android 12, approximate as the person picks there. Refused there, the
    sheet says so. With Location off for the whole phone the sheet says that, Open settings opens
    Android's page of it, and turned on there the page gets the position. Left and come back to
    while a question waits, the app asks nothing twice, and the page has one answer."""
    leaves = ["android.permission.ACCESS_FINE_LOCATION", "android.permission.ACCESS_COARSE_LOCATION"]
    allow = "com.android.permissioncontroller:id/permission_allow_foreground_only_button"
    words = "wants to use your location"
    # The emulator's own place, and another in each shell for a plain request, so that none can pass
    # on an older position.
    lat, lon = 40.4168, -3.7038
    others = {"web": (48.2082, 16.3738), "native": (59.9139, 10.7522)}
    new = int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0) >= 31
    turn = [0]
    was_on = adb("shell", "settings", "get", "secure", "location_mode").strip() != "0"

    def phone_location(on):
        """Location on or off for the whole phone, as its settings have it."""
        adb("shell", "settings", "put", "secure", "location_mode", "3" if on else "0")
        until(lambda: adb("shell", "settings", "get", "secure", "location_mode").strip() == ("3" if on else "0"), 5)

    def fresh():
        """The app stopped, the site never answered, Android never asked, Location on."""
        forget_answers()
        for leave in leaves:
            adb("shell", "pm", "revoke", PACKAGE, leave)
            adb("shell", "pm", "clear-permission-flags", PACKAGE, leave, "user-set", "user-fixed")
        phone_location(True)

    def android_place(on):
        """Android's own made-up position, for what the emulator's GPS can't give: a plain request
        waits for Wi-Fi's, which an emulator hasn't. Android makes it approximate for an app with
        that alone, as it does a real one. Android 10 has no such command. Where adb is root,
        Android 14 refuses it until root has the app op, which goes back at the end."""
        root = adb("shell", "id", "-u").strip() == "0"
        if on:
            if root:
                adb("shell", "cmd appops set 0 android:mock_location allow")
            made_up("add-test-provider fused")
            made_up("set-test-provider-enabled fused true")
        else:
            adb("shell", "cmd location providers remove-test-provider fused")
            if root:
                adb("shell", "cmd appops set 0 android:mock_location default")
                left = adb("shell", "cmd appops get 0 android:mock_location")
                check("root's app op for a made-up position is taken back", "allow" not in left, left.strip()[:200])

    def made_up(words):
        """One of Android's commands for its made-up position. Refused, the part ends: a plain
        request would wait for nothing, or get an older position and pass."""
        said = adb("shell", "cmd location providers %s 2>&1" % words)
        if "Exception" in said:
            raise RuntimeError("Android refused %s: %s" % (words.split()[0], next(l for l in said.splitlines() if "Exception:" in l)))

    def ask(plain=False):
        """The page opened and pressed; gives what it says it heard, once it has. The made-up
        position is given again as it waits: it is passed on only while someone listens."""
        turn[0] += 1
        launch()
        at = "/where?%d%s" % (turn[0], "plain" if plain else "")
        go(BASE + at)
        asked(at)
        tap(middle(page_part()))
        said = "/said?where=%s=" % at.split("?")[1]

        def heard(timeout=15):
            def look():
                if plain:
                    made_up("set-test-provider-location fused --location %s,%s --accuracy 5" % others[name])
                else:
                    adb("emu", "geo", "fix", str(lon), str(lat))
                return next((s[len(said):] for s in served if s.startswith(said)), None)
            return until(look, timeout)
        return heard

    def there(text):
        return until(lambda: find("shell", text=lambda t: text in (t or "")), 15) is not None

    def keep(what):
        """What tells why a page heard neither a position nor an error: the screen, whether the
        question is still up on it, and Android's own record of who asked and what each was given."""
        shot("location-none-" + what)
        with open("%s/location-none-%s.txt" % (OUT, what), "w") as f:
            f.write("%s\n\n%s\n\n%s" % (shown_words("shell"), adb("shell", "dumpsys", "location"), adb("logcat", "-d", "-v", "time", "-t", "3000")))

    def answers():
        """How many answers the page of the last ask has had."""
        return sum(s.startswith("/said?where=%d=" % turn[0]) for s in served)

    def leave_and_return():
        adb("shell", "input", "keyevent", "KEYCODE_HOME")
        until(lambda: "BrowserActivity" not in in_front_now(), 10)
        time.sleep(3)
        adb("shell", "am", "start", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER", "-n", PACKAGE + "/" + ACTIVITY)
        until(lambda: "BrowserActivity" in in_front_now(), 15)
        time.sleep(3)

    def close_to(heard, degrees, place=(lat, lon)):
        """Whether the page heard a position this near the made-up one; what it heard is its detail."""
        parts = (heard or "").split("_")
        return len(parts) == 4 and parts[0] == "at" and abs(float(parts[1]) - place[0]) < degrees and abs(float(parts[2]) - place[1]) < degrees

    def in_dark(picture, text):
        """A picture of the sheet that says text, asked for again in dark: an open one keeps its colours."""
        adb("shell", "cmd", "uimode", "night", "yes")
        ask()
        there(text)
        time.sleep(1)
        shot(picture)
        key(4)
        adb("shell", "cmd", "uimode", "night", "no")

    def allow_app():
        """The app allowed both, as Android's question does it: pm's grant alone leaves Android 10
        refusing an app it calls allowed, as its app op stays at ignore after a Deny."""
        for leave in leaves:
            adb("shell", "pm", "grant", PACKAGE, leave)
            adb("shell", "cmd", "appops", "set", "--uid", PACKAGE, leave.split("ACCESS_")[1], "foreground")

    def pick(accuracy):
        """Precise ("fine") or Approximate ("coarse") in Android's question, from Android 12: it
        opens on the one picked last, even once the app has been refused it."""
        at = system_node(**{"resource-id": "com.android.permissioncontroller:id/permission_location_accuracy_radio_" + accuracy})
        if at is not None:
            tap(middle(at))
            time.sleep(1)

    def android_question():
        return until(lambda: system_node(**{"resource-id": allow}), 15)

    try:
        for shell, name in (("", "web"), ("mkshell", "native")):
            use_shell(shell)
            fresh()
            heard = ask()
            check(name + ": a page asking for the location brings the site's question, with Block, Always allow and Allow this time",
                  there(words) and all(named("shell", b) is not None for b in ("Block", "Always allow", "Allow this time")), shown_words("shell")[:300])
            shot("location-ask-" + name)
            answer(see_named("shell", "Block"))
            check(name + ": Block tells the page no", heard() == "refused1", str(served[-5:]))

            fresh()
            in_dark("location-ask-dark-" + name, words)
            fresh()
            heard = ask()
            there(words)
            answer(see_named("shell", "Allow this time"))
            yes = android_question()
            check(name + ": allowed, Android asks for the app's own location", yes is not None, in_front_now())
            shot("location-android-" + name)
            pick("fine")
            if yes is not None:
                tap(middle(yes))
            got = heard(45)
            check(name + ": and allowed there too, the page gets the position", close_to(got, 0.001), got)

            if new:
                fresh()
                android_place(True)
                heard = ask(plain=True)
                there(words)
                answer(see_named("shell", "Allow this time"))
                android_question()
                pick("coarse")
                yes = android_question()
                if yes is not None:
                    tap(middle(yes))
                got = heard(45)
                held = [leave for leave in leaves if "%s: granted=true" % leave in adb("shell", "dumpsys", "package", PACKAGE)]
                check(name + ": Approximate picked in Android's question, the app has that alone", held == leaves[1:], str(held))
                check(name + ": with no sheet that says Android refused it", find("shell", text=lambda t: "hasn't let" in (t or "")) is None, shown_words("shell")[:300])
                check(name + ": and the page gets the approximate position, sure of no less than a kilometre",
                      close_to(got, 0.05, others[name]) and float(got.split("_")[3]) >= 1000, got)
                # Precise too, by a plain request: what most sites make.
                allow_app()
                heard = ask(plain=True)
                there(words)
                answer(see_named("shell", "Allow this time"))
                got = heard(30)
                if got is None:
                    keep("plain-" + name)
                check(name + ": a plain request, with precise allowed, gets the precise position", close_to(got, 0.001, others[name]), got)
                android_place(False)

            refused = "Android hasn't let Project B use your location"
            fresh()
            heard = ask()
            there(words)
            answer(see_named("shell", "Always allow"))
            refuse_android_question(lambda: find("shell", text=refused))
            there(refused)
            answer(see_named("shell", "Open settings"))
            until(lambda: "settings" in in_front_now().lower(), 15)
            allow_app()
            key(4)
            got = heard(45)
            check(name + ": the app allowed in Android's settings, the page gets the position and the sheet goes",
                  close_to(got, 0.001) and until(lambda: find("shell", text=refused) is None, 10) is not None, got)
            check(name + ": and one answer", answers() == 1, str(served[-5:]))

            fresh()
            heard = ask()
            there(words)
            leave_and_return()
            leave_and_return()
            check(name + ": the app left twice while the site's question waits, it still waits", there(words) and heard(1) is None, shown_words("shell")[:300])
            key(4)
            time.sleep(3)
            check(name + ": and sent away, it doesn't come again", find("shell", text=lambda t: words in (t or "")) is None, shown_words("shell")[:300])
            check(name + ": the page told no, once", answers() == 1 and heard(1) == "refused1", str(served[-5:]))

            fresh()
            heard = ask()
            there(words)
            answer(see_named("shell", "Always allow"))
            refuse_android_question(lambda: find("shell", text=refused))
            check(name + ": Android refusing it, the sheet says so, with Not now and Open settings",
                  there(refused) and there("on in Project B's app settings.") and named("shell", "Open settings") is not None, shown_words("shell")[:300])
            shot("location-refused-" + name)
            answer(see_named("shell", "Open settings"))
            check(name + ": Open settings opens Android's page of our app",
                  until(lambda: "settings" in in_front_now().lower() and system_node(text="Project B") is not None, 15) is not None, in_front_now())
            shot("location-app-settings-" + name)
            key(4)
            check(name + ": back with nothing turned on, the sheet still waits", there(refused) and heard(1) is None, shown_words("shell")[:300])
            check(name + ": and Android doesn't ask again", system_node(**{"resource-id": allow}) is None, in_front_now())
            answer(see_named("shell", "Not now"))
            check(name + ": and Not now tells the page no", heard() == "refused1", str(served[-5:]))
            time.sleep(2)
            check(name + ": once, with nothing left to ask", answers() == 1 and find("shell", text=refused) is None, str(served[-5:]))

            # The site stays allowed, and the app too, but the phone's Location is off.
            allow_app()
            phone_location(False)
            off = "Location is off on this phone"
            in_dark("location-off-dark-" + name, off)
            heard = ask()
            check(name + ": Location off for the phone, the sheet says that, and where to turn it on",
                  there(off) and there("Turn it on in Android's settings."), shown_words("shell")[:300])
            shot("location-off-" + name)
            answer(see_named("shell", "Open settings"))
            check(name + ": Open settings opens Android's page of Location",
                  until(lambda: "settings" in in_front_now().lower() and system_node(text=lambda t: "location" in (t or "").lower()) is not None, 15) is not None, in_front_now())
            shot("location-settings-" + name)
            phone_location(True)
            key(4)
            got = heard(45)
            check(name + ": and turned on there, the page gets the position and the sheet goes",
                  close_to(got, 0.001) and until(lambda: find("shell", text=off) is None, 10) is not None, got)
    except TimeoutError:
        stopped_here("page_location")
        raise
    finally:
        adb("shell", "cmd", "uimode", "night", "no")
        if new:
            android_place(False)
        fresh()
        phone_location(was_on)
        use_shell("")


def settings_back():
    """The back key inside Settings goes back to where it was, not out of Settings
    (docs/fragility.md, "The back key out of Settings"): from the Sites list to Privacy and
    sites, the section it was opened from, then to the list of sections, and only from there out.
    The list has nothing of importing from another browser."""
    launch()
    menu("Settings")
    see("settings", text=SETTINGS_LIST)
    # Import is in Profile, the first section, above Appearance: a phone can't read another
    # app's data, so with no profile named it has neither.
    check("a phone's Settings has no Profile section, so no Import from another browser",
          find("settings", text=starts("Profile")) is None and find("settings", text=starts("Import")) is None)
    shot("settings-no-import")
    # Privacy and sites has Sites, which opens as a list of its own. A row that opens a list is named by
    # its label.
    settings_section("Privacy and sites", lambda t: t == "Clear browsing data…" or t == "Block ads")
    tap(middle(see_named("settings", "Sites")))
    check("Sites opens as a list of its own", until(lambda: find("settings", label=lambda l: (l or "").startswith("Back to"))) is not None)
    key(4)
    check("the back key goes back to the section it was opened from, still in Settings",
          until(lambda: "settings" in screen_parts() and find("settings", label="Back to Privacy and sites") is None and named("settings", "Sites") is not None) is not None)
    key(4)
    check("then to the list of sections", until(lambda: "settings" in screen_parts() and named("settings", "Sites") is None and find("settings", text=SETTINGS_LIST) is not None) is not None)
    key(4)
    check("and only then out of Settings", until(lambda: "settings" not in screen_parts()) is not None)


def licences():
    """About's Open source licences (docs/licences.md): opened, scrolled to its end, and its
    last part's licence read. The last parts are Chromium's, which its build puts in the app."""
    launch()
    menu("Settings")
    settings_section("About Project B", "Updates from")
    # Its row is the last of About, under the release's notes. A row that opens a list is named
    # by its label.
    left, top, right, bottom = box(see("settings"))
    across, high = (left + right) // 2, bottom - top
    row = lambda: (lambda n: n if n is not None and top <= middle(n)[1] <= bottom - 40 else None)(named("settings", "Open source licences"))
    for _ in range(10):
        if row() is not None:
            break
        adb("shell", "input", "swipe", str(across), str(top + high * 3 // 4), str(across), str(top + high // 4), "300")
        time.sleep(1)
    tap(middle(row()))
    check("About opens Open source licences", until(lambda: find("settings", text=starts("Project B is open source under the MIT licence"))) is not None)
    shot("licences")
    # The filter, and the link while it has left no part: it empties the filter, then goes.
    tap(middle(see("settings", kind="android.widget.EditText")))
    time.sleep(1)
    type_text("zzzz")
    check("the filter finds none of a name no part has", until(lambda: find("settings", text="No parts match")) is not None)
    shot("licences-none")
    tap(middle(see("settings", text="Go to Chromium's parts")))
    check("its link empties the filter and goes down to Chromium's parts, which the build made", until(lambda: find("settings", text="Chromium's source code")) is not None)
    # To the end: flings, until one changes nothing on the screen under its status bar. Android's
    # tree has the rows that are off the screen too, so it can't say where the page is.
    def page():
        raw = adb_run(["exec-out", "screencap"], timeout=60, capture_output=True).stdout
        width = int.from_bytes(raw[0:4], "little")
        return raw[16 + top * width * 4:16 + bottom * width * 4]
    fling = lambda: adb("shell", "input", "swipe", str(across), str(top + high * 4 // 5), str(across), str(top + high // 5), "80")
    flings, ended, began = 0, False, time.time()
    while flings < 150 and not ended:
        before = page()
        for _ in range(3):
            fling()
        flings += 3
        if flings == 3:
            shot("licences-moving")
        time.sleep(1.5)
        ended = page() == before
    shot("licences-end")
    rows = lambda: [n for n in screen_parts()["settings"].iter("node") if n.get("class") == "android.widget.Button"]
    last = rows()[-1]
    across_last, down = middle(last)
    print("     its last %s, after %d flings, %.0f s" % (last.get("text"), flings, time.time() - began), flush=True)
    check("the list scrolls to its end, its last row on the screen", ended and top < down < bottom, (ended, box(last)))
    texts = lambda: {n.get("text") for n in screen_parts().get("settings", ET.Element("none")).iter("node") if len(n.get("text") or "") > 200}
    had = texts()
    tap((across_last, down))
    check("and opens its licence", until(lambda: texts() - had) is not None, last.get("text"))
    fling()
    time.sleep(1.5)
    shot("licences-open")
    close_settings()


def half_typed(what, field, none, part="settings"):
    """Types a word nothing has into the field and checks that the page looks for it while the
    keyboard still holds the word, underlined, with no space or Enter to end it. none tests the
    text that says nothing matched."""
    tap(middle(field))
    time.sleep(1)
    type_text("zzzz")
    check("%s looks for a word the keyboard hasn't ended" % what, until(lambda: find(part, text=none), 8) is not None)
    shot("half-typed-" + what.lower().replace(" ", "-"))
    key(62)
    check("and once a space ends it", until(lambda: find(part, text=none), 8) is not None)


def searches_as_typed():
    """The searches of our pages on a phone, whose keyboard holds the word being typed until it
    ends (docs/settings.md, "Search"): each finds as the letters come. Settings', two of its
    filters, and Bookmarks', History's and Downloads'. Passwords' is in passwords_on_the_phone, as it needs
    a login, and Keyboard isn't on a phone."""
    profile_file("bookmarks.json", {"version": 2, "last": "", "entries": [
        {"id": "b1", "parent": "", "kind": "bookmark", "title": "Page A", "url": "http://" + BASE + "/a", "added": 1, "modified": 1, "place": "a"}]})
    kept = profile_json("sites.json")
    profile_file("sites.json", {**kept, **{"https://s%d.example" % i: {"camera": "allow"} for i in range(9)}})
    field = lambda: see("settings", kind=FIELD)
    # Started again for each, as the keyboard covers the toolbar with Close Settings.
    opened = lambda: (launch(), menu("Settings"))
    try:
        opened()
        see("settings", text=SETTINGS_LIST)
        half_typed("Settings search", field(), starts("No settings match"))
        opened()
        settings_section("Privacy and sites", lambda t: t == "Clear browsing data…" or t == "Block ads")
        tap(middle(see_named("settings", "Sites")))
        half_typed("Sites filter", field(), "No site matches")
        opened()
        settings_section("Web features", starts("What sites can do in Project B"))
        half_typed("Web features filter", field(), "No features match")
        launch()
        menu("Bookmarks")
        see("page", text=starts("Page A"))
        half_typed("Bookmarks search", see("page", kind=FIELD), "No bookmarks match.", "page")
        # A page to be in History, and a video whose pieces are gone, a row that leaves no file.
        launch()
        go(BASE + "/a")
        asked("/a")
        menu("History")
        half_typed("History search", see("page", kind=FIELD), "No pages in your history match.", "page")
        launch()
        go(BASE + "/gone/ts/index.m3u8")
        until(lambda: notification_of("pb-gone.mp4"), 20)
        menu("Downloads")
        see("page", text=lambda t: "pb-gone" in (t or ""))
        tap(middle(see_named("page", "Search")))
        half_typed("Downloads search", see("page", kind=FIELD), "Nothing found", "page")
    finally:
        profile_file("sites.json", kept)


def home_screen_sites():
    """A site added to the Home screen (docs/web-apps.md, "On Android, in the one window"), by
    the launcher's own icon and real touches: its page alone on screen, Back, its links, another
    site's slim bar, Project B's icon, a start from closed, and removing it."""
    start = "am start -a android.intent.action.MAIN -c android.intent.category.LAUNCHER -n %s/%s" % (PACKAGE, ACTIVITY)
    bars = lambda: find("shell", label="Menu") is not None
    on_page = lambda words: until(lambda: find("page", text=lambda t: words in (t or "")), 20) is not None
    link = lambda words: tap(middle(see("page", text=words)))

    def android_add():
        """The button in Android's own question. Android 10 says "Add to Home screen" in its title,
        so its button's words come first; Android 17's is no Button, but words in a box."""
        for words in ("add automatically", "add to home screen", "add"):
            found = system_node(text=lambda t: t.lower() == words)
            if found is not None:
                return found
        return None

    def icon():
        """The site's icon on the Home screen, whichever of its screens the launcher put it on."""
        key(3)
        for _ in range(4):
            found = until(lambda: system_node(text="Recipes"), 5)
            if found is not None:
                return found
            width, height = map(int, re.findall(r"(\d+)x(\d+)", adb("shell", "wm", "size"))[-1])
            adb("shell", "input", "swipe", str(width * 8 // 10), str(height // 3), str(width // 10), str(height // 3), "200")
            time.sleep(1)
        return None

    launch()
    go(BASE + "/recipes")
    check("the app asks for the site's manifest", asked("/recipes.json"))
    menu("Add to Home screen…")
    add = see("shell", text="Add")
    shot("62-home-add")
    tap(middle(add))
    asks = still(android_add)
    check("Android asks before it adds the icon", asks is not None)
    shot("63-home-android-asks")
    if asks is not None:
        tap(middle(asks))
    check("the site's page stays, with no bar of ours", on_page("soup") and not bars())
    shot("64-home-app")

    link("soup")
    check("a link within it goes on there", on_page("the soup page") and not bars())
    key(4)
    check("Back goes back in it", on_page("blog") and not bars())
    link("sign in")
    close = until(lambda: find("shell", label="Back to Recipes"), 20)
    check("another site has the slim bar, its host in it", close is not None and find("shell", text=lambda t: "127.0.0.1" in (t or "")) is not None)
    shot("65-home-away")
    if close is not None:
        tap(middle(close))
    check("its close goes back to the site", on_page("blog") and until(lambda: find("shell", label="Back to Recipes") is None) is not None)
    link("blog")
    check("a link to a new tab opens it in the browser", asked("/b") and until(bars, 20) is not None)
    shot("66-home-link")
    key(4)
    check("and Back there shows the site again", on_page("blog") and not bars())

    place = icon()
    check("its icon is on the Home screen", place is not None)
    shot("67-home-screen")
    if place is None:
        return
    adb("shell", start)
    check("Project B's own icon shows the browser", until(bars, 20) is not None)
    tap(middle(icon()))
    check("the site's shows it again, as it was", on_page("blog") and not bars())
    swipe_away()
    until(lambda: not adb("shell", "pidof", PACKAGE).strip(), 40)
    served.clear()
    tap(middle(icon()))
    check("with the app closed, the icon starts it on the site alone", asked("/recipes", 60) and on_page("blog") and not bars(), str(served[-5:]))
    for _ in range(2):
        key(4)
        if until(lambda: PACKAGE not in in_front_now(), 5):
            break
    check("Back with nothing to go back to leaves for the Home screen", PACKAGE not in in_front_now(), in_front_now())

    adb("shell", start)
    until(bars, 30)
    menu("Settings")
    see("settings")
    settings_section("Apps", "Recipes")
    shot("68-home-settings")
    tap(middle(still(lambda: named("settings", "Actions for Recipes"))))
    tap(middle(still(lambda: named("settings", "Remove…"))))
    said = until(lambda: find("settings", text=lambda t: "Home screen icon stays" in (t or "")), 10)
    check("Remove says the icon stays", said is not None)
    shot("69-home-remove")
    tap(middle(still(lambda: named("settings", "Remove"))))
    check("removed, Settings has none", until(lambda: find("settings", text=lambda t: "No apps yet" in (t or "")), 10) is not None)
    place = icon()
    if place is not None:
        tap(middle(place))
        time.sleep(3)
    shot("70-home-removed-icon")
    check("and its icon opens nothing of ours", PACKAGE not in in_front_now(), in_front_now())
    key(3)


def notifications_allowed():
    return "android.permission.POST_NOTIFICATIONS: granted=true" in adb("shell", "dumpsys", "package", PACKAGE)


def forget_notifications():
    """Notifications not allowed and never asked about: Android's question asks again, and
    the download bar's offer, shown once, comes again (downloads.json's notificationsOffered)."""
    adb("shell", "am", "force-stop", PACKAGE)
    adb("shell", "pm", "revoke", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    adb("shell", "pm", "clear-permission-flags", PACKAGE, "android.permission.POST_NOTIFICATIONS", "user-set", "user-fixed")
    kept = profile_json("downloads.json")
    if kept.pop("notificationsOffered", None) is not None:
        profile_file("downloads.json", kept)


def notification_buttons(name):
    """The download notification for the file name: Android's id for it and its buttons'
    words, as Android keeps them, or (None, [])."""
    text = adb("shell", "dumpsys", "notification", "--noredact")
    for record in text.split("NotificationRecord(")[1:]:
        if "pkg=" + PACKAGE in record and "android.title=String (%s)" % name in record:
            return re.search(r" id=(\d+)", record).group(1), re.findall(r'\[\d+\] "([^"]+)" -> PendingIntent', record)
    return None, []


def press_notification_button(id, command):
    """Sends what a download notification's button sends, PBDownloadCommand command (1
    cancel, 2 pause, 3 resume): the shade can't be read while the notification moves, as
    uiautomator waits for a stillness it never has, so its buttons can't be found to tap."""
    adb("shell", "am", "broadcast", "-a", "dev.projectb.browser.DOWNLOAD_COMMAND", "-p", PACKAGE,
        "--el", "id", id, "--ei", "command", str(command))


def notes_in_the_shade():
    """The app's notifications, each by its first line in Android's list of them."""
    out = adb("shell", "dumpsys", "notification", "--noredact")
    return [r.split("\n")[0] for r in out.split("NotificationRecord(")[1:] if "pkg=" + PACKAGE in r.split("\n")[0]]


def open_group(words):
    """Opens the group in the shade that shows words, with its arrow, as a person does, unless the
    shade shows it open: folded, a tap anywhere on it is the group's."""
    out = screen_xml()
    nodes = list(ET.fromstring(out[:out.rindex("</hierarchy>") + len("</hierarchy>")]).iter("node"))
    top = lambda n: box(n)[1]
    line = next(n for n in nodes if n.get("text") == words)
    above = [n for n in nodes if n.get("resource-id") == "android:id/expand_button" and top(n) <= top(line)]
    if above and "Expand" in (above[-1].get("content-desc") or ""):
        tap(middle(above[-1]))
        time.sleep(1)


def pull_shade():
    """Opens the shade, and while it isn't in front (its window is StatusBar on Android 10) closes it
    and asks again. Android 17's sticks when asked for about half a second after it began to
    close, as it does here after a tap and Back: 8 times in 60 with the app stopped, and 3 of
    those ignored a second ask until the shade was closed first. The part then found the
    download's name in the app's Downloads page and tapped that (emu-37, 2026-12-17)."""
    for asks in range(1, 5):
        adb("shell", "cmd", "statusbar", "expand-notifications")
        if until(lambda: re.search("NotificationShade|StatusBar", in_front_now()), 3):
            if asks > 1:
                print("note  the shade opened at ask %d" % asks, flush=True)
            return
        adb("shell", "cmd", "statusbar", "collapse")
        time.sleep(1.5)
    raise TimeoutError("the shade never opened: " + in_front_now())


def groups_in_the_shade():
    """Two notifications of a site, and two finished downloads', are a group of ours each. Android
    makes a bundle of its own of those without one, some seconds after the second: a tap on that
    reached no site and no download, and cleared them all (docs/fragility.md). With the app shut, a
    tap on the site's group opens the page of its newest and leaves the other, which a tap then
    opens, and none is left. A tap on the downloads' opens the Downloads page and leaves both;
    opened with its arrow, a tap on one opens its file, and one on the last leaves none."""
    bundled = lambda: [n for n in notes_in_the_shade() if "ranker_group" in n or "Aggregate_" in n]
    names = ["pb-%s-%d.zip" % (n, int(time.time())) for n in ("first", "second")]
    forget_notifications()
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    launch()
    try:
        go(BASE + "/two-alerts")
        asked("/two-alerts")
        tap(middle(page_part()))
        allow = until(lambda: find("shell", text="Allow"), 15)
        if allow is not None:
            answer(allow)
        check("a site shows two notifications", asked("/said?alerts=shown", 20), str(served[-5:]))
        swipe_away()
        check("swiped away, the app has ended", until(lambda: not adb("shell", "pidof", PACKAGE).strip(), 30) is not None)
        # Android 16 and later bundle 3 s after the second.
        time.sleep(5)
        check("Android has made no bundle of them", notes_in_the_shade() and not bundled(), str(bundled()))
        for note, left in (("Alert from the page", "An earlier alert"), ("An earlier alert", None)):
            served.clear()
            pull_shade()
            line = until(lambda: system_node(text=note), 10)
            shot("59-group-" + ("last" if left is None else "site"))
            if line is not None:
                tap(middle(line))
            check("a tap on %s opens its page" % ("the one left" if left is None else "the group"), asked("/said?opened-in=Main", 30), str(served[-5:]))
            check("and it has gone from the shade", until(lambda: notification_of(note) is None, 10) is not None)
            if left:
                check("and the other is still there", notification_of(left) is not None)
        check("and nothing of the app's is left there", until(lambda: not notes_in_the_shade(), 10) is not None, str(notes_in_the_shade()))

        for name in names:
            go(BASE + "/dl/" + name)
            check("%s is downloaded, and its notification says so" % name,
                  until(lambda: (notification_of(name) or "").startswith("Downloaded") or None, 20) is not None, str(notification_of(name)))
        time.sleep(5)
        check("Android has made no bundle of the downloads", notes_in_the_shade() and not bundled(), str(bundled()))
        pull_shade()
        line = until(lambda: system_node(text=names[1]), 10)
        shot("25b-two-downloads")
        if line is not None:
            tap(middle(line))
        row = until(lambda: find("page", text=lambda t: (t or "").startswith(names[0])), 15)
        check("a tap on the two opens the Downloads page", row is not None and find("shell", label="Close Downloads") is not None)
        check("and leaves both", all(notification_of(n) for n in names))
        pull_shade()
        if until(lambda: system_node(text=names[0]), 10) is not None:
            open_group(names[0])
            shot("25c-two-downloads-open")
            tap(middle(system_node(text=names[0])))
        opened = until(lambda: "Window{" in in_front_now() and "BrowserActivity" not in in_front_now() and "NotificationShade" not in in_front_now(), 10)
        check("opened with its arrow, a tap on one opens its file", opened is not None, in_front_now())
        check("and leaves the other's notification", notification_of(names[0]) is None and notification_of(names[1]) is not None)
        key(4)
        until(lambda: "BrowserActivity" in in_front_now(), 10)
        pull_shade()
        line = until(lambda: system_node(text=names[1]), 10)
        if line is not None:
            tap(middle(line))
        check("a tap on the last leaves nothing of the app's there", line is not None and until(lambda: not notes_in_the_shade(), 10) is not None, str(notes_in_the_shade()))
    finally:
        key(4)
        adb("shell", "cmd", "statusbar", "collapse")
        adb("shell", "am", "force-stop", PACKAGE)
        for name in names:
            delete_shared(name)
        forget_notifications()
        kept = profile_json("sites.json")
        if kept.pop("http://" + BASE, None) is not None:
            profile_file("sites.json", kept)


def download_notifications():
    """In both Mobile shells: while notifications aren't allowed, Android doesn't ask by
    itself as a download starts; the first download's bar offers them, once, "Show progress
    in notifications?" with Allow, which asks Android. Then a running download's notification
    says how much of how much and the time left, with Pause and Cancel; Pause pauses it, with
    Resume; Resume runs it again; and Cancel takes it and its notification away. Before
    Android 13 an app needs no leave to show notifications, so there is nothing to offer:
    the bar shows the download with no offer, and the notification shows all the same."""
    # Android 13 (API 33) brought POST_NOTIFICATIONS, the leave the offer asks for.
    asks = int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0) >= 33
    for shell in ("mwshell", "mkshell"):
        forget_notifications()
        use_shell(shell)
        launch()
        go(BASE + "/a")
        asked("/a")
        name = "pb-slow-%s-%d.bin" % (shell, int(time.time()))
        go(BASE + "/slow/" + name)
        if not asks:
            said = until(lambda: find("shell", text=lambda t: (t or "").startswith(name)), 10)
            check("%s: before Android 13 the first download's bar shows it with no offer, as notifications need no leave" % shell,
                  said is not None and find("shell", text="Show progress in notifications?") is None,
                  said.get("text") if said is not None else None)
            adb("shell", "am", "force-stop", PACKAGE)
            continue
        # The question, the words and Allow from one reading of the screen, and Allow at
        # once: each reading takes a second or two, and the offer lasts 8.
        def offered():
            shell_part = screen_parts().get("shell")
            nodes = list(shell_part.iter("node")) if shell_part is not None else []
            ask = next((n for n in nodes if n.get("text") == "Show progress in notifications?"), None)
            allow = next((n for n in nodes if "Allow" in (n.get("text"), n.get("content-desc"))), None)
            words = next((n for n in nodes if (n.get("text") or "").startswith("Downloading pb-slow")), None)
            return (words, allow, in_front_now()) if ask is not None else None
        offer = until(offered, 10)
        words, allow, front = offer if offer is not None else (None, None, "")
        check("%s: the first download's bar offers notifications" % shell, offer is not None and words is not None,
              words.get("text") if words is not None else None)
        if allow is None:
            check("%s: the offer has Allow" % shell, False)
            continue
        tap(middle(allow))
        check("%s: and Android doesn't ask by itself" % shell, "permissioncontroller" not in front.lower(), front)
        question = until(lambda: system_node(**{"resource-id": "com.android.permissioncontroller:id/permission_allow_button"}), 10)
        check("%s: Allow asks Android" % shell, question is not None, in_front_now())
        shot("33-download-asked-" + shell)
        if question is not None:
            tap(middle(question))
        check("%s: and once allowed, the app may show them" % shell, until(notifications_allowed, 10) is not None)
        # Cancelled from the app, so the next shell starts with nothing running.
        adb("shell", "am", "force-stop", PACKAGE)
        shot("34-download-allowed-" + shell)
    # Shown once, the offer never comes again, taken up or not.
    adb("shell", "pm", "revoke", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    launch()
    go(BASE + "/a")
    asked("/a")
    name = "pb-again-%d.bin" % int(time.time())
    go(BASE + "/slow/" + name)
    said = until(lambda: find("shell", text=lambda t: (t or "").startswith(name)), 10)
    check("once shown, the offer never comes again", said is not None and "notifications" not in said.get("text", ""),
          said.get("text") if said is not None else None)
    # The notification: sizes and time left, with Pause and Cancel.
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    launch()
    go(BASE + "/a")
    asked("/a")
    name = "pb-notify-%d.bin" % int(time.time())
    go(BASE + "/slow/" + name)
    running = until(lambda: re.search(r" of 60 MB$", notification_of(name) or ""), 15)
    check("a running download's notification says how much of how much", running is not None, str(notification_of(name)))
    # Folded, Android shows its bar in its text's place: its speed and time left are in the
    # line beside the app's name, which shows either way.
    pace = until(lambda: re.search(r"^\d+(\.\d)? KB/s · \d+ (sec|secs|min|mins) left$", notification_sub(name) or ""), 15)
    check("and beside the app's name, folded or not, its speed and time left", pace is not None, str(notification_sub(name)))
    id, buttons = notification_buttons(name)
    check("with Pause and Cancel", buttons == ["Pause", "Cancel"], str(buttons))
    adb("shell", "cmd", "statusbar", "expand-notifications")
    time.sleep(2)
    shot("35-download-notification")
    adb("shell", "cmd", "statusbar", "collapse")
    if id is not None:
        press_notification_button(id, 2)
        paused = until(lambda: (notification_of(name) or "").startswith("Paused · "), 10)
        check("Pause pauses it, and the notification says so", paused is not None, str(notification_of(name)))
        check("with Resume and Cancel", until(lambda: notification_buttons(name)[1] == ["Resume", "Cancel"], 5) is not None,
              str(notification_buttons(name)[1]))
        press_notification_button(id, 3)
        again = until(lambda: " of 60 MB" in (notification_of(name) or "") and not (notification_of(name) or "").startswith("Paused"), 10)
        check("Resume runs it again", again is not None, str(notification_of(name)))
        press_notification_button(id, 1)
        gone = until(lambda: notification_of(name) is None, 10)
        check("Cancel takes it and its notification away", gone is not None, str(notification_of(name)))
    use_shell("")


def start_as_it_is():
    """Starts the app as a person does, after its process has gone, leaving whatever notice
    it shows (launch dismisses the crash notice)."""
    until(lambda: not adb("shell", "pidof", PACKAGE).strip())
    adb("shell", "rm", "-f", "/data/data/%s/%s/session.json" % (PACKAGE, PROFILE))
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/" + ACTIVITY, "--ez", "skip-welcome", "true")
    see("shell", timeout=60, label="Menu")


PAGES["/permissions-page"] = """<title>Permissions</title><meta name=viewport content='width=device-width'>
<p style='font-size:24px'><span id=read>not read</span><br><span id=lock>no lock</span><br><span id=kept>not kept</span><br><span id=moved>no motion</span>
<script>const say=(id,t)=>document.getElementById(id).textContent=t;
const read=()=>navigator.clipboard.readText().then(t=>say('read','read '+(t||'nothing')),e=>say('read','refused '+e.name));
read();
navigator.wakeLock.request('screen').then(()=>say('lock','screen kept on'),e=>say('lock','lock '+e.name));
navigator.storage.persist().then(k=>say('kept',k?'data kept':'data not kept'));
addEventListener('devicemotion',e=>{const g=e.accelerationIncludingGravity;if(g&&g.x!==null)say('moved','moved '+Math.round(Math.abs(g.x)))});
document.onclick=async()=>{say('read','asking');await navigator.clipboard.writeText('own word');await read();
setTimeout(()=>navigator.clipboard.readText().then(t=>fetch('/clip?read-'+(t||'nothing')),e=>fetch('/clip?refused')),9000)};
let tapped=0;document.addEventListener('click',()=>tapped=Date.now(),true);
document.onvisibilitychange=()=>{if(document.hidden){const at=()=>Date.now()-tapped+'-';navigator.clipboard.readText().then(t=>fetch('/behind?'+at()+'read-'+(t||'nothing')),e=>fetch('/behind?'+at()+'refused'))}}</script>"""


PAGES["/share-page"] = """<title>Share</title><meta name=viewport content='width=device-width'>
<p id=said style='font-size:24px'>nothing shared</p><button id=link style='font-size:32px'>share a link</button><br><br><button id=file style='font-size:32px'>share a file</button>
<script>const say=t=>document.getElementById('said').textContent=t;
const share=d=>{say('sharing');navigator.share(d).then(()=>say('was shared'),e=>say('ended '+e.name))};
document.getElementById('link').onclick=()=>share({title:'A page',url:location.href});
document.getElementById('file').onclick=()=>share({files:[new File(['some words'],'words.txt',{type:'text/plain'})]})</script>"""


def page_share():
    """A page's Share button opens Android's share sheet, with a link and with a file, and
    leaving the sheet tells the page so. The app chosen there is Android's business."""
    launch()
    go(BASE + "/share-page")
    asked("/share-page")
    for what in ("link", "file"):
        tap(middle(see("page", text="share a " + what)))
        shared = until(lambda: "chooser" in in_front_now().lower() or "intentresolver" in in_front_now().lower(), 15)
        check("a page's Share opens Android's sheet with a " + what, shared is not None, in_front_now())
        time.sleep(2)
        shot("page-share-" + what)
        key(4)
        until(lambda: "BrowserActivity" in in_front_now(), 10)
        check("and left, the page hears nothing was shared: a " + what, until(lambda: find("page", text=lambda t: "ended AbortError" in (t or "")), 10) is not None, shown_words("page")[:200])


PAGES["/spell-page"] = """<title>Spelling</title><meta name=viewport content='width=device-width'>
<textarea id=t rows=2 autocorrect=off autocapitalize=off style='font-size:32px;width:95%'></textarea><p id=said style='font-size:24px'>empty</p>
<input id=shown type=password spellcheck=true style='font-size:32px;width:95%' onfocus="this.type='text'">
<script>for(const f of document.querySelectorAll('textarea,input'))f.oninput=()=>document.getElementById('said').textContent=f.id+' has '+f.value.trim()</script>"""


def page_spelling():
    """A misspelt word typed in a page is checked by the checker Android has set, and a tap on it
    offers that checker's words; the one tapped takes its place. The word is another each run:
    Google's keyboard learns one typed often, and its checker then takes it as right. The page
    turns autocorrect off, or the keyboard may put a word right before it's checked."""
    word = random.choice(("yesterday", "beautiful", "important", "different", "chocolate", "wonderful", "breakfast", "newspaper"))
    at = random.choice([i for i in range(2, len(word) - 2) if word[i] != word[i + 1]])
    typed = word[:at] + word[at + 1] + word[at] + word[at + 2:]
    launch()
    go(BASE + "/spell-page")
    asked("/spell-page")
    field = middle(see("page", kind=FIELD))
    tap(field)
    time.sleep(2)
    type_text(typed + " ")
    check("the page has the word as typed", until(lambda: find("page", text="t has " + typed), 10) is not None, shown_words("page")[:200])
    time.sleep(4)
    shot("page-spelling")
    left, top, right, bottom = box(see("page", kind=FIELD))
    tap((left + 60, top + 40))
    # Chromium's own list, a window over the page.
    listed = lambda: next((n for n in re.findall(r'<node [^>]*text="%s"[^>]*>' % word, screen_xml())), None)
    offered = until(listed, 15)
    shot("page-spelling-list")
    check("a tap on it offers the checker's word", offered is not None, shown_words("page")[:200])
    if offered is not None:
        left, top, right, bottom = map(int, re.findall(r"\d+", re.search(r'bounds="([^"]*)"', offered).group(1)))
        tap(((left + right) // 2, (top + bottom) // 2))
        check("and the word tapped takes its place", until(lambda: find("page", text="t has " + word), 10) is not None, shown_words("page")[:200])
    # A password never goes to the checker, not even one its page asks to check and shows as
    # plain text: the same word there has no list.
    secret = lambda: [n for n in screen_parts()["page"].iter("node") if n.get("class") == FIELD][-1]
    tap(middle(secret()))
    time.sleep(2)
    type_text(typed + " ")
    check("a shown password's field has the word as typed", until(lambda: find("page", text="shown has " + typed), 10) is not None, shown_words("page")[:200])
    time.sleep(4)
    left, top, right, bottom = box(secret())
    tap((left + 60, (top + bottom) // 2))
    time.sleep(3)
    shot("page-spelling-password")
    check("and a tap on it offers nothing", listed() is None and find("page", text="shown has " + typed) is not None)


def page_permissions():
    """What a page gets without asking, and the one thing it asks for (docs/daily-driver.md,
    "Permissions"): the screen kept on while it shows, its saved data kept, the phone's motion;
    and the clipboard, never as the page loads, only from a tap, with the question. Answered
    more than five seconds after the tap, it is still read: the engine's own rule wants a press
    that recent, which gave an empty paste. That longer wait is the question's alone: a later
    read with no tap gets nothing, nor does one from a tab that isn't in front, nor one the
    person blocked."""
    clear_data()
    launch()
    was = re.search(r"= *(\S+)", adb("emu", "sensor", "get", "acceleration"))
    says = lambda text, wait=15: until(lambda: find("page", text=lambda t: text in (t or "")), wait) is not None
    kept_on = lambda: any("KEEP_SCREEN_ON" in line for line in adb("shell", "dumpsys", "window", "windows").splitlines() if "fl=" in line or "mAttrs" in line or "KEEP_SCREEN_ON" in line)
    question = lambda: find("shell", text=lambda t: "see the text and images you copy" in (t or ""))
    try:
        before = kept_on()
        # Tilted so, the screen would turn with it.
        adb("shell", "settings", "put", "system", "accelerometer_rotation", "0")
        adb("emu", "sensor", "set", "acceleration", "7:0:7")
        go(BASE + "/permissions-page")
        asked("/permissions-page")
        check("a page that reads the clipboard as it loads is refused, with no question", says("refused NotAllowedError") and question() is None, shown_words("page")[:200])
        check("a page keeps the screen on, and Android says so", says("screen kept on") and not before and until(kept_on, 5) is not None, "before %s, now %s" % (before, kept_on()))
        check("a page's saved data is kept", says("data kept"), shown_words("page")[:200])
        check("a page is told how the phone moves", says("moved 7"), shown_words("page")[:200])
        tap(middle(find("page", text=lambda t: "refused" in (t or ""))))
        check("from a tap it asks to see what is copied", until(question, 10) is not None, shown_words("shell")[:200])
        shot("page-permissions-clipboard")
        time.sleep(7)
        tap(middle(see("shell", text="Allow this time")))
        check("allowed seven seconds later, it reads the word", says("read own word"), shown_words("page")[:200])
        check("nine seconds on, with no tap, the page allowed this time gets nothing", until(lambda: next((s for s in served if s.startswith("/clip?")), None), 20) in ("/clip?read-nothing", "/clip?refused"), str([s for s in served if "/clip" in s]))
        go(BASE + "/permissions-page?again")
        asked("/permissions-page?again")
        tap(middle(find("page", text=lambda t: "refused" in (t or "") or "read" in (t or ""))))
        check("allowed this time, a tap on the same site reads with no question", says("read own word") and question() is None, shown_words("page")[:200])
        # It reads once more the moment it is behind, and says how long after its last tap.
        served.clear()
        press("New tab")
        behind = until(lambda: next((s for s in served if s.startswith("/behind?")), None), 20)
        check("a tab behind another reads nothing", behind is not None and behind.endswith(("read-nothing", "refused")), str(behind))
        go(BASE + "/a")
        asked("/a")
        check("another page doesn't keep the screen on", until(lambda: not kept_on(), 10) is not None)
        # A tab of its own was never allowed this time: it asks again, and Block is a no.
        go(BASE + "/permissions-page?third")
        asked("/permissions-page?third")
        tap(middle(find("page", text=lambda t: "refused" in (t or ""))))
        check("Allow this time was the other tab's: this one asks", until(question, 10) is not None, shown_words("shell")[:200])
        tap(middle(see("shell", text="Block")))
        check("blocked, it reads nothing", says("refused NotAllowedError"), shown_words("page")[:200])
    finally:
        if was:
            adb("emu", "sensor", "set", "acceleration", was.group(1))
        adb("shell", "settings", "put", "system", "accelerometer_rotation", "1")
        # Block, its last answer, is kept for the site, and the paste check asks there again.
        adb("shell", "am", "force-stop", PACKAGE)
        clear_data()


def on_screen(name):
    """The first node on screen, whichever part it is in, with name for its label or its text."""
    out = screen_xml()
    if "</hierarchy>" not in out:
        return None
    root = ET.fromstring(out[:out.rindex("</hierarchy>") + len("</hierarchy>")])
    return next((n for n in root.iter("node") if name in (n.get("text"), n.get("content-desc"))), None)


def extensions_on_the_phone():
    """Extensions on a phone (docs/extensions.md, "On a phone"): off until turned on in
    Settings; one added from the Chrome Web Store itself, with its own button; its popup in
    the window's sheet, in both Mobile shells, which the back key closes; and its package not
    left in the phone's Downloads. It needs the network."""
    store = "https://chromewebstore.google.com/detail/dark-reader/eimadpbcbfnmbkopoojfekhnkhdbieeh"

    def tap_on(name, timeout=30):
        node = until(lambda: on_screen(name), timeout)
        if node is None:
            raise TimeoutError("never on screen: " + name)
        tap(middle(node))

    profile_file("flags.json", {})
    try:
        use_shell("mwshell")
        launch()
        menu("Settings")
        see("settings", text=SETTINGS_LIST)
        settings_section("Extensions", "Use extensions")
        tap(middle(see_named("settings", "Use extensions")))
        before = adb("shell", "pidof", PACKAGE).strip()
        tap(middle(see_named("settings", "Relaunch")))
        until(lambda: (lambda p: p if p and p != before else None)(adb("shell", "pidof", PACKAGE).strip()), 30)
        see("shell", timeout=60, label="Menu")
        menu("Extensions")
        check("turned on in Settings, extensions are there after its Relaunch", until(lambda: named("shell", "Get extensions")) is not None)
        key(4)
        view_link(store)
        tap_on("Add to ChromeAdd to Project B", 60)
        tap_on("Add extension")
        until(lambda: on_screen("Add extension") is None)
        menu("Extensions")
        see_named("shell", "Dark Reader", 60)
        key(4)
        # Chromium writes what is installed to the disk within ten seconds; the next start reads it.
        time.sleep(11)
        for shell in ("mwshell", "mkshell"):
            use_shell(shell)
            launch()
            go(BASE + "/a")
            asked("/a")
            menu("Extensions")
            tap_on("Dark Reader", 60)
            head = until(lambda: named("shell", "Get extensions") is None and on_screen("Settings for Dark Reader"), 20)
            check(shell + ": an extension added from the store opens its popup in a sheet", head is not None and until(lambda: on_screen("See all options"), 15) is not None)
            shot("44-extension-" + shell)
            key(4)
            check(shell + ": which the back key closes", until(lambda: on_screen("Settings for Dark Reader") is None) is not None)
        left = [f for f in adb("shell", "ls", "/sdcard/Download/").split() if f.endswith(".crx")]
        check("its package isn't left in the phone's Downloads", not left, left)
    finally:
        adb("shell", "am", "force-stop", PACKAGE)
        profile_file("flags.json", {})
        use_shell("")


def relaunch_on_the_phone():
    """Settings' Relaunch starts the app again on a phone, as Chrome restarts, through the
    activity (ProcessPhoenix): a flag's change is applied in a new process, in front, with no
    crash notice; twice, turning Show window regions on and back off. It ran /bin/sh with Go's
    os/exec, which Android 10 answers with SIGSYS, ending the app, and which a later Android,
    with no /bin/sh, refused, so the app quit and never came back."""
    launch()
    flag = "Show window regions"
    pending = lambda: find("settings", text=starts("Relaunch to apply"))
    for state in ("on", "off"):
        menu("Settings")
        see("settings", text=SETTINGS_LIST)
        # The row's words are the switch's label: a tap on them turns it.
        tap(middle(settings_section("Flags", flag)))
        see("settings", text=starts("Relaunch to apply"))
        before = adb("shell", "pidof", PACKAGE).strip()
        tap(middle(see_named("settings", "Relaunch")))
        now = until(lambda: (lambda p: p if p and p != before else None)(adb("shell", "pidof", PACKAGE).strip()), 30)
        see("shell", timeout=60, label="Menu")
        check("Relaunch with %s %s starts the app again, in a new process, in front" % (flag, state),
              now is not None and until(in_front, 10) is not None, "pid %s then %s" % (before, now))
        check("with no crash notice, and nothing left of the restart",
              find("shell", text=starts("Project B crashed last time")) is None
              and ":phoenix" not in adb("shell", "ps", "-A", "-o", "NAME"))
        menu("Settings")
        see("settings", text=SETTINGS_LIST)
        settings_section("Flags", flag)
        check("and the flag's change is applied, nothing left to relaunch", until(lambda: pending() is None, 5) is not None)
        close_settings()


def crash_notice():
    """The "crashed last time" notice comes only after a crash (docs/fragility.md, "A
    crash notice after runs that never crashed"): not after Android ends the app in the
    background, nor after it's swiped away or stopped from its app info, all of which leave
    its crash.log behind as a crash would; a native crash of the app's process still brings
    it. Android 11 and later say why the process ended; before 11 the app's crash log does."""
    said = lambda: find("shell", text=lambda t: (t or "").startswith("Project B crashed last time"))
    # The process went, so the check below is of a run that ended.
    ended = lambda: until(lambda: not adb("shell", "pidof", PACKAGE).strip(), 10) is not None
    launch()
    go(BASE + "/a")
    asked("/a")
    # In the background, ended as Android ends one it wants the memory of. am kill ends
    # only an app Android already ranks as in the background, which may take it a moment
    # after Home on a busy phone, and else does nothing: so again until it has gone.
    key(3)
    gone = until(lambda: adb("shell", "am", "kill", PACKAGE) is not None and not adb("shell", "pidof", PACKAGE).strip(), 10) is not None
    start_as_it_is()
    check("no crash notice after Android ended the app in the background", gone and until(said, 5) is None, "" if gone else "it never ended")
    # Stopped from its app info, Force stop.
    adb("shell", "am", "force-stop", PACKAGE)
    gone = ended()
    start_as_it_is()
    check("nor after Force stop", gone and until(said, 5) is None, "" if gone else "it never ended")
    # Swiped away from the recent apps: Android 14 and later stop it so from the shell.
    if "stop-app" in adb("shell", "am", "help"):
        adb("shell", "am", "stop-app", PACKAGE)
        gone = ended()
        start_as_it_is()
        check("nor after it was swiped away", gone and until(said, 5) is None, "" if gone else "it never ended")
    # A crash of the app's own process.
    crash_the_app()
    start_as_it_is()
    notice = until(said, 10)
    check("a native crash still brings the notice, naming no macOS report", notice is not None and "macOS" not in (notice.get("text") or ""),
          notice.get("text") if notice is not None else "no notice")
    shot("36-crash-notice")
    dismiss = named("shell", "Dismiss")
    if dismiss is not None:
        tap(middle(dismiss))
    # A second crash within a minute of this one, as a rerun of this part brings, has
    # Android put "Project B keeps stopping" over the app, and it stays across a reinstall.
    adb("shell", "am", "broadcast", "-a", "android.intent.action.CLOSE_SYSTEM_DIALOGS")


def screen_size():
    """The phone's screen in device pixels: width, height."""
    w, h = re.search(r"(\d+)x(\d+)", adb("shell", "wm", "size").split("Physical size:", 1)[1]).groups()
    return int(w), int(h)


def system_node(**want):
    """The first node on the whole screen whose attributes are as wanted, for another app's
    window, such as the system's file picker. label is content-desc."""
    out = screen_xml()
    if "</hierarchy>" not in out:
        return None
    root = ET.fromstring(out[:out.rindex("</hierarchy>") + len("</hierarchy>")])
    names = {"label": "content-desc"}
    for node in root.iter("node"):
        if all(v(node.get(names.get(k, k)) or "") if callable(v) else node.get(names.get(k, k)) == v for k, v in want.items()):
            return node
    return None


def box_of(bounds):
    """A bounds attribute as left, top, right, bottom."""
    return tuple(map(int, re.findall(r"\d+", bounds)))


def picker_shows():
    return "documentsui" in in_front_now().lower()


def pick(name, several=False):
    """Picks the file name in the system's picker, from Downloads: a tap for one file, or a
    long press and Select where the page takes several."""
    if until(lambda: system_node(text=name), 5) is None:
        tap(middle(until(lambda: system_node(label="Show roots"))))
        tap(middle(until(lambda: system_node(text="Downloads"))))
    node = until(lambda: system_node(text=name))
    if several:
        long_press(middle(node))
        tap(middle(until(lambda: system_node(text=lambda t: t.lower() == "select"))))
    else:
        tap(middle(node))


def file_inputs():
    """The picker checks, then the profile cleared: the sparks they import would otherwise run
    on every page of the parts after, and one's floating button put a second "to" on
    find_in_page's page (its 1/2 flake)."""
    try:
        file_input_checks()
    except TimeoutError:
        stopped_here("file_inputs")
        raise
    finally:
        adb("shell", "am", "force-stop", PACKAGE)
        clear_data()


def folder_upload():
    """A page that takes a whole folder gets every file in it by its place there, the folder's
    own name first: a phone's picker hands content addresses, which have no folders in them, and
    the page got the address's own coded path instead."""
    folder = os.path.join(OUT, "Drive notes")
    os.makedirs(os.path.join(folder, "May 2"), exist_ok=True)
    for name, text in (("a one.txt", "one"), ("May 2/café two.txt", "two two")):
        with open(os.path.join(folder, name), "w") as f:
            f.write(text)
    adb("push", folder, "/sdcard/Download/")
    try:
        launch()
        go(BASE + "/upload-folder")
        asked("/upload-folder")
        tap(middle(page_part()))
        refuse_android_question(picker_shows)
        check("a page's folder input opens the phone's picker", until(picker_shows) is not None, in_front_now())
        # It opens on the phone's storage, or where it was last.
        if until(lambda: system_node(text="Drive notes"), 5) is None:
            tap(middle(until(lambda: system_node(text="Download"))))
        tap(middle(until(lambda: system_node(text="Drive notes"))))
        until(lambda: system_node(text="a one.txt"))
        # Android 10 says "Allow access to", later ones "Use this folder" and then ask again.
        tap(middle(until(lambda: system_node(text=lambda t: t.lower().startswith(("use this folder", "allow access to"))))))
        allow = until(lambda: system_node(text=lambda t: t.lower() == "allow"), 5)
        if allow is not None:
            tap(middle(allow))
        want = "Drive notes/a one.txt:3,Drive notes/May 2/café two.txt:7"
        check("the page gets each file by its place in the folder", asked("/said?file=" + urllib.parse.quote(want, safe="!'()*")), str([urllib.parse.unquote(s) for s in served]))
    finally:
        # A name of this part's own, so nothing else goes with it.
        adb("shell", "rm", "-r", "'/sdcard/Download/Drive notes'")


def file_input_checks():
    """A page's file input opens the phone's own picker, and the file picked reaches the page
    by its own name; Settings' Sparks Import… picks a zip of sparks there and imports them,
    and the system sparks show under them, Built in, where a switch turns one on in Go.
    Content said no to every file input on Android until the window asked Go and opened the
    picker, as the Mac's does."""
    sparks = os.path.join(ROOT, "core/sparks/testdata/site-sparks")
    local = os.path.join(OUT, "SiteSparks.zip")
    with zipfile.ZipFile(local, "w") as z:
        for name in sorted(os.listdir(sparks)):
            z.write(os.path.join(sparks, name), "SiteSparks/" + name)
            z.writestr("__MACOSX/SiteSparks/._" + name, b"\x00\x05\x16\x07junk")
    size = os.path.getsize(local)
    adb("push", local, "/sdcard/Download/SiteSparks.zip")
    adb("shell", "content", "call", "--uri", "content://media/", "--method", "scan_volume", "--arg", "external_primary")
    launch()
    go(BASE + "/upload")
    asked("/upload")
    def open_picker():
        """Taps the page's file input and waits for the phone's picker. An older Android asks
        for the camera first: the app declares it, for the QR scanner, and content's chooser
        asks so that it can offer the camera as a source. Refused, the picker opens all the
        same, which is what this checks; allowed, Android shows its own chooser before it."""
        tap(middle(page_part()))
        refuse_android_question(picker_shows)
        return until(picker_shows) is not None

    opened = open_picker()
    check("a page's file input opens the phone's picker", opened, in_front_now())
    if not opened:
        return
    shot("40-file-picker")
    key(4)
    check("and closing it tells the page", asked("/said?cancelled"), str(served))
    open_picker()
    pick("SiteSparks.zip")
    check("a file picked reaches the page by its own name", asked("/said?file=" + urllib.parse.quote("SiteSparks.zip:%d" % size)), str(served))

    menu("Settings")
    see("settings", text=SETTINGS_LIST)
    tap(middle(see("settings", kind=FIELD)))
    type_text("Sparks")
    # Android 10's keyboard holds the word it is composing, and the search reads only what is
    # put in: until then the whole list shows, its Sparks row under the keyboard, and a tap
    # there took a suggestion ("Spark's"). Putting the keyboard away puts the word in.
    matched = lambda shown: shown is not None and shown.startswith("1 setting matches")
    if until(lambda: find("settings", text=matched), 5) is None:
        key(4)
        see("settings", text=matched)
    # On Android 10 a tap after typing can only close the keyboard: the result is tapped
    # again, where it is then, until Sparks opens.
    for _ in range(3):
        result = find("settings", label="Sparks", kind="android.widget.Button")
        if result is not None:
            tap(middle(result))
        if until(lambda: find("settings", text="New", kind="android.widget.Button"), 5):
            break
    # The menu beside New: Android reads no name for it (it is NAF), so it is the button
    # after New on the heading line.
    new = see("settings", text="New", kind="android.widget.Button")
    tap(middle(see("settings", kind="android.widget.Button", bounds=lambda b: b is not None and
                   box_of(b)[0] >= box(new)[2] and box_of(b)[1] == box(new)[1])))
    tap(middle(see("settings", text="Import…")))
    refuse_android_question(picker_shows)
    check("Settings' Sparks Import… opens the phone's picker", until(picker_shows) is not None, in_front_now())
    pick("SiteSparks.zip", several=True)
    check("and a zip of sparks picked there imports them", see("settings", text="Added 3 sparks") is not None)
    shot("41-sparks-imported")
    tap(middle(see("settings", text="Done")))
    built_in_sparks()
    close_settings()
    # Through the media index, not rm: rm leaves its row, and the app's next download of that
    # name then died copying into Downloads on the stale row (Downloads.copyToShared).
    adb("shell", "content", "delete", "--uri", "content://media/external/downloads",
        "--where", "\"_display_name='SiteSparks.zip'\"")


def page_full_screen():
    """A page in full screen has the whole screen: Android's bars hide and the shell draws
    nothing; the back key ends it, and the page and the shell are as they were."""
    # Android's one-time note on how to leave full screen, already seen, as after a person's
    # first Got it.
    adb("shell", "settings", "put", "secure", "immersive_mode_confirmations", "confirmed")
    launch()
    go(BASE + "/full")
    asked("/full")
    before = box(see("page", text="full"))
    tap(middle(see("page", text="full")))
    check("a page's requestFullscreen is granted", asked("/full-on"), str(served))
    # Not by the page's box in Android's tree: on Android 10 uiautomator cuts every box at the
    # bottom of the screen less the navigation bar, even with the bar hidden and the page
    # drawn there. The page says its own size, and the screen's top and bottom rows show
    # its colour, not a bar's or the shell's.
    width, height = screen_size()
    # Each size goes in its own fetch, and the fetches can reach us out of order: on Android 10
    # (gate-gp) 2275, 2401, then 2275 again, an earlier one last. The page numbers them, so the
    # size it read last is the one with the highest number, whichever came in last.
    sizes = lambda: [tuple(map(int, s.split("?")[1].split("x")))[:2] for s in
                     sorted((s for s in served if s.startswith("/full-size?")), key=lambda s: int(s.rsplit("x", 1)[1]))]
    whole = lambda: bool(sizes()) and all(abs(a - b) <= 2 for a, b in zip(sizes()[-1], (width, height)))
    green = lambda c: all(abs(a - b) < 10 for a, b in zip(c, (0x2e, 0x9d, 0x5b)))
    edges = lambda: [pixel_at(x, y) for x in (2, width // 2, width - 3) for y in (2, height - 3)]
    covers = until(lambda: find("shell", label="Menu") is None and whole() and all(map(green, edges())), 10)
    check("it covers the whole screen, with nothing of the shell or Android's bars on it", covers is not None,
          "the page says %s, the screen's corners and edges are %s, on a %dx%d screen"
          % (sizes()[-1:] or "nothing of its size", edges(), width, height))
    shot("30-full-screen")
    served.clear()
    key(4)
    check("the back key ends it and stays on the page", asked("/full-off") and find("page", text="full") is not None, str(served))
    check("and the window is as it was", until(lambda: find("shell", label="Menu") is not None and box(see("page", text="full")) == before) is not None,
          "%s, was %s" % (box(see("page", text="full")), before))


TALKBACK = "com.google.android.marvin.talkback/com.google.android.marvin.talkback.TalkBackService"


def talkback(on):
    """TalkBack on or off. On only to read the screen: with it on, a tap is TalkBack's to
    explore, not the app's. Its notification prompt is answered first, for good, so it never
    covers what is read."""
    SCREEN_READER["talkback"] = on
    screen_reader_stop()
    if on:
        adb("shell", "pm", "revoke", "com.google.android.marvin.talkback", "android.permission.POST_NOTIFICATIONS")
        adb("shell", "pm", "set-permission-flags", "com.google.android.marvin.talkback",
            "android.permission.POST_NOTIFICATIONS", "user-fixed")
        adb("shell", "settings", "put", "secure", "enabled_accessibility_services", TALKBACK)
        adb("shell", "settings", "put", "secure", "accessibility_enabled", "1")
    else:
        adb("shell", "settings", "delete", "secure", "enabled_accessibility_services")
        adb("shell", "settings", "put", "secure", "accessibility_enabled", "0")


TALKBACK_PREFS = "/data/user_de/0/com.google.android.marvin.talkback/shared_prefs/com.google.android.marvin.talkback_preferences.xml"


def talkback_says(do, wait=8, words=None):
    """What TalkBack says from do() on, for wait seconds, from its own log, or, given words it is
    to say, until it has said them, up to 25 seconds: Android 16's emulator takes four seconds for
    a site's name. Nothing reads the screen meanwhile, as uiautomator suspends every
    accessibility service. The whole log is read: the tag has a colon of its own ("talkback:
    SpeechControllerImpl"), so logcat can't pick it."""
    def said():
        # Android 16's writes text="…", utteranceId=…; the older one text "…" with spans ….
        return re.findall(r'Speaking fragment text[ =]"?(.+?)"?(?: with spans| with speech|, |$)', adb("logcat", "-d", "-v", "raw"), re.M)
    adb("logcat", "-c")
    do()
    if words is None:
        time.sleep(wait)
    else:
        until(lambda: words in " ".join(said()), 25)
    return said()


def finger_rests(at):
    """A finger resting on the emulator's own touch screen, which TalkBack reads what is under.
    It shifts a few pixels, as a real one does: Chromium passes over a touch that never moves."""
    for i in range(8):
        adb("emu", "event", "mouse", str(at[0] + i % 4 * 4), str(at[1] + i % 3 * 3), "0", "1")
    adb("emu", "event", "mouse", str(at[0]), str(at[1]), "0", "0")


def forget_answers():
    """Ends the app and drops what it keeps of our site: Block and Always allow outlast a part,
    and the next one to ask from the same address would get no question."""
    adb("shell", "am", "force-stop", PACKAGE)
    kept = profile_json("sites.json")
    if kept.pop("http://" + BASE, None) is not None:
        profile_file("sites.json", kept)


def never_answered():
    """Starts with our site never answered, so it is asked about."""
    forget_answers()
    launch()


def of_page(said):
    """Whether TalkBack said this of the page behind: of any page's view, or of the test
    server's /asks, by its title or its button."""
    return "Webview" in said or said.lower().startswith("ask")


def said_once_more(before, heard):
    """Whether TalkBack said nothing, or only the item it was on again: the end of what it said
    before. Not the menu's own name, which is said as one opens, and nothing of the page. The
    app's name is Android's own, said as the phone goes dark with no menu open too.
    tools/talkback_said_test.py has its cases."""
    heard = [t for t in heard if t != "Project B"]
    return not heard or (heard == before[-len(heard):] and not any("Menu" in t or of_page(t) for t in heard))


def talkback_questions():
    """With TalkBack on, what opens over the page is heard as it opens, with no swipe, in both
    Mobile shells: a site's question in its own words, the native shell's menu, and the group sheet's. Nothing was
    said once, so nobody who can't see the screen knew they were asked (docs/fragility.md, "A
    sheet opened in silence"), and a finger resting on an answer reads that answer. `input tap`
    goes round TalkBack, as a finger wouldn't."""
    if "package:com.google.android.marvin.talkback\n" not in adb("shell", "pm", "list", "packages", "com.google.android.marvin.talkback") + "\n":
        print("note: talkback_questions not checked: this emulator has no TalkBack", flush=True)
        return
    was = adb("shell", "cat", TALKBACK_PREFS)

    def prefs(text):
        # Its process outlives being turned off: it wouldn't read the file again, and writes its own over it.
        adb("shell", "am", "force-stop", "com.google.android.marvin.talkback")
        adb_run(["shell", "cat > " + TALKBACK_PREFS], input=text, text=True)

    # Only a TalkBack newer than Android 16's may log nothing: on an older one that is a failure.
    logs = int(adb("shell", "getprop", "ro.build.version.sdk").strip()) < 37

    def hears(name, ok, info=""):
        # Where TalkBack logs nothing of what it says, a check of its words can't tell either way.
        if logs:
            check(name, ok, info)
        else:
            print("note: not testable on Android %s, whose TalkBack logs nothing it says: %s" % (adb("shell", "getprop", "ro.build.version.release").strip(), name), flush=True)

    talkback(False)
    # Its log says what it speaks only at the lowest level, "2".
    prefs(re.sub(r'\s*<string name="pref_log_level">.*?</string>', "", was).replace("</map>", '    <string name="pref_log_level">2</string>\n</map>'))
    try:
        for shell, name in (("mkshell", "native"), ("mwshell", "web")):
            use_shell(shell)
            never_answered()
            tag = "video-heard-" + shell
            go(BASE + "/asks?" + tag)
            asked("/asks?" + tag)
            page, menu_at = middle(page_part()), middle(see_named("shell", "Menu"))
            adb("logcat", "-c")
            talkback(True)
            time.sleep(8)
            logs = logs or bool(re.search(r"^[VD]/talkback", adb("logcat", "-d", "-v", "brief"), re.M))
            heard = talkback_says(lambda: tap(page))
            shot("talkback-question-" + shell)
            hears("%s: a site's question is heard as it opens" % name, any("wants to use your camera" in t for t in heard), str(heard))
            talkback(False)
            answers = [(a, middle(see_named("shell", a))) for a in ("Block", "Allow this time")]
            talkback(True)
            time.sleep(8)
            for answer, at in answers:
                heard = talkback_says(lambda: finger_rests(at), 3)
                hears("%s: a finger resting on %s reads it" % (name, answer), any(t.startswith(answer) for t in heard), str(heard))
            talkback(False)
            key(4)
            check("%s: the back key still tells the page no" % name, asked("/said?asks=%s-NotAllowedError" % tag), str(served[-5:]))
            if shell != "mkshell":
                continue
            talkback(True)
            time.sleep(8)
            heard = talkback_says(lambda: tap(menu_at))
            shot("talkback-menu")
            hears("native: the menu is heard as it opens", any("Menu" in t for t in heard), str(heard))
            # Its own words last: heard first and then left for the page behind, it passed the check above.
            hears("native: and TalkBack stays in the menu, not on the page behind", not any(of_page(t) for t in heard), str(heard))
            # The phone going dark draws the menu anew: TalkBack stays where it was in it, and
            # hears that at most once more, never the page behind. An item is said in one part or
            # in several, by Android's version: what is heard is the end of what was heard before.
            before = heard
            heard = talkback_says(lambda: adb("shell", "cmd", "uimode", "night", "yes"))
            shot("talkback-menu-dark")
            hears("native: the menu drawn anew in dark isn't said as one opened again", said_once_more(before, heard), "%s, before that %s" % (heard, before))
            adb("shell", "cmd", "uimode", "night", "no")
            talkback(False)
            key(4)
        for shell, name in (("mkshell", "native"), ("mwshell", "web")):
            use_shell(shell)
            launch()
            for kind, words in (("confirm", "Go on?"), ("prompt", "Name?"), ("alert", "Hello")):
                go(BASE + "/dialogs?" + kind)
                at = middle(see("page", text=kind))
                talkback(True)
                time.sleep(8)
                # A prompt's field can be heard first, by the page's words alone: the native shell's message
                # has the site and the words in one, so that is waited for.
                heard = talkback_says(lambda: tap(at), words=("says. " + words if shell == "mkshell" else words) if logs else None)
                shot("talkback-%s-%s" % (kind, shell))
                # A prompt's words may come with its field, which is named by them.
                site = any(" says" in t for t in heard) or (kind == "prompt" and shell == "mwshell")
                hears("%s: a page's %s is heard with the page's own words" % (name, kind), site and any(words in t for t in heard), str(heard))
                talkback(False)
                # The first back key takes only the keyboard away while a prompt has it.
                for i in range(3):
                    if until(lambda: find("shell", text="OK") is None, 2):
                        break
                    key(4)
            # A message with the camera's question under it.
            go(BASE + "/both?heard-" + shell)
            tap(middle(see("page", text="both")))
            ok = middle(see("shell", text="OK"))
            time.sleep(2)
            talkback(True)
            time.sleep(8)
            heard = talkback_says(lambda: finger_rests(ok), 3)
            hears("%s: a finger resting on a message's OK reads it, with a site's question under it" % name, any(t.startswith("OK") for t in heard), str(heard))
            talkback(False)
            # What a sheet opens over itself: the group sheet's own menu.
            launch()
            # Not /a, which the field completes to an /asks… visited before.
            go(BASE + "/a?group")
            long_press(middle(see_named("page", "to b")))
            tap(middle(see_named("shell", "In group")))
            tap(middle(see("shell", kind="android.widget.Button", label=lambda l: (l or "").startswith("Group "))))
            at = middle(see_named("shell", "Group options"))
            talkback(True)
            time.sleep(8)
            heard = talkback_says(lambda: tap(at))
            shot("talkback-group-menu-" + shell)
            hears("%s: the group sheet's own menu is heard as it opens, from its first row" % name, any("Rename" in t and "group" not in t for t in heard), str(heard))
            talkback(False)
            key(4)
            PAGES["/now"] = "wait"
            at = group_with_unsaved_work("/later")
            talkback(True)
            time.sleep(8)
            heard = talkback_says(lambda: tap(at), words="may not be saved" if logs else None)
            shot("talkback-leave-group-" + shell)
            hears("%s: the question before a group with unsaved work closes is heard as it opens" % name, any("Close 2 tabs?" in t for t in heard) and any("may not be saved" in t for t in heard), str(heard))
            # The page asks for something under it meanwhile, with a field: neither TalkBack nor
            # the keyboard goes there before its turn.
            heard = talkback_says(lambda: PAGES.update({"/now": "ask"}), 6)
            shot("talkback-under-question-" + shell)
            hears("%s: a page's prompt that opens under it isn't heard" % name, not any("Name?" in t for t in heard), str(heard))
            check("%s: a page's prompt that opens under it brings no keyboard" % name, not keyboard_shown())
            heard = talkback_says(lambda: key(4), words="Name?" if logs else None)
            shot("talkback-next-in-turn-" + shell)
            hears("%s: once that is answered the prompt is heard" % name, any("Name?" in t for t in heard), str(heard))
            # Web's field takes the keyboard at a tap, after such a wait.
            if shell == "mkshell":
                check("native: and has the keyboard", until(keyboard_shown, 5) is not None)
            talkback(False)
            for i in range(3):
                if until(lambda: find("shell", text="OK") is None, 2):
                    break
                key(4)
    finally:
        talkback(False)
        adb("shell", "cmd", "uimode", "night", "no")
        prefs(was)
        use_shell("")


def typing_as_a_site_asks():
    """Web Mobile's question takes the keyboard from the page as it opens. What was being typed
    then never answers it, and the page's field has its text and caret back after."""
    use_shell("mwshell")
    try:
        adb("shell", "am", "force-stop", PACKAGE)
        kept = profile_json("sites.json")
        if kept.pop("http://" + BASE, None) is not None:
            profile_file("sites.json", kept)
        launch()
        go(BASE + "/typing-asks")
        asked("/typing-asks")
        tap(middle(page_part()))
        words = lambda t: "wants to use your camera" in (t or "")
        check("web: a page asks while its field is typed in", see("shell", text=words) is not None)
        answers = lambda: [s for s in served if s.startswith("/said?typing-answer=")]
        type_text("ab")
        for code in (62, 66):  # Space and Enter
            key(code)
        time.sleep(2)
        shot("typing-as-asked")
        check("web: letters, Space and Enter don't answer it", find("shell", text=words) is not None and not answers(), str(served[-5:]))
        check("web: nor do they reach the page", not any(s.startswith("/said?typed=") for s in served), str(served[-5:]))
        key(4)
        check("web: the back key does", asked("/said?typing-answer=NotAllowedError"), str(served[-5:]))
        time.sleep(1)
        type_text("Z")
        check("web: the field has its text and caret again", asked("/said?typed=heZllo-3"), str(served[-5:]))
    finally:
        use_shell("")


def talkback_states():
    """With TalkBack on, a page's switch and checkbox read named, checkable and as they are:
    Chromium gives a page the screen reader's tree only once it hears TalkBack runs, and the
    app once kept the answer it got first, so every switch read off (docs/fragility.md)."""
    if "talkback" not in adb("shell", "pm", "list", "packages", "com.google.android.marvin.talkback"):
        # An image without it, as the Android 10 one: nothing to read with, so no check here.
        print("note: talkback_states not checked: this emulator has no TalkBack", flush=True)
        return
    launch()
    go(BASE + "/switches")
    asked("/switches")
    see("page", text="Switches")
    try:
        talkback(True)
        time.sleep(8)
        page = until(lambda: find("page", label="Ad blocker"), 15)
        box = find("page", label="Box")
        said = lambda n: None if n is None else (n.get("class", "").rsplit(".", 1)[-1], n.get("checkable"), n.get("checked"))
        check("TalkBack hears the page's switch as named, checkable and on",
              page is not None and page.get("checkable") == "true" and page.get("checked") == "true", said(page))
        check("and its checkbox the same", box is not None and box.get("checkable") == "true" and box.get("checked") == "true", said(box))
        # The name where TalkBack reads it: the label, text, or a field's hint.
        # A node with no children is false to Python, so each find is tested against None.
        def named(name):
            for want in ({"label": name}, {"text": name, "checkable": "true"}, {"hint": name}):
                n = find("page", **want)
                if n is not None:
                    return n
            return None
        # A field's <label for> reaches TalkBack as its hint from Android 16 on; below, it goes as
        # the field's labeledBy, which uiautomator doesn't show, so it can't be read here there.
        sdk = int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0)
        ways = [("Wrapped", "by a label around it"), ("By id", "by aria-labelledby")]
        if sdk >= 36:
            ways.append(("Field", "by <label for>"))
        else:
            print("note: the <label for> field's name isn't checked below Android 16 (API %d)" % sdk, flush=True)
        for name, how in ways:
            # Each name waited for: the screen reader's tree fills in a moment after TalkBack
            # starts, a field's hint last (a flake on 5602).
            n = until(lambda: named(name), 10)
            check("and a control named %s says its name" % how, n is not None,
                  None if n is None else (n.get("class", "").rsplit(".", 1)[-1], n.get("text"), n.get("content-desc"), n.get("hint")))
        # Out of sight, Chromium stops watching which accessibility services run, and starts again
        # once the app shows (from 160, in its own visibility manager): so TalkBack still on
        # after a while away, and TalkBack turned on while away, which only that second look sees.
        def away(while_away=lambda: None):
            adb("shell", "input", "keyevent", "KEYCODE_HOME")
            time.sleep(3)
            while_away()
            adb("shell", "am", "start", "-W", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER",
                "-n", PACKAGE + "/" + ACTIVITY)
            # Quiet, then one look: uiautomator suspends every accessibility service while it reads
            # the screen, so looking again and again told Chromium that TalkBack wasn't running each
            # time it asked, and it gave up (2026-12-12). Left alone, 158 heard it 0.3 seconds
            # after the change.
            time.sleep(8)
            nodes = [find("page", label=name) for name in ("Ad blocker", "Box")]
            return (all(n is not None and n.get("checkable") == "true" and n.get("checked") == "true" for n in nodes),
                    [said(n) for n in nodes])
        check("back from the background with TalkBack on, the switch and the checkbox still read on", *away())
        # As a person does it: the app open, then TalkBack turned on in Settings, for the first
        # time since the app started, so nothing left from turning it off is in the answer.
        talkback(False)
        launch()
        go(BASE + "/switches")
        see("page", text="Switches")
        check("and with TalkBack turned on while the app was away", *away(lambda: talkback(True)))
        # With the screen reader on, pages whose words Chromium gives it from the app's
        # resources: a <usermedia> element's, and images' with none of their own. Opened by a
        # link from another app, as a tap is TalkBack's to read, not to press.
        for path, what in (("/usermedia", "a <usermedia> element"), ("/images", "images with no words of their own")):
            since = len(served)
            adb("shell", "am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", url(path), PACKAGE)
            check("with TalkBack on, a page with %s keeps its renderer" % what,
                  until(lambda: any(s.startswith(path + "-alive") for s in served[since:]), 30) is not None,
                  str(served[since:][-4:]))
    finally:
        talkback(False)


def find_in_page():
    """Find in page from the menu: the bar takes the keyboard, a word typed is found and
    counted, and the back key closes the bar."""
    launch()
    go(BASE + "/a")
    asked("/a")
    menu("Find in page")
    field = until(lambda: find("shell", kind=FIELD, focused="true", label=lambda l: l != "Address"))
    check("Find in page in the menu opens the find bar with the keyboard in it", field is not None)
    # The word in the field before its count: input text can be lost while the keyboard is
    # still coming up (a flake on emu-37 in 0.2.99), so it types once more if it didn't land.
    typed = lambda: find("shell", kind=FIELD, text=lambda t: (t or "").lower() == "to")
    type_text("to")
    if until(typed, 5) is None:
        tap(middle(field))
        type_text("to")
    counted = until(lambda: find("shell", text="1/1")) is not None
    shown = find("shell", kind=FIELD, focused="true")
    # What count the bar shows instead, if any: the word was typed (0.2.100 held 'to') and
    # still no 1/1, so the count itself is what to look at next.
    counts = [n.get("text") for n in (screen_parts().get("shell") or ET.Element("x")).iter("node")
              if re.fullmatch(r"\d+/\d+|No results|0", n.get("text") or "")]
    if not counted:
        shot("31-find-not-counted")
    check("a word typed is found in the page and counted", counted,
          "the field holds %r, the bar shows %r" % (shown.get("text") if shown is not None else None, counts))
    shot("31-find")
    key(4)
    if find("shell", text="1/1") is not None:
        key(4)  # The first back may only put the keyboard away, as Android's back does.
    check("the back key closes the bar", until(lambda: find("shell", text="1/1") is None and find("shell", label="Menu") is not None) is not None)


def pixels_at(xs, y):
    """The screen's colours at device pixels xs along y, from one reading, each as (r, g, b)."""
    raw = adb_run(["exec-out", "screencap"], timeout=60, capture_output=True).stdout
    width = int.from_bytes(raw[0:4], "little")
    at = lambda x: 16 + (y * width + x) * 4
    return [tuple(raw[at(x):at(x) + 3]) for x in xs]


def pixel_at(x, y):
    """The screen's colour at device pixel x, y, as (r, g, b)."""
    return pixels_at([x], y)[0]


def page_paints():
    """A page with SVG icons in a tall rounded box draws whole: the Downloads page's header
    row in the page's colour, not left undrawn as white, black, stale or magenta tiles."""
    launch()
    if find("shell", kind=FIELD) is None:
        menu("New Tab")
    go(BASE + "/paint")
    asked("/paint")
    time.sleep(2)
    left, top, right, _ = box(page_part())
    at = ((left + right) // 2, top + 60)
    near = lambda c, want: all(abs(a - b) < 10 for a, b in zip(c, want))
    drawn = until(lambda: near(pixel_at(*at), (0xe8, 0xf2, 0xf2)) or None, 5)
    check("a page with SVG icons in a rounded box draws its header row", drawn is not None, str(pixel_at(*at)))
    shot("35-paint")


def history_after_a_restart():
    launch()
    type_in_bar("page")
    check("history still suggests Page A after a restart",
          until(lambda: find("shell", text=lambda shown: shown.startswith("Page A"))) is not None and visited(url("/a")))
    shot("15-suggestions-after-restart")


def renderers():
    """The pids of the app's renderers, the shell's first: it starts first. By when each
    started, not by pid: Android's pids start again from low numbers after 32768, so a page's
    can be under its shell's (docs/fragility.md, "The driver ended the shell's renderer for
    the page's")."""
    return by_start([int(pid) for pid, name in children() if "sandboxed" in name],
                    lambda pid: adb("shell", "cat", "/proc/%d/stat" % pid))


def by_start(pids, stat):
    """pids by when each started, from its /proc stat, leaving out any gone since it was
    listed. The start, in ticks since the phone booted, is field 22; the name, field 2, is in
    brackets and may hold spaces, so the count is from its closing one."""
    started = []
    for pid in pids:
        fields = stat(pid).rpartition(")")[2].split()
        if len(fields) > 19:
            started.append((int(fields[19]), pid))
    return [pid for _, pid in sorted(started)]


def where_go_runs():
    """Go is in the app's process and in none of its children. The page needs a renderer first."""
    launch()
    go(BASE + "/a")
    asked("/a")
    main_pid = next(pid for pid, name in processes() if name == PACKAGE)
    kids = children()
    go_size = go_library_mappings(main_pid)
    check("Go's library is mapped in the main process", go_size > 0, "%d executable mapping(s)" % go_size)
    kids += [(pid, "app:zygote") for pid, name in processes() if name == PACKAGE + "_zygote"]
    for pid, name in kids:
        rmaps = adb("shell", "cat", "/proc/%s/maps" % pid)
        check("Go's library is not in " + name.split(":")[1], len(rmaps) > 0 and go_library_mappings(pid) == 0, "pid " + pid)
    check("the shell and the page have separate renderers", len(renderers()) >= 2, str(kids))


def links_to_other_apps():
    """Links to other apps (docs/outside-links.md): a tapped tel: link opens the phone's dialer,
    and the app comes back at the page; a tapped intent: link to an app the phone hasn't loads
    its browser_fallback_url in the tab; a page's own script going to tel: opens nothing; and
    the page a tapped chat link opens, whose script goes to tel: as it loads, opens the dialer,
    as a shop's "WhatsApp us" opens WhatsApp; and so does that page sent by another app, as a
    wa.me link in a mail does."""
    launch()
    go(BASE + "/phone")
    asked("/phone")
    tap(middle(see("page", text="call")))
    check("a tapped tel: link opens the phone's dialer",
          until(lambda: "dialer" in in_front_now().lower(), 10), in_front_now())
    shot("16-tel-link-dialer")
    # The dialer's own Back may close its keypad first: the app is brought back as its
    # launcher icon does, to the task as it was.
    adb("shell", "am", "start", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER",
        "-n", PACKAGE + "/.BrowserActivity")
    check("the app comes back at the page", until(lambda: PACKAGE in in_front_now(), 10) and see("page", text="no app") is not None, in_front_now())
    served.clear()
    tap(middle(see("page", text="no app")))
    check("an intent: link to an app the phone hasn't loads its fallback", asked("/b"), str(served))
    # Its page stays blank, as in Chrome: the script runs before the rest of the page is drawn.
    go(BASE + "/phone-script")
    asked("/phone-script")
    time.sleep(3)
    check("a page's own script going to tel: opens nothing", PACKAGE in in_front_now(), in_front_now())
    go(BASE + "/chat-link")
    asked("/chat-link")
    tap(middle(see("page", text="chat us")))
    check("a page a tapped link opens, its script going to tel: as it loads, opens the dialer",
          until(lambda: "dialer" in in_front_now().lower(), 10), in_front_now())
    back_to_app = lambda: adb("shell", "am", "start", "-a", "android.intent.action.MAIN", "-c",
                              "android.intent.category.LAUNCHER", "-n", PACKAGE + "/.BrowserActivity")
    back_to_app()
    until(lambda: PACKAGE in in_front_now(), 10)
    adb("shell", "am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", url("/chat-opens"),
        PACKAGE)
    check("a page another app sends, its script going to tel: as it loads, opens the dialer",
          until(lambda: "dialer" in in_front_now().lower(), 10), in_front_now())
    back_to_app()
    until(lambda: PACKAGE in in_front_now(), 10)


def links_from_other_apps():
    """A link another app sends opens in the app, running or not."""
    view = lambda path: adb("shell", "am", "start", "-W", "-a", "android.intent.action.VIEW",
                            "-d", url(path), PACKAGE)
    launch()
    served.clear()
    view("/b")
    check("a link from another app opens while the app runs", asked("/b"), str(served))
    adb("shell", "am", "force-stop", PACKAGE)
    until(lambda: PACKAGE + "_zygote" not in adb("shell", "ps", "-A", "-o", "NAME"))
    served.clear()
    view("/a")
    check("a link from another app opens the app and the link", asked("/a", 60), str(served))
    shot("15b-link-from-another-app")


# A sync link as the memd page offers one (docs/sync.md, The link).
SYNC_LINK = "project-b://sync?address=https%3A%2F%2Fsync.example.test%2Fsync%2Fabc"
DEVICE_KEY = "/data/data/%s/files/device.key" % PACKAGE


def view_link(link):
    """Sends a link as another app does, quoted for the device's shell."""
    adb("shell", "am", "start", "-W", "-a", "android.intent.action.VIEW", "-d", "'%s'" % link, PACKAGE)


def settings_text(want):
    """A node of the settings page whose text is want, or a function of it."""
    return find("settings", text=want)


def starts(words):
    """A test of a node's text, that it starts with words."""
    return lambda t: (t or "").startswith(words)


# Settings on a phone opens at its list of sections (docs/settings.md). Its row Appearance
# marks the list: a phone always has that section, and only the list and the section itself
# show the word first, where Profile, which only holds a named profile on a phone, is not
# there at all.
SETTINGS_LIST = starts("Appearance")


def settings_section(label, inside):
    """Settings at the section label: the list's row for it tapped, unless the page is in it
    already, where the text inside shows. Returns that node. A row below the screen's end is
    scrolled to first: the list outgrew a phone's screen with Languages, and Flags and About
    went below it."""
    until(lambda: any(find("settings", text=t) is not None for t in (inside, starts(label), SETTINGS_LIST)))
    if find("settings", text=inside) is None:
        left, top, right, bottom = box(see("settings"))
        across, high = (left + right) // 2, bottom - top
        shown = lambda: (lambda n: n is not None and top <= middle(n)[1] <= bottom - 40)(find("settings", text=starts(label)))
        for _ in range(6):
            if shown():
                break
            adb("shell", "input", "swipe", str(across), str(top + high * 3 // 4), str(across), str(top + high // 4), "300")
            time.sleep(1)
        tap(middle(see("settings", text=starts(label))))
    return see("settings", text=inside)


def sync_on_the_phone():
    """Sync on a phone (docs/sync.md). A project-b://sync link from another app opens Settings
    at Sync with the link's Dialog, its address filled in, whether the app runs or not. Turning
    sync on against a sync server on this Mac (core/cmd/syncserver, reached through adb reverse,
    its own CA put in the device's user CA folder, which Go reads, as sync takes only https)
    makes the device key, wrapped by the Android Keystore, and the profile's key; after a
    restart sync runs again with what was kept, so the Keystore opened the key; and oskit's
    Secret logs no exception."""
    stopped = lambda: (adb("shell", "am", "force-stop", PACKAGE), until(lambda: PACKAGE + "_zygote" not in adb("shell", "ps", "-A", "-o", "NAME")))
    linked = lambda: until(lambda: settings_text("https://sync.example.test/sync/abc"), 30)
    adb("logcat", "-c")
    launch()
    view_link(SYNC_LINK)
    check("a sync link from another app opens Settings at Sync with the link's Dialog, while the app runs",
          linked() is not None and settings_text(lambda t: (t or "").startswith("A link asked to set up sync")) is not None)
    # What a screen reader is given, which the page's own tests can't read: named by its
    # label, the address was told as "Server address" and never itself, and the title, its
    # host drawn in pieces, as "Sync with sync. example. test?" (docs/fragility.md, "A sync
    # link's address nobody heard").
    told = [n.get("text") for n in screen_parts().get("settings", ET.Element("none")).iter("node") if n.get("class", "").endswith("TextView")]
    check("a screen reader is told the Dialog's title as one sentence and its address as it is written",
          [t for t in told if t.startswith("Sync with")] == ["Sync with sync.example.test?"] and [t for t in told if "sync.example.test/" in t] == ["https://sync.example.test/sync/abc"], told)
    shot("sync-link-running")
    stopped()
    view_link(SYNC_LINK)
    check("and when the app wasn't running", linked() is not None)
    shot("sync-link-stopped")

    folder = os.path.abspath(os.path.join(OUT, "syncserver"))
    binary = os.path.abspath(os.path.join(OUT, "syncserver-bin"))
    # The server starts with nothing synced: what a run before left in its folder would have
    # the phone asked for that run's passphrase, where this one chooses a new one.
    shutil.rmtree(folder, ignore_errors=True)
    subprocess.run(["go", "build", "-o", binary, "./cmd/syncserver"], cwd=os.path.join(ROOT, "core"), check=True)
    srv = subprocess.Popen([binary, "-addr", "127.0.0.1:0", "-dir", folder], stdout=subprocess.PIPE, text=True)
    port = int(srv.stdout.readline().strip().rsplit(":", 1)[1])
    requests = []
    threading.Thread(target=lambda: [requests.append(line.strip()) for line in srv.stdout], daemon=True).start()
    try:
        adb("reverse", "tcp:%d" % port, "tcp:%d" % port)
        adb("shell", "mkdir", "-p", "/data/misc/keychain/certs-added")
        adb("push", os.path.join(folder, "ca.pem"), "/data/misc/keychain/certs-added/project-b-sync-test.0")
        stopped()
        view_link("project-b://sync?address=" + urllib.parse.quote("https://127.0.0.1:%d/sync/phone" % port, safe=""))
        connect = see("settings", text="Connect", timeout=30)
        # The cold starts so far, by links that open Settings as the shell starts: no
        # page was zoomed in without a touch, as Settings was when it was laid out a pixel wide
        # (docs/fragility.md, "Settings zoomed by itself, found"). The engine's tab.page_scale
        # line says each time a page's scale leaves 1.
        zoomed = [l.split("ProjectB:", 1)[-1].strip() for l in adb("logcat", "-d").splitlines()
                  if "tab.page_scale" in l and "input=none" in l and float(re.search(r" scale=([0-9.]+)", l).group(1)) > 1.01]
        check("no page is zoomed in by itself at a cold start", not zoomed, zoomed[:3])
        tap(middle(connect))
        passphrase = "river meadow lantern copper"
        see("settings", text="Choose a sync passphrase", timeout=30)
        fields = lambda: [n for n in screen_parts()["settings"].iter("node") if n.get("class") == FIELD]
        for i in (0, 1):
            tap(middle(fields()[i]))
            type_text(passphrase)
        # The keyboard is up, and on Android 17 it is tall enough that the Dialog scrolls its
        # buttons out of sight: the tap then lands beside them and only puts the keyboard away.
        # Turn on sync is tapped again, where it is then, until its Dialog goes.
        for _ in range(3):
            button = find("settings", text="Turn on sync")
            if button is not None:
                tap(middle(button))
            if until(lambda: find("settings", text="Choose a sync passphrase") is None, 5):
                break
        # The second step, for a bucket the phone just made: its backup code (docs/sync.md,
        # "Backup code"), in two lines of three groups of four.
        see("settings", text="Save your backup code", timeout=60)
        said = lambda: " ".join(w for n in screen_parts().get("settings", ET.Element("none")).iter("node") for w in (n.get("text"), n.get("content-desc")) if w)
        check("a bucket the phone just made goes on to its backup code, six groups of four, whole in what a screen reader reads",
              until(lambda: re.search(r"\b([0-9A-Z]{4}-){5}[0-9A-Z]{4}\b", said()) is not None, 30) is not None, said()[:300])
        shot("sync-backup-code")
        tap(middle(see("settings", text="I've saved it")))  # does: syncBackupKeep
        check("I've saved it closes it, and the Sync card has its Backup code row",
              until(lambda: find("settings", text="Save your backup code") is None and find("settings", text="Backup code") is not None, 30) is not None, said()[:300])
        pushed = until(lambda: any("/push" in r for r in requests), 60)
        shot("sync-on")
        key = adb("shell", "stat", "-c", "%s", DEVICE_KEY).strip()
        profile_key = adb("shell", "stat", "-c", "%s", "/data/data/%s/%s/profile.key" % (PACKAGE, PROFILE)).strip()
        check("turning sync on syncs, and makes the device key, wrapped by the Keystore, and the profile's key",
              pushed and key.isdigit() and int(key) > 32 and profile_key.isdigit(), (requests[-3:], key, profile_key))
        # Sync now, pressed, asks the server again: nothing else does within these seconds, as
        # sync's own runs come five minutes apart with nothing changed here.
        time.sleep(3)
        before = len(requests)
        tap(middle(see("settings", text="Sync now", timeout=30)))  # does: syncNow
        check("Sync now asks the server again", until(lambda: len(requests) > before, 15) is not None, requests[before:])
        # Sync details, from the card's second row: a page of its own, with the runs since the
        # app started, the one that turned sync on and the one just pressed, and never the token,
        # which this address carries as its last part.
        tap(middle(see_named("settings", "Sync details")))
        opened = until(lambda: find("settings", text="Runs since the app started"), 30)
        said = [n.get("text") or "" for n in screen_parts()["settings"].iter("node")] if opened is not None else []
        check("Sync details opens from the card: the state, the runs since the app started, the pressed one among them, and no token",
              opened is not None and "Sync is on" in said and any("Turning sync on" in t for t in said)
              and any("Sync now" in t and t != "Sync now" for t in said) and not any("/sync/phone" in t for t in said), said[:80])
        shot("sync-details")
        adb("shell", "input", "keyevent", "4")  # the back key: key is the device key's size here
        check("the back key goes back to Sync's card",
              until(lambda: find("settings", text="Turn off sync") is not None and find("settings", text="Runs since the app started") is None) is not None)
        stopped()
        before = len(requests)
        launch()
        check("after a restart sync runs again with what was kept: the Keystore opened the device key",
              until(lambda: len(requests) > before, 60) is not None, requests[before:])
        logcat = adb("logcat", "-d")
        trouble = [l for l in logcat.splitlines() if "oskit.Secret" in l and ("Exception" in l or "Error" in l)]
        check("oskit's Secret, the device key, logs no exception", not trouble, trouble[:5])
    finally:
        srv.terminate()
        adb("reverse", "--remove", "tcp:%d" % port) if "port" in locals() else None
        adb("shell", "rm", "-f", "/data/misc/keychain/certs-added/project-b-sync-test.0")


def passkeys_on_the_phone():
    """Our own passkeys on a phone (docs/passkeys.md, Our own passkeys), the only way there.
    With no screen lock, Save says to set one and the page is refused. With a PIN set, Save
    brings Android's own check, the PIN typed into it makes the passkey, and the page reads
    its transports, algorithm and key; signing in shows the passkey as a row, a tap and the
    PIN again sign in, and the page gets its user handle; a no to the check refuses the
    page. The PIN is cleared at the end, whatever happened: a lock left on stalls every
    other run."""
    pin = "1357"

    def locked():
        # With a PIN set, Android answers only to one who knows it.
        return "false" in adb("shell", "locksettings", "get-disabled", "--old", pin).lower()

    def check_person(title):
        """Android's own sheet for a check, titled title, and the PIN typed into it."""
        sheet = until(lambda: system_node(text=title), 20)
        if sheet is not None:
            # Android 10's check is a secure screen, whose picture comes back empty: its
            # words are kept beside it, as Android's tree has them.
            out = screen_xml()
            words = [w for n in ET.fromstring(out[:out.rindex("</hierarchy>") + len("</hierarchy>")]).iter("node") for w in (n.get("text"), n.get("content-desc")) if w]
            with open("%s/passkey-check-%s.txt" % (OUT, title.split()[0].lower()), "w") as f:
                f.write("\n".join(words) + "\n")
            adb("shell", "input", "text", pin)
            key(66)
        return sheet is not None

    adb("shell", "locksettings", "clear", "--old", pin)
    launch()
    go(BASE + "/passkey")
    asked("/passkey")
    served.clear()
    try:
        tap(middle(see("page", text="make")))
        check("a page making a passkey is asked to save it in Project B", see("shell", text="Save a passkey for localhost in Project B?") is not None)
        shot("passkey-save")
        answer(see("shell", text="Save"))
        check("with no screen lock, Save says to set one", see("shell", text="Set a screen lock first") is not None)
        shot("passkey-no-screen-lock")
        answer(see("shell", text="Close"))
        check("and the page is refused", asked("/said?make=" + urllib.parse.quote("refused NotAllowedError")), str(served))

        adb("shell", "locksettings", "set-pin", pin)
        check("a PIN is set for the run", until(locked) is not None, adb("shell", "locksettings", "get-disabled", "--old", pin))
        served.clear()
        tap(middle(see("page", text="make")))
        answer(see("shell", text="Save"))
        check("Save brings Android's own check, named for saving", check_person("Save your passkey"))
        check("the PIN makes the passkey, and the page reads its transports, algorithm and key", asked("/said?make=" + urllib.parse.quote("made hybrid,internal -7 key")), str(served))

        served.clear()
        tap(middle(see("page", text="use")))
        row = until(lambda: first(lambda: find("shell", text=lambda t: t.startswith("Ada")), lambda: find("shell", label=lambda l: l.startswith("Ada"))), 20)
        check("signing in shows the passkey here as a row, under the site", row is not None and first(lambda: find("shell", text="Sign in to localhost"), lambda: find("shell", label=starts("Sign in to localhost"))) is not None)
        shot("passkey-own")
        answer(row)
        check("a tap on it brings the check, named for using", check_person("Use your passkey"))
        check("and the PIN signs in: the page gets its user handle", asked("/said?use=" + urllib.parse.quote("used ada")), str(served))

        served.clear()
        tap(middle(see("page", text="use")))
        answer(until(lambda: first(lambda: find("shell", text=lambda t: t.startswith("Ada")), lambda: find("shell", label=lambda l: l.startswith("Ada"))), 20))
        until(lambda: system_node(text="Use your passkey"), 20)
        # Android 10 asks for the PIN on a screen with the keyboard up, and the first back
        # only puts the keyboard away.
        for _ in range(2):
            key(4)
            if until(lambda: system_node(text="Use your passkey") is None, 3):
                break
        check("the back key at the check refuses the page", asked("/said?use=" + urllib.parse.quote("refused NotAllowedError")), str(served))
    finally:
        adb("shell", "locksettings", "clear", "--old", pin)
        check("the PIN is cleared after the run", until(lambda: "true" in adb("shell", "locksettings", "get-disabled").lower()) is not None, adb("shell", "locksettings", "get-disabled"))
    go(BASE + "/a")
    asked("/a")


def passkey_wait():
    """A passkey's step takes no press in its first half second, in both Mobile shells
    (sdk/question.js, Wait.kt): taps where Save comes, one straight after another from the moment
    the page asks, leave its question as it is, and a calm one then answers it."""
    title = "Save a passkey for localhost in Project B?"
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        try:
            launch()
            go(BASE + "/passkey-one")
            make = middle(see("page", text="make"))
            tap(make)
            save = middle(see_named("shell", "Save"))
            key(4)
            check(shell + ": Back refuses a passkey's question", asked("/said?make=" + urllib.parse.quote("refused NotAllowedError")), str(served))
            time.sleep(1)
            served.clear()
            longest, count = quick_taps(save, 2, first=make)
            time.sleep(1)
            up, told = named("shell", title) is not None, named("shell", "Set a screen lock first") is not None
            shot("passkey-wait-" + shell)
            check(shell + ": taps where Save comes, one straight after another as it comes, leave a passkey's question as it is",
                  up and not told and not [p for p in served if p.startswith("/said?make=")] and longest < 500 and count > 4,
                  "%d taps, %d ms apart at most; still up %s, answered %s, %s" % (count, longest, up, told, served))
            if up:
                answer(see_named("shell", "Save"))
                check(shell + ": and a calm one then answers it", until(lambda: named("shell", "Set a screen lock first"), 10) is not None)
                answer(see_named("shell", "Close"))
        except TimeoutError:
            stopped_here("passkey_wait", "passkey-wait-" + shell)
            raise
        finally:
            use_shell("")
            adb("shell", "am", "force-stop", PACKAGE)


def scans_a_code():
    """Scan QR code (docs/passkeys.md, A computer's QR code, scanned on Android), in both phone
    shells. The menu's row opens the scanner, which asks for the camera the first time. A code
    is typed in with its Enter, as a hand-held scanner types one: what a real camera reads is
    not something an emulator can show. The panel says what each code holds, and nothing
    happens before a press: an address opens in a new tab, a phone number in the dialer, and a
    Wi-Fi network in Android's own question, its password nowhere on the screen. A computer's
    passkey code asks for Nearby devices on Android 12 and later: a no says what to do, and a
    yes brings the sheet that looks for the computer, which the back key ends. The computer
    itself needs a real phone's Bluetooth."""
    # Its key is a true point of the curve, as the engine reads it; no computer holds it.
    computer = "FIDO:/065915856528344706988414377066158568188019158804156146138044907528874302198829127798400000001342281410000000000000000000056294995342131200000285231153922107096654083076"
    sdk = int(adb("shell", "getprop", "ro.build.version.sdk"))
    bluetooth = "android.hardware.bluetooth" in adb("shell", "pm", "list", "features")
    # "Night mode: no", as the device was.
    night = adb("shell", "cmd", "uimode", "night").split(":")[-1].strip()
    asked_for = ["android.permission.CAMERA"] + (["android.permission.BLUETOOTH_ADVERTISE", "android.permission.BLUETOOTH_CONNECT"] if sdk >= 31 else [])

    def fresh():
        for permission in asked_for:
            adb("shell", "pm", "revoke", PACKAGE, permission)
            adb("shell", "pm", "clear-permission-flags", PACKAGE, permission, "user-set", "user-fixed")

    def scanner():
        """The scanner in front and able to see, its question about the camera answered."""
        front = in_front_now()
        if "GrantPermissions" in front:
            allow = first(lambda: system_button("While using the app", 2), lambda: system_button("Allow", 2))
            if allow is not None:
                tap(middle(allow))
            return None
        return "ScanActivity" in front and "android.permission.CAMERA: granted=true" in adb("shell", "dumpsys", "package", PACKAGE)

    def scan(text):
        """Opens the scanner from the menu and gives it a code holding text."""
        menu("Scan QR code")
        until(scanner, 40)
        until(lambda: system_node(text="Point your camera at a QR code"), 20)
        adb("shell", "input", "text", shlex.quote(text))
        key(66)

    def said(text, timeout=20):
        return until(lambda: system_node(text=text), timeout)

    def screen():
        return screen_xml()

    def computer_sheet(title, timeout=30):
        """The sheet of no tab, by its title: the native shell's own, or the web shell's page."""
        return until(lambda: first(lambda: system_node(text=title), lambda: system_node(label=title)), timeout)

    try:
        for shell in ("mwshell", "mkshell"):
            fresh()
            use_shell(shell)
            launch()
            go(BASE + "/a")
            asked("/a")
            menu("Scan QR code")  # does: scan.code
            check("%s: the menu's Scan QR code opens the scanner, once Android's question about the camera is answered" % shell, until(scanner, 40) is not None, in_front_now())
            check("%s: with nothing read it says what to do" % shell, said("Point your camera at a QR code") is not None)
            time.sleep(3)
            shot("scan-%s-empty" % shell)
            # The frame's left edge, 116dp from the middle, at three heights: the camera's picture
            # is dimmed on its outer side alone.
            w, h = (int(n) for n in re.findall(r"(\d+)x(\d+)", adb("shell", "wm", "size"))[-1])
            edge = w // 2 - 116 * int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) // 160
            sides = [(sum(pixel_at(edge + 20, y)), sum(pixel_at(edge - 20, y))) for y in (h // 3 - 120, h // 3, h // 3 + 120)]
            check("%s: the camera shows clear inside the frame and dimmed around it" % shell, any(inside > outside * 1.6 for inside, outside in sides), str(sides))
            adb("shell", "input", "text", shlex.quote("http://" + BASE + "/b"))
            key(66)
            served.clear()
            opens = said("Open")
            check("%s: an address: its site, and Open" % shell, opens is not None and host(BASE) in screen())
            shot("scan-%s-address" % shell)
            check("%s: nothing opens before the press" % shell, not any(s.startswith("/b") for s in served), str(served))
            tap(middle(opens))
            check("%s: Open opens it in a new tab" % shell, asked("/b") and until(in_front, 10) is not None, str(served))

            if shell == "mkshell":
                # The scanner is one for both shells: what else a code holds, once.
                scan("tel:+15550100")
                opens = said("Call")
                check("a phone number is its own title, with Call", opens is not None and system_node(text="+15550100") is not None and system_node(text="Phone number") is not None)
                shot("scan-phone-number")
                tap(middle(opens))
                check("and Call opens the dialer", until(lambda: "dialer" in in_front_now().lower(), 10) is not None, in_front_now())
                launch()
                scan("sms:+15550100")
                check("a link for another app names it", said("Open app") is not None and until(lambda: system_node(text=lambda w: w.startswith("Opens in ") and w != "Opens in another app"), 5) is not None)
                shot("scan-another-app")
                key(4)
                scan("WIFI:T:WPA;S:Corner Cafe;P:copper-lantern;;")
                joins = said("Join network" if sdk >= 30 else "Copy password and open Wi-Fi")
                check("a Wi-Fi network is named, and its password is nowhere on the screen", joins is not None and "Corner Cafe" in screen() and "copper-lantern" not in screen())
                shot("scan-wifi")
                tap(middle(joins))
                check("its button brings Android's own question or Wi-Fi settings", until(lambda: "settings" in in_front_now().lower() and PACKAGE not in in_front_now(), 10) is not None, in_front_now())
                shot("scan-wifi-join")
                # Android's question, or its settings, would stay open behind the app.
                adb("shell", "am", "force-stop", "com.android.settings")
                launch()
                adb("shell", "cmd", "uimode", "night", "yes")
                scan("https://example.com/menu")
                check("the panel shows in dark", said("Open") is not None)
                shot("scan-dark")
                key(4)
                adb("shell", "cmd", "uimode", "night", night)

            scan(computer)
            signs = said("Sign in on your computer")
            check("%s: a computer's code is a passkey sign-in" % shell, signs is not None and "Passkey sign-in" in screen())
            shot("scan-%s-passkey" % shell)
            tap(middle(signs))
            if sdk >= 31:
                no = until(lambda: first(lambda: system_button("Don't allow", 1)), 20)
                check("%s: Android asks for Nearby devices after the first such code" % shell, no is not None, in_front_now())
                tap(middle(no))
                check("%s: a no says why, and what to do" % shell, computer_sheet("Project B can't use Bluetooth") is not None)
                shot("scan-%s-no-bluetooth" % shell)
                tap(middle(first(lambda: system_node(text="Close"), lambda: system_node(label="Close"))))
                scan(computer)
                tap(middle(said("Sign in on your computer")))

            if not bluetooth:
                # As on the Android 10 emulator.
                check("%s: a device with no Bluetooth says so" % shell, computer_sheet("This phone has no Bluetooth") is not None)
                shot("scan-%s-bluetooth-none" % shell)
                key(4)
                check("%s: the back key closes it" % shell, until(lambda: computer_sheet("This phone has no Bluetooth", 0) is None, 10) is not None and in_front())
                continue

            def connecting():
                # Nearby devices once more, and Bluetooth if the emulator has it off.
                allow = system_button("Allow", 1)
                if allow is not None:
                    tap(middle(allow))
                return computer_sheet("Connecting to your computer", 1)
            check("%s: a yes brings the sheet that looks for the computer" % shell, until(connecting, 40) is not None, in_front_now())
            shot("scan-%s-connecting" % shell)
            key(4)
            check("%s: the back key ends it" % shell, until(lambda: computer_sheet("Connecting to your computer", 0) is None, 10) is not None and in_front())
    finally:
        adb("shell", "cmd", "uimode", "night", night)
        use_shell("")
        # A question once answered isn't asked again: the next run is to see each.
        fresh()


def passwords_on_the_phone():
    """Saved passwords on a phone (docs/passwords.md): they come by sync, as a phone has no
    import. Another device (core/cmd/syncdevice) saves a login and turns sync on with a bucket
    on this Mac's sync server, choosing the passphrase; the phone joins the bucket with it,
    and the Passwords section's Passwords row opens a page that lists the login by site and username, with
    no password, and counts it. With no screen lock Show, on the login's row, says to set
    one. With a PIN set, Show brings Android's own check and the PIN shows the password; Copy,
    the check holding for the page, brings none and says the password was copied. Then
    filling (docs/password-autofill.md): on a sign-in page of this Mac's test site, a tap on
    the password field brings the login sync brought for that site as a chip over the foot
    of the page, and a tap on the chip fills the page's fields, with no check of the person. The PIN is cleared at the end, whatever happened: a lock left on
    stalls every other run."""
    pin = "1357"
    site, username, password, passphrase = "mail.example", "asha", "copper-lantern-42", "river meadow lantern copper"
    stopped = lambda: (adb("shell", "am", "force-stop", PACKAGE), until(lambda: PACKAGE + "_zygote" not in adb("shell", "ps", "-A", "-o", "NAME")))

    def locked():
        return "false" in adb("shell", "locksettings", "get-disabled", "--old", pin).lower()

    def check_person():
        """Android's own sheet for the check, and the PIN typed into it."""
        sheet = until(lambda: system_node(text="Show your password"), 20)
        if sheet is not None:
            adb("shell", "input", "text", pin)
            key(66)
        return sheet is not None

    folder = os.path.abspath(os.path.join(OUT, "passwords-syncserver"))
    shutil.rmtree(folder, ignore_errors=True)
    binaries = {}
    for name in ("syncserver", "syncdevice"):
        binaries[name] = os.path.abspath(os.path.join(OUT, name + "-bin"))
        subprocess.run(["go", "build", "-tags", "sqlite_fts5", "-o", binaries[name], "./cmd/" + name], cwd=os.path.join(ROOT, "core"), check=True)
    srv = subprocess.Popen([binaries["syncserver"], "-addr", "127.0.0.1:0", "-dir", folder], stdout=subprocess.PIPE, text=True)
    port = int(srv.stdout.readline().strip().rsplit(":", 1)[1])
    threading.Thread(target=lambda: [None for _ in srv.stdout], daemon=True).start()
    address = "https://127.0.0.1:%d/sync/passwords" % port
    adb("shell", "locksettings", "clear", "--old", pin)
    try:
        # Two logins: one for a site to list in Settings, one for this Mac's test site to fill.
        fill_user, fill_password = "filler@example.org", "fill-me-in-7"
        other = subprocess.run([binaries["syncdevice"], "-address", address, "-ca", os.path.join(folder, "ca.pem"), "-passphrase", passphrase,
                                "-login", "https://%s|%s|%s" % (site, username, password),
                                "-login", "http://%s|%s|%s" % (BASE, fill_user, fill_password)], capture_output=True, text=True, timeout=120)
        check("another device saves two logins and turns sync on with the bucket", "synced" in other.stdout, other.stdout[-300:] + other.stderr[-600:])
        adb("reverse", "tcp:%d" % port, "tcp:%d" % port)
        adb("shell", "mkdir", "-p", "/data/misc/keychain/certs-added")
        adb("push", os.path.join(folder, "ca.pem"), "/data/misc/keychain/certs-added/project-b-sync-test.0")
        # A start past the welcome first, as each part's is; then the app, stopped, reads the
        # device's CA folder again when the link starts it.
        launch()
        stopped()
        view_link("project-b://sync?address=" + urllib.parse.quote(address, safe=""))
        tap(middle(see("settings", text="Connect", timeout=30)))
        see("settings", text="Enter your sync passphrase", timeout=30)
        # The other way in, a backup code, can be scanned on a phone (docs/sync.md, "Backup
        # code"): the scanner's own screen opens over the app, asking for the camera the
        # first time, and the back key leaves it with nothing read. What it reads from a
        # code held up to a real camera is not something an emulator can show.
        tap(middle(see("settings", text="Use backup code instead")))
        tap(middle(see("settings", label="Scan QR code")))  # does: syncBackupScan
        # The scanner's screen comes in front first and asks for the camera from there, so
        # Android's question covers it a moment later: the question is answered whenever it
        # is the one in front, and the scanner counts as open once the app has the camera.
        def scanner():
            front = in_front_now()
            if "GrantPermissions" in front:
                # Android 11 and later ask "While using the app"; Android 10 asks "Allow".
                allow = first(lambda: system_button("While using the app", 2), lambda: system_button("Allow", 2))
                if allow is not None:
                    tap(middle(allow))
                return None
            return "CaptureActivity" in front and "android.permission.CAMERA: granted=true" in adb("shell", "dumpsys", "package", PACKAGE)
        check("Scan QR code, at the field's end, opens the scanner's own screen, once Android's question about the camera is answered",
              until(scanner, 40) is not None, in_front_now())
        # The camera takes a moment to start: then its picture shows, under the scanner's frame.
        time.sleep(4)
        shot("passwords-scanner")
        # A back key pressed while the camera is still starting can be lost (emu-37, once in
        # three runs): once more if the scanner is still in front.
        key(4)
        if until(lambda: "CaptureActivity" not in in_front_now(), 6) is None:
            key(4)
        check("the back key leaves the scanner, with the join step as it was and nothing read",
              until(lambda: in_front() and find("settings", text="Use the passphrase instead") is not None, 20) is not None, in_front_now())
        # A tap just after the scanner closes can do nothing: again until the step changes.
        for _ in range(3):
            back = find("settings", text="Use the passphrase instead")
            if back is not None:
                tap(middle(back))
            if until(lambda: find("settings", text="Enter your sync passphrase"), 8) is not None:
                break
        see("settings", text="Enter your sync passphrase", timeout=30)
        # The field, once Android reads the Dialog: its tree is empty while the Dialog comes in.
        tap(middle(until(lambda: next((n for n in screen_parts().get("settings", ET.Element("none")).iter("node") if n.get("class") == FIELD), None), 20)))
        type_text(passphrase)
        # As in sync_on_the_phone: with the keyboard up the tap may only put it away.
        for _ in range(3):
            button = find("settings", text="Turn on sync")
            if button is not None:
                tap(middle(button))
            if until(lambda: find("settings", text="Enter your sync passphrase") is None, 5):
                break
        check("the phone joins the bucket with the passphrase", until(lambda: find("settings", text="Sync now"), 60) is not None)

        # The link opened Settings at Sync, and back from there leaves Settings: from the
        # menu it opens at its list of sections, and Passwords is one.
        key(4)
        until(lambda: "settings" not in screen_parts())
        menu("Settings")
        # A row that opens a page is one button to Android, named by its label, where a row
        # of words is text: both are looked at.
        words = lambda: [w for n in screen_parts().get("settings", ET.Element("none")).iter("node") for w in (n.get("text"), n.get("content-desc")) if w]
        node = lambda test: next((n for n in screen_parts().get("settings", ET.Element("none")).iter("node") if test(n.get("text") or "") or test(n.get("content-desc") or "")), None)
        tap(middle(until(lambda: node(starts("Passwords")), 30)))
        # The list's row for the section starts "Passwords" too, and so does the section's
        # heading: Passkeys shows once inside, and the row is the one that takes a tap.
        inside = until(lambda: node(starts("Passkeys")), 30)
        row = next((n for n in screen_parts().get("settings", ET.Element("none")).iter("node") if n.get("clickable") == "true" and ((n.get("text") or "").startswith("Passwords") or (n.get("content-desc") or "").startswith("Passwords"))), None)
        check("Passwords is a section on a phone, with its Passwords row", inside is not None and row is not None, words()[:60])
        shot("passwords-row")
        tap(middle(row))
        # The login sync brought: a run may still be bringing it as the page opens.
        listed = until(lambda: node(starts(site)), 60)
        said = words()
        check("its page lists the login sync brought, by its site and username, with no password, and counts it",
              listed is not None and any(username in t for t in said) and "2 saved" in said and not any(password in t for t in said) and any(t.startswith("Sealed for this profile; your sync server can't read them.") and "your screen lock" in t for t in said), said[:60])
        shot("passwords-list")
        half_typed("Passwords search", see("settings", kind=FIELD), starts("No saved password matches"))
        for _ in range(5):
            key(67)
        key(4)
        until(lambda: node(starts(site)))
        show = "Show the password for " + site
        tap(middle(see_named("settings", show)))  # does: passwordShow
        check("with no screen lock, Show says to set one", until(lambda: settings_text("Set a screen lock on this device to show passwords"), 20) is not None)
        shot("passwords-no-screen-lock")

        adb("shell", "locksettings", "set-pin", pin)
        check("a PIN is set for the run", until(locked) is not None, adb("shell", "locksettings", "get-disabled", "--old", pin))
        tap(middle(see_named("settings", show)))
        check("with one, Show brings Android's own check", check_person())
        check("and the PIN shows the password", until(lambda: settings_text(password), 20) is not None)
        shot("passwords-shown")
        tap(middle(see_named("settings", "Copy the password for " + site)))  # does: passwordCopy
        copied = until(lambda: settings_text("Password copied"), 20)
        check("Copy, the check holding for the page, says the password was copied and brings no second check",
              copied is not None and system_node(text="Show your password") is None)

        # Filling, with the PIN still set: a fill asks for no check.
        launch()
        go(BASE + "/login")
        asked("/login")
        served.clear()
        inputs = until(lambda: [n for n in screen_parts().get("page", ET.Element("none")).iter("node") if n.get("class") == FIELD] or None, 20) or []
        check("the sign-in page shows its two fields", len(inputs) == 2, len(inputs))
        tap(middle(inputs[1]))
        chip = until(lambda: first(lambda: find("shell", text=fill_user), lambda: find("shell", label=fill_user)), 20)
        check("a tap on the password field brings the site's login as a chip, outside the page", chip is not None,
              [w for n in screen_parts().get("shell", ET.Element("none")).iter("node") for w in (n.get("text"), n.get("content-desc")) if w][:40])
        shot("passwords-fill-chip")
        # The bar is there for the keyboard, as Chrome's accessory: the back key takes the
        # keyboard down and the bar with it, and a tap in the field brings both back.
        chip_now = lambda: first(lambda: find("shell", text=fill_user), lambda: find("shell", label=fill_user))
        if until(keyboard_shown, 10):
            time.sleep(1.2)
            key(4)
            check("the back key takes the keyboard down and the bar of logins with it",
                  until(lambda: not keyboard_shown(), 10) and until(lambda: chip_now() is None, 10) is not None)
            tap(middle(inputs[1]))
            check("and a tap in the field brings them back", until(chip_now, 20) is not None and until(keyboard_shown, 10))
        else:
            check("a tap on the password field brings the keyboard up", False)
        # A tap in the bar's first half second is no pick; and the chip is tapped where it
        # is once the keyboard has stopped moving the bar, as a finger taps: down a moment,
        # in which the keyboard goes and the bar with it.
        time.sleep(0.8)
        chip = still(lambda: first(lambda: find("shell", text=fill_user), lambda: find("shell", label=fill_user)))
        finger(middle(chip))
        check("a tap on the chip fills the username and the password into the page", asked("/said?filled=" + urllib.parse.quote(fill_user + " " + fill_password)), str(served))
        check("and nothing asked for the PIN", system_node(text="Show your password") is None)
        shot("passwords-filled")

        # Saving: a sign-in typed with a login that isn't saved, on a page whose form goes
        # through. Once the tab has gone on, the shell's sheet asks; Save keeps the login,
        # which the sign-in page's chips then offer and fill.
        save_user, save_password = "saver@example.org", "save-me-in-9"
        fields = lambda: until(lambda: [n for n in screen_parts().get("page", ET.Element("none")).iter("node") if n.get("class") == FIELD] or None, 20) or []
        go(BASE + "/onward")
        asked("/onward")
        tap(middle(fields()[0]))
        until(keyboard_shown, 10)
        type_text(save_user)
        # The page may have moved under the keyboard: its fields are read again.
        tap(middle(fields()[1]))
        time.sleep(1)
        type_text(save_password)
        # Android 10's keyboard once made it "saver@example.orgs" as the focus moved on, and the
        # page saved what it held: the username is read back, and typed again from empty.
        if fields()[0].get("text") != save_user:
            tap(middle(fields()[0]))
            adb("shell", "input", "keyevent", "123", *["67"] * (len(save_user) + 10))
            type_text(save_user)
            tap(middle(fields()[1]))
            time.sleep(1)
        served.clear()
        tap(middle(see("page", text="Go on")))
        check("the sign-in's button sends its form, and the tab goes on", asked("/signed-in"), str(served))
        sheet = until(lambda: named("shell", "Save password?"), 30)
        words = [w for n in screen_parts().get("shell", ET.Element("none")).iter("node") for w in (n.get("text"), n.get("content-desc")) if w]
        check("once the page has loaded, the shell's sheet asks to save, with the username", sheet is not None and save_user in words, words[:40])
        check("and the typed password is nowhere in the shell", not any(save_password in w for w in words))
        shot("passwords-save-sheet")
        answer(see("shell", text="Save"))  # does: passwordSaveAnswer
        check("Save takes the sheet away", until(lambda: named("shell", "Save password?") is None, 20) is not None)
        go(BASE + "/login")
        asked("/login")
        served.clear()
        tap(middle(fields()[1]))
        chip = until(lambda: first(lambda: find("shell", text=save_user), lambda: find("shell", label=save_user)), 20)
        check("the saved login is a chip at the site's sign-in", chip is not None,
              [w for n in screen_parts().get("shell", ET.Element("none")).iter("node") for w in (n.get("text"), n.get("content-desc")) if w][:40])
        time.sleep(0.8)
        chip = still(lambda: first(lambda: find("shell", text=save_user), lambda: find("shell", label=save_user)))
        shot("passwords-saved-chip")
        finger(middle(chip))
        check("and fills with the password that was saved", asked("/said?filled=" + urllib.parse.quote(save_user + " " + save_password)), str(served))
        shot("passwords-saved-filled")

        # The site's saved passwords from the site sheet (docs/password-autofill.md, "The key,
        # its panel and editing"): this site has two now. The site button is "Not secure ·
        # Site settings" on the test server's http page.
        shell_words = lambda: [w for n in screen_parts().get("shell", ET.Element("none")).iter("node") for w in (n.get("text"), n.get("content-desc")) if w]
        shell_node = lambda test: next((n for n in screen_parts().get("shell", ET.Element("none")).iter("node") if test(n.get("text") or "") or test(n.get("content-desc") or "")), None)
        key(4)
        until(lambda: not keyboard_shown(), 10)
        tap(middle(see("shell", label=lambda label: (label or "").endswith("Site settings"))))
        passwords_row = until(lambda: shell_node(starts("Passwords")), 20)
        check("the site sheet has a Passwords row with the site's count", passwords_row is not None and "Passwords 2" in shell_words(), shell_words()[:40])
        shot("passwords-site-sheet")
        tap(middle(passwords_row))  # does: sitePasswordsList
        listed = until(lambda: named("shell", "Passwords for " + BASE), 20)
        said = shell_words()
        check("which opens the site's passwords as a sheet, a row each, with no password",
              listed is not None and fill_user in said and save_user in said and not any(fill_password in w or save_password in w for w in said), said[:40])
        shot("passwords-site-list")
        tap(middle(see_named("shell", "Show the password for " + fill_user)))  # does: sitePasswordShow
        check("Show there brings Android's own check", check_person())
        check("and the PIN shows the password on its row", until(lambda: fill_password in shell_words(), 20) is not None, shell_words()[:40])
        shot("passwords-site-shown")
        key(4)
        check("the back key closes the sheet", until(lambda: named("shell", "Passwords for " + BASE) is None, 10) is not None)

        # A generated password at a sign-up: the Generate chip at its new password grows the
        # bar into the kinds, and a tap on one fills the password and its confirm field.
        go(BASE + "/create-account")
        asked("/create-account")
        served.clear()
        tap(middle(fields()[1]))
        chip = until(lambda: named("shell", "Generate password"), 20)
        check("a tap on a sign-up's new password brings a Generate chip", chip is not None, shell_words()[:40])
        time.sleep(0.8)
        finger(middle(still(lambda: named("shell", "Generate password"))))  # does: passwordGenerate
        kind = until(lambda: shell_node(lambda t: t.endswith("abc 123")), 20)
        check("a tap on it grows the bar into the kinds, each with its tag", kind is not None and any(w.endswith("easy") for w in shell_words()), shell_words()[:40])
        shot("passwords-generate")
        time.sleep(0.8)
        finger(middle(still(lambda: shell_node(lambda t: t.endswith("abc 123")))))  # does: passwordGeneratePick
        check("a tap on a kind fills the new password and its confirm field with it", asked("/said?generated=20"), str(served))
        check("and nothing asked for the PIN", system_node(text="Show your password") is None)
        shot("passwords-generated")
    except TimeoutError:
        stopped_here("passwords_on_the_phone")
        raise
    finally:
        adb("shell", "locksettings", "clear", "--old", pin)
        check("the PIN is cleared after the run", until(lambda: "true" in adb("shell", "locksettings", "get-disabled").lower()) is not None, adb("shell", "locksettings", "get-disabled"))
        srv.terminate()
        adb("reverse", "--remove", "tcp:%d" % port)
        adb("shell", "rm", "-f", "/data/misc/keychain/certs-added/project-b-sync-test.0")
        # The scanner was allowed the camera: taken back, as a reinstall over the app can
        # keep the grant, and a later run would then see no question about it.
        adb("shell", "pm", "revoke", PACKAGE, "android.permission.CAMERA")


def the_page_renderer_dies():
    # With every app's log open to it, as adb grants on a phone we develop on, its report
    # holds the killed renderer's own lines, and its app sections the app's alone. Granted
    # before the start: Android ends an app that gets READ_LOGS, which gives it the log group.
    adb("shell", "pm", "grant", PACKAGE, "android.permission.READ_LOGS")
    try:
        page_renderer_dies()
    finally:
        # Taken back whatever the steps did, as a later part would otherwise meet Android's
        # question about the log, over its own screen (both emulators, 2026-12-02).
        adb("shell", "pm", "revoke", PACKAGE, "android.permission.READ_LOGS")


def allow_every_log(timeout):
    """From Android 13 an app that reads every app's log asks the person first, once a run:
    the report gathers the log as it is made, when Details opens it."""
    if int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0) >= 33:
        consent = system_button("Allow one-time access", timeout)
        if consent is not None:
            tap(middle(consent))


def page_renderer_dies():
    launch()
    go(BASE + "/a")
    asked("/a")
    # The page shown, not only asked for: a new tab starts its renderer only as it loads, so
    # a kill between the request and the commit left a crashed tab with no address, which
    # Reload can't bring back (Android 10, 0.2.95's candidate).
    see("page", label="to b")
    # Every renderer but the shell's, the first: content may keep a spare one, and killing
    # only the newest then killed the spare, and the page never crashed (a flake on emu-37).
    before = renderers()
    for pid in before[1:]:
        adb("shell", "kill", "-9", str(pid))
    marked = status(url("/a"), "Crashed")
    check("a page whose renderer died is marked Crashed, and the app lives", marked and alive(),
          "marked %s, alive %s, renderers %s killed %s now %s" % (bool(marked), alive(), before, before[1:], renderers()))
    shot("16-after-page-renderer-kill")
    # Its report says how it ended: content's word for a renderer that died while in use, and
    # the page's whole address, as the person reads a report before choosing whom to send it
    # to. Before, it said "exited abnormally" (Sudipta's page crash on Google, 2026-11-26).
    # The notice's Details opens it in the Report tab, whose Save report keeps it in Downloads
    # (docs/crash-and-error-reports.md).
    reports = lambda: set(re.findall(r"project-b-report-[\w.-]+\.txt", adb("shell", "ls", "/sdcard/Download/")))
    had = reports()
    # Not the moment it is drawn: a tap that quick did nothing (2026-12-28).
    time.sleep(1)
    tap(middle(until(lambda: first(lambda: find("shell", text="Details"), lambda: find("shell", label="Details")))))
    allow_every_log(10)
    in_report = lambda words: first(lambda: find("page", text=words), lambda: find("page", label=words))
    check("the crashed page's Details opens the Report tab, which says nothing has been sent",
          until(lambda: in_report("This is everything the report holds. Nothing has been sent."), 20) is not None)
    tap(middle(until(lambda: in_report("Save report"), 10)))
    # Saved, the report is made again, and the log read again if Android asks once more.
    allow_every_log(3)
    saved = until(lambda: (reports() - had) or None, 20)
    report = until(lambda: adb("shell", "cat", "/sdcard/Download/" + sorted(saved)[-1]) or None, 10) if saved else None
    for left in saved or ():
        delete_shared(left)
    children = (report or "").split("== Processes that crashed (crashes.log)")[-1].split("\n==")[0]
    check("a page crash's report says the renderer ended while in use, with its page's address",
          any("renderer ended while in use" in l and l.endswith(", " + url("/a")) for l in children.splitlines()),
          children.strip()[-400:] or "no report saved")
    section = lambda title: (report or "").split("== " + title)[-1].split("\n==")[0] if "== " + title in (report or "") else ""
    ended = section("The children that crashed in this run")
    killed = before[1:]
    check("with READ_LOGS granted, it has the killed renderer's own lines, by its pid",
          any(re.search(r"\(\s*%d\):" % pid, ended) for pid in killed), ended.strip()[:400] or "no such section")
    system = adb("shell", "pidof", "system_server").strip()
    own = section("The app's log, its end")
    check("and its app's log holds the app's lines alone, none of Android's own",
          own.strip() != "" and system != "" and not re.search(r"\(\s*%s\):" % system, own), "system_server is %s" % system)
    # The Report tab's ← brings the crashed page back.
    tap(middle(first(lambda: find("page", label="Back"), lambda: find("page", text="Back"))))
    status(url("/a"), "Crashed")
    served.clear()
    menu("Reload")
    check("reload recovers after a crash", asked("/a"), str(served))
    shot("17-reloaded-after-crash")


def desktop_site_both_ways():
    """Desktop site, as Chrome on Android's (docs/desktop-site.md): from the menu, the page
    loads again with the desktop user agent, its client hints not mobile, laid out at a
    desktop width though its viewport asks for the device's; another page of the site, and
    the site after a restart, load so too; pressed again, back to the phone's width, which
    the site then keeps. The item is a checkbox, checked while the page is desktop, in the
    web Mobile shell and the native one."""
    def report(page, since):
        """The page's newest layout report since served[since], as (width, mobile)."""
        def newest():
            got = [p for p in served[since:] if p.startswith("/layout-width?p=" + page + "&")]
            return got[-1] if got else None
        r = until(newest, 20)
        if r is None:
            return None, None
        q = urllib.parse.parse_qs(urllib.parse.urlsplit(r).query)
        return int(q["w"][0]), q["m"][0]

    def load(path, page):
        since = len(served)
        go(BASE + path)
        return report(page, since)

    def desktop_item(checkable):
        """The menu's Desktop site node: by its name or its words, as a web item may carry
        either, and the checkable one when there is one."""
        view = screen_parts().get("shell")
        named = [n for n in (view.iter("node") if view is not None else ())
                 if "Desktop site" in (n.get("content-desc"), n.get("text"))]
        able = [n for n in named if n.get("checkable") == "true"]
        return (able or ([] if checkable else named) or [None])[0]

    def item(checked, picture):
        """The menu's Desktop site, checked or not, the menu then closed with the back key. A
        web shell's item is read with TalkBack on, as Chromium fills a page's checkable and
        checked in only for a screen reader (talkback_states); off again on every way out.
        An emulator without TalkBack, as the Android 10 one, reads the native item alone."""
        for _ in range(3):
            press("Menu")
            if until(lambda: find("shell", label="Desktop site"), 5) is not None:
                break
        shot(picture)
        web = asked_shell != "mkshell"
        if web and "talkback" not in adb("shell", "pm", "list", "packages", "com.google.android.marvin.talkback"):
            print("note: the web item's check not read: this emulator has no TalkBack", flush=True)
            key(4)
            return True, None
        try:
            if web:
                # As talkback_states: TalkBack takes some seconds to start, and Chromium to hear it.
                talkback(True)
                time.sleep(8)
            node = until(lambda: desktop_item(True), 30 if web else 5)
            if node is None:
                node = desktop_item(False)
                # What Android read, to tell an app's missing state from the test's wrong node.
                with open(OUT + "/" + picture + ".xml", "w") as f:
                    f.write(screen_xml())
        finally:
            if web:
                talkback(False)
        ok = node is not None and node.get("checkable") == "true" and node.get("checked") == checked
        key(4)
        until(lambda: find("shell", label="Desktop site") is None, 5)
        return ok, None if node is None else (node.get("checkable"), node.get("checked"))

    use_shell("")
    launch()
    phone, mobile = load("/vw", "vw")
    check("a phone page is laid out at the phone's width, its client hints mobile", phone is not None and phone < 600 and mobile == "true", "width %s, mobile %s" % (phone, mobile))
    ok, got = item("false", "17e-desktop-site-menu-off")
    check("the menu has Desktop site, a checkbox, not checked", ok, "checkable, checked: %s" % (got,))

    since, agents_at = len(served), len(agents)
    menu("Desktop site")
    width, mobile = report("vw", since)
    asked_as = [a for p, a in zip(served[since:], agents[agents_at:]) if p == "/vw"]
    check("Desktop site loads the page again at a desktop width, its client hints not mobile",
          width is not None and width >= 980 and mobile == "false", "width %s, mobile %s" % (width, mobile))
    check("with the desktop user agent", asked_as and "X11; Linux x86_64" in asked_as[-1] and "Mobile" not in asked_as[-1], asked_as[-1:] )
    shot("17c-desktop-site-on")
    ok, got = item("true", "17f-desktop-site-menu-on")
    check("the item is checked while the page is desktop", ok, "checkable, checked: %s" % (got,))

    # The site's sheet has its row, On.
    lock = until(lambda: find("shell", label=lambda l: (l or "").endswith("Site settings")), 10)
    if lock is not None:
        tap(middle(lock))
    row = until(lambda: first(lambda: find("shell", label="Desktop site"), lambda: find("shell", text="Desktop site")), 10) if lock is not None else None
    if row is None:
        with open(OUT + "/17g-desktop-site-sheet.xml", "w") as f:
            f.write(screen_xml())
    shot("17g-desktop-site-sheet")
    check("the site's sheet has a Desktop site row", row is not None)
    key(4)
    until(lambda: find("shell", label="Desktop site") is None, 5)
    width, mobile = load("/other-vw", "other")
    check("another page of the site loads desktop too", width is not None and width >= 980 and mobile == "false", "width %s, mobile %s" % (width, mobile))

    # The native Mobile shell, after a restart: the site still desktop, and its item checked.
    use_shell("mkshell")
    launch()
    width, mobile = load("/vw", "vw")
    check("after a restart the site still loads desktop", width is not None and width >= 980 and mobile == "false", "width %s, mobile %s" % (width, mobile))
    ok, got = item("true", "17h-desktop-site-native-menu-on")
    check("the native shell's menu has Desktop site, checked", ok, "checkable, checked: %s" % (got,))
    since = len(served)
    menu("Desktop site")
    width, mobile = report("vw", since)
    check("Desktop site again loads the page at the phone's width", width is not None and width < 600 and mobile == "true", "width %s, mobile %s" % (width, mobile))
    shot("17d-desktop-site-off")
    width, mobile = load("/other-vw", "other")
    check("and the site stays so", width is not None and width < 600 and mobile == "true", "width %s, mobile %s" % (width, mobile))
    use_shell("")


def a_page_ended_in_the_background():
    """A page whose renderer Android ends while the app is in the background, as it ends a
    background app's renderers for memory, is no crash: back in front, it loads again by
    itself where it was scrolled, its field holding what was typed, with no Crashed on the
    bar, as Chrome's does (page_tab.cc; a Samsung A55's report, 2026-12-09). One that dies
    with its page in front is still Crashed (the_page_renderer_dies)."""
    launch()
    go(BASE + "/held")
    asked("/held")
    tap(middle(see("page", kind=FIELD)))
    see("page", kind=FIELD, focused="true")
    type_text("kept")
    see("page", kind=FIELD, text="kept")
    left, top, right, bottom = box(see("page"))
    across, high = (left + right) // 2, bottom - top
    served.clear()
    adb("shell", "input", "swipe", str(across), str(top + high * 3 // 4), str(across), str(top + high // 4), "300")
    asked("/moved")
    # Settled: the fling over, and a second more, as content keeps a page's scroll in its
    # history entry a moment after it stops (RenderFrameImpl's delayed state sync).
    settled = lambda: (lambda n: time.sleep(1) or len(served) == n)(len(served))
    until(settled, 10)
    time.sleep(2)
    # Home, then its page's renderers ended as Android ends them: every one but the shell's.
    key(3)
    until(lambda: not in_front(), 10)
    before = renderers()
    served.clear()
    for pid in before[1:]:
        adb("shell", "kill", "-9", str(pid))
    ended = until(lambda: not set(before[1:]) & set(renderers()), 10) is not None
    check("in the background, its page's renderer ends, and the app lives, loading nothing till it's back",
          ended and alive() and asked("/held", 3) is None,
          "renderers %s killed %s now %s, asked %s" % (before, before[1:], renderers(), served))
    # Back in front, as from its icon.
    adb("shell", "am", "start", "-W", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER",
        "-n", PACKAGE + "/" + ACTIVITY)
    check("back in front, the page loads again by itself", asked("/held", 20), str(served))
    # Its second word, after scroll restoration, which may come after the load.
    said = until(lambda: ([s for s in served if s.startswith("/state?")][1:] or [None])[0], 15)
    state = urllib.parse.parse_qs(urllib.parse.urlsplit(said or "").query)
    check("where it was scrolled, its field still holding what was typed",
          int(state.get("y", ["0"])[0]) > 0 and state.get("v", [""])[0] == "kept", said or "it never said")
    check("with no Crashed on the bar", status(url("/held"), "Crashed") is None)
    shot("17b-reloaded-after-background-kill")


def a_failed_load_has_details():
    """A page that can't load, a port nothing listens on, gets Details on its notice, which
    opens its report: the error, and the net log's own account of the request
    (docs/crash-and-error-reports.md)."""
    launch()
    # Port 81, on which nothing listens: Chromium blocks 9, as it does other well-known ports,
    # and its error is then ERR_UNSAFE_PORT, not a refused connection.
    go("http://127.0.0.1:81/refused")
    check("a refused load shows its notice, with Details",
          until(lambda: first(lambda: find("shell", text="Details"), lambda: find("shell", label="Details")), 20) is not None)
    tap(middle(first(lambda: find("shell", text="Details"), lambda: find("shell", label="Details"))))
    in_report = lambda words: first(lambda: find("page", text=lambda t: words in (t or "")), lambda: find("page", label=lambda t: words in (t or "")))
    check("its report names the error, and has the net log's account of the request",
          until(lambda: (in_report("ERR_CONNECTION_REFUSED") is not None and in_report("URL_REQUEST") is not None) or None, 30) is not None)
    shot("16a-failed-load-report")


class LyingDNS:
    """A DNS server on this Mac that answers every name under suffix with 127.0.0.1, where
    nothing listens on 443, and any other with no address; the emulator's own lookups go to
    it while it runs, by a nat rule. It keeps the names it was asked. As a network whose DNS
    blocks or lies does, which Secure DNS is there to get round."""

    def __init__(self, suffix):
        self.suffix, self.asked = suffix, []
        self.sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        self.sock.bind(("127.0.0.1", 0))
        self.port = self.sock.getsockname()[1]
        threading.Thread(target=self.serve, daemon=True).start()
        self.rule = ["-t", "nat", "OUTPUT", "-p", "udp", "--dport", "53", "-j", "DNAT", "--to-destination", "10.0.2.2:%d" % self.port]
        adb("shell", "iptables", self.rule[0], self.rule[1], "-A", *self.rule[2:])

    def serve(self):
        while True:
            try:
                q, addr = self.sock.recvfrom(512)
            except OSError:
                return
            labels, i = [], 12
            while i < len(q) and q[i]:
                labels.append(q[i + 1:i + 1 + q[i]].decode("ascii", "replace"))
                i += 1 + q[i]
            name, qtype = ".".join(labels).lower(), struct.unpack(">H", q[i + 1:i + 3])[0]
            self.asked.append(name)
            lies = name == self.suffix or name.endswith("." + self.suffix)
            answer = b""
            if lies and qtype == 1:
                answer = b"\xc0\x0c" + struct.pack(">HHIH", 1, 1, 5, 4) + bytes([127, 0, 0, 1])
            flags = 0x8180 if lies else 0x8183
            self.sock.sendto(q[:2] + struct.pack(">HHHHH", flags, 1, 1 if answer else 0, 0, 0) + q[12:i + 5] + answer, addr)

    def close(self):
        adb("shell", "iptables", self.rule[0], self.rule[1], "-D", *self.rule[2:])
        self.sock.close()


def http3_off_for_a_site():
    """A site with HTTP/3 off goes through the app's tunnel (docs/http3.md), and only it, on
    the phone as on the desktop: the tunnel is in libcore.so and the engine's proxy config the
    same. The tunnel looks a name up through the engine, with the profile's Secure DNS, never
    the phone's own DNS, which here lies about h3off.test, answering 127.0.0.1, where nothing
    listens on 443. With Secure DNS Off, the engine's lookup is the phone's: the tunnel gets
    the lie and its connection is refused, ERR_TUNNEL_CONNECTION_FAILED, which only a load
    through the tunnel fails with. A site with HTTP/3 on goes direct, its name looked up and
    not found. With Secure DNS Secure, and a provider no one can reach, the phone's DNS is
    never asked for the site, and the tab shows the name's error, as a load without the
    tunnel does (docs/fragility.md, 2026-12-07)."""
    prefs = profile_json("prefs.json")
    sites = "/data/data/%s/%s/sites.json" % (PACKAGE, PROFILE)
    lying = LyingDNS("h3off.test")
    try:
        profile_file("prefs.json", {**prefs, "secureDns": "off"})
        adb("shell", "echo '%s' > %s" % (json.dumps({"https://h3off.test": {"http3": "off"}}), sites))
        launch()
        code = lambda c: first(lambda: find("shell", text=c), lambda: find("shell", label=lambda t: c in (t or "")))
        go("https://h3off.test/a")
        check("a site with HTTP/3 off goes through the app's tunnel", until(lambda: code("ERR_TUNNEL_CONNECTION_FAILED"), 30) is not None, shown_words("shell")[:300])
        go("https://media.h3off.test/b")
        check("and so does a host under its domain", until(lambda: code("ERR_TUNNEL_CONNECTION_FAILED"), 30) is not None, shown_words("shell")[:300])
        shot("native-failed-notice")
        # Direct, the name's lookup fails, or on an emulator with no network the engine says so
        # first; either way not the tunnel's error.
        go("https://direct.test/c")
        direct = until(lambda: first(lambda: code("ERR_NAME_NOT_RESOLVED"), lambda: code("ERR_INTERNET_DISCONNECTED")), 30)
        check("a site with HTTP/3 on goes direct, as before", direct is not None and "ERR_TUNNEL" not in shown_words("shell"), shown_words("shell")[:300])
        profile_file("prefs.json", {**prefs, "secureDns": "secure", "dnsProvider": "custom",
                                    "dnsCustom": "https://127.0.0.1:9/dns-query{?dns}"})
        adb("shell", "echo '%s' > %s" % (json.dumps({"https://h3off.test": {"http3": "off"}}), sites))
        launch()
        lying.asked.clear()
        go("https://secure.h3off.test/d")
        shown = until(lambda: first(lambda: code("ERR_NAME_NOT_RESOLVED"), lambda: code("ERR_TUNNEL_CONNECTION_FAILED")), 30)
        check("with Secure DNS Secure, the tunnel's lookup is the engine's: the phone's DNS isn't asked for the site",
              not [n for n in lying.asked if n.endswith("h3off.test")], str(lying.asked))
        check("and the tab shows the name's error, not the proxy's",
              shown is not None and code("ERR_NAME_NOT_RESOLVED") is not None and "ERR_TUNNEL" not in shown_words("shell"), shown_words("shell")[:300])
    finally:
        lying.close()
        adb("shell", "rm", "-f", sites)
        profile_file("prefs.json", prefs)
        adb("shell", "am", "force-stop", PACKAGE)


def a_renderer_check_fails():
    """A page's renderer that fails a CHECK, as content's chrome://checkcrash makes it, leaves a
    crash dump (crashpad, docs/crash-and-error-reports.md), and the crashed page's Details shows
    the dump's process, Chromium's message and the frames of the thread that crashed. Run once
    without crashpad, the dump's checks fail."""
    launch()
    go(BASE + "/a")
    asked("/a")
    see("page", label="to b")
    go("chrome://checkcrash")
    check("a page whose renderer fails a CHECK is marked Crashed, and the app lives",
          status(url("/a"), "Crashed") and alive())
    tap(middle(first(lambda: find("shell", text="Details"), lambda: find("shell", label="Details"))))
    in_report = lambda words: first(lambda: find("page", text=words), lambda: find("page", label=words))
    until(lambda: in_report("Save report"), 20)
    reports = lambda: set(re.findall(r"project-b-report-[\w.-]+\.txt", adb("shell", "ls", "/sdcard/Download/")))
    had = reports()
    tap(middle(in_report("Save report")))
    saved = until(lambda: (reports() - had) or None, 20)
    report = until(lambda: adb("shell", "cat", "/sdcard/Download/" + sorted(saved)[-1]) or None, 10) if saved else ""
    for left in saved or ():
        delete_shared(left)
    dumps = (report or "").split("== Crash dumps")[-1].split("\n==")[0] if "== Crash dumps" in (report or "") else ""
    check("its report has the crash dump, from the renderer, with Chromium's message",
          "Process: renderer" in dumps and "Check failed" in dumps, dumps.strip()[:600] or "no dump section")
    check("and the frames of the thread that crashed, each as module and offset",
          re.search(r"#00 0x[0-9a-f]+ \S+\.so\+0x[0-9a-f]+", dumps) is not None, dumps.strip()[:600])
    shot("16b-renderer-check-report")


def the_shell_renderer_dies():
    """It dies alone: the shell comes back, and the page stays."""
    launch()
    go(BASE + "/a")
    asked("/a")
    before = renderers()
    adb("shell", "kill", "-9", str(before[0]))
    # The shell's renderer gone and one there for it: content may hand the shell its spare,
    # already running, so a renderer new to the list isn't required (a flake on emu-37).
    again = until(lambda: before[0] not in renderers() and len(renderers()) > 0)
    check("the shell gets a new renderer, and the app lives", again and alive(),
          "new renderer %s, alive %s, renderers %s killed %s now %s" % (bool(again), alive(), before, before[0], renderers()))
    shot("17b-after-shell-renderer-kill")
    if not alive():
        return
    served.clear()
    menu("Reload")
    check("the shell works again after its renderer died", asked("/a"), str(served))


def the_gpu_process_dies():
    launch()
    go(BASE + "/a")
    asked("/a")
    privileged = lambda: {pid for pid, name in children() if "privileged" in name}
    before = privileged()
    for pid in before:
        adb("shell", "kill", "-9", pid)
    until(lambda: privileged() - before)
    shot("17c-after-gpu-kill")
    served.clear()
    menu("Reload")
    check("the app works after the GPU process died", asked("/a"), str(served))
    shot("17d-reload-after-gpu-kill")


def a_page_spins():
    """The shell and the page have separate renderers, so a page that spins leaves the shell working."""
    launch()
    go(BASE + "/busy")
    asked("/busy")
    tap(page_top())
    try:
        type_in_bar("xyz")
        check("the address field takes typing while a page spins", True)
    except TimeoutError as e:
        check("the address field takes typing while a page spins", False, e)
    shot("18-page-spinning")


def web_apis():
    """A page that calls each web API whose browser side is Chrome's keeps its renderer, and
    each call gives what the web-features registry says it gives on Android."""
    launch()
    adb("logcat", "-c")
    go(BASE + "/apis")
    for when in ("load", "tap"):
        if when == "tap":
            # The page's call to make a passkey asked to save one, and the dialog waits for a
            # person over the page: Cancel, or it takes the tap.
            cancel = until(lambda: first(lambda: find("shell", text="Cancel"), lambda: find("shell", label="Cancel")), 5)
            if cancel is not None:
                answer(cancel)
            check("its call to make a passkey asks to save one, and Cancel takes the dialog away",
                  cancel is not None and until(lambda: find("shell", text="Save") is None and find("shell", label="Save") is None, 5) is not None)
            tap(middle(see("page")))
        lived = asked("/apis-alive?" + when, 30)
        # Content says which interface it found no binder for.
        killed = [line.split("Received bad user message: ", 1)[-1] for line in adb("logcat", "-d").splitlines()
                  if "bad Mojo message" in line]
        on = "a tap" if when == "tap" else "load"
        check("a page that calls %d web APIs on %s keeps its renderer" % (len(WEB_APIS), on),
              lived and not killed, "; ".join(killed) or ("" if lived else "no word from the page after the calls"))
        if not lived:
            return
        ran = next(s for s in served if s.startswith("/apis-ran?%s&seen=" % when))
        seen = json.loads(urllib.parse.unquote(ran.split("&seen=", 1)[1]))
        api = int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0)
        wrong = [web_features.mismatch(row, probe, "android", "killed" if killed else seen[probe["name"]], when, api)
                 for row, probe in REGISTRY_APIS]
        wrong = [w for w in wrong if w]
        check("and its %d calls of the web-features registry give what it says for Android, on %s" % (len(REGISTRY_APIS), on),
              not wrong, "; ".join(wrong))
        unknown = ["%s (%s): %s" % (row["id"], probe["name"], seen[probe["name"]])
                   for row, probe in REGISTRY_APIS if row["status"]["android"] == "unknown"]
        if unknown:
            print("  not yet known on Android, seen on %s: %s" % (on, "; ".join(unknown)), flush=True)
    shot("18b-web-apis")
    # A fresh start: the tap's calls can leave a dialog of theirs over the page, and the
    # address field out of reach.
    launch()
    since = len(served)
    go(BASE + "/usermedia")
    lived = until(lambda: any(s.startswith("/usermedia-alive") for s in served[since:]), 30)
    known = [s for s in served[since:] if s.startswith("/usermedia-alive")]
    check("a page with a <usermedia> element keeps its renderer, as Google's search page does", lived is not None and known[-1].endswith("?function"),
          known[-1] if known else "no word from the page")


def popups():
    """Pop-ups (docs/site-features.md, Pop-ups): with the site's Pop-ups at Block, as every
    site starts, a tab a page opens with no tap first closes as it opens, its page never asked,
    and the pill counts it; one a tap opens, opens. The site sheet's Open it opens the
    blocked one, and its Pop-ups set to Allow lets the next one open."""
    launch()
    del served[:]
    go(BASE + "/popups")
    asked("/popups")
    counted = until(lambda: find("shell", label="1 pop-up blocked"), 10)
    time.sleep(1)
    check("a pop-up a page opens with no tap closes as it opens, its page never asked, and the pill counts it",
          counted is not None and not asked("/popped-untapped", 0.5),
          "counted=%s served=%s" % (counted is not None, served[-4:]))

    button = until(lambda: first(lambda: find("page", text="tap to open"), lambda: find("page", label="tap to open")), 10)
    if button is not None:
        tap(middle(button))
    check("a tab a tap opens, opens", asked("/popped-tapped", 10), served[-4:])
    # Back to the page that opened it: the new tab's Back closes it, as a phone's tab does.
    press("Tabs")
    tap(middle(see("shell", label="Close Popped")))
    key(4)
    until(lambda: find("shell", label="1 pop-up blocked"), 10)

    count = find("shell", label="1 pop-up blocked")
    if count is not None:
        tap(middle(count))
    once = until(lambda: find("shell", text="Open it"), 5)
    if once is not None:
        tap(middle(once))
    check("the count opens the site sheet, whose Open it opens the pop-up in a tab",
          once is not None and asked("/popped-untapped", 10), served[-4:])
    shot("45-popups-open-once")

    go(BASE + "/popups?again")
    asked("/popups?again")
    count = until(lambda: find("shell", label="1 pop-up blocked"), 10)
    if count is not None:
        tap(middle(count))
    # The sheet's last Allow is Pop-ups': its row comes after Links to other sites.
    allows = lambda: [n for n in screen_parts().get("shell", ET.Element("x")).iter("node") if n.get("text") == "Allow"]
    allow = until(lambda: allows()[-1] if len(allows()) >= 2 else None, 5)
    if allow is not None:
        tap(middle(allow))
    sites = "/data/data/%s/%s/sites.json" % (PACKAGE, PROFILE)

    def kept():
        try:
            return json.loads(adb("shell", "cat", sites) or "{}").get("http://" + BASE, {}).get("popups")
        except ValueError:
            return None
    check("the site sheet's Pop-ups set to Allow, Go keeps it for the site", allow is not None and until(lambda: kept() == "allow", 10),
          "allow=%s kept=%s" % (allow is not None, kept()))
    key(4)
    del served[:]
    go(BASE + "/popups?allowed")
    check("with the site's Pop-ups at Allow, the pop-up opens", asked("/popped-untapped", 10), served[-4:])
    adb("shell", "am", "force-stop", PACKAGE)


def links_to_other_sites():
    """Links to other sites (docs/site-features.md#checking-it), set to Block from the site's
    sheet: each of the ten ways a page leaves for another site goes nowhere, the page staying
    with its count risen, one tab and nothing in history, and the address pill counting the tabs
    it closed; an address typed still goes; under Allow every way goes."""
    launch()
    go(BASE + "/leave")
    asked("/leave")
    other = "127.0.0.1"
    sites = "/data/data/%s/%s/sites.json" % (PACKAGE, PROFILE)
    origin = "http://" + BASE

    def kept():
        try:
            return json.loads(adb("shell", "cat", sites) or "{}").get(origin, {}).get("links", "allow")
        except ValueError:
            return "allow"

    def set_links(value):
        # The site button is named Site settings, and "Not secure · Site settings" on an
        # http page such as the test server's.
        tap(middle(see("shell", label=lambda label: (label or "").endswith("Site settings"))))
        tap(middle(see("shell", text=value.capitalize())))
        if until(lambda: kept() == value, 10) is None:
            raise TimeoutError("Go never kept links=%s for %s" % (value, origin))
        key(4)
        until(lambda: find("shell", text=value.capitalize()) is None)

    def shown(words):
        """The page's node with these words, as its text or its label. A node with no
        children is false, so each is tested against None."""
        node = find("page", text=words)
        return node if node is not None else find("page", label=words)

    def way(words):
        return until(lambda: shown(words))

    def reached():
        return [x for x in seen if x.startswith(other + "/")]

    def tabs():
        """How many tabs the switcher shows, by its cards' close buttons: the Tabs button's
        count isn't in the accessibility tree, its label is."""
        press("Tabs")
        closes = lambda: [n for n in screen_parts().get("shell", ET.Element("x")).iter("node")
                          if (n.get("content-desc") or "").startswith("Close ")]
        until(closes, 5)
        count = len(closes())
        key(4)
        until(lambda: find("shell", label=lambda l: (l or "").startswith("Close ")) is None, 5)
        return count

    def visits():
        """The other site's addresses in history, each with its visits: a part before this one
        may have been there, as home_screen_sites has."""
        return {u: n for u, n in store_rows("SELECT url, visits FROM history") if other in u}

    set_links("block")
    shot("40-links-block-sheet")
    before = visits()
    del seen[:]
    blocked = 0
    for n, words, opens, paths in links_page.WAYS:
        node = way(words)
        if node is None:
            raise TimeoutError("the page never showed %r" % words)
        tap(middle(node))
        alive = until(lambda: "localhost/alive?%d" % n in seen, 10)
        if opens:
            blocked += 1
            until(lambda: find("shell", label=links_page.popups_word(blocked)), 5)
        count = until(lambda: shown("clicks %d" % n), 3)
        check("under Block, %s goes nowhere: the page stays, its count risen, one tab, the other site never asked%s"
              % (words, ", and the pill says " + links_page.popups_word(blocked) if opens else ""),
              alive and count is not None and tabs() == 1 and not reached()
              and (not opens or find("shell", label=links_page.popups_word(blocked)) is not None),
              "alive=%s count=%s tabs=%s reached=%s" % (bool(alive), count is not None, tabs(), reached()))
    shot("41-links-blocked")
    after = visits()
    check("under Block, nothing of the other site went into history", after == before and origin + "/leave" in history(), "before %s, after %s" % (before, after))
    go("%s:%d/typed" % (other, PORT))
    check("under Block, an address typed still goes", until(lambda: "%s/typed" % other in seen, 15))

    go(BASE + "/leave")
    asked("/leave")
    set_links("allow")
    for n, words, opens, paths in links_page.WAYS:
        go(BASE + "/leave")
        node = way(words)
        if node is None:
            raise TimeoutError("the page never showed %r" % words)
        del seen[:]
        tap(middle(node))
        went = until(lambda: all(other + p in [x.split("?")[0] for x in seen] for p in paths), 10)
        check("under Allow, %s goes to the other site" % words, went, reached())


def the_real_web():
    """Over the office's 443-only egress."""
    launch()
    go("example.com")
    check("a real https page joins history", until(lambda: visited("https://example.com/"), 30))
    shot("19-real-web-example")


def secure_dns():
    """Secure DNS on the phone (docs/secure-dns.md): Secure only with a provider no one can
    reach, from prefs.json at the start, and a real page doesn't load, its name looked up
    nowhere else; set back to Off, the next one does. Over the office's 443-only egress, as
    the_real_web."""
    prefs = profile_json("prefs.json")
    try:
        profile_file("prefs.json", {**prefs, "secureDns": "secure", "dnsProvider": "custom",
                                    "dnsCustom": "https://127.0.0.1:9/dns-query{?dns}"})
        launch()
        go("example.net")
        time.sleep(15)
        check("Secure only, with a provider that can't be reached, a real page doesn't load", not visited("https://example.net/"),
              str(list(history())[-3:]))
        shot("19b-secure-dns-unreachable")
        profile_file("prefs.json", {**prefs, "secureDns": "off"})
        launch()
        go("example.org")
        check("set back to Off, the network's DNS looks it up and it loads", until(lambda: visited("https://example.org/"), 30))
    finally:
        profile_file("prefs.json", prefs)


# The block lists (docs/blocking.md), as tools/check_basics.py checks them on the desktop (28
# and 42 to 48). Our test lists' hosts are all under blocking.test, RFC 6761's .test. A phone
# takes no switches, so no --host-resolver-rules: while the test lists are checked, the phone's
# own proxy is this server, through the adb reverse, and the server answers every host. The
# browser goes to localhost direct, as it never proxies it, and Go fetches the lists itself,
# not through the browser, so the proxy touches neither.
LISTED = "blocking.test"
with open(os.path.join(ROOT, "core/blocking/catalog.json")) as _f:
    CATALOGUE = json.load(_f)
_BLOCKER = {g["id"]: g["blocker"] for g in CATALOGUE["groups"]}
# The person's choices, as prefs.json keeps them: Block ads and Warn before dangerous sites on,
# the test group's lists on and every other list off, so only ours are fetched.
TEST_LISTS = {"blockAds": True, "warnDangerous": True,
              "lists": {l["id"]: l["group"] == "test" for l in CATALOGUE["lists"]}}
# What each of them loads as: the network blocker's group test, and each safe list on its own.
TEST_UNITS = {"test"} | {l["id"] for l in CATALOGUE["lists"] if l["group"] == "test" and l["id"].endswith(("-malware", "-phishing"))}
# What a new profile's lists load as, leaving out those that go by the phone's languages:
# each network group with a list on, and each safe list on.
DEFAULT_NETWORK = {l["group"] for l in CATALOGUE["lists"] if _BLOCKER[l["group"]] == "network" and l.get("on") and not l.get("languages")}
DEFAULT_SAFE = {l["id"] for l in CATALOGUE["lists"] if _BLOCKER[l["group"]] == "safe" and l.get("on") and not l.get("languages")}
TIMELINE = "/data/data/%s/%s/timeline.log" % (PACKAGE, PROFILE)

PAGES["/listed-images"] = ("<title>Images</title>"
                           "<img width=96 height=64 src='http://ads.%s/pic/pb-test-ad.png'>"
                           "<img width=96 height=64 src='http://allowed.ads.%s/pic/pb-test-allowed.png'>" % (LISTED, LISTED))
PAGES["/hide"] = "<title>Hide</title><p class=pb-test-ad style='font-size:40px'>an ad<p style='font-size:40px'>not an ad"
# The page's own first script writes what a list's scriptlet had done before it.
PAGES["/scriptlet"] = ("<title>Scriptlet</title><p id=says style='font-size:40px'></p><script>document.getElementById('says').textContent="
                       "'the scriptlet '+(document.documentElement.dataset.pbTestScriptlet||'has not run')</script>")
PAGES["/unsafe"] = "<title>Unsafe</title><p style='font-size:40px'>a page the dangerous sites' test lists name"


def blocking_lines():
    """The lists manager's lines in this start's timeline (docs/logging.md), as (kind, text)."""
    out = adb("shell", "cat", TIMELINE)
    return [(m.group(1), m.group(2)) for m in re.finditer(r"^\s*[\d.]+ (\w+)\s+go\s+blocking: (.*)$", out, re.M)]


def every_two_seconds(condition, timeout):
    """until's, asking only every two seconds: each ask copies the whole timeline off the phone."""
    deadline = time.time() + timeout
    while True:
        value = condition()
        if value is not None and value is not False:
            return value
        if time.time() > deadline:
            return None
        time.sleep(2)


def lists_ready(units, timeout):
    """Waits for each of units to be compiled or loaded, as Go says in the timeline, and
    returns the lists manager's lines then. A TimeoutError names those that came, and the
    errors."""
    def ready():
        lines = blocking_lines()
        have = {m.group(1) for _, t in lines for m in [re.match(r"(\S+) (compiled from|loaded from) ", t)] if m}
        return lines if units <= have else None
    lines = every_two_seconds(ready, timeout)
    if lines is None:
        lines = blocking_lines()
        have = sorted({t.split()[0] for _, t in lines if " compiled from " in t or " loaded from " in t})
        errors = [t for k, t in lines if k == "error"]
        raise TimeoutError("the lists didn't load in %d s: wanted %s, loaded %s, errors %s" % (timeout, sorted(units), have, errors[-3:]))
    # Go hands the safe lists to the navigation gate once the pass that loaded them ends.
    time.sleep(1)
    return lines


def compiled(lines):
    """Each unit compiled, with its lists, time and engine's bytes, from the lines."""
    return [m.groups() for _, t in lines for m in [re.match(r"(\S+) compiled from (\d+) lists in (\S+), (\d+) bytes", t)] if m]


def app_memory():
    """The app's main process, from dumpsys meminfo, in kB: its total PSS, its native heap's
    PSS, and what malloc holds there (the native heap's Heap Alloc, the row's last but one on
    every Android)."""
    pid = next((p for p, name in processes() if name == PACKAGE), None)
    if pid is None:
        raise TimeoutError("the app isn't running to be measured")
    out = adb("shell", "dumpsys", "meminfo", pid)
    total = re.search(r"TOTAL(?: PSS)?:\s+(\d+)", out)
    native = re.search(r"Native Heap:\s+(\d+)", out)
    row = re.search(r"^\s*Native Heap((?:\s+\d+)+)\s*$", out, re.M)
    if not (total and native and row):
        raise TimeoutError("dumpsys meminfo %s said no totals: %s" % (pid, out[:300]))
    return {"pss": int(total.group(1)), "native": int(native.group(1)), "alloc": int(row.group(1).split()[-2])}


def said_memory(when, m):
    print("info: blocking memory, %s: total PSS %.1f MB, native heap PSS %.1f MB, malloc'd %.1f MB"
          % (when, m["pss"] / 1024, m["native"] / 1024, m["alloc"] / 1024), flush=True)


def lists_checked_again():
    """Waits for the first check of the lists after the start-up wait, which finds the
    manifest unchanged or takes a new one, so each measure is taken at the same point."""
    return every_two_seconds(lambda: any(t == "the manifest hasn't changed" or " compiled from " in t for _, t in blocking_lines()), 120)


def right_clock():
    """Sets the emulator's clock right: automatic time on, and, as root, the date from this
    Mac's, since automatic time alone takes its time to come back. a_wrong_clock leaves it so,
    and so does every run's start, as a run killed or restarted mid-part runs no finally."""
    adb("shell", "settings", "put", "global", "auto_time", "1")
    if adb("shell", "id", "-u").strip() == "0":
        adb("shell", "date", "-u", time.strftime("%m%d%H%M%Y.%S", time.gmtime()))


def a_wrong_clock():
    """A wrong clock (docs/cert-error-page.md): with the emulator's date in January 2020,
    example.com's real certificate isn't valid yet, and the engine, finding this device's
    clock behind Google's time or the build's date, calls it the clock's fault: Go's notice
    says Your clock is behind, with Set date and time and Try again and no Open anyway, and the
    address Not secure, never Failed; Set date and time opens Android's own Date & time. The
    date needs root, as the restarted emulators have, and so does refusing port 80: under a
    wrong clock Chromium's verifier fetches issuers over http, and where a network drops port
    80, as ours does, the page times out at 30 seconds before the date error comes, as
    Chromium's own does (docs/fragility.md). Refused, the fetches fail at once. The rule
    only lets this part test the warning: it fixes nothing for a person. On a network that
    drops port 80, a phone with a wrong clock still says the site took too long, until Try
    again; whether the app reloads failed pages by itself, as Chromium does, is an open
    decision."""
    if adb("shell", "id", "-u").strip() != "0":
        check("a wrong clock needs adb root to set the date", False, "adb shell id -u is %r" % adb("shell", "id", "-u").strip())
        return
    if adb("shell", "settings", "get", "secure", "enabled_accessibility_services").strip() not in ("", "null"):
        talkback(False)
    refuse80 = ["OUTPUT", "-p", "tcp", "--dport", "80", "-j", "REJECT"]
    try:
        adb("shell", "iptables", "-I", *refuse80)
        adb("shell", "settings", "put", "global", "auto_time", "0")
        adb("shell", "date", "-u", "010112002020.00")
        launch()
        # The bare name, as a person types it: HTTPS first's try over https mustn't fall back
        # to http on the clock's failure (docs/https-first.md, The fallback).
        go("example.com")
        said = until(lambda: find("shell", text=lambda t: bool(t) and t.startswith("Your clock is behind")), 30)
        settings, again, anyway = named("shell", "Set date and time"), named("shell", "Try again"), named("shell", "Open anyway")
        mark = until(lambda: first(lambda: find("shell", label=lambda l: bool(l) and l.startswith("Not secure")), lambda: named("shell", "Not secure")), 10)
        shot("wrong-clock-notice")
        words = shown_words("shell")
        check("a certificate that fails for this device's wrong clock says so: Your clock is behind, with Set date and time and Try again and no Open anyway, the address Not secure, not Failed",
              said is not None and settings is not None and again is not None and anyway is None and mark is not None and "Failed" not in words.split(" | "),
              "notice %s, Set date and time %s, Try again %s, Open anyway %s, Not secure %s; the shell says %s"
              % (said is not None, settings is not None, again is not None, anyway is not None, mark is not None, words[:300]))
        if settings is None:
            return
        tap(middle(settings))
        front = lambda: adb("shell", "dumpsys", "window", "displays").split("mCurrentFocus", 1)[-1].split("\n", 1)[0]
        opened = until(lambda: "DateTimeSettings" in front() or "DateTime" in front(), 10)
        shot("wrong-clock-date-settings")
        check("Set date and time opens Android's Date & time", bool(opened), front())
    finally:
        adb("shell", "iptables", "-D", *refuse80)
        right_clock()
        adb("shell", "am", "force-stop", "com.android.settings")
        adb("shell", "am", "force-stop", PACKAGE)


class test_hosts:
    """The phone's proxy is this run's certificate server (tools/test_certs.py), through adb
    reverse, while the with block lasts: a phone takes no switches. It answers only the test
    names, so nothing else loads through it."""
    port = None

    def __enter__(self):
        if test_hosts.port is None:
            test_hosts.port = test_certs.proxy(test_certs.make(tempfile.mkdtemp(prefix="pb-certs-")))
        adb("reverse", "tcp:%d" % test_hosts.port, "tcp:%d" % test_hosts.port)
        adb("shell", "settings", "put", "global", "http_proxy", "127.0.0.1:%d" % test_hosts.port)

    def __exit__(self, *_):
        adb("shell", "settings", "put", "global", "http_proxy", ":0")
        adb("reverse", "--remove", "tcp:%d" % test_hosts.port)


UNTRUSTED = "https://%s/" % test_certs.UNTRUSTED_ROOT


def untrusted_warning():
    return find("shell", text=lambda t: bool(t) and "authority this device trusts" in t)


def an_untrusted_root():
    """A certificate from a root nobody trusts, this run's own (tools/test_certs.py): its
    warning comes within 30 seconds, with Open anyway (docs/cert-error-page.md). Then, as a
    smoke check that can't fail a run, badssl.com's public host of the same kind, said as info."""
    try:
        with test_hosts():
            launch()
            go(UNTRUSTED)
            said = until(untrusted_warning, 30)
            straight = named("shell", "Open anyway")
            shot("untrusted-root-notice")
            open_details()
            anyway = until(lambda: named("shell", "Open anyway"), 10)
            shot("untrusted-root-details")
            check("an untrusted root's warning comes within 30 seconds, with Open anyway in its Details alone",
                  said is not None and straight is None and anyway is not None, "the shell says %s" % shown_words("shell")[:300])
        go("https://untrusted-root.badssl.com/")
        public = until(lambda: find("shell", text=lambda t: bool(t) and "untrusted-root.badssl.com's certificate isn't" in t), 45)
        print("info: badssl.com's untrusted root, the public smoke check: %s" %
              ("its warning came" if public else "no warning in 45 seconds; the shell says %s" % shown_words("shell")[:200]), flush=True)
    finally:
        adb("shell", "am", "force-stop", PACKAGE)


def logs_for_a_companion():
    """The logs provider stays as docs/logging.md, "Read by a companion app", has it, so a
    manifest change can neither drop it nor open it up: its permission is signature|knownSigner
    (signature alone before Android 12, which has no knownSigner), adb's root reads list and
    timeline.log, an unknown name is refused, and adb's shell user, uid 2000, is refused for
    want of the permission. Root reads past a permission, as a holder of it would."""
    if adb("shell", "id", "-u").strip() != "0":
        check("the logs provider's check needs adb root, to read past its permission", False, "adb shell id -u is %r" % adb("shell", "id", "-u").strip())
        return
    launch()
    time.sleep(4)
    adb("shell", "am", "force-stop", PACKAGE)
    uri = "content://%s.logs/" % PACKAGE
    # content prints a refusal to stderr, which adb() leaves out.
    def read(name, *su):
        r = adb_run(["shell", *su, "content", "read", "--uri", uri + name], capture_output=True, text=True, errors="replace")
        return r.stdout + r.stderr
    sdk = int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0)
    want = "signature|knownSigner" if sdk >= 31 else "signature"
    # dumpsys names it, "Permission [dev.projectb.browser.permission.SHARE_LOGS] (...):", and
    # gives its level a few lines on, "... prot=signature|knownSigner".
    declared = adb("shell", "dumpsys", "package", PACKAGE).splitlines()
    at = next((k for k, l in enumerate(declared) if "Permission [" in l and ".permission.SHARE_LOGS]" in l), None)
    prot = None if at is None else next((l.split("prot=")[1].split()[0].rstrip(",") for l in declared[at + 1:at + 8] if "prot=" in l), None)
    check("the logs permission is %s" % want, prot == want, prot)
    names = read("list").split()
    check("the logs list names timeline.log and logcat", "timeline.log" in names and "logcat" in names, names)
    timeline = read("timeline.log")
    check("timeline.log reads through the provider", "process.start" in timeline, timeline[:120])
    unknown = read("no-such-log")
    check("an unknown log name is refused", "no log named" in unknown, unknown[:160])
    shell = read("list", "su", "2000")
    check("adb's shell user is refused the logs", "Permission Denial" in shell and "timeline.log" not in shell, shell[:200])


def pages_hear_the_network():
    """A page's navigator.onLine is the phone's: true on a plain start, and on one whose process
    Android had started in the background, with its network held back; false as the phone loses
    its networks, true as they come back. With no notifier named for Android it was false on
    every start (docs/fragility.md, "Every page on a phone heard it was offline")."""
    def loads(when):
        served.clear()
        go(BASE + "/online")
        said = asked("/said?online-load=", 20)
        check("a page hears it is online, %s" % when, "/said?online-load=true" in served, "%s; %s" % (said, served[-4:]))
    def changes(to):
        return until(lambda: [s for s in served if s.startswith("/said?online-change=")][-1:] == ["/said?online-change=" + to], 40)
    # What the phone itself says, so a device with no network fails as that, not as the app.
    check("the device has a network", "Active default network: none" not in adb("shell", "dumpsys", "connectivity"))
    launch()
    loads("the app started by a person")
    try:
        served.clear()
        for radio in ("wifi", "data"):
            adb("shell", "svc", radio, "disable")
        check("with the phone's networks off, the page hears it is offline", changes("false"), served[-4:])
        served.clear()
    finally:
        for radio in ("data", "wifi"):
            adb("shell", "svc", radio, "enable")
    check("and online as they come back", changes("true"), served[-4:])
    # The logs provider, read as a companion app reads it, starts the process with no screen.
    adb("shell", "am", "force-stop", PACKAGE)
    until(lambda: PACKAGE + "_zygote" not in adb("shell", "ps", "-A", "-o", "NAME"))
    adb("shell", "content", "read", "--uri", "content://%s.logs/list" % PACKAGE)
    before = adb("shell", "pidof", PACKAGE).strip()
    # Android holds back a background app's network a few seconds after it goes there.
    time.sleep(10)
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/" + ACTIVITY, "--ez", "skip-welcome", "true")
    see("shell", timeout=60, label="Menu")
    now = adb("shell", "pidof", PACKAGE).strip()
    check("the app opens in the process a read of its logs started", before != "" and now == before, "%r then %r" % (before, now))
    loads("its process started in the background")


def download_waits_for_its_network():
    """A download whose Wi-Fi goes waits for Wi-Fi, as Chrome's does, and never says it failed
    (docs/daily-driver.md, "Its network goes"), in both Mobile shells. On mobile data it asks
    the server for nothing more: its notification says Waiting for Wi-Fi beside the app's name
    and how far it got, with Resume and Cancel, and so do the bar, if it shows the download,
    the new tab's row and the Downloads page. In the web shell Wi-Fi comes back, and it goes on
    by itself and arrives whole; in the native one Resume goes on over mobile data. The file
    comes from this Mac at 10.0.2.2, over the emulator's own networks, not adb's reverse, so an
    emulator only. With no AutoResumptionHandler it said Download failed and stayed so."""
    folder = lambda: adb("shell", "ls", "-1", "/sdcard/Download/").splitlines()
    network = lambda: (re.findall(r"Active default network: (\S+)", adb("shell", "dumpsys", "connectivity")) or ["none"])[0]
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    for shell in ("mwshell", "mkshell"):
        name = "pb-waits-%s-%d.bin" % (shell, int(time.time()))
        use_shell(shell)
        try:
            launch()
            # From a page: the new tab names the download in a row of its own.
            go(BASE + "/a")
            see("page", label="to b")
            ranged_from.clear()
            # Where the bar will be, just over the toolbar: it goes after 2 seconds, sooner than
            # a reading of the screen finds it.
            dp = int(re.findall(r"density: (\d+)", adb("shell", "wm", "density"))[-1]) / 160
            hold_at = (int(110 * dp), int(box(see("shell", label="Menu"))[1] - 45 * dp))
            go("http://10.0.2.2:%d/ranged/%s" % (PORT, name))
            until(lambda: notification_of(name) is not None, 25)
            # A finger on the bar keeps it, so its words change in place.
            time.sleep(0.4)
            x, y = map(str, hold_at)
            finger = subprocess.Popen(ADB + ["shell", "input", "swipe", x, y, x, y, "25000"])
            check(shell + ": a download over Wi-Fi starts", until(lambda: (notification_of(name) or "").endswith(" of 40 MB"), 15) is not None, notification_of(name))
            time.sleep(2)
            held = first(lambda: find("shell", text=name), lambda: find("shell", label=name)) is not None
            was = network()
            adb("shell", "svc", "wifi", "disable")
            check(shell + ": the phone goes to mobile data", until(lambda: network() not in (was, "none"), 40) is not None, network())
            check(shell + ": its notification says Waiting for Wi-Fi", until(lambda: notification_sub(name) == "Waiting for Wi-Fi", 30) is not None,
                  "%s | %s" % (notification_of(name), notification_sub(name)))
            check(shell + ": and how far it got, with Resume and Cancel", re.fullmatch(r"[\d.]+ [KM]B of 40 MB", notification_of(name) or "") is not None and
                  notification_buttons(name)[1] == ["Resume", "Cancel"], "%s %s" % (notification_of(name), notification_buttons(name)[1]))
            check(shell + ": its icon is ours, which holds still, not Android's, which moves", "pkg=" + PACKAGE in (notification_icon(name) or ""), notification_icon(name))
            if held:
                check(shell + ": a bar that shows it says so in place", until(lambda: first(lambda: find("shell", text="Waiting for Wi-Fi: " + name), lambda: find("shell", label="Waiting for Wi-Fi: " + name)), 5) is not None)
            else:
                print("note  %s: the bar had gone before its network did" % shell, flush=True)
            shot("80-waiting-bar-" + shell)
            finger.wait(40)
            had = list(ranged_from)
            time.sleep(10)
            check(shell + ": on mobile data it asks the server for nothing more", ranged_from == had and notification_sub(name) == "Waiting for Wi-Fi", "%s then %s" % (had, ranged_from))
            adb("shell", "cmd", "statusbar", "expand-notifications")
            time.sleep(2)
            shot("81-waiting-notification-" + shell)
            # And folded, for its picture: Android shows the top one opened.
            fold = system_node(**{"content-desc": "Collapse"})
            if fold is not None:
                tap(middle(fold))
                time.sleep(1)
                shot("81-waiting-notification-folded-" + shell)
            adb("shell", "cmd", "statusbar", "collapse")
            time.sleep(1)
            press("Tabs")
            tap(middle(see("shell", label="New tab")))
            keyboard_away()
            says = lambda part, want: first(lambda: find(part, text=lambda t: want(t or "")), lambda: find(part, label=lambda t: want(t or "")))
            row = until(lambda: says("shell", lambda t: t.endswith(name + " · Waiting")), 15)
            check(shell + ": the new tab's row says Waiting", row is not None)
            shot("82-waiting-new-tab-" + shell)
            # The row, not the menu, whose tile's name has how many are running in the native shell.
            tap(middle(row if row is not None else see_named("shell", "Downloads")))
            check(shell + ": the Downloads page says it waits for Wi-Fi, and how far it got",
                  until(lambda: says("page", lambda t: re.search(r"Waiting for Wi-Fi · [\d.]+ [KM]B of 40 MB", t) is not None), 20) is not None)
            shot("83-waiting-page-" + shell)
            if shell == "mwshell":
                adb("shell", "svc", "wifi", "enable")
                how = "Wi-Fi back, it goes on by itself"
            else:
                press_notification_button(notification_buttons(name)[0], 3)
                how = "Resume goes on over mobile data"
            check("%s: %s, from where it got to" % (shell, how), until(lambda: len(ranged_from) > len(had), 60) is not None and min(ranged_from[len(had):] or [0]) > 0, ranged_from)
            check(shell + ": and it arrives", until(lambda: (notification_of(name) or "").startswith("Downloaded"), 150) is not None, "%s | %s" % (notification_of(name), notification_sub(name)))
            got = adb("shell", "sha256sum", "/sdcard/Download/" + name).split()[:1] if name in folder() else []
            check(shell + ": whole", got == [hashlib.sha256(RANGED).hexdigest()], got)
        finally:
            for radio in ("data", "wifi"):
                adb("shell", "svc", radio, "enable")
            delete_shared(name)
            use_shell("")


def download_outlives_many_losses():
    """One download loses its Wi-Fi seven times, with mobile data off, and each time waits and
    goes on from where it got to, and arrives whole; the page beside it hears every loss
    (docs/daily-driver.md, "Its network goes"). Chromium counts its tries over a download's
    whole life, so the fifth loss was its end on every Android; and Android 10, asked as a
    network goes, can still name it, which spent every try in seconds at any loss and left
    pages believing they were online. The page is told over adb's reverse, which needs no
    network. An emulator only, as download_waits_for_its_network."""
    gone = lambda: "Active default network: none" in adb("shell", "dumpsys", "connectivity")
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    name = "pb-losses-%d.bin" % int(time.time())
    says = lambda: "%s | %s" % (notification_of(name), notification_sub(name))
    told = lambda: [s.split("=")[1] for s in served if s.startswith("/said?online-change=")]
    lasted, waited, went_on, heard = 0, [], [], []
    try:
        launch()
        go(BASE + "/a")
        see("page", label="to b")
        ranged_from.clear()
        go("http://10.0.2.2:%d/ranged/%s" % (PORT, name))
        check("a download over Wi-Fi starts", until(lambda: (notification_of(name) or "").endswith(" of 40 MB"), 25) is not None, says())
        served.clear()
        go(BASE + "/online")
        check("a page beside it hears it is online", asked("/said?online-load=true", 20), served[-4:])
        adb("shell", "svc", "data", "disable")
        time.sleep(3)
        for loss in range(1, 8):
            adb("shell", "svc", "wifi", "disable")
            if until(gone, 20) is None:
                check("loss %d: the phone has no network" % loss, False)
                break
            heard.append(until(lambda: told()[2 * loss - 2:] == ["false"], 5) is not None)
            time.sleep(3)
            waited.append(notification_sub(name) == "Waiting for Wi-Fi")
            asks = len(ranged_from)
            adb("shell", "svc", "wifi", "enable")
            went_on.append(until(lambda: len(ranged_from) > asks, 40) is not None and ranged_from[-1] > 0)
            if (notification_of(name) or "").startswith("Download failed"):
                break
            lasted = loss
            # Some of the file comes between two losses.
            time.sleep(3)
        check("it outlives seven losses of its Wi-Fi", lasted == 7, "%d; %s" % (lasted, says()))
        check("at each it waits for Wi-Fi", len(waited) == 7 and all(waited), waited)
        check("and goes on from where it got to", len(went_on) == 7 and all(went_on) and ranged_from == sorted(ranged_from), "%s %s" % (went_on, ranged_from))
        # Once each way: a page that is online is never told otherwise, as one with a service
        # worker would answer from its cache alone.
        check("the page hears it is offline at each, and online after, once each", len(heard) == 7 and all(heard) and told() == ["false", "true"] * 7, "%s %s" % (heard, told()))
        check("the download arrives", until(lambda: (notification_of(name) or "").startswith("Downloaded"), 150) is not None, says())
        got = adb("shell", "sha256sum", "/sdcard/Download/" + name).split()[:1]
        check("whole", got == [hashlib.sha256(RANGED).hexdigest()], got)
    finally:
        for radio in ("data", "wifi"):
            adb("shell", "svc", radio, "enable")
        delete_shared(name)


def download_gives_up_on_a_server():
    """A server that breaks off and then closes every connection with no answer, the network
    there all along, is asked four times more and no further: the download fails, and a network
    that goes and comes back doesn't wake it. Once the server works, Retry goes on from where
    it got to, and it arrives whole. An emulator only, as the part above."""
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    name = "pb-breaks-%d.bin" % int(time.time())
    try:
        launch()
        go(BASE + "/a")
        see("page", label="to b")
        broken_from.clear()
        BREAKS.set()
        go("http://10.0.2.2:%d/breaks/%s" % (PORT, name))
        check("a download whose server breaks fails", until(lambda: (notification_of(name) or "").startswith("Download failed"), 60) is not None, "%s %s" % (notification_of(name), broken_from))
        # Chromium's count reaches five as the fifth is due, and that one isn't made.
        check("after four more tries", len(broken_from) == 5, broken_from)
        asks = len(broken_from)
        adb("shell", "svc", "wifi", "disable")
        time.sleep(5)
        adb("shell", "svc", "wifi", "enable")
        time.sleep(20)
        check("Wi-Fi going and coming back doesn't wake it", len(broken_from) == asks and (notification_of(name) or "").startswith("Download failed"), "%s %s" % (broken_from, notification_of(name)))
        BREAKS.clear()
        menu("Downloads")
        retry = until(lambda: first(lambda: find("page", label=lambda t: (t or "").startswith("Retry")), lambda: find("page", text="Retry")), 20)
        check("the Downloads page has Retry", retry is not None)
        if retry is not None:
            tap(middle(retry))
        check("and it arrives", until(lambda: (notification_of(name) or "").startswith("Downloaded"), 60) is not None, notification_of(name))
        check("from where it got to", len(broken_from) > asks and broken_from[-1] > 0, broken_from)
        got = adb("shell", "sha256sum", "/sdcard/Download/" + name).split()[:1]
        check("whole", got == [hashlib.sha256(RANGED[:4000000]).hexdigest()], got)
    finally:
        BREAKS.clear()
        adb("shell", "svc", "wifi", "enable")
        delete_shared(name)


def local_network_asks():
    """A secure public page reaching this device asks first, as Chrome's local network access
    does (docs/local-network.md), in both Mobile shells, the web one and the native one. The
    page is https from a test name, through the proxy (test_hosts). Chromium gives a page the
    address space of the address it was fetched from, the proxy's when proxied, and through
    adb reverse that is the phone's own 127.0.0.1, from where reaching 127.0.0.1 asks
    nothing; so here the phone reaches the proxy at a public documentation address,
    198.51.100.7, which a nat rule sends on to this Mac (adb root, as LyingDNS). After the
    certificate's Open anyway the page fetches the phone's own 127.0.0.1, which goes direct.
    A sheet asks, "site wants to access other apps and services on this device", with Block
    and Allow and no Allow this time, and the fetch waits; Allow lets it through, and the
    site's next load doesn't ask. The web shell's site sheet has Apps on device, Allowed, and
    no Local network row, which only a site that has asked for it shows; the native shell has
    no site sheet. In dark, the other test name asks and Block keeps the fetch out. An answer
    is kept for the origin, so the native shell's turn uses port 8443, which the proxy takes
    as it takes 443, and its sites are new."""
    test_certs.PATHS["/lna"] = ("<!doctype html><title>Local network</title><p style='font-size:40px'>A page reaching this device"
                                "<script>fetch('http://127.0.0.1:%d/lna-reached?' + location.host + location.search, {mode: 'no-cors'})</script>" % PORT).encode()
    words = "wants to access other apps and services on this device"
    asking = lambda: first(lambda: find("shell", text=lambda t: words in (t or "")), lambda: find("shell", label=lambda t: words in (t or "")))
    reached = lambda host, tag: any(p.startswith("/lna-reached?%s?%s" % (host, tag)) for p in served)

    def open_page(host, tag):
        go("https://%s/lna?%s" % (host, tag))
        open_details(30)
        anyway = named("shell", "Open anyway")
        if anyway is not None:
            tap(middle(anyway))
        return anyway

    def theme(name):
        menu("Settings")
        settings_section("Appearance", "Theme")
        tap(middle(see("settings", text=name)))
        close_settings()

    if adb("shell", "id", "-u").strip() != "0":
        check("local network asks needs adb root, for the public proxy address's nat rule", False, "adb shell id -u is %r" % adb("shell", "id", "-u").strip())
        return
    with test_hosts():
        public = "198.51.100.7"
        rule = ["-t", "nat", "OUTPUT", "-p", "tcp", "-d", public, "--dport", str(test_hosts.port), "-j", "DNAT", "--to-destination", "10.0.2.2:%d" % test_hosts.port]
        adb("shell", "iptables", rule[0], rule[1], "-A", *rule[2:])
        adb("shell", "settings", "put", "global", "http_proxy", "%s:%d" % (public, test_hosts.port))
        try:
            local_network_sheets(open_page, asking, reached, words, theme)
        finally:
            adb("shell", "iptables", rule[0], rule[1], "-D", *rule[2:])


def local_network_sheets(open_page, asking, reached, words, theme):
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        dark = False
        try:
            launch()
            tag = "%s-%d" % (shell, int(time.time()))
            port = "" if shell == "mwshell" else ":8443"
            host = test_certs.SELF_SIGNED + port
            opened = open_page(host, tag)
            ask = until(asking, 30)
            check(shell + ": a secure public page reaching this device asks first: site " + words,
                  opened is not None and ask is not None and not reached(host, tag), "the shell says %s" % shown_words("shell")[:300])
            shot("lna-ask-" + shell)
            check(shell + ": its buttons are Block and Allow, with no Allow this time",
                  named("shell", "Block") is not None and named("shell", "Allow") is not None and named("shell", "Allow this time") is None, shown_words("shell")[:300])
            if ask is not None:
                answer(see_named("shell", "Allow"))
            check(shell + ": Allow lets the fetch through, and the sheet goes",
                  until(lambda: reached(host, tag), 20) and until(lambda: asking() is None, 10), str(served[-5:]))
            again = tag + "-again"
            open_page(host, again)
            check(shell + ": the site's next load reaches it with no question",
                  until(lambda: reached(host, again), 20) and asking() is None, str(served[-5:]))
            if shell == "mwshell":
                tap(middle(see("shell", label=lambda label: (label or "").endswith("Site settings"))))
                # A permission row's title and state are two spans in one row, with a hidden comma
                # between them: Android 10's tree reads it as one node, "Apps on device,Allowed", a
                # later one "Apps on device, Allowed", and a tree that keeps the spans apart joins
                # them with " | ". Any of those is the row.
                apps = lambda t: (t or "").startswith("Apps on device")
                row = until(lambda: first(lambda: find("shell", text=apps), lambda: find("shell", label=apps)), 20)
                words_now = shown_words("shell")
                check(shell + ": the site's sheet has Apps on device, Allowed, and no Local network row, as it never asked for that",
                      row is not None and re.search(r"Apps on device[ ,|]*Allowed", words_now) is not None and "Local network" not in words_now, words_now[-300:])
                shot("lna-site-sheet-" + shell)
                adb("shell", "input", "keyevent", "4")
                time.sleep(1)

            theme("Dark")
            dark = True
            host = test_certs.UNTRUSTED_ROOT + port
            open_page(host, tag)
            ask = until(asking, 30)
            shot("lna-ask-dark-" + shell)
            if ask is not None:
                answer(see_named("shell", "Block"))
            time.sleep(3)
            check(shell + ": in dark, another site asks, and Block keeps the fetch out",
                  ask is not None and not reached(host, tag) and asking() is None, "the shell says %s" % shown_words("shell")[:300])
        finally:
            if dark:
                theme("System")
            use_shell("")
            adb("shell", "am", "force-stop", PACKAGE)


def a_certificate_view():
    """View certificate on a certificate's warning, in both Mobile shells, the web one and the
    native one (docs/cert-error-page.md): the warning for a certificate from this run's own
    untrusted root (tools/test_certs.py) has it, which opens the certificate that failed in
    its own sheet, Not valid, with its fields and Copy all, every control 48dp or more; the
    back key and the sheet's Back each close it, leaving the warning."""
    with test_hosts():
        certificate_sheets()


def certificate_sheets():
    warned = untrusted_warning
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        try:
            launch()
            go(UNTRUSTED)
            until(warned, 30)
            open_details()
            view = until(lambda: named("shell", "View certificate"), 10)
            check(shell + ": an untrusted root's warning has View certificate in its Details", view is not None, shown_words("shell")[:300])
            if view is None:
                continue
            tap(middle(view))
            sheet = until(lambda: find("shell", text=lambda t: bool(t) and t.startswith("Not valid")), 10)
            words = shown_words("shell")
            check(shell + ": which opens the certificate that failed, Not valid, with its fields and Copy all",
                  sheet is not None and "Issued to" in words and "SHA-256 fingerprint" in words and named("shell", "Copy all") is not None, words[:300])
            shot("certificate-sheet-" + shell)
            # A control the sheet has scrolled out of sight reads 0dp high: it isn't small.
            small = [t for t in small_targets() if not re.search(r"x0dp$|^\S* 0x", t)]
            check(shell + ": every control of the certificate's sheet is 48dp or more each way", not small, ", ".join(small))
            key(4)
            check(shell + ": the back key closes it, leaving the warning",
                  until(lambda: find("shell", text=lambda t: bool(t) and t.startswith("Not valid")) is None) is not None and warned() is not None)
            tap(middle(until(lambda: named("shell", "View certificate"), 10)))
            until(lambda: find("shell", text=lambda t: bool(t) and t.startswith("Not valid")), 10)
            tap(middle(see_named("shell", "Back")))
            check(shell + ": and so does its Back",
                  until(lambda: find("shell", text=lambda t: bool(t) and t.startswith("Not valid")) is None) is not None and warned() is not None)
        finally:
            adb("shell", "am", "force-stop", PACKAGE)
    use_shell("")


def blocking():
    """The block lists on the phone. With our test lists on: an image from ads.blocking.test
    isn't fetched and the site's sheet counts it, while its exception's image is; on
    hide.blocking.test .pb-test-ad is hidden; on scriptlet.blocking.test the list's script runs
    before the page's own; malware.blocking.test is refused before it is
    asked, with the unsafe notice's Go back and Open anyway, and opened anyway, the address
    says Dangerous. Then, from a new profile's own lists, what they cost: the compile times,
    and the main process's memory with Warn before dangerous sites on and off, as info."""
    if adb("shell", "settings", "get", "secure", "enabled_accessibility_services").strip() not in ("", "null"):
        talkback(False)
    try:
        clear_data()
        adb("shell", "settings", "put", "global", "http_proxy", "127.0.0.1:%d" % PORT)
        try:
            test_lists_on_the_phone()
        finally:
            adb("shell", "settings", "put", "global", "http_proxy", ":0")
        default_lists_memory()
    except TimeoutError:
        # Kept before the data is cleared, which stops the app.
        STOPPED["blocking"] = keep_evidence("stopped-blocking", "blocking")
        raise
    finally:
        adb("shell", "settings", "put", "global", "http_proxy", ":0")
        adb("shell", "cmd", "statusbar", "collapse")
        # The lists, the test prefs and the app with them: the next run starts as main leaves it.
        clear_data()


def unsafe_in_native():
    """A dangerous site in the native Mobile shell, as blocking checks it in the web one: with
    our test lists on, malware.blocking.test is refused before it is asked, under Go's notice
    with Go back and Open anyway; opened anyway, the address says Dangerous with the warning,
    never the lock. Then a host too long for the pill: cut at rest with the shell still, whole
    while edited."""
    if adb("shell", "settings", "get", "secure", "enabled_accessibility_services").strip() not in ("", "null"):
        talkback(False)
    clear_data()
    try:
        adb("shell", "settings", "put", "global", "http_proxy", "127.0.0.1:%d" % PORT)
        profile_file("prefs.json", TEST_LISTS)
        use_shell("mkshell")
        launch()
        lists_ready(TEST_UNITS, 180)
        go(BASE + "/a")
        until(lambda: "localhost/a" in seen)
        del seen[:]
        unsafe = "malware.%s" % LISTED
        go("http://%s/unsafe" % unsafe)
        said = until(lambda: find("shell", text=lambda t: bool(t) and (unsafe + " may harm your device") in t), 15)
        back, details, straight = named("shell", "Go back"), named("shell", "Details"), named("shell", "Open anyway")
        # Refused for its site, the page failed at nothing: the address says why, Dangerous,
        # never Failed.
        refused_mark = until(lambda: named("shell", "Dangerous"), 10)
        shot("native-unsafe-notice")
        reached = [s for s in seen if s.startswith(unsafe)]
        words = shown_words("shell")
        check("in the native shell, %s is refused before it is asked, under Go's notice with Go back and Details, the address saying Dangerous, not Failed" % unsafe,
              said is not None and back is not None and details is not None and straight is None and not reached and refused_mark is not None and "Failed" not in words.split(" | "),
              "notice %s, Go back %s, Details %s, Open anyway %s, Dangerous %s, the server was asked for %s; the shell says %s"
              % (said is not None, back is not None, details is not None, straight is not None, refused_mark is not None, reached, words[:240]))
        open_details()
        anyway = named("shell", "Open anyway")
        shot("native-unsafe-details")
        if anyway is None:
            check("in the native shell, the warning's Details has Open anyway", False, shown_words("shell")[:240])
            return
        tap(middle(anyway))
        opened = until(lambda: any(s.startswith(unsafe + "/unsafe") for s in seen) and named("shell", "Open anyway") is None
                       and find("page", text=lambda t: bool(t) and "test lists name" in t) is not None, 15)
        marked = until(lambda: named("shell", "Dangerous"), 10)
        shot("native-opened-anyway")
        check("in the native shell, Open anyway opens it, and the address says Dangerous", opened and marked is not None,
              "opened %s; the shell says %s" % (bool(opened), shown_words("shell")[:240]))
        # A host too long for the pill: at rest it starts with an ellipsis the field draws, and
        # the shell stays still, as a draw that asked for another kept it drawing nonstop and
        # Android never read the screen; being edited, the field has it whole.
        wide = "a-rather-long-subdomain-for-the-address-pill.plain-pages.example-test.net"
        go("http://%s/a" % wide)
        until(lambda: any(s.startswith(wide) for s in seen) and named("shell", "Not secure"), 15)
        adb("shell", "sleep", "1")
        adb("shell", "dumpsys", "gfxinfo", PACKAGE, "reset")
        adb("shell", "sleep", "3")
        drawn = re.findall(r"Total frames rendered: (\d+)", adb("shell", "dumpsys", "gfxinfo", PACKAGE))
        frames = int(drawn[0]) if drawn else -1
        shot("native-long-host")
        check("in the native shell, a host too long for the pill says Not secure, and at rest the shell draws nothing more",
              0 <= frames < 10 and named("shell", "Not secure") is not None,
              "%d frames in 3 s at rest; the shell says %s" % (frames, shown_words("shell")[:240]))
        tap(middle(see("shell", kind=FIELD)))
        field = see("shell", kind=FIELD, focused="true")
        key(123)
        shot("native-long-host-editing")
        whole = (field.get("text") or "").startswith("http://" + wide)
        check("in the native shell, the address being edited is the whole address", whole, "the field has %s" % field.get("text"))
        key(4)
    except TimeoutError:
        STOPPED["unsafe_in_native"] = keep_evidence("stopped-unsafe-in-native", "unsafe_in_native")
        raise
    finally:
        adb("shell", "settings", "put", "global", "http_proxy", ":0")
        adb("shell", "cmd", "statusbar", "collapse")
        use_shell("")
        clear_data()


# A page with a site of the malware test list in a frame, straight and in a frame's frame, beside
# one no list names; and a link to a file of the listed site's.
_FRAME = "<iframe width=320 height=180 src='http://%s.%s/%s'></iframe>"
PAGES["/listed-frames"] = "<title>Frames</title><p style='font-size:32px'>the page around them<br>" + _FRAME % ("malware", LISTED, "framed") + _FRAME % ("plain", LISTED, "frame-in-frame") + _FRAME % ("plain", LISTED, "framed")
PAGES["/frame-in-frame"] = "<title>Inner</title>" + _FRAME % ("malware", LISTED, "nested")
PAGES["/framed"] = PAGES["/nested"] = "<title>Framed</title><p style='font-size:32px'>a page in a frame"
PAGES["/listed-file"] = "<title>File</title><a href='http://malware.%s/listed-file.txt' style='font-size:40px'>The listed file</a>" % LISTED


def red_above_the_toolbar(picture=""):
    """How many pixels are in the warning's red, light's or dark's lighter one, over the page's foot, where the download bar
    shows, on the screen now or in a picture of it."""
    from PIL import Image
    if picture:
        im = Image.open(picture).convert("RGB")
    else:
        raw = adb_run(["exec-out", "screencap"], timeout=60, capture_output=True).stdout
        size = int.from_bytes(raw[0:4], "little"), int.from_bytes(raw[4:8], "little")
        im = Image.frombytes("RGBA", size, raw[16:16 + size[0] * size[1] * 4]).convert("RGB")
    foot = im.crop((0, int(im.height * 0.84), im.width, int(im.height * 0.92)))
    return sum(n for n, (r, g, b) in foot.getcolors(1 << 24) if r > 180 and r - g > 80 and r - b > 80)


def listed_frames():
    """A site the malware test list names, inside a page and as a file's, with our test lists on,
    in both Mobile shells: stopped in a frame and in a frame's frame before it is asked, with our
    notice in its place, while the page around it and an unlisted frame load; Download on a link to
    its file stops too, the Downloads page saying so. The web shell's site sheet says
    how many frames were stopped."""
    clear_data()
    bad, plain = "malware.%s" % LISTED, "plain.%s" % LISTED
    # Android's own question at the first download would cover the bar.
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    asked = lambda host: sorted(s for s in seen if s.startswith(host + "/") and "favicon" not in s)
    try:
        adb("shell", "settings", "put", "global", "http_proxy", "127.0.0.1:%d" % PORT)
        profile_file("prefs.json", TEST_LISTS)
        for shell in ("mwshell", "mkshell"):
            use_shell(shell)
            launch()
            lists_ready(TEST_UNITS, 180)
            del seen[:]
            go("http://%s/listed-frames" % plain)
            notice = until(lambda: find("page", text=lambda t: bool(t) and "Project B stopped it from loading here" in t), 15)
            unlisted = until(lambda: plain + "/framed" in seen and plain + "/frame-in-frame" in seen, 10)
            time.sleep(2)
            shot("listed-frames-" + shell)
            words = shown_words("page")
            check(shell + ": %s isn't asked for in a frame, nor in a frame's frame, and our notice is in its place" % bad,
                  not asked(bad) and notice is not None and (bad + " may harm your device") in words, "asked %s; the page says %s" % (asked(bad), words[:300]))
            check(shell + ": the page around it and the unlisted frame load", unlisted and "the page around them" in words and "a page in a frame" in words, words[:300])
            check(shell + ": the tab itself has no warning", named("shell", "Open anyway") is None, shown_words("shell")[:200])
            if shell == "mwshell":
                tap(middle(see("shell", label=lambda label: (label or "").endswith("Site settings"))))
                counted = until(lambda: "Stopped 2 dangerous frames" in shown_words("shell") and bad in shown_words("shell"), 10)
                shot("listed-frames-site-sheet")
                check("the site's sheet says two dangerous frames were stopped, and whose", counted, shown_words("shell")[:400])
                key(4)

            del seen[:]
            go("http://%s/listed-file" % plain)
            long_press(middle(see_named("page", "The listed file")))
            tap(middle(see_named("shell", "Download")))
            # The bar shows for two seconds, as long as a reading of the screen takes, so its red
            # mark is looked for in pictures. The second shell's press is the same file again,
            # refused in the row the first one made, and must say so too.
            until(lambda: red_above_the_toolbar() > 40, 4)
            shot("listed-file-bar-" + shell)
            red = red_above_the_toolbar("%s/listed-file-bar-%s.png" % (OUT, shell))
            check(shell + ": the bar says the download was stopped, a red mark over the page's foot", red > 40, "%d red pixels" % red)
            check(shell + ": nothing of it is in the phone's Downloads", "listed-file" not in adb("shell", "ls", "/sdcard/Download/"))
            menu("Downloads")
            listed = until(lambda: find("page", text=lambda t: bool(t) and ("Stopped: %s may harm your device" % bad) in t), 15)
            shot("listed-file-downloads-" + shell)
            check(shell + ": the Downloads page says it was stopped, and why", listed is not None, shown_words("page")[:300])
    except TimeoutError:
        STOPPED["listed_frames"] = keep_evidence("stopped-listed-frames", "listed_frames")
        raise
    finally:
        adb("shell", "settings", "put", "global", "http_proxy", ":0")
        adb("shell", "cmd", "statusbar", "collapse")
        use_shell("")
        clear_data()


def test_lists_on_the_phone():
    profile_file("prefs.json", TEST_LISTS)
    launch()
    lists_ready(TEST_UNITS, 180)

    del seen[:]
    go(BASE + "/listed-images")
    until(lambda: "localhost/listed-images" in seen)
    allowed = until(lambda: any(s.startswith("allowed.ads.%s/" % LISTED) for s in seen), 15)
    ads = [s for s in seen if s.startswith("ads.%s/" % LISTED)]
    check("with the test lists on, an image from ads.%s isn't fetched, and its exception's from allowed.ads.%s is" % (LISTED, LISTED),
          allowed and not ads, "allowed fetched %s, ads fetched %s" % (bool(allowed), ads))
    # The site's sheet says the tab's count. The site button is "Not secure · Site settings"
    # on the test server's http page.
    tap(middle(see("shell", label=lambda label: (label or "").endswith("Site settings"))))
    counted = lambda: (lambda m: int(m.group(1)) if m else 0)(re.search(r"(\d+) blocked on this page", shown_words("shell")))
    until(lambda: counted() >= 1, 10)
    shot("blocking-site-sheet")
    count = counted()
    check("the site's sheet counts the blocked image", count >= 1, "it says %d blocked" % count)
    key(4)
    until(lambda: "blocked on this page" not in shown_words("shell"), 5)

    # On the test server the same paragraph shows, so the tree is seen to carry it.
    go(BASE + "/hide")
    shows = until(lambda: find("page", text="an ad") is not None and find("page", text="not an ad") is not None, 15)
    check("on localhost, .pb-test-ad shows", shows, shown_words("page")[:200])
    del seen[:]
    go("http://hide.%s/hide" % LISTED)
    until(lambda: "hide.%s/hide" % LISTED in seen)
    hidden = until(lambda: find("page", text="not an ad") is not None and find("page", text="an ad") is None, 15)
    shot("blocking-hidden")
    check("on hide.%s, .pb-test-ad is hidden and the plain paragraph shows" % LISTED, hidden,
          "asked %s; the page says %s" % (seen[-3:], shown_words("page")[:200]))

    # The same page on both hosts: the list's script runs on its own host alone.
    said = {}
    for host in ("localhost", "scriptlet." + LISTED):
        go("http://%s/scriptlet" % host if host != "localhost" else BASE + "/scriptlet")
        words = "the scriptlet has not run" if host == "localhost" else "the scriptlet ran"
        said[host] = until(lambda: find("page", text=words) is not None, 15)
        if not said[host]:
            print("note  on %s the page says %s" % (host, shown_words("page")[:200]), flush=True)
    shot("blocking-scriptlet")
    check("on scriptlet.%s the list's script runs before the page's own, and on localhost it doesn't" % LISTED,
          all(said.values()), str(said))

    del seen[:]
    go(BASE + "/a")
    until(lambda: "localhost/a" in seen)
    del seen[:]
    unsafe = "malware.%s" % LISTED
    go("http://%s/unsafe" % unsafe)
    said = until(lambda: find("shell", text=lambda t: bool(t) and (unsafe + " may harm your device") in t), 15)
    back, details, straight = named("shell", "Go back"), named("shell", "Details"), named("shell", "Open anyway")
    # Refused for its site, the page failed at nothing: the address says Dangerous, never Failed.
    refused_mark = until(lambda: named("shell", "Dangerous · Site settings"), 10)
    shot("blocking-unsafe-notice")
    reached = [s for s in seen if s.startswith(unsafe)]
    words = shown_words("shell")
    check("%s is refused before it is asked, with the unsafe notice, Go back and Details, the address saying Dangerous, not Failed" % unsafe,
          said is not None and back is not None and details is not None and straight is None and not reached and refused_mark is not None and "Failed" not in words.split(" | "),
          "notice %s, Go back %s, Details %s, Open anyway %s, Dangerous %s, the server was asked for %s; the shell says %s"
          % (said is not None, back is not None, details is not None, straight is not None, refused_mark is not None, reached, words[:240]))
    open_details()
    anyway = named("shell", "Open anyway")
    shot("blocking-unsafe-details")
    if anyway is None:
        check("the warning's Details has Open anyway", False, shown_words("shell")[:240])
        return
    tap(middle(anyway))
    opened = until(lambda: any(s.startswith(unsafe + "/unsafe") for s in seen) and named("shell", "Open anyway") is None
                   and find("page", text=lambda t: bool(t) and "test lists name" in t) is not None, 15)
    marked = until(lambda: find("shell", label=lambda label: (label or "").startswith("Dangerous")), 10)
    shot("blocking-opened-anyway")
    check("Open anyway opens it, and the address says Dangerous", opened and marked is not None,
          "opened %s; the shell says %s" % (bool(opened), shown_words("shell")[:240]))


def default_lists_memory():
    """What a new profile's lists cost: no prefs, so Block ads and Warn before dangerous sites
    are on, with the catalogue's lists. Measured once they compiled, then from a start that
    loads them from disk, as every later start does, and from one with Warn before dangerous
    sites off, so the safe lists' share shows. Only errors fail."""
    clear_data()
    launch()
    lines = lists_ready(DEFAULT_NETWORK | DEFAULT_SAFE, 300)
    for name, lists, took, size in compiled(lines):
        print("info: blocking %s compiled from %s lists in %s, %.1f MB" % (name, lists, took, int(size) / 1048576), flush=True)
    time.sleep(5)
    said_memory("just compiled", app_memory())
    errors = [t for k, t in lines if k == "error"]

    launch()
    lines = lists_ready(DEFAULT_NETWORK | DEFAULT_SAFE, 60)
    if lists_checked_again() is None:
        print("note: the lists weren't checked again in 120 s; measured anyway", flush=True)
    time.sleep(5)
    on = app_memory()
    said_memory("loaded from disk, Warn before dangerous sites on", on)
    errors += [t for k, t in blocking_lines() if k == "error"]

    profile_file("prefs.json", {**profile_json("prefs.json"), "warnDangerous": False})
    launch()
    lists_ready(DEFAULT_NETWORK, 60)
    if lists_checked_again() is None:
        print("note: the lists weren't checked again in 120 s; measured anyway", flush=True)
    time.sleep(5)
    off = app_memory()
    said_memory("loaded from disk, Warn before dangerous sites off", off)
    lines = blocking_lines()
    errors += [t for k, t in lines if k == "error"]
    safe = sorted({t.split()[0] for _, t in lines if t.split()[0] in DEFAULT_SAFE and " loaded from " in t})
    print("info: blocking memory, the safe lists' share: total PSS %+.1f MB, native heap PSS %+.1f MB, malloc'd %+.1f MB%s"
          % ((on["pss"] - off["pss"]) / 1024, (on["native"] - off["native"]) / 1024, (on["alloc"] - off["alloc"]) / 1024,
             "; yet with it off these still loaded: %s" % safe if safe else ""), flush=True)
    check("a new profile's lists compile and load with no errors", not errors, "; ".join(errors[:3]))


def long_press_menu():
    """A long press on a link, a picture and a linked picture, in both Mobile shells, the web
    one and the native one: the dense sheet's tiles, Download putting the file in the phone's
    Downloads at once, Share opening Android's chooser, Copy image putting the picture itself on
    the clipboard for a page to paste, and a linked picture offering the link's tiles and the
    picture's."""
    held = lambda name: long_press(middle(see_named("page", name)))
    tiles = lambda *names: all(named("shell", n) is not None for n in names)
    # Android's own question at the first download would cover the sheet.
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    try:
        for shell in ("mwshell", "mkshell"):
            use_shell(shell)
            # Through the media index, as a plain rm leaves its rows, and a download of the same name
            # then can't be published.
            adb("shell", "content delete --uri content://media/external/downloads --where \"_display_name LIKE 'pb-press-%'\"")
            # The app's own list still has the first shell's downloads, so the second shell's of
            # the same name is "pb-press-link (1).txt" (core/downloads, free): either name will do.
            landed = lambda stem, ext: re.search(r"%s( \(\d+\))?\.%s" % (stem, ext), adb("shell", "ls", "/sdcard/Download/"))
            try:
                launch()
                go(BASE + "/press")
                see("page", text="The press file")

                held("The press file")
                check(shell + ": a long press on a link shows New tab, In group, Copy link, Download and Share as tiles, and Copy link text",
                      until(lambda: tiles("New tab", "In group", "Copy link", "Download", "Share", "Copy link text")) is not None)
                shot("47-long-press-link-" + shell)
                tap(middle(see_named("shell", "Download")))
                check(shell + ": Download puts the file in the phone's Downloads at once, from its page, as a site that serves its files only to its own pages wants",
                      until(lambda: landed("pb-press-link", "txt") or again_if_asked(), 20) is not None, "refused: %s" % refused)
                held("The press file")
                tap(middle(see_named("shell", "Share")))
                check(shell + ": Share opens Android's chooser",
                      until(lambda: "Window{" in in_front_now() and "BrowserActivity" not in in_front_now(), 10) is not None, in_front_now())
                key(4)
                until(lambda: "BrowserActivity" in in_front_now(), 10)

                held("A picture")
                check(shell + ": a long press on a picture shows New tab, Copy image, Download and Share, and Copy image address",
                      until(lambda: tiles("New tab", "Copy image", "Download", "Share", "Copy image address")) is not None
                      and named("shell", "In group") is None)
                time.sleep(1)  # Its picture, once the engine has fetched it.
                shot("48-long-press-picture-" + shell)
                tap(middle(see_named("shell", "Copy image")))
                until(lambda: named("shell", "Copy image") is None, 5)
                tap(middle(see("page", text="paste here")))
                time.sleep(1)
                before = len(served)
                key(279)  # Paste.
                check(shell + ": Copy image puts the picture itself on the clipboard, which a page pastes as a PNG",
                      until(lambda: any(re.match(r"/pasted\?type=image/png&size=[1-9]", x) for x in served[before:]), 10) is not None,
                      str([x for x in served[before:] if x.startswith("/pasted")]))
                key(4)  # The keyboard.
                held("A picture")
                tap(middle(see_named("shell", "Download")))
                check(shell + ": the picture's Download puts it in the phone's Downloads, from its page",
                      until(lambda: landed("pb-press-pic", "png") or again_if_asked(), 20) is not None, "refused: %s" % refused)
                held("A picture")
                tap(middle(see_named("shell", "Share")))
                check(shell + ": the picture's Share opens Android's chooser",
                      until(lambda: "Window{" in in_front_now() and "BrowserActivity" not in in_front_now(), 10) is not None, in_front_now())
                key(4)
                until(lambda: "BrowserActivity" in in_front_now(), 10)

                held("A linked picture")
                check(shell + ": a long press on a linked picture offers the link's tiles and the picture's",
                      until(lambda: tiles("In group", "Copy link", "Copy image", "Copy image address")) is not None)
                time.sleep(1)
                shot("49-long-press-linked-" + shell)
                small = small_targets()
                check(shell + ": every control of the sheet is 48dp or more each way", not small, ", ".join(small))
                key(4)
                check(shell + ": the back key closes it", until(lambda: named("shell", "Copy image") is None, 5) is not None)
            except TimeoutError:
                stopped_here("long_press_menu", "long_press_menu-" + shell)
                raise
            finally:
                use_shell("")
    finally:
        # Its downloads go once both shells are done: the second shell's depend on the
        # first's being there, and a run left them for the next to find.
        adb("shell", "content delete --uri content://media/external/file --where "
            "\"_data LIKE '/storage/emulated/0/Download/pb-press-%'\"")


def in_any_window(text, package=None):
    """The node with this text in any window, or in one of package's: Android's own bar over a
    field, and the keyboard, are windows beside the app's, which a plain reading leaves out."""
    out = adb("exec-out", "uiautomator", "dump", "--windows", "/dev/tty")
    for tree in re.findall(r"<(?:displays|hierarchy).*</(?:displays|hierarchy)>", out, re.S):
        for node in ET.fromstring(tree).iter("node"):
            if text in (node.get("text"), node.get("content-desc")) and package in (None, node.get("package")):
                return node
    return None


def paste_over(field, name):
    """Where Paste is in the bar Android shows over a held field, or None. Android 10 reads only
    the app's own window out: there it is pressed by its place, its left end just over the
    field, and what is pasted says whether it was there. A picture is kept as it stands."""
    bar = until(lambda: in_any_window("Paste"), 10)
    shot(name)
    if bar is not None:
        return middle(bar)
    if int(adb("shell", "getprop", "ro.build.version.sdk").strip() or 0) > 29:
        return None
    left, top, _, _ = box(field())
    return left + 110, top - 65


def paste_in_a_page():
    """Pasting copied text in a page by the bar Android shows over a held field, also once the bar
    has been open for 7 seconds, by the keyboard's key, and by the copied words the keyboard
    offers in its strip; a page's own button, whose script can't read the clipboard; and the
    address field's Paste, in both Mobile shells."""
    launch()
    go(BASE + "/paste-here")
    long_press(middle(see("page", text="Words to copy")))
    copy_link("Copy link text")
    # By its kind: Android 10 gives a web field no name.
    page_field = lambda: see("page", kind=FIELD)
    field = lambda: middle(page_field())
    pasted = lambda before: until(lambda: "/pasted-text?Words%20to%20copy" in served[before:], 10) is not None
    for wait, how in ((0, "the bar over a held field"), (7, "the same bar, open for 7 seconds")):
        go(BASE + "/paste-here")  # Its field empty again.
        before = len(served)
        tap(field())
        time.sleep(1)
        long_press(field())
        bar = paste_over(page_field, "50-paste-bar-%d" % wait)
        if wait:
            time.sleep(wait)
            shot("50-paste-bar-%d" % wait)
        if bar is not None:
            tap(bar)
        check("copied text is pasted in a page by " + how, bar is not None and pasted(before),
              "no bar with Paste" if bar is None else str(served[before:]))
        key(4)  # The keyboard, which is over the address field.
    before = len(served)
    tap(field())
    time.sleep(1)
    key(279)
    check("and by the keyboard's Paste", pasted(before), str(served[before:]))
    # The keyboard offers what was just copied, for a while, in the strip over its keys.
    keyboard = adb("shell", "settings", "get", "secure", "default_input_method").strip().split("/")[0]
    offer = until(lambda: in_any_window("Words to copy", keyboard), 5)
    if offer is None:
        print("SKIP the keyboard's own strip pastes in a page -> %s offers no copied words here" % keyboard, flush=True)
    else:
        had = (page_field().get("text") or "").count("Words to copy")
        tap(middle(offer))
        # A keyboard may put its words in as typed text, with no paste for the page to hear of.
        check("the copied words the keyboard offers go in the page",
              until(lambda: (page_field().get("text") or "").count("Words to copy") > had, 10) is not None,
              repr(page_field().get("text")))
    key(4)  # The keyboard.
    before = len(served)
    tap(middle(still(lambda: find("page", text="Read it"))))
    asks = until(lambda: find("shell", text=lambda t: "see the text and images you copy" in (t or "")), 10)
    check("a page's own button asks before it reads the clipboard by script", asks is not None and not any(x.startswith("/read-text") for x in served[before:]), str(served[before:]))
    if asks is not None:
        answer(see_named("shell", "Block"))
    until(lambda: any(x.startswith("/read-text") for x in served[before:]), 10)
    read = [x for x in served[before:] if x.startswith("/read-text")]
    check("and blocked, it reads nothing", read == ["/read-text?NotAllowedError"], str(read))
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        try:
            launch()
            bar = middle(type_in_bar("x"))
            key(67)
            long_press(bar)
            paste = paste_over(lambda: see("shell", kind=FIELD), "50-paste-address-" + shell)
            if paste is not None:
                tap(paste)
            check(shell + ": copied text is pasted in the address field by the bar over it",
                  paste is not None and until(lambda: find("shell", kind=FIELD, text="Words to copy") is not None, 10) is not None,
                  "no bar with Paste" if paste is None else repr(see("shell", kind=FIELD).get("text")))
        finally:
            use_shell("")


def holds():
    """What a hold and a swipe give in both Mobile shells, the web one and the native one
    (docs/shells.md, What a hold gives): the tab count's New tab and Close this tab; the
    address's Paste and go, saying what it opens, once a link is copied, then Copy link and
    Share, with no edit begun; a swipe up along the bar
    opening the switcher; in a group, a tap on the open tab in the strip closing nothing, a
    swipe sideways along the bar going to the next tab and back, and a held favicon giving its
    card's menu; and a group's card held in the switcher giving
    Rename, Colour, Ungroup and Close group, whose Rename names it."""
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        try:
            launch()
            go(BASE + "/a")
            see("page", label="to b")

            long_press(middle(see("shell", label="Tabs")))
            check(shell + ": a held tab count gives New tab and Close this tab",
                  until(lambda: named("shell", "New tab") is not None and named("shell", "Close this tab") is not None) is not None)
            shot("60-hold-count-" + shell)
            key(4)
            until(lambda: named("shell", "Close this tab") is None, 5)

            long_press(middle(see("shell", kind=FIELD)))
            check(shell + ": a held address gives Copy link and Share, and no edit",
                  until(lambda: all(named("shell", n) is not None for n in ("Copy link", "Share"))) is not None
                  and not keyboard_shown())
            copy_link()
            long_press(middle(see("shell", kind=FIELD)))
            paste = until(lambda: said("shell", "Paste and go", BASE + "/a"))
            copy = named("shell", "Copy link")
            check(shell + ": with a link copied, Paste and go comes first, showing it", paste is not None and copy is not None and box(paste)[1] < box(copy)[1],
                  "the shell says %s" % shown_words("shell")[:300])
            shot("61-hold-address-" + shell)
            key(4)
            until(lambda: said("shell", "Paste and go") is None, 5)

            left, top, right, bottom = box(see("shell", label="Tabs"))
            x, y = (left + right) // 2, (top + bottom) // 2
            adb("shell", "input", "swipe", str(x), str(y), str(x), str(y - 300), "250")
            check(shell + ": a swipe up along the bar opens the switcher", until(lambda: find("shell", label="Close Page A")) is not None)
            # The bar is the Tabs page's then: its own field, no address (docs/ux-guide.md, The phone).
            check(shell + ": the Tabs page's bar has its own field in the address's place, not focused",
                  until(lambda: (lambda f: f is not None and f.get("focused") != "true")(tabs_page_field()), 5) and not keyboard_shown(),
                  (lambda f: f.attrib if f is not None else None)(find("shell", kind=FIELD)))
            key(4)
            until(lambda: find("shell", label="Close Page A") is None, 5)
            long_press(middle(see_named("page", "to b")))
            tap(middle(see_named("shell", "In group")))
            strip_tab = until(lambda: find("shell", label=lambda l: (l or "").startswith("Go to ")))
            check(shell + ": In group starts a group, its strip showing", strip_tab is not None)
            tap(middle(see("shell", label="Page A")))
            time.sleep(1)
            check(shell + ": a tap on the open tab in the strip closes nothing",
                  find("shell", label="Page A") is not None and find("shell", label=lambda l: (l or "").startswith("Go to ")) is not None)
            # A swipe sideways along the bar goes to the group's next tab, and back (docs/ux-guide.md,
            # "Swipes and drags": the pill follows and the next tab's name comes in as it goes).
            left, top, right, bottom = box(see("shell", label="Tabs"))
            across = int(adb("shell", "wm", "size").split()[-1].split("x")[0])
            y = (top + bottom) // 2
            adb("shell", "input", "swipe", str(across * 7 // 10), str(y), str(across * 2 // 10), str(y), "300")
            check(shell + ": a swipe left along the bar goes to the group's next tab",
                  until(lambda: find("page", label="to b") is None, 5) is True)
            adb("shell", "input", "swipe", str(across * 2 // 10), str(y), str(across * 7 // 10), str(y), "300")
            check(shell + ": and a swipe right comes back", until(lambda: find("page", label="to b"), 5) is not None)
            long_press(middle(see("shell", label="Tabs")))
            check(shell + ": in a group, the held tab count gives New tab in group too",
                  until(lambda: named("shell", "New tab in group")) is not None)
            key(4)
            until(lambda: named("shell", "New tab in group") is None, 5)
            long_press(middle(see("shell", label=lambda l: (l or "").startswith("Go to "))))
            check(shell + ": a held favicon in the strip gives its card's menu",
                  until(lambda: named("shell", "Remove from group")) is not None)
            shot("62-hold-strip-" + shell)
            key(4)
            until(lambda: named("shell", "Remove from group") is None, 5)
            # Looked for once the menu is gone: what is behind a sheet isn't there for a screen reader.
            check(shell + ": a held favicon in the strip closes nothing", until(lambda: find("shell", label="Page A"), 5) is not None)

            press("Tabs")
            # The group's card: of what is named Group, the largest, as the strip's dot is too.
            # Not the strip itself, also named Group and under the switcher: in the List it is
            # larger than the group's row. It is what holds New tab in group.
            def group_card():
                view = screen_parts().get("shell")
                nodes = list(view.iter("node")) if view is not None else []
                strip = {id(k) for n in nodes if any(m.get("content-desc") == "New tab in group" for m in n.iter("node"))
                         and (n.get("content-desc") or n.get("text") or "").startswith("Group ") for k in n.iter("node")}
                cards = [n for n in nodes if id(n) not in strip
                         and (n.get("content-desc") or n.get("text") or "").startswith("Group ")]
                area = lambda n: (box(n)[2] - box(n)[0]) * (box(n)[3] - box(n)[1])
                return max(cards, key=area) if cards and area(max(cards, key=area)) > 0 else None
            card = until(group_card)
            if card is None:
                raise TimeoutError("never showed in the shell: the group's card")
            # By its title row: a press on one of its tabs' favicons, in its middle, is that tab's.
            density = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160
            left, top, right, _ = box(card)
            long_press((left + (right - left) // 3, top + int(28 * density)))
            check(shell + ": a held group card gives Rename, Colour, Ungroup and Close group",
                  until(lambda: all(named("shell", n) is not None for n in ("Rename", "Colour", "Ungroup", "Close group"))) is not None)
            shot("63-hold-group-" + shell)
            tap(middle(see_named("shell", "Rename")))
            see("shell", kind=FIELD, focused="true", label=lambda l: l != "Address")
            key(123)
            for _ in range(12):
                key(67)
            type_text("Trip")
            key(66)
            renamed = until(lambda: find("shell", label=lambda l: (l or "").startswith("Group Trip"))) is not None
            shown = []
            if not renamed:
                # What showed instead, for a failure seen once on Android 16 (gate-ol, 2026-11-30).
                shot("64-rename-missed-" + shell)
                view = screen_parts().get("shell")
                shown = [n.get("content-desc") or n.get("text") for n in (view.iter("node") if view is not None else ())
                         if n.get("content-desc") or n.get("text")][:30]
            check(shell + ": its Rename names the group, the switcher back", renamed, shown or "")
            key(4)

            # The count stays live while the address is edited; one tap on it then ends the edit
            # and opens Tabs, with the bar on top and at the foot, where the keyboard going drops
            # the bar under the finger: the count acts on the press while editing (docs/ux-guide.md).
            # launch() starts with no tabs kept, so Page A is the one tab. Not clear_data(): a start right after it was
            # killed by the clearing's own late task removal, and hung (2026-12-08).
            for at in ("top", "bottom"):
                adb("shell", "am", "force-stop", PACKAGE)
                prefs = profile_json("prefs.json")
                prefs["addressBarPosition"] = at
                profile_file("prefs.json", prefs)
                launch()
                go(BASE + "/a")
                see("page", label="to b")
                tap(middle(see("shell", kind=FIELD)))
                until(keyboard_shown, 5)
                type_text("half")
                press("Tabs")
                check(shell + ": the count tapped once mid-edit, the bar " + ("on top" if at == "top" else "at the foot") + ", opens Tabs with the edit ended, the keyboard down",
                      until(lambda: find("shell", label="Close Page A")) is not None
                      and until(lambda: not keyboard_shown() and find("shell", kind=FIELD, focused="true") is None, 5)
                      and tabs_page_field() is not None, (lambda f: f.attrib if f is not None else None)(find("shell", kind=FIELD)))
                shot("66-tabs-mid-edit-%s-%s" % (at, shell))
                key(4)
                until(lambda: find("shell", label="Close Page A") is None, 5)
            # The next shell starts as this one did, with the bar where it was.
            adb("shell", "am", "force-stop", PACKAGE)
            prefs = profile_json("prefs.json")
            prefs.pop("addressBarPosition", None)
            profile_file("prefs.json", prefs)
        except TimeoutError:
            stopped_here("holds", "holds-" + shell)
            raise
        finally:
            use_shell("")


def closed_in_the_switcher():
    """A tab closed in the switcher is under Recently closed on a new tab that was open already,
    in both Mobile shells: the page asked for its lists only as its tab was first shown."""
    for shell in ("mwshell", "mkshell"):
        # A new profile has nothing closed, so the row can only be this part's.
        clear_data()
        use_shell(shell)
        try:
            launch()
            go(BASE + "/a")
            see("page", label="to b")
            new_tab()
            until(lambda: find("shell", text="Frequently visited"), 10)
            check(shell + ": a new tab has no Recently closed while nothing was", said("shell", "Recently closed") is None)
            press("Tabs")
            press("Close Page A")
            until(lambda: find("shell", label="Close Page A") is None, 10)
            # The native Tabs page is named Tabs too; the bar's count is the lowest of that name.
            tap(middle(max((n for n in screen_parts()["shell"].iter("node") if "Tabs" in (n.get("content-desc"), n.get("text"))), key=lambda n: box(n)[3])))
            row = until(lambda: find("shell", text="Frequently visited") is not None and said("shell", "Recently closed"), 10)
            check(shell + ": back on it, a tab closed in the switcher is under Recently closed", row is not None,
                  "the shell says %s" % shown_words("shell")[:300])
            shot("76-closed-in-the-switcher-" + shell)
            if row is not None:
                tap(middle(row))
                check(shell + ": by its title", until(lambda: said("shell", "Page A"), 10) is not None)
        except Exception:
            stopped_here("closed_in_the_switcher", "closed_in_the_switcher-" + shell)
            raise
        finally:
            use_shell("")


def rename_a_tab():
    """Rename, the first row of a card's menu, in both Mobile shells: the card has the new name,
    still has it once the app has started again, and an empty one gives the page's title back."""
    for shell in ("mwshell", "mkshell"):
        clear_data()
        use_shell(shell)
        try:
            launch()
            go(BASE + "/a")
            see("page", label="to b")

            def rename(called, name):
                press("Tabs")
                x, y = middle(see("shell", label="Close " + called))
                long_press((x - 400, y))  # The row itself, beside its ×.
                tap(middle(see("shell", text="Rename")))
                see("shell", text="Cancel")
                shot("77-rename-a-tab-" + shell)
                key(67)  # The name now is all chosen, so one press of Delete empties it.
                if name:
                    type_text(name)
                tap(middle(see("shell", text="Save")))

            rename("Page A", "Night rota")
            check(shell + ": the card has the name given it",
                  until(lambda: find("shell", label="Close Night rota"), 10) is not None, "the shell says %s" % shown_words("shell")[:300])
            shot("78-renamed-tab-" + shell)
            time.sleep(3)  # The tabs are written.
            adb("shell", "am", "force-stop", PACKAGE)
            # Not launch, which starts with no tabs.
            until(lambda: PACKAGE + "_zygote" not in adb("shell", "ps", "-A", "-o", "NAME"))
            start_app(["shell", "am", "start", "-W", "-n", PACKAGE + "/" + ACTIVITY, "--ez", "skip-welcome", "true"])
            see("shell", timeout=60, label="Menu")
            see("page", label="to b")
            rename("Night rota", "")
            check(shell + ": it keeps it over a restart, and an empty name gives the title back",
                  until(lambda: find("shell", label="Close Page A"), 10) is not None, "the shell says %s" % shown_words("shell")[:300])
        except Exception:
            stopped_here("rename_a_tab", "rename_a_tab-" + shell)
            raise
        finally:
            use_shell("")


def tabs_field():
    """The Tabs page's field, and what a hold on the bar gives there and on one of our pages, in
    both Mobile shells (docs/ux-guide.md, "The Tabs page owns the bar"), with the bar at the foot
    and on top: typing filters the cards, over the keyboard; Enter shows the first found; an
    address's row opens it in a new tab; + opens a new tab with the keyboard up; and Paste and
    go there opens what is copied in a new tab."""
    for shell in ("mwshell", "mkshell"):
        # A new profile, as in back_history: /b went to the /busy an earlier part left.
        clear_data()
        use_shell(shell)
        try:
            for at in ("bottom", "top"):
                where = shell + ", the bar " + ("on top" if at == "top" else "at the foot")
                adb("shell", "am", "force-stop", PACKAGE)
                prefs = profile_json("prefs.json")
                prefs["addressBarPosition"] = at
                profile_file("prefs.json", prefs)
                launch()
                go(BASE + "/a")
                see("page", label="to b")
                long_press(middle(see("shell", kind=FIELD)))
                copy_link()
                menu("New Tab")
                go(BASE + "/b")
                asked("/b")

                press("Tabs")
                until(tabs_page_field)
                both = until(lambda: all(find("shell", label=lambda l: (l or "").startswith("Close " + t)) is not None for t in ("Page A", "Page B")), 10)
                shot("67-tabs-%s-%s" % (at, shell))
                tap(middle(until(tabs_page_field)))
                check(where + ": a tap on the Tabs page's field brings the keyboard up, the bar staying and + gone",
                      until(lambda: keyboard_shown() and tabs_page_field() is not None and find("shell", label="New tab") is None, 10) is True)
                type_in_tabs_field("page a")
                # Page B has the words too, the a in its localhost, so only as typed is it left out.
                check(where + ": typing leaves the tabs that have it as typed", both is not None and
                      until(lambda: find("shell", label="Close Page A") is not None and find("shell", label=lambda l: (l or "").startswith("Close Page B")) is None, 10) is True)
                search = until(lambda: said("shell", "page a", "in a new tab"), 10)
                bar, page_size = until(tabs_page_field), screen_size()
                check(where + ": and a row searches for it in a new tab, against the bar",
                      search is not None and bar is not None and (box(search)[1] >= box(bar)[1] if at == "top" else box(search)[3] <= box(bar)[3]),
                      (search.get("bounds") if search is not None else None, bar.get("bounds") if bar is not None else None, page_size))
                shot("67-tabs-typing-%s-%s" % (at, shell))
                key(66)
                check(where + ": Enter shows the first tab found", until(lambda: find("page", label="to b"), 10) is not None
                      and until(lambda: not keyboard_shown(), 5) is True)

                press("Tabs")
                tap(middle(until(tabs_page_field)))
                until(keyboard_shown, 10)
                served.clear()
                type_in_tabs_field(BASE + "/c")
                visit = until(lambda: said("shell", "Visit in a new tab"), 10)
                check(where + ": an address makes a row that visits it", visit is not None, "the shell says %s" % shown_words("shell")[:300])
                shot("67-tabs-address-%s-%s" % (at, shell))
                if visit is not None:
                    tap(middle(visit))
                    check(where + ": which opens it in a new tab", asked("/c"), str(served))

                press("Tabs")
                tap(middle(see("shell", label="New tab")))
                check(where + ": + on the Tabs page opens a new tab, the keyboard up",
                      until(lambda: keyboard_shown() and find("shell", text="Frequently visited") is not None, 10) is True)
                keyboard_away()

                press("Tabs")
                long_press(middle(until(tabs_page_field)))
                check(where + ": the Tabs page's bar held gives Paste and go in a new tab, then New tab",
                      until(lambda: said("shell", "Paste and go", BASE + "/a", "in a new tab") is not None and named("shell", "New tab") is not None, 10) is True
                      and not keyboard_shown(), "the shell says %s" % shown_words("shell")[:300])
                shot("67-hold-tabs-%s-%s" % (at, shell))
                key(4)
                until(tabs_page_field, 5)
                key(4)
                until(lambda: tabs_page_field() is None, 5)

                menu("Settings")
                see("shell", label="Close Settings")
                shot("67-settings-bar-%s-%s" % (at, shell))
                served.clear()
                long_press(middle(see("shell", text="Settings")))
                paste = until(lambda: said("shell", "Paste and go", BASE + "/a", "in a new tab"), 10)
                check(where + ": Settings' bar held gives it too", paste is not None, "the shell says %s" % shown_words("shell")[:300])
                shot("67-hold-settings-%s-%s" % (at, shell))
                if paste is not None:
                    tap(middle(paste))
                    check(where + ": and it opens what was copied", asked("/a"), str(served))

            # What the app copied before it last started counts as another app's: not read at the
            # hold, and read once Paste and go is chosen.
            launch()
            go(BASE + "/b")
            asked("/b")
            served.clear()
            long_press(middle(see("shell", kind=FIELD)))
            paste = until(lambda: named("shell", "Paste and go"), 10)
            check(shell + ": what it can't say it copied itself, Paste and go doesn't show", paste is not None and said("shell", "Paste and go", "/a") is None,
                  "the shell says %s" % shown_words("shell")[:300])
            shot("67-hold-theirs-%s" % shell)
            if paste is not None:
                tap(middle(paste))
                check(shell + ": and choosing it goes there", asked("/a"), str(served))
        except TimeoutError:
            stopped_here("tabs_field", "tabs_field-" + shell)
            raise
        finally:
            adb("shell", "am", "force-stop", PACKAGE)
            prefs = profile_json("prefs.json")
            prefs.pop("addressBarPosition", None)
            profile_file("prefs.json", prefs)
            use_shell("")


def status_bar_height():
    """How far down the status bar reaches, a camera cutout's part with it, in device pixels, as
    Android's window list has it: its insets from Android 11 on, the stable frame on 10."""
    said_so = adb("shell", "dumpsys", "window", "displays")
    found = re.search(r"(?:statusBars|ITYPE_STATUS_BAR)[^\n]*?frame=\[0, ?0\]\[\d+, ?(\d+)\]", said_so) or re.search(r"mStable=\[0,(\d+)\]", said_so)
    if found is None:
        raise RuntimeError("Android's window list names no status bar")
    return int(found.group(1))


def page_told_the_app_is_left():
    """A page is told when nobody sees it any more, and when they do again, once each: as the app
    is left, the first time after a start or in a new tab too, and as another tab is opened. A tab
    behind another hears nothing of the app being left and back (docs/fragility.md)."""
    home = lambda: key(3)
    back = lambda: adb("shell", "am", "start", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER", "-n", PACKAGE + "/" + ACTIVITY)

    def told(what, act, *words):
        """What the pages were told by act, all of it and in any order: a second word would be late."""
        served.clear()
        act()
        for word in words:
            asked("/told-" + word, 10)
        time.sleep(2)
        heard = sorted(s[len("/told-"):] for s in served if s.startswith("/told-"))
        check(what, heard == sorted(words), heard)

    clear_data()
    launch()
    go(BASE + "/seen-one")
    time.sleep(2)
    for time_ in ("first", "second"):
        told("the %s time the app is left, its page is told, once" % time_, home, "one-hidden")
        told("and once as it is back", back, "one-visible")
    told("a new tab opened over it: it is told, once", lambda: (menu("New Tab"), go(BASE + "/seen-two")), "one-hidden")
    for time_ in ("first", "second"):
        told("in the new tab, the %s time the app is left: its page alone is told" % time_, home, "two-hidden")
        told("and as it is back, the tab behind it isn't", back, "two-visible")
    press("Tabs")
    see_named("shell", "Seen one")
    told("the first tab opened again: each page is told its own", lambda: tap(middle(see_named("shell", "Seen one"))), "one-visible", "two-hidden")
    told("the app left from there: the first tab's page alone is told", home, "one-hidden")
    told("and as it is back", back, "one-visible")


def tab_sound():
    """A tab's sound mark in both Mobile shells (docs/popout-video.md): on its card in the
    switcher while its page plays, a tap mutes it, another unmutes it, and the switcher stays
    open; the card's menu does the same; the list has the mark too; and it goes with the sound."""
    for shell in ("mwshell", "mkshell"):
        clear_data()
        use_shell(shell)
        try:
            launch()
            go(BASE + "/tone")
            tap(middle(see_named("page", "play")))
            check(shell + ": the page plays its tone", asked("/tone-on"), served[-5:])
            press("Tabs")
            see("shell", label="Close Tone")
            # Which of the two it opens as is the profile's own (Go's switcherView).
            tap(middle(see_named("shell", "Grid")))
            mark = lambda word: find("shell", label=word + " Tone")

            def in_line():
                """The mark on the ×'s line, as in a row; on a card it is well under it."""
                m, x = mark("Mute"), find("shell", label="Close Tone")
                return m is not None and x is not None and abs(middle(m)[1] - middle(x)[1]) < (box(x)[3] - box(x)[1]) // 2

            check(shell + ": a playing tab's card shows its speaker", until(lambda: mark("Mute")) is not None, shown_words("shell")[:300])
            check(shell + ": on a card, not a row", until(lambda: in_line() is False) is True)
            shot("71-sound-" + shell)
            press("Mute Tone")
            check(shell + ": a tap on it mutes the tab", until(lambda: mark("Unmute")) is not None, shown_words("shell")[:300])
            check(shell + ": and stays in the switcher", find("shell", label="Close Tone") is not None)
            shot("71-sound-muted-" + shell)
            small = small_targets()
            check(shell + ": it is 48dp or more each way, as all there", not small, ", ".join(small))
            press("Unmute Tone")
            check(shell + ": another tap unmutes it", until(lambda: mark("Mute")) is not None, shown_words("shell")[:300])
            tap(middle(see_named("shell", "List")))
            check(shell + ": the list's row has it too, beside the ×", until(in_line) is True, shown_words("shell")[:300])
            shot("71-sound-list-" + shell)
            small = small_targets()
            check(shell + ": and every control there is 48dp or more each way", not small, ", ".join(small))
            m, x = box(mark("Mute")), box(find("shell", label="Close Tone"))
            check(shell + ": the speaker and the × don't lie over each other", m[2] <= x[0] or x[2] <= m[0], (m, x))
            tap(middle(see_named("shell", "Grid")))
            left, top, right, bottom = box(see("shell", label="Close Tone"))
            # The card's title, beside its ×.
            long_press((left - (right - left), (top + bottom) // 2))
            tap(middle(see_named("shell", "Mute Tab")))
            until(lambda: named("shell", "Mute Tab") is None, 5)
            if find("shell", label="Close Tone") is None:
                press("Tabs")
            check(shell + ": Mute Tab in the card's menu mutes it", until(lambda: mark("Unmute")) is not None, shown_words("shell")[:300])
            press("Unmute Tone")
            until(lambda: mark("Mute"))
            key(4)
            tap(middle(see_named("page", "stop")))
            asked("/tone-off")
            press("Tabs")
            see("shell", label="Close Tone")
            check(shell + ": the speaker goes once the sound stops",
                  until(lambda: mark("Mute") is None and mark("Unmute") is None and find("shell", label="Close Tone") is not None) is True, shown_words("shell")[:300])
        except TimeoutError:
            stopped_here("tab_sound", "tab_sound-" + shell)
            raise
        finally:
            adb("shell", "am", "force-stop", PACKAGE)
            use_shell("")


def small_window():
    """Our app's window while it is Android's small one (picture-in-picture): left, top, right and
    bottom, or None. Read from the window itself: each Android lists its tasks its own way."""
    said = adb("shell", "dumpsys", "window", "windows")
    at = said.find("BrowserActivity}")
    # Up to the next window, whose being visible says nothing of ours.
    said = said[at:].split("\n  Window #", 1)[0] if at >= 0 else ""
    frame = re.search(r"(?:mFrame|frame)=\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]", said)
    if frame is None or "isVisible=true" not in said:
        return None
    l, t, r, b = (int(n) for n in frame.groups())
    wide = int(re.findall(r"(\d+)x\d+", adb("shell", "wm", "size"))[-1])
    return (l, t, r, b) if r - l < wide * 0.9 else None


def small_window_button(name):
    """The middle of a button Android shows over the small window at a tap. From Android 11 it is
    only in uiautomator's list of every window."""
    node = system_node(**{"content-desc": name})
    if node is not None:
        return middle(node)
    adb("shell", "uiautomator", "dump", "--windows", "/data/local/tmp/windows.xml")
    said = adb("shell", "cat", "/data/local/tmp/windows.xml")
    at = re.search(r'content-desc="%s"[^>]*?bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"' % re.escape(name), said)
    return at and ((int(at[1]) + int(at[3])) // 2, (int(at[2]) + int(at[4])) // 2)


def video_as_its_tab_is_left():
    """A video playing aloud goes on in a small view inside the app as the person opens another
    tab, in both Mobile shells: over the page, above the bar. Its buttons mute, pause, close it and
    go to its tab, each with 48dp of its own; it is out of sight under the tab switcher, a menu and
    the keyboard of the address field, and above a page's own keyboard; a finger takes it to the
    other side or off it, where a handle brings it back; the app left and opened again has it in
    its place (docs/popout-video.md)."""
    home = lambda: adb("shell", "input", "keyevent", "KEYCODE_HOME")
    back = lambda: adb("shell", "am", "start", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER", "-n", PACKAGE + "/" + ACTIVITY)
    typing = lambda: "mInputShown=true" in adb("shell", "dumpsys", "input_method")
    density = int(re.findall(r"density: (\d+)", adb("shell", "wm", "density"))[-1]) / 160
    wide, high = (int(n) for n in re.findall(r"(\d+)x(\d+)", adb("shell", "wm", "size"))[-1])
    ours = lambda name: system_node(**{"content-desc": name})

    def small():
        """The small view: left, top, right, bottom, or None while it is out of sight."""
        node = ours("Small video")
        at = node is not None and box(node)
        return at if at and at[0] < wide and at[2] > 0 and at[2] - at[0] > 40 * density else None

    def plays_on():
        since = len(served)
        return until(lambda: any(s.startswith("/film-on") for s in served[since:]), 6) is not None

    def drag(by):
        l, t, r_, b = small()
        x, y = (l + r_) // 2, (t + b) // 2
        adb("shell", "input", "swipe", str(x), str(y), str(max(1, min(wide - 1, x + by))), str(y), "400")
        time.sleep(1)

    def button(*names):
        """Shows the buttons and gives the first of these. A look can outlast them: twice more."""
        for _ in range(3):
            at = small()
            if at is None:
                return None
            tap((at[0] + int(12 * density), at[1] + int(12 * density)))
            found = next((n for n in map(ours, names) if n is not None), None)
            if found is not None:
                return found
            time.sleep(4)
        return None

    def press_ours(name):
        node = button(name)
        check(shell + ": its %s button is there" % name, node is not None, small())
        if node is not None:
            time.sleep(4)  # Gone by now, whichever look found it: shown again, and pressed at once.
            at = small()
            tap((at[0] + int(12 * density), at[1] + int(12 * density)))
            time.sleep(0.5)
            tap(middle(node))

    for shell in ("mwshell", "mkshell"):
        clear_data()
        use_shell(shell)
        try:
            launch()
            go(BASE + "/film")
            tap(middle(see_named("page", "play")))
            check(shell + ": the film plays", asked("/film-play"), served[-5:])
            time.sleep(2)
            check(shell + ": nothing floats over its own tab", small() is None)
            menu("New Tab")
            until(typing, 10)
            time.sleep(1)
            check(shell + ": out of sight while the address field has the keyboard", small() is None)
            check(shell + ": its sound going on", plays_on(), served[-3:])
            keyboard_away()
            check(shell + ": there over the new tab once that is away", until(small, 8) is not None)
            shot("73-inside-new-tab-" + shell)
            go(BASE + "/beside-film")
            place = until(small, 10)
            check(shell + ": and over the page opened there", place is not None)
            check(shell + ": still playing", plays_on(), served[-3:])
            shot("73-inside-" + shell)
            check(shell + ": by the right side, above the bar", place and wide - 24 * density < place[2] < wide and place[3] < high - 60 * density, place)

            node = button("Mute")
            shot("73-inside-buttons-" + shell)
            # In one look: they are gone before a second.
            boxes = {}
            for _ in range(3):
                at = small()
                time.sleep(4)
                tap((at[0] + int(12 * density), at[1] + int(12 * density)))
                out = screen_xml()
                boxes = {n: tuple(map(int, m.groups())) for n in ("Close", "Go to tab", "Pause", "Mute")
                         for m in [re.search(r'content-desc="%s"[^>]*?bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"' % n, out)] if m}
                if len(boxes) == 4:
                    break
            if len(boxes) == 4:
                check(shell + ": each button is 48dp each way", all(min(b[2] - b[0], b[3] - b[1]) >= 47 * density for b in boxes.values()), boxes)
                over = [(m, n) for m, a in boxes.items() for n, b in boxes.items() if m < n and min(a[2], b[2]) - max(a[0], b[0]) > 1 and min(a[3], b[3]) - max(a[1], b[1]) > 1]
                check(shell + ": and no two lie over each other", not over, (over, boxes))
            else:
                check(shell + ": all four buttons show", False, boxes)
            press_ours("Mute")
            check(shell + ": Mute mutes it, and offers Unmute", button("Unmute") is not None)
            press_ours("Unmute")
            served.clear()
            press_ours("Pause")
            check(shell + ": Pause pauses it", asked("/film-pause"), served[-3:])
            press_ours("Play")
            check(shell + ": Play plays it", asked("/film-play"), served[-3:])

            press("Tabs")
            see("shell", label="Close Beside")
            time.sleep(1)
            check(shell + ": out of sight under the tab switcher", small() is None)
            key(4)
            check(shell + ": and back after", until(small, 8) == place, (small(), place))
            tap(middle(see("page", kind=FIELD)))
            until(typing, 10)
            time.sleep(1)
            up = until(small, 5)
            shot("73-inside-keyboard-" + shell)
            check(shell + ": above the keyboard of a page's own field", up is not None and up[3] < place[3], (up, place))
            keyboard_away()
            check(shell + ": and down again after", until(lambda: small() == place or None, 8) is True, (small(), place))

            drag(-wide // 2)
            left = small()
            check(shell + ": a finger takes it to the other side", left is not None and 0 < left[0] < 24 * density, left)
            drag(-wide)
            handle = until(lambda: ours("Show video"), 5)
            check(shell + ": pushed off the side it leaves a handle", handle is not None and small() is None, small())
            shot("73-inside-tucked-" + shell)
            check(shell + ": still playing", plays_on(), served[-3:])
            if handle is not None:
                tap(middle(handle))
                check(shell + ": which brings it back", until(small, 5) == left, (small(), left))

            home()
            check(shell + ": leaving the app makes it Android's small window", until(small_window, 10) is not None, in_front_now())
            check(shell + ": playing on", plays_on(), served[-3:])
            time.sleep(3)
            back()
            until(lambda: "BrowserActivity" in in_front_now() and not small_window(), 15)
            check(shell + ": back in the app, it is where it was", until(lambda: small() == left or None, 8) is True, (small(), left))
            check(shell + ": still playing", plays_on(), served[-3:])

            press_ours("Go to tab")
            check(shell + ": Go to tab opens its tab", until(lambda: named("page", "small"), 10) is not None, shown_words("shell")[:200])
            check(shell + ": with the video in its page again", until(lambda: small() is None or None, 8) is True and plays_on(), served[-3:])
            press("Tabs")
            tap(middle(see_named("shell", "Beside")))
            until(small, 10)
            served.clear()
            press_ours("Close")
            check(shell + ": Close closes it", until(lambda: small() is None or None, 8) is True)
            check(shell + ": and pauses the video", asked("/film-pause"), served[-3:])
        except TimeoutError:
            stopped_here("video_as_its_tab_is_left", "video-inside-" + shell)
            raise
        finally:
            adb("shell", "am", "force-stop", PACKAGE)
            use_shell("")


def video_as_the_app_is_left():
    """A video playing aloud floats as the person leaves the app, in the small window Android
    gives us, plays on there, and is back in its page as they return, with the keyboard up too;
    its Pause button, the screen going off and closing it pause it. None floats that is paused or muted, from the tab
    switcher or under Android's share sheet, for a sound with no video, or with Float videos off
    (docs/popout-video.md)."""
    home = lambda: adb("shell", "input", "keyevent", "KEYCODE_HOME")
    back = lambda: adb("shell", "am", "start", "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER", "-n", PACKAGE + "/" + ACTIVITY)
    front = lambda: "BrowserActivity" in in_front_now() and not small_window()

    def plays_on():
        since = len(served)
        return until(lambda: any(s.startswith("/film-on") for s in served[since:]), 6) is not None

    def stays_out(what):
        """Leaving the app now floats nothing; and the app comes back."""
        home()
        until(lambda: "BrowserActivity" not in in_front_now(), 10)
        time.sleep(2)
        check(what + " floats nothing", not small_window())
        back()
        until(front, 15)

    launch()
    go(BASE + "/film")
    tap(middle(see_named("page", "small")))
    check("a page's own request for the small window is refused, as there is none for a page", asked("/film-small-NotSupportedError") is True, served[-3:])
    tap(middle(see_named("page", "play")))
    check("the film plays", asked("/film-play"), served[-5:])
    time.sleep(2)
    home()
    check("leaving the app floats its video", until(small_window, 10) is not None, in_front_now())
    check("it plays on in the small window", plays_on(), served[-3:])
    # The app gives the window up when the page hands it no video in time.
    time.sleep(3)
    check("and stays there", small_window() is not None, in_front_now())
    shot("72-video-floats")
    back()
    check("opening the app puts it back", until(front, 15) is True, in_front_now())
    check("still playing, in its page", plays_on(), served[-3:])
    shot("72-video-back")

    home()
    until(small_window, 10)
    time.sleep(3)
    adb("shell", "am", "start", "-a", "android.intent.action.VIEW", "-d", "http://" + BASE + "/beside-film", "-n", PACKAGE + "/" + ACTIVITY)
    until(front, 15)
    time.sleep(3)
    shown = lambda: (lambda page: page is not None and page.get("text"))(screen_parts().get("page"))
    check("a link in another app opens its page while a video floats", until(lambda: shown() == "Beside", 10) is not None, shown())
    check("with the video in the small view over it", system_node(**{"content-desc": "Small video"}) is not None)
    check("still playing", plays_on(), served[-3:])
    shot("72-video-link")
    press("Tabs")
    press("Close Beside")
    tap(middle(see_named("shell", "Film")))
    time.sleep(2)

    home()
    until(small_window, 10)
    time.sleep(3)
    def press_over(name, picture):
        """A tap on the window shows Android's buttons and ours; this presses one of them."""
        pressed, place = None, small_window()
        for _ in range(3 if place is not None else 0):
            l, t, r, b = place
            tap(((l + r) // 2, (t + b) // 2))
            pressed = until(lambda: small_window_button(name), 5)
            if pressed is not None:
                break
            time.sleep(4)  # One look can take as long as the buttons stay: gone, then once more.
        check("its %s button is there, by its name" % name, pressed is not None, place)
        if pressed is None:
            return False
        served.clear()
        # Finding it takes longer than the buttons stay, and a tap in the middle of the window
        # while they show is Expand: gone first, then shown again and pressed at once.
        time.sleep(4)
        tap(((l + r) // 2, (t + b) // 2))
        time.sleep(0.7)
        tap(pressed)
        shot(picture)
        return True

    def playing_again():
        back()
        until(front, 15)
        if not plays_on():
            tap(middle(see_named("page", "play")))
            asked("/film-play")
            time.sleep(2)  # Not heard yet, it wouldn't float.

    if press_over("Pause", "72-video-buttons"):
        check("and pauses it", asked("/film-pause"), served[-3:])
    playing_again()
    home()
    until(small_window, 10)
    time.sleep(3)
    served.clear()
    key(223)  # Sleep, then below Wake and Menu, which puts the lock screen away.
    check("the screen going off pauses the video that floats", asked("/film-pause"), served[-3:])
    time.sleep(2)
    key(224)
    time.sleep(1)
    key(82)
    time.sleep(3)
    check("which floats on, paused, once the phone is unlocked", small_window() is not None and not plays_on(), served[-3:])
    playing_again()
    home()
    until(small_window, 10)
    time.sleep(3)
    if press_over("Close", "72-video-close"):
        check("which closes the window", until(lambda: small_window() is None or None, 8) is not None, in_front_now())
        check("and pauses the video", asked("/film-pause"), served[-3:])
        check("which stays paused, with nobody there to see it", not plays_on(), served[-3:])
    playing_again()

    # By its kind: Android gives a field's name as its hint, which uiautomator shows from Android 16.
    tap(middle(see("page", kind=FIELD)))
    typing = until(lambda: "mInputShown=true" in adb("shell", "dumpsys", "input_method"), 10) is True
    home()
    check("it floats too as someone writing under it leaves", typing and until(small_window, 10) is not None, "keyboard %s, %s" % (typing, in_front_now()))
    back()
    until(front, 15)
    check("and plays on in its page after that", plays_on(), served[-3:])
    if "mInputShown=true" in adb("shell", "dumpsys", "input_method"):
        key(4)
        time.sleep(1)

    long_press(middle(see_named("page", "A link")))
    tap(middle(see_named("shell", "Share")))
    until(lambda: "BrowserActivity" not in in_front_now(), 10)
    time.sleep(2)
    check("Android's share sheet over the page floats nothing", not small_window(), in_front_now())
    key(4)
    until(front, 10)
    press("Tabs")
    see("shell", label="Close Film")
    stays_out("the tab switcher")
    press("Mute Film")
    key(4)
    stays_out("a muted video")
    press("Tabs")
    press("Unmute Film")
    key(4)
    time.sleep(2)
    served.clear()
    # Playing on, it would float inside the app and go with it (video_as_its_tab_is_left).
    tap(middle(see_named("page", "play")))
    asked("/film-pause")
    adb("shell", "am", "start", "-a", "android.intent.action.VIEW", "-d", "http://" + BASE + "/film", "-n", PACKAGE + "/" + ACTIVITY)
    time.sleep(4)
    stays_out("a page whose video is paused")
    go(BASE + "/tone")
    tap(middle(see_named("page", "play")))
    asked("/tone-on")
    time.sleep(2)
    stays_out("a sound with no video")

    adb("shell", "am", "force-stop", PACKAGE)
    prefs = profile_json("prefs.json")
    profile_file("prefs.json", {**prefs, "floatVideo": False})
    try:
        launch()
        go(BASE + "/film")
        served.clear()
        tap(middle(see_named("page", "play")))
        asked("/film-play")
        time.sleep(2)
        stays_out("with Float videos off, a playing video")
        check("it paused instead", "/film-pause" in served, served[-5:])
        check("and plays again by itself, back in the app", plays_on(), served[-5:])
    finally:
        adb("shell", "am", "force-stop", PACKAGE)
        profile_file("prefs.json", prefs)


def sound_on_a_group():
    """The sound badge on a group's icons in both Mobile shells' switchers, one group with two
    tabs playing beside one with none (docs/popout-video.md). The badge is only an icon there,
    so the picture shows it, for ux."""
    for shell in ("mwshell", "mkshell"):
        clear_data()
        use_shell(shell)
        try:
            launch()
            for i, page in enumerate(("/tone", "/tone-two", "/a", "/b")):
                if i:
                    menu("New Tab")
                go(BASE + page)
                asked(page)
                if page.startswith("/tone"):
                    since = len(served)
                    tap(middle(see_named("page", "play")))
                    until(lambda: "/tone-on" in served[since:])
            press("Tabs")
            tap(middle(see_named("shell", "Grid")))
            groups = lambda: [n for n in screen_parts()["shell"].iter("node") if (n.get("content-desc") or "").startswith("Group ")]
            drag_card("Page A", "Page B")()
            check(shell + ": a group of the silent two", until(lambda: len(groups()) >= 1 or None) is not None, shown_words("shell")[:300])
            drag_card("Tone", "Second tone")()
            check(shell + ": and one of the playing two", until(lambda: find("shell", label="Mute Tone") is None) is True, shown_words("shell")[:300])
            shot("72-sound-groups-" + shell)
        except TimeoutError:
            stopped_here("sound_on_a_group", "sound_on_a_group-" + shell)
            raise
        finally:
            adb("shell", "am", "force-stop", PACKAGE)
            use_shell("")


def suggestions_from_top():
    """Settings, Appearance, List suggestions from the top, in both Mobile shells with the bar at
    the foot: the same suggestions the other way up, the first right under the status bar, clear
    of it and of a camera cutout, the last over the bar, and a page's arrow still works."""
    density = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160

    def arrows():
        """Each suggestion's arrow, from the top down: its name and its box."""
        view = screen_parts().get("shell")
        nodes = [n for n in (view.iter("node") if view is not None else ()) if (n.get("content-desc") or n.get("text") or "").startswith("Edit ")]
        return sorted(((n.get("content-desc") or n.get("text"), box(n)) for n in nodes), key=lambda r: r[1][1])

    def settled():
        """The arrows once two readings agree, as the list fills while Go looks things up."""
        now = arrows()
        time.sleep(0.5)
        return now if len(now) >= 2 and now == arrows() else None

    for shell in ("mwshell", "mkshell"):
        clear_data()
        use_shell(shell)
        try:
            launch()
            for page in ("/a", "/c", "/b"):
                go(BASE + page)
                asked(page)
            seen = {}
            for on in (False, True):
                adb("shell", "am", "force-stop", PACKAGE)
                prefs = profile_json("prefs.json")
                prefs.update(addressBarPosition="bottom", suggestionsFromTop=on)
                profile_file("prefs.json", prefs)
                launch()
                type_in_bar("page")
                seen[on] = until(settled, 15) or []
                shot("70-suggestions-%s-%s" % ("from-top" if on else "from-bar", shell))
            names = {on: [name for name, _ in rows] for on, rows in seen.items()}
            check(shell + ": from the top, the same suggestions are the other way up", len(names[True]) >= 2 and names[True] == names[False][::-1], names)
            check(shell + ": the first is the search for what is typed", names[True][:1] == ["Edit page"], names[True])
            field, clear = see("shell", kind=FIELD), status_bar_height()
            if not seen[True]:
                raise TimeoutError("never showed in the shell: a suggestion's arrow")
            top, last = seen[True][0][1], seen[True][-1][1]
            check(shell + ": the first is right under the status bar, clear of it", clear > 0 and clear <= top[1] <= clear + 12 * density, (clear, top))
            check(shell + ": and the last is over the bar", last[3] <= box(field)[1], (last, box(field)))
            # A page's, the search's holding only what was typed.
            page = next((b for name, b in seen[True] if "Page " in name or "localhost" in name), None)
            if page is not None:
                tap(((page[0] + page[2]) // 2, (page[1] + page[3]) // 2))
            check(shell + ": a page's arrow puts its address in the field, still editing",
                  page is not None and until(lambda: find("shell", kind=FIELD, focused="true", text=lambda t: "localhost" in (t or "")), 10) is not None,
                  (names[True], (lambda f: f.get("text") if f is not None else None)(find("shell", kind=FIELD))))
        except TimeoutError:
            stopped_here("suggestions_from_top", "suggestions_from_top-" + shell)
            raise
        finally:
            adb("shell", "am", "force-stop", PACKAGE)
            prefs = profile_json("prefs.json")
            prefs.pop("addressBarPosition", None)
            prefs.pop("suggestionsFromTop", None)
            profile_file("prefs.json", prefs)
            use_shell("")


def own_address_again():
    """The address of the page shown, typed again and entered, reloads it, in both Mobile
    shells: the server is asked for it once more. With a #part too, which only scrolled the
    page while a shell's row for the address was loaded as a new one. The page has the next
    touch."""
    for shell in ("mwshell", "mkshell"):
        clear_data()
        use_shell(shell)
        try:
            launch()
            for address in ("/a", "/a#part"):
                # Not go(), whose note looks for the #part in what the server was asked for.
                type_in_bar(BASE + address)
                key(66)
                see("page", label="to b")
                time.sleep(2)  # The page's own requests, its icon's too, are over.
                since = time.time()
                shown = type_in_bar(BASE + address).get("text")
                key(66)
                asks = lambda: [p for t, p in asked_at if t >= since]
                check("%s: %s, the page's own address, typed again asks for the page again" % (shell, address),
                      until(lambda: "/a" in asks(), 10) is not None, (shown, asks()))
                check("%s: %s: and the field is left" % (shell, address), until(lambda: find("shell", kind=FIELD, focused="true") is None, 5) is not None)
                shot("71-own-address-%s-%s" % (shell, "part" if "#" in address else "plain"))
            time.sleep(3)  # Any drawing is over: a touch lost now is lost for good.
            link = see("page", label="to b")
            del served[:]
            tap(middle(link))
            check(shell + ": the first touch after it is the page's", asked("/b", 8) is not None, str(served))
        except TimeoutError:
            stopped_here("own_address_again", "own_address_again-" + shell)
            raise
        finally:
            use_shell("")


def typed_actions():
    """An action typed by name in the address field, in both Mobile shells: "downloads", one word,
    is the second row, untinted, and Enter searches; "move work" has Move Tab to Work in the row by
    the field, tinted, the search next, and Enter takes the tab to that workspace."""
    def rows():
        """The list's rows from the field up: its actions and its search, each a name and a box."""
        view = screen_parts().get("shell")
        name = lambda n: re.sub(r"\s+", " ", n.get("content-desc") or n.get("text") or "").strip()
        nodes = [(name(n), box(n)) for n in (view.iter("node") if view is not None else ()) if n.get("clickable") == "true"]
        found = [("action", name, b) for name, b in nodes if name.endswith("Action")] + [("search", name[len("Edit "):], b) for name, b in nodes if name in ("Edit move work", "Edit downloads")]
        return sorted(found, key=lambda r: -r[2][1])

    tabs = lambda: [t for w in profile_json("session.json").get("windows", []) for t in w["tabs"]]
    # The row's colour between its foot and its words, away from the arrow, as (r, g, b).
    ground = lambda row: pixel_at(box(see("shell", kind=FIELD))[0] + 40, row[2][3] - 6)
    kept = profile_json("workspaces.json")
    for shell in ("mwshell", "mkshell"):
        clear_data()
        use_shell(shell)
        prefs = profile_json("prefs.json")
        prefs["addressBarPosition"] = "bottom"
        profile_file("prefs.json", prefs)
        profile_file("workspaces.json", {"version": 2, "workspaces": [{"id": "", "name": "Main", "color": "#3470d0"}, {"id": "0a1b2c3d", "name": "Work", "color": "#c2410c"}]})
        try:
            launch()
            go(BASE + "/a")
            see("page", label="to b")
            type_in_bar("downloads")
            two = until(lambda: (lambda r: r if [k for k, _, _ in r][:2] == ["search", "action"] else None)(rows()), 10)
            shot("79-typed-downloads-" + shell)
            check(shell + ": an action of one word comes after the search", two is not None and two[1][1].startswith("Downloads"), two or rows())
            check(shell + ": and neither row is tinted", two is not None and ground(two[0]) == ground(two[1]), two and (ground(two[0]), ground(two[1])))
            key(66)
            check(shell + ": and Enter searches", until(lambda: any(t["url"].startswith("https://") and "=downloads" in t["url"] for t in tabs()), 20) is True, [t["url"] for t in tabs()])

            launch()
            go(BASE + "/a")
            see("page", label="to b")
            type_in_bar("move work")
            two = until(lambda: (lambda r: r if [k for k, _, _ in r][:2] == ["action", "search"] else None)(rows()), 10)
            shot("79-typed-move-work-" + shell)
            check(shell + ": \"move work\" has Move Tab to Work by the field and the search next", two is not None and re.fullmatch(r"Move Tab to ?Work,? Opens the page again there,? Action", two[0][1]) is not None, two or rows())
            check(shell + ": the row Enter takes is tinted, the search's isn't", two is not None and ground(two[0]) != ground(two[1]), two and (ground(two[0]), ground(two[1])))
            key(66)
            check(shell + ": and Enter takes the tab to Work", until(lambda: any(t["url"].endswith("/a") and t["workspace"] == "0a1b2c3d" for t in tabs()), 20) is True, tabs())
            check(shell + ": with no search", not any("=move" in t["url"] for t in tabs()), [t["url"] for t in tabs()])
        except TimeoutError:
            stopped_here("typed_actions", "typed_actions-" + shell)
            raise
        finally:
            adb("shell", "am", "force-stop", PACKAGE)
            prefs = profile_json("prefs.json")
            prefs.pop("addressBarPosition", None)
            profile_file("prefs.json", prefs)
            workspaces_back(kept)
            use_shell("")


def phone_completion():
    """Both Mobile shells complete what is typed to an address visited before (docs/ux-guide.md,
    "Completing an address"): drawn after the caret, its search the second row; Backspace
    declines it until the field is emptied; a tap on it takes it; Enter goes there."""
    for shell in ("mwshell", "mkshell"):
        completion_in(shell)


def completion_in(shell):
    host = BASE.split("/")[0]
    d = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160

    def said():
        """The address the field shows: native says it whole; web's field holds what was typed,
        and the whole is told to a screen reader."""
        told = find("shell", text=lambda t: (t or "").startswith("Completes to "))
        if told is not None:
            return told.get("text")[len("Completes to "):]
        field = find("shell", kind=FIELD)
        return field.get("text") if field is not None else None

    shows = lambda text: until(lambda: said() == text, 10) is True

    def rows():
        view = screen_parts().get("shell")
        name = lambda n: n.get("content-desc") or n.get("text") or ""
        nodes = [n for n in (view.iter("node") if view is not None else ()) if name(n).startswith("Edit ")]
        nodes.sort(key=lambda n: box(n)[1], reverse=True)  # The first is nearest the bar at the foot.
        return [re.sub(r"^http://|/$", "", name(n)[len("Edit "):]) for n in nodes]

    clear_data()
    use_shell(shell)
    prefs = profile_json("prefs.json")
    prefs["addressBarPosition"] = "bottom"
    profile_file("prefs.json", prefs)
    try:
        launch()
        long = "/typed?q=" + "a-long-address-" * 6
        for page in ("/a", long, "/b"):
            go(BASE + page)
            asked(page)
        for scheme in ("light", "dark"):
            adb("shell", "cmd", "uimode", "night", "yes" if scheme == "dark" else "no")
            launch()
            type_in_bar("loc")
            check(shell + ", " + scheme + ": the start of a visited address completes to its host", shows(host), said())
            shot("71-completion-" + shell + "-" + scheme)
        check(shell + ": the page it completes to is the first row, the search the second", until(lambda: rows()[:2] == [host, "loc"], 5) is True, rows())
        key(67)
        check(shell + ": Backspace takes the last letter and the completion", shows("lo"), said())
        type_address("c")
        time.sleep(3)
        check(shell + ": the same letter again completes nothing, and the search is first", said() == "loc" and rows()[:1] == ["loc"], (said(), rows()))
        shot("71-completion-" + shell + "-declined")
        tap(middle(see("shell", label="Clear")))
        type_address("loc")
        check(shell + ": the field emptied, it completes again", shows(host), said())
        left, top, right, bottom = box(see("shell", kind=FIELD))
        tap((left + int(78 * d), (top + bottom) // 2))
        time.sleep(1)
        type_address("/b")
        check(shell + ": a tap on the completion takes it, and typing goes on after it", shows(host + "/b"), said())
        served.clear()
        key(66)
        check(shell + ": and Enter goes there", asked("/b"), str(served))
        launch()
        type_in_bar(host + "/t")
        check(shell + ": a long address completes whole", shows(host + long), said())
        shot("71-completion-" + shell + "-long")
        served.clear()
        key(66)
        check(shell + ": Enter opens the address it completes to", asked(long), str(served))
    except TimeoutError:
        stopped_here("phone_completion", "phone_completion-" + shell)
        raise
    finally:
        adb("shell", "cmd", "uimode", "night", "no")
        adb("shell", "am", "force-stop", PACKAGE)
        prefs = profile_json("prefs.json")
        prefs.pop("addressBarPosition", None)
        profile_file("prefs.json", prefs)
        use_shell("")


def suggestions_repaint():
    """Dark mode turned off or on while native Mobile's suggestions, or the Tabs page's rows,
    show: they are drawn again in the new colours. They kept the old ink on the new background.
    A menu open meanwhile is drawn again too: it stayed light over a dark window."""
    d = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160

    def tones(at):
        """The lightness, 0 to 255, of a row's background, its commonest, and of its ink, the
        furthest from it, over the first 130dp of its words."""
        raw = adb_run(["exec-out", "screencap"], timeout=60, capture_output=True).stdout
        width = int.from_bytes(raw[0:4], "little")
        seen = {}
        for y in range(int(at - 20 * d), int(at + 20 * d)):
            for x in range(int(56 * d), int(186 * d)):
                i = 16 + (y * width + x) * 4
                v = (raw[i] * 299 + raw[i + 1] * 587 + raw[i + 2] * 114) // 1000
                seen[v] = seen.get(v, 0) + 1
        ground = max(seen, key=seen.get)
        return ground, max(seen, key=lambda v: abs(v - ground))

    def reads(at, dark):
        """The row in this scheme's colours: strong ink on a background dark or light."""
        def now():
            ground, ink = tones(at)
            return (ground < 90 and ink > 180) if dark else (ground > 200 and ink < 90)
        return until(now, 8) is True

    night = lambda on: adb("shell", "cmd", "uimode", "night", "yes" if on else "no")
    clear_data()
    use_shell("mkshell")
    try:
        launch()
        go(BASE + "/a")
        asked("/a")
        for place in ("the suggestions", "the Tabs page's rows", "the open menu"):
            night(True)
            launch()
            if place == "the suggestions":
                type_in_bar("page")
                row = see("shell", label=lambda l: (l or "").startswith("page, "))
            elif place == "the open menu":
                press("Menu")
                row = see("shell", label="Settings")
                time.sleep(1)  # the sheet has slid up
                row = see("shell", label="Settings")
            else:
                press("Tabs")
                tap(middle(until(tabs_page_field)))
                type_text("zebra")
                row = see("shell", label=lambda l: (l or "").startswith("zebra, "))
            at = middle(row)[1]
            check(place + " in dark: light ink on dark", reads(at, True), tones(at))
            for dark in (False, True):
                night(dark)
                time.sleep(2)
                check("%s, dark mode turned %s over them: the new colours" % (place, "on" if dark else "off"), reads(at, dark), tones(at))
                shot("72-repaint-%s-%s" % ("tabs" if "Tabs" in place else "menu" if "menu" in place else "bar", "dark" if dark else "light"))
    except TimeoutError:
        stopped_here("suggestions_repaint")
        raise
    finally:
        night(False)
        adb("shell", "am", "force-stop", PACKAGE)
        use_shell("")


def download_bar_swipe():
    """The download bar's swipe, in both Mobile shells (ui/swipeAway.js, natively SwipeAway.kt;
    docs/ux-guide.md, "Swipes and drags"): pressed, it stays past its 2 seconds; dragged down
    short of half its height it follows the finger and comes back, still there; dragged
    sideways past a third of its width it is armed, and let go there it slides off and goes;
    dragged down past half its height, the same. A swipe puts the bar away, never the
    download. A bar just come takes no press in its first half second. The bar is said for 2 seconds, so each press comes at the place
    it shows in, unseen; one missed gets a new download, five times at most."""
    files = lambda: adb("shell", "ls", "-1", "/sdcard/Download/").splitlines()
    d = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160
    wide = screen_size()[0]

    def bar():
        """The bar, by its name, or by its words, which have the file's name: Android may leave
        a web group's name out. One reading of the screen, as each takes a second or two. The
        address, which can show the file's name too, has /slow/ before it."""
        view = screen_parts().get("shell")
        nodes = list(view.iter("node")) if view is not None else []
        said = lambda n: "%s %s" % (n.get("text") or "", n.get("content-desc") or "")
        bar.saw = [said(n).strip() for n in nodes if said(n).strip()]
        bar.cancel = next((middle(n) for n in nodes if said(n).strip() == "Cancel"), None)
        named = next((n for n in nodes if n.get("content-desc") == "Download"), None)
        return named if named is not None else next((n for n in nodes if "pb-swipe-" in said(n) and "/slow/" not in said(n)), None)

    def top_edge(x, y):
        """The bar's top line on the screen, in the column x: the first row to differ sharply
        from the one over it, from 60dp over y, the middle of its place; the web bar's shadow
        comes in too softly to count. From a picture, as Android's reading of a web node's
        place stays at the first of two moves for as long as the finger rests (emu-37,
        2026-12-22: 10dp said, 20dp drawn)."""
        raw = adb_run(["exec-out", "screencap"], timeout=60, capture_output=True).stdout
        width = int.from_bytes(raw[0:4], "little")
        colour = lambda row: raw[16 + (row * width + x) * 4:16 + (row * width + x) * 4 + 3]
        return next((row for row in range(int(y - 60 * d), int(y + 30 * d))
                     if max(abs(a - b) for a, b in zip(colour(row), colour(row - 1))) >= 8), None)

    ev = lambda kind, x, y: adb("shell", "input", "motionevent", kind, str(int(x)), str(int(y)))

    def caught(shell, tag):
        """A slow download's bar, pressed while it is said: where the finger is, and its box.
        Pressed where it comes, its middle 56dp over Menu's (half the toolbar's 48dp, 8dp, half
        its own 48dp), without looking first: a reading of the screen takes as long as it lasts."""
        menu_at = middle(see("shell", label="Menu"))
        x, y = wide // 3, int(menu_at[1] - 56 * d)
        for attempt, after in enumerate((0.5, 0.9, 1.3, 0.3, 0.7)):
            caught.name = "pb-swipe-%s-%s-%d.bin" % (shell, tag, attempt)
            go(BASE + "/slow/" + caught.name)
            asked("/slow/" + caught.name, 10)
            time.sleep(after)
            ev("DOWN", x, y)
            # Past its 2 seconds: one still there is held, not on its way out. The first, with the
            # notifications offer (Android 13 on), has 8; the second always 2.
            time.sleep(2.5)
            node = bar()
            if node is not None:
                return (x, y), box(node)
            ev("UP", x, y)
            print("note  %s: no bar held for %s, pressed %.1f s after it was asked for; the shell said %s" % (shell, caught.name, after, bar.saw), flush=True)
        return None, None

    for shell in ("mwshell", "mkshell"):
        clear_data()
        use_shell(shell)
        try:
            launch()
            go(BASE + "/a")
            at, was = caught(shell, "short")
            check(shell + ": a slow download's bar shows, and is there under a press", was is not None)
            if was is None:
                continue
            x, y = at
            rest = top_edge(x, y)
            ev("MOVE", x, y + 10 * d)
            ev("MOVE", x, y + 20 * d)
            time.sleep(0.4)
            shot("70-download-bar-followed-" + shell)
            edge = top_edge(x, y)
            check(shell + ": dragged 20dp down, it follows the finger", rest is not None and edge is not None and abs((edge - rest) / d - 20) < 3,
                  "its top line from %s to %s, 20dp being %d px" % (rest, edge, 20 * d))
            ev("UP", x, y + 20 * d)
            time.sleep(0.5)
            # Let go, its 2 seconds run again, less than a reading of the screen takes: a
            # picture says it is back, and the next drag's press comes at once and holds it.
            back = top_edge(x, y)
            ev("DOWN", x, y)
            check(shell + ": let go short of half its height, it comes back, still there", rest is not None and back is not None and abs(back - rest) < 3 * d,
                  "its top line at %s, %s before the drag" % (back, rest))
            # Sideways past a third of its width, held for the picture, then let go.
            far = wide / 3 + 40 * d
            for i in range(1, 7):
                ev("MOVE", x + far * i / 6, y + 2 * d)
            time.sleep(0.4)
            shot("70-download-bar-armed-" + shell)
            node = bar()
            check(shell + ": dragged sideways past a third of its width, it follows along", node is not None and box(node)[0] - was[0] > far * 0.7,
                  node.get("bounds") if node is not None else "gone")
            ev("UP", x + far, y + 2 * d)
            # Gone only counts for one that was there.
            check(shell + ": let go there, it slides off and goes", node is not None and until(lambda: bar() is None, 3) is not None)
            # The bar, not the download: Downloads lists it, still running.
            # Its item says how many are running, "Downloads · 1".
            menu(lambda l: (l or "").startswith("Downloads"))
            named = lambda t: (t or "").startswith(caught.name)
            row = until(lambda: first(lambda: find("page", text=named), lambda: find("page", label=named)), 10)
            check(shell + ": and the download goes on, in Downloads", row is not None, caught.name)
            press("Close Downloads")
            # Down past half its height: a new download's bar.
            at, was = caught(shell, "down")
            check(shell + ": a second one's, with no offer, is held past its 2 seconds by a press", was is not None)
            if was is None:
                continue
            x, y = at
            cancel = bar.cancel
            far = (was[3] - was[1]) / 2 + 30 * d
            for i in range(1, 7):
                ev("MOVE", x, y + far * i / 6)
            time.sleep(0.3)
            ev("UP", x, y + far)
            check(shell + ": dragged down past half its height and let go, it slides off and goes", until(lambda: bar() is None, 3) is not None)
            shot("70-download-bar-gone-" + shell)
            if cancel is None:
                check(shell + ": a running download's bar has Cancel", False, bar.saw)
                continue
            # Its first half second (sdk/question.js, Wait.kt): taps where Cancel comes, one
            # straight after another, cancel nothing.
            name = "pb-swipe-%s-early.bin" % shell
            go(BASE + "/slow/" + name)
            asked("/slow/" + name, 10)
            longest, count = quick_taps(cancel, 1.5)
            time.sleep(4)
            check(shell + ": taps where Cancel comes, one straight after another as the bar comes, don't cancel its download",
                  name not in BROKEN and longest < 500 and count > 3, "%d taps, %d ms apart at most" % (count, longest))
            # The bar is up for 2 seconds: a calm tap has to come in what is left of them, so a
            # late one gets a new download, three at most.
            for attempt in range(3):
                name = "pb-swipe-%s-calm-%d.bin" % (shell, attempt)
                go(BASE + "/slow/" + name)
                asked("/slow/" + name, 10)
                quick_taps(cancel, 0.7, then="sleep 0.7; input tap %d %d" % cancel)
                if until(lambda: name in BROKEN or None, 6):
                    break
            check(shell + ": and a calm one after them does", name in BROKEN, "%d downloads" % (attempt + 1))
        except TimeoutError:
            stopped_here("download_bar_swipe", "download-bar-" + shell)
            raise
        finally:
            use_shell("")
            adb("shell", "am", "force-stop", PACKAGE)
            for stale in [f for f in files() if f.startswith("pb-swipe-")]:
                delete_shared(stale)


def drag_card(title, onto):
    """A tab's card held and dragged onto another's in the switcher, by a finger as a person's
    goes: down, still a moment, across. Returns what lifts the finger there."""
    # The native card is labelled with its tab's title; the web shell's rows and cards carry it
    # as text only.
    card = lambda name: until(lambda: first(lambda: find("shell", label=lambda l: (l or "").startswith(name)),
                                            lambda: find("shell", text=lambda t: (t or "").startswith(name))))
    a, b = card(title), card(onto)
    if a is None or b is None:
        raise TimeoutError("never showed in the shell: the cards of %s and %s" % (title, onto))
    a, b = middle(a), middle(b)
    adb("shell", "input", "motionevent", "DOWN", str(a[0]), str(a[1]))
    time.sleep(0.8)
    for i in range(1, 7):
        adb("shell", "input", "motionevent", "MOVE", str(a[0] + (b[0] - a[0]) * i // 6), str(a[1] + (b[1] - a[1]) * i // 6))
    time.sleep(0.4)
    return lambda: adb("shell", "input", "motionevent", "UP", str(b[0]), str(b[1]))


def card_dropped_on_another():
    """In both Mobile shells' switchers, a tab's card held and dragged onto another tab's makes
    a group of the two, by a finger as a person's goes: down, still a moment, across, up. The
    native one's never did on a phone, from the lift's start (88de835e5) to 2026-12-15: its
    cards' targets were cleared just after the cards made them, and no part dragged a card."""
    for shell in ("mwshell", "mkshell"):
        # A new profile, as in back_history: /b went to the /busy tabs_field had left.
        clear_data()
        use_shell(shell)
        try:
            launch()
            go(BASE + "/a")
            see("page", label="to b")
            menu("New Tab")
            go(BASE + "/b")
            press("Tabs")
            lift = drag_card("Page A", "Page B")
            shot("67-card-over-another-" + shell)
            lift()
            check(shell + ": a tab's card held and dropped on another tab's makes a group of the two",
                  until(lambda: find("shell", label=lambda l: (l or "").startswith("Group "))) is not None)
            shot("68-card-grouped-" + shell)
        except TimeoutError:
            stopped_here("card_dropped_on_another", "card-drop-" + shell)
            raise
        finally:
            use_shell("")


def strip_swipe_up():
    """The group strip in both Mobile shells (docs/ux-guide.md, "The phone"): its tiles start
    from the left, and a new tab's goes at the end, so none moves as tabs open; any tile swiped
    up by a finger closes its tab, short of 18dp it comes back. Pictures at two, three and six
    tabs, and one held armed part-way up, for ux."""
    def tiles():
        """The strip's tiles, left to right, as (left, label): what is in the row of its + and
        is a tap target, but its up arrow, +, and the ×."""
        add = named("shell", "New tab in group")
        if add is None:
            return []
        row = middle(add)[1]
        out = []
        for n in screen_parts().get("shell", ET.Element("x")).iter("node"):
            label = n.get("content-desc") or n.get("text") or ""
            if n.get("clickable") != "true" or not label or label.startswith(("Close ", "Group ", "New tab in group")):
                continue
            if abs(middle(n)[1] - row) < 10 and box(n)[2] - box(n)[0] < (box(add)[2] - box(add)[0]) * 1.5:
                out.append((box(n)[0], label))
        return sorted(set(out))
    lefts = lambda: [x for x, _ in tiles()]
    density = lambda: int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160
    for shell in ("mwshell", "mkshell"):
        # A new profile, so the paths typed reach their own pages (back_history).
        clear_data()
        use_shell(shell)
        try:
            launch()
            go(BASE + "/a")
            long_press(middle(see("page", label="to b")))
            tap(middle(see_named("shell", "In group")))
            plus = lambda: named("shell", "New tab in group")
            until(lambda: len(tiles()) == 2 and plus() is not None)
            shot("69-strip-2-" + shell)
            two = lefts()
            check(shell + ": the strip's tiles start from its left, 52dp apart", len(two) == 2 and abs((two[1] - two[0]) / density() - 52) < 2, str(tiles()))
            tap(middle(plus()))
            # A new tab comes with the keyboard up, which the bars step aside for.
            until(keyboard_shown, 5)
            keyboard_away()
            three = until(lambda: lefts() if len(tiles()) == 3 else None, 10)
            check(shell + ": a new tab's tile goes at the end, the others where they were", three is not None and three[:2] == two, "%s then %s" % (two, three))
            shot("69-strip-3-" + shell)
            # Each new tile at the end, none moved, while the tiles fit before +: the active
            # one's ×, which reaches 10dp past its slot, doesn't count (ux), so six on a 411dp
            # phone hold still. Past that the strip scrolls and the tiles stay 52dp apart.
            was = three or []
            moved = []
            for n in (4, 5, 6):
                tap(middle(see_named("shell", "New tab in group")))
                until(keyboard_shown, 5)
                keyboard_away()
                now = until(lambda: lefts() if len(tiles()) == n else None, 10) or []
                fits = len(now) == n and now[-1] + 48 * density() <= box(named("shell", "New tab in group"))[0]
                if fits and now[:len(was)] != was:
                    moved.append("%s then %s" % (was, now))
                was = now
            check(shell + ": each new tab's tile goes at the end, none moved while they fit", not moved, "; ".join(moved))
            if screen_size()[0] / density() >= 400:
                check(shell + ": on a phone 400dp wide or more, opening the sixth tab leaves the first five where they were",
                      len(was) == 6 and three is not None and was[:3] == three and not moved, str(was))
            gaps = [(b - a) / density() for a, b in zip(was[1:], was[2:])]
            check(shell + ": six tabs, 52dp apart, scrolled or not", len(was) == 6 and all(abs(g - 52) < 2 for g in gaps), str(was))
            shot("69-strip-6-" + shell)
            # Back to three: the sixth tile, which is shown, closes as the × closes it.
            for _ in range(3):
                tap(middle(see("shell", label=lambda l: (l or "").startswith("Close "))))
                time.sleep(0.5)
            until(lambda: len(tiles()) == 3, 10)
            before = tiles()
            first = [n for n in screen_parts()["shell"].iter("node") if (n.get("content-desc") or "") == before[0][1]]
            x, y = middle(first[0]) if first else (0, 0)
            d = density()
            # Short of 18dp: it comes back.
            adb("shell", "input", "motionevent", "DOWN", str(x), str(y))
            for i in range(1, 4):
                adb("shell", "input", "motionevent", "MOVE", str(x), str(int(y - 12 * d * i / 3)))
            adb("shell", "input", "motionevent", "UP", str(x), str(int(y - 12 * d)))
            time.sleep(1)
            check(shell + ": a tile swiped up short of 18dp comes back, its tab kept", len(tiles()) == 3, str(tiles()))
            # Past it, held a moment for the picture, then let go.
            adb("shell", "input", "motionevent", "DOWN", str(x), str(y))
            for i in range(1, 7):
                adb("shell", "input", "motionevent", "MOVE", str(x), str(int(y - 40 * d * i / 6)))
            shot("69-strip-armed-" + shell)
            adb("shell", "input", "motionevent", "UP", str(x), str(int(y - 40 * d)))
            after = until(lambda: tiles() if len(tiles()) == 2 else None, 10)
            check(shell + ": swiped up past it, its tab closes, the tiles after it in its place",
                  after is not None and before[0][1] not in [t for _, t in after] and after[0][0] == before[0][0], "%s then %s" % (before, after))
            shot("69-strip-closed-" + shell)
        except TimeoutError:
            stopped_here("strip_swipe_up", "strip-swipe-" + shell)
            raise
        finally:
            use_shell("")


def scroll_scenes_to(name):
    """The scene of that name in the Background panel, its row of scenes dragged along to it. A web
    page's node off the screen has a box of nothing at 0, 0, and one half off a box cut at the edge."""
    wide = int(adb("shell", "wm", "size").split()[-1].split("x")[0])
    shown = lambda s: (lambda node: node if node is not None and 0 < box(node)[0] < box(node)[2] < wide else None)(named("shell", s))
    y = None
    for step in range(12):
        if shown(name) is not None:
            return still(lambda: shown(name))
        if y is None:
            seen = next((n for n in map(shown, ("Ranges", "Peak", "Plain", "Forest", "Dunes", "Aura", "Shapes", "Lake", "Islands", "Backwaters")) if n is not None), None)
            if seen is None:
                break
            y = middle(seen)[1]
        a, b = (wide * 4 // 5, wide // 5) if name != "Plain" else (wide // 5, wide * 4 // 5)
        adb("shell", "input", "swipe", str(a), str(y), str(b), str(y), "400")
        time.sleep(0.6)
    raise TimeoutError("the scenes never came to " + name)


def new_tab_background():
    """The new tab's background (docs/wallpapers.md), in both Mobile shells: its Background row
    opens the panel, a scene pressed fills the page behind it and stays with the panel closed,
    Sky's slider gives it another colour, which its undo takes back, Movement has Peak's clouds
    drift, but not in Battery Saver or with animations removed, and Plain has the page as it was. The sky's colour is read from the screen's own pixels, high on the page."""
    size = adb("shell", "wm", "size").split()[-1].split("x")
    sky = lambda: pixel_at(int(size[0]) // 2, int(size[1]) // 6)
    far = lambda a, b: sum(abs(x - y) for x, y in zip(a[:3], b[:3]))
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        prefs = profile_json("prefs.json")
        prefs.pop("background", None)  # the shell before left Movement on, and it is one for all
        profile_file("prefs.json", prefs)

        def turned(want):
            """Whether Movement is on, or off, as wanted: in the choice kept, and in native on the
            switch too. uiautomator prints a web page's switch as off always."""
            kept = until(lambda: bool((profile_json("prefs.json").get("background") or {}).get("moving")) == want, 5)
            switch = named("shell", "Movement") if shell == "mkshell" else None
            return kept is not None and (shell != "mkshell" or switch is not None and switch.get("checked") == str(want).lower())

        def drawn_switch():
            """The Movement switch's colours. It is 36dp by 20, 16dp from the sheet's edge, its dot 12dp
            and 3dp inside: read at the middle of the track, where the dot stands off and on, past
            the dot at the far end, near the top, on the edge itself, and on the sheet beside it."""
            dp = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160
            y = middle(named("shell", "Movement"))[1]
            at = {"track": 34, "left": 43, "right": 25.5, "end": 17.5, "edge": 16.4, "sheet": 64}
            seen = dict(zip(at, pixels_at([int(size[0]) - round(v * dp) for v in at.values()], y)))
            return dict(seen, top=pixel_at(int(size[0]) - round(34 * dp), y - round(8 * dp)))

        try:
            launch()
            go(BASE + "/a")  # one site for the card, whose row has gaps after it
            until(lambda: visited(BASE + "/a"))
            new_tab()
            tap(middle(still(lambda: named("shell", "Background"))))
            still(lambda: named("shell", "Ranges"))
            if named("shell", "Sky") is not None:  # a scene left by a run that stopped
                tap(middle(named("shell", "Plain")))
                until(lambda: named("shell", "Sky") is None)
            plain = sky()
            tap(middle(named("shell", "Ranges")))
            shown = until(lambda: far(sky(), plain) > 12, 10)
            check(shell + ": a scene pressed in the Background panel fills the new tab behind it", shown is not None, "%s, %s before" % (sky(), plain))
            # A web page's slider has its words where uiautomator doesn't print them, so by its kind.
            slider = still(lambda: first(lambda: named("shell", "Sky colour"), lambda: find("shell", kind="android.widget.SeekBar")))
            check(shell + ": the panel has a slider for the picked part's colour, and undo beside it", slider is not None and named("shell", "Reset Sky") is not None)
            time.sleep(1)  # the full picture, after the press's own
            own = sky()
            shot("77-background-panel-" + shell)
            l, t, r, b = box(slider)
            tap((l + (r - l) * 9 // 10, (t + b) // 2))
            check(shell + ": the slider gives the sky another colour", until(lambda: far(sky(), own) > 12, 10) is not None, "%s, %s before" % (sky(), own))
            tap(middle(still(lambda: named("shell", "Reset Sky"))))
            check(shell + ": undo gives it the scene's own back", until(lambda: far(sky(), own) <= 6, 10) is not None, "%s, %s at first" % (sky(), own))
            key(4)
            check(shell + ": the back key closes the panel, and the scene stays", until(lambda: named("shell", "Ranges") is None) is not None and far(sky(), plain) > 12)
            shot("77-background-" + shell)
            site, way = until(lambda: named("shell", "Frequently visited")), until(lambda: named("shell", "Background"))
            check(shell + ": on the card a site visited, and Background right under it", site is not None and way is not None and 0 < middle(way)[1] - middle(site)[1] < int(size[1]) // 4,
                  "%s, %s" % (site is not None and box(site), way is not None and box(way)))
            # Sky alone changes slowly down the page: the ranges have edges, unless only a corner
            # of the picture shows.
            raw = adb_run(["exec-out", "screencap"], timeout=60, capture_output=True).stdout
            wide = int.from_bytes(raw[0:4], "little")
            row = lambda y: raw[16 + (y * wide + wide // 4) * 4:][:3]
            edge = max(far(row(y), row(y + 6)) for y in range(int(size[1]) * 3 // 10, int(size[1]) * 3 // 4))
            check(shell + ": the whole scene shows, its ranges and not only its sky", edge > 40, "the sharpest edge is %d" % edge)
            tap(middle(still(lambda: named("shell", "Background"))))
            still(lambda: named("shell", "Ranges"))
            check(shell + ": a scene where nothing moves has no Movement", named("shell", "Movement") is None)
            tap(middle(scroll_scenes_to("Peak")))  # its clouds are high, clear of the panel and the card
            switch = still(lambda: named("shell", "Movement"))
            check(shell + ": Peak has a Movement switch", switch is not None)
            if switch is None:
                raise TimeoutError("no Movement switch, so what follows would say nothing")
            check(shell + ": it is off at first", turned(False))
            drawn = drawn_switch()
            check(shell + ": off, it is an outline with its dot at the start", min(far(drawn[k], drawn["sheet"]) for k in ("edge", "left")) > 100 and max(far(drawn[k], drawn["sheet"]) for k in ("track", "right", "end")) < 20, str(drawn))
            # Along a line of sky and clouds 60dp over the panel's Close: the panel's top differs
            # from phone to phone, and under it nothing ever changes.
            line = middle(named("shell", "Close"))[1] - 60 * int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) // 160
            low = lambda: pixels_at(range(0, int(size[0]), int(size[0]) // 96), line)
            off = low()
            check(shell + ": what is read lies on the picture, clear of the panel", len(set(off)) >= 8, "%d colours at %d of %s" % (len(set(off)), line, size[1]))
            time.sleep(3)
            check(shell + ": off, the clouds stay still", low() == off)
            tap(middle(switch))
            check(shell + ": on, they drift", until(lambda: sum(far(p, q) > 6 for p, q in zip(low(), off)) >= 2, 10) is not None)
            shot("77-background-moving-" + shell)
            check(shell + ": and the switch is on", turned(True))
            on = drawn_switch()
            check(shell + ": its track is filled, plain to see on the sheet", far(on["track"], on["sheet"]) > 150, str(on))
            check(shell + ": on, its dot lies inside the track, at the end", far(on["right"], on["track"]) > 150 and max(far(on[k], on["track"]) for k in ("left", "end", "top")) < 20, str(on))
            tap(middle(still(lambda: named("shell", "Movement"))))
            # The limit is the one a cloud's move is told by. Android 14's web Mobile drew some points
            # again a step or so a colour away, 4 in all at most; a cloud moves eight points or more by over 6.
            check(shell + ": off again, the picture is as it was", turned(False) and until(lambda: all(far(p, q) <= 6 for p, q in zip(low(), off)), 10) is not None,
                  "off by %s along it" % [far(p, q) for p, q in zip(low(), off)])
            # On again, a new tab plays it; not in Battery Saver, nor with animations removed.
            tap(middle(still(lambda: named("shell", "Movement"))))
            check(shell + ": on once more", turned(True))
            key(4)
            until(lambda: named("shell", "Movement") is None)

            def moves():
                """Whether a new tab's picture changes over 4 seconds, once it has come. They drift for 12
                seconds, and asking what is on the screen can take 9 of them in web Mobile, so
                it waits by the clock."""
                menu("New Tab")
                began = time.time()
                keyboard_away()
                time.sleep(4)
                took[:] = [time.time() - began]
                first = low()
                time.sleep(4)
                moved[:] = [far(p, q) for p, q in zip(low(), first)]
                return sum(n > 6 for n in moved) >= 2

            moved, took = [], [0]
            check(shell + ": a new tab has them drift", moves(), "changed by %s along it, first read %.1f s after the new tab was pressed" % (moved, took[0]))
            scale = adb("shell", "settings", "get", "global", "animator_duration_scale").strip()
            try:
                adb("shell", "dumpsys", "battery", "unplug")
                adb("shell", "cmd", "power", "set-mode", "1")
                saving = until(lambda: adb("shell", "settings", "get", "global", "low_power").strip() == "1", 5)
                check(shell + ": in Battery Saver they stay still", saving is not None and not moves(), "Battery Saver on: %s; first read at %.1f s" % (saving is not None, took[0]))
                adb("shell", "cmd", "power", "set-mode", "0")
                adb("shell", "dumpsys", "battery", "reset")
                adb("shell", "settings", "put", "global", "animator_duration_scale", "0")
                time.sleep(1)
                check(shell + ": with animations removed they stay still", not moves(), "first read at %.1f s" % took[0])
            finally:
                adb("shell", "cmd", "power", "set-mode", "0")
                adb("shell", "dumpsys", "battery", "reset")
                if scale in ("", "null"):  # deleted alone, Android goes on with the 0
                    adb("shell", "settings", "put", "global", "animator_duration_scale", "1")
                    time.sleep(1)
                    adb("shell", "settings", "delete", "global", "animator_duration_scale")
                else:
                    adb("shell", "settings", "put", "global", "animator_duration_scale", scale)
            tap(middle(still(lambda: named("shell", "Background"))))
            scroll_scenes_to("Plain")
            tap(middle(still(lambda: named("shell", "Plain"))))
            check(shell + ": Plain has the page as it was", until(lambda: far(sky(), plain) <= 3, 10) is not None, "%s, %s before" % (sky(), plain))
            key(4)
            until(lambda: named("shell", "Plain") is None)
        except TimeoutError:
            stopped_here("new_tab_background", "background-" + shell)
            raise
        finally:
            use_shell("")


def navigation_buttons():
    """With Android's three buttons, they are light on the dark theme's bar and dark on the
    light one's, in both Mobile shells, and again after the theme changes as the app runs, and
    after a page in full screen."""
    adb("shell", "settings", "put", "secure", "immersive_mode_confirmations", "confirmed")
    nav = lambda to: adb("shell", "cmd", "overlay", "enable-exclusive", "--category", "com.android.internal.systemui.navbar." + to)
    was = adb("shell", "settings", "get", "secure", "navigation_mode").strip()
    size = [int(v) for v in adb("shell", "wm", "size").split()[-1].split("x")]
    dp = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160
    night = lambda on: adb("shell", "cmd", "uimode", "night", "yes" if on else "no")
    # Home is a filled circle in the middle of a bar 48 dp high.
    button = lambda: pixel_at(size[0] // 2, size[1] - int(24 * dp))
    strip = lambda: pixel_at(int(3 * dp), size[1] - int(3 * dp))
    apart = lambda: sum(button()[:3]) - sum(strip()[:3])
    try:
        nav("threebutton")
        time.sleep(4)
        for shell in ("mwshell", "mkshell"):
            use_shell(shell)
            night(False)
            launch()
            go(BASE + "/a")
            still(lambda: find("page", text="to b"))
            for dark, when in ((False, "in light"), (True, "turned dark"), (False, "light again")):
                night(dark)
                ok = until(lambda: apart() > 450 if dark else apart() < -300, 10) is not None
                check("%s: Android's buttons stand out, %s" % (shell, when), ok, "%s on %s" % (button(), strip()))
                shot("80-buttons-%s-%s" % (shell, when.replace(" ", "-")))
            go(BASE + "/full")
            for dark in (False, True):
                night(dark)
                served.clear()
                tap(middle(see("page", text="full")))
                into = asked("/full-on") and until(lambda: find("shell", label="Menu") is None, 10) is not None
                time.sleep(1)
                key(4)
                out = asked("/full-off") and until(lambda: find("shell", label="Menu") is not None, 10) is not None
                ok = until(lambda: apart() > 450 if dark else apart() < -300, 10) is not None
                when = "after a page in full screen, " + ("dark" if dark else "light")
                check("%s: and %s" % (shell, when), into and out and ok, "in %s, out %s, %s on %s" % (into, out, button(), strip()))
                shot("80-buttons-%s-full-%s" % (shell, "dark" if dark else "light"))
    finally:
        night(False)
        nav("threebutton" if was == "0" else "gestural")
        use_shell("")


def scene_behind_the_bars():
    """The Background panel's Show behind the bars too (docs/wallpapers.md), in both Mobile shells:
    on, the toolbar has the scene, on a new tab and over a page; with the panel open the bars stay
    in view, the least tint shows more of it, and one undo puts Blur and Tint back; and with
    Plain the toolbar is its own colour again."""
    size = [int(v) for v in adb("shell", "wm", "size").split()[-1].split("x")]
    dp = int(re.findall(r"\d+", adb("shell", "wm", "density"))[-1]) / 160
    far = lambda a, b: sum(abs(x - y) for x, y in zip(a[:3], b[:3]))
    kept = lambda: profile_json("prefs.json").get("background") or {}
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        prefs = profile_json("prefs.json")
        prefs["background"] = {"scene": "dunes", "looks": {}, "held": False, "hour": 10, "phase": 0.5, "moving": False, "behind": False, "blur": 0.5, "tint": 0.5}
        profile_file("prefs.json", prefs)
        try:
            launch()
            new_tab()
            still(lambda: named("shell", "Background"))
            # The panel's shadow is on it, and the panel itself would be white: 21 from it in light.
            # Between the screen's edge and the address's pill, in the middle of the toolbar.
            level = middle(still(lambda: first(lambda: named("shell", "Menu"), lambda: named("shell", "More"))))[1]
            bar = lambda: pixel_at(int(3 * dp), level)
            plain = bar()
            tap(middle(named("shell", "Background")))
            still(lambda: named("shell", "Dunes"))
            check(shell + ": with the panel open the toolbar stays in view", far(bar(), plain) <= 14, "%s, %s before" % (bar(), plain))
            row = lambda name: named("shell", name)
            for _ in range(4):  # the panel's last rows are under its foot
                if row("Show behind the bars too") is not None and middle(row("Show behind the bars too"))[1] < level - 60 * dp:
                    break
                adb("shell", "input", "swipe", str(size[0] // 2), str(int(level - 80 * dp)), str(size[0] // 2), str(int(level - 330 * dp)), "400")
                time.sleep(0.6)
            tap(middle(still(lambda: row("Show behind the bars too"))))
            check(shell + ": on, the toolbar has the scene, and it is kept", until(lambda: far(bar(), plain) > 30 and kept().get("behind") is True, 10) is not None, "%s, %s before" % (bar(), plain))
            for _ in range(3):
                if row("Tint") is not None and middle(row("Tint"))[1] < level - 40 * dp:
                    break
                adb("shell", "input", "swipe", str(size[0] // 2), str(int(level - 80 * dp)), str(size[0] // 2), str(int(level - 330 * dp)), "400")
                time.sleep(0.6)
            time.sleep(1)
            start = bar()
            shot("79-behind-panel-" + shell)
            # The empty part of a slider, and the undo with nothing to undo, against the sheet beside
            # them: 71 and 200 in web Mobile, light; native's were 19 and 71, drawn faded twice.
            sheet, track = pixels_at([int(8 * dp), int(size[0] * 0.65)], middle(row("Tint"))[1])
            x, y = middle(row("Reset Blur and Tint"))
            undo = max(far(c, sheet) for dy in range(-8, 9, 2) for c in pixels_at(range(x - int(9 * dp), x + int(9 * dp)), y + int(dy * dp)))
            check(shell + ": a slider's empty part and the resting undo can be seen", far(track, sheet) > 45 and undo > 130, "%s and %s from the sheet" % (far(track, sheet), undo))
            # Android's own bar, under the toolbar, goes on from it: read at the screen's last rows,
            # clear of the home line. It has the mean of the toolbar's last row, which varies.
            under = lambda: pixel_at(int(3 * dp), size[1] - int(3 * dp))
            check(shell + ": Android's bar at the foot goes on from the toolbar", until(lambda: far(under(), bar()) < 40 and far(under(), plain) > 30, 5) is not None, "%s, %s on the toolbar, %s plain" % (under(), bar(), plain))
            least = int(118 * dp)  # the sliders' left ends
            tap((least, middle(row("Tint"))[1]))
            check(shell + ": less tint shows more of it, and is kept", until(lambda: kept().get("tint", 1) < 0.1 and far(bar(), plain) > far(start, plain) + 6, 10) is not None, "%s, %s at the start; tint %s" % (bar(), start, kept().get("tint")))
            tap((least, middle(row("Blur"))[1]))
            check(shell + ": and no blur is kept", until(lambda: kept().get("blur", 1) < 0.1, 10) is not None, str(kept().get("blur")))
            time.sleep(1)
            shot("79-behind-least-" + shell)
            tap(middle(still(lambda: row("Reset Blur and Tint"))))
            check(shell + ": one undo puts both back", until(lambda: kept().get("blur") == 0.5 and kept().get("tint") == 0.5 and far(bar(), start) <= 6, 10) is not None, "%s, %s at the start" % (bar(), start))
            key(4)
            until(lambda: named("shell", "Dunes") is None)
            shot("79-behind-new-tab-" + shell)
            go(BASE + "/a")
            still(lambda: find("page", text="to b"))
            check(shell + ": over a page the toolbar has it too", until(lambda: far(bar(), start) <= 8, 10) is not None, "%s, %s on the new tab" % (bar(), start))
            shot("79-behind-page-" + shell)
            press("Menu")
            see_named("shell", "New Tab")
            check(shell + ": with a sheet over the toolbar Android's bar has its own colour", until(lambda: far(under(), (255, 255, 255)) < 6, 5) is not None, str(under()))
            key(4)
            check(shell + ": and it goes on from the toolbar again", until(lambda: far(under(), bar()) < 40 and far(under(), plain) > 30, 10) is not None, "%s, %s on the toolbar" % (under(), bar()))
            # On a short screen the panel scrolls, and its Close stays.
            try:
                adb("shell", "wm", "size", "%dx%d" % (size[0], size[0] * 14 // 9))
                time.sleep(3)
                launch()
                new_tab()
                tap(middle(still(lambda: named("shell", "Background"))))
                still(lambda: named("shell", "Dunes"))
                inside = lambda name: (lambda n: n is not None and 0 < box(n)[1] < box(n)[3])(named("shell", name))
                for _ in range(5):
                    adb("shell", "input", "swipe", str(size[0] // 2), str(size[0] * 11 // 10), str(size[0] // 2), str(size[0] * 6 // 10), "400")
                    time.sleep(0.6)
                shot("79-behind-short-" + shell)
                check(shell + ": on a short screen the panel scrolls to Tint, with Close in reach", inside("Tint") and inside("Close"), "Tint %s, Close %s" % (inside("Tint"), inside("Close")))
            finally:
                adb("shell", "wm", "size", "reset")
                time.sleep(3)
            launch()
            new_tab()
            tap(middle(still(lambda: named("shell", "Background"))))
            still(lambda: named("shell", "Dunes"))
            tap(middle(scroll_scenes_to("Plain")))
            check(shell + ": Plain gives the toolbar its own colour back", until(lambda: far(bar(), plain) <= 14, 10) is not None, "%s, %s before" % (bar(), plain))
            key(4)
            until(lambda: named("shell", "Plain") is None)
        except TimeoutError:
            stopped_here("scene_behind_the_bars", "behind-" + shell)
            raise
        finally:
            use_shell("")


def back_history():
    """A hold on Back in the menu lists the tab's history in both Mobile shells, the pages
    back nearest first, from the engine's own list; a row goes there in one step, as Back
    pressed twice would."""
    for shell in ("mwshell", "mkshell"):
        # A new profile: the address field completes a typed path to the page of history
        # visited most that starts so, and /b went to a_page_spins's /busy (gate-hx).
        clear_data()
        use_shell(shell)
        try:
            launch()
            for page in ("/a", "/b", "/c"):
                served.clear()
                go(BASE + page)
                asked(page)
            starts = lambda prefix: lambda v: (v or "").startswith(prefix)
            row = lambda prefix: first(lambda: find("shell", label=starts(prefix)), lambda: find("shell", text=starts(prefix)))
            press("Menu")
            long_press(middle(see("shell", label="Back")))
            listed = until(lambda: row("Page B") is not None and row("Page A") is not None and row("Show full history") is not None)
            order = until(lambda: (lambda b, a: b is not None and a is not None and box(b)[1] < box(a)[1])(row("Page B"), row("Page A")))
            check(shell + ": a held Back lists the pages back, nearest first, then Show full history", listed is not None and order is not None,
                  "the shell says %s" % shown_words("shell")[:300])
            shot("65-back-history-" + shell)
            served.clear()
            tap(middle(row("Page A")))
            check(shell + ": a row goes there in one step", asked("/a") and not any(x.startswith("/b") for x in served), str(served))
        except TimeoutError:
            stopped_here("back_history", "back-history-" + shell)
            raise
        finally:
            use_shell("")


def keyboard_shown():
    """Whether the soft keyboard is up, as the input method service says."""
    return "mInputShown=true" in adb("shell", "dumpsys", "input_method")


# How far it scrolls, in CSS pixels, and how long it takes over a new size, in ms:
# /ends?<px>-<ms>-<run>. It says each size it gets, and its first.
PAGES["/ends"] = ("<!doctype html><title>Ends</title><meta name=viewport content='width=device-width'>"
                  "<body style='margin:0'><div id=p style='background:linear-gradient(#fff,#8bd)'>ends</div><script>"
                  "const [px,ms,run]=location.search.slice(1).split('-'),say=()=>fetch('/ends-at?'+run+'-'+innerHeight);"
                  "p.style.height=innerHeight+ +px+'px';say();"
                  "onresize=()=>{for(const t=performance.now();performance.now()-t<ms;);say()}</script>")


def bar_at_a_pages_end():
    """A flick that reaches a page's end hides the bar once, in both Mobile shells, and a drag
    back down brings it back once (docs/shells.md, "The resize's echo"). The bar's room makes the
    page taller, which moves a page at its end back up: taken for the person's, that brought the
    bar back, and native's went and came without end. The page counts its sizes itself, as
    Android can't read a screen that keeps moving. One page scrolls less than the bar's height, so
    with the bar gone it doesn't scroll at all, and one is slow to draw a new size."""
    for shell in ("mkshell", "mwshell"):
        use_shell(shell)
        try:
            fresh = True
            for run, (px, ms, kind) in enumerate(((20, 0, "one that scrolls less than the bar's height"), (400, 0, "a short one"), (400, 500, "a slow one")), 1):
                if fresh:
                    launch()
                served.clear()
                path = "/ends?%d-%d-%s%d" % (px, ms, shell, run)
                go(BASE + path)
                sizes = lambda: [int(s.rsplit("-", 1)[1]) for s in list(served) if s.startswith("/ends-at?%s%d-" % (shell, run))]
                if until(sizes, 15) is None:
                    raise TimeoutError("the page %s never said its size" % path)
                left, top, right, bottom = box(see("page"))
                x, high = (left + right) // 2, bottom - top
                time.sleep(1)
                shown = sizes()[-1]
                n = len(sizes())
                adb("shell", "input", "swipe", str(x), str(top + high * 3 // 4), str(x), str(top + high // 4), "100")
                time.sleep(3)
                went = sizes()[n:]
                once = len(went) == 1 and went[0] > shown
                check("%s: a flick to the end of %s hides the bar once" % (shell, kind), once, "%d, then %s" % (shown, went))
                n = len(sizes())
                adb("shell", "input", "swipe", str(x), str(top + high // 3), str(x), str(top + high * 3 // 4), "500")
                time.sleep(2)
                came = sizes()[n:]
                back = came == [shown]
                check("%s: and a drag back down brings it back once" % shell, back, "%d, then %s" % (shown, came))
                fresh = not (once and back)
        except TimeoutError:
            stopped_here("bar_at_a_pages_end", "bar_at_a_pages_end-" + shell)
            raise
        finally:
            use_shell("")


def keyboard_bars():
    """While the soft keyboard is up the bars under the page step aside, in both Mobile shells
    (docs/design-system.md, On a phone): a tap in a page's field brings it up, the toolbar goes
    and the page takes its room; the keyboard going brings the toolbar back and the page gives
    the room back; and the address field in edit keeps the toolbar with the keyboard up."""
    for shell in ("mwshell", "mkshell"):
        use_shell(shell)
        try:
            launch()
            go(BASE + "/input")
            asked("/input")
            # The keyboard the address had, if it is still up: with it down, the back key
            # would go back in the tab, or leave the app.
            if until(lambda: not keyboard_shown(), 3) is None:
                key(4)
                until(lambda: not keyboard_shown(), 5)
            bottom = box(see("page"))[3]
            check(shell + ": with the keyboard down, the toolbar is under the page", named("shell", "Menu") is not None)
            tap(middle(see("page", kind=FIELD)))
            up = until(lambda: keyboard_shown() and named("shell", "Menu") is None, 10)
            check(shell + ": a tap in a page's field brings the keyboard up, and the toolbar steps aside", up is not None,
                  "keyboard %s, Menu %s" % (keyboard_shown(), named("shell", "Menu") is not None))
            time.sleep(1)
            shot("50-keyboard-bars-" + shell)
            page_bottom = box(see("page"))[3]
            view = screen_parts().get("shell")
            under = [n.get("content-desc") or n.get("text") or n.get("class") for n in (view.iter("node") if view is not None else ())
                     if n.get("clickable") == "true" and box(n)[1] >= page_bottom - 1]
            check(shell + ": nothing of the shell's lies between the page and the keyboard", not under, ", ".join(under))
            key(4)  # The keyboard goes.
            check(shell + ": the keyboard going brings the toolbar back, and the page gives the room back",
                  until(lambda: not keyboard_shown() and named("shell", "Menu") is not None and box(see("page"))[3] == bottom, 10) is not None,
                  "page ends at %d, %d before" % (box(see("page"))[3], bottom))
            tap(middle(see("shell", kind=FIELD)))
            see("shell", kind=FIELD, focused="true")
            check(shell + ": the address field in edit keeps the toolbar with the keyboard up",
                  until(lambda: keyboard_shown(), 10) is not None and find("shell", kind=FIELD, focused="true") is not None)
        except TimeoutError:
            stopped_here("keyboard_bars", "keyboard_bars-" + shell)
            raise
        finally:
            use_shell("")


# Whether the app was running when a part stopped, kept by the part itself: see keep_evidence.
STOPPED = {}


def stopped_here(part, label=None):
    """Keeps a stopped part's evidence while the app is as the step left it. Called from the
    part's own except, before its finally puts the shell back, clears the data, stops the
    app or revokes a permission, which Android stops the app for: kept after that, by the
    run, it always said "the app is gone"."""
    STOPPED[part] = keep_evidence("stopped-" + (label or part), part)


def keep_evidence(name, logname=None):
    """A shot as name, and every log buffer, as running- or gone-<logname>.logcat.txt: the app
    has died with nothing in the crash buffer, and has started without drawing its shell, each
    now and then. Says whether the app is running."""
    shot(name)
    running = alive()
    with open("%s/%s-%s.logcat.txt" % (OUT, "running" if running else "gone", logname or name), "w") as f:
        f.write(adb("logcat", "-b", "all", "-d"))
    return running


def open_welcome():
    """A new profile's welcome, past Get started at Pick your style. False when it never got
    there, which it says as a check."""
    clear_data()
    until(lambda: PACKAGE + "_zygote" not in adb("shell", "ps", "-A", "-o", "NAME"))
    adb("shell", "am", "start", "-W", "-n", PACKAGE + "/" + ACTIVITY)
    see("page", timeout=60, text="Get started")
    # On Android 10 the welcome can show in the page before it takes a tap, and the first
    # tap is lost: tap again while Get started is still there.
    def started():
        if find("page", text="Pick your style") is not None:
            return True
        button = find("page", text="Get started")
        if button is not None:
            tap(middle(button))
            time.sleep(2)
    opened = until(started, 30) is not None
    if not opened:
        # Kept as a stopped part keeps them: it failed once on emu-29 in a release's drive,
        # just after welcome_extras passed the same check, and left nothing to look at.
        keep_evidence("welcome-not-opened")
    check("Get started opens Pick your style", opened)
    return opened


def system_sparks_on():
    """Whether each system spark is on, in Go, by its id: sparks.json's system, {} before
    one was switched."""
    try:
        kept = json.loads(adb("shell", "cat", "/data/data/%s/%s/sparks/sparks.json" % (PACKAGE, PROFILE)))
    except ValueError:
        return {}
    return (kept.get("system") or {}) if isinstance(kept, dict) else {}


def built_in_sparks():
    """In Settings' Sparks, under the person's sparks: the system sparks, the app's own, in
    their group, Built in, each off; a switch there turns the Video downloader on in Go, and
    off again."""
    left, top, right, bottom = box(see("settings"))
    across, high = (left + right) // 2, bottom - top
    for _ in range(4):
        if find("settings", text="Built in") is not None and find("settings", text="Page cleanup") is not None:
            break
        adb("shell", "input", "swipe", str(across), str(top + high * 3 // 4), str(across), str(top + high // 4), "300")
        time.sleep(1)
    shown = all(find("settings", text=n) is not None for n in ("Built in", "Video downloader", "Screen time limit", "Page cleanup"))
    check("Settings' Sparks lists the system sparks under the person's, headed Built in, each off",
          shown and not any(system_sparks_on().values()), system_sparks_on())
    shot("41a-sparks-built-in")

    def switch_of(name):
        """The switch on the row of the spark of that name: the one level with its name."""
        row = find("settings", text=name)
        if row is None:
            return None
        _, t, _, b = box(row)
        return find("settings", kind="android.widget.Switch",
                    bounds=lambda v: v is not None and box_of(v)[1] <= b and box_of(v)[3] >= t)
    switch = switch_of("Video downloader")
    if switch is None:
        check("the Video downloader's row has its switch", False)
        return
    tap(middle(switch))
    check("its switch turns the Video downloader on, in Go",
          until(lambda: system_sparks_on().get("video-downloader") is True, 5) is not None, system_sparks_on())
    tap(middle(switch_of("Video downloader")))
    check("and off again", until(lambda: system_sparks_on().get("video-downloader") is False, 5) is not None, system_sparks_on())


def welcome_extras():
    """A new profile's welcome on a phone: after Pick your style, Extras for any page offers
    the system sparks, each off, by name and line; a switch turns one on in Go."""
    if not open_welcome():
        return
    tap(middle(see("page", text="Continue")))
    see("page", text="Extras for any page")
    names = ["Video downloader", "Screen time limit", "Page cleanup"]
    # Android reads a page's switch as a Switch, but not as checkable: whether it is on is
    # Go's, in sparks.json, by each system spark's id.
    switches = lambda: [n for n in screen_parts()["page"].iter("node") if n.get("class") == "android.widget.Switch"]
    ons = lambda: [system_sparks_on().get(i, False) for i in ("video-downloader", "screen-time-limit", "page-cleanup")]
    shown = all(find("page", text=n) is not None for n in names)
    check("after Pick your style, Extras for any page offers the three system sparks, each off",
          shown and len(switches()) == 3 and ons() == [False, False, False], ons())
    shot("45-welcome-extras")
    tap(middle(switches()[1]))
    check("its switch turns Screen time limit on, in Go", until(lambda: ons() == [False, True, False], 5) is not None, ons())
    shot("46-welcome-extras-on")
    tap(middle(see("page", text="Skip setup")))


def refuse_android_question(shown, timeout=15):
    """Waits until shown() or Android's own permission question, and refuses the question
    when it is the one up: Deny on Android 10, Don't allow from 11. An older Android asks for
    the camera at any file input, as the app declares it (docs/media-permissions.md)."""
    until(lambda: shown() or "GrantPermissions" in in_front_now(), timeout)
    if "GrantPermissions" in in_front_now():
        no = first(lambda: system_button("Deny", 5), lambda: system_button("Don't allow", 5))
        if no is not None:
            tap(middle(no))


def system_button(text, timeout=10):
    """A button of Android's own on screen, outside our pages, by its words, as a sheet or a
    question the system shows has, any case, ’ read as '; None when none shows in time."""
    def look():
        out = screen_xml()
        if "</hierarchy>" not in out:
            return None
        root = ET.fromstring(out[:out.rindex("</hierarchy>") + len("</hierarchy>")])
        said = lambda n: (n.get("text") or "").replace("\u2019", "'").lower()
        return next((n for n in root.iter("node") if said(n) == text.lower()), None)
    # In place, not on its way in: Android 17 dropped a tap that quick on its log question.
    return still(look, timeout)


def browser_role_holders():
    """The packages Android holds as the default browser, one per line. Android 10's cmd role
    has no get-role-holders and answers "Unknown command", which holds no package, so a check
    that the app isn't the default passed there unasked: its dumpsys role lists them instead."""
    out = adb("shell", "cmd", "role", "get-role-holders", "android.app.role.BROWSER").strip()
    if "Unknown command" not in out:
        return out
    dump = adb("shell", "dumpsys", "role")
    found = re.search(r"name=android\.app\.role\.BROWSER\s*\n\s*holders=([^\n]*)", dump)
    return "\n".join(found.group(1).strip().split(",")) if found else ""


def welcome_last_step():
    """The welcome's last step on a phone asks Android through Go's core/system, not the engine
    (docs/layers.md): Make default browser (makeDefault) shows Android's sheet, and Allow
    (askNotifications) its question about notifications. Cancelled or refused, each row stays as it was,
    Go having heard no; asked once Android has said yes, Go hears yes at once and the row says
    so."""
    # does: makeDefault
    # does: askNotifications
    before = browser_role_holders()
    adb("shell", "cmd", "role", "remove-role-holder", "android.app.role.BROWSER", PACKAGE)
    try:
        if not open_welcome():
            return
        # Extras for any page, the system sparks, then Protection, then the
        # last step.
        for _ in range(4):
            if find("page", text="You're set") is not None:
                break
            tap(middle(see("page", text="Continue")))
            time.sleep(1)
        see("page", text="You're set")
        shot("47-welcome-last-step")

        tap(middle(see("page", text="Make default browser")))
        sheet = until(lambda: "RequestRole" in in_front_now(), 10)
        check("Make default browser shows Android's sheet", sheet, in_front_now())
        tap(middle(system_button("Cancel")))
        check("cancelled, the row still offers it, Go having heard no",
              until(lambda: in_front() and find("page", text="Make default browser") is not None, 10)
              and PACKAGE not in browser_role_holders(), browser_role_holders())
        adb("shell", "cmd", "role", "add-role-holder", "android.app.role.BROWSER", PACKAGE)
        tap(middle(see("page", text="Make default browser")))
        check("the app already the default, it says so at once",
              until(lambda: find("page", text="This is your default browser"), 10) is not None)

        if int(adb("shell", "getprop", "ro.build.version.sdk").strip()) < 33:
            check("before Android 13 notifications are on, with nothing to ask",
                  find("page", text="On") is not None)
            return
        tap(middle(see("page", text="Allow")))
        # Android's question can come up late under load: on emu-37 beside two other drives it
        # wasn't in front after 10 s, yet picture 48 showed it answered (2026-12-05, 1 in 5 runs).
        asked_ = until(lambda: "GrantPermissions" in in_front_now(), 30)
        check("Allow shows Android's question about notifications", asked_, in_front_now())
        tap(middle(system_button("Don't allow")))
        check("refused, the row still offers it, Go having heard no",
              until(lambda: in_front() and find("page", text="Allow") is not None, 10) is not None)
        adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
        tap(middle(see("page", text="Allow")))
        check("allowed already, it says On at once", until(lambda: find("page", text="On"), 10) is not None)
        shot("48-welcome-last-step-answered")
    finally:
        adb("shell", "cmd", "role", "remove-role-holder", "android.app.role.BROWSER", PACKAGE)
        for holder in before.split():
            adb("shell", "cmd", "role", "add-role-holder", "android.app.role.BROWSER", holder)


# The kinds of web server and what each should show: tools/server_kinds.py.
from server_kinds import SERVER_KINDS  # noqa: E402

def shown_words(part):
    """Every text and label in a part of the screen, joined."""
    view = screen_parts().get(part)
    return " | ".join(n.get("text") or n.get("content-desc") for n in (view.iter("node") if view is not None else ()) if n.get("text") or n.get("content-desc"))


# A load from a public test host that failed before any certificate came: its network's, not
# the app's. Such a check says SKIP with why, never FAIL (roles/release.md), as drive_first_app's.
NETWORK_FAILED = ("ERR_CONNECTION_RESET", "ERR_CONNECTION_CLOSED", "ERR_CONNECTION_TIMED_OUT", "ERR_TIMED_OUT",
                  "ERR_NAME_NOT_RESOLVED", "ERR_CONNECTION_REFUSED", "ERR_ADDRESS_UNREACHABLE",
                  "ERR_INTERNET_DISCONNECTED", "ERR_NETWORK_CHANGED")


def web_server_kinds():
    """Each kind of web server in SERVER_KINDS shows as a person should see it: its page, or
    our error page with the right title, never an unexplained failure. A public page can be
    down or reset a connection now and then, so a miss is tried twice more, 20 s apart, before
    it fails, and the check names the site."""
    for link, want, words in SERVER_KINDS:
        said = ""
        for attempt in (1, 2, 3):
            if attempt > 1:
                time.sleep(20)
            launch()
            view_link(link)
            def outcome():
                page, shell = shown_words("page"), shown_words("shell")
                # A page with a "Sign in" link reads as the shell (PARTS), so its words are
                # looked for in both; the address pill shows only the host.
                if want == "page" and words.lower() in (page + " | " + shell).lower():
                    return "page"
                # An error page is judged by its own title, not by Failed alone, which shows
                # a moment before the title does (drive_first_app's, 0.3.10's run).
                if want == "error" and words.lower() in shell.lower():
                    return "error"
                if want == "page" and ("Failed" in shell.split(" | ") or "'s certificate " in shell):
                    return "error"
                return None
            got = until(outcome, 45)
            said = "the page: %s / the shell: %s" % (shown_words("page")[:200], shown_words("shell")[:240])
            ok = got == want and (want == "page" or words.lower() in shown_words("shell").lower())
            if ok:
                break
        shot("kinds-" + re.sub(r"[^a-z0-9]+", "-", link.split("//", 1)[1].lower()).strip("-"))
        failed = [code for code in NETWORK_FAILED if code in shown_words("shell")]
        if not ok and failed:
            print("SKIP %s shows %s -> its load failed before any certificate came, three times: %s"
                  % (link, "its page" if want == "page" else "our error page: " + words, failed[0]), flush=True)
            continue
        check("%s shows %s" % (link, "its page" if want == "page" else "our error page: " + words), ok,
              "" if ok else "after three tries; " + said)


CHANNELS = "https://github.com/debkosh/project-b/releases/download/channels/releases.json"


def version_installed():
    """The versionName Android has for the app, or ''."""
    said = re.search(r"versionName=(\S+)", adb("shell", "dumpsys", "package", PACKAGE))
    return said.group(1) if said else ""


def update_ready(part, channel=None):
    """PB_UPDATE_FROM installed, an older signed APK whose updater is the one tested, followed
    in About to channel ("dev" or "stable"; its own when None) until the channel's newest
    (CHANNELS) is downloaded and About says it is ready. Returns (before, target), or None
    after checking what failed, or with nothing checked when PB_UPDATE_FROM isn't set."""
    old = os.environ.get("PB_UPDATE_FROM", "")
    if not old:
        print("note: %s needs PB_UPDATE_FROM, an older signed APK of a published channel; skipped" % part, flush=True)
        return None
    if "Success" not in install_apk(old):
        check("the older build installs to update from", False, old)
        return None
    adb("shell", "pm", "clear", PACKAGE)
    before = version_installed()
    channel = channel or ("dev" if "-dev." in before else "stable")
    out = subprocess.run(["curl", "-sSL", "--max-time", "30", CHANNELS], capture_output=True, text=True).stdout
    target = (json.loads(out or "{}").get("channels") or {}).get(channel, "")
    if not target or target == before:
        check("the %s channel has a newer build than %s to update to" % (channel, before), False, "the manifest names %r" % target)
        return None
    # Android asks once whether this app may install apps; a person allows it in Settings.
    adb("shell", "appops", "set", PACKAGE, "REQUEST_INSTALL_PACKAGES", "allow")
    adb("shell", "pm", "grant", PACKAGE, "android.permission.POST_NOTIFICATIONS")
    adb("logcat", "-b", "crash", "-c")
    launch()
    # Settings' About shows the update's state and its Install update button. A new
    # profile follows Stable whatever build it runs, so About's Updates from picks Dev.
    menu("Settings")
    see("settings", text=SETTINGS_LIST, timeout=30)
    w, h = screen_size()
    for _ in range(8):
        if find("settings", text=starts("About Project B")) is not None:
            break
        adb("shell", "input", "swipe", str(w // 2), str(h * 7 // 10), str(w // 2), str(h * 3 // 10), "300")
        time.sleep(1)
    settings_section("About Project B", "Updates from")
    if channel == "dev":
        tap(middle(see("settings", text="Dev")))
    # The app checks every minute (core/update) and downloads what it finds.
    ready = until(lambda: find("settings", text=target + " is ready"), 300)
    shot(part + "-ready")
    check("%s finds %s on %s and has it ready" % (before, target, channel), ready is not None,
          "About says: %s" % ", ".join(n.get("text") for n in screen_parts()["settings"].iter("node") if n.get("text"))[:300] if ready is None and "settings" in screen_parts() else "")
    return (before, target) if ready is not None else None


def update_on_the_phone():
    """An update on a phone, end to end, as tools/vm/check.py's update is on a Mac: the app
    PB_UPDATE_FROM names, an older published build of the same channel, signed with the same
    key, installed; it finds the channel's newest in the real manifest (docs/release-channels.md)
    and downloads it; the menu sheet's Install update opens Android's package installer in
    front, with the app not crashed; the installer's own button installs it; and the new
    version starts. A post-check of what is published: the updater tested is PB_UPDATE_FROM's,
    as an update runs the installed app's code, so give it the build just before the newest.
    Skipped without PB_UPDATE_FROM. Ends with PB_APK installed again, as it found it."""
    try:
        found = update_ready("update")
        if found is None:
            return
        before, target = found
        tap(middle(see("settings", text="Install update")))
        installer = lambda: re.search(r"(com\.(google\.)?android\.packageinstaller)", in_front_now())
        shown = until(installer, 30)
        shot("update-installer")
        crashed = PACKAGE in adb("logcat", "-b", "crash", "-d")
        check("Install update opens Android's package installer in front, and the app doesn't crash", shown and not crashed,
              "in front: %s%s" % (in_front_now().strip(), "; the app crashed" if crashed else ""))
        if not shown:
            return
        # It stages the APK first, then asks; its button is Update, or Install on Android 10.
        # Only the installer's own: our app's bar under it has an Install too.
        button = until(lambda: system_node(package=lambda p: p.endswith("packageinstaller"), text=lambda t: t in ("Update", "Install")), 60)
        shot("update-asks")
        check("the package installer asks to update the app", button is not None)
        if button is None:
            return
        tap(middle(button))
        installed = until(lambda: version_installed() == target, 120)
        check("the installer puts %s in place of %s" % (target, before), installed, "installed: %s" % version_installed())
        if installed:
            launch()
            check("the updated app starts and shows its shell", find("shell", label="Menu") is not None)
            shot("updated")
    except TimeoutError:
        stopped_here("update_on_the_phone")
        raise
    finally:
        install_apk(APK)
        clear_data()


def pinch():
    """Two fingers set down near the middle of the screen's upper half and moved apart, as a
    person pinches a page bigger: monkey's PinchZoom, `input` having one finger only."""
    w, h = screen_size()
    x, y = w // 2, h * 3 // 10
    script = os.path.join(OUT, "pinch.txt")
    with open(script, "w") as f:
        f.write("type= user\ncount= 1\nspeed= 1.0\nstart data >>\nPinchZoom(%d,%d,%d,%d,%d,%d,%d,%d,12)\n"
                % (x - 60, y - 60, x - 300, y - 300, x + 60, y + 60, x + 300, y + 300))
    adb("push", script, "/data/local/tmp/pinch.txt")
    adb("shell", "monkey", "-f", "/data/local/tmp/pinch.txt", "1")


def settings_keeps_its_size():
    """Settings keeps its size when a second field of a Dialog takes focus with the keyboard up,
    and still pinches (docs/ux-guide.md, "The phone"; docs/fragility.md, "Settings zoomed by
    itself on a phone"). That is the case in which Android asks a page to zoom in around a
    field, read from Chromium's code: a field asks for the keyboard while it is up already.
    The zoom itself was never made to happen here, on the app before the fix either, so this
    shows only that the case leaves Settings as it was, not that the zoom can't come. A pinch
    makes Settings bigger, as it does a web page: our pages pinch until the app follows
    Android's font size."""
    # A profile with no sync set up, whatever part ran before: after sync_on_the_phone sync is
    # on, and Settings has no Set up… to press.
    clear_data()
    launch()
    go(BASE + "/pinch")
    see("page", text="Pinch me")
    scales = lambda: [float(s.split("=", 1)[1]) for s in served if s.startswith("/said?scale=")]
    pinch()
    check("a pinch makes a web page in a tab bigger", until(lambda: any(v > 1.2 for v in scales()), 10) is not None, scales())
    # Settings at Sync, by its link, whose Dialog is put away: Set up… then opens the set-up
    # at a press, as a person does, its first field with the keyboard.
    view_link("project-b://sync?address=https://sync.example.test/sync/abc")
    until(lambda: settings_text("https://sync.example.test/sync/abc"), 30)
    tap(middle(see("settings", text="Cancel")))
    tap(middle(see("settings", text="Set up…")))
    fields = lambda: until(lambda: [n for n in screen_parts().get("settings", ET.Element("none")).iter("node") if n.get("class") == FIELD] or None, 20) or []
    check("Set up… opens the set-up with the keyboard", len(fields()) >= 2 and until(keyboard_shown, 10) is not None, len(fields()))
    # A button's width and height say the page's scale: the Dialog moves with the keyboard,
    # and its button stays as big as it was.
    def size():
        left, top, right, bottom = box(see("settings", text="Connect"))
        return right - left, bottom - top
    still(lambda: find("settings", text="Connect"))
    own = size()
    # As big as it was, to a few pixels: Android rounds a box as the Dialog moves, and the
    # zoom this looks for is of a third or more.
    same = lambda: all(abs(now - was) <= 4 for now, was in zip(size(), own))
    tap(middle(fields()[1]))
    time.sleep(4)
    check("Settings keeps its size when the Dialog's second field takes focus with the keyboard up",
          keyboard_shown() and same(), "%s, was %s; the keyboard is %s" % (size(), own, "up" if keyboard_shown() else "away"))
    shot("settings-second-field")
    key(4)
    until(lambda: not keyboard_shown(), 10)
    still(lambda: find("settings", text="Connect"))
    pinch()
    bigger = lambda: find("settings", text="Connect") is None or not same()
    check("and a pinch still makes Settings bigger", until(bigger, 10) is not None,
          "%s, was %s" % (size() if find("settings", text="Connect") is not None else "out of sight", own))
    shot("settings-pinched")


def update_notification():
    """The update's notification on a phone (docs/update-notifications.md): PB_UPDATE_FROM,
    following Dev, has the newest ready; its notification says so as About does, and its
    Install, tapped in the shade with the app in the background, opens Android's package
    installer in front. An app can't start an activity from the background since Android 10,
    which is how amarit's Install did nothing (0.3.9), and a notification's updates past a few
    a second are dropped, which kept 0.3.9's on Downloading. Its updater is PB_UPDATE_FROM's,
    as update_on_the_phone's is: before a release, the candidate built with a VERSION older
    than Dev's newest; after one, the published build before Dev's newest. Skipped without
    PB_UPDATE_FROM. Ends with PB_APK installed again, as it found it."""
    try:
        found = update_ready("notification", channel="dev")
        if found is None:
            return
        before, target = found

        def ours():
            dump = adb("shell", "dumpsys", "notification", "--noredact")
            recs = [r for r in dump.split("NotificationRecord(")[1:] if "pkg=" + PACKAGE in r]
            return " | ".join(re.findall(r"android\.title=String \(([^)]*)\)", " ".join(recs)))
        said = until(lambda: "is ready" in ours(), 90)
        check("the update's notification says %s is ready, as About does" % target, said is not None, "its title: %s" % ours())
        if said is None:
            return
        adb("logcat", "-c")
        key(3)  # home: the app in the background
        time.sleep(2)
        adb("shell", "cmd", "statusbar", "expand-notifications")
        time.sleep(2)
        # A collapsed notification hides its buttons: its chevron, at the row's right, opens it.
        title = until(lambda: system_node(text=lambda t: "is ready" in t), 10)
        install = lambda: system_node(text=lambda t: t in ("Install", "INSTALL"))
        if title is not None and install() is None:
            _, y1, _, y2 = box_of(title.get("bounds"))
            tap((screen_size()[0] - 110, (y1 + y2) // 2))
            time.sleep(1)
        button = until(install, 15)
        shot("notification-install")
        check("the shade has the update's notification with Install", button is not None)
        if button is None:
            return
        tap(middle(button))
        shown = until(lambda: re.search(r"packageinstaller", in_front_now()), 30)
        shot("notification-installer")
        blocked = [l for l in adb("logcat", "-d").splitlines() if re.search(r"Background activity|Abort background activity|BAL_BLOCK", l)][:3]
        check("Install in the notification, the app in the background, opens Android's package installer", shown is not None,
              "in front: %s%s" % (in_front_now().strip(), "; " + " / ".join(blocked) if blocked else ""))
    except TimeoutError:
        stopped_here("update_notification")
        raise
    finally:
        adb("shell", "cmd", "statusbar", "collapse")
        install_apk(APK)
        clear_data()


def main():
    os.makedirs(OUT, exist_ok=True)
    adb("root")
    # adbd restarts as root a moment after saying so, and drops what is sent meanwhile.
    if not until(lambda: adb("shell", "id", "-u").strip() == "0", 30):
        sys.exit("no rooted device answers as %s: start the emulator with `amarit start project-b-emu`" % ADB[-1])
    adb("reverse", "tcp:%d" % PORT, "tcp:%d" % PORT)
    # Removed however the run ends, an error outside a part's own too: runs that ended so
    # left their reverses on the emulator for the next session to find (2026-11-22).
    atexit.register(lambda: adb("reverse", "--remove", "tcp:%d" % PORT))
    if "Success" not in install_apk(APK):
        sys.exit("can't install %s" % APK)
    clear_data()
    # Go writes a panic to Android's log under the tag Go, and Chromium a FATAL under chromium,
    # never to a file the driver reads, and parts clear the log: the run keeps every such
    # line from its start, read live through a pipe, and fails on one, at a quit too, but
    # those tools/go_panics.py names as asked for or known. So it does with Android's own word
    # on a process of the app's that died of a signal or a Java exception.
    # A run killed mid-part leaves the clock as a_wrong_clock set it: every run starts right.
    right_clock()
    adb("logcat", "-c")
    log_lines = []
    go_reader = subprocess.Popen(ADB + ["logcat", "-T", "1"] + LOGCAT, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True, errors="replace")
    go_thread = threading.Thread(target=lambda: log_lines.extend(line.rstrip("\n") for line in go_reader.stdout), daemon=True)
    go_thread.start()
    atexit.register(go_reader.kill)

    # Each part starts the app again, so one that the app doesn't survive costs only itself.
    every = (browsing, mobile_shell, custom_colour, settings_back, licences, searches_as_typed, talkback_states, talkback_questions, typing_as_a_site_asks, bookmark_star, folder_hold, settings_ahead, native_cold_starts, back_key_chain, page_dialogs, popups, leave, leave_group, leave_behind, message_over_question, page_out_of_reach, closing_stays_in_a_workspace, our_pages_in_workspaces, long_sheets, page_camera, question_wait, question_wait_again, question_under_a_press, question_under_a_hold, question_redrawn, native_site_questions, page_location, page_notifications, groups_in_the_shade, downloads, documents, crash_notice, relaunch_on_the_phone, extensions_on_the_phone, download_notifications, download_outlives_screen, stream_download, file_inputs, folder_upload, page_full_screen, find_in_page, page_paints, history_after_a_restart, links_to_other_apps, links_from_other_apps, home_screen_sites, sync_on_the_phone, passkeys_on_the_phone, passkey_wait, scans_a_code, passwords_on_the_phone, where_go_runs, the_page_renderer_dies, a_page_ended_in_the_background, desktop_site_both_ways, a_failed_load_has_details, http3_off_for_a_site, a_renderer_check_fails, the_shell_renderer_dies,
             the_gpu_process_dies, a_page_spins, web_apis, page_permissions, page_share, page_spelling, links_to_other_sites, the_real_web, secure_dns, long_press_menu, paste_in_a_page, holds, tabs_field, closed_in_the_switcher, rename_a_tab, page_told_the_app_is_left, tab_sound, sound_on_a_group, video_as_its_tab_is_left, video_as_the_app_is_left, suggestions_from_top, typed_actions, phone_completion, own_address_again, suggestions_repaint, card_dropped_on_another, strip_swipe_up, new_tab_background, scene_behind_the_bars, navigation_buttons, back_history, bar_at_a_pages_end, keyboard_bars, page_downloads_ask, download_again, download_bar_swipe, new_tab_and_downloads, stream_expired, welcome_extras, welcome_last_step, web_server_kinds, update_on_the_phone, settings_keeps_its_size, update_notification, blocking, unsafe_in_native, listed_frames, an_untrusted_root, a_certificate_view, a_wrong_clock, local_network_asks, pages_hear_the_network, download_waits_for_its_network, download_outlives_many_losses, download_gives_up_on_a_server, logs_for_a_companion)
    named_only = (pushes,)
    names = [p.__name__ for p in every + named_only]
    unknown = [a for a in sys.argv[1:] if a not in names]
    if unknown:
        sys.exit("no part %s; the parts are: %s" % (", ".join(unknown), ", ".join(names)))
    for part in [p for p in every if not sys.argv[1:]] + [p for p in every + named_only if p.__name__ in sys.argv[1:]]:
        # tools/results.py splits a run's memory, CPU and checks by these lines.
        print("--- part " + part.__name__, flush=True)
        try:
            part()
        except Exception as e:
            # Something the next step needed never came on screen, or the part itself broke (a
            # KeyError ended a whole run before, with no FAIL line naming its part). Each part
            # starts the app again, so the parts after it start clean.
            if not isinstance(e, TimeoutError):
                traceback.print_exc()
            # A part that puts its shell back stops the app on its way out, so its own
            # evidence, kept before that, says whether the app was running.
            running = STOPPED[part.__name__] if part.__name__ in STOPPED else keep_evidence("stopped-" + part.__name__, part.__name__)
            check("%s ran to its end" % part.__name__.replace("_", " "), False, "%s; the app is %s" % (e if isinstance(e, TimeoutError) else "%s: %s" % (type(e).__name__, e), "running" if running else "gone"))
    adb("shell", "am", "force-stop", PACKAGE)
    # Its own port forward goes with it, as a run leaves nothing behind on the emulator.
    adb("reverse", "--remove", "tcp:%d" % PORT)
    time.sleep(2)
    go_reader.terminate()
    go_thread.join(5)
    with open(OUT + "/go.log", "w") as f:
        f.write("\n".join(log_lines) + "\n")
    entries = brief(log_lines)
    found = crashes(text for tag, _, text in entries if tag in ("Go", "chromium"))
    died = phone_crashes(entries, PACKAGE, CRASHED)
    for stack in found + died:
        print(stack, flush=True)
    check("no Go panic or Chromium FATAL in Android's log", not found, "; ".join(p.splitlines()[0] for p in found))
    check("no process of the app's died of a signal or a Java exception", not died, "; ".join(p.splitlines()[0] for p in died))

    failed = [r for r in results if not r[1]]
    print("\n%d checks, %d failed" % (len(results), len(failed)))
    with open(OUT + "/results.json", "w") as f:
        json.dump([(name, ok, str(detail)) for name, ok, detail in results], f, indent=1)
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
