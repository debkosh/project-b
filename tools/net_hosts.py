#!/usr/bin/env python3
"""Which hosts the engine's network service reached, and which of them nobody allowed.

The real-app drivers start the app with content's own streaming net log
(--log-net-log, default capture: no cookies or credentials). This reads such a log, even
one cut short by a killed app, and names every host the network service asked for: each
URL request's host, each lookup's host, and each address it connected to that no lookup
or URL explains. A host on no line of ALLOWED below is a finding: the certificate work
once sent every date error to a time service and no check saw it, because checks look at
pages, not at what the engine asks for on its own.

What it can't see: requests Go makes itself (the update check, sync), which don't go
through the network service.

    python3 tools/net_hosts.py LOG...      # prints each host not allowed, with the event; exit 1 if any
"""

import fnmatch
import ipaddress
import json
import glob
import os
import re
import sys

# Each host or pattern the network service may reach, and why. A new host goes here only
# once the orchestrator has heard of it as a finding.
ALLOWED = [
    # The drivers' own servers.
    ("127.0.0.1", "the drivers' test servers"),
    ("::1", "the drivers' test servers"),
    ("localhost", "the drivers' test servers"),
    ("*.localhost", "the drivers' test servers"),
    ("*.test", "names the drivers block or serve themselves"),
    # Real sites the drivers visit on purpose.
    ("example.com", "drive_first_app actions: a real https page"),
    ("www.iana.org", "drive_first_app's second real page, URL_B, which browsing and the shells load"),
    ("*.badssl.com", "drive_first_app certs: certificates that fail in each way"),
    # The Secure DNS providers (core/securedns), by name and by the addresses Chromium
    # reaches them at without a lookup (net/dns/public/doh_provider_entry.cc).
    ("dns.google", "Secure DNS: Google"),
    ("8.8.8.8", "Secure DNS: Google"), ("8.8.4.4", "Secure DNS: Google"),
    ("2001:4860:4860::8888", "Secure DNS: Google"), ("2001:4860:4860::8844", "Secure DNS: Google"),
    ("chrome.cloudflare-dns.com", "Secure DNS: Cloudflare"),
    ("1.1.1.1", "Secure DNS: Cloudflare"), ("1.0.0.1", "Secure DNS: Cloudflare"),
    ("2606:4700:4700::1111", "Secure DNS: Cloudflare"), ("2606:4700:4700::1001", "Secure DNS: Cloudflare"),
    ("dns.quad9.net", "Secure DNS: Quad9"),
    ("9.9.9.9", "Secure DNS: Quad9"), ("149.112.112.112", "Secure DNS: Quad9"),
    ("2620:fe::fe", "Secure DNS: Quad9"), ("2620:fe::9", "Secure DNS: Quad9"),
    # Our own.
    ("projectb.debkosh.com", "our update manifest and downloads"),
    ("synckosh.debkosh.com", "sync"),
    ("memd.debkosh.com", "sync, at the address saved before 2026-12-16"),
]

# Requests allowed by their address, up to its "?", and not by their host: any other to that
# host is a finding. The time request that this check was written for went to clients2.google.com too.
ALLOWED_REQUESTS = {
    "https://clients2.google.com/service/update2/crx": "asks the Chrome Web Store about newer versions of the extensions installed from it (docs/extensions.md, Updates)",
}

# What one part may reach besides, by the part's name in the log's file name
# (drive_first_app writes NNN-<part>.json): sites it loads on purpose.
PART_ALLOWED = {
    "document_checks": [("web.lookup-way.example", "a made-up name the part's web tab looks up, to show the counting works")],
    "secure_dns_checks": [("google.com", "the part loads it and checks the test's DoH server was asked")],
    "push_checks": [("android.clients.google.com", "registers this copy with Google's push service, and makes and ends a site's subscription"),
                    ("mtalk.google.com", "the connection the pushes of subscribed sites come on")],
    # Dark Reader opens its own page once it is installed.
    "document_beside_checks": [(host, "Dark Reader's help page, which it opens as it is installed") for host in
                               ("darkreader.org", "events.darkreader.app", "geo.darkreader.app", "buy.paddle.com", "cdn.paddle.com")],
    "web_store_checks": [("lh3.googleusercontent.com", "the item's icon, which the browser fetches for the install prompt")],
}
# drive_extensions' test ad (its AD_URL), which a part's test page asks for to see the blocker
# stop it: allowed in each of its parts, so a part that starts using the ad still passes.
for _part in ("extension", "import", "workspace", "internal", "flag_off", "fonts_ninja", "web_store"):
    PART_ALLOWED.setdefault(_part + "_checks", []).append(("ad.doubleclick.net", "drive_extensions' test ad, which the blocker has to stop"))

