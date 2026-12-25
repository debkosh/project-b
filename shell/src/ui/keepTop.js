// A scrolled list keeps the row at its top when a change of width changes its rows' height,
// as a narrow page's two-line rows do (Bookmarks, History, Downloads): the browser's own
// scroll anchoring leaves off when the list's own style changes with it.
//
//   const content = ref(null);
//   keepTop(content);
//   <main ref="content">

import { onBeforeUnmount, watch } from 'vue';

export function keepTop(box) {
  // The row at the top, and how far from the top it is, as last drawn: by the time a resize
  // is told, the rows have moved.
  let row = null;
  let from = 0;
  const offset = (el) => el.getBoundingClientRect().top - box.value.getBoundingClientRect().top;
  function look() {
    row = null;
    if (!box.value?.scrollTop) return;
    const r = box.value.getBoundingClientRect();
    // Between two rows, or beside a day's heading, a little lower.
    for (let y = 1; y < 80 && !row; y += 12) row = document.elementFromPoint(r.left + r.width / 2, r.top + y)?.closest('.row') || null;
    if (row) from = offset(row);
  }
  function resized() {
    if (row?.isConnected && box.value) box.value.scrollTop += offset(row) - from;
  }
  // A row added, removed or opened out moves the others with no scroll.
  const changed = new MutationObserver(look);
  watch(box, (el, old) => {
    old?.removeEventListener('scroll', look);
    changed.disconnect();
    el?.addEventListener('scroll', look, { passive: true });
    if (el) changed.observe(el, { childList: true, subtree: true });
  });
  window.addEventListener('resize', resized);
  onBeforeUnmount(() => {
    window.removeEventListener('resize', resized);
    changed.disconnect();
  });
}
