# 0.3.18

- A site's question for your camera, microphone, notifications or local network ignores presses for its first half second. Before, the second press of a fast double-click or double tap meant for the page could allow it.
- On Android, in the native Mobile layout, the question whether a site may download several files does the same.
- If you turned extensions on yourself in Settings, the questions about adding and removing them don't have this yet. Read them before you press.
- On a Mac, if you come from a Dev build, extensions are off in this version until you turn them on in Settings, Flags, and press Relaunch. The ones you installed come back.
- The Linux beta doesn't have this fix yet.
- Chromium 160.0.8195.60, with its security fixes.
- On a Mac, VoiceOver can't read Project B yet: it finds only the window's buttons.
- On a Mac, a file dropped on a web page doesn't arrive yet.
- On Android 10, when the phone goes offline, a page may not notice, and a running download may stop with Download failed. Retry carries on with it.
