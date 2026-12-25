#!/usr/bin/env python3
"""Chromium's own location lookup must never reach the network from our app (docs/location.md).

It sends the Wi-Fi networks around the computer to googleapis.com. It asks for them through the
one loader content's device service hands it, which is whatever the content client's
GetSystemSharedURLLoaderFactory returns: none, as nothing of ours overrides it, so a request is
dropped before it starts. And on the Mac, where sites may ask, Chromium is set to take a position
from the system alone. On Android a site gets the position as Android gives it to the app, with
Chromium's own level for each site off: on, a grant ends the app (docs/location.md). This fails when either is gone, when our engine names that method, when the hooks carry it,
or, with Chromium's source here, when the device service no longer drops a request without a
loader or the lookup is used from somewhere else.

    python3 tools/location_lookup.py [--source]    # --source: fail if Chromium's source isn't here
"""

import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.realpath(__file__)))
METHOD = "GetSystemSharedURLLoaderFactory"
# The mode in which Chromium takes a position from the system alone and never makes the lookup.
MODE = "LocationProviderManager:LocationProviderManagerMode/PlatformOnly"
# Chromium's level for each site, off on Android: as its feature list names it.
LEVELS = "ApproximateGeolocationPermission"
# Chromium's files that may name the lookup's request, tests aside. The public_ip ones place the
# computer by its address alone, through the same request and the same loader.
LOOKUP = {"public_ip_address_geolocator.cc", "public_ip_address_geolocator.h", "public_ip_address_location_notifier.cc",
          "public_ip_address_location_notifier.h", "public_ip_address_geolocation_provider.cc", "public_ip_address_geolocation_provider.h",
          "network_location_request.cc", "network_location_request.h", "network_location_provider.cc",
          "network_location_provider.h", "location_provider_manager.cc", "location_provider_manager.h"}


def read(path):
    with open(path, encoding="utf-8", errors="replace") as f:
        return f.read()


def ours(engine, hooks):
    """What in our engine or the hooks could give the lookup a network."""
    found = []
    for folder, _, names in os.walk(engine):
        for name in names:
            if name.endswith((".cc", ".h", ".mm")) and METHOD in read(os.path.join(folder, name)):
                found.append("%s names %s" % (os.path.relpath(os.path.join(folder, name), engine), METHOD))
    row = re.search(r"^\| `ContentBrowserClient` \| `%s` \| (.*?) \|" % METHOD, hooks, re.M)
    if not row:
        found.append("docs/content-hooks.md has no row for %s: renamed or gone, so read docs/location.md again" % METHOD)
    elif not row.group(1).startswith("left"):
        found.append("the hooks carry %s: %s" % (METHOD, row.group(1)))
    return found


def mode(delegate, features):
    """Whether the Mac, where sites may ask for location, is set to the system alone. features is
    Chromium's device_features.cc, None where its source isn't here."""
    found = []
    if MODE not in delegate:
        found.append("engine/common/main_delegate.cc no longer sets %s, so with Wi-Fi off the Mac falls back on the lookup" % MODE)
    if features is not None and not ("BASE_FEATURE(kLocationProviderManager," in features and '"LocationProviderManagerMode"' in features
                                     and re.search(r'kPlatformOnly,\s*"PlatformOnly"', features)):
        found.append("Chromium no longer knows the mode %s" % MODE)
    return found


def levels(delegate, features):
    """Whether Chromium's level for each site is off. features is content settings' features.cc,
    None where Chromium's source isn't here."""
    found = []
    if not re.search(r'kDisableFeatures,\s*"%s"' % LEVELS, delegate):
        found.append("engine/common/main_delegate.cc no longer turns %s off, so on Android a site that is allowed ends the app" % LEVELS)
    if features is not None and "BASE_FEATURE(k%s," % LEVELS not in features:
        found.append("Chromium no longer has the feature %s: read docs/location.md again" % LEVELS)
    return found


def chromium(client, device, folder):
    """What in Chromium's source has changed about how the lookup gets its network."""
    found = []
    if not re.search(METHOD + r"\(\) \{\s*return nullptr;", client):
        found.append("content's own %s no longer returns none" % METHOD)
    if not re.search(METHOD + r"\(\);\s*if \(!factory\)\s*\{?\s*return;", device):
        found.append("the device service no longer drops a request when there is no loader")
    if not re.search(r"params->url_loader_factory =\s*base::MakeRefCounted<DeviceServiceURLLoaderFactory>", device):
        found.append("the device service gets its loader from somewhere else")
    for name, text in folder.items():
        text = re.sub(r"//.*", "", text)
        if name not in LOOKUP and "unittest" not in name and re.search(r"NetworkLocation(Request|Provider)\b", text):
            found.append("%s uses the lookup too" % name)
    return found


def main():
    found = ours(os.path.join(ROOT, "engine"), read(os.path.join(ROOT, "docs/content-hooks.md")))
    src = os.path.join(ROOT, "chromium/src")
    features = os.path.join(src, "services/device/public/cpp/device_features.cc")
    found += mode(read(os.path.join(ROOT, "engine/common/main_delegate.cc")), read(features) if os.path.exists(features) else None)
    settings = os.path.join(src, "components/content_settings/core/common/features.cc")
    found += levels(read(os.path.join(ROOT, "engine/common/main_delegate.cc")), read(settings) if os.path.exists(settings) else None)
    lookup = os.path.join(src, "services/device/geolocation")
    if os.path.isdir(lookup):
        found += chromium(read(os.path.join(src, "content/public/browser/content_browser_client.cc")),
                          read(os.path.join(src, "content/browser/device/device_service.cc")),
                          {n: read(os.path.join(lookup, n)) for n in os.listdir(lookup) if n.endswith((".cc", ".h", ".mm"))})
        seen = "our engine and Chromium's source"
    elif "--source" in sys.argv[1:]:
        found.append("Chromium's source isn't at chromium/src")
    else:
        seen = "our engine; Chromium's source isn't here"
    for line in found:
        print("FAIL  a page's location: " + line)
    if not found:
        print("ok    Chromium's location lookup has no network in our app (read: %s)" % seen)
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main())
