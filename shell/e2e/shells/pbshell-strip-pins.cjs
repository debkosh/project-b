// The standard shell's pins in the strip on top, on the mock engine: each its icon alone, as
// wide with nine as with two, its tab open or not, so the other tabs have the rest of the
// strip; its name in its tooltip and for a screen reader, its sound and its waiting mark on
// the icon, and Unpin and Close Tab in its menu, as it has no ×. Light and dark shots, 1000
// wide, of nine pins and two tabs, and of two pins and six.
// Run: node shell/e2e/shells/pbshell-strip-pins.cjs   (from the repo root, after `npm run
// build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, fire, settle, until } = lib;

const names = ['news', 'mail', 'maps', 'docs', 'chat', 'photos', 'music', 'video', 'wiki'];
const icon = "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 16 16'%3E%3Ccircle cx='8' cy='8' r='7' fill='%23b3541e'/%3E%3C/svg%3E";
const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });

async function drive(browser, pins, tabs) {
  const say = (what) => `${pins} pins and ${tabs} tabs: ${what}`;
  const planted = names.slice(0, pins).map((n, i) => ({ id: `000000000000000${i}`, workspace: '', url: `https://${n}.example.com/`, title: `Our ${n}`, favicon: i % 2 ? icon : '' }));
  fs.writeFileSync(path.join(lib.profile, 'pins.json'), JSON.stringify(planted));
  await lib.start(['-use=pbshell']);
  const w = await lib.openWindow(browser, { viewport: { width: 1000, height: 600 } });
  const { page, ui } = w;
  page.setDefaultTimeout(5000);
  await fire('menu', 'view.tabsTop');
  const strip = ui.locator('.strip');
  await strip.waitFor();
  const all = async () => (await lib.regions()).tabs;
  const open = async (address, first) => {
    const n = (await all()).length;
    await send(first ? { t: 'navigate', text: address } : { t: 'newTab', text: address });
    await until(async () => (await all()).length === n + (first ? 0 : 1) && (await all()).some((t) => t.url === address && t.title.startsWith('Mock ')));
    return (await all()).find((t) => t.url === address).id;
  };
  const ordinary = [];
  for (let i = 0; i < tabs; i++) ordinary.push(await open(`https://tab${i}.example.org/`, i === 0));
  const pin = (i) => strip.locator('.tab.pinned').nth(i);
  const widths = (what) => strip.locator(what).evaluateAll((list) => list.map((e) => Math.round(e.getBoundingClientRect().width)));
  const shoot = async (name) => {
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `strip-pins-${pins}-${name}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };
  const plain = '.tab:not(.pinned)';

  check(say('every pin is 36px'), await until(async () => (await widths('.tab.pinned')).join() === Array(pins).fill(36).join()), (await widths('.tab.pinned')).join());
  check(say('an ordinary tab has the rest, up to its whole width'), (await widths(plain)).length === tabs && (await widths(plain)).every((x) => (tabs === 2 ? x === 168 : x > 90 && x <= 168)), (await widths(plain)).join());
  const middle = await pin(0).evaluate((e) => {
    const a = e.getBoundingClientRect();
    const b = e.querySelector('.icon > *').getBoundingClientRect();
    return [a.x + a.width / 2 - b.x - b.width / 2, a.y + a.height / 2 - b.y - b.height / 2];
  });
  check(say('its icon is in the middle'), middle.every((d) => Math.abs(d) < 1), middle.join());
  check(say('and all it shows, with its name in the tooltip and for a screen reader'),
    (await strip.locator('.tab.pinned').locator('.title, .close, .workspace').count()) === 0 && (await pin(1).getAttribute('title')) === 'Our mail' && (await strip.getByRole('button', { name: 'Our mail', exact: true }).count()) === 1);

  // With its tab open: its page's name, and the tab's marks on the icon.
  await pin(0).click();
  const own = async () => (await all()).find((t) => t.url === planted[0].url);
  await until(async () => (await own())?.title === 'Mock news.example.com');
  const { id } = await own();
  const tab = (name) => strip.getByRole('tab', { name, exact: true });
  check(say('open and active, it is as wide, and marked as the active tab'), await until(async () => (await pin(0).getAttribute('aria-selected')) === 'true' && (await widths('.tab.pinned')).every((x) => x === 36)), (await widths('.tab.pinned')).join());
  check(say('and has no ×'), (await pin(0).locator('button').count()) === 0);
  await shoot('active');
  await fire('sound', 'on', { tab: id });
  check(say('its sound is on its icon, and said'), await until(async () => (await pin(0).locator('.icon .sound-badge').isVisible()) && (await tab('Mock news.example.com, Playing sound').count()) === 1), await pin(0).getAttribute('aria-label'));
  const grounds = await pin(0).evaluate((e) => [getComputedStyle(e).backgroundColor, getComputedStyle(e.querySelector('.sound-badge')).backgroundImage]);
  check(say('and its badge is on the active tab\'s colour'), grounds[1].includes(grounds[0]), JSON.stringify(grounds));
  await fire('alert', 'Saved.', { tab: id });
  await send({ t: 'activateTab', id: ordinary[0] });
  check(say('and so is a dialog waiting on it, at the other corner'), await until(async () => (await tab('Mock news.example.com, Playing sound, Waiting for an answer').count()) === 1 && (await pin(0).locator('.waiting').isVisible())), await pin(0).getAttribute('aria-label'));
  const [dot, badge] = [await pin(0).locator('.waiting').boundingBox(), await pin(0).locator('.sound-badge').boundingBox()];
  check(say('neither covers the other'), dot.y + dot.height <= badge.y, JSON.stringify([dot, badge]));
  await shoot('marks');

  // Its menu closes its tab, and unpins a pin with none, which the × did.
  const item = (name) => ui.locator('.ui-context-menu').first().getByRole('menuitem', { name, exact: true });
  await pin(0).click({ button: 'right' });
  check(say('its menu has Unpin Tab, Close Tab and Mute Tab'), await until(async () => (await item('Unpin Tab').count()) === 1 && (await item('Close Tab').count()) === 1 && (await item('Mute Tab').count()) === 1));
  await item('Close Tab').click();
  check(say('Close Tab closes the tab and keeps the pin'), await until(async () => !(await own()) && (await strip.locator('.tab.pinned').count()) === pins));
  await pin(1).click({ button: 'right' });
  check(say('with no tab, its menu has Open and Unpin, and nothing of the sidebar\'s'), await until(async () => (await ui.locator('.ui-context-menu [role=menuitem]').allInnerTexts()).map((t) => t.trim()).join() === 'Open,Unpin'), (await ui.locator('.ui-context-menu [role=menuitem]').allInnerTexts()).join());
  await item('Unpin').click();
  check(say('Unpin removes it'), await until(async () => (await strip.locator('.tab.pinned').count()) === pins - 1 && (await strip.locator('[title="Our mail"]').count()) === 0));

  check(say('no errors in the pages'), w.errors.length === 0, w.errors.join(' | '));
  await page.close();
  await lib.stop();
}

(async () => {
  const browser = await chromium.launch();
  await drive(browser, 9, 2);
  await drive(browser, 2, 6);
  await browser.close();
  await lib.done();
})();
