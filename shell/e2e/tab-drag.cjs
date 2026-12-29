// Dragging a tab into a page (shell/src/ui/tabDrag.js, docs/split-view.md), the same in each
// shell that has it: shells/arshell-drag.cjs and shells/pbshell-drag-pages.cjs run it. A rest
// on a tab opens it, boxes over its page say where the drop splits it, and the list only
// moves tabs. Real pointer moves; no time is measured, only what follows what.

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, settle, until } = lib;

const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });

exports.run = async (shell, name) => {
  await lib.start([`-use=${shell}`]);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser, { viewport: { width: 1200, height: 800 } });
  const { page, ui } = w;
  page.setDefaultTimeout(5000);
  await until(async () => (await lib.regions()).visible.length === 1, 10000);
  await settle(page);
  for (const [i, s] of ['a', 'b', 'c', 'd'].entries()) {
    await send(i ? { t: 'newTab', text: `https://${s}.example.com/` } : { t: 'navigate', text: `https://${s}.example.com/` });
    await until(async () => (await lib.regions()).tabs.length === i + 1);
  }
  const all = ui.locator('[role=tablist] [data-tab]');
  await until(async () => (await all.count()) === 4);
  const order = () => all.evaluateAll((els) => els.map((e) => +e.dataset.tab));
  const [one, two, three, four] = await order();
  const row = (id) => ui.locator(`[role=tablist] [data-tab="${id}"]`);
  const pages = async () => Object.fromEntries((await lib.regions()).visible.map((v) => [v.tab, v.rect]));
  const active = async () => (await lib.regions()).active;
  const say = () => ui.locator('.tab-hand .say').textContent();
  const middle = (r) => [r.x + (r.width ?? r.w) / 2, r.y + (r.height ?? r.h) / 2];
  const shoot = async (what) => {
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `${name}-drag-${what}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };
  // pick presses a place and moves past the few pixels that make it a drag.
  const pick = async (locator) => {
    const [x, y] = middle(await locator.boundingBox());
    await page.mouse.move(x - 1, y);
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x + 4, y + 4);
    await page.mouse.move(x + 8, y + 8);
    await ui.locator('.tab-hand').waitFor();
  };
  const to = (x, y) => page.mouse.move(x, y, { steps: 6 });
  const over = async (locator) => to(...middle(await locator.boundingBox()));
  const gone = () => until(async () => (await ui.locator('.tab-drag, [data-dragged]').count()) === 0);

  // What the shell itself sent of a drag: from dragTab on, which holds a video in its page
  // (docs/popout-video.md), to its off, which must be the last of what the drop does.
  let sent = [];
  page.on('request', (r) => {
    if (r.method() !== 'POST' || !r.url().includes('/shell/send')) return;
    const m = JSON.parse(r.postData() || '{}');
    if (['dragTab', 'activateTab', 'splitTab', 'moveTab'].includes(m.t)) sent.push(m.t === 'dragTab' ? `${m.t} ${m.on}` : m.t);
  });
  const said = async (want) => (await until(async () => sent.at(-1) === 'dragTab false')) && JSON.stringify(sent) === JSON.stringify(want);

  // Rest on another tab, and it opens, the drag going on; then into its page.
  await row(one).click();
  await until(async () => (await active()) === one);
  await settle(page);
  sent = [];
  await pick(row(four));
  await over(row(three));
  check('resting on a tab opens it, the drag still on', (await until(async () => (await active()) === three)) && (await ui.locator('.tab-hand').count()) === 1);
  check('with a box on each side of its page', await until(async () => (await ui.locator('.tab-box').evaluateAll((els) => els.map((e) => e.dataset.side))).join() === 'left,right,top,bottom'));
  await shoot('boxes');
  const p = (await pages())[three];
  await to(p.x + p.w * 0.85, p.y + p.h / 2);
  check('the tab in hand says what letting go does', await until(async () => (await say()) === 'Split right'));
  const hot = await ui.locator('.tab-box.hot').boundingBox();
  check('and its box is the half the tab takes', Math.abs(hot.x - (p.x + p.w / 2)) < 20 && hot.height > p.h - 20, JSON.stringify([hot, p]));
  check('that box alone, with no picture in it, on one veil over the page', (await ui.locator('.tab-box').count()) === 1 && (await ui.locator('.tab-box svg').count()) === 0 && (await ui.locator('.tab-veil').count()) === 1);
  await shoot('right');
  await page.mouse.up();
  check('let go, the tab is there, and the active one', await until(async () => {
    const v = await pages();
    return v[four] && v[three] && v[four].x > v[three].x && v[four].y === v[three].y && (await active()) === four;
  }), JSON.stringify(await pages()));
  check('nothing of the drag is left', await gone());
  check('Go is told of the drag, and of its end after the drop', await said(['dragTab true', 'activateTab', 'splitTab', 'dragTab false']), JSON.stringify(sent));

  // Into a page of a split, below it; no rest is needed for a page that shows.
  await pick(row(two));
  const under = (await pages())[four];
  await to(under.x + under.w / 2, under.y + under.h * 0.8);
  check('over a page of a split the boxes are its own', await until(async () => (await say()) === 'Split below'));
  check('the page beside it keeps its boxes, on a lighter veil', (await ui.locator('.tab-veil').count()) === 2 && (await ui.locator('.tab-veil.far').count()) === 1 && (await ui.locator('.tab-box.far').count()) > 0 && (await ui.locator('.tab-box:not(.far)').count()) === 1);
  await shoot('split');
  await page.mouse.up();
  check('the tab goes below that page alone', await until(async () => {
    const v = await pages();
    return v[two] && v[two].x === v[four]?.x && v[two].y > v[four].y && v[three].h > v[four].h * 1.5;
  }), JSON.stringify(await pages()));

  // By its handle, a page goes to another place of its split.
  const from = (await pages())[two];
  await page.mouse.move(from.x + from.w / 2 - 1, from.y + 3);
  await page.mouse.move(from.x + from.w / 2, from.y + 3);
  const grip = ui.locator(`[data-page="${two}"] .split-handle .grip`);
  await grip.waitFor();
  await pick(grip);
  const left = (await pages())[three];
  await to(left.x + left.w / 2, left.y + left.h * 0.2);
  await until(async () => (await say()) === 'Split above');
  await page.mouse.up();
  check('a page dragged by its handle goes above another', await until(async () => {
    const v = await pages();
    return v[two]?.x === v[three]?.x && v[two].y < v[three].y && Object.keys(v).length === 3;
  }), JSON.stringify(await pages()));

  // Standard's hidden sidebar is still there, clipped: its list takes nothing from the page.
  if (shell === 'pbshell') {
    await ui.getByRole('button', { name: 'Hide sidebar' }).click();
    await until(async () => (await pages())[three]?.x < 50);
    await settle(page);
    const [mine, edge] = [(await pages())[four], (await pages())[three]];
    await page.mouse.move(mine.x + mine.w / 2 - 1, mine.y + 3);
    await page.mouse.move(mine.x + mine.w / 2, mine.y + 3);
    const its = ui.locator(`[data-page="${four}"] .split-handle .grip`);
    await its.waitFor();
    await pick(its);
    await to(edge.x + 60, edge.y + edge.h / 2);
    check('with the sidebar hidden, a page has its boxes where the list was', await until(async () => (await say()) === 'Split left'), await say());
    await page.keyboard.press('Escape');
    await page.mouse.up();
    await ui.getByRole('button', { name: 'Show sidebar' }).click();
    await until(async () => (await pages())[three]?.x > 200);
    await settle(page);
  }

  // Escape, after a rest has opened another tab: the first is back.
  await row(four).click();
  await until(async () => (await active()) === four);
  await settle(page);
  sent = [];
  await pick(row(two));
  await over(row(one));
  await until(async () => (await active()) === one);
  await page.keyboard.press('Escape');
  check('Escape ends it, back at the tab that was active', (await gone()) && (await until(async () => (await active()) === four)));
  check('Go is told of the drag, and of its end after going back', await said(['dragTab true', 'activateTab', 'activateTab', 'dragTab false']), JSON.stringify(sent));
  // Its split's pages come a moment after the tab is the active one.
  const back = await until(async () => Object.keys(await pages()).length === 3);
  await page.mouse.up();
  await settle(page);
  const after = [await active(), Object.keys(await pages()).length];
  check('and the release after it does nothing', back && after[0] === four && after[1] === 3, `${back} ${after}`);

  // The list only moves tabs: a line, at a row's edge.
  const before = await order();
  const first = await row(one).boundingBox();
  await pick(ui.locator('[role=tablist] [data-split] .drawing'));
  await to(first.x + first.width / 2, first.y + 3);
  check('at a row\'s edge a line says the split moves there', (await until(async () => (await say()) === 'Move here')) && (await ui.locator('.tab-line').isVisible()));
  check('and no other line, the rest\'s bar being out of sight', !(await ui.locator('.tab-rest').isVisible()));
  await shoot('line');
  await page.mouse.up();

  check('a split dragged by its drawing moves whole', await until(async () => (await order()).at(-1) === one && Object.keys(await pages()).length === 3), JSON.stringify([before, await order()]));

  // A folder takes the tab.
  await send({ t: 'newTab', text: 'https://e.example.com/', background: true });
  await until(async () => (await all.count()) === 5);
  const extra = (await order()).find((id) => ![one, two, three, four].includes(id));
  await send({ t: 'createGroup', ids: [extra] });
  const head = ui.locator('[role=tablist] [data-group]');
  await head.waitFor();
  await settle(page);
  await pick(row(one));
  await over(head);
  check('over a folder, a ring and Add to', (await until(async () => /^Add to /.test(await say()))) && (await ui.locator('.tab-ring').isVisible()));
  await shoot('folder');
  await page.mouse.up();
  check('and it takes the tab', await until(async () => {
    const ids = await order();
    return Math.abs(ids.indexOf(one) - ids.indexOf(extra)) === 1 && ids.indexOf(one) > ids.indexOf(extra);
  }), JSON.stringify(await order()));

  // A press that hardly moves is a click still.
  await row(one).click();
  check('a click on a row opens it as before', await until(async () => (await active()) === one));

  // The list drawn anew under the drag, the row pressed gone from it: the drag goes on. Go
  // puts the tab in a split meanwhile, as another shell or a key could.
  const pressed = await row(one).elementHandle();
  await pick(row(one));
  await send({ t: 'splitTab', id: one, with: extra, side: 'right' });
  check('the row pressed goes from the list', await until(async () => !(await pressed.evaluate((el) => el.isConnected)) && !!(await pages())[extra]));
  const lower = (await pages())[extra];
  await to(lower.x + lower.w / 2, lower.y + lower.h * 0.8);
  check('and the drag goes on without it', await until(async () => (await say()) === 'Split below'));
  await page.mouse.up();
  check('to where it is let go', await until(async () => {
    const v = await pages();
    return v[one] && v[one].x === v[extra]?.x && v[one].y > v[extra].y;
  }), JSON.stringify(await pages()));

  // One of our pages goes where any tab does: into a folder, and into the page of a tab in one.
  await row(three).click();
  await until(async () => (await active()) === three);
  await send({ t: 'run', text: 'app.settings' });
  const ours = async () => (await lib.regions()).tabs.find((t) => t.page === 'settings');
  await until(async () => (await active()) === (await ours())?.id);
  const its = (await ours()).id;
  const group = async (id) => (await lib.regions()).tabs.find((t) => t.id === id).group;
  await settle(page);
  await pick(row(its));
  await over(head);
  check('over a folder with Settings in hand, Add to', await until(async () => /^Add to /.test(await say())), await say());
  await page.mouse.up();
  check('and it takes Settings', await until(async () => !!(await group(its)) && (await group(its)) === (await group(extra))), JSON.stringify(await ours()));
  await gone();
  await settle(page);
  await pick(row(its));
  await over(row(extra));
  await until(async () => (await active()) === extra);
  const beside = (await pages())[extra];
  await to(beside.x + beside.w * 0.85, beside.y + beside.h / 2);
  check('and a page of a tab in a folder has its boxes for Settings', await until(async () => (await say()) === 'Split right'), await say());
  await page.mouse.up();
  check('where it goes beside it', await until(async () => {
    const v = await pages();
    return v[its] && v[its].x > v[extra]?.x;
  }), JSON.stringify(await pages()));
  await send({ t: 'closeTab', id: its });
  await until(async () => !(await order()).includes(its));
  await settle(page);

  // Curve's Command Bar, open on a new tab, is out of sight while a tab is in hand, and as it
  // was once the new tab is the active one again.
  if (shell === 'arshell') {
    await send({ t: 'newTab' });
    const bar = ui.getByRole('dialog', { name: 'Command Bar' });
    await bar.waitFor();
    const empty = await active();
    const field = bar.locator('input');
    const held = () => field.evaluate((el) => [el.value, el.selectionStart, document.activeElement === el]);
    const seen = () => ui.locator('.scrim').evaluate((el) => getComputedStyle(el).opacity === '1').catch(() => null);
    await until(async () => (await held())[2]);
    await page.keyboard.type('exam');
    await page.keyboard.press('ArrowLeft');
    const typed = JSON.stringify(await held());
    await pick(row(three));
    check('the Command Bar is out of sight while a tab is in hand', await until(async () => (await seen()) === false));
    await page.keyboard.press('Escape');
    await page.mouse.up();
    const same = async () => (await seen()) === true && (await active()) === empty && JSON.stringify(await held()) === typed;
    check('Escape ends the drag alone, the bar as it was, its words and caret kept', (await gone()) && (await until(same)), JSON.stringify([typed, await held()]));
    await pick(row(three));
    await over(row(extra));
    await until(async () => (await active()) === extra);
    await settle(page);
    check('resting on a tab with a page leaves it so', (await seen()) === false);
    await shoot('over-new-tab');
    await page.keyboard.press('Escape');
    await page.mouse.up();
    check('and Escape from there brings it back the same', (await gone()) && (await until(same)), JSON.stringify([typed, await held(), await active(), empty]));
    // A new tab only rested on opens no bar.
    await row(extra).click();
    check('a click on a tab closes the bar as before', await until(async () => (await active()) === extra && (await bar.count()) === 0));
    await pick(row(three));
    await over(row(empty));
    await until(async () => (await active()) === empty);
    await settle(page);
    check('a new tab rested on opens no bar', (await bar.count()) === 0);
    await shoot('new-tab');
    const room = middle(await ui.locator(`[data-page="${empty}"]`).boundingBox());
    await to(room[0] + 300, room[1]);
    await until(async () => (await say()) === 'Split right');
    await page.mouse.up();
    check('dropped beside it, the tab shows there with no bar', await until(async () => (await active()) === three && !!(await pages())[three] && (await bar.count()) === 0), JSON.stringify([await active(), await pages()]));
    await send({ t: 'closeTab', id: empty });
    await until(async () => !(await order()).includes(empty));
    await settle(page);
  }

  // A long list scrolls while the pointer is held near either end, still.
  for (let i = 0; i < 40; i++) await send({ t: 'newTab', text: `https://more${i}.example.com/`, background: true });
  await until(async () => (await all.count()) >= 44);
  await settle(page);
  const list = ui.locator('[role=tablist]');
  const scrolled = () => list.evaluate((el) => ({ at: Math.round(el.scrollTop), end: Math.round(el.scrollHeight - el.clientHeight) }));
  const box = await list.boundingBox();
  await list.evaluate((el) => (el.scrollTop = 0));
  const shownRow = await all.evaluateAll((els, mid) => +els.find((el) => !el.closest('[data-split]') && el.getBoundingClientRect().top > mid).dataset.tab, box.y + box.height / 2);
  const long = await order();
  await pick(row(shownRow));
  await to(box.x + box.width / 2, box.y + box.height - 6);
  check('held near the end of a long list, it scrolls to the end', await until(async () => {
    const s = await scrolled();
    return s.end > 200 && s.at >= s.end - 1;
  }, 15000), JSON.stringify(await scrolled()));
  await to(box.x + box.width / 2, box.y + 6);
  check('and near its start, back to the start', await until(async () => (await scrolled()).at === 0, 15000), JSON.stringify(await scrolled()));
  await page.keyboard.press('Escape');
  await page.mouse.up();
  check('with nothing moved by Escape', (await gone()) && JSON.stringify(await order()) === JSON.stringify(long));

  // Let go outside the window, a tab gets one of its own.
  await pick(row(shownRow));
  await to(-30, 300);
  await page.mouse.up();
  check('let go outside the window, the tab has a window of its own', await until(async () => {
    const there = await lib.regions({ window: 2 }).catch(() => null);
    return there?.tabs?.length === 1 && !(await order()).includes(shownRow);
  }), JSON.stringify(await lib.regions({ window: 2 }).catch(String)));
  check('nothing of the drag is left then either', await gone());

  check('no errors in the pages', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
};
