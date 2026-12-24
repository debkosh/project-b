#!/usr/bin/env python3
"""ext_update.py <app that asks 127.0.0.1:8177> <version wanted> [--flag] [--byhand]
An installed extension over a real update on a Mac. uBlock Origin Lite is installed from the
Chrome Web Store, two of its own settings are changed and it blocks an ad host; the app updates
itself; then the extension has to be there, blocking, with its settings. --flag: the old build
has extensions behind their flag (0.3.17), turned on in Settings by hand first. --byhand: the
new build has them off (a Dev build moved to 0.3.18): it says what is there without, then the
flag is turned on in Settings, Flags, by real clicks, and Relaunch pressed."""
import json, os, plistlib, subprocess, sys, tempfile, time
SRC, WANT = sys.argv[1:3]
HOME = os.path.expanduser("~/upd"); RUN = f"{HOME}/run-{int(time.time())}"; APP = f"{RUN}/Project B.app"
if subprocess.run(["/usr/sbin/sysctl", "-n", "kern.hv_vmm_present"], capture_output=True, text=True).stdout.strip() != "1":
    sys.exit("in a test Mac only")
os.makedirs(RUN); subprocess.run(["ditto", SRC, APP], check=True)
os.environ["PB_BIN"] = f"{APP}/Contents/MacOS/project_b"
sys.path.insert(0, os.path.join(os.getcwd(), "tools"))
import drive_first_app as d, drive_extensions as x  # noqa: E402
d.PART = "extupdate"; os.makedirs(d.OUT, exist_ok=True)
version = lambda: plistlib.load(open(f"{APP}/Contents/Info.plist", "rb"))["CFBundleShortVersionString"]
ROOT = tempfile.mkdtemp(prefix="pb-ext-root-"); P = ROOT + "/default"; ARGS = ["--root=" + ROOT]
said = lambda app, m: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(m))}]),1)")
DASH = f"chrome-extension://{x.UBOL_ID}/dashboard.html"
BOX = "document.querySelector('#%s input[type=checkbox]')"


def wait(f, t):
    end = time.time() + t
    while time.time() < end:
        try:
            v = f()
        except (TimeoutError, KeyError, IndexError):
            v = None
        if v:
            return v
        time.sleep(0.3)
    return None


def pids():
    out = subprocess.run(["ps", "-axo", "pid=,command="], capture_output=True, text=True).stdout
    return [int(l.split(None, 1)[0]) for l in out.splitlines() if l.split(None, 1)[1].startswith(f"{APP}/Contents/MacOS/project_b ") and "--type=" not in l]


def updates(on):
    os.makedirs(f"{ROOT}/update/amarit", exist_ok=True)
    json.dump({"auto_update": on, "channel": "stable"}, open(f"{ROOT}/update/amarit/settings.json", "w"))


def page_is(app, start):
    try:
        return app.js(f"location.href.startsWith({json.dumps(start)})", page=True)
    except RuntimeError:
        return False


def own(app):
    """Two of the extension's own settings, read on its own page."""
    app.cmd("opentab", "", DASH)
    if not wait(lambda: page_is(app, "chrome-extension"), 40):
        print("  its page didn't open; tabs:", d.tabs_of(app)["tabs"], flush=True); app.cmd("capture", f"{RUN}/no-page.png")
    app.wait(f"location.href.startsWith('chrome-extension')&&document.readyState==='complete'&&!!{BOX % 'autoReload'}", 30, page=True); time.sleep(2)
    return {k: app.js((BOX % k) + ".checked", page=True) for k in ("autoReload", "showBlockedCount")}


def blocks(app):
    app.cmd("opentab", "", d.PAGES); wait(lambda: app.js("document.readyState==='complete'&&location.href.startsWith('http://127')", page=True), 20); time.sleep(1)
    return x.fetch_ad(app)


