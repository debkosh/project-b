// Curve's colours: the shared tones, Go's for the current Space's colour (core/tones), and
// Curve's own, prefixed --g-, for the frame and the sidebar on it. The frame is one flat tone,
// a soft tint of the Space's colour; its words are gulal's for that tone (docs/colour-util.md).

import { env } from '@debkosh/gulal';

const rgbOf = (c) => [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16));
const hex = (c) => '#' + c.map((v) => Math.round(v).toString(16).padStart(2, '0')).join('');
const mix = (from, to, t) => hex(rgbOf(from).map((v, i) => v + (rgbOf(to)[i] - v) * t));

// frameOf is the frame for a Space of colour tint, "#rrggbb", or "" for one that is Sky's or has
// none, whose frame is the shared grey: most of the way to white in light and to near black in
// dark, so the page is what stands out. Curve is the one shell that tints its frame; for it to
// be neutral too, return neutral.
function frameOf(tint, neutral, dark) {
  if (!tint) return neutral;
  return dark ? mix(tint, '#1b1c1e', 0.8) : mix(tint, '#ffffff', 0.78);
}

// arshellTones is every colour of the window for a Space of colour tint, light or dark, as CSS
// variables: palette, Go's shared tones for that colour, and Curve's own.
export function arshellTones(tint, palette, dark) {
  const frame = frameOf(tint, palette['--frame'], dark);
  // The quiet words and the icons are in the frame's own hue, made for a row pointed at in dark,
  // which is lighter than the frame and so the harder of the two; in light it is the frame.
  const under = dark ? mix(frame, '#ffffff', 0.07) : frame;
  const quiet = env({ scheme: dark ? 'dark' : 'light', background: under, text: 62 }).swatch(under).tonal;
  const own = dark
    ? {
        '--g-line': 'rgba(255, 255, 255, 0.12)',
        '--g-field': 'rgba(255, 255, 255, 0.08)',
        '--g-tile': 'rgba(255, 255, 255, 0.07)',
        '--g-row-hover': 'rgba(255, 255, 255, 0.07)',
        '--g-row-active': 'rgba(255, 255, 255, 0.15)',
        '--g-scrim': 'rgba(0, 0, 0, 0.36)',
        '--g-float-shadow': '0 16px 48px rgba(0, 0, 0, 0.5), 0 1px 3px rgba(0, 0, 0, 0.3)',
      }
    : {
        '--g-line': 'rgba(15, 20, 25, 0.12)',
        '--g-field': 'rgba(255, 255, 255, 0.42)',
        '--g-tile': 'rgba(255, 255, 255, 0.32)',
        '--g-row-hover': 'rgba(255, 255, 255, 0.3)',
        '--g-row-active': 'rgba(255, 255, 255, 0.88)',
        '--g-scrim': 'rgba(16, 24, 40, 0.28)',
        '--g-float-shadow': '0 16px 48px rgba(16, 24, 40, 0.22), 0 1px 3px rgba(16, 24, 40, 0.1)',
      };
  return {
    ...palette,
    ...own,
    '--g-frame': frame,
    '--g-ink': palette['--text'],
    '--g-active-ink': palette['--text'],
    '--g-ink-muted': tint ? quiet : palette['--muted'],
    '--g-icon': tint ? quiet : palette['--icon'],
  };
}

// The style attribute that puts them on an element.
export const styleOf = (vars) => Object.entries(vars).map(([k, v]) => `${k}: ${v}`).join('; ');
