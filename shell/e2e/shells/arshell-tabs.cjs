// Curve's sidebar with more tabs than it has room for: New Tab stays at the top of the list as
// the tabs scroll behind it, under the pinned tabs while they show, and the active tab comes
// into view under it, never behind it (docs/shells.md, rules 37 and 38). A new tab opens right
// under New Tab, also in a folder. In Main alone, the only workspace.
// Run: node shell/e2e/shells/arshell-tabs.cjs   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, fire, regions, settle, until } = lib;

const many = 25;
const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });

(async () => {
  await lib.start(['-use=arshell']);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser, { viewport: { width: 1000, height: 600 } });
  const { page, ui } = w;
  page.setDefaultTimeout(5000);
  const tabs = ui.locator('[role=tab]');
  const newTab = ui.locator('.list .new');
  await until(async () => (await tabs.count()) === 1, 10000);
  await send({ t: 'navigate', text: 'https://site-1.example.com/' });
  for (let i = 2; i <= many; i++) {
    await send({ t: 'newTab', text: `https://site-${i}.example.com/` });
    await until(async () => (await regions()).tabs.length === i);
  }
  await until(async () => (await tabs.count()) === many);
  const first = (await regions()).active;
  check('a new tab opens first, right under New Tab', (await regions()).tabs[0].id === first && (await tabs.first().getAttribute('data-tab')) === String(first));
  const ids = (await regions()).tabs.map((t) => t.id);

  const activate = async (id) => {
    await send({ t: 'activateTab', id });
    await until(async () => (await ui.locator(`[role=tab][data-tab="${id}"][aria-selected=true]`).count()) === 1);
    await settle(page);
  };
  // Where the list, New Tab and tab id's row are.
  const where = (id) => w.shell().evaluate((id) => {
    const of = (el) => (({ top, bottom }) => ({ top: Math.round(top), bottom: Math.round(bottom) }))(el.getBoundingClientRect());
    const list = document.querySelector('.list');
    return { list: of(list), add: of(list.querySelector('.new')), row: of(list.querySelector(`[data-tab="${id}"]`)), scroll: list.scrollTop };
  }, id);
  const inside = (r, l) => r.top >= l.top && r.bottom <= l.bottom;
  // New Tab whole in view, and it is what a press in its middle reaches.
  const pressable = async () => {
    const b = await newTab.boundingBox();
    const hit = await w.shell().evaluate(([x, y]) => !!document.elementFromPoint(x, y)?.closest('.new'), [b.x + b.width / 2, b.y + b.height / 2]);
    return hit && (await regions({ x: b.x + b.width / 2, y: b.y + b.height / 2 })).hit === 'shell';
  };
  const shoot = async (name) => {
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `arshell-tabs-${name}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
    await settle(page);
  };

  const stays = async (when, name) => {
    await activate(ids[many - 1]);
    let at = await where(ids[many - 1]);
    check(`${when}, the last tab active: it is whole in view, and New Tab at the list's top, solid`, inside(at.row, at.list) && at.scroll > 0 && at.add.top === at.list.top &&
      (await newTab.evaluate((e) => !/^rgba\(.*, 0\)$|^transparent$/.test(getComputedStyle(e).backgroundColor))), JSON.stringify(at));
    check(`${when}: New Tab takes a press there`, await pressable());
    await shoot(`${name}-last`);
    await activate(ids[6]);
    at = await where(ids[6]);
    check(`${when}, a tab over the ones in view made active: whole, right under New Tab, not behind it`, inside(at.row, at.list) && at.scroll > 0 && at.row.top >= at.add.bottom && at.row.top - at.add.bottom <= 2, JSON.stringify(at));
    await shoot(`${name}-seventh`);
  };
  await stays('with no pins', 'plain');

  // Two pinned tabs, over New Tab: they scroll away, New Tab doesn't, and one made active
  // comes whole into view at the top, with New Tab under it again.
  for (const id of [ids[23], ids[22]]) {
    await activate(id);
    await fire('menu', 'tab.pin');
    await until(async () => (await regions()).tabs.find((t) => t.id === id)?.pin);
  }
  await stays('with two pins', 'pins');
  const pin = (await regions()).tabs[0].id;
  await activate(ids[many - 1]);
  await activate(pin);
  let at = await where(pin);
  check('a pinned tab made active is whole in view, New Tab under it', inside(at.row, at.list) && at.add.top >= at.row.bottom, JSON.stringify(at));
  await activate(ids[many - 1]);
  await newTab.click();
  await until(async () => (await regions()).tabs.length === many + 1);
  const made = (await regions()).active;
  await settle(page);
  at = await where(made);
  check('New Tab pressed there opens one after the pinned tabs, whole in view right under it', (await regions()).tabs[2].id === made && inside(at.row, at.list) && at.row.top >= at.add.bottom, JSON.stringify(at));

  // In a folder, a new tab is its first.
  await page.keyboard.press('Escape');
  await send({ t: 'createGroup', ids: [ids[3], ids[4]] });
  await until(async () => (await regions()).tabs.filter((t) => t.group).length === 2);
  await send({ t: 'newTab', groupWith: ids[4], text: 'https://folder.example.com/' });
  await until(async () => (await regions()).tabs.filter((t) => t.group).length === 3);
  const inFolder = (await regions()).active;
  const drawn = () => tabs.evaluateAll((els) => els.map((e) => Number(e.dataset.tab)));
  check('a new tab in a folder is its first', await until(async () => (await drawn()).indexOf(inFolder) === (await drawn()).indexOf(ids[3]) - 1), JSON.stringify(await drawn()));

  check('no errors in the pages', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
