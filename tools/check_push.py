#!/usr/bin/env python3
"""Pushes (docs/web-apps.md), in the real app on a Mac, through Google's service: a site
subscribed in two workspaces, a push to each, one sent while the app is shut, a subscription
that outlives a restart, and the ways one ends: its service worker, its page, and the site
blocked.

It needs the internet, and sends only what it makes up, to itself. No display is needed:
everything goes through the app's driver. PB_BIN picks another binary, and PB_WEBPUSH a built
tools/webpush, where there is no Go. On Linux tools/linux/check_web_apps.py runs it in the
installed Flatpak. Not here: the notification's look, and a click on it.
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
import drive_first_app as d  # noqa: E402
from drive_first_app import App, check  # noqa: E402

d.OUT = os.path.join(d.ROOT, "build/push")

# The page names its workspace to its worker, which can't tell it otherwise, and the worker
# tells the site what it is sent.
PAGE = """<!doctype html><title>Kitchen</title><script>
async function subscribe(who, key) {
  await (await caches.open('who')).put('/who', new Response(who));
  const worker = await navigator.serviceWorker.register('/sw.js');
  await navigator.serviceWorker.ready;
  const s = await worker.pushManager.subscribe({userVisibleOnly: true, applicationServerKey: key});
  return s.toJSON();
}
async function subscription() {
  const worker = await navigator.serviceWorker.getRegistration();
  const s = await worker?.pushManager.getSubscription();
  return s ? s.toJSON() : 'none';
}
async function unsubscribe() {
  const worker = await navigator.serviceWorker.getRegistration();
  return (await worker.pushManager.getSubscription()).unsubscribe();
}
async function unregister() {
  return (await navigator.serviceWorker.getRegistration()).unregister();
}
// The driver reads a value, not a promise.
function run(name, job) {
  window[name] = '';
  job.then((v) => (window[name] = JSON.stringify(v)), (e) => (window[name] = JSON.stringify('failed: ' + e)));
  return 1;
}
</script>"""
WORKER = """
oninstall = () => skipWaiting();
onactivate = (e) => e.waitUntil(clients.claim());
onpush = (e) => e.waitUntil((async () => {
  const who = await (await (await caches.open('who')).match('/who')).text();
  const text = e.data ? e.data.text() : 'nothing';
  await registration.showNotification('Kitchen', {body: text});
  await fetch('/got', {method: 'POST', body: JSON.stringify([who, text])});
})());
"""


class Site(http.server.BaseHTTPRequestHandler):
    got = []  # Each push a worker had: its workspace and the text.

    def do_GET(self):
        worker = self.path == "/sw.js"
        self.answer("text/javascript" if worker else "text/html", (WORKER if worker else PAGE).encode())

    def do_POST(self):
        Site.got.append(tuple(json.loads(self.rfile.read(int(self.headers["Content-Length"])))))
        self.answer("text/plain", b"")

    def answer(self, kind, body):
        self.send_response(200)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


def until(test, timeout=20):
    """Polls test until it is truthy, and returns its last answer."""
    deadline = time.time() + timeout
    while not (got := test()) and time.time() < deadline:
        time.sleep(0.1)
    return got


def ask(app, tab, job, timeout=60):
    """What a promise of the page's comes to."""
    app.js(f"run('answer', {job})", tab=tab)
    return json.loads(until(lambda: app.js("window.answer", tab=tab), timeout) or '"no answer"')


def open_in(app, workspace, url):
    tab = int(app.cmd("opentab", workspace, url))
    app.wait(f"location.href==={json.dumps(url)}&&document.readyState==='complete'", tab=tab)
    return tab


