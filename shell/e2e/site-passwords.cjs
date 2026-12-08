// The key in the address field with the site's count, and its panel of the site's saved
// passwords, in the Standard shell on the mock engine (docs/password-autofill.md, "The key, its
// panel and editing"). A site with no saved login has no key; one with some has the key with a
// badge saying how many, "9+" past nine. A press opens the panel: the site's logins, a row each
// with no password, Show and Copy behind the device's check, which holds for the panel until
// it closes, Edit, which after the same check turns a row into its Username and Password,
// with Cancel and Save, and Manage passwords… at its foot. Escape gives the keyboard back to
// the key; another tab closes it; a waiting offer to save takes the key, with no badge. The
// logins are brought as an import brings them, through the mock's own request; the mock
// plays the device's check (personCheck) and keeps what was copied as a secret.
// Every desktop shell draws them: give the shell's id, Standard's (pbshell) by default. The
// count is a badge at the key's corner, or, where the shell writes it, words beside it.
// It leaves screenshots in build/e2e/site-passwords-<name>[-<shell>]-<light|dark>.png.
// Run: node shell/e2e/site-passwords.cjs [shell]   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { regions, settle, until } = lib;
const check = (name, ok, detail) => lib.check(name, ok, detail);

const shell = process.argv[2] || 'pbshell';
// Standard's shots keep their names, which the docs and the README use.
const named = (stem) => (shell === 'pbshell' ? stem : `${stem}-${shell}`);

