// The scene behind a shell's bars (docs/wallpapers.md), an option of the Background panel: one
// picture the size of the window, blurred by Go and without its sun, moon and stars, under a
// layer of the frame's colour. A shell marks what it paints its frame and bars with ui-behind,
// and each shows its own part of the picture (background.css); a new tab shows the part it lies
// over too. The bars stay as they are until the first picture is in.

import { onChange, state } from '@/sdk/shell.js';
import { askPicture } from '@/sdk/background.js';
import { leaveFrame } from '@/sdk/regions.js';
import { isDark, onSystemTheme } from '@/theme.js';

const root = document.documentElement;
let trying = null;
let shown = '';
let busy = false;
let again = false;
let settle = 0;

export const isBehind = (choice) => !!choice?.scene && !!choice.behind;

// tryBehind shows what the panel tries, {choice, draft}, or the person's own choice again.
export function tryBehind(next) {
  trying = next;
  draw();
}

function clear() {
  shown = '';
  leaveFrame(false);
  root.removeAttribute('data-behind');
  root.style.removeProperty('--behind-picture');
  root.style.removeProperty('--behind-layer');
}

async function draw() {
  const choice = trying?.choice || state.prefs.background;
  if (!isBehind(choice)) return clear();
  if (busy) return void (again = true);
  // A draft follows a drag: half the size draws four times as fast.
  const scale = window.devicePixelRatio * (trying?.draft ? 0.5 : 1);
  const ask = { w: Math.round(window.innerWidth * scale), h: Math.round(window.innerHeight * scale), dark: isDark(state.theme), choice, behind: scale };
  const key = JSON.stringify(ask);
  if (document.hidden || !ask.w || !ask.h || key === shown) return;
  busy = true;
  const answer = await askPicture(ask);
  if (answer.src) {
    // Decoded first, so the last picture stays until this one can show.
    const image = new Image();
    image.src = answer.src;
    await image.decode().catch(() => {});
  }
  busy = false;
  if (answer.src && isBehind(trying?.choice || state.prefs.background)) {
    shown = key;
    root.style.setProperty('--behind-picture', `url("${answer.src}")`);
    root.style.setProperty('--behind-layer', `${answer.layer * 100}%`);
    root.setAttribute('data-behind', '');
    leaveFrame(true);
  }
  if (again) {
    again = false;
    draw();
  }
}

onChange((fields) => ('prefs' in fields || 'theme' in fields || 'loaded' in fields) && draw());
onSystemTheme(draw);
document.addEventListener('visibilitychange', () => document.hidden || draw());
// While a window is dragged to another size the picture stretches, and is drawn again when it stops.
window.addEventListener('resize', () => {
  clearTimeout(settle);
  settle = setTimeout(draw, 150);
});
