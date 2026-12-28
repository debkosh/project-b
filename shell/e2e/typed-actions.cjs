// Actions typed by name in the address field, on the mock, in every web shell: "move work" lists
// Move Tab to Work first, with the workspace's dot and what it does, and the search second; Enter
// takes the tab there. An action of one word stays second: Enter searches. A history page's row
// goes on as before.
// Run: node shell/e2e/typed-actions.cjs [shell ...]; SHOTS=dir keeps pictures.

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');

const { check, fire, regions, until } = lib;
const shells = process.argv.slice(2).length ? process.argv.slice(2) : ['pbshell', 'fxshell', 'tmshell', 'arshell', 'mnshell', 'mwshell'];
const post = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });
const WORK = '0a1b2c3d';

async function inShell(browser, id) {
  const phone = id === 'mwshell';
  fs.writeFileSync(path.join(lib.profile, 'workspaces.json'), JSON.stringify({ workspaces: [{ id: WORK, name: 'Work', color: '#d03434' }] }));
  await lib.start([`-use=${id}`]);
  const { page, ui, errors } = await lib.openWindow(browser, phone ? { viewport: { width: 412, height: 915 }, hasTouch: true } : {});
  await until(async () => (await regions()).shell === id);
  const is = (what, ok, detail) => check(`${id}: ${what}`, ok, detail);
  const url = 'https://rota.example/week';
  await post({ t: 'navigate', text: url });
  const tabAt = async (u) => (await regions()).tabs.find((t) => t.url === u);
  await until(async () => (await tabAt(url)) && !(await tabAt(url)).loading);

  const rows = ui.locator(phone ? '.suggestions li' : '[role=option]');
  // Enter's row first: the phone's list grows up from its bar, so there it is the last drawn.
  const top = phone ? rows.last() : rows.first();
  const texts = async () => {
    const all = (await rows.allInnerTexts()).map((t) => t.replace(/\s+/g, ' ').trim());
    return phone ? all.reverse() : all;
  };
  const type = async (text) => {
    if (phone) await ui.getByRole('textbox', { name: /address/i }).first().tap();
    else await fire('menu', 'address.focus');
    await until(() => ui.locator('body').evaluate(() => document.hasFocus() && document.activeElement.tagName === 'INPUT'));
    await page.keyboard.press('ControlOrMeta+a');
    await page.keyboard.type(text);
  };

  await type('downloads');
  const second = id === 'fxshell' || id === 'tmshell' || id === 'mnshell' ? 0 : 1;
  if (id !== 'arshell') is('an action of one word comes after the search', await until(async () => /^Downloads ?Action/.test((await texts())[second] || '')), JSON.stringify(await texts()));
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/typed-${id}-one.png` });
  if (id !== 'arshell') {
    await page.keyboard.press('Enter');
    is('and Enter searches', await until(async () => (await regions()).tabs.some((t) => /[?&]q=downloads/.test(t.url))), JSON.stringify((await regions()).tabs.map((t) => t.url)));
    await post({ t: 'navigate', text: url });
    await until(async () => (await tabAt(url)) && !(await tabAt(url)).loading);
  }

  await type('move work');
  const right = async () => {
    const t = await texts();
    return (id === 'arshell' ? /^Move Tab to ?Work ?Opens the page again there$/ : /^Move Tab to ?Work ?Opens the page again there ?Action/).test(t[0] || '') && /move work/i.test(t[1] || '') && !/Action/.test(t[1]);
  };
  is('"move work" puts Move Tab to Work first and the search second', await until(right), JSON.stringify(await texts()));
  is('with the workspace\'s dot', await top.locator('.ui-action-name i').evaluate((el) => el.offsetWidth === 8 && getComputedStyle(el).backgroundColor !== 'rgba(0, 0, 0, 0)'));
  is('all of it inside the row', await top.evaluate((el) => {
    const r = el.getBoundingClientRect();
    return [...el.querySelectorAll('.ui-action *')].every((n) => { const b = n.getBoundingClientRect(); return b.left >= r.left && b.right <= r.right + 0.5 && b.top >= r.top - 0.5 && b.bottom <= r.bottom + 0.5; });
  }));
  // The row says Enter takes it: tinted, unlike the search's, and the field names it to a screen
  // reader, and Down goes on from it to the search.
  const tint = (row) => row.evaluate((el) => getComputedStyle(el).backgroundColor);
  is('its row is tinted, the search\'s not', (await tint(top)) !== (await tint(phone ? rows.first() : rows.last())), await tint(top));
  if (phone) is('and is said', (await ui.locator('.said').first().textContent()) === 'Enter: Move Tab to Work', await ui.locator('.said').first().textContent());
  else {
    const named = () => ui.locator('body').evaluate(() => document.getElementById(document.activeElement.getAttribute('aria-activedescendant'))?.textContent || '');
    is('and is the one the field names', /^\s*Move Tab to/.test(await named()), await named());
    if (id === 'arshell') is('with no tag under its heading', (await rows.first().locator('.ui-action-tag').count()) === 0);
    else {
      await page.keyboard.press('ArrowDown');
      is('Down goes to the search', await until(async () => /^\s*move work/.test(await named())), await named());
      await page.keyboard.press('ArrowUp');
      is('and Up back to it', await until(async () => /^\s*Move Tab to/.test(await named())), await named());
    }
  }
  if (phone) {
    const x = (row, what) => row.locator(what).first().evaluate((el) => el.getBoundingClientRect().x);
    is('its words line up with the search\'s', Math.abs((await x(top, '.ui-action-name')) - (await x(rows.first(), '.title'))) < 0.6);
  }
  if (phone) is('and no button to edit it', (await top.locator('.fill').count()) === 0);
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/typed-${id}.png` });
  if (process.env.SHOTS) {
    await page.emulateMedia({ colorScheme: 'dark' });
    await page.waitForTimeout(300);
    await page.screenshot({ path: `${process.env.SHOTS}/typed-${id}-dark.png` });
  }
  // Curve's Open in Split key runs an action as Enter does: no split, no search.
  const before = (await regions()).tabs.length;
  await page.keyboard.press(id === 'arshell' ? 'ControlOrMeta+Enter' : 'Enter');
  is(id === 'arshell' ? 'the split key takes the tab to Work' : 'Enter takes the tab to Work', await until(async () => (await tabAt(url))?.workspace === WORK), JSON.stringify((await regions()).tabs));
  is('and opens no other tab', (await regions()).tabs.length === before, JSON.stringify((await regions()).tabs.map((t) => t.url)));
  is('no error in the console', errors.length === 0, JSON.stringify(errors));
  await page.context().close();
  await lib.stop();
}

(async () => {
  const browser = await chromium.launch();
  for (const id of shells) await inShell(browser, id);
  await browser.close();
  fs.rmSync(path.join(lib.profile, 'workspaces.json'), { force: true });
  lib.done();
})().catch((e) => {
  console.log('FAIL', e.message);
  process.exit(1);
});
