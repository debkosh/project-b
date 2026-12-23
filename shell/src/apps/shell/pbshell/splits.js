// Making and showing splits in the standard shell (docs/split-view.md): Go's, laid out by
// @/sdk/splits.js.

import { state } from '@/sdk/vue.js';
import { sideFor, splitOf, splitTab } from '@/sdk/splits.js';

// The frame between two pages of a split.
export const gap = 4;

// joined is the list's rows with the tabs of a split in one, { split, tabs, group }, where the
// first of them was. Android shows one page, so there each tab keeps its row.
export function joined(rows) {
  if (state.platform === 'android') return rows;
  const out = [];
  const done = new Set();
  for (const r of rows) {
    const split = r.tab && !r.pin && splitOf(state, r.tab.id);
    if (!split) out.push(r);
    else if (!done.has(split.id)) {
      done.add(split.id);
      out.push({ split, group: r.group, tabs: rows.filter((x) => x.tab && splitOf(state, x.tab.id) === split).map((x) => x.tab) });
    }
  }
  return out;
}

// roomBeside is the side of the active page where tab can go, '' when it can't be split with it
// or there is no room.
export function roomBeside(tab) {
  const active = state.tabs.find((t) => t.id === state.active);
  if (!active || state.platform === 'android' || state.webApp || tab.id === active.id) return '';
  if (tab.pin || active.pin || tab.workspace !== active.workspace || (tab.page && active.group)) return '';
  const page = document.querySelector(`.pane[data-page="${active.id}"]`)?.getBoundingClientRect();
  return page ? sideFor(page.width, page.height, gap) : '';
}

export const splitWithActive = (tab, side) => splitTab(tab.id, state.active, side);