# Parts that load real pages on purpose, with whatever those pull in: real sites of every kind
# (tools/server_kinds.py), drive_extensions' test ad that the blocker has to stop, and the
# Web Store with an item's install. There, what a page asked for passes, and what the browser started itself is still
# checked. A page's request names the page's origin as its initiator, or is a navigation, a
# main or sub frame; the browser's own have no origin and are "other", as the time request
# to clients2.google.com was. The network isolation key can't tell them apart: the browser's
# own carry their destination's site as their key.
PAGE_LOADS = {"web_server_kinds_checks", "extension_checks", "web_store_checks"}


def by_page(params):
    return params.get("initiator", "not an origin") != "not an origin" or params.get("request_type") in ("main frame", "subframe")


# The extensions drive_extensions installs (its TEST_ID, UBOL_ID and FN_ID): their own fetches
# name their chrome-extension:// origin as the initiator and are theirs, like a page's, in
# every part. Fonts Ninja began fetching push.fonts.ninja from its service worker in gate-br.
# Any other extension's fetch, one the app ships among them, is checked like the browser's own.
INSTALLED_EXTENSIONS = {
    "oepjjojhhaclfhmopocgmdfbeiffpheh": "Project B test extension",
    "ddkjiahejlhfcafbddmgiahcphecmpfh": "uBlock Origin Lite",
    "eljapbgkmlngdpckoiiibecpemleclhh": "Fonts Ninja",
}


def by_extension(params):
    initiator = params.get("initiator", "")
    return initiator.startswith("chrome-extension://") and initiator[len("chrome-extension://"):].strip("/") in INSTALLED_EXTENSIONS

# AIA fetches are allowed by what they are, not by host: a URL request for the CA Issuers
# address named inside a certificate the log already holds. When a site sends an
# incomplete chain, the engine fetches the missing issuer from that address, as Chrome and
# Safari do; turning it off would break the many real sites that send such chains, and
# Firefox avoids the fetch only by shipping its own list of intermediates, a bigger piece
# not taken on now. The party that learns is the CA that issued the site's certificate,
# a far smaller leak than a time service hearing of every date error (the orchestrator,
# 2026-12-07).

# The DER of the CA Issuers access method's OID, 1.3.6.1.5.5.7.48.2, then the URI it names.
CA_ISSUERS = re.compile(rb"\x06\x08\x2b\x06\x01\x05\x05\x07\x30\x02\x86([\x00-\x7f])")


def load(path):
    """A net log as JSON. A killed app leaves the log unclosed after its events list, or the
    list itself, possibly mid-event: that is cut back to the last whole event."""
    text = open(path, errors="replace").read().rstrip()
    for attempt in (text, text + "}", text.rstrip(",") + "]}", text[:text.rfind("},") + 1] + "]}"):
        try:
            return json.loads(attempt)
        except ValueError:
            continue
    raise ValueError(f"{path}: not a net log")


def host_of(value):
    """The host in a URL or an address with a port, without brackets or the port."""
    if not isinstance(value, str) or not value:
        return None
    rest = re.sub(r"^[a-z][a-z0-9+.-]*://", "", value).split("/")[0].split("?")[0].rsplit("@", 1)[-1]
    if rest.startswith("["):
        return rest[1:rest.find("]")]
    if rest.count(":") == 1:
        rest = rest.split(":")[0]
    return rest.lower() or None


def is_ip(host):
    try:
        ipaddress.ip_address(host)
        return True
    except ValueError:
        return False


def allowed(host, part=""):
    return any(host == pattern or fnmatch.fnmatch(host, pattern) for pattern, _ in ALLOWED + PART_ALLOWED.get(part, []))