def push_checks():
    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Site)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    site = f"http://127.0.0.1:{server.server_port}/"
    sender = os.path.join(tempfile.mkdtemp(prefix="pb-webpush-"), "webpush")
    if not (ready := os.environ.get("PB_WEBPUSH")):
        subprocess.run(["go", "build", "-o", sender, os.path.join(d.ROOT, "tools/webpush/main.go")], check=True)
    run = lambda *a: subprocess.run([ready or sender, *a], capture_output=True, text=True, timeout=60, check=True).stdout.strip()
    private, public = run("key").split()
    send = lambda s, text: run("send", private, s["endpoint"], s["keys"]["p256dh"], s["keys"]["auth"], text)

    profile = tempfile.mkdtemp(prefix="pb-profile-")
    kept = os.path.join(profile, "chromium", "push.json")
    client = os.path.join(profile, "chromium", "Push")

    def subscribed():
        """The workspaces with a subscription, as the engine keeps them."""
        try:
            with open(kept) as f:
                return sorted(s["workspace"] for s in json.load(f)["subscriptions"])
        except OSError:
            return []

    allow(profile, site, "block")
    app = App(profile)
    refused = ask(app, open_in(app, "a", site), f"subscribe('a', {json.dumps(public)})")
    check("a site that may not notify can't subscribe", str(refused).startswith("failed: NotAllowedError"), refused)
    check("and nothing was asked of the push service", not os.path.exists(client) and not subscribed(), client)
    stop(app)

    allow(profile, site, "allow")
    app = App(profile)
    time.sleep(11)  # Past the wait after a start (core/later).
    check("with no site subscribed, a start asks nothing of it either", not os.path.exists(client), client)
    tabs = {w: open_in(app, w, site) for w in ("a", "b")}
    subs = {w: ask(app, t, f"subscribe('{w}', {json.dumps(public)})") for w, t in tabs.items()}
    good = all(isinstance(s, dict) and s["endpoint"].startswith("https://") for s in subs.values())
    check("a site subscribes in two workspaces", good and subs["a"]["endpoint"] != subs["b"]["endpoint"], subs)
    if not good:
        raise RuntimeError("no subscription, so there is nothing more to check")
    check("each is kept with its workspace", until(lambda: subscribed() == ["a", "b"]), subscribed())

    for w, text in (("a", "Soup is ready"), ("b", "Bread: ₹40, è pronto")):
        Site.got.clear()
        sent = send(subs[w], text)
        until(lambda: Site.got, 30)
        time.sleep(1)  # Time for one that shouldn't come.
        check(f"a push to workspace {w} reaches its worker alone, word for word", Site.got == [(w, text)], (sent, Site.got))

    stop(app)
    Site.got.clear()
    sent = send(subs["b"], "While you were out")
    app = App(profile)
    until(lambda: Site.got, 60)
    check("one sent while the app is shut comes after its next start, with no page of the site's open",
          Site.got == [("b", "While you were out")], (sent, Site.got))
    tabs = {w: open_in(app, w, site) for w in ("a", "b")}
    again = {w: ask(app, t, "subscription()") for w, t in tabs.items()}
    check("after a restart each workspace has the subscription it had", again == subs, (again, subs))

    check("a service worker removed takes its subscription",
          ask(app, tabs["a"], "unregister()") is True and until(lambda: subscribed() == ["b"]), subscribed())
    Site.got.clear()
    sent = send(subs["b"], "Still here")
    until(lambda: Site.got, 30)
    check("and the other workspace's goes on", Site.got == [("b", "Still here")], (sent, Site.got))
    check("unsubscribing ends it", ask(app, tabs["b"], "unsubscribe()") is True and ask(app, tabs["b"], "subscription()") == "none"
          and until(lambda: subscribed() == []), subscribed())
    gone = until(lambda: (said := send(subs["b"], "Anyone?")).split()[0] in ("404", "410") and said, 30)
    check("and the service takes no more for it", bool(gone), gone)

    # A site blocked while the app runs, and one blocked while it is shut: nothing is left to
    # keep the app connected for.
    setting = lambda value: app.js("(chrome.send('shell',[%s]),1)" % json.dumps(json.dumps(
        {"t": "setSiteSetting", "origin": site.rstrip("/"), "kind": "notifications", "value": value})))
    subscribe = lambda: ask(app, tabs["b"], f"subscribe('b', {json.dumps(public)})")
    ended = subscribe()
    check("it can subscribe again", isinstance(ended, dict) and until(lambda: subscribed() == ["b"]), ended)
    setting("block")
    check("blocking the site ends its subscription at once", until(lambda: subscribed() == []) and ask(app, tabs["b"], "subscription()") == "none", subscribed())
    gone = until(lambda: (said := send(ended, "Anyone?")).split()[0] in ("404", "410") and said, 30)
    check("at the service too", bool(gone), gone)
    setting("allow")
    check("allowed again, it can subscribe", isinstance(subscribe(), dict) and until(lambda: subscribed() == ["b"]), subscribed())
    stop(app)
    allow(profile, site, "block")
    app = App(profile)
    check("blocked while the app was shut, it ends soon after the next start", until(lambda: subscribed() == [], 30), subscribed())
    stop(app)


def allow(profile, site, answer):
    """Answers the site's question to notify, as kept in the profile."""
    with open(os.path.join(profile, "sites.json"), "w") as f:
        json.dump({site.rstrip("/"): {"notifications": answer}}, f)


def stop(app):
    d.press_quit(app)
    app.proc.wait(timeout=30)
    App.running.remove(app)


if __name__ == "__main__":
    os.makedirs(d.OUT, exist_ok=True)
    d.run_parts([push_checks])
