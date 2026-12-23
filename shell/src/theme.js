// Light or dark for one of our pages: Go's theme pref says light, dark, or as the system
// is, and the system's comes from the page's own prefers-color-scheme. Go makes the tones,
// both palettes of the accent (core/tones), and sends them with it; the chosen one
// goes on the root as CSS variables, and color-scheme makes the browser's own controls and
// scrollbars match. The shell's SDK paints them as Go's state changes; the settings page
// and the picker with a watchEffect on theirs.

import { setHues } from '@/ui/hues.js';
import { retint } from '@/ui/tint.js';

const media = window.matchMedia('(prefers-color-scheme: dark)');
// What was last painted, so the page follows the system when it changes.
let painted = { tones: null, theme: 'system' };

// isDark says whether theme, 'light', 'dark' or 'system', is dark now.
export const isDark = (theme) => theme === 'dark' || (theme !== 'light' && media.matches);

// paintTheme puts tones' light or dark palette on the root, as theme says: 'light',
// 'dark', or 'system', as the system is. Nothing is painted before Go sends the tones.
export function paintTheme(tones, theme) {
  painted = { tones, theme };
  if (!tones) return;
  const dark = isDark(theme);
  const root = document.documentElement;
  for (const [name, value] of Object.entries(dark ? tones.dark : tones.light)) {
    root.style.setProperty(name, value);
  }
  // The hues a workspace or group keeps, as Go drew them for this theme (hues.js).
  for (const h of tones.hues || []) root.style.setProperty(`--hue-${h.hue}`, dark ? h.dark : h.light);
  setHues(tones.hues);
  root.style.colorScheme = dark ? 'dark' : 'light';
  root.toggleAttribute('data-dark', dark);
  // The page's own icon, a line drawing its tab shows, is the theme's icon grey: the one it is
  // written with was too dim on a dark tab.
  const icon = document.querySelector('link[rel="icon"][href^="data:image/svg+xml"]');
  const grey = (dark ? tones.dark : tones.light)['--icon'];
  if (icon) icon.href = icon.href.replace(/stroke='%23[0-9a-f]{6}'/, `stroke='%23${grey.slice(1)}'`);
  // The colours made up for items follow.
  retint(dark ? tones.dark : tones.light, dark);
}

media.addEventListener('change', () => paintTheme(painted.tones, painted.theme));
// onSystemTheme calls fn when the system turns light or dark.
export const onSystemTheme = (fn) => media.addEventListener('change', fn);
