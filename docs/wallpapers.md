# Backgrounds on the new tab

Status: a draft for Sudipta, 2026-12-23. Nothing is built in the app. Numbers marked
*measured* are from a trial of the drawing in Go, outside the repo.

Sudipta, 2026-12-23: "Also check dlauncher and take impiration of soothing wallpapers from that
and implement those across shells.. with option to choose each color and the sun and moon with
realtime shap and position changes".

And on the first picker: "We can change the many many circles to just a slider to drag and the
premade ones are ahowing only two colors when the actuall colors are more".

The scenes are [dlauncher](https://github.com/debkosh/dlauncher)'s, his own and MIT: Ranges,
Hills, Forest, Meadow, Dunes, Sea, Aura, Contours and Shapes. Its `docs/ux/wallpapers.md`
describes the scene format.

## What a person gets

ux draws this part; its pictures are what he agrees to.

- A background on the new tab page, in every shell, desktop and phone. Nowhere else.
- Plain, today's page, until they choose one.
- Light or dark follows the app.
- A picker, from a Background button on the new tab and from Settings, Appearance.
- A colour for each part, on one slider that turns the hue: sky, land, sun and moon. Changing one never changes
  another. Stars take the moon's. Aura, Contours and Shapes keep their own parts.
- Ready-made sets, each with a colour for every part.
- The sun and moon where the time puts them, the moon in its real phase, or held still.

The sun and moon follow dlauncher's simple rule, from the clock alone, asking for no location:
sunrise and sunset are the date's at a latitude of 25°, and the moon crosses the sky from sunset
to sunrise. The moon's shape is real; its place in the sky is not the astronomical one.

## One renderer, in Go

Go is under every shell already, web and native, on every platform. It draws the picture and each
shell shows it as an image. So there is one renderer, and no drawing in a shell.

- **It is dlauncher's drawing.** *Measured:* 54 pictures, the nine scenes in light and dark at
  several hours, against dlauncher's own: no channel of any pixel differs by more than 1 of 255.
- **It crosses as a JPEG in a message,** a `data:` address, which a shell's page may already
  show. The engine and its ABI don't change. *Measured* at 2880 × 1700: 230 to 600 KB, where a
  PNG is 3 to 5 MB and takes over a second to make.
- **A shell asks, Go answers.** The shell sends the size of its new tab in pixels; Go answers
  with the picture for the choice, the scheme and the time, and keeps the last one, so the next
  new tab of that size has it at once.
- **Idle.** While a new tab shows, the shell asks again every five minutes, and when it comes
  back into view. Hidden, nothing runs. A choice, a scheme or a size that changes asks at once.

## Speed

*Measured* on an M3 Ultra, drawing and JPEG together, on one core and on eight:

| | Ranges | Contours, the slowest |
|---|---|---|
| Full window, 2880 × 1700 | 106 ms, 64 ms | 169 ms, 133 ms |
| Half size, 1440 × 850 | 28 ms, 18 ms | 44 ms, 35 ms |
| A phone, 1080 × 2028 | 57 ms, 30 ms | 142 ms, 127 ms |
| A phone at half size | 14 ms, 8 ms | 36 ms, 32 ms |

- **While a slider is dragged, a half-size draft,** the next asked for only once the last has
  shown, then the full picture when the finger or mouse lets go. A full one is too slow to follow
  a drag.
- **Not measured on a phone.** A phone is slower than these. If its half-size draft can't keep
  up, the draft gets smaller.

## The scene files

One format and one set for both apps. Two changes to dlauncher's files:

- **Each part has its own slot.** Ranges, Dunes and Sea gain one for the land, and all six
  landscapes one for the moon, starting at the colour they share today. *Measured:* every scene
  as it comes is unchanged. The land keeps taking its lightness from the sky, so ridges stay in
  order whatever is picked.
- **The sun's lightness.** Its tone is three steps lighter than the sky, which in light is close
  to white: a red, a blue and an amber sun look the same there. A sun a little darker than the
  sky shows its colour, though a blue one then fades into a blue sky. In dark by day the sun is
  dull, and more steps make it glow. This changes how a scene comes, so it is his to choose.

The page's shape is the drawing's to handle, not the file's: a wide page shows the whole picture
and a tall one its middle third, and the sun and moon cross nearly the whole page either way.
They rise and set behind the land, so for a while near each they are lower than the search field.

## Ready-made sets

Six at a time, three soft and three strong, each with a colour for every part; Shuffle brings six
more (ux). Tried on the real scenes:

- **ux's six** sit well together on the five scenes looked at, light and dark: the sky and land
  are near each other on the wheel and the sun is warm. The third's yellow sky turns olive in dark, the band
  dlauncher keeps its calm sets out of.
- **gulal's soft `scene`** gives four that sit well together too, so it can make Shuffle's soft
  ones.
- **gulal's radiant `scene`** spreads its colours about 72° apart, for shapes rather than a sky: a
  green or pink moon looks odd. Shuffle's strong ones should follow ux's pattern instead.
- Seeds can give sets that look alike, so the six keep dlauncher's rule: their first colours at
  least 30° apart.

## gulal

The drawing needs gulal's `shade`, `mix` and `scene`: 0.8 or later, where we have 0.3. Going to
0.9.0 changes none of today's colours. *Measured:* the calls `tint.js` makes, 659,456 of them over
the 1,288 palettes of `core/tones`' test data, the same from both; and `core/tones`' tests pass.
It goes in first, on its own branch, `gulal-0.9`.

## Where the shared part lives

Recommended: a small library of its own, as gulal is, holding the scene files, the format's
description, the Go renderer and reference pictures. Project B uses its Go. dlauncher keeps its
Kotlin renderer, takes the files when it wants them, and tests itself against the pictures. Until
that is agreed the work stays out of both repos.

## Later

A picture of the person's own; the scenes' own options, such as how many ranges; dlauncher's
brightness.

## For Sudipta

1. The library of its own, public and MIT?
2. A sun whose colour shows in light, or the pale one the scenes have now?
3. Does dlauncher take the separate colours too? Its saved looks would need the land and moon
   filled in from the colour they share now.
