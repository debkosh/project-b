#!/usr/bin/env python3
"""Copy and paste in the real app, through Go's keys and the Mac's clipboard.

NEEDS A PERSON LOGGED IN at this Mac's screen: the clipboard belongs to their desktop
session, and an app started from a background job can't reach it. What they had copied
goes back on it after. Start it through on_screen.py:

    tools/test.sh screen                                   # with the other real-screen checks
    tools/on_screen.py python3 tools/check_clipboard.py    # alone

PB_BIN picks another binary.
"""

import http.server
import json
import os
import subprocess
import sys
import tempfile
import threading
import time

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
import drive_first_app as drive  # noqa: E402
from drive_first_app import INPUT, VALUE, check  # noqa: E402


def clipboard_checks():
    """Copy and paste go through Go to whichever page has the keyboard: here, the shell."""
    app = drive.App(tempfile.mkdtemp(prefix="pb-profile-"))
    drive.focus_bar(app)
    app.cmd("type", "copied text")
    app.wait(f"{VALUE}==='copied text'")
    subprocess.run(["pbcopy"], input=b"")
    app.cmd("key", "cmd+a")
    app.cmd("key", "cmd+c")
    # The copy is the renderer's to make: emptied before it, the field gave nothing to copy, on
    # a first start above all (2026-12-25).
    end = time.time() + 5
    while subprocess.run(["pbpaste"], capture_output=True).stdout != b"copied text" and time.time() < end:
        time.sleep(0.05)
    app.js(f"{INPUT}.value=''")
    app.cmd("key", "cmd+v")
    try:
        app.wait(f"{VALUE}==='copied text'", 5)
        check("Cmd+A, Cmd+C and Cmd+V work in the address bar", True)
    except TimeoutError as e:
        check("Cmd+A, Cmd+C and Cmd+V work in the address bar", False, e)
    app.close()



def arshell_copy_checks():
    """Curve's Copy Address from the menu bar, an action with no click in the shell, puts the
    page's address on the Mac's clipboard: Go writes it, as the shell's own write would be
    refused (docs/fragility.md)."""
    app = drive.App(None, [f"--root={tempfile.mkdtemp(prefix='pb-root-')}"])
    send = lambda msg: app.js(f"chrome.send('shell', [{json.dumps(json.dumps(msg))}]), 1")
    try:
        app.wait("location.href==='chrome://shell/pbshell/'", 30)
        send({"t": "run", "text": "shells:arshell"})
        app.wait("location.href==='chrome://shell/arshell/'&&!!document.querySelector('.arshell')", 30)
        send({"t": "navigate", "text": drive.URL_A})
        app.wait("document.querySelector('[role=tab][aria-selected=true]')?.title !== 'New Tab'", 30)
        send({"t": "run", "text": "tab.copyAddress"})
        for _ in range(40):
            pasted = subprocess.run(["pbpaste"], capture_output=True, text=True).stdout
            if pasted == drive.URL_A:
                break
            time.sleep(0.25)
        check("Curve's Copy Address from the menu bar puts the page's address on the clipboard", pasted == drive.URL_A, repr(pasted))
    finally:
        app.close()


def page_paste_checks():
    """Pasting in a page: by the keys, and by the page's menu, however long it was open; and a page's
    own script reads the clipboard only once the person says so."""
    class Site(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            body = b"""<!doctype html><title>Paste</title><textarea id=box style='display:block;width:300px;height:120px'></textarea><button id=read style='display:block;width:300px;height:60px'>Read</button><p>words</p>
<script>window.read=()=>navigator.clipboard.readText().then(t=>window.got=t,e=>window.got=e.name);document.getElementById('read').onclick=read</script>"""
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
    app = drive.App(tempfile.mkdtemp(prefix="pb-profile-"))
    box = "document.getElementById('box').value"
    menu = "[...document.querySelectorAll('[role=menu] [role^=menuitem]')]"

    def pasted(want):
        try:
            return app.wait(f"{box}==={json.dumps(want)}", 5, page=True) and None
        except TimeoutError:
            return repr(app.js(box, page=True))

    try:
        app.js(f"chrome.send('shell', [{json.dumps(json.dumps({'t': 'navigate', 'text': site}))}]), 1")
        drive.loaded(app, site)
        subprocess.run(["pbcopy"], input=b"by the keys")
        drive.page_click(app, "#box")
        app.cmd("key", "cmd+v")
        said = pasted("by the keys")
        check("Cmd+V pastes in a page", said is None, said)
        for name, text, wait in (("Paste in a page's menu pastes", "by the menu", 0), ("and after the menu was open for 7 seconds", "by a slow hand", 7)):
            subprocess.run(["pbcopy"], input=text.encode())
            app.js(f"{box}='';0", page=True)
            drive.page_click(app, "#box", "rightclick")
            app.wait(f"{menu}.length>0", 10)
            time.sleep(wait)
            app.wait(f"(e=>e&&(e.click(),1))({menu}.find(e=>e.textContent.trim().startsWith('Paste')))", 5)
            said = pasted(text)
            check(name, said is None, said)
            app.wait(f"{menu}.length===0", 5)  # A press while it closes is the menu's.
        drive.page_click(app, "#read")
        question = "document.querySelector('.ui-permission')"
        app.wait(f"!!{question}", 10)
        asked = app.js(f"{question}.getAttribute('aria-label')")
        check("a page's button asks before its script reads the clipboard", asked == f"http://127.0.0.1:{server.server_port} wants to see the text and images you copy" and not app.js("!!window.got", page=True), asked)
        time.sleep(1)  # A press as it opens isn't an answer.
        app.js(f"[...{question}.querySelectorAll('button')].find((b)=>b.textContent.trim()==='Block').click()")
        app.wait("!!window.got", 10, page=True)
        got = app.js("window.got", page=True)
        check("and blocked, it reads nothing", got == "NotAllowedError", got)
        app.close()
    finally:
        server.shutdown()


if __name__ == "__main__":
    os.makedirs(drive.OUT, exist_ok=True)
    # The clipboard is the person's at this Mac: what they had copied goes back after.
    theirs = subprocess.run(["pbpaste"], capture_output=True).stdout
    try:
        drive.run_parts([clipboard_checks, page_paste_checks, arshell_copy_checks])
    finally:
        subprocess.run(["pbcopy"], input=theirs)