def part_of(path):
    """The part a log belongs to, from its file name, NNN-<part>.json."""
    m = re.fullmatch(r"\d+-(.+)\.json", os.path.basename(path))
    return m.group(1) if m else ""


def issuer_urls(pem):
    """The CA Issuers URLs a PEM certificate names, found in its DER."""
    import base64
    body = "".join(line for line in pem.splitlines() if line and not line.startswith("-----"))
    try:
        der = base64.b64decode(body)
    except ValueError:
        return []
    urls = []
    for m in CA_ISSUERS.finditer(der):
        n = m.group(1)[0]
        urls.append(der[m.end():m.end() + n].decode("ascii", "replace"))
    return urls


def findings(path):
    """Each host in the log nobody allowed, with the first event that named it."""
    log = load(path)
    part = part_of(path)
    names = {v: k for k, v in log["constants"]["logEventTypes"].items()}
    events = log["events"]
    aia = set()  # CA Issuers URLs of certificates seen so far.
    fetched = set()  # Hosts of the AIA fetches and ALLOWED_REQUESTS made: their lookups are the request's own.
    paged = set()  # Hosts an extension asked for, or a page in a part that loads real sites.
    named = {}  # host -> first (event, value) a URL request or lookup named it in.
    resolved = {}  # address -> hosts a lookup gave it for.
    connects = {}  # address -> first (event, value) that connected to it.
    for e in events:
        kind = names.get(e["type"], str(e["type"]))
        p = e.get("params") or {}
        for pem in p.get("certificates") or []:
            aia.update(issuer_urls(pem))
        if kind == "URL_REQUEST_START_JOB" and "url" in p:
            url = p["url"]
            host = host_of(url)
            if host and (url in aia or url.split("?")[0] in ALLOWED_REQUESTS):
                fetched.add(host)
            elif host and (by_extension(p) or part in PAGE_LOADS and by_page(p)):
                paged.add(host)
            elif host and named.get(host, ("HOST_RESOLVER",))[0].startswith("HOST_RESOLVER"):
                # In place of a lookup, which an allowed request to the host may excuse below.
                named[host] = (kind, url)
        elif kind in ("HOST_RESOLVER_MANAGER_REQUEST", "HOST_RESOLVER_MANAGER_JOB") and "host" in p:
            host = host_of(p["host"] if isinstance(p["host"], str) else p["host"].get("host", ""))
            if host:
                named.setdefault(host, (kind, p["host"]))
        if kind in ("TCP_CONNECT_ATTEMPT", "UDP_CONNECT", "SOCKET_CONNECT") and "address" in p:
            connects.setdefault(host_of(p["address"]), (kind, p["address"]))
        # What lookups answered, so a connect to an address is put down to its host.
        for key in ("address_list",):
            for a in p.get(key) or []:
                resolved.setdefault(host_of(a), set())
        # A lookup's answer: the resolver's own, {"ip_endpoints": [...]}, or a DNS task's, a
        # list of records, each with its endpoints.
        res = p.get("results")
        if isinstance(res, dict):
            for ep in res.get("ip_endpoints") or []:
                resolved.setdefault(ep.get("endpoint_address"), set())
        elif isinstance(res, list):
            for record in res:
                for ep in (record.get("endpoints") or []) if isinstance(record, dict) else []:
                    resolved.setdefault(ep.get("address"), set())
    # Lookups' answers come in their own events with the host on the request: any address a
    # lookup gave is explained by a host already named above, allowed or not.
    out = {}
    for host, (kind, value) in named.items():
        if host in paged and kind.startswith("HOST_RESOLVER"):
            continue
        if not allowed(host, part) and not (kind.startswith("HOST_RESOLVER") and host in fetched):
            out[host] = f"{kind} {value}"
    for address, (kind, value) in connects.items():
        if not address or address in resolved or address in named or allowed(address, part):
            continue
        out[address] = f"{kind} {value}, an address no lookup or URL named"
    return out


def main(paths):
    """Each path is a net log, or a folder of them (its *.json)."""
    bad = 0
    files = []
    for path in paths:
        files += sorted(glob.glob(os.path.join(path, "*.json"))) if os.path.isdir(path) else [path]
    for path in files:
        for host, event in sorted(findings(path).items()):
            print(f"{path}: {host}: {event}")
            bad += 1
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
