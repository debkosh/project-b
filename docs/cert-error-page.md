# A site's certificate

What a person sees of a site's certificate: the warning when it fails, in Go's notice, and the
certificate itself, a neat view of the one a site loaded with and of the one that failed. The
engine reads and classifies with Chromium's own code; Go words it; the shells lay it out.

**His decision, 2026-12-07:** "certificate featute should be nicely done.. like a neat way to
see the current cert and also when failure". Approved as designed: Go's notice stays the one
warning look, Chromium's classification gives its reasons, a wrong clock has its own warning
with no Open anyway, and the site panel shows the certificate (todo item 18's certificate
part). Not Chromium's interstitial page: it would have been a second look for one kind of
warning, beside the failed, crashed, dangerous and HTTPS-first notices.

Mocks by ux: `~/PW_TOOLS/ux-pass/cert/cert.png` (source `cert.html`).

## The warning

The engine's `AllowCertificateError` asks Go about each certificate error
(`PB_EVENT_CERTIFICATE_ERROR`, 45). Why it failed is Chromium's classification,
`components/ssl_errors` (`engine/browser/certificates.cc`):

- `ErrorInfo::NetErrorToErrorType` names the error.
- A date error asks `GetClockState`, with `components/network_time`'s tracker, which never
  asks the network: this device's clock against the build's date. A clock more than 2 days
  before it is `clock-behind`, more than a year after it `clock-ahead`; otherwise `expired`,
  or `not-yet-valid` before the certificate's start. Chrome asks Google's time service
  first, over plain http, which would tell it, and anyone on the way, that this person had
  a certificate date error; we don't. So a clock a few hours or days off is called the
  site's fault (`expired`), as Chrome calls it when its time service can't be reached.
  **Decided 2026-12-07** (the orchestrator): privacy before the finer clock check. To
  undo it, give the tracker a URL loader and ask it to fetch before classifying.
- A name error asks `GetWWWSubDomainMatch`: whether the certificate is for the site's www.
  name, or the name without it. The event carries that name.

| Reason | The notice says | Its answers |
|---|---|---|
| `expired` | example.com's certificate has expired | Go back, Details |
| `not-yet-valid` | example.com's certificate isn't valid yet | Go back, Details |
| `clock-behind`, `clock-ahead` | Your clock is behind (ahead). "This device says it's 3 January 2025, so example.com's secure connection can't be checked. Set the right date and time, then try again." A clock for its mark | **Set date and time**, Try again; no Details, never Open anyway |
| `untrusted` | example.com's certificate isn't from an authority this device trusts | Go back, Details |
| `wrong-host` | example.com's certificate is for another site; with a www. match, "It's for www.example.com. This could be a mistake by the site, or someone pretending to be it." | **Go to www.example.com**, Go back, Details |
| `revoked` | example.com's certificate was revoked | Go back, Details |
| `weak` | example.com's certificate uses weak security | Go back, Details |
| `interception` | Software on this device is reading your secure connections | Go back, Details |
| `invalid` | example.com's certificate isn't valid | Go back, Details |

### Details

