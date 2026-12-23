#!/usr/bin/env python3
"""Makes testdata/arc: a home folder with an Arc of two profiles, all made up, in the format
several importers agree on for StorableSidebar.json. No real Arc's file was read for it."""
import json, os

root = os.path.join(os.path.dirname(os.path.abspath(__file__)), "arc/Library/Application Support/Arc")
items = []

def item(id, data, children=(), title=None):
    items.extend([id, {"id": id, "title": title, "childrenIds": list(children), "createdAt": 780000000, "isUnread": False, "data": data}])
    return id

def tab(id, url, saved, title=None):
    return item(id, {"tab": {"savedURL": url, "savedTitle": saved, "timeLastActiveAt": 780000000}}, title=title)

def folder(id, title, *children):
    return item(id, {"list": {}}, children, title)

def split(id, *children):
    return item(id, {"splitView": {"layoutOrientation": "horizontal"}}, children)

def box(id, *children):
    return item(id, {"itemContainer": {"containerType": {}}}, children)

def color(r, g, b):
    return {"red": r, "green": g, "blue": b, "alpha": 1, "colorSpace": "extendedSRGB"}

def theme(style):
    return {"background": {"single": {"_0": {"style": {"color": {"_0": style}}}}}}

DEFAULT = {"default": True}
OTHER = {"custom": {"_0": {"directoryBasename": "Profile 1", "machineID": "made-up"}}}

def space(id, title, pinned, open_, profile, custom):
    # The two containers come in either order.
    ids = ["unpinned", open_, "pinned", pinned] if title == "Work" else ["pinned", pinned, "unpinned", open_]
    return [id, {"id": id, "title": title, "containerIDs": ids, "profile": profile, "customInfo": custom}]

box("top-default", tab("f1", "https://mail.example.com/", "Mail"), tab("f2", "https://calendar.example.com/", "Calendar"))
box("top-other", tab("f3", "https://chat.example.net/", "Chat"))
box("home-pinned",
    tab("p1", "https://news.example.org/", "The Example News - Front page", "News"),
    folder("d1", "Trips",
           tab("p2", "https://maps.example.com/", "Maps"),
           folder("d2", "Lisbon", tab("p3", "https://hotel.example.com/lisbon", "Hotel"))),
    folder("d3", "Empty"),
    item("e1", {"easel": {"title": "Moodboard"}}))
box("home-open",
    split("s1", tab("o1", "https://example.com/left", "Left"), tab("o2", "https://example.com/right", "Right")),
    tab("o3", "arc://settings", "Settings"),
    tab("o4", "https://example.com/recipe", "Recipe"))
box("work-pinned", tab("p4", "https://tracker.example.com/", "Tracker"))
box("work-open")
box("other-pinned", tab("p5", "https://studio.example.net/", "Studio"))
box("other-open", tab("o5", "https://example.net/draft", "Draft"))
little = box("little", tab("l1", "https://example.com/little", "Little"))

spaces = (
    space("S1", "Home", "home-pinned", "home-open", DEFAULT,
          {"iconType": {"emoji_v2": "🏡", "emoji": 127969},
           "windowTheme": theme({"blendedSingleColor": {"_0": {"color": color(0.2, 0.6, 1.02)}}})})
    + space("S2", "Work", "work-pinned", "work-open", DEFAULT,
            {"iconType": {"icon": "briefcase"},
             "windowTheme": theme({"blendedGradient": {"_0": {"baseColors": [color(1, 0.4, 0), color(0, 0, 0)]}}})})
    + space("S3", None, "other-pinned", "other-open", OTHER, {}))

sidebar = {"version": 1, "sidebar": {"containers": [
    {"littleBrowser": {"_0": "L1"}}, {"items": ["l1"], "spaces": [], "topAppsContainerIDs": []},
    {"global": {}}, {"items": items, "spaces": spaces, "topAppsContainerIDs": [DEFAULT, "top-default", OTHER, "top-other"]}]}}

def write(path, value):
    path = os.path.join(root, path)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as f:
        json.dump(value, f, indent=1, ensure_ascii=False)
        f.write("\n")

write("StorableSidebar.json", sidebar)
write("User Data/Local State", {"profile": {"info_cache": {"Default": {"name": "Personal"}, "Profile 1": {"name": "Studio"}}}})
for d in ("Default", "Profile 1"):
    write("User Data/" + d + "/Bookmarks", {"roots": {}, "version": 1})