(async () => {
  await lib.start([`-use=${shell}`]);
  const many = Array.from({ length: 10 }, (_, i) => ({ Origin: 'https://many.example.net', Username: `user${i}@example.org`, Password: `many-${i}` }));
  await lib.fire('logins', JSON.stringify([
    { Origin: 'https://shop.example.com', Username: 'asha@example.org', Password: 'correct horse battery' },
    { Origin: 'https://shop.example.com', Username: 'asha.work', Password: 'tulip-Harbor-42-violet' },
    { Origin: 'https://accounts.example.org', Username: 'asha', Password: 'sibling-one' },
    ...many,
  ]));
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser);
  const send = (msg) => fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify(msg) });
  // At rest: a shell that keeps the keyboard in its address after Enter gives it up, as a
  // press on the page does, so the key is seen as it is while the page is read.
  const go = async (url) => {
    await send({ t: 'navigate', text: url });
    await until(async () => (await regions()).tabs.some((t) => t.url === url));
    await w.ui.locator('body').evaluate(() => document.activeElement?.blur());
  };
  const shoot = async (name) => {
    for (const scheme of ['light', 'dark']) {
      await w.page.emulateMedia({ colorScheme: scheme });
      await settle(w.page);
      await w.page.screenshot({ path: path.join(lib.out, `site-passwords-${named(name)}-${scheme}.png`) });
    }
    await w.page.emulateMedia({ colorScheme: 'light' });
  };
  const key = w.ui.locator('[data-site-passwords-key]');
  const saveKey = w.ui.locator('[data-password-key]');
  // The count the key shows, by itself or in its words: "2", "9+".
  const badge = { innerText: async () => ((await key.innerText()).match(/9\+|\d+/) || [''])[0] };
  const badgeEl = key.locator('.badge, .ui-site-passwords-badge');
  const html = () => w.ui.locator('body').innerHTML();
  const checks = async () => ((await regions()).personChecks || []).length;
  const passwords = ['correct horse battery', 'tulip-Harbor-42-violet', 'sibling-one'];

  // The key and its count.
  await go('https://plain.test/');
  await w.page.waitForTimeout(600);
  check('a site with no saved login has no key in the address field', (await key.count()) === 0 && (await saveKey.count()) === 0);
  await go('https://shop.example.com/account/sign-in');
  check('with two logins saved for the site, the key shows with a badge saying 2', await until(() => key.isVisible()) && (await badge.innerText()) === '2', await badge.innerText().catch(() => ''));
  check('and is named "2 saved passwords for this site"', (await key.getAttribute('aria-label')) === '2 saved passwords for this site' && (await key.getAttribute('title')) === '2 saved passwords for this site', await key.getAttribute('aria-label'));
  // The badge sits at the button's lower right corner, clear of the key's glyph centre.
  if (await badgeEl.count()) {
    const at = await key.evaluate((k) => {
      const box = (e) => e.getBoundingClientRect().toJSON();
      return { button: box(k), badge: box(k.querySelector('.badge, .ui-site-passwords-badge')), glyph: box(k.querySelector('svg')) };
    });
    const centre = { x: at.glyph.x + at.glyph.width / 2, y: at.glyph.y + at.glyph.height / 2 };
    const corner = at.badge.x + at.badge.width / 2 > at.button.x + at.button.width / 2 && at.badge.y + at.badge.height / 2 > at.button.y + at.button.height / 2 &&
      at.badge.right <= at.button.right + 4 && at.badge.bottom <= at.button.bottom + 4;
    const clear = !(centre.x >= at.badge.left && centre.x <= at.badge.right && centre.y >= at.badge.top && centre.y <= at.badge.bottom);
    check('the badge sits within the button\'s lower right corner and doesn\'t cover the key\'s centre', corner && clear, JSON.stringify(at));
  } else {
    check('the count is in the words beside the key, which say 2', (await badge.innerText()) === '2', await key.innerText());
  }
  await shoot('key');
  // Where the key is in the address field, the count waits while the address is being edited,
  // and comes back once it isn't.
  if (['pbshell', 'fxshell', 'mnshell'].includes(shell)) {
    const field = w.ui.getByRole('textbox', { name: 'Address', exact: true }).or(w.ui.getByRole('combobox', { name: 'Address', exact: true }));
    await field.focus();
    check('while the address is being edited, the count waits', await until(async () => (await key.count()) === 0));
    await w.ui.locator('body').evaluate(() => document.activeElement?.blur());
    check('and is back once it isn\'t', await until(() => key.isVisible()));
  }
  await go('https://www.example.org/');
  check('one login reads "1 saved password for this site"', await until(async () => (await key.getAttribute('aria-label').catch(() => '')) === '1 saved password for this site') && (await badge.innerText()) === '1', await key.getAttribute('aria-label').catch(() => ''));
  await go('https://many.example.net/');
  check('ten or more show 9+', await until(async () => (await badge.innerText().catch(() => '')) === '9+') && (await key.getAttribute('aria-label')) === '10 saved passwords for this site', await badge.innerText().catch(() => ''));

  // A login saved for another host of the site says so.
  await go('https://www.example.org/');
  await until(() => key.isVisible());
  await key.click();
  const sibling = w.ui.getByRole('dialog', { name: 'Passwords for www.example.org' });
  check('a login saved for another host of the same site says "saved for" that host', await until(async () => (await sibling.locator('.ui-site-passwords-row').innerText().catch(() => '')).replace(/\s+/g, ' ').includes('saved for accounts.example.org')), await sibling.innerText().catch(() => ''));
  await w.ui.locator('body').press('Escape');
  await until(async () => (await sibling.count()) === 0);

  // The panel.
  await go('https://shop.example.com/account/sign-in');
  await until(() => key.isVisible());
  await key.click(); // does: sitePasswordsList
  const panel = w.ui.getByRole('dialog', { name: 'Passwords for shop.example.com' });
  const rows = panel.locator('.ui-site-passwords-row');
  const row = (username) => rows.filter({ hasText: username });
  check('a press opens a dialog named "Passwords for shop.example.com", with a row per login', await until(async () => (await rows.count()) === 2) && (await panel.getByRole('heading', { name: 'Passwords for shop.example.com' }).isVisible()) && (await key.getAttribute('aria-expanded')) === 'true', await panel.innerText().catch(() => ''));
  check('under the heading, the line about the device\'s check', (await panel.locator('.ui-site-passwords-note').innerText()) === 'Showing or copying one asks for Touch ID or your password.');
  check('each row has its username and the password as dots', (await row('asha@example.org').innerText()).includes('••••••••••') && (await row('asha.work').innerText()).includes('••••••••••'), await panel.innerText());
  const page = await html();
  check('no password is anywhere in the shell', passwords.every((p) => !page.includes(p)));
  check('listing had the device check nobody', (await checks()) === 0);
  const panelAt = await panel.boundingBox();
  const keyAt = await key.boundingBox();
  if (shell === 'tmshell') {
    // Terminal's lists open over its prompt line, from the key's left edge.
    check('it opens over the key, from its left edge', panelAt.y + panelAt.height <= keyAt.y && Math.abs(panelAt.x - keyAt.x) <= 8, JSON.stringify({ panelAt, keyAt }));
  } else {
    check('it hangs from the field\'s end, under the key', panelAt.y >= keyAt.y + keyAt.height && panelAt.x + panelAt.width >= keyAt.x + keyAt.width - 40 && panelAt.x < keyAt.x, JSON.stringify({ panelAt, keyAt }));
  }
  await shoot('panel');

  // Show: the device's check, then the password in monospace, and the button is Hide.
  const first = row('asha@example.org');
  const second = row('asha.work');
  await first.getByRole('button', { name: 'Show the password for asha@example.org' }).click(); // does: sitePasswordShow
  const secret = first.locator('.ui-site-passwords-secret');
  check('Show asks the device\'s check, then shows the password', await until(async () => (await secret.innerText().catch(() => '')) === 'correct horse battery') && (await checks()) === 1, `${await first.innerText()} ${await checks()}`);
  check('in monospace', /monospace|Menlo|SFMono/.test(await secret.evaluate((e) => getComputedStyle(e).fontFamily)));
  check('and its button is now Hide', await first.getByRole('button', { name: 'Hide the password for asha@example.org' }).isVisible());
  await shoot('shown');
  await second.getByRole('button', { name: 'Show the password for asha.work' }).click();
  check('a second Show, on the other row, asks no second check', await until(async () => (await second.locator('.ui-site-passwords-secret').innerText().catch(() => '')) === 'tulip-Harbor-42-violet') && (await checks()) === 1, String(await checks()));
  await second.getByRole('button', { name: 'Copy the password for asha.work' }).click(); // does: sitePasswordCopy
  check('Copy says "Password copied", the password goes on the clipboard as a secret, and no check is asked', await until(async () => (await second.innerText()).includes('Password copied') && (await regions()).secretCopied === 'tulip-Harbor-42-violet') &&
    (await regions()).clipboard !== 'tulip-Harbor-42-violet' && (await checks()) === 1, `${await second.innerText()} ${await checks()}`);

  // Escape closes it, and the key has the keyboard.
  await w.ui.locator('body').press('Escape'); // does: sitePasswordsClosed
  check('Escape closes the panel', await until(async () => (await panel.count()) === 0) && (await key.getAttribute('aria-expanded')) === 'false');
  check('and gives the keyboard back to the key', await key.evaluate((k) => k === document.activeElement));
  // Opened again: nothing shown, and the check is asked again; a refused one shows nothing.
  await key.click();
  await until(async () => (await rows.count()) === 2);
  check('opened again, nothing is still shown', (await panel.locator('.ui-site-passwords-secret').count()) === 0 && !(await html()).includes('correct horse battery'));
  await lib.fire('personCheck', 'denied');
  await first.getByRole('button', { name: 'Show the password for asha@example.org' }).click();
  check('and Show asks the check again: one the person refuses shows nothing and says nothing', await until(async () => (await checks()) === 2) && (await w.page.waitForTimeout(400), true) &&
    (await first.locator('.ui-site-passwords-secret').count()) === 0 && (await first.locator('[role=status]').count()) === 0, `${await first.innerText()} ${await checks()}`);
  await lib.fire('personCheck', 'verified');
  await first.getByRole('button', { name: 'Show the password for asha@example.org' }).click();
  check('a check passed after it shows the password', await until(async () => (await first.locator('.ui-site-passwords-secret').innerText().catch(() => '')) === 'correct horse battery') && (await checks()) === 3, String(await checks()));

  // Edit, in a panel opened afresh: the device's check, then the row's Username and Password.
  await w.ui.locator('body').press('Escape');
  await until(async () => (await panel.count()) === 0);
  await key.click();
  await until(async () => (await rows.count()) === 2);
  const pencil = (username) => row(username).getByRole('button', { name: `Edit ${username}`, exact: true });
  const editor = (username) => panel.getByRole('form', { name: `Edit ${username}` });
  const work = editor('asha.work');
  const user = work.getByRole('textbox', { name: 'Username' });
  const typed = work.getByRole('textbox', { name: 'Password' });
  const asked = await checks();
  check('each row has a pencil after Copy, named Edit and its username', (await pencil('asha.work').isVisible()) && (await pencil('asha@example.org').isVisible()) && (await row('asha.work').locator('.icon-button').count()) === 3);
  await pencil('asha.work').click(); // does: sitePasswordEdit
  check('Edit asks the device\'s check, then turns the row into its Username and Password, with the username focused', await until(() => work.isVisible()) && (await checks()) === asked + 1 &&
    (await user.inputValue()) === 'asha.work' && (await typed.inputValue()) === 'tulip-Harbor-42-violet' && (await user.evaluate((i) => i === document.activeElement)), `${await checks()} ${await user.inputValue().catch(() => '')}`);
  const look = await typed.evaluate((i) => ({ type: i.type, font: getComputedStyle(i).fontFamily }));
  check('the password is plain text, in monospace', look.type === 'text' && /monospace|Menlo|SFMono/.test(look.font), JSON.stringify(look));
  check('with Cancel and Save', (await work.getByRole('button', { name: 'Cancel' }).isVisible()) && (await work.getByRole('button', { name: 'Save', exact: true }).isVisible()));
  await shoot('edit');
  await user.press('Escape');
  check('Escape is Cancel: the row is back as it was, and the panel stays open', await until(async () => (await work.count()) === 0) && (await panel.isVisible()) && (await rows.count()) === 2 && !(await html()).includes('tulip-Harbor-42-violet'));
  await pencil('asha.work').click();
  check('Edit again, while the check holds, asks no second check', await until(() => work.isVisible()) && (await checks()) === asked + 1, String(await checks()));
  await pencil('asha@example.org').click();
  check('one row edits at a time: another\'s Edit closes the first', await until(() => editor('asha@example.org').isVisible()) && (await work.count()) === 0);
  await editor('asha@example.org').getByRole('button', { name: 'Cancel' }).click();
  check('Cancel puts the row back', await until(async () => (await editor('asha@example.org').count()) === 0) && (await rows.count()) === 2);
  await pencil('asha.work').click();
  await until(() => work.isVisible());
  await typed.fill('');
  check('Save is off while the password is empty', await work.getByRole('button', { name: 'Save', exact: true }).isDisabled());
  await user.fill('asha@example.org');
  await typed.fill('new-Harbor-7');
  await work.getByRole('button', { name: 'Save', exact: true }).click(); // does: sitePasswordSave
  check('a username another login of the site has is refused, the row staying open to say so', await until(async () => (await work.innerText().catch(() => '')).includes('Another password is saved for that username')) && (await work.isVisible()), await work.innerText().catch(() => ''));
  await user.fill('asha.home');
  await work.getByRole('button', { name: 'Save', exact: true }).click();
  const home = row('asha.home');
  check('Save keeps it: the row is back, under its new name, as dots, saying Saved', await until(async () => (await home.count()) === 1 && (await home.innerText()).includes('Saved')) && (await home.innerText()).includes('••••••••••') && (await panel.getByRole('form').count()) === 0, await panel.innerText().catch(() => ''));
  check('and the line goes after a moment', await until(async () => !(await home.innerText()).includes('Saved'), 4000));
  await home.getByRole('button', { name: 'Show the password for asha.home' }).click();
  check('the list came again with the check still holding: Show shows the new password asking none', await until(async () => (await home.locator('.ui-site-passwords-secret').innerText().catch(() => '')) === 'new-Harbor-7') && (await checks()) === asked + 1, String(await checks()));

  // Another tab closes it.
  const shopTab = (await regions()).active;
  await send({ t: 'newTab', text: 'https://plain.test/' });
  check('switching to another tab closes the panel', await until(async () => (await regions()).active !== shopTab) && (await until(async () => (await panel.count()) === 0)));
  await send({ t: 'activateTab', id: shopTab });
  await until(async () => (await regions()).active === shopTab);
  check('and back on the tab, the key is there with its panel closed', await until(() => key.isVisible()) && (await panel.count()) === 0 && !(await html()).includes('correct horse battery'));

  // A waiting offer to save takes the key, with no badge; answered, the count's key is back.
  const tell = (frame, kind, payload) => lib.fire('form', JSON.stringify({ frame, kind, payload }));
  const fields = { fields: [
    { ref: 'f1', form: 'F1', tag: 'input', type: 'email', name: 'email', guess: 'username', visible: true, focusable: true, empty: true },
    { ref: 'f2', form: 'F1', tag: 'input', type: 'password', name: 'password', guess: 'password', visible: true, focusable: true, empty: true },
  ] };
  const doc = { frame: 'main', document: 'doc-1', origin: 'https://shop.example.com', top: true, secure: true, x: 0, y: 0 };
  await tell(doc, 'fields', fields);
  await tell(doc, 'submitted', { form: 'F1', values: { f1: 'third', f2: 'third-one' } });
  await go('https://shop.example.com/account');
  const save = w.ui.getByRole('dialog', { name: 'Save password?' });
  check('a waiting offer to save takes the key, with no badge', await until(() => save.isVisible(), 6000) && (await saveKey.isVisible()) && (await key.count()) === 0 && (await saveKey.locator('.badge, .ui-site-passwords-badge').count()) === 0);
  await save.getByRole('button', { name: 'Not now' }).click();
  check('answered, the key with the count is back', await until(async () => (await saveKey.count()) === 0 && (await key.isVisible()) && (await badge.innerText()) === '2'));

  // Manage passwords… opens Settings at Passwords and closes the panel.
  await key.click();
  await until(async () => (await rows.count()) === 2);
  await panel.getByRole('button', { name: 'Manage passwords…' }).click(); // does: passwordsManage
  check('Manage passwords… opens Settings at Passwords and closes the panel', await until(() => w.settings.getByRole('heading', { name: 'Passwords', exact: true }).isVisible(), 10000) && (await panel.count()) === 0);

  check('no errors in the console', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.stop();
  await lib.done();
})().catch(async (e) => {
  console.log(`FAIL the run ended early -> ${e.stack}`);
  process.exit(1);
});
