// The boxes over a page while a tab is dragged (shell/src/sdk/splitBoxes.js): which sides a
// page of each size offers, that they cover it with no gap or overlap, and that no half is
// under the smallest pane.
import assert from 'node:assert/strict';
import { boxAt, smallest, splitBoxes } from '../shell/src/sdk/splitBoxes.js';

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
