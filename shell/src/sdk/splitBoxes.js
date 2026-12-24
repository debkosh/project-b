// Where the pages of a split lie and where a tab can go in one (docs/split-view.md): the boxes
// a shell draws over a page while a tab is dragged, and a tab menu's Move in Split. Plain
// sums, so every shell has the same places and tools/split_boxes_check.mjs reads them without a
// browser. A rectangle is {x, y,
// w, h} in the window's pixels.

// No pane is made narrower or shorter than these, in pixels.
export const smallest = { row: 240, column: 160 };

const names = { left: 'Split left', right: 'Split right', top: 'Split above', bottom: 'Split below' };

// The share of a page's width that left and right each take where above and below fit too.
const beside = 0.3;

// splitBoxes is the boxes of a page at rect: {side, label, at, lands}, side as Go's splitTab
// has it. at is the box itself, which takes the pointer and stays put; lands is the half the
// new pane would have, gap pixels from the other, which the picked box is drawn as. A side is
// there only where both halves keep the smallest pane; none says there is no room.
export function splitBoxes(rect, gap) {
  const { x, y, w, h } = rect;
  const [halfW, halfH] = [(w - gap) / 2, (h - gap) / 2];
  const across = halfW >= smallest.row && h >= smallest.column;
  const down = halfH >= smallest.column && w >= smallest.row;
  const edge = down ? w * beside : w / 2;
  const [midX, midW] = across ? [x + edge, w - 2 * edge] : [x, w];
  const box = (side, at, lands) => ({ side, label: names[side], at, lands });
  return [
    ...(across
      ? [
          box('left', { x, y, w: edge, h }, { x, y, w: halfW, h }),
          box('right', { x: x + w - edge, y, w: edge, h }, { x: x + w - halfW, y, w: halfW, h }),
        ]
      : []),
    ...(down
      ? [
          box('top', { x: midX, y, w: midW, h: h / 2 }, { x, y, w, h: halfH }),
          box('bottom', { x: midX, y: y + h / 2, w: midW, h: h / 2 }, { x, y: y + h - halfH, w, h: halfH }),
        ]
      : []),
  ];
}

// boxAt is the box under the pointer, if any.
export const boxAt = (boxes, x, y) => boxes.find(({ at }) => x >= at.x && x < at.x + at.w && y >= at.y && y < at.y + at.h);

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

// without is node with tab id's pane gone, as Go's Node.only leaves it: its share goes to the
// part before it, or after it when it was first.
function without(node, id) {
  if (!node.parts) return node.tab === id ? null : node;
  const out = { dir: node.dir, parts: [], sizes: [] };
  let freed = 0;
  node.parts.forEach((part, i) => {
    const kept = without(part, id);
    if (kept) add(out, kept, node.sizes[i] + freed);
    else if (out.sizes.length) out.sizes[out.sizes.length - 1] += node.sizes[i];
    if (kept) freed = 0;
    else if (!out.sizes.length) freed += node.sizes[i];
  });
  return out.parts.length > 1 ? out : out.parts[0] || null;
}

// add puts part last in node, one that lies the same way giving node its own parts.
function add(node, part, share) {
  if (part.dir !== node.dir) {
    node.parts.push(part);
    node.sizes.push(share);
    return;
  }
  part.parts.forEach((p, i) => {
    node.parts.push(p);
    node.sizes.push(share * part.sizes[i]);
  });
}

// put is node with tab id in a pane at a side of tab beside's, as Go's Node.put.
function put(node, id, beside, side) {
  if (!node.parts) {
    if (node.tab !== beside) return node;
    const pane = { tab: id };
    const first = side === 'left' || side === 'top';
    return { dir: side === 'left' || side === 'right' ? 'row' : 'column', parts: first ? [pane, node] : [node, pane], sizes: [0.5, 0.5] };
  }
  const out = { dir: node.dir, parts: [], sizes: [] };
  node.parts.forEach((part, i) => add(out, put(part, id, beside, side), node.sizes[i]));
  return out;
}

const ways = [
  { side: 'left', other: 'right', label: 'Left', said: 'Moved left' },
  { side: 'right', other: 'left', label: 'Right', said: 'Moved right' },
  { side: 'top', other: 'bottom', label: 'Up', said: 'Moved up' },
  { side: 'bottom', other: 'top', label: 'Down', said: 'Moved down' },
];

// splitMoves is where tab id can go in its split, root, width by height pixels: a tab menu's
// Move in Split. Each is {side, label, said, beside, swap}. With a page on that side, swap, the
// two take each other's places, which there is always room for. With none that way or the
// other, as Down for one of two side by side, it goes to that side of the page next to it, by
// Go's splitTab, unless that leaves either under the smallest pane. Of several, the page is the
// one sharing the longest edge, then the upper, then the left one. A page already at that end
// isn't offered it.
export function splitMoves(root, id, width, height, gap) {
  const panes = drawing(root, width, height, gap);
  const me = panes.find((p) => p.tab === id);
  const near = [];
  for (const p of panes) {
    if (p === me) continue;
    const tall = Math.min(me.y + me.h, p.y + p.h) - Math.max(me.y, p.y);
    const wide = Math.min(me.x + me.w, p.x + p.w) - Math.max(me.x, p.x);
    const touch = (a, b) => Math.abs(b - a - gap) < 1;
    if (tall > 0 && touch(p.x + p.w, me.x)) near.push({ p, on: 'left', edge: tall });
    if (tall > 0 && touch(me.x + me.w, p.x)) near.push({ p, on: 'right', edge: tall });
    if (wide > 0 && touch(p.y + p.h, me.y)) near.push({ p, on: 'top', edge: wide });
    if (wide > 0 && touch(me.y + me.h, p.y)) near.push({ p, on: 'bottom', edge: wide });
  }
  // Edges are sums of shares, so two of one length differ by a hair.
  near.sort((a, b) => (Math.abs(b.edge - a.edge) > 1 ? b.edge - a.edge : a.p.y - b.p.y || a.p.x - b.p.x));
  return ways.flatMap((way) => {
    const there = near.find((n) => n.on === way.side);
    if (there) return [{ ...way, beside: there.p.tab, swap: true }];
    if (!near.length || near.some((n) => n.on === way.other)) return [];
    const beside = near[0].p.tab;
    const after = put(without(root, id), id, beside, way.side);
    const fits = drawing(after, width, height, gap).every((p) => (p.tab !== id && p.tab !== beside) || (p.w >= smallest.row && p.h >= smallest.column));
    return fits ? [{ ...way, beside, swap: false }] : [];
  });
}
