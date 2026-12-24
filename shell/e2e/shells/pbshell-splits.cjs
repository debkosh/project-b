// The standard shell's splits (docs/split-view.md), on the mock engine: Open in Split in a
// tab's menu; pages beside, above and below each other, 4px apart, a divider that drags; one
// row a split in the sidebar and in the strip on top, names for two and icons from three, and
// how many more past what fits; Take Out of Split and Separate All. Light and dark, both
// layouts, shot for the eye.
// Run: node shell/e2e/shells/pbshell-splits.cjs   (from the repo root, after `npm run build`
// in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, fire, settle, until } = lib;

const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });
const sites = ['docs', 'mail', 'news', 'maps', 'music', 'photos', 'notes'].map((s) => `https://${s}.example.com/`);
const near = (a, b) => Math.abs(a - b) <= 1;

(async () => {
  await lib.start(['-use=pbshell']);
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
  const all = ui.locator('.sidebar [role=tab]');
  await until(async () => (await all.count()) === sites.length, 10000);
  const ids = await w.shell().evaluate(() => [...document.querySelectorAll('.sidebar [role=tab]')].map((e) => +e.dataset.tab));
  const row = (id) => ui.locator(`.sidebar [role=tab][data-tab="${id}"]`);
  const menu = ui.locator('.ui-context-menu').first();
  const item = (name) => menu.getByRole('menuitem', { name, exact: true });
  const split = ui.locator('.sidebar [data-split]');
  // Where each page shown is, by its tab.
  const pages = async () => Object.fromEntries((await lib.regions()).visible.map((v) => [v.tab, v.rect]));
  const [a, b, c, d, e, f] = ids;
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
      await page.screenshot({ path: path.join(lib.out, `standard-splits-${name}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };

  await row(a).click();
  await until(async () => (await lib.regions()).active === a);
  await row(a).click({ button: 'right' });
  check("the active tab's own menu offers no split", (await item('Duplicate Tab').count()) === 1 && (await item('Open in Split').count()) === 0);
  await page.keyboard.press('Escape');
  await row(b).click({ button: 'right' });
  await item('Open in Split').waitFor();
  await shoot('menu-out');
  await item('Open in Split').click();
  check('Open in Split shows both pages, the new one to the right, 4px apart', await until(async () => {
    const p = await pages();
    return p[a] && p[b] && near(p[a].x + p[a].w + 4, p[b].x) && near(p[a].y, p[b].y) && near(p[a].h, p[b].h);
  }), JSON.stringify(await pages()));
  check('they are one row in the sidebar, both named', (await split.count()) === 1 && (await split.locator('.name').count()) === 2);
  check("with no icons, each has its site's letter on its tile", await until(async () => {
    const each = await split.locator('[role=tab]').evaluateAll((tabs) => tabs.map((t) => [t.title.replace('Mock ', '')[0].toUpperCase(), t.querySelector('.site-mark.letter')?.textContent.trim()]));
    return each.length === 2 && each.every(([site, letter]) => site === letter);
  }));
  check('and the tab dropped in is the active one', (await lib.regions()).active === b);
  await plays(a);
  const slim = await sound(a);
  check('one of two that plays, its part under 96px, has the badge', slim.width < 96 && slim.badge && !slim.button, JSON.stringify(slim));
  await shoot('sound-two');
  await plays(a, '');

  await send({ t: 'splitTab', id: c, with: b, side: 'bottom' });
  check('a third goes under it, as wide', await until(async () => {
    const p = await pages();
    return p[c] && near(p[b].x, p[c].x) && near(p[b].w, p[c].w) && near(p[b].y + p[b].h + 4, p[c].y) && near(p[a].h, p[b].h + p[c].h + 4);
  }), JSON.stringify(await pages()));
  check('from three, only the active page keeps its name', await until(async () => (await split.locator('.name').count()) === 1 && (await row(c).locator('.name').count()) === 1));

  await plays(a);
  await plays(c);
  let [icon, named] = [await sound(a), await sound(c)];
  check('a page that plays has the badge as an icon, the button with its name', icon.badge && !icon.button && named.width >= 96 && named.button && !named.badge, JSON.stringify([icon, named]));
  check('and the row still holds them', await split.evaluate((s) => s.scrollWidth <= s.clientWidth));
  check('a screen reader hears it', (await row(a).getAttribute('aria-label')).endsWith(', in a split, playing sound'), await row(a).getAttribute('aria-label'));
  await shoot('sound');
  await plays(a, '');
  await plays(c, '');
  named = await sound(c);
  check('and nothing once it stops', !named.button && !named.badge && !(await sound(a)).badge);

  // The handle at a page's top edge: the strip alone is the shell's until it is pointed at.
  const handle = ui.locator(`.pane[data-page="${b}"] .split-handle`);
  const top = (await pages())[b];
  const hitAt = async (x, y) => (await lib.regions({ x, y })).hit;
  const [midX, stripY] = [top.x + top.w / 2, top.y + 3];
  check("a page in a split gives the shell a strip of its top edge, and no more", await until(async () => (await hitAt(midX, stripY)) === 'shell') && (await hitAt(midX, top.y + 24)) === 'page' && (await hitAt(top.x + 20, stripY)) === 'page');
  await page.mouse.move(midX - 1, stripY);
  await page.mouse.move(midX, stripY);
  check('pointing at it brings up its handle', await until(() => handle.getByRole('button', { name: 'Take Out of Split' }).isVisible()));
  check('which is the shell\'s', await until(async () => (await hitAt(midX, top.y + 24)) === 'shell'));
  await shoot('handle');
  // Off it and back at once, in the shell itself, as a slow machine would make a slow hand of it.
  const kept = await handle.evaluate(async (el) => {
    el.dispatchEvent(new PointerEvent('pointerleave'));
    const still = el.classList.contains('open');
    el.dispatchEvent(new PointerEvent('pointerenter'));
    await new Promise((done) => setTimeout(done, 500));
    return still && el.classList.contains('open');
  });
  check('slipping off it and back keeps it', kept);
  await handle.evaluate(() => window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })));
  check('Escape takes it away', await until(async () => !(await handle.getByRole('button', { name: 'Close Tab' }).isVisible())));
  await page.mouse.move(top.x + 20, top.y + top.h - 20);
  await page.mouse.move(midX - 1, stripY);
  await page.mouse.move(midX, stripY);
  await handle.getByRole('button', { name: 'Close Tab' }).waitFor();
  await page.mouse.move(top.x + 20, top.y + top.h - 20);
  check('and leaving takes it away', await until(async () => !(await handle.getByRole('button', { name: 'Close Tab' }).isVisible()) && (await hitAt(midX, top.y + 24)) === 'page'));

  // The divider between the left page and the right two, 100px to the left.
  const was = await pages();
  const x = was[a].x + was[a].w + 2;
  const y = was[a].y + 60;
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x - 50, y, { steps: 5 });
  await page.mouse.move(x - 100, y, { steps: 5 });
  await page.mouse.up();
  const moved = () => pages().then((p) => near(p[a].w, was[a].w - 100) && near(p[b].x, was[b].x - 100) && near(p[c].x, was[c].x - 100));
  check('a divider drags, both sides following', await until(moved), JSON.stringify([was, await pages()]));
  await settle(page);
  check('and stays once Go has the sizes', await moved());

  for (const id of [d, e, f]) await send({ t: 'splitTab', id, with: a, side: 'top' });
  check('six pages: one icon and how many more, by the active name', await until(async () => (await split.locator('[role=tab]').count()) === 2 && (await split.locator('.more').textContent()) === '+4'));
  const words = await split.locator('.name').evaluate((n) => n.getBoundingClientRect().width);
  check('whose words keep 72px', words >= 72, words);
  const room = await split.evaluate((s) => [s.scrollWidth <= s.clientWidth, s.getBoundingClientRect().right <= s.parentElement.getBoundingClientRect().right + 1]);
  check('and the row holds them', room.every(Boolean), JSON.stringify(room));
  const tip = ui.locator('.names-tip');
  const more = split.locator('.more');
  const hidden = (await more.getAttribute('aria-label')).split(': ')[1].split(', ');
  await hover(more);
  check('pointing at how many more lists their names', await until(async () => (await tip.locator('div').allTextContents()).join() === hidden.join()) && hidden.length === 4, `${await tip.locator('div').allTextContents()} for ${hidden}`);
  await shoot('more');
  await page.mouse.move(900, 500);
  check('and leaving takes the list away', await until(async () => (await tip.count()) === 0));
  // A Tab first, so the browser takes the focus for the keyboard's.
  await split.locator('[role=tab]').first().press('Tab');
  await more.focus();
  check('the keyboard on it lists them too', await until(async () => (await tip.count()) === 1));
  await more.evaluate((x) => x.blur());

  await row(f).click({ button: 'right' });
  await item('Take Out of Split').waitFor();
  await shoot('menu-in');
  await item('Take Out of Split').click();
  check('Take Out of Split leaves the tab in the list, out of the row', await until(async () => (await split.locator(`[data-tab="${f}"]`).count()) === 0 && (await row(f).count()) === 1));
  await send({ t: 'unsplitTab', id: e });
  await send({ t: 'unsplitTab', id: d });
  await row(a).click();
  check('back to three', await until(async () => Object.keys(await pages()).length === 3));
  await send({ t: 'createGroup', ids: [a] });
  await settle(page);
  await send({ t: 'splitTab', id: f, with: e, side: 'right' });
  await until(async () => (await split.count()) === 2);

  await shoot('side');
  await fire('menu', 'view.tabsTop');
  check('on top, each split is one item of the strip', await until(async () => (await ui.locator('.strip [data-split]').count()) === 2));
  await shoot('top');

  await ui.locator(`.strip [data-tab="${f}"]`).click({ button: 'right' });
  await item('Separate All').click();
  check('Separate All leaves each tab alone', await until(async () => (await ui.locator('.strip [data-split]').count()) === 1 && (await ui.locator(`.strip [data-tab="${e}"]`).count()) === 1));

  // Many tabs on top: they narrow and scroll, a split never past its icons.
  for (let i = 0; i < 14; i++) await send({ t: 'newTab', text: `https://more${i}.example.com/`, background: true });
  await until(async () => (await ui.locator('.strip [role=tab]').count()) === ids.length + 14);
  await ui.locator(`.strip [data-tab="${a}"]`).click();
  await settle(page);
  const whole = await ui.locator('.strip [data-split]').evaluate((s) => [s.scrollWidth, s.clientWidth]);
  check('with many tabs a split still holds its parts', whole[0] <= whole[1], whole.join());
  await shoot('top-many');

  // Move in Split, for whom a drag is no way: the first page, left of the other two, changes
  // places with the upper one (does: swapInSplit). It is at the left already, so Left isn't offered.
  const from = await pages();
  await ui.locator(`.strip [data-tab="${a}"]`).click({ button: 'right' });
  await item('Move in Split').click();
  const to = ui.getByRole('menuitem', { name: 'Right', exact: true });
  await to.waitFor();
  await shoot('menu-move');
  check('Move in Split offers the ways it can go', (await ui.getByRole('menuitem', { name: /^(Left|Right|Up|Down)$/ }).allTextContents()).map((s) => s.trim()).join() === 'Right,Up,Down');
  await to.click();
  check('Right has the page and the one beside it change places', await until(async () => {
    const p = await pages();
    return Object.keys(p).length === 3 && JSON.stringify([p[a], p[b]]) === JSON.stringify([from[b], from[a]]);
  }), JSON.stringify([from, await pages()]));
  check('it stays the active one, and a screen reader hears where it went', (await lib.regions()).active === a && await until(async () => (await ui.locator('.ui-said').textContent()) === 'Moved right'));

  check('no errors in the pages', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
