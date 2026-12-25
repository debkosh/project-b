# Native messaging: what it would take, 2026-12-26

No code yet. We don't have it: an extension that asks for it is refused.

**Waiting:** worth building once someone wants an extension that leans on an app, 1Password first. Its
app may refuse us as we are signed today, so that is tried before any code.

## What it is

An extension asks the browser to start a program on the computer, and the two exchange messages over
the program's input and output. The program runs as the person, outside the browser's sandbox.

## Who needs it

- **1Password**, to use its Mac app. Two things have to be true: that we can start its helper, and that
  its app accepts our browser. The app connects to the browsers it knows and lets a person add others in
  its settings [1]. Its forum staff say one added must be code signed [2]; a university's help page says
  signed by Apple [3]. Ours is signed with our own key and has no Apple team (docs/first-app.md), so it
  may be refused. Not tried. The exact check isn't documented anywhere we found.
- **iCloud Passwords**, for everything. People report it failing in Chromium browsers Apple doesn't
  list, so its helper may look at the browser too [4][5].
- **KeePassXC**, for everything. Its app writes its file for the browsers it knows.
- **Bitwarden**, optionally, to unlock through its desktop app. It signs in and fills without it
  (docs/extensions.md).

## Who may talk to whom, in Chrome

The app's maker decides. Its installer puts a JSON file in Chrome's `NativeMessagingHosts` folder, with
the program's absolute path and the exact extensions that may start it; wildcards are refused [6]. The
extension must also hold the `nativeMessaging` permission, which is shown as it is added. The person
isn't asked again when the program starts. There is a folder for the whole computer and one in the
person's account, so any program that runs as them can add a file.

## To decide before building

- **Which folders.** Chrome's, as most makers don't know ours, or only our own. Proposed: Chrome's too.
- **Whether to ask.** Once for each extension and app, "Let X talk to the app Y?", which Chrome doesn't,
  with a switch in the extension's details. Proposed: ask.

## Size

Medium, for the Mac alone. Chromium's code for it is in the part we don't build
(`chrome/browser/extensions/api/messaging`: the host, its file, the launcher), about 1,750 lines to port
behind our `MessagingDelegate` (`engine/extensions/browser/api_client.cc`). Then the folders, the
question, the switch, and tests with a made-up program.

## The first step

It costs no code: in 1Password's Mac app, Settings, Browser, Add Browser, and choose Project B. If it is
refused, signing with an Apple Developer ID probably comes first, and an Apple team was put off for now
(webauthn.md, 2026-11-19).

## Sources

1. https://support.1password.com/additional-browsers/
2. https://www.1password.community/discussions/1password/extending-support-for-trusted-web-browsers/34433
3. https://kb.wisc.edu/helpdesk/149407
4. https://github.com/ungoogled-software/ungoogled-chromium-macos/issues/144
5. https://forum.vivaldi.net/topic/97670/icloud-passwords-not-working
6. https://developer.chrome.com/docs/extensions/develop/concepts/native-messaging

The size and the rules for the file are from Chromium 160's source. The forum posts are read through a
search's summary, not each in full.
