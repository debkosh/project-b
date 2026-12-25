// A finger's press on ⋮ and on the tab count while the address is edited, as on every new tab, in
// the Mobile shell on the mock engine: they act as the finger goes down, and the lift, which lands
// on what has come under it, does nothing more. With animations and with them removed, when the
// sheet is there at once and More, its last row, lies where ⋮ was. The finger is a real one, down,
// a wait and up, as a click or tap given to the button never lands elsewhere.
// Run: node shell/e2e/press-opens-mobile.cjs   (from the repo root, after `npm run build` in shell/)

const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, until } = lib;

(async () => {
  await lib.start(['-use=mwshell']);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser, { viewport: { width: 412, height: 860 }, hasTouch: true });
  const { ui, page } = w;
  const cdp = await page.context().newCDPSession(page);
  const finger = async (button, ms = 90) => {
    const b = await button.boundingBox();
    const at = { x: Math.round(b.x + b.width / 2), y: Math.round(b.y + b.height / 2) };
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [at] });
    await page.waitForTimeout(ms);
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  };
  const field = ui.getByRole('textbox', { name: 'Address' });
  const plus = ui.getByRole('button', { name: 'New tab', exact: true });
  const menu = ui.getByRole('dialog', { name: 'Menu' });
  const more = menu.getByRole('menuitem', { name: 'More', exact: true });
  const back = menu.getByRole('menuitem', { name: 'Back to the menu' });
  const switcher = ui.getByRole('dialog', { name: 'Tabs' });
  const editing = () => plus.isVisible().then((v) => !v);
  const edit = async () => {
    await field.tap();
    return until(editing);
  };

  for (const reducedMotion of ['no-preference', 'reduce']) {
    const how = reducedMotion === 'reduce' ? 'animations removed' : 'with animations';
    await page.emulateMedia({ reducedMotion });
    for (const ms of [0, 90, 250]) {
      check(`${how}: the address is edited`, await edit());
      await finger(ui.getByRole('button', { name: 'Menu', exact: true }), ms);
      await page.waitForTimeout(600);
      const opened = (await more.isVisible()) && (await back.count()) === 0;
      check(`${how}: ⋮ pressed for ${ms} ms opens the menu, on its first page`, opened);
      if (ms === 90 && opened) {
        await finger(more);
        check(`${how}: and the next press is its own: More opens`, await until(() => back.isVisible()));
      }
      await page.keyboard.press('Escape');
      check(`${how}: Escape closes it`, await until(async () => (await menu.count()) === 0));
    }
    check(`${how}: the address is edited again`, await edit());
    await finger(ui.getByRole('button', { name: 'Tabs', exact: true }));
    await page.waitForTimeout(600);
    check(`${how}: the count pressed opens Tabs, and they stay`, await switcher.isVisible());
    await page.keyboard.press('Escape');
    check(`${how}: Escape closes them`, await until(async () => (await switcher.count()) === 0));
  }
  check('no errors in the window', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
