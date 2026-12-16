// A switcher card's gestures, as an action: use:gesture={{ id, onclose, onmenu, ondrop }}.
// Each shows how far it has gone (docs/ux-guide.md, "Swipes and drags"). A swipe sideways
// follows the finger at full opacity, over its neighbour; past a third of its width it is
// armed, its contents at half, its surface solid, and
// back short it isn't; let go armed, or flung, it slides out and closes (onclose); short, it
// eases back. Held still for a moment it lifts: let go where it is, it opens its menu
// (onmenu); moved, it follows the finger, the card under it outlined in the accent as the
// one it would go to, and let go over that card, ondrop(target) gets its element; over none,
// it eases back to its place. A tap is left to the card's own click. The slop and the fling
// are swipeAway's.
import { FLING, SLOP, STOPPED } from '@/ui/swipeAway.js';

import { motionMs } from '@/ui/motion.js';

const hold = 350;

export function gesture(el, params) {
  let p = params;
  let start = null;
  let timer = 0;
  let mode = '';
  // While lifted, the grid mustn't scroll under the finger; while swiped, the card has the
  // touch: Chromium cancels a touch's pointer after its first move unless its touchmoves are
  // taken, and the card then snapped back under every real swipe.
  const still = (e) => (mode === 'lift' || mode === 'swipe') && e.cancelable && e.preventDefault();
  el.addEventListener('touchmove', still, { passive: false });
  // A phone's own long press comes while the finger is still down: the lift has it.
  const press = (e) => {
    if (start) {
      e.preventDefault();
      e.stopPropagation();
    }
  };
  el.addEventListener('contextmenu', press, true);
  // After a swipe or a lift, the click that follows mustn't open the card.
  const eat = (c) => c.stopImmediatePropagation();
  const noClick = () => {
    el.addEventListener('click', eat, { capture: true, once: true });
    setTimeout(() => el.removeEventListener('click', eat, { capture: true }), 300);
  };

  let last = null;
  let target = null;

  // The card a lifted one is over, outlined as where it would go.
  function over(x, y) {
    el.style.visibility = 'hidden';
    const under = document.elementFromPoint(x, y)?.closest('[data-tab], [data-group]');
    el.style.visibility = '';
    const next = under && under !== el && !el.contains(under) ? under : null;
    if (next === target) return next;
    target?.classList.remove('drop-target');
    next?.classList.add('drop-target');
    target = next;
    return next;
  }

  // Lifted, the card is in the browser's top layer, as a popover, so neither the grid's scroll
  // nor a bar cuts it off anywhere on screen. It stays where it is in the document and keeps
  // the finger; an empty box of its height holds its place in the grid.
  let slot = null;
  function raise(r) {
    lower();
    slot = document.createElement('div');
    slot.style.height = `${r.height}px`;
    el.before(slot);
    Object.assign(el.style, { left: `${r.left}px`, top: `${r.top}px`, width: `${r.width}px`, height: `${r.height}px` });
    el.popover = 'manual';
    el.showPopover();
  }

  function lower() {
    if (!slot) return;
    el.popover = null;
    Object.assign(el.style, { left: '', top: '', width: '', height: '' });
    slot.remove();
    slot = null;
  }

  // Back in its place: at once, or eased there, as after a drag let go short.
  function reset(eased = false) {
    clearTimeout(timer);
    target?.classList.remove('drop-target');
    target = null;
    el.classList.remove('lifted', 'swiping', 'armed');
    start = null;
    mode = '';
    const moved = el.style.transform !== '' || el.style.translate !== '';
    el.style.scale = '';
    el.style.opacity = '';
    if (!eased || !moved) {
      lower();
      el.style.transform = '';
      el.style.translate = '';
      el.style.transformOrigin = '';
      el.style.transition = '';
      return;
    }
    el.style.transition = 'transform var(--motion) var(--ease), translate var(--motion) var(--ease), scale var(--motion) var(--ease)';
    el.style.transform = '';
    el.style.translate = '';
    const ms = motionMs(el);
    setTimeout(() => {
      if (el.style.transform !== '' || el.style.translate !== '') return;
      lower();
      el.style.transition = '';
      el.style.transformOrigin = '';
    }, ms);
  }

  function down(e) {
    // A button on the card, or a group card's tab, is its own.
    if (e.button > 0 || e.target.closest('button, .member')) return;
    start = { x: e.clientX, y: e.clientY };
    last = { x: e.clientX, t: Date.now(), v: 0 };
    mode = '';
    el.setPointerCapture(e.pointerId);
    timer = setTimeout(() => {
      mode = 'lift';
      // It grows, and over a target shrinks, around the finger.
      const r = el.getBoundingClientRect();
      raise(r);
      el.style.transformOrigin = `${start.x - r.left}px ${start.y - r.top}px`;
      el.classList.add('lifted');
    }, hold);
  }

  function move(e) {
    if (!start) return;
    const dx = e.clientX - start.x;
    const dy = e.clientY - start.y;
    if (mode === '' && Math.hypot(dx, dy) > SLOP) {
      clearTimeout(timer);
      if (Math.abs(dx) > Math.abs(dy)) {
        mode = 'swipe';
        el.classList.add('swiping');
      } else {
        // A scroll of the grid: the browser has it.
        start = null;
        return;
      }
    }
    if (mode === 'swipe') {
      const t = Date.now();
      last = { x: e.clientX, t, v: (e.clientX - last.x) / Math.max(1, t - last.t) };
      // With reduced motion it doesn't follow, nor arm: let go past a third, it closes.
      if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
      el.style.transform = `translateX(${dx}px)`;
      el.classList.toggle('armed', Math.abs(dx) > el.offsetWidth / 3);
    } else if (mode === 'lift') {
      // Over a target it is small, at 0.6, so most of the target shows; off one, lifted.
      el.style.translate = `${dx}px ${dy}px`;
      el.style.scale = over(e.clientX, e.clientY) ? '0.6' : '1.04';
    }
  }

  function up(e) {
    if (!start) return reset();
    const dx = e.clientX - start.x;
    const dy = e.clientY - start.y;
    const was = mode;
    if (was) noClick();
    const flung = last && Date.now() - last.t <= STOPPED && Math.abs(last.v) > FLING && Math.sign(last.v) === Math.sign(dx);
    if (was === 'swipe' && (Math.abs(dx) > el.offsetWidth / 3 || flung)) {
      el.style.transition = 'transform var(--motion) var(--ease)';
      el.style.transform = `translateX(${Math.sign(dx) * el.offsetWidth * 1.5}px)`;
      start = null;
      clearTimeout(timer);
      // Once it has slid away, in the design system's --motion.
      setTimeout(() => {
        reset();
        p.onclose();
      }, motionMs(el));
      return;
    }
    if (was === 'lift') {
      if (Math.hypot(dx, dy) < 12) {
        reset();
        p.onmenu();
        return;
      }
      const under = over(e.clientX, e.clientY);
      if (under) {
        // It shrinks into the target and is gone, and the target becomes the group's card.
        start = null;
        const t = under.getBoundingClientRect();
        const ms = motionMs(el);
        el.style.transition = 'translate var(--motion) var(--ease), scale var(--motion) var(--ease), opacity var(--motion) var(--ease)';
        el.style.translate = `${dx + t.left + t.width / 2 - e.clientX}px ${dy + t.top + t.height / 2 - e.clientY}px`;
        el.style.scale = '0';
        el.style.opacity = '0';
        setTimeout(() => {
          reset();
          p.ondrop(under);
        }, ms);
        return;
      }
    }
    reset(true);
  }

  el.addEventListener('pointerdown', down);
  el.addEventListener('pointermove', move);
  el.addEventListener('pointerup', up);
  el.addEventListener('pointercancel', () => reset(true));
  return {
    update: (next) => (p = next),
    destroy: () => {
      clearTimeout(timer);
      slot?.remove();
      el.removeEventListener('touchmove', still);
      el.removeEventListener('contextmenu', press, true);
    },
  };
}
