// The terminal shell's own tests, on the mock engine: its panes in groups, the splits, the
// dividers, the groups kept in its own data across a reload, its keys, and the gear. The contract
// every shell keeps is shell-contract.cjs's.
// Run: node shell/e2e/shells/tmshell.cjs   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, fire, regions, settle, until } = lib;

(async () => {
  await lib.start(['-use=tmshell']);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser);
  const { page, ui } = w;
  page.setDefaultTimeout(5000);

  const chips = ui.locator('.chip');
  const title = (id) => ui.locator(`.title[data-pane="${id}"]`);
  const prompt = ui.getByRole('combobox', { name: 'Address' });
  // The pages shown, by tab, and each one's rectangle.
  const shown = async () => Object.fromEntries((await regions()).visible.map((v) => [v.tab, v.rect]));
  const showsOnly = async (ids) => {
    const s = await shown();
    return JSON.stringify(Object.keys(s).map(Number).sort((a, b) => a - b)) === JSON.stringify([...ids].sort((a, b) => a - b));
  };
  const near = (a, b) => Math.abs(a - b) <= 1;
  // Every page inside the window's frame, and no two over each other.
  const insideAndApart = async () => {
    const r = await regions();
    const f = r.frameWidth;
    const inside = r.visible.every(({ rect: p }) => p.x >= f && p.y >= f && p.x + p.w <= r.window.W - f && p.y + p.h <= r.window.H - f);
    const apart = r.visible.every((a, i) => r.visible.every((b, j) => j <= i ||
      a.rect.x + a.rect.w <= b.rect.x || b.rect.x + b.rect.w <= a.rect.x || a.rect.y + a.rect.h <= b.rect.y || b.rect.y + b.rect.h <= a.rect.y));
    return inside && apart;
  };
  const marked = (id) => title(id).evaluate((el) => el.classList.contains('active'));
  // Light and dark, of the window as it is now.
  const shoot = async (name) => {
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `terminal-${name}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };
  // A press in the middle of a tab's mock page, with the right button so it sets off none
  // of the page's buttons.
  const pressPage = async (id) => {
    const p = (await shown())[id];
    await page.mouse.move(p.x + p.w / 2 - 1, p.y + p.h / 2);
    await page.mouse.click(p.x + p.w / 2, p.y + p.h / 2, { button: 'right' });
  };

  // One group of one pane.
  check('comes up', await until(async () => (await regions()).shell === 'tmshell' && (await regions()).visible.length === 1, 10000));
  const t1 = (await regions()).active;
  check('opens with one group of one pane', (await chips.count()) === 1 && (await ui.locator('[role=tab]').count()) === 1 && (await showsOnly([t1])));
  check('the pane\'s title bar is marked active', await marked(t1));
  // The prompt line is made once Go's data is in, with the pane already active: an empty
  // one wants an address.
  check('it opens with the keyboard in the prompt, as a new tab does', await until(() => prompt.evaluate((el) => el === document.activeElement)));
  await page.frameLocator('iframe.mock-page').getByRole('button', { name: 'Navigate' }).waitFor();
  await shoot('one');
  const one = (await shown())[t1];

  // Split right: two pages side by side, sharing the body's width.
  await title(t1).getByRole('button', { name: 'Split right' }).click();
  check('split right opens a tab beside it', await until(async () => (await regions()).tabs.length === 2 && (await regions()).visible.length === 2));
  const t2 = (await regions()).tabs.find((t) => t.id !== t1).id;
  let s = await shown();
  check('split right: side by side, on the same line, apart', near(s[t1].y, s[t2].y) && near(s[t1].h, s[t2].h) && s[t1].x + s[t1].w <= s[t2].x, JSON.stringify(s));
  check('split right: together they take the body\'s width', near(s[t1].x, one.x) && near(s[t2].x + s[t2].w, one.x + one.w) && near(s[t1].w, s[t2].w), JSON.stringify({ s, one }));
  check('the new pane is active, in the same group', (await regions()).active === t2 && (await chips.count()) === 1 && await marked(t2) && !(await marked(t1)));
  check('pages inside the frame and apart after a split', await insideAndApart());

  // A press in the other pane's page makes it active.
  await pressPage(t1);
  check('a press in the other pane\'s page makes it active', await until(async () => (await regions()).active === t1));
  check('and marks its title bar', await until(async () => (await marked(t1)) && !(await marked(t2))));

  // The prompt navigates the active pane only.
  await prompt.click();
  await prompt.fill('one.test');
  await prompt.press('Enter');
  check('the prompt takes the active pane to the address', await until(async () => (await regions()).tabs.find((t) => t.id === t1).url.startsWith('https://one.test')));
  check('and leaves the other pane where it was', (await regions()).tabs.find((t) => t.id === t2).url === '');

  // Split down: a third pane under the first, mixed directions in one group.
  await title(t1).getByRole('button', { name: 'Split down' }).click();
  check('split down opens a third tab', await until(async () => (await regions()).visible.length === 3));
  const t3 = (await regions()).tabs.find((t) => t.id !== t1 && t.id !== t2).id;
  s = await shown();
  check('split down: stacked, the new one under, in the same column', near(s[t1].x, s[t3].x) && near(s[t1].w, s[t3].w) && s[t1].y + s[t1].h <= s[t3].y, JSON.stringify(s));
  check('the column beside the other pane, which keeps the full height', near(s[t1].y, s[t2].y) && near(s[t3].y + s[t3].h, s[t2].y + s[t2].h) && s[t1].x + s[t1].w <= s[t2].x, JSON.stringify(s));
  check('three panes in one group', (await chips.count()) === 1 && (await ui.locator('.chip [role=tab]').count()) === 3);
  check('pages inside the frame and apart with three panes', await insideAndApart());
  // No pane is made smaller than 240 by 160: these are under 321 high, so Split down is
  // off, and its key does nothing. The layout has a new pane at once, its buttons its size
  // a frame later.
  const off = (id, name) => title(id).getByRole('button', { name }).isDisabled();
  check('a pane too short for two has Split down disabled', await until(async () => (await off(t3, 'Split down')) && (await off(t1, 'Split down')) && !(await off(t3, 'Split right'))));
  await fire('key', 'splitDown');
  await settle(page);
  check('and Shift+Cmd+D does nothing there', (await regions()).tabs.length === 3);
  await page.frameLocator(`iframe.mock-page[data-tab="${t3}"]`).getByRole('button', { name: 'Navigate' }).waitFor();
  await shoot('split');

  // Dragging the divider between the column and the other pane.
  const before = await shown();
  const grip = await ui.locator('[role=separator][aria-orientation=vertical]').boundingBox();
  const gx = grip.x + grip.width / 2;
  const gy = grip.y + grip.height / 2;
  await page.mouse.move(gx - 1, gy);
  await page.mouse.move(gx, gy);
  await page.mouse.down();
  await page.mouse.move(gx + 60, gy, { steps: 4 });
  await page.mouse.move(gx + 120, gy, { steps: 4 });
  await page.mouse.up();
  check('dragging the divider widens one side', await until(async () => near((await shown())[t1].w, before[t1].w + 120)), JSON.stringify({ before, after: await shown() }));
  s = await shown();
  check('and narrows the other as much', near(s[t2].w, before[t2].w - 120) && near(s[t3].w, s[t1].w), JSON.stringify(s));
  check('and they still fill the body', near(s[t1].x, one.x) && near(s[t2].x + s[t2].w, one.x + one.w) && await insideAndApart(), JSON.stringify(s));

  // Dragging far stops at the smallest size a pane may have.
  const grip2 = await ui.locator('[role=separator][aria-orientation=vertical]').boundingBox();
  await page.mouse.move(grip2.x + grip2.width / 2 - 1, gy);
  await page.mouse.move(grip2.x + grip2.width / 2, gy);
  await page.mouse.down();
  await page.mouse.move(2000, gy, { steps: 6 });
  await page.mouse.up();
  await settle(page);
  check('a drag past the edge leaves the pane its smallest size', near((await shown())[t2].w, 240), JSON.stringify(await shown()));
  // And back to where it was.
  const grip3 = await ui.locator('[role=separator][aria-orientation=vertical]').boundingBox();
  await page.mouse.move(grip3.x + grip3.width / 2 - 1, gy);
  await page.mouse.move(grip3.x + grip3.width / 2, gy);
  await page.mouse.down();
  await page.mouse.move(grip3.x + grip3.width / 2 - ((await shown())[t1].w - s[t1].w), gy, { steps: 6 });
  await page.mouse.up();
  check('dragged back, the sizes are as they were', await until(async () => near((await shown())[t1].w, s[t1].w)), JSON.stringify({ s, now: await shown() }));

  // Reloaded, the same groups, splits and sizes; and the prompt line, made again with the
  // pane on a page active, shows its address and gives its page the keyboard back.
  await ui.locator(`[role=tab][data-tab="${t1}"]`).click();
  await until(async () => (await regions()).active === t1);
  await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'focusTab', id: 0 }) });
  await until(async () => (await regions()).focused === 0);
  const sized = JSON.stringify(await shown());
  await w.shell().evaluate(() => { window.beforeReload = true; location.reload(); });
  await until(async () => (await w.shell()?.evaluate(() => !window.beforeReload).catch(() => false)), 10000);
  check('reloaded, the same splits and sizes come back', await until(async () => JSON.stringify(await shown()) === sized), JSON.stringify({ before: sized, after: await shown() }));
  check('reloaded, one group of three', (await chips.count()) === 1 && (await ui.locator('.chip [role=tab]').count()) === 3);
  check('reloaded, the prompt shows the active pane\'s address and its page gets the keyboard',
    await until(async () => (await regions()).focused === t1 && (await prompt.inputValue()).startsWith('https://one.test')), String((await regions()).focused));

  // A resize keeps every pane inside the frame.
  await page.setViewportSize({ width: 760, height: 480 });
  check('a smaller window keeps every pane inside the frame', await until(async () => (await regions()).window.W === 760 && (await insideAndApart()) && (await regions()).visible.length === 3), JSON.stringify(await regions().then((r) => ({ W: r.window.W, visible: r.visible }))));
  await page.setViewportSize({ width: 1100, height: 700 });
  check('and back', await until(async () => (await regions()).window.W === 1100 && (await insideAndApart()) && JSON.stringify(await shown()) === sized));

  // A new tab from Go is a group of its own.
  await fire('menu', 'tab.new');
  check('a new tab from Go makes a new group', await until(async () => (await regions()).tabs.length === 4 && (await chips.count()) === 2));
  const t4 = (await regions()).active;
  check('and shows it alone: the first group\'s panes are no longer shown', await until(() => showsOnly([t4])), JSON.stringify(await shown()));

  // One chip per window: its number, its name, and a square per pane, each the pane's tab.
  check('one numbered chip per window', JSON.stringify(await chips.locator('.number').allTextContents()) === '["1","2"]', JSON.stringify(await chips.locator('.number').allTextContents()));
  check('a square per pane, each the pane\'s tab', (await chips.nth(0).locator('[role=tab]').count()) === 3 && (await chips.nth(1).locator('[role=tab]').count()) === 1);
  // Window 1 last showed t1, on one.test, made active before the reload above.
  check('a window is named for the host its pane shows', JSON.stringify(await chips.locator('.label').allTextContents()) === '["one.test","New Tab"]', JSON.stringify(await chips.locator('.label').allTextContents()));
  await chips.nth(0).locator('.name').click();
  check('pressing a window\'s name shows it at the pane it showed last', await until(async () => (await regions()).active === t1 && (await showsOnly([t1, t2, t3]))));
  check('that pane\'s square is filled', (await chips.nth(0).locator(`.pane.current[data-tab="${t1}"]`).count()) === 1);
  await ui.locator(`[role=tab][data-tab="${t3}"]`).click();
  check('and a press on a square shows that pane', await until(async () => (await regions()).active === t3));
  check('whose window is then named for it, a new tab', await until(async () => (await chips.nth(0).locator('.label').textContent()) === 'New Tab'));
  await ui.locator(`[role=tab][data-tab="${t4}"]`).click();
  await until(() => showsOnly([t4]));

  // A segment of the hidden group shows that group.
  await ui.locator(`[role=tab][data-tab="${t2}"]`).click();
  check('clicking a segment of a hidden group shows that group', await until(async () => (await regions()).active === t2 && (await showsOnly([t1, t2, t3]))));
  check('its chip is the one marked', await ui.locator('.chip.shown [role=tab]').count() === 3);
  await shoot('groups');

  // A split's tabs are a tab group of Go's: the shell's window is the group.
  const groupOf = async (id) => (await regions()).tabs.find((t) => t.id === id).group;
  check('the split\'s tabs are one tab group in Go', (await groupOf(t1)) && (await groupOf(t1)) === (await groupOf(t2)) && (await groupOf(t1)) === (await groupOf(t3)));
  check('and the lone tab is in none', !(await groupOf(t4)));
  await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'editGroup', group: await groupOf(t1), name: 'review' }) });
  check('a window whose group has a name is called by it', await until(async () => (await chips.nth(0).locator('.label').textContent()) === 'review'));

  // A tab a page opens from a tab in no group is a window of its own.
  await ui.locator(`[role=tab][data-tab="${t4}"]`).click();
  await until(async () => (await regions()).active === t4);
  await fire('open', 'https://opened.test/', { tab: t4 });
  check('a tab a page opens from a lone tab becomes its own window', await until(async () => (await regions()).tabs.length === 5 && (await chips.count()) === 3));
  const t5b = (await regions()).tabs.find((t) => ![t1, t2, t3, t4].includes(t.id)).id;
  check('and shows alone', await until(async () => (await regions()).active === t5b && (await showsOnly([t5b]))));

  // Closing a window's last pane removes the window and shows another.
  await title(t5b).getByRole('button', { name: /^Close/ }).click();
  check('closing a window\'s last pane removes the window', await until(async () => (await regions()).tabs.length === 4 && (await chips.count()) === 2));
  check('and shows another', await until(async () => {
    const r = await regions();
    return r.active !== t5b && r.visible.some((v) => v.tab === r.active);
  }));

  // Closing a pane gives its room to its sibling, and its sibling becomes active.
  await ui.locator(`[role=tab][data-tab="${t3}"]`).click();
  await until(async () => showsOnly([t1, t2, t3]));
  const three = await shown();
  await title(t3).getByRole('button', { name: /^Close/ }).click();
  check('closing a pane leaves its group shown', await until(() => showsOnly([t1, t2])), JSON.stringify(await shown()));
  s = await shown();
  check('its sibling takes its room', near(s[t1].y, three[t1].y) && near(s[t1].y + s[t1].h, three[t3].y + three[t3].h) && near(s[t1].w, three[t1].w), JSON.stringify({ three, s }));
  check('and becomes the active pane', (await regions()).active === t1 && await marked(t1));
  // A tab a page opens from a pane joins its group in Go, so it is a pane of that window,
  // beside its opener.
  const room2 = (await shown())[t2];
  await fire('open', 'https://opened.test/', { tab: t2 });
  check('a tab a page opens from a pane joins its window', await until(async () => (await regions()).tabs.length === 4 && (await chips.count()) === 2));
  const t5 = (await regions()).tabs.find((t) => ![t1, t2, t3, t4].includes(t.id)).id;
  check('as a pane of the window, in its group', await until(async () => (await showsOnly([t1, t2, t5])) && (await groupOf(t5)) === (await groupOf(t2))), JSON.stringify(await shown()));
  // The opener is taller than wide, so the new pane goes under it, the two sharing its room.
  s = await shown();
  check('under its opener, sharing its room', near(s[t5].x, room2.x) && near(s[t5].w, room2.w) && near(s[t2].y, room2.y) && s[t2].y + s[t2].h <= s[t5].y && near(s[t5].y + s[t5].h, room2.y + room2.h), JSON.stringify({ room2, s }));
  check('pages inside the frame and apart', await insideAndApart());
  await title(t5).getByRole('button', { name: /^Close/ }).click();
  check('closed, the window is as it was', await until(async () => (await regions()).tabs.length === 3 && (await showsOnly([t1, t2]))));

  await title(t2).getByRole('button', { name: /^Close/ }).click();
  check('closing the other leaves one pane with the body to itself', await until(async () => JSON.stringify((await shown())[t1]) === JSON.stringify(one)), JSON.stringify({ one, now: await shown() }));

  // Its own keys, which Go sends it as actions while it is on: Option+Cmd+D splits the
  // active pane right and Shift+Cmd+D down, as the buttons do, whose titles show the keys.
  const button = (name) => title(t1).getByRole('button', { name });
  check('the split buttons show their keys', (await button('Split right').getAttribute('title')) === 'Split right (⌥⌘D)' && (await button('Split down').getAttribute('title')) === 'Split down (⇧⌘D)');
  await fire('key', 'splitRight');
  check('Option+Cmd+D splits the active pane right', await until(async () => (await regions()).visible.length === 2));
  const t6 = (await regions()).tabs.find((t) => t.id !== t1 && t.id !== t4).id;
  s = await shown();
  check('Option+Cmd+D: the new pane beside it, on the same line, and active', near(s[t1].y, s[t6].y) && near(s[t1].h, s[t6].h) && s[t1].x + s[t1].w <= s[t6].x && (await regions()).active === t6, JSON.stringify(s));
  await fire('key', 'splitDown');
  check('Shift+Option+Cmd+D splits the active pane down', await until(async () => (await regions()).visible.length === 3));
  const t7 = (await regions()).tabs.find((t) => t.id !== t1 && t.id !== t4 && t.id !== t6).id;
  s = await shown();
  check('Shift+Cmd+D: the new pane under it, in the same column', near(s[t6].x, s[t7].x) && near(s[t6].w, s[t7].w) && s[t6].y + s[t6].h <= s[t7].y, JSON.stringify(s));
  check('the keys split within the shown group', (await chips.count()) === 2 && (await ui.locator('.chip.shown [role=tab]').count()) === 3 && await insideAndApart());

  // Pane keys, chords with no prefix: Ctrl+Cmd and an arrow moves to the pane that way,
  // with Shift too it moves a divider that way, and Shift+Cmd+Enter zooms. Here t1 is on
  // the left, full height, and t6 over t7 on the right; t7 is active.
  const active = async () => (await regions()).active;
  await fire('key', 'paneUp'); // does: tmshell.focusUp
  check('Ctrl+Cmd+Up moves to the pane above', await until(async () => (await active()) === t6 && await marked(t6)));
  await fire('key', 'paneLeft'); // does: tmshell.focusLeft
  check('Ctrl+Cmd+Left to the pane on the left', await until(async () => (await active()) === t1));
  await fire('key', 'paneRight'); // does: tmshell.focusRight
  check('Ctrl+Cmd+Right to the right, the pane sharing most of its height, the first of a tie', await until(async () => (await active()) === t6));
  await fire('key', 'paneDown'); // does: tmshell.focusDown
  check('Ctrl+Cmd+Down to the pane below', await until(async () => (await active()) === t7));
  await fire('key', 'paneDown');
  await settle(page);
  check('with no pane that way, it stays', (await active()) === t7);

  const at = await shown();
  await fire('key', 'dividerRight'); // does: tmshell.resizeRight
  check('Ctrl+Shift+Cmd+Right at the right edge moves the divider on its left: the left pane widens', await until(async () => near((await shown())[t1].w, at[t1].w + 32)), JSON.stringify({ at, now: await shown() }));
  check('and the right ones narrow as much', near((await shown())[t7].w, at[t7].w - 32) && await insideAndApart());
  await fire('key', 'dividerUp'); // does: tmshell.resizeUp
  check('Ctrl+Shift+Cmd+Up moves the divider above it up: it grows taller', await until(async () => near((await shown())[t7].h, at[t7].h + 32) && near((await shown())[t6].h, at[t6].h - 32)), JSON.stringify(await shown()));
  await fire('key', 'dividerLeft'); // does: tmshell.resizeLeft
  await fire('key', 'dividerDown'); // does: tmshell.resizeDown
  check('and back the other way, the sizes are as they were', await until(async () => JSON.stringify(await shown()) === JSON.stringify(at)), JSON.stringify({ at, now: await shown() }));

  await fire('key', 'zoomPane'); // does: tmshell.zoom
  check('Shift+Cmd+Enter zooms the active pane to fill the body', await until(async () => (await showsOnly([t7])) && JSON.stringify((await shown())[t7]) === JSON.stringify(one)), JSON.stringify({ one, now: await shown() }));
  check('its Zoom button is pressed', (await title(t7).getByRole('button', { name: 'Zoom' }).getAttribute('aria-pressed')) === 'true');
  check('and the strip still lists all three', (await ui.locator('.chip.shown [role=tab]').count()) === 3);
  await shoot('zoomed');
  await w.shell().evaluate(() => { window.beforeReload = true; location.reload(); });
  await until(async () => (await w.shell()?.evaluate(() => !window.beforeReload).catch(() => false)), 10000);
  check('reloaded, it is still zoomed', await until(() => showsOnly([t7])));
  await fire('key', 'zoomPane');
  check('Shift+Cmd+Enter again shows the panes as they were', await until(async () => JSON.stringify(await shown()) === JSON.stringify(at)));
  await fire('key', 'zoomPane');
  await until(() => showsOnly([t7]));
  await fire('key', 'paneUp');
  check('moving to another pane ends the zoom', await until(async () => (await active()) === t6 && JSON.stringify(await shown()) === JSON.stringify(at)));
  await title(t1).getByRole('button', { name: 'Zoom' }).click();
  check('a pane\'s Zoom button zooms that pane and makes it active', await until(async () => (await active()) === t1 && (await showsOnly([t1]))));
  await title(t1).getByRole('button', { name: 'Zoom' }).click();
  check('and pressed again, shows them all', await until(async () => JSON.stringify(await shown()) === JSON.stringify(at)));
  await ui.locator(`[role=tab][data-tab="${t7}"]`).click();
  await until(async () => (await active()) === t7);

  // Cmd+W is Go's Close Tab, which activates the closed tab's neighbour in Go's list: here
  // t4, in the other group. The shell makes the pane that takes the room active instead, and
  // never shows the other group on the way.
  await ui.locator(`[role=tab][data-tab="${t1}"]`).click();
  await until(async () => (await regions()).active === t1);
  await w.shell().evaluate(() => {
    window.shownGroups = [];
    new MutationObserver(() => window.shownGroups.push([...document.querySelectorAll('.title[data-pane]')].map((el) => Number(el.dataset.pane))))
      .observe(document.body, { subtree: true, childList: true });
  });
  await fire('key', 'closeTab');
  check('Cmd+W in a split makes the pane that takes its room active', await until(async () => (await regions()).active === t6 && (await showsOnly([t6, t7]))), JSON.stringify(await regions().then((r) => ({ active: r.active, tabs: r.tabs.map((t) => t.id) }))));
  check('and, empty, it wants an address', await until(() => prompt.evaluate((el) => el === document.activeElement)));
  check('and the other group never showed', !(await w.shell().evaluate(() => window.shownGroups)).some((ids) => ids.includes(t4)), JSON.stringify(await w.shell().evaluate(() => window.shownGroups)));

  // A split's new pane lands at the end of Go's list; the shell moves it beside its pane, so
  // Go's order is the strip's, and Cmd+1 to 9 and Shift+Cmd+] go where the strip says.
  await ui.locator(`[role=tab][data-tab="${t4}"]`).click();
  await until(async () => (await regions()).active === t4);
  await fire('key', 'splitRight');
  check('a split of the first group opens a pane in it', await until(async () => (await regions()).tabs.length === 4 && (await ui.locator('.chip', { has: ui.locator(`[data-tab="${t4}"]`) }).locator('[role=tab]').count()) === 2));
  const t8 = (await regions()).active;
  const strip = () => ui.locator('[role=tab]').evaluateAll((els) => els.map((el) => Number(el.dataset.tab)));
  check('Go\'s order becomes the strip\'s', await until(async () => JSON.stringify((await regions()).tabs.map((t) => t.id)) === JSON.stringify(await strip())) && JSON.stringify(await strip()) === JSON.stringify([t6, t7, t4, t8]), JSON.stringify({ go: (await regions()).tabs.map((t) => t.id), strip: await strip() }));
  await fire('key', 'tab2');
  check('Cmd+2 is the second on the strip', await until(async () => (await regions()).active === t7 && (await showsOnly([t6, t7]))));
  await fire('key', 'nextTab');
  check('Shift+Cmd+] is the next on the strip', await until(async () => (await regions()).active === t4 && (await showsOnly([t4, t8]))));
  await fire('key', 'tab9');
  check('Cmd+9 is the last on the strip, the split\'s new pane', await until(async () => (await regions()).active === t8));

  // Go's groups are the truth: a group ended anywhere, by another shell or a menu, breaks
  // the window into a window per tab, and a group made of two lone tabs makes them one.
  const goSend = (msg) => fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify(msg) });
  await goSend({ t: 'ungroup', group: await groupOf(t4) });
  check('a group ended in Go breaks its window into a window per tab', await until(async () => (await chips.count()) === 3 && !(await groupOf(t4))));
  check('the active pane shows alone', await until(async () => showsOnly([(await regions()).active])));
  await goSend({ t: 'createGroup', ids: [t4, t8] });
  check('a group made in Go of two lone tabs makes them one window', await until(async () => (await chips.count()) === 2 && (await groupOf(t4)) && (await groupOf(t4)) === (await groupOf(t8))));
  check('its panes side by side', await until(async () => {
    const v = await shown();
    return v[t4] && v[t8] && near(v[t4].y, v[t8].y) && v[t4].x + v[t4].w <= v[t8].x;
  }), JSON.stringify(await shown()));
  check('pages inside the frame and apart', await insideAndApart());

  // The gear at the strip's far end opens the settings tab.
  check('settings starts closed', (await regions()).settings === 0);
  await ui.getByRole('button', { name: 'Settings', exact: true }).click();
  check('the gear opens the settings tab', await until(async () => (await regions()).settings !== 0 && (await regions()).active === (await regions()).settings));

  await fire('key', 'closeTab');
  check('Cmd+W closes it', await until(async () => (await regions()).settings === 0));

  // A new tab loads nothing, so no page shows in its pane: the shell draws a backdrop in
  // the page's colour there, as its own. The prompt has the keyboard.
  await fire('menu', 'tab.new');
  const blank = ui.locator('.blank');
  check('New Tab opens a new tab, and its pane is a backdrop of the shell\'s', await until(() => blank.isVisible()));
  const area = await blank.boundingBox();
  check('a press there reaches the shell', await until(async () => (await regions({ x: area.x + area.width / 2, y: area.y + 40 })).hit === 'shell'));
  check('the prompt has the keyboard', await until(() => prompt.evaluate((el) => el === document.activeElement)));
  await settle(page);
  await page.screenshot({ path: path.join(lib.out, 'terminal-empty-light.png') });
  // The new tab is never blank (docs/design-system.md): the sections are numbered lines of
  // text, and with nothing typed a number opens its line in this tab; after /, numbers type.
  const lines = blank.locator('.items button');
  check('the new tab lists the sites visited most as numbered lines', await until(async () => /^1\S/.test((await lines.first().textContent().catch(() => '')) || '')), await lines.first().textContent().catch(() => ''));
  check('with the hint of its keys', (await blank.getByText('press 1–9 to open · / to search').count()) === 1);
  await page.keyboard.press('/');
  await page.keyboard.press('1');
  check('after /, a number is typed in the prompt', (await prompt.inputValue()) === '1', await prompt.inputValue());
  await page.keyboard.press('Backspace');
  await page.keyboard.press('Escape');
  await fire('menu', 'tab.new');
  await until(() => prompt.evaluate((el) => el === document.activeElement));
  const tabsThen = (await regions()).tabs.length;
  const first = await lines.first().getAttribute('title');
  await page.keyboard.press('1');
  check('with nothing typed, 1 opens the first line in this tab', await until(async () => {
    const r = await regions();
    return r.tabs.length === tabsThen && r.tabs.find((t) => t.id === r.active)?.url === first;
  }), first);

  // With another shell on, Option+Cmd+D is the page's: Go doesn't run the terminal's action, so
  // the shell hears nothing of it. A title set after it is the mark that it has heard all
  // Option+Cmd+D could have sent.
  await fire('menu', 'shells:pbshell');
  check('View, Shell switches to Standard', await until(async () => /\/shell\/pbshell\//.test(w.shell()?.url()) && (await ui.locator('[role=tab]').count()) === (await regions()).tabs.length, 10000));
  await w.shell().evaluate(() => {
    const own = window.__shellReceive;
    window.heard = [];
    window.__shellReceive = (json) => {
      window.heard.push(JSON.parse(json));
      own(json);
    };
  });
  const count = (await regions()).tabs.length;
  await fire('key', 'splitRight');
  await fire('title', 'After Option+Cmd+D', { tab: (await regions()).active });
  const heard = () => w.shell().evaluate(() => window.heard.map((m) => (m.t === 'tab' ? m.tab.title : m.t)));
  check('with standard on, Option+Cmd+D does nothing to the shell', await until(async () => (await heard()).includes('After Option+Cmd+D')) && !(await heard()).includes('action') && (await regions()).tabs.length === count, JSON.stringify(await heard()));

  check('no errors', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
