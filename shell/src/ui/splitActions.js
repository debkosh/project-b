// What a tab's menu and a page's handle do in a split (docs/split-view.md), each telling a
// screen reader, as the row it was on may be gone.

import { endSplit, splitMoves, splitTab, swapInSplit, unsplitTab } from '@/sdk/splits.js';
import { say } from './say.js';

export function takeOut(tab) {
  unsplitTab(tab);
  say('Taken out of split');
}

export function separate(split) {
  endSplit(split);
  say('Tabs separated');
}

// moveInSplit is Move in Split, a menu item for whom dragging is no way to: the places the
// tab's page can go in its split, each one step. tab stays the active one and keeps the
// keyboard, as Go makes a tab it puts in a split active, so it can move again. [] with nowhere
// to go. area is the element the split's pages fill, gap the pixels between them.
export function moveInSplit(split, tab, area, gap) {
  const { width, height } = area.getBoundingClientRect();
  const items = splitMoves(split.root, tab, width, height, gap).map(({ side, label, said, beside, swap }) => ({
    label,
    run: () => {
      if (swap) swapInSplit(tab, beside);
      else splitTab(tab, beside, side);
      say(said);
    },
  }));
  return items.length ? [{ label: 'Move in Split', items }] : [];
}
