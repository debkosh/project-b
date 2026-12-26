# A page asking where the person is

On a Mac and on Android a site asks, as it does for the camera, and the page gets the position from
the system's own location service alone. On Linux every page is still refused at once, with no
question (`sites.LocationHere`). What it still needs is below, as read in Chromium 160.0.8195.60 on
2026-12-24, and not run.

## How it works on a Mac

1. A page asks. Go asks the person, with the camera's three answers, and keeps the answer for the
   site.
2. Once the site is allowed, Go asks macOS for the app (`oskit/media`, its `Location` kind). macOS
   shows its own question the first time only. A no there, or Location Services off for the whole
   Mac, is said in our card, with the way to System Settings, and in the site panel's row
   ([media-permissions.md](media-permissions.md)).
3. Chromium takes the position from macOS: the mode is `PlatformOnly`, set in
   `engine/common/main_delegate.cc`, and `engine/browser/location_mac.mm` gives content macOS's
   permission.

**A page that follows the person stops when its site is blocked.** Content asks once, at the
start. So a changed setting has the engine ask Go again for every page that listens
(`Engine.PermissionsChanged`, `Permissions::TellSubscribers`), and content ends the position on a no.

**Testing it.** Nobody but the person answers macOS's question, on a test Mac too. So the `location`
part of `tools/drive_first_app.py` starts the app with `--pb-made-up-location`, with which Go doesn't
ask macOS, and gives the page a made-up position through DevTools. The switch gives no page a real
position: macOS still keeps that from an app it hasn't allowed. What only a person can try is
macOS's question, and a real position after it.

## How it works on Android

1. A page asks, and Go asks the person, as on a Mac.
2. Once the site is allowed, Go asks Android for the app, by its two permissions together
   (`oskit/media`, Media.java). Android's question, from Android 12, has Precise and Approximate, and
   the person picks for the whole app. A no there, or Location off for the whole phone, is said in our
   sheet. Open settings opens the app's details, or Android's page of Location while that is off.
3. Chromium takes the position from Android's location service (`LocationProviderAndroid`), and never
   from Google Play services' own (`ShouldUseGmsCoreGeolocationProvider` says no by default).

**Every allowed site gets what Android gives the app**, approximate or precise. Chromium's own level
for each site, `ApproximateGeolocationPermission`, is on by default on Android, and we turn it off
(`engine/common/main_delegate.cc`). With it on, a grant without a level ends the app on a CHECK, and
approximate fails once the app has precise (below). With it off a site can't ask for approximate
only: `accuracyMode` isn't there, so it asks as any site does. `tools/location_lookup.py` holds the
line.

**Its native half is ours to link.** Chromium's reader asks that feature through
`PermissionsAndroidFeatureMap`, whose native code is in `//components/permissions`, with Chrome's
prompts, which we don't link. The APK builds without it, as a missing one becomes a stub, and would
end at the first position. So `engine/android/BUILD.gn` builds that one file
(`location_features`).

**A known limit: an ordinary request waits for Wi-Fi positioning.** A page that doesn't ask for high
accuracy, as most don't, has Android use its balanced source. With no Wi-Fi positioning that gives
nothing, and the page waits until its own time limit, though the satellites could answer. Seen on an
Android 17 emulator, 2026-12-26; a phone with that turned off, or without Google's services, probably
does the same, not tried. It is Chromium's and Android's way, and we add no fall back to the satellites.

What the person sees: they allow the site, Android has allowed Project B, and still no place comes. No
sheet of ours says why. The site says it couldn't find them, if it set a time limit; if not, it goes on
waiting. A site that asks for high accuracy can still get a place, best with a view of the sky.

