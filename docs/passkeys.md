# Passkeys and security keys

How a page's passkey request (`navigator.credentials.create` and `.get` with `publicKey`)
reaches the person. The research behind it, with the options not taken yet, is in
[research/webauthn.md](research/webauthn.md).

## Decisions

- 2026-11-19, Sudipta, on the research's options: "do what you said". So: the Mac gets the
  security key steps (insert and touch, PIN, choose an account, errors) and phone as key
  (a QR code and Bluetooth) now. Touch ID and the Mac's keychain, iCloud Keychain, Android,
  and our own synced passkeys wait (research, options C, D and E).
- 2026-11-19, the ux review of this page, applied below: each step takes the keyboard (its
  first field, else its primary button, else Cancel); a PIN's errors sit under its field;
  one primary button, on the right, and none on the steps that only wait; the words, the
  account rows and the QR code's tile as they now read here; `example.com` in examples.
- 2026-11-19, Sudipta: our own passkeys, as part of the password manager, "stored locally and
  synced", unlocked per use by whatever the device has (Touch ID or the Mac password; a
  fingerprint, face or the screen lock on Android). The key stays in core, which signs; the
  engine checks the person was just verified, in one place, right before asking. The design
  is still to come, after the password manager's logins store.
- 2026-11-19, Sudipta: no Apple developer team for now. So option C is off, and our own
  passkeys use neither Apple's platform authenticator nor a keychain access group.
- 2026-11-19, Sudipta, yes to an AAGUID of our own. Project B's passkeys carry
  `81dc8063-9ac3-4b1f-ab00-9e8795c47c60`, fixed for good (sites name the provider by it),
  with no attestation.

- 2026-11-19, Sudipta, on the design of our own passkeys below: "yes build it and lets build it
  together". So: the whole design; on the Mac a site's "create a passkey" saves in Project B,
  with a security key or a phone one press away; a Passkeys row under Privacy in Settings; and
  passkeys in a sign-in field's list come later, with saved logins' fill.

## What it covers

