# HTTPS first

A spec, for his yes before any code (todo item 19). A site asked for over `http` is tried over
`https` first; one that has only `http` loads after a warning. Chrome 158 does both by
default, and so do we.

## What a person sees

- **Nothing, mostly.** `http://example.com` loads as `https://example.com` when the site has
  it, which is nearly every site. The address field shows the https address, as for any
  secure page.
- **A warning before a public site that has only http.** The tab shows our notice, as for a
  bad certificate (daily-driver.md, Error pages and certificate warnings), kind `http`:
  - Title: "example.com doesn't support a secure connection"
  - Detail: "Others on this network could see or change what you send and what the site
    shows you. On public Wi-Fi, it's safest to visit later."
  - Actions: **Go back** (primary, when there is a page to go back to, as the certificate
    warning has it) and **Continue to site**.
  - The site's name is shown as the address field shows it (site names rule).
- **After Continue**, the page loads over http, and the address field's slot says Not
  secure, as for any http page today, and the address keeps its `http://`. The site's
  panel lists it, "Allowed without HTTPS", with the day it ends ("Until 22 December") and
  Remove.
- **The look** (ux's mocks, `~/PW_TOOLS/ux-pass/https-first/hf.png`): on the desktop Go
  back is filled and Continue to site outlined; on the phone Go back is a full-width
  button with Continue to site as a text button under it, and with nothing to go back to
  Continue to site is the only, outlined, button.
- **One warning look**: the certificate warning is this same Go notice (core/tabs/notice.go),
  and stays so (`docs/cert-error-page.md`, branch cert-error-spec), so both match.
- **No warning** for a site on the local network or the machine itself: `localhost`, an IP
  address, a single-label name (`router`), `.local`, `.internal` and other names no public
  certificate can have, and an address with a port of its own (`:8080`). These load over
  http as asked, as in Chrome's default.

## The setting

Settings, Privacy and sites:

- **Warn before sites without HTTPS**: a switch, on by default, right under Secure DNS.
  Its hint: "Every site is tried over HTTPS first. With this on, you're asked before one
  that has only HTTP".
- Off: sites are still tried over https first, and one without it falls back to http with no
  warning (Chrome's HTTPS Upgrades on its own).

Chrome's third choice, a warning for local sites too ("Warn you for insecure sites"), isn't
offered: it warns on every router and printer page. One switch is enough until someone asks.
Search finds the row by "HTTPS", "secure connections", "HTTPS-Only" and "HTTPS-First".

## How it remembers

- Continue allows that host over http for **15 days**, as Chrome does, then it warns again.
- An http-only site found with the switch off is remembered the same way, so the next visit
  goes straight to http without trying https again.
- By workspace: a host allowed in one workspace warns again in another, as each workspace
  has its own storage.
- Go keeps the list in the profile's store. Clear browsing data's "Site settings" clears it,
  and the site's view's Remove clears one host.
- Typing `http://` in full into the address field loads http as typed, with no warning, and
  allows the host as Continue does (Chrome does the same: someone who types the scheme means
  it).

## How it is built

Chromium's mechanism, carried over, not switched on: Chrome's code
(`chrome/browser/ssl/https_upgrades_interceptor.cc` and `https_upgrades_navigation_throttle.cc`)
lives in //chrome and needs its Profile, prefs, content settings and captive-portal helper,
which we don't build. The parts that do the work are content-level and copy across with
those dependencies removed, about 400 lines of the 1,200:

- **The upgrade** (the interceptor, `ContentBrowserClient::WillCreateURLLoaderRequestInterceptors`):
  a main-frame `GET` to `http`, not exempt (above), not already https by HSTS, and not on
  Go's list, is answered with an internal 307 redirect to the same address on `https`,
  inside the same navigation, so history has one entry.
- **The fallback** (the throttle, on the upgraded navigation): the https load failing for any
  reason, a certificate error included (no certificate warning for it), a redirect back to
  http, or no answer within 3 seconds (5 when the warning is on, as Chrome), ends the try.
  The engine then asks Go, which either loads http and remembers the host (switch off) or
  shows the notice (switch on).
- **Go decides policy**, the engine does the mechanics. One answer value and one event:
  - `NavigationStarting`'s answer gains `NavigationUpgrade`: Go answers it for an http
    navigation it wants tried over https (switch, exemptions, its list, typed `http://`).
    The engine upgrades only navigations Go answered so.
  - `PB_EVENT_HTTPS_FAILED` (tab, the http address, why): Go answers fall back or warn.
    Continue on the notice loads the http address again; Go answers Proceed for it from
    then on, as the host is now on its list.
- Android, the Mac and Linux alike: nothing here is per platform.

## Not here

- Upgrading frames, images and scripts on a secure page: Chromium already upgrades or
  blocks mixed content.
- Chrome's heuristics that turn strict mode on by themselves (sites you engage with, a
  "typically secure" person, Advanced Protection): //chrome, and the switch covers it.
- A captive portal's login page (hotel Wi-Fi): Chrome exempts it with its captive-portal
  detector, which we don't build. A portal that answers http only gets the warning, and
  Continue gets through. Worth a follow-up if it annoys.

## Tests, when built

- Go: which navigations are answered `NavigationUpgrade` (the exemptions, the list, typed
  `http://`, the switch), and the 15 days.
- Mock engine: an http-only host gives the `http` notice; Continue loads it and its slot
  says Not secure; the switch off falls back with no notice.
- drive_android and the Mac's real-app driver, one part each: a local test server reached by
  a public-looking name (host-resolver rules) with https and with http only.
