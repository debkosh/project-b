#!/usr/bin/env python3
"""Import on Linux, in the real app (docs/onboarding.md, Import on Linux). Run it headless:

    tools/linux/headless.sh --script tools/linux/check_import.py

It makes a Linux home of browserdata's test home: Chrome's profiles in ~/.config/google-chrome,
with its passwords as Linux seals them, and Firefox's in its snap's folder. The app, started
with that as its home, lists both in Settings' Import, and brings Chrome · Personal's
bookmarks and history over. Passwords aren't asked for: the container has no keyring.
"""

import os
import shutil
import sys
import tempfile

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
import drive_first_app as d  # noqa: E402
from drive_extensions import settings, settings_click, settings_click_found, settings_wait  # noqa: E402

TEST_HOME = os.path.join(d.ROOT, "browserdata/testdata/home/Library/Application Support")


def linux_home():
    home = tempfile.mkdtemp(prefix="pb-linux-home-")
    chrome = os.path.join(home, ".config/google-chrome")
    shutil.copytree(os.path.join(TEST_HOME, "Google/Chrome"), chrome)
    shutil.copytree(os.path.join(TEST_HOME, "Firefox"), os.path.join(home, "snap/firefox/common/.mozilla/firefox"))
    shutil.copy(os.path.join(d.ROOT, "browserdata/testdata/linux/Login Data"), os.path.join(chrome, "Default/Login Data"))
    return home


def import_check():
    home = linux_home()
    real_home = os.environ.get("HOME", "")
    os.environ["HOME"] = home
    try:
        app = d.App(tempfile.mkdtemp(prefix="pb-profile-"))
    finally:
        os.environ["HOME"] = real_home
    d.open_settings(app)
    settings_wait(app, "!!document.querySelector('[data-section=\"profile\"]')", 30)
    settings_click(app, '[data-section="profile"]')
    found = settings_wait(app, "!!document.querySelector('[aria-label=\"From Chrome\"]')", 30)
    rows = settings(app, "[...document.querySelectorAll('.ui-import-wizard [aria-label^=\"From \"]')].map(b=>b.getAttribute('aria-label'))")
    d.check("Chrome, in ~/.config, and Firefox, in its snap's folder, are listed", "From Chrome" in rows and "From Firefox" in rows, (found, rows))
    settings_click(app, '[aria-label="From Chrome"]')
    box = "[...document.querySelectorAll('.ui-import-choice')].find(l=>l.textContent.includes(%s))"
    settings_wait(app, "!!(" + box % "'Bookmarks'" + ")")
    choices = settings(app, "[...document.querySelectorAll('.ui-import-choice')].map(l=>l.textContent.trim()+(l.querySelector('input').checked?' [x]':' [ ]'))")
    d.check("Chrome · Personal offers its bookmarks and history", any("Bookmarks" in c for c in choices) and any("History" in c for c in choices), choices)
    # Whatever else is ticked, passwords and extensions among them, is unticked.
    # A choice's text is its name and its count together, "Passwords4 passwords".
    for name in ("Passwords", "Extensions"):
        if any(c.startswith(name) and c.endswith("[x]") for c in choices):
            settings_click_found(app, box % repr(name))
    settings_click_found(app, "[...document.querySelectorAll('.ui-import-wizard button')].find(b=>b.textContent.trim()==='Bring over')")
    brought = "document.querySelector('[aria-label=\"From Chrome · Personal\"]')?.innerText||''"
    settings_wait(app, f"/Bring another profile/.test(document.querySelector('.ui-import-wizard')?.innerText||'')", 60)
    text = settings(app, brought) or settings(app, "document.querySelector('.ui-import-wizard').innerText")
    d.check("its bookmarks and its history came over", "4 bookmarks" in text and "3 pages" in text, text)
    app.cmd("capture", os.path.join(d.OUT, "linux-import.png"))
    app.close()


def main():
    os.makedirs(d.OUT, exist_ok=True)
    try:
        import_check()
    except Exception as e:  # noqa: BLE001
        d.check("the import check ran to its end", False, e)
    for app in list(d.App.running):
        app.close()
    print(f"{d.failures} FAILED" if d.failures else "all passed", flush=True)
    sys.exit(1 if d.failures else 0)


if __name__ == "__main__":
    main()
