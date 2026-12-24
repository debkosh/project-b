// Where a tab let go over a page would split it (docs/split-view.md, Dragging): the boxes a
// shell draws over the page while a tab is dragged. Plain sums, so every shell has the same
// places and tools/split_boxes_check.mjs reads them without a browser. A rectangle is {x, y,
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
