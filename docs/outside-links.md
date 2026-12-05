# Links to other apps

A page's link that isn't the web's goes to the app the OS has for it: `tel:` to the phone app,
`mailto:` to mail, `geo:` to maps, another app's own scheme (`whatsapp:`, `upi:`) to that app,
and on Android an `intent:` link, the form a maps site's "Open app" or "Directions" uses, to
the app it names. Before this, every one did nothing.

## The flow

1. A press in a page starts a navigation to a scheme nothing here loads.
2. Content finds no loader for it and asks the embedder,
   `ContentBrowserClient::HandleExternalProtocol` (`engine/browser/content_browser_client.cc`).
   Ours tells Go of one in a tab's main frame with a user gesture (`events::OutsideLink`), or
   on Android one in a chain a press or another app's link started (below), as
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

- Open an app by itself: a navigation no press or other app led to, a script's on load of a
  page typed, reloaded, or reached by Back or Forward, is dropped unheard. A script in a click
  handler has the click's gesture, as in Chrome.
  A page whose script goes to such a link as it loads shows blank, in Chrome too: what
  follows the script is never drawn. The next page loads and draws as any other.
- From a frame, or a fenced frame: only the main frame's.
- Reach this app or a hidden part of another: see Android's stripping above.

A redirect keeps the gesture of the press that started it, so a tapped short link that
redirects to an `intent:` link reaches the app, as in Chrome. The gate asks Go about the
navigation first, as about any other, so a site's Links to other sites applies to it too.

On Android a press starts a navigation chain, as Chrome's `RedirectHandler` keeps one: the
press, then server redirects and the navigations its pages start with no press, a script's as
it loads, for 15 seconds (`events::ChainOpensApps`). A link to another app in the chain is the
press's. So a chat link, a shop's "WhatsApp us" to `wa.me`, opens WhatsApp: its page,
`api.whatsapp.com/send`, goes to `whatsapp://send/?phone=…` from its script as it loads, and
its own Open app is then only a link to WhatsApp's download page. A reload, Back or Forward,
an address typed, or the shell's own load starts a chain that opens no app. On the Mac and
Linux it's the press's alone: Chrome on a desktop asks before a page opens an app.

A link another app sends, a `wa.me` link in a mail, starts a chain as a press does, as Chrome
counts an intent's (`isFromIntent`): `App.Handover` loads it with `Tabs.FromApp`, which asks
the engine's `load_url_from_app`, and the engine marks the navigation
`PAGE_TRANSITION_FROM_API`, as Chrome marks an intent's. So WhatsApp opens from a chat link in
another app too.

## Not here yet

- A web address an installed app claims, a maps site's own `https` link, still opens in the
  tab: Chrome hands some of those to the app. That needs the app to see the other apps
  (a `<queries>` entry) and a bar offering the app; his call.
- Chrome on a desktop asks before it opens another app; here a press opens it.

## Tests

- `core/app/outside_fallback_test.go`: which fallback an `intent:` link gives.
- `core/app/outside_links_test.go`: a pressed `tel:` goes to the OS and the tab stays; a
  script's goes nowhere; with no app, the fallback loads, and a named app's store is tried.
- `tools/drive_first_app.py`, part `outside`, on the Mac, opening no other app: a script's
  `intent:` link does nothing, a press on a scheme no app takes leaves the page, and a press on
  an `intent:` link loads its fallback.
- `tools/drive_android.py`, part `links_to_other_apps`: a tapped `tel:` opens the dialer and
  the app comes back at the page, an `intent:` link to an app the phone hasn't loads its
  fallback, a script's `tel:` opens nothing, and the page a tapped chat link opens, whose
  script goes to `tel:` as it loads, opens the dialer, as does that page sent by another app.
- `core/app/app_test.go`, `TestALinkFromAnotherAppLoadsAsOne`: a link another app sends loads
  as one, and an address typed doesn't.
