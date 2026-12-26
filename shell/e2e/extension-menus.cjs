// Extensions' items in a page's right-click menu, in each desktop shell on the mock engine: after
// the browser's own, an extension's only item as its row, or its name with its items under it,
// where a line, a checkbox, radio items and one that can't be chosen show as they are; and a
// choice, by the pointer or the keys, reaches the extension.
//
// Run: node shell/e2e/extension-menus.cjs   (from the repo root, after `npm run build` in shell/)
// SHELLS="arshell mnshell" runs those alone. Pictures go to $SHOTS or build/e2e.

const { chromium } = require('playwright');
const { execFileSync } = require('child_process');
const fs = require('fs');
const path = require('path');
const lib = require('./lib.cjs');
const { check, until, regions, settle } = lib;
const shot = (name) => path.join(process.env.SHOTS || lib.out, `${name}.png`);

const id = 'oepjjojhhaclfhmopocgmdfbeiffpheh';
const name = 'Project B test extension';
const store = path.join(lib.profile, 'store');
const fire = (kind, value = '') => fetch(`${lib.base}/mock/extensions/fire`, { method: 'POST', body: new URLSearchParams({ kind, extension: id, value }) });
const create = (item) => fetch(`${lib.base}/mock/extensions/call?extension=${id}&name=contextMenus.create&tab=0`, { method: 'POST', body: JSON.stringify([item]) });
const clicks = async () => (await (await fetch(`${lib.base}/mock/extensions`)).json()).events.filter((e) => e.name === 'contextMenus.onClicked').map((e) => e.args[0]);

