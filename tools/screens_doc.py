#!/usr/bin/env python3
"""Writes docs/screens.md from shell/e2e/screens.json: every screen the app has, by kind, each
with when a person sees it and how to bring it up. `--check` fails when the doc is behind the
catalogue, for tools/test.sh mock."""
import json
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CATALOGUE = os.path.join(ROOT, "shell/e2e/screens.json")
DOC = os.path.join(ROOT, "docs/screens.md")
KINDS = ["page", "bar", "menu", "sheet", "popup", "card", "dialog", "notice"]


def target_words(t):
    """A target, or a list of any of them, as words: the button **Menu**."""
    if isinstance(t, list):
        return " or ".join(target_words(x) for x in t)
    return "the %s **%s**" % (t["role"], t.get("name", "")) if t.get("name") else "the %s" % t["role"]


def step_words(s):
    """One step as a short line of words."""
    if "phone" in s:
        return "on a phone"
    if "desktop" in s:
        return "on a desktop"
    if "send" in s:
        return "the shell sends `%s`" % json.dumps(s["send"], ensure_ascii=False)
    if "fire" in s:
        # An empty argument, as focusTab's, prints nothing, not a trailing space.
        fired = " ".join(str(v) for v in s["fire"] if v != "")
        return "fire `%s`" % fired if len(fired) < 80 else "fire `%s …`" % s["fire"][0]
    for verb in ("click", "hold"):
        if verb in s:
            return "%s %s" % (verb, target_words(s[verb]))
    if "extension" in s:
        return "the test extension is installed"
    if "key" in s:
        return "press %s" % s["key"]
    if "type" in s:
        return "type `%s`" % s["type"]
    if "wait" in s:
        w = s["wait"]
        if isinstance(w, (dict, list)):
            return "wait for %s" % target_words(w)
        return "wait %s" % ("for the page to load" if w == "loaded" else "%s ms" % w)
    return json.dumps(s)


def doc(entries):
    lines = [
        "# Screens",
        "",
        "Every screen, sheet, popup, notice and page the app has ever had designed, and how to bring each",
        "up. Written by `tools/screens_doc.py` from `shell/e2e/screens.json`, which ux keeps. Which shells",
        "show each one isn't kept here: `node shell/e2e/screens.cjs` brings every entry up in every shell,",
        "light and dark, and writes `build/screens/index.html` and each shell's own list,",
        "`build/screens/<shell>.json`.",
        "",
        "**%d screens, %d not yet brought up by the runner.**" % (len(entries), sum(1 for e in entries if not e["steps"])),
        "",
    ]
    for kind in KINDS + sorted({e["kind"] for e in entries} - set(KINDS)):
        of = [e for e in entries if e["kind"] == kind]
        if not of:
            continue
        lines += ["## %ss" % kind.capitalize(), ""]
        for e in of:
            doc_link = " ([doc](%s))" % os.path.relpath(os.path.join(ROOT, e["doc"]), os.path.dirname(DOC)) if e.get("doc") else ""
            lines.append("- **%s** `%s`%s: %s" % (e["name"], e["id"], doc_link, e["when"]))
            if e["steps"]:
                start = e.get("start", {})
                pre = []
                if start.get("args"):
                    pre.append("start with `%s`" % " ".join(start["args"]))
                if start.get("files"):
                    pre.append("with %s in the profile" % ", ".join("`%s`" % f for f in start["files"]))
                lines.append("  " + "; ".join(pre + [step_words(s) for s in e["steps"]]) + ".")
            else:
                lines.append("  Not brought up yet: %s" % e.get("todo", "no steps"))
        lines.append("")
    return "\n".join(lines)


def main():
    with open(CATALOGUE) as f:
        text = doc(json.load(f))
    if "--check" in sys.argv:
        with open(DOC) as f:
            if f.read() != text:
                print("docs/screens.md is behind shell/e2e/screens.json: run python3 tools/screens_doc.py")
                return 1
        return 0
    with open(DOC, "w") as f:
        f.write(text)
    return 0


if __name__ == "__main__":
    sys.exit(main())
