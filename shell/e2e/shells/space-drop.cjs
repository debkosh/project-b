// Dropping on another Space in Curve (shell/src/ui/tabDrag.js, docs/split-view.md): a tab let
// go on a Space's dot opens again there, a pin and a folder of pins go there, and one let go
// on its own Space's dot does nothing. Reopen Closed Tab undoes a tab's, and the menus do the
// same as the drops. A page with unsaved work is asked about before anything moves. Real pointer
// moves; what Go has is what is checked.
// Run: node shell/e2e/shells/space-drop.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, settle, until } = lib;

const row = (id, title, more = {}) => ({ id, workspace: '', url: more.isFolder ? '' : `https://${title}.example.com/`, title, favicon: '', ...more });
const planted = [row('a1', 'news'), row('f1', 'Trips', { isFolder: true }), row('a2', 'mail', { folder: 'f1' })];
const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });

(async () => {
  const browser = await chromium.launch();
  fs.writeFileSync(path.join(lib.profile, 'pins.json'), JSON.stringify(planted));
  await lib.start(['-use=arshell']);
  const w = await lib.openWindow(browser, { viewport: { width: 1200, height: 700 } });
  const { page, ui } = w;
  page.setDefaultTimeout(5000);
  await until(async () => (await lib.regions()).visible.length === 1, 10000);
  await send({ t: 'navigate', text: 'https://one.example.com/' });
  await send({ t: 'newTab', text: 'https://two.example.com/' });
  await until(async () => (await lib.regions()).tabs.length === 2);
  await send({ t: 'createWorkspace', text: 'Work', color: '#5b7fd6' });
  await ui.locator('.space').nth(1).waitFor();
  await page.keyboard.press('Escape');
  await settle(page);

  const dots = ui.locator('[data-workspace]');
  const main = ui.locator('[data-workspace=""]');
  const work = ui.locator('[data-workspace]:not([data-workspace=""])');
  const id = await work.getAttribute('data-workspace');
  const say = () => ui.locator('.tab-hand .say').textContent();
  const pick = async (from) => {
    const b = await from.boundingBox();
    const [x, y] = [b.x + b.width / 2, b.y + b.height / 2];
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x + 4, y + 4);
    await page.mouse.move(x + 8, y + 8);
    await ui.locator('.tab-hand').waitFor();
  };
  const over = async (on) => {
    const b = await on.boundingBox();
    await page.mouse.move(b.x + b.width / 2, b.y + b.height / 2, { steps: 5 });
  };
  const letGo = async () => {
    await page.mouse.up();
    await until(async () => (await ui.locator('.tab-drag').count()) === 0);
    await settle(page);
  };
  const shoot = async (what) => {
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `arshell-space-drop-${what}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };
  const tabAt = async (u) => (await lib.regions()).tabs.find((t) => t.url.startsWith(`https://${u}.`));
  const rowAt = async (u) => ui.locator(`[role=tablist] [data-tab="${(await tabAt(u)).id}"]`);
  const pins = () => JSON.parse(fs.readFileSync(path.join(lib.profile, 'pins.json'), 'utf8'));
  // By address, as a pin takes its page's title once open.
  const inWork = () => pins().filter((p) => p.workspace === id).map((p) => (p.isFolder ? p.title : new URL(p.url).hostname.split('.')[0])).join();
  const listed = (u) => ui.locator('[role=tablist] [data-tab]', { hasText: u });

  check('both Spaces have a dot', (await dots.count()) === 2);
  // Its own Space, and Escape over the other: nothing.
  const two = (await tabAt('two')).id;
  await pick(await rowAt('two'));
  await over(main);
  check('its own Space says nothing', (await say()) === '' && !(await ui.locator('.tab-ring').isVisible()), await say());
  await over(work);
  check('another Space has the ring and says Reopen in Work', await until(async () => (await say()) === 'Reopen in Work' && (await ui.locator('.tab-ring').isVisible())), await say());
  const [handAt, footAt] = [await ui.locator('.tab-hand').boundingBox(), await ui.locator('[data-workspaces]').boundingBox()];
  check('the tab in hand is over the dots and covers none', handAt.y > 0 && handAt.y + handAt.height <= footAt.y, JSON.stringify([handAt, footAt]));
  await shoot('tab');
  // Where it changes sides it holds for a few pixels, and near the right edge it moves left.
  const hand = () => ui.locator('.tab-hand').boundingBox();
  const tall = (await hand()).height;
  const edge = 700 - 4 - 12 - tall;
  const sideAt = async (x, y) => {
    await page.mouse.move(x, y);
    await settle(page);
    const b = await hand();
    return b.y > y ? 'under' : 'over';
  };
  const sides = [];
  for (const y of [edge - 6, edge + 1, edge - 1, edge + 1, edge - 6]) sides.push(await sideAt(600, y));
  check('it holds its side of the pointer for a hand that shakes', sides.join() === 'under,over,over,over,under', sides.join());
  await sideAt(1190, 300);
  const right = await hand();
  check('and is whole at the right edge', right.x + right.width <= 1200 && right.x > 0, JSON.stringify(right));
  await over(work);
  await page.keyboard.press('Escape');
  await letGo();
  check('Escape leaves the tab', (await tabAt('two')).id === two);

  // Its page has unsaved work: the question comes first, and staying leaves the tab as it was.
  const card = ui.getByRole('alertdialog');
  const stay = card.getByRole('button', { name: 'Stay', exact: true });
  const asks = async (title, answer) => (await until(() => card.isVisible())) && (await card.innerText()).startsWith(title) && (await card.getByRole('button', { name: answer, exact: true }).count()) === 1;
  const answered = async () => { await until(async () => (await card.count()) === 0); await settle(page); };
  await lib.fire('unsaved', 'yes', { tab: two });
  await pick(await rowAt('two'));
  await over(work);
  await until(async () => (await say()) === 'Reopen in Work');
  await letGo();
  check('with unsaved work it asks Reopen in Work? first', await asks('Reopen in Work?', 'Reopen'), await card.innerText().catch(() => 'no question'));
  check('Stay has the keyboard', await until(() => stay.evaluate((b) => b === b.ownerDocument.activeElement)));
  await shoot('asks');
  await page.keyboard.press('Escape');
  await answered();
  check('Escape stays: the same tab, in Main, in front', (await tabAt('two')).id === two && (await tabAt('two')).workspace === '' && (await lib.regions()).active === two, JSON.stringify((await lib.regions()).tabs));

  await pick(await rowAt('two'));
  await over(work);
  await until(async () => (await say()) === 'Reopen in Work');
  await letGo();
  await asks('Reopen in Work?', 'Reopen');
  check('nothing has moved while it asks', (await tabAt('two')).id === two && (await lib.regions()).tabs.length === 2);
  await card.getByRole('button', { name: 'Reopen', exact: true }).click();
  await answered();
  check('after Reopen it is a new tab', await until(async () => { const t = await tabAt('two'); return t && t.id !== two; }), JSON.stringify((await lib.regions()).tabs));
  check('the old Space stays in view, without it', (await main.getAttribute('aria-pressed')) === 'true' && (await until(async () => (await listed('two').count()) === 0)));

  check("and it is one of Work's, with Work's logins", (await tabAt('two')).workspace === id, JSON.stringify(await tabAt('two')));

  // Undone, the tab is back in Main, in front; the one in Work stays, and is closed here.
  const there = (await tabAt('two')).id;
  await send({ t: 'run', text: 'tab.reopenClosed' });
  const isBack = async () => (await lib.regions()).tabs.find((t) => t.url.startsWith('https://two.') && t.id !== there);
  check('Reopen Closed Tab brings it back in Main', await until(async () => (await isBack())?.workspace === ''), JSON.stringify((await lib.regions()).tabs));
  await send({ t: 'closeTab', id: there });
  await until(async () => (await lib.regions()).tabs.length === 2);
  await settle(page);
  // Just off the dot, in the gap to the next and at the foot's top edge, still counts.
  await pick(await rowAt('two'));
  const [dot, foot] = [await work.boundingBox(), await ui.locator('[data-workspaces]').boundingBox()];
  await page.mouse.move(dot.x + dot.width + 1, foot.y + 1, { steps: 5 });
  check('beside the dot, at the top of the foot, counts too', await until(async () => (await say()) === 'Reopen in Work'), await say());
  await page.keyboard.press('Escape');
  await letGo();
  // The menu's does the same.
  await (await rowAt('two')).click({ button: 'right' });
  await ui.getByRole('menuitem', { name: 'Reopen in Work', exact: true }).click();
  check('Reopen in Work, in its menu, takes it there', await until(async () => (await tabAt('two'))?.workspace === id));

  // A pin on its own Space's dot stays, its place too.
  const before = JSON.stringify(pins());
  await pick(ui.locator('[role=tablist] [data-pin="a1"]'));
  await over(main);
  check('a pin over its own Space says nothing', (await say()) === '' && !(await ui.locator('.tab-ring').isVisible()), await say());
  await letGo();
  check('and stays where it was', JSON.stringify(pins()) === before, JSON.stringify(pins()));

  // A pin, then a folder with a pin in it.
  await pick(ui.locator('[role=tablist] [data-pin="a1"]'));
  await over(work);
  check('a pin says Move to Work', await until(async () => (await say()) === 'Move to Work'), await say());
  await shoot('pin');
  await letGo();
  check('a pin goes there', await until(() => inWork() === 'news'), inWork());
  // A folder whose open page has unsaved work goes whole, or not at all.
  await send({ t: 'openPin', pin: 'a2' });
  await until(async () => (await tabAt('mail'))?.id === (await lib.regions()).active);
  const mail = (await tabAt('mail')).id;
  await lib.fire('unsaved', 'yes', { tab: mail });
  const folderThere = async () => {
    await pick(ui.locator('[role=tablist] [data-pin-folder="f1"]'));
    await over(work);
    await until(async () => (await say()) === 'Move to Work');
    await letGo();
  };
  await folderThere();
  check('a folder asks Move to Work? first', await asks('Move to Work?', 'Move'), await card.innerText().catch(() => 'no question'));
  await shoot('folder-asks');
  await stay.click();
  await answered();
  check('Stay leaves the folder and its tab', inWork() === 'news' && (await tabAt('mail')).id === mail, inWork());
  await folderThere();
  await asks('Move to Work?', 'Move');
  await card.getByRole('button', { name: 'Move', exact: true }).click();
  await answered();
  check('after Move its tab is open in Work', await until(async () => { const t = await tabAt('mail'); return t && t.id !== mail && t.workspace === id; }), JSON.stringify((await lib.regions()).tabs));
  await send({ t: 'closeTab', id: (await tabAt('mail')).id });
  await until(async () => !(await tabAt('mail')));
  check('and a folder, with what is in it', (await until(() => inWork() === 'news,Trips,mail')) && pins().find((p) => p.id === 'a2').folder === 'f1', inWork());
  await page.screenshot({ path: path.join(lib.out, 'arshell-space-drop-done.png') });
  // A pin by its menu, back and there again.
  await work.click();
  await ui.locator('[role=tablist] [data-pin="a1"]').click({ button: 'right' });
  await ui.getByRole('menuitem', { name: 'Move to Main', exact: true }).click();
  check('Move to Main, in a pin\'s menu, takes it back', await until(() => inWork() === 'Trips,mail'), inWork());
  await ui.locator('[role=tablist] [data-pin-folder="f1"]').click({ button: 'right' });
  check("and a folder's menu has it", await until(async () => (await ui.getByRole('menuitem', { name: 'Move to Main', exact: true }).count()) === 1));
  await page.keyboard.press('Escape');
  await main.click();
  await ui.locator('[role=tablist] [data-pin="a1"]').click({ button: 'right' });
  await ui.getByRole('menuitem', { name: 'Move to Work', exact: true }).click();
  await until(() => inWork() === 'Trips,mail,news');
  await work.click();
  check('Work lists the tab and the pins', (await until(async () => (await listed('two').count()) === 1)) && (await ui.locator('[role=tablist] :is([data-pin="a1"], [data-pin-folder="f1"])').count()) === 2);
  // From four other Spaces on they are in a submenu, in the dots' order.
  for (const text of ['Home', 'Trips', 'Study']) await send({ t: 'createWorkspace', text, color: '#5b7fd6' });
  await until(async () => (await dots.count()) === 5);
  await main.click();
  await (await rowAt('one')).click({ button: 'right' });
  check('with four others the menu has none by itself', (await ui.getByRole('menuitem', { name: /^Reopen in/ }).count()) === 0);
  await ui.getByRole('menuitem', { name: 'Another Space', exact: true }).click();
  const named = ui.getByRole('menuitem', { name: /^Reopen in/ });
  await until(async () => (await named.count()) === 4);
  const names = (await named.allInnerTexts()).map((t) => t.trim()).join();
  check('Another Space has them all', names === 'Reopen in Work,Reopen in Home,Reopen in Trips,Reopen in Study', names);
  await shoot('menu');
  await named.nth(1).click();
  check('and one takes the tab there', await until(async () => { const t = await tabAt('one'); return t && t.workspace && t.workspace !== id; }));
  check('no errors in the pages', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.stop();
  await lib.done();
})();
