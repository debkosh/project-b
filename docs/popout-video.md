# Pop-out video, and the tab that is playing

A playing video floats in a small window when you leave its tab, and the tab that is playing
carries a sound mark that mutes it. The sound mark is on every platform; the floating window is on
the Mac (2026-12-24), on Android as the app is left, and Linux waits on its desktops.

## What Chromium gives us

| Part | Where | Ours to do |
|---|---|---|
| The floating session: the video's surface, play, pause, mute, back to tab, close | `content/`, `VideoPictureInPictureWindowController`, already in our build | nothing |
| Leaving a tab floats its video | `MediaSession::EnterAutoPictureInPicture`: a site's own handler first, else the page's one playing video, behind `BrowserInitiatedAutomaticPictureInPicture`, off by default in 160 | turn the feature on, call it as a tab leaves the layout |
| The window itself | `VideoOverlayWindow`, an interface. Chrome's is `chrome/browser/ui/views/overlay`, 2,500 lines on views, which we don't build, and on Chrome's own profile and browser classes | our own window |
| Sound and mute | `IsCurrentlyAudible`, `SetAudioMuted` | an event, a call, a mark in each shell |

Chromium floats a page's video only when the page plays exactly one, in its top frame, and
isn't using the camera or microphone. A page with two playing videos floats none.

## What it does

1. **Leaving the tab floats it:** another tab, another Space or workspace. Only a video that is
   playing with sound, in a tab that isn't muted. One video floats at a time; a second takes its
   place.
2. **Coming back puts it back** in the page, still playing.
3. **The window:** bottom right of the screen at first, over every app, never taking the
   keyboard. It drags anywhere and resizes in the video's shape. With the pointer over it: close
   (which pauses), back to tab, play or pause, mute.
4. **Sound mark:** a speaker on the tab while it plays sound, kept two seconds after it stops so
   it doesn't flicker. A press mutes the tab without switching to it. A muted tab keeps a
   crossed speaker until it is unmuted. Mute Tab is in the tab's menu and the Tab menu too.
5. **By hand:** a site's own picture-in-picture button works.

## Decided

By the orchestrator, 2026-12-23, as defaults the owner can change:

1. A video floats by itself from the start, with one switch in Settings to turn it off.
2. Only leaving the tab floats it, not minimising the window or another app covering it.
3. Closing the floating video pauses it.

The look. The owner chose where the sound mark sits and how the window's buttons do, 2026-12-23,
as the orchestrator passed on. The other shells, a split's row and the phone are ux's calls, the
same day.

- **Sound mark:** before the close button, 16px in a 24px press area; muted is the same speaker
  without its waves, one slash across it. A pinned or narrow tab keeps its icon, with the
  speaker as a 12px badge on it, which is no button: the tab's menu mutes it. Narrow is where the
  title would have less than 40px beside an icon and the button: under 128px in Standard, 140 in
  Firefox-like. With no icon the badge stands in its place, 16px.
- **A split's row:** a named page has the mark after its name, and a press mutes that page alone.
  Where its part of the row is under 96px wide, in any shell, it has the badge instead, as a page
  shown as an icon has. The badge hangs over the icon's corner; with five pages or more it stays
  inside the icon's 16px, clear of the next one.
- **A closed folder or group:** its row has one mark for the tabs it hides, after its name and
  before a chevron at its end; the active tab, which still shows, isn't counted. While any of
  them is heard a press mutes those; while none is but a muted one plays on, a press unmutes
  those; with nothing playing it has none, muted tabs or not. It is named for the one tab, "Mute"
  and its title, or for how many, "Mute 2 tabs". Folders in folders: the outermost closed one has
  it. Opened, the marks are the tabs' own. (`foldedSound` in `sdk/sound.js`.)
- **Firefox-like:** as Standard; on an inactive tab the mark's ink is `--on-frame`.
- **Minimal:** 12px in a 20px press area.
- **Terminal:** 12px. In the title bar it follows the square of the pane that plays; in the pane's
  own bar it comes before the split buttons, so they don't move when sound starts.
