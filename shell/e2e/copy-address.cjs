// Copy Address, on the mock, in every desktop shell: the page in front's address is on the
// clipboard, and a few words over the window's foot say so, then go. On one of our own pages it
// does nothing.
// Run: node shell/e2e/copy-address.cjs [shell ...]; SHOTS=dir keeps pictures.

const { chromium } = require('playwright');
const lib = require('./lib.cjs');

const { check, fire, regions, until } = lib;
const shells = process.argv.slice(2).length ? process.argv.slice(2) : ['pbshell', 'fxshell', 'tmshell', 'arshell', 'mnshell'];
const post = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });

async function inShell(browser, id) {
  await lib.start([`-use=${id}`]);
  const { page, ui, errors } = await lib.openWindow(browser);
  await until(async () => (await regions()).shell === id);
  const url = 'https://rota.example/week?of=52#mon';
  await post({ t: 'navigate', text: url });
  await until(async () => (await regions()).tabs.some((t) => t.url === url && !t.loading));
  const said = ui.locator('.ui-toast');
  const words = async () => ((await said.count()) ? said.innerText() : '');

  await fire('menu', 'tab.copyAddress');
  check(`${id}: Copy Address puts the whole address on the clipboard`, await until(async () => (await regions()).clipboard === url), (await regions()).clipboard);
  check(`${id}: and says so`, await until(async () => (await words()) === 'Address copied'), await words());
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/copy-${id}.png` });
  check(`${id}: then the words go`, await until(async () => (await words()) === '', 4000), await words());

  // Half an address typed stays, with the keyboard.
  await fire('menu', 'address.focus');
  const typed = () => ui.locator('body').evaluate(() => (document.hasFocus() && document.activeElement.value) || '');
  await until(() => ui.locator('body').evaluate(() => document.hasFocus() && document.activeElement.tagName === 'INPUT'));
  await page.keyboard.press('ControlOrMeta+a');
  await page.keyboard.type('qzx half');
  await fire('menu', 'tab.copyAddress');
  await until(async () => (await words()) === 'Address copied');
  check(`${id}: what was half typed stays, and the keyboard with it`, (await typed()).startsWith('qzx half') && (await regions()).clipboard === url, await typed());
  await page.keyboard.press('Escape');
  await page.keyboard.press('Escape');

  await post({ t: 'run', text: 'app.settings' });
  await until(async () => (await regions()).tabs.length === 2);
  await until(async () => (await words()) === ''); // The last copy's words are gone first.
  await fire('menu', 'tab.copyAddress');
  await page.waitForTimeout(400);
  check(`${id}: on Settings it does nothing`, (await regions()).clipboard === url && (await words()) === '', (await regions()).clipboard);
  check(`${id}: no error in the console`, errors.length === 0, JSON.stringify(errors));
  await page.context().close();
  await lib.stop();
}

(async () => {
  const browser = await chromium.launch();
  for (const id of shells) await inShell(browser, id);
  await browser.close();
  lib.done();
})().catch((e) => {
  console.log('FAIL', e.message);
  process.exit(1);
});
