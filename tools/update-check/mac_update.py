#!/usr/bin/env python3
"""mac_update.py <app that asks 127.0.0.1:8177> <channel> <version wanted, or none> [--extension]
In a test Mac, from the root of the tree whose drivers match. Fills a listed profile with tabs,
a pin with its icon, a muted tab, colours, a password and, with --extension, uBlock Origin
Lite; lets the app's own updater find, download and install what the served manifest names
for the channel; and looks that the new app starts with all of it. With none, the app must say
it is up to date through two of its rounds. The served folder is ~/upd/served."""
import json, os, plistlib, shutil, signal, subprocess, sys, tempfile, time
SRC, CHANNEL, WANT = sys.argv[1:4]
EXT = "--extension" in sys.argv
HOME = os.path.expanduser("~/upd"); RUN = f"{HOME}/run-{int(time.time())}"; APP = f"{RUN}/Project B.app"
os.makedirs(RUN)
subprocess.run(["ditto", SRC, APP], check=True)
os.environ["PB_BIN"] = f"{APP}/Contents/MacOS/project_b"
sys.path.insert(0, os.path.join(os.getcwd(), "tools"))
import drive_first_app as d  # noqa: E402
import drive_extensions as x  # noqa: E402
version = lambda: plistlib.load(open(f"{APP}/Contents/Info.plist", "rb"))["CFBundleShortVersionString"]
ROOT = tempfile.mkdtemp(prefix="pb-upd-root-")
d.PART = "update"; os.makedirs(d.OUT, exist_ok=True)
CHANNELS = ["--root=" + ROOT]
SITE, SECRET = "update.example.org", "update-keeps-this"
said = lambda app, m: app.js(f"(chrome.send('shell',[{json.dumps(json.dumps(m))}]),1)")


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


def session():
    """The saved session, without the window's place and what changes by itself."""
    saved = json.load(open(f"{folder}/session.json"))
    return [[{k: v for k, v in t.items() if k in ("url", "workspace", "muted", "pin", "group")} for t in w["tabs"]] for w in saved["windows"]]


def what(app):
    """What a person would miss: the tabs, the pin, the mute, the prefs, the extensions."""
    tabs = d.tabs_of(app)["tabs"]
    prefs = json.load(open(f"{folder}/prefs.json"))
    return {"tabs": sorted(t["url"] for t in tabs if not t["url"].startswith("chrome")),
            "pins": json.load(open(f"{folder}/pins.json")) if os.path.exists(f"{folder}/pins.json") else None,
            "session": session(),
            "prefs": {k: v for k, v in prefs.items() if k not in ("updateNoticed",)},
            "extensions": x.buttons(app) if EXT else []}


def passwords(app):
    d.press_settings(app)
    x.settings_wait(app, "!!document.querySelector('.nav [data-parts~=passwords]')")
    x.settings(app, "(document.querySelector('.nav [data-parts~=passwords]').click(),1)")
    return wait(lambda: x.settings(app, "[...document.querySelectorAll('.row')].some(r=>r.textContent.includes('Passwords')&&r.textContent.includes('1 password'))"), 20)


if subprocess.run(["/usr/sbin/sysctl", "-n", "kern.hv_vmm_present"], capture_output=True, text=True).stdout.strip() != "1":
    sys.exit("in a test Mac only: it takes the app's device key out of the login keychain")
# Another copy's key would make macOS ask over the login's import, as each has a signature of its own.
subprocess.run(["security", "delete-generic-password", "-s", "Project B", "-a", "device key"], capture_output=True)
before = version()
print(f"from {before} on {CHANNEL}, wanted {WANT}; {APP}", flush=True)
os.makedirs(f"{ROOT}/update/amarit")
json.dump({"auto_update": False, "channel": CHANNEL}, open(f"{ROOT}/update/amarit/settings.json", "w"))
if "--flag" in sys.argv:  # extensions behind their flag, as in 0.3.17, turned on in Settings
    os.makedirs(ROOT + "/default"); json.dump({"extensions": "on"}, open(ROOT + "/default/flags.json", "w"))
app = d.App(None, extra=CHANNELS)
folder = f"{ROOT}/" + json.load(open(f"{ROOT}/profiles.json"))["profiles"][0]["id"]
A, B, C = d.PAGES.rstrip("/") + "/to-pin", d.PAGES, d.PAGES + "?other"
d.from_box(app, A)
tab = lambda u: next((t for t in d.tabs_of(app)["tabs"] if t["url"] == u), {})
wait(lambda: tab(A).get("favicon"), 20)
said(app, {"t": "run", "text": "tab.pin"})
for u in (B, C):
    app.cmd("opentab", "", u); wait(lambda: tab(u).get("title"), 20)
said(app, {"t": "muteTab", "id": tab(C)["id"], "on": True})
print("  the third tab muted:", bool(wait(lambda: tab(C).get("muted"), 5)), "(kept for the run only; no session keeps it)", flush=True)
if EXT:
    app.cmd("opentab", "", d.PAGES + "?store"); wait(lambda: tab(d.PAGES + "?store").get("title"), 20)
    x.visit(app, f"{x.WEB_STORE}detail/ublock-origin-lite/{x.UBOL_ID}")
    app.wait(f"!!({x.store_button('add')})", 60, page=True); x.click_store_button(app, "add"); time.sleep(1.5); x.answer_prompt(app)
    app.wait(f"!!({x.store_button('remove')})", 120, page=True); x.pin(app, x.UBOL_NAME, True)
