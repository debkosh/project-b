// Many tabs in the standard shell, on the mock engine: with the tabs on top they narrow, then
// scroll, New Tab staying after them with empty strip to drag the window by; and the active
// tab in view (docs/shells.md, rule 37) where the contract's check can't know to look: in a
// folded group, and as the sidebar opens again.
// Run: node shell/e2e/shells/pbshell-tabs.cjs   (from the repo root, after `npm run build`
// in shell/)

const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, fire, regions, settle, until } = lib;

const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });
const many = 25;

(async () => {
  await lib.start(['-use=pbshell']);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser, { viewport: { width: 1000, height: 600 } });
  const { page, ui } = w;
  page.setDefaultTimeout(5000);
  const tabs = ui.locator('[role=tab]');
  await until(async () => (await tabs.count()) === 1, 10000);
  await send({ t: 'navigate', text: 'https://site-1.example.com/' });
  for (let i = 2; i <= many; i++) await send({ t: 'newTab', text: `https://site-${i}.example.com/` });
  await until(async () => (await tabs.count()) === many);
  const ids = (await regions()).tabs.map((t) => t.id);
  const last = ids[many - 1];
  const place = async (id) => {
    await settle(page);
    return lib.tabPlace(w, id);
  };
  const activate = async (id) => {
    await send({ t: 'activateTab', id });
    await until(async () => (await ui.locator(`[role=tab][data-tab="${id}"][aria-selected=true]`).count()) === 1);
    return place(id);
  };

  // On the side: a folded group shows its active tab alone, under its header.
  await send({ t: 'createGroup', ids: ids.slice(12, 16) });
  await until(async () => (await ui.locator('.sidebar .grouped').count()) === 4);
  await ui.locator('.sidebar .group').click();
  await until(async () => (await ui.locator('.sidebar .grouped').count()) === 0);
  await activate(ids[0]);
  let at = await activate(ids[14]);
  check('on the side, a tab in a folded group, made active, is whole in view', at.whole && at.scroll > 0, JSON.stringify(at));

  // New Tab goes back to a new tab the window has, one with nothing in it, and brings it to
  // where a new one opens, the top; one in a group stays where it is.
  await send({ t: 'newTab' });
  await until(async () => (await regions()).tabs.length === many + 1);
  const blank = (await regions()).active;
  const at0 = async () => (await regions()).tabs.findIndex((t) => t.id === blank);
  check('on the side, a new tab opens first', (await at0()) === 0, String(await at0()));
  await send({ t: 'moveTab', id: blank, index: 8 });
  await until(async () => (await at0()) === 8);
  await activate(last);
  await lib.scrollTabs(w, last, true);
  await ui.locator('.sidebar .new-tab').click();
  check('New Tab brings back the empty tab from the middle of the list, first, active and in view',
    await until(async () => (await regions()).active === blank && (await at0()) === 0 && (await regions()).tabs.length === many + 1) && (await place(blank)).whole, JSON.stringify({ at: await at0(), place: await place(blank) }));
  await send({ t: 'moveTab', id: blank, index: 8 });
  await until(async () => (await at0()) === 8);
  await send({ t: 'createGroup', ids: [blank] });
  await until(async () => (await regions()).tabs.find((t) => t.id === blank)?.group);
  await activate(last);
  await ui.locator('.sidebar .new-tab').click();
  check('and one in a group stays in it, where it is', await until(async () => (await regions()).active === blank) && (await at0()) === 8 && !!(await regions()).tabs.find((t) => t.id === blank).group, String(await at0()));
  await lib.closeTab(blank);
  await until(async () => (await regions()).tabs.length === many);

  // The sidebar opened again shows the active tab, wherever its list was.
  await activate(last);
  await lib.scrollTabs(w, last);
  at = await place(last);
  check('scrolled away by hand, the active tab is out of view', !at.whole && at.scroll === 0, JSON.stringify(at));
  await ui.getByRole('button', { name: 'Hide sidebar' }).click();
  await until(async () => (await ui.locator('.sidebar').evaluate((e) => e.offsetWidth)) === 0);
  let round = await lib.tabRound(w);
  check('hidden, the sidebar is out of the Tab key\'s reach: all it lands on shows', round.length > 5 && round.every((c) => c.shows), JSON.stringify({ controls: round.length, unseen: round.filter((c) => !c.shows).map((c) => c.name) }));
  await fire('menu', 'tab.previous');
  check('Select Previous Tab works with it hidden', await until(async () => (await regions()).active === ids[many - 2]), String((await regions()).active));
  await activate(last);
  await lib.scrollTabs(w, last);
  await ui.getByRole('button', { name: 'Show sidebar' }).click();
  await until(async () => (await ui.locator('.sidebar').evaluate((e) => e.offsetWidth)) === 220);
  at = await place(last);
  check('the sidebar hidden and shown again brings it back', at.whole && at.scroll > 0, JSON.stringify(at));
  round = await lib.tabRound(w);
  check('and the Tab key reaches its New Tab and tabs', round.some((c) => c.name === 'New Tab') && round.filter((c) => c.name.includes('site-')).length > 5, JSON.stringify(round.map((c) => c.name)));

  // On top.
  await fire('menu', 'view.tabsTop');
  await until(async () => (await ui.locator('.strip [role=tab]').count()) > 1);
  at = await place(last);
  check('on top, the active tab is whole in view as the strip is first drawn', at.whole && at.scroll > 0, JSON.stringify(at));
  const strip = async () => {
    await settle(page);
    return w.shell().evaluate(() => {
      const of = (q) => document.querySelector(q)?.getBoundingClientRect().toJSON();
      const tabs = [...document.querySelectorAll('.strip [role=tab]')].map((e) => e.getBoundingClientRect().width);
      return { width: innerWidth, list: of('.strip [role=tablist]'), add: of('.strip .new-tab'), narrowest: Math.min(...tabs) };
    });
  };
  let s = await strip();
  check('the tabs are 56px, their least', Math.round(s.narrowest) === 56, JSON.stringify(s));
  check('New Tab stays whole in the window', s.add.right <= s.width, JSON.stringify(s));
  const free = { x: s.add.right + 12, y: s.add.y + s.add.height / 2 };
  check('with empty strip after it that drags the window', free.x < s.width - 4 && (await regions(free)).hit === 'drag', JSON.stringify({ free, hit: (await regions(free)).hit }));
  check('and New Tab takes a press', (await regions({ x: s.add.x + s.add.width / 2, y: free.y })).hit === 'shell');

  // Scrolled to its start, tabs lie past the strip's end, where they claim nothing.
  await lib.scrollTabs(w, last);
  await settle(page);
  check('scrolled to its start, the empty strip still drags', (await regions(free)).hit === 'drag', (await regions(free)).hit);
  await ui.locator('.strip [role=tablist]').hover();
  await page.mouse.wheel(0, 200);
  check('a mouse\'s wheel turns the strip sideways', await until(async () => (await place(last)).scroll === 200), JSON.stringify(await place(last)));
  await ui.locator('.strip .new-tab').click();
  await until(async () => (await regions()).tabs.length === many + 1);
  const made = (await regions()).active;
  at = await place(made);
  check('New Tab\'s tab is whole in view', made !== last && at.whole && at.scroll > 200, JSON.stringify(at));
  at = await activate(ids[14]);
  check('and one in the folded group', at.whole, JSON.stringify(at));

  // Few tabs are as wide as they were, with nothing to scroll.
  for (const id of [made, ...ids.slice(3)]) await lib.closeTab(id);
  await until(async () => (await ui.locator('.strip [role=tab]').count()) === 3);
  s = await strip();
  check('three tabs are 168px each, New Tab right after them', Math.round(s.narrowest) === 168 && s.add.x - s.list.right < 8, JSON.stringify(s));

  check('no errors in the pages', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
