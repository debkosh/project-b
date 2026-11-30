// A long list drawn as the person scrolls to it: the first rows at once, and more each time
// the list's end comes within a screen of view, so a page of 5,000 passwords or bookmarks
// opens as fast as one of a hundred (core/perf's big profile). The rows are all there to
// search and count; only drawing waits.
//
//   const { drawn, end } = growing(rows, () => filter.value);
//   <div v-for="r in drawn" ...>   <div ref="end" class="list-end" aria-hidden="true" />
//
// again, when given, is what starts the list from its first rows when it changes, such as a
// search or the folder shown; a list that changes otherwise, a row deleted or Go's new copy,
// keeps the rows drawn.

import { computed, onBeforeUnmount, ref, watch, nextTick } from 'vue';

// step is how many rows are drawn at a time.
export const step = 100;

// near is whether el, the list's end, is within a screen below what shows, where it is now:
// an observer's word can be from before the list came, when the end was at its top.
function near(el) {
  if (!el || el.offsetParent === null) return false;
  const r = el.getBoundingClientRect();
  return r.top <= 2 * innerHeight && r.bottom >= -innerHeight;
}

export function growing(list, again) {
  const limit = ref(step);
  const end = ref(null);
  const drawn = computed(() => (list.value.length > limit.value ? list.value.slice(0, limit.value) : list.value));
  if (again) watch(again, () => (limit.value = step));
  let observer = null;
  // An observer says when the end comes into the margin and not again while it stays there,
  // so once more rows are drawn it is asked afresh.
  const look = () => {
    if (!observer || !end.value) return;
    observer.unobserve(end.value);
    observer.observe(end.value);
  };
  if (typeof IntersectionObserver !== 'undefined') {
    observer = new IntersectionObserver(() => {
      if (!near(end.value) || limit.value >= list.value.length) return;
      limit.value += step;
      nextTick(look);
    }, { rootMargin: '100% 0px' });
  } else {
    limit.value = Infinity;
  }
  watch(end, (el, old) => {
    if (old) observer?.unobserve(old);
    if (el) observer?.observe(el);
  });
  onBeforeUnmount(() => observer?.disconnect());
  return { drawn, end };
}
