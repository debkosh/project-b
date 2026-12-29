# HTTPS first

Todo item 19. A site asked for over `http` is tried over `https` first; one that has only
`http` loads after a warning. Chrome 158 does both by default, and so do we.

**Decided** (7 December 2026, through the orchestrator): "approved HTTPS first, on by default,
as specced", with all three recommendations: on by default, one switch, and Continue
remembered for 15 days per workspace.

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
- **The look** (ux's mocks, `~/PW_TOOLS/ux-pass/https-first/hf.png`, and docs/ux-guide.md's
  rule that a warning's way past is its quietest answer): Go back is filled, full width on
  the phone; Continue to site is text in --muted, last, on the desktop and the phone, never
  outlined or in the accent. With nothing to go back to it is still muted text, under the
  notice's words. The certificate warning's Open anyway is drawn the same way.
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
- Go keeps the list in the profile's folder, `https.json` (core/httpsfirst). Clear browsing
  data's cookies and site data clears it, from the time chosen, as does Sites' Clear all; the
  site panel's Remove clears one host; a deleted workspace's go with it. (Clear browsing data
  has no "Site settings" choice; the list goes with the sites' data.)
- A visit to an allowed host keeps it allowed for 15 days from then, as Chrome renews a host
  still in use; the site panel shows the day it ends.
- Typing `http://` in full into the address field loads http as typed, with no warning, and
  allows the host as Continue does (Chrome does the same: someone who types the scheme means
  it).

**A site's own word (HSTS).** A site can say it's to be asked over https only, for a time it
names. Chromium keeps those sites in the profile's `chromium/Network/TransportSecurity`, as hashes
of their names: written as the app quits and, in between, every ten minutes at most on a computer
and every ten seconds at most on a phone. Clear browsing data takes the list with Cached images and
files ([settings.md](settings.md#privacy)). `tools/drive_first_app.py httpslist` checks both.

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
- **The fallback** (the gate, events::Gate, on the upgraded navigation): the https load
  failing, a certificate error included (no certificate warning for it), a redirect back to
  http, or no answer within 5 seconds, ends the try. Chrome waits 3 seconds with no warning
  and 5 with one; one wait here, the longer, so a slow site isn't taken for one without
  https. A failure that is the network's (the name doesn't resolve, no connection, the
  network changed) shows its error page instead, as Chrome does with its warning on: http
  would fail the same way. So does a certificate that fails on this device's wrong clock
  (`clock-behind`, `clock-ahead`, Chromium's classification, docs/cert-error-page.md): every
  https site fails the same way until the clock is set, so the clock's notice shows, with
  Set date and time, whatever the switch says, rather than the site going to http with no
  word of the clock (his decision, 2026-12-07). The engine then asks Go, which either loads http and remembers the
  host (switch off) or shows the notice (switch on).
- **The exemptions** are checked twice: Go answers Proceed for them (core/httpsfirst's
  Tried, with the public suffix list), and the engine leaves them as asked with Chromium's own
  `net::IsLocalhost`, `IsHostnameNonUnique` and `GetSuperdomain`, as Chrome's interceptor
  does. A host with HSTS is left to the network's own upgrade, so it never falls back.
- **Go decides policy**, the engine does the mechanics. One answer value and one event:
  - `NavigationStarting`'s answer gains `NavigationUpgrade`: Go answers it for an http
    navigation it wants tried over https (switch, exemptions, its list, typed `http://`).
    The engine upgrades only navigations Go answered so.
  - `PB_EVENT_HTTPS_FAILED` (89: tab, navigation, the http address, why: `certificate`,
    `timeout`, `redirect-loop` or `error`): Go answers fall back or warn.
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

## Tests

- Go: core/httpsfirst (which addresses are tried, the 15 days, by workspace, Remove, Clear,
  a deleted workspace), core/tabs' https_test (the upgrade answer, the notice and its
  actions, Continue, the switch off), core/app's https_first_test through the mock engine
  (https lands on https, the notice, Continue keeps the host, Remove, a typed `http://`, the
  switch off, Clear browsing data), core/abi (the answer's number and event 89).
- Mock engine, every shell (shell-contract.cjs, rule 32): a site with only http brings the
  alert, Go back first, then Continue to site, which opens it over http; the site panel says
  Allowed without HTTPS until a day, and Remove forgets it. settings.cjs: the switch is on by
  default, saved off and on, and found by "https-only" and "secure connections".
- The real app on the Mac (tools/check_basics.py 49 and 50): two local servers reached by
  public names through host-resolver rules, secure.example.com with https under a certificate
  the app trusts by its key, and old.example.com with only http; the warning, Continue, and the
  switch off.