- **Phone:** a round button at the bottom right of the card's picture, 32px in a 48px press area,
  named "Mute" or "Unmute" and the tab's title. In the list it takes the address's place; in the
  group's strip and on a group's card it is a badge. The card's menu has Mute Tab too. Native
  Mobile draws the same (`SoundButton` and `FaviconView`'s badge in `Ui.kt`).
- **The window:** play or pause in the middle, on a disc with a thin white ring so it shows over
  a dark video; close top left, Back to Tab top right, mute bottom right, a line to drag along
  the bottom, none for a live stream. Every button has a tip, the same words as its accessible
  name.

## When a video floats

By reading Chromium 160 (`MediaSessionImpl`, `HTMLVideoElement`):

- One player on the page, with sound, in the top frame, playing; no camera or microphone in use.
- At least 100 by 100 as laid out on the page.
- **No rule about how long it has played.** Chrome's own layer adds audio focus, a safe address
  and how much the person uses the site; we have none of that layer.
- A site's own handler, when it has one, is asked instead of all this.

Ours, on top: the tab is audible and not muted. A page can't start sound by itself before a
press on it, so an advert there floats nothing. One that starts with sound after a press would
float; that isn't tried yet.

## Leaving a tab

- `window.Manager.OnShowing` tells Go when the tabs a window shows change, and `Showing` lists
  them (from the sleeping tabs work). A tab has been left when it is gone from that list, still
  exists, is still in that window, and isn't its active tab.
- The active tab can be off the list, where a shell draws over the page, as for a new tab. It
  hasn't been left. If the person then goes to another tab it has, though it was already off the
  list, so the active tab changing is checked as well.
- A tab in a split that still shows hasn't been left. Neither has any tab when the person only
  switches windows.
- A tab moved to another window drops out of the old layout before the new one lists it. It
  hasn't been left either: `tabs.Manager.WindowOf` already names its new window.
- No tab has been left, or come back to, while a tab is dragged (docs/split-view.md): resting on
  one opens it, and its video's window would lie over the boxes. The shell says `dragTab` as it
  starts and once it has sent what the drop does, and each window is looked at again when the
  pages it shows are its active tab's, or its split's: until then its layout is from before. A
  shell that loads anew, or its window closing, ends the drag too.

## Checks

- A muted video, and one that starts by itself, don't float.
- Coming back puts the video in its page, still playing, and the small window goes.
- Back and forth between a split's tabs, in Curve and in Terminal's panes, floats nothing; nor
  does switching windows, moving the tab to another window, minimising, or a shell drawing over
  the active tab's page.
- A muted tab's mark stays when it goes to another site, as the tab is still muted, and is gone
  after a restart, as a mute isn't kept.
- The window: each button, its tip and its VoiceOver name; the line dragged; a live stream; its
  smallest size; a bright and a dark video.
- Basics 36 and `pip-video` in `core/webfeatures/registry.json` change with the build, for each
  platform where it works.

## The engine, on the Mac

The window (`engine/browser/video_window_mac.mm`) is an NSPanel, with the page's video surface
drawn by a compositor of its own, as content's `unbounded_surface_window_mac.mm` draws one, and
AppKit controls in the agreed look: the scrim, play on its ringed disc, the time played (none under
300 wide) and the line to drag, a slider to VoiceOver. The shade is dark enough across the
controls' rows for them to read over a white video, and even all over in a window under 168
high, and the window resizes from 6 points inside
any edge and 16 at a corner (`tools/video_window_test.py`). Its mute is the tab's own. A live stream says
Live and has no line, and no pause button unless the site handles play and pause, which is
Chromium's rule. First run in the real app, in a macOS VM, on 2026-12-24.

`main_delegate.cc` turns the feature on. Go decides when a video floats (`core/app/video.go`),
and calls `set_video_floating`; event 95 says what a tab plays; the pref is `floatVideo`, Settings'
Float videos, shown on the Mac and on a phone. The shells draw `ui/SoundMark` and `ui/SoundBadge`, on every
platform (docs/shells.md, rule 39).

The controls stay AppKit's: they work, in the agreed look, and a page of ours over the video would
cost a renderer while one floats.

## Linux and Android

- **Linux: stopped here** (2026-12-24, from reading, not tried). On Wayland, which our app uses
  wherever there is one, an app can't keep its own window on top: Chromium's
  `WaylandToplevelWindow::SetZOrderLevel` only remembers what it was asked (crbug.com/374244479).
  A floating video that slides under the next window isn't one. The way in is a Wayland protocol
  for such windows, `xx-pip-v1`. It is still experimental: KDE's KWin has it, behind an
  environment variable since Plasma 6.5 and by default in Plasma 6.9 by one report
  (phoronix.com/news/KDE-Plasma-6.9-Wayland-PiP), and Chromium 160's ozone has nothing for it. We
  found no word of it for GNOME. Under X11 a window can ask to stay on top, and Chromium does
  that already, but it isn't worth a window of its own. Look again when Chromium takes the
  protocol up; until then `requestPictureInPicture()` is refused there, as before.
- **Android:** the system's own small window, picture-in-picture, as the person leaves the app;
  next section. The sound mark is Go's and the shells', so it came with the Mac's.

## Leaving the app, on Android

Going Home or to another app floats the video that plays aloud on the screen; coming back, by
Android's expand button or our icon, puts it in its page, still playing. A link in another app
opens its own tab, and the video goes on in the small view over that (next section). Android draws
the window with its own close and expand; Pause and Mute are ours. Closing it pauses the video.
The rules are the Mac's: a muted or paused video floats nothing, nor does Settings or a tab behind
another. Nor does a page that something of ours covers, the tab switcher, a menu or another sheet:
the shells keep such a page in their layout and claim all of it (`window.Covered`). Nor does what
opens as part of the page's own work: Android's share sheet, its question about a permission.
Locking the phone floats nothing, and pauses a video that floats already, until the person plays it
again (agreed 2026-12-26; until then it played on, heard and not seen). Float videos
turns it off, as does Android's own switch for the app.

A site's own button is refused with NotSupportedError.

How it fits together:

- **Go says ahead which tab** (`startLeaveVideo` in `core/app/video.go`, `set_leave_video`):
  Android asks as the app is going, with no time to ask anyone.
- **The video's place and shape are known ahead too**, or Android stretches the page and lays the
  app's icon over it as it shrinks. While that tab plays, `LeaveVideo` in
  `engine/android/video_window_android.cc` asks its page four times a second, in our own isolated
  world, for its one playing video; no such video, no window. It finds none in a shadow root.
- **The browser's own activity becomes the small window** (`FloatingVideo.java`): Android lets an
  app that is being left open no other. The page keeps its size underneath, and the video lies
  where it was in the page until Android has shrunk the window, then over all of it.
- **From Android 12 the system starts the window itself** (`setAutoEnterEnabled`), from the place
  and shape it was last told. Asked only as the app goes, it had by then begun to shrink the whole
  page into our icon, and the video's window faded in after it (Android 17, 2026-12-24). It tells
  us the app is small once it is, so ours starts at the pause that comes first.
- **The page's last picture covers the change of hands** (`setStill`): the page stops drawing the
  video before ours is on the screen, and its place was blank for a twentieth of a second. The
  wait for it, 150 ms, is counted on our side: the copy's own limit is kept by the process that
  draws. When that stood still the video came too late, and the window closed after 1.5 seconds,
  the most a page has to hand its video over (Android 14, 2026-12-24).
- **Each picture stays until the next is on the screen**, with a limit: the page is asked for its
  video once that picture shows, and the picture stays over ours, small window or whole, until our
  first frame shows. That frame waits for the video (`UseInfiniteDeadline`); after the usual four
  it would go out black, as it did for two frames (Android 14, 2026-12-25).
- **A video its page crops, or one scrolled part of the way out**, shrinks whole from the middle of
  what shows. Android lays the app's icon over a place of another shape than the window's, and over
  one smaller than the window: a small one is made larger first (`placeIn`).
- **Nothing new is told to Android while it shrinks the app**, for the same reason; the buttons
  come once it is small.
- **On the way back** our video covers what shows of its place, cropped as the page crops it
  (`showPart`), while the window grows and the page fades to its own video, under a second in all.
  Chromium's words there, "Playing in picture-in-picture", are left out on a phone
  (`ContentClient::GetLocalizedString`): they are untrue by the time anyone sees them.
- **Our own surface draws the video** (`VideoSurface`), over `content::Compositor` as the app's window
  does. Chromium's `components/thin_webview` has such a view ready, but its Java brings Chrome's
  dialogs and all of Chrome's texts in every language: the APK went from 139 to 171 MB
  (0.3.20-dev.202612260655).
- **The app's surface is drawn at the small window's size** then (`shrinkSurface`): on Android 10
  a strip of the page showed past the window's right and lower edges, and stayed.
- **Known and left:** a strip of the page shows under the video at every leave as the window
  settles, for up to a third of a second on Android 10 and a sixth on Android 14 and 16. Android 17
  has none (2026-12-24, and 16 on 2026-12-26).
- **Blank and black frames:** none on Android 16 in five recordings, leaving and coming back, of a
  white page, a dark one, an upright video, one with black bars and one scrolled half away
  (2026-12-26). Those seen on Android 14 before the cure above didn't show again without it either,
  so that it cures them isn't proved. On Android 17 a build from before the cure left the page
  blank for 28 to 74 thousandths of a second as the video left (2026-12-24); with it, none in ten
  recordings of the white page (2026-12-26).
- **Seen on Android 10 and not explained:** coming back, the whole page shows squeezed into the
  small window for up to a sixth of a second before it grows (2026-12-24, on an emulator).
- **Seen on Android 16 and left:** coming back, the Home screen shows for one frame, 13 thousandths
  of a second, as Android ends the window's growing: 2 returns of 20 (2026-12-26, on an emulator).
  All of our window is gone in it, so it looks like Android's own. None in 20 on Android 10 or in
  10 on Android 17.
- **With TalkBack, the small window's buttons work from the second touch on** (Android 16,
  2026-12-26; the second touch twice of twice on Pause and on Mute): a double tap opens the
  buttons, and a finger on Pause or Mute has it read. A double tap right after that first touch
  opens the whole app; after touching the button once more, it presses the button. Android puts the
  buttons' window on TalkBack's list of windows only at that first touch, and what isn't listed is
  read but not focused: the double tap goes to our window behind, and Android presses the middle of
  it, Expand. Under Chrome's small window the list has it within half a second, so something of ours
  delays it, not found yet. Neither of these cured it: hiding `BrowserWindow` from TalkBack, and
  telling Android the buttons only when they change.
