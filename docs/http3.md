# HTTP/3

Chromium loads a site over HTTP/3, QUIC on UDP, once the site says it can: by an Alt-Svc
header on an earlier answer, or by its DNS HTTPS record. Some networks break QUIC halfway,
and a page then fails with ERR_QUIC_PROTOCOL_ERROR where TCP would have loaded it. A person
can turn HTTP/3 off for such a site, from the failure's notice or the site panel. All
of it uses Chromium's own network stack, unpatched.

## What Chromium does already

net/http/http_network_transaction.cc and net/http/http_server_properties.cc, unchanged:

- A request that fails with a QUIC error before any of its answer came is tried once more
  without HTTP/3, over TCP, and HTTP/3 to that site is marked broken: 5 minutes the first
  time, doubling with each new failure, up to about 2 days, and cleared when the network
  changes.
- It is not tried again when part of the answer had already come, nor when HTTP/3 came from
  the site's DNS record rather than from an Alt-Svc header. Those are the failures a person
  sees.

## A site's own switch

- **Use HTTP/3**, a site setting like the ad blocker's, on unless turned off: kind `http3`,
  values `on` and `off`, kept in sites.json by origin and synced as other site settings are.
- Rows: in the site panel at its foot, below the permissions, on the desktop and in each
  phone shell's site sheet; and on the site's page in Settings, Sites. Hint when off: "This
  site loads without HTTP/3"; none when on.
- A change takes effect for the next connection. Once the row is changed while the panel is
  open, the panel's foot says "Reload to apply", with Reload as a quiet text button; Settings,
  Sites has no such line, as the site isn't open there.
- Search in Settings finds it by "HTTP/3", "HTTP3", "QUIC" and "UDP".
- It covers the site's host and every host under its registrable domain (example.com and
  *.example.com), as a site's media often comes from a host of its own. Another domain's
  host the page loads from, a CDN of another name, is not covered.

## How it works: the tunnel

Chromium tries HTTP/3 only for a request that goes direct, with no proxy
(http_stream_factory_job_controller.cc: every alternative job asks
`proxy_info_.is_direct()`), and through a proxy it never looks up a DNS HTTPS record. So
the sites with HTTP/3 off go through a proxy of the app's own:

- A CONNECT tunnel in Go, core/tunnel, on 127.0.0.1 at a port the system picks, open only
  while some site has HTTP/3 off: it starts when the first is turned off, or with the app
  when one already is, and closes when the last is turned on again, so a profile with none
  off listens on no port, as without the setting. It takes `CONNECT host:port` and nothing else, refuses a host that no site's
  setting names, opens a TCP connection to it and passes bytes both ways until either side
  closes. Chromium hands a proxy the host's name, not an address, so the tunnel looks the
  name up itself, and only through the engine (`resolve_host`, the profile's network
  context's ResolveHost): with the profile's Secure DNS, as every other load, and in Secure
  mode never the system's resolver. A name the engine can't find is refused, and the tab
  shows the name's error, ERR_NAME_NOT_RESOLVED, as without the tunnel, rather than the
  ERR_TUNNEL_CONNECTION_FAILED Chromium makes of any refusal of a proxy's. TLS stays end to end between the page and the site: the tunnel sees only the host
  name it was asked for. Its address is never offered outside the device.
- The engine's proxy config (engine/browser/proxy_configs.cc) is the person's own when it
  is a proxy or a PAC script: then every site goes through their proxy, where HTTP/3 isn't
  used anyway, and the setting changes nothing. When the person's config is direct, the
  engine gives every network context a config of its own: the tunnel as the HTTPS proxy,
  with reverse bypass rules naming the sites with HTTP/3 off, so only those go through it
  and every other request stays direct.
- Go hands the engine the tunnel's port and the list of hosts at start and on every change
  (one call, the whole list); the engine sends the new config to every context, as a change
  of the system's proxy does today.
- On Android the same: the tunnel is in libcore.so, inside the app, needing no VPN and no
  permission; the engine's proxy config works there as on the desktop.

## The failed-load notice

A page that failed with a QUIC error (its error starts ERR_QUIC_) has the failed-load notice
as any failure has (docs/crash-and-error-reports.md), with Try again as before: Chromium has
marked HTTP/3 to the site broken by then, so a retry that can go over TCP does. Beside it, a
quiet text button, "Turn off HTTP/3 for this site", turns the site's setting off and loads
the page again once the engine has the new list; Try again stays the one filled button. The
site panel's row then shows it off; no toast.

Not done: Try again making the network service forget what it learned of HTTP/3
(ClearNetworkingHistoryBetween). It would also forget that HTTP/3 to the site is broken,
which is what sends the retry over TCP.

## Not in this version

- A switch for every site: the per-site one covers the sites that fail, and a site that
  isn't failing gains nothing from losing HTTP/3.
- A site whose media comes from another domain's CDN: the CDN's host would need its own
  setting, and a site panel shows one origin.

## Tests

- Go: the kind's default, save and sync; the tunnel's CONNECT to a named host, its refusal of
  others and of anything but CONNECT, bytes both ways, close on either side; the host list
  the engine is given, with each registrable domain and its wildcard.
- Mock e2e: the row in the panel and on the site's page, in each shell, the Reload foot once the
  row changes, the failed-load notice's button, search.
- drive_first_app and drive_android: a local server of the drivers' own speaks HTTP/3 and
  TCP, with Alt-Svc on its TCP answers. With the site's HTTP/3 on, its second load is over
  HTTP/3; turned off, it is over TCP through the tunnel, which the failed-load report's
  connection line and the net log show, and another site still uses HTTP/3. A person's
  proxy from the command line is left as it is.
