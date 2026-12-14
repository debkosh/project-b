// A floating bar a swipe puts away, as a phone's own do (docs/ux-guide.md, "Swipe away"): past
// the slop, 8px, so a tap on its buttons never drags it, the bar follows the finger along the
// way that won, one of ways ('down', 'sideways'), never diagonally and never up. Once letting
// go would put it away, past half its height down or a third of its width sideways, it is
// armed and shows it at once, at half its opacity, and back to whole if the finger comes back
// short. Let go armed, or flung that way at half a pixel a millisecond, it slides off that way
// and fades, then close() runs; let go short, it eases back. Reduced motion: no follow, and a
// swipe past the slop its way closes it at once. A finger that goes another way first is left
// alone, to the page's scrolling. Its own pointer events are left to it, and the pointer is
// taken only once a drag has its way, so a tap still reaches the button under it. A Svelte action as it is:
// use:swipeAway={{ close, ways: ['down', 'sideways'], held }}; held(true) as a press starts,
// held(false, moved) as it ends, moved whether it dragged, so a drag's lift is no tap.
const SLOP = 8;
const FLING = 0.5;

export function swipeAway(node, options) {
  let o = options;
  let start = null;
  let axis = null;
  let last = null;
  let going = false;
  const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
  const reach = () => (axis === 'x' ? node.offsetWidth / 3 : node.offsetHeight / 2);
  const ease = 'var(--motion) var(--ease)';

  const place = (x, y, armed) => {
    node.style.transform = x || y ? `translate(${x}px, ${y}px)` : '';
    node.style.opacity = armed ? '0.5' : '';
  };

  const reset = () => {
    node.style.transition = '';
    node.style.transform = '';
    node.style.opacity = '';
  };

  function down(e) {
    if (going) return;
    start = { x: e.clientX, y: e.clientY };
    last = { x: e.clientX, y: e.clientY, t: Date.now(), v: 0 };
    axis = null;
    o.held?.(true);
  }

  function move(e) {
    if (start === null || axis === 'none') return;
    const x = e.clientX - start.x;
    const y = e.clientY - start.y;
    if (axis === null) {
      if (Math.hypot(x, y) < SLOP) return;
      const way = Math.abs(x) >= Math.abs(y) ? 'sideways' : y > 0 ? 'down' : 'up';
      axis = o.ways.includes(way) ? (way === 'sideways' ? 'x' : 'y') : 'none';
      if (axis === 'none') return;
      if (still()) {
        start = null;
        o.held?.(false, true);
        o.close();
        return;
      }
      node.setPointerCapture?.(e.pointerId);
      // Under the finger it moves with no delay; only its opacity eases.
      node.style.transition = `opacity ${ease}`;
    }
    const t = Date.now();
    const along = axis === 'x' ? e.clientX - last.x : e.clientY - last.y;
    last = { x: e.clientX, y: e.clientY, t, v: along / Math.max(1, t - last.t) };
    const d = axis === 'x' ? x : Math.max(0, y);
    place(axis === 'x' ? d : 0, axis === 'y' ? d : 0, Math.abs(d) > reach());
  }

  function up(e) {
    if (start === null) return;
    const x = e.clientX - start.x;
    const y = e.clientY - start.y;
    const moved = axis !== null && axis !== 'none';
    const swiped =
      (axis === 'x' && (Math.abs(x) > reach() || (Math.abs(last.v) > FLING && Math.sign(last.v) === Math.sign(x)))) ||
      (axis === 'y' && (y > reach() || last.v > FLING));
    start = null;
    o.held?.(false, moved);
    if (!swiped) {
      if (moved) {
        node.style.transition = `transform ${ease}, opacity ${ease}`;
        place(0, 0, false);
      }
      return;
    }
    going = true;
    node.style.transition = `transform ${ease}, opacity ${ease}`;
    node.style.transform = axis === 'x' ? `translate(${Math.sign(x) * innerWidth}px, 0)` : `translate(0, ${node.offsetHeight + 24}px)`;
    node.style.opacity = '0';
    let done = false;
    const ended = (t) => t.target === node && t.propertyName === 'transform' && gone();
    const gone = () => {
      if (done) return;
      done = true;
      going = false;
      node.removeEventListener('transitionend', ended);
      reset();
      o.close();
    };
    node.addEventListener('transitionend', ended);
    // Should its transitionend never come.
    setTimeout(gone, 400);
  }

  function cancel() {
    if (start === null) return;
    start = null;
    o.held?.(false, axis !== null && axis !== 'none');
    node.style.transition = `transform ${ease}, opacity ${ease}`;
    place(0, 0, false);
  }

  node.addEventListener('pointerdown', down);
  node.addEventListener('pointermove', move);
  node.addEventListener('pointerup', up);
  node.addEventListener('pointercancel', cancel);
  return {
    update(next) {
      o = next;
    },
    destroy() {
      node.removeEventListener('pointerdown', down);
      node.removeEventListener('pointermove', move);
      node.removeEventListener('pointerup', up);
      node.removeEventListener('pointercancel', cancel);
    },
  };
}
