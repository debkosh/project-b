// What moves over the new tab's picture (docs/wallpapers.md): small see-through pictures from Go
// that slide, turn and fade over it for a few seconds, then rest. The picture itself is never
// drawn again for them. They stop at the first letter typed, once the tab is hidden and once
// the window is no longer the one in use, and the next new tab goes on from where they were. Go
// gives none while the device saves its battery.

import { askMoves } from '@/sdk/background.js';

const still = matchMedia('(prefers-reduced-motion: reduce)');
export const wantsStill = () => still.matches;

// How long each scene has moved, by its id, so far.
const times = {};
// Over the last two seconds of a play the scene's own time slows to a stop, as sature's does.
const slowing = 2;
const own = (t, seconds) => t - Math.max(0, t - (seconds - slowing)) ** 2 / (2 * slowing);

// What the moving pieces keep clear of: whatever holds words.
const words = '.ui-new-tab, .new-tab-bookmarks, .lines, .content, .box';

// play moves the pieces of what is asked for, as askPicture's, over el, host being what lies
// beside it. It gives a function that takes them away.
export function play(el, host, ask) {
  const scene = ask.choice.scene;
  const layer = document.createElement('div');
  layer.className = 'ui-background-moves';
  layer.setAttribute('aria-hidden', 'true');
  let moves = [];
  let seconds = 0;
  let from = 0;
  let over = false;

  // The layer less the cards, as they are now.
  function clear() {
    const r = el.getBoundingClientRect();
    // Only the outermost: a card cut out twice would show again.
    const cards = [...el.querySelectorAll(words)].filter((e) => !e.parentElement.closest(words));
    const button = host?.querySelector('.ui-background-open');
    const holes = (button ? [...cards, button] : cards).map((e) => e.getBoundingClientRect());
    const cuts = holes.filter((b, i) => !holes.slice(0, i).some((o) => b.left < o.right && o.left < b.right && b.top < o.bottom && o.top < b.bottom)).map((b) => {
      return `M${b.left - r.left} ${b.top - r.top}h${b.width}v${b.height}h${-b.width}z`;
    });
    layer.style.clipPath = cuts.length ? `path(evenodd, "M0 0h${r.width}v${r.height}h${-r.width}z${cuts.join('')}")` : '';
  }

  // rest stops them where they are: those that may stay do, the others fade.
  function rest() {
    if (over) return;
    over = true;
    if (!moves.length) return;
    const t = Math.min(seconds, (moves[0]?.run.currentTime || 0) / 1000);
    times[scene] = from + own(t, seconds);
    for (const m of moves) {
      m.run.pause();
      if (!m.stay) m.piece.animate({ opacity: [getComputedStyle(m.piece).opacity, 0] }, { duration: 400, fill: 'forwards' });
    }
  }

  const typed = (e) => e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey && rest();
  const hidden = () => document.hidden && rest();
  const sizes = new ResizeObserver(clear);

  function stop() {
    rest();
    over = true;
    window.removeEventListener('keydown', typed, true);
    document.removeEventListener('visibilitychange', hidden);
    window.removeEventListener('blur', rest);
    el.removeEventListener('scroll', stop);
    sizes.disconnect();
    for (const m of moves) m.run.cancel();
    layer.remove();
  }

  window.addEventListener('keydown', typed, true);
  document.addEventListener('visibilitychange', hidden);
  window.addEventListener('blur', rest);
  (async () => {
    from = times[scene] || 0;
    const answer = await askMoves({ ...ask, from });
    if (over || document.hidden || !answer.moves.length) return;
    ({ seconds } = answer);
    const scale = window.devicePixelRatio;
    // What they were made for: the page, or the window, of which the page is a part.
    const r = el.getBoundingClientRect();
    const [left, top] = ask.whole ? [r.left, r.top] : [0, 0];
    moves = answer.moves.map((m) => {
      const piece = document.createElement('div');
      piece.style.cssText = `width:${m.wide / scale}px;height:${m.high / scale}px;background-image:url("${m.src}")`;
      layer.append(piece);
      return { ...m, piece };
    });
    clear();
    el.append(layer);
    for (const m of moves) {
      m.run = m.piece.animate(m.frames.map(([offset, x, y, turn, flap, opacity]) => ({
        offset, opacity, transform: `translate(${x / scale - left}px, ${y / scale - top}px) rotate(${turn}deg) scaleY(${flap})`,
      })), { duration: seconds * 1000, fill: 'both' });
    }
    moves[0].run.finished.then(rest, () => {});
    // They lie on the still picture, not on what scrolls over it.
    el.addEventListener('scroll', stop, { passive: true });
    for (const e of el.querySelectorAll(words)) sizes.observe(e);
  })();
  return stop;
}
