// An extension the store took down, or warns of, in each desktop shell on the mock engine: it is
// turned off. One marked as harmful has its question open by itself, once, with no way to turn it
// on but from Settings' switch; the milder marks have the Extensions button's dot. Keep off,
// Remove and Turn on anyway do as they say, and a mark taken back undoes what nobody answered.
// And a package from a file says so in its question.
//
// Run: node shell/e2e/extension-marked.cjs   (from the repo root, after `npm run build` in shell/)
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

(async () => {
  const browser = await chromium.launch();
  for (const shell of (process.env.SHELLS || 'pbshell fxshell tmshell arshell mnshell').split(' ')) {
    const is = (what, ok, detail) => check(`${shell}: ${what}`, ok, detail);
    fs.rmSync(store, { recursive: true, force: true });
    execFileSync('python3', [path.join(lib.root, 'tools/pack-test-extension.py'), '1.0', '--store', store]);
    await lib.start([`-use=${shell}`, `-store=${store}`]);
    const w = await lib.openWindow(browser);
    await until(async () => (await regions()).shell === shell);
    const pictures = async (what) => {
      for (const scheme of ['light', 'dark']) {
        await w.page.emulateMedia({ colorScheme: scheme });
        await settle(w.page);
        await w.page.screenshot({ path: shot(`extension-marked-${shell}-${what}-${scheme}`) });
      }
      await w.page.emulateMedia({ colorScheme: 'light' });
    };
    const button = w.ui.getByRole('button', { name: /^Extensions(, |$)/ });
    const called = async (want) => until(async () => (await button.getAttribute('aria-label')) === want);
    const waiting = 'Extensions, 1 is waiting for you';
    const question = w.ui.getByRole('dialog', { name: `"${name}" was turned off` });
    const gone = () => until(async () => (await question.count()) === 0);
    const answers = async () => (await question.getByRole('button').allTextContents()).map((t) => t.trim()).join();
    const inMenu = (words) => w.ui.locator('.pbx-menu').getByRole('button', { name: words });
    const s = w.settings;
    const row = s.getByRole('group', { name, exact: true });
    const box = row.getByRole('switch');
    const says = (words) => until(async () => (await row.innerText()).includes(words));

    // Curve's Command Bar is up over an empty tab, with the keyboard.
    await lib.fire('menu', 'app.extensions');
    await until(async () => (await regions()).settings);
    await fire('choose', path.join(store, 'crx', `${id}_1.0.crx`));
    await s.getByRole('button', { name: 'Install package…' }).click();
    const adding = w.ui.getByRole('dialog', { name: `Add ${name}` });
    await adding.waitFor();
    is('a package from a file says so', (await adding.innerText()).includes('From a file, not from the store'));
    await pictures('file');
    await adding.getByRole('button', { name: 'Cancel' }).click();
    await until(async () => (await adding.count()) === 0);
    await fire('install');
    await adding.waitFor();
    is('one from the store says nothing of it', !(await adding.innerText()).includes('From a file'));
    await adding.getByRole('button', { name: 'Add extension' }).click();
    await says('1.0 · ');

    await fire('mark', 'malware');
    is('marked as harmful, it is off and the button calls', (await called(waiting)) && (await says("Turned off: the store says it's harmful")) && (await question.count()) === 0);
    await lib.fire('focus');
    is('its question opens by itself as the person comes back to the window', await until(() => question.isVisible()));
    // It comes up when the page or the person is between two things, so its first half second
    // takes no press (sdk/question.js).
    const at = async (words) => {
      const r = await question.getByRole('button', { name: words }).boundingBox();
      return { x: r.x + r.width / 2, y: r.y + r.height / 2 };
    };
    const early = async (words) => {
      const { x, y } = await at(words);
      // Pressed before the window knows the question covers that place, it is the page's.
      await until(async () => (await regions({ x, y })).hit === 'shell');
      const waited = await question.evaluate((el) => el.hasAttribute('data-waiting'));
      await w.page.mouse.click(x, y);
      await w.page.waitForTimeout(100);
      return waited && (await question.isVisible());
    };
    // At once, the press is the page's, and the keyboard with it, until the question takes it back.
    const first = await at('Remove');
    await w.page.mouse.click(first.x, first.y);
    is('pressed for before the window knows it is there, it has the keyboard all the same', await until(() => question.evaluate(() => document.hasFocus())));
    is('a press as it comes up does nothing', await early('Remove'));
    is('it says why, and what it could read', (await question.innerText()).includes('The Chrome Web Store took it down as harmful. While it was on, it could read and change what\'s on every site.'), await question.innerText());
    is('with no way to turn it on', (await answers()) === 'Remove,Keep off', await answers());
    const keep = question.getByRole('button', { name: 'Keep off' });
    is('Keep off has the keyboard, and shows it', await until(() => keep.evaluate((e) => e === document.activeElement && e.matches(':focus-visible') && getComputedStyle(e).boxShadow !== 'none')));
    is('it is off, and its row says why', (await says("Turned off: the store says it's harmful")) && !(await box.isChecked()));
    await pictures('harmful');
    await w.page.keyboard.press('Escape');
    is('Escape answers nothing: the button calls', (await gone()) && (await called(waiting)));
    await fire('mark', 'malware');
    await lib.fire('focus');
    await settle(w.page);
    is('the same mark doesn\'t ask again', (await question.count()) === 0);
    await button.click();
    await pictures('menu');
    await inMenu(/the store says it's harmful/).click();
    is('the menu asks the same, with no way to turn it on', (await until(() => question.isVisible())) && (await answers()) === 'Remove,Keep off', await answers());
    await keep.click();
    is('Keep off quiets the button', (await gone()) && (await called('Extensions')));
    await button.click();
    is('and leaves the menu\'s row', await until(() => inMenu(/the store says it's harmful/).isVisible()));
    await button.click();

    await box.click();
    is('Settings\' switch asks, and stays off meanwhile', (await until(() => question.isVisible())) && !(await box.isChecked()));
    is('with the way to turn it on last to see, first to the left', (await answers()) === 'Turn on anyway,Remove,Keep off', await answers());
    is('and a press on that as it comes up does nothing', (await early('Turn on anyway')) && !(await box.isChecked()));
    await pictures('from-settings');
    await question.getByRole('button', { name: 'Turn on anyway' }).click();
    is('turned on anyway, it is on and its row still says so', (await gone()) && (await until(() => box.isChecked())) && (await says("The store says it's harmful")));
    await fire('mark', 'malware');
    await settle(w.page);
    is('the same mark leaves it on', (await box.isChecked()) && (await question.count()) === 0);
    await fire('mark', '');
    is('taken back, the row is as usual', await says('1.0 · '));

    await fire('mark', 'policy');
    is('a milder mark has the dot alone', (await called(waiting)) && (await says("Turned off: it broke the store's rules")) && (await question.count()) === 0);
    await button.click();
    await inMenu(/it broke the store's rules/).click();
    is('its question has all three answers from the menu too', (await until(() => question.isVisible())) && (await answers()) === 'Turn on anyway,Remove,Keep off' && (await question.innerText()).includes('took it down for breaking its rules.') && !(await question.innerText()).includes('While it was on'), await question.innerText());
    await pictures('policy');
    await w.page.keyboard.press('Escape');
    await gone();
    await fire('mark', '');
    is('taken back unanswered, it is on again', (await until(() => box.isChecked())) && (await called('Extensions')));

    await fire('mark', 'malware');
    await called(waiting);
    await lib.fire('focus');
    await until(() => question.isVisible());
    await question.getByRole('button', { name: 'Remove' }).click();
    const removing = w.ui.getByRole('dialog', { name: `Remove ${name}` });
    is('Remove asks what removing asks elsewhere', (await until(() => removing.isVisible())) && (await question.count()) === 0);
    await removing.getByRole('button', { name: 'Remove' }).click();
    is('and it is gone', await until(async () => (await removing.count()) === 0 && (await row.count()) === 0));

    is('no errors', w.errors.length === 0, w.errors.join(' | '));
    await w.page.close();
    await lib.stop();
  }
  await browser.close();
  await lib.done();
})();
