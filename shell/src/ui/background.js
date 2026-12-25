// The picture behind a shell's new tab (docs/wallpapers.md). background(el) is on the element
// that fills the new tab: a Svelte action, or in Vue the directive vBackground. While a scene is
// chosen the element has data-scene, which lowers what it holds and puts it on a card
// (background.css), and the picture is its background image. Go draws the picture; it is asked
// for when the choice, the scheme or the size changes, and every five minutes while it shows, as
// the sun and moon move. Hidden, nothing runs.

import { onChange, state } from '@/sdk/shell.js';
import { askPicture, onWantPanel, takeWant } from '@/sdk/background.js';
import { isDark, onSystemTheme } from '@/theme.js';
import { openPanel } from './backgroundPanel.js';
import { play, wantsStill } from './backgroundMoves.js';
import { isBehind, tryBehind } from './behind.js';
import './background.css';

const step = 5 * 60 * 1000;
// The new tabs that show, by their element: more than one in a shell with panes.
const pages = new Map();
// The last picture shown, so the next new tab has it as it opens.
let kept = { key: '', src: '' };

function make(el, { sheet = false, onopen = () => {} }) {
  let busy = false;
  let again = false;
  let gone = false;
  let timer = 0;
  let src = '';
  // What the panel has the page show while it is open: {choice, show, draft}, or null for the
  // person's choice.
  let trying = null;

  const choice = () => trying?.choice || state.prefs.background;

  // What moves over the picture, and what it was asked for with: it plays once for each.
  let moving = { key: '', stop: null };
  function still(key = '') {
    moving.stop?.();
    moving = { key, stop: null };
  }
  function move(ask) {
    const key = JSON.stringify(ask);
    if (key === moving.key) return;
    still(key);
    if (ask.choice.moving && !trying?.draft && !wantsStill()) moving.stop = play(el, page.host, ask);
  }

  function wanted() {
    const r = el.getBoundingClientRect();
    // A draft follows a drag: half the size draws four times as fast.
    const scale = window.devicePixelRatio * (trying?.draft ? 0.5 : 1);
    // Blur and Tint change nothing here: nothing is asked for again as they are moved.
    const { blur, tint, ...own } = choice();
    // With the scene behind the bars too, this is a part of the window's one picture.
    const whole = isBehind(own);
    const [w, h] = whole ? [window.innerWidth, window.innerHeight] : [r.width, r.height];
    // A phone's page slides, and what is fixed to the window jumps then.
    if (whole && sheet) {
      el.style.setProperty('background-position', `${-r.left}px ${-r.top}px`, 'important');
      el.style.setProperty('background-size', `${w}px ${h}px`, 'important');
    } else for (const name of ['background-position', 'background-size']) el.style.removeProperty(name);
    return { w: Math.round(w * scale), h: Math.round(h * scale), dark: isDark(state.theme), show: trying?.show || '', choice: own, whole };
  }

  function show(next) {
    src = next;
    el.style.backgroundImage = next ? `url("${next}")` : '';
  }

  async function draw() {
    clearTimeout(timer);
    if (gone) return;
    const on = !!choice()?.scene;
    el.toggleAttribute('data-scene', on);
    el.toggleAttribute('data-whole', isBehind(choice()));
    if (!on) {
      still();
      return show('');
    }
    if (busy) return void (again = true);
    const ask = wanted();
    if (document.hidden || !ask.w || !ask.h) return;
    const key = JSON.stringify(ask);
    if (key !== moving.key) still();
    if (!src && kept.key === key) show(kept.src);
    busy = true;
    const answer = await askPicture(ask);
    if (answer.src && answer.src !== src) {
      // Decoded first, so the last picture stays until this one can show.
      const image = new Image();
      image.src = answer.src;
      await image.decode().catch(() => {});
    }
    busy = false;
    if (gone) return;
    if (choice()?.scene && answer.src) {
      if (answer.src !== src) show(answer.src);
      if (!trying) kept = { key, src };
      if (!again) move(ask);
    }
    if (again) {
      again = false;
      draw();
      return;
    }
    if (!document.hidden) timer = setTimeout(draw, step);
  }

  // The first size is drawn at once; while a window is dragged to another the picture
  // stretches, and is drawn again when it stops.
  let sized = false;
  let settle = 0;
  const sizes = new ResizeObserver(() => {
    clearTimeout(settle);
    if (!sized) draw();
    else settle = setTimeout(draw, 150);
    sized = true;
  });
  sizes.observe(el);
  el.toggleAttribute('data-scene', !!choice()?.scene);

  const page = {
    el,
    sheet,
    draw,
    // A draft of the bars alone, as Blur and Tint are dragged, leaves the page as it is.
    try(next) {
      trying = next?.draft === 'bars' ? { ...next, draft: false } : next;
      draw();
      tryBehind(next);
    },
    host: null,
    close: null,
    open() {
      if (page.close) return;
      page.close = openPanel(page, () => {
        page.close = null;
        onopen(false);
      });
      onopen(true);
    },
  };
  if (!sheet) {
    // Beside the page, not in it: it scrolls, and these stay.
    page.host = document.createElement('div');
    page.host.className = 'ui-background';
    page.host.append(openButton(page));
    el.after(page.host);
  }
  el.toggleAttribute('data-background', true);
  page.destroy = () => {
    page.close?.();
    gone = true;
    still();
    clearTimeout(timer);
    clearTimeout(settle);
    sizes.disconnect();
    page.host?.remove();
    pages.delete(el);
  };
  return page;
}

function openButton(page) {
  const b = document.createElement('button');
  b.type = 'button';
  b.className = 'ui-background-open';
  b.append(icon('M2 12.5 6 7l3 3.5L11 8l3 4.5zM12 4.5a1.5 1.5 0 1 1-3 0 1.5 1.5 0 0 1 3 0z'), 'Background');
  b.addEventListener('mousedown', (e) => e.preventDefault());
  b.addEventListener('click', () => page.open());
  return b;
}

// icon is a 16px line icon of one path: the shells' pages take no HTML as text (Trusted Types).
export function icon(d) {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  svg.setAttribute('viewBox', '0 0 16 16');
  svg.setAttribute('aria-hidden', 'true');
  const path = document.createElementNS(ns, 'path');
  path.setAttribute('d', d);
  svg.append(path);
  return svg;
}

// options: sheet, on a phone, where the shell has its own button; and onopen(on), called as the
// panel opens and closes, for a shell that takes the back key.
export function background(el, options = {}) {
  const page = make(el, options);
  pages.set(el, page);
  if (takeWant()) page.open();
  return { destroy: page.destroy };
}

export const vBackground = {
  mounted: (el) => background(el),
  unmounted: (el) => pages.get(el)?.destroy(),
};

// chooseBackground opens the panel over the new tab that shows.
export const chooseBackground = () => [...pages.values()].at(-1)?.open();

const drawAll = () => pages.forEach((p) => p.draw());
onChange((fields) => ('prefs' in fields || 'theme' in fields || 'loaded' in fields) && drawAll());
onSystemTheme(drawAll);
document.addEventListener('visibilitychange', () => document.hidden || drawAll());
onWantPanel(() => pages.size && takeWant() && chooseBackground());
