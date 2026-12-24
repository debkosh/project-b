#!/usr/bin/env python3
"""manifest.py <folder> stable=<version> dev=<version> [<version>:<platform>=<zip> ...]
Writes <folder>/releases.json in the shape of the published one, naming the given zips, which
it links into the folder. Platform is darwin/arm64 or android/arm64."""
import hashlib, json, os, sys, time
folder, args = sys.argv[1], sys.argv[2:]
os.makedirs(folder, exist_ok=True)
channels, releases = {}, {}
for a in args:
    left, right = a.split("=", 1)
    if ":" not in left:
        channels[left] = right; continue
    version, platform = left.split(":", 1)
    name = os.path.basename(right); dest = os.path.join(folder, name)
    if not os.path.exists(dest):
        os.link(right, dest)
    data = open(dest, "rb").read()
    releases.setdefault(version, {"assets": {}})["assets"][platform] = {"url": name, "sha256": hashlib.sha256(data).hexdigest(), "size": len(data)}
missing = [v for v in channels.values() if v not in releases]
tmp = os.path.join(folder, ".releases.json")
json.dump({"spec": 1, "project": "project-b", "published": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "channels": channels, "releases": releases}, open(tmp, "w"), indent=1)
os.replace(tmp, os.path.join(folder, "releases.json"))
print("channels", channels, "| no file for:", missing or "none")
