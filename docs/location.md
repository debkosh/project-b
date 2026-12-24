# A page asking where the person is

Today every page is refused at once, with no question, on every platform and layout: `geolocation`
isn't among the kinds Go can ask about (`core/sites`, `sites.Kinds`). Whether to offer it is the
owner's to decide. This page is what was read about it, on Chromium 160.0.8195.60, on 2026-12-24.
Nothing here has been built or run, except the check below.

## Nothing is sent to Google

Chromium has a location lookup of its own. It sends the Wi-Fi networks around the computer, or
nothing but the request's own address, to `https://www.googleapis.com/geolocation/v1/geolocate`
(`services/device/geolocation/network_location_request.cc`). **In our app it can't:** it makes
its requests through the loader content's device service hands it, which asks the content client's
`GetSystemSharedURLLoaderFactory` each time and drops the request when there is none
(`content/browser/device/device_service.cc`). Content's own client returns none and ours doesn't
override it. Go's refusal comes before all of that.

`tools/location_lookup.py` holds it. It fails when our engine names that method or the hooks carry
it, and, where Chromium's source is present, when Chromium changes any of the above. The mock group runs it,
and `tools/chromium-upgrade.sh` runs it on each new Chromium.

**So never override `GetSystemSharedURLLoaderFactory`** without first setting the mode below.

## Which source Chromium uses

`LocationProviderManager` picks it by a mode, from the feature `LocationProviderManager` and its
parameter `LocationProviderManagerMode` (`services/device/public/cpp/device_features.cc`):

| Platform | Mode today | What it does |
|---|---|---|
| Mac | `HybridPlatform` | macOS's Location Services, and the lookup when Wi-Fi is off |
| Android | platform only, fixed in the code | Android's location service |
| Linux | `NetworkOnly`, the feature being off | only the lookup, so in our app no position at all |

If location is offered, the Mac and Linux are set to `PlatformOnly`, in
`engine/common/main_delegate.cc` beside the other features. Linux needs it to have a position at
all. With the Mac on it, a page asking with Wi-Fi off would probably hear "position unavailable".

## What each platform needs

Common to all: a row in `sites.Kinds`; the words and an icon in every layout, which
`core/shells/questions_test.go` insists on once native-questions has landed; the "system refused"
question; Site settings; tests. The question is the camera's, with the same three choices.
Chromium also has `geolocation-approximate`, a permission type of its own, to be decided with it.

- **Mac.** macOS asks once for the app, and needs `NSLocationWhenInUseUsageDescription` in
  `tools/package.sh`, beside the camera's. Our content client returns no
  `GeolocationSystemPermissionManager`; Chromium has the Mac's
  (`SystemGeolocationSourceApple::CreateGeolocationSystemPermissionManager`), to be made and
  returned. We don't sign with the hardened runtime, so no entitlement should be needed. To try:
  whether macOS shows its question for an app signed with our own certificate.
- **Android.** `ACCESS_COARSE_LOCATION` and `ACCESS_FINE_LOCATION` in the manifest, and location in
  the step that asks Android for the camera. Android lets the person pick approximate only.
  Chromium uses Google Play services' location only if `ShouldUseGmsCoreGeolocationProvider` says
  so, and it says no by default.
- **Linux.** `location_provider_linux_portal.cc` asks the desktop's portal,
  `org.freedesktop.portal.Location`, which a Flatpak should reach with no new permission. To try: GNOME and
  KDE, and a desktop with no location service, which gives "position unavailable".

The system's own service may ask its maker or another provider, by the person's system settings:
Apple on a Mac, often Google on Android, on Linux whichever the distribution chose. That is general
knowledge, not read in a source.

## Approximate or precise, on Android

Read in the same source on 2026-12-24, and not run. A site's plain request can be answered with
approximate only, and content then keeps every precise position from it
(`GeolocationImpl::OnLocationUpdate`).

- **How the answer carries it.** `GRANTED` with a `GeolocationSetting`, its `approximate` allowed and
  its `precise` not. Content's `kApproximateGeolocationPermission` does this. It is on by default on
  Android and off elsewhere, where the code says it isn't ready. **With it on, a `GRANTED` without a
  `GeolocationSetting` ends the app on a CHECK** (`GetPermissionLevel`), so `Permissions` has to give one
  from the first day location is allowed on Android.
- **It is each site's own**, as the answer is, and can change while a page watches:
  `HandlePermissionResultChange` takes the new level at once, either way. Our `Permissions` tells no
  subscriber of a change today, so that is ours to add, or the page has it at its next request.
- **A site can ask for approximate only**, with `accuracyMode`, on by default on Android. It comes as
  `GEOLOCATION_APPROXIMATE`.
- **The catch: the position itself.** Chromium's provider on Android's own location service
  (`LocationProviderAndroid`) can't make a coarse position while the app holds the precise permission:
  it gives the site an error, "Cannot generate approximate location." So approximate would work until
  the first site is given precise, and then fail for every other. Chromium's other provider, on Google
  Play services, can, and we don't use it.
- **The way round:** `ContentBrowserClient::OverrideSystemLocationProvider` lets us give a provider of
  our own, on Android's location service, that makes the position coarse itself and says so in
  `is_precise`. To try on a phone.
- **Two sites at once:** while a site with approximate is being told, one with precise gets the
  approximate position too. A page out of sight isn't told (`Geolocation::PageVisibilityChanged` ends
  its connection, and we hide a tab that isn't shown), so it needs both on the screen together, as in
  split view on a tablet. It lasts as long as both are and the one with approximate watches.
- Approximate positions come at most every 15 minutes.

**How our reader makes a position coarse.** Rounded to a grid, with no height, speed or direction, and
the grid's size as its accuracy; if it fails the site gets an error, never the precise position (ux,
2026-12-24). A fixed grid alone tells more than it seems: a site that sees the position step from one
square to the next knows the person is on the line between them. Android's own (`LocationFudger` in
its framework) therefore shifts the grid by a random offset, kept, and moved 3% an hour: many readings
can't be averaged to the real spot, and the lines aren't known. Ours does the same on a grid of
2 km, Android's size, with two rules of its own (ux, 2026-12-24):

- **The shift is kept across restarts,** with the profile and never synced, and moves on by the time
  that has passed. A new one at each start would give a daily site a new square a day, and where
  those overlap is where the person lives.
- **One shift for every site,** as two sites that compare notes would otherwise overlap theirs.

What is left: over many weeks a site visited from the same place can still narrow it down slowly, as
it can with Android's own.

The order, if it is offered: Mac, Android, Linux.
