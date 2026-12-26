# Backgrounds on the new tab

Sudipta, 2026-12-23: "Also check dlauncher and take impiration of soothing wallpapers from that
and implement those across shells.. with option to choose each color and the sun and moon with
realtime shap and position changes".

On the first picker: "We can change the many many circles to just a slider to drag and the
premade ones are ahowing only two colors when the actuall colors are more". On the panel as it is
now, the same day: "Yes good... Go with sature".

The scenes are [dlauncher](https://github.com/debkosh/dlauncher)'s, his own and MIT: Ranges,
Hills, Forest, Meadow, Dunes, Sea, Aura, Contours and Shapes. Eight more are drawn from photos and
a print of Hokusai's, by eye, none traced: Lake, Peak, Clouds, Islands, Buttes, Backwaters, Aurora
and Birches. They, their format and their
drawing in Go are a library of their own, [sature](https://github.com/debkosh/sature), whose
tests hold it to dlauncher's own pictures. A new scene goes there.

## What a person gets

- A background on the new tab page, in every shell, desktop and phone, and behind the shell's own
  bars too when they choose it ([below](#behind-the-bars)).
- Plain, the page as it always was, until they choose one.
- Light or dark follows the app.
- Over a scene, what the page holds starts lower, so the sky stays in view, and sits on a card of
  the surface at 82%. On a phone it sits at the foot, near the thumb.
  The card's colours are Go's (`core/tones`), so every shell has the same. In dark its muted
  words are 70% of the way to the text's colour, as muted fell to 2.6 to 1 over a bright sunset.
  Its icons move toward the text's only as far as 3 to 1 needs (ux, 2026-12-23). A test in
  `core/background` holds words to 4.5 to 1 over every scene, and icons to 3.
- In Curve the command bar opens over every new tab. Over a scene it doesn't grey the page, a press
  on Background goes through it, and the panel takes its place.
- The sun and moon where the time puts them, the moon in its real phase, or held still.

The sun and moon follow dlauncher's simple rule, from the clock alone, asking for no location:
sunrise and sunset are the date's at a latitude of 25°, and the moon crosses the sky from sunset
to sunrise. The moon's shape is real; its place in the sky is not the astronomical one.

## The panel

From Background on the new tab, or Settings, Appearance, which opens a new tab with it. At the
side on a computer, a sheet from the foot on a phone. Every change shows on the page at once.

- **The scenes,** Plain first. Each remembers its own colours, and Plain forgets none.
- **A colour for each part,** on one slider that turns the hue and keeps the part's strength.
  Changing one never changes another. Stars take the moon's. The undo icon gives the picked part
  the scene's own colour back.
- **Ready-made sets,** three soft and three strong, each with a colour for every part. Shuffle
  brings six more.
- **Sun and moon follow the time.** Off, Time and Moon phase sliders say where they are. A scene with no
  sky has none of these.

While the Sun or the Moon is the part picked, the page shows it whatever the time. A sun or moon
keeps the scene's pale tone until its colour is changed; then it shows in that colour, bright.

## Movement

Sudipta, 2026-12-23: "Can we expand the scenes libraries take inspiration and show some images which
we simlipy and draw also think of other simple rlemnts which can move like cloud or birds or
something", and on the eight scenes and their movement: "Awesome... I implement these and add option
to switch movement on or off".

- **A Movement switch** in the panel, for a scene where something can move. Off until it is
  turned on: "Just default off is fine" (Sudipta, 2026-12-24).
- **What moves:** clouds, mist, birds, boats, leaves, snow, fireflies, stars and the northern lights,
  one or two kinds in a scene (ux, the same day).
- **For 12 seconds on a new tab, then rest,** slowing to a stop. The first letter typed, a scroll,
  leaving the tab or using another window ends it sooner. Clouds, mist and boats rest where they are; anything that would look
  wrong frozen fades first. The next new tab goes on from there.
- **Never behind words:** the pieces are cut out round the cards.
- **Where the system asks for less motion,** or is saving its battery (`System.SavingPower`), nothing
  moves, and the switch says so. Switched off, nothing is asked for and no timer runs.

The picture stays still and is never drawn again for them. Go sends each piece once, as a small
see-through picture with its way (`backgroundMoves`), and the shell slides, turns and fades it: CSS
transforms and opacity in `ui/backgroundMoves.js`, view properties in `Background.kt`. In
the Mac app, on 2026-12-25, all its processes together took 0.7% of one core with Plain, the same
with Clouds still, 6.7% while Clouds moved, and 0.7% again at rest (two readings of 10 seconds
each, one window). What it costs a battery hasn't been measured.

## Behind the bars

Sudipta, 2026-12-23, on the scene behind the whole app: "Yes go woth c and we can give option to
blur how much and overlay how opaque".

- **A switch** in the panel, for any scene: "Show behind the tabs too", on a phone "Show behind the
  bars too". Off until it is turned on.
- **One picture for the window.** The new tab shows its part of it and each bar its own, so hills
  run on from one to the other. Over a web page the bars alone have it.
- **No sun, moon or stars behind the bars,** where one would sit under a tab's name.
- **Blur and Tint,** under the switch, both starting in the middle, with one undo for both once
  either has moved. Blur goes from none, by 26 in the middle, to 60 points; Tint, how much of the
  frame's colour lies over the scene, from 35% (30% in dark), by 55 (40), to 90.
- **Tint's least is where words still read:** 4.5 to 1 with no blur, over every scene and set, light and
  dark, in many colours of the window. `core/background/behind_test.go` holds the tones to it, and
  `shell/e2e/curve-tones.cjs` Curve's own. On these bars every word and icon has the text's own colour,
  as muted fell short. In dark Curve lays more over the scene and makes its rows more solid,
  for a white Space.
- **On a phone** the panel stops above the bars at the foot, so they show what the sliders do.
- **Android's navigation bar** goes on from the toolbar in one colour, the mean of the toolbar's
  last row, so the scene doesn't end in a white strip. It is Android's to draw, outside the shell, and
  the scene itself there would have the window reach under it. It has its own colour while a sheet,
  the keyboard, a page in full screen or no toolbar is over it. The status bar stays plain.
  Its three buttons, worked out over every scene, ready-made set and strong colour at the least
  Tint: 14 to 1 or more in dark, white on it; in light, Android's grey, 2.72 at the lowest and 2.93
  in a scene's own colours (Buttes). From the middle of Tint up it is 3.28 or more. Left so on
  purpose: a lighter strip would show an edge under the toolbar.

Go blurs the picture itself (`behind.go`), smaller the more blur there is, and the layer is a flat
colour. So nothing is blurred on the screen as a page scrolls, and Android 10 has it too. In
the web shells `ui/behind.js` asks for it and puts it on the root, and a bar takes it with the
class `ui-behind`; in the native one it is `Behind` in `Background.kt`. The band the window draws round a
shell (`setFrame`) is left out while the scene is behind it, and the shell's own strips show there.

## How it works

Go draws the picture (`core/background`, on sature) and the shell shows it as an image, so there
is one renderer for the web shells and the native one.

- **A shell asks, Go answers.** The shell sends the size of its new tab in device pixels, and Go
  answers with a JPEG as a `data:` address ([shells.md](shells.md#the-messages)). The picture is
  in no snapshot and in no message sent for anything else. The engine and its ABI don't change.
- **In the web shells** `ui/background.js` is on the element that fills the new tab, and
  `ui/backgroundPanel.js` is the one panel for all of them.
- **In the native Mobile shell** both are Android views, in `Background.kt`.
- **When it is drawn.** When the choice, the scheme or the size changes, and every five minutes
  while a new tab shows. Hidden, nothing runs. Go keeps the last three pictures, and a shell its
  last one, so the next new tab opens with it.
- **While a slider is dragged,** a half-size draft, the next asked for once the last shows; the
  full picture, and the choice kept, when it is let go.

The choice is the pref `background`: `scene`, `""` for Plain; `looks`, each scene's `colours`,
`""` for the scene's own, and `strong`; `held` with `hour` and `phase`; `moving`; and `behind`, with `blur` and
`tint`, where the sliders are, 0 to 1.

## Speed

Measured on an M3 Ultra, drawing and JPEG together, on one core and on eight:

| | Ranges | Contours, the slowest |
|---|---|---|
| Full window, 2880 × 1700 | 106 ms, 64 ms | 169 ms, 133 ms |
| Half size, 1440 × 850 | 28 ms, 18 ms | 44 ms, 35 ms |
| A phone, 1080 × 2028 | 57 ms, 30 ms | 142 ms, 127 ms |
| A phone at half size | 14 ms, 8 ms | 36 ms, 32 ms |

A full window's JPEG is 230 to 600 KB; a PNG is 3 to 5 MB and takes over a second to make. A phone
is slower than these and hasn't been measured. If its draft can't follow a finger, the draft gets
smaller.

## Later

- A picture of the person's own.
