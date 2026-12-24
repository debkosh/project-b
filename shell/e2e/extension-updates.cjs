// An extension whose update asks for more, in each desktop shell on the mock engine: the
// Extensions button calls the person to it with a dot and its name, the menu has it, and the
// question lists only what is new. An install that failed says why. Escape leaves it waiting;
// Keep off quiets the button and keeps the menu's row; Allow turns it on. Settings' row asks the
// same, in the shell's one question over the window.
//
// Run: node shell/e2e/extension-updates.cjs   (from the repo root, after `npm run build` in shell/)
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
// A version of the test extension put into this test's own store, asking for more besides.
const release = (...version) =>
  execFileSync('python3', [path.join(lib.root, 'tools/pack-test-extension.py'), ...version, '--store', store]);
const fire = (kind, value = '') => fetch(`${lib.base}/mock/extensions/fire`, { method: 'POST', body: new URLSearchParams({ kind, extension: id, value }) });

(async () => {
  const browser = await chromium.launch();
  for (const shell of (process.env.SHELLS || 'pbshell fxshell tmshell arshell mnshell').split(' ')) {
    const is = (what, ok, detail) => check(`${shell}: ${what}`, ok, detail);
    fs.rmSync(store, { recursive: true, force: true });
    release('1.0');
    await lib.start([`-use=${shell}`, `-store=${store}`]);
    const w = await lib.openWindow(browser);
    await until(async () => (await regions()).shell === shell);
    const button = w.ui.getByRole('button', { name: /^Extensions(, |$)/ });
    const called = async (want) => until(async () => (await button.getAttribute('aria-label')) === want);
    const dialog = w.ui.getByRole('dialog');
    const row = w.ui.locator('.pbx-menu').getByRole('button', { name: /Asks for more permissions/ });
    const pictures = async (what) => {
      for (const scheme of ['light', 'dark']) {
        await w.page.emulateMedia({ colorScheme: scheme });
        await settle(w.page);
        await w.page.screenshot({ path: shot(`extension-updates-${shell}-${what}-${scheme}`) });
      }
      await w.page.emulateMedia({ colorScheme: 'light' });
    };

    // The button has the keyboard, and its ring says so.
    const ringed = (answer, question = dialog) => question.getByRole('button', { name: answer }).evaluate((e) => e === document.activeElement && e.matches(':focus-visible') && getComputedStyle(e).boxShadow !== 'none');
    await fire('install');
    // By its name: Curve's Command Bar, a dialog too, is up over an empty tab at the start.
    const adding = w.ui.getByRole('dialog', { name: `Add ${name}` });
    await adding.waitFor();
    // Its first half second takes no press (sdk/question.js), as another in its place takes none.
    const add = adding.getByRole('button', { name: 'Add extension' });
    const early = async () => {
      const r = await add.boundingBox();
      await until(async () => (await regions({ x: r.x + r.width / 2, y: r.y + r.height / 2 })).hit === 'shell');
      const waited = await adding.evaluate((el) => el.hasAttribute('data-waiting'));
      await w.page.mouse.click(r.x + r.width / 2, r.y + r.height / 2);
      await w.page.waitForTimeout(100);
      return waited && (await adding.isVisible());
    };
    is('a press on Add extension as the question comes up does nothing', await early());
    await until(() => adding.evaluate((el) => !el.hasAttribute('data-waiting')));
    await fire('install');
    is('nor on another question that takes its place', (await until(() => adding.evaluate((el) => el.hasAttribute('data-waiting')))) && (await early()));
    is('Cancel has the focus, and shows it', await ringed('Cancel', adding));
    await dialog.getByRole('button', { name: 'Add extension' }).click();
    is('installed, the button is Extensions', (await until(() => button.isVisible())) && (await called('Extensions')));

    release('1.1');
    await fire('update');
    await settle(w.page);
    is('a version that asks for nothing new asks nothing', (await called('Extensions')) && (await dialog.count()) === 0);

    // Four sites, which the mock engine asks about though it had them all.
    release('1.2', 'nativeMessaging', ...['a', 'b', 'c', 'd'].map((s) => `https://${s}.example/*`));
    await fire('update');
    is('one that asks for more calls the person from the button', await called('Extensions, 1 is waiting for you'), await button.getAttribute('aria-label'));
    is('and shows no dialog by itself', (await dialog.count()) === 0);
    await pictures('dot');
    await button.click();
    is('the menu has it, and doesn\'t say all are off', (await until(() => row.isVisible())) && !(await w.ui.locator('.pbx-menu').innerText()).includes('All extensions are off'));
    await pictures('menu');

    await row.click();
    is('it asks, with only what is new', (await until(() => dialog.isVisible())) && (await dialog.innerText()).includes("Read and change what's on a.example, b.example and 2 more sites") && (await dialog.innerText()).includes('Talk to other apps on this computer') && !(await dialog.innerText()).includes('every site') &&
      (await dialog.innerText()).includes(`"${name}" asks for more`) && (await dialog.innerText()).includes('Version 1.2 also wants:'), await dialog.innerText());
    is('Keep off has the focus, and shows it', await ringed('Keep off'));
    await pictures('dialog');
    await dialog.getByText('and 2 more sites').click();
    is('its line of sites opens to them all', await until(() => dialog.getByText('d.example', { exact: true }).isVisible()));
    await pictures('dialog-sites');
    await w.page.keyboard.press('Escape');
    is('Escape answers nothing: the button still calls', (await until(async () => (await dialog.count()) === 0)) && (await called('Extensions, 1 is waiting for you')));

    await button.click();
    await row.click();
    await dialog.getByRole('button', { name: 'Keep off' }).click();
    is('Keep off quiets the button', (await until(async () => (await dialog.count()) === 0)) && (await called('Extensions')));
    await button.click();
    is('and the menu still has it', await until(() => row.isVisible()));
    await row.click();
    await dialog.getByRole('button', { name: 'Allow' }).click();
    await until(async () => (await dialog.count()) === 0);
    await button.click();
    is('Allow turns it on', await until(async () => (await row.count()) === 0 && (await w.ui.locator('.pbx-menu').getByRole('button', { name, exact: true }).isEnabled())));
    await button.click();

    // What the extension asks for itself, while it runs.
    const more = w.ui.getByRole('dialog', { name: `${name} asks for more permissions` });
    await fire('more', '["bookmarks","downloads","clipboardRead","https://ask.example/*"]');
    is('one that asks for more while it runs asks over the window, with what it wants', (await until(() => more.isVisible())) && /It also wants to:/.test(await more.innerText()) && (await more.innerText()).includes('ask.example') && !(await more.innerText()).includes('Version'), await more.innerText());
    is("Don't allow has the focus, and shows it", await ringed("Don't allow", more));
    if (shell !== 'mnshell') {
      const sits = await more.evaluate((d) => {
        const h = d.querySelector('h2'), i = h.previousElementSibling || h.parentElement.previousElementSibling;
        const [r, t] = [i, h].map((e) => e.getBoundingClientRect());
        return i.tagName === 'IMG' && i.naturalWidth > 0 && r.width === 32 && r.height === 32 && r.right < t.left && Math.abs(r.top + r.height / 2 - t.top - t.height / 2) < 2 ? 'beside' : `${i.outerHTML.slice(0, 80)} ${JSON.stringify([r, t])}`;
      });
      is("its icon is beside the words, so it's plain who asks", sits === 'beside', sits);
    }
    await pictures('more');
    await fire('more', '["tabs"]');
    is('a second question doesn\'t take its place', !(await more.innerText()).includes('See the pages you open') && (await more.innerText()).includes('ask.example'));
    await more.getByRole('button', { name: "Don't allow" }).click();
    is("Don't allow closes it", await until(async () => (await more.count()) === 0));
    await fire('more', '["bookmarks"]');
    await until(() => more.isVisible());
    await pictures('more-one');
    await more.getByRole('button', { name: 'Allow', exact: true }).click();
    is('and so does Allow', await until(async () => (await more.count()) === 0));

    // A store page's install that failed is told over the page, by the name its question had.
    await fire('refuse', "It couldn't be verified as coming from the store.");
    is('an install that failed says why', (await until(() => dialog.isVisible())) && (await dialog.innerText()).includes(`Couldn't add "${name}"`) &&
      (await dialog.innerText()).includes("It couldn't be verified as coming from the store."), await dialog.innerText());
    await pictures('refused');
    await dialog.getByRole('button', { name: 'OK' }).click();
    is('until OK', await until(async () => (await dialog.count()) === 0));

    if (shell === 'pbshell') {
      release('1.3', 'nativeMessaging', 'clipboardRead');
      await fire('update');
      await called('Extensions, 1 is waiting for you');
      await lib.fire('menu', 'app.extensions');
      const s = w.settings;
      const item = s.getByRole('group', { name, exact: true });
      is('Settings says why it is off', await until(async () => (await item.innerText()).includes('Off: its update asks for more permissions')));
      await pictures('settings');
      const box = item.getByRole('switch');
      const shellFocused = () => w.page.evaluate(() => document.activeElement === document.querySelector('iframe.shell'));
      await item.click();
      is('Settings has the keyboard', await until(async () => !(await shellFocused())));
      await box.click();
      is('its switch asks, and stays off meanwhile', (await until(() => dialog.isVisible())) && (await dialog.locator('li').allTextContents()).join() === 'Read what you\'ve copied' && !(await box.isChecked()));
      is('once: Settings draws no question of its own', (await s.getByRole('dialog').count()) === 0);
      const settings = (await regions()).settings;
      is('the question has the keyboard', await until(shellFocused));
      is('and Keep off shows it, pressed for with the mouse', await ringed('Keep off'));
      await pictures('settings-asks');
      await w.page.keyboard.press('Escape');
      is('Escape closes it alone, and Settings has the keyboard back', (await until(async () => (await dialog.count()) === 0 && (await regions()).focused === settings)) && (await regions()).settings === settings && !(await box.isChecked()), JSON.stringify(await regions()));
      await box.click();
      await dialog.getByRole('button', { name: 'Allow' }).click();
      is('allowed there, it is on', await until(async () => (await dialog.count()) === 0 && (await box.isChecked())));

      release('1.4', 'nativeMessaging', 'clipboardRead', 'usb');
      await fire('update');
      await called('Extensions, 1 is waiting for you');
      await item.getByRole('button', { name: `Actions for ${name}` }).click();
      await s.getByRole('menuitem', { name: 'Remove…' }).click();
      await s.getByRole('dialog').getByRole('button', { name: 'Remove', exact: true }).click();
      is('removed while it waits, the button goes with it', await until(async () => (await button.count()) === 0));
    }
    is('no errors', w.errors.length === 0, w.errors.join(' | '));
    await w.page.close();
    await lib.stop();
  }
  await browser.close();
  await lib.done();
})();
