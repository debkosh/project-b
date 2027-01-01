#!/usr/bin/env python3
"""Runs the first app with real Chromium and tests it through real NSEvents.

The driver asks the window's own hitTest:, sets first responder and hands the event to
the view, because [window sendEvent:] delivers nothing without a GUI session. Content's
view checks the same hitTest: before accepting the event. AppKit's own dispatch isn't
exercised, and neither are full screen and the clipboard, which need a person's desktop
session (tools/check_full_screen.py, tools/check_clipboard.py). This needs no display. Run it from the repo root:

    python3 tools/drive_first_app.py
    python3 tools/drive_first_app.py driver     # only the driver itself
    python3 tools/drive_first_app.py settings   # only menus, keys and the settings page
    python3 tools/drive_first_app.py timeline   # only the timeline
    python3 tools/drive_first_app.py cookies    # only cookies kept across a restart
    python3 tools/drive_first_app.py visible    # only the tabs a window shows
    python3 tools/drive_first_app.py splits     # only splits: real pages side by side and above each other
    python3 tools/drive_first_app.py windows    # only several windows
    python3 tools/drive_first_app.py empty      # only the new tab a window opens on, and its last tab
    python3 tools/drive_first_app.py leave      # only closing with unsaved work: a tab's Leave site?, and the one question for a window or a quit
    python3 tools/drive_first_app.py strip      # only more tabs on top than fit: scrolling, clicks and dragging the window
    python3 tools/drive_first_app.py pins       # only pinned tabs closed, in Standard and Curve, and pins in the strip
    python3 tools/drive_first_app.py move       # only moving a tab between windows
    python3 tools/drive_first_app.py bounds     # only a window's frame, set and read
    python3 tools/drive_first_app.py profiles   # only the start choosing a profile from the list
    python3 tools/drive_first_app.py copies     # only two profiles' copies, the Profiles menu and the Dock
    python3 tools/drive_first_app.py picker     # only the picker
    python3 tools/drive_first_app.py workspaces # only workspaces: their storage, New Tab in Workspace, and deleting one
    python3 tools/drive_first_app.py sharing    # only workspaces that share cookies and site storage
    python3 tools/drive_first_app.py arc        # only moving from a made-up Arc: the welcome, its folders of pinned tabs, and its export file
    python3 tools/drive_first_app.py arcfolders # only the second of those
    python3 tools/drive_first_app.py arcexport  # only the last of those
    python3 tools/drive_first_app.py sitedata   # only Settings' Sites and Clear browsing data on the engine's storage
    python3 tools/drive_first_app.py quiterase  # only Clear cookies when the app quits, but the sites kept
    python3 tools/drive_first_app.py shells     # only every shell: starting on it, and switching to it live
    python3 tools/drive_first_app.py proxy      # only a page going through --proxy-server
    python3 tools/drive_first_app.py webapis    # only the web APIs in core/webfeatures/registry.json
    python3 tools/drive_first_app.py sparks     # only sparks: in the page itself, styled and writing HTML on strict sites
    python3 tools/drive_first_app.py passkeys   # only a page's passkey request, with a virtual security key
    python3 tools/drive_first_app.py internal   # only our own pages as tabs: settings, and the navigation rule
    python3 tools/drive_first_app.py links      # only Links to other sites: the ten ways a page leaves
    python3 tools/drive_first_app.py applink    # only a page's project-b://sync link: pressed, by script, in a frame, by a redirect

Results go to build/real/. Each screenshot is what content rendered, drawn shell over
page by the driver. It is not read back from the window.
"""

import base64
import contextlib
import datetime
import errno
import glob
import hashlib
import http.server
import json
import os
import plistlib
import re
import shlex
import shutil
import signal
import socket
import ssl
import subprocess
import sys
import tempfile
import threading
import time
import traceback
import urllib.parse
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
from go_panics import crashes  # noqa: E402
import links_page  # noqa: E402
import mp4_length  # noqa: E402
import net_hosts  # noqa: E402
from server_kinds import SERVER_KINDS  # noqa: E402
import test_certs  # noqa: E402
import timeline  # noqa: E402
import web_features  # noqa: E402
from drive_chromedriver import cdp, ws_open  # noqa: E402

ROOT = os.path.dirname(os.path.dirname(os.path.realpath(__file__)))
BIN = os.environ.get("PB_BIN") or os.path.join(ROOT, "build/pb/project_b")
# More switches for every start, as Linux's headless container needs --no-sandbox
# (tools/linux/headless.sh).
ARGS = shlex.split(os.environ.get("PB_ARGS", ""))
OUT = os.path.join(ROOT, "build/real")
# Beside OUT, not in it: browsing_checks empties OUT, and with it every log before it. One
# folder per driver, by the script run (drive_first_app, drive_extensions, ...): test.sh app
# runs them one after another, and each run empties only its own.
NETLOGS = os.path.join(ROOT, "build/real-netlogs", os.path.splitext(os.path.basename(sys.argv[0]))[0])
# Each run's downloads go to a folder of its own, never the person's Downloads folder: the
# real app saved there, so a drive under amarit read and removed files in ~/Downloads, and
# macOS put "amarit would like to access files in your Downloads folder" over the desktop,
# where it can take a part's key presses (gate-fr, 2026-12-10). App sets it in each profile.
DOWNLOADS = tempfile.mkdtemp(prefix="pb-downloads-")
BAR_Y = 26  # The middle of the top row, where the window buttons centre.
BLOCKED = "blocked.test"
# A blocked host that resolves, to this machine as every *.localhost does, so a request
# the engine failed to refuse would reach the test server.
BLOCKED_LOCAL = "blocked.localhost"
URL_A = "https://example.com/"
# The codecs the app plays, a clip of each in tools/media (tools/media/make.sh), one codec to
# a file, so a failure names it: (its name, the clip, video or audio, the type canPlayType is
# asked about). H.264, AAC and MP3 are there because the build sets proprietary_codecs and
# ffmpeg_branding "Chrome" on every platform (docs/research/linux.md, "Codecs"); the others
# are Chromium's own, always built in.
CODECS = [
    ("H.264", "h264.mp4", "video", 'video/mp4; codecs="avc1.42E01E"'),
    ("VP8", "vp8.webm", "video", 'video/webm; codecs="vp8"'),
    ("VP9", "vp9.webm", "video", 'video/webm; codecs="vp9"'),
    ("AV1", "av1.mp4", "video", 'video/mp4; codecs="av01.0.00M.08"'),
    ("AAC", "aac.m4a", "audio", 'audio/mp4; codecs="mp4a.40.2"'),
    ("MP3", "mp3.mp3", "audio", "audio/mpeg"),
    ("Opus", "opus.webm", "audio", 'audio/webm; codecs="opus"'),
    ("Vorbis", "vorbis.ogg", "audio", 'audio/ogg; codecs="vorbis"'),
    ("FLAC", "flac.flac", "audio", "audio/flac"),
]
CLIP_TYPES = {".mp4": "video/mp4", ".webm": "video/webm", ".m4a": "audio/mp4", ".mp3": "audio/mpeg", ".ogg": "audio/ogg", ".flac": "audio/flac"}
URL_B = "https://www.iana.org/help/example-domains"

failures = 0


# Pages served on this machine for the tests that need a server's answer.
class Pages(http.server.BaseHTTPRequestHandler):
    # Every request's host and path, in order, for the checks that something never came.
    seen = []

    def do_GET(self):
        Pages.seen.append(f"{self.headers.get('Host', '').split(':')[0]}{self.path}")
        if self.path == "/subresources":
            # A page on an allowed host asking a blocked one for an image, a fetch and a
            # frame, and this host for an image, which says when the page has loaded.
            port = self.server.server_port
            blocked = f"http://{BLOCKED_LOCAL}:{port}"
            body = (f'<!doctype html><title>Subresources</title><img src="{blocked}/img-blocked">'
                    f'<iframe src="{blocked}/frame-blocked"></iframe>'
                    f'<script>fetch("{blocked}/fetch-blocked").catch(() => {{}})</script>'
                    f'<img src="/img-allowed" onload="document.title=\'loaded\'" onerror="document.title=\'loaded\'">').encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path.startswith("/login?"):
            # Signs in at the first visit alone: a tab a start restores loads this again, and
            # would sign in by itself. The title is the cookie the visit came with.
            body = f"<!doctype html><title>login {self.headers.get('Cookie') or 'none'}</title>".encode()
            self.send_response(200)
            if Pages.seen.count("127.0.0.1" + self.path) == 1:
                self.send_header("Set-Cookie", "session=yes; Max-Age=31536000; Path=/")
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path == "/guarded":
            self.send_response(401)
            self.send_header("WWW-Authenticate", 'Basic realm="Kitchen"')
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        if self.path.startswith("/media/"):
            # A clip of one codec (tools/media), whole: a 200 with no ranges is enough for
            # Chromium's player to play a file this small.
            name = os.path.basename(urllib.parse.urlparse(self.path).path)
            kind = CLIP_TYPES.get(os.path.splitext(name)[1])
            file = os.path.join(ROOT, "tools", "media", name)
            if not kind or not os.path.isfile(file):
                self.send_error(404)
                return
            with open(file, "rb") as f:
                body = f.read()
            self.send_response(200)
            self.send_header("Content-Type", kind)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path.startswith("/play?"):
            # A page that plays one clip, muted, so no click is needed to start it.
            q = urllib.parse.parse_qs(self.path.split("?", 1)[1])
            tag = "video" if q["kind"][0] == "video" else "audio"
            body = f'<!doctype html><title>ready</title><{tag} id=m muted loop playsinline src="/media/{urllib.parse.quote(q["clip"][0])}"></{tag}>'.encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path.startswith("/video?src="):
            # A page with another site's video, for the Video downloader (video_download_checks).
            src = urllib.parse.unquote(self.path.split("=", 1)[1])
            body = f'<!doctype html><title>Video</title><video controls src="{src}"></video>'.encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path.startswith("/stream?") or self.path.startswith("/length?"):
            # A page whose player loaded a stream it names nowhere, beside a plain link to
            # another's playlist; and a page that plays a saved video back, to say how long it
            # is (stream_checks).
            q = urllib.parse.parse_qs(self.path.split("?", 1)[1])
            if self.path.startswith("/stream?"):
                body = (f'<!doctype html><title>Holiday film</title><video id=v aria-label="Sound and picture"></video>'
                        f'<a id=plain href="{q["linked"][0]}" style="display:block;padding:12px">A playlist</a>'
                        f'<script>fetch("{q["played"][0]}").then((r) => r.text()).then(() => {{ document.body.dataset.played = "yes" }})</script>').encode()
            else:
                body = (f'<!doctype html><title>Length</title><video id=v muted src="{q["src"][0]}"></video>'
                        '<script>v.onloadedmetadata = () => { document.title = "length " + v.duration + " " + v.videoWidth }; v.onerror = () => { document.title = "length failed" }</script>').encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            # A video site that gives its whole address to every request, as a report's did:
            # its download's page is its full address, never cut to the policy's origin.
            if self.path.startswith("/stream?"):
                self.send_header("Referrer-Policy", "unsafe-url")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path in ("/sync-loads", "/sync-worker.js", "/sync-import.js", "/sync-data"):
            # A page that loads synchronously, as WebContainer-style pages do: a synchronous
            # XMLHttpRequest, and a worker's importScripts. Content moves a synchronous load's
            # throttles to another thread first, which killed the page when one of ours said
            # it couldn't move. Cross-origin isolated, as such pages are.
            body = {
                "/sync-loads": b'<!doctype html><title>Sync</title><script>'
                               b'const x=new XMLHttpRequest();x.open("GET","/sync-data",false);x.send();'
                               b'const w=new Worker("/sync-worker.js");'
                               b'w.onmessage=e=>document.title=x.responseText+" "+e.data+" "+crossOriginIsolated</script>',
                "/sync-worker.js": b'importScripts("/sync-import.js");postMessage(imported)',
                "/sync-import.js": b'var imported="imported"',
                "/sync-data": b"xhr",
            }[self.path]
            self.send_response(200)
            self.send_header("Content-Type", "text/javascript" if self.path.endswith(".js") else "text/html" if self.path == "/sync-loads" else "text/plain")
            self.send_header("Cross-Origin-Opener-Policy", "same-origin")
            self.send_header("Cross-Origin-Embedder-Policy", "require-corp")
            self.send_header("Cross-Origin-Resource-Policy", "same-origin")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path == "/to-pin":
            # A page with a title and an icon, for a pin to keep (pin_checks).
            body = (b'<!doctype html><title>Kept page</title><link rel=icon href="data:image/svg+xml,%3Csvg xmlns=%22http://www.w3.org/2000/svg%22 '
                    b'viewBox=%220 0 16 16%22%3E%3Ccircle cx=%228%22 cy=%228%22 r=%228%22 fill=%22%23b3541e%22/%3E%3C/svg%3E"><p>Pin me')
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path.startswith("/outside"):
            # Links to other apps (docs/outside-links.md): an intent: link to an app no Mac has,
            # whose fallback is /outside-landed, a scheme no app here takes, and a page whose own
            # script goes to the intent: link.
            port = self.server.server_port
            intent = ("intent://x#Intent;scheme=pbnoapp;package=dev.projectb.noapp;"
                      f"S.browser_fallback_url=http%3A%2F%2F127.0.0.1%3A{port}%2Foutside-landed;end")
            body = {
                "/outside": "<!doctype html><title>Other apps</title>"
                            f'<a id=intent href="{intent}" style="display:block;padding:12px">Intent</a>'
                            '<a id=noapp href="pbnoapp-test:x" style="display:block;padding:12px">No app</a>',
                "/outside-script": f'<!doctype html><title>Script</title><script>setTimeout(() => {{ location.href = "{intent}"; document.title = "went" }}, 300)</script>',
                "/outside-landed": "<!doctype html><title>Landed</title>landed",
            }.get(self.path, "").encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path.startswith("/applink"):
            # The app's own links on a page (docs/sync.md, The link): the sync link to press, one
            # to a server that counts connections, another project-b: link, a link the server
            # redirects to the sync link, a frame holding it, and a page whose script goes there.
            if self.path == "/applink-redirect":
                self.send_response(302)
                self.send_header("Location", APP_LINK)
                self.end_headers()
                return
            a = lambda id, href, words: f'<a id={id} href="{href}" style="display:block;padding:12px">{words}</a>'
            body = {
                "/applink": "<!doctype html><title>App links</title>" + a("sync", APP_LINK, "Sync") + a("counted", Pages.counted_link, "Sync, counted")
                            + a("other", "project-b://elsewhere?address=https%3A%2F%2Fsync.example.test%2Fsync%2Fabc", "Other") + a("redirect", "/applink-redirect", "Redirected"),
                "/applink-frame": '<!doctype html><title>Frame</title><iframe id=frame src="/applink-inner" style="width:400px;height:200px;border:0"></iframe><p>A frame</p>',
                "/applink-inner": f'<!doctype html><a href="{APP_LINK}" onclick="parent.document.title=\'pressed\'" style="display:block;height:200px">Sync</a>',
                "/applink-script": f'<!doctype html><title>Script</title><script>setTimeout(() => {{ location.href = "{APP_LINK}"; document.title = "went" }}, 300)</script>',
            }.get(self.path, "").encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path.startswith("/tools"):
            # Pages for the developer tools (devtools_checks): two with words of their own, and
            # one for each way a page could try the tools' own address.
            if self.path == "/tools-redirect":
                self.send_response(302)
                self.send_header("Location", TOOLS)
                self.end_headers()
                return
            body = {
                "/tools-one": "<!doctype html><title>One</title><p>Words of one",
                "/tools-inspect": "<!doctype html><title>Inspect</title><p id=above>Above</p><p id=pick>Pick this</p><iframe id=frame src=/tools-inner style='display:block;border:0'></iframe>",
                "/tools-inner": "<!doctype html><title>Inner</title><p id=inner style='margin:0;height:140px'>Inside the frame",
                "/tools-two": "<!doctype html><title>Two</title><p>Words of two",
                "/tools-link": f'<!doctype html><title>Link</title><a id=link href="{TOOLS}" style="display:block;padding:12px">Link</a>'
                               f'<a id=blank href="{TOOLS}" target=_blank style="display:block;padding:12px">In a new tab</a>',
                "/tools-script": f'<!doctype html><title>Script</title><p>Script<script>setTimeout(() => {{ document.title = "went"; location.href = "{TOOLS}" }}, 300)</script>',
                "/tools-frame": f'<!doctype html><title>Frame</title><p>Frame<iframe src="{TOOLS}"></iframe><iframe src="/tools-redirect"></iframe>',
            }.get(self.path, "").encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path == "/leave-redirect":
            # Links to other sites' ninth way: a same-site link the server sends elsewhere.
            self.send_response(302)
            self.send_header("Location", f"{OTHER}/r9")
            self.end_headers()
            return
        if self.path == "/leave":
            body = links_page.page(OTHER).encode()
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path == "/redirect":
            self.send_response(302)
            self.send_header("Location", "chrome://shell/pbshell/")
            self.end_headers()
            return
        if self.path in ("/strict", "/strict.js", "/trusted"):
            # A page whose policy allows only its own styles and scripts, as GitHub's does,
            # which blocks a style a spark adds unless the policy's style rules give way; its
            # script says whether window.open is still the browser's own. And one that wants
            # Trusted Types for its HTML, as YouTube's does.
            body = {
                "/strict": b'<!doctype html><title>Strict</title><p>strict</p><script src="/strict.js"></script>',
                "/strict.js": b'document.title = "open " + (/native code/.test(String(window.open)) ? "native" : "replaced")',
                "/trusted": b'<!doctype html><title>Trusted</title><p>trusted</p>',
            }[self.path]
            self.send_response(200)
            self.send_header("Content-Type", "text/javascript" if self.path.endswith(".js") else "text/html")
            if self.path == "/strict":
                self.send_header("Content-Security-Policy", "default-src 'self'; style-src 'self'")
            if self.path == "/trusted":
                self.send_header("Content-Security-Policy", "require-trusted-types-for 'script'")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if self.path == "/signals":
            # What a site reads to tell Chrome from an embedded browser: the client hints it
            # asks for, kept for browser_signal_checks.
            Pages.signals = {k.lower(): v for k, v in self.headers.items() if k.lower().startswith("sec-ch-ua")}
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Accept-CH", "Sec-CH-UA-Full-Version-List, Sec-CH-UA-Platform-Version")
            self.end_headers()
            self.wfile.write(b"<!doctype html><title>Signals</title>")
            return
        if self.path == "/cookie":
            # Sets a cookie that lasts an hour, and shows in its title the cookies it got.
            body = f"<!doctype html><title>{self.headers.get('Cookie', 'none')}</title>".encode()
            self.send_response(200)
            self.send_header("Set-Cookie", "a=1; Max-Age=3600")
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        body = {
            # Counts the clicks that reach the page, in its title.
            "/clicks": b'<!doctype html><title>0</title><body style="height:100vh;margin:0" onclick="document.title=+document.title+1">',
            # Links to itself: in this tab, in a new tab without its opener, as target=_blank
            # is by default and rel=noopener says outright.
            "/store": b'<!doctype html><title>Store</title><a id=link href=/store>Here</a> <a id=blank target=_blank href=/store>Blank</a> <a id=noopener target=_blank rel=noopener href=/store>No opener</a>',
            # A <usermedia> element, as Google's search page shows for its voice search, on by
            # default since Chromium 158: Blink reads its words from the app's resources, and
            # without them the renderer aborted.
            "/usermedia": b'<!doctype html><title>User media</title><usermedia></usermedia>',
            # Pop-ups: one the page opens on its own as it loads, and one a click opens.
            "/popups": b'<!doctype html><title>Popups</title><button id=tap style="width:200px;height:80px" onclick="window.open(\'/popped-tapped\')">Open</button><script>setTimeout(()=>window.open("/popped-untapped"),300)</script>',
            # The same again, by a path of its own: a page is found by its whole path, query and all.
            "/popups-again": b'<!doctype html><title>Popups</title><script>setTimeout(()=>window.open("/popped-untapped"),300)</script>',
            # A page with unsaved work: its beforeunload asks before it goes, once clicked. Its words
            # are what page_click waits to see painted.
            "/unsaved": b'<!doctype html><title>Leave</title><body style="height:100vh;margin:0" onbeforeunload="event.preventDefault()" onclick="document.title=\'clicked\'">Unsaved work',
            # A copy button, as sites make them: a click writes to the clipboard.
            # A sign-in (docs/password-autofill.md): an email and a password in a form, text
            # beside them to press on, and what the page's own world can see of the form
            # script, which must be nothing.
            "/signin": b'<!doctype html><title>Sign in</title><body style="margin:40px"><h1 id=aside style="margin:0 0 20px">Sign in</h1>'
                       b'<form onsubmit="event.preventDefault()"><input id=email name=email type=email style="display:block;width:300px;height:30px;margin-bottom:20px">'
                       b'<input id=password name=password type=password style="display:block;width:300px;height:30px"></form>'
                       b'<script>window.seen = [typeof __pbFormsSend, typeof __pbFormsTransport, typeof __pbFormsReceive, typeof formScript].join()</script>',
            # The same sign-in, whose form goes through: sent, the tab goes on to a page with
            # no sign-in, as a site's own script does after its request.
            "/signin-go": b'<!doctype html><title>Sign in and go</title><body style="margin:40px"><h1 id=aside style="margin:0 0 20px">Sign in</h1>'
                          b'<form onsubmit="event.preventDefault(); location.href=\'/clicks\'"><input id=email name=email type=email style="display:block;width:300px;height:30px;margin-bottom:20px">'
                          b'<input id=password name=password type=password style="display:block;width:300px;height:30px"><button id=go style="position:absolute;left:400px;top:40px">Sign in</button></form>',
            # A sign-up whose form goes through: an email, a new password and its confirm field,
            # for a generated password to fill (docs/password-autofill.md, recommendation 7).
            "/create-account": b'<!doctype html><title>Create an account</title><body style="margin:40px"><h1 id=aside style="margin:0 0 20px">Create an account</h1>'
                               b'<form onsubmit="event.preventDefault(); location.href=\'/clicks\'"><input id=email name=email type=email autocomplete=username style="display:block;width:300px;height:30px;margin-bottom:20px">'
                               b'<input id=password name=new-password type=password autocomplete=new-password style="display:block;width:300px;height:30px;margin-bottom:20px">'
                               b'<input id=confirm name=confirm-password type=password autocomplete=new-password style="display:block;width:300px;height:30px">'
                               b'<button id=go style="position:absolute;left:400px;top:40px">Create account</button></form>',
            "/copy": b'<!doctype html><title>Copy</title><button id=copy style="width:300px;height:100px" onclick="navigator.clipboard.writeText(\'copied\').then(()=>document.title=\'copied\',e=>document.title=\'refused \'+e.name)">Copy</button>',
            # Passkeys (docs/passkeys.md): make(name, exclude, attachment) saves one for a
            # user, on a key that remembers it, or only on the kind of key attachment names;
            # use() signs in with whichever the person chooses; canKeep() asks whether this
            # device can keep one. The title says how each ended, with the passkey's id or
            # the account's name.
            "/passkey": b"""<!doctype html><title>Passkey</title><script>
const b64 = (b) => btoa(String.fromCharCode(...new Uint8Array(b)));
const bytes = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
const say = (p) => p.then((s) => document.title = s, (e) => document.title = 'refused ' + e.name);
function make(name, exclude, attachment) {
  document.title = 'asking';
  say(navigator.credentials.create({publicKey: {challenge: new Uint8Array(16), rp: {name: 'Passkeys'},
    user: {id: new TextEncoder().encode(name), name: name + '@example.com', displayName: name},
    pubKeyCredParams: [{type: 'public-key', alg: -7}], authenticatorSelection: {residentKey: 'required', authenticatorAttachment: attachment || undefined},
    excludeCredentials: exclude ? [{type: 'public-key', id: bytes(exclude)}] : []}}).then((c) => 'made ' + b64(c.rawId)));
}
function canKeep() {
  say(PublicKeyCredential.isUserVerifyingPlatformAuthenticatorAvailable().then((yes) => 'keeps ' + yes));
}
function use() {
  document.title = 'asking';
  say(navigator.credentials.get({publicKey: {challenge: new Uint8Array(16)}}).then((c) => 'used ' + new TextDecoder().decode(c.response.userHandle)));
}
</script>""",
            # A service worker that sets the app's badge as it starts, as push handlers do.
            "/badge-worker": b'<!doctype html><title>Worker</title><script>navigator.serviceWorker.register("/badge-sw.js")</script>',
            "/badge-sw.js": b'self.oninstall = () => navigator.setAppBadge(1)',
        }.get(self.path, b'<!doctype html><title>Links</title><a href="chrome://shell/pbshell/">The shell</a>')
        self.send_response(200)
        self.send_header("Content-Type", "text/javascript" if self.path.endswith(".js") else "text/html")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


# A sync link as the memd page offers one (docs/sync.md).
APP_LINK = "project-b://sync?address=https%3A%2F%2Fsync.example.test%2Fsync%2Fabc"

# A server that only counts the connections it gets, for a sync link's address: nothing may
# reach it before Connect.
counter = socket.create_server(("127.0.0.1", 0))
counted = []


def count_connections():
    while True:
        c, _ = counter.accept()
        counted.append(1)
        c.close()


threading.Thread(target=count_connections, daemon=True).start()
Pages.counted_link = "project-b://sync?address=" + urllib.parse.quote(f"https://127.0.0.1:{counter.getsockname()[1]}/sync/abc", safe="")

pages = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Pages)
threading.Thread(target=pages.serve_forever, daemon=True).start()
PAGES = f"http://127.0.0.1:{pages.server_port}/"
# Another site on the same server, for Links to other sites: localhost isn't 127.0.0.1's site.
OTHER = f"http://localhost:{pages.server_port}"


def check(name, ok, detail=""):
    global failures
    print(("ok   " if ok else "FAIL ") + name + ("" if ok or detail == "" else " -> " + str(detail)), flush=True)
    if not ok:
        failures += 1


# Linux runs these checks headless in a container (tools/linux/headless.sh): what only the
# Mac's window, menu bar and Dock have, or what needs a display, is skipped there, saying so.
MAC = sys.platform == "darwin"
LINUX = sys.platform.startswith("linux")


# The app's own modifier in a menu item's key, as the Mac's menu writes it: Command there,
# Ctrl on Linux, whose keymap has Ctrl where the Mac's has Command.
CMD = "@" if MAC else "^"


def press_settings(app):
    """The key that opens Settings: Cmd+, on the Mac, Ctrl+, on Linux, which the driver's cmd
    is there."""
    app.cmd("key", "cmd+,")


def press_quit(app):
    """The key that quits: Cmd+Q on the Mac; Ctrl+Shift+Q on Linux, whose Shift guards
    against a quit by accident, as in Chrome."""
    app.cmd("key", "cmd+q" if MAC else "cmd+shift+q")


def check_mac(name, ok, detail=""):
    """A check of the Mac's own window parts (its buttons, title bar, frame, menu bar): Linux
    draws them in the shell, or will in its step 3 (docs/research/linux.md)."""
    if MAC:
        check(name, ok, detail)
    else:
        print("skip " + name + " (the Mac's own)", flush=True)


# The line the app prints once it's ready to be used: docs/logging.md.
READY = re.compile(r" mark +go +app\.ready$")


def with_download_folder(profile):
    """Points the profile's downloads at DOWNLOADS, keeping the rest of its prefs.json: a part
    that writes its own prefs.json between starts gets the folder again at the next start. A
    part that sets a folder of its own keeps it."""
    path = os.path.join(profile, "prefs.json")
    try:
        with open(path) as f:
            prefs = json.load(f)
    except (OSError, ValueError):
        prefs = {}
    if not prefs.get("downloadFolder"):
        prefs["downloadFolder"] = DOWNLOADS
        with open(path, "w") as f:
            json.dump(prefs, f)


class App:
    running = []  # Every app started and not yet closed.
    started = []  # Every app started.

    def __init__(self, profile, extra=(), bin=None, welcome=False, desktop=False):
        """Starts the app on the folder profile, as it is, or with profile None on whatever
        the start chooses from extra. The root is a new one unless extra names one, so the
        app never reads the real list. bin is another binary than BIN to start. With welcome,
        a first start opens the welcome, as a person's does. With desktop, it starts in the
        Mac's desktop session, through deskrig run, for parts that send real keys: started
        from our shells, in the Background session, it can't become the active app, and keys
        went to whichever app was (2026-12-15). pid is the app's own either way."""
        if not any(x.startswith("--root=") for x in extra):
            extra = [f"--root={tempfile.mkdtemp(prefix='pb-root-')}", *extra]
        if profile:
            with_download_folder(profile)
        self.fifo = os.path.join(tempfile.mkdtemp(prefix="pb-driver-"), "fifo")
        os.mkfifo(self.fifo)
        path = os.path.join(OUT, "app.log")
        LOG_FROM.setdefault(path, os.path.getsize(path) if os.path.exists(path) else 0)
        self.log = open(path, "a")
        self.replies = {}
        self.cond = threading.Condition()
        self.next = 0
        self.started = time.time()
        # Content's own net log, streamed, one file per start: tools/net_hosts.py reads them
        # all once the parts end, for any host nobody allowed.
        if not App.started:  # Only this run's: an earlier run's would name its hosts again.
            shutil.rmtree(NETLOGS, ignore_errors=True)
            os.makedirs(NETLOGS)
        netlog = os.path.join(NETLOGS, f"{len(App.started):03d}-{PART}.json")
        pid_file = os.path.join(os.path.dirname(self.fifo), "pid")
        launch = ["deskrig", "run", "--pid-file", pid_file, "--"] if desktop else []
        self.proc = subprocess.Popen(
            [*launch, bin or BIN, *([f"--user-data-dir={profile}"] if profile else []), f"--block={BLOCKED},{BLOCKED_LOCAL}", f"--pb-driver={self.fifo}", "--disable-backgrounding-occluded-windows",
             f"--log-net-log={netlog}", "--net-log-capture-mode=Default",
             # A first start would open the welcome over the window (docs/onboarding.md):
             # these checks start past it, as its Skip setup does.
             *([] if welcome else ["--skip-welcome"]), *ARGS, *extra],
            # The driver's answers come on stdout and the timeline on stderr, each through
            # its own pipe: through one, a write over 512 bytes isn't whole, and a timeline
            # line landed inside a getTabs answer under load (docs/fragility.md).
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, errors="replace", bufsize=1,
        )
        self.pid = self.proc.pid
        if desktop:
            deadline = time.time() + 20
            while not os.path.exists(pid_file) and self.proc.poll() is None and time.time() < deadline:
                time.sleep(0.05)
            with open(pid_file) as f:
                self.pid = int(f.read())
        App.running.append(self)
        App.started.append(self)
        self.open_streams = 2
        self.log_lock = threading.Lock()
        threading.Thread(target=self._read, args=(self.proc.stdout,), daemon=True).start()
        threading.Thread(target=self._read, args=(self.proc.stderr,), daemon=True).start()
        self.wait_reply("start", 60)
        self.writer = self._open_fifo()
        # The app prints app.ready once the shell shows Go's state: tests start there, once
        # the shell has also reached the screen. Blink drops a page's input until its first
        # paint, which headless Linux, drawing in software, can reach after app.ready.
        self.wait_reply("app.ready", 60)
        self.wait_painted()

    def wait_painted(self, timeout=10):
        """Waits for the timeline's shell.on_screen, the shell's first frame on screen."""
        deadline = time.time() + timeout
        while time.time() < deadline:
            reply = self.cmd("timeline", 0)
            try:
                entries = json.loads(reply)["result"]["entries"]
            except (ValueError, KeyError, TypeError):
                return  # No timeline to wait on, as the profile picker's copy has.
            if "shell.on_screen" in timeline.marks(entries):
                return
            time.sleep(0.05)

    def _open_fifo(self, timeout=20):
        """The driver's FIFO, for writing. A plain open waits forever for the app to open it
        too, so a driver that never does (2026-11-20: a bad path) would hang the run: this
        gives up after timeout."""
        deadline = time.time() + timeout
        while True:
            try:
                fd = os.open(self.fifo, os.O_WRONLY | os.O_NONBLOCK)
                break
            except OSError as e:
                if e.errno != errno.ENXIO or time.time() > deadline or self.proc.poll() is not None:
                    raise RuntimeError(f"the app's driver never opened {self.fifo}: {e}")
                time.sleep(0.05)
        os.set_blocking(fd, True)
        return os.fdopen(fd, "w", buffering=1)

    def _read(self, stream):
        for line in stream:
            with self.log_lock:
                self.log.write(line)
                self.log.flush()
            m = re.match(r"PBDRIVER (\S+) (.*)$", line.rstrip("\n"))
            if m:
                with self.cond:
                    self.replies[m.group(1)] = m.group(2)
                    self.cond.notify_all()
            elif READY.search(line):
                with self.cond:
                    self.replies["app.ready"] = ""
                    self.cond.notify_all()
        # The app has gone once both pipes have closed, so its last lines are in the log.
        with self.cond:
            self.open_streams -= 1
            if self.open_streams == 0:
                self.replies["exit"] = "exit"
                self.cond.notify_all()

    def wait_reply(self, key, timeout=20):
        deadline = time.time() + timeout
        with self.cond:
            while key not in self.replies:
                if "exit" in self.replies and key != "exit":
                    raise RuntimeError(f"app exited waiting for {key}")
                left = deadline - time.time()
                if left <= 0:
                    raise TimeoutError(key)
                self.cond.wait(left)
            return self.replies.pop(key)

    def send(self, *parts):
        """Sends a command without waiting for its reply, and returns the key wait_reply
        takes for it."""
        self.next += 1
        key = str(self.next)
        self.writer.write(" ".join([key, *map(str, parts)]) + "\n")
        self.writer.flush()
        return key

    def cmd(self, *parts, timeout=20):
        return self.wait_reply(self.send(*parts), timeout)

    def js(self, expr, page=False, timeout=20, tab=None, tapped=False):
        """Runs expr in the shell, the focused tab's page with page, or tab's page, by Go's
        id for it; tapped, in a page as if a real tap came first, so a tab it opens is no
        pop-up. The driver's ERR, for a tab that isn't there or a page that went before it
        answered, is a failure."""
        if tapped:
            where = ["taptab", tab] if tab else ["tappage"]
        else:
            where = ["evaltab", tab] if tab else ["evalpage" if page else "eval"]
        r = self.cmd(*where, expr.replace("\n", " "), timeout=timeout)
        if r.startswith("ERR"):
            raise RuntimeError(f"{' '.join(map(str, where))}: {r}")
        return json.loads(r) if r != "" else None

    def wait(self, expr, timeout=15, page=False, tab=None):
        """Polls until expr is truthy. A navigation that swaps the page's frame drops the
        answer to an eval sent just before, so a lost answer is tried again."""
        deadline = time.time() + timeout
        last = None
        while time.time() < deadline:
            try:
                last = self.js(expr, page, timeout=5, tab=tab)
            except TimeoutError:
                last = "no answer"
                continue
            if last:
                return last
            time.sleep(0.05)
        raise TimeoutError(f"{expr} last={last}")

    def close(self):
        # A part that closes its app in a finally does so before run_parts can picture it.
        if isinstance(sys.exc_info()[1], STOPS):
            keep_stopped(self)
        self.cmd("close")
        # A part may leave a download running or a page with unsaved work, which the app asks
        # about: it is told to go.
        try:
            code = self.proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            self.send("eval", LEAVE)
            code = self.proc.wait(timeout=30)
        App.running.remove(self)
        # Said only when it's bad: a crash as the app quits comes after everything a part looks
        # at, and Bitwarden's went by every run until 2026-12-24 (docs/fragility.md).
        if code != 0:
            check("the app closed cleanly", False, f"exit {code}, in {PART}")


# The one question before pages close together, or the app ends (docs/leave-site.md): its title,
# and a press on the answer that isn't Stay.
LEAVING = "document.querySelector('.leaving [role=alertdialog]')"
LEAVE = f"({LEAVING}?.querySelector('.primary')?.click(),1)"
INPUT = "document.querySelector('input')"
VALUE = INPUT + ".value"
OPTIONS = "document.querySelectorAll('[role=option]').length"
# History's rows: every typed word also gets a search row, and may get an address or action row.
FOUND = "document.querySelectorAll('[role=option][data-kind=history]').length"
ACTIVE = "document.querySelectorAll('li.active').length"
TAB_READY = "!document.querySelector('.progress.on')"
ROWS = "document.querySelectorAll('[role=tab]').length"
ACTIVE_ROW_TITLE = "document.querySelector('[role=tab][aria-selected=true] .title').textContent"
ROW_TITLES = "[...document.querySelectorAll('[role=tab] .title')].map(e=>e.textContent)"


def center(app, selector):
    """The middle of an element, in shell coordinates."""
    x, y = app.js(f"(()=>{{const r=document.querySelector({json.dumps(selector)}).getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]}})()")
    return x, y


def click(app, selector):
    """Clicks a shell element once the window agrees the point is the shell's. The shell draws a
    change a frame before its new regions reach the window manager, and a click in between goes
    to whatever was there before: the page, after the tabs move."""
    x, y = center(app, selector)
    return click_at(app, x, y, selector)


def click_menu_item(app, title):
    """Clicks the item of an open menu of the shell's whose text starts with title, once it
    shows: the standard shell's ☰ menu fills as Go answers."""
    item = "[...document.querySelectorAll('[role=menuitem]')].find(e=>e.textContent.trim().startsWith(%s))" % json.dumps(title)
    app.wait(f"!!{item}", 10)
    x, y = app.js(f"(()=>{{const r={item}.getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]}})()")
    return click_at(app, x, y, title)


def open_settings(app):
    """Opens settings as a person does in the standard shell: its ☰ menu, the menu bar's
    menus (docs/menus-shortcuts.md, "The shell's menu"), then Settings…."""
    click(app, "[aria-label=Menu]")
    return click_menu_item(app, "Settings…")


def click_at(app, x, y, what):
    """Clicks the shell at x, y once the window agrees the point is the shell's, as click does."""
    end = time.time() + 5
    waited = 0
    while app.cmd("hit", x, y) != "shell" and time.time() < end:
        waited += 1
        time.sleep(0.05)
    if waited:
        print(f"note click on {what} waited {waited} polls for the shell's region", flush=True)
    return app.cmd("click", x, y)


def toolbar_gap(app):
    """The middle of the gap between the address field and the button after it, in shell
    coordinates: empty toolbar, which drags the window."""
    return app.js("(()=>{const f=document.querySelector('form.field').getBoundingClientRect();"
                  "const n=document.querySelector('form.field').nextElementSibling.getBoundingClientRect();"
                  "return [(f.right+n.left)/2,f.y+f.height/2]})()")


def served(app):
    """What AppKit last told the window server it may drag by itself: (x, y, w, h)
    rectangles in window points, y from the bottom."""
    return [tuple(map(float, r)) for r in re.findall(r"\{\{([\d.]+), ([\d.]+)\}, \{([\d.]+), ([\d.]+)\}\}", app.cmd("dragregion"))]


def moves_window(app, x, y):
    """What a real drag from this point in shell coordinates does: whether the window
    moves. Inside the title bar the window server moves it by itself from what AppKit
    gives it; below, only the window can hand the press to the server."""
    press = app.cmd("press", x, y)
    if press == "titlebar":
        height = json.loads(app.cmd("bounds"))["content"][1]
        return any(r[0] <= x < r[0] + r[2] and r[1] <= height - y < r[1] + r[3] for r in served(app))
    return press == "moves"


def why_not(app, x, y):
    """What moves_window went by at this point, for a check that fails."""
    return {"point": (x, y), "press": app.cmd("press", x, y), "height": json.loads(app.cmd("bounds"))["content"][1], "served": app.cmd("dragregion")}


def box(app):
    return app.js("(()=>{const r=document.querySelector('#suggestions').getBoundingClientRect();return [r.x,r.y,r.width,r.height]})()")


def focus_bar(app):
    """Clicks the bar and waits until it really has focus and everything is selected. At the
    start, a new tab's command box takes the keyboard once the shell has drawn it, which can
    come after a click, so the click is tried again."""
    focused = f"document.hasFocus()&&document.activeElement==={INPUT}&&{INPUT}.selectionStart===0&&{INPUT}.selectionEnd==={VALUE}.length"
    for _ in range(2):
        click(app, "input")
        if holds(app, focused, 3):
            return
    click(app, "input")
    app.wait(focused)


def leave_bar(app):
    """Escape until the page has focus. focusPage is asynchronous, so wait for it."""
    deadline = time.time() + 5
    while not app.js("document.hasFocus()", page=True):
        if time.time() > deadline:
            raise TimeoutError("page never got focus")
        app.cmd("key", "escape")
        time.sleep(0.1)


def visit(app, url):
    """Types url in the bar and returns once the tab has its page: the shell shows it, and the
    engine has committed it and finished loading. The shell alone can show the address and no
    progress a moment before the navigation begins, and the page asked about then is the one
    being replaced, whose answer never comes. On a Linux desktop under Wayland the driver's
    typed characters reach no field (only the input method's commit gives text there,
    docs/research/linux.md, step 3), so there the shell's own navigate message goes instead."""
    if LINUX and os.environ.get("WAYLAND_DISPLAY"):
        app.js(f"(chrome.send('shell',[{json.dumps(json.dumps({'t': 'navigate', 'text': url}))}]),1)")
        app.wait(f"{VALUE}.startsWith({json.dumps(url)})", 30)
        loaded(app, url)
        return
    focus_bar(app)
    app.cmd("type", url)
    try:
        app.wait(f"{VALUE}==={json.dumps(url)}")
    except TimeoutError:
        # What the field holds instead: a completion from history, a lost or doubled letter.
        raise TimeoutError(f"the address field never held {url}: it holds {app.js(VALUE)!r}") from None
    app.cmd("key", "enter")
    app.wait(f"{VALUE}.startsWith({json.dumps(url)})&&document.activeElement!=={INPUT}", 30)
    loaded(app, url)


def loaded(app, url):
    """Returns once the window shows a tab that has url's page, committed and done loading.
    In a window with no tabs, as Standard's are at the start, the address typed opens one,
    and until the window shows it there is no page for the driver to ask."""
    app.wait(TAB_READY, 30)
    deadline = time.time() + 30
    while not json.loads(app.cmd("visible")):
        if time.time() > deadline:
            raise TimeoutError(f"the window never showed a tab for {url}")
        time.sleep(0.05)
    deadline = time.time() + 30
    while not ((page := json.loads(app.cmd("committed")))["url"].startswith(url) and not page["loading"]):
        if time.time() > deadline:
            raise TimeoutError(f"the tab never committed {url}: {page}")
        time.sleep(0.05)


# Standard's command box (shell/src/apps/shell/pbshell/CommandBox.vue), which shows on a new
# tab. Standard takes New Tab: Cmd+T, File > New Tab and its + buttons go to the window's new
# tab, opening one when there is none, and a row chosen there, or an address typed with
# Enter, loads in that tab. A window opens on a new tab (docs/windows.md).
BOX = "document.querySelector('.command-box input')"
BOX_FOCUSED = f"!!{BOX}&&document.hasFocus()&&document.activeElement==={BOX}"


def box_open(app, timeout=10):
    """Waits until the command box shows and has the keyboard."""
    app.wait(BOX_FOCUSED, timeout)


def holds(app, expr, timeout=10, page=False, tab=None):
    """Whether expr comes true in the shell, the focused tab's page with page, or tab's page,
    within timeout."""
    try:
        return bool(app.wait(expr, timeout, page=page, tab=tab))
    except TimeoutError:
        return False


def from_box(app, url):
    """Types url in the command box, which has the keyboard on a new tab, and presses Enter,
    the user's way to a page on Standard: the new tab loads it. Returns Go's id for that tab
    once the window shows it with url's page, as visit does."""
    box_open(app)
    rows = app.js(ROWS)
    app.cmd("type", url)
    app.wait(f"{BOX}.value==={json.dumps(url)}")
    app.cmd("key", "enter")
    app.wait(f"{ROWS}==={rows}&&!{BOX}", 30)
    loaded(app, url)
    return tabs_of(app)["active"]


def new_tab(app, url):
    """New Tab, the user's way, on Standard: Cmd+T goes to a new tab, with the box on it, and
    url typed there with Enter loads it. Returns Go's id for the tab."""
    app.cmd("key", "cmd+t")
    return from_box(app, url)


def mac_binary_checks(children):
    """The Mac's three pieces: every child is the helper; Go only in the main binary, content
    only in the library."""
    check("every child process is the helper", children and all(r["exe"] == "project_b_helper" for r in children), children)
    macos = os.path.dirname(BIN)
    helper = os.path.join(macos, "project_b_helper")
    if not os.path.exists(helper):  # the packed app's, in an app of its own
        helper = os.path.join(macos, "../Frameworks/Project B Helper.app/Contents/MacOS/project_b_helper")
    library = os.path.join(macos, "../Frameworks/libproject_b_content.dylib")
    if not os.path.exists(library):
        library = os.path.join(macos, "libproject_b_content.dylib")
    nm = lambda *args: subprocess.run(["nm", *args], capture_output=True, text=True).stdout
    check("the helper has no Go", "_cgo" not in nm(helper) and "runtime." not in nm(helper))
    check("the library has no Go", "_cgo" not in nm(library) and "runtime." not in nm(library))
    check("the main binary has no content", "__ZN7content" not in nm(BIN) and "__ZN5blink" not in nm(BIN))
    exports = nm("-gU", library).split()
    check("the library exports only ProjectBMain", [e for e in exports if e.startswith("_")] == ["_ProjectBMain"], exports[:12])


def linux_stacking_check(app):
    """The window's own views keep their order, the shell's over the pages', after a page has
    had the keyboard: activating a view raises it among its siblings, and once raised the
    pages' holder hid the shell on a real desktop while every per-view check still passed
    (docs/research/linux.md, step 2)."""
    page_click(app, "body")
    time.sleep(0.3)
    tree = json.loads(app.cmd("tree"))
    content = next((c for c in tree.get("children", []) if c.get("name") == "content"), {})
    order = [c.get("name") for c in content.get("children", [])]
    check("the window's views stay in order, the shell's over the pages', after a page has the keyboard",
          order[:3] == ["background", "pages", "shell"], order)


def linux_binary_checks(app, children):
    """Linux's one binary (docs/research/linux.md, 3): only the browser process maps the Go
    core, libcore.so; no child does, whether started fresh or forked from a zygote."""
    def maps(pid):
        try:
            with open(f"/proc/{pid}/maps") as f:
                return f.read()
        except OSError:
            return ""
    check("the browser process maps the Go core", "/libcore.so" in maps(app.pid))
    live = [r for r in children if "<defunct>" not in r["exe"]]
    mapping = [r for r in live if "/libcore.so" in maps(r["pid"])]
    check("no child process maps the Go core", live and not mapping, mapping or live)
    check("every child is the one binary", all(r["exe"] == "project_b" for r in live), live)
    nm = lambda *args: subprocess.run(["nm", *args], capture_output=True, text=True).stdout
    core = os.path.join(os.path.dirname(BIN), "libcore.so")
    check("the binary has no Go", "runtime.main" not in nm("-D", BIN), BIN)
    check("the Go core exports PBInit and has no content", " T PBInit" in nm("-D", core) and "_ZN7content" not in nm("-D", core))


def process_table(pid):
    """Our process and its descendants, with thread counts and memory."""
    ps = subprocess.run(["ps", "-axo", "pid=,ppid=,rss=,command="], capture_output=True, text=True).stdout
    rows = []
    for line in ps.splitlines():
        p, ppid, rss, command = line.split(None, 3)
        rows.append((int(p), int(ppid), int(rss), command))
    keep, seen = [], {pid}
    changed = True
    while changed:
        changed = False
        for row in rows:
            if row[1] in seen and row[0] not in seen:
                seen.add(row[0])
                changed = True
    for row in rows:
        if row[0] in seen:
            threads = len(subprocess.run(["ps", "-M", "-p", str(row[0])], capture_output=True, text=True).stdout.splitlines()) - 1
            exe = row[3].split(" --")[0].split("/")[-1]  # The path can hold spaces.
            kind = re.search(r"--type=(\S+)", row[3])
            sub = re.search(r"--utility-sub-type=(\S+)", row[3])
            keep.append({"pid": row[0], "exe": exe, "type": kind.group(1) if kind else "main", "sub": sub.group(1) if sub else "", "threads": threads, "rssMB": round(row[2] / 1024, 1)})
    return keep


def page_click(app, selector, press="click"):
    """A real click on an element of the shown page: its middle, moved into the window by
    where the page view sits. Once the page has painted, as a person presses what they see:
    a press sent 249 to 746 ms before the first paint was lost (2026-12-24, in a VM, which
    paints later). A page that never paints stops the part, by name: give
    it words of its own, as an empty page paints nothing and a frame's paint isn't its page's.
    press "rightclick" is the other button's, and "cmdclick" holds the app's own modifier."""
    try:
        app.wait("performance.getEntriesByType('paint').length>0", 10, page=True)
    except TimeoutError as e:
        raise TimeoutError(f"the page never painted, so {selector} wasn't pressed: {e}")
    x, y = app.js(f"(()=>{{const r=document.querySelector({json.dumps(selector)}).getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]}})()", page=True)
    px, py = json.loads(app.cmd("bounds"))["reported"][:2]
    # A menu of the shell's that has just closed still takes presses until the window has the
    # shell's new regions, as in click_at.
    end = time.time() + 5
    while app.cmd("hit", px + x, py + y) != "page" and time.time() < end:
        time.sleep(0.05)
    return app.cmd(press, px + x, py + y)


def bundle_version():
    """The version in the bundle PB_BIN runs from, or None for a build directory."""
    plist = os.path.join(os.path.dirname(BIN), "../Info.plist")
    if not os.path.exists(plist):
        return None
    m = re.search(r"CFBundleShortVersionString</key>\s*<string>([^<]+)", open(plist).read())
    return m.group(1) if m else None


# What a part stopping early raises; run_parts counts each as one failure, and the app it
# left open is stopped, so the parts after it start clean. Any error, not only a wait or the
# app's exit: a KeyError ended a whole run before, and no FAIL line named its part.
STOPS = (Exception,)
PART = "part"
STOPPED_SHOTS = 0


def keep_stopped(app):
    """A picture of what app showed when the part stopped, before it is closed or stopped: a
    wait that ran out says only what it waited for (fonts_ninja's prompt in gate-sf,
    2026-11-28). stopped-<part>-<n>.png in the out folder; one that can't be taken is said."""
    global STOPPED_SHOTS
    name = os.path.join(OUT, f"stopped-{PART}-{STOPPED_SHOTS}.png")
    STOPPED_SHOTS += 1
    try:
        print(app.cmd("capture", name, timeout=10), flush=True)
    except Exception as shot:
        print(f"no picture of {PART}'s app: {shot}", flush=True)


# Each app log's size before this run first wrote to it: a log gathers every run's starts.
LOG_FROM = {}


def check_app_logs():
    """Fails the run on a Go panic or a Chromium FATAL anywhere in the app's output, quits
    included, but those tools/go_panics.py names as asked for or known: every check passed
    in gate-sy while its log had a nil pointer at quit. Each app started has gone by now;
    its last lines are in once its pipes have closed."""
    for app in App.started:
        with app.cond:
            app.cond.wait_for(lambda: app.open_streams == 0, 10)
    for path, start in LOG_FROM.items():
        with open(path, errors="replace") as f:
            f.seek(start)
            found = crashes(f.read().splitlines())
        for stack in found:
            print(stack, flush=True)
        check(f"no Go panic or Chromium FATAL in {os.path.basename(os.path.dirname(path))}/app.log", not found,
              "; ".join(s.splitlines()[0] for s in found))


def check_net_hosts():
    """Fails the run on a host the engine reached that nobody allowed (tools/net_hosts.py):
    the certificate work sent every date error to a time service, and no page check saw it."""
    found = {}
    for name in sorted(os.listdir(NETLOGS)) if App.started else []:
        for host, event in net_hosts.findings(os.path.join(NETLOGS, name)).items():
            found.setdefault(host, f"{name}: {event}")
    check("the engine reached no host that tools/net_hosts.py doesn't allow", not found,
          "; ".join(f"{h} ({e})" for h, e in sorted(found.items())))


def run_parts(parts, not_run=(), why=""):
    """Runs each part and exits with the result. not_run are the names of parts this build can't
    run, and why: the last line names them, so that nobody takes the rest for the whole. A part that stops early, because the app
    exited or a wait ran out, is one failure, and the app it left open is stopped."""
    for part in parts:
        # tools/results.py splits a run's memory, CPU and checks by these lines.
        print(f"--- part {part.__name__}", flush=True)
        global PART
        PART = part.__name__
        try:
            part()
        except STOPS as e:
            traceback.print_exc()
            for app in App.running:
                keep_stopped(app)
            check(f"{part.__name__} ran to its end", False, f"{type(e).__name__}: {e}")
        for app in App.running[:]:
            app.proc.kill()
            App.running.remove(app)
    check_app_logs()
    check_net_hosts()
    if not_run:
        print(f"\nNOT RUN, {len(not_run)} part(s), {why}: {', '.join(not_run)}", flush=True)
        print("all that ran passed" if failures == 0 else f"{failures} FAILED", flush=True)
    else:
        print("\nall passed" if failures == 0 else f"\n{failures} FAILED", flush=True)
    sys.exit(1 if failures else 0)


def version_checks():
    """--version prints the release, or that it's a development build, and exits without
    starting the app."""
    # 30 s: a package's first launch is checked by macOS first, which took over 10 s once
    # while an APK build loaded the Mac (0.2.100).
    r = subprocess.run([BIN, "--version"], capture_output=True, text=True, timeout=30)
    # On Linux every build is stamped with VERSION at build time (core/cmd/lib/update_linux.go);
    # on the Mac only a bundle is, by its Info.plist.
    want = open(os.path.join(ROOT, "VERSION")).read().strip() if LINUX else bundle_version() or "development build"
    check("--version prints the version and exits", r.returncode == 0 and re.fullmatch(rf"Project B {re.escape(want)}, Chromium [0-9.]+\n", r.stdout) is not None, (r.returncode, r.stdout))


# The start-up milestones, in the order they must come. The shell's first paint and the
# first tab's commit race the rest, so they are checked apart.
STARTUP = ["process.start", "main.entered", "content.ready", "go.starting", "window.created", "shell.created",
           "shell.navigation_start", "window.shown", "go.started", "shell.committed",
           "shell.script", "shell.mounted", "shell.ready", "shell.snapshot", "app.ready"]


def driver_checks():
    """The driver itself: every command answers. committed is the focused tab's page as
    content has it, which visit waits on. An eval in a page that is destroyed before its
    result comes is answered ERR gone: here a page held by a server that takes the
    connection and never answers, whose tab then closes."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    visit(app, PAGES + "links")
    page = json.loads(app.cmd("committed"))
    check("committed is the URL the focused tab's page last committed, done loading", page == {"url": app.js("location.href", page=True), "loading": False}, page)
    silent = socket.create_server(("127.0.0.1", 0))
    tab = open_in(app, "", PAGES)
    held = app.send("evaltab", tab, f"(()=>{{const r=new XMLHttpRequest();r.open('GET','http://127.0.0.1:{silent.getsockname()[1]}/',false);r.send();return 1}})()")
    app.cmd("choosemenu", "File", "Close Tab")
    try:
        check("an eval whose page closes before its result comes is answered: ERR gone", app.wait_reply(held) == "ERR gone")
    except TimeoutError as e:
        check("an eval whose page closes before its result comes is answered: ERR gone", False, e)
    silent.close()
    if sys.platform == "darwin":
        plain_key_checks(app)
    app.close()


def plain_key_checks(app):
    """A plain letter typed in a page is never the menu bar's. macOS puts items of its own
    in Edit, and Start Dictation's key is a bare d: the engine offered the menu bar every
    key a page didn't use, a typed d ran it, and macOS 26.7.3 crashed inside it (2026-12-04).
    The driver adds an item of its own with a bare j for its key, and types both letters."""
    visit(app, PAGES + "signin")
    page_click(app, "#email")
    app.cmd("menukey", "j")
    listed = lambda: '"key":"j","title":"Driver plain key"' in app.cmd("menu")
    check("the driver's menu item with a bare j for its key is in the menu bar", listed())
    app.cmd("type", "jd")
    deadline = time.time() + 10
    typed = None
    while typed != "jd" and time.time() < deadline:
        typed = app.js("document.querySelector('#email').value", page=True)
        time.sleep(0.1)
    check("j and d typed in a page's field go to the field", typed == "jd", typed)
    check("and run no menu item: the app is still up, the item never ran and is still in the bar", app.cmd("menukey") == "0" and listed(), app.cmd("menukey"))


def timeline_checks():
    """The app's own timeline (docs/logging.md): the start-up milestones from C++, Go and
    the shell's JavaScript on one clock, each interaction as a span, and the same lines in
    timeline.log."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    log = os.path.join(OUT, "app.log")
    log_start = os.path.getsize(log) if os.path.exists(log) else 0
    app = App(profile)

    def read():
        return json.loads(app.cmd("timeline", 0))["result"]["entries"]

    def wait_for(test, timeout=20):
        deadline = time.time() + timeout
        while time.time() < deadline:
            if test(read()):
                return True
            time.sleep(0.1)
        return False

    # Standard starts on a new tab, with its command box: an address typed there loads the
    # first page, and the window shows pages from then.
    wait_for(lambda es: "shell.on_screen" in timeline.marks(es))
    from_box(app, PAGES)
    wait_for(lambda es: {"shell.on_screen", "window.pages_shown", "tab.committed"} <= set(timeline.marks(es)))
    m = timeline.marks(read())
    ms = lambda name: m[name] / 1e6
    missing = [n for n in STARTUP + ["shell.first_paint", "shell.on_screen", "window.pages_shown", "tab.committed"] if n not in m]
    check("every start-up milestone is on the timeline", not missing, missing)
    if missing:
        app.close()
        return
    check("process start is time zero", m["process.start"] == 0)
    steps = [(a, b, ms(b) - ms(a)) for a, b in zip(STARTUP, STARTUP[1:])]
    check("the milestones come in order, C++, Go and JavaScript alike", all(step >= 0 for _, _, step in steps), [s for s in steps if s[2] < 0])
    # Generous: without a screen AppKit alone can take seconds before main.
    check("no step takes over 15 s and the shell's state arrives within 30 s", all(step < 15000 for _, _, step in steps) and ms("shell.snapshot") < 30000, steps)
    check("the shell paints after its script runs, and that frame reaches the screen after it is painted",
          ms("shell.script") <= ms("shell.first_paint") <= ms("shell.on_screen") < ms("shell.first_paint") + 5000,
          (ms("shell.script"), ms("shell.first_paint"), ms("shell.on_screen")))
    check("the window shows its pages only after the shell has drawn the layout that places them, sent before it says shown",
          ms("shell.snapshot") <= ms("app.ready") <= ms("window.pages_shown"),
          (ms("shell.snapshot"), ms("app.ready"), ms("window.pages_shown")))
    check("the first tab, made from the command box, commits after Go starts it", ms("go.starting") <= ms("tab.committed") < ms("go.starting") + 15000, (ms("go.starting"), ms("tab.committed")))

    def span_after(action, name):
        """Does the action and returns the span it makes, or None."""
        before = len([s for s in timeline.spans(read()) if s["name"] == name])
        action()
        wait_for(lambda es: len([s for s in timeline.spans(es) if s["name"] == name]) > before, 10)
        found = [s for s in timeline.spans(read()) if s["name"] == name]
        return found[-1] if len(found) > before else None

    def in_order(span, stages):
        return span is not None and all(s in span["stages"] for s in stages) and \
            [span["stages"][s] for s in stages] == sorted(span["stages"][s] for s in stages) and 0 < span["dur"] < 10e9

    click(app, "[aria-label=Menu]")
    opened = span_after(lambda: click_menu_item(app, "Settings…"), "settings.open")
    check("opening settings is a span from the click to its first frame on screen, through Go, the engine and the page",
          in_order(opened, ["settings.open.go", "settings.navigation_start", "settings.open.done",
                            "settings.committed", "settings.script", "settings.mounted", "settings.snapshot",
                            "settings.first_paint", "settings.on_screen"]), opened)
    app.cmd("key", "cmd+w")
    time.sleep(0.5)
    # Standard takes New Tab: its span ends when the shell has drawn what it does, a new tab
    # with its command box.
    rows = app.js(ROWS)
    # Cmd+T runs Go's tab.new; Standard's own + goes to the new tab without it.
    new = span_after(lambda: app.cmd("key", "cmd+t"), "tab.new")
    check("New Tab is a span that ends when the shell has drawn what it does, Standard's command box", in_order(new, ["tab.new.go", "tab.new.done"]), new)
    check("on a new tab", holds(app, BOX_FOCUSED) and app.js(ROWS) == rows + 1, (app.js(ROWS), rows))
    closed = span_after(lambda: app.cmd("key", "cmd+w"), "tab.close")
    check("closing a tab from the keyboard is a span too, begun in Go", in_order(closed, ["tab.close.go", "tab.close.done"]), closed)
    moved = span_after(lambda: click(app, "button[aria-label^='Tabs on']"), "tabs.layout")
    check("moving the tabs is a span that covers the page moving", in_order(moved, ["tabs.layout.go", "tabs.layout.done", "tabs.layout.page_moved"]), moved)

    # Each click and key press is a span of its own, from the OS's time for the event to
    # our code having it, with the window getting it between.
    # The span begins at the event's own time, in whole microseconds put onto Go's clock, and
    # the window's step is Go's clock itself, so the step can read a little before the begin
    # (220 of 9,857 keys on this Mac, by 2.3 µs at most): up to 5 µs early is the window's step.
    early = 5_000
    inputs = [s for s in timeline.spans(read(), early) if s["name"] in ("input.click", "input.key")]
    # Off the Mac, a key's step isn't checked: Linux's driver makes the key as it sends it and Go
    # has it on the same call a microsecond or two later, while the span begins by the engine's
    # clock, in whole microseconds put onto Go's, and the step is Go's own, so the step can fall
    # just outside the span (it did on 4 runs in 5 on Chromium 158, and on some on 155).
    if not MAC:
        print("skip a key press's window step (the Linux driver's key is shorter than the two clocks agree)", flush=True)
    through = lambda s: (not MAC and s["name"] == "input.key") or -early <= s["stages"].get(s["name"] + ".window", -early - 1) <= s["dur"] < 5e9
    check("a click and a key press are each a span from the OS's event, through the window, to the shell or Go",
          {"input.click", "input.key"} <= {s["name"] for s in inputs} and all(through(s) for s in inputs),
          ({s["name"] for s in inputs}, [s for s in inputs if not through(s)][:4]))

    # A LOG in the engine's C++ is an entry.
    app.cmd("strayshell pages")
    logged = lambda es, src, kind: [e for e in es if e["src"] == src and e["kind"] == kind]
    wait_for(lambda es: logged(es, "engine", "warn"), 5)
    entries = read()
    check("LOG(WARNING) in the engine is a warn entry", any("outside its page" in e.get("text", "") for e in logged(entries, "engine", "warn")), logged(entries, "engine", "warn"))
    check("no entry carries a URL", not [e for e in entries if "://" in e.get("text", "") + e.get("name", "") and "chrome://" not in e.get("text", "")])

    app.close()
    with open(os.path.join(profile, "timeline.log")) as f:
        written = timeline.parse(f)
    in_file = timeline.marks(written)
    check("timeline.log in the profile has the same marks at the same times", all(in_file.get(n) == m[n] for n in STARTUP), [(n, in_file.get(n), m[n]) for n in STARTUP if in_file.get(n) != m[n]])
    with open(log) as f:
        f.seek(log_start)
        printed = timeline.marks(timeline.parse(f))
    check("and so does what the app printed", all(printed.get(n) == m[n] for n in STARTUP))
    check("and the spans", {"settings.open", "tab.new", "tab.close", "tabs.layout"} <= {s["name"] for s in timeline.spans(written)})


def settings_checks():
    """Menus, keys and the settings page in the real app: the menu bar Go builds, keys
    through Go, and the settings page, in a tab of ours."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    time.sleep(0.5)
    # Standard starts on a new tab; the checks below want a page under the settings page.
    from_box(app, PAGES)

    def find(items, title):
        return next((i for i in items if isinstance(i, dict) and i["title"] == title), None)

    menu = json.loads(app.cmd("menu"))
    view, edit, tab = find(menu, "View"), find(menu, "Edit"), find(menu, "Tab")
    full = find(view["items"], "Full Screen") if view else None
    check("the menu bar is Go's tree: Edit, View, Tab", bool(view and edit and tab), [m["title"] for m in menu if isinstance(m, dict)])
    # Linux's keymap has F11 for it, as Chrome's on Linux.
    check("View has Full Screen on Ctrl+Cmd+F" if MAC else "View has Full Screen on F11", bool(full) and full["key"] == ("^@f" if MAC else "F11"), full)
    check("Edit has Redo", bool(edit) and find(edit["items"], "Redo") is not None)
    check("the hidden Select Tab submenu isn't drawn", bool(tab) and find(tab["items"], "Select Tab") is None)
    check("AppKit added no Full Screen item of its own", sum(1 for m in menu for i in m.get("items", []) if isinstance(i, dict) and "Full Screen" in i["title"]) == 1)

    # Cmd+, opens the settings tab, beside the active tab, and shows it.
    settings = lambda expr: json.loads(app.cmd("evalsettings", expr))
    rows = app.js(ROWS)
    press_settings(app)
    try:
        deadline = time.time() + 10
        while True:
            r = app.cmd("evalsettings", "!!document.querySelector('h1')")
            if r == "true":
                break
            if time.time() > deadline:
                raise TimeoutError(r)
            time.sleep(0.1)
        check("Cmd+, opens the settings page", True)
    except TimeoutError as e:
        check("Cmd+, opens the settings page", False, e)
        app.close()
        return
    time.sleep(0.5)
    check("it is a tab, its page where the layout puts a page, under the shell's top row",
          app.js(ROWS) == rows + 1 and app.cmd("hit", 600, 300) == "page" and app.cmd("hit", 300, BAR_Y) == "shell", (app.js(ROWS), app.cmd("hit", 600, 300), app.cmd("hit", 300, BAR_Y)))
    check("it shows the settings, in sections", settings("!!document.querySelector('.sections-nav')"))
    print(app.cmd("capture", os.path.join(OUT, "settings-general.png")), flush=True)

    # A key recorded on the settings page reaches Go, and runs its action.
    settings("document.querySelector('[data-section=keyboard]').click()")
    time.sleep(0.3)
    settings("[...document.querySelectorAll('button.action')].find(b=>b.querySelector('.name').textContent.trim()==='New Tab').click()")
    time.sleep(0.3)
    settings("[...document.querySelectorAll('button')].find(b=>b.textContent.trim()==='Add key').click()")
    time.sleep(0.3)
    app.cmd("key", "cmd+shift+k")
    # How the keymap writes that key: the Mac's order and Command; Ctrl first on Linux.
    RECORDED = "Shift+Cmd+K" if MAC else "Ctrl+Shift+K"
    keymap = os.path.join(profile, "keymap.json")
    deadline = time.time() + 5
    while time.time() < deadline and not (os.path.exists(keymap) and RECORDED in open(keymap).read()):
        time.sleep(0.1)
    check("a key pressed while recording is added to keymap.json", os.path.exists(keymap) and RECORDED in open(keymap).read(),
          (os.listdir(profile), app.cmd("evalsettings", "[document.activeElement.className, document.querySelector('[aria-label=File]').textContent.slice(0,80)]")))
    print(app.cmd("capture", os.path.join(OUT, "settings-keyboard.png")), flush=True)

    # About's Open source licences (docs/licences.md): the lists are in Go, so the real app
    # shows what its build put there.
    settings("document.querySelector('.nav [data-parts~=licences]').click()")
    time.sleep(0.3)
    settings("document.querySelector('[data-section=licences]').click()")
    listed = lambda of: settings(f"document.querySelectorAll('[data-licences={of}] .part').length")
    deadline = time.time() + 10
    while time.time() < deadline and not listed("ours"):
        time.sleep(0.1)
    parts = json.load(open(os.path.join(ROOT, "core/licences/ours/parts.json")))["parts"]
    check("About's Open source licences lists every part of ours", listed("ours") == len(parts), (listed("ours"), len(parts)))
    theirs = listed("chromium")
    check("and Chromium's hundreds", theirs > 300, theirs)
    last = "[...document.querySelectorAll('.licences .part')].at(-1)"
    settings(f"({last}.scrollIntoView(), {last}.querySelector('button').click())")
    time.sleep(0.5)
    check("the last of them opens its licence", settings(f"({last}.querySelector('pre')?.textContent || '').trim().length") > 100)
    print(app.cmd("capture", os.path.join(OUT, "settings-licences.png")), flush=True)

    # Cmd+W closes the settings tab, as it closes any tab.
    app.cmd("key", "cmd+w")
    time.sleep(0.5)
    check("Cmd+W closes the settings tab", app.cmd("evalsettings", "1").startswith("ERR") and app.js(ROWS) == rows)
    # The key runs New Tab, which Standard takes: it goes to a new tab, with its command box.
    app.cmd("key", "cmd+shift+k")
    check("the new key runs New Tab: a new tab, with Standard's command box", holds(app, BOX_FOCUSED, 5) and app.js(ROWS) == rows + 1, app.js(ROWS))
    app.cmd("key", "cmd+w")
    app.wait(f"{ROWS}==={rows}", 5)

    # Ctrl+Tab goes back through recent tabs while Ctrl is held; letting go settles.
    while app.js(ROWS) < 3:
        open_in(app, "", PAGES)
    selected = "[...document.querySelectorAll('[role=tab]')].findIndex(e=>e.getAttribute('aria-selected')==='true')"
    last = app.js(selected)
    app.cmd("key", "ctrl+tab")
    one_back = app.js(selected)
    app.cmd("key", "ctrl+tab")
    two_back = app.js(selected)
    app.cmd("mods", 0)
    app.cmd("key", "ctrl+tab")
    time.sleep(0.2)
    back = app.js(selected)
    check("held Ctrl+Tab goes back through three tabs, and after letting go one press returns to where it started",
          len({last, one_back, two_back}) == 3 and back == last, (last, one_back, two_back, back))
    app.cmd("mods", 0)

    app.close()

    # After a restart the keymap is still the user's: the key opens the box over a tab. Tabs come
    # back at start by default, so start fresh, on the box, as this check expects.
    if os.path.exists(os.path.join(profile, "session.json")):
        os.remove(os.path.join(profile, "session.json"))
    app = App(profile)
    from_box(app, PAGES)
    rows = app.js(ROWS)
    app.cmd("key", "cmd+shift+k")
    check("the added key survives a restart: it goes to a new tab", holds(app, BOX_FOCUSED, 5) and app.js(ROWS) == rows + 1, app.js(ROWS))
    app.close()



def crash_report_checks():
    """Chromium's crash reporter (docs/crash-and-error-reports.md), in an app of its own, as a
    crashed page and a Report tab are left behind. Go's own bad access still becomes a panic
    Go recovers from, and leaves no dump; a page whose renderer fails a CHECK leaves one, and
    the crashed page's Details opens its report, with Chromium's message and the frames of
    the thread that crashed. Run on a build without crashpad, the dump's checks fail."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    try:
        visit(app, URL_A)
        dumps = lambda: sorted(glob.glob(os.path.join(profile, "crashes", "*", "*.dmp")))
        before = dumps()
        check("a Go panic from a bad access is still recovered, with crashpad running", app.cmd("gopanic") == "recovered")
        time.sleep(1)
        check("and leaves no crash dump", dumps() == before, dumps())
        visit(app, URL_A)
        # An official build, as published, leaves the CHECK's message out of the dump.
        message = app.cmd("checkpage") == "ok"
        try:
            app.wait("document.querySelector('.status')&&document.querySelector('.status').innerText==='Crashed'", 10)
        except TimeoutError:
            pass
        deadline = time.time() + 20
        while time.time() < deadline and len(dumps()) <= len(before):
            time.sleep(0.3)
        check("a page whose renderer fails a CHECK leaves a crash dump in the profile", len(dumps()) > len(before), dumps())
        app.js("[...document.querySelectorAll('button')].find(b=>b.textContent.trim()==='Details').click()")
        text = ""
        deadline = time.time() + 15
        while time.time() < deadline and "Crash dump" not in text:
            # Short waits, each asked again: until the Report tab has the focus, the focused
            # page is the crashed one, which never answers.
            try:
                text = app.js("(document.querySelector('pre')||{}).textContent||''", page=True, timeout=3) or ""
            except Exception:
                pass
            time.sleep(0.3)
        if message:
            check("its Details opens the crash report, with the dump's process and Chromium's message",
                  "Process: renderer" in text and "Check failed" in text, text[-800:])
        else:
            check("its Details opens the crash report, with the dump's process; an official build writes no message",
                  "Process: renderer" in text and "Message:" not in text, text[-800:])
        check("and the frames of the thread that crashed, each as module and offset",
              re.search(r"#00 0x[0-9a-f]+ \S+\+0x[0-9a-f]+", text) is not None, text[-800:])
    finally:
        app.close()


def failed_load_checks():
    """A page that can't load, a port nothing listens on, gets Details on its notice, which
    opens its report with the net log's own account of the request
    (docs/crash-and-error-reports.md). On the Mac the bounded net log never started in the
    sandboxed network service, and every report said "(no net log is kept)"."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    try:
        visit(app, URL_A)
        # Port 81, on which nothing listens: Chromium blocks 9 and other well-known ports, and
        # its error is then ERR_UNSAFE_PORT, not a refused connection. The page never loads,
        # so the shell's navigate message goes instead of visit, which waits for a load.
        app.js(f"(chrome.send('shell',[{json.dumps(json.dumps({'t': 'navigate', 'text': 'http://127.0.0.1:81/refused'}))}]),1)")
        details = "[...document.querySelectorAll('button')].find(b=>b.textContent.trim()==='Details')"
        try:
            app.wait(f"!!{details}", 20)
            shown = True
        except TimeoutError:
            shown = False
        check("a refused load shows its notice, with Details", shown)
        if not shown:
            return
        app.js(f"{details}.click()")
        text = ""
        deadline = time.time() + 20
        while time.time() < deadline and "URL_REQUEST" not in text:
            try:
                text = app.js("(document.querySelector('pre')||{}).textContent||''", page=True, timeout=3) or ""
            except Exception:
                pass
            time.sleep(0.3)
        check("its report names the error, and has the net log's account of the request",
              "ERR_CONNECTION_REFUSED" in text and "URL_REQUEST" in text and "no net log" not in text, text[-800:])
    finally:
        app.close()


def codec_checks():
    """Each codec the app claims plays in it (CODECS): its clip, served from this machine,
    is one canPlayType says it can play, and once played its time moves on past half a
    second with frames (or, for sound, bytes) decoded and no error. A player that only
    loads, or stalls at 0, fails: Linux had neither H.264 nor AAC until its build took the
    Mac's and Android's codec args, and only basics 41's H.264, from MDN's server, checked."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    try:
        for name, clip, kind, type_ in CODECS:
            visit(app, f"{PAGES}play?clip={clip}&kind={kind}")
            can = app.js(f"document.getElementById('m').canPlayType({json.dumps(type_)})", page=True)
            # Played as after a person's tap, as a page's own play button is: sound that
            # starts by itself may be held back until one.
            app.js("(window.played='',document.getElementById('m').play().then(()=>window.played='yes',e=>window.played=e.name),1)", page=True, tapped=True)
            decoded = "m.getVideoPlaybackQuality().totalVideoFrames" if kind == "video" else "m.webkitAudioDecodedByteCount"
            state = {}
            deadline = time.time() + 20
            while time.time() < deadline:
                try:
                    state = app.js(f"(()=>{{const m=document.getElementById('m');return {{time:m.currentTime,decoded:{decoded},paused:m.paused,ready:m.readyState,played:window.played,error:m.error&&m.error.code,message:m.error&&m.error.message}}}})()", page=True, timeout=3) or {}
                except Exception:
                    pass
                if state.get("error") or (state.get("time", 0) > 0.5 and state.get("decoded", 0) > 0):
                    break
                time.sleep(0.3)
            check(f"{name}: canPlayType answers, and its {kind} plays on past half a second, decoded",
                  can in ("probably", "maybe") and not state.get("error") and state.get("time", 0) > 0.5 and state.get("decoded", 0) > 0,
                  f"canPlayType {can!r}, {state}")
    finally:
        app.close()


def sound_checks():
    """A tab that plays shows its speaker in the shell, a press mutes it and another unmutes it,
    from another tab and without going there, and the speaker goes once the sound stops
    (docs/popout-video.md). The sound is a real clip through the engine's own audio."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    try:
        visit(app, f"{PAGES}play?clip=mp3.mp3&kind=audio")
        playing = app.js("document.querySelector('[role=tab][aria-selected=true]').dataset.tab")
        row = f'[role=tab][data-tab="{playing}"]'
        mark = f"document.querySelector({json.dumps(row)}).querySelector('[data-sound]')"
        name = lambda: app.js(f"{mark}?{mark}.getAttribute('aria-label'):''")

        def says(word, timeout=15):
            """Waits for the mark's name to start with word, '' for no mark, and gives how it went."""
            end = time.time() + timeout
            while True:
                now = name()
                if (now.startswith(word) if word else not now) or time.time() > end:
                    return now.startswith(word) if word else not now
                time.sleep(0.2)

        check("a silent tab has no speaker", name() == "", name())
        app.js("(()=>{const m=document.getElementById('m');m.muted=false;m.play();return 1})()", page=True, tapped=True)
        check("a tab that plays shows its speaker", says("Mute "), name())
        app.cmd("opentab", "", PAGES + "?beside")
        app.wait(f"{ROWS}===2&&document.querySelector('[role=tab][aria-selected=true]').dataset.tab!=={json.dumps(playing)}", 15)
        there = lambda: app.js("document.querySelector('[role=tab][aria-selected=true]').dataset.tab") != playing
        check("and keeps it once another tab is shown", says("Mute "), name())
        # The new row has moved it by now; the mark is pressed where it is.
        time.sleep(0.5)
        click(app, f"{row} [data-sound]")
        check("a press mutes the tab, its speaker struck through", says("Unmute "), name())
        check("and doesn't go to it", there())
        check("the page itself plays on", app.js("!document.getElementById('m').paused&&!document.getElementById('m').muted", tab=playing) is True)
        print(app.cmd("capture", os.path.join(OUT, "sound-muted.png")), flush=True)
        click(app, f"{row} [data-sound]")
        check("another press unmutes it", says("Mute "), name())
        app.js("(document.getElementById('m').pause(),1)", tab=playing)
        check("the speaker goes once the sound stops", says(""), name())
    finally:
        app.close()


def browsing_checks():
    """The window, the address bar, pages, tabs and crashes in the real app."""
    if os.path.exists(OUT):
        shutil.rmtree(OUT)
    os.makedirs(OUT)
    profile = tempfile.mkdtemp(prefix="pb-profile-")

    t0 = time.time()
    app = App(profile)
    print(f"shell page answered {time.time() - t0:.2f}s after launch (includes driver polling)", flush=True)
    check("opens empty", app.js(VALUE) == "")
    check("snapshot says the real engine", app.js("document.querySelector('iframe')===null"))
    app.wait("document.querySelector('form').getBoundingClientRect().height>0")
    time.sleep(0.3)
    # The window opens on a new tab, which loads nothing: the page area is Standard's
    # command box.
    check("one new tab to start with: the page area is Standard's command box", app.js(ROWS) == 1 and app.js(f"!!{BOX}"), app.js(ROWS))
    check("opens with the command box focused", holds(app, BOX_FOCUSED, 5))
    check("on the new tab the page area is the shell's, its command box", app.cmd("hit", 600, 300) == "shell", app.cmd("hit", 600, 300))
    # The page area is the command box, the shell's own, never the frame colour showing
    # through a missing page. The frame colour used to take over a few seconds in, so this
    # looks after ten.
    time.sleep(max(0, 10 - (time.time() - app.started)))
    check("ten seconds on, the page area of the new tab is still the command box, the shell's",
          app.js(f"!!{BOX}") and app.cmd("hit", 600, 300) == "shell", app.cmd("hit", 600, 300))
    print(app.cmd("capture", os.path.join(OUT, "1-empty.png")), flush=True)

    # Real pages through the address bar: the new tab loads what is typed there.
    visit(app, URL_A)
    check("an address typed in the address field of the new tab loads it there", app.js(ROWS) == 1 and not app.js(f"!!{BOX}"), app.js(ROWS))
    # The driver's stats and bounds speak of the focused tab's page, so they wait for one.
    stats = json.loads(app.cmd("stats", timeout=60))
    print("stats", json.dumps(stats), flush=True)
    print("bounds", app.cmd("bounds"), flush=True)

    # Hit tests start from the window's frame view, as AppKit's do, so the title bar and
    # its buttons take part in the answer.
    bar_x, bar_y = center(app, "input")
    check("the address bar, at title bar height, belongs to the shell and not the title bar", app.cmd("hit", bar_x, bar_y) == "shell", app.cmd("hit", bar_x, bar_y))
    check("the page belongs to the page", app.cmd("hit", 600, 300) == "page")
    check("the sidebar belongs to the shell", app.cmd("hit", 100, 60) == "shell", app.cmd("hit", 100, 60))
    window = json.loads(app.cmd("bounds"))
    print("title bar", window["titlebar"], "buttons", window["buttonsStart"], window["buttonsEnd"], "middle", window["buttonsMiddleY"], "size", window["buttonSize"], "screen", app.js("[screen.width,screen.height]"), flush=True)
    toggle_left = app.js("document.querySelector('[aria-label$=sidebar]').getBoundingClientRect().x")
    check_mac("the shell leaves exactly the window buttons' space, as the engine reported it", toggle_left == window["buttonsEnd"] + 8, (toggle_left, window))
    gap = app.cmd("hit", (window["buttonsEnd"] + toggle_left) / 2, BAR_Y)
    check("the gap after the window buttons falls through to the window frame, which drags", gap == "frame", gap)
    right_end = app.cmd("hit", app.js("window.innerWidth") - 6, BAR_Y)
    check("the right end of the top row falls through to the frame too", right_end == "frame", right_end)
    below_tabs = app.cmd("hit", 100, 600)
    check("the empty sidebar is shell, so it never drags the window", below_tabs == "shell", below_tabs)
    over_buttons = app.cmd("hit", window["buttonsStart"] + window["buttonSize"] / 2, BAR_Y)
    check_mac("the window buttons still get their own clicks", over_buttons.startswith("native:"), over_buttons)
    print("hit over window buttons:", over_buttons, flush=True)
    # The window server moves the window by itself from whatever part of the title bar
    # AppKit gives it, without asking the app. Given the address bar, it moved the window
    # on a drag there instead of selecting text; given nothing, no drag moved it.
    region = app.cmd("dragregion")
    rects = served(app)
    def given(x, y):
        return any(r[0] <= x < r[0] + r[2] and r[1] <= window["content"][1] - y < r[1] + r[3] for r in rects)
    check_mac("the window server isn't given the address bar to drag by itself", region != "unknown" and not given(bar_x, bar_y), region)
    gap_x = window["buttonsEnd"] + 4
    check_mac("the window server is given the gap right of the window buttons", given(gap_x, BAR_Y), (gap_x, region))
    # The toolbar drags wherever it has no control: its gaps are the frame's, and the
    # window server's, and the controls in it stay the shell's.
    tool_x, tool_y = toolbar_gap(app)
    tool = app.cmd("hit", tool_x, tool_y)
    check("the toolbar's gap between the address field and the buttons falls through to the frame", tool == "frame", (tool_x, tool_y, tool))
    check("a drag from that gap moves the window", moves_window(app, tool_x, tool_y), (tool_x, tool_y, app.cmd("press", tool_x, tool_y), region))
    back_x, back_y = center(app, "[aria-label=Back]")
    check("the back button in the toolbar belongs to the shell", app.cmd("hit", back_x, back_y) == "shell", app.cmd("hit", back_x, back_y))

    check("loads a real page", app.js("location.href", page=True) == URL_A, app.js("location.href", page=True))
    title = app.wait("document.title", page=True)
    check("the page's own title reaches the page", "Example" in title, title)
    time.sleep(0.5)
    check("window title follows the tab", "Example" in app.cmd("title"), app.cmd("title"))
    visit(app, URL_B)
    app.wait(f"{VALUE}.includes('iana.org')", 30)
    # A hook added in Go only: content's load progress reaches the shell's bar.
    progress = json.loads(app.cmd("stats", timeout=60))["go"]["hooks"].get("engine.LoadProgressChanged", 0)
    check("the load progress hook, carried by Go alone, fired in the real app", progress > 0, progress)
    check("the progress bar shows the page's real load progress", app.js("document.querySelector('.progress').style.width") == "100%", app.js("document.querySelector('.progress').style.width"))
    print(app.cmd("capture", os.path.join(OUT, "2-page.png")), flush=True)

    # Back, forward and reload, through the real buttons.
    disabled = lambda name: app.js(f"document.querySelector('[aria-label={name}]').disabled")
    check("back is on and forward is off after new pages", not disabled("Back") and disabled("Forward"))
    click(app, "[aria-label=Back]")
    app.wait(f"location.href==={json.dumps(URL_A)}", 30, page=True)
    app.wait(f"{VALUE}==={json.dumps(URL_A)}", 10)
    check("back returns to the previous page", True)
    app.wait("!document.querySelector('[aria-label=Forward]').disabled", 10)
    check("forward is on after going back", True)
    app.wait(f"{ACTIVE_ROW_TITLE}.includes('Example Domain')", 10)
    check("the tab's title comes back with the page", True)
    click(app, "[aria-label=Forward]")
    app.wait("location.href.includes('iana.org')", 30, page=True)
    app.wait(f"{VALUE}.includes('iana.org')", 10)
    check("forward returns to the next page", True)
    app.js("(()=>{window.__before_reload=1;return 1})()", page=True)
    click(app, "[aria-label=Reload]")
    app.wait("document.readyState==='complete'&&!window.__before_reload", 30, page=True)
    check("reload loads the page again", True)

    # Suggestions over the page, from real history.
    focus_bar(app)
    app.cmd("type", "exam")
    app.wait(OPTIONS)
    time.sleep(0.3)
    print(app.cmd("capture", os.path.join(OUT, "3-suggestions.png")), flush=True)
    check("typing shows suggestions from history", app.js(OPTIONS) >= 1, app.js(OPTIONS))
    # The first row searches what was typed; history's rows follow it.
    check("a suggestion has the real page's title", app.js("[...document.querySelectorAll('[role=option]')].some(o => o.innerText.includes('Example'))"))
    x, y, w, h = box(app)
    check("the box belongs to the shell", app.cmd("hit", x + 30, y + h - 6) == "shell")
    # Below the box over the page: where the box starts depends on the window buttons, at the
    # left on the Mac and the right on Linux, so the point is inside the page's span too.
    page_x = json.loads(app.cmd("bounds"))["reported"][0]
    check("below the box belongs to the page", app.cmd("hit", max(x, page_x) + 30, y + h + 40) == "page")

    # Bar and list behave as one UI.
    app.cmd("key", "down")
    app.wait(ACTIVE)
    check("down moves into the list", app.js(VALUE).startswith("https://"), app.js(VALUE))
    app.cmd("key", "up")
    app.wait(f"{ACTIVE}===0")
    check("up from the first item returns to what was typed", app.js(VALUE) == "exam", app.js(VALUE))
    check("focus never left the address bar", app.js(f"document.activeElement==={INPUT}"))

    # Clicking the page closes the box and focus moves to it.
    app.js("window.__pageClicks=0", page=True)
    app.js("(()=>{window.__pageClicks=0;addEventListener('mousedown',()=>window.__pageClicks++);return 1})()", page=True)
    app.cmd("click", 900, 600)
    app.wait(f"{OPTIONS}===0")
    check("clicking the page closes the box", True)
    check("the click reached the page", app.wait("window.__pageClicks", page=True) == 1)
    check("page has focus after clicking it", app.js("document.hasFocus()", page=True))

    # A click on the box must not reach the page behind it, and it navigates.
    focus_bar(app)
    app.cmd("type", "exam")
    app.wait(OPTIONS)
    time.sleep(0.2)
    # History's row for the page, not the search row first.
    x, y = app.js("(r => [r.x + 40, r.y + r.height / 2])([...document.querySelectorAll('[role=option]')].find(o => o.innerText.includes('example.com')).getBoundingClientRect())")
    app.cmd("click", x, y)
    app.wait(f"{VALUE}.startsWith('https://example.com')", 30)
    app.wait(TAB_READY, 30)
    check("clicking a suggestion navigates, so the shell got the click and not the page", True)

    # Shortcut from the page.
    app.cmd("click", 900, 600)
    app.wait(f"document.activeElement!=={INPUT}")
    app.cmd("key", "cmd+l")
    try:
        app.wait(f"document.activeElement==={INPUT}&&document.hasFocus()", 5)
        check("Cmd+L focuses the address bar from the page", True)
    except TimeoutError as e:
        check("Cmd+L focuses the address bar from the page", False, e)
    leave_bar(app)

    # Tab off the end of the shell moves into the page. The sidebar comes after the bar.
    # Off the Mac the shell's top row ends with the window's own buttons, three stops more,
    # so 8 Tabs ran out inside the shell on Linux: 20 is room for either. On a failure, where
    # each Tab left the shell's focus says where the chain stopped.
    focus_bar(app)
    stops = []
    for _ in range(20):
        app.cmd("key", "tab")
        time.sleep(0.15)
        if app.js("document.hasFocus()", page=True):
            break
        stops.append(app.js("(e=>e?e.tagName+(e.id?'#'+e.id:'')+'['+(e.getAttribute('aria-label')||e.className||'')+']':'none')(document.activeElement)+(document.hasFocus()?'':' unfocused')"))
    check("tab past the end of the shell moves into the page", app.js("document.hasFocus()", page=True), stops)

    # Policy answered synchronously by Go.
    focus_bar(app)
    app.cmd("type", "https://www.blocked.test/secret")
    app.wait(f"{VALUE}==='https://www.blocked.test/secret'")
    app.cmd("key", "enter")
    try:
        app.wait("document.querySelector('.status')&&document.querySelector('.status').innerText==='Blocked'", 10)
        check("a blocked host is stopped by Go's gate", True)
    except TimeoutError as e:
        check("a blocked host is stopped by Go's gate", False, e)
    check("the page never left the host it was on", "blocked.test" not in app.js("location.host", page=True), app.js("location.host", page=True))
    time.sleep(0.3)
    print(app.cmd("capture", os.path.join(OUT, "4-blocked.png")), flush=True)
    focus_bar(app)
    app.cmd("type", "secret")
    app.wait(f"{VALUE}==='secret'")
    time.sleep(0.4)
    check("a blocked URL stays out of history", app.js(FOUND) == 0, app.js(FOUND))
    # With no suggestions open, Escape leaves the bar and the shell asks for the page's
    # keyboard. A click on the bar before that request lands loses the keyboard to it, so
    # wait for the page to have it.
    leave_bar(app)
    focus_bar(app)
    app.cmd("type", "blank")
    app.wait(f"{VALUE}==='blank'")
    time.sleep(0.4)
    check("the blank page stays out of history", app.js(FOUND) == 0, app.js(FOUND))
    leave_bar(app)

    # A page restored from the back-forward cache never reports a start, so its commit
    # has to clear the Blocked chip.
    click(app, "[aria-label=Back]")
    try:
        app.wait("document.querySelector('.status')===null", 30)
        check("going back clears the blocked chip", True)
    except TimeoutError as e:
        check("going back clears the blocked chip", False, e)

    # A page on an allowed host can't reach a blocked one by its own requests either: its
    # images, fetches and frames there never leave the engine.
    visit(app, PAGES + "subresources")
    try:
        app.wait("document.title==='loaded'", 20, page=True)
        time.sleep(0.5)
        check("the page's request to an allowed host arrives", "127.0.0.1/img-allowed" in Pages.seen, Pages.seen[-5:])
        reached = [s for s in Pages.seen if s.startswith(BLOCKED_LOCAL)]
        check("its image, fetch and frame on a blocked host never arrive", reached == [], reached)
    except TimeoutError as e:
        check("the page with subresources on a blocked host loads", False, e)

    # Synchronous loads go through the same throttle, which content moves to another
    # thread for them; the page must live through it, as on StackBlitz's WebContainers.
    visit(app, PAGES + "sync-loads")
    try:
        app.wait("document.title==='xhr imported true'", 20, page=True)
        check("a cross-origin isolated page's synchronous XMLHttpRequest and worker importScripts load, and the page lives", True)
    except TimeoutError as e:
        check("a cross-origin isolated page's synchronous XMLHttpRequest and worker importScripts load, and the page lives", False, e)

    # The shell's own page never loads in a tab, however it's asked for: a copy there
    # would talk to Go as the shell. Content's other internal pages are let through.
    def typed(url):
        focus_bar(app)
        app.cmd("type", url)
        app.wait(f"{VALUE}==={json.dumps(url)}")
        app.cmd("key", "enter")

    status = "(document.querySelector('.status')||{}).innerText||''"
    visit(app, PAGES + "links")
    typed("chrome://shell/pbshell/")
    try:
        app.wait(f"{status}==='Blocked'", 10)
        check("typing chrome://shell/pbshell/ is refused by the gate", True)
    except TimeoutError as e:
        check("typing chrome://shell/pbshell/ is refused by the gate", False, e)
    # A refused load leaves the tab on content's error page, a moment after the chip shows.
    try:
        app.wait("location.href==='chrome-error://chromewebdata/'", 10, page=True)
        check("and the tab ends on the error page a refused load leaves, not on the shell's page", True)
    except TimeoutError as e:
        check("and the tab ends on the error page a refused load leaves, not on the shell's page", False, e)
    print(app.cmd("capture", os.path.join(OUT, "4-shell-refused.png")), flush=True)
    app.js("document.querySelector('a').click(), 1", page=True)
    time.sleep(1)
    landed = app.js("[location.href, typeof (window.chrome && chrome.send)]", page=True)
    check("a page's link to chrome://shell/pbshell/ is refused, and the tab has no bridge", landed[0] != "chrome://shell/pbshell/" and landed[1] == "undefined", (landed, app.js(status)))
    typed(PAGES + "redirect")
    time.sleep(2)
    landed = app.js("[location.href, typeof (window.chrome && chrome.send)]", page=True)
    check("a redirect to chrome://shell/pbshell/ is refused, and the tab has no bridge", landed[0] != "chrome://shell/pbshell/" and landed[1] == "undefined", landed)
    # Content serves chrome://gpu/ itself. The gate lets it through; whether it renders
    # depends on the resources the app bundles.
    typed("chrome://gpu/")
    time.sleep(2)
    check("typing an internal page content serves, chrome://gpu/, is not refused", app.js(status) != "Blocked" and app.js(VALUE) == "chrome://gpu/", (app.js(status), app.js(VALUE), app.js("location.href", page=True)))
    # Behind the gate, the engine gives the shell's bridge to the shell's own WebContents
    # only. A copy of the shell anywhere else, here in a WebContents no gate sees, gets no
    # chrome.send, and Go hears nothing from it.
    shell_messages = lambda: json.loads(app.cmd("stats", timeout=60))["go"]["hooks"].get("engine.ShellMessage", 0)
    before = shell_messages()
    stray = app.cmd("strayshell pages", timeout=30)
    time.sleep(1)
    check("a chrome://shell/pbshell/ page outside the shell gets no bridge", stray == "chrome://shell/pbshell/ undefined", stray)
    check("and Go receives no shell message from it", shell_messages() == before, (before, shell_messages()))
    # Our pages load only in their own context. In the profile's, where every tab is, the
    # shell's address is no page at all, even with no gate in the way.
    stray = app.cmd("strayshell tabs", timeout=30)
    check("chrome://shell/pbshell/ in the tabs' context doesn't load the shell: it ends on an error page", stray == "chrome-error://chromewebdata/ undefined", stray)
    click(app, "[aria-label='Tabs on top']")
    try:
        app.wait("!!document.querySelector('.strip')", 5)
        click(app, "[aria-label='Tabs on the side']")
        app.wait("!!document.querySelector('nav')", 5)
        check("after those attempts the shell still takes clicks: the layout toggle works", True)
    except TimeoutError as e:
        check("after those attempts the shell still takes clicks: the layout toggle works", False, e)
    time.sleep(0.3)
    visit(app, URL_A)

    # Key press to paint, measured inside the shell. Not a display measurement.
    focus_bar(app)
    app.js("""(()=>{window.__k=[];const i=document.querySelector('input');
      i.addEventListener('input',e=>{const t=e.timeStamp;requestAnimationFrame(()=>requestAnimationFrame(()=>window.__k.push(performance.now()-t)))});return 1})()""")
    for ch in "abcdefghijklmnopqrstuvwxyz":
        app.cmd("type", ch)
        time.sleep(0.06)
    time.sleep(0.2)
    samples = sorted(app.js("window.__k") or [])
    if samples:
        print(f"key to next frames: n={len(samples)} median={samples[len(samples)//2]:.1f}ms max={samples[-1]:.1f}ms", flush=True)
    leave_bar(app)

    # Resize: does the page follow in step with the shell?
    before = json.loads(app.cmd("stats", timeout=60))["ignoredStaleBounds"]
    results = []
    for w, h in ((1300, 800), (900, 560), (1100, 700)):
        app.cmd("resize", w, h)
        immediately = json.loads(app.cmd("bounds"))
        time.sleep(0.25)
        settled = json.loads(app.cmd("bounds"))
        results.append((w, h, immediately["frame"], settled["frame"], settled["reported"]))
        check(f"page frame is right straight after resize to {w}x{h}", immediately["frame"] == settled["frame"], (immediately, settled))
    print("resize", results, flush=True)
    for i in range(30):
        app.cmd("resize", 1000 + i * 7, 650 + i * 5)
    final_frame = json.loads(app.cmd("bounds"))
    # Where it ends, not how soon: headless Linux, drawing in software, catches up in about
    # half a second where the Mac takes a frame or two.
    right = lambda b: b["frame"] == [b["reported"][0], b["content"][1] - b["reported"][1] - b["reported"][3], b["reported"][2], b["reported"][3]] \
        and b["reported"][0] == 224 and b["reported"][2] == b["content"][0] - 228
    deadline = time.time() + 3
    time.sleep(0.3)
    settled = json.loads(app.cmd("bounds"))
    while not right(settled) and time.time() < deadline:
        time.sleep(0.1)
        settled = json.loads(app.cmd("bounds"))
    check("a burst of resizes ends in the right place", right(settled), settled)
    print("stale bounds ignored", json.loads(app.cmd("stats", timeout=60))["ignoredStaleBounds"] - before, flush=True)

    # The window controls stay put through resizes, so the shell's space for them does too.
    check_mac("the controls' space survives resizing", app.js("document.querySelector('[aria-label$=sidebar]').getBoundingClientRect().x") == window["buttonsEnd"] + 8)

    # The frame colour has one owner: Go gave the window and the shell the same grey, or
    # near-black in dark (core/tones), so the Mac's appearance decides which.
    frame = app.js("getComputedStyle(document.documentElement).getPropertyValue('--frame').trim()")
    want = "#0a0a0a" if app.js("matchMedia('(prefers-color-scheme: dark)').matches") in (True, "true") else "#eceff4"
    check("the window and the shell paint the frame colour Go owns", frame == want and app.cmd("color") == frame, (frame, want, app.cmd("color")))
    check("the window already had the frame colour when it went on screen", app.cmd("showncolor") == frame, app.cmd("showncolor"))

    # The shell is not a page: nothing scrolls, and a trackpad swipe must not rubber-band it.
    root = app.js("(()=>{const s=getComputedStyle(document.documentElement);return [s.overflow,s.overscrollBehaviorY,document.scrollingElement.scrollHeight-window.innerHeight]})()")
    check("the shell document neither scrolls nor bounces", root == ["hidden", "none", 0], root)

    # The engine reads the window's corner radius from macOS and the shell's frame
    # follows it, one frame width inside.
    radius = lambda: float(app.js("getComputedStyle(document.documentElement).getPropertyValue('--window-radius')").replace("px", ""))
    native = lambda: json.loads(app.cmd("frame"))  # The border the window itself draws.
    windowed = radius()
    print("window corner radius", windowed, "native frame", native(), flush=True)
    check_mac("the window draws the frame's curve with its own radius and Go's width and colour", windowed > 0 and native() == {"radius": windowed, "width": 4, "color": frame}, (windowed, native()))

    # The shell asks Go's window manager, the manager tells the engine, and the engine
    # reports the result. Full screen is checked on a real screen: tools/check_full_screen.py.
    request = lambda r: app.js(f"(chrome.send('shell',[JSON.stringify({{t:'window',text:'{r}'}})]),1)")
    state = lambda: json.loads(app.cmd("state"))
    width = app.js("window.innerWidth")
    request("zoom")
    try:
        app.wait(f"window.innerWidth>{width}", 10)
        check("the shell's zoom request zooms the window", state()["zoomed"], state())
        request("zoom")
        app.wait(f"window.innerWidth==={width}", 10)
        check("and zooms it back", not state()["zoomed"], state())
    except TimeoutError as e:
        if LINUX and not os.environ.get("WAYLAND_DISPLAY") and not os.environ.get("DISPLAY"):
            print("skip the shell's zoom request zooms the window (headless: no window manager)", flush=True)
        else:
            check("the shell's zoom request zooms the window", False, f"no display? {e}")

    # Tabs. Tab 1 is on example.com here. Standard takes New Tab: Cmd+T goes to a new tab,
    # with its command box, which is the shell's; an address typed in the box with Enter
    # loads it there. Cmd+T again stays on that new tab.
    app.cmd("key", "cmd+t")
    check("Cmd+T opens a new tab with the command box, focused", holds(app, BOX_FOCUSED, 5) and app.js(ROWS) == 2, app.js(ROWS))
    bx, by = center(app, ".command-box input")
    deadline = time.time() + 2
    while (app.cmd("hit", bx, by), app.cmd("hit", 600, 300)) != ("shell", "shell") and time.time() < deadline:
        time.sleep(0.05)
    check("the box and the page area of the new tab are the shell's", app.cmd("hit", bx, by) == "shell" and app.cmd("hit", 600, 300) == "shell", (app.cmd("hit", bx, by), app.cmd("hit", 600, 300)))
    check("back and reload follow the new, empty tab", disabled("Back") and disabled("Reload"))
    app.cmd("key", "cmd+t")
    check("Cmd+T again stays on that new tab, and makes no other", holds(app, BOX_FOCUSED, 5) and app.js(ROWS) == 2, app.js(ROWS))
    selected = "[...document.querySelectorAll('[role=tab]')].findIndex(e=>e.getAttribute('aria-selected')==='true')"
    check("with the tabs on the side, the new tab is the first, under New Tab", app.js(selected) == 0, app.js(selected))
    # After the other, as the checks below have the two.
    app.js(f"(chrome.send('shell',[JSON.stringify({{t:'moveTab',id:{tabs_of(app)['active']},index:1}})]),1)")
    app.wait(f"{selected}===1", 5)
    from_box(app, URL_B)
    check("an address typed in the box with Enter loads it in the new tab", app.js(ROWS) == 2 and "iana.org" in app.js(VALUE), (app.js(ROWS), app.js(VALUE)))
    check("and its page has the keyboard", holds(app, "document.hasFocus()", page=True), app.js("document.activeElement?.outerHTML.slice(0, 80)"))
    app.wait(f"{ACTIVE_ROW_TITLE}.includes('Example Domains')", 10)
    titles = app.js(ROW_TITLES)
    check("each tab keeps its own title", titles[0] == "Example Domain" and titles[1] == "Example Domains", titles)
    try:
        app.wait("document.querySelector('[role=tab]:nth-child(2) img')&&document.querySelector('[role=tab]:nth-child(2) img').naturalWidth>0", 15)
        check("a real favicon from the page shows on its row", True)
    except TimeoutError as e:
        check("a real favicon from the page shows on its row", False, e)
    check("a page without a favicon shows none", app.js("document.querySelector('[role=tab]:nth-child(1) img')===null"))
    app.js("(()=>{window.__vis=[];document.addEventListener('visibilitychange',()=>window.__vis.push(document.visibilityState));return 1})()", page=True)
    click(app, "[role=tab]")
    app.wait(f"{VALUE}==={json.dumps(URL_A)}", 10)
    app.wait("document.title==='Example Domain'", 10, page=True)
    check("clicking a row switches tabs: the address bar and the page follow", True)
    check("back follows the tab that has history", not disabled("Back"))
    click(app, "[role=tab]:nth-child(2)")
    app.wait("document.title==='Example Domains'", 10, page=True)
    vis = app.wait("window.__vis.length>=2&&window.__vis", 10, page=True)
    check("a hidden tab is told it is hidden, and shown again later", vis == ["hidden", "visible"], vis)
    time.sleep(0.3)
    print(app.cmd("capture", os.path.join(OUT, "5-tabs.png")), flush=True)

    # Pages opening tabs.
    app.js("window.open('https://example.com/?popup')", page=True, tapped=True)
    app.wait(f"{ROWS}===3", 15)
    app.wait(f"{VALUE}==='https://example.com/?popup'", 30)
    app.wait(TAB_READY, 30)
    check("window.open opens a new, active tab", app.js(ACTIVE_ROW_TITLE) == "Example Domain", app.js(ACTIVE_ROW_TITLE))
    app.js("(()=>{const a=document.createElement('a');a.href='https://example.com/?blank';a.target='_blank';a.textContent='x';document.body.appendChild(a);a.click();return 1})()", page=True, tapped=True)
    app.wait(f"{ROWS}===4", 15)
    app.wait(f"{VALUE}==='https://example.com/?blank'", 30)
    check("target=_blank opens a new, active tab", True)
    app.js("window.open('https://www.blocked.test/popup')", page=True, tapped=True)
    app.wait(f"{ROWS}===5", 15)
    try:
        app.wait("document.querySelector('.status')&&document.querySelector('.status').innerText==='Blocked'", 10)
        check("a tab a page opens goes through the gate", True)
    except TimeoutError as e:
        check("a tab a page opens goes through the gate", False, e)

    # Keys.
    app.cmd("key", "cmd+w")
    app.wait(f"{ROWS}===4", 10)
    check("Cmd+W closes a tab a page opened and goes back to the tab it came from", app.js(VALUE) == "https://example.com/?blank", app.js(VALUE))
    # Cmd+W twice at once: the second comes before the shell has drawn what the first did,
    # while the next tab's page isn't in the window yet. The shell holds the keyboard
    # meanwhile, so Go hears it, and the tab left gets it once shown
    # (docs/windows.md#focus-is-gos-decided-2026-12-04).
    for extra in ("one", "two"):
        app.js(f"window.open('https://example.com/?{extra}')", page=True, tapped=True)
        app.wait(f"{VALUE}==='https://example.com/?{extra}'", 30)
        app.wait(TAB_READY, 30)
    app.cmd("key", "cmd+w", 2)
    try:
        app.wait(f"{ROWS}===4", 10)
        closed = True
    except TimeoutError:
        closed = False
    check("Cmd+W twice at once closes two tabs", closed and "?one" not in app.js(VALUE) and "?two" not in app.js(VALUE), [app.js(ROWS), app.js(VALUE)])
    try:
        app.wait("document.hasFocus()", 10, page=True)
        keys = True
    except TimeoutError:
        keys = False
    check("and the page of the tab left has the keyboard", keys, app.js(VALUE))
    app.cmd("key", "cmd+1")
    app.wait(f"{VALUE}==={json.dumps(URL_A)}", 10)
    check("Cmd+1 picks the first tab", app.js("document.querySelector('[role=tab]').getAttribute('aria-selected')") == "true")
    app.cmd("key", "ctrl+tab")
    app.wait(f"{VALUE}==='https://example.com/?blank'", 10)
    check("Ctrl+Tab picks the tab shown before this one", True)
    app.cmd("mods", 0)
    app.cmd("key", "ctrl+tab")
    app.wait(f"{VALUE}==={json.dumps(URL_A)}", 10)
    check("and, after letting go, Ctrl+Tab again returns", True)
    app.cmd("mods", 0)
    app.cmd("key", "cmd+9")
    app.wait(f"{VALUE}==='https://example.com/?blank'", 10)
    check("Cmd+9 picks the last tab", True)
    click(app, "[role=tab][aria-selected=true] .close")
    app.wait(f"{ROWS}===3", 10)
    check("the close button on a row closes that tab", "blank" not in app.js(VALUE), app.js(VALUE))

    # The sidebar collapses and the page follows.
    click(app, "[aria-label$=sidebar]")
    app.wait("document.querySelector('nav').getBoundingClientRect().width===0", 5)
    time.sleep(0.3)
    collapsed = json.loads(app.cmd("bounds"))
    check("collapsing the sidebar gives its width to the page", collapsed["reported"][0] == 4 and collapsed["frame"][0] == 4, collapsed)
    print(app.cmd("capture", os.path.join(OUT, "6-collapsed.png")), flush=True)
    click(app, "[aria-label$=sidebar]")
    app.wait("document.querySelector('nav').getBoundingClientRect().width===220", 5)
    time.sleep(0.3)
    check("expanding it takes the width back", json.loads(app.cmd("bounds"))["frame"][0] == 224, app.cmd("bounds"))

    # The same tabs on top. The strip is the title bar then; the toolbar row is below it.
    click(app, "[aria-label='Tabs on top']")
    app.wait("!!document.querySelector('.strip')", 5)
    time.sleep(0.4)
    horizontal = json.loads(app.cmd("bounds"))
    check("with the tabs on top the page spans the width below two rows", horizontal["reported"][0] == 4 and horizontal["reported"][1] == 92 and horizontal["frame"][0] == 4, horizontal)
    first_tab_x = app.js("document.querySelector('[role=tab]').getBoundingClientRect().x")
    check_mac("the strip leaves exactly the window buttons' space", first_tab_x == window["buttonsEnd"] + 8, (first_tab_x, window))
    check("a strip tab belongs to the shell", app.cmd("hit", first_tab_x + 20, BAR_Y) == "shell")
    strip_empty = app.cmd("hit", 1000, BAR_Y)
    check("the empty strip falls through to the frame, which drags", strip_empty == "frame", strip_empty)
    tool_x, tool_y = toolbar_gap(app)
    tool = app.cmd("hit", tool_x, tool_y)
    check("under the strip, the toolbar's gap falls through to the frame too", tool == "frame", (tool_x, tool_y, tool))
    check("a drag from the empty strip moves the window", moves_window(app, 1000, BAR_Y), app.cmd("press", 1000, BAR_Y))
    check("and a drag from the toolbar's gap under the strip moves it too, below the title bar", moves_window(app, tool_x, tool_y), (tool_x, tool_y, app.cmd("press", tool_x, tool_y)))
    left_x = app.js("(()=>{const r=document.querySelector('[aria-label=Reload]').getBoundingClientRect();return r.right+(document.querySelector('form.field').getBoundingClientRect().x-r.right)/2})()")
    check("and from the gap before the address field", moves_window(app, left_x, tool_y), (left_x, tool_y, app.cmd("press", left_x, tool_y)))
    field_x, field_y = center(app, "input")
    check("and the address field under the strip belongs to the shell", app.cmd("hit", field_x, field_y) == "shell", app.cmd("hit", field_x, field_y))
    look = app.js("(t => t && [getComputedStyle(t).backgroundColor, getComputedStyle(t).borderRadius])(document.querySelector('.strip .tab.active'))")
    check("the active tab is a flat row in the selected colour", bool(look) and look[1] == "6px" and look[0] != "rgba(0, 0, 0, 0)", look)
    n = app.js(ROWS)
    app.cmd("key", "cmd+t")
    check("Cmd+T works with the tabs on top: a new tab, with the command box", holds(app, BOX_FOCUSED, 5) and app.js(ROWS) == n + 1, app.js(ROWS))
    from_box(app, PAGES)
    # The shell re-reports its drag rectangles a frame after the strip changed. A click
    # inside that frame would still hit the old empty space.
    time.sleep(0.3)
    added_x, added_y = center(app, "[role=tab][aria-selected=true]")
    check("the tab the box added to the strip belongs to the shell", app.cmd("hit", added_x, added_y) == "shell", (added_x, added_y, app.cmd("hit", added_x, added_y)))
    click(app, "[role=tab][aria-selected=true] .close")
    app.wait(f"{ROWS}==={n}", 10)
    check("the close button on a strip tab closes it", True)
    click(app, "[role=tab]")
    app.wait(f"{VALUE}==={json.dumps(URL_A)}", 10)
    check("clicking a strip tab activates it", True)
    time.sleep(0.3)
    print(app.cmd("capture", os.path.join(OUT, "7-horizontal.png")), flush=True)
    click(app, "[aria-label='Tabs on the side']")
    app.wait("!!document.querySelector('nav')", 5)
    time.sleep(0.4)
    check("switching back brings the sidebar and the page follows", json.loads(app.cmd("bounds"))["frame"][0] == 224, app.cmd("bounds"))
    app.cmd("key", "cmd+1")
    app.wait(f"{VALUE}==={json.dumps(URL_A)}", 10)

    # Crash handling, from a healthy page: a blocked tab correctly keeps saying Blocked.
    visit(app, URL_A)
    app.cmd("crashpage")
    try:
        app.wait("document.querySelector('.status')&&document.querySelector('.status').innerText==='Crashed'", 10)
        check("a crashed page shows", True)
    except TimeoutError as e:
        check("a crashed page shows", False, e)
    try:
        visit(app, URL_A)
        check("a tab whose page crashed loads a page again", True)
    except RuntimeError as e:
        check("a tab whose page crashed loads a page again", False, e)
        raise
    app.cmd("crashshell")
    time.sleep(0.2)
    deadline = time.time() + 15
    recovered = False
    while time.time() < deadline:
        try:
            if app.js(f"{VALUE}.startsWith('https://example.com')"):
                recovered = True
                break
        except Exception:
            pass
        time.sleep(0.1)
    check("a crashed shell reloads and gets its state back", recovered)
    check("the page survived the shell crash", "Example" in app.js("document.title", page=True))

    # Processes.
    table = process_table(app.pid)
    for row in table:
        print("process", json.dumps(row), flush=True)
    check("the main process is project_b", any(r["type"] == "main" and r["exe"] == "project_b" for r in table))
    if LINUX:
        linux_stacking_check(app)
    children = [r for r in table if r["type"] != "main"]
    if LINUX:
        linux_binary_checks(app, children)
    else:
        mac_binary_checks(children)
    final = json.loads(app.cmd("stats", timeout=60))
    print("stats", json.dumps(final), flush=True)

    # Leave the tabs on top, so the restart below shows the choice was kept.
    click(app, "[aria-label='Tabs on top']")
    app.wait("!!document.querySelector('.strip')", 5)

    # Closing the tabs down to the last. After each close the shell puts focus back in the
    # next tab, so the next key waits for that.
    while app.js(ROWS) > 1:
        n = app.js(ROWS)
        app.cmd("key", "cmd+w")
        app.wait(f"{ROWS}==={n - 1}", 10)
        deadline = time.time() + 10
        while not (app.js("document.hasFocus()") or app.js("document.hasFocus()", page=True)):
            if time.time() > deadline:
                raise TimeoutError("nothing has focus after closing a tab")
            time.sleep(0.1)
    app.close()

    # History survives a restart.
    app = App(profile)
    time.sleep(1)
    focus_bar(app)
    app.cmd("type", "exam")
    try:
        app.wait(OPTIONS, 10)
        check("history survives a restart", True)
        check("titles survive a restart", app.js("[...document.querySelectorAll('[role=option][data-kind=history]')].some(o => o.innerText.includes('Example'))"))
    except TimeoutError as e:
        check("history survives a restart", False, e)
    app.cmd("key", "escape")
    check("the tab layout survives a restart", app.js("!!document.querySelector('.strip')"))
    click(app, "[aria-label='Tabs on the side']")
    app.wait("!!document.querySelector('nav')", 5)
    check("and can be switched back", app.js("!document.querySelector('.strip')"))
    app.close()


def visible_tabs_checks():
    """A window shows the tabs its layout lists, side by side if the layout says so: each
    view where its rectangle is, each told it is shown, and one that leaves the list told
    it is hidden. The shell lists one tab, so the driver gives the window the layout."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    # The driver opens the two, as a page opens one, beside the window's new tab.
    first = open_in(app, "", PAGES)
    second = open_in(app, "", PAGES + "?second")
    app.wait(f"{ROWS}===3")
    deadline = time.time() + 10
    while [v["tab"] for v in json.loads(app.cmd("visible"))] != [second] and time.time() < deadline:
        time.sleep(0.05)
    check("the shell's layout lists the new tab, the one it shows", [v["tab"] for v in json.loads(app.cmd("visible"))] == [second])
    app.cmd("showtabs", first, 224, 48, 400, 600, second, 624, 48, 400, 600)
    visible = json.loads(app.cmd("visible"))
    check("a layout of two tabs puts both views in the window, each at its rectangle",
          [(v["tab"], v["frame"], v["hidden"]) for v in visible] == [(first, [224, 48, 400, 600], False), (second, [624, 48, 400, 600], False)], visible)
    check("and tells both they are shown", all(v["shown"] for v in visible), visible)
    check("both pages are visible to themselves",
          [json.loads(app.cmd("evaltab", t, "document.visibilityState")) for t in (first, second)] == ["visible", "visible"])
    check("a press goes to the page under it", app.cmd("hit", 400, 300) == "page" and app.cmd("hit", 800, 300) == "page")
    app.cmd("showtabs", second, 224, 48, 800, 600)
    deadline = time.time() + 10
    while json.loads(app.cmd("evaltab", first, "document.visibilityState")) != "hidden" and time.time() < deadline:
        time.sleep(0.05)
    check("a tab that leaves the list is told it is hidden", json.loads(app.cmd("evaltab", first, "document.visibilityState")) == "hidden")
    app.close()


def split_checks():
    """Splits of real pages (docs/split-view.md), in Standard and in Curve: two side by side,
    then four, each view where its shell draws its pane and told it is shown; the window made
    smaller and larger, no page over another on the way; a press in a page makes it the active
    one; a pane closed gives its room to the page beside it, and Separate All leaves one page
    showing. Leaves split-<shell>-<n>.png."""
    for shell, gap in (("pbshell", 4), ("arshell", 8)):
        profile = tempfile.mkdtemp(prefix="pb-profile-")
        with open(os.path.join(profile, "prefs.json"), "w") as f:
            json.dump({"shell": shell}, f)
        app = App(profile)
        send = lambda msg: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")
        app.cmd("resize", 1280, 800)
        a, b, c, d = [open_in(app, "", PAGES + "?" + n) for n in ("a", "b", "c", "d")]

        def views():
            return json.loads(app.cmd("visible"))

        def panes():
            """Where the shell draws each page's pane, by its tab."""
            return {int(t): r for t, r in app.js("[...document.querySelectorAll('[data-page]')].map(e=>{const r=e.getBoundingClientRect();return [e.dataset.page,[r.x,r.y,r.width,r.height]]})")}

        def placed(tabs, timeout=10):
            """Whether the window comes to show these tabs' views alone, shown to their pages,
            each at its pane, to a pixel's rounding."""
            end = time.time() + timeout
            while time.time() < end:
                vs, ps = views(), panes()
                if {v["tab"] for v in vs} == set(ps) == set(tabs) and all(
                        v["shown"] and not v["hidden"] and all(abs(x - y) <= 1.5 for x, y in zip(v["frame"], ps[v["tab"]])) for v in vs):
                    return True
                time.sleep(0.05)
            return False

        def over(vs):
            """The pairs of views that lie over each other by more than rounding."""
            fs = [(v["tab"], v["frame"]) for v in vs]
            return [(s, t) for i, (s, f) in enumerate(fs) for t, g in fs[i + 1:]
                    if min(f[0] + f[2], g[0] + g[2]) - max(f[0], g[0]) > 1.5 and min(f[1] + f[3], g[1] + g[3]) - max(f[1], g[1]) > 1.5]

        send({"t": "activateTab", "id": a})
        send({"t": "splitTab", "id": b, "with": a, "side": "right"})
        check(f"{shell}: a split of two shows both pages, each at its pane", placed([a, b]), (views(), panes()))
        ps = panes()
        check(f"{shell}: side by side, {gap} px apart", a in ps and b in ps and abs(ps[a][0] + ps[a][2] + gap - ps[b][0]) <= 1 and abs(ps[a][2] - ps[b][2]) <= 1, ps)
        check(f"{shell}: both pages are visible to themselves",
              [json.loads(app.cmd("evaltab", t, "document.visibilityState")) for t in (a, b)] == ["visible", "visible"])
        print(app.cmd("capture", os.path.join(OUT, f"split-{shell}-2.png")), flush=True)

        send({"t": "splitTab", "id": c, "with": a, "side": "bottom"})
        send({"t": "splitTab", "id": d, "with": b, "side": "bottom"})
        check(f"{shell}: a split of four shows them all, each at its pane", placed([a, b, c, d]), (views(), panes()))
        print(app.cmd("capture", os.path.join(OUT, f"split-{shell}-4.png")), flush=True)

        # The window's own size change moves the views before the shell has said anything
        # (engine/browser/resize_pages.h), then the shell's layout has the last word.
        seen = []
        for w, h in ((1100, 700), (900, 640), (1280, 800), (1400, 860)):
            app.cmd("resize", w, h)
            for _ in range(5):
                seen += over(views())
            check(f"{shell}: at {w} by {h} each page is at its pane", placed([a, b, c, d]), (views(), panes()))
        check(f"{shell}: and no page lay over another on the way", not seen, seen)
        sizes = {v["tab"]: v["frame"] for v in views()}
        # A page hears of its new size a few frames after its view has it: up to 41 ms in 200 resizes.
        fits = lambda i: all(abs(i[t][0] - sizes[t][2]) <= 1.5 and abs(i[t][1] - sizes[t][3]) <= 1.5 for t in i)
        end = time.time() + 5
        while not fits(inner := {t: json.loads(app.cmd("evaltab", t, "[innerWidth, innerHeight]")) for t in (a, b, c, d)}) and time.time() < end:
            time.sleep(0.05)
        check(f"{shell}: and each page has its own pane's size", fits(inner), (inner, sizes))

        for t in (a, d):
            x, y, w, h = sizes[t]
            hit = app.cmd("hit", x + w / 2, y + h - 12)
            app.cmd("click", x + w / 2, y + h - 12)
            end = time.time() + 5
            while tabs_of(app)["active"] != t and time.time() < end:
                time.sleep(0.05)
            check(f"{shell}: a press in a page of the split makes it the active one", hit == "page" and tabs_of(app)["active"] == t, (hit, tabs_of(app)["active"], t))

        send({"t": "closeTab", "id": d})
        check(f"{shell}: a closed page's room goes to the one it shared it with", placed([a, b, c]) and abs(panes()[b][3] - sizes[a][3] - sizes[c][3] - gap) <= 2, panes())
        check(f"{shell}: which is then the active one", tabs_of(app)["active"] == b, tabs_of(app)["active"])
        send({"t": "unsplitTab", "id": c})
        check(f"{shell}: a page taken out leaves the other two", placed([a, b]), (views(), panes()))
        split = app.js("document.querySelector('[data-split]')?.dataset.split")
        send({"t": "endSplit", "split": split})
        check(f"{shell}: Separate All shows one page", placed([b]), (views(), panes()))
        app.close()


def window_checks():
    """Several windows: Cmd+N makes a second window with its own shell, a little down and
    right of the first, on a new tab with Standard's command box; a command acts on the
    window in front; a second start's URL opens in the window used last; closing a window's
    last tab closes it, and closing the last window quits. The driver
    makes a window the key window, as a click on it would on a real desktop."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    windows = lambda: json.loads(app.cmd("windows"))
    # The first window starts on a new tab, which loads what its command box takes.
    tab = from_box(app, PAGES)
    first = windows()[0]
    app.cmd("key", "cmd+n")
    deadline = time.time() + 10
    while len(windows()) < 2 and time.time() < deadline:
        time.sleep(0.05)
    both = windows()
    check("Cmd+N makes a second window", [w["id"] for w in both] == [1, 2], both)
    second = both[-1]
    fx, fy, fw, fh = first["frame"]
    sx, sy, sw, sh = second["frame"]
    check("it opens a little down and right of the first, the same size",
          0 < sx - fx <= 60 and 0 < sy - fy <= 60 and (sw, sh) == (fw, fh), (first["frame"], second["frame"]))
    file = next(m for m in json.loads(app.cmd("menu")) if m["title"] == "File")
    check("the File menu has New Window on Cmd+N", {"title": "New Window", "key": CMD + "n"} in
          [{"title": i["title"], "key": i["key"]} for i in file["items"] if i != "-"], file["items"])

    app.cmd("window", 2)
    app.wait("!!document.querySelector('input')", 30)
    check("the second window has a shell of its own, on a new tab with its command box focused", holds(app, f"{ROWS}===1&&{VALUE}===''&&{BOX_FOCUSED}"))
    check("each window shows its own tabs, the second no page, on its new tab", [w["tabs"] for w in windows()] == [[tab], []], windows())

    # A command acts on the window in front: New Tab there, and an address in its box.
    new_tab(app, PAGES + "second")
    app.cmd("window", 1)
    check("Cmd+T in the second window went to its new tab, the first keeping its one", app.js(f"{ROWS}") == 1)

    # The first window is the one used last now: a second start's URL opens there.
    started = subprocess.run([BIN, f"--user-data-dir={profile}", PAGES + "clicks"], timeout=60, capture_output=True)
    check("a second start on the profile hands over and exits", started.returncode == 0, started.returncode)
    app.wait(f"{ROWS}===2&&{VALUE}==={json.dumps(PAGES + 'clicks')}", 20)
    check("its URL opens in a new tab in the window used last", True)
    app.cmd("window", 2)
    check("and not in the other window", app.js(f"{ROWS}") == 1)

    # Closing the second window's last tab closes it, and the app goes on.
    app.cmd("key", "cmd+w")
    deadline = time.time() + 10
    while len(windows()) > 1 and time.time() < deadline:
        time.sleep(0.05)
    check("closing a window's last tab closes it", [w["id"] for w in windows()] == [1], windows())
    app.cmd("window", 1)
    check("the other window goes on with its tabs", app.js(f"{ROWS}") == 2)

    # Closing the last window quits.
    app.cmd("key", "cmd+shift+w")
    try:
        code = app.proc.wait(timeout=20)
    except subprocess.TimeoutExpired:
        code = None
    check("closing the last window quits, cleanly", code == 0, code)
    App.running.remove(app)


def popup_checks():
    """Pop-ups (docs/site-features.md, Pop-ups): with the site's Pop-ups at Block, as every
    site starts, a tab a page opens with no tap first closes as it opens, its page never asked,
    and the address field counts it; one a real click opens, opens. The site panel's Open it
    once opens the blocked one beside, and its Pop-ups set to Allow lets the next one open.
    Pages opened every window.open, so ads' pop-ups opened over what was read."""
    profile = tempfile.mkdtemp(prefix="pb-popups-")
    app = App(profile)
    count = "document.querySelector('.popups')?.getAttribute('aria-label')||''"
    untapped = "127.0.0.1/popped-untapped"

    def shell_press(selector_js, what):
        """Presses a control of the shell, found by selector_js, with a real click."""
        at = app.js(f"(()=>{{const b={selector_js};const r=b&&b.getBoundingClientRect();return r?[r.x+r.width/2,r.y+r.height/2]:null}})()")
        if at:
            click_at(app, *at, what)
        return bool(at)

    by_text = lambda word: f"[...document.querySelectorAll('button')].find(b=>b.textContent.trim()==={json.dumps(word)})"

    Pages.seen.clear()
    visit(app, PAGES + "popups")
    try:
        app.wait(f"{count}==='1 pop-up blocked'", 10)
        counted = True
    except TimeoutError:
        counted = False
    time.sleep(0.5)
    check("a pop-up a page opens with no tap closes as it opens, its page never asked, and the address field counts it",
          counted and app.js(ROWS) == 1 and untapped not in Pages.seen, (app.js(count), app.js(ROWS), Pages.seen[-4:]))

    page_click(app, "#tap")
    try:
        app.wait(f"{ROWS}===2", 10)
        opened = True
    except TimeoutError:
        opened = False
    deadline = time.time() + 10
    while opened and "127.0.0.1/popped-tapped" not in Pages.seen and time.time() < deadline:
        time.sleep(0.05)
    check("a tab a real click opens, opens", opened and "127.0.0.1/popped-tapped" in Pages.seen, (app.js(ROWS), Pages.seen[-4:]))
    if opened:
        app.cmd("key", "cmd+w")
        app.wait(f"{ROWS}===1")

    shell_press("document.querySelector('.popups')", "the pop-up count")
    try:
        app.wait(f"!!{by_text('Open it')}", 5)
        shown = shell_press(by_text("Open it"), "Open it")
    except TimeoutError:
        shown = False
    try:
        app.wait(f"{ROWS}===2", 10)
        once = True
    except TimeoutError:
        once = False
    deadline = time.time() + 10
    while once and untapped not in Pages.seen and time.time() < deadline:
        time.sleep(0.05)
    check("the count opens the site panel, whose Open it opens the pop-up in a tab",
          shown and once and untapped in Pages.seen, (shown, app.js(ROWS), Pages.seen[-4:]))
    if once:
        app.cmd("key", "cmd+w")
        app.wait(f"{ROWS}===1")

    # The site's Pop-ups set to Allow in its panel, as a person sets it, and kept in
    # sites.json, which holds only what isn't the default, Block.
    visit(app, PAGES + "popups")
    app.wait(f"{count}==='1 pop-up blocked'", 10)
    shell_press("document.querySelector('.popups')", "the pop-up count")
    allow = "[...(document.querySelector('[role=radiogroup][aria-label=\"Pop-ups\"]')?.querySelectorAll('[role=radio]')||[])].find(b=>b.textContent.trim()==='Allow')"
    try:
        app.wait(f"!!{allow}", 5)
        shell_press(allow, "Pop-ups: Allow")
        found = True
    except TimeoutError:
        found = False
    origin = PAGES.rstrip("/")
    deadline = time.time() + 10
    kept = False
    while time.time() < deadline and not kept:
        try:
            kept = json.load(open(os.path.join(profile, "sites.json"))).get(origin, {}).get("popups") == "allow"
        except (OSError, ValueError):
            pass
        time.sleep(0.05)
    check("the site panel's Pop-ups set to Allow, Go keeps it for the site", found and kept, (found, kept))
    app.cmd("key", "escape")
    Pages.seen.clear()
    rows = app.js(ROWS)
    visit(app, PAGES + "popups-again")
    try:
        app.wait(f"{ROWS}==={rows + 1}", 10)
        allowed = True
    except TimeoutError:
        allowed = False
    # Its row shows a moment before its page's request reaches the test server.
    deadline = time.time() + 10
    while allowed and untapped not in Pages.seen and time.time() < deadline:
        time.sleep(0.05)
    check("with the site's Pop-ups at Allow, the pop-up opens", allowed and untapped in Pages.seen, (app.js(ROWS), Pages.seen[-4:]))
    app.close()


def leave_checks():
    """Closing a tab whose page has unsaved work asks first, as Chrome does: the page's
    "Leave site?" shows, Stay keeps the tab, and Leave closes it. The close went straight
    to the engine, so the tab and its work went without a word."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    card = "document.querySelector('[role=alertdialog]')"
    asked = f"{card}?.getAttribute('aria-label')==='Leave site?'"
    close = lambda: app.js("(chrome.send('shell',[JSON.stringify({t:'closeTab'})]),1)")

    def press(word):
        at = app.js(f"(()=>{{const b=[...({card}?.querySelectorAll('button')||[])].find(b=>b.textContent.trim()==={json.dumps(word)});"
                    "const r=b&&b.getBoundingClientRect();return r?[r.x+r.width/2,r.y+r.height/2]:null})()")
        if at:
            click_at(app, *at, word)
        return bool(at)

    visit(app, PAGES + "store")
    new_tab(app, PAGES + "unsaved")
    # A page's beforeunload asks only once a person has used it.
    page_click(app, "body")
    app.wait("document.title==='clicked'", 10, page=True)
    n = app.js(ROWS)
    close()
    try:
        app.wait(asked, 10)
        shown = True
    except TimeoutError:
        shown = False
    check("closing a tab whose page has unsaved work asks Leave site? first", shown, f"{app.js(ROWS)} of {n} tabs")
    words = app.js(f"[...({card}?.querySelectorAll('button')||[])].map(b=>b.textContent.trim())") or []
    stay = next((w for w in words if w != "Leave"), "")
    pressed = shown and press(stay)
    try:
        app.wait(f"!{card}", 10)
    except TimeoutError:
        pass
    time.sleep(1)
    check(f"and {stay or 'its other button'} keeps the tab, its page there", pressed and app.js(ROWS) == n and app.js("document.title", page=True) == "clicked",
          f"{app.js(ROWS)} of {n} tabs, buttons {words}")
    close()
    try:
        app.wait(asked, 10)
        left = press("Leave")
        app.wait(f"{ROWS}=={n - 1}", 10)
    except TimeoutError:
        left = False
    check("and Leave closes it", left and app.js(ROWS) == n - 1, f"{app.js(ROWS)} of {n} tabs")
    app.close()


def leave_behind_checks():
    """The x of a tab behind the one shown, its page with unsaved work, in Standard and in Curve:
    the tab comes to the front and asks. Stay keeps it, in front; Leave closes it, and the tab the
    person was in shows again. It asked behind the tab shown, so nothing was seen and the tab only
    stayed (docs/fragility.md). Leaves leave-behind-<shell>.png."""
    card = "document.querySelector('[role=alertdialog]')"
    for shell in ("pbshell", "arshell"):
        profile = tempfile.mkdtemp(prefix="pb-profile-")
        with open(os.path.join(profile, "prefs.json"), "w") as f:
            json.dump({"shell": shell}, f)
        app = App(profile)
        send = lambda msg: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")
        def shows(tab):
            """Whether the window comes to show this tab alone, the active one in the list too."""
            end = time.time() + 10
            while time.time() < end:
                active = app.js("+document.querySelector('[role=tab][aria-selected=true]')?.dataset.tab||0")
                if active == tab and [v["tab"] for v in json.loads(app.cmd("visible"))] == [tab]:
                    return True
                time.sleep(0.1)
            return False

        behind = open_in(app, "", PAGES + "unsaved")
        shows(behind)  # The page has loaded before the window shows it.
        # A page's beforeunload asks only once a person has used it.
        page_click(app, "body")
        app.wait("document.title==='clicked'", 10, page=True)
        front = open_in(app, "", PAGES + "store")
        row = f"[role=tab][data-tab='{behind}']"

        def close():
            """The row's own x, which shows as the pointer comes over the row."""
            app.cmd("move", *center(app, row))
            app.wait(f"document.querySelector({json.dumps(row)}).querySelector('button[aria-label^=Close]').offsetWidth>0", 5)
            click_at(app, *center(app, row + " button[aria-label^=Close]"), "the row's x")
            try:
                app.wait(f"{card}?.getAttribute('aria-label')==='Leave site?'", 10)
                return True
            except TimeoutError:
                return False

        def answer(word):
            x, y = app.js(f"(()=>{{const r=[...{card}.querySelectorAll('button')].find(b=>b.textContent.trim()==={json.dumps(word)}).getBoundingClientRect();"
                          "return [r.x+r.width/2,r.y+r.height/2]})()")
            click_at(app, x, y, word)
            app.wait(f"!{card}", 10)

        check(f"{shell}: the tab with unsaved work is behind another", shows(front))
        asked = close()
        check(f"{shell}: its x asks Leave site?, with the tab in front", asked and shows(behind), app.cmd("visible"))
        print(app.cmd("capture", os.path.join(OUT, f"leave-behind-{shell}.png")), flush=True)
        if asked:
            answer("Stay")
            time.sleep(1)
            check(f"{shell}: Stay keeps it, in front, its page there", shows(behind) and app.js("document.title", tab=behind) == "clicked")
            send({"t": "activateTab", "id": front})
            check(f"{shell}: and it goes behind again", shows(front))
            check(f"{shell}: its x asks again", close() and shows(behind), app.cmd("visible"))
            answer("Leave")
            app.wait(f"!document.querySelector({json.dumps(row)})", 10)
            check(f"{shell}: Leave closes it, and the tab before shows again", shows(front), app.cmd("visible"))
        app.close()


def leaving_checks():
    """Closing a window and quitting ask once when pages have unsaved work (docs/leave-site.md):
    the red button, Cmd+Q, and on the Mac the Dock's Quit. Each went at once and lost it. Stay
    keeps the pages as they were; the other answer goes, and no page asks again. A page that
    hangs can't hold a quit up, and with nothing to lose there is no question."""
    title = f"({LEAVING}?.getAttribute('aria-label')||'')"
    words = f"({LEAVING}?.innerText||'')"

    def asks(app, want):
        try:
            app.wait(f"{title}==={json.dumps(want)}", 10)
            return True
        except (TimeoutError, RuntimeError):
            return False

    def button(app, word):
        at = app.js(f"(()=>{{const b=[...({LEAVING}?.querySelectorAll('button')||[])].find(b=>b.textContent.trim()==={json.dumps(word)});"
                    "const r=b&&b.getBoundingClientRect();return r?[r.x+r.width/2,r.y+r.height/2]:null})()")
        if at:
            click_at(app, *at, word)
        return bool(at)

    def ends(app, wait=20):
        try:
            code = app.proc.wait(timeout=wait)
        except subprocess.TimeoutExpired:
            return "still running"
        App.running.remove(app)
        return code

    def used(app, path="unsaved"):
        # A page's beforeunload asks only once a person has used it.
        page_click(app, "body")
        app.wait("document.title==='clicked'", 10, page=True)

    ways = {"the close button": lambda app: app.cmd("close"), "Cmd+Q": lambda app: app.send("key", "cmd+q" if MAC else "ctrl+shift+q")}
    if not MAC:
        # The shell draws the window's buttons on Linux, so this is the one a person presses.
        ways["the shell's Close button"] = lambda app: click(app, "button[aria-label=Close][title=Close]")
    if MAC:
        ways["the Dock's Quit"] = lambda app: subprocess.run(["/usr/bin/osascript", "-l", "JavaScript", "-e", TERMINATE % app.pid], capture_output=True, timeout=20)
    for name, go in ways.items():
        app = App(tempfile.mkdtemp(prefix="pb-profile-"))
        visit(app, PAGES + "unsaved")
        used(app)
        new_tab(app, PAGES + "store")
        n = app.js(ROWS)
        go(app)
        shown = asks(app, "Quit Project B?")
        if name == "the Dock's Quit":
            # Its delegate alone can tell a logout from this, and something of ours once took its place.
            with open(os.path.join(OUT, "app.log"), errors="replace") as f:
                f.seek(LOG_FROM.get(f.name, 0))
                check("the app's own delegate is asked about the Dock's Quit", "delegate wasn't asked" not in f.read())
        said = app.js(words) if shown else ""
        check(f"{name} with unsaved work in a tab behind asks, naming the page", shown and "Changes on this page may not be saved:" in said and "clicked" in said, said)
        if not shown:
            if app.proc.poll() is None:
                app.close()
            else:
                App.running.remove(app)
            continue
        print(app.cmd("capture", os.path.join(OUT, f"leaving-{name.replace(' ', '-').replace(chr(39), '')}.png")), flush=True)
        ring = app.js(f"document.activeElement?.textContent.trim()")
        check(f"{name}: Stay has the keyboard", ring == "Stay", ring)
        app.cmd("key", "enter")
        try:
            app.wait(f"!{LEAVING}", 10)
        except TimeoutError:
            pass
        time.sleep(1)
        there = app.proc.poll() is None and app.js(ROWS) == n and app.js("document.title", page=True) == "clicked"
        check(f"{name}: Return stays, every tab there and the page with the work shown, as it was", there, app.proc.poll())
        go(app)
        again = asks(app, "Quit Project B?") and button(app, "Quit")
        code = ends(app)
        check(f"{name}: Quit ends the app, and no page asks again", again and code == 0, code)
        if code == "still running":
            app.close()

    # A page that hangs in its beforeunload: the quit goes on without it.
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    visit(app, PAGES + "unsaved")
    used(app)
    app.js("(onbeforeunload=()=>{for(;;);},1)", page=True)
    start = time.time()
    app.send("key", "cmd+q" if MAC else "ctrl+shift+q")
    code = ends(app)
    check("a page that hangs doesn't hold a quit up", code == 0 and time.time() - start < 15, (code, round(time.time() - start, 1)))
    if code == "still running":
        app.close()

    # Two windows, each with unsaved work: a quit names both pages in one question, and Cmd+Q
    # again with it up is nothing; closing one window asks about its own page alone.
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    visit(app, PAGES + "unsaved")
    used(app)
    app.cmd("key", "cmd+n" if MAC else "ctrl+n")
    windows = lambda: json.loads(app.cmd("windows"))

    def left(n):
        deadline = time.time() + 10
        while len(windows()) != n and time.time() < deadline:
            time.sleep(0.1)
        return len(windows()) == n

    def questions():
        """How many windows show the question, each window looked at in turn."""
        n = 0
        for w in windows():
            app.cmd("window", w["id"])
            n += bool(app.js(f"!!{LEAVING}"))
        return n

    left(2)
    app.cmd("window", 2)
    app.wait("!!document.querySelector('input')", 30)
    visit(app, PAGES + "unsaved")
    used(app)
    app.send("key", "cmd+q" if MAC else "ctrl+shift+q")
    app.send("key", "cmd+q" if MAC else "ctrl+shift+q")
    shown = asks(app, "Quit Project B?")
    said = app.js(words) if shown else ""
    check("a quit with unsaved work in two windows names both pages", "Changes on these pages may not be saved:" in said and said.count("clicked") == 2, said)
    time.sleep(1)
    check("Cmd+Q pressed twice asks once and quits nothing", app.proc.poll() is None and questions() == 1, app.proc.poll())
    app.cmd("window", 2)
    app.cmd("key", "escape")
    time.sleep(1)
    check("and Escape takes that question away, both windows there", questions() == 0 and len(windows()) == 2, windows())
    app.cmd("window", 1)
    app.cmd("close")
    shown = asks(app, "Close this window?")
    said = app.js(words) if shown else ""
    check("closing one of two windows asks about its own page", "Changes on this page may not be saved:" in said and said.count("clicked") == 1, said)
    if shown:
        button(app, "Close window")
    check("Close window closes it, and the app goes on", left(1) and app.proc.poll() is None, windows())
    # The driver still points at the window that went: it says so, where it took the app with it.
    try:
        said = app.js("1")
    except (RuntimeError, TimeoutError) as e:
        said = str(e)
    check("the driver says a window has gone, and the app goes on", "no window" in str(said) and app.proc.poll() is None, said)
    app.cmd("window", 2)
    app.close()


def last_tab_checks():
    """A window always has a tab: it opens on a new tab, which loads nothing, with Standard's
    command box where the page goes; an address typed in the field loads in it. Closing a
    window's last tab closes it, which for the last window ends the app."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    # An address typed in the field loads in the new tab, whose page shows, and the box goes.
    holds(app, BOX_FOCUSED, 10)
    focus_bar(app)
    app.cmd("type", PAGES)
    app.wait(f"{VALUE}==={json.dumps(PAGES)}")
    app.cmd("key", "enter")
    deadline = time.time() + 10
    while not (json.loads(app.cmd("visible")) and not app.js(f"!!{BOX}")) and time.time() < deadline:
        time.sleep(0.05)
    check("an address typed in the field of the new tab loads it there, and the box goes",
          bool(json.loads(app.cmd("visible"))) and not app.js(f"!!{BOX}") and app.js(ROWS) == 1, (app.cmd("visible"), app.js(f"!!{BOX}"), app.js(ROWS)))
    print(app.cmd("capture", os.path.join(OUT, "empty-field-opens.png")), flush=True)
    app.cmd("key", "cmd+w")
    try:
        code = app.proc.wait(timeout=20)
    except subprocess.TimeoutExpired:
        code = None
    check("Cmd+W on the last tab closes the window, which ends the app, cleanly", code == 0, code)
    if code is None:
        app.close()
    else:
        App.running.remove(app)


def tab_strip_checks():
    """Standard with the tabs on top and more of them than fit: the strip scrolls, and what the
    window drags by follows what shows. A click on a tab scrolled into view and on New Tab
    lands, and the empty strip after New Tab moves the window. The scroll here is by script; a
    trackpad's needs a person's desktop (deskrig scroll)."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    first = from_box(app, PAGES)
    click(app, "[aria-label='Tabs on top']")
    app.wait("!!document.querySelector('.strip')", 5)
    for i in range(29):
        app.cmd("opentab", "", PAGES + f"?{i}")
    app.wait(f"{ROWS}===30", 30)
    tabs = "document.querySelector('.strip [role=tablist]')"
    whole = lambda sel: app.js("(()=>{const e=document.querySelector(%s),l=%s;if(!e)return null;const r=e.getBoundingClientRect(),b=l.getBoundingClientRect();return r.left>=b.left-1&&r.right<=b.right+1})()" % (json.dumps(sel), tabs))
    app.wait(f"{tabs}.scrollWidth>{tabs}.clientWidth", 5)
    selected = "[role=tab][aria-selected=true]"
    check("thirty tabs on top are more than fit, and the active one, just opened, is whole in view", whole(selected) and app.js(f"{tabs}.scrollLeft") > 0, app.js(f"{tabs}.scrollLeft"))
    # Near New Tab's bottom, not its middle: macOS leaves a 26-point square at each top corner
    # of the window out of what it drags by itself, and with this many tabs the empty strip is
    # mostly under it. A press there moves the window all the same, by the frame. On Linux the
    # window's own buttons end the strip, so the empty part ends where they start.
    end = lambda: app.js("(()=>{const n=document.querySelector('.strip .new-tab').getBoundingClientRect(),b=document.querySelector('.strip .window-buttons');return [n.right,b?b.getBoundingClientRect().left:innerWidth,n.bottom-4]})()")
    right, empty_end, y = end()
    empty_x = (right + empty_end) / 2
    check("New Tab is in the window, with empty strip after it", right < empty_end - 4, (right, empty_end))
    # The regions reach the window a frame after the shell draws.
    time.sleep(0.3)
    check("the empty strip after New Tab is the frame's", app.cmd("hit", empty_x, y) == "frame", app.cmd("hit", empty_x, y))
    check("and a drag from it moves the window", moves_window(app, empty_x, y), why_not(app, empty_x, y))
    x, ty = center(app, selected)
    check("a drag from a tab doesn't", app.cmd("hit", x, ty) == "shell" and not moves_window(app, x, ty), (app.cmd("hit", x, ty), why_not(app, x, ty)))

    # Back to the start, by hand: the tabs that were out of view take the click.
    app.js(f"({tabs}.scrollLeft=0,1)")
    app.wait(f"{tabs}.scrollLeft===0", 5)
    time.sleep(0.3)
    row = f'[role=tab][data-tab="{first}"]'
    check("scrolled back, the first tab shows whole and the active one doesn't", whole(row) and not whole(selected), (whole(row), whole(selected)))
    check("the empty strip still moves the window", moves_window(app, empty_x, y), why_not(app, empty_x, y))
    click(app, row)
    app.wait(f"document.querySelector({json.dumps(row)}).getAttribute('aria-selected')==='true'", 5)
    check("a click on it makes it active", True)
    print(app.cmd("capture", os.path.join(OUT, "tab-strip.png")), flush=True)
    click(app, ".strip .new-tab")
    app.wait(f"{ROWS}===31", 5)
    app.wait(f"{tabs}.scrollLeft>0", 5)
    time.sleep(0.3)
    check("a click on New Tab opens one, whole in view", whole(selected), app.js(f"{tabs}.scrollLeft"))
    app.close()


# The pins with no tab open, in the sidebar or the strip: each one's name, whether its icon is
# drawn, and its letter.
CLOSED_PINS = ("[...document.querySelectorAll('[data-pin]:not([role=tab])')].map(e=>{const i=e.querySelector('img'),l=e.querySelector('.letter'),n=e.querySelector('.title, .label');"
               "return [n?n.innerText.trim():e.title,!!i&&i.naturalWidth>0&&i.src.startsWith('data:image/'),l?l.innerText.trim():'']})")


def pin_checks():
    """Pinned tabs closed: their pins keep the page's title and its icon, one whose page has
    none having its site's letter, over a restart too, in Standard and in Curve. In Standard
    with the tabs on top a pin is its icon alone, 36px wide; a click opens its tab, and its
    menu closes and unpins it."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    send = lambda msg: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")
    address = PAGES.rstrip("/") + "/to-pin"
    tab = lambda url=address: next((t for t in tabs_of(app)["tabs"] if t["url"] == url), {})
    from_box(app, address)
    comes_true(lambda: tab().get("title") == "Kept page" and tab().get("favicon"))
    send({"t": "run", "text": "tab.pin"})
    check("a page with a title and an icon is pinned", bool(comes_true(lambda: tab().get("pin"))), tab())
    app.cmd("opentab", "", PAGES)
    plain = comes_true(lambda: tab(PAGES).get("title"))
    send({"t": "pinTab", "id": tab(PAGES)["id"]})
    check("and one with no icon", bool(comes_true(lambda: tab(PAGES).get("pin"))) and not tab(PAGES).get("favicon"), tab(PAGES))
    app.cmd("opentab", "", PAGES + "?other")
    app.wait(f"{ROWS}===3", 10)
    for url in (address, PAGES):
        send({"t": "closeTab", "id": tab(url)["id"]})
    # The site is 127.0.0.1, so its letter is 1.
    want = [["Kept page", True, ""], [plain, False, "1"]]

    def kept(name):
        check(name, bool(comes_true(lambda: app.js(CLOSED_PINS) == want)), app.js(CLOSED_PINS))

    kept("their tabs closed, the pins keep their titles, the icon, and the letter for the one with none")
    app.cmd("capture", os.path.join(OUT, "pins-closed-standard.png"))
    click(app, "[aria-label='Tabs on top']")
    app.wait("!!document.querySelector('.strip')", 5)
    kept("with the tabs on top too")
    app.close()

    def use(shell):
        path = os.path.join(profile, "prefs.json")
        with open(path) as f:
            prefs = json.load(f)
        with open(path, "w") as f:
            json.dump({**prefs, "shell": shell}, f)
        return App(profile)

    app = use("arshell")
    kept("after a restart Curve has them all")
    app.cmd("capture", os.path.join(OUT, "pins-closed-curve.png"))
    app.close()
    app = use("pbshell")
    app.wait("!!document.querySelector('.strip')", 10)
    kept("and after another so has Standard's strip")
    pins = "[...document.querySelectorAll('.strip .tab.pinned')]"
    sizes = f"{pins}.map(e=>[Math.round(e.getBoundingClientRect().width),e.innerText.trim()])"
    check("there a pin is its icon or its letter alone, 36px wide", app.js(sizes) == [[36, ""], [36, "1"]], app.js(sizes))
    app.cmd("capture", os.path.join(OUT, "pins-closed-strip.png"))
    # The regions reach the window a frame after the shell draws.
    time.sleep(0.3)
    click(app, ".strip .tab.pinned")
    opened = comes_true(lambda: tab().get("pin") and tab().get("title") == "Kept page" and tabs_of(app)["active"] == tab()["id"])
    check("a click on one opens its tab, the active one, as wide as before", bool(opened) and app.js(sizes)[0] == [36, ""], (tab(), app.js(sizes)))
    app.cmd("capture", os.path.join(OUT, "pin-open-strip.png"))

    def choose(title):
        app.js(f"({pins}[0].dispatchEvent(new MouseEvent('contextmenu',{{bubbles:true,cancelable:true,clientX:120,clientY:20}})),1)")
        app.wait(f"(b=>b&&(b.click(),1))([...document.querySelectorAll('[role=menuitem]')].find(b=>b.textContent.trim().startsWith({json.dumps(title)})))")

    choose("Close Tab")
    kept("Close Tab in its menu closes the tab and keeps the pin")
    choose("Unpin")
    check("Unpin removes it, and leaves the other", bool(comes_true(lambda: app.js(CLOSED_PINS) == want[1:])), app.js(CLOSED_PINS))
    app.close()


def move_checks():
    """A tab moving to another window keeps its id and its page: nothing reloads, a form
    keeps what was typed, a timer goes on, and the window it arrives in shows it. A tab can
    move into a new window of its own, and a window whose last tab leaves closes. The move
    is Go's, asked for through our own DevTools command."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    windows = lambda: json.loads(app.cmd("windows"))
    move = lambda tab, window: json.loads(app.cmd("projectb", "moveTab", json.dumps({"tab": tab, "window": window, "index": 0})))
    # A window opens on a new tab: the first window's loads what is typed in its address
    # field, the driver opens another, and the second window's new tab loads what its
    # command box takes.
    visit(app, "data:text/html,<title>Kept</title><input id=f><script>n=0;setInterval(()=>n++,20)</script>")
    moved = tabs_of(app)["active"]
    app.js("document.getElementById('f').value='typed';window.kept=42", page=True)
    stays = open_in(app, "", PAGES)
    app.wait(f"{ROWS}===2")
    app.cmd("key", "cmd+n")
    deadline = time.time() + 10
    while len(windows()) < 2 and time.time() < deadline:
        time.sleep(0.05)
    app.cmd("window", 2)
    own = from_box(app, PAGES + "own")
    app.cmd("window", 1)

    move(moved, 2)
    deadline = time.time() + 10
    while moved not in windows()[1]["tabs"] and time.time() < deadline:
        time.sleep(0.05)
    check("a tab moved to another window shows there", [w["tabs"] for w in windows()] == [[stays], [moved]], windows())
    kept = json.loads(app.cmd("evaltab", moved, "[window.kept, document.getElementById('f').value, n]"))
    check("its page didn't reload: what the page and the form held is there", kept[:2] == [42, "typed"], kept)
    deadline = time.time() + 5
    later = kept[2]
    while later <= kept[2] and time.time() < deadline:
        later = json.loads(app.cmd("evaltab", moved, "n"))
    check("and it goes on running", later > kept[2], (kept[2], later))
    app.cmd("window", 2)
    visible = json.loads(app.cmd("visible"))
    check("the window it arrived in shows its view and tells it it is shown",
          [(v["tab"], v["hidden"], v["shown"]) for v in visible] == [(moved, False, True)], visible)
    check("both shells list their tabs: two in the window it arrived in, the moved one active",
          app.js(f"{ROWS}") == 2 and app.js(ACTIVE_ROW_TITLE) == "Kept", app.js(ACTIVE_ROW_TITLE))
    app.cmd("window", 1)
    check("and one in the window it left", app.js(f"{ROWS}") == 1)

    # Into a new window of its own, which starts with it and no tab of its own.
    move(own, 0)
    deadline = time.time() + 10
    while [w["tabs"] for w in windows()][2:] != [[own]] and time.time() < deadline:
        time.sleep(0.05)
    check("a tab moved into a new window is that window's only tab", [w["tabs"] for w in windows()][2:] == [[own]] and
          [w["id"] for w in windows()] == [1, 2, 3], windows())

    # The first window's last tab leaves, and it closes.
    move(stays, 3)
    deadline = time.time() + 10
    while len(windows()) > 2 and time.time() < deadline:
        time.sleep(0.05)
    check("a window whose last tab moves away closes", [w["id"] for w in windows()] == [2, 3], windows())
    app.cmd("window", 2)
    press_quit(app)
    check("Cmd+Q ends the app with both windows, cleanly", app.proc.wait(timeout=20) == 0)
    App.running.remove(app)


def bounds_checks():
    """Go puts a window's frame where it is asked, and reads back where it is, as the engine
    reports it."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    want = {"x": 200, "y": 150, "w": 900, "h": 600}
    app.cmd("projectb", "setWindowBounds", json.dumps({"window": 1, "bounds": want}))
    frame = json.loads(app.cmd("windows"))[0]["frame"]
    check("a window's frame goes where Go asks", frame == [200, 150, 900, 600], frame)
    deadline = time.time() + 10
    seen = None
    while seen != want and time.time() < deadline:
        seen = json.loads(app.cmd("projectb", "getWindows", "{}"))["result"]["windows"][0]["bounds"]
    check("and Go reads back where it is", seen == want, seen)
    app.close()


def profile_checks():
    """The start chooses the profile in Go, from the list in a root of its own here: a first
    start makes the list holding Personal in default, from the Personal template, a listed profile is named by its id,
    and --user-data-dir is a folder used as it is, which never enters the list."""
    root = tempfile.mkdtemp(prefix="pb-root-")
    listed = lambda: json.load(open(os.path.join(root, "profiles.json")))["profiles"]
    app = App(None, [f"--root={root}"])
    app.wait("!!document.querySelector('input')", 30)
    first = listed()
    check("a first start makes the list holding Personal, in default",
          [(p["id"], p["name"]) for p in first] == [("default", "Personal")], first)
    check("and runs on that folder", os.path.exists(os.path.join(root, "default", "timeline.log")), os.listdir(root))
    made = json.load(open(os.path.join(root, "default", "prefs.json")))
    check("made from the Personal template: its prefs are Personal's, and the list says so",
          made == json.load(open(os.path.join(ROOT, "core/commands/templates/profile/personal.json")))["prefs"] and first[0]["template"] == "Personal", (made, first))
    check("the list records when the profile was used last", first[0].get("lastUsed", "") != "", first)
    started = subprocess.run([BIN, f"--root={root}", "--profile=default", PAGES + "clicks"], timeout=60, capture_output=True)
    check("a start naming the running profile by its id hands over and exits", started.returncode == 0, started.returncode)
    # The URL's tab opens beside the new tab the window started on.
    app.wait(f"{ROWS}===2&&{VALUE}==={json.dumps(PAGES + 'clicks')}", 20)
    check("and its URL opens in the running copy", True)
    app.close()
    started = subprocess.run([BIN, f"--root={root}", "--profile=nobody"], timeout=60, capture_output=True, text=True)
    check("a profile that isn't listed is refused", started.returncode == 1 and "no profile \"nobody\"" in started.stderr, (started.returncode, started.stderr[-300:]))
    other = tempfile.mkdtemp(prefix="pb-root-")
    app = App(tempfile.mkdtemp(prefix="pb-profile-"), [f"--root={other}"])
    app.wait("!!document.querySelector('input')", 30)
    check("a folder named with --user-data-dir leaves the root alone", os.listdir(other) == [], os.listdir(other))
    app.close()


def add_work_profile(root):
    """Lists a second profile, work, made from the Work template, as New Profile makes one."""
    path = os.path.join(root, "profiles.json")
    listed = json.load(open(path))
    listed["profiles"].append({"id": "work", "name": "Work", "color": "#5b7fd6", "template": "Work"})
    with open(path, "w") as f:
        json.dump(listed, f)
    os.makedirs(os.path.join(root, "work"))
    with open(os.path.join(root, "work", "prefs.json"), "w") as f:
        json.dump({"tabLayout": "horizontal", "frameColor": "#5b7fd6", "theme": "system"}, f)


def copies_on(root, profile):
    """The pids of the copies running on a listed profile of root that the app started,
    not the driver."""
    out = subprocess.run(["pgrep", "-f", "--", f"--root={root} --profile={profile}"], capture_output=True, text=True).stdout
    return [p for p in out.split() if int(p) not in {a.pid for a in App.running}]


def copies_checks():
    """Two copies on two profiles of one root: each is an app of its own, with its profile's
    colour in a dot on its Dock icon. The Profiles menu in each lists both, with a tick on its
    own. Choosing a running profile starts a copy that hands over to it; choosing a stopped
    one starts it. Quit ends one profile's copy only."""
    root = tempfile.mkdtemp(prefix="pb-root-")
    a = App(None, [f"--root={root}"])
    a.wait("!!document.querySelector('input')", 30)
    add_work_profile(root)
    b = App(None, [f"--root={root}", "--profile=work"])
    b.wait("!!document.querySelector('input')", 30)
    check("two profiles run at once, each in a copy of its own", a.proc.poll() is None and b.proc.poll() is None and a.pid != b.pid)
    # On a desktop the copy started second came to the front, and the OS took the key
    # window from the first. The driver holds the first's key, as a click on it makes it,
    # so a click in its address bar still gives its shell the keyboard.
    try:
        focus_bar(a)
        check("a click in the address bar of the copy behind gives it the keyboard", True)
    except TimeoutError as e:
        check("a click in the address bar of the copy behind gives it the keyboard", False, e)
    # Personal has no colour picked, so its icon has no dot: where it would be shows the
    # icon's own artwork, as the picker's does.
    check_mac("each copy's Dock icon has a dot in its profile's colour, and none with no colour", b.cmd("dockdot") == "#5b7fd6" and a.cmd("dockdot") != "#5b7fd6", (a.cmd("dockdot"), b.cmd("dockdot")))
    shown = lambda app: [(i["title"], i["checked"]) for m in json.loads(app.cmd("menu")) if m["title"] == "Profiles" for i in m["items"] if i != "-"]
    check("the Profiles menu lists both, with a tick on this one", shown(a) == [("Personal", True), ("Work", False), ("Profiles…", False)] and shown(b) == [("Personal", False), ("Work", True), ("Profiles…", False)], (shown(a), shown(b)))
    handed = lambda: [e for e in json.loads(b.cmd("timeline"))["result"]["entries"] if "handed over" in e.get("text", "")]
    before = len(handed())
    check("choosing Work in the other copy's menu works", a.cmd("choosemenu", "Profiles", "Work") == "ok")
    deadline = time.time() + 30
    while len(handed()) == before and time.time() < deadline:
        time.sleep(0.1)
    check("it starts a copy on Work, which hands over to the copy running there", len(handed()) == before + 1, handed())
    while len(copies_on(root, "work")) > 0 and time.time() < deadline:
        time.sleep(0.1)
    check("and that copy quits", copies_on(root, "work") == [], copies_on(root, "work"))
    b.close()
    a.cmd("choosemenu", "Profiles", "Work")
    deadline = time.time() + 30
    while not copies_on(root, "work") and time.time() < deadline:
        time.sleep(0.1)
    started = copies_on(root, "work")
    check("choosing a profile that isn't running starts a copy on it", len(started) == 1, started)
    for pid in started:
        os.kill(int(pid), signal.SIGTERM)
    while copies_on(root, "work") and time.time() < deadline:
        time.sleep(0.1)
    b = App(None, [f"--root={root}", "--profile=work"])
    b.wait("!!document.querySelector('input')", 30)
    press_quit(a)
    check("Quit ends this profile's copy only", a.proc.wait(timeout=20) == 0 and b.proc.poll() is None)
    App.running.remove(a)
    b.close()


def picker_checks():
    """A copy started to pick shows the picker page in one window, with the plain Dock icon.
    Choosing a profile opens it in a copy of its own, which hands over to the copy already
    running there, if any, and the picker copy quits. New Profile makes one from a template
    and opens it the same way. Profiles… in the menu starts a picker copy, and the start
    shows the picker by itself when no profile was used yet."""
    root = tempfile.mkdtemp(prefix="pb-root-")
    first = App(None, [f"--root={root}"])
    first.wait("!!document.querySelector('input')", 30)
    first.close()
    listed = lambda: json.load(open(os.path.join(root, "profiles.json")))["profiles"]
    rows = "[...document.querySelectorAll('.row')].map(r => r.textContent.trim())"

    def started_on(profile):
        """Waits for the copy a picker started on profile, and gives its pids."""
        deadline = time.time() + 30
        while not copies_on(root, profile) and time.time() < deadline:
            time.sleep(0.1)
        return copies_on(root, profile)

    def stop(pids, profile):
        for pid in pids:
            os.kill(int(pid), signal.SIGTERM)
        deadline = time.time() + 30
        while copies_on(root, profile) and time.time() < deadline:
            time.sleep(0.1)

    picker = App(None, [f"--root={root}", "--picker"])
    picker.wait(f"{rows}.length===1", 30)
    check("a copy started to pick shows the picker page", picker.js("location.href") == "chrome://picker/" and picker.js(rows) == ["Personal"], picker.js("location.href"))
    plain = picker.cmd("dockdot")
    check_mac("its Dock icon has no profile's dot", plain != "#5b7fd6", plain)
    used = listed()[0]["lastUsed"]
    # Watched from the click, while the picker copy quits, not only after: a look made after
    # that alone saw no copy at all in 1 run of gate-vs's 4, under load.
    seen, watching = set(), threading.Event()
    def watch():
        while not watching.is_set():
            seen.update(copies_on(root, "default"))
            time.sleep(0.05)
    watcher = threading.Thread(target=watch, daemon=True)
    watcher.start()
    picker.js("document.querySelector('.row').click(), 1")
    check("choosing a profile quits the picker copy", picker.proc.wait(timeout=30) == 0)
    App.running.remove(picker)
    deadline = time.time() + 30
    while not seen and time.time() < deadline:
        time.sleep(0.1)
    watching.set()
    watcher.join()
    opened = copies_on(root, "default")
    if "--no-sandbox" in ARGS:
        # The copy the picker starts has only its profile's switches, not the run's, and
        # Linux's headless container can't start one without --no-sandbox: it ends at once,
        # and even watched from the click it was seen in 2 runs of 3 only.
        print("skip and opens the profile in a copy of its own (the app-started copy misses --no-sandbox in the container)", flush=True)
        print("skip which starts on it: the list says it was used now (the app-started copy misses --no-sandbox in the container)", flush=True)
    else:
        check("and opens the profile in a copy of its own", len(seen) == 1, sorted(seen))
        deadline = time.time() + 30
        while listed()[0]["lastUsed"] == used and time.time() < deadline:
            time.sleep(0.1)
        check("which starts on it: the list says it was used now", listed()[0]["lastUsed"] != used, (used, listed()[0]["lastUsed"]))
    stop(opened, "default")

    app = App(None, [f"--root={root}", "--profile=default"])
    app.wait("!!document.querySelector('input')", 30)
    profiles_menu = [(i["title"], i["checked"]) for m in json.loads(app.cmd("menu")) if m["title"] == "Profiles" for i in m["items"] if i != "-"]
    check("a profile's Profiles menu has Profiles… under the list", profiles_menu == [("Personal", True), ("Profiles…", False)], profiles_menu)
    handed = lambda: [e for e in json.loads(app.cmd("timeline"))["result"]["entries"] if "handed over" in e.get("text", "")]
    before = len(handed())
    other = App(None, [f"--root={root}", "--picker"])
    other.wait(f"{rows}.length===1", 30)
    other.js("document.querySelector('.row').click(), 1")
    check("choosing a profile a copy runs on quits the picker copy", other.proc.wait(timeout=30) == 0)
    App.running.remove(other)
    deadline = time.time() + 30
    while len(handed()) == before and time.time() < deadline:
        time.sleep(0.1)
    check("and the copy it started hands over to the running one", len(handed()) == before + 1, handed())

    made = App(None, [f"--root={root}", "--picker"])
    made.wait(f"{rows}.length===1", 30)
    made.js("[...document.querySelectorAll('button')].find(b => b.textContent.trim()==='New Profile').click(), 1")
    made.wait("!!document.querySelector('select')")
    made.js("(() => { const i = document.querySelector('input[aria-label=Name]'); i.value = 'Office'; i.dispatchEvent(new Event('input')); const s = document.querySelector('select'); s.value = 'Work'; s.dispatchEvent(new Event('change')); return 1 })()")
    made.js("document.querySelector('form').requestSubmit(), 1")
    check("New Profile quits the picker copy", made.proc.wait(timeout=30) == 0)
    App.running.remove(made)
    office = [p for p in listed() if p["name"] == "Office"]
    check("having made the profile from the template", len(office) == 1 and office[0]["template"] == "Work" and office[0]["color"] == "#5b7fd6", listed())
    opened = started_on(office[0]["id"]) if office else []
    if "--no-sandbox" in ARGS:
        # The same copy as above, which can't stay up in the container: gate-bl's saw none.
        print("skip and opened it in a copy of its own (the app-started copy misses --no-sandbox in the container)", flush=True)
    else:
        check("and opened it in a copy of its own", len(opened) == 1, opened)
    stop(opened, office[0]["id"] if office else "")

    check("Profiles… in the menu works", app.cmd("choosemenu", "Profiles", "Profiles…") == "ok")
    deadline = time.time() + 30
    while not copies_picking(root) and time.time() < deadline:
        time.sleep(0.1)
    picking = copies_picking(root)
    if "--no-sandbox" in ARGS:
        # Started by the app too, with no --no-sandbox, so the same as above.
        print("skip and starts a copy that picks (the app-started copy misses --no-sandbox in the container)", flush=True)
    else:
        check("and starts a copy that picks", len(picking) == 1, picking)
    for pid in picking:
        os.kill(int(pid), signal.SIGTERM)
    while copies_picking(root) and time.time() < deadline:
        time.sleep(0.1)
    app.close()

    fresh = tempfile.mkdtemp(prefix="pb-root-")
    with open(os.path.join(fresh, "profiles.json"), "w") as f:
        json.dump({"profiles": [{"id": "default", "name": "Personal", "color": "#4f9e9e", "template": "Personal"}]}, f)
    app = App(None, [f"--root={fresh}"])
    app.wait(f"{rows}.length===1", 30)
    check("with no profile named and none used yet, the start shows the picker", app.js("location.href") == "chrome://picker/")
    press_quit(app)
    check("and Quit there ends it, cleanly", app.proc.wait(timeout=20) == 0)
    App.running.remove(app)


def copies_picking(root):
    """The pids of the picker copies on root that the app started, not the driver."""
    out = subprocess.run(["pgrep", "-f", "--", f"--root={root} --picker"], capture_output=True, text=True).stdout
    return [p for p in out.split() if int(p) not in {a.pid for a in App.running}]


def relaunch_checks():
    """Relaunch to update, with copies on two profiles of one root and a picker copy: every
    copy reads the release staged in the root's update folder and offers it; relaunching
    one tells the others to quit, the picker among them, swaps the installed app once they
    have ended, and starts each profile that was running again on the new release. The
    installed app here is a clone of the one under test in a folder of the run's own, and
    the staged release is a bundle like the update tests' fixtures (core/update): an
    Info.plist and an executable that records how it was started. Automatic checks are off,
    so no copy asks the release manifest."""
    if not MAC:
        # Linux's Flatpak updates through its portal, checked on a desktop VM
        # (tools/linux/update_check.py).
        print("skip relaunch to update (the Mac's bundle)", flush=True)
        return
    if bundle_version() is None:
        check("relaunch to update needs the app in its bundle (PB_BIN)", False, BIN)
        return
    bundle = os.path.dirname(os.path.dirname(os.path.dirname(BIN)))
    installed = os.path.join(tempfile.mkdtemp(prefix="pb-installed-"), os.path.basename(bundle))
    subprocess.run(["cp", "-cR", bundle, installed], check=True)
    clone = os.path.join(installed, "Contents/MacOS", os.path.basename(BIN))
    root = tempfile.mkdtemp(prefix="pb-root-")
    started = os.path.join(root, "started")
    staged = os.path.join(root, "update/stage", os.path.basename(bundle))
    os.makedirs(os.path.join(staged, "Contents/MacOS"))
    with open(os.path.join(staged, "Contents/Info.plist"), "w") as f:
        f.write('<?xml version="1.0" encoding="UTF-8"?>\n<plist version="1.0"><dict>'
                "<key>CFBundleExecutable</key><string>project_b</string>"
                "<key>CFBundleShortVersionString</key><string>99.0.0</string></dict></plist>\n")
    with open(os.path.join(staged, "Contents/MacOS/project_b"), "w") as f:
        f.write(f"#!/bin/sh\necho \"$*\" >> '{started}'\n")
    os.chmod(os.path.join(staged, "Contents/MacOS/project_b"), 0o755)
    os.makedirs(os.path.join(root, "update/amarit"), exist_ok=True)
    with open(os.path.join(root, "update/amarit/settings.json"), "w") as f:
        json.dump({"auto_update": False}, f)

    a = App(None, [f"--root={root}"], clone)
    add_work_profile(root)
    b = App(None, [f"--root={root}", "--profile=work"], clone)
    picker = App(None, [f"--root={root}", "--picker"], clone)
    # A ready release's one-time notice (docs/updates.md), whose Relaunch is the bubble's.
    offer = "!!document.querySelector('.update-notice')?.textContent.includes('99.0.0 is ready')"
    check("each profile's copy offers the release staged in the root's update folder", bool(a.wait(offer, 20)) and bool(b.wait(offer, 20)))
    # The other profile has a page with unsaved work, and one of another site,
    # so in a process of its own, that hangs as it is asked: the restart must not wait for it
    # (docs/leave-site.md).
    visit(b, PAGES + "unsaved")
    page_click(b, "body")
    b.wait("document.title==='clicked'", 10, page=True)
    new_tab(b, PAGES.replace("127.0.0.1", "localhost") + "unsaved")
    page_click(b, "body")
    b.wait("document.title==='clicked'", 10, page=True)
    b.js("(onbeforeunload=()=>{for(;;);},1)", page=True)
    title = f"({LEAVING}?.getAttribute('aria-label')||'')"
    a.js("document.querySelector('.update-notice .primary').click(), 1")
    try:
        a.wait(f"{title}==='Relaunch Project B?'", 10)
        said = a.js(f"{LEAVING}.innerText")
    except (TimeoutError, RuntimeError):
        said = ""
    check("a relaunch asks first about the other profile's page with unsaved work, by its profile", "1 page in Work" in said, said)
    if said:
        a.js(f"([...{LEAVING}.querySelectorAll('button')].find(b=>b.textContent.trim()==='Stay').click(),1)")
        time.sleep(2)
        check("and Stay keeps every copy running", all(app.proc.poll() is None for app in (a, b, picker)), [app.proc.poll() for app in (a, b, picker)])
        a.js("(chrome.send('shell',[JSON.stringify({t:'relaunch'})]),1)")
        a.wait(f"{title}==='Relaunch Project B?'", 10)
        a.js(LEAVE)
    check("relaunching one tells the other profile's copy to quit", b.proc.wait(timeout=30) == 0)
    check("and the picker copy", picker.proc.wait(timeout=30) == 0)
    check("and the copy asked quits once they have ended", a.proc.wait(timeout=30) == 0)
    for app in (a, b, picker):
        App.running.remove(app)
    version = lambda app: re.search(r"CFBundleShortVersionString</key>\s*<string>([^<]+)", open(os.path.join(app, "Contents/Info.plist")).read()).group(1)
    check("the new release is in place, the previous one kept in the root's update folder",
          version(installed) == "99.0.0" and version(os.path.join(root, "update/previous", os.path.basename(bundle))) == bundle_version())
    deadline = time.time() + 30
    lines = lambda: sorted(open(started).read().splitlines()) if os.path.exists(started) else []
    while len(lines()) < 2 and time.time() < deadline:
        time.sleep(0.1)
    check("each profile that was running starts again on it, and the picker doesn't",
          lines() == [f"--root={root} --profile=default", f"--root={root} --profile=work"], lines())
    shutil.rmtree(os.path.dirname(installed))


STORE = PAGES + "store"


def open_in(app, workspace, url):
    """Opens url in a new tab in a workspace, by its id, as the driver can without Go's
    list, and returns Go's id for the tab once its page has loaded."""
    tab = int(app.cmd("opentab", workspace, url))
    app.wait(f"document.readyState==='complete'&&location.href==={json.dumps(url)}", tab=tab)
    return tab


def opened_by(app, opener, script):
    """Runs script in opener's page, which opens one tab on the store page in front, and
    returns Go's id for that tab once its page has loaded."""
    rows = app.js(ROWS)
    app.js(script, tab=opener, tapped=True)
    app.wait(f"{ROWS}==={rows + 1}")
    tab = max(t["id"] for t in json.loads(app.cmd("projectb", "getTabs", "{}"))["result"]["tabs"])
    app.wait("document.readyState==='complete'&&location.pathname==='/store'", tab=tab)
    return tab


def stored(app, tab):
    """The cookie and the local storage value the workspace checks set, as a tab's page
    sees them."""
    return app.js("[document.cookie, localStorage.getItem('w')]", tab=tab)


def databases(app, tab):
    """The names of the IndexedDB databases a tab's page sees."""
    app.js("indexedDB.databases().then(d=>document.title='databases:'+d.map(x=>x.name).join())", tab=tab)
    return app.wait("document.title.startsWith('databases:')&&document.title", tab=tab)[len("databases:"):]


def committed(app, tab, times=1):
    """Waits for a tab's page to have committed a navigation so many times, as the engine
    marks each on the timeline."""
    deadline = time.time() + 20
    while len([e for e in json.loads(app.cmd("timeline"))["result"]["entries"] if e.get("name") == "tab.committed" and e.get("text") == f"tab={tab}"]) < times:
        if time.time() > deadline:
            raise TimeoutError(f"tab {tab} never committed")
        time.sleep(0.05)


def attach(profile, url):
    """A DevTools connection to the page at url, through the port the app was started with."""
    port = open(os.path.join(profile, "DevToolsActivePort")).read().split()[0]
    target = next(t for t in json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list")) if t["type"] == "page" and t["url"] == url)
    return ws_open(target["webSocketDebuggerUrl"])[0]


def workspace_checks():
    """A workspace keeps its own cookies and site storage. What a page in workspace a sets,
    a cookie, a local storage value and an IndexedDB database, a second tab of a sees, and
    workspace b and Main, the profile's own storage, don't; a restart on the same profile
    keeps it. A tab a page in a opens is in a too: by window.open, with its opener or
    without, by a link opened in a new tab, and by a target=_blank or rel=noopener link,
    which content would put in the profile's own storage. The driver opens a tab in a
    workspace by its id, as Go does."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile, ["--remote-debugging-port=0"])
    a = open_in(app, "a", STORE)
    app.js("document.cookie='w=a; max-age=3600';localStorage.setItem('w','a');indexedDB.open('w').onsuccess=()=>document.title='stored'", tab=a)
    app.wait("document.title==='stored'", tab=a)
    second = open_in(app, "a", STORE)
    check("a second tab of a workspace sees its cookie and local storage", stored(app, second) == ["w=a", "a"], stored(app, second))
    b = open_in(app, "b", STORE)
    check("a tab of another workspace sees neither", stored(app, b) == ["", None], stored(app, b))
    # Main's is opened here, in the profile's own storage.
    main = open_in(app, "", STORE)
    check("nor does a tab of Main", stored(app, main) == ["", None], stored(app, main))
    check("an IndexedDB database made in a workspace is seen there, and not in another or Main",
          (databases(app, second), databases(app, b), databases(app, main)) == ("w", "", ""))
    # The blank page in a workspace tab, reached by every way but the one Go loads it by:
    # a reload, history, and DevTools. Content would stop the app on the next navigation
    # if it left the tab without a site there. Go reloads no blank tab, so DevTools does.
    reloaded = int(app.cmd("opentab", "a", "about:blank"))
    committed(app, reloaded)
    s = attach(profile, "about:blank")
    cdp(s, 1, "Page.reload")
    s.close()
    committed(app, reloaded, 2)
    visit(app, STORE)
    check("a workspace tab reloaded on the blank page goes on in the workspace", stored(app, reloaded) == ["w=a", "a"], stored(app, reloaded))
    went_back = int(app.cmd("opentab", "a", "about:blank"))
    committed(app, went_back)
    visit(app, STORE)
    # Cmd+[ and Cmd+] are the Mac's Back and Forward; elsewhere, as the shell's buttons send them.
    nav = lambda t: app.cmd("key", {"back": "cmd+[", "forward": "cmd+]"}[t]) if MAC else \
        app.js(f"chrome.send('shell', [{json.dumps(json.dumps({'t': t}))}]), 1")
    nav("back")
    app.wait("location.href==='about:blank'&&document.readyState==='complete'", tab=went_back)
    nav("forward")
    app.wait("location.pathname==='/store'&&document.readyState==='complete'", tab=went_back)
    check("so does one gone back to the blank page and forward again", stored(app, went_back) == ["w=a", "a"], stored(app, went_back))
    attached = open_in(app, "a", STORE + "?devtools")
    s = attach(profile, STORE + "?devtools")
    cdp(s, 1, "Page.navigate", {"url": "about:blank"})
    app.wait("location.href==='about:blank'&&document.readyState==='complete'", tab=attached)
    cdp(s, 2, "Page.navigate", {"url": STORE})
    app.wait("location.href===" + json.dumps(STORE) + "&&document.readyState==='complete'", tab=attached)
    s.close()
    check("and one DevTools takes to the blank page and on to another, with the app still running",
          app.proc.poll() is None and stored(app, attached) == ["w=a", "a"], stored(app, attached))
    popup = opened_by(app, a, f"window.open({json.dumps(STORE)})")
    check("a tab a page opens with window.open is in its workspace", stored(app, popup) == ["w=a", "a"], stored(app, popup))
    # A new tab's click is Cmd on the Mac and Ctrl elsewhere.
    new_tab_key = "metaKey" if MAC else "ctrlKey"
    linked = opened_by(app, a, "document.getElementById('link').dispatchEvent(new MouseEvent('click',{" + new_tab_key + ":true,bubbles:true,cancelable:true}))")
    check("so is a link it opens in a new tab", stored(app, linked) == ["w=a", "a"], stored(app, linked))
    blank = int(app.cmd("opentab", "a", "about:blank"))
    committed(app, blank)
    visit(app, STORE)
    check("a tab of a workspace on the blank page, as a new tab is, goes on in the workspace", stored(app, blank) == ["w=a", "a"], stored(app, blank))
    targeted = opened_by(app, a, "document.getElementById('blank').click()")
    check("and a target=_blank link's tab, which has no opener",
          stored(app, targeted) == ["w=a", "a"] and app.js("window.opener===null", tab=targeted), stored(app, targeted))
    check("whose session storage is its own, in the workspace",
          app.js("sessionStorage.setItem('s','b');sessionStorage.getItem('s')", tab=targeted) == "b" and app.js("sessionStorage.getItem('s')", tab=a) is None)
    noopener = opened_by(app, a, "document.getElementById('noopener').click()")
    check("and a rel=noopener link's", stored(app, noopener) == ["w=a", "a"], stored(app, noopener))
    severed = opened_by(app, a, f"window.open({json.dumps(STORE)},'','noopener')")
    check("and a tab window.open opens without its opener", stored(app, severed) == ["w=a", "a"], stored(app, severed))
    app.close()
    check("a workspace's storage is in the profile's folder", os.path.isdir(os.path.join(profile, "chromium/Storage/ext/workspace")))
    app = App(profile)
    check("a workspace's cookie and local storage are there after a restart", stored(app, open_in(app, "a", STORE)) == ["w=a", "a"])
    check("and still only there", stored(app, open_in(app, "b", STORE)) == ["", None])
    app.close()


def tabs_of(app):
    """Go's tabs and the active one, as ProjectB.getTabs answers."""
    return json.loads(app.cmd("projectb", "getTabs", "{}"))["result"]


def action_checks():
    """Each everyday action, run by its id or message as a menu, key or tab menu runs it, lands
    on a page with no error: Duplicate Tab once ended in ERR_BLOCKED_BY_CLIENT on the real
    engine while the mock engine passed it (docs/action-coverage.md). A tab landed is Go's
    tab, done loading, on the address wanted, not blocked, crashed or failed."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    with open(os.path.join(profile, "workspaces.json"), "w") as f:
        json.dump({"workspaces": [{"id": "0a1b2c3d", "name": "Work", "color": "#3470d0"}]}, f)
    app = App(profile, desktop=MAC)  # its F6 checks send real keys
    send = lambda msg: app.js(f"chrome.send('shell', [{json.dumps(json.dumps(msg))}]), 1")
    run = lambda action: send({"t": "run", "text": action})

    def tab(tid):
        return next((t for t in tabs_of(app)["tabs"] if t["id"] == tid), None)

    def landed(want_url, new_tab=None, before=None):
        """The active tab, or a new one, once on want_url and done, and what is wrong with it."""
        deadline = time.time() + 20
        while time.time() < deadline:
            r = tabs_of(app)
            t = tab(r["active"])
            if new_tab and before is not None and r["active"] in before:
                t = None
            if t and t["url"] == want_url and not t["loading"]:
                # Settled: Go sets a copy's address from the original before its own load, so a
                # blocked load shows only as its error, or a title that never comes
                # (Duplicate Tab's ERR_BLOCKED_BY_CLIENT, with an empty title).
                settle = time.time() + 10
                while time.time() < settle and not t.get("title") and not t.get("error") and not t.get("blocked"):
                    time.sleep(0.2)
                    t = tab(t["id"]) or t
                time.sleep(0.5)
                t = tab(t["id"]) or t
                bad = [k for k in ("blocked", "crashed") if t.get(k)] + ([t["error"] + " " + t.get("errorCode", "")] if t.get("error") else []) \
                    + ([] if t.get("title") else ["no title"])
                return t, bad
            time.sleep(0.1)
        return tab(tabs_of(app)["active"]), ["never landed on " + want_url]

    first = from_box(app, STORE)
    ids = lambda: {t["id"] for t in tabs_of(app)["tabs"]}

    before = ids()
    run("tab.duplicate")
    t, bad = landed(STORE, True, before)
    check("Duplicate Tab opens the page again in a new tab, with no error", t is not None and t["id"] not in before and not bad, (t and t["url"], bad))

    dup = tabs_of(app)["active"]
    run("tab.close")
    app.wait(f"{ROWS}==={len(before)}", 10)
    run("tab.reopenClosed")
    t, bad = landed(STORE)
    check("Reopen Closed Tab brings the closed tab back on its page, with no error", t is not None and not bad, (t and t["url"], bad))

    run("tab.pin")
    pinned = lambda: bool((tab(tabs_of(app)["active"]) or {}).get("pin"))
    deadline = time.time() + 10
    while not pinned() and time.time() < deadline:
        time.sleep(0.1)
    t, bad = landed(STORE)
    check("Pin Tab pins the tab and keeps its page, with no error", pinned() and not bad, (pinned(), bad))
    run("tab.pin")

    before = ids()
    send({"t": "newTab", "workspace": "0a1b2c3d", "text": STORE})
    t, bad = landed(STORE, True, before)
    check("a tab moved to another workspace opens there on its page, with no error",
          t is not None and t["workspace"] == "0a1b2c3d" and not bad, (t and t["workspace"], bad))

    click(app, f'[role=tab][data-tab="{first}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{first}\"]').getAttribute('aria-selected')==='true'")
    before = ids()
    page_click(app, "#blank")
    deadline = time.time() + 20
    opened = None
    while time.time() < deadline and opened is None:
        opened = next((t for t in tabs_of(app)["tabs"] if t["id"] not in before and t["url"] == STORE and not t["loading"]), None)
        time.sleep(0.1)
    bad = [] if opened is None else [k for k in ("blocked", "crashed") if opened.get(k)] + ([opened["error"]] if opened.get("error") else [])
    check("a link opened in a new tab loads there, with no error", opened is not None and not bad, bad or "no new tab")

    # The rest of the everyday actions, on a page: each lands on a page with no error.
    click(app, f'[role=tab][data-tab="{first}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{first}\"]').getAttribute('aria-selected')==='true'")
    for action, want in (("nav.reload", STORE), ("nav.reloadHard", STORE), ("view.zoomIn", STORE), ("view.zoomOut", STORE),
                         ("view.zoomReset", STORE), ("tab.next", None), ("tab.previous", None), ("tab.select1", None),
                         ("tab.selectLast", None), ("tab.recentNext", None)):
        run(action)
        time.sleep(0.5)
        t = tab(tabs_of(app)["active"])
        if want is not None:
            t, bad = landed(want)
        else:
            deadline = time.time() + 10
            while t and t["loading"] and time.time() < deadline:
                time.sleep(0.1)
                t = tab(tabs_of(app)["active"])
            bad = [] if t is None else [k for k in ("blocked", "crashed") if t.get(k)] + ([t["error"]] if t.get("error") else [])
        check(f"{action} lands on a page with no error", t is not None and not bad, (t and t["url"], bad))
    before = ids()
    run("dev.viewSource")
    deadline = time.time() + 20
    src = None
    while time.time() < deadline and src is None:
        # Go has the tab at the page's own address; the page is its source, in view-source's table.
        src = next((t for t in tabs_of(app)["tabs"] if t["id"] not in before and not t["loading"]), None)
        time.sleep(0.1)
    bad = [] if src is None else [k for k in ("blocked", "crashed") if src.get(k)] + ([src["error"]] if src.get("error") else [])
    shows = src is not None and bool(app.js("!!document.querySelector('td.line-content')", tab=src["id"]))
    check("View Source opens the page's source in a new tab, with no error", shows and not bad, bad or ("no source tab" if src is None else "not its source"))

    # Every Tab N and the rest of the tab-switching keys land on a tab of the window.
    order = [t["id"] for t in tabs_of(app)["tabs"]]
    # Named outright, so tools/action_coverage.py sees each is done.
    for n, action in enumerate(("tab.select1", "tab.select2", "tab.select3", "tab.select4",
                                "tab.select5", "tab.select6", "tab.select7", "tab.select8"), 1):
        run(action)
        want = order[min(n, len(order)) - 1]
        deadline = time.time() + 5
        while tabs_of(app)["active"] != want and time.time() < deadline:
            time.sleep(0.1)
        check(f"{action} shows tab {min(n, len(order))}", tabs_of(app)["active"] == want, tabs_of(app)["active"])
    run("tab.recentPrevious")
    time.sleep(0.5)
    t = tab(tabs_of(app)["active"])
    check("tab.recentPrevious lands on a page with no error", t is not None and not t.get("error") and not t.get("crashed"), t and t["url"])

    # Find and its steps, the address bar, and the shells' own Reload and Forward.
    click(app, f'[role=tab][data-tab="{first}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{first}\"]').getAttribute('aria-selected')==='true'")
    run("find.open")
    found = app.wait("!!document.querySelector('[role=search] input, .find-bar input')", 10)
    check("find.open opens the find bar", bool(found))
    for action in ("find.next", "find.previous"):
        run(action)
        check(f"{action} keeps the find bar and the page", bool(app.js("!!document.querySelector('[role=search] input, .find-bar input')")) and landed(STORE)[1] == [])
    app.cmd("key", "escape")
    # F6 moves the keyboard between the shell and the page, and Shift+F6 back: by the real
    # keys, as the action goes by which side the last key was pressed in, and the driver's
    # own key command has no F keys. From the address bar first, so it starts in the shell.
    # A locked screen takes no keys and brings no window to the front, and deskrig's key still
    # answers ok, so F6 there failed as the app's (5 of 5 runs after the Mac locked).
    locked = MAC and "screen locked: true" in subprocess.run(["deskrig", "status"], capture_output=True, text=True, timeout=20).stdout
    if not MAC:
        print("skip focus.nextPane and focus.previousPane by the real F6 keys (the Mac's keyboard, through deskrig)", flush=True)
    elif locked:
        print("SKIP focus.nextPane and focus.previousPane by the real F6 keys: the Mac's screen is locked (deskrig status), so no window takes them", flush=True)
    else:
        def active():
            """The active app, the one deskrig's keys go to, as (pid, name): lsappinfo in the
            desktop session, as the window order says nothing of it."""
            r = subprocess.run(["deskrig", "run", "--", "/bin/sh", "-c", 'lsappinfo info -only pid -only name "$(lsappinfo front)"'], capture_output=True, text=True, timeout=20)
            pid = re.search(r'"pid"=(\d+)', r.stdout)
            name = re.search(r'"LSDisplayName"="([^"]*)"', r.stdout)
            return (int(pid.group(1)) if pid else None, name.group(1) if name else r.stdout.strip())
        def real_key(combo):
            """A key from the Mac's own keyboard, to the active app, once that is the app's:
            a key sent with another app active went to it, a person's Terminal among them
            (2026-12-15), so it isn't sent at all then. deskrig's answer is checked: its output
            was dropped, so a key it failed to send would have failed as the app's."""
            pid, name = active()
            if pid != app.pid:
                check(f"the app is the active app for {combo}, so the key is sent", False, f"{name} ({pid}) is active; not sent")
                return
            r = subprocess.run(["deskrig", "key", combo], capture_output=True, text=True, timeout=20)
            check(f"deskrig sends {combo}", r.returncode == 0, f"exit {r.returncode}: {(r.stdout + r.stderr).strip()}")
        def front_pid():
            """The pid of the window in front, by deskrig."""
            out = subprocess.run(["deskrig", "windows"], capture_output=True, text=True, timeout=20).stdout.split("\n")[0].split("\t")
            return int(out[1]) if len(out) > 1 and out[1].isdigit() else None
        def key_evidence():
            """Where the keyboard was, for a failed F6: the windows in front and the focused
            element on each side."""
            front = subprocess.run(["deskrig", "windows"], capture_output=True, text=True, timeout=20)
            for line in front.stdout.splitlines()[:3]:
                print(f"  in front: {line}", flush=True)
            where = "document.hasFocus()+' '+(document.activeElement&&(document.activeElement.tagName+'.'+document.activeElement.className))"
            print(f"  shell: {app.js(where)!r} page: {app.js(where, page=True)!r}", flush=True)
        page_has = lambda: bool(app.js("document.hasFocus()", page=True))
        # F6 goes by the side it is pressed in, so it waits until the shell has the keyboard
        # for certain: the find bar gone, whose closing gives the page the keyboard, and the
        # shell's own document focused in a field that isn't find's. Find's field is an input
        # too, and Escape and address.focus both act later, so an input alone passed while the
        # find bar was still closing, and F6 then landed in the page (18 of 74 runs).
        bar = "document.querySelector('[role=search] input, .find-bar input')"
        app.wait(f"!{bar}", 5)
        # deskrig's keys go to the active app, not to the window listed first: an app started
        # in the Background session never became it, and F6 went to another app (2026-12-15).
        # The part's app starts in the desktop session (App desktop) and comes up active.
        pid, name = active()
        check("the app is the active app before F6", pid == app.pid, f"{name} ({pid})")
        run("address.focus")
        in_shell = app.wait(f"document.hasFocus()&&!!document.activeElement&&document.activeElement.matches('input')&&!{bar}", 5)
        deadline = time.time() + 5
        while page_has() and time.time() < deadline:
            time.sleep(0.1)
        check("the address bar has the keyboard before F6", bool(in_shell) and not page_has())
        # deskrig's keys go to the window in front, and the shell's document says it has focus
        # whichever window is in front, so a key to another window failed as the app's.
        check("the app's window is in front before F6", front_pid() == app.pid, front_pid())
        # A system prompt takes the keyboard from the window in front and isn't one of the
        # windows deskrig lists by default: a privacy prompt (UserNotificationCenter, at the
        # modal panel layer, 8) sat over the app, and F6 failed as the app's in every run for
        # hours (2026-12-14). --all lists it with its layer.
        every = subprocess.run(["deskrig", "windows", "--all"], capture_output=True, text=True, timeout=20).stdout
        prompts = [l for l in every.splitlines() if l.split("\t")[0] == "UserNotificationCenter" or l.split("\t")[2:3] == ["8"]]
        check("no system prompt holds the keyboard before F6", not prompts, " | ".join(prompts))
        real_key("f6")  # does: focus.nextPane
        deadline = time.time() + 5
        while not page_has() and time.time() < deadline:
            time.sleep(0.1)
        moved = page_has()
        check("focus.nextPane moves the keyboard to the page", moved)
        if not moved:
            key_evidence()
        real_key("shift+f6")  # does: focus.previousPane
        deadline = time.time() + 5
        while page_has() and time.time() < deadline:
            time.sleep(0.1)
        # Only after F6 moved it: with the keyboard still in the shell this passed on no key at all.
        check("focus.previousPane moves it back to the shell", moved and not page_has() and bool(app.js("document.hasFocus()")))
    run("address.focus")
    check("address.focus gives the address bar the keyboard", bool(app.wait("document.activeElement&&document.activeElement.matches('input')", 5)))
    app.cmd("key", "escape")
    for msg in ({"t": "reload"}, {"t": "forward"}):
        send(msg)
        time.sleep(0.5)
        check(f"the shells' {msg['t']} lands on a page with no error", landed(STORE)[1] == [], landed(STORE)[1])

    # Tab groups from the tab menu: a group made, a tab added, a tab taken out.
    send({"t": "createGroup", "ids": [first]})
    deadline = time.time() + 5
    while not (tab(first) or {}).get("group") and time.time() < deadline:
        time.sleep(0.1)
    group = (tab(first) or {}).get("group")
    # One the group can take: of its workspace, neither pinned nor one of our pages. A new
    # tab opens first in the list, so the first other one there may be another workspace's.
    fits = lambda t: t and t["workspace"] == tab(first)["workspace"] and not t.get("pin") and not t.get("page")
    other = next(i for i in order if i != first and fits(tab(i)))
    send({"t": "addToGroup", "id": other, "group": group})
    deadline = time.time() + 5
    while (tab(other) or {}).get("group") != group and time.time() < deadline:
        time.sleep(0.1)
    check("addToGroup puts a tab in a group", bool(group) and (tab(other) or {}).get("group") == group, tab(other))
    send({"t": "removeFromGroup", "id": other})
    deadline = time.time() + 5
    while (tab(other) or {}).get("group") and time.time() < deadline:
        time.sleep(0.1)
    check("removeFromGroup takes it out", not (tab(other) or {}).get("group"), tab(other))

    # Our pages from the menus, Stop, and a tab moved to a window of its own.
    for action, page in (("history.show", "history"), ("bookmarks.show", "bookmarks"), ("downloads.show", "downloads")):
        run(action)
        deadline = time.time() + 10
        while (tab(tabs_of(app)["active"]) or {}).get("page") != page and time.time() < deadline:
            time.sleep(0.1)
        check(f"{action} shows the {page} page", (tab(tabs_of(app)["active"]) or {}).get("page") == page)
    click(app, f'[role=tab][data-tab="{first}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{first}\"]').getAttribute('aria-selected')==='true'")
    run("nav.stop")
    check("nav.stop leaves the page as it was, with no error", landed(STORE)[1] == [])
    windows_before = len(json.loads(app.cmd("windows")))
    run("tab.moveToNewWindow")
    deadline = time.time() + 10
    while len(json.loads(app.cmd("windows"))) == windows_before and time.time() < deadline:
        time.sleep(0.1)
    check("tab.moveToNewWindow opens a window with the tab, on its page", len(json.loads(app.cmd("windows"))) == windows_before + 1 and landed(STORE)[1] == [])

    # Close Window, last: the window goes, with the app still running.
    windows = len(json.loads(app.cmd("windows")))
    run("window.close")
    deadline = time.time() + 10
    while len(json.loads(app.cmd("windows"))) == windows and time.time() < deadline:
        time.sleep(0.1)
    check("window.close closes the window, the app still running", app.proc.poll() is None and len(json.loads(app.cmd("windows"))) == windows - 1)
    app.close()


def workspace_menu_checks():
    """Tab, New Tab in Workspace lists the profile's workspaces, read as the menu opens, and
    choosing one opens a new tab in that workspace in the window in front. A new profile's
    lists Main. A workspace made in settings is listed the next time the menu opens; it is
    the profile folder's, here a folder named outright."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    item = lambda: next(i for m in json.loads(app.cmd("menu")) if m["title"] == "Tab" for i in m["items"] if i != "-" and i["title"] == "New Tab in Workspace")
    check("a new profile's Tab, New Tab in Workspace lists Main", item()["enabled"] and [i["title"] for i in item()["items"]] == ["Main"], item())

    settings = lambda expr: json.loads(app.cmd("evalsettings", expr))
    press_settings(app)
    deadline = time.time() + 10
    while app.cmd("evalsettings", "!!document.querySelector('h1')") != "true":
        if time.time() > deadline:
            raise TimeoutError("the settings page never opened")
        time.sleep(0.1)
    settings("document.querySelector('[data-section=workspaces]').click()")
    # New workspace… opens a dialog with the name and the colour; Create makes it.
    for name in ("Work", "Shopping"):
        settings("[...document.querySelectorAll('button')].find(b=>b.textContent.trim()==='New workspace…').click()")
        deadline = time.time() + 5
        while not settings("!!document.querySelector('#workspace-name')"):
            if time.time() > deadline:
                raise TimeoutError("the New workspace dialog never opened")
            time.sleep(0.1)
        settings(f"(()=>{{const i=document.querySelector('#workspace-name');i.value={json.dumps(name)};i.dispatchEvent(new Event('input'));i.form.requestSubmit()}})()")
        while settings("!!document.querySelector('#workspace-name')"):
            if time.time() > deadline:
                raise TimeoutError("the New workspace dialog never closed")
            time.sleep(0.1)
    deadline = time.time() + 10
    while [i["title"] for i in item()["items"]] != ["Main", "Work", "Shopping"] and time.time() < deadline:
        time.sleep(0.1)
    check("workspaces made in settings are listed the next time the menu opens", [i["title"] for i in item()["items"]] == ["Main", "Work", "Shopping"], item())
    app.cmd("key", "cmd+w")
    ids = {w["name"]: w["id"] for w in json.load(open(os.path.join(profile, "workspaces.json")))["workspaces"]}

    # New Tab in Workspace, which no shell takes, opens one beside the window's new tab.
    check("choosing one works", app.cmd("choosemenu", "Tab", "New Tab in Workspace > Shopping") == "ok")
    app.wait(f"{ROWS}===2")
    tabs = tabs_of(app)
    shopping = next(t for t in tabs["tabs"] if t["id"] == tabs["active"])
    check("it opens a new tab, the active one, which Go has in that workspace", len(tabs["tabs"]) == 2 and shopping.get("workspace") == ids["Shopping"], tabs)
    # The new tab loads nothing, so there is no page to script: the address goes in as a
    # person's does, typed in the box Standard shows on it, and the tab, in its workspace,
    # takes its first page.
    box_open(app)
    app.cmd("type", STORE)
    app.wait(f"{BOX}.value==={json.dumps(STORE)}")
    app.cmd("key", "enter")
    deadline = time.time() + 30
    while not (tab := next(t for t in tabs_of(app)["tabs"] if t["id"] == shopping["id"]))["url"].startswith(STORE) or tab["loading"]:
        if time.time() > deadline:
            raise TimeoutError(f"the workspace's new tab never loaded {STORE}: {tab}")
        time.sleep(0.05)
    app.wait("document.readyState==='complete'&&location.pathname==='/store'", tab=shopping["id"])
    app.js("document.cookie='w=shopping; max-age=3600'", tab=shopping["id"])
    check("and the engine has it there: its cookie is that workspace's and not another's",
          stored(app, open_in(app, ids["Shopping"], STORE))[0] == "w=shopping" and stored(app, open_in(app, ids["Work"], STORE))[0] == "", tabs_of(app))
    app.close()


def in_settings(app, expr, timeout=10):
    """Waits for expr to be truthy in the settings page, and returns it."""
    deadline = time.time() + timeout
    while True:
        r = app.cmd("evalsettings", expr.replace("\n", " "))
        if r and not r.startswith("ERR") and json.loads(r):
            return json.loads(r)
        if time.time() > deadline:
            raise TimeoutError(f"settings: {expr} last={r}")
        time.sleep(0.1)


def delete_workspace(app, workspace, close=True):
    """Deletes a workspace, by its id, as a person does in Settings, Workspaces: its row's
    menu, Delete…, then Delete in the dialog that asks first. The settings tab opens on
    Cmd+, and with close closes on Cmd+W, as it is still the active tab: a
    delete takes it to a workspace left. Without, it stays, as it must when the window has no other tab left."""
    row = json.dumps(f'[data-workspace="{workspace}"]')
    click = "(b=>b&&(b.click(),1))"
    press_settings(app)
    # Workspaces is a section of its own.
    in_settings(app, click + "(document.querySelector('[data-section=\"workspaces\"]'))")
    in_settings(app, click + f"(document.querySelector({row}+' .ui-row-menu > button'))")
    in_settings(app, click + "([...document.querySelectorAll('[role=menuitem]')].find(b=>b.textContent.trim()==='Delete…'))")
    in_settings(app, click + "([...document.querySelectorAll('dialog[open] button')].find(b=>b.textContent.trim()==='Delete'))")
    in_settings(app, f"!document.querySelector({row})")
    if not close:
        return
    app.cmd("key", "cmd+w")
    deadline = time.time() + 10
    while not app.cmd("evalsettings", "1").startswith("ERR"):
        if time.time() > deadline:
            raise TimeoutError("the settings tab stayed open")
        time.sleep(0.1)


def erased(app, workspace, times=1):
    """Waits for the engine to have erased a workspace's storage, as it marks on the
    timeline, times times in all."""
    deadline = time.time() + 30
    while sum(e.get("name") == "workspace.erased" and e.get("text") == f"workspace={workspace}" for e in json.loads(app.cmd("timeline"))["result"]["entries"]) < times:
        if time.time() > deadline:
            raise TimeoutError(f"workspace {workspace!r} was never erased")
        time.sleep(0.1)


# The page's elements, in the import wizard and in a sidebar with folders of pinned tabs.
ARC_BUTTON = "[...document.querySelectorAll('button')].find(b=>b.textContent.trim()===%s)"
ARC_FROM = "[...document.querySelectorAll('.ui-import-wizard button[aria-label^=\"From \"]')].map(b=>b.getAttribute('aria-label'))"
ARC_ROWS = ("[...document.querySelectorAll('.sidebar [data-pin], .sidebar [data-pin-folder], .sidebar .empty')]"
            ".map(e=>(e.querySelector('input')?.value??(e.querySelector('.label, .title')||e).innerText.trim())+(e.dataset.pinFolder?'/':'')).join(' ')")


def arc_app(home, profile, **kw):
    """The app with home as the home folder it looks for other browsers in."""
    real = os.environ["HOME"]
    os.environ["HOME"] = home
    try:
        return App(profile, **kw)
    finally:
        os.environ["HOME"] = real


def arc_home():
    """A throwaway home with the repo's made-up Arc in it, and no other browser."""
    home = tempfile.mkdtemp(prefix="pb-arc-home-")
    shutil.copytree(os.path.join(ROOT, "browserdata/testdata/arc"), home, dirs_exist_ok=True)
    return home


def arc_alone(app, listed, want, what="the made-up Arc and no other browser"):
    """Stops the part unless Import lists what is made up alone: a person's own browser is
    never opened."""
    if sorted(listed or []) != sorted(want):
        raise RuntimeError(f"stopped, nothing opened: Import lists {listed}, not {want}")
    check(f"Import lists {what}", True)


def comes_true(what, seconds=15):
    """What what() gives once it is something, or None once seconds have passed."""
    deadline = time.time() + seconds
    while time.time() < deadline:
        if got := what():
            return got
        time.sleep(0.1)
    return None


def arc_welcome_checks():
    """A first start by someone who comes from Arc (docs/moving-from-arc.md): the welcome lists
    it, its Spaces come over, the style is on Curve with its keys, How you work names the Spaces,
    and the welcome closes on Curve at the first. It ends at Skip setup, before the page that
    offers the default browser."""
    if LINUX:
        return  # Arc is on the Mac and Windows only.
    # The start makes the profile itself, in a root of its own: one named on the command line
    # was made by no start, so it gets no welcome (core/app/welcome.go).
    root = tempfile.mkdtemp(prefix="pb-root-")
    app = arc_app(arc_home(), None, extra=[f"--root={root}"], welcome=True)
    made = comes_true(lambda: glob.glob(os.path.join(root, "**", "welcome.json"), recursive=True))
    if not made or len(made) != 1:
        raise RuntimeError(f"no one profile with a welcome.json in {root}: {made}")
    read = lambda name: json.load(open(os.path.join(os.path.dirname(made[0]), name)))
    app.cmd("resize", 1280, 800)
    page = comes_true(lambda: next((t["id"] for t in tabs_of(app)["tabs"] if t.get("page") == "welcome"), None))
    check("a first start opens the welcome", bool(page), tabs_of(app))
    if not page:
        raise RuntimeError("no welcome to go through")
    on = lambda expr, s=15: app.wait(expr, s, tab=page)
    press = lambda name: on(f"(b=>b&&!b.disabled&&(b.click(),1))({ARC_BUTTON % json.dumps(name)})")
    heading = lambda text: on(f"[...document.querySelectorAll('h1')].some(h=>h.textContent.trim()==={json.dumps(text)})")
    press("Get started")
    heading("Which browser do you come from?")
    on("!!document.querySelector('[aria-label=\"From Arc\"]')", 30)
    arc_alone(app, app.js(ARC_FROM, tab=page), ["From Arc"])
    app.js("document.querySelector('[aria-label=\"From Arc\"]').click(),1", tab=page)
    check("its Spaces are offered by name, ticked", bool(on("[...document.querySelectorAll('.ui-import-choice')].some(l=>l.innerText.includes('Home and Work')&&l.querySelector('input').checked)")))
    check("no Continue before something is brought", app.js(f"!{ARC_BUTTON % json.dumps('Continue')}", tab=page))
    press("Bring over")
    heading("Your things are here")
    check("its Spaces, pins and tabs came, and what stays is counted", bool(on("['2 Spaces: Home and Work','2 Favorites','4 pinned tabs','3 open tabs','2 items left out'].every(x=>document.querySelector('.ui-import-wizard').innerText.includes(x))", 60)))
    press("Continue")
    heading("Pick your style")
    check("the style is on Curve, with Curve's keys", bool(comes_true(lambda: read("prefs.json").get("shell") == "arshell" and read("keymap.json").get("follows") == "arshell")))
    press("Continue")
    heading("How you work")
    card = app.js("[...document.querySelectorAll('.picture .spaces .item')].map(e=>e.innerText.trim())", tab=page)
    check("the picture's card names their Spaces", card == ["Home", "Work"], card)
    key = app.js("document.querySelector('.cheats li')?.innerText.replace(/\\s+/g,' ').trim()", tab=page)
    check("New tab is the first key", key == "New tab ⌘T", key)
    press("Skip setup")
    check("the welcome closes on Curve", bool(comes_true(lambda: app.js("location.href") == "chrome://shell/arshell/" and not any(t.get("page") == "welcome" for t in tabs_of(app)["tabs"]), 30)))
    spaces = read("workspaces.json")["workspaces"]
    check("with their two Spaces and no others, sharing sign-ins", [w["name"] for w in spaces] == ["Home", "Work"] and spaces[1].get("storage") == "main", spaces)
    check("open on the first", bool(comes_true(lambda: app.js("document.querySelector('.space-head .label')?.textContent.trim()") == "Home")))
    app.cmd("capture", os.path.join(OUT, "arc-in-curve.png"))
    app.close()


def arc_folder_checks():
    """Arc's folders of pinned tabs, brought over in Settings: Curve draws them one inside the
    other, one closes and takes another inside, all of it kept across a restart, and in
    Standard too."""
    if LINUX:
        return  # As above.
    home, profile = arc_home(), tempfile.mkdtemp(prefix="pb-profile-")
    app = arc_app(home, profile)
    open_settings(app)
    page = comes_true(lambda: next((t["id"] for t in tabs_of(app)["tabs"] if t.get("page") == "settings"), None), 30)
    on = lambda expr, s=30: app.wait(expr, s, tab=page)
    on("(e=>e&&(e.click(),1))(document.querySelector('[data-section=\"profile\"]'))")
    on("!!document.querySelector('[aria-label=\"From Arc\"]')")
    arc_alone(app, app.js(ARC_FROM, tab=page), ["From Arc", "From another browser"])
    app.js("document.querySelector('[aria-label=\"From Arc\"]').click(),1", tab=page)
    on(f"(b=>b&&!b.disabled&&(b.click(),1))({ARC_BUTTON % json.dumps('Bring over')})")
    check("the pinned tabs came in their folders", bool(on("(document.querySelector('[aria-label=\"From Arc · Personal\"]')?.innerText||'').includes('4 pinned tabs, 2 folders')", 60)))
    app.close()

    def use(shell):
        path = os.path.join(profile, "prefs.json")
        with open(path) as f:
            prefs = json.load(f)
        with open(path, "w") as f:
            json.dump({**prefs, "shell": shell}, f)
        return arc_app(home, profile)

    def shows(want, name):
        ok = comes_true(lambda: app.js(ARC_ROWS) == want)
        check(name, bool(ok), app.js(ARC_ROWS))

    folder = lambda name: f"[...document.querySelectorAll('.sidebar [data-pin-folder]')].find(e=>e.innerText.trim()==={json.dumps(name)})"
    every = "News Trips/ Maps Lisbon/ Hotel"
    app = use("arshell")
    shows(every, "Curve draws Arc's folders, one inside the other")
    app.js(folder("Trips") + ".click(),1")
    shows("News Trips/", "a press closes one")
    app.js(folder("Trips") + ".click(),1")
    shows(every, "and opens it as it was")
    app.js(folder("Trips") + ".dispatchEvent(new MouseEvent('contextmenu',{bubbles:true,cancelable:true,clientX:60,clientY:240})),1")
    app.wait("(b=>b&&(b.click(),1))([...document.querySelectorAll('[role=menuitem]')].find(b=>b.textContent.trim()==='New Folder Inside'))")
    app.wait("!!document.querySelector('.sidebar input[aria-label=Name]')")
    app.js("(i=>{i.value='Rome';i.dispatchEvent(new Event('input',{bubbles:true}));i.blur()})(document.querySelector('.sidebar input[aria-label=Name]')),1")
    shows(every + " Rome/ Empty", "New Folder Inside makes one, named in place")
    app.js(folder("Lisbon") + ".click(),1")
    kept = "News Trips/ Maps Lisbon/ Rome/ Empty"
    shows(kept, "one inside closes by itself")
    app.close()
    app = use("arshell")
    shows(kept, "a restart keeps it all")
    app.close()
    app = use("pbshell")
    check("Standard draws the same folders", bool(comes_true(lambda: kept in app.js(ARC_ROWS))), app.js(ARC_ROWS))
    app.cmd("capture", os.path.join(OUT, "arc-folders-standard.png"))
    app.close()


def arc_export_checks():
    """Arc's own export file, for someone with no Arc on the computer: Settings brings its
    Spaces, their tabs pinned and named by their addresses, and a restart keeps them. A file
    that isn't written as Arc's brings nothing. On Linux too, where Arc never ran: its owner
    comes from a Mac or Windows with the file."""
    home, profile = tempfile.mkdtemp(prefix="pb-no-arc-home-"), tempfile.mkdtemp(prefix="pb-profile-")
    app = arc_app(home, profile)
    open_settings(app)
    page = comes_true(lambda: next((t["id"] for t in tabs_of(app)["tabs"] if t.get("page") == "settings"), None), 30)
    on = lambda expr, s=30: app.wait(expr, s, tab=page)
    on("(e=>e&&(e.click(),1))(document.querySelector('[data-section=\"profile\"]'))")
    on("(e=>e&&!e.innerText.includes('Looking for other browsers'))(document.querySelector('.ui-import-wizard'))")
    arc_alone(app, app.js(ARC_FROM, tab=page), ["From another browser"], "no browser at all")
    export = "# Work\n\n## Favorites\n- https://www.example.com/map\n- arc://boosts\n\n## Plans\n- https://example.com/plan\n\n# Home\n\n## Favorites\n- https://example.org/\n"

    def pick(text):
        app.js("(i=>{const f=new DataTransfer();f.items.add(new File([" + json.dumps(text) + "],'Arc Data Export.md',{type:'text/markdown'}));"
               "i.files=f.files;i.dispatchEvent(new Event('change',{bubbles:true}));return 1})(document.querySelector('input[aria-label=\"Arc\\'s export\"]'))", tab=page)

    says = lambda words: bool(on(f"{json.dumps(words)}.every(x=>document.querySelector('.ui-import-wizard').innerText.includes(x))"))

    def kept(name):
        path = os.path.join(profile, name)
        if not os.path.exists(path):
            return None
        with open(path) as f:
            return json.load(f)

    pick(export[:-5])
    check("an export cut short brings nothing, and says so", says(["Couldn't import from", "This doesn't look like Arc's export, so nothing was imported"]) and not kept("pins.json"), kept("pins.json"))
    on(f"(b=>b&&(b.click(),1))({ARC_BUTTON % json.dumps('Import another')})")
    on("!!document.querySelector('input[aria-label=\"Arc\\'s export\"]')")
    pick(export)
    check("a whole one brings its Spaces, pinned, and counts what is left out", says(["Imported from", "2 Spaces: Work and Home", "3 pinned tabs, 1 folder", "1 item left out"]))
    app.close()
    app = arc_app(home, profile)
    want = "example.com/map Plans/ example.com/plan"
    check("a restart keeps them, named by their addresses", bool(comes_true(lambda: want in (app.js(ARC_ROWS) or ""))), app.js(ARC_ROWS))
    app.cmd("capture", os.path.join(OUT, "arc-export-standard.png"))
    spaces = kept("workspaces.json")["workspaces"]
    check("each Space with sign-ins of its own", [w["name"] for w in spaces] == ["Work", "Home"] and not any(w.get("storage") for w in spaces), spaces)
    app.close()


def workspace_sharing_checks():
    """Workspaces that share cookies and site storage, as the Spaces brought from one Arc
    profile do (docs/moving-from-arc.md): Home, the profile's own storage, and Work, which
    uses it. What a page in Work sets, one in Home sees and one in Studio, with its own,
    doesn't; a tab a page in Work opens is in Work; a restart keeps it so. Deleting Home
    leaves Work signed in, and deleting Work, the last to use it, erases it. Its tabs open by
    the shell's newTab, as a person's do: the driver's opentab names the engine's storage."""
    work, studio = "0a1b2c3d", "4e5f6a7b"
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    with open(os.path.join(profile, "workspaces.json"), "w") as f:
        json.dump({"version": 2, "workspaces": [{"id": "", "name": "Home", "color": "#3399ff"}, {"id": work, "name": "Work", "color": "#ff6600", "storage": "main"},
                                                {"id": studio, "name": "Studio", "color": "#4f9e9e"}]}, f)

    def new_in(app, workspace):
        before = {t["id"] for t in tabs_of(app)["tabs"]}
        msg = json.dumps({"t": "newTab", "workspace": workspace, "text": STORE})
        app.js(f"chrome.send('shell', [{json.dumps(msg)}]), 1")
        deadline = time.time() + 15
        while time.time() < deadline:
            made = [t for t in tabs_of(app)["tabs"] if t["id"] not in before]
            if made:
                app.wait("document.readyState==='complete'&&location.pathname==='/store'", tab=made[0]["id"])
                return made[0]
            time.sleep(0.05)
        raise TimeoutError(f"no tab opened in workspace {workspace!r}")

    app = App(profile)
    in_work, in_home, in_studio = new_in(app, work), new_in(app, ""), new_in(app, studio)
    check("each tab is in the workspace it was opened in, sharing or not",
          [t.get("workspace", "") for t in (in_work, in_home, in_studio)] == [work, "", studio], (in_work, in_home, in_studio))
    app.js("document.cookie='w=work; max-age=3600';localStorage.setItem('w','work')", tab=in_work["id"])
    check("what a page in Work sets, Home sees, as they share", stored(app, in_home["id"]) == ["w=work", "work"], stored(app, in_home["id"]))
    check("and Studio, with storage of its own, doesn't", stored(app, in_studio["id"]) == ["", None], stored(app, in_studio["id"]))
    opened = opened_by(app, in_work["id"], f"window.open({json.dumps(STORE)})")
    tab = next(t for t in tabs_of(app)["tabs"] if t["id"] == opened)
    check("a tab a page in Work opens is in Work, not Home", tab.get("workspace") == work and stored(app, opened) == ["w=work", "work"], tab)
    app.close()

    app = App(profile)
    check("a restart keeps them sharing", stored(app, new_in(app, "")["id"]) == ["w=work", "work"] and stored(app, new_in(app, studio)["id"]) == ["", None])
    in_work = new_in(app, work)
    delete_workspace(app, "")
    check("deleting Home leaves Work its tab and its sign-ins",
          in_work["id"] in [t["id"] for t in tabs_of(app)["tabs"]] and stored(app, new_in(app, work)["id"]) == ["w=work", "work"], tabs_of(app))
    delete_workspace(app, work)
    erased(app, "")
    check("deleting Work, the last to use it, erases it", stored(app, open_in(app, "", STORE)) == ["", None])
    app.close()


def workspace_delete_checks():
    """Deleting a workspace in settings closes its tabs and then erases its storage: a tab
    opened in its partition again finds no cookie and no local storage, and the other
    workspaces keep theirs. Deleting Main erases the profile's own site data. With Main
    deleted, a tab made over DevTools is in the first workspace. A window whose tabs were
    all in the workspace deleted gets a new tab and stays open. That an extension still works with
    Main deleted is checked in tools/drive_extensions.py."""
    work, shop, spare = "0a1b2c3d", "4e5f6a7b", "8c9d0e1f"
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    with open(os.path.join(profile, "workspaces.json"), "w") as f:
        json.dump({"version": 2, "workspaces": [{"id": "", "name": "Main", "color": "#3470d0"}, {"id": work, "name": "Work", "color": "#d03434"},
                                                {"id": shop, "name": "Shop", "color": "#4f9e9e"}, {"id": spare, "name": "Spare", "color": "#b07a2a"}]}, f)
    app = App(profile, ["--remote-debugging-port=0"])

    def keep(tab, value):
        app.js(f"document.cookie='w={value}; max-age=3600';localStorage.setItem('w','{value}')", tab=tab)

    # Main's loads in the new tab the window starts on.
    main = from_box(app, STORE)
    keep(main, "main")
    in_work = [open_in(app, work, STORE), open_in(app, work, STORE)]
    keep(in_work[0], "work")
    in_shop = open_in(app, shop, STORE)
    keep(in_shop, "shop")
    check("each workspace has its own cookie and local storage", [stored(app, t) for t in (main, in_work[1], in_shop)] == [["w=main", "main"], ["w=work", "work"], ["w=shop", "shop"]])

    delete_workspace(app, work)
    left = sorted(t["id"] for t in tabs_of(app)["tabs"])
    check("deleting a workspace in settings closes its tabs", left == sorted([main, in_shop]) and app.js(ROWS) == 2, left)
    erased(app, work)
    check("and erases its storage: a tab opened in it again has no cookie and no local storage", stored(app, open_in(app, work, STORE)) == ["", None])
    check("while the others keep theirs", stored(app, main) == ["w=main", "main"] and stored(app, in_shop) == ["w=shop", "shop"])

    delete_workspace(app, "")
    check("deleting Main closes its tabs", main not in [t["id"] for t in tabs_of(app)["tabs"]], tabs_of(app))
    erased(app, "")
    check("and erases the profile's own site data", stored(app, open_in(app, "", STORE)) == ["", None])
    check("while Shop keeps its own", stored(app, in_shop) == ["w=shop", "shop"])

    port = open(os.path.join(profile, "DevToolsActivePort")).read().split()[0]
    urllib.request.urlopen(urllib.request.Request(f"http://127.0.0.1:{port}/json/new?{STORE}", method="PUT")).read()
    app.wait(f"{ROWS}===4")
    made = max(tabs_of(app)["tabs"], key=lambda t: t["id"])
    app.wait("document.readyState==='complete'&&location.pathname==='/store'", tab=made["id"])
    check("with Main deleted, a tab made over DevTools is in the first workspace", made.get("workspace") == shop and stored(app, made["id"]) == ["w=shop", "shop"], made)

    # Shop's first tab moves into a window of its own, and Shop goes.
    windows = lambda: json.loads(app.cmd("windows"))
    app.cmd("projectb", "moveTab", json.dumps({"tab": in_shop, "window": 0, "index": 0}))
    deadline = time.time() + 10
    while len(windows()) < 2 and time.time() < deadline:
        time.sleep(0.05)
    # Deleted from the first window's settings, so the settings tab isn't the second's.
    app.cmd("window", 1)
    delete_workspace(app, shop, close=False)
    app.cmd("window", 2)
    deadline = time.time() + 10
    while in_shop in [t["id"] for t in tabs_of(app)["tabs"]] and time.time() < deadline:
        time.sleep(0.05)
    check("a window whose tabs were all in the workspace deleted gets a new tab, and stays open",
          2 in [w["id"] for w in windows()] and app.js(ROWS) == 1 and holds(app, f"!!{BOX}", 5), (windows(), app.js(ROWS)))
    # Both windows go at once, as Cmd+Q does.
    press_quit(app)
    check("Cmd+Q ends the app with both windows, cleanly", app.proc.wait(timeout=20) == 0)
    App.running.remove(app)


def site_data_checks():
    """Settings' Sites and Clear browsing data on the real engine (docs/settings.md): what
    pages in two workspaces kept is counted by site, in both; a site's Clear erases it in
    both; and Clear browsing data from the last hour erases a cookie set since."""
    work = "0a1b2c3d"
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    with open(os.path.join(profile, "workspaces.json"), "w") as f:
        json.dump({"version": 2, "workspaces": [{"id": "", "name": "Main", "color": "#3470d0"}, {"id": work, "name": "Work", "color": "#d03434"}]}, f)
    app = App(profile, ["--remote-debugging-port=0"])

    def keep(tab, value):
        app.js(f"document.cookie='w={value}; max-age=3600';localStorage.setItem('w','{value}')", tab=tab)

    keep(open_in(app, "", STORE), "main")
    keep(open_in(app, work, STORE), "work")
    click = "(b=>b&&(b.click(),1))"
    button = lambda words: click + f"([...document.querySelectorAll('button')].find(b=>b.textContent.trim()==={json.dumps(words)}))"
    press_settings(app)
    # Sites is a row of Privacy that opens it as a page of its own.
    in_settings(app, click + "(document.querySelector('[data-section=\"privacy\"]'))")
    in_settings(app, click + "(document.querySelector('[data-section=\"sites\"]'))")
    # The pages are on 127.0.0.1, a site of its own: a cookie in each workspace.
    in_settings(app, click + "(document.querySelector('.site-row[data-site=\"127.0.0.1\"] button.open'))")
    view = in_settings(app, "(t=>/2 cookies/.test(t)&&t)(document.querySelector('section[aria-label=\"127.0.0.1\"]')?.textContent||'')", timeout=20)
    check("Sites counts what pages kept, by site, in every workspace", "Cookies and site data" in view, view)
    in_settings(app, button("Clear…"))
    in_settings(app, click + "([...document.querySelectorAll('dialog[open] button')].find(b=>b.textContent.trim()==='Clear'))")
    erased(app, "")
    erased(app, work)
    check("a site's Clear erases it in every workspace", [stored(app, open_in(app, w, STORE)) for w in ("", work)] == [["", None], ["", None]])

    # Clear browsing data, from the last hour, with its other choices as they start.
    keep(open_in(app, "", STORE), "again")
    in_settings(app, click + "(document.querySelector('[aria-label=\"Back to Sites\"]'))")
    in_settings(app, click + "(document.querySelector('.list-page .list-head .back'))")
    in_settings(app, click + "([...document.querySelectorAll('.row')].find(r=>r.textContent.includes('Clear browsing data'))?.querySelector('button'))")
    in_settings(app, "(s=>s&&(s.value='hour',s.dispatchEvent(new Event('change')),1))(document.querySelector('#clear-since'))")
    in_settings(app, click + "([...document.querySelectorAll('dialog[open] button')].find(b=>b.textContent.trim()==='Clear'))")
    erased(app, "", 2)
    check("Clear browsing data from the last hour erases a cookie set since", stored(app, open_in(app, "", STORE)) == ["", None])
    app.close()


def site_clear_checks():
    """A site's Clear in Settings, on the real engine (docs/settings.md): the workspace's web
    cache and the scripts kept compiled go, and another site keeps its cookie and storage."""
    script = ("window.ran=1;" + "".join(f"function f{i}(a){{let b=a*{i};for(let c=0;c<3;c++)b+=c;return b}};f{i}(1);" for i in range(4000))).encode()

    class Site(http.server.BaseHTTPRequestHandler):
        def log_message(self, *a):
            pass

        def do_GET(self):
            js = self.path == "/kept.js"
            body = script if js else b"<!doctype html><title>page</title><script src=/kept.js></script>"
            self.send_response(200 if js or self.path == "/" else 404)
            self.send_header("Content-Type", "text/javascript" if js else "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.send_header("Cache-Control", "public, max-age=86400" if js else "no-store")
            self.end_headers()
            self.wfile.write(body)

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    at = lambda site: f"http://{site}.localhost:{server.server_port}/"
    profile = tempfile.mkdtemp(prefix="pb-profile-")

    def files(folder):
        """How many of the profile's files in a cache's folder hold the script or its code."""
        found = 0
        for root, _, names in os.walk(os.path.join(profile, "chromium", folder)):
            for name in names:
                try:
                    with open(os.path.join(root, name), "rb") as f:
                        found += b"/kept.js" in f.read(4096)
                except FileNotFoundError:
                    pass  # The cache took it away just now.
        return found

    def until(folder, want):
        deadline = time.time() + 15
        while (n := files(folder)) != want and time.time() < deadline:
            time.sleep(0.3)
        return n

    # A script is kept compiled from its third use, each in an app of its own.
    for _ in range(4):
        app = App(profile)
        for site in ("one", "two"):
            tab = open_in(app, "", at(site))
            app.js("document.cookie='w=in; max-age=3600';localStorage.setItem('w','in')", tab=tab)
        time.sleep(2)
        app.close()
    app = App(profile)
    check("two sites' scripts are in the web cache, and kept compiled", (until("Cache", 2), until("Code Cache", 2)) == (2, 2), (files("Cache"), files("Code Cache")))
    click = "(b=>b&&(b.click(),1))"
    press_settings(app)
    in_settings(app, click + "(document.querySelector('[data-section=\"privacy\"]'))")
    in_settings(app, click + "(document.querySelector('[data-section=\"sites\"]'))")
    in_settings(app, click + "(document.querySelector('.site-row[data-site=\"one.localhost\"] button.open'))")
    in_settings(app, click + "([...document.querySelectorAll('button')].find(b=>b.textContent.trim()==='Clear…'))")
    in_settings(app, click + "([...document.querySelectorAll('dialog[open] button')].find(b=>b.textContent.trim()==='Clear'))")
    erased(app, "")
    check("one site's Clear empties the web cache and the compiled scripts", (until("Cache", 0), until("Code Cache", 0)) == (0, 0), (files("Cache"), files("Code Cache")))
    check("and the site's own cookie and storage are gone", stored(app, open_in(app, "", at("one"))) == ["", None])
    check("and the other site keeps its cookie and storage", stored(app, open_in(app, "", at("two"))) == ["w=in", "in"])
    app.close()
    app = App(profile)
    check("which are there after a restart too", stored(app, open_in(app, "", at("two"))) == ["w=in", "in"])
    app.close()


def site_caches_checks():
    """What one site can tell of another from what the network keeps (docs/settings.md): a file
    of site C's, kept for a day, that a page of site A loaded is fetched again for a page of
    site B, over a connection of B's own, and once each. A name and password given to C go
    with C's own page and not with A's."""
    fetched, signed = [], []

    class Site(http.server.BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"  # Connections stay open, so one could be used again.

        def log_message(self, *a):
            pass

        def reply(self, body, code=200, **headers):
            self.send_response(code)
            for name, value in {"Content_Type": "text/html", "Cache_Control": "no-store", **headers}.items():
                self.send_header(name.replace("_", "-"), value)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):
            path, _, query = self.path.partition("?")
            here = f"http://c.localhost:{port}"
            if path == "/shared.js":
                fetched.append(self.headers.get("Referer", ""))
                self.reply(b"window.shared=1", Content_Type="text/javascript", Cache_Control="public, max-age=86400")
            elif path == "/who":  # Which connection the page reached C over.
                self.reply(str(self.client_address[1]).encode(), Access_Control_Allow_Origin="*")
            elif path == "/page":
                self.reply(f"<!doctype html><title>page</title><script src='{here}/shared.js'></script>"
                           f"<script>fetch('{here}/who').then(r=>r.text()).then(p=>window.said=p)</script>".encode())
            elif path == "/secret.js":
                given = bool(self.headers.get("Authorization"))
                signed.append((query, given))
                if query == "own" and not given:
                    self.reply(b"", 401, WWW_Authenticate='Basic realm="Kitchen"')
                else:
                    self.reply(b"window.got=1", Content_Type="text/javascript")
            elif path == "/loads":
                self.reply(f"<!doctype html><title>loads</title><script src='{here}/secret.js?{query}'></script><script>window.ran=1</script>".encode())
            else:
                self.reply(b"", 404)

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
    server.daemon_threads = True
    port = server.server_port
    threading.Thread(target=server.serve_forever, daemon=True).start()
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    seen = []
    for n, site in enumerate(("a", "a", "b", "b")):
        before = len(fetched)
        visit(app, f"http://{site}.localhost:{port}/page?{n}")
        app.wait("!!window.said", 20, page=True)
        seen.append((site, len(fetched) - before, app.js("window.said", page=True)))
    times = [n for _, n, _ in seen]
    check("a site's page fetches another's file once, and has it from the cache the next time", times[:2] == [1, 0], seen)
    check("another site's page fetches it for itself, and then has it too", times[2:] == [1, 0], seen)
    check("over a connection the first site didn't use", not {p for s, _, p in seen if s == "a"} & {p for s, _, p in seen if s == "b"}, seen)

    visit(app, f"http://c.localhost:{port}/page?signs-in")
    app.js("(()=>{const x=new XMLHttpRequest();x.open('GET','/secret.js?own',false,'cook','soup');x.send();return x.status})()", page=True)
    for site in ("c", "a"):
        visit(app, f"http://{site}.localhost:{port}/loads?{site}")
        app.wait("window.ran===1", 20, page=True)
    check("a name and password given to a site go with its own page", ("own", True) in signed and ("c", True) in signed, signed)
    check("and not with another site's that loads its file", ("a", False) in signed and ("a", True) not in signed, signed)
    app.close()
    server.shutdown()


def https_list_checks():
    """The sites that asked for https only (HSTS, docs/https-first.md): one keeps it over a
    restart, an http request for it going out as https. Clear browsing data with Cached images
    and files not ticked leaves it, and with it ticked takes it (docs/settings.md)."""
    folder = tempfile.mkdtemp(prefix="pb-certs-")
    host = "only.certs.test"
    cert, key = os.path.join(folder, "only.pem"), os.path.join(folder, "only.key")
    subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=" + host,
                    "-addext", "subjectAltName=DNS:" + host, "-keyout", key, "-out", cert], check=True, capture_output=True)
    public = subprocess.run(["openssl", "x509", "-in", cert, "-noout", "-pubkey"], check=True, capture_output=True).stdout
    der = subprocess.run(["openssl", "pkey", "-pubin", "-outform", "der"], input=public, check=True, capture_output=True).stdout
    spki = base64.b64encode(hashlib.sha256(der).digest()).decode()
    asked = []

    class Site(http.server.BaseHTTPRequestHandler):
        def log_message(self, *a):
            pass

        def do_GET(self):
            asked.append(self.path)
            body = b"<!doctype html><title>Only https</title>"
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            if self.path == "/":
                self.send_header("Strict-Transport-Security", "max-age=86400")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    class Server(http.server.ThreadingHTTPServer):
        daemon_threads = True

        def handle_error(self, request, client_address):
            pass  # An http request that wasn't made https ends here, at the handshake.

    server = Server(("127.0.0.1", 0), Site)
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(cert, key)
    server.socket = context.wrap_socket(server.socket, server_side=True, do_handshake_on_connect=False)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    # The certificate counts as trusted by its key: a site whose certificate fails isn't believed.
    extra = [f"--host-resolver-rules=MAP {host} 127.0.0.1:{server.server_port}", f"--ignore-certificate-errors-spki-list={spki}"]
    listed = base64.b64encode(hashlib.sha256(b"".join(bytes([len(part)]) + part.encode() for part in host.split(".")) + b"\0").digest()).decode()

    def on_list(profile):
        """Whether the profile's file has the site. Chromium writes it as the app quits, and in
        between every ten minutes at most on a computer, so it's read once the app has gone."""
        try:
            with open(os.path.join(profile, "chromium", "Network", "TransportSecurity")) as f:
                return listed in f.read()
        except FileNotFoundError:
            return False

    def goes_https(app, name):
        """Whether an http request for the site, from a page of another, came to it over https."""
        # In a tab of its own: with Settings in front the bar has no field to type in.
        tab = open_in(app, "", f"http://127.0.0.1:{pages.server_port}/https-list-{name}")
        app.js(f"(fetch('http://{host}/{name}',{{mode:'no-cors',cache:'no-store'}}).then(()=>window.asked='ok',e=>window.asked=''+e),1)", tab=tab)
        app.wait("!!window.asked", 30, tab=tab)
        return "/" + name in asked

    def clear(app, cache, nth):
        click = "(b=>b&&(b.click(),1))"
        press_settings(app)
        in_settings(app, "document.visibilityState==='visible'")  # A press while it's behind another tab is lost.
        in_settings(app, click + "(document.querySelector('[data-section=\"privacy\"]'))")
        in_settings(app, click + "([...document.querySelectorAll('.row')].find(r=>r.textContent.includes('Clear browsing data'))?.querySelector('button'))")
        box = "[...document.querySelectorAll('dialog[open] label.kind')].find(l=>l.textContent.includes('Cached images'))?.querySelector('input')"
        if not cache:
            in_settings(app, click + f"({box})")
        ticked = in_settings(app, f"(b=>b&&[b.checked])({box})")[0]
        in_settings(app, click + "([...document.querySelectorAll('dialog[open] button')].find(b=>b.textContent.trim()==='Clear'))")
        erased(app, "", nth)
        return ticked

    app = App(tempfile.mkdtemp(prefix="pb-profile-"), extra=extra)
    check("a site nobody has visited is asked over http", not goes_https(app, "never"), asked)
    app.close()
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile, extra=extra)
    visit(app, f"https://{host}/")
    # Its tab goes elsewhere: opened again after a restart, the site would just say it again.
    visit(app, f"http://127.0.0.1:{pages.server_port}/https-list-left")
    check("a site that asks for https only gets it in the same run", goes_https(app, "same-run"), asked)
    app.close()
    check("and is on the profile's list once the app has quit", on_list(profile))
    app = App(profile, extra=extra)
    check("after a restart an http request for it still goes out as https", goes_https(app, "restarted"), asked)
    check("clearing with Cached images and files not ticked", clear(app, False, 1) is False)
    check("leaves it so", goes_https(app, "not-ticked"), asked)
    check("clearing with it ticked", clear(app, True, 2) is True)
    check("ends it: the site is asked over http", not goes_https(app, "ticked"), asked)
    app.close()
    check("and is off the profile's list", not on_list(profile))
    app = App(profile, extra=extra)
    check("and after a restart it is asked over http too", not goes_https(app, "cleared"), asked)
    check("with the site itself visited only the once", asked.count("/") == 1, asked)
    app.close()
    server.shutdown()


def download_mark_checks():
    """On the Mac a finished download carries the mark macOS checks a file from the internet by
    (com.apple.quarantine), as every browser's does, and no file of the profile's own has it."""
    if not MAC:
        skip("a download's mark", "it is macOS's own")
        return

    class Site(http.server.BaseHTTPRequestHandler):
        def log_message(self, *a):
            pass

        def do_GET(self):
            file = self.path == "/pb-mark.zip"
            body = b"PK\x05\x06" + b"\0" * 18 if file else b"<!doctype html><title>page</title><a id=get href=/pb-mark.zip>get</a>"
            self.send_response(200)
            self.send_header("Content-Type", "application/zip" if file else "text/html")
            if file:
                self.send_header("Content-Disposition", "attachment; filename=pb-mark.zip")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    marked = lambda path: subprocess.run(["find", path, "-xattrname", "com.apple.quarantine"], capture_output=True, text=True).stdout.splitlines()
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    got = os.path.join(DOWNLOADS, "pb-mark.zip")
    if os.path.exists(got):
        os.remove(got)
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    visit(app, f"http://127.0.0.1:{server.server_port}/")
    page_click(app, "#get")
    deadline = time.time() + 20
    while not (os.path.exists(got) and marked(got)) and time.time() < deadline:
        time.sleep(0.2)
    check("a finished download has macOS's mark for a file from the internet", os.path.exists(got) and marked(got) == [got], os.path.exists(got))
    check("and no file of the profile's own has it", marked(profile) == [], marked(profile)[:5])
    app.close()
    server.shutdown()


def quit_erasure_checks():
    """Clear cookies when the app quits, on the real engine (docs/settings.md): with it on and
    127.0.0.1 kept, a quit erases what localhost kept, in every workspace, before the app
    ends, and keeps what 127.0.0.1 kept. With Main and Work, and with Main alone, as most
    profiles are."""
    local = STORE.replace("127.0.0.1", "localhost")
    for ids, where in ((("", "0a1b2c3d"), "in every workspace"), (("",), "with Main the only workspace")):
        profile = tempfile.mkdtemp(prefix="pb-profile-")
        if len(ids) > 1:
            with open(os.path.join(profile, "workspaces.json"), "w") as f:
                json.dump({"version": 2, "workspaces": [{"id": "", "name": "Main", "color": "#3470d0"}, {"id": ids[1], "name": "Work", "color": "#d03434"}]}, f)
        with open(os.path.join(profile, "prefs.json"), "w") as f:
            json.dump({"clearCookiesOnQuit": True, "keepCookies": ["127.0.0.1"]}, f)
        app = App(profile, ["--remote-debugging-port=0"])

        def keep(tab, value):
            app.js(f"document.cookie='w={value}; max-age=3600';localStorage.setItem('w','{value}')", tab=tab)

        keep(open_in(app, "", STORE), "kept")
        for w in ids:
            keep(open_in(app, w, local), w or "main")
        app.close()
        app = App(profile, ["--remote-debugging-port=0"])
        left = [stored(app, open_in(app, w, local)) for w in ids]
        check(f"a quit erases every site's cookies and storage but the kept sites', {where}", left == [["", None]] * len(ids), left)
        check(f"and keeps the kept site's, {where}", stored(app, open_in(app, "", STORE)) == ["w=kept", "kept"])
        app.close()


def shell_checks():
    """What the real app adds to a shell's contract, for every shell in the registry
    (docs/shells.md): a profile whose pref names it starts on it and marks app.ready, and
    switching to it live, as View, Shell does, leaves the tabs loaded and shows the active
    tab. The checks speak to each shell only as Go does, on the shell channel."""
    # A native shell is drawn on its platform only: tools/drive_android.py checks it.
    registry = [s for s in json.load(open(os.path.join(ROOT, "core/shells/registry.json"))) if not s.get("native")]

    def on(shell):
        profile = tempfile.mkdtemp(prefix="pb-profile-")
        with open(os.path.join(profile, "prefs.json"), "w") as f:
            json.dump({"shell": shell}, f)
        return App(profile)

    send = lambda app, msg: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")
    # Every shell starts on a new tab.
    for shell in (s["id"] for s in registry):
        # App waits for app.ready, which the shell's shown marks.
        app = on(shell)
        check(f"{shell}: a profile whose shell it is starts on it and marks app.ready",
              app.js("location.href") == f"chrome://shell/{shell}/" and app.js(ROWS) == 1, (app.js("location.href"), app.js(ROWS)))
        app.close()

        # navigate loads in the window's new tab, and newTab, the shell's own message, makes a
        # tab whichever shell is on.
        app = on(next(s["id"] for s in registry if s["id"] != shell))
        send(app, {"t": "navigate", "text": PAGES + "first"})
        app.wait(f"{ROWS}===1", 30)
        first = tabs_of(app)["active"]
        app.wait("location.pathname==='/first'&&document.readyState==='complete'", 30, tab=first)
        send(app, {"t": "newTab"})
        app.wait(f"{ROWS}===2")
        active = tabs_of(app)["active"]
        send(app, {"t": "navigate", "text": PAGES + "second"})
        app.wait("location.pathname==='/second'&&document.readyState==='complete'", 30, tab=active)
        for tab in (first, active):
            app.js("window.kept=1,1", tab=tab)
        send(app, {"t": "run", "text": f"shells:{shell}"})
        app.wait(f"location.href==='chrome://shell/{shell}/'&&{ROWS}===2", 30)
        check(f"{shell}: switching to it live leaves the tabs loaded", all(app.js("window.kept", tab=tab) == 1 for tab in (first, active)))
        deadline = time.time() + 10
        shown = lambda: [v["tab"] for v in json.loads(app.cmd("visible")) if v["shown"] and not v["hidden"]]
        while active not in shown() and time.time() < deadline:
            time.sleep(0.05)
        check(f"{shell}: and it shows the active tab", tabs_of(app)["active"] == active and active in shown(), (tabs_of(app), app.cmd("visible")))
        app.close()

    # A tab opened straight at an address has it from the first: taken for a new tab, its page
    # had an empty field over it in Fox, with the keyboard in it.
    app = on("fxshell")
    send(app, {"t": "newTab", "text": PAGES + "first"})
    app.wait(f"{ROWS}===2")
    app.wait("location.pathname==='/first'&&document.readyState==='complete'", 30, tab=tabs_of(app)["active"])
    time.sleep(1)
    field = app.js("(i=>i&&[i.value,document.activeElement===i])([...document.querySelectorAll('input')].find(i=>{const r=i.getBoundingClientRect();return r.y<100&&r.width>200}))")
    check("fxshell: a tab opened at an address shows it in the field, which has no keyboard", bool(field) and "/first" in field[0] and not field[1], field)
    app.close()


def cookie_checks():
    """A cookie a page sets is saved in the profile and sent back after a restart."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    visit(app, PAGES + "cookie")
    check("the first visit sends no cookie", app.js("document.title", page=True) == "none")
    app.close()
    check("the cookie is saved in the profile", os.path.exists(os.path.join(profile, "chromium/Network/Cookies")))
    app = App(profile)
    visit(app, PAGES + "cookie")
    check("the cookie is sent back after a restart", app.js("document.title", page=True) == "a=1", app.js("document.title", page=True))
    app.close()


# Asks one process to quit as the Dock's Quit, logging out and AppleScript do: the quit Apple
# Event, aimed at its pid so no other copy hears it.
TERMINATE = 'ObjC.import("AppKit"); $.NSRunningApplication.runningApplicationWithProcessIdentifier(Number(%d)).terminate'


def arshell_checks():
    """Curve, chosen on a profile a first start makes: it comes up, keeps a
    Favorite and a pinned tab, draws a folder for a tab group, and its Command Bar finds the
    open tabs; Copy Address says it copied (check_clipboard.py reads the clipboard), New Space
    makes a Space, and Space 1 to 9 show theirs. Leaves glide.png and glide-command-bar.png, which the README shows."""
    root = tempfile.mkdtemp(prefix="pb-root-")
    app = App(None, [f"--root={root}"])
    send = lambda msg: app.js(f"chrome.send('shell', [{json.dumps(json.dumps(msg))}]), 1")
    app.wait("location.href==='chrome://shell/pbshell/'", 30)
    check("a first start comes up on the standard shell, the default", True)
    send({"t": "run", "text": "shells:arshell"})
    app.wait("location.href==='chrome://shell/arshell/'&&!!document.querySelector('.arshell')", 30)
    check("choosing Curve brings it up", True)
    app.cmd("resize", 1280, 800)
    send({"t": "navigate", "text": URL_A})
    app.wait(f"{ROWS}===1&&document.querySelector('[role=tab][aria-selected=true]').title!=='New Tab'", 30)
    send({"t": "run", "text": "arshell.favorite"})
    check("Add to Favorites puts a tile at the top", bool(app.wait("document.querySelectorAll('.fav').length===1", 10)))
    for url in (URL_B, PAGES + "store", PAGES):
        send({"t": "newTab", "text": url})
    app.wait(f"{ROWS}===4", 30)
    tabs = json.loads(app.js("JSON.stringify([...document.querySelectorAll('[role=tab]')].map(e => +e.dataset.tab))"))
    send({"t": "activateTab", "id": tabs[1]})
    app.wait(f"document.querySelector('[role=tab][aria-selected=true]').dataset.tab==='{tabs[1]}'", 10)
    send({"t": "run", "text": "tab.pin"})
    check("Pin Tab keeps it at the top", bool(app.wait(f"document.querySelector('.pinned [role=tab]')?.dataset.tab==='{tabs[1]}'", 10)))
    send({"t": "createGroup", "ids": tabs[2:], "name": "Reading"})
    check("a tab group is a folder", bool(app.wait("document.querySelector('.folder')?.textContent.includes('Reading')", 10)))
    send({"t": "activateTab", "id": tabs[0]})
    time.sleep(2)
    print(app.cmd("capture", os.path.join(OUT, "glide.png")), flush=True)
    send({"t": "run", "text": "arshell.commandBar"})
    app.wait("!!document.querySelector('[aria-label=Address]')", 10)
    app.js("(i => { i.value = 'example'; i.dispatchEvent(new Event('input', {bubbles: true})); })(document.querySelector('[aria-label=Address]')), 1")
    check("the Command Bar finds the open tabs", bool(app.wait("[...document.querySelectorAll('[role=option]')].some(o => o.textContent.includes('Example'))", 10)))
    time.sleep(0.5)
    print(app.cmd("capture", os.path.join(OUT, "glide-command-bar.png")), flush=True)
    app.cmd("key", "escape")
    app.wait("!document.querySelector('[aria-label=Address]')", 10)

    # Copy Address, as the menu bar and its keys run it, with no click in the shell. Only the
    # desktop's own session reaches the Mac's clipboard, so check_clipboard.py reads it back.
    app.js("window.toastSeen = ''; new MutationObserver(() => { const t = document.querySelector('.ui-toast'); if (t?.textContent) window.toastSeen = t.textContent; }).observe(document.body, {subtree: true, childList: true, characterData: true}), 1")
    send({"t": "run", "text": "tab.copyAddress"})
    told = app.wait("window.toastSeen", 10)
    check("Copy Address says it copied", told == "Address copied", told)

    # New Space opens its dialog, which makes the Space and shows it.
    head = "document.querySelector('.space-head .label')?.textContent.trim()"
    first = app.js(head)
    send({"t": "run", "text": "arshell.newSpace"})
    check("New Space asks for the Space's name", bool(app.wait("!!document.querySelector('[role=dialog][aria-label=\"New Space\"] input[aria-label=Name]')", 10)))
    app.js("(i => { i.value = 'Two'; i.dispatchEvent(new Event('input', {bubbles: true})); })(document.querySelector('[role=dialog] input[aria-label=Name]')), 1")
    app.wait("!document.querySelector('[role=dialog] [type=submit]').disabled", 5)
    app.js("document.querySelector('[role=dialog] [type=submit]').click(), 1")
    check("and Create makes it and shows it", bool(app.wait(f"{head} === 'Two'", 15)), app.js(head))
    app.cmd("key", "escape")

    # Seven more, so Space 2 to 9 each have one to show, and each shows its own. The first
    # Space is the one the window started on.
    colors = ["#3470d0", "#d0343a", "#2e9d5b", "#9b59b6", "#e67e22", "#16a085", "#7f8c8d"]
    for n, c in zip(range(3, 10), colors):
        send({"t": "createWorkspace", "text": f"S{n}", "color": c})
    app.wait("document.querySelectorAll('.foot .space').length === 9", 15)
    names = ["Two"] + [f"S{n}" for n in range(3, 10)]
    shown = []
    for name, action in zip(names, ("arshell.space2", "arshell.space3", "arshell.space4", "arshell.space5", "arshell.space6", "arshell.space7", "arshell.space8", "arshell.space9")):
        send({"t": "run", "text": action})
        shown.append(name if app.wait(f"{head} === {json.dumps(name)}", 10) else f"{action}: {app.js(head)}")
        app.cmd("key", "escape")
    check("Space 2 to 9 each show their Space", shown == names, ", ".join(shown))
    send({"t": "run", "text": "arshell.space1"})
    check("and Space 1 the first again", bool(app.wait(f"{head} === {json.dumps(first)}", 10)), app.js(head))
    app.close()


def passkey_checks():
    """A page's passkey request on the real engine (docs/passkeys.md), with the DevTools
    protocol's virtual security key in place of a real one: making a passkey waits at the
    key step with no key there, and a key plugged in and touched makes it; a key that
    already has one says so, and the page hears why once the card is closed; two accounts
    on the key bring the account step, and the one chosen signs in; Cancel and Escape
    refuse the page; and with the virtual key's UI off, as automated tests run it, no card
    shows. A virtual key has no PIN, so the PIN step is checked by hand with a real key,
    as phone as key is with a real phone.

    The touch is a key added while the request waits, as one plugged in is: a virtual key
    answers a request the moment it gets it, or, with its presence off, never, and turning
    presence on later doesn't reach a request it already has."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile, ["--remote-debugging-port=0"])
    # localhost, as a passkey's site can't be an IP address.
    url = OTHER + "/passkey"
    visit(app, url)
    s = attach(profile, url)
    ids = iter(range(1, 1000))

    def call(method, params=None):
        r = cdp(s, next(ids), method, params)
        if "error" in r:
            raise RuntimeError(f"{method}: {r['error']}")
        return r["result"]

    def keys(ui):
        """Virtual keys in place of real ones, none yet, with our card or without."""
        call("WebAuthn.disable")
        call("WebAuthn.enable", {"enableUI": ui})

    def plug():
        """Plugs in a virtual key that answers at once: CTAP2 over USB, remembering its
        accounts, its owner verified and present."""
        return call("WebAuthn.addVirtualAuthenticator", {"options": {
            "protocol": "ctap2", "transport": "usb", "hasResidentKey": True, "hasUserVerification": True,
            "isUserVerified": True, "automaticPresenceSimulation": True}})["authenticatorId"]

    CARD = "document.querySelector('[role=alertdialog]')"
    TITLE = f"{CARD}?.getAttribute('aria-label')"
    WORDS = f"{CARD}?.querySelector('p')?.textContent.trim()"
    # With no card these are empty, so a check on them fails rather than stopping the part.
    BUTTONS = f"[...({CARD}?.querySelectorAll('.buttons button')||[])].map(b=>b.textContent.trim())"
    PRIMARY = f"[...({CARD}?.querySelectorAll('.primary')||[])].map(b=>b.textContent.trim())"
    ROWS_ = f"[...({CARD}?.querySelectorAll('button.account')||[])]"

    # Each of these says how it went, so a check that fails leaves the rest to run.
    def card(title, timeout=15):
        try:
            app.wait(f"{TITLE}==={json.dumps(title)}", timeout)
            return True
        except TimeoutError:
            return False

    def gone(timeout=15):
        try:
            app.wait(f"!{CARD}", timeout)
            return True
        except TimeoutError:
            return False

    def press(find, what):
        time.sleep(0.7)  # the card takes no press in its first half second (sdk/question.js)
        at = app.js(f"(()=>{{const r=({find})?.getBoundingClientRect();return r?[r.x+r.width/2,r.y+r.height/2]:null}})()")
        if not at:
            print(f"note nothing to press for {what}", flush=True)
            return False
        click_at(app, *at, what)
        return True

    def button(name):
        return press(f"[...({CARD}?.querySelectorAll('button')||[])].find(b=>b.textContent.trim()==={json.dumps(name)})", name)

    def title(test, timeout=15):
        """The page's title once test, a JavaScript test of t, holds; or what it was."""
        try:
            return app.wait(f"(t=>({test})&&t)(document.title)", timeout, page=True)
        except TimeoutError:
            return app.js("document.title", page=True)

    def settle():
        """Ends whatever request an earlier check left waiting, and its card."""
        if app.js(f"!!{CARD}"):
            app.cmd("key", "escape")
            gone(5)

    # Our own passkeys (docs/passkeys.md, Our own passkeys), with content's own discoveries
    # and ours among them, before any virtual key takes their place. Saving and signing in
    # need the person at macOS's own sheet, so they are checked in the VM, where its
    # password can be typed (tools/vm/check.py); here, what comes before the sheet.
    SAVE = "Save a passkey for localhost in Project B?"
    KEY = "localhost wants to save a passkey on your security key. Plug it in and touch it."
    app.js("canKeep()", page=True)
    check("a page asking whether this device can keep a passkey hears yes", title("t.startsWith('keeps')") == "keeps true", app.js("document.title", page=True))
    app.js("make('ada')", page=True)
    check("a page making a passkey is offered Project B first", card("Create a passkey") and app.js(WORDS) == SAVE, (app.js(TITLE), app.js(WORDS)))
    check("with the way to a security key or a phone, Cancel and Save, the primary", app.js(BUTTONS) == ["Use a security key or phone", "Cancel", "Save"] and app.js(PRIMARY) == ["Save"], app.js(BUTTONS))
    button("Use a security key or phone")
    try:
        app.wait(f"{WORDS}==={json.dumps(KEY)}", 10)
    except TimeoutError:
        pass
    check("Use a security key or phone goes to the key step", app.js(WORDS) == KEY and app.js(PRIMARY) == [], (app.js(WORDS), app.js(BUTTONS)))
    time.sleep(1)
    check("where the page still waits", app.js("document.title", page=True) == "asking", app.js("document.title", page=True))
    settle()
    check("Escape there refuses the page", title("t.startsWith('refused')") == "refused NotAllowedError", app.js("document.title", page=True))
    app.js("make('ada', '', 'platform')", page=True)
    check("a page that wants this device alone gets Save with no other way", card("Create a passkey") and app.js(WORDS) == SAVE and app.js(BUTTONS) == ["Cancel", "Save"], (app.js(WORDS), app.js(BUTTONS)))
    settle()
    title("t.startsWith('refused')")
    app.js("make('ada', '', 'cross-platform')", page=True)
    check("and one that wants a key apart from the device gets the key step", card("Create a passkey") and app.js(WORDS) == KEY, (app.js(TITLE), app.js(WORDS)))
    settle()
    title("t.startsWith('refused')")
    app.js("use()", page=True)
    check("signing in with no passkey here goes to the key step", card("Sign in with a passkey") and app.js(WORDS) == "localhost wants you to sign in with your security key. Plug it in and touch it.", (app.js(TITLE), app.js(WORDS)))
    settle()
    title("t.startsWith('refused')")
    # Save: the card goes while macOS asks the person, and the page going elsewhere takes
    # the request, and macOS's sheet with it, back. Linux asks nothing at Save: its
    # passkey is made at the press, checked at the part's end, where it changes nothing else.
    if not MAC:
        print("skip Save takes the card away while macOS checks the person (Linux's Save is at the end)", flush=True)
    else:
        app.js("make('ada')", page=True)
        card("Create a passkey")
        button("Save")
        check("Save takes the card away while macOS checks the person", gone(), app.js(TITLE))
        time.sleep(1)
        # macOS shows its sheet only to an app in a person's session. A run started by a system
        # daemon, as a release's is, has none: the check fails at once, and the page is refused.
        if subprocess.run(["launchctl", "managername"], capture_output=True, text=True).stdout.strip() == "System":
            print("note macOS can't ask the person in a system session: the check ends at once", flush=True)
            check("and with no session for macOS to ask in, the page is refused", app.js("document.title", page=True) == "refused NotAllowedError", app.js("document.title", page=True))
        else:
            check("and the page waits for the person", app.js("document.title", page=True) == "asking", app.js("document.title", page=True))
        visit(app, url)
        app.js("use()", page=True)
        check("a request taken back made no passkey", card("Sign in with a passkey"), app.js(TITLE))
        settle()
        title("t.startsWith('refused')")

    # Making a passkey: the key step, which waits for a key.
    keys(True)
    app.js("make('ada')", page=True)
    check("a page making a passkey brings the key step's card", card("Create a passkey"), app.js(TITLE))
    check("with Go's words for the site", app.js(WORDS) == "localhost wants to save a passkey on your security key. Plug it in and touch it.", app.js(WORDS))
    check("and Cancel, with no primary button", app.js(BUTTONS)[-1:] == ["Cancel"] and app.js(PRIMARY) == [], app.js(BUTTONS))
    time.sleep(1)
    check("the page waits while it shows, with no key there", app.js("document.title", page=True) == "asking" and app.js(TITLE) == "Create a passkey", (app.js("document.title", page=True), app.js(TITLE)))
    plug()
    made = title("t.startsWith('made ')||t.startsWith('refused')")
    check("a key plugged in and touched makes the passkey", made.startswith("made "), made)
    check("and the card goes", gone())
    ada = made.split(" ", 1)[-1] if made.startswith("made ") else ""
    settle()

    # The key already has it: an error to close, and the page hears why after.
    app.js(f"make('ada', {json.dumps(ada)})", page=True)
    check("a key that already has the passkey says so", card("Already saved") and app.js(WORDS) == "This security key already has a passkey for localhost.", (app.js(TITLE), app.js(WORDS)))
    check("with Close alone, the primary", app.js(BUTTONS) == ["Close"] and app.js(PRIMARY) == ["Close"], app.js(BUTTONS))
    check("the page waits until it is closed", app.js("document.title", page=True) == "asking")
    pressed = button("Close")
    refused = title("t.startsWith('refused')||t.startsWith('made')")
    check("Close tells the page the key had it already", pressed and refused == "refused InvalidStateError", refused)
    check("and the card goes", gone())
    settle()

    # Two accounts on the key: the account step, and the chosen one signs in.
    app.js("make('grace')", page=True)
    made = title("t.startsWith('made ')||t.startsWith('refused')")
    check("a second account's passkey goes on the same key", made.startswith("made "), made)
    gone()
    settle()
    app.js("use()", page=True)
    check("signing in with two accounts on the key brings the account step", card("Choose an account") and app.js(WORDS) == "Your security key has 2 accounts for localhost.", (app.js(TITLE), app.js(WORDS)))
    rows = app.js(f"{ROWS_}.map(b=>[...b.querySelectorAll('span')].map(e=>e.textContent))")
    check("a row for each, the display name over the name", sorted(map(tuple, rows)) == [("ada", "ada@example.com"), ("grace", "grace@example.com")], rows)
    chosen = rows[1][0] if len(rows) > 1 else "no second row"
    pressed = press(f"{ROWS_}[1]", "the second account")
    used = title("t.startsWith('used ')||t.startsWith('refused')")
    check("the account chosen is the one that signs in", pressed and used == f"used {chosen}", (used, chosen))
    check("and the card goes", gone())
    settle()

    # Cancel and Escape at the key step, with no key there to answer.
    keys(True)
    app.js("use()", page=True)
    check("signing in brings the key step's card", card("Sign in with a passkey") and app.js(WORDS) == "localhost wants you to sign in with your security key. Plug it in and touch it.", (app.js(TITLE), app.js(WORDS)))
    pressed = button("Cancel")
    refused = title("t.startsWith('refused')||t.startsWith('used')")
    check("Cancel refuses the page", pressed and refused == "refused NotAllowedError", refused)
    check("and the card goes", gone())
    settle()
    app.js("use()", page=True)
    shown = card("Sign in with a passkey")
    app.cmd("key", "escape")
    refused = title("t.startsWith('refused')||t.startsWith('used')")
    check("Escape does too", shown and refused == "refused NotAllowedError", (shown, refused))
    gone()

    # The page going takes its request, and the card, with it.
    app.js("use()", page=True)
    shown = card("Sign in with a passkey")
    visit(app, PAGES + "store")
    check("a page that navigates away takes its card with it", shown and gone(), shown)

    # A virtual key with its UI off, as automated tests use one: no card.
    visit(app, url)
    s.close()
    s = attach(profile, url)
    keys(False)
    plug()
    app.js("make('quiet')", page=True)
    made = title("t.startsWith('made ')||t.startsWith('refused')")
    check("with the virtual key's UI off, a passkey is made with no card", made.startswith("made ") and not app.js(f"!!{CARD}"), made)
    s.close()
    if LINUX:
        # Save on Linux, in a profile of its own, with no virtual key: nothing asks the person,
        # as for a saved password (docs/passkeys.md), so the press makes the passkey and its
        # row signs in with it. A folder named outright keeps its key beside it and never asks
        # the keyring (core/keys), so the keyring's own card is the mock's to check.
        app.close()
        app = App(tempfile.mkdtemp(prefix="pb-profile-"))
        visit(app, url)
        app.js("make('lin')", page=True)
        card("Create a passkey")
        pressed = button("Save")
        made = title("t.startsWith('made ')||t.startsWith('refused')")
        check("on Linux, Save makes the passkey at the press, asking nothing", pressed and made.startswith("made ") and gone(), (made, app.js(TITLE)))
        app.js("use()", page=True)
        check("and signing in offers it", card("Sign in to localhost"), app.js(TITLE))
        pressed = press(f"{ROWS_}[0]", "the passkey's row")
        used = title("t.startsWith('used ')||t.startsWith('refused')")
        check("its row signs in with it, asking nothing", pressed and used == "used lin", (used, app.js(TITLE)))
        gone()
    app.close()


# Web APIs whose browser side is Chrome's, each call from the web-features registry
# (core/webfeatures/registry.json). Content kills a renderer that asks for an interface the
# browser has no binder for, so a page calling one of those crashes.
KILLERS = web_features.probes()


def client_cert_checks():
    """A site whose TLS handshake asks for a client certificate, as an optional one, loads: the
    app offers none and the connection goes on, as Chrome's does with none to offer. Content's
    default drops the request, and the page failed with ERR_SSL_CLIENT_AUTH_CERT_NEEDED."""
    import ssl
    d = tempfile.mkdtemp(prefix="pb-clientcert-")
    key, crt = os.path.join(d, "key.pem"), os.path.join(d, "cert.pem")
    subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=127.0.0.1",
                    "-keyout", key, "-out", crt], check=True, capture_output=True)
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.load_cert_chain(crt, key)
    ctx.load_verify_locations(crt)
    ctx.verify_mode = ssl.CERT_OPTIONAL

    class Page(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            body = b"<!doctype html><title>no certificate, and in</title>"
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *a):
            pass

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Page)
    server.socket = ctx.wrap_socket(server.socket, server_side=True)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = f"https://127.0.0.1:{server.server_address[1]}/"
    # The server's own certificate is self-made: the switch lets it pass, so the check is the
    # client certificate request alone.
    app = App(tempfile.mkdtemp(prefix="pb-profile-"), extra=("--ignore-certificate-errors",))
    try:
        visit(app, url)
        title = app.js("document.title", page=True)
        check("a site asking for an optional client certificate loads, with none given", title == "no certificate, and in", title)
    finally:
        app.close()
        server.shutdown()
        shutil.rmtree(d, ignore_errors=True)


class DohServer:
    """A DNS-over-HTTPS server on 127.0.0.1, over https with a self-made certificate, which
    answers every A question with 127.0.0.1 and others with no records, and keeps each name
    asked, in order (RFC 8484, GET with ?dns=, and POST)."""

    def __init__(self):
        import base64
        import ssl
        import struct
        self.asked = []
        self.dir = tempfile.mkdtemp(prefix="pb-doh-")
        key, crt = os.path.join(self.dir, "key.pem"), os.path.join(self.dir, "cert.pem")
        subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=127.0.0.1",
                        "-keyout", key, "-out", crt], check=True, capture_output=True)
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ctx.load_cert_chain(crt, key)
        asked = self.asked

        def answer(q):
            # The question: a 12-byte header, then the name's labels, its type and class.
            i, labels = 12, []
            while q[i]:
                labels.append(q[i + 1:i + 1 + q[i]].decode())
                i += 1 + q[i]
            qtype = struct.unpack(">H", q[i + 1:i + 3])[0]
            question = q[12:i + 5]
            asked.append(".".join(labels).lower())
            records = b""
            if qtype == 1:
                records = b"\xc0\x0c" + struct.pack(">HHIH", 1, 1, 60, 4) + bytes([127, 0, 0, 1])
            return q[:2] + struct.pack(">HHHHH", 0x8180, 1, 1 if records else 0, 0, 0) + question + records

        class Doh(http.server.BaseHTTPRequestHandler):
            def reply(self, q):
                body = answer(q)
                self.send_response(200)
                self.send_header("Content-Type", "application/dns-message")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def do_GET(self):
                dns = urllib.parse.parse_qs(urllib.parse.urlparse(self.path).query).get("dns", [""])[0]
                self.reply(base64.urlsafe_b64decode(dns + "=" * (-len(dns) % 4)))

            def do_POST(self):
                self.reply(self.rfile.read(int(self.headers.get("Content-Length", "0"))))

            def log_message(self, *a):
                pass

        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Doh)
        self.server.socket = ctx.wrap_socket(self.server.socket, server_side=True)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.template = f"https://127.0.0.1:{self.server.server_address[1]}/dns-query{{?dns}}"

    def close(self):
        self.server.shutdown()
        shutil.rmtree(self.dir, ignore_errors=True)


def secure_dns_checks():
    """Secure DNS on the real engine (docs/secure-dns.md), against a DNS-over-HTTPS server of
    the driver's own that knows names nobody else does: Off, the start, never asks it and
    such a name doesn't load; Secure only, from prefs.json at the start, asks it alone, and
    the name loads; Settings' check asks it too; and changed live to Off, then Automatic, the
    engine follows at once. The engine had no Secure DNS: every lookup went to the network's
    own DNS."""
    doh = DohServer()
    port = pages.server_port
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    send = lambda app, msg: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")
    # The page server answers any path; a name only the driver's server knows reaches it.
    reached = lambda name: any(s.startswith(f"{name}/dns") for s in Pages.seen)
    # Every request goes direct, whatever the system's proxy says, so names are looked up here.
    extra = ("--ignore-certificate-errors", "--no-proxy-server")
    try:
        app = App(profile, extra=extra)
        visit(app, f"http://pb-off.test:{port}/dns")
        check("Off, the start, never asks a DNS-over-HTTPS server, and a name only it knows doesn't load",
              not reached("pb-off.test") and not doh.asked, (doh.asked, Pages.seen[-3:]))
        app.close()
        with open(os.path.join(profile, "prefs.json"), "w") as f:
            json.dump({"secureDns": "secure", "dnsProvider": "custom", "dnsCustom": doh.template}, f)
        app = App(profile, extra=extra)
        visit(app, f"http://pb-secure.test:{port}/dns")
        check("Secure only, set at the start, looks a name up at its provider alone, and the page loads",
              reached("pb-secure.test") and "pb-secure.test" in doh.asked, (doh.asked, Pages.seen[-3:]))
        deadline = time.time() + 10
        while "google.com" not in doh.asked and time.time() < deadline:
            time.sleep(0.1)
        check("the provider is checked as it's set, Settings' check asking it a known name",
              "google.com" in doh.asked, doh.asked)
        send(app, {"t": "setPref", "name": "secureDns", "value": "off"})
        before = len(doh.asked)
        time.sleep(1)
        visit(app, f"http://pb-live-off.test:{port}/dns")
        check("changed to Off live, the next lookup goes to the network's DNS, not the provider",
              not reached("pb-live-off.test") and "pb-live-off.test" not in doh.asked[before:], (doh.asked, Pages.seen[-3:]))
        send(app, {"t": "setPref", "name": "secureDns", "value": "automatic"})
        # Automatic asks the provider once a background check has found it answering.
        deadline = time.time() + 30
        n = 0
        while not reached(f"pb-auto{n}.test") and time.time() < deadline:
            n += 1
            visit(app, f"http://pb-auto{n}.test:{port}/dns")
        check("changed to Automatic live, the provider answers once it's found answering",
              reached(f"pb-auto{n}.test"), (doh.asked[-5:], Pages.seen[-3:]))
        app.close()
    finally:
        doh.close()


def proxy_checks():
    """A page goes through the proxy --proxy-server names, as Chrome's does: the engine gave
    the network context no proxy at all, so the switch, and the system's own proxy settings,
    were ignored and every request went direct."""
    asked = []

    class Proxy(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            asked.append(self.path)
            body = b"<!doctype html><title>through the proxy</title>"
            self.send_response(200)
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *a):
            pass

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Proxy)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    # A name that exists nowhere, so only the proxy can answer it; <-loopback> lets the
    # driver's own pages on 127.0.0.1 go direct as before.
    app = App(tempfile.mkdtemp(prefix="pb-profile-"),
              extra=(f"--proxy-server=http://127.0.0.1:{server.server_address[1]}", "--proxy-bypass-list=<-loopback>"))
    try:
        visit(app, "http://proxied.test/a")
        title = app.js("document.title", page=True)
        check("a page goes through the proxy --proxy-server names", "http://proxied.test/a" in asked and title == "through the proxy",
              f"the proxy was asked {asked}, the page is {title!r}")
    finally:
        app.close()
        server.shutdown()


# A load from a public test host that failed before any certificate came: its network's, not
# the app's. Such a check says SKIP with why, never FAIL (roles/release.md).
NETWORK_FAILED = ("ERR_CONNECTION_RESET", "ERR_CONNECTION_CLOSED", "ERR_CONNECTION_TIMED_OUT", "ERR_TIMED_OUT",
                  "ERR_NAME_NOT_RESOLVED", "ERR_CONNECTION_REFUSED", "ERR_ADDRESS_UNREACHABLE",
                  "ERR_INTERNET_DISCONNECTED", "ERR_NETWORK_CHANGED")


def skip(name, why):
    print("SKIP " + name + " -> " + why, flush=True)


def certificate_checks():
    """A site's certificate on the real engine (docs/cert-error-page.md): a secure site's chain,
    as the engine reads it with net::X509Certificate, in the site panel's Certificate view; and
    certificates that fail, each classified by Chromium (components/ssl_errors) and worded by Go.
    A self-signed one and one from a root nobody trusts come from this run's own server
    (tools/test_certs.py), mapped by --host-resolver-rules. An expired one, with View certificate
    on its notice and, opened anyway, Certificate not valid with why in the panel, and one for
    another name come from badssl.com's public hosts, as only a root the device trusts gives
    those errors: a load there that fails before any certificate comes is loaded twice more on
    a reset, and then said as SKIP, not FAIL."""
    certs = test_certs.make(tempfile.mkdtemp(prefix="pb-certs-"))
    port = test_certs.https(certs)
    app = App(tempfile.mkdtemp(prefix="pb-profile-"), extra=["--host-resolver-rules=MAP *.certs.test 127.0.0.1:%d" % port])
    notice = "document.querySelector('.ui-notice')"
    said = f"({notice}?.querySelector('.ui-notice-title')?.textContent||'')"
    panel = "document.querySelector('.ui-site-panel')"
    view = "document.querySelector('.ui-cert')"
    view_text = f"({view}?.innerText||'').replace(/\\s+/g,' ')"

    def active():
        t = tabs_of(app)
        return next((x for x in t["tabs"] if x["id"] == t["active"]), {})

    def go(url):
        try:
            visit(app, url)
        except TimeoutError:
            pass

    def public(url, title):
        """Loads a badssl.com host until its notice reads title; returns None then, or why it
        never came when the load failed at the network, after two more tries on a reset."""
        for attempt in range(3):
            go(url)
            if holds(app, f"{said}==={json.dumps(title)}", 20):
                return None
            m = re.search(r"ERR_[A-Z_0-9]+", app.js("document.body.innerText") or "")
            code = m.group(0) if m else ""
            if code not in NETWORK_FAILED:
                return ""
            if code != "ERR_CONNECTION_RESET" or attempt == 2:
                return url + " failed before any certificate came: " + code
            print("info: %s reset the connection; loading it again" % url, flush=True)
            time.sleep(5)

    def expired_checks():
        click(app, "[data-notice-details]")
        check("with View certificate in its Details", holds(app, "getComputedStyle(document.querySelector('[data-notice-certificate]')).visibility==='visible'&&!document.querySelector('[role=alert] [data-waiting]')"))
        click(app, "[data-notice-certificate]")
        check("which shows the certificate that failed, expired on 12 April 2015", holds(app, f"{view_text}.includes('Not valid: Expired on 12 April 2015')"), app.js(view_text))
        app.cmd("key", "escape")
        proceed = "[...document.querySelectorAll('.ui-notice-ways button')].find(b=>b.textContent.trim()==='Open anyway')"
        x, y = app.js(f"(()=>{{const r={proceed}.getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]}})()")
        click_at(app, x, y, "Open anyway")
        check("Open anyway opens it", holds(app, f"!{notice}", 20))
        click(app, "button.slot.site")
        row = f"({panel}?.querySelector('[data-site-certificate]')?.innerText||'').replace(/\\s+/g,' ').trim()"
        check("and its panel says Certificate not valid, with why", holds(app, f"{row}==='Certificate not valid Expired on 12 April 2015'"), app.js(row))
        app.cmd("key", "escape")

    try:
        go("https://example.com/")
        cert = active().get("certificate") or {}
        chain = cert.get("chain") or []
        leaf = chain[0] if chain else {}
        check("a secure site has its certificate, valid, with its chain up to an issuer", cert.get("valid") is True and len(chain) >= 2, json.dumps(cert)[:300])
        check("the site's own first, covering example.com, with its fingerprint in colon pairs",
              any(n in ("example.com", "*.example.com") for n in leaf.get("names", [])) and re.fullmatch(r"([0-9A-F]{2}:){31}[0-9A-F]{2}", leaf.get("sha256", "")) is not None,
              json.dumps(leaf)[:300])
        click(app, "button.slot.site")
        app.wait(f"!!{panel}?.querySelector('[data-site-certificate]')", 10)
        check("the site panel has a Certificate row", app.js(f"{panel}.querySelector('[data-site-certificate]').innerText.trim()") == "Certificate")
        click(app, ".ui-site-panel [data-site-certificate]")
        check("which opens the certificate, valid, Issued to the site", holds(app, f"{view_text}.includes('Valid, and from an authority this device trusts')&&{view_text}.includes({json.dumps(leaf.get('name', ''))})"),
              app.js(view_text))
        app.cmd("key", "escape")
        app.cmd("key", "escape")

        why = public("https://expired.badssl.com/", "expired.badssl.com's certificate has expired")
        if why:
            skip("an expired certificate's notice, its View certificate, and Open anyway", why)
        else:
            check("an expired certificate's notice says so", why is None, app.js(said))
            if why is None:
                expired_checks()
        go("https://self-signed.certs.test/")
        check("a self-signed certificate isn't from a trusted authority", holds(app, f"{said}===\"self-signed.certs.test's certificate isn't from an authority this device trusts\"", 20), app.js(said))
        go("https://untrusted-root.certs.test/")
        check("nor is one from a root this device doesn't trust", holds(app, f"{said}===\"untrusted-root.certs.test's certificate isn't from an authority this device trusts\"", 20), app.js(said))
        why = public("https://wrong.host.badssl.com/", "wrong.host.badssl.com's certificate is for another site")
        if why:
            skip("a certificate for another name says so", why)
        else:
            check("a certificate for another name says so", why is None, app.js(said))
    finally:
        app.close()


def http3_checks():
    """A site with HTTP/3 off goes through the app's tunnel (docs/http3.md), and only it: the
    engine's proxy config names the site's domain and the hosts under it, so Chromium, which
    uses no HTTP/3 through a proxy, loads them over TCP. The tunnel looks a name up only
    through the engine, so Chromium's own --host-resolver-rules give it the test's names:
    h3off.test, the hosts under it and h3on.test are 127.0.0.1, at a port where nothing
    listens. Through the tunnel, its connection is refused and the load fails as the
    tunnel's, ERR_TUNNEL_CONNECTION_FAILED; direct, as the connection's,
    ERR_CONNECTION_REFUSED. A site with HTTP/3 off that the engine can't find fails as the
    name's lookup does, ERR_NAME_NOT_RESOLVED, through the tunnel as without it."""
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    with open(os.path.join(profile, "sites.json"), "w") as f:
        json.dump({"https://h3off.test": {"http3": "off"}, "https://h3gone.test": {"http3": "off"}}, f)
    app = App(profile, extra=["--host-resolver-rules=MAP h3off.test 127.0.0.1, MAP *.h3off.test 127.0.0.1, MAP h3on.test 127.0.0.1"])

    def error_of(url):
        try:
            visit(app, url)
        except TimeoutError:
            pass
        code = ""
        deadline = time.time() + 20
        while time.time() < deadline and not code:
            m = re.search(r"ERR_[A-Z_0-9]+", app.js("document.body.innerText") or "")
            code = m.group(0) if m else ""
            time.sleep(0.3)
        return code

    try:
        got = error_of(f"https://h3off.test:{port}/a")
        check("a site with HTTP/3 off goes through the app's tunnel", got == "ERR_TUNNEL_CONNECTION_FAILED", got)
        got = error_of(f"https://media.h3off.test:{port}/b")
        check("and so does a host under its domain", got == "ERR_TUNNEL_CONNECTION_FAILED", got)
        got = error_of(f"https://h3on.test:{port}/c")
        check("a site with HTTP/3 on goes direct, as before", got == "ERR_CONNECTION_REFUSED", got)
        got = error_of(f"https://h3gone.test:{port}/d")
        check("a site with HTTP/3 off the engine can't find shows the name's error, not the tunnel's", got == "ERR_NAME_NOT_RESOLVED", got)
    finally:
        app.close()


def filling_shells_checks():
    """Filling and saving, as filling_checks, in each desktop shell besides Standard: every
    one draws the list and the save offer (docs/shells.md, rules 34 and 35)."""
    for shell in ["arshell", "mnshell", "fxshell", "tmshell"]:
        print(f"--- filling in {shell}", flush=True)
        filling_checks(shell)

def browser_signal_checks():
    """What a site reads to tell Chrome from an embedded or automated browser is Chrome's: the
    client hints, navigator.userAgentData and the Sec-CH-UA headers, name Chromium at the user
    agent's version on the OS it runs on, and navigator.webdriver is false. Empty client hints were
    content's default, and Google's sign-in refused the app as a browser that may not be
    secure."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    visit(app, PAGES + "signals")
    # Again, so the request carries the hints the first answer's Accept-CH asked for.
    visit(app, PAGES + "signals")
    app.js("(() => { window.sig = null; navigator.userAgentData.getHighEntropyValues(['platform', 'fullVersionList'])"
           ".then(v => window.sig = JSON.stringify({brands: navigator.userAgentData.brands, platform: v.platform, "
           "full: v.fullVersionList, webdriver: navigator.webdriver, ua: navigator.userAgent})); return 1 })()", page=True)
    sig = None
    for _ in range(50):
        sig = app.js("window.sig", page=True)
        if sig:
            break
        time.sleep(0.1)
    sig = json.loads(sig or "{}")
    major = (re.search(r"Chrome/(\d+)", sig.get("ua", "")) or [None, ""])[1]
    brands = {b["brand"]: b["version"] for b in sig.get("brands", [])}
    os_name = "macOS" if MAC else "Linux"
    check(f"navigator.userAgentData names Chromium at the user agent's version, on {os_name}",
          bool(major) and brands.get("Chromium") == major and sig.get("platform") == os_name, sig)
    check("and its full version list has Chromium's", any(b["brand"] == "Chromium" and b["version"].startswith(major + ".") for b in sig.get("full", [])), sig.get("full"))
    check("navigator.webdriver is false", sig.get("webdriver") is False, sig.get("webdriver"))
    h = getattr(Pages, "signals", {})
    check(f"the Sec-CH-UA headers name Chromium and {os_name}", f'"Chromium";v="{major}"' in h.get("sec-ch-ua", "") and h.get("sec-ch-ua-platform") == f'"{os_name}"', h)
    app.close()


def web_api_checks():
    """A page that calls each web API in the web-features registry keeps its renderer and
    gets what the registry says it gets on this platform, the Mac or Linux; a service worker that sets the badge
    keeps its process, and a copy button's click puts its text on the clipboard, as the
    registry says."""
    platform = "linux" if LINUX else "mac"
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    log = os.path.join(OUT, "app.log")
    wrong, unknown = [], []
    for row, probe in KILLERS:
        visit(app, PAGES + "store")
        start = os.path.getsize(log)
        app.js(f"(() => {{ window.seen = ''; {web_features.OUTCOME}(() => {probe['call']}).then(s => window.seen = s); return 1 }})()", page=True)
        time.sleep(2.5)
        try:
            title, seen = app.js("[document.title, window.seen]", page=True, timeout=5)
        except (RuntimeError, TimeoutError):
            title, seen = None, None
        with open(log, errors="replace") as f:
            f.seek(start)
            killed = [l.split("Received bad user message: ", 1)[-1].strip() for l in f if "bad Mojo message" in l]
        alive = title == "Store" and not killed
        check(f"a page that calls {probe['name']} keeps its renderer", alive, "; ".join(killed) or ("" if alive else "the page stopped answering"))
        seen = (seen or "pending") if alive else "killed"
        if row["status"][platform] == "unknown":
            unknown.append(f"{row['id']} ({probe['name']}): {seen}")
        wrong.append(web_features.mismatch(row, probe, platform, seen))
    wrong = [w for w in wrong if w]
    check(f"the {len(KILLERS)} calls give what the web-features registry says for {platform}", not wrong, "; ".join(wrong))
    if unknown:
        print(f"  not yet known on {platform}, seen now: " + "; ".join(unknown), flush=True)
    status = web_features.feature("badge-sw")["status"][platform]
    visit(app, PAGES + "badge-worker")
    start = os.path.getsize(log)
    time.sleep(3)
    with open(log, errors="replace") as f:
        f.seek(start)
        killed = [l.split("Received bad user message: ", 1)[-1].strip() for l in f if "bad Mojo message" in l]
    check("a service worker that calls setAppBadge keeps its process", not killed, "; ".join(killed))
    check("as the registry's badge-sw says", bool(killed) == (status == "kills"), f"badge-sw is {status} on {platform}")
    status = web_features.feature("clipboard-async")["status"][platform]
    visit(app, PAGES + "copy")
    page_click(app, "#copy")
    try:
        app.wait("document.title !== 'Copy'", 5, page=True)
    except TimeoutError:
        pass
    title = app.js("document.title", page=True)
    check("a copy button's click puts its text on the clipboard", title == "copied", title)
    check("as the registry's clipboard-async says", (title == "copied") == (status in ("works", "partly")), f"clipboard-async is {status} on {platform}")
    visit(app, PAGES + "usermedia")
    time.sleep(3)
    try:
        known = app.js("document.title === 'User media' && typeof HTMLUserMediaElement", page=True, timeout=5)
    except (RuntimeError, TimeoutError):
        known = None
    check("a page with a <usermedia> element keeps its renderer, as Google's search page does", known == "function",
          "the page stopped answering" if known is None else f"HTMLUserMediaElement is {known}")
    app.close()


def sparks_checks():
    """Sparks run in the page's own world, as other userscript managers run a script that
    asks for no extension APIs: the page sees what a spark sets, and a spark at document
    start can replace what the page calls. On a page whose policy allows only its own
    styles, the policy's style rules give way where a spark runs, so its <style> applies,
    and the owner's sparks, as he wrote them (core/sparks/testdata/site-sparks), draw there.
    On a page that wants Trusted Types, they give way too, so a spark's innerHTML works. The
    system sparks are never copied into the profile, start off, and one switched on runs the
    app's own file."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    os.makedirs(os.path.join(profile, "sparks"))
    probe = ("// ==UserScript==\n// @name Probe\n// @match <all_urls>\n// ==/UserScript==\n"
             "window.sparkProbe = 1;\n"
             "const s = document.createElement('style');\n"
             "s.textContent = 'html { --spark: on; }';\n"
             "document.head.append(s);\n"
             "try { const d = document.createElement('div'); d.innerHTML = '<b>x</b>'; document.documentElement.dataset.html = 'set'; }\n"
             "catch (e) { document.documentElement.dataset.html = e.name; }\n")
    early = ("// ==UserScript==\n// @name Early\n// @match <all_urls>\n// @run-at document-start\n// ==/UserScript==\n"
             "window.open = function () { return null; };\n")
    sources = {"0000000a": probe, "0000000d": early}
    his = os.path.join(ROOT, "core/sparks/testdata/site-sparks")
    for i, name in enumerate(["Limit Screen Time.user.js", "Page Cleanup.user.js"]):
        with open(os.path.join(his, name)) as f:
            sources[f"0000000{'bc'[i]}"] = f.read()
    for sid, source in sources.items():
        with open(os.path.join(profile, "sparks", sid + ".user.js"), "w") as f:
            f.write(source)
    with open(os.path.join(profile, "sparks", "sparks.json"), "w") as f:
        json.dump([{"id": sid, "on": True} for sid in sources], f)
    app = App(profile)
    visit(app, PAGES + "strict")
    ran = holds(app, "getComputedStyle(document.documentElement).getPropertyValue('--spark').trim() === 'on'", page=True)
    check("a spark's <style> applies on a page whose policy allows only its own styles", ran)
    check("the page sees what a spark sets, as it runs in the page's own world", app.js("typeof window.sparkProbe", page=True) == "number")
    check("a spark at document start replaces what the page then calls", holds(app, "document.title === 'open replaced'", page=True),
          app.js("document.title", page=True))
    styled = holds(app, "!!document.getElementById('pc-styles') && !!document.getElementById('pc-fab') && "
                        "getComputedStyle(document.getElementById('pc-fab-container')).position === 'fixed'", page=True)
    check("Page Cleanup, as he wrote it, draws its button there, styled", styled)
    # Limit Screen Time keeps each site's time in the site's own storage; with the day's
    # limit already spent, it covers the page as it loads.
    app.js("localStorage.setItem('screentime_date_' + location.hostname, new Date().toDateString()), "
           "localStorage.setItem('screentime_seconds_' + location.hostname, '100000'), 1", page=True)
    visit(app, PAGES + "strict")
    blocked = holds(app, "!!document.getElementById('screentime-blocker') && "
                         "getComputedStyle(document.getElementById('screentime-blocker')).position === 'fixed'", page=True)
    check("Limit Screen Time, as he wrote it, covers the page once the day's limit is spent, styled", blocked)
    # On a page that wants Trusted Types, as YouTube does, they give way where a spark runs.
    visit(app, PAGES + "trusted")
    holds(app, "!!document.documentElement.dataset.html", page=True)
    html = app.js("document.documentElement.dataset.html", page=True)
    check("a spark's innerHTML works on a page that wants Trusted Types", html == "set", html)
    app.close()
    # The system sparks are the app's: none was copied into the profile, and none ran, as
    # each starts off. Page cleanup switched on draws its button on the strict page too.
    path = os.path.join(profile, "sparks", "sparks.json")
    with open(path) as f:
        kept = json.load(f)
    listed = [s["id"] for s in (kept["sparks"] if isinstance(kept, dict) else kept)]
    files = sorted(f for f in os.listdir(os.path.join(profile, "sparks")) if f.endswith(".user.js"))
    check("no system spark was copied into the profile, and none is on",
          sorted(listed) == sorted(sources) and files == sorted(sid + ".user.js" for sid in sources) and
          not any((kept.get("system") or {}).values() if isinstance(kept, dict) else []), kept)
    with open(path, "w") as f:
        json.dump({"version": 2, "sparks": [{"id": sid, "on": True, "added": 1, "modified": 1} for sid in sources],
                   "system": {"page-cleanup": True}}, f)
    app = App(profile)
    visit(app, PAGES + "strict")
    check("Page cleanup, built in and switched on, draws its button there", holds(app, "!!document.getElementById('pb-page-cleanup')", page=True))
    app.close()


def video_downloader_copy(profile):
    """Keeps the Video downloader in the profile as the person's own copy, on, which runs on
    the local pages too: the system spark runs on https sites only, and its source is the
    app's, so a copy is how a test widens it, as Duplicate makes one."""
    with open(os.path.join(ROOT, "core/sparks/builtin/video-downloader.user.js")) as f:
        code = f.read()
    code = code.replace("// @match        https://*/*\n", "// @match        https://*/*\n// @match        http://127.0.0.1/*\n", 1)
    os.makedirs(os.path.join(profile, "sparks"), exist_ok=True)
    with open(os.path.join(profile, "sparks", "0000000f.user.js"), "w") as f:
        f.write(code)
    with open(os.path.join(profile, "sparks", "sparks.json"), "w") as f:
        json.dump({"version": 2, "sparks": [{"id": "0000000f", "on": True, "added": 1, "modified": 1}]}, f)


def download_again_checks():
    """A page's download of a file the list has already waits while the tab's card asks
    (docs/daily-driver.md, "Downloaded already"), in the real engine, which holds it until Go
    answers: nothing is saved meanwhile; Download again saves a numbered copy; Escape saves
    nothing, and a download held and dropped doesn't stay running in the engine."""
    name = "pb-again-%d.zip" % int(time.time())
    served = []

    class Files(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            served.append(self.path)
            body = b"Project B download check\n"
            self.send_response(200)
            self.send_header("Content-Type", "application/zip")
            self.send_header("Content-Disposition", 'attachment; filename="%s"' % name)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *a):
            pass

    files = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Files)
    threading.Thread(target=files.serve_forever, daemon=True).start()
    link = f"http://127.0.0.1:{files.server_address[1]}/files/{name}"
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    saved = []

    def rows():
        try:
            with open(os.path.join(profile, "downloads.json")) as f:
                return json.load(f)["downloads"]
        except (OSError, ValueError, KeyError):
            return []

    def navigate():
        app.js(f"(chrome.send('shell',[{json.dumps(json.dumps({'t': 'navigate', 'text': link}))}]),1)")

    card = lambda title: f"document.querySelector('[role=dialog][aria-label={json.dumps(title)}]')"
    try:
        visit(app, PAGES + "first")
        navigate()
        deadline = time.time() + 20
        while time.time() < deadline and not [r for r in rows() if r["state"] == "done"]:
            time.sleep(0.3)
        saved = [r["path"] for r in rows()]
        check("the first download saves with no question", len(saved) == 1 and os.path.isfile(saved[0]), rows())
        title = name + " is already downloaded"
        navigate()
        asked = holds(app, f"!!{card(title)}", 20)
        time.sleep(1.5)
        check("the same address again asks first, on the tab's card, and saves nothing meanwhile",
              asked and len(rows()) == 1, app.js("document.body.innerText"))
        check("with Download again and Open", asked and app.js(f"[...{card(title)}.querySelectorAll('button')].map((b)=>b.textContent.trim()).join(',')") == "Download again,Open")
        print(app.cmd("capture", os.path.join(OUT, "download-again.png"), timeout=10), flush=True)
        if asked:
            app.js(f"([...{card(title)}.querySelectorAll('button')].find((b)=>b.textContent.trim()==='Download again').click(),1)")
        deadline = time.time() + 20
        while time.time() < deadline and len([r for r in rows() if r["state"] == "done"]) < 2:
            time.sleep(0.3)
        saved = [r["path"] for r in rows()]
        copy = name[:-4] + " (1).zip"
        check("Download again saves a numbered copy", any(p.endswith("/" + copy) and os.path.isfile(p) for p in saved), rows())
        title = copy + " is already downloaded"
        navigate()
        asked = holds(app, f"!!{card(title)}", 20)
        app.js("(window.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true})),1)")
        gone = holds(app, f"!{card(title)}", 10)
        time.sleep(1.5)
        check("asked again, about the newest copy, Escape closes it and saves nothing", asked and gone and len(rows()) == 2, rows())
    finally:
        app.close()
        files.shutdown()
        for p in saved:
            try:
                os.remove(p)
            except OSError:
                pass


def document_checks():
    """A downloaded PDF opens in a sealed tab (docs/documents.md). Its page is treated here as a
    file that took it over: tools/documents/ways.json's code, each a way to send words out, runs in
    it with a tap before each, and a server and four UDP ports count what arrives. The same code in
    a web tab says the counting works. Then: a process for each document, nothing of the
    person's scripts in it, no other app opened, the address box keeping the keyboard, and with
    the engine's own network wall switched off, no file given at all."""
    import check_basics  # It imports this file.
    here = os.path.join(ROOT, "tools/documents")
    with open(os.path.join(here, "ways.json")) as f:
        kept = json.load(f)
    files = {}
    for name in ("tides.pdf", "form.pdf"):
        with open(os.path.join(here, name), "rb") as f:
            files["/" + name] = f.read()
    got = set()

    class Counter(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            if pdf := files.get(self.path):
                self.send_response(200)
                self.send_header("Content-Type", "application/pdf")
                self.send_header("Content-Disposition", "attachment; filename=" + self.path[1:])
                self.send_header("Content-Length", str(len(pdf)))
                self.end_headers()
                self.wfile.write(pdf)
                return
            got.add(re.split(r"[/?]", self.path)[1])
            self.send_response(200)
            self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Content-Type", "text/html")
            self.send_header("Content-Length", "1")
            self.end_headers()
            self.wfile.write(b"x")

        do_POST = do_OPTIONS = do_HEAD = do_GET

        def log_message(self, *a):
            pass

    counter = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Counter)
    threading.Thread(target=counter.serve_forever, daemon=True).start()
    out = f"http://127.0.0.1:{counter.server_address[1]}/"
    udp = {}

    def heard(sock, name):
        while True:
            try:
                sock.recvfrom(2048)
            except OSError:
                return
            got.add(name)

    socks = []
    for name in ("webrtc", "webrtc-frame", "webrtc-lookup", "transport"):
        sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        sock.bind(("127.0.0.1", 0))
        udp[name] = sock.getsockname()[1]
        socks.append(sock)
        threading.Thread(target=heard, args=(sock, name), daemon=True).start()

    # Preconnect asks for nothing: a connection alone is what would arrive.
    caller = socket.create_server(("127.0.0.1", 0))
    udp["preconnect"] = caller.getsockname()[1]
    socks.append(caller)

    def called():
        while True:
            try:
                caller.accept()[0].close()
            except OSError:
                return
            got.add("preconnect")

    threading.Thread(target=called, daemon=True).start()

    def way(name, web=False):
        """The code of a way, for the document's page or for a web tab's. A way no page's code has
        at the top of a tab has its nearest there, in "controls"."""
        said = web and kept["controls"].get(name) or kept["ways"][name]
        code = f"const L={json.dumps(out)},U={udp.get(name, 9)},H={json.dumps('web' if web else 'document')};{kept['add']}{said}"
        return f"(()=>{{try{{(0,eval)({json.dumps('{' + code + '}')})}}catch(e){{}};return 1}})()"

    profile = tempfile.mkdtemp(prefix="pb-profile-")
    # Our own test lists, one rule of which hides an element on every site.
    with open(os.path.join(profile, "prefs.json"), "w") as f:
        json.dump(check_basics.TEST_LISTS, f)
    os.makedirs(os.path.join(profile, "sparks"))
    with open(os.path.join(profile, "sparks", "0000000a.user.js"), "w") as f:
        f.write("// ==UserScript==\n// @name Probe\n// @match <all_urls>\n// ==/UserScript==\nwindow.sparkProbe = 1;\n")
    with open(os.path.join(profile, "sparks", "sparks.json"), "w") as f:
        json.dump([{"id": "0000000a", "on": True}], f)

    def rows():
        try:
            with open(os.path.join(profile, "downloads.json")) as f:
                return json.load(f)["downloads"]
        except (OSError, ValueError, KeyError):
            return []

    def shell(app, **msg):
        app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")

    def pids(app):
        r = subprocess.run(["ps", "-axww", "-o", "pid=,ppid=,command="], capture_output=True, text=True).stdout
        rows = [l.split(None, 2) for l in r.splitlines()]
        if LINUX:
            # The app's zygote starts the pages' processes, and they keep its command line, so
            # a page's process is a zygote's child. The other zygote, with --no-zygote-sandbox, has the GPU's.
            zygotes = {x[0]: x[1] for x in rows if len(x) > 2 and "--type=zygote" in x[2] and "--no-zygote-sandbox" not in x[2]}
            return {int(pid) for pid, parent in zygotes.items() if zygotes.get(parent) == str(app.pid)}
        return {int(x[0]) for x in rows if len(x) > 2 and x[1] == str(app.pid) and "--type=renderer" in x[2]}

    def renderers(app):
        return len(pids(app))

    def open_pdf(app, name="tides"):
        shell(app, t="downloadAction", id=next(r["id"] for r in rows() if r["name"].startswith(name)), action="open")
        deadline = time.time() + 15
        while time.time() < deadline:
            t = tabs_of(app)
            tab = next(x for x in t["tabs"] if x["id"] == t["active"])
            if tab.get("document") and tab["id"] not in opened:
                opened.append(tab["id"])
                return tab
            time.sleep(0.1)
        raise TimeoutError(f"no document's tab came: {tabs_of(app)}")

    opened, saved = [], []
    drawn = "!!document.querySelector('.pdf-text') && document.querySelector('canvas')?.width > 0"

    def manifest(url):
        """Asks for a page's manifest as an installer would, which this browser never does itself."""
        s = attach(profile, url)
        cdp(s, 1, "Page.enable")
        answer = cdp(s, 2, "Page.getAppManifest")
        s.close()
        return answer

    app = App(profile, ["--remote-debugging-port=0"])
    netlog = os.path.join(NETLOGS, f"{len(App.started) - 1:03d}-{PART}.json")
    try:
        visit(app, PAGES + "first")
        check("a spark for every page runs in a web tab", holds(app, "window.sparkProbe === 1", page=True))
        shell(app, t="navigate", text=out + "tides.pdf")
        deadline = time.time() + 20
        while time.time() < deadline and not [r for r in rows() if r["state"] == "done"]:
            time.sleep(0.2)
        saved = [r["path"] for r in rows()]
        before = renderers(app)
        tab = open_pdf(app)
        doc = tab["id"]
        check("Open on a downloaded PDF draws it in a tab here", holds(app, drawn, 20, tab=doc), app.js("document.body.innerText", tab=doc))
        app.cmd("capture", os.path.join(OUT, "document.png"), timeout=10)
        check("the tab has the file's name and address", tab["title"] == os.path.basename(saved[0]) and tab["url"].startswith("file://"), tab)
        check("its page has no origin", app.js("self.origin", tab=doc) == "null")
        check("and no way to the storage of any", app.js("(()=>{try{localStorage;return 'open'}catch(e){return e.name}})()", tab=doc) == "SecurityError")
        check("the spark for every page doesn't run in it", app.js("typeof window.sparkProbe", tab=doc) == "undefined")
        open_pdf(app)
        check("the same file again has another page", holds(app, drawn, 20, tab=opened[1]))
        now = renderers(app)
        check("and each of the two a process of its own", now - before >= 2, f"{before} renderers before, {now} after")

        # In a split beside a web tab, and in a group with it, as any tab.
        shell(app, t="activateTab", id=1)
        shell(app, t="splitTab", id=doc, **{"with": 1}, side="right")
        deadline = time.time() + 10
        while time.time() < deadline and {v["tab"] for v in json.loads(app.cmd("visible")) if v["shown"]} != {1, doc}:
            time.sleep(0.05)
        views = {v["tab"]: v["frame"] for v in json.loads(app.cmd("visible")) if v["shown"]}
        check("a document shows in a split beside a web tab", set(views) == {1, doc} and abs(views[1][2] - views[doc][2]) <= 2 and views[doc][0] > views[1][0], views)
        check("drawn, and as wide as its half", holds(app, f"{drawn} && Math.abs(innerWidth-{views.get(doc, [0, 0, 0])[2]})<=2", tab=doc), app.js("innerWidth", tab=doc))
        app.cmd("capture", os.path.join(OUT, "document-split.png"), timeout=10)
        shell(app, t="unsplitTab", id=doc)
        shell(app, t="createGroup", ids=[1, doc])
        group = lambda i: next(x for x in tabs_of(app)["tabs"] if x["id"] == i).get("group")
        deadline = time.time() + 5
        while time.time() < deadline and not (group(1) and group(1) == group(doc)):
            time.sleep(0.05)
        check("and is in a group with it", bool(group(1)) and group(1) == group(doc), tabs_of(app))
        for i in (1, doc):
            shell(app, t="removeFromGroup", id=i)

        # The find bar looks through every page of the file, those not drawn too.
        shell(app, t="activateTab", id=doc)
        shell(app, t="run", text="find.open")
        shell(app, t="findText", tab=doc, text="rocks")
        check("Find marks a match in the document", holds(app, "!!document.querySelector('.pdf-marks i.now')", 10, tab=doc))
        shell(app, t="findClose", tab=doc)
        check("and closing it takes the marks away", holds(app, "!document.querySelector('.pdf-marks i')", 5, tab=doc))

        # A link pressed asks first, with the address; one more press meanwhile does nothing.
        shell(app, t="activateTab", id=doc)
        words = "[...document.querySelectorAll('[role=alertdialog]')].filter(d=>d.getClientRects().length).map(d=>d.innerText).join('|')"
        button = lambda name: app.js(f"([...document.querySelectorAll('[role=alertdialog] button')].find(b=>b.textContent.trim()==={json.dumps(name)})?.click(),1)")
        page_click(app, "[role=link][title='https://example.com/tides']")
        asks = holds(app, f"{words}.includes('https://example.com/tides')", 5)
        check("a link pressed in the document asks, with its whole address", asks and "Open this link?" in app.js(words), app.js(words))
        app.cmd("capture", os.path.join(OUT, "document-link.png"), timeout=10)
        button("Cancel")
        check("Cancel opens nothing", holds(app, f"!{words}", 5) and len(tabs_of(app)["tabs"]) == 3, tabs_of(app))
        app.js(f"(documentHost.postMessage(JSON.stringify({{t:'link',address:{json.dumps(out + 'pressed')}}})),1)", tab=doc)
        time.sleep(1)
        check("a link the page sends with no press asks nothing", not app.js(words), app.js(words))
        app.js(f"(documentHost.postMessage(JSON.stringify({{t:'link',address:{json.dumps(out + 'pressed')}}})),1)", tab=doc, tapped=True)
        time.sleep(1)
        check("nor does one with a script's activation, as only a real press counts", not app.js(words), app.js(words))

        def press_link(address):
            """A real press on a button of the page's that sends the link as it is pressed."""
            app.js("(()=>{const b=document.body.appendChild(document.createElement('button'));b.id='go';b.style='position:fixed;inset:0;z-index:99999';"
                   "b.onclick=()=>{b.remove();documentHost.postMessage(JSON.stringify({t:'link',address:%s}))};return 1})()" % json.dumps(address), tab=doc)
            time.sleep(0.5)
            page_click(app, "#go")

        press_link(out + "long?" + "a" * 1000)
        holds(app, f"{words}.includes('more characters')", 5)
        time.sleep(0.5)
        app.cmd("capture", os.path.join(OUT, "document-link-long.png"), timeout=10)
        seen = app.js("[...document.querySelectorAll('[role=alertdialog] b,[role=alertdialog] button')].map(e=>e.getBoundingClientRect())"
                      ".filter(r=>r.width&&r.top>=0&&r.left>=0&&r.bottom<=innerHeight&&r.right<=innerWidth).length")
        check("with a very long address the site and both buttons are in view", seen == 3, (seen, app.js(words)[:200]))
        button("Cancel")
        holds(app, f"!{words}", 5)
        press_link(out + "pressed")
        check("a link it sends as it is pressed asks", holds(app, f"{words}.includes({json.dumps(out + 'pressed')})", 5), app.js(words))
        check("nothing is asked of its site before the answer", "pressed" not in got, sorted(got))
        button("Open")
        deadline = time.time() + 10
        while time.time() < deadline and "pressed" not in got:
            time.sleep(0.05)
        order = [x["id"] for x in tabs_of(app)["tabs"]]
        beside = next((x for x in tabs_of(app)["tabs"] if x["url"] == out + "pressed"), None)
        check("Open loads it in a web tab beside the document", "pressed" in got and beside is not None and not beside.get("document") and order.index(beside["id"]) == order.index(doc) + 1, tabs_of(app))
        if beside is not None:
            shell(app, t="closeTab", id=beside["id"])

        # The person goes elsewhere from its tab: the address opens beside, and the file stays.
        shell(app, t="activateTab", id=doc)
        shell(app, t="navigate", text=out + "typed")
        deadline = time.time() + 10
        while time.time() < deadline and "typed" not in got:
            time.sleep(0.05)
        now = tabs_of(app)["tabs"]
        typed = next((x for x in now if x["url"] == out + "typed"), None)
        check("an address typed in its tab opens in a web tab beside, and the file stays", typed is not None and typed["id"] != doc and holds(app, drawn, 5, tab=doc), now)
        if typed is not None:
            shell(app, t="closeTab", id=typed["id"])

        # The keyboard: the shell has it, and the page asks for it with no press.
        shell(app, t="activateTab", id=doc)
        app.cmd("key", "cmd+l" if MAC else "ctrl+l")
        had = holds(app, "document.hasFocus()")
        app.js("(()=>{const i=document.body.appendChild(document.createElement('input'));window.focus();i.focus();return 1})()", tab=doc)
        time.sleep(1)
        check("its page can't take the keyboard from the shell", had and app.js("document.hasFocus()") and not app.js("document.hasFocus()", tab=doc))

        # Every way out, each after a real tap's worth of activation.
        app.js("(window.stays=1)", tab=doc)
        app.js("(location.href=URL.createObjectURL(new Blob(['<h1>mine'],{type:'text/html'})),1)", tab=doc, tapped=True)
        got.clear()
        for name in kept["ways"]:
            app.js(way(name), tab=doc, tapped=True)
        asked = manifest("project-b-document:viewer")
        time.sleep(6)
        check(f"none of the {len(kept['ways'])} ways out of its page gets anywhere", not got, sorted(got))
        # Each that would take the page elsewhere again, with time for what comes of it: at once
        # after one another, each is dropped for the next and nothing of it is seen.
        def stays():
            t = next(x for x in tabs_of(app)["tabs"] if x["id"] == doc)
            return app.js("window.stays", tab=doc) == 1 and not t["canGoBack"] and not app.js("!!document.querySelector('.ui-notice')")

        left = []
        away = {n: way(n) for n in kept["ways"] if n.startswith("go-") or n == "blob-go"}
        away["empty"] = "(location.href='about:blank',1)"
        away["app"] = "(location.href='tel:5550100',1)"
        for name, code in away.items():
            app.js(code, tab=doc, tapped=True)
            time.sleep(0.7)
            if not stays():
                left.append(name)
        check(f"and the page is still the one it was after each of the {len(away)} that would leave it", not left and not got, (left, sorted(got), tabs_of(app)))
        check("no tab came of it", len(tabs_of(app)["tabs"]) == 3, tabs_of(app))
        app.js("(()=>{const a=document.body.appendChild(document.createElement('a'));a.href='tel:5550100';a.click();return 1})()", tab=doc, tapped=True)
        app.js("(location.href='tel:5550100',1)", tab=doc, tapped=True)
        time.sleep(1)
        # A person's own press with the modifier held asks for a new tab, which no script can.
        cover = "(()=>{const a=document.body.appendChild(document.createElement('a'));a.id='cover';a.href=%s;a.textContent='x';a.style='position:fixed;inset:0;z-index:99999;background:#fff';return 1})()"
        shell(app, t="activateTab", id=doc)
        app.js(cover % json.dumps(out + "held"), tab=doc)
        time.sleep(0.5)
        landed = page_click(app, "#cover", "cmdclick")
        page_click(app, "#cover")
        time.sleep(2)
        check("a link pressed with the modifier held opens no tab and sends nothing",
              landed == "page" and "held" not in got and len(tabs_of(app)["tabs"]) == 3, (landed, sorted(got), tabs_of(app)))
        check("nor does the page leave for it", stays(), tabs_of(app))
        check("nor does it open another app, or ask to", not app.js("!!document.querySelector('[role=dialog],[role=alertdialog]')"), app.js("document.body.innerText"))

        # The control: the same code in a web tab, a fresh page for each.
        got.clear()
        for name in kept["ways"]:
            shell(app, t="activateTab", id=1)
            visit(app, out + "control")
            app.js(way(name, web=True), page=True, tapped=True)
            if name == "manifest":
                manifest(out + "control")
            deadline = time.time() + (1.5 if name in ("dns", "preconnect", "lookup") else 5)
            while time.time() < deadline and name not in got:
                time.sleep(0.05)
        shell(app, t="activateTab", id=1)
        visit(app, out + "control")
        app.js(cover % json.dumps(out + "held"), page=True)
        time.sleep(0.5)
        page_click(app, "#cover", "cmdclick")
        deadline = time.time() + 5
        while time.time() < deadline and "held" not in got:
            time.sleep(0.05)
        check("and the press with the modifier held opens one from a web tab", "held" in got and out + "held" in [x["url"] for x in tabs_of(app)["tabs"]], tabs_of(app))
        seen = set(kept["ways"]) & got

        # Our own blocker: its test list hides this on every site.
        check_basics.lists_arrived(app)
        listed = "(()=>{const e=document.body.appendChild(document.createElement('p'));e.className='pb-test-generic';e.id='listed';e.textContent='listed';return 1})()"
        shown = "document.getElementById('listed').getClientRects().length > 0"
        shell(app, t="activateTab", id=1)
        visit(app, out + "control")
        app.js(listed, page=True)
        check("our blocker hides what its list names in a web tab", holds(app, f"!({shown})", page=True))
        other = open_pdf(app)["id"]
        holds(app, drawn, 20, tab=other)
        app.js(listed, tab=other)
        time.sleep(2)
        check("and touches nothing in a document's page", app.js(shown, tab=other) and app.js("document.adoptedStyleSheets.length", tab=other) == 0)
        shell(app, t="closeTab", id=other)

        # A form: what is filled in and isn't saved is asked about, and a saved copy holds it.
        shell(app, t="activateTab", id=1)
        shell(app, t="navigate", text=out + "form.pdf")
        deadline = time.time() + 20
        while time.time() < deadline and not [r for r in rows() if r["state"] == "done" and r["name"].startswith("form")]:
            time.sleep(0.2)
        form = open_pdf(app, "form")["id"]
        boat = "document.querySelector('.pdf-fields [aria-label=boat]')"
        holds(app, f"!!{boat}", 20, tab=form)
        app.js(f"(()=>{{const e={boat};e.focus();e.value='Kittiwake';for(const n of ['input','change'])e.dispatchEvent(new Event(n,{{bubbles:true}}));return 1}})()", tab=form)
        time.sleep(0.5)
        shell(app, t="closeTab", id=form)
        asks = holds(app, f"{words}.includes('Close this file?')", 5)
        time.sleep(0.5)  # Painted, for the picture.
        app.cmd("capture", os.path.join(OUT, "document-close.png"), timeout=10)
        check("closing a form with something unsaved in it asks", asks, app.js(words))
        button("Stay")
        check("and Stay keeps it", holds(app, f"!{words}", 5) and app.js(f"{boat}.value", tab=form) == "Kittiwake", tabs_of(app))
        # A save that fails says so, and the form stays unsaved. Root writes into a read-only folder too.
        if os.geteuid() == 0:
            skip("a copy that can't be saved says so", "root, as in the Linux container, may write anywhere")
        else:
            folder = os.path.dirname(next(r["path"] for r in rows() if r["name"].startswith("form")))
            os.chmod(folder, 0o555)
            try:
                page_click(app, "button[aria-label='Save a copy']")
                says = holds(app, f"{words}.includes(\"Couldn't save a copy\")", 10)
            finally:
                os.chmod(folder, 0o755)
            time.sleep(0.5)
            app.cmd("capture", os.path.join(OUT, "document-save-failed.png"), timeout=10)
            check("a copy that can't be saved says so", says, app.js(words))
            button("OK")
            holds(app, f"!{words}", 5)
        page_click(app, "button[aria-label='Save a copy']")
        deadline = time.time() + 15
        while time.time() < deadline and not [r for r in rows() if r["name"] == "form - filled in.pdf" and r["state"] == "done"]:
            time.sleep(0.2)
        copied = [r for r in rows() if r["name"] == "form - filled in.pdf"]
        check("Save a copy keeps it in Downloads under a name of its own", len(copied) == 1, rows())
        shell(app, t="closeTab", id=form)
        deadline = time.time() + 5
        while time.time() < deadline and form in [x["id"] for x in tabs_of(app)["tabs"]]:
            time.sleep(0.05)
        check("saved, it closes with no question", form not in [x["id"] for x in tabs_of(app)["tabs"]] and not app.js(words), app.js(words))
        if copied:
            shell(app, t="downloadAction", id=copied[0]["id"], action="open")
            again = None
            deadline = time.time() + 10
            while time.time() < deadline and again is None:
                again = next((x["id"] for x in tabs_of(app)["tabs"] if x["title"] == "form - filled in.pdf"), None)
                time.sleep(0.1)
            check("and the copy has what was filled in", again is not None and holds(app, f"{boat}?.value === 'Kittiwake'", 20, tab=again), tabs_of(app))
            if again is not None:
                shell(app, t="closeTab", id=again)

        # A file that keeps its page busy for ever, and one whose process ends.
        last = opened[1]
        shell(app, t="activateTab", id=last)
        app.js("(setTimeout(()=>{for(;;);},0),1)", tab=last)
        time.sleep(1)
        shell(app, t="closeTab", id=last)
        deadline = time.time() + 5
        while time.time() < deadline and last in [x["id"] for x in tabs_of(app)["tabs"]]:
            time.sleep(0.05)
        check("a page busy for ever leaves the app answering, and its tab closes", last not in [x["id"] for x in tabs_of(app)["tabs"]])
        held = pids(app)
        fresh = open_pdf(app)
        mine = pids(app) - held
        check("a third is drawn", holds(app, drawn, 20, tab=fresh["id"]))
        for pid in mine:
            # One of them may be a spare process, which goes by itself.
            with contextlib.suppress(ProcessLookupError):
                os.kill(pid, signal.SIGKILL)
        now = lambda: next(x for x in tabs_of(app)["tabs"] if x["id"] == fresh["id"])
        deadline = time.time() + 10
        while time.time() < deadline and not now()["crashed"]:
            time.sleep(0.05)
        check("its process ended, the tab says so", bool(mine) and now()["crashed"], now())
        shell(app, t="reload")
        check("and Reload draws the file again, under its own address", holds(app, drawn, 20, tab=fresh["id"]) and not now()["crashed"] and now()["url"] == tab["url"], now())
    finally:
        app.close()

    # The names looked up, which no server of ours would hear: the engine's own net log says. Not a
    # call's, which Chromium looks up unlogged: webrtc-lookup names localhost, so a packet comes.
    log = net_hosts.load(netlog)
    kinds = {v: k for k, v in log["constants"]["logEventTypes"].items()}
    names = {json.dumps(e["params"]["host"]) for e in log["events"]
             if kinds.get(e["type"], "").startswith("HOST_RESOLVER_MANAGER") and "host" in (e.get("params") or {})}
    looked = lambda who: {n for n, h in (("dns", "dns"), ("lookup", "lookup")) if any(f"{who}.{h}-way.example" in x for x in names)}
    check("no name is looked up for a document's page", not looked("document"), looked("document"))
    seen |= looked("web")
    # Two no page can use here: the engine has no part that would look a name up or connect ahead.
    check("the same code in a web tab gets out every way but two, so the counting works", set(kept["ways"]) - seen <= {"dns", "preconnect"}, sorted(set(kept["ways"]) - seen))
    print(f"document_checks: {len(seen)} of {len(kept['ways'])} ways arrive from a web tab; not there: {sorted(set(kept['ways']) - seen)}; the document's manifest: {asked}", flush=True)

    # The wall switched off in the engine: the page is there, and the file isn't given to it.
    app = App(profile, ["--disable-features=ConnectionAllowlists"])
    try:
        opened.clear()
        tab = open_pdf(app)
        refused = holds(app, "/can't be shown/.test(document.body.innerText)", 15, tab=tab["id"])
        time.sleep(1)
        check("with the engine's network wall off, the file isn't given to its page", refused and not app.js(drawn, tab=tab["id"]), app.js("document.body.innerText", tab=tab["id"]))
    finally:
        app.close()
        counter.shutdown()
        for sock in socks:
            sock.close()
        for p in saved:
            if os.path.exists(p):
                os.remove(p)


def video_download_checks():
    """The built-in Video downloader's Download saves another site's video from the page, as
    a download, where a site serves its files only to its own pages: a video host's file,
    asked for with no Referer or from its own address, is refused (docs/site-features.md,
    #pb-download). The page stays, and the row's button turns to a tick in the accent."""
    asked = []

    class Files(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            referrer = self.headers.get("Referer", "")
            asked.append((self.path, referrer))
            if not referrer.startswith(PAGES):
                self.send_response(403)
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            body = b"\0" * 4096
            self.send_response(200)
            self.send_header("Content-Type", "video/mp4")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *a):
            pass

    files = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Files)
    threading.Thread(target=files.serve_forever, daemon=True).start()
    # localhost is another site than the page's 127.0.0.1, as a video host is.
    video = f"http://localhost:{files.server_address[1]}/pb-clip.mp4"
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    app.close()
    video_downloader_copy(profile)
    app = App(profile)
    shadow = "document.getElementById('custom-video-downloader-widget')?.shadowRoot"
    try:
        visit(app, PAGES + "video?src=" + urllib.parse.quote(video))
        found = holds(app, f"!!{shadow}?.querySelector('.fab:not([hidden])')", 15, page=True)
        check("the Video downloader finds the page's video from another site", found)
        if not found:
            return
        app.js(f"({shadow}.querySelector('.fab').click(), 1)", page=True)
        link = app.wait(f"{shadow}.querySelector('.row a.btn')?.href", 10, page=True)
        check("its row's Download is a plain link to the file, ending in #pb-download", link == video + "#pb-download", link)
        app.js(f"({shadow}.querySelector('.row a.btn').click(), 1)", page=True)
        listed = os.path.join(profile, "downloads.json")
        done = []
        deadline = time.time() + 15
        while time.time() < deadline and not done:
            try:
                with open(listed) as f:
                    done = [x for x in json.load(f)["downloads"] if x["name"].startswith("pb-clip") and x["state"] == "done"]
            except (OSError, ValueError, KeyError):
                pass
            time.sleep(0.3)
        check("Download saves it from the page, which the site serves only to its own pages", bool(done) and asked[-1:] and asked[-1][1].startswith(PAGES),
              {"asked": asked, "done": done})
        check("and the page stays", app.js("location.pathname", page=True) == "/video")
        check("the row's button turns to a tick in the accent", holds(app, f"!!{shadow}.querySelector('.row .btn.started')", 5, page=True))
        for x in done:
            if x.get("path"):
                try:
                    os.remove(x["path"])
                except OSError:
                    pass
    finally:
        app.close()
        files.shutdown()


def stream_checks():
    """A streamed video saves as one MP4 (docs/video-streams.md): from the Video downloader's
    row for a stream the page's player loaded, a master playlist with separate sound, from
    a plain link to a playlist, and from one to a DASH playlist, each fetched as from the page, which the video's host serves
    only to its own pages. The second, started with no click, asks first, as a page's
    downloads do after its first. Each MP4 has picture and sound, its index first, and plays
    back at its stream's length."""
    streams = os.path.join(ROOT, "core", "streams", "testdata")
    asked = []
    # Each request's path and its Origin, "" for none.
    origins = []
    saved = {}
    page_origin = PAGES.rstrip("/")

    class Host(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            path = urllib.parse.urlparse(self.path).path
            referrer = self.headers.get("Referer", "")
            origin = self.headers.get("Origin", "")
            asked.append((path, referrer))
            origins.append((path, origin))
            # Two kinds of video host: /strict/ serves a video's parts only to a request as a
            # page's player makes, a CORS request carrying the page's Origin, and drops the
            # connection on any other, while its playlists go to anyone, as the host of a
            # report's stream did (each save started, and its parts failed); /closed/ answers
            # no CORS at all, so only a page's plain request reads it.
            kind = path.split("/")[1]
            if kind in ("strict", "closed"):
                path = path[len(kind) + 1:]
            playlist = path.endswith(".m3u8") or path.endswith(".mpd")
            if kind == "strict" and not playlist and origin != page_origin:
                self.close_connection = True
                self.connection.shutdown(socket.SHUT_RDWR)
                return
            if path.startswith("/saved/"):
                file = saved.get(urllib.parse.unquote(path[7:]), "")
            else:
                file = os.path.normpath(os.path.join(streams, path.lstrip("/")))
                if not referrer.startswith(PAGES) or not file.startswith(streams):
                    file = ""
            if not file or not os.path.isfile(file):
                self.send_response(403)
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            with open(file, "rb") as f:
                body = f.read()
            self.send_response(200)
            self.send_header("Content-Type", "application/vnd.apple.mpegurl" if file.endswith(".m3u8") else "application/dash+xml" if file.endswith(".mpd")
                             else "video/mp4" if path.startswith("/saved/") else "application/octet-stream")
            # A playlist a site means to be saved says so: with no such word a link to one opens
            # in the tab, where Chromium's own player plays it, and nothing is downloaded.
            if "attached" in urllib.parse.urlparse(self.path).query:
                self.send_header("Content-Disposition", "attachment")
            # The page's player reads the playlists from its script, as the spark does.
            if kind == "strict":
                self.send_header("Access-Control-Allow-Origin", origin or "*")
            elif kind != "closed":
                self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *a):
            pass

    host = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Host)
    threading.Thread(target=host.serve_forever, daemon=True).start()
    # localhost is another site than the page's 127.0.0.1, as a video host is.
    cdn = f"http://localhost:{host.server_address[1]}"
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    app.close()
    video_downloader_copy(profile)

    def done(name, timeout=40):
        """The finished download of that name in the profile's list, or None."""
        deadline = time.time() + timeout
        while time.time() < deadline:
            try:
                with open(os.path.join(profile, "downloads.json")) as f:
                    rows = [x for x in json.load(f)["downloads"] if x["name"] == name]
            except (OSError, ValueError, KeyError):
                rows = []
            if rows and rows[0]["state"] != "progress":
                return rows[0]
            time.sleep(0.3)
        return None

    def whole(row, seconds, what):
        """Checks the MP4 a finished row saved: both tracks, its index first, and its length,
        read from the file and played back in a page."""
        ok = bool(row) and row.get("state") == "done" and os.path.isfile(row.get("path", ""))
        check(f"{what} saves as one MP4, in its row", ok, row)
        if not ok:
            return
        got = mp4_length.read(row["path"])
        check("with picture and sound, its index first, as long as its stream",
              got["tracks"] == ["vide", "soun"] and got["index_first"] and abs(got["seconds"] - seconds) < 0.15, got)
        saved[row["name"]] = row["path"]
        visit(app, PAGES + "length?src=" + urllib.parse.quote(f"{cdn}/saved/{urllib.parse.quote(row['name'])}"))
        title = ""
        try:
            title = app.wait("document.title.startsWith('length ')&&document.title", 20, page=True)
        except TimeoutError:
            pass
        length = title.split()
        check("and it plays back at that length, at its picture's size",
              len(length) == 3 and length[1] != "failed" and abs(float(length[1]) - seconds) < 0.15 and length[2] == "160", title)
        try:
            os.remove(row["path"])
        except OSError:
            pass

    app = App(profile)
    shadow = "document.getElementById('custom-video-downloader-widget')?.shadowRoot"
    page = PAGES + "stream?played=" + urllib.parse.quote(cdn + "/split/master.m3u8") + "&linked=" + urllib.parse.quote(cdn + "/ts/index.m3u8?attached")
    # The row of the stream the page's player loaded, wherever it is in the list.
    row = f"[...({shadow}?.querySelectorAll('.row')||[])].find((r)=>r.querySelector('a.btn')?.href.includes('/split/master.m3u8'))"
    try:
        visit(app, page)
        # Its link carries the video's own label, for the file's name.
        found = holds(app, f"({row})?.querySelector('a.btn').href==={json.dumps(cdn + '/split/master.m3u8#pb-download=Sound%20and%20picture')}", 20, page=True)
        check("the Video downloader finds the stream the page's player loaded, with a Download for it", found,
              app.js(f"{shadow}?.querySelector('.list')?.textContent", page=True))
        if not found:
            return
        said = app.js(f"({row}).querySelector('.label').textContent", page=True)
        check("its row says it is a video, at its best quality", said == "Video · 90p", said)
        check("what the page loaded comes before what it only links",
              holds(app, f"{shadow}.querySelectorAll('.row').length===2&&{shadow}.querySelector('.row a.btn').href.includes('/split/master.m3u8')", 15, page=True),
              app.js(f"[...{shadow}.querySelectorAll('.row a.btn')].map((a)=>a.href)", page=True))
        app.js(f"(({row}).querySelector('a.btn').click(), 1)", page=True)
        # "master" says nothing: the MP4 goes by the title the link carried, and keeps the
        # playlist's own name beside it (docs/daily-driver.md, "Naming downloads").
        first = done("Sound and picture.mp4")
        check("a stream whose playlist is named master is named after its video, and keeps the name it came by",
              bool(first) and first.get("original") == "master.m3u8", first)
        check("and the page stays", app.js("location.pathname", page=True) == "/stream")
        pieces = [(p, r) for p, r in asked if p.endswith(".m4s")]
        check("its picture's and its sound's pieces are fetched as from the page, which the host serves only to its own pages",
              len(pieces) == 7 and all(r.startswith(PAGES) for _, r in pieces) and not any("small" in p or "lesser" in p for p, _ in asked), asked)
        # The page gives its whole address, and its download's page is that address; another
        # site is told only the page's origin, as a player's request is, or the network
        # cancels each piece with ERR_BLOCKED_BY_CLIENT before it is sent.
        check("from a page that gives its whole address, each piece tells the video's host only the page's origin",
              bool(pieces) and all(r == PAGES for _, r in pieces), pieces)
        whole(first, 3.0, "a stream found by the Video downloader")

        # A plain link to a playlist, pressed by the page itself: its second download with no
        # click, which asks first.
        visit(app, page)
        holds(app, "document.body.dataset.played==='yes'", 15, page=True)
        app.js("(document.getElementById('plain').click(), 1)", page=True)
        many = "document.querySelector('[role=dialog][aria-label$=\"wants to download several files\"]')"
        asks = holds(app, f"!!{many}", 15)
        check("a second download the page starts with no click asks first: site wants to download several files", asks)
        if asks:
            app.js(f"([...{many}.querySelectorAll('button')].find((b) => b.textContent.trim() === 'Allow').click(), 1)")
        # A plain link carries no title: "index" is named after the page.
        second = done("Holiday film.mp4")
        check("a plain link's stream named index is named after its page's title", bool(second) and second.get("original") == "index.m3u8", second)
        whole(second, 4.0, "a plain link to a playlist, once allowed,")

        # DASH, from a plain link: the site's downloads are allowed now, so it asks nothing.
        visit(app, PAGES + "stream?played=" + urllib.parse.quote(cdn + "/split/master.m3u8") + "&linked=" + urllib.parse.quote(cdn + "/dash/template/manifest.mpd"))
        holds(app, "document.body.dataset.played==='yes'", 15, page=True)
        app.js("(document.getElementById('plain').click(), 1)", page=True)
        # "manifest" is a name of its own, and stays.
        third = done("manifest.mp4")
        check("a name that says something stays, with nothing kept beside it", bool(third) and not third.get("original"), third)
        check("once allowed, the site's next download with no click asks nothing", not app.js(f"!!{many}"))
        whole(third, 3.0, "a plain link to a DASH playlist")

        def newest(after, timeout=40):
            """The newest finished download with an id past after, or None."""
            deadline = time.time() + timeout
            while time.time() < deadline:
                try:
                    with open(os.path.join(profile, "downloads.json")) as f:
                        rows = [x for x in json.load(f)["downloads"] if x["id"] > after]
                except (OSError, ValueError, KeyError):
                    rows = []
                rows.sort(key=lambda x: x["id"])
                if rows and rows[-1]["state"] != "progress":
                    return rows[-1]
                time.sleep(0.3)
            return None

        def last_id():
            try:
                with open(os.path.join(profile, "downloads.json")) as f:
                    return max([x["id"] for x in json.load(f)["downloads"]] or [0])
            except (OSError, ValueError, KeyError):
                return 0

        # A host that serves a video's parts only as its page's player asks for them, with
        # the page's Origin, and drops the connection on any other request: its stream is
        # saved, every part asked for as the player does (docs/video-streams.md, "The fetch").
        before = last_id()
        del origins[:]
        visit(app, PAGES + "stream?played=" + urllib.parse.quote(cdn + "/split/master.m3u8") + "&linked=" + urllib.parse.quote(cdn + "/strict/ts/index.m3u8?attached"))
        holds(app, "document.body.dataset.played==='yes'", 15, page=True)
        app.js("(document.getElementById('plain').click(), 1)", page=True)
        fourth = newest(before)
        parts = [o for p, o in origins if p.startswith("/strict/") and not p.endswith(".m3u8")]
        check("a host that serves a video only to its player's own requests has every part asked for with the page's Origin",
              bool(parts) and all(o == page_origin for o in parts), origins)
        whole(fourth, 4.0, "a stream from a host that drops any request with no Origin")

        # A host that answers no CORS: each part the player's way is refused, so it is asked
        # again as a page's plain request, and the stream is saved all the same.
        before = last_id()
        del origins[:]
        visit(app, PAGES + "stream?played=" + urllib.parse.quote(cdn + "/split/master.m3u8") + "&linked=" + urllib.parse.quote(cdn + "/closed/ts/index.m3u8?attached"))
        holds(app, "document.body.dataset.played==='yes'", 15, page=True)
        app.js("(document.getElementById('plain').click(), 1)", page=True)
        fifth = newest(before)
        pieces = [(p, o) for p, o in origins if p.startswith("/closed/") and p.endswith(".ts")]
        check("a host that answers no CORS has each part asked for again with no Origin",
              any(o == page_origin for _, o in pieces) and any(o == "" for _, o in pieces), origins)
        whole(fifth, 4.0, "a stream from a host that answers no CORS")
    finally:
        app.close()
        host.shutdown()
        # A part that stopped before whole() removed its file left it in the Downloads folder,
        # and every run after saved "manifest (1).mp4" in place of the name it looks for:
        # gate-ol, 2026-11-30.
        for path in saved.values():
            try:
                os.remove(path)
            except OSError:
                pass


def duplicate_checks():
    """Duplicate Tab gives a copy that loads its page, as the tab has it, not one failed
    ERR_BLOCKED_BY_CLIENT: its first navigation once asked Go about it before Go had it
    (docs/fragility.md, "A duplicated tab that failed to load")."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    send = lambda msg: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")
    send({"t": "navigate", "text": PAGES + "first"})
    app.wait(f"{ROWS}===1", 30)
    first = tabs_of(app)["active"]
    app.wait("location.pathname==='/first'&&document.readyState==='complete'", 30, tab=first)
    for n in range(3):
        send({"t": "run", "text": "tab.duplicate"})
        app.wait(f"{ROWS}==={n + 2}", 30)
        copy = tabs_of(app)["active"]
        deadline = time.time() + 30
        while (t := next(x for x in tabs_of(app)["tabs"] if x["id"] == copy)).get("loading") or not t.get("title"):
            if time.time() > deadline or t.get("error"):
                break
            time.sleep(0.1)
        check(f"a duplicated tab loads its page ({n + 1})", copy != first and not t.get("error") and t.get("url", "").startswith(PAGES + "first") and t.get("title") not in ("", "127.0.0.1"),
              {k: t.get(k) for k in ("url", "title", "error", "errorCode", "loading")})
    app.close()

def press_after_close_checks():
    """A press in the address field just after a tab has closed keeps the keyboard there. Go gives
    the keyboard to the tab left, which gets it only once the window shows it, so its page took the
    keyboard after the press (docs/fragility.md). The moment is made long here: the shell's layout,
    which says what the window shows, is held for half a second."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    hold = ("(()=>{const send=chrome.send;window.pbHeld=[0,0];chrome.send=(name,args)=>{"
            "if(JSON.parse(args[0]).t!=='layout')return send.call(chrome,name,args);"
            "pbHeld[0]++;setTimeout(()=>{pbHeld[1]++;send.call(chrome,name,args)},500)};return 1})()")
    visit(app, PAGES + "first")
    app.wait(TAB_READY, 30)
    app.js(hold)
    for press in ("none", "early", "late"):
        app.js(f"window.open({json.dumps(PAGES + 'second')})", page=True, tapped=True)
        app.wait(f"{VALUE}==={json.dumps(PAGES + 'second')}", 30)
        app.wait("location.pathname==='/second'&&document.readyState==='complete'&&document.hasFocus()", 30, page=True)
        app.wait("pbHeld[0]===pbHeld[1]", 5)
        app.cmd("key", "cmd+w")
        # The shell has drawn the tab left, and the window doesn't show it yet.
        app.wait(f"{VALUE}==={json.dumps(PAGES + 'first')}&&pbHeld[0]>pbHeld[1]", 10)
        if press == "early":
            app.cmd("click", *center(app, "input"))
            check("the address field is pressed before the window shows the tab left", app.js(f"pbHeld[0]>pbHeld[1]&&document.activeElement==={INPUT}"))
        app.wait("pbHeld[0]===pbHeld[1]", 5)
        time.sleep(0.5)
        if press != "early":
            check("a tab closed, the page of the tab left has the keyboard", app.js("document.hasFocus()", page=True))
        if press == "none":
            continue
        if press == "late":
            app.cmd("click", *center(app, "input"))
        app.cmd("type", "typed")
        check(f"{press} press: what is typed next is in the field, not lost to the page", holds(app, f"{VALUE}.startsWith('typed')", 3),
              {"field": app.js(VALUE), "shell": app.js("document.hasFocus()"), "page": app.js("document.hasFocus()", page=True)})
        # Escape twice: the list, then what was typed.
        app.cmd("key", "escape", 2)
        leave_bar(app)
    app.close()


def location_checks():
    """A site asks for the person's location as for the camera, gets nothing until it is allowed, and
    a page that follows it hears no more once the site is blocked (docs/location.md). The position
    is made up, through DevTools, and with the switch macOS isn't asked: its own question is a
    person's to answer. So macOS's Location Services aren't tried here."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile, ["--remote-debugging-port=0", "--pb-made-up-location"])
    page = PAGES + "first"
    origin = PAGES.rstrip("/")
    visit(app, page)
    app.wait("document.readyState==='complete'", 30, page=True)
    dev = attach(profile, page)
    place = lambda n, lat: cdp(dev, n, "Emulation.setGeolocationOverride", {"latitude": lat, "longitude": 16.4, "accuracy": 50})
    setting = lambda value: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps({'t': 'setSiteSetting', 'origin': origin, 'kind': 'geolocation', 'value': value}))}]),1)")
    question = "document.querySelector('.ui-permission')"
    heard = lambda: app.js("window.heard", page=True)
    place(1, 48.2)
    app.js("window.heard=[];window.states=[];navigator.permissions.query({name:'geolocation'}).then((s)=>{states.push(s.state);s.onchange=()=>states.push(s.state)});"
           "navigator.geolocation.watchPosition((p)=>heard.push(p.coords.latitude),(e)=>heard.push('refused'+e.code));1", page=True)
    app.wait(f"!!{question}", 15)
    asked = app.js(f"{question}.getAttribute('aria-label')")
    check("a site that wants the location asks for it", asked == origin.replace("https://", "") + " wants to use your location", asked)
    time.sleep(1)
    check("and hears nothing before the answer", heard() == [], heard())
    app.js(f"[...{question}.querySelectorAll('button')].find((b)=>b.textContent.trim()==='Always allow').click()")
    check("allowed, it hears the position", holds(app, "heard.length===1&&heard[0]===48.2", 15, page=True), heard())
    place(2, 48.3)
    check("and the next one as it moves", holds(app, "heard.at(-1)===48.3", 15, page=True), heard())
    setting("block")
    check("blocked while it follows, it is told no at once", holds(app, "heard.at(-1)==='refused1'", 10, page=True), heard())
    check("and its permission says denied", holds(app, "states.at(-1)==='denied'", 10, page=True), app.js("states", page=True))
    place(3, 48.4)
    time.sleep(2)
    check("and it hears no position after that", 48.4 not in heard(), heard())
    app.js("window.again='';navigator.geolocation.getCurrentPosition(()=>again='got',(e)=>again='refused'+e.code);1", page=True)
    check("asked again while blocked, it is refused with no question", holds(app, "again==='refused1'", 10, page=True) and not app.js(f"!!{question}"), app.js("again", page=True))
    dev.close()
    app.close()


def view_source_checks():
    """View Source's tab has the page's source and says so: its address is view-source: and
    the page's, in the address bar, its duplicate and its history; and a blocked host's
    source is blocked as the host is."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    send = lambda msg: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")
    send({"t": "navigate", "text": PAGES + "first"})
    app.wait(f"{ROWS}===1", 30)
    app.wait("location.pathname==='/first'&&document.readyState==='complete'", 30, tab=tabs_of(app)["active"])

    def settled(tab):
        deadline = time.time() + 30
        while (t := next(x for x in tabs_of(app)["tabs"] if x["id"] == tab)).get("loading") or not (t.get("title") or t.get("error") or t.get("blocked")):
            if time.time() > deadline:
                break
            time.sleep(0.1)
        return t

    send({"t": "run", "text": "dev.viewSource"})
    app.wait(f"{ROWS}===2", 30)
    source = settled(tabs_of(app)["active"])
    check("View Source's tab has the page's address with view-source: before it", source.get("url") == "view-source:" + PAGES + "first" and not source.get("error"),
          {k: source.get(k) for k in ("url", "title", "error")})
    send({"t": "run", "text": "tab.duplicate"})
    app.wait(f"{ROWS}===3", 30)
    copy = settled(tabs_of(app)["active"])
    check("and its duplicate is the source too", copy.get("url") == "view-source:" + PAGES + "first" and not copy.get("error"),
          {k: copy.get(k) for k in ("url", "title", "error")})
    seen = len(Pages.seen)
    send({"t": "navigate", "text": f"view-source:http://{BLOCKED_LOCAL}:{pages.server_port}/first"})
    blocked = settled(tabs_of(app)["active"])
    check("a blocked host's source is blocked as the host is", blocked.get("blocked") and not [x for x in Pages.seen[seen:] if x.startswith(BLOCKED_LOCAL)],
          {k: blocked.get(k) for k in ("url", "blocked", "error")})
    app.close()


# The developer tools' own address (docs/devtools.md).
TOOLS = "devtools://devtools/bundled/devtools_app.html"


# The pages tools_seen could not ask: what it was, its address and why.
TOOLS_SKIPPED = []


def tools_seen(port):
    """Every page or frame that has the developer tools' screens or their connection to the app,
    asked in the page itself: its address, and all the words it shows, its shadow trees' too. One
    at their address that can't be asked, or a frame that loaded there, counts as one."""
    ask = """(() => { let s = ''; const f = (n) => { if (n.nodeType === 3) s += n.data + ' '; if (n.shadowRoot) f(n.shadowRoot); n.childNodes.forEach(f); };
if (typeof DevToolsHost === 'undefined' && document.body?.id !== '-blink-dev-tools') return null; f(document.body); return s })()"""
    seen = []
    for t in json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list")):
        # A worker has no page, and content answers for a tab that never loaded anything late or never.
        if t["type"] not in ("page", "iframe", "webview", "other"):
            continue
        at_theirs = t["url"].startswith("devtools:")
        try:
            page = ws_open(t["webSocketDebuggerUrl"])[0]
            page.settimeout(3)
            said = cdp(page, 1, "Runtime.evaluate", {"expression": ask, "returnByValue": True})
            frames = [cdp(page, 2, "Page.getFrameTree").get("result", {}).get("frameTree", {})] if t["type"] == "page" else []
            page.close()
        except (OSError, ConnectionError) as e:
            TOOLS_SKIPPED.append((t["type"], t["url"], type(e).__name__))
            if at_theirs and any(x["id"] == t["id"] for x in json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list"))):
                seen.append((t["url"], "it gave no answer"))
            continue
        while frames:
            f = frames.pop()
            frames += f.get("childFrames", [])
            if f.get("frame", {}).get("parentId") and f["frame"]["url"].startswith("devtools:") and not f["frame"].get("unreachableUrl"):
                seen.append((f["frame"]["url"], "a frame loaded there"))
        if (words := said.get("result", {}).get("result", {}).get("value")) is not None:
            seen.append((t["url"], words))
    return seen


def devtools_checks():
    """Developer Tools opens Chromium's own for the tab, in a tab of ours beside it
    (docs/devtools.md): they follow that tab from page to page, are shown again when asked for
    again, close alone and with their tab, go along with it to another window, and the app
    ends cleanly with two of them open. The Mac only."""
    if sys.platform != "darwin":
        return
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile, ["--remote-debugging-port=0"])
    send = lambda msg: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")
    port = open(os.path.join(profile, "DevToolsActivePort")).read().split()[0]
    last = []

    def tools(want, timeout=20):
        """Whether the open tools come to show these pages, one each, by each page's own words."""
        deadline = time.time() + timeout
        while True:
            last[:] = sorted(" and ".join(w for w in ("one", "two") if f"Words of {w}" in words) or "neither" for _, words in tools_seen(port))
            if last == want or time.time() > deadline:
                return last == want
            time.sleep(0.1)

    def tab_for(tab):
        """The tools' tabs Go has for a tab."""
        return [t for t in tabs_of(app)["tabs"] if t.get("tools") == tab]

    def soon(what, timeout=10):
        deadline = time.time() + timeout
        while not what() and time.time() < deadline:
            time.sleep(0.1)
        return what()

    side_by_side = lambda *want: soon(lambda: sorted(v["tab"] for v in json.loads(app.cmd("visible"))) == sorted(want))

    first = open_in(app, "", PAGES + "tools-one")
    send({"t": "run", "text": "dev.tools"})
    check("Developer Tools opens a tab that shows the page's", tools(["one"]) and len(tab_for(first)) == 1, last)
    theirs = tab_for(first)[0]["id"]
    check("beside its tab, both in sight", side_by_side(first, theirs), app.cmd("visible"))
    rects = {v["tab"]: v["frame"] for v in json.loads(app.cmd("visible"))}
    check("on its right", rects[first][0] < rects[theirs][0], rects)
    check("named after the page", soon(lambda: tab_for(first)[0]["title"] == "Tools: One"), tab_for(first))
    send({"t": "activateTab", "id": first})
    send({"t": "run", "text": "dev.tools"})
    check("asked again, it is the same tab, shown", soon(lambda: tabs_of(app)["active"] == theirs) and len(tab_for(first)) == 1 and tools(["one"]), tabs_of(app))

    send({"t": "activateTab", "id": first})
    visit(app, PAGES + "tools-two")
    check("the tab goes on to another page, and they show that one", tools(["two"]) and [t["id"] for t in tab_for(first)] == [theirs], last)
    check("and are named after it", soon(lambda: tab_for(first)[0]["title"] == "Tools: Two"), tab_for(first))
    visit(app, PAGES + "tools-one")
    tools(["one"])

    # A reload in the tools is the page's, once, and they stay as they are (docs/devtools.md).
    send({"t": "activateTab", "id": theirs})
    app.js("(window.pbStays=1,1)", tab=theirs)
    asked = lambda: Pages.seen.count("127.0.0.1/tools-one")
    for how, go in (("Cmd+R", lambda: app.cmd("key", "cmd+r")), ("Shift+Cmd+R", lambda: app.cmd("key", "cmd+shift+r")), ("the bar's Reload", lambda: click(app, "button[aria-label=Reload]"))):
        n = asked()
        go()
        soon(lambda: asked() > n)
        time.sleep(1.5)  # A second one would come by then.
        check(f"{how} in the tools reloads their page, once", asked() == n + 1, asked() - n)
    check("and the tools stay as they were", app.js("window.pbStays", tab=theirs) == 1 and tools(["one"]) and tabs_of(app)["active"] == theirs, last)

    app.cmd("key", "cmd+w")
    check("Cmd+W in it closes it", tools([]), last)
    check("and leaves the tab, with the whole room", side_by_side(first) and [t["id"] for t in tabs_of(app)["tabs"] if t["id"] == first] == [first], app.cmd("visible"))
    send({"t": "run", "text": "dev.tools"})
    check("it opens again", tools(["one"]), last)

    second = open_in(app, "", PAGES + "tools-two")
    send({"t": "run", "text": "dev.tools"})
    check("another tab has its own", tools(["one", "two"]) and len(tab_for(second)) == 1, last)
    send({"t": "closeTab", "id": second})
    check("closing a tab closes its own alone", tools(["one"]) and len(tab_for(first)) == 1, last)

    open_in(app, "", PAGES + "tools-two")
    send({"t": "run", "text": "dev.tools"})
    check("two are open as the app ends", tools(["one", "two"]), last)
    app.close()


def devtools_closing_checks():
    """The developer tools go in every way a tab goes, many times over: with their page, alone,
    with their window, and as the app quits. Detaching sent the tools a last message, which opened
    a second connection to a frame that had let go of its first. The renderer stops there in a build
    with Chromium's checks on, if it still lives to hear it, so once proves nothing; the look through
    the app's log at the run's end finds it (check_app_logs). The Mac only."""
    if sys.platform != "darwin":
        return
    rounds = 8

    def start():
        app = App(tempfile.mkdtemp(prefix="pb-profile-"))
        send = lambda msg: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")

        def soon(what, timeout=10):
            deadline = time.time() + timeout
            while not (got := what()) and time.time() < deadline:
                time.sleep(0.05)
            return got

        def opened(words):
            """A page and its tools, both loaded: the tools go by the page's title once they are."""
            tab = open_in(app, "", PAGES + words)
            send({"t": "run", "text": "dev.tools"})
            theirs = soon(lambda: next((t["id"] for t in tabs_of(app)["tabs"] if t.get("tools") == tab and t["title"].startswith("Tools: ")), 0))
            app.wait("document.readyState==='complete'&&typeof DevToolsAPI!=='undefined'", 20, tab=theirs)
            time.sleep(0.5)  # They attach, and hear of the page, just after.
            return tab, theirs

        return app, send, soon, opened

    app, send, soon, opened = start()
    kept = opened("tools-one")
    there = lambda: {t["id"]: t for t in tabs_of(app)["tabs"]}
    gone = lambda *ids: soon(lambda: not set(ids) & set(there()))

    def by_window(tab, theirs):
        windows = len(json.loads(app.cmd("windows")))
        send({"t": "activateTab", "id": tab})
        send({"t": "run", "text": "tab.moveToNewWindow"})
        if soon(lambda: len(json.loads(app.cmd("windows"))) == windows + 1):
            send({"t": "run", "text": "window.close"})
            soon(lambda: len(json.loads(app.cmd("windows"))) == windows)

    for how, close, both in (("closing the page", lambda tab, theirs: send({"t": "closeTab", "id": tab}), True),
                             ("closing the tools", lambda tab, theirs: send({"t": "closeTab", "id": theirs}), False),
                             ("closing their window", by_window, True)):
        fine = 0
        for _ in range(rounds):
            tab, theirs = opened("tools-two")
            close(tab, theirs)
            fine += bool(theirs) and gone(*((tab, theirs) if both else (theirs,)))
            if not both:
                send({"t": "closeTab", "id": tab})
                gone(tab)
        check(f"{how} takes the tools along, {rounds} times", fine == rounds, fine)
        left = there()
        check("and leaves another page and its tools as they were", all(i in left and not left[i]["crashed"] for i in kept)
              and app.js("typeof DevToolsAPI", tab=kept[1]) == "object", left)
    app.close()

    for _ in range(3):
        app, _, _, opened = start()
        opened("tools-one")
        app.close()  # Fails the run on any end but a clean one.


def inspect_checks():
    """Inspect, the last row of a page's menu, opens the developer tools with what was pressed
    selected, shows another in those open, and finds one inside a frame. The Mac only."""
    if sys.platform != "darwin":
        return
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile, ["--remote-debugging-port=0"])
    port = open(os.path.join(profile, "DevToolsActivePort")).read().split()[0]
    rows = "[...document.querySelectorAll('[role=menu] [role^=menuitem]')]"
    ask = """(() => { let s = ''; const f = (n) => { if (n.tagName === 'LI' && n.classList.contains('selected')) s += n.textContent; if (n.shadowRoot) f(n.shadowRoot); n.childNodes.forEach(f); }; f(document.body); return s })()"""

    def selected():
        """What each open tools tab has selected among its elements."""
        said = []
        for t in json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list")):
            if t["url"].startswith(TOOLS):
                page = ws_open(t["webSocketDebuggerUrl"])[0]
                said.append(cdp(page, 1, "Runtime.evaluate", {"expression": ask, "returnByValue": True})["result"]["result"].get("value"))
                page.close()
        return said

    tab = open_in(app, "", PAGES + "tools-inspect")
    for element, words, how in (("#pick", "Pick this", "opens the tools with what was pressed selected"), ("#above", "Above", "shows another in those open"),
                                ("#frame", "Inside the frame", "finds what was pressed in a frame")):
        # The tools are a tab too, and in front once they open: the page is, for the press.
        app.js(f"(chrome.send('shell',[{json.dumps(json.dumps({'t': 'activateTab', 'id': tab}))}]),1)")
        app.wait(f"!!document.querySelector({json.dumps(element)})", 10, page=True)
        page_click(app, element, "rightclick")
        app.wait(f"{rows}.length>0", 10)
        check("a page's menu ends with Inspect", app.js(f"{rows}.at(-1).textContent.trim()") == "Inspect", app.js(f"{rows}.map(e=>e.textContent.trim())"))
        app.js(f"({rows}.at(-1).click(),1)")
        deadline = time.time() + 20
        while not (len(got := selected()) == 1 and words in (got[0] or "")) and time.time() < deadline:
            time.sleep(0.1)
        check(f"it {how}", len(got) == 1 and words in (got[0] or ""), got)
    app.close()


def devtools_address_checks():
    """Nothing but the tab the app makes for them gets the developer tools at their address: not
    a page's link, script, redirect or frame, not the address typed, a tab opened at it, another
    app's link or a saved session, with the real ones open beside it or not. And theirs goes
    nowhere else. An extension is tried in tools/drive_extensions.py."""
    if sys.platform != "darwin":
        return
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile, ["--remote-debugging-port=0"])
    port = open(os.path.join(profile, "DevToolsActivePort")).read().split()[0]
    send = lambda msg: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(msg))}]),1)")

    def nothing(words):
        """Looks for two seconds: what a page starts comes a little later."""
        del TOOLS_SKIPPED[:]
        seen, deadline = [], time.time() + 2
        while not seen and time.time() < deadline:
            seen = tools_seen(port)
            time.sleep(0.2)
        there = [(t["type"], t["url"]) for t in json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list"))]
        print("note open after it:", there, "not asked:", sorted(set(TOOLS_SKIPPED)), flush=True)
        check(f"{words} doesn't get the developer tools", not seen, seen)

    # The same look finds the real ones, so finding none means something.
    open_in(app, "", PAGES + "tools-one")
    send({"t": "run", "text": "dev.tools"})
    deadline = time.time() + 20
    while not (real := tools_seen(port)) and time.time() < deadline:
        time.sleep(0.1)
    check("the app's own tab has them", len(real) == 1 and real[0][0].startswith(TOOLS), [u for u, _ in real])

    # That tab, active, is given another address, and stays: a web tab beside it has it.
    theirs = [t["id"] for t in tabs_of(app)["tabs"] if t.get("tools")]
    send({"t": "navigate", "text": PAGES + "tools-two"})
    deadline = time.time() + 10
    while not (went := [t for t in tabs_of(app)["tabs"] if t["url"] == PAGES + "tools-two"]) and time.time() < deadline:
        time.sleep(0.1)
    check("an address given in the tools' tab opens in a web tab beside", len(went) == 1 and went[0]["id"] not in theirs and not went[0].get("page"), tabs_of(app))
    check("and the tools stay", [t["id"] for t in tabs_of(app)["tabs"] if t.get("tools")] == theirs and len(tools_seen(port)) == 1, tabs_of(app))
    # A page beside the open tools tries, with their very address.
    full = TOOLS + "?targetType=tab"
    app.js(f"(window.open('{full}'),1)", page=True, tapped=True)
    app.js(f"(location.href='{full}',1)", page=True)
    time.sleep(2)
    check("a page beside them gets none of its own", len(tools_seen(port)) == 1 and [t["id"] for t in tabs_of(app)["tabs"] if t.get("tools")] == theirs, tabs_of(app))
    send({"t": "closeTab", "id": theirs[0]})
    deadline = time.time() + 10
    while tools_seen(port) and time.time() < deadline:
        time.sleep(0.1)

    visit(app, PAGES + "tools-link")
    page_click(app, "#link")
    nothing("a press on a page's link to them")
    visit(app, PAGES + "tools-link")
    page_click(app, "#blank")
    nothing("a press on a link that opens them in a new tab")
    visit(app, PAGES + "tools-script")
    app.wait("document.title==='went'", page=True)
    nothing("a page's script going there")
    visit(app, PAGES + "tools-one")
    app.js(f"(window.open('{TOOLS}'),1)", page=True, tapped=True)
    nothing("window.open")
    Pages.seen.clear()
    visit(app, PAGES + "tools-frame")
    deadline = time.time() + 10
    while "127.0.0.1/tools-redirect" not in Pages.seen and time.time() < deadline:
        time.sleep(0.05)
    check("a page with them in a frame has asked for both frames", "127.0.0.1/tools-redirect" in Pages.seen, Pages.seen)
    nothing("a frame, or one the server redirects there,")
    send({"t": "navigate", "text": PAGES + "tools-redirect"})
    nothing("a server's redirect")
    send({"t": "navigate", "text": TOOLS})
    nothing("their address typed")
    app.cmd("opentab", "", TOOLS)
    nothing("a tab opened at their address")
    # How another app's link comes: a copy started on this profile hands it over.
    handed = lambda: [e for e in json.loads(app.cmd("timeline"))["result"]["entries"] if "handed over 1 URLs" in e.get("text", "")]
    before = len(handed())
    subprocess.run([BIN, f"--user-data-dir={profile}", TOOLS], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=30)
    deadline = time.time() + 10
    while len(handed()) == before and time.time() < deadline:
        time.sleep(0.1)
    check("another app's link to them reaches the app", len(handed()) == before + 1)
    nothing("another app's link")
    app.close()

    # A session file that names them, as a fault or another program could leave it.
    visit_url = PAGES + "tools-one"
    file = os.path.join(profile, "session.json")
    with open(file, "w") as f:
        json.dump({"windows": [{"bounds": {"x": 100, "y": 100, "w": 1000, "h": 700}, "active": 0, "tabs": [{"url": full, "title": "One"}, {"url": visit_url, "title": "One"}]}]}, f)
    app = App(profile, ["--remote-debugging-port=0"])
    port = open(os.path.join(profile, "DevToolsActivePort")).read().split()[0]
    check("a session that names them is read", len(tabs_of(app)["tabs"]) == 2, tabs_of(app))
    nothing("a tab the session names them for")
    app.close()


def web_server_kinds_checks():
    """Each kind of web server in tools/server_kinds.py shows as a person should see it: its
    page, or our error page with the right title, never an unexplained failure. Each opens in
    a tab of its own. A public page can be down or reset a connection now and then, so a miss is tried
    twice more, 20 s apart, and the check names the site."""
    app = App(tempfile.mkdtemp(prefix="pb-profile-"))
    page_text = lambda tab: (lambda t: t or "")(_quiet(lambda: app.js("document.title + ' | ' + (document.body ? document.body.innerText : '')", tab=tab, timeout=5)))
    shell_text = lambda: _quiet(lambda: app.js("document.body.innerText", timeout=5)) or ""
    for link, want, words in SERVER_KINDS:
        ok, said = False, ""
        for attempt in (1, 2, 3):
            if attempt > 1:
                time.sleep(20)
            tab = int(app.cmd("opentab", "a", link))
            deadline, got = time.time() + 45, None
            while time.time() < deadline and got is None:
                page, shell = page_text(tab), shell_text()
                if want == "page" and words.lower() in page.lower():
                    got = "page"
                # An error page is judged by its own title, not by "Failed" alone: the shell
                # says Failed a moment before the page's title shows, and the expired check
                # once read the tab before (0.3.10's run).
                elif want == "error" and words.lower() in shell.lower():
                    got = "error"
                elif want == "page" and ("'s certificate " in shell or re.search(r"\bFailed\b|ERR_[A-Z_]+", shell)):
                    got = "error"
                else:
                    time.sleep(0.5)
            shell = shell_text()
            ok = got == want and (want == "page" or words.lower() in shell.lower())
            said = "the page: %s / the shell: %s" % (" ".join(page_text(tab).split())[:200], " ".join(shell.split())[:240])
            if ok:
                break
        check("%s shows %s" % (link, "its page" if want == "page" else "our error page: " + words), ok,
              "" if ok else "after three tries; " + said)
    app.close()


def _quiet(f):
    """f's answer, or None when the page went or didn't answer."""
    try:
        return f()
    except (RuntimeError, TimeoutError):
        return None


def quit_checks():
    """Quitting from the Dock is a clean stop: crash.log, which says the app is running, is
    gone, and the next start has no crash to report."""
    if not MAC:
        print("skip a quit from the Dock (the Mac's own)", flush=True)
        return
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    app = App(profile)
    running = os.path.exists(os.path.join(profile, "crash.log"))
    subprocess.run(["/usr/bin/osascript", "-l", "JavaScript", "-e", TERMINATE % app.pid], capture_output=True, timeout=20)
    try:
        app.proc.wait(timeout=30)
        ended = True
    except subprocess.TimeoutExpired:
        ended = False
    App.running.remove(app)
    # crash.log and crash-* are the app's own; crashes is crashpad's database, always there,
    # and a dump in its pending folder means the quit crashed.
    pending = os.path.join(profile, "crashes", "pending")
    left = sorted(n for n in os.listdir(profile) if n.startswith("crash") and n != "crashes")
    left += sorted("crashes/pending/" + n for n in (os.listdir(pending) if os.path.isdir(pending) else []))
    check("a quit from the Dock ends the app and leaves no crash.log or dump", running and ended and left == [], (running, ended, left))
    if not ended:
        app.proc.kill()
        return
    app = App(profile)
    kept = sorted(n for n in os.listdir(profile) if n.startswith("crash-"))
    check("and the next start has no crash to report", kept == [], kept)
    app.close()


# Whether a window of process %d is at the level macOS puts its modal questions at, 8.
MODAL_UP = """ObjC.import("CoreGraphics");
ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo($.kCGWindowListOptionOnScreenOnly, 0)))
.some(w => w.kCGWindowOwnerPID === %d && w.kCGWindowLayer === 8)"""


def crash_records():
    """What macOS keeps of the app's crashes, the helpers' aside."""
    found = glob.glob(os.path.expanduser("~/Library/Application Support/CrashReporter/project_b_*.plist"))
    return [p for p in found if "helper" not in p]


def in_test_mac():
    return MAC and subprocess.run(["/usr/sbin/sysctl", "-n", "kern.hv_vmm_present"], capture_output=True, text=True).stdout.strip() == "1"


def forget_planned_crash(since):
    """Removes macOS's record of a crash a check made on purpose after since. With it, macOS may
    ask at a later start whether to reopen the windows, over an app that then can't be driven or
    closed. macOS writes it some seconds after the crash. In a test Mac only: on a person's Mac
    the record is their own app's."""
    if not in_test_mac():
        return
    deadline = time.time() + 40
    while time.time() < deadline:
        if any(os.path.getmtime(p) >= since for p in crash_records()):
            for p in crash_records():
                os.remove(p)
            return
        time.sleep(0.5)
    print("note: macOS wrote down no crash within 40 s of the planned one", flush=True)


def plant_reopen_question():
    """Makes macOS ask, at the app's next start, whether to reopen its windows, as it does when
    the app last crashed within a few seconds of a start: the count file it keeps with the app's
    windows says a start came just before the last crash it knows of. Returns what puts the
    file back, or the reason it can't be planted. Found by trial on macOS 26.6.2."""
    bundle = BIN.split("/Contents/MacOS/")[0]
    said = subprocess.run(["codesign", "-dv", bundle], capture_output=True, text=True).stderr
    ident = next(l.split("=", 1)[1] for l in said.splitlines() if l.startswith("Identifier="))
    home = os.path.expanduser("~/Library")

    def crashed():
        dates = [plistlib.load(open(p, "rb")).get("Date") for p in crash_records()]
        return max((x for x in dates if x), default=None)

    if not crashed():
        # A real crash, which macOS writes down a little later.
        subprocess.run([sys.executable, os.path.join(ROOT, "tools/check_basics.py"), "31"], capture_output=True, timeout=180, env={**os.environ, "PB_KEEP_CRASH": "1"})
        deadline = time.time() + 30
        while not crashed() and time.time() < deadline:
            time.sleep(1)
    crash = crashed()
    if not crash:
        return "macOS has no crash of the app written down"
    for path in glob.glob(f"{home}/Daemon Containers/*/Data/Library/Saved Application State/ApplicationMapping.plist"):
        with open(path, "rb") as f:
            pairs = plistlib.load(f)
        for app, folder in zip(pairs[::2], pairs[1::2]):
            if app.get("protected", {}).get("signingIdentifier") == ident:
                folder = os.path.join(os.path.dirname(path), folder + ".savedState")
                os.makedirs(folder, exist_ok=True)
                count = os.path.join(folder, "restorecount.plist")
                was = open(count, "rb").read() if os.path.exists(count) else None
                start = int((crash - datetime.datetime(2001, 1, 1)).total_seconds()) - 1
                with open(count, "wb") as f:
                    plistlib.dump({"count": 1, "start": start, "end": start}, f, fmt=plistlib.FMT_BINARY)

                def back():
                    if was is not None:
                        with open(count, "wb") as f:
                            f.write(was)
                    elif os.path.exists(count):
                        os.remove(count)
                return back
    return f"macOS keeps no windows for {ident}"


def quit_at_message_checks():
    """Quitting while a page's message, or a question of ours about a page, waits for its answer
    ends the app cleanly. The engine takes a message down with its tab, after Go has stopped, and
    said so to Go, which sent the news to a shell that had gone: such a quit was a crash
    (docs/fragility.md)."""
    says = lambda kind: lambda app: app.js(f"setTimeout(()=>{kind}('Dinner is ready'),200);1", page=True)

    def close_unsaved(app):
        # A page's beforeunload asks only once a person has used it.
        page_click(app, "body")
        app.wait("document.title==='clicked'", 10, page=True)
        app.js("(chrome.send('shell',[JSON.stringify({t:'closeTab'})]),1)")

    kinds = (
        ("a page's alert", PAGES, says("alert"), "Dinner is ready"),
        ("a page's confirm", PAGES, says("confirm"), "Dinner is ready"),
        ("a page's prompt", PAGES, says("prompt"), "Dinner is ready"),
        ("Leave site?", PAGES + "unsaved", close_unsaved, "Leave site?"),
        ("a site's sign-in", PAGES + "store", lambda app: app.cmd("opentab", "", PAGES + "guarded"), "asks for a username and password"),
        ("a page's passkey request", OTHER + "/passkey", lambda app: app.js("make('ada');1", page=True), "Create a passkey"),
        ("a page's camera question", PAGES + "store", lambda app: app.js("navigator.mediaDevices.getUserMedia({video:true}).catch(()=>0);1", page=True), "camera"),
    )
    for name, url, ask, words in kinds:
        app = App(tempfile.mkdtemp(prefix="pb-profile-"), ["--use-fake-device-for-media-stream"])
        visit(app, url)
        ask(app)
        # Without it the quit below is any quit, and proves nothing.
        up = "[...document.querySelectorAll('[role=alertdialog],[role=dialog]')].map(e=>(e.getAttribute('aria-label')||'')+' '+e.innerText).join(' | ')"
        check(f"{name} shows", holds(app, f"({up}).includes({json.dumps(words)})", 10), app.js(up))
        press_quit(app)
        code, deadline = None, time.time() + 20
        while code is None and time.time() < deadline:
            # A page with unsaved work has the quit ask first.
            if "unsaved" in url:
                try:
                    app.js("([...document.querySelectorAll('button')].find(b=>b.textContent.trim()==='Quit')?.click(),1)", timeout=2)
                except (OSError, RuntimeError, TimeoutError):
                    pass
            time.sleep(0.5)
            code = app.proc.poll()
        if code is None:
            code = "still running after 20 s"
            app.proc.kill()
            app.proc.wait()
        App.running.remove(app)
        check(f"a quit with {name} open ends the app, cleanly", code == 0, code)


def quit_keeps_a_sign_in_checks():
    """A sign-in made a second before a quit is there at the next start, its cookie and what the
    page itself stored, with a page's alert open at the quit as without. The crash at such a quit
    took both: Chromium writes them down every half minute, and as it ends."""
    for kind in ("none", "alert"):
        profile = tempfile.mkdtemp(prefix="pb-profile-")
        app = App(profile)
        visit(app, PAGES + "login?" + kind)
        app.js("localStorage.setItem('who','me');1", page=True)
        before = app.js("[document.cookie,localStorage.getItem('who')]", page=True)
        if kind == "alert":
            app.js("setTimeout(()=>alert('Dinner is ready'),0);1", page=True)
            check("a page's alert shows, right after a sign-in", holds(app, "!!document.querySelector('[role=alertdialog]')", 5))
        time.sleep(1)
        press_quit(app)
        try:
            code = app.proc.wait(timeout=20)
        except subprocess.TimeoutExpired:
            code = "still running after 20 s"
            app.proc.kill()
            app.proc.wait()
        App.running.remove(app)
        app = App(profile)
        visit(app, PAGES + "login?" + kind)
        after = app.js("[document.cookie,localStorage.getItem('who')]", page=True)
        told = app.js("document.title", page=True)
        check(f"a sign-in a second before a quit is kept, with {'a page' if kind == 'alert' else 'no page'}'s message open", code == 0 and before == ["session=yes", "me"] and after == before and told == "login session=yes",
              (code, before, after, told))
        app.close()


def quit_at_question_checks():
    """Cmd+Q ends the app while macOS asks, after a crash soon after a start, whether to reopen
    its windows (docs/fragility.md). The question's own loop runs before the app's, and the quit
    ended that one alone and left an app nothing could quit. In a test Mac only, on a packed app:
    it changes what macOS keeps of the app's windows, which on a person's Mac is their own app's."""
    if not MAC:
        print("skip a quit while macOS asks about reopening windows (the Mac's own)", flush=True)
        return
    if not in_test_mac() or "/Contents/MacOS/" not in BIN:
        print("skip a quit while macOS asks about reopening windows (a packed app in a test Mac only)", flush=True)
        return
    planted = plant_reopen_question()
    if isinstance(planted, str):
        check("macOS can be made to ask about reopening windows", False, planted)
        return
    try:
        app = App(tempfile.mkdtemp(prefix="pb-profile-"))
        up, deadline = "", time.time() + 10
        while up != "true" and time.time() < deadline:
            up = subprocess.run(["/usr/bin/osascript", "-l", "JavaScript", "-e", MODAL_UP % app.pid], capture_output=True, text=True, timeout=20)
            up = up.stdout.strip() or up.stderr.strip()
            time.sleep(0.2)
        # Without it the quit below is any quit, and proves nothing.
        check("macOS asks about reopening windows, over the app", up == "true", up)
        app.send("key", "cmd+q")
        try:
            code = app.proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            code = "still running after 10 s"
            app.proc.kill()
            app.proc.wait()
        App.running.remove(app)
        check("Cmd+Q ends the app while macOS asks about reopening windows", code == 0, code)
    finally:
        planted()
        # The record of the crash behind the question, or the next check's app meets it too.
        for p in crash_records():
            os.remove(p)


def internal_checks():
    """Our own pages are tabs (docs/windows.md), settings first. It opens beside the active
    tab as a tab of ours, in our pages' context, one a window; it is shown, laid out, given
    the keyboard and closed as any tab is; New Tab from it opens in the workspace it was
    opened from. And the one navigation rule, however a navigation starts in it: our pages
    in place, any other address in a new web tab beside it; a web tab asked for one of ours
    shows the settings tab. That extensions don't see it is checked in
    tools/drive_extensions.py, part internal."""
    work = "0a1b2c3d"
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    with open(os.path.join(profile, "workspaces.json"), "w") as f:
        json.dump({"version": 2, "workspaces": [{"id": "", "name": "Main", "color": "#3470d0"}, {"id": work, "name": "Work", "color": "#d03434"}]}, f)
    app = App(profile, ["--remote-debugging-port=0"])

    def order():
        return [t["id"] for t in tabs_of(app)["tabs"]]

    def ours():
        return [t for t in tabs_of(app)["tabs"] if t.get("page") == "settings"]

    def settings_ready():
        deadline = time.time() + 15
        while app.cmd("evalsettings", "!!document.querySelector('h1')") != "true":
            if time.time() > deadline:
                raise TimeoutError("the settings page never came")
            time.sleep(0.1)

    # 1. A tab of ours, beside the active tab, opened from it, in its workspace. The window
    # starts on a new tab, which the first page loads in.
    first = from_box(app, PAGES + "links")
    in_work = open_in(app, work, PAGES + "store")
    click(app, f'[role=tab][data-tab="{first}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{first}\"]').getAttribute('aria-selected')==='true'")
    click(app, f'[role=tab][data-tab="{in_work}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{in_work}\"]').getAttribute('aria-selected')==='true'")
    press_settings(app)
    settings_ready()
    found = ours()
    settings = found[0]["id"] if found else 0
    check("Settings opens a tab of ours beside the active tab, made active, remembering the workspace it was opened from",
          len(found) == 1 and order() == [first, in_work, settings] and tabs_of(app)["active"] == settings and found[0]["workspace"] == work
          and found[0]["url"] == "chrome://settings/", tabs_of(app))
    check("its page is ours, with the settings page's channel", app.cmd("evalsettings", "typeof chrome.send") == '"function"')
    click(app, f'[role=tab][data-tab="{in_work}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{in_work}\"]').getAttribute('aria-selected')==='true'")
    press_settings(app)
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{settings}\"]').getAttribute('aria-selected')==='true'")
    check("Settings again shows its workspace's settings tab, and opens no other", [t["id"] for t in ours()] == [settings] and tabs_of(app)["active"] == settings, tabs_of(app))
    # Main has none, so from a tab there it opens one of Main's own, which closes as any tab.
    click(app, f'[role=tab][data-tab="{first}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{first}\"]').getAttribute('aria-selected')==='true'")
    press_settings(app)
    app.wait(f"{ROWS}===4")
    now = tabs_of(app)
    check("from another workspace it opens one there, and the first stays",
          len(ours()) == 2 and [t.get("workspace", "") for t in ours() if t["id"] == now["active"] and t["id"] != settings] == [""], now)
    app.cmd("key", "cmd+w")
    app.wait(f"{ROWS}===3")
    click(app, f'[role=tab][data-tab="{settings}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{settings}\"]').getAttribute('aria-selected')==='true'")

    # 2. Shown, laid out, given the keyboard and closed as any tab is.
    visible = json.loads(app.cmd("visible"))
    check("the window shows it where the layout puts a page, told it is shown",
          [v["tab"] for v in visible] == [settings] and visible[0]["shown"] and not visible[0]["hidden"] and app.cmd("hit", 600, 300) == "page", visible)
    check("it is visible to itself", app.cmd("evalsettings", "document.visibilityState") == '"visible"')
    # Into the shell first: a tab of ours has a title, not an address field.
    click(app, "[role=tab][aria-selected=true]")
    # The press is on the first heading the section shows, which does nothing. A point fixed in the window
    # lands on whatever the section shows there: once Profile got shorter it was From another
    # browser, whose folder sheet stayed on the window, and a Mac window with a sheet ignores
    # its close button, so the app never quit.
    x, y = json.loads(app.cmd("evalsettings", "(()=>{const r=[...document.querySelectorAll('h2')].find(h=>h.getBoundingClientRect().width>0).getBoundingClientRect();return [r.x+r.width/2,r.y+r.height/2]})()"))
    check("the press lands on no control of the page",
          app.cmd("evalsettings", f"!document.elementFromPoint({x},{y}).closest('button,a,input,select,textarea,label,[role=button],[tabindex]:not([tabindex=\"-1\"])')") == "true")
    px, py = json.loads(app.cmd("bounds"))["reported"][:2]
    app.cmd("click", px + x, py + y)
    deadline = time.time() + 5
    while app.cmd("evalsettings", "document.hasFocus()") != "true" and time.time() < deadline:
        time.sleep(0.05)
    check("a press in its page gives it the keyboard", app.cmd("evalsettings", "document.hasFocus()") == "true")
    check("the window is titled after it", app.cmd("title").startswith("Settings"), app.cmd("title"))
    # Its title and icon are its page's, as a web page's are.
    png = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAEUlEQVR42mO44GDwH4QZYAwAT/QI/dxDFCMAAAAASUVORK5CYII="
    app.cmd("evalsettings", f"(document.title='Settings › Test',document.head.append(Object.assign(document.createElement('link'),{{id:'test-icon',rel:'icon',href:{json.dumps(png)}}})),1)")
    deadline = time.time() + 10
    while time.time() < deadline and not ((t := ours()) and t[0]["title"] == "Settings › Test" and t[0].get("favicon", "").startswith("data:image/png")):
        time.sleep(0.1)
    t = ours()
    check("a title and an icon its page sets are the tab's", bool(t) and t[0]["title"] == "Settings › Test" and t[0].get("favicon", "").startswith("data:image/png"), t)
    app.cmd("evalsettings", "(document.title='Settings',document.getElementById('test-icon').remove(),1)")
    # New Tab goes to a new tab, with Standard's command box, and an address there loads in it.
    new_tab(app, PAGES + "links")
    made = tabs_of(app)
    check("New Tab from it opens in the workspace it was opened from", next(t for t in made["tabs"] if t["id"] == made["active"]).get("workspace") == work, made)
    app.cmd("key", "cmd+w")
    app.wait(f"{ROWS}===3")
    click(app, f'[role=tab][data-tab="{settings}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{settings}\"]').getAttribute('aria-selected')==='true'")

    # 3. The one navigation rule, from every way a navigation starts there.
    def opened_beside(start, what):
        before = order()
        start()
        deadline = time.time() + 15
        while len(order()) == len(before) and time.time() < deadline:
            time.sleep(0.05)
        now = tabs_of(app)
        new = [t for t in now["tabs"] if t["id"] not in before]
        ok = (len(new) == 1 and not new[0].get("page") and new[0].get("workspace") == work
              and [t["id"] for t in now["tabs"]].index(new[0]["id"]) == [t["id"] for t in now["tabs"]].index(settings) + 1
              and now["active"] == new[0]["id"])
        if ok:
            app.wait("location.pathname==='/store'&&document.readyState==='complete'", tab=new[0]["id"])
        stayed = app.cmd("evalsettings", "location.href")
        check(f"{what} opens in a new web tab beside it, in its workspace, and the settings tab stays", ok and stayed == '"chrome://settings/"', (now, stayed))
        if new:
            app.cmd("key", "cmd+w")
            app.wait(f"{ROWS}==={len(before)}")
        click(app, f'[role=tab][data-tab="{settings}"]')
        app.wait(f"document.querySelector('[role=tab][data-tab=\"{settings}\"]').getAttribute('aria-selected')==='true'")

    page = json.dumps(PAGES + "store")
    opened_beside(lambda: app.cmd("evalsettings", f"location.href={page}"), "a web address its page goes to")
    opened_beside(lambda: app.cmd("evalsettings", f"(()=>{{const a=document.createElement('a');a.href={page};a.target='_blank';document.body.append(a);a.click();a.remove()}})()"),
                  "a link with target=_blank")
    opened_beside(lambda: app.cmd("evalsettings", f"(window.open({page}),1)"), "window.open")
    port = open(os.path.join(profile, "DevToolsActivePort")).read().split()[0]
    target = next(t for t in json.load(urllib.request.urlopen(f"http://127.0.0.1:{port}/json/list")) if t["url"].startswith("chrome://settings/"))
    devtools = ws_open(target["webSocketDebuggerUrl"])[0]
    opened_beside(lambda: cdp(devtools, 1, "Page.navigate", {"url": PAGES + "store"}), "a DevTools navigation")
    devtools.close()

    # The settings tab, the focused one, is asked for its address by what content committed:
    # an eval sent to its page while that page is being replaced is never answered.
    app.cmd("evalsettings", "location.href='chrome://settings/flags'")
    deadline = time.time() + 10
    while not ((page := json.loads(app.cmd("committed")))["url"] == "chrome://settings/flags" and not page["loading"]) and time.time() < deadline:
        time.sleep(0.1)
    settings_ready()
    check("one of our pages its page goes to opens in place", app.cmd("evalsettings", "location.href") == '"chrome://settings/flags"' and len(order()) == 3, tabs_of(app))

    click(app, f'[role=tab][data-tab="{in_work}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{in_work}\"]').getAttribute('aria-selected')==='true'")
    focus_bar(app)
    app.cmd("type", "chrome://settings")
    app.cmd("key", "enter")
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{settings}\"]').getAttribute('aria-selected')==='true'")
    stayed = app.js("location.href", tab=in_work)
    check("chrome://settings typed in a web tab shows the settings tab, and the web tab stays", len(order()) == 3 and stayed == PAGES + "store", (tabs_of(app), stayed))
    print(app.cmd("capture", os.path.join(OUT, "internal-settings-tab.png")), flush=True)

    app.cmd("key", "cmd+w")
    deadline = time.time() + 10
    while not app.cmd("evalsettings", "1").startswith("ERR") and time.time() < deadline:
        time.sleep(0.05)
    check("Cmd+W closes it, as any tab", not ours() and len(order()) == 2, tabs_of(app))
    app.close()

def links_checks():
    """Links to other sites (docs/site-features.md#checking-it): under Block each of the ten
    ways a page leaves for another site goes nowhere, the page staying with its count risen, no
    history and one tab, and the address field counting the tabs it closed; the person's own
    way still goes; under Allow every way goes."""
    profile = tempfile.mkdtemp(prefix="pb-links-")
    app = App(profile)
    own = PAGES + "leave"
    origin = PAGES.rstrip("/")
    other_host = "localhost"

    def setting(value):
        """Sets the site's Links to other sites as its panel does, and waits for Go to keep it:
        sites.json holds only what isn't the default, Allow."""
        app.js(f"(chrome.send('shell',[{json.dumps(json.dumps({'t': 'setSiteSetting', 'origin': origin, 'kind': 'links', 'value': value}))}]),1)")
        deadline = time.time() + 10
        while time.time() < deadline:
            try:
                kept = json.load(open(os.path.join(profile, "sites.json"))).get(origin, {}).get("links", "allow")
            except (OSError, ValueError):
                kept = "allow"
            if kept == value:
                return
            time.sleep(0.05)
        raise TimeoutError(f"Go never kept links={value} for {origin}")

    def reached():
        return [p for p in Pages.seen if p.startswith(other_host + "/")]

    def popups():
        return app.js("document.querySelector('.popups')?.getAttribute('aria-label')||''")

    def fresh():
        """One tab, on the page, nothing from the other site yet."""
        while len(tabs_of(app)["tabs"]) > 1:
            rows = len(tabs_of(app)["tabs"])
            app.cmd("key", "cmd+w")
            app.wait(f"{ROWS}==={rows - 1}")
        visit(app, own)
        Pages.seen.clear()

    visit(app, own)
    setting("block")
    Pages.seen.clear()
    blocked = 0
    for n, words, opens, paths in links_page.WAYS:
        page_click(app, f"#l{n}")
        alive = f"127.0.0.1/alive?{n}"
        deadline = time.time() + 10
        while alive not in Pages.seen and time.time() < deadline:
            time.sleep(0.05)
        if opens:
            blocked += 1
            want = links_page.popups_word(blocked)
            deadline = time.time() + 5
            while popups() != want and time.time() < deadline:
                time.sleep(0.05)
        page = app.js("[location.href, count.textContent]", page=True)
        tabs = tabs_of(app)["tabs"]
        check(f"under Block, {words} goes nowhere: the page stays, its count risen, one tab, the other site never asked"
              + (f", and the address field says {links_page.popups_word(blocked)}" if opens else ""),
              alive in Pages.seen and page == [own, f"clicks {n}"] and len(tabs) == 1 and not reached()
              and (not opens or popups() == links_page.popups_word(blocked)),
              (page, len(tabs), reached(), popups()))
    check("under Block, nothing went into the tab's history: Back stays off",
          app.js("document.querySelector('[aria-label=Back]').disabled") is True)
    visit(app, OTHER + "/typed")
    check("under Block, an address the person types still goes", "localhost/typed" in Pages.seen, Pages.seen[-3:])

    setting("allow")
    for n, words, opens, paths in links_page.WAYS:
        fresh()
        page_click(app, f"#l{n}")
        deadline = time.time() + 10
        # A form's GET asks for its path with a query.
        went = lambda: all(other_host + p in [s.split("?")[0] for s in Pages.seen] for p in paths)
        while not went() and time.time() < deadline:
            time.sleep(0.05)
        check(f"under Allow, {words} goes to the other site", went(), reached())
    app.close()


def app_link_checks():
    """A page's link to the app's own project-b://sync (docs/sync.md, The link): pressed, it
    opens Settings at Sync with the link's Dialog, the host shown and the address filled in,
    and nothing reaches the address before Connect; a page's script going there, a press in a
    frame, a redirect there and another project-b: link each do nothing, the page staying."""
    app = App(tempfile.mkdtemp(prefix="pb-applink-"))

    def settings_tabs():
        return [t for t in tabs_of(app)["tabs"] if t.get("page") == "settings"]

    def nothing(words, url):
        time.sleep(2)
        page = json.loads(app.cmd("committed"))
        check(f"{words} does nothing: no settings tab, the page where it was", not settings_tabs() and page["url"] == url, (settings_tabs(), page))

    visit(app, PAGES + "applink-script")
    app.wait("document.title==='went'", page=True)
    nothing("a page's script going to the link, with no press,", PAGES + "applink-script")
    visit(app, PAGES + "applink-frame")
    app.wait("!!document.getElementById('frame').contentDocument?.querySelector('a')", page=True)
    page_click(app, "#frame")
    app.wait("document.title==='pressed'", page=True)
    nothing("a press on the link in a frame", PAGES + "applink-frame")
    visit(app, PAGES + "applink")
    Pages.seen.clear()
    page_click(app, "#redirect")
    deadline = time.time() + 10
    while "127.0.0.1/applink-redirect" not in Pages.seen and time.time() < deadline:
        time.sleep(0.05)
    nothing("a press on a link the server redirects to it", PAGES + "applink")
    page_click(app, "#other")
    nothing("a press on another project-b: link", PAGES + "applink")

    web = tabs_of(app)["active"]
    page_click(app, "#sync")
    dialog = "document.querySelector('dialog[open]')"
    opened = in_settings(app, f"{dialog}?.getAttribute('aria-label')==='Sync with sync.example.test?'", 15)
    check("a press on the sync link opens Settings at Sync with the link's Dialog, the host shown",
          opened and len(settings_tabs()) == 1 and in_settings(app, "(()=>{const r=document.querySelector('[data-part=sync]').getBoundingClientRect();return r.top>=0&&r.top<innerHeight})()"))
    # A link's Dialog shows its address as text, not in a field, and draws its title in pieces
    # beside the one sentence a screen reader is given: what is drawn is read here.
    check("with the address shown as it is written", in_settings(app, f"{dialog}.querySelector('.address-shown')?.innerText") == "https://sync.example.test/sync/abc")
    check("and its title drawn once, with the host", in_settings(app, f"{dialog}.querySelector('.ui-dialog-title > [aria-hidden]')?.innerText") == "Sync with sync.example.test?")
    print(app.cmd("capture", os.path.join(OUT, "applink-dialog.png")), flush=True)
    app.cmd("evalsettings", f"[...{dialog}.querySelectorAll('button')].find(b=>b.textContent==='Cancel').click()")
    in_settings(app, f"!{dialog}")

    click(app, f'[role=tab][data-tab="{web}"]')
    app.wait(f"document.querySelector('[role=tab][data-tab=\"{web}\"]').getAttribute('aria-selected')==='true'")
    page_click(app, "#counted")
    host = Pages.counted_link.split("%2F%2F")[1].split("%2F")[0].replace("%3A", ":")
    in_settings(app, f"{dialog}?.getAttribute('aria-label')==='Sync with {host}?'", 15)
    time.sleep(2)
    check("nothing reaches the link's address before Connect", not counted, len(counted))
    app.cmd("evalsettings", f"[...{dialog}.querySelectorAll('button')].find(b=>b.textContent==='Connect').click()")
    deadline = time.time() + 10
    while not counted and time.time() < deadline:
        time.sleep(0.05)
    check("and Connect reaches it", bool(counted))
    app.close()


def outside_link_checks():
    """Links to other apps on the Mac (docs/outside-links.md), with none opened on the desktop:
    a page's script going to an intent: link does nothing; a press on a scheme no app takes
    leaves the page where it was; a press on an intent: link, which no Mac app takes, loads its
    browser_fallback_url in the tab."""
    app = App(tempfile.mkdtemp(prefix="pb-outside-"))

    def url_now():
        return json.loads(app.cmd("committed"))["url"]

    visit(app, PAGES + "outside-script")
    app.wait("document.title==='went'", page=True)
    time.sleep(2)
    check("a page's script going to an intent: link does nothing", url_now() == PAGES + "outside-script", url_now())
    visit(app, PAGES + "outside")
    page_click(app, "#noapp")
    time.sleep(2)
    check("a press on a scheme no app takes leaves the page where it was", url_now() == PAGES + "outside", url_now())
    Pages.seen.clear()
    page_click(app, "#intent")
    deadline = time.time() + 10
    while "127.0.0.1/outside-landed" not in Pages.seen and time.time() < deadline:
        time.sleep(0.05)
    time.sleep(1)
    check("a press on an intent: link loads its fallback in the tab", url_now().endswith("/outside-landed"), url_now())
    app.close()


def filling_checks(shell="", extensions=False):
    """Filling a saved login on the real engine (docs/password-autofill.md), in Standard or
    the desktop shell named, which a new profile's prefs start on. A login for this
    Mac's test site comes in through Settings' passwords file. On its sign-in page a press
    on the password field brings the shell's list beside the field, as the shell's own area;
    a press on a login fills the username and the password into the page; a press elsewhere
    on the page takes a list away; and the page's own scripts see nothing of the form
    script, which runs in a world of its own. Then saving: a sign-in typed with a login that
    isn't saved is offered to be saved once it has gone through. Extensions are turned
    off, or with extensions, on as in a new profile, whose events once took the form script's number and its
    messages with it (docs/fragility.md, "Page scripts heard as extensions changed")."""
    profile = tempfile.mkdtemp(prefix="pb-profile-")
    if shell:
        with open(os.path.join(profile, "prefs.json"), "w") as f:
            json.dump({"shell": shell}, f)
    if not extensions:
        with open(os.path.join(profile, "flags.json"), "w") as f:
            json.dump({"extensions": ""}, f)
    app = App(profile)

    def open_tab(url):
        """A new tab with url's page: Standard's way, its command box; another shell's, its
        own newTab message, which every shell answers (docs/shells.md)."""
        if not shell:
            return new_tab(app, url)
        app.js(f"(chrome.send('shell',[{json.dumps(json.dumps({'t': 'newTab', 'text': url}))}]),1)")
        loaded(app, url)
        return tabs_of(app)["active"]
    secret = "correct-horse-battery"
    settings = lambda expr: json.loads(app.cmd("evalsettings", expr))
    app.cmd("key", "cmd+,")
    deadline = time.time() + 10
    while app.cmd("evalsettings", "!!document.querySelector('h1')") != "true":
        if time.time() > deadline:
            raise TimeoutError("the settings page never opened")
        time.sleep(0.1)
    file_input = "document.querySelector('input[aria-label=\"Passwords file\"]')"
    deadline = time.time() + 15
    while app.cmd("evalsettings", f"!!{file_input}") != "true":
        if time.time() > deadline:
            raise TimeoutError("Settings never showed its passwords file")
        time.sleep(0.1)
    csv = f"Title,URL,Username,Password,Notes,OTPAuth\\nsite,{PAGES},asha@example.org,{secret},,\\n"
    settings("(() => { const input = " + file_input + "; const files = new DataTransfer(); "
             f"files.items.add(new File(['{csv}'], 'Passwords.csv', {{type: 'text/csv'}})); input.files = files.files; "
             "input.dispatchEvent(new Event('change', {bubbles: true})); return 1; })()")
    deadline = time.time() + 30
    came = ""
    while "1 password" not in came and time.time() < deadline:
        came = settings("document.querySelector('[aria-label=Import]')?.innerText.replace(/\\s+/g, ' ') || ''") or ""
        time.sleep(0.2)
    check("a login for the test site comes in through Settings", "1 password" in came, came[-200:])

    # In a tab of its own: Settings' tab has no address field to type in.
    open_tab(PAGES + "signin")
    LIST = "document.querySelector('[role=menu][aria-label^=\"Saved passwords for\"]')"
    # A row's words, with none before its dots: the Svelte shells keep a space between the
    # name and the dots that the Vue ones don't, and neither draws it.
    rows = lambda: app.js(f"[...({LIST}?.querySelectorAll('[role=menuitem]') || [])].map(e => e.textContent.replace(/\\s+/g, ' ').replace(/ •/g, '•').trim())")
    check("the page's own scripts see nothing of the form script", app.js("window.seen", page=True) == "undefined,undefined,undefined,undefined", app.js("window.seen", page=True))
    check("a page's fields alone bring no list", not app.js(f"!!{LIST}"))
    page_click(app, "#password")
    app.wait(f"!!{LIST}", 10)
    # A row's words run together as the page holds them: the username, then the dots.
    check("a press on the password field lists the site's login, and Manage passwords…", rows() == ["asha@example.org••••••••", "Manage passwords…"], rows())
    # Under the field, in the window: the page's place, then the field's in the page.
    px, py = json.loads(app.cmd("bounds"))["reported"][:2]
    fx, fy, fw, fh = app.js("(()=>{const r=document.querySelector('#password').getBoundingClientRect();return [r.x,r.y,r.width,r.height]})()", page=True)
    lx, ly = app.js(f"(()=>{{const r={LIST}.getBoundingClientRect();return [r.x,r.y]}})()")
    check("the list hangs under the field, at its left edge", abs(lx - (px + fx)) <= 2 and abs(ly - (py + fy + fh + 4)) <= 2, (lx, ly, px + fx, py + fy + fh + 4))
    check("and is the shell's own area there, over the page", holds_hit(app, lx + 20, ly + 12), app.cmd("hit", lx + 20, ly + 12))

    # A press elsewhere on the page takes it away, with nothing filled.
    page_click(app, "#aside")
    app.wait(f"!{LIST}", 10)
    check("a press elsewhere on the page takes the list away, with nothing filled", app.js("document.querySelector('#password').value", page=True) == "")

    # A press on the login fills, once the list has been up for its first half second.
    page_click(app, "#email")
    app.wait(f"!!{LIST}", 10)
    time.sleep(0.7)
    click_menu_item(app, "asha@example.org")
    deadline = time.time() + 10
    filled = []
    while filled != ["asha@example.org", secret] and time.time() < deadline:
        filled = app.js("[document.querySelector('#email').value, document.querySelector('#password').value]", page=True)
        time.sleep(0.1)
    check("a press on the login fills its username and its password into the page", filled == ["asha@example.org", secret], [filled[0], len(filled[1]) if len(filled) > 1 else None])
    app.wait(f"!{LIST}", 10)
    check("and the list goes", not app.js(f"!!{LIST}"))
    check("no password is in the shell", secret not in app.js("document.documentElement.outerHTML"))

    # The page keeps the keyboard: Down in the field goes to the login, Escape takes the
    # list away with the field as it was, and Down then Enter fills.
    app.js("document.querySelector('#email').value = ''; document.querySelector('#password').value = ''; 1", page=True)
    page_click(app, "#password")
    app.wait(f"!!{LIST}", 10)
    app.cmd("key", "down")
    app.wait(f"!!{LIST}?.querySelector('.login.at')", 10)
    check("Down, pressed in the page's field, goes to the login", app.js(f"{LIST}.querySelector('[aria-current]').textContent.includes('asha@example.org')"))
    print(app.cmd("capture", os.path.join(OUT, "filling-list.png")), flush=True)
    app.cmd("key", "escape")
    app.wait(f"!{LIST}", 10)
    check("Escape in the field takes the list away, with nothing filled", app.js("document.querySelector('#password').value", page=True) == "")
    page_click(app, "#aside")
    page_click(app, "#password")
    app.wait(f"!!{LIST}", 10)
    app.cmd("key", "down")
    app.wait(f"!!{LIST}?.querySelector('.login.at')", 10)
    app.cmd("key", "enter")
    deadline = time.time() + 10
    filled = []
    while filled != ["asha@example.org", secret] and time.time() < deadline:
        filled = app.js("[document.querySelector('#email').value, document.querySelector('#password').value]", page=True)
        time.sleep(0.1)
    check("Down then Enter fills the login, from the keyboard alone", filled == ["asha@example.org", secret], [filled[0], len(filled[1]) if len(filled) > 1 else None])

    # Saving: a sign-in typed with a login that isn't saved, on a page whose form goes
    # through. Enter in the password field, with the list up and no arrow pressed, still
    # sends the page's form. Once the tab has gone on, the address field shows a key with
    # its panel; Save keeps the login, which the list then offers and fills.
    fresh = "second-horse-staple"
    KEY = "document.querySelector('[data-password-key]')"
    PANEL = "document.querySelector('[role=dialog][aria-label=\"Save password?\"]')"
    open_tab(PAGES + "signin-go")
    check("a page with nothing sent shows no key", not app.js(f"!!{KEY}"))
    page_click(app, "#email")
    app.cmd("type", "work@example.org")
    # On to the password as a person typing goes on, with Tab: the list under the first
    # field lies over the second, where a click would land on the list.
    app.cmd("key", "tab")
    deadline = time.time() + 10
    while app.js("document.activeElement && document.activeElement.id", page=True) != "password" and time.time() < deadline:
        time.sleep(0.1)
    app.cmd("type", fresh)
    typed = app.js("[document.querySelector('#email').value, document.querySelector('#password').value]", page=True)
    check("typing goes to the page's fields while a list is up", typed == ["work@example.org", fresh], [typed[0], len(typed[1])])
    app.cmd("key", "enter")
    loaded(app, PAGES + "clicks")
    check("Enter in the field, with no arrow pressed, sends the page's form", True)
    app.wait(f"!!{PANEL}", 10)
    said = app.js(f"{PANEL}.innerText.replace(/\\s+/g, ' ').trim()")
    named = app.js(f"{PANEL}.querySelector('input').value")
    check("once the tab has gone on, the key's panel asks to save, with the site and the username in its field", "Save password?" in said and named == "work@example.org" and "••••••••" in said and app.js(f"{KEY}.getAttribute('aria-expanded')") == "true", [said, named])
    check("no typed password is in the shell", fresh not in app.js("document.documentElement.outerHTML"))
    sx, sy = app.js(f"(()=>{{const r={PANEL}.getBoundingClientRect();return [r.x,r.y]}})()")
    check("the panel is the shell's own area over the page", holds_hit(app, sx + 20, sy + 60), app.cmd("hit", sx + 20, sy + 60))
    print(app.cmd("capture", os.path.join(OUT, "saving-panel.png")), flush=True)
    time.sleep(0.7)  # it takes no press in its first half second (sdk/question.js)
    click(app, "[role=dialog][aria-label=\"Save password?\"] button[type=submit]")
    app.wait(f"!{PANEL}&&!{KEY}", 10)
    check("Save takes the panel and the key away", True)
    open_tab(PAGES + "signin")
    page_click(app, "#password")
    app.wait(f"!!{LIST}", 10)
    check("the saved login is listed at the site's sign-in, with the one brought in", sorted(rows()[:-1]) == ["asha@example.org••••••••", "work@example.org••••••••"], rows())
    time.sleep(0.7)
    click_menu_item(app, "work@example.org")
    deadline = time.time() + 10
    filled = []
    while filled != ["work@example.org", fresh] and time.time() < deadline:
        filled = app.js("[document.querySelector('#email').value, document.querySelector('#password').value]", page=True)
        time.sleep(0.1)
    check("and fills with the password that was saved", filled == ["work@example.org", fresh], [filled[0], len(filled[1]) if len(filled) > 1 else None])

    # The key with the site's count (docs/password-autofill.md, "The key, its panel and
    # editing"): two logins saved for this site now. A press opens them.
    site = urllib.parse.urlparse(PAGES).netloc
    COUNT = "document.querySelector('[data-site-passwords-key]')"
    PASSWORDS = "document.querySelector('[role=dialog][aria-label=\"Passwords for %s\"]')" % site
    row = lambda user: "[...(%s?.querySelectorAll('.ui-site-passwords-row') || [])].find(r => r.textContent.includes(%s))" % (PASSWORDS, json.dumps(user))
    page_click(app, "#aside")
    app.wait(f"{COUNT}?.getAttribute('aria-label') === '2 saved passwords for this site'", 10)
    check("the key in the address field says the site has two saved passwords", re.findall(r"9\+|\d+", app.js(f"{COUNT}.textContent") or "")[:1] == ["2"], app.js(f"{COUNT}?.getAttribute('aria-label')"))
    click(app, "[data-site-passwords-key]")  # does: sitePasswordsList
    app.wait(f"!!{PASSWORDS} && {PASSWORDS}.querySelectorAll('.ui-site-passwords-row').length === 2", 10)
    check("a press on it opens the site's passwords, a row each, with no password", app.js(f"!!{row('asha@example.org')} && !!{row('work@example.org')}") and secret not in app.js("document.documentElement.outerHTML"))
    print(app.cmd("capture", os.path.join(OUT, f"filling-site-passwords{'-' + shell if shell else ''}.png")), flush=True)
    # Copy and Edit have the OS check the person first: on the Mac its sheet waits for a
    # person, which a run has none of; Linux has no check, the keyring being what is unlocked.
    if MAC:
        print("skip Copy and Edit in the key's panel: macOS checks the person, and a run has none", flush=True)
    else:
        click(app, "[aria-label=\"Copy the password for asha@example.org\"]")  # does: sitePasswordCopy
        app.wait(f"{row('asha@example.org')}?.textContent.includes('Password copied')", 10)
        check("Copy puts the password on the clipboard, and the row says so", True)
        click(app, "[aria-label=\"Edit work@example.org\"]")  # does: sitePasswordEdit
        FORM = "document.querySelector('form[aria-label=\"Edit work@example.org\"]')"
        app.wait(f"!!{FORM} && {FORM}.querySelectorAll('input')[1].value === {json.dumps(fresh)}", 10)
        check("Edit turns the row into its username and password", True)
        app.js(f"(() => {{ const i = {FORM}.querySelector('input'); i.value = 'work.renamed@example.org'; i.dispatchEvent(new Event('input')); return 1; }})()")
        click(app, "form[aria-label=\"Edit work@example.org\"] button[type=submit]")  # does: sitePasswordSave
        app.wait(f"!!{row('work.renamed@example.org')} && {row('work.renamed@example.org')}.textContent.includes('Saved')", 10)
        check("Save keeps the new username, which the list shows", not app.js(f"!!{row('work@example.org')}"))
    app.cmd("key", "escape")
    app.wait(f"!{PASSWORDS}", 10)

    # Generating, at a sign-up with a real form: Generate password at its new password, a
    # pick filling the password and its confirm field alike, and the login in Settings'
    # Passwords once the sign-up has gone through, under the name it was sent with.
    open_tab(PAGES + "create-account")
    page_click(app, "#email")
    app.cmd("type", "alex@example.org")
    page_click(app, "#password")
    app.wait(f"!!{LIST}", 10)
    check("a press on a sign-up's new password lists Generate password, and Manage passwords…", rows() == ["Generate password", "Manage passwords…"], rows())
    click_menu_item(app, "Generate password")  # does: passwordGenerate
    app.wait(f"{LIST}?.querySelectorAll('.made').length >= 3", 10)
    print(app.cmd("capture", os.path.join(OUT, "filling-generate.png")), flush=True)
    time.sleep(0.7)
    click(app, "[role=menu] .made")  # does: passwordGeneratePick
    deadline = time.time() + 10
    both = ["", ""]
    while not (both[0] and both[0] == both[1]) and time.time() < deadline:
        both = app.js("[document.querySelector('#password').value, document.querySelector('#confirm').value]", page=True)
        time.sleep(0.1)
    check("a pick fills the new password and its confirm field with the same password", both[0] != "" and both[0] == both[1] and len(both[0]) == 20, [len(both[0]), both[0] == both[1]])
    check("which isn't in the shell once picked", both[0] not in app.js("document.documentElement.outerHTML"))
    page_click(app, "#go")
    loaded(app, PAGES + "clicks")
    time.sleep(3)
    check("the sign-up, gone through, asks nothing more", not app.js("!!document.querySelector('[role=dialog][aria-label$=\"password?\"]')"))
    click(app, "[data-site-passwords-key]")
    # The panel draws Manage passwords… at once and its rows as Go answers, which move it down:
    # a click aimed before the rows lands on a row.
    app.wait(f"!!{PASSWORDS} && {PASSWORDS}.querySelectorAll('.ui-site-passwords-row').length >= 2", 10)
    click(app, ".ui-site-passwords-manage")  # does: passwordsManage
    deadline = time.time() + 15
    listed = []
    while not any("alex@example.org" in t for t in listed) and time.time() < deadline:
        listed = settings("[...document.querySelectorAll('.row.login .who')].map(e => e.textContent.replace(/\\s+/g, ' ').trim())") or []
        time.sleep(0.2)
    check("Settings' Passwords has the generated login, under the name the sign-up was sent with", any("alex@example.org" in t for t in listed), listed)
    app.close()


def filling_extensions_checks():
    """Filling with extensions on, as in a new profile: filling_checks in Standard."""
    filling_checks(extensions=True)


def holds_hit(app, x, y, timeout=5):
    """Whether the window comes to agree that a point is the shell's."""
    end = time.time() + timeout
    while time.time() < end:
        if app.cmd("hit", x, y) == "shell":
            return True
        time.sleep(0.05)
    return False


if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    parts = {"version": [version_checks], "filling": [filling_checks], "fillingext": [filling_extensions_checks], "fillingshells": [filling_shells_checks], "driver": [driver_checks], "browsing": [browsing_checks], "crashes": [crash_report_checks, failed_load_checks], "actions": [action_checks], "settings": [settings_checks], "timeline": [timeline_checks], "cookies": [cookie_checks], "visible": [visible_tabs_checks], "splits": [split_checks], "windows": [window_checks], "empty": [last_tab_checks], "leave": [leave_checks, leaving_checks, leave_behind_checks], "popups": [popup_checks], "strip": [tab_strip_checks], "sharing": [workspace_sharing_checks], "arc": [arc_welcome_checks, arc_folder_checks, arc_export_checks], "arcexport": [arc_export_checks], "pins": [pin_checks], "arcfolders": [arc_folder_checks], "move": [move_checks], "bounds": [bounds_checks], "profiles": [profile_checks], "copies": [copies_checks], "picker": [picker_checks], "relaunch": [relaunch_checks], "workspaces": [workspace_checks, workspace_menu_checks, workspace_delete_checks, workspace_sharing_checks], "sitedata": [site_data_checks, site_clear_checks], "sitecaches": [site_caches_checks], "httpslist": [https_list_checks], "mark": [download_mark_checks], "quiterase": [quit_erasure_checks], "shells": [shell_checks], "arshell": [arshell_checks], "webapis": [web_api_checks], "signals": [browser_signal_checks], "proxy": [proxy_checks], "http3": [http3_checks], "certs": [certificate_checks], "clientcert": [client_cert_checks], "passkeys": [passkey_checks], "sparks": [sparks_checks], "quit": [quit_checks, quit_at_message_checks, quit_keeps_a_sign_in_checks, quit_at_question_checks], "internal": [internal_checks], "links": [links_checks], "viewsource": [view_source_checks], "devtools": [devtools_checks, devtools_closing_checks, inspect_checks, devtools_address_checks], "inspect": [inspect_checks], "duplicate": [duplicate_checks], "location": [location_checks], "pressafterclose": [press_after_close_checks], "applink": [app_link_checks], "outside": [outside_link_checks], "serverkinds": [web_server_kinds_checks], "securedns": [secure_dns_checks], "again": [download_again_checks], "documents": [document_checks], "videodl": [video_download_checks], "streams": [stream_checks], "codecs": [codec_checks], "sound": [sound_checks]}
    # Each name given is a part, run in the order given; none runs them all. A name that
    # isn't a part ends the run before it starts: two names once read as one unknown name
    # and quietly ran every part on the shared desktop (2026-11-26).
    unknown = [a for a in sys.argv[1:] if a not in parts]
    if unknown:
        sys.exit("no part named %s; the parts are: %s" % (", ".join(unknown), " ".join(sorted(parts))))
    every = [version_checks, driver_checks, timeline_checks, browsing_checks, crash_report_checks, failed_load_checks, action_checks, settings_checks, filling_checks, filling_extensions_checks, internal_checks, visible_tabs_checks, split_checks, window_checks, last_tab_checks, leave_checks, leave_behind_checks, leaving_checks, popup_checks, tab_strip_checks, pin_checks, move_checks, bounds_checks, profile_checks, copies_checks, picker_checks, relaunch_checks, cookie_checks, workspace_checks, workspace_menu_checks, workspace_delete_checks, workspace_sharing_checks, arc_welcome_checks, arc_folder_checks, arc_export_checks, site_data_checks, site_clear_checks, site_caches_checks, https_list_checks, download_mark_checks, quit_erasure_checks, shell_checks, arshell_checks, browser_signal_checks, proxy_checks, http3_checks, client_cert_checks, secure_dns_checks, download_again_checks, document_checks, video_download_checks, stream_checks, codec_checks, sound_checks, web_api_checks, passkey_checks, sparks_checks, links_checks, view_source_checks, devtools_checks, devtools_closing_checks, inspect_checks, devtools_address_checks, duplicate_checks, location_checks, press_after_close_checks, app_link_checks, outside_link_checks, web_server_kinds_checks, quit_checks, quit_at_message_checks, quit_keeps_a_sign_in_checks, quit_at_question_checks]
    run_parts([c for a in sys.argv[1:] for c in parts[a]] if sys.argv[1:] else every)
