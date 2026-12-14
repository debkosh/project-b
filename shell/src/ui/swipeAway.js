// A floating bar a swipe puts away, as a phone's own do (docs/ux-guide.md, "Swipes and drags"):
// past the slop, 8px, so a tap on its buttons never drags it, the bar follows the finger along
// the way that won, one of ways ('down', 'sideways', 'up'), never diagonally. Once letting go
// would put it away, past half its height down or up or a third of its width sideways, it is
// armed and shows it at once with the class armed, and loses it if the finger comes back short:
// the bar fades its own contents from it, to half, its surface staying solid over what is under.
// A bar's surface at half mixed its words with those under it.
// Let go armed, or flung that way at half a pixel a millisecond, it slides off that way and
// fades, then close(way, d) runs; let go short, it eases back. Reduced motion: no follow, and
// a swipe past the slop its way closes it at once. A finger that goes another way first is
// left alone, to the page's scrolling. Its own pointer events are left to it, and the pointer
// is taken only once a drag has its way, so a tap still reaches the button under it.
//
// A Svelte action: use:swipeAway={{ close, ways: ['down', 'sideways'], held }}; held(true) as a
// press starts, held(false, moved) as it ends, moved whether it dragged, so a drag's lift is no
// tap. A gesture that draws its own feedback, as the bar's tab switch or pull to reload, gives
// follow: false and is told instead: progress(way, d) as the finger moves, d its distance that
// way (sideways signed, to the right positive; down or up may go below 0, the other way);
// armed(way, on) as it crosses reach(way), the distance that arms it, in px; back(way) as it is
// let go short, to ease its own drawing back; and close(way, d) let go armed or flung, at once.
// With reduced motion such a gesture is told nothing as it moves, and acts on the lift past
// reach, as before it drew anything.
// The slop, the fling and the stop every phone drag shares, as the switcher's cards' (gesture.js).
export const SLOP = 8;
export const FLING = 0.5;
// A finger still this long before it lifts was not flung.
export const STOPPED = 100;

