// The site's saved passwords on a phone, in the Mobile shell on the mock engine
// (docs/password-autofill.md, "The key, its panel and editing"). The site sheet, from a tap
// on the lock, has a Passwords row with how many while the site has some, and none while it
// has none; the row opens the same list as Standard's panel, as a sheet: a row per login with
// no password, Show, Copy and Edit at its end, 44px each, a long username cut before them,
// the device's check held for the sheet until it closes, and Manage passwords… at its foot.
// The logins are brought as an import brings them, through the mock's own request; the mock
// plays the device's check (personCheck) and keeps what was copied as a secret.
// It leaves screenshots in build/e2e/site-passwords-mobile-<name>.png.
// Run: node shell/e2e/site-passwords-mobile.cjs   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { regions, until } = lib;
const check = (name, ok, detail) => lib.check(name, ok, detail);

(async () => {
  await lib.start(['-use=mwshell']);
  await lib.fire('logins', JSON.stringify([
    { Origin: 'https://shop.example.com', Username: 'asha.raghunathan.for.the.long.name@example.org', Password: 'correct horse battery' },
    { Origin: 'https://shop.example.com', Username: 'asha.work', Password: 'tulip-Harbor-42-violet' },
  ]));
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser, { viewport: { width: 412, height: 860 }, hasTouch: true });
  const shot = (name) => w.page.screenshot({ path: path.join(lib.out, `site-passwords-mobile-${name}.png`) });
  const send = (msg) => fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify(msg) });
  const go = async (url) => {
    await send({ t: 'navigate', text: url });
    await until(async () => (await regions()).tabs.some((t) => t.url === url));
  };
  const long = 'asha.raghunathan.for.the.long.name@example.org';
  const passwords = ['correct horse battery', 'tulip-Harbor-42-violet'];
  const html = () => w.ui.locator('body').innerHTML();
  const checks = async () => ((await regions()).personChecks || []).length;
  const lock = w.ui.getByRole('button', { name: 'Site settings', exact: true });
  const siteSheet = w.ui.getByRole('dialog', { name: /^Site settings for / });
  const row = siteSheet.getByRole('button', { name: /^Passwords/ });
  const sheet = w.ui.getByRole('dialog', { name: 'Passwords for shop.example.com' });
  const rows = sheet.locator('.row');
  const login = (username) => rows.filter({ hasText: username });

  // The site sheet's row, only where the site has saved passwords.
  await go('https://plain.test/');
  await lock.tap();
  check('on a site with no saved login, the site sheet has no Passwords row', await until(() => siteSheet.isVisible()) && (await w.page.waitForTimeout(400), true) && (await row.count()) === 0);
  await w.ui.locator('body').press('Escape');
  await until(async () => (await siteSheet.count()) === 0);
  await go('https://shop.example.com/account/sign-in');
  await lock.tap();
  check('with two logins saved for the site, the site sheet has a Passwords row saying 2', await until(async () => (await row.isVisible()) && (await row.innerText()).replace(/\s+/g, ' ').trim() === 'Passwords 2'), await row.innerText().catch(() => ''));
  const under = await siteSheet.evaluate((s) => {
    const head = s.querySelector('.head').getBoundingClientRect();
    const r = s.querySelector('.passwords').getBoundingClientRect();
    return r.top >= head.bottom - 1 && r.height >= 44;
  });
  check('right under the site\'s name, a thumb\'s height', under);
  await shot('site-sheet');

  // The list, as a sheet.
  await row.tap(); // does: sitePasswordsList
  check('the row opens a sheet named "Passwords for shop.example.com", with a row per login', await until(async () => (await sheet.isVisible()) && (await rows.count()) === 2) && (await siteSheet.count()) === 0, await sheet.innerText().catch(() => ''));
  check('under its heading, the line about the screen lock', (await sheet.innerText()).includes('Showing or copying one asks for your screen lock.'));
  check('no password is anywhere in the shell', !(await html()).includes(passwords[0]) && !(await html()).includes(passwords[1]));
  check('listing had the device check nobody', (await checks()) === 0);
  const sizes = await rows.first().locator('button').evaluateAll((bs) => bs.map((b) => { const r = b.getBoundingClientRect(); return [Math.round(r.width), Math.round(r.height)]; }));
  check('each row has Show, Copy and Edit, 44px each', sizes.length === 3 && sizes.every(([x, y]) => x >= 44 && y >= 44), JSON.stringify(sizes));
  const cut = await login(long).evaluate((r) => {
    const n = r.querySelector('.name');
    const first = r.querySelector('button').getBoundingClientRect();
    return { cut: n.scrollWidth > n.clientWidth, clear: n.getBoundingClientRect().right <= first.left + 1, inside: [...r.querySelectorAll('button')].every((b) => b.getBoundingClientRect().right <= innerWidth) };
  });
  check('a long username is cut with an ellipsis before the buttons, all inside the window', cut.cut && cut.clear && cut.inside, JSON.stringify(cut));
  await shot('sheet');

  // Show, Copy: the device's check once, held for the sheet.
  const work = login('asha.work');
  await work.getByRole('button', { name: 'Show the password for asha.work' }).tap(); // does: sitePasswordShow
  const secret = work.locator('.secret');
  check('Show asks the device\'s check, then shows the password, in monospace', await until(async () => (await secret.innerText().catch(() => '')) === 'tulip-Harbor-42-violet') && (await checks()) === 1 &&
    /monospace|Menlo|SFMono/.test(await secret.evaluate((e) => getComputedStyle(e).fontFamily)), `${await work.innerText()} ${await checks()}`);
  check('and its button is now Hide', await work.getByRole('button', { name: 'Hide the password for asha.work' }).isVisible());
  await shot('shown');
  await login(long).getByRole('button', { name: `Show the password for ${long}` }).tap();
  check('Show on the other row asks no second check', await until(async () => (await login(long).locator('.secret').innerText().catch(() => '')) === 'correct horse battery') && (await checks()) === 1, String(await checks()));
  await work.getByRole('button', { name: 'Copy the password for asha.work' }).tap(); // does: sitePasswordCopy
  check('Copy says "Password copied", the password goes on the clipboard as a secret, and no check is asked', await until(async () => (await work.innerText()).includes('Password copied') && (await regions()).secretCopied === 'tulip-Harbor-42-violet') && (await checks()) === 1, `${await work.innerText()} ${await checks()}`);

  // Edit: one row at a time; Escape, as the back key, is its Cancel; Save keeps it.
  await work.getByRole('button', { name: 'Edit asha.work' }).tap(); // does: sitePasswordEdit
  const form = sheet.getByRole('form', { name: 'Edit asha.work' });
  const user = form.getByRole('textbox', { name: 'Username' });
  const typed = form.getByRole('textbox', { name: 'Password' });
  check('Edit turns the row into its Username and Password, with no second check while it holds', await until(() => form.isVisible()) && (await user.inputValue()) === 'asha.work' && (await typed.inputValue()) === 'tulip-Harbor-42-violet' && (await checks()) === 1, String(await checks()));
  await shot('edit');
  await w.ui.locator('body').press('Escape');
  check('Escape, as the back key, is Cancel: the row is back and the sheet stays', await until(async () => (await form.count()) === 0) && (await sheet.isVisible()) && (await rows.count()) === 2);
  await work.getByRole('button', { name: 'Edit asha.work' }).tap();
  await until(() => form.isVisible());
  await login(long).getByRole('button', { name: `Edit ${long}` }).tap();
  check('one row edits at a time', await until(async () => (await sheet.getByRole('form', { name: `Edit ${long}` }).isVisible()) && (await form.count()) === 0));
  await sheet.getByRole('form', { name: `Edit ${long}` }).getByRole('button', { name: 'Cancel' }).tap();
  await work.getByRole('button', { name: 'Edit asha.work' }).tap();
  await until(() => form.isVisible());
  await typed.fill('');
  check('Save is off while the password is empty', await form.getByRole('button', { name: 'Save', exact: true }).isDisabled());
  await user.fill(long);
  await typed.fill('new-Harbor-7');
  await form.getByRole('button', { name: 'Save', exact: true }).tap(); // does: sitePasswordSave
  check('a username another login of the site has is refused, the row staying open to say so', await until(async () => (await form.innerText().catch(() => '')).includes('Another password is saved for that username')) && (await form.isVisible()));
  await user.fill('asha.home');
  await form.getByRole('button', { name: 'Save', exact: true }).tap();
  const home = login('asha.home');
  check('Save keeps it: the row is back under its new name, as dots, saying Saved', await until(async () => (await home.count()) === 1 && (await home.innerText()).includes('Saved')) && (await home.innerText()).includes('••••••••••'), await sheet.innerText().catch(() => ''));

  // Closed and opened again: nothing shown, and the check is asked again; a refused one
  // shows nothing.
  await w.ui.locator('.backdrop').tap({ position: { x: 200, y: 80 } }); // does: sitePasswordsClosed
  check('a tap outside the sheet closes it', await until(async () => (await sheet.count()) === 0));
  await lock.tap();
  await until(() => row.isVisible());
  await row.tap();
  await until(async () => (await rows.count()) === 2);
  check('opened again, nothing is still shown', (await sheet.locator('.secret').count()) === 0 && !(await html()).includes('new-Harbor-7'));
  await lib.fire('personCheck', 'denied');
  await home.getByRole('button', { name: 'Show the password for asha.home' }).tap();
  check('and Show asks the check again: one the person refuses shows nothing and says nothing', await until(async () => (await checks()) === 2) && (await w.page.waitForTimeout(400), true) &&
    (await home.locator('.secret').count()) === 0 && (await home.locator('[role=status]').count()) === 0, `${await home.innerText()} ${await checks()}`);
  await lib.fire('personCheck', 'verified');

  // Manage passwords… opens Settings at Passwords and closes the sheet.
  await sheet.getByRole('button', { name: 'Manage passwords…' }).tap(); // does: passwordsManage
  check('Manage passwords… opens Settings at Passwords and closes the sheet', await until(() => w.settings.getByRole('heading', { name: 'Passwords', exact: true }).isVisible(), 10000) && (await sheet.count()) === 0);

  check('no errors in the console', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.stop();
  await lib.done();
})().catch(async (e) => {
  console.log(`FAIL the run ended early -> ${e.stack}`);
  process.exit(1);
});