(async () => {
  const browser = await chromium.launch();
  for (const shell of (process.env.SHELLS || 'pbshell fxshell tmshell arshell mnshell').split(' ')) {
    const is = (what, ok, detail) => check(`${shell}: ${what}`, ok, detail);
    fs.rmSync(store, { recursive: true, force: true });
    execFileSync('python3', [path.join(lib.root, 'tools/pack-test-extension.py'), '1.0', '--store', store]);
    await lib.start([`-use=${shell}`, `-store=${store}`]);
    const w = await lib.openWindow(browser);
    await until(async () => (await regions()).shell === shell);
    await fire('install');
    const adding = w.ui.getByRole('dialog', { name: `Add ${name}` });
    await adding.getByRole('button', { name: 'Add extension' }).click();
    await until(async () => (await adding.count()) === 0);
    await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'navigate', text: 'https://menu.example/' }) });
    await until(async () => {
      const r = await regions();
      const t = r.tabs.find((t) => t.id === r.active);
      // The window shows the page a moment after the tab has it: a press before then is on no page.
      return t?.url === 'https://menu.example/' && !t.loading && r.visible.length === 1;
    });

    const rows = w.ui.locator('[role=menu] [role^=menuitem]');
    const texts = async () => (await rows.allTextContents()).map((t) => t.replace(/[‹›✓]/g, '').trim());
    // Without Inspect, which a Mac has under everything.
    const others = async () => (await texts()).filter((t) => t !== 'Inspect');
    const row = (title) => rows.filter({ hasText: title }).first();
    const press = async (spec) => {
      await lib.fire('contextMenu', JSON.stringify({ x: 60, y: 60, ...spec }));
      await until(async () => (await rows.count()) > 0);
    };
    const closed = () => until(async () => (await rows.count()) === 0);
    const pictures = async (what) => {
      for (const scheme of ['light', 'dark']) {
        await w.page.emulateMedia({ colorScheme: scheme });
        await settle(w.page);
        await w.page.screenshot({ path: shot(`extension-menus-${shell}-${what}-${scheme}`) });
      }
      await w.page.emulateMedia({ colorScheme: 'light' });
    };

    await create({ id: 'link', title: 'Save link for later', contexts: ['link'] });
    await press({ link: 'https://b.example/' });
    is("an extension's only item is its row, last", (await others()).at(-1) === 'Save link for later', (await texts()).join());
    is('which says whose it is, to the eye, a resting pointer and a screen reader', (await row('Save link for later').getAttribute('aria-label')) === `Save link for later, ${name}` &&
      (await row('Save link for later').getAttribute('title')) === name && (await row('Save link for later').locator('img').isVisible()));
    await pictures('one');
    await row('Save link for later').click();
    is('its choice reaches the extension', (await closed()) && (await until(async () => (await clicks()).length === 1)) && (await clicks())[0].linkUrl === 'https://b.example/');

    for (const item of [
      { id: 'fill', title: 'Fill in a login' },
      { id: 'personal', title: 'Personal', parentId: 'fill' },
      { id: 'work', title: 'Work', parentId: 'fill', enabled: false },
      { id: 'line', type: 'separator' },
      { id: 'icons', type: 'checkbox', title: 'Show icons in fields', checked: true },
      { id: 'short', type: 'radio', title: 'Short passwords' },
      { id: 'long', type: 'radio', title: 'Long passwords' },
    ]) await create(item);
    await press({});
    const own = await others();
    is('several are under its name, last, after the browser\'s own', own.at(-1).startsWith(name) && own.some((t) => t.startsWith('Reload')), own.join());
    await row(name).click();
    is('its items show', await until(async () => (await texts()).some((t) => /Fill in a login\s+Personal/.test(t))), (await texts()).join());
    is('the checkbox and the first radio item are on', (await row('Show icons').getAttribute('aria-checked')) === 'true' && (await row('Short').getAttribute('aria-checked')) === 'true' && (await row('Long').getAttribute('aria-checked')) === 'false');
    is('one that is off can\'t be chosen', await row('Work').evaluate((el) => el.disabled || el.getAttribute('aria-disabled') === 'true'));
    // The pointer rests where the extension's row was: the only lit row is the one under it, if any,
    // beside the row whose submenu is open.
    const lit = () => rows.evaluateAll((all) => all.filter((e) => e.getAttribute('aria-expanded') !== 'true' && getComputedStyle(e).backgroundColor !== 'rgba(0, 0, 0, 0)').map((e) => e.textContent.trim()));
    is('no more than one row is lit', await until(async () => (await lit()).length <= 1), (await lit()).join());
    await pictures('under');
    await row('Long').click();
    is('a choice under it reaches the extension', (await closed()) && (await until(async () => (await clicks()).length === 2)) && (await clicks())[1].menuItemId === 'long');

    await press({});
    await row(name).focus();
    await w.page.keyboard.press('Enter');
    await until(async () => (await texts()).some((t) => t.includes('Personal')));
    is('the keys open it, and the choice is kept', (await row('Long').getAttribute('aria-checked')) === 'true');
    await w.page.keyboard.press('Escape');
    await until(async () => !(await texts()).some((t) => t.includes('Personal')));
    if (await rows.count()) await w.page.keyboard.press('Escape');
    is('Escape leaves it with nothing chosen', (await closed()) && (await clicks()).length === 2);

    // Longer than the window, and wider than a menu gets: it scrolls, and our own rows are first.
    for (let i = 0; i < 40; i++) await create({ id: `many${i}`, title: `Number ${i} ${'has a very long name '.repeat(8)}`, contexts: ['link'] });
    await press({ link: 'https://b.example/' });
    if (!(await texts()).some((t) => t.startsWith('Number'))) await row(name).click();
    await until(async () => (await texts()).some((t) => t.startsWith('Number')));
    const box = await row('Number 39').evaluate((e) => {
      const menu = e.closest('[role=menu]');
      const r = menu.getBoundingClientRect();
      return { width: r.width, top: r.top, bottom: r.bottom, window: innerHeight, scrolls: menu.scrollHeight > menu.clientHeight, row: e.getBoundingClientRect().height };
    });
    is('a long menu stays in the window and scrolls, its names cut on one line', box.width <= 320 && box.top >= 0 && box.bottom <= box.window && box.scrolls && box.row <= 32, JSON.stringify(box));
    await row('Number 39').click();
    is('and its last item can be chosen', (await closed()) && (await until(async () => (await clicks()).length === 3)) && (await clicks())[2].menuItemId === 'many39');

    is('no errors', w.errors.length === 0, w.errors.join(' | '));
    await w.page.close();
    await lib.stop();
  }
  await browser.close();
  await lib.done();
})();
