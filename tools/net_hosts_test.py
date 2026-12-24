#!/usr/bin/env python3
"""tools/net_hosts.py on small net logs made here: what it lets through and what it names."""

import base64
import json
import os
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import net_hosts  # noqa: E402

TYPES = ["URL_REQUEST_START_JOB", "HOST_RESOLVER_MANAGER_REQUEST", "HOST_RESOLVER_SYSTEM_TASK",
         "TCP_CONNECT_ATTEMPT", "UDP_CONNECT", "SSL_CERTIFICATES_RECEIVED", "HOST_RESOLVER_DNS_TASK"]


def cert(issuer_url):
    """A PEM whose DER names issuer_url as its CA Issuers: only the bytes the reader looks at."""
    url = issuer_url.encode()
    der = b"\x30\x00" + b"\x06\x08\x2b\x06\x01\x05\x05\x07\x30\x02\x86" + bytes([len(url)]) + url
    return "-----BEGIN CERTIFICATE-----\n" + base64.b64encode(der).decode() + "\n-----END CERTIFICATE-----\n"


def log(events, cut=False, part=""):
    d = {"constants": {"logEventTypes": {t: i for i, t in enumerate(TYPES)}},
         "events": [{"type": TYPES.index(t), "params": p} for t, p in events]}
    text = json.dumps(d)
    if cut:  # As a killed app leaves it: the list unclosed, half an event at the end.
        text = text[:-2] + ',{"type": 0, "par'
    if part:  # As drive_first_app names it: NNN-<part>.json.
        name = os.path.join(tempfile.mkdtemp(), "007-%s.json" % part)
        with open(name, "w") as f:
            f.write(text)
        return name
    f = tempfile.NamedTemporaryFile("w", suffix=".json", delete=False)
    f.write(text)
    f.close()
    return f.name


failures = 0


def check(name, ok, detail=""):
    global failures
    print(("ok   " if ok else "FAIL ") + name + ("" if ok else f" -> {detail}"))
    failures += not ok


found = net_hosts.findings(log([
    ("URL_REQUEST_START_JOB", {"url": "http://127.0.0.1:5000/page"}),
    ("HOST_RESOLVER_MANAGER_REQUEST", {"host": "https://expired.badssl.com:443"}),
    ("HOST_RESOLVER_SYSTEM_TASK", {"address_list": ["104.154.89.105:0"]}),
    ("TCP_CONNECT_ATTEMPT", {"address": "104.154.89.105:443"}),
    ("UDP_CONNECT", {"address": "[2001:4860:4860::8888]:443"}),
]))
check("the test servers, a badssl host, its address and Secure DNS by address are all allowed", found == {}, found)

found = net_hosts.findings(log([("URL_REQUEST_START_JOB", {"url": "http://clients2.google.com/time/1/current?x=1"})]))
check("a request to a host on no line is named, with its URL", list(found) == ["clients2.google.com"]
      and "time/1/current" in found["clients2.google.com"], found)

update = [("HOST_RESOLVER_MANAGER_REQUEST", {"host": "https://clients2.google.com:443"}),
          ("URL_REQUEST_START_JOB", {"url": "https://clients2.google.com/service/update2/crx?response=updatecheck&x=id%3Da%26v%3D1.0%26uc",
                                     "initiator": "not an origin", "request_type": "other"})]
found = net_hosts.findings(log(update))
check("the store's update request is allowed, its lookup too", found == {}, found)
for url in ("http://clients2.google.com/time/1/current", "https://clients2.google.com/service/update2/crx/a", "http://clients2.google.com/service/update2/crx?x=1"):
    found = net_hosts.findings(log(update + [("URL_REQUEST_START_JOB", {"url": url})]))
    check(f"but not {url} after it", url in found.get("clients2.google.com", ""), found)
found = net_hosts.findings(log(update[:1]))
check("nor the host's lookup with no update request", list(found) == ["clients2.google.com"], found)

found = net_hosts.findings(log([("HOST_RESOLVER_MANAGER_REQUEST", {"host": "https://tracker.example.net:443"})]))
check("a lookup alone names its host", list(found) == ["tracker.example.net"], found)

aia = "http://crt.example-ca.net/issuer.crt"
found = net_hosts.findings(log([
    ("SSL_CERTIFICATES_RECEIVED", {"certificates": [cert(aia)]}),
    ("HOST_RESOLVER_MANAGER_REQUEST", {"host": "http://crt.example-ca.net:80"}),
    ("HOST_RESOLVER_SYSTEM_TASK", {"address_list": ["198.51.100.7:0"]}),
    ("TCP_CONNECT_ATTEMPT", {"address": "198.51.100.7:80"}),
    ("URL_REQUEST_START_JOB", {"url": aia}),
]))
check("an AIA fetch of the CA Issuers URL in a certificate in hand is allowed, its lookup and connect too", found == {}, found)

found = net_hosts.findings(log([
    ("SSL_CERTIFICATES_RECEIVED", {"certificates": [cert(aia)]}),
    ("URL_REQUEST_START_JOB", {"url": "http://crt.example-ca.net/other.crt"}),
]))
check("another URL on an AIA host is not an AIA fetch", list(found) == ["crt.example-ca.net"], found)