| | Mac | Linux | Android |
|---|---|---|---|
| Passkeys saved in Project B, synced ([Our own passkeys](#our-own-passkeys)) | Yes | Yes | Yes |
| USB security key, with or without a PIN | Yes | No (the Flatpak can't see one) | No |
| A phone's passkey, by QR code and Bluetooth | Yes | No (the Flatpak has no Bluetooth) | No |
| A passkey saved in Project B, used on a computer by its QR code ([below](#a-computers-qr-code-scanned-on-android)) | | | Yes |
| Touch ID, the Mac's keychain, iCloud Keychain | No (needs an Apple team) | | |
| The phone's own passkeys | | | No (needs the system's approval of the app) |

## Limitations

- **On Android, only passkeys saved in Project B.** No security key, and none of the passkeys
  in the phone's password manager: a request that wants a key apart from the device is
  refused at once. Android answers a browser's request for another
  site only through Credential Manager or Play Services FIDO, and the providers behind them
  (Google Password Manager, other password managers) answer only browsers on their
  privileged lists, by package name and signing key. USB and NFC security keys go through
  the same gate. Project B (`dev.projectb.browser`) isn't on those lists. Lifting it: Google's
  approval, then registering content's `components/webauthn/android` in `BROWSER` mode
  (research, option D, 3 to 5 days).
- **No Touch ID, Mac keychain or iCloud Keychain passkeys on the Mac.** They need a signing
  team and Apple's browser entitlement; Project B signs with its own certificate and has no
  team, nor plans one (option C is off). A Mac signs in with a security key or a phone, and
  later with our own passkeys.
- **On Linux, only passkeys saved in Project B.** A security key is a `/dev/hidraw` device, which
  a Flatpak has only with all devices, the camera among them, and a phone needs the desktop's
  Bluetooth service; our manifest asks for neither (the ways there:
  `docs/research/webauthn.md`). A person who gives the app all devices (`flatpak override --user
  --device=all io.github.sudiptadeb.project-b`) has security keys as on the Mac. What the card
  says otherwise is [below](#where-no-key-or-phone-can-be-reached).
- **Phone as key needs the app opened from Finder** (or `open`): started from a terminal,
  the terminal is the responsible app, content keeps Bluetooth off, and Use a phone isn't
  offered.

## How it flows

Like a page's other dialogs ([daily-driver.md](daily-driver.md)): the engine tells Go, Go words
it and sends it to every shell, the shell draws it over the active tab's page and sends back
what the person did, and Go tells the engine.

- **Engine** (`engine/browser/passkeys.{h,cc}`, Mac only): `PasskeyRequest`, our
  `AuthenticatorRequestClientDelegate`, from
  `ContentBrowserClient::GetWebAuthenticationRequestDelegate`. One request per call. It fires
  `PB_EVENT_DIALOG_OPENED` with kind `PB_DIALOG_PASSKEY` (its message the site's RP ID) and
  then `PB_EVENT_PASSKEY_STEP` with the `key` step when content has found what there is to
  use, `PB_EVENT_PASSKEY_STEP` again each time what the person must do changes, and
  `PB_EVENT_DIALOG_CLOSED` when the request ends any way: content drops the delegate. The id
  comes from the same counter as the other dialogs. Go answers with one new call,
  `answer_passkey(id, action, text)`. `PasskeyPolicy`, our `WebAuthenticationDelegate`,
  allows keys that remember their accounts (`SupportsResidentKeys`), which content refuses
  by default.
- **Observing.** Content tells a delegate nothing of what there is to use, of a PIN or of a
  touch unless the delegate makes itself the request handler's observer in `StartObserving`
  (`FidoRequestHandlerBase::SetObserver`). Ours does, for a request with a card. Each step
  sent is on the timeline as `passkey.step` with its name, and a request with no card as
  `passkey.quiet`.
- **Which requests get a card.** Only one content asks a modal UI for
  (`UIPresentation::kModal`), from a tab. A sign-in field's passkey list (conditional
  mediation), an immediate request, and a test's virtual key with its UI off tell Go
  nothing and go as content's own delegate would: no PIN, the first account.
- **Go** (`core/app/passkeys.go`): keeps the request as a page dialog of kind `passkey`,
  replaced in place at each step, with the words and buttons for the step. It shows from its
  first step. It turns the phone's link into a QR code for the shells.
- **Shell** (`shell/src/ui/PasskeyCard.vue` inside `PageDialog.vue`, and
  `PasskeyCard.svelte` for the Svelte shells; what they share is `shell/src/ui/passkey.js`):
  draws the step and answers with `answerPasskey {id, action, text}`. A shell that doesn't
  know the kind shows the title and words; its `answerDialog` with no cancels the request.
- **Mock engine** (`core/mockengine/passkeys.go`): plays a request's steps, so the shell and
  Go are tested without Chromium. `/mock/fire` kind `passkey` (`create` or `get`, `nophone`
  after it for no phone as key) starts one, and `passkeyStep` (a step's name and what it
  carries, or `end`) brings the newest to a step; `passkeyAnswers` in `/mock/regions` is what
  Go told the engine.

### A step, engine to Go

`PB_EVENT_PASSKEY_STEP`: the id, the step's name, and a JSON object with what the step
carries. The engine's own vocabulary stays in the engine: Go gets these names only.

| Step | When | Carries |
|---|---|---|
| `key` | The request starts (`OnTransportAvailabilityEnumerated`), after Use a security key, and after Try again | `request`: `create` or `get`; `site`: the RP ID; `phone`: whether phone as key is there |
| `pin` | The key asks for its PIN (`CollectPIN`) | `reason`: `enter`, `set` or `change`; `error`: `""`, `wrong`, `uv-locked`, or for a new PIN the key's rules refuse `short`, `invalid` or `same`; `attempts` left; `minLength` |
| `touch` | The PIN was taken and the key wants a touch (`FinishCollectToken`), or a fingerprint retry (`OnRetryUserVerification`) | `attempts` for a fingerprint retry |
| `account` | More than one account for this site on the key (`SelectAccount`); one is taken without asking | `accounts`: `[{name, displayName}]` |
| `phone` | After Use a phone, and when Bluetooth changes while it shows | `link`: the `FIDO:/` text for the QR code; `bluetooth`: `on`, `off` or `denied`; `canTurnOn` |
| `phoneBusy` | The phone has the request (the first of the hybrid tunnel's events) | |
| `error` | A failure content lets us show (`DoesBlockRequestOnFailure` returns true) | `reason`: `timeout`, `not-registered`, `already-registered`, `pin-soft-blocked`, `pin-hard-blocked`, `key-removed`, `no-passkey-support`, `no-uv`, `no-large-blob`, `no-algorithm`, `full`, `phone-failed`, `other` |

`kUserConsentDenied`, `kWinUserCancelled`, `kNoPasskeys` and the enclave reasons don't block:
the request ends and the page hears `NotAllowedError`, as the person meant. Nor does any
failure once a phone is ready for the request: the person most likely said no on the phone.

A key that offers to add a fingerprint during the request (`StartBioEnrollment`) is told to
go on without: that is its maker's app's work.

### An answer, Go to engine

`answer_passkey(id, action, text)`:

| Action | Text | Does |
|---|---|---|
| `cancel` | | Ends the request; the page hears `NotAllowedError`, or after an error step that error |
| `pin` | The PIN, or for `set` and `change` the new PIN | `provide_pin_cb` |
| `account` | The index | The chosen response to `SelectAccount` |
| `phone` | | Shows the `phone` step; the first time, macOS asks for Bluetooth first (`request_ble_permission_callback`) and the step follows its answer |
| `key` | | Back to the `key` step |
| `bluetoothOn` | | `bluetooth_adapter_power_on_callback` |
| `bluetoothSettings` | | Opens System Settings at Privacy & Security, Bluetooth |
| `retry` | | `start_over_callback`, from an error; the `key` step follows |

For `change` content asks only for the new PIN: the key has just taken the current one at
an `enter` step, and content keeps it for the change. A PIN never goes to the timeline, the
log or the shell's state.

## The steps, as the person sees them

One card over the active tab's page, the design system's dialog, as a page's other dialogs;
the tabs and the toolbar still work. The site's host is in bold, as a sign-in's is. Go words
every step; the shell only draws. Each step takes the keyboard: its first field, else its
primary button, else Cancel. There is one primary button at most, on the right; the steps
that only wait (`key`, `touch`, `phone`, `phoneBusy`, `account`) have none, and Cancel is on
the right. The way to the other kind of key (Use a phone, Use a security key) is a quiet text
button on the left. Escape is Cancel.

Each step takes no press in its first half second (`sdk/question.js`, `Wait.kt`), as a site's
other questions. Escape and the back key work at once.

| Step | Title | Words | Controls |
|---|---|---|---|
| `key`, create | Create a passkey | **example.com** wants to save a passkey on your security key. Plug it in and touch it. | Use a phone (when there); Cancel |
| `key`, get | Sign in with a passkey | **example.com** wants you to sign in with your security key. Plug it in and touch it. | Use a phone (when there); Cancel |
| `pin`, enter | Enter your security key's PIN | | PIN; Cancel, Next |
| `pin`, set | Set a PIN for your security key | **example.com** needs your key to have a PIN. At least 4 characters. | PIN, Confirm PIN; Cancel, Set PIN |
| `pin`, change | Change your security key's PIN | Your key needs a new PIN before it can be used. | New PIN, Confirm new PIN; Cancel, Change PIN |
| `touch` | Touch your security key | Touch your security key again to finish. After a fingerprint that didn't match: That fingerprint didn't match. Touch your security key again. 2 tries left. | Cancel |
| `account` | Choose an account | Your security key has 3 accounts for **example.com**. | One row per account; Cancel |
| `phone` | Use your phone | Scan this code with your phone's camera. | The QR code; a Bluetooth line when it isn't on; Use a security key; Cancel |
| `phoneBusy` | Check your phone | Follow the steps on your phone. | Cancel |
| `error` | (per reason, below) | | Close, Try again (where it can help); Close alone otherwise, the primary |

**A PIN's fields** are password fields, each with its label above it, as a sign-in's. What
is wrong shows under the field, in `.text-field-error`, never in the words, and typing in
the field takes it away:

| When | Under which field | Words |
|---|---|---|
| The key refused the PIN (`wrong`) | PIN, empty again | Wrong PIN. 3 tries left. (Wrong PIN. 1 try left before the key locks., at one) |
| The key's fingerprint reader locked (`uv-locked`) | PIN | Too many fingerprint tries. Enter your PIN instead. |
| Next or Enter with fewer than `minLength` characters | The first | At least 4 characters (the key's own minimum) |
| The two differ | The confirmation | The PINs don't match |
| The key's rules refuse a new PIN (`invalid`, `same`) | The first | A PIN can't have those characters. The new PIN must be different from your current one. |

The primary button is always on; Enter presses it. With something wrong nothing is sent,
and the keyboard goes to the field it is under.

**The accounts** sit in a card of their own, 16px under the words: a `--line` hairline round
it, radius 6, and a hairline between rows. Each row is a button, the card's full width and
48px high, with padding 8px 12px: the display name, with the name under it as `.secondary`,
or the name alone when there is no display name, or "No name" in `--muted` when the key has
neither. Each is one line, cut with an ellipsis, the whole in the tooltip. Hover is
`--accent-tint`, focus `--focus-ring-inset`. Past about five rows the list scrolls inside
the card, Cancel still in view.

**Bluetooth**, 12px under the code, its button on the same row; nothing when it is on. Off
and `canTurnOn`: "Bluetooth is off." with Turn on Bluetooth, a normal text button at 13px,
centred on the row. Off otherwise: "Turn on
Bluetooth on this Mac.", "this computer" on Linux. `denied`: "Project B can't use Bluetooth. Allow it in System
Settings › Privacy & Security › Bluetooth." with Open System Settings, which the engine
opens.

Errors:

| Reason | Title | Words | Try again |
|---|---|---|---|
| `timeout` | That took too long | **example.com** stopped waiting. Try again when your key or phone is ready. | Yes |
| `not-registered` | No passkey on this key | This security key has no passkey for **example.com**. Try another key or a phone. | Yes |
| `already-registered` | Already saved | This security key already has a passkey for **example.com**. | No |
| `pin-soft-blocked` | Too many wrong PINs | Unplug your security key, plug it in again, and try again. | Yes |
| `pin-hard-blocked` | Your security key is locked | Too many wrong PINs. The key has to be reset before it can be used again, which erases its passkeys. | No |
| `key-removed` | Your security key was unplugged | Plug it in and try again. | Yes |
| `no-passkey-support`, `no-uv`, `no-large-blob`, `no-algorithm` | Use another key | This security key can't do what **example.com** asks. Try another key or a phone. | Yes |
| `full` | Your security key is full | It has no room for another passkey. Remove one with the key maker's app, or use another key. | No |
| `phone-failed` | Couldn't reach your phone | Make sure Bluetooth is on for this Mac (on Linux, this computer) and your phone, and try again. | Yes |
| `other` | Something went wrong | The request didn't finish. | Yes |
| `no-key-create`, Go's own | Can't use a security key | **example.com** wants a security key or phone for this passkey. Project B can't reach either on Linux. Close, then choose another way. | No |
| `no-key-get`, Go's own | No passkey for this site | Project B has no passkey saved for **example.com**, and can't reach a security key or phone on Linux. Close, then sign in another way. | No |

### Where no key or phone can be reached

The engine looks for a security key whether or not one could ever be seen, so its `key` step
comes in the Flatpak too, and the card used to say "Plug it in and touch it" there until the
page gave up (2026-12-17, on 0.3.15). Go asks the system (`CanUseSecurityKey`: on Linux,
whether `/.flatpak-info` gives the app all devices), and with no phone either (`phone` false in
the step) shows neither:

- Save, the site's passkeys and the locked card stand without Use a security key or phone, as
  on a phone.
- A page that wants a key gets `no-key-create`, and a sign-in for a site with no passkey here
  `no-key-get`. Close ends the request as Cancel does. The person pressed a button on the page,
  so something answers, where a phone refuses at once.

## What Go sends a shell

A passkey request is one entry of `state.dialogs`, kind `passkey`: `title`, `message`,
`host` (the site, for the bold), `ok` (the primary button's label, `""` for none), `cancel`
(the button beside it, `""` for none), and `passkey`:

| Key | |
|---|---|
| `step` | The step's name |
| `seq` | Greater for each step sent: a shell starts the card afresh when it changes |
| `primary` | What the primary button sends: `pin`, `retry` or `cancel` |
| `other` | The quiet button on the left: `{label, action}` |
| `pin` | `{labels, error, minLength, short, mismatch}`: the fields' labels, the words under the first as the step starts, and the shell's own two errors |
| `accounts` | `[{title, secondary, unnamed}]`; a row sends `account` with its index |
| `code` | The QR code, a string of `0` and `1` for each row of modules |
| `bluetooth` | `{words, button: {label, action}}`, the line under the code |

## The QR code

The engine sends the phone's link as text (`FIDO:/` and digits, from
`device::cablev2::qr::Encode`); Go makes the code's modules (`rsc.io/qr`) and sends them to
the shell as rows of `0` and `1`, which the shell draws as an SVG with `role="img"` named
"QR code for your phone". No HTML crosses. The code is dark on a white tile whatever the
theme, never dimmed: 200px, centred, radius 4, its quiet zone of four modules inside the tile.

## Phone as key on the Mac

- `ConfigureDiscoveries` sets a fresh random QR key per request
  (`set_cable_data`), the tab's own network for the tunnel
  (`set_network_context_factory`: the asking frame's storage partition), and the event
  callback that tells us the phone has the request (`phoneBusy`). Phones aren't remembered
  between requests: each time is a new code.
- The app's Info.plist (`tools/package.sh`) gets `NSBluetoothAlwaysUsageDescription`:
  "Project B uses Bluetooth to check your phone is near when you sign in with a passkey on
  it." macOS asks the person the first time.
- Content turns hybrid off when the app isn't its own responsible process, as when started
  from a terminal; the `phone` flag in the `key` step is then false, and Use a phone isn't
  shown. Tests that need it start the app with `open`.

## Tests

- **Go and the mock** (`go test ./...` in `core/app/passkeys_test.go`, and
  `shell/e2e/passkeys.cjs` in `tools/test.sh mock`, on every desktop shell): every step's
  words and buttons, each answer reaching the engine, the request ending from the engine's
  side, another tab hiding the card and bringing it back, the QR modules, the keyboard's
  place at each step, the PIN field's errors, Escape, and a PIN leaving no trace.
- **Real engine**: the DevTools protocol's virtual authenticator
  (`WebAuthn.addVirtualAuthenticator`, CTAP2 over USB, with and without user verification)
  on a local test page: create, then get, through our steps; two accounts on one key to see
  the `account` step; an error (`already-registered`). The PIN step can't be driven by a
  virtual key; it is checked by hand with a real key. In the Flatpak the virtual key needs
  `flatpak run --device=all`, as a real one does.
- **By hand, once**: a real security key with a PIN, and an Android phone and an iPhone by
  QR code, on webauthn.io.
- The `webauthn` row of `core/webfeatures/registry.json` moves from `unknown` to what the Mac
  now gives, with its `why`.

## Our own passkeys

Passkeys that Project B makes and keeps itself, in the
password manager, on the Mac and on Android. The interface with the store, sync and Profile
Lock was agreed with the passwords session on 2026-11-19. The decisions above (stored locally
and synced, unlocked per use, no Apple team, our AAGUID) hold. One change from where it
started: the device check is the OS's work, so with 0.3.0's layers ([layers.md](layers.md)) it is
core's, through `core/system`, not the engine's; it is still in one place, right before each
make and sign.

### What the person gets

- A site's "create a passkey" saves it in Project B. On the Mac, a security key or a phone is
  one press away on the same card. On Android ours is the only way, as the system's passkey
  providers don't answer us ([Limitations](#limitations)).
- Signing in shows the site's passkeys in Project B as account rows. Choosing one asks for
  Touch ID or the Mac's password, or the phone's fingerprint, face or screen lock, and signs in.
- A passkey stays until you delete it in Settings. Saving another for the same account on a
  site keeps both: a sign-in lists both, together and the newer first, each row saying when
  it was made, as they read the same otherwise: "asha@example.com · Made 12 Nov", in
  Settings' Passkeys' words ("Made today", the year once it is another), with the time only
  when two of them were made on one day ("Made today, 20:15"). The accounts go by their
  newest passkey, the newest first.
- Each use asks again. Nothing is remembered between uses.
- With sync on, a passkey made on the Mac signs in on the phone, and back.

### The item: core/passkeys

A passkey is a row in the profile's store, table `passkeys`:

| Column | On disk | |
|---|---|---|
| `id` | plain | The credential ID, 16 random bytes |
| `rp_id` | plain | The site's RP ID, as the page asked |
| `created` | plain | When it was made |
| `user_handle` | sealed | The site's user handle |
| `user_name`, `display_name` | sealed | As the site gave them |
| `key` | sealed | The P-256 private key (ES256) |

The site stays plain and who you are on it is sealed, as for a saved login
([password-autofill.md](password-autofill.md)). Every seal binds the row's `id` and `rp_id`. The
signature count is always 0, as for any synced passkey. Our AAGUID is put in by the engine;
core keeps nothing for it.

The calls, each with a context the caller cancels, and `asked` saying a person asked for it:

| Call | Returns |
|---|---|
| `Count(rpID, allow)` | How many passkeys the site has, of the credential IDs `allow` names when it names any. Plain columns only: never asks for the key |
| `List(ctx, asked, rpID, allow)` | `[{id, userName, displayName, created}]`, every passkey of the site, the newest first |
| `Make(ctx, asked, rpID, user, exclude)` | The credential ID and the public key (COSE). It is kept beside any the site has here, for that user handle or another; one of the `exclude` IDs answers `ErrExcluded` |
| `Sign(ctx, asked, rpID, id, data)` | A DER ES256 signature of `data` and the user handle. A passkey signs only for its own site: another's answers `ErrNone` |
| `All(ctx, asked)`, `Delete(ctx, asked, id)`, `Total()` | Settings' list, its Delete, and its count, the count from the plain columns |

Each answers success, `ErrCancelled` (the context ended), `ErrLocked` (the person pressed
Cancel on Profile Lock's unlock Dialog), `ErrDenied` (the person said no to the device's check,
or didn't pass it), `ErrNoScreenLock` (the device has nothing to check the person with) or an
error. Make and Sign check the person themselves, right before they make or sign, through the
check they were made with, which the app gives them from `system.System`; there is no way to
sign without it.

**The authenticator data is Go's too** (`AssertionData`, `AttestedData`): the hash of the RP
ID, the flags (the person present and verified, the passkey able to sync, and synced when sync
is on now), a count of 0, and for a new passkey our AAGUID, its id and its COSE key. So the
Mac's C++ and Android's Java carry the same bytes and build none of their own, and Go's tests
hold them byte for byte.

- **Make deletes nothing** (2026-11-23, after Sudipta found his earlier passkeys for a site
  gone). A passkey is its credential ID, and only the person's Delete in Settings takes one
  away. Until then Make replaced the passkey of the same site and user handle, as WebAuthn's
  model of an authenticator has one per account (6.3.2) and as Apple's and Google's managers
  do. That lost passkeys a person still wanted, with nothing said, and the delete synced.
  What it costs: a passkey the site has since forgotten stays listed until the person
  deletes it; it is the older row, under the one that works.
- **Several for one account** are each a row: made here one after another, where the site
  names none to leave out, or on two devices while apart. All work at the site while it keeps
  their public keys. List has every one, the newest first; a sign-in's card puts one
  account's together (`ownOrder`) and has each of them say when it was made (`ownRows`,
  both in `core/app/passkeys_own.go`).
- **Settings' list** shows the account, which is sealed, so opening it is a person's call that
  raises the unlock Dialog when the profile is locked, and Delete sits behind the same unlock.

- **A profile key that doesn't open on this device** (a folder that came from another): List,
  All, Make and Sign answer `ErrNotHere` before the person is asked anything, and Count still
  counts. Save then says "Can't save a passkey here": "This profile was copied from another
  device, and its saved data only opens there. To start fresh here, set up sync again in
  Settings." Settings' list says "These passkeys were made on another device and only open
  there." A Linux keyring that gave no key is another thing, `keys.ErrKeyring`: the list
  says the keyring's line (docs/sync.md) with Learn more and Try again, and nothing is lost. Starting fresh deletes the passkeys with the old key (`keys.OnStartFresh`).
- **Sign asks nothing for a passkey that isn't here**: it looks the id up on the plain columns
  first, and answers `ErrNone`.
- **A row that doesn't open fails sync's run**, each time, and that is meant: reporting it gone
  would delete the passkey on every other device. Only a damaged row gets that far.

All use of the profile key is in one function of `core/passkeys`,
`sealed(ctx, asked, job)`. Today it is the store's `Wait` with `keys.Seal` and `keys.Open`. When
Profile Lock is built, the passwords session swaps its inside for the store's sealed job, which
waits on the unlock Dialog for a person's call and answers "locked" for any other. Until then a
profile is never locked, and `ErrLocked` is never answered.

**Sync.** A Mapping with Collection `passkeys`, the credential ID its key, the private part
every column in the clear, the credential ID among them, inside synckosh's sealing under the sync key. Read opens
the row and Write seals it, which is fine as sync stops while a profile is locked. A passkey
never changes once made, so Join takes the other when it is newer by `created`, and a delete
beats an older version, as sync's merger does already. Name is the `rp_id`, for Sync details, and the collection gets its words in Sync details'
maps (`SyncDetails.vue`: Passkeys, Passkey, passkeys), so a run reads "Passkey · example.com".

### The device check: core/system

`system.System`'s `VerifyPerson(check, answered) (cancel)`, answering verified, denied or no
screen lock, once, on the main thread, through `PBSystemPersonVerified(id, verdict)`. Each check
has a number of its own, not a `system.Question` that several callers share: one sheet names
one site, and must not answer for another.

- **Mac** (`platform_darwin.m`): LocalAuthentication's `LAPolicyDeviceOwnerAuthentication`,
  Touch ID, else the Mac's password, in macOS's own sheet. Its reason line reads "use a passkey
  for example.com" or "save a passkey for example.com" (macOS puts "Project B is trying to"
  before it). No team needed. A Mac with no password answers no screen lock.
- **Android** (`GoSystem.java`, with the activity it holds): BiometricPrompt titled "Use your
  passkey" or "Save your passkey" with the site under it, `setDeviceCredentialAllowed(true)` on
  Android 10 (our minimum), the `BIOMETRIC_STRONG | DEVICE_CREDENTIAL` authenticators from 11.
  No screen lock answers `ErrNoScreenLock`. The manifest asks for `USE_BIOMETRIC`: without it
  Android ends the app at the check.
- **Linux** has no check of the person a Flatpak can ask (`CanVerifyPerson` is false), and
  none is asked: Save saves and a passkey signs in at the press, as a saved password shows
  there (docs/passwords.md). Sudipta, 2026-11-25, chose this over our passkeys being off on
  Linux, and over keeping them only while sync is on behind the sync passphrase: a passphrase
  asked at use is a check of the person, but it seals nothing on this computer, where an
  administrator can read a passkey as they can a password. What stands before a passkey on
  Linux is the desktop's keyring, which keeps the device key and has the person unlock it
  when it is locked. The site is told the person was verified, as on a Mac after its
  password: on Linux what verified them is the login that opened their session and its
  keyring. A keyring that gave no key ends Save with the keyring's line. Settings' Passkeys
  says so on Linux, over the list: "Your keyring unlocks them, and nothing asks when one is
  used, so an administrator of this computer, or a program running as you, can read them."
  with Learn more, the help page `saved-on-linux`. A lock for the profile with a passphrase of its own would
  close them at rest, and is not built. The passphrase step that was built and set aside
  is on the local branch `passkeys-linux-passphrase`, for that lock's check.
- **Mock** (`core/mocksystem`): answers as the test says, and as Linux's, no screen lock at
  once, when told the OS has no check.

### The authenticator: the engine

The engine is the request's side, as layers has it: it hands the request to Go and Go's answer
back, and keeps no keys. It adds nothing to the ABI: a request of ours speaks through the
passkey request's own step and answer (`PB_EVENT_PASSKEY_STEP`, `answer_passkey`).

| Engine to Go, a step | Carries |
|---|---|
| `key`, as before, and with ours there | `own`: true; `only`: ours is the only way, as for a request that wants this device alone, and on a phone; `allow`: the credential IDs a sign-in allows |
| `ownMake`: the request reached ours, to make | `user`: `{id, name, displayName}`; `exclude`: the credential IDs the site already has |
| `ownSign`: the request reached ours, to sign | `clientDataHash` |

| Go to engine, an answer | Text |
|---|---|
| `own` | The person pressed Save or a passkey of theirs: content sends ours the request |
| `made` | `{credentialId, authData}` |
| `signed` | `{credentialId, authData, signature, userHandle}` |
| `ownFailed` | `excluded`, which the page hears as `InvalidStateError`; anything else as `NotAllowedError` |

Bytes are base64url with no padding.

- **Mac** (`engine/browser/passkeys.{h,cc}`): `OwnAuthenticator`, of the internal transport, in
  a discovery the request delegate's `CreatePlatformDiscoveries` returns, for a request with a
  card. `EmbedderControlsAuthenticatorDispatch` holds the request back from it until Go answers
  `own`. It makes content's response from Go's bytes, with attestation `none`, the passkey
  marked as one the person chose, so content asks for no account. `PasskeyPolicy`'s
  `IsUserVerifyingPlatformAuthenticatorAvailableOverride` says yes, so a page hears this device
  can keep a passkey. Content checks the origin against the RP ID before any authenticator sees
  the request, and a test's virtual keys take the place of every discovery, ours too.
- **Go** (`core/app/passkeys_own.go`): at a `key` step with `own`, Save for a make; for a
  sign-in `Count`, then `List` as nobody's call, and the rows, or the `key` step when the site
  has none here. Use a security key or phone shows the engine's `key` step, which waited all
  along, and tells the engine nothing. At `ownMake` and `ownSign` it takes the card off the
  shells' list, runs Make or Sign off the main thread, and answers. A failure the person should
  read (already saved, no screen lock) is a card of Go's own first, and the engine hears
  `ownFailed` when it is closed.
- **Android**: content hands WebAuthn only to Java
  (`RenderFrameHostImpl::GetWebAuthenticationService`), so we register a Java
  `blink.mojom.Authenticator` of our own. It checks the RP ID against the origin as Chromium's
  `components/webauthn/android` does, and speaks the same steps and answers with Go, with
  `only` true.
- When the page's request ends (timeout, Cancel, navigation, the tab closing) the dialog
  closes, and Go ends whatever of ours waited for it, the device's check among them.

### The card

Mocked 2026-11-19 and reviewed by ux that day (`pk-desktop.html`, `pk-phone.html` and
`pk-shots/` in the research mocks), its five changes applied.


The same card as a security key's, with new steps. Go words them; the shells draw them with
what they have.

| Step | When | Title | Words | Controls |
|---|---|---|---|---|
| `save` | A make | Create a passkey | Save a passkey for **example.com** in Project B? | Save, the primary; Use a security key or phone (the Mac only), quiet on the left; Cancel |
| `own` | A get, the site has passkeys here | Sign in to **example.com** | | One row per passkey, as the security key's accounts; Use a security key or phone (the Mac); Cancel |
| `ownLocked` | The Mac: a get, the site has passkeys here, the profile locked | Sign in to **example.com** | Your passkeys are locked. | Unlock…, the primary, which brings Profile Lock's Dialog and then `own`; Use a security key or phone; Cancel |

- A get for a site with no passkeys here goes as today, to the `key` step, on the Mac. On
  Android it is refused at once with `NotAllowedError`, as now.
- The `own` step always shows its rows, one row too: the press on the row is the person
  choosing, before the device check. The first row has the keyboard focus on open, so Enter
  picks it.
- A card with the quiet button on the left is wide enough (440px) for it, Cancel and the primary
  on one row.
- **While macOS or Android checks the person, the card steps aside**: their own sheet says what
  is asked, and two Cancels at once would be one too many. Go takes the request's card off the
  shells' list from the press to the request's end or its next card, so no shell draws
  anything; the system's Cancel or a failure ends the request as Cancel does.
- **The keyboard** is on a card's first field, else its first account row, else its primary
  button, else Cancel; so on the `own` step, and on a security key's `account` step, Enter
  chooses the first.
- **On a phone a locked profile goes straight to Profile Lock's unlock Dialog** ("To use your
  passkey for **example.com**"), then `own`: the press on the site's button was the person
  asking, and there is nothing else to offer beside it.
- New errors: `no-screen-lock` "Set a screen lock first": "Project B checks it's you with your
  screen lock before using a passkey. Set one in your phone's Settings, then try again." (Close
  alone). `already-saved` "Already saved": "Project B already has a passkey for **example.com**
  for this account." (Close alone). A Mac with no password: `no-screen-lock` reads "Set a password
  first": "Project B checks it's you with your Mac's password before using a passkey. Set one in
  System Settings, then try again." A Linux keyring that gave no key: `keyring` "Your keyring
  is locked": "Unlock it when asked; if it doesn't ask, log out and back in." (Close alone),
  the keyring's line as Settings says it. Anything else of ours that fails: "Something went
  wrong", "The request didn't finish." (Close alone).
- The person saying no to Touch ID or the screen lock ends the request with `NotAllowedError`,
  as Cancel does.
- A sign-in field's passkey list (conditional mediation) stays quiet, as today.

### Seeing and deleting them

To agree: a Passkeys row under Privacy in Settings, beside Profile Lock which guards it, with
"4 passkeys" on its right, opens a list page with a back link, as Sites does: a row per passkey,
the site's mark, the site and the account, when it was made, and Delete…, which asks first. On a
phone Delete is a 40px trash button named for its passkey ("Delete passkey for github.com,
asha-rao"), and the date is left out. It becomes a section of Passwords when the
saved logins page is built. Deleting one deletes it on every synced device; the site keeps its
public key until the person removes it there, which the Delete Dialog says.

### Tests

- **Go** (`core/passkeys`, `core/sync/passkeys_test.go`, `core/app/passkeys_own_test.go`): make,
  list and sign on a store, and a second for one account kept beside the first; a signature that verifies against the public key; the
  authenticator data byte for byte; what the disk holds, and every seal's bound values; a cancel
  during the device's check; no screen lock; a passkey signing only for its site; sync between
  two profiles through synckosh's server in process, the server reading nothing, a delete,
  two made apart for one account, and several made on one device for one site all reaching
  the other; and the whole of a request on the mock engine, two for one account both offered
  among it.
- **The mock engine and the shells** (`shell/e2e/passkeys.cjs`, every desktop shell): Save and
  the way to a security key, the card away while the OS checks, the rows, a no to the check,
  Already saved, the 440px card and the keyboard's place. `/mock/fire` kind `passkey` takes
  `own`, `only`, `allow=`, `exclude=` and `user=` after the request, and kind `personCheck` sets
  how the OS's check ends (`verified`, `denied`, `noScreenLock`, `hold`, `answer <verdict>`).
- **Settings** (`shell/e2e/passkey-settings.cjs`, both layouts and a phone): the row and its
  count, the list, Delete asking first, and the page with none.
- **The real app on the Mac** (`tools/drive_first_app.py passkeys`): what comes before macOS's
  sheet. A page hears this device can keep a passkey; a make is offered Project B first; a
  request for this device alone has no other way; one for a key apart, and a sign-in with none
  here, go to the key step; Save takes the card away and the page going elsewhere takes the
  request back. Saving and signing in need the person at macOS's sheet: in the VM, where
  deskrig types the password. macOS shows its sheet only in a person's session: a run started
  by a system daemon (`launchctl managername` says System) has the check end at once, and
  the driver then checks the page is refused.
- **Android** (`tools/drive_android.py passkeys_on_the_phone`): the same on emu-29 and emu-37
  with a PIN the part sets and clears, the driver typing it into Android's check; a phone
  with no screen lock gets `no-screen-lock`, and the back key at the check refuses the page
  (Android 10's first back only puts the keyboard away).
- **Sync**: made on the Mac, signs in on the phone, by hand once.

### Later

- Our AAGUID in the passkey provider list sites read, so they show the name Project B.
- Passkeys in a sign-in field's list, with saved logins' fill.
- Bringing passkeys in from other managers (FIDO's credential exchange format), his to decide.

## A computer's QR code, scanned on Android

**Agreed by Sudipta, 2026-12-17** ("yes", to building this design). His words that day: "donot want to go
the google forms route.. i just want our paskeys to be usable via scan qr". So Project B on
Android scans the passkey QR code any browser on a computer shows, checks it's him, and signs
with a passkey kept in Project B. The research is in
[research/webauthn.md](research/webauthn.md).

His answers the same day, which the rest of this section follows:

- What the scanner takes: "yes any code... like the camera apps that just show based onthe qr".
- Its button: "we can show biggen action button becuase camera apps need to take picture we just
  want to do stuff".
- Passkeys made before this: "making new onces is just optional... we can mark the passkeys which
  are device bound and which can be used for signin with your phone.. we donot need signin from
  dektop since scanning from desktop is not possible".

### What the person does

1. On the computer, the site's sign-in, then the browser's "use a phone", which shows a QR code.
2. In Project B on the phone, Scan QR code in the ⋮ menu, or Sign in on a computer in Settings'
   Passkeys, on the phone alone. The scanner says it is a passkey sign-in, and its button is
   Sign in on your computer.
3. The first time, Android asks for Nearby devices. With Bluetooth off, Android's own question
   to turn it on.
4. The phone and the computer find each other, the sheet names the site and lists its accounts
   here, and a press on one brings Android's fingerprint, face or screen lock.
5. The computer is signed in.

Making a passkey goes the same way: the computer's site asks for one, and the phone saves it
in Project B.

### The scanner

A screen of our own over ZXing's camera view, which reads on until the person acts, where its
ready-made screen closes at the first code. A panel at the bottom says what was read, with one
big button that does it. Nothing happens before the press. ✕ at the top left, the torch at the
top right. Reviewed by ux 2026-12-17, whose changes are in the rules below.

| The code holds | The panel says | The button | Under it |
|---|---|---|---|
| Nothing read yet | Point your camera at a QR code | | |
| A web address | The site, and the whole address under it | Open, in a new tab | Copy link |
| A passkey request | Passkey sign-in. A computer wants one of your passkeys. | Sign in on your computer | |
| A passkey request to make one | New passkey. A computer wants to save a passkey on this phone. | Save a passkey | |
| A Wi-Fi network | Its name, Wi-Fi network | Join network, in Android's own question (Android 11 and later) | Copy password |
| The same on Android 10, which has no such question | The same | Copy password and open Wi-Fi, which says "Password copied. Paste it when Android asks." An open network: Open Wi-Fi settings | |
| A phone number | The number, Phone number | Call, which opens the dialer with it | Copy |
| A link for another app, as a payment | Opens in, and the app's name where Android gives it, else another app; the link under it | Open app | Copy |
| Anything else | Text, and what it says | Copy | Search |

- **The panel stays on its code.** Another passing through the view doesn't swap it under the
  thumb: that needs the first to be out of view for a second, or the panel swiped down.
- The button is 56px high, here alone: the phone is held out, with one thumb. The small ones
  under it have 48px to press.
- Around the frame the camera's picture is dimmed, 55% black, so the white frame, ✕, torch and
  status bar show over a bright screen or paper. The whole width is still read.
- ✕ and the torch are each in a round 40px chip, 40% black, in their 48px to press.
- The panel has a hairline at its top, as in dark it is near the camera's own colour.
- An address takes two lines at most, cut in its middle, so the site stays.
- Copy password marks the copy as sensitive, so Android's preview of it shows dots. The password
  is never drawn.
- The site in an address is drawn as the address bar draws it, so a lookalike name shows.
  `javascript:`, `data:`, `file:` and our own pages' addresses are text, never opened.
- A link for another app goes the way a page's does ([outside-links.md](outside-links.md)), with
  the same limits on what it may start. Where no app takes it, the panel says "No app here opens
  this", and Copy is the button.
- A backup code's scan (docs/sync.md) keeps its own way: the first code goes into the field.

### The sheet

One bottom sheet from the scan to the end. It belongs to no tab, and stays over whichever is
shown. Reviewed by ux 2026-12-17.

| Step | Title | Words | Controls |
|---|---|---|---|
| Connecting | Connecting to your computer | Keep your phone near it. | A thin progress bar; Cancel |
| Sign in | Sign in to **example.com** on your computer | | A row per account, one row too; Cancel |
| Save | Create a passkey | Save a passkey for **example.com** in Project B? | Save, Cancel |
| Signed | Passkey used | Finish on your computer. | Done |
| Saved | Passkey saved | Finish on your computer. | Done |

The phone never hears whether the site took the answer, so no step says "signed in".

| What went wrong | Title | Words | Controls |
|---|---|---|---|
| The computer wasn't found in a minute, or went away | Couldn't reach your computer | Turn on Bluetooth on your computer and keep your phone near it. Then scan a new code. | Scan again, Close |
| The relay wasn't reached | Couldn't connect | Check that your phone is online, then scan a new code. | Scan again, Close |
| Nearby devices refused | Project B can't use Bluetooth | Your computer finds your phone over Bluetooth. Allow Nearby devices for Project B in Android's settings. | Open settings, Close |
| The phone has no Bluetooth | This phone has no Bluetooth | Your computer needs it to find your phone. On your computer, sign in another way. | Close |
| No passkey here for the site | No passkey for this site | Project B has no passkey saved for **example.com**. On your computer, sign in another way. | Close |
| Saved already, no screen lock, the profile's key not here | As [the card](#the-card)'s | | Close |

Cancel, Back or a swipe down ends the request, and the computer stops waiting. A locked
profile gets Profile Lock's unlock Dialog before the accounts, as a site in the browser does.

**Borrowed.** PassKeyChain: Scan QR code from its passkeys' list, one place that follows the
request to its end, and "scan a fresh code" when it fails; not its list of technical steps.
Keyguard: the way in from the app's main menu, a request that ends by itself, and nothing
kept from it. Phones' camera apps: say what the code holds and act on a tap, by its kind. Android, Windows and Safari: the site and the account named before the check.

### How it works

The FIDO standard's hybrid transport, from the phone's side. The code holds a key and a secret
made for this one request. The phone opens a connection to a relay, and sends a Bluetooth
signal only a computer close by can hear and only that code's computer can read. The two then
have an encrypted channel the relay can't read, and the computer sends the request over it.

- **Chromium's own code does it**: `device/fido/cable/v2_authenticator`, the other side of what
  the Mac uses for a phone. We write its `Platform` (`engine/browser/computer_request.{h,cc}`),
  a make or a sign handed to Go, and the Bluetooth signal (`Passkeys.java`, `startSignal`).
  Chromium builds that code for its tests alone, so `engine/android/BUILD.gn` builds it, with the
  CTAP code `//device/fido` leaves out on Android (`phone_as_key`).
- **The relay is Google's**, `cable.ua5v.com`, as on the Mac and as in Chrome. It sees the two
  addresses and the times, not the site, the account or the passkey. It is reached through
  the profile's own network, so a proxy and Secure DNS apply.
- **The engine to Go**: the steps and answers of [our own passkeys](#the-authenticator-the-engine),
  for a request with no tab: `ownMake` and `ownSign` carry the request, `made` and `signed` the
  answer. New is the code's text going down, `answer_computer(id, code)`, and one step coming up,
  `computerEnded`, whose `reason` is `offline` for a relay not reached and `away` for the rest.
  The id is Go's own, below zero, as the engine opens no dialog for it. The computer hears a
  no as a no, and "saved already" as that; a site that named no passkey hears a no where there is
  none here, as Chromium's code would answer it nothing and leave the computer waiting.
- **Go** (`core/app/passkeys_computer.go`, and `scan.go` for the panel's words) keeps the sheet's
  state, as for every card, and makes and signs through `core/passkeys`, which checks the person
  each time. A shell gets the sheet as a dialog of tab 0 with `sheet` true, whose step's `busy`
  says something is waited for.
- **The scanner** is `ScanActivity.java` and `ScanView.kt`, one for both phone shells. It also reads
  a code typed with its Enter, as a hand-held scanner types one.
- **Nothing is remembered** about the computer: each sign-in is a new scan.

### Permissions

| Permission | When it is asked | For |
|---|---|---|
| Camera | The first scan, as today | Reading the code |
| Nearby devices (`BLUETOOTH_ADVERTISE`, `BLUETOOTH_CONNECT`), Android 12 and later | After the first passkey code is read | Sending the signal, and asking to turn Bluetooth on |
| `BLUETOOTH`, `BLUETOOTH_ADMIN`, Android 10 and 11 | Never, they come with the install | The same |

We never look for devices around the phone, and ask for no location.

### What keeps it safe

- **The computer vouches for the site.** On the phone's own pages we check that a page may ask
  for a site's passkey. Here the computer's browser does that, as the standard has it, so the
  sheet always names the site and no account is chosen for the person.
- **Someone else's code.** A person sent a picture of a code by an attacker could scan it. The
  attacker's computer must then hear the phone's Bluetooth signal, so it has to be in the same
  room. We always send that signal and have no way round it.
- **Only a scan starts it.** A `FIDO:/` link on a page or from another app does nothing.
- **The check is made for each use**, in `core/passkeys`, as for any passkey here.

### Passkeys already saved

A passkey tells its site, when it is made, how it can be reached. Ours say "on this device"
alone (`internal`), so at a site that asks for a passkey by its id, after an email is typed, the
computer's browser may offer no QR code. From this change on ours also say "from a phone"
(`hybrid`), on every platform, since they sync. A site keeps what it heard, so an older passkey
may not work by QR code on such a site. It works in Project B as before, and by QR code on a site
whose sign-in names no passkey. Making it again is the person's choice, and nothing asks for it.

**Settings' Passkeys marks them**: an older one's row says "May not work by QR code" under its
account, and the list, with one there, has a line below: "Passkeys made before QR sign-in may work
only inside Project B on some sites." One that works has no mark, as soon most will. The store
keeps which a passkey is as it is made, in a column of its own that syncs. There is no button to
make one again: only its site can ask for a passkey. Sign in on a computer is the phone's alone: a computer has no scanner.

### Limits

- The computer needs Bluetooth, and both need the internet.
- A site that also asks a passkey for a secret of its own (the `prf` extension, used to unlock
  some encrypted vaults) gets the sign-in and not the secret. Chromium's code says a phone can
  do it, so such a site may offer it.
- The phone's camera app can't hand us a code: Android gives those to Google's services.

### Tests

- **Go and the mock** (`core/app/scan_test.go`, `shell/e2e/scan-mobile.cjs`): every step, error and
  answer, with a mock computer (fire `computer`, `scanner`, `scanPress`, `bluetooth`).
- **In one process, in C++** (`engine/browser/computer_request_test.cc`, the target
  `project_b/engine:computer_request_test`): ours against Chromium's own computer side, with a
  relay in the test, for a make, a sign, each refusal and a computer that goes away.
- **On an emulator** (`tools/drive_android.py scans_a_code`): the ways in, each permission given and
  refused, and the sheet, with the code typed to the scanner.
- **By hand, on a real phone**: Bluetooth needs one. A Mac and a Linux or Windows computer, in a
  Chromium browser, Firefox and Safari, on two sites.

Later, not now (2026-12-17): security keys on Android, and Bluetooth on Linux for a phone as key.
