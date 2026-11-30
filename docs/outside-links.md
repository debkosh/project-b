# Links to other apps

A page's link that isn't the web's goes to the app the OS has for it: `tel:` to the phone app,
`mailto:` to mail, `geo:` to maps, another app's own scheme (`whatsapp:`, `upi:`) to that app,
and on Android an `intent:` link, the form a maps site's "Open app" or "Directions" uses, to
the app it names. Before this, every one did nothing.

## The flow

1. A press in a page starts a navigation to a scheme nothing here loads.
2. Content finds no loader for it and asks the embedder,
   `ContentBrowserClient::HandleExternalProtocol` (`engine/browser/content_browser_client.cc`).
   Ours tells Go of one in a tab's main frame with a user gesture (`events::OutsideLink`), as
   `PB_EVENT_APP_LINK`, the event the app's own `project-b:` links already use, and drops every
   one silently: the navigation ends as aborted and the tab stays at its page.
3. Go's `App.AppLink` (`core/app/app.go`) gives a `project-b:` link to `OpenAppLink`, as before,
   and any other to `openOutside` (`core/app/outside_links.go`).
4. `openOutside` asks the OS, `system.System.OpenLink`, which is `oskit/open`'s `OpenLink`:
   - **Android** (`oskit/android/.../Open.java`, `startLink`): an `intent:` link is read by
     Android's own parser, then stripped of a named component, a selector, clip data and its
     flags, and marked `BROWSABLE`, so a page starts only what a link may start and grants no
     file. Never this app, nor a `file:` or `content:` address. A web address in an `intent:`
     link goes only to an app that isn't a browser (`FLAG_ACTIVITY_REQUIRE_NON_BROWSER`,
     Android 11 and later; before it, to none). Any other link is a plain `VIEW`.
   - **Mac**: NSWorkspace opens it in the app macOS has for its scheme.
   - **Linux**: the OpenURI portal's `OpenURI`, which asks the person when no app is set.
   - The Mac and Linux have no `intent:` links, and answer that no app took one.
5. When no app took it, `outsideFallback` reads the `intent:` link as Chrome does: its
   `S.browser_fallback_url`, when that is an http or https address, loads in the tab; else, for
   the app it names (`package=`), the store's app is tried (`market://details?id=`), then the
   store's page loads in the tab. A `tel:` or `mailto:` no app takes stays unopened.

## What a page can't do

- Open an app by itself: a navigation with no user gesture, a script's on load, is dropped
  unheard. A script in a click handler has the click's gesture, as in Chrome.
- From a frame, or a fenced frame: only the main frame's.
- Reach this app or a hidden part of another: see Android's stripping above.

A redirect keeps the gesture of the press that started it, so a tapped short link that
redirects to an `intent:` link reaches the app, as in Chrome. The gate asks Go about the
navigation first, as about any other, so a site's Links to other sites applies to it too.

## Not here yet

- A web address an installed app claims, a maps site's own `https` link, still opens in the
  tab: Chrome hands some of those to the app. That needs the app to see the other apps
  (a `<queries>` entry) and a bar offering the app; his call.
- Chrome on a desktop asks before it opens another app; here a press opens it.
- On Android, the page loaded next after a page's script went to such a link by itself, which
  is dropped, is often never drawn: 5 of 6 tries on emu-16k, on main before this change too.
  A bug of its own.

## Tests

- `core/app/outside_fallback_test.go`: which fallback an `intent:` link gives.
- `core/app/outside_links_test.go`: a pressed `tel:` goes to the OS and the tab stays; a
  script's goes nowhere; with no app, the fallback loads, and a named app's store is tried.
- `tools/drive_first_app.py`, part `outside`, on the Mac, opening no other app: a script's
  `intent:` link does nothing, a press on a scheme no app takes leaves the page, and a press on
  an `intent:` link loads its fallback.
- `tools/drive_android.py`, part `links_to_other_apps`: a tapped `tel:` opens the dialer and
  the app comes back at the page, an `intent:` link to an app the phone hasn't loads its
  fallback, and, last, a script's `tel:` opens nothing.
