// Extensions on a phone, in the Mobile shell on the mock engine (docs/extensions.md, On a
// phone): off until turned on in Settings, from the next start; then the menu sheet's list,
// where each has its settings at its row's end, and Settings without a computer's own rows.
// The popup's sheet is Android's: tools/drive_android.py's.
// It leaves screenshots in build/e2e/extensions-mobile-<name>-<light|dark>.png.
// Run: node shell/e2e/extensions-mobile.cjs   (from the repo root, after `npm run build` in shell/)

const { execFileSync } = require('child_process');
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, regions, settle, until } = lib;

const id = 'oepjjojhhaclfhmopocgmdfbeiffpheh';
const name = 'Project B test extension';
const store = path.join(lib.profile, 'store');
const fire = (kind, value = '') => fetch(`${lib.base}/mock/extensions/fire`, { method: 'POST', body: new URLSearchParams({ kind, extension: id, value }) });

(async () => {
  fs.rmSync(store, { recursive: true, force: true });
  fs.rmSync(path.join(lib.profile, 'flags.json'), { force: true });
  execFileSync('python3', [path.join(lib.root, 'tools/pack-test-extension.py'), '1.0', '--store', store]);
  const browser = await chromium.launch();
  let w, menu;
  const open = async (keepTabs) => {
    await lib.start(['-use=mwshell', '-platform=android', `-store=${store}`], { keepTabs });
    w = await lib.openWindow(browser, { viewport: { width: 412, height: 860 }, hasTouch: true });
    await until(async () => (await regions()).shell === 'mwshell' && (await w.shell()).url().includes('/mwshell/'));
    menu = w.ui.getByRole('dialog', { name: 'Menu' });
  };
  const shot = async (what) => {
    for (const scheme of ['dark', 'light']) {
      await w.page.emulateMedia({ colorScheme: scheme });
      await settle(w.page);
      await w.page.waitForTimeout(250);
      await w.page.screenshot({ path: path.join(lib.out, `extensions-mobile-${what}-${scheme}.png`) });
    }
  };
  const openMenu = async () => {
    await w.ui.getByRole('button', { name: 'Menu', exact: true }).tap();
    await menu.waitFor();
  };
  const row = () => menu.getByRole('menuitem', { name: 'Extensions', exact: true });
  const toSettings = async () => {
    await lib.fire('menu', 'app.settings');
    await until(async () => (await regions()).settings);
    await w.settings.getByRole('button', { name: /^Extensions/ }).first().tap();
  };

  await open(false);
  await openMenu();
  check('off, the menu has no Extensions row', (await row().count()) === 0);
  await w.ui.locator('body').press('Escape');
  await toSettings();
  const use = w.settings.getByRole('switch', { name: 'Use extensions' });
  const relaunch = w.settings.getByRole('button', { name: 'Relaunch' });
  check('Settings has the switch, off, and no Relaunch', (await until(() => use.isVisible())) && !(await use.isChecked()) && (await relaunch.count()) === 0);
  check('and nothing else of extensions', (await w.settings.locator('#pbx-installed, #pbx-store').count()) === 0);
  await shot('off');
  await use.tap();
  check('turned on, it offers Relaunch', await until(() => relaunch.isVisible()));
  await shot('relaunch');
  await w.page.close();
  await lib.stop();

  await open(true);
  await openMenu();
  await row().tap();
  const list = w.ui.getByRole('dialog', { name: 'Extensions' });
  const get = list.getByRole('button', { name: 'Get extensions' });
  check('after a start the menu has the row, whose sheet offers the store with none installed', await until(() => get.isVisible()));
  await shot('none');
  await get.tap();
  check('Get extensions opens the store and closes the sheet', (await until(async () => (await regions()).tabs.some((t) => t.url === 'https://chromewebstore.google.com/'))) && (await until(async () => (await list.count()) === 0)));

  await fire('install');
  await w.ui.getByRole('button', { name: 'Add extension' }).tap();
  await openMenu();
  await row().tap();
  const gear = list.getByRole('button', { name: `Settings for ${name}` });
  check('an installed one has a row with its settings, and no pin', (await until(() => gear.isVisible())) && (await list.getByRole('button', { name: /^(Pin|Unpin) / }).count()) === 0);
  const heights = await list.getByRole('button').evaluateAll((els) => els.map((e) => [e.getAttribute('aria-label') || e.textContent.trim(), Math.round(e.getBoundingClientRect().height)]));
  check("every row is a thumb's height", heights.length >= 4 && heights.every(([, h]) => h >= 48), JSON.stringify(heights));
  await shot('list');
  await gear.tap();
  check("its settings are open at its row in Settings", await until(() => w.settings.getByLabel(`Details of ${name}`).isVisible()));
  check('which has nothing for a toolbar or a file', (await w.settings.getByText(/Toolbar button|Load unpacked|Install package/).count()) === 0);
  await shot('details');
  check('no errors', w.errors.length === 0, w.errors.join('\n'));
  await browser.close();
  await lib.done();
})();
