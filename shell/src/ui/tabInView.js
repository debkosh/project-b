// Keeps the active tab in view in the list that scrolls the tabs, a side list or a strip
// (docs/shells.md, rule 37). Its row comes whole into view, the list moving as little as it
// takes, when another tab becomes active, when the active one is moved, and when the list is
// first drawn or shown again. A resize, of the list or of a tab, as one whose page's title
// comes, keeps it in view if it was. Nothing else scrolls the
// list, so a tab that opens, closes or moves elsewhere never pulls it from under someone who
// scrolls it. It jumps, with no motion of its own, so there is none to reduce.
//
// A Svelte action, use:tabInView, and a Vue directive, v-tab-in-view with vTabInView below,
// on the element that scrolls. It reads what every shell's tabs have, data-tab and
// aria-selected, so a shell tells it nothing. of is a selector for the row a tab is in, for a
// list that draws several tabs in one: a Terminal window's chip.

// The scroll that brings the stretch from start to end into the view from from to to: its end,
// then its start, which wins for a row longer than the view.
const into = (start, end, from, to) => Math.min(Math.max(0, end - to), start - from) || 0;
// Whole pixels, away from the edge.
const whole = (n) => (n > 0 ? Math.ceil(n) : Math.floor(n));

// moved says tab changed places among the others: the rest are in the same order, and it
// isn't after as many of them. A tab that came or went before it doesn't move it.
function moved(tab, was, now) {
  const both = (list, other) => list.filter((id) => other.includes(id));
  const a = both(was, now);
  const b = both(now, was);
  const rest = (list) => list.filter((id) => id !== tab).join();
  return a.indexOf(tab) !== b.indexOf(tab) && rest(a) === rest(b);
}

export function tabInView(list, of = '[data-tab]') {
  let active = null;
  let order = [];
  // Whether the active tab's row was whole in view when last looked at.
  let seen = false;
  // Whether the list is drawn: hidden, it has no size, and no place for anything.
  let drawn = false;
  // Where the list was last seen scrolled to.
  let at = '';
  // The rows whose size is watched.
  let rows = new Set();

  // How far the list is to scroll, across and down; 0 and 0 with the row whole in view. Not
  // scrollIntoView, which also scrolls what the list is in, as a sidebar folded to no width.
  function away() {
    const row = list.querySelector('[data-tab][aria-selected="true"]')?.closest(of);
    if (!row) return null;
    const r = row.getBoundingClientRect();
    // The view is inside the list's border, such as the line before Minimal's first tab.
    const box = list.getBoundingClientRect();
    const left = box.left + list.clientLeft;
    // What stays at the top over the rows after it, as Curve's New Tab does, covers them there.
    const over = list.querySelector('[data-over-tabs]');
    const under = over && over.compareDocumentPosition(row) & Node.DOCUMENT_POSITION_FOLLOWING ? over.offsetHeight : 0;
    const top = box.top + list.clientTop;
    return {
      x: list.scrollWidth > list.clientWidth ? into(r.left, r.right, left, left + list.clientWidth) : 0,
      y: list.scrollHeight > list.clientHeight ? into(r.top, r.bottom, top + under, top + list.clientHeight) : 0,
    };
  }

  function look() {
    if (!drawn) return;
    const by = away();
    // A fraction of a pixel, as a zoomed window leaves, hides nothing.
    seen = !!by && Math.abs(by.x) < 1 && Math.abs(by.y) < 1;
  }

  function show() {
    if (!drawn) return;
    const by = away();
    if (by) {
      list.scrollLeft += whole(by.x);
      list.scrollTop += whole(by.y);
    }
    at = where();
    look();
  }

  // A scroll that isn't show's own: that one's event comes a frame later, when a page's title
  // may have made the tab wider already, which size hears of only after it, and looking then
  // took the tab for one scrolled away from.
  const where = () => `${list.scrollLeft} ${list.scrollTop}`;
  function scrolled() {
    if (where() === at) return;
    at = where();
    look();
  }

  function changed() {
    const now = [...list.querySelectorAll('[data-tab]')].map((el) => el.dataset.tab);
    const tab = list.querySelector('[data-tab][aria-selected="true"]')?.dataset.tab ?? null;
    const brought = tab !== active || moved(tab, order, now);
    const same = order.join() === now.join();
    active = tab;
    order = now;
    const next = new Set([...list.querySelectorAll('[data-tab]')].map((el) => el.closest(of)));
    for (const row of rows) if (!next.has(row)) size.unobserve(row);
    for (const row of next) if (!rows.has(row)) size.observe(row);
    rows = next;
    if (brought) show();
    // The same tabs in the same order: a title changed at most, and if that changed a row's
    // size, size hears of it next and still needs to know whether the tab was in view.
    else if (!same) look();
  }

  // It also says each size once as it starts, and the list's is the list first drawn.
  const size = new ResizeObserver(() => {
    const was = drawn;
    drawn = list.clientWidth > 0 && list.clientHeight > 0;
    if (!was || seen) show();
  });
  size.observe(list);
  const changes = new MutationObserver(changed);
  changes.observe(list, { subtree: true, childList: true, attributeFilter: ['aria-selected'] });
  list.addEventListener('scroll', scrolled, { passive: true });
  changed();

  return {
    destroy() {
      changes.disconnect();
      size.disconnect();
      list.removeEventListener('scroll', scrolled);
    },
  };
}

const kept = new WeakMap();
export const vTabInView = {
  mounted: (el, { value }) => kept.set(el, tabInView(el, value)),
  unmounted: (el) => kept.get(el).destroy(),
};
