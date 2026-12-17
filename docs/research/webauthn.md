# Passkeys and security keys (WebAuthn): research

**2026-12-17: [security keys and QR codes on the phone and on Linux](#the-phone-and-linux-2026-12-17)**
is the newest part, at the end. It corrects this first part on Android: a security key there
needs no one's permission if Project B speaks to it itself.

Research for a discussion, 2026-11-19. Since agreed: A and B are built (docs/passkeys.md), and E
is the direction, as part of the password manager: stored locally and synced, and unlocked
per use by whatever the device has (Touch ID or the Mac password; a fingerprint, face or the
screen lock on Android). Its design is still to come. C is off: no Apple team for now. A reading of
Chromium 155.0.8059.41 and Project B 0.2.96.

## What WebAuthn is

A site asks the browser for a key pair made for that site, and later for a signature with
it. The private key never leaves the thing that holds it (the authenticator); the site keeps
only the public key. The browser puts the page's origin into what gets signed, so a key made
for `npmjs.com` can't be used by a look-alike site. That is why it resists phishing.

The page calls `navigator.credentials.create({publicKey})` to make a key and
`navigator.credentials.get({publicKey})` to sign in. The browser's job is to find an
authenticator, show the person what is happening (touch your key, enter its PIN, choose an
account, scan this code), and pass the answer back.

- **A passkey** is a key the authenticator remembers together with the account
  (a "discoverable" credential), so the person signs in without typing a name. Most passkeys
  are synced between a person's devices by a password manager.
- **A security key** is a small USB or NFC device (FIDO2/CTAP2). It may have a PIN, which the
  browser asks for and sends to the key.
- **A platform authenticator** is built into the device: Touch ID with the Mac's keychain or
  iCloud Keychain; on Android, the screen lock with Google Password Manager or another
  provider through Credential Manager.
- **Phone as key (hybrid)** lets a computer use a phone's passkey: the browser shows a QR
  code, the phone scans it, the two prove they are near each other over Bluetooth, and the
  messages then go through a relay server on the internet that the phone picks.

## What Project B does today

`ContentBrowserClient::GetWebAuthenticationRequestDelegate` is not overridden, so content
uses its own `DefaultAuthenticatorRequestClientDelegate`. The registry row is `webauthn`
(`core/webfeatures/registry.json`): Mac `unknown`, Android `quiet`.

**Mac.** Content's C++ authenticator runs with no UI:

| Path | What happens | Why |
|---|---|---|
| USB security key, no PIN | Should work: the key blinks, a touch answers. The first account is chosen when there are several | `FidoDiscoveryFactory::Create` makes a HID discovery by default; `SelectAccount` takes the first |
| USB key with a PIN, or a site that needs user verification | Fails | `SupportsPIN()` is false |
| NFC | None | Chromium has no NFC transport on the Mac, and Macs have no NFC reader |
| Touch ID / the Mac's keychain | None | `CreatePlatformDiscoveries()` is empty and no `TouchIdAuthenticatorConfig`; it also needs a keychain access group, which needs a signing team (below) |
| iCloud Keychain passkeys | None | Needs a window handed to the discovery factory and the Apple entitlement below |
| Phone as key | None | No `set_cable_data` (QR key), and the app's Info.plist has no Bluetooth usage string, which content checks before any Bluetooth call |

So on most sites today the request waits silently until it times out.

**Android.** Content doesn't run the authenticator in C++ on Android: it asks the Java side for
`blink.mojom.Authenticator` (`RenderFrameHostImpl::GetWebAuthenticationService`). Project B
registers no Java implementation, so the call is rejected at once.

**On webauthn.io (0.2.97, 2026-11-19, no security key plugged in):**

- Mac: Register with the default options shows nothing at all. The page sits waiting, still
  so at 30 seconds, and the log has one FIDO line: hybrid off for want of the Bluetooth
  metadata. The person is never told there is anything to do.
- Android: Register fails at once with "No available authenticator supported any of the
  specified pubKeyCredParams algorithms" (the site's text for the rejection).

## What content gives an embedder, and what it leaves to us

**Given (in `content/` and `device/fido/`, no patches needed):**

- The whole protocol: CTAP1/CTAP2, PIN protocol, the USB HID transport, the hybrid transport
  (`device/fido/cable`: QR data, BLE advert, the encrypted tunnel), the Mac Touch ID
  authenticator (`device/fido/mac`), the iCloud Keychain bridge (`device/fido/mac/icloud_keychain*`),
  origin and RP ID checks, client data.
- `AuthenticatorRequestClientDelegate`: the hooks a UI needs. `RegisterActionCallbacks`
  (cancel, start over, chose an account), `OnTransportAvailabilityEnumerated` (what's there:
  USB, Bluetooth on or off, platform credentials), `CollectPIN`, `FinishCollectToken`,
  `OnRetryUserVerification`, `SelectAccount`, `DoesBlockRequestOnFailure` (to show an error
  instead of failing at once), `ConfigureDiscoveries` (where hybrid, the Touch ID config and
  the window are switched on), `CreatePlatformDiscoveries`.
- `WebAuthenticationDelegate`: policy. `SupportsResidentKeys`, `IsFocused`,
  `IsUserVerifyingPlatformAuthenticatorAvailableOverride`, `GetTouchIdAuthenticatorConfig`
  (Mac), `ShouldPermitIndividualAttestation`, the RP ID override (for our own pages only).
- On Android, `components/webauthn/android` (not `//chrome`): `AuthenticatorImpl` and the
  Credential Manager and Play Services FIDO calls, with a mode switch (`WebauthnModeProvider`,
  `BROWSER`). The WebView registers it in `AwInterfaceRegistrar`, which is the pattern we'd copy.

**Left to us:**

- Every piece of UI: "insert your key", "touch it", the PIN field with retries left, choosing
  an account, the QR code, "turn on Bluetooth", errors (wrong key, already registered, PIN
  blocked). The full browser layer's version is about 35,000 lines in `chrome/browser/webauthn`
  and 11,000 in its dialogs; most of it is its own password manager and its cloud passkey
  service, which we don't want. Ours is a request delegate in the engine that sends steps to
  Go, and a sheet in the shell.
- The hybrid QR key (a random secret we keep per profile) and the network context for the
  tunnel.
- On the Mac: the signing identity and entitlements.
- On Android: Google's approval of the app.

## Platform rules

**Mac.**

- USB HID needs no entitlement: the app isn't sandboxed and doesn't use the hardened runtime.
- Phone as key needs `NSBluetoothAlwaysUsageDescription` in Info.plist and the person's yes
  to the Bluetooth prompt. Content refuses hybrid when the responsible process lacks it, and
  a run started from a terminal counts as the terminal's.
- Touch ID passkeys stored by the browser need a keychain access group
  (`<TeamID>.<bundle id>.webauthn`) in `keychain-access-groups`, and so a team ID.
- iCloud Keychain passkeys for any site need Apple's managed entitlement
  `com.apple.developer.web-browser.public-key-credential`, asked for by the account holder of
  an Apple Developer Program team, granted by Apple, carried in a provisioning profile
  ([Apple forum](https://developer.apple.com/forums/thread/852550)).
- Project B is signed by `tools/package.sh` with its own certificate (rcodesign, no team ID),
  so neither of the last two is possible today. Both need a paid team (Developer ID
  certificate) and a provisioning profile in the build; rcodesign can sign with both.

**Android.**

- Credential Manager (`android.credentials`, Android 14+) lets a browser set the page's
  origin on a request (`setOrigin`, permission `CREDENTIAL_MANAGER_SET_ORIGIN`). The provider
  then decides whether it trusts the browser: Google Password Manager answers only browsers on
  its privileged list, by package name and signing certificate, requested by
  [a form](https://developer.android.com/identity/sign-in/privileged-apps). Other providers
  (third-party password managers) keep lists of their own.
- Play Services FIDO (`Fido2PrivilegedApiClient`), which also carries USB and NFC security
  keys, is likewise allowlisted, with no published process.
- Digital Asset Links runs the other way: a site's `/.well-known/assetlinks.json` names the
  apps allowed to use its passkeys as themselves. That is for native apps, not for a
  browser; a browser's identity is its entry on the privileged lists.
- So without Google's yes, Google's own services answer nothing on Android. The list entry is
  bound to the signing key, which stays fixed (the kosh). What works without them is in
  [the newer part](#the-phone-and-linux-2026-12-17).

## Options

| | What | Works for | Needs anyone's permission | Effort |
|---|---|---|---|---|
| A | Mac: our request delegate and a shell sheet: insert and touch, PIN, choose an account, errors | USB security keys | No | 3 to 4 days |
| B | Mac: phone as key on top of A: QR in the sheet, Bluetooth string and prompt | Any phone's passkeys (Android or iPhone) | No | 2 to 3 days |
| C | Mac: Touch ID and iCloud Keychain passkeys | The Mac's own passkeys | A paid Apple team and Apple's grant; the signing pipeline changes | 2 to 3 days of code, weeks of waiting |
| D | Android: register `components/webauthn/android` in BROWSER mode | Google Password Manager, security keys over USB and NFC, other providers | Google's privileged list; others' lists | 3 to 5 days, after approval |
| E | Our own passkeys: an authenticator inside the engine, keys in the profile sealed by the data key, unlocked by Touch ID or the screen lock, synced like the rest | Every site, on both platforms | No | 2 weeks or more |

Notes:

- A and B give the Mac security keys and phone passkeys with no one's permission. With B
  most people's passkeys (held on their phone) work on the Mac.
- C and D are forms to file now, as they cost nothing and take weeks; the code waits for the
  answer.
- E is the only route on Android that needs no one, but it replaces neither the person's
  existing passkeys (those are in their phone's password manager) nor security keys on Android
  (that needs our own USB and NFC CTAP code, another 1 to 2 weeks). It sits next to the
  passwords work and sync, and is a separate discussion.
- Testing: the DevTools protocol's virtual authenticator (`WebAuthn.addVirtualAuthenticator`)
  drives A's whole UI in the e2e tests without hardware; a real key and a phone are checked
  by hand once.

## The phone and Linux, 2026-12-17

Sudipta: "project b should be able to scan qr and provide passkeys support for say google login
second factor via security keys". Four questions, read against Chromium 160.0.8195.19, main at
6f4e158c8 and the sources linked. Nothing here has been built or tried on a device; what that
leaves unproved is listed at the end.

**Decided, Sudipta, 2026-12-17:** "donot want to go the google forms route.. i just want our
paskeys to be usable via scan qr". So part 3, scanning a computer's QR code (3a), comes now, with
Google's relay and no Google form; its design is in
[passkeys.md](../passkeys.md#a-computers-qr-code-scanned-on-android). **Later:** security keys on
Android (1) and a phone as key on Linux, which needs Bluetooth (4). The recommendation below is
from before this.

### In short

| | Can it be done with no one's permission? | Recommended |
|---|---|---|
| 1. A USB or NFC security key on Android | Yes | Build it, first |
| 2. Project B on Android showing a QR code, another phone signing | Yes | Last: small once 1 is there, but few need it |
| 3. Project B on Android scanning a computer's QR code, and signing with our passkeys | Yes. Several apps do it today | Build it, second |
| 4. Linux: a QR code, and security keys | Yes, each for a wider Flatpak permission | The QR code now; keys for those who turn them on |
| Google's approval (option D) | No | Ask now: it costs a form, and only it opens the phone's own passkeys |

**One piece of work carries 1, 2 and 3:** building Chromium's own security key code for Android,
which Chromium leaves out of its Android build (below, "The code to use").

### 1. Security keys on Android

**A key doesn't know who is asking.** Android's allowlists belong to Google Play Services and to
each password manager, not to the key. An app that opens the key itself, over
[USB host](https://developer.android.com/develop/connectivity/usb/host) or NFC's `IsoDep`, forms the
client data with the page's origin, as a browser does on a computer. `Passkeys.java` already does
that part, and the RP ID check with it, for our own passkeys.

**It is done today:**

- [Authnkey](https://github.com/mimi89999/authnkey) (MIT): an Android passkey provider for
  security keys over NFC and USB, with PIN and accounts, speaking CTAP2 itself, "No Google Play
  Services required".
- [microG](https://github.com/microg/GmsCore/tree/master/play-services-fido) (Apache 2.0): its
  replacement for Play Services has USB, NFC and QR code code of its own.
- [Yubico's Android library](https://github.com/Yubico/yubikit-android) (Apache 2.0).

**What other browsers do on Android:** they go through Google.

| Browser | How |
|---|---|
| Chrome, Brave, Vivaldi, Samsung Internet, DuckDuckGo, Opera, Edge | On [Google's published list](https://www.gstatic.com/gpm-passkeys-privileged-apps/apps.json) (74 packages on 2026-12-17). Chromium's Android code hands the whole request to Play Services and Credential Manager. That the closed ones use nothing else is inferred from the list, not read in their code |
| Firefox | Play Services' `Fido2PrivilegedApiClient`, and Credential Manager. [Doing it without Google](https://bugzilla.mozilla.org/show_bug.cgi?id=1678045) is an open request |
| Vanadium (GrapheneOS) | On the list; [its own implementation](https://github.com/GrapheneOS/Vanadium/issues/61) has been asked for since 2020. A developer there called USB, NFC and Bluetooth "a huge amount of work" |

We found no browser that ships its own. Ours would be unusual, not unproven, as the apps above show.

**Google's second factor.** [Google's help](https://support.google.com/accounts/answer/6103523)
takes any FIDO1 or FIDO2 key as a second step. Two things of ours stand in the way today:

- `Passkeys.java` refuses a request for a key apart from the device, and ignores the `appid`
  extension. Keys added to an account in the FIDO1 days answer only to Google's old app ID
  (`https://www.gstatic.com/securitykey/origins.json`), which Chromium lets google.com pages use
  (`ValidateAppIdExtension`). We need the same rule.
- Google's page may offer a key only to browsers it knows on Android. Not known, and only his
  account can tell. On Linux it does offer one to a browser on no list
  ([Ladybird](https://github.com/LadybirdBrowser/ladybird/issues/18611), 2026-12-15).

**What the person meets:** the Mac's card with a phone's words, "Plug in your security key, or hold
it to the back of your phone". For USB, Android asks once each time the key is plugged in. NFC asks
nothing. A key with a PIN needs two taps over NFC, one before the PIN and one after.

**Android 17's new `HidManager`** (Chromium uses it for WebHID) isn't the way: it needs the
[`ACCESS_HID`](https://developer.android.com/reference/android/hardware/hid/HidManager) permission,
and is missing on every older phone. USB host covers all we support.

**The cost in safety:** the origin check that Google would do a second time is ours alone, with the
check in Chromium we already call. The key's PIN passes through the app, as on the Mac: never in
the log, the timeline or a shell's state. No new permission for USB; `NFC` for NFC, which Android
grants without asking.

### Google's approval (option D)

- **It is still the only way to the phone's own passkeys** in Google Password Manager, and to keys
  through Play Services. Without it Play Services refuses by package and certificate; a browser's
  developer printed [both refusals](https://github.com/sk2andy/candy-browser/issues/344) in
  November 2026.
- **Not the only gate.** Other password managers keep lists of their own, many built from Google's.
  Bitwarden adds [a community list](https://github.com/bitwarden/android/tree/main/app/src/main/assets)
  with small browsers on it (Cromite, IronFox). Authnkey answers any browser.
- **How to ask:** [a form](https://developer.android.com/identity/sign-in/privileged-apps). Google
  states no time there.
- **How long it takes,** from two who asked:
  [Waterfox](https://github.com/BrowserWorks/waterfox-android/issues/195) applied on 2026-02-21,
  heard nothing for months, and was approved on 2026-06-27: four months. It was on the list by
  early July. Candy was told "within 10 business days" on 2026-11-05; its issue shows no answer yet.
- **Small projects do get in:** Helium, published from one person's GitHub account, reached
  Bitwarden's copy of the list on 2026-10-06.
- The entry is for a package and its certificates. Someone found Waterfox's own APK refused while
  its Play Store one worked.

### 2. Project B on Android showing the QR code

The other way round from 3: a page on this phone, signed in to with another phone's passkey.

- Chromium's side is `device/fido/cable`: the QR code, the Bluetooth listening, the encrypted tunnel.
  Its handshake already builds for Android; the part that listens and connects
  (`v2_discovery.cc`, `fido_tunnel_device.cc`) doesn't, but has nothing in it that Android lacks:
  it listens through `device/bluetooth`, which has an Android side that reads the adverts' data.
- The relay server is the other phone's choice: it names it in its Bluetooth advert, and we connect
  there. No Play Services, no approval.
- **Cost:** Android 12 and later ask for "Nearby devices"; Android 10 and 11 ask for location, and
  want it switched on, only to listen for Bluetooth. A page still gets no Web Bluetooth.
- **Worth:** low. It needs a second phone beside the first. On a phone, our own passkeys and a key
  cover most of it.

### 3. Project B on Android scanning a computer's QR code

A computer's browser shows a passkey QR code; Project B scans it, checks the person, and signs with
a passkey of ours. Our passkeys then work on any computer, with Project B not installed on it.

**Possible for an app that isn't the system: yes, two ways.**

**3a. Our own scanner and our own answer.** The app reads the code, connects to a relay server,
sends a Bluetooth advert to prove it is near, and answers. No approval anywhere in it.

- [Keyguard](https://github.com/AChep/keyguard-app/blob/master/feature/passkey-hybrid-android/README.md)
  (a Bitwarden and KeePass app) shipped it on 2026-11-09, for signing in and for saving new passkeys.
- [PassKeyChain](https://github.com/rsnel/passkeychain) does it in about 1,000 lines, tried against
  Microsoft's sign-in. microG does it too.
- Chromium has this side as well, `device/fido/cable/v2_authenticator.cc`, 1,012 lines, marked for
  tests only now.
- We already have the rest: ZXing's scanner screen (`System.ScanCode`, for the sync backup code),
  and `core/passkeys`' Make and Sign, which check the person.

**3b. As one of Android's passkey providers** (`CredentialProviderService`,
[Android 14 and later](https://developer.android.com/identity/sign-in/credential-provider)). Being a
provider needs no approval either. The phone's camera scans the code, Play Services does the rest
and may offer our passkeys. Whether it does is contradicted:

| Says yes | Says no |
|---|---|
| OneKeePass's developer [saw the app offered](https://github.com/OneKeePass/mobile/issues/66) after a scan (2026-10) | microG's [request](https://github.com/microg/GmsCore/issues/3698) says Play Services doesn't, for 1Password, Bitwarden and Proton Pass (2026-08) |
| A [Keyguard bug](https://github.com/AChep/keyguard-app/issues/1140) has Play Services' scan opening Keyguard's unlock (2025-12) | A [Bitwarden request](https://community.bitwarden.com/t/103610) says it varies by phone (2026-11) |

So 1Password, Bitwarden and Proton Pass have only 3b; we found no scanner of their own in any of
them. 3b also puts our passkeys in Chrome and every other app on the phone. That makes Project B the
phone's password manager, which is a bigger question than this one, and his to ask for.

**The relay servers.** The two browsers know by number are Google's `cable.ua5v.com` and Apple's
`cable.auth.com`.

- Nothing we found says who may use Google's. Keyguard, microG and PassKeyChain use it, unasked.
  Authnkey's author [held back](https://github.com/mimi89999/authnkey/issues/57) partly for that.
- The relay sees the two network addresses and the time. What passes is encrypted end to end.
- Google could shut others out. The way round is in the protocol: numbers 256 to 65535 each stand for a
  computed domain name (`tunnelserver::DecodeDomain`), so anyone can register one and run a relay
  that today's browsers will find. Keyguard runs number 273. A relay is small: it joins two
  WebSockets.

**Safety.** The phone can't see the page's origin: the computer's browser vouches for it. So:

- Always send the Bluetooth advert, which stops someone far away from tricking the person into
  scanning a code for the attacker's own sign-in.
- Always name the site and ask, then check the person, for every use.
- Start only from a scan inside Project B, never from a link in a page.
- A computer the person doesn't trust can ask for any site, as with any phone and any key.

**Cost:** "Nearby devices" on Android 12 and later, for the advert; nothing to ask on 10 and 11.

### 4. Linux

**Today, from reading the code and the Flatpak's permissions:** our own passkeys work. The card
also says to plug in a security key, and waits for ever, as the Flatpak can't see one. With no
Bluetooth permission a phone can't work either, and the card's Bluetooth words speak of "this
Mac". That is a bug to fix whatever we choose here.

The engine needs nothing new: Linux builds the same key and QR code code as the Mac. Only the
Flatpak stops it.

| | What | Gives | Costs |
|---|---|---|---|
| L1 | `--system-talk-name=org.bluez` | A phone's passkey by QR code | The app can see and control the computer's Bluetooth |
| L2 | `--device=all` | Security keys | Every device the person's login can open, the camera among them, with no portal asking |
| L3 | L2 left to the person: the card says how to turn it on (`flatpak override --user --device=all`, or Flatseal) | The same, for those who have a key | One command, once |
| L4 | The Credential portal | Keys and phones, with no permission | Not ready, below |

- Chrome's and Chromium's Flathub packages have
  [both L1 and L2](https://github.com/flathub/com.google.Chrome/blob/master/com.google.Chrome.yaml).
- Flatpak has no narrower permission for keys.
  [Ladybird's report](https://github.com/LadybirdBrowser/ladybird/issues/18611) tried `--device=usb`
  and the smart card socket: neither shows a key, `--device=all` does.
- **The portal is coming:** it was
  [merged into xdg-desktop-portal](https://github.com/flatpak/xdg-desktop-portal/pull/1889) on
  2026-11-06, as experimental. It isn't in a release (1.22.2, 2026-12-16, has no mention of it), and
  needs a service behind it, [credentialsd](https://github.com/linux-credentials/credentialsd) 0.4.0,
  which comes as packages of its own for Fedora and openSUSE. Chromium 160 doesn't use it.

### The code to use

| | What | For | Against |
|---|---|---|---|
| F1 | Chromium's `device/fido`, built for Android by our own GN target that lists its files | The code our Mac and Linux run. Does 1, 2 and 3: keys, PIN, FIDO1 keys, both ends of the QR code. No new library and no patch | Unproved: Chromium doesn't build it for Android. To watch at each Chromium upgrade. No NFC, which we add |
| F2 | Yubico's library 3.3.0, in Java | Kept up by a key maker. USB and NFC both there. Other makers' keys too, with its filter changed | Does 1 only. Expects the app to handle `appid` |
| F3 | [telesma-app/ctap](https://github.com/telesma-app/ctap), in Go (Apache 2.0) | Fits the core; takes a transport of ours | Does 1 only. One author, 15 stars, its API still changing |
| F4 | Code of our own, after Authnkey or microG | | We'd own a security protocol that others keep up |

**F1.** Why it looks sound: the sources Android leaves out are one `if (!is_android)` in
`device/fido/BUILD.gn`, with the comment "Android implementation of FIDO is delegated to GMSCore",
and none of those files has an Android case in it. Our target would list them, as `//device/fido`
doesn't on Android. What we write around it:

- USB: Chromium's `HidManager` interface over Android's USB host, handed to
  `FidoHidDiscovery::SetHidManagerBinder`.
- NFC: a `FidoDevice` over `IsoDep`.
- The card: content's request delegate isn't built on Android, so `Passkeys.java`'s request drives
  Chromium's request handlers, and sends the same steps to Go as the Mac does. Go and the shells
  keep their cards, with words for a phone.

**If F1 doesn't build cleanly, F2 for the keys,** and 3 from Keyguard's or PassKeyChain's
example (their licences don't let us copy: one is its own, the other GPL 3.0).

### Effort

Writing time is mine, at about 12 tokens a line and three times the final size for rework and
tests. Android builds, emulator runs, the gate and trying it by hand come on top of it, and will
take longer than the writing.

| Step | Size, with tests | Writing |
|---|---|---|
| 0. Does F1 build for Android | About 150 lines | 1 minute |
| 1. Keys over USB and NFC | About 2,500 lines | 13 minutes |
| 3a. Scan a computer's QR code | About 1,500 lines | 8 minutes |
| 3b. Android's passkey provider | About 1,000 lines | 5 minutes |
| 2. Show a QR code on Android | About 500 lines | 3 minutes |
| 4. Linux, L1 and L3 | About 200 lines | 1 minute |

### Recommended

1. **Send Google's form now.** Nothing we build replaces what it opens, and it may take months.
2. **Step 0, then keys on Android** (1, with F1). It is what he asked for, and needs no one.
3. **Then scan a computer's QR code** (3a), with Google's relay first, as the others do. Our own
   relay if Google shuts us out, or if he'd rather Google not see the connection.
4. **Linux: L1 and L3,** with the card's words put right. Move to the portal when desktops have it.
5. **Later, if wanted:** 2, then 3b as a decision of its own.

### Not known until tried

- How much F1 adds to the APK. That it builds was tried 2026-12-17, for the phone's side of a QR
  code: `v2_authenticator.cc` and the 13 files it needs that Chromium leaves out of its Android
  build compile and link into an arm64 Android library, with no change to Chromium. Nothing has
  been run on a phone.
- Whether Google's sign-in page offers a security key to Project B on Android.
- Keys by hand: his phone with a USB-C key and an NFC key, with and without a PIN, one of them from
  the FIDO1 days. Emulators have neither; a virtual key can drive the cards there.
- 3a by hand, with Chrome, Safari and Windows on the other end, and what Samsung's camera does with
  such a code.
- L1 and L2 in our own Flatpak with a real key and phone. A VM needs them passed through.
- The CTAP 2.3 text: the FIDO Alliance's site refused the automated fetch, so the protocol here is
  as Chromium, microG and Keyguard implement it.
