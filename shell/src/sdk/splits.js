// Go's splits (docs/split-view.md) as a shell lays them out: which tabs show, where each pane
// and divider lies, and what a dragged divider does. A split is {id, root}; a node of root is
// a pane, {tab}, or {dir, parts, sizes}, a row or a column of parts with their shares. No
// DOM here, so every shell draws from the same places in its own look.

import { send } from './channel.js';

// No pane is made narrower or shorter than these, in pixels.
export const smallest = { row: 240, column: 160 };

// tabsOf is the tabs of a node's panes, left to right and top to bottom.
export const tabsOf = (node) => (node.parts ? node.parts.flatMap(tabsOf) : [node.tab]);

// splitOf is the split a tab is in, if any.
export const splitOf = (state, id) => (state.splits || []).find((s) => tabsOf(s.root).includes(id));

// shownRoot is what the window shows: the active tab's split, or the active tab alone, as a
// node; null with no tab. A page in full screen is alone, and so is every page on Android,
// whose engine shows one.
export function shownRoot(state) {
  if (!state.active) return null;
  const alone = state.platform === 'android' || state.pageFullScreen === state.active;
  return (!alone && splitOf(state, state.active)?.root) || { tab: state.active };
}

// A length is {of, px}: a share of the room the split has, and pixels beside it, so a pane
// follows the window in CSS alone.
const css = ({ of, px }) => `calc(${of * 100}% + ${px}px)`;

// place says where each pane and divider of root lies, gap pixels apart: panes, {tab, style},
// and dividers, {node, i, dir, style}, the one after part i of node.
export function place(root, gap) {
  const panes = [];
  const dividers = [];
  const style = (x, y, w, h) => ({ left: css(x), top: css(y), width: css(w), height: css(h) });
  const lay = (node, x, y, w, h) => {
    if (!node.parts) {
      panes.push({ tab: node.tab, style: style(x, y, w, h) });
      return;
    }
    const across = node.dir === 'row';
    const room = across ? w : h;
    const free = { of: room.of, px: room.px - gap * (node.parts.length - 1) };
    let at = across ? x : y;
    node.parts.forEach((part, i) => {
      const size = { of: free.of * node.sizes[i], px: free.px * node.sizes[i] };
      if (across) lay(part, at, y, size, h);
      else lay(part, x, at, w, size);
      at = { of: at.of + size.of, px: at.px + size.px };
      if (i === node.parts.length - 1) return;
      const wide = { of: 0, px: gap };
      dividers.push({ node, i, dir: node.dir, style: across ? style(at, y, wide, h) : style(x, at, w, wide) });
      at = { of: at.of, px: at.px + gap };
    });
  };
  if (root) lay(root, { of: 0, px: 0 }, { of: 0, px: 0 }, { of: 1, px: 0 }, { of: 1, px: 0 });
  return { panes, dividers };
}

// rowOf is a split's row in a list of tabs, from its tabs in order: parts, {tab, named}, and
// more, the tabs there is no room for; named is the one that keeps its name when they can't
// all, as only two do: the active one, else the first. The others are icons, icons of them
// at most, counting the place that says how many more.
export function rowOf(tabs, active, icons) {
  const named = (tabs.find((t) => t.id === active) || tabs[0])?.id;
  if (tabs.length <= 2) return { named, parts: tabs.map((tab) => ({ tab, named: true })), more: [] };
  const rest = tabs.filter((t) => t.id !== named);
  const kept = rest.length > icons ? rest.slice(0, Math.max(0, icons - 1)) : rest;
  return {
    named,
    parts: tabs.filter((t) => t.id === named || kept.includes(t)).map((tab) => ({ tab, named: tab.id === named })),
    more: rest.filter((t) => !kept.includes(t)),
  };
}

// drawing is a split as a small picture, width by height with gap between its panes: each
// pane {tab, x, y, w, h}, for a tab list's row to show how the split lies.
export function drawing(root, width, height, gap) {
  const out = [];
  const lay = (node, x, y, w, h) => {
    if (!node.parts) {
      out.push({ tab: node.tab, x, y, w, h });
      return;
    }
    const across = node.dir === 'row';
    const free = (across ? w : h) - gap * (node.parts.length - 1);
    let at = across ? x : y;
    node.parts.forEach((part, i) => {
      const size = free * node.sizes[i];
      if (across) lay(part, at, y, size, h);
      else lay(part, x, at, w, size);
      at += size + gap;
    });
  };
  lay(root, 0, 0, width, height);
  return out;
}

// least is the least room a node can have along dir with every pane its smallest size.
function least(node, dir, gap) {
  if (!node.parts) return smallest[dir];
  const each = node.parts.map((p) => least(p, dir, gap));
  return node.dir === dir ? each.reduce((a, b) => a + b, 0) + gap * (each.length - 1) : Math.max(...each);
}

// A divider being dragged, the k'th place gave for root, pressed at x, y with the split width
// by height pixels: grabDivider starts it and dragDivider follows the pointer, each giving
// the hold, whose drawn is root with the sizes so far.
export function grabDivider(root, k, x, y, width, height, gap) {
  const { node, i } = place(root, gap).dividers[k];
  return { root, node, i, x, y, room: roomOf(root, node, width, height, gap), drawn: root };
}

export function dragDivider(hold, x, y, gap) {
  const { root, node, i, room } = hold;
  const sizes = shifted(node, node.sizes, i, node.dir === 'row' ? x - hold.x : y - hold.y, room, gap);
  const sized = (n) => (n === node ? { ...n, sizes } : n.parts ? { ...n, parts: n.parts.map(sized) } : n);
  return { ...hold, drawn: sized(root) };
}

// roomOf is the pixels node, somewhere in root, has along its own dir for its parts, out of
// the split's width and height.
function roomOf(root, node, width, height, gap) {
  const find = (n, w, h) => {
    if (!n.parts) return 0;
    const across = n.dir === 'row';
    const free = (across ? w : h) - gap * (n.parts.length - 1);
    if (n === node) return free;
    for (let i = 0; i < n.parts.length; i++) {
      const size = free * n.sizes[i];
      const found = find(n.parts[i], across ? size : w, across ? h : size);
      if (found) return found;
    }
    return 0;
  };
  return find(root, width, height);
}

// shifted is the sizes of node with its divider after part i moved by px from where sizes has
// it, out of room pixels, both sides keeping the least they need, or what they have if less.
function shifted(node, sizes, i, px, room, gap) {
  const [a, b] = [sizes[i], sizes[i + 1]];
  const [la, lb] = [least(node.parts[i], node.dir, gap) / room, least(node.parts[i + 1], node.dir, gap) / room];
  const by = Math.min(Math.max(px / room, Math.min(0, la - a)), Math.max(0, b - lb));
  return sizes.map((s, k) => (k === i ? a + by : k === i + 1 ? b - by : s));
}

// sideFor is where a new pane goes beside one of width by height when nobody said: to its
// right, else under it, else '' with room for neither.
export function sideFor(width, height, gap) {
  if (width >= 2 * smallest.row + gap) return 'right';
  return height >= 2 * smallest.column + gap ? 'bottom' : '';
}

// What a shell asks of Go.
export const splitTab = (id, beside, side) => send({ t: 'splitTab', id, with: beside, side });
export const sizeSplit = (split, root) => send({ t: 'sizeSplit', split, root });
export const unsplitTab = (id) => send({ t: 'unsplitTab', id });
export const endSplit = (split) => send({ t: 'endSplit', split });
export const moveSplit = (split, before) => send({ t: 'moveSplit', split, id: before });