What to switch on, on a phone with Google's services: Settings, Location, Location services, Location
Accuracy, Improve Location Accuracy. On Android 11 and older it is under Advanced instead of Location
services, and names differ by phone. It is Google's own service, and
[Google collects from it](https://support.google.com/android/answer/15157297): with it on, the phone
sends Google the signals around it from time to time. That is the phone's setting, not the browser's.

**A page's time limit runs while the person is asked.** Chromium counts from the request, so a page
with a short one may give up before an answer.

**Testing it.** `page_location` in `tools/drive_android.py` answers Android's question itself, in both
Mobile shells, with a made-up position: the emulator's satellites for a page that asks for high
accuracy, and Android's own test position for an ordinary request and for approximate, which its
command gives from Android 12. It passed on emulators with Android 10 and 17 on 2026-12-26. The same
day it was tried on a real phone, on a map site, and the position was right; whether Android gave it as
precise or approximate wasn't noted.

## Nothing is sent to Google

Chromium has a location lookup of its own. It sends the Wi-Fi networks around the computer, or
nothing but the request's own address, to `https://www.googleapis.com/geolocation/v1/geolocate`
(`services/device/geolocation/network_location_request.cc`). **In our app it can't:** it makes
its requests through the loader content's device service hands it, which asks the content client's
`GetSystemSharedURLLoaderFactory` each time and drops the request when there is none
(`content/browser/device/device_service.cc`). Content's own client returns none and ours doesn't
override it. And on a Mac, with the mode below, the lookup is never made at all.

`tools/location_lookup.py` holds it. It fails when the Mac's mode or Android's line above is gone, when our engine names that
method or the hooks carry it, and, where Chromium's source is present, when Chromium changes any of the above. The mock group runs it,
and `tools/chromium-upgrade.sh` runs it on each new Chromium.

**So never override `GetSystemSharedURLLoaderFactory`** without first setting the mode below.

## Which source Chromium uses

`LocationProviderManager` picks it by a mode, from the feature `LocationProviderManager` and its
parameter `LocationProviderManagerMode` (`services/device/public/cpp/device_features.cc`):

| Platform | Chromium's own mode | What it does |
|---|---|---|
| Mac | `HybridPlatform` | macOS's Location Services, and the lookup when Wi-Fi is off |
| Android | platform only, fixed in the code | Android's location service |
| Linux | `NetworkOnly`, the feature being off | only the lookup, so in our app no position at all |

We set the Mac to `PlatformOnly`. A page asking with Wi-Fi off would then probably hear "position
unavailable"; not tried. Linux needs the same mode, when it is offered there, to have a position at all.

## What Linux still needs

The question, its words and its icon are in every layout already, and so are Site settings.
`location_provider_linux_portal.cc` asks the desktop's portal,
`org.freedesktop.portal.Location`, which a Flatpak should reach with no new permission. To try: GNOME and
KDE, and a desktop with no location service, which gives "position unavailable".

The system's own service may ask its maker or another provider, by the person's system settings:
Apple on a Mac, often Google on Android, on Linux whichever the distribution chose. That is general
knowledge, not read in a source.

## Approximate or precise for each site, not built

A choice in our own question, on Android, only if he wants it: he has been shown a drawing and never
asked for it (2026-12-26). It would need Chromium's level for each site turned on again, and a reader
of our own. Read in the same source on 2026-12-24, and not run. A site's plain request can be answered with
approximate only, and content then keeps every precise position from it
(`GeolocationImpl::OnLocationUpdate`).

- **How the answer carries it.** `GRANTED` with a `GeolocationSetting`, its `approximate` allowed and
  its `precise` not. Content's `kApproximateGeolocationPermission` does this. It is on by default on
  Android and off elsewhere, where the code says it isn't ready. **With it on, a `GRANTED` without a
  `GeolocationSetting` ends the app on a CHECK** (`GetPermissionLevel`), so `Permissions` has to give one
  from the first day location is allowed on Android.
- **It is each site's own**, as the answer is, and can change while a page watches:
  `HandlePermissionResultChange` takes the new level at once, either way.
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

The order: Mac, then Android, then Linux.
