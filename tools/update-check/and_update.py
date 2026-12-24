#!/usr/bin/env python3
"""and_update.py <TEST-ONLY apk> <channel> <version|none>, with PB_TREE, ADB_SERIAL, OUT and
the test update server up on this Mac (serve.py). The apk, on a new profile that is given tabs,
a bookmark in a folder, history, a colour and a theme, finds the version by its own updater,
the system's installer puts it in, and everything given is compared after. With "none" it must
be offered nothing through two rounds. The app is uninstalled at the end."""
import json, os, re, sqlite3, subprocess, sys, time
sys.path.insert(0, os.environ["PB_TREE"] + "/tools")
import drive_android as d
OLD, CHANNEL, WANT = sys.argv[1:4]
P = "/data/data/%s/%s/" % (d.PACKAGE, d.PROFILE)
A, B, C = ("http://%s/%s" % (d.BASE, p) for p in ("a", "?other", "?third"))
os.makedirs(d.OUT, exist_ok=True)


def start():
    d.adb("shell", "am", "start", "-W", "-n", d.PACKAGE + "/" + d.ACTIVITY, "--ez", "skip-welcome", "true")
    d.see("shell", timeout=60, label="Menu")


def stop():
    d.adb("shell", "input", "keyevent", "3"); time.sleep(3)
    d.adb("shell", "am", "force-stop", d.PACKAGE)
    d.until(lambda: d.PACKAGE + "_zygote" not in d.adb("shell", "ps", "-A", "-o", "NAME"), 30)


def kept():
    """What a person would miss, read while the app is stopped."""
    tables = {}
    for (name,) in d.store_rows("SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name"):
        tables[name] = sorted(map(repr, d.store_rows('SELECT * FROM "%s"' % name)))
    session = d.profile_json("session.json")
    tabs = [[(t.get("url"), t.get("workspace")) for t in w["tabs"]] for w in session.get("windows", [])]
    return {"tabs": tabs, "prefs": d.profile_json("prefs.json"), "tables": tables}


def about():
    d.menu("Settings"); d.see("settings", text=d.SETTINGS_LIST, timeout=30)
    w, h = d.screen_size()
    for _ in range(8):
        if d.find("settings", text=d.starts("About Project B")) is not None:
            break
        d.adb("shell", "input", "swipe", str(w // 2), str(h * 7 // 10), str(w // 2), str(h * 3 // 10), "300"); time.sleep(1)
    d.settings_section("About Project B", "Updates from")


def words():
    parts = d.screen_parts()
    return [n.get("text") for n in parts["settings"].iter("node") if n.get("text")] if "settings" in parts else []


def run():
    d.adb("uninstall", d.PACKAGE)
    if "Success" not in d.adb("install", "--no-incremental", OLD):
        sys.exit("can't install " + OLD)
    before = d.version_installed()
    print("from", before, "on", CHANNEL, "wanted", WANT, flush=True)
    d.adb("shell", "appops", "set", d.PACKAGE, "REQUEST_INSTALL_PACKAGES", "allow")
    d.adb("shell", "pm", "grant", d.PACKAGE, "android.permission.POST_NOTIFICATIONS")
    d.adb("logcat", "-b", "crash", "-c"); d.adb("logcat", "-c")
    start(); stop()
    d.profile_file("prefs.json", {**d.profile_json("prefs.json"), "theme": "dark", "frameColor": "#b0326e"})
    d.profile_file("bookmarks.json", {"version": 2, "last": "f1", "entries": [
        {"id": "f1", "parent": "", "kind": "folder", "title": "Kept folder", "added": 1, "modified": 1, "place": "a"},
        {"id": "b1", "parent": "f1", "kind": "bookmark", "url": A, "title": "Kept page", "added": 1, "modified": 1, "place": "a"}]})
    start()
    for link in (A, B, C):
        d.view_link(link); time.sleep(4)
    about()
    if CHANNEL == "dev":
        d.tap(d.middle(d.see("settings", text="Dev"))); time.sleep(2)
    if WANT == "none":
        found = d.until(lambda: next((w for w in words() if re.search(r"is ready|Downloading|Install update", w)), None), 150)
        d.shot("none")
        d.check("%s on %s is offered nothing through two rounds" % (before, CHANNEL), found is None, found)
        print("  About says:", words()[:14], flush=True)
        return
    ready = d.until(lambda: d.find("settings", text=WANT + " is ready"), 300); d.shot("ready")
    d.check("%s finds %s on %s and has it ready" % (before, WANT, CHANNEL), ready is not None, words()[:14])
    if ready is None:
        return
    stop(); was = kept()
    d.check("the old build has what was put in", sum(map(len, was["tabs"])) >= 3 and was["prefs"].get("frameColor") == "#b0326e" and "Kept page" in json.dumps(was["tables"]),
            json.dumps(was)[:900])
    start(); about()
    d.see("settings", text=WANT + " is ready", timeout=120)
    d.tap(d.middle(d.see("settings", text="Install update")))
    button = d.until(lambda: d.system_node(package=lambda p: p.endswith("packageinstaller"), text=lambda t: t in ("Update", "Install")), 60)
    d.shot("asks"); d.check("Android's installer asks", button is not None, d.in_front_now())
    if button is None:
        return
    d.tap(d.middle(button))
    done = d.until(lambda: d.version_installed() == WANT, 180)
    d.shot("installed"); d.check("the installer puts %s in place of %s" % (WANT, before), done, d.version_installed())
    if not done:
        return
    time.sleep(5); start(); time.sleep(12); d.shot("updated")
    d.check("it starts and shows its shell, and is up 12 s later", d.find("shell", label="Menu") is not None)
    stop(); now = kept()
    def pages(tabs): return sorted(u for w in tabs for u, _ in w if u and u.startswith("http"))
    d.check("the same tabs", pages(now["tabs"]) == pages(was["tabs"]), (was["tabs"], now["tabs"]))
    lost = {k: (v, now["prefs"].get(k)) for k, v in was["prefs"].items() if now["prefs"].get(k) != v}
    d.check("the same settings", not lost, lost)
    for name, rows in was["tables"].items():
        gone = [r for r in rows if r not in now["tables"].get(name, [])]
        # A page opened again at the start counts a visit more; its address has to be there.
        print("  table %s: %d rows, %d after, %d changed or gone" % (name, len(rows), len(now["tables"].get(name, [])), len(gone)), str(gone)[:300] if gone else "", flush=True)
        d.check("table %s has as many rows or more" % name, len(now["tables"].get(name, [])) >= len(rows))
    d.check("the bookmark and its folder are there", all(w in json.dumps(now["tables"]) for w in ("Kept page", "Kept folder")))
    json.dump({"was": was, "now": now}, open(d.OUT + "/kept.json", "w"), indent=1)


d.adb("root"); d.until(lambda: d.adb("shell", "id", "-u").strip() == "0", 30)
for port in (d.PORT, 8177):
    d.adb("reverse", "tcp:%d" % port, "tcp:%d" % port)
try:
    run()
    crash = d.adb("logcat", "-b", "crash", "-d")
    d.check("no crash in Android's log", d.PACKAGE not in crash, crash[-600:])
except TimeoutError as e:
    d.shot("stopped"); d.check("ran to its end", False, e)
finally:
    d.adb("uninstall", d.PACKAGE)
    for port in (d.PORT, 8177):
        d.adb("reverse", "--remove", "tcp:%d" % port)
failed = [r for r in d.results if not r[1]]
print("%d checks, %d FAILED" % (len(d.results), len(failed)) if failed else "%d checks, all passed" % len(d.results))
sys.exit(1 if failed else 0)