found = net_hosts.findings(log([
    ("URL_REQUEST_START_JOB", {"url": aia}),
    ("SSL_CERTIFICATES_RECEIVED", {"certificates": [cert(aia)]}),
]))
check("a fetch made before any certificate named its URL is named", list(found) == ["crt.example-ca.net"], found)

found = net_hosts.findings(log([("TCP_CONNECT_ATTEMPT", {"address": "203.0.113.9:443"})]))
check("a connect to an address no lookup or URL named is named", list(found) == ["203.0.113.9"], found)

found = net_hosts.findings(log([("URL_REQUEST_START_JOB", {"url": "https://tracker.example.net/a"})], cut=True))
check("a log cut short by a killed app is still read", list(found) == ["tracker.example.net"], found)
whole = log([("URL_REQUEST_START_JOB", {"url": "https://tracker.example.net/a"})])
with open(whole) as f:
    text = f.read()
with open(whole, "w") as f:  # The kill came between the end of the list and the log's own.
    f.write(text[:-1])
found = net_hosts.findings(whole)
check("and one cut after its list of events", list(found) == ["tracker.example.net"], found)

found = net_hosts.findings(log([
    ("HOST_RESOLVER_MANAGER_REQUEST", {"host": "https://pb-secure.test:443"}),
    ("HOST_RESOLVER_DNS_TASK", {"results": [{"domain_name": "pb-secure.test", "endpoints": [{"address": "198.51.100.7", "port": 0}], "type": "data"}]}),
    ("TCP_CONNECT_ATTEMPT", {"address": "198.51.100.7:443"}),
]))
check("a DNS task's answer, a list of records, explains a connect to its address", found == {}, found)

lookup = [("HOST_RESOLVER_MANAGER_REQUEST", {"host": "https://google.com:443"})]
found = net_hosts.findings(log(lookup, part="secure_dns_checks"))
check("a host allowed for one part is allowed in that part's log", found == {}, found)
found = net_hosts.findings(log(lookup, part="browsing_checks"))
check("and named in any other part's", list(found) == ["google.com"], found)

push = ["android.clients.google.com", "mtalk.google.com"]
asked = [("URL_REQUEST_START_JOB", {"url": "https://android.clients.google.com/checkin"}),
         ("HOST_RESOLVER_MANAGER_REQUEST", {"host": "mtalk.google.com:5228"})]
found = net_hosts.findings(log(asked, part="push_checks"))
check("the push part may reach Google's two push hosts", found == {}, found)
for part in ("browsing_checks", "web_app_checks", "extension_checks", ""):
    found = net_hosts.findings(log(asked, part=part))
    check(f"and {part or 'a log of no part'} may reach neither", sorted(found) == push, found)
found = net_hosts.findings(log([("URL_REQUEST_START_JOB", {"url": "https://clients2.google.com/a"})], part="push_checks"))
check("nor may the push part reach another of Google's", list(found) == ["clients2.google.com"], found)

page = [("URL_REQUEST_START_JOB", {"url": "https://real.example.org/", "initiator": "not an origin", "request_type": "main frame"}),
        ("URL_REQUEST_START_JOB", {"url": "https://widget.example.com/frame", "initiator": "not an origin", "request_type": "subframe"}),
        ("URL_REQUEST_START_JOB", {"url": "https://cdn.example.net/lib.js", "initiator": "https://real.example.org", "request_type": "other"}),
        ("HOST_RESOLVER_MANAGER_REQUEST", {"host": "https://cdn.example.net:443"})]
found = net_hosts.findings(log(page, part="web_server_kinds_checks"))
check("in the real sites' part, a navigation, a frame and what its page loads pass, their lookups too", found == {}, found)
own = [("URL_REQUEST_START_JOB", {"url": "http://clients2.google.com/time/1/current", "initiator": "not an origin",
                                  "request_type": "other", "network_isolation_key": "http://google.com http://google.com"})]
found = net_hosts.findings(log(page + own, part="web_server_kinds_checks"))
check("but a request the browser started itself is named there, whatever its isolation key", list(found) == ["clients2.google.com"], found)
ad = [("URL_REQUEST_START_JOB", {"url": "https://ad.doubleclick.net/ddm/ad/pb", "initiator": "http://127.0.0.1:5000", "request_type": "other"})]
found = net_hosts.findings(log(ad, part="internal_checks"))
check("drive_extensions' test ad passes in any of its parts", found == {}, found)
found = net_hosts.findings(log(ad, part="browsing_checks"))
check("but not in drive_first_app's", list(found) == ["ad.doubleclick.net"], found)
found = net_hosts.findings(log(page, part="browsing_checks"))
check("and in any other part, a page's hosts are named as before", sorted(found) == ["cdn.example.net", "real.example.org", "widget.example.com"], found)

print("\nall passed" if failures == 0 else f"\n{failures} FAILED")
sys.exit(1 if failures else 0)
