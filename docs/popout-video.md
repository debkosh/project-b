# Pop-out video, and the tab that is playing

Status: draft, 2026-12-23. Nothing here is agreed yet but the owner's words: "popour video", with
the orchestrator's reading of it: a playing video floats in a small window when you leave its
tab, and the tab that is playing carries a sound mark that mutes it. The Mac first.

## What is there today

- `video.requestPictureInPicture()` fails with NotSupportedError (basics 36), as our delegate
  leaves `EnterPictureInPicture` to content's default, which says not supported.
- No tab knows whether it plays sound: content tells the engine (`OnAudioStateChanged`), and Go
  subscribes to nothing.

## What Chromium gives us

| Part | Where | Ours to do |
|---|---|---|
| The floating session: the video's surface, play, pause, mute, back to tab, close | `content/`, `VideoPictureInPictureWindowController`, already in our build | nothing |
| Leaving a tab floats its video | `MediaSession::EnterAutoPictureInPicture`: a site's own handler first, else the page's one playing video, behind `BrowserInitiatedAutomaticPictureInPicture`, off by default in 160 | turn the feature on, call it as a tab leaves the layout |
| The window itself | `VideoOverlayWindow`, an interface. Chrome's is `chrome/browser/ui/views/overlay`, 2,500 lines on views, which we don't build, and on Chrome's own profile and browser classes | our own window |
| Sound and mute | `IsCurrentlyAudible`, `SetAudioMuted` | an event, a call, a mark in each shell |

Chromium floats a page's video only when the page plays exactly one, in its top frame, and
isn't using the camera or microphone. A page with two playing videos floats none.

## Proposed behaviour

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

## Decided so far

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
- **Firefox-like:** as Standard; on an inactive tab the mark's ink is `--on-frame`.
- **Minimal:** 12px in a 20px press area.
- **Terminal:** 12px. In the title bar it follows the square of the pane that plays; in the pane's
  own bar it comes before the split buttons, so they don't move when sound starts.
- **Phone:** a round button at the bottom right of the card's picture, 32px in a 48px press area,
  named "Mute" or "Unmute" and the tab's title. In the list it takes the address's place; in the
  group's strip and on a group's card it is a badge. The card's menu has Mute Tab too.
- **The window:** play or pause in the middle, on a disc with a thin white ring so it shows over
  a dark video; close top left, Back to Tab top right, mute bottom right, a line to drag along
  the bottom, none for a live stream. Every button has a tip, the same words as its accessible
  name.

## When a video floats

By reading Chromium 160 (`MediaSessionImpl`, `HTMLVideoElement`), not yet seen running:

- One player on the page, with sound, in the top frame, playing; no camera or microphone in use.
- At least 100 by 100 as laid out on the page.
- **No rule about how long it has played.** Chrome's own layer adds audio focus, a safe address
  and how much the person uses the site; we have none of that layer.
- A site's own handler, when it has one, is asked instead of all this.

Ours, on top: the tab is audible and not muted. An advert that plays by itself with sound in the
top frame would pass all of these, so what stops one is to be settled with the real app.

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
Float videos, shown on the Mac alone. The shells draw `ui/SoundMark` and `ui/SoundBadge`, on every
platform (docs/shells.md, rule 39).

The controls stay AppKit's: they work, in the agreed look, and a page of ours over the video would
cost a renderer while one floats.

## Linux and Android, from reading, not yet tried

- **Linux:** the same window on Aura, the compositor and surface code nearly as on the Mac. On
  Wayland an app can't place its own window or keep it on top, so it depends on the desktop;
  to check on GNOME and KDE.
- **Android:** the system's own picture-in-picture, an activity of ours that shows the surface.
  Chrome's (`PictureInPictureActivity`, `overlay_window_android.cc`) is in `chrome/`, so we
  write a small one. The sound mark is Go's and the shells', so it comes with the Mac's.

## Working with other features

- **Sleeping tabs:** a tab that plays sound, or whose video floats, doesn't sleep. Agreed
  2026-12-23: this work adds `audible`, `muted` and `floating` to core/tabs' Tab, with events
  from 95 in `pb_abi.h`, and tells of `audible` turning false even when nothing else changed.
- **Curve's polish:** the mark sits in Curve's tab row, which that work also changes.