def flag_by_hand(app):
    """Settings, Flags, the Extensions switch and Relaunch, by real clicks."""
    x.open_settings(app); x.settings_wait(app, "!!document.querySelector('.nav')", 30)
    x.settings(app, "document.querySelector('[data-section=flags]').click()")
    x.settings_wait(app, "!!document.querySelector('section[aria-label=Flags]')"); time.sleep(1)
    print("  the flag's row says:", x.settings(app, "document.querySelector('#flag-extensions').closest('.row')?.innerText"), flush=True)
    x.settings_click(app, "#flag-extensions")
    button = "[...document.querySelectorAll('button')].find(b=>b.textContent.trim()==='Relaunch')"
    x.settings_wait(app, f"!!{button}")
    print("  before Relaunch, toolbar buttons:", x.buttons(app), "| page says:", x.settings(app, f"{button}.closest('.row')?.innerText"), flush=True)
    app.cmd("capture", f"{RUN}/flag.png")
    old = pids(); x.settings_click_found(app, button)
    code = app.proc.wait(timeout=60); d.App.running.remove(app)
    new = wait(lambda: [q for q in pids() if q not in old], 60)
    d.check("Relaunch in Flags starts the app again by itself", code == 0 and bool(new), (code, new)); time.sleep(8)
    subprocess.run(["deskrig", "shot", f"{RUN}/relaunched.png"], capture_output=True)
    quit_all()


def quit_all():
    for q in pids():
        subprocess.run(["/usr/bin/osascript", "-l", "JavaScript", "-e", d.TERMINATE % q], capture_output=True, timeout=20)
    d.check("the app that started itself quits when asked", bool(wait(lambda: not pids(), 30)), pids())


subprocess.run(["security", "delete-generic-password", "-s", "Project B", "-a", "device key"], capture_output=True)
print(f"from {version()} to {WANT}; {APP}", flush=True); updates(False)
app = d.App(None, extra=ARGS); time.sleep(2)
if "--flag" in sys.argv:
    flag_by_hand(app); app = d.App(None, extra=ARGS); time.sleep(2)
app.cmd("opentab", "", d.PAGES); time.sleep(3)
x.visit(app, f"{x.WEB_STORE}detail/ublock-origin-lite/{x.UBOL_ID}")
app.wait(f"!!({x.store_button('add')})", 60, page=True); x.click_store_button(app, "add"); time.sleep(1.5); x.answer_prompt(app)
app.wait(f"!!({x.store_button('remove')})", 120, page=True); x.pin(app, x.UBOL_NAME, True)
first = own(app)
for k in first:
    app.js((BOX % k) + ".click()", page=True)
time.sleep(3); app.close()
json.dump({d.PAGES.rstrip("/"): {"ads": "off"}}, open(P + "/sites.json", "w")); updates(True)

app = d.App(None, extra=ARGS); time.sleep(4)
was = own(app); shown, ad = x.buttons(app), blocks(app)
d.check("the old build: two of its settings changed, its button shown, the ad host blocked", was == {k: not v for k, v in first.items()} and shown == [x.UBOL_NAME] and ad == "blocked", (first, was, shown, ad))
offered = wait(lambda: app.js("(document.querySelector('.update-notice')||document.querySelector('.update.ready'))?.textContent.trim()||''"), 300) or ""
d.check(f"{WANT} is offered", WANT in offered, offered)
old = pids(); said(app, {"t": "relaunch"}); app.proc.wait(timeout=90); d.App.running.remove(app)
d.check(f"{WANT} is in place and started by itself", version() == WANT and bool(wait(lambda: [q for q in pids() if q not in old], 60)), version())
time.sleep(10); subprocess.run(["deskrig", "shot", f"{RUN}/updated.png"], capture_output=True); quit_all()

app = d.App(None, extra=ARGS); time.sleep(4)
if "--byhand" in sys.argv:
    print("  the new build before the flag: buttons", x.buttons(app), "ad host", blocks(app), flush=True)
    flag_by_hand(app); app = d.App(None, extra=ARGS); time.sleep(4)
now, shown, ad = own(app), x.buttons(app), blocks(app)
app.cmd("capture", f"{RUN}/after.png")
d.check("the new build: its button is there", shown == [x.UBOL_NAME], shown)
d.check("it blocks the ad host", ad == "blocked", ad)
d.check("and has the settings it was given", now == was, (was, now))
app.close()
n = len(d.failures) if hasattr(d.failures, "__len__") else d.failures
print("all passed" if not n else f"{n} FAILED"); sys.exit(1 if n else 0)