- **What opens on top of our own task** isn't leaving: that is how the share sheet and a permission
  question are told from another app.

## Leaving a tab, on Android

Opening another tab floats the video of the one left, by the Mac's rules, in a small view of our
own over the app's pages. Android's window can only be opened over our app by another activity of
ours, and every way we tried on Android 14 showed: the app's icon or a black box over a stretched
picture as it opened, or an expand that can't be told from a close (2026-12-24).

The look is ux's (2026-12-26), one view for both Mobile shells:

- **At rest** it is just above the bar on the right, 16dp from it and from the side, 228dp along its
  long edge, with nothing on it but the video. A grey line of 1dp round it keeps a white video apart
  from a white page, in dark too. It comes there from the video's place in the page in a quarter of a second; with
  animations off, or no such place, it is simply there.
- **A tap shows its buttons** for three seconds, or as long as the person asked Android for; with
  TalkBack until another tap, as a finger finds a button before it presses it. Close is at the top
  right, and pauses the video too; in the middle is the way to its tab; Pause and Mute are under
  that, where Android's own window has ours. Each has 48dp to press, and no two overlap: in a
  narrow video Pause and Mute are 48dp apart.
- **Out of sight, its sound going on,** under what covers the whole window, as the tab switcher, a
  menu or a question; while a page is in full screen; and while someone types in the address field
  or another field of the shell's. It comes back to the same place.