One press never opens the site. The first page has the safe answer and **Details**, a quiet
button, and nothing else: Go back, or Close tab where there is no page to go back to, or Go to
www. first. Details opens in place, under a line: what is wrong in a sentence, then View
certificate, then Open anyway, last and quietest. Pressed again, it closes. Chrome, Safari and
Firefox keep the way past behind such a step too. Go sends it as the notice's `more`, `{text,
actions}`, and sends Open anyway nowhere else, so a shell that doesn't draw `more` has no way
past rather than one on the first page.

- Its room is kept while it is closed, so Go back and Details don't move and Open anyway never
  comes where Details was pressed, at any text size. A notice too tall for its place scrolls,
  and what Details opened past the edge comes into view at once, no further than it needs, with
  Details still in sight.
- Its words, answers and links all grow by the same amount with the person's text size, so Open
  anyway is never larger than the title.
- What it opens takes no press in its first half second (`sdk/question.js`, `Wait.kt`).
- The focus stays on Details; Tab goes on to what it opened. It closes when the tab's notice or
  address changes.

| Reason | Details says first |
|---|---|
| `expired` | It expired on 12 April 2015. Ended in the last two days, also "If this device's date is wrong, put it right first.", as a clock a little ahead reads as an expired certificate |
| `not-yet-valid` | It isn't valid until 12 April 2027. If this device's date is wrong, put it right first. |
| `untrusted` | It was issued by Example Root, which this device doesn't know. |
| `wrong-host` | It was issued for other.example.com, not example.com. With a www. match nothing, as the first page says it |
| `revoked` | Whoever issued it has cancelled it. |
| `weak` | It's signed in an old way that can be forged. |
| `interception` | Sites can't be opened securely until that software is removed or put right. |
| `invalid` | It has a mistake in it, so it can't be checked. |

Then, with a way past, "If you open the site, don't type a password or a card number there.",
and with none, "This site can't be opened until its certificate is put right." A name from the
certificate is the site's own words: shown as plain text, with nothing in it that isn't seen,
and cut to 40 characters, the end of a host kept (`core/tabs/certificate.go`).

A dangerous site's warning has the same step, with no certificate ([blocking.md](blocking.md)). A
site with only http keeps its one press, Continue to site, after the same half second.

Open anyway is offered only where content allows it (not for HSTS or pinned sites), and never
for a revoked certificate, interception software's, or a wrong clock, where passing would only
move the failure to the next site. Passed, a host's errors pass until the app quits, kept
nowhere, as before.

A wrong clock's notice shows for an address typed without https too: HTTPS first's try
over https doesn't fall back to http on a clock's failure (docs/https-first.md, The
fallback).

Set date and time opens System Settings' Date & Time on the Mac and Android's Date & time
(`oskit/open`'s `OpenDateSettings`). Linux desktops keep the date in settings of their own, so
there Try again is the only answer.

A certificate's Details has **View certificate**, a shell's own link, which shows the certificate
that failed.

The answers follow ux's rule for a warning (docs/ux-guide.md): the safe one filled, Details
quiet and last, and in it Open anyway the quietest and last, in muted words. On a phone they
stand one under another, the others and View certificate in accent words.

## The certificate

`tab.certificate` (docs/shells.md): its https page's certificate, or, while its notice is a
certificate's, the one that failed. `{valid, problem, chain}`; each of the chain, the site's
own first, `{name, org, issuerName, issuerOrg, validFrom, validUntil, expired, notYetValid,
names, key, serial, sha256}`, worded by Go (`core/tabs/certificate.go`): dates as "12 April
2015", the key as "ECDSA 256-bit", hex in colon pairs. `problem` is why it isn't valid:
"Expired on 12 April 2015", "Not valid until …", "Issued for another site" and so on.

The engine reads it with `net::X509Certificate`, Chromium's own (subject, issuer, validity,
serial, the DNS names, the key's type and size, the SHA-256 fingerprint), for the chain
content verified, or the one the site sent when it couldn't build one; up to 6 certificates,
50 names each. It goes with `PB_EVENT_CONNECTION_CHANGED` (44) for a page that loaded, and
with the error for one that failed. Not `components/certificate_model`: its readable names
come from Chromium's component strings, which our resource pack doesn't carry.

**Where it shows.** In the site panel on the desktop (Standard and Fox) and the site sheet
on a phone (Mobile), right under the connection line:

- **Certificate ›** for a valid one.
- **Certificate not valid ›** in `--danger`, with the problem under it in a muted line, for
  one opened anyway.

The row opens the certificate in the panel's place, with Back; on a phone, a sheet of its own,
whose Back returns to the site sheet. A notice's View certificate opens the same view over the
notice on the desktop, the same sheet on a phone.

**The view** (`ui/CertificateView.vue`, `mwshell/CertificateSheet.svelte`, with
`sdk/certificate.js`):

- Its status: a lock and "Valid, and from an authority this device trusts", or a warning
  and "Not valid: Expired on 12 April 2015" in `--danger`.
- The chain, when there is more than the site's own: a path from the root down to the site,
  each a step in from the one above, named This site, Issuer and Root. Choosing one shows its
  fields; the site's is shown first.
- The chosen one's fields: Issued to and Issued by, each a name with its organisation under
  it; Valid from; Valid until, in `--danger` with "(expired)" once past; Key; Serial number
  and SHA-256 fingerprint in monospace, each with Copy; and the names it covers, four, then
  "and N more".
- **Copy all** at its foot: the whole chain as text, to paste into a message.

Copy goes through Go (`copyText`), and says Copied for a moment. The monospace is the
design system's second exception after a shown password: hex in colon pairs reads in columns,
so two fingerprints can be checked side by side.

The shells with no site panel (Curve, Minimal, Terminal and Mobile (native)) show the new
notices with their usual warning mark, and every one has View certificate on a certificate's
notice; a wrong clock's notice says Not secure in the address field, as a certificate's does,
never Failed.

- Terminal draws the desktop's notice, and its view.
- Curve and Minimal: a quiet link in Details, in the shell's muted words, never a
  button's weight. It opens the certificate as a card over the notice, a dialog no wider
  than the notice that scrolls inside itself (`ui/CertificateCard.svelte`, the same content
  as the desktop's view, in each shell's own tokens). Back and Escape close it, and the
  keyboard goes back to the link. Minimal keeps it: it strips chrome, not ways of knowing
  why a page stopped.
- Mobile (native): View certificate in accent words in Details, before Open anyway,
  as Mobile's. It opens a sheet laid out as Mobile's (`Certificate.kt`): the status, the
  chain as rows to choose from, the chosen one's fields in place, hex wrapping between pairs
  and never cut short, Copy and Copy all. Its Back, the sheet's close and the phone's back
  key all leave the notice.

## Tests

- Go: `core/tabs/certificate_test.go` (the wording, the view before and after Open anyway, the
  clock's notice with and without settings to open, the www. answer, each reason's title) and
  `core/abi/events_test.go` (the chain and the www. name from the engine).
- Mock: `shell/e2e/certificate.cjs` (Standard), `certificate-mobile.cjs` (Mobile) and
  `certificate-shells.cjs` (Curve and Minimal's View certificate), with light and dark
  pictures, on the mock engine's chain for example.com.
- Real app, on the Mac: `drive_first_app.py certs` reads example.com's real chain in the
  panel's view; checks the warnings for a self-signed certificate and one from a root nobody
  trusts, which `tools/test_certs.py` makes for the run and serves on this Mac, mapped by
  --host-resolver-rules; then opens badssl.com's public test hosts for an expired certificate
  and one for another name, and checks each warning, View certificate, Open anyway and the
  panel's row. Those two stay public: Chromium puts an untrusted authority before a date or a
  name, so a certificate made here would read as untrusted. When such a load fails before
  any certificate comes (a reset, a timeout, a name that won't resolve), the check says SKIP
  with why, not FAIL; a reset is loaded twice more first. A batch that touches certificates,
  the error page or the verifier sees them run, not skip, before it publishes
  (roles/release.md).
- Real app, on Android: `drive_android.py an_untrusted_root` checks the warning for this run's
  own untrusted root, untrusted-root.certs.test, comes within 30 seconds: a phone takes no
  switches, so its proxy is `tools/test_certs.py`'s, through adb reverse, while the part runs.
  It then loads untrusted-root.badssl.com as a smoke check, said as info, which can't fail a
  run. `a_certificate_view` opens the local one's View certificate in Mobile
  and Mobile (native), and closes it by Back and the back key; `a_wrong_clock` sets the emulator's date to 2020 as root,
  types the bare name example.com, and checks the clock's notice comes within 30 seconds,
  through HTTPS first's try, with Set date and time opening Android's Date & time, then sets
  the clock right. While it runs, the emulator refuses port 80 (iptables, as root): under a
  wrong clock Chromium's verifier fetches issuers over http, and on a network that drops
  port 80 the page times out at 30 seconds instead, as Chromium's own does
  (docs/fragility.md).