d.press_settings(app)
x.settings_wait(app, "!!document.querySelector('.nav [data-parts~=import]')")
x.settings(app, "(document.querySelector('.nav [data-parts~=import]').click(),1)")
x.settings_wait(app, "!!document.querySelector('input[aria-label=\"Passwords file\"]')")
csv = f"Title,URL,Username,Password,Notes,OTPAuth\\nsite,https://{SITE}/,asha@example.org,{SECRET},,\\n"
x.settings(app, "(()=>{const i=document.querySelector('input[aria-label=\"Passwords file\"]');const f=new DataTransfer();"
           f"f.items.add(new File(['{csv}'],'Passwords.csv',{{type:'text/csv'}}));i.files=f.files;i.dispatchEvent(new Event('change',{{bubbles:true}}));return 1}})()")
imported = lambda: x.settings(app, "document.querySelector('[aria-label=Import]')?.innerText") or ""
d.check("a login comes in", bool(wait(lambda: "1 password" in imported(), 30)), imported()[-400:])
app.cmd("capture", f"{RUN}/imported.png")
app.close()
p = json.load(open(f"{folder}/prefs.json")); p.update(frameColor="#b0326e", theme="dark"); json.dump(p, open(f"{folder}/prefs.json", "w"))
json.dump({"auto_update": True, "channel": CHANNEL}, open(f"{ROOT}/update/amarit/settings.json", "w"))

app = d.App(None, extra=CHANNELS)
wait(lambda: len(d.tabs_of(app)["tabs"]) >= 3, 20); time.sleep(3)
was = what(app); print("before:", json.dumps(was)[:900], flush=True)
d.check(f"{before} has what was put in: three tabs, a pin with its icon, the colour" + (", the extension" if EXT else ""),
        {A, B, C} <= set(was["tabs"]) and "to-pin" in json.dumps(was["pins"]) and "data:" in json.dumps(was["pins"]) and was["prefs"]["frameColor"] == "#b0326e" and (not EXT or was["extensions"]), json.dumps(was)[:500])
log = f"{folder}/timeline.log"
if WANT == "none":
    time.sleep(150)
    words = [l for l in open(log, errors="replace") if "update" in l][-4:]
    d.check(f"{before} on {CHANNEL} is offered nothing through two rounds", version() == before and not app.js("!!document.querySelector('.update-notice,.update.ready')"), words)
    print("  its log:", *words, sep="\n  ", flush=True)
    app.close()
else:
    offer = "(document.querySelector('.update-notice')||document.querySelector('.update.ready'))"
    offered = wait(lambda: app.js(f"{offer}?.textContent.trim()||''"), 300) or ""
    d.check(f"its own updater finds {WANT}, downloads it and offers it", WANT in offered, offered)
    app.cmd("capture", f"{RUN}/offered.png")
    old = pids(); said(app, {"t": "relaunch"})
    d.check(f"Relaunch puts {WANT} in place", bool(wait(lambda: version() == WANT, 120)), version())
    # The old copy is this script's child: the relaunch waits until it is gone, reaped too.
    d.check("the old copy ended cleanly", app.proc.wait(timeout=60) == 0, app.proc.returncode)
    d.App.running.remove(app)
    new = wait(lambda: [q for q in pids() if q not in old], 60)
    d.check("and starts it by itself", bool(new), (old, new))
    d.check("signed as we sign", subprocess.run(["codesign", "--verify", "--deep", "--strict", APP]).returncode == 0)
    time.sleep(12)
    subprocess.run(["deskrig", "shot", f"{RUN}/updated.png"], capture_output=True)
    d.check("it is still up 12 s later", bool(new) and new[0] in pids())
    for q in pids():
        r = subprocess.run(["/usr/bin/osascript", "-l", "JavaScript", "-e", d.TERMINATE % q], capture_output=True, text=True, timeout=20)
        print("  asked", q, "to quit:", r.stdout.strip(), r.stderr.strip(), flush=True)
    d.check("and quits when asked", bool(wait(lambda: not pids(), 30)), subprocess.run("ps -axo pid,ppid,etime,command | grep '[M]acOS/project_b' | grep -v type=", shell=True, capture_output=True, text=True).stdout[:700])
    app = d.App(None, extra=CHANNELS)
    wait(lambda: len(d.tabs_of(app)["tabs"]) >= 3, 20); time.sleep(3)
    now = what(app); print("after:", json.dumps(now)[:900], flush=True)
    for k in was:
        same = {a: b for a, b in was[k].items() if now[k].get(a) != b} == {} if k == "prefs" else was[k] == now[k]
        d.check(f"{WANT} has the same {k}", same, "" if same else f"{was[k]} -> {now[k]}"[:600])
    d.check("and the login is there", bool(passwords(app)))
    app.cmd("capture", f"{RUN}/after.png")
    app.close()
print(f"\n{'all passed' if not d.failures else str(len(d.failures) if hasattr(d.failures, '__len__') else d.failures) + ' FAILED'}")
sys.exit(1 if d.failures else 0)
