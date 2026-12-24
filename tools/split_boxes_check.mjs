// The boxes over a page while a tab is dragged (shell/src/sdk/splitBoxes.js): which sides a
// page of each size offers, that they cover it with no gap or overlap, and that no half is
// under the smallest pane. And where Move in Split can take a page.
import assert from 'node:assert/strict';
import { boxAt, drawing, smallest, splitBoxes, splitMoves } from '../shell/src/sdk/splitBoxes.js';

const sides = (w, h, gap) => splitBoxes({ x: 0, y: 0, w, h }, gap).map((b) => b.side).join(' ');
for (const gap of [4, 8]) {
  assert.equal(sides(1000, 700, gap), 'left right top bottom');
  assert.equal(sides(480 + gap, 320 + gap, gap), 'left right top bottom', 'both halves exactly the smallest');
  assert.equal(sides(479 + gap, 700, gap), 'top bottom', 'too narrow for two beside each other');
  assert.equal(sides(1000, 319 + gap, gap), 'left right', 'too short for two above each other');
  assert.equal(sides(479 + gap, 319 + gap, gap), '', 'no room');
  assert.equal(sides(239, 700, gap), '', 'a page already under the smallest width');
  assert.equal(sides(1000, 159, gap), '', 'a page already under the smallest height');

  for (const [w, h] of [[1000, 700], [400, 700], [1000, 300], [777, 555]]) {
    const page = { x: 240, y: 48, w, h };
    const boxes = splitBoxes(page, gap);
    for (let x = page.x + 0.5; x < page.x + w; x += 7) {
      for (let y = page.y + 0.5; y < page.y + h; y += 7) {
        const over = boxes.filter((b) => boxAt([b], x, y));
        assert.equal(over.length, 1, `${over.length} boxes at ${x}, ${y} of ${w} by ${h}`);
      }
    }
    assert.equal(boxAt(boxes, page.x - 1, page.y + 5), undefined, 'none outside the page');
    for (const { side, lands } of boxes) {
      assert.ok(lands.w >= smallest.row && lands.h >= smallest.column, `${side} lands too small`);
      const [a, whole] = side === 'left' || side === 'right' ? [lands.w, w] : [lands.h, h];
      assert.ok(Math.abs(2 * a + gap - whole) < 1e-9, `${side} isn't half`);
    }
  }
}
const at = splitBoxes({ x: 0, y: 0, w: 1000, h: 600 }, 8);
assert.equal(boxAt(at, 299, 10).side, 'left');
assert.equal(boxAt(at, 301, 10).side, 'top');
assert.equal(boxAt(at, 500, 301).side, 'bottom');
assert.equal(boxAt(at, 701, 599).side, 'right');
console.log('ok   the boxes over a page');

const t = (tab) => ({ tab });
const row = (...parts) => ({ dir: 'row', parts, sizes: parts.map(() => 1 / parts.length) });
const column = (...parts) => ({ ...row(...parts), dir: 'column' });
const moves = (root, id, w = 1200, h = 800) => splitMoves(root, id, w, h, 8).map((m) => `${m.label} ${m.swap ? 'swaps' : m.side} ${m.beside}`).join(', ');
assert.equal(moves(row(t(1), t(2)), 2), 'Left swaps 1, Up top 1, Down bottom 1', 'two side by side');
assert.equal(moves(row(t(1), t(2)), 1), 'Right swaps 2, Up top 2, Down bottom 2');
assert.equal(moves(row(t(1), t(2)), 2, 500, 300), 'Left swaps 1', 'too short to go above or below');
assert.equal(moves(row(t(1), t(2)), 2, 480, 300), 'Left swaps 1', 'two change places whatever room there is');
assert.equal(moves(row(t(1), t(2), t(3)), 3), 'Left swaps 2, Up top 2, Down bottom 2', 'one place at a time');
// Beside two of the same height: the upper one.
assert.equal(moves(row(t(1), column(t(2), t(3))), 1).split(', ')[0], 'Right swaps 2');
// Beside two of different heights: the taller, though it is the lower.
assert.equal(moves(row(t(1), { ...column(t(2), t(3)), sizes: [0.3, 0.7] }), 1).split(', ')[0], 'Right swaps 3');
assert.equal(moves(row(t(1), column(t(2), t(3))), 2, 1600, 700), 'Left swaps 1, Down swaps 3', 'at the top and the right already');
assert.equal(moves(row(t(1), column(t(2), t(3))), 1, 1600, 700), 'Right swaps 2, Up top 2, Down bottom 2', 'at the left already');
assert.equal(moves(row(column(t(1), t(2)), column(t(3), t(4))), 2), 'Right swaps 4, Up swaps 1', 'one of four, a way for each page beside it');
// No place is beside the page itself, whatever way the split lies.
for (const root of [row(t(1), t(2)), column(t(1), t(2), t(3)), row(column(t(1), t(2)), column(t(3), row(t(4), t(5))))]) {
  for (const { tab } of drawing(root, 2400, 1600, 8)) {
    for (const m of splitMoves(root, tab, 2400, 1600, 8)) assert.ok(m.beside !== tab, 'beside itself');
  }
}
console.log('ok   the places Move in Split offers');