export function swipeAway(node, options) {
  let o = options;
  let start = null;
  let axis = null;
  let way = null;
  let last = null;
  let lit = false;
  let going = false;
  const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
  const reach = () => o.reach?.(way) ?? (axis === 'x' ? node.offsetWidth / 3 : node.offsetHeight / 2);
  const follows = () => o.follow !== false;
  const ease = 'var(--motion) var(--ease)';

  // Its distance along its way: sideways signed, down or up positive that way.
  const along = (x, y) => (way === 'sideways' ? x : way === 'up' ? -y : y);

  const place = (x, y, armed) => {
    node.style.transform = x || y ? `translate(${x}px, ${y}px)` : '';
    node.classList.toggle('armed', armed);
  };

  const reset = () => {
    node.style.transition = '';
    node.style.transform = '';
    node.style.opacity = '';
    node.classList.remove('armed');
  };

  function down(e) {
    if (going) return;
    start = { x: e.clientX, y: e.clientY };
    last = { x: e.clientX, y: e.clientY, t: Date.now(), v: 0 };
    axis = null;
    way = null;
    lit = false;
    o.held?.(true);
  }

  function move(e) {
    if (start === null || axis === 'none') return;
    const x = e.clientX - start.x;
    const y = e.clientY - start.y;
    if (axis === null) {
      if (Math.hypot(x, y) < SLOP) return;
      const won = Math.abs(x) >= Math.abs(y) ? 'sideways' : y > 0 ? 'down' : 'up';
      if (!o.ways.includes(won)) {
        axis = 'none';
        return;
      }
      way = won;
      axis = way === 'sideways' ? 'x' : 'y';
      if (still()) {
        // A gesture that draws its own waits for the lift, past reach; a bar goes at once.
        if (!follows()) return;
        start = null;
        o.held?.(false, true);
        o.close(way, along(x, y));
        return;
      }
      node.setPointerCapture?.(e.pointerId);
      // Under the finger it moves with no delay; only its opacity eases.
      if (follows()) node.style.transition = `opacity ${ease}`;
    }
    const t = Date.now();
    const step = axis === 'x' ? e.clientX - last.x : e.clientY - last.y;
    last = { x: e.clientX, y: e.clientY, t, v: step / Math.max(1, t - last.t) };
    if (still()) return;
    const d = along(x, y);
    const armed = Math.abs(d) > reach() && (way === 'sideways' || d > 0);
    if (follows()) {
      const shown = way === 'sideways' ? d : Math.max(0, d) * (way === 'up' ? -1 : 1);
      place(axis === 'x' ? shown : 0, axis === 'y' ? shown : 0, armed);
      return;
    }
    o.progress?.(way, d);
    if (armed !== lit) {
      lit = armed;
      o.armed?.(way, armed);
    }
  }

  function up(e) {
    if (start === null) return;
    const x = e.clientX - start.x;
    const y = e.clientY - start.y;
    const moved = axis !== null && axis !== 'none';
    const d = moved ? along(x, y) : 0;
    // A fling counts its way only: the last step's speed, along the way it went, and only
    // while the finger still moved as it lifted, not after it stopped.
    const v = Date.now() - last.t > STOPPED ? 0 : way === 'up' ? -last.v : last.v;
    const swiped =
      moved &&
      ((way === 'sideways' && (Math.abs(d) > reach() || (Math.abs(v) > FLING && Math.sign(v) === Math.sign(d)))) ||
        (way !== 'sideways' && (d > reach() || (!still() && v > FLING && d > 0))));
    start = null;
    o.held?.(false, moved);
    if (!follows()) {
      if (swiped) o.close(way, d);
      else if (moved) o.back?.(way);
      return;
    }
    if (!swiped) {
      if (moved) {
        node.style.transition = `transform ${ease}, opacity ${ease}`;
        place(0, 0, false);
      }
      return;
    }
    going = true;
    node.style.transition = `transform ${ease}, opacity ${ease}`;
    node.style.transform =
      way === 'sideways'
        ? `translate(${Math.sign(d) * innerWidth}px, 0)`
        : `translate(0, ${(way === 'up' ? -1 : 1) * (node.offsetHeight + 24)}px)`;
    node.style.opacity = '0';
    let done = false;
    const ended = (t) => t.target === node && t.propertyName === 'transform' && gone();
    const gone = () => {
      if (done) return;
      done = true;
      going = false;
      node.removeEventListener('transitionend', ended);
      reset();
      o.close(way, d);
    };
    node.addEventListener('transitionend', ended);
    // Should its transitionend never come.
    setTimeout(gone, 400);
  }

  function cancel() {
    if (start === null) return;
    start = null;
    const moved = axis !== null && axis !== 'none';
    o.held?.(false, moved);
    if (!follows()) {
      if (moved) o.back?.(way);
      return;
    }
    node.style.transition = `transform ${ease}, opacity ${ease}`;
    place(0, 0, false);
  }

  // A touch's moves go to the page's scrolling unless taken: Chromium cancels the pointer after
  // the first touchmove, touch-action none or not. Once a drag has its way, its touchmoves are
  // the bar's; before that, a tap or a sideways scroll inside it is untouched.
  const hold = (e) => {
    if (start !== null && (axis === 'x' || axis === 'y')) e.preventDefault();
  };

  // From the press to the lift, the pointer is followed at the window: a mouse, unlike a
  // finger, isn't held by what it pressed, and a press on a thin handle left it at once.
  const win = node.ownerDocument.defaultView;
  let id = null;
  const onMove = (e) => e.pointerId === id && move(e);
  const onEnd = (e) => {
    if (e.pointerId !== id) return;
    unfollow();
    if (e.type === 'pointerup') up(e);
    else cancel();
  };
  function unfollow() {
    id = null;
    win.removeEventListener('pointermove', onMove);
    win.removeEventListener('pointerup', onEnd);
    win.removeEventListener('pointercancel', onEnd);
  }
  const pressed = (e) => {
    // A second finger while one drags is left alone; any other press ends one whose lift
    // never reached this window, as a tap's in the checks did, which else held every press.
    if (id !== null && id !== e.pointerId && e.pointerType === 'touch' && start !== null && (axis === 'x' || axis === 'y')) return;
    unfollow();
    id = e.pointerId;
    win.addEventListener('pointermove', onMove);
    win.addEventListener('pointerup', onEnd);
    win.addEventListener('pointercancel', onEnd);
    down(e);
  };

  node.addEventListener('pointerdown', pressed);
  node.addEventListener('touchmove', hold, { passive: false });
  return {
    update(next) {
      o = next;
    },
    destroy() {
      node.removeEventListener('pointerdown', pressed);
      node.removeEventListener('touchmove', hold);
      unfollow();
    },
  };
}