- **Above the keyboard** of a page's own field, and above a bar over the page's foot, such as a
  download's. With no room there it is out of sight.
- **A finger drags it** to either side, where it stays. Pushed off the side it is tucked away, its
  sound going on, and a handle there brings it back; it never closes that way. A screen reader has
  these as actions on it: move to the other side, and tuck away, which leaves it on the handle.
- **Leaving the app** makes it Android's window, tucked away or not, and coming back, by Android's
  expand or our icon alike, finds the app as it was left with the view in its place.
- **Where there are no small windows**, or the person has turned ours off in Android's settings, the
  video pauses as the app is left.

How it fits together:

- **Go says which tab** (`startFloatingVideo`, `set_video_floating`), as on the Mac. One video floats
  at a time: the last tab left has it.
- **It is the same `FloatingVideo`** that becomes Android's window, so leaving the app from it moves
  the view and nothing else changes hands: the video never pauses.
- **The app's window says where there is room** (`BrowserWindow.roomForVideo`), from the shell's own
  layout. A new tab claims the page's place, and the switcher the whole window; that tells them
  apart.
- **Out of sight it is off the screen, not gone,** so its surface is kept and it is back at once.
- **Chromium's compositor rounds its corners,** on a surface with an alpha channel: Android clips no
  SurfaceView to an outline.
- **The place Android shrinks from is a little larger** than its small window, or Android 17 lays our
  icon over it (an upright video, 2026-12-26).
- **Seen in the trial and left** (2026-12-26, on emulators): the page shows as a thin edge round the
  video for up to a fifth of a second as the app shrinks; on Android 10 a strip of it shows for one
  frame at the right and the foot of a wide video.

## Working with other features

- **Sleeping tabs:** a tab that plays sound, or whose video floats, doesn't sleep. Agreed
  2026-12-23: this work adds `audible`, `muted` and `floating` to core/tabs' Tab, with events
  from 95 in `pb_abi.h`, and tells of `audible` turning false even when nothing else changed.
- **Curve's polish:** the mark sits in Curve's tab row, which that work also changes.
