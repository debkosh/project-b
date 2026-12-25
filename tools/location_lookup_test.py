#!/usr/bin/env python3
"""tools/location_lookup.py on small sources made here: it passes what we have and names each way
Chromium's location lookup could get a network."""

import os
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import location_lookup as lookup  # noqa: E402

LEFT = "| `ContentBrowserClient` | `GetSystemSharedURLLoaderFactory` | left: returns ownership | `x.h:1` |\n"
CLIENT = "ContentBrowserClient::GetSystemSharedURLLoaderFactory() {\n  return nullptr;\n}\n"
DEVICE = """auto factory =
        GetContentClient()->browser()->GetSystemSharedURLLoaderFactory();
    if (!factory)
      return;
  params->url_loader_factory =
      base::MakeRefCounted<DeviceServiceURLLoaderFactory>();
"""
FILES = {"network_location_request.cc": "NetworkLocationRequest::X", "geolocation_impl.cc": "nothing"}
failed = 0


def check(what, found, want):
    global failed
    ok = (len(found) == 1 and want in found[0]) if want else not found
    failed += not ok
    print(("ok    " if ok else "FAIL  ") + what + ("" if ok else "  %s" % found))


def engine(text):
    folder = tempfile.mkdtemp()
    with open(os.path.join(folder, "client.cc"), "w") as f:
        f.write(text)
    return folder


check("an engine that gives no loader passes", lookup.ours(engine("int x;"), LEFT), "")
check("an engine that overrides the method is named", lookup.ours(engine("GetSystemSharedURLLoaderFactory() override"), LEFT), "client.cc")
check("hooks that carry the method are named", lookup.ours(engine(""), LEFT.replace("left: returns ownership", "carried")), "carry")
check("a method gone from the hooks' table is named", lookup.ours(engine(""), ""), "no row")
check("Chromium as we have it passes", lookup.chromium(CLIENT, DEVICE, FILES), "")
check("content's client with a loader of its own is named", lookup.chromium(CLIENT.replace("nullptr", "Shared()"), DEVICE, FILES), "returns none")
check("a request no longer dropped is named", lookup.chromium(CLIENT, DEVICE.replace("if (!factory)\n      return;", ""), FILES), "no longer drops")
check("a loader from somewhere else is named", lookup.chromium(CLIENT, DEVICE.replace("base::MakeRefCounted<DeviceServiceURLLoaderFactory>()", "Other()"), FILES), "somewhere else")
check("the lookup used from a new file is named", lookup.chromium(CLIENT, DEVICE, {**FILES, "new.cc": "NetworkLocationProvider p;"}), "new.cc")
check("a comment that names it isn't a use", lookup.chromium(CLIENT, DEVICE, {**FILES, "handle.h": "// NetworkLocationProvider's"}), "")
FEATURES = 'BASE_FEATURE(kLocationProviderManager, x);\n{Mode::kPlatformOnly,\n "PlatformOnly"}, "LocationProviderManagerMode"'
check("the Mac set to the system alone passes", lookup.mode(lookup.MODE, FEATURES), "")
check("the Mac left to Chromium's own choice is named", lookup.mode("", FEATURES), "no longer sets")
check("a mode Chromium has renamed is named", lookup.mode(lookup.MODE, FEATURES.replace('"PlatformOnly"', '"System"')), "no longer knows")
OFF = 'AppendToList(command_line, switches::kDisableFeatures, "ApproximateGeolocationPermission");'
HAS = "BASE_FEATURE(kApproximateGeolocationPermission,"
check("a level for each site turned off passes", lookup.levels(OFF, HAS), "")
check("one left on is named", lookup.levels("", HAS), "no longer turns")
check("one turned on instead is named", lookup.levels(OFF.replace("kDisable", "kEnable"), HAS), "no longer turns")
check("a feature Chromium has renamed is named", lookup.levels(OFF, "BASE_FEATURE(kOther,"), "no longer has")
sys.exit(1 if failed else 0)
