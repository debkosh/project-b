// Scan QR code on a phone, in the Mobile shell on the mock engine (docs/passkeys.md, A
// computer's QR code, scanned on Android): the menu sheet's row opens the scanner, which the
// mock plays; a web address opens in a new tab; and a computer's passkey code brings one
// bottom sheet, which belongs to no tab and goes from Connecting to the end, with every way it
// can end. Then Settings' Passkeys: the way in, and the mark on a passkey made before this.
// The scanner's own screen is Android's: tools/drive_android.py drives it.
// It leaves screenshots in build/e2e/scan-mobile-<name>-<light|dark>.png.
// Run: node shell/e2e/scan-mobile.cjs   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { regions, settle, until } = lib;
const check = (name, ok, detail) => lib.check(name, ok, detail);

// Codes as a computer's browser shows them, for a sign-in and for a new passkey: made by
// core/app/scan_test.go's computerCode.
const CODES = {
  get: 'FIDO:/000000005594154620000000000000000000000000000000000000000000000000000000000000000000000000001342242816000000000000000000056294995342131200000285231153922107096654083076',
  create: 'FIDO:/000000005594154620000000000000000000000000000000000000000000000000000000000000000000000000001342242816000000000000000000056294995342131200000285231153922109321447142404',
};

(async () => {
  await lib.start(['-use=mwshell', '-platform=android']);
  await lib.fire('scanner', 'https://b.test/menu');
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser, { viewport: { width: 412, height: 860 }, hasTouch: true });
  // As on Android the window's size picks the shell, so the window's first moment has the
  // computer's, whose Menu button has the same name.
  await until(async () => (await regions()).shell === 'mwshell' && (await w.shell()).url().includes('/mwshell/'));
  const shot = async (name) => {
    for (const scheme of ['dark', 'light']) {
      await w.page.emulateMedia({ colorScheme: scheme });
      await settle(w.page);
      await w.page.waitForTimeout(250);
      await w.page.screenshot({ path: path.join(lib.out, `scan-mobile-${name}-${scheme}.png`) });
    }
  };
  const send = (msg) => fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify(msg) });
  const go = async (url) => {
    await send({ t: 'navigate', text: url });
    await until(async () => (await regions()).tabs.some((t) => t.url === url));
  };
  await go('https://a.test/');

  // The way in, and an address.
  const menu = w.ui.getByRole('dialog', { name: 'Menu' });
  const row = menu.getByRole('menuitem', { name: 'Scan QR code' });
  const scanFromMenu = async () => {
    await w.ui.getByRole('button', { name: 'Menu', exact: true }).tap();
    await until(() => row.isVisible());
    await row.tap(); // does: scan.code
  };
  await w.ui.getByRole('button', { name: 'Menu', exact: true }).tap();
  const order = async () => (await menu.locator('.rows .name').allInnerTexts()).map((t) => t.trim());
  check('the menu has Scan QR code, after Desktop site', await until(async () => { const o = await order(); return o.indexOf('Scan QR code') === o.indexOf('Desktop site') + 1 && o.includes('Desktop site'); }), JSON.stringify(await order()));
  check('with its own icon, a thumb\'s height', (await row.locator('svg').count()) === 1 && (await row.boundingBox()).height >= 48);
  await shot('menu');
  await row.tap();
  check('it opens the scanner, whose panel says what the code holds', await until(async () => (await regions()).scanPanel?.title === 'b.test') && (await regions()).scanPanel.button === 'Open', JSON.stringify((await regions()).scanPanel));
  check('and nothing opens before the press', (await menu.count()) === 0 && !(await regions()).tabs.some((t) => t.url.includes('b.test')));
  await lib.fire('scanPress', 'main');
  check('a press on Open opens the address in a new tab', await until(async () => (await regions()).tabs.filter((t) => t.url === 'https://b.test/menu' || t.url === 'https://a.test/').length === 2));

  // A computer asks for a passkey this phone has: made here first, by a page. The mock
  // numbers a page's requests from 1.
  await lib.fire('passkey', 'create only user=asha');
  const card = w.ui.getByRole('alertdialog', { name: 'Create a passkey' });
  await until(() => card.isVisible());
  await card.getByRole('button', { name: 'Save' }).tap();
  await until(async () => (await card.count()) === 0);

  const sheet = (name) => w.ui.getByRole('dialog', { name });
  // A step takes a press once its first half second is over.
  const calm = (s) => until(async () => (await s.count()) === 0 || !(await s.evaluate((el) => el.hasAttribute('data-waiting'))));
  const words = async (s) => (await s.innerText().catch(() => '')).replace(/\s+/g, ' ').trim();
  const answered = async (action) => ((await regions()).passkeyAnswers || []).filter((a) => a.action === action);
  const scan = async (code) => {
    await lib.fire('scanner', code);
    await scanFromMenu();
    await until(async () => (await regions()).scanPanel?.icon === 'passkey');
    await lib.fire('scanPress', 'main');
  };
  await scan(CODES.get);
  const connecting = sheet('Connecting to your computer');
  check('a computer\'s code: a sheet that says it connects, with a bar and Cancel', await until(() => connecting.isVisible()) && (await connecting.getByRole('progressbar').count()) === 1 && (await words(connecting)) === 'Connecting to your computer Keep your phone near it. Cancel', await words(connecting));
  // Once its rise has ended.
  let box;
  check('along the foot of the window, as wide as it', await until(async () => {
    box = await connecting.boundingBox();
    return box.x === 0 && box.width === 412 && Math.abs(box.y + box.height - 860) < 1;
  }), JSON.stringify(box));
  await shot('connecting');
  await w.page.touchscreen.tap(200, 100);
  await w.page.waitForTimeout(300);
  check('a tap beside it does nothing', await connecting.isVisible());
  await send({ t: 'newTab' });
  await w.page.waitForTimeout(300);
  check('another tab shows under it, and it stays', await connecting.isVisible());
  await lib.fire('computer', 'get site=example.com');
  const own = sheet('Sign in to example.com on your computer');
  check('the computer asks: the site in the title, and the account in a row of its own', await until(() => own.isVisible()) && (await words(own)) === 'Sign in to example.com on your computer E Asha Rao asha@example.com Cancel', await words(own));
  const account = own.getByRole('button', { name: /^Asha Rao/ });
  check('the row is 56px high, inside the window', (await account.boundingBox()).height >= 56 && (await account.boundingBox()).x >= 16);
  await shot('sign-in');
  await calm(own);
  await account.tap(); // does: answerPasskey
  const used = sheet('Passkey used');
  check('a press on it signs, and the sheet says so, with Done', await until(() => used.isVisible()) && (await words(used)) === 'Passkey used Finish on your computer. Done' && (await answered('signed')).length === 1, await words(used));
  await shot('used');
  await calm(used);
  await used.getByRole('button', { name: 'Done' }).tap();
  check('it stays until Done', await until(async () => (await used.count()) === 0));

  // A new passkey for a computer's site.
  await scan(CODES.create);
  await until(() => connecting.isVisible());
  await lib.fire('computer', 'create site=shop.example user=work');
  const save = sheet('Create a passkey');
  await save.waitFor();
  const at = await save.getByRole('button', { name: 'Save' }).boundingBox();
  await w.page.touchscreen.tap(at.x + at.width / 2, at.y + at.height / 2);
  await w.page.waitForTimeout(100);
  check('a press on a step in its first half second does nothing', (await save.isVisible()) && (await save.evaluate((el) => el.hasAttribute('data-waiting'))));
  check('a computer that makes a passkey: Save or Cancel, with the site in bold', await until(() => save.isVisible()) && (await words(save)) === 'Create a passkey Save a passkey for shop.example in Project B? Cancel Save' && (await save.locator('p b').innerText()) === 'shop.example', await words(save));
  await shot('save');
  await calm(save);
  await save.getByRole('button', { name: 'Save' }).tap();
  const saved = sheet('Passkey saved');
  check('Save keeps it, and the sheet says so', await until(() => saved.isVisible()) && (await words(saved)) === 'Passkey saved Finish on your computer. Done', await words(saved));
  await calm(saved);
  await saved.getByRole('button', { name: 'Done' }).tap();
  await until(async () => (await saved.count()) === 0);

  // A long site name and several accounts: the words wrap, and the list and Cancel fit.
  const long = 'accounts.northern-mountain-railway-museum.example';
  for (const user of ['asha', 'work', 'shop', 'family']) {
    await scan(CODES.create);
    await until(() => connecting.isVisible());
    await lib.fire('computer', `create site=${long} user=${user}`);
    await until(() => save.isVisible());
    if (user === 'asha') await shot('save-long');
    await calm(save);
    await save.getByRole('button', { name: 'Save' }).tap();
    await until(() => saved.isVisible());
    await calm(saved);
    await saved.getByRole('button', { name: 'Done' }).tap();
    await until(async () => (await saved.count()) === 0);
  }
  await scan(CODES.get);
  await until(() => connecting.isVisible());
  await lib.fire('computer', `get site=${long}`);
  const many = sheet(`Sign in to ${long} on your computer`);
  await until(() => many.isVisible());
  await settle(w.page);
  await w.page.waitForTimeout(300);
  const fits = await many.evaluate((e) => [e, ...e.querySelectorAll('*:not(span[aria-live])')].every((x) => { const r = x.getBoundingClientRect(); return r.left >= 0 && r.right <= innerWidth + 0.5; }));
  const last = await many.getByRole('button', { name: 'Cancel' }).boundingBox();
  check('a long site and four accounts fit, with Cancel on the screen', fits && (await many.locator('button').count()) === 5 && last.y + last.height <= 860, JSON.stringify({ fits, last, buttons: await many.locator('button').count() }));
  await shot('sign-in-many');
  await calm(many);
  await many.getByRole('button', { name: 'Cancel' }).tap();
  await until(async () => (await many.count()) === 0);

  // The ways it ends badly.
  const ends = [
    ['away', 'Couldn\'t reach your computer', 'Turn on Bluetooth on your computer and keep your phone near it. Then scan a new code. Close Scan again'],
    ['offline', 'Couldn\'t connect', 'Check that your phone is online, then scan a new code. Close Scan again'],
    ['get site=other.example', 'No passkey for this site', 'Project B has no passkey saved for other.example. On your computer, sign in another way. Close'],
  ];
  for (const [does, title, rest] of ends) {
    await scan(CODES.get);
    await until(() => connecting.isVisible());
    await lib.fire('computer', does);
    const s = sheet(title);
    check(`${does.split(' ')[0]}: ${title}`, await until(() => s.isVisible()) && (await words(s)) === `${title} ${rest}`, await words(s));
    await shot(does.split(' ')[0]);
    await calm(s);
    await s.getByRole('button', { name: 'Close' }).tap();
    check('and Close takes it away', await until(async () => (await s.count()) === 0));
  }
  await scan(CODES.get);
  await until(() => connecting.isVisible());
  const cancels = (await answered('cancel')).length;
  await w.ui.locator('body').press('Escape');
  check('the back key is Cancel, and the computer stops waiting', await until(async () => (await connecting.count()) === 0 && (await answered('cancel')).length === cancels + 1));
  await lib.fire('bluetooth', 'refused');
  await scan(CODES.get);
  const refused = sheet('Project B can\'t use Bluetooth');
  check('Bluetooth refused: why, and the way to Android\'s settings', await until(() => refused.isVisible()) && (await words(refused)) === 'Project B can\'t use Bluetooth Your computer finds your phone over Bluetooth. Allow Nearby devices for Project B in Android\'s settings. Close Open settings', await words(refused));
  await shot('bluetooth');
  await calm(refused);
  await refused.getByRole('button', { name: 'Close' }).tap();
  await until(async () => (await refused.count()) === 0);
  await lib.fire('bluetooth', 'none');
  await scan(CODES.get);
  const none = sheet('This phone has no Bluetooth');
  check('a phone with no Bluetooth says so, with Close alone', await until(() => none.isVisible()) && (await words(none)) === 'This phone has no Bluetooth Your computer needs it to find your phone. On your computer, sign in another way. Close', await words(none));
  await shot('bluetooth-none');
  await calm(none);
  await none.getByRole('button', { name: 'Close' }).tap();
  await until(async () => (await none.count()) === 0);
  await lib.fire('bluetooth', 'on');

  check('no errors in the console', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.stop();
  await lib.done();
})().catch(async (e) => {
  console.log(`FAIL the run ended early -> ${e.stack}`);
  process.exit(1);
});
