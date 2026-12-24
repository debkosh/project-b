// Curve's splits in its sidebar (docs/split-view.md), on the mock engine: Open in Split in a
// tab's menu, pages above and below each other as cards 8px apart, one row a split, and in the
// narrowest sidebar the icons there is room for and how many more. Light and dark, shot for
// the eye. arshell.cjs has the commands from the menu bar.
// Run: node shell/e2e/shells/arshell-splits.cjs   (from the repo root, after `npm run build`
// in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, fire, settle, until } = lib;

const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });
const sites = ['docs', 'mail', 'news', 'maps', 'music'].map((s) => `https://${s}.example.com/`);
const near = (a, b) => Math.abs(a - b) <= 1;

(async () => {
  await lib.start(['-use=arshell']);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser, { viewport: { width: 1200, height: 800 } });
  const { page, ui } = w;
  page.setDefaultTimeout(5000);
  // The shell first, as it says where new tabs go: tabs opened while it loads land in either order.
  await until(async () => (await lib.regions()).visible.length === 1, 10000);
  await settle(page);
  for (const [i, u] of sites.entries()) {
    await send(i ? { t: 'newTab', text: u } : { t: 'navigate', text: u });
    await until(async () => (await lib.regions()).tabs.length === i + 1);
  }
  const all = ui.locator('.list [role=tab]');
  await until(async () => (await all.count()) === sites.length, 10000);
  const [a, b, c, d, e] = await w.shell().evaluate(() => [...document.querySelectorAll('.list [role=tab]')].map((e) => +e.dataset.tab));
  const row = (id) => ui.locator(`.list [role=tab][data-tab="${id}"]`);
  const item = (name) => ui.getByRole('menuitem', { name: new RegExp(`^${name}`) });
  const split = ui.locator('.list [data-split]');
  const pages = async () => Object.fromEntries((await lib.regions()).visible.map((v) => [v.tab, v.rect]));
  // The window gives the shell the pointer on the first move into its part, so a hover there
  // begins with the next, as a person's many moves do; Playwright's hover is one.
  const hover = async (locator) => {
    const at = await locator.boundingBox();
    await page.mouse.move(at.x + at.width / 2 - 1, at.y + at.height / 2);
    await page.mouse.move(at.x + at.width / 2, at.y + at.height / 2);
  };
  // A page's sound in the row: its button, or the badge on its icon.
  const sound = async (id) => ({
    width: Math.round((await row(id).boundingBox()).width),
    button: await row(id).locator('[data-sound]').isVisible(),
    badge: await row(id).locator('.sound-badge').isVisible(),
  });
  const plays = async (id, on = 'on') => {
    await fire('sound', on, { tab: id });
    await until(async () => !!(await lib.regions()).tabs.find((t) => t.id === id).audible === (on === 'on'));
    await settle(page);
  };
  const shoot = async (name) => {
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `arshell-splits-${name}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };

  await row(a).click();
  await until(async () => (await lib.regions()).active === a);
  await row(b).click({ button: 'right' });
  await item('Open in Split').waitFor();
  await shoot('menu-out');
  await item('Open in Split').click();
  check('Open in Split puts the page to the right, 8px apart', await until(async () => {
    const p = await pages();
    return p[a] && p[b] && near(p[a].x + p[a].w + 8, p[b].x) && near(p[a].h, p[b].h);
  }), JSON.stringify(await pages()));
  await shoot('two');
  await plays(a);
  const mark = await sound(a);
  check('a page that plays has the button from 96px, the badge under it', mark.width >= 96 ? mark.button && !mark.badge : mark.badge && !mark.button, JSON.stringify(mark));
  await shoot('sound-two');
  await send({ t: 'splitTab', id: c, with: b, side: 'bottom' });
  check('a third goes under it', await until(async () => {
    const p = await pages();
    return p[c] && near(p[b].x, p[c].x) && near(p[b].y + p[b].h + 8, p[c].y);
  }), JSON.stringify(await pages()));
  await send({ t: 'splitTab', id: d, with: a, side: 'bottom' });
  check('four in one row, the active one named', await until(async () => (await split.locator('[role=tab]').count()) === 4 && (await split.locator('.label').count()) === 1));
  await shoot('four');
  await plays(d);
  const [icon, named] = [await sound(a), await sound(d)];
  check('as an icon it has the badge, with its name the button', icon.badge && !icon.button && named.width >= 96 && named.button && !named.badge, JSON.stringify([icon, named]));
  await row(b).click();
  await until(async () => (await lib.regions()).active === b);
  await send({ t: 'unsplitTab', id: c });
  await send({ t: 'unsplitTab', id: d });
  await until(async () => (await split.locator('.label').count()) === 2);
  // Wide enough that both of two have the button.
  const side = await ui.getByRole('separator', { name: 'Resize sidebar' }).boundingBox();
  const drag = async (from, to) => {
    await page.mouse.move(from - 1, 400);
    await page.mouse.move(from, 400);
    await page.mouse.down();
    await page.mouse.move(to, 400, { steps: 5 });
    await page.mouse.up();
    await settle(page);
  };
  await drag(side.x + side.width / 2, 340);
  await row(a).locator('[data-sound]').click();
  check('a press on the button mutes that page alone, and leaves the active one', await until(async () => {
    const now = await lib.regions();
    return now.active === b && now.tabs.filter((t) => t.muted).map((t) => t.id).join() === String(a) && (await row(a).locator('[data-sound]').getAttribute('aria-label')).startsWith('Unmute');
  }));
  await send({ t: 'muteTab', id: a, on: false });
  for (const id of [a, d]) await plays(id, '');
  const now = await ui.getByRole('separator', { name: 'Resize sidebar' }).boundingBox();
  await drag(now.x + now.width / 2, side.x + side.width / 2);
  await send({ t: 'splitTab', id: c, with: b, side: 'bottom' });
  await send({ t: 'splitTab', id: d, with: a, side: 'bottom' });
  await until(async () => (await split.locator('[role=tab]').count()) === 4);

  // The handle at a page's top edge: Take Out of Split, and Close Tab on another.
  // Its page is laid out a moment after its row is drawn.
  const press = async (id, name) => {
    await until(async () => !!(await pages())[id]);
    await settle(page);
    const at = (await pages())[id];
    await page.mouse.move(at.x + at.w / 2 - 1, at.y + 3);
    await page.mouse.move(at.x + at.w / 2, at.y + 3);
    const button = ui.locator(`.card[data-page="${id}"]`).getByRole('button', { name });
    await button.waitFor();
    if (name === 'Close Tab') await shoot('handle');
    await button.click();
  };
  await press(d, 'Take Out of Split');
  check("a page's handle takes it out of the split, its tab staying", await until(async () => (await split.locator('[role=tab]').count()) === 3 && (await row(d).count()) === 1));
  check('a screen reader hears it', await until(async () => (await ui.locator('.ui-said').textContent()) === 'Taken out of split'));
  const before = await all.count();
  await send({ t: 'splitTab', id: e, with: a, side: 'bottom' });
  await until(async () => !!(await pages())[e]);
  await press(e, 'Close Tab');
  check('and closes another', await until(async () => (await all.count()) === before - 1 && !(await pages())[e]));
  await send({ t: 'splitTab', id: d, with: a, side: 'bottom' });
  await until(async () => (await split.locator('[role=tab]').count()) === 4);

  const edge = await ui.getByRole('separator', { name: 'Resize sidebar' }).boundingBox();
  await page.mouse.move(edge.x + edge.width / 2, 400);
  await page.mouse.down();
  await page.mouse.move(100, 400, { steps: 5 });
  await page.mouse.up();
  check('in the narrowest sidebar, one icon and how many more', await until(async () => (await split.locator('.more').count()) === 1 && (await split.locator('.more').textContent()) === '+2'));
  const wide = await split.evaluate((s) => [s.scrollWidth, s.clientWidth]);
  check('and the row holds them', wide[0] <= wide[1], wide.join());
  await hover(split.locator('.more'));
  check('pointing at it lists their names', await until(async () => (await ui.locator('.names-tip div').count()) === 2));
  await shoot('narrow-more');
  await page.mouse.move(900, 500);
  await split.locator('[aria-selected=true]').click({ button: 'right' });
  await item('Take Out of Split').waitFor();
  // Move in Split by the keyboard alone, one step.
  const moved = (await lib.regions()).active;
  const from = await pages();
  await item('Move in Split').focus();
  await page.keyboard.press('ArrowRight');
  const ways = ui.getByRole('menu', { name: 'Move in Split' }).getByRole('menuitem');
  await ways.first().waitFor();
  await shoot('menu-in');
  const offered = (await ways.allTextContents()).map((s) => s.trim());
  const { x, y } = from[moved];
  const wanted = [['Left', (r) => r.x < x], ['Right', (r) => r.x > x], ['Up', (r) => r.y < y], ['Down', (r) => r.y > y]].filter(([, on]) => Object.values(from).some(on)).map(([to]) => to);
  check('one page of four is offered each way that has a page', offered.length === 2 && offered.join() === wanted.join(), `${offered} for ${wanted}`);
  const way = (await ways.first().textContent()).trim();
  check('Right opens Move in Split on its first way', await until(() => ways.first().evaluate((el) => el === document.activeElement)));
  await page.keyboard.press('ArrowLeft');
  check('Left closes it, the menu staying', (await until(async () => (await ways.count()) === 0)) && await item('Move in Split').evaluate((el) => el === document.activeElement));
  await page.keyboard.press('ArrowRight');
  await ways.first().waitFor();
  await page.keyboard.press('Escape');
  check('Escape closes it alone too', (await until(async () => (await ways.count()) === 0)) && await item('Move in Split').evaluate((el) => el === document.activeElement));
  await page.keyboard.press('ArrowRight');
  await ways.first().waitFor();
  await page.keyboard.press('Enter');
  check('Enter moves the page, with all four still there and it the active one', await until(async () => {
    const p = await pages();
    return Object.keys(p).length === 4 && JSON.stringify(p[moved]) !== JSON.stringify(from[moved]) && (await lib.regions()).active === moved;
  }), JSON.stringify([way, from, await pages()]));
  check('a screen reader hears where it went', await until(async () => (await ui.locator('.ui-said').textContent()) === `Moved ${way.toLowerCase()}`));
  await split.locator('[aria-selected=true]').click({ button: 'right' });
  await item('Separate All').waitFor();
  await item('Separate All').click();
  check('a screen reader hears that they are apart', await until(async () => (await ui.locator('.ui-said').textContent()) === 'Tabs separated'));
  check('Separate All shows one page again', await until(async () => (await split.count()) === 0 && Object.keys(await pages()).length === 1));

  check('no errors in the pages', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
