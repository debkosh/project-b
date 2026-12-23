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

## Questions for the owner

1. Float by itself from the start, with one switch in Settings to turn it off? Recommended: yes.
2. Float too when the window is minimised or another app covers it? Recommended: not at first;
   leaving the tab is what was asked.
3. Closing the floating video pauses it, as Chrome's does? Recommended: yes.

## The engine, on the Mac

A spike is on this branch (`engine/browser/video_window_mac.mm`): an NSPanel, with the page's
video surface drawn by a compositor of its own, as content's `unbounded_surface_window_mac.mm`
draws one, and AppKit buttons. It compiles against 160; it has not been run. In the finished
feature Go decides when a video floats, not the engine as in the spike.

To settle from the spike: whether the buttons are AppKit's, or a page of ours over the video.
A page is one design for the Mac and Linux, in our own tokens, and testable in the mock, but
costs a renderer while a video floats. Measure that before choosing.

## Linux and Android, from reading, not yet tried

- **Linux:** the same window on Aura, the compositor and surface code nearly as on the Mac. On
  Wayland an app can't place its own window or keep it on top, so it depends on the desktop;
  to check on GNOME and KDE.
- **Android:** the system's own picture-in-picture, an activity of ours that shows the surface.
  Chrome's (`PictureInPictureActivity`, `overlay_window_android.cc`) is in `chrome/`, so we
  write a small one. The sound mark is Go's and the shells', so it comes with the Mac's.

## Working with other features

- **Sleeping tabs:** a tab that plays sound, or whose video floats, doesn't sleep.
- **Curve's polish:** the mark sits in Curve's tab row, which that work also changes.
