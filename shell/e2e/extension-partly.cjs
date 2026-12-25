// An extension whose background can't start, in each desktop shell on the mock engine: added, the
// shell says once that it doesn't fully work, and Details opens Settings at its row, open. The
// row says so until a load where it starts, and not while the extension is off.
//
// Run: node shell/e2e/extension-partly.cjs   (from the repo root, after `npm run build` in shell/)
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
    execFileSync('python3', [path.join(lib.root, 'tools/pack-test-extension.py'), '1.0', 'userScripts', 'notifications', '--store', store]);
    await lib.start([`-use=${shell}`, `-store=${store}`]);
    const w = await lib.openWindow(browser);
    await until(async () => (await regions()).shell === shell);
    const pictures = async (what) => {
      for (const scheme of ['light', 'dark']) {
        await w.page.emulateMedia({ colorScheme: scheme });
        await settle(w.page);
        await w.page.screenshot({ path: shot(`extension-partly-${shell}-${what}-${scheme}`) });
      }
      await w.page.emulateMedia({ colorScheme: 'light' });
    };
    // Vue's Dialog and Svelte's are named by their titles, with the name quoted or not.
    const added = w.ui.getByRole('dialog', { name: /^Added / });
    const add = async () => {
      await fire('install');
      const adding = w.ui.getByRole('dialog', { name: `Add ${name}` });
      await adding.waitFor();
      await adding.getByRole('button', { name: 'Add extension' }).click();
      await added.waitFor();
    };

    // Curve's Command Bar is up over an empty tab, with the keyboard.
    await lib.fire('menu', 'app.settings');
    await until(async () => (await regions()).settings);
    await fire('failed', '1');
    await add();
    is('added, it says it does not fully work', (await added.innerText()).includes(`Added "${name}"`) && (await added.innerText()).includes("It doesn't fully work in Project B yet."), await added.innerText());
    const ok = added.getByRole('button', { name: 'OK' });
    is('OK has the keyboard, and shows it', await until(() => ok.evaluate((e) => e === document.activeElement && e.matches(':focus-visible') && getComputedStyle(e).boxShadow !== 'none')));
    await pictures('added');
    await added.getByRole('button', { name: 'Details' }).click();
    is('Details closes it', await until(async () => (await added.count()) === 0));
    const s = w.settings;
    const row = s.getByRole('group', { name, exact: true });
    const says = async (words) => until(async () => (await row.innerText()).includes(words));
    is('and opens Settings, whose row says it', await says("Doesn't fully work in Project B yet"));
    const details = s.getByLabel(`Details of ${name}`);
    is('with its details open, and why', (await until(() => details.isVisible())) && (await details.innerText()).includes("Part of it couldn't start."), await details.innerText());
    await pictures('settings');

    await fire('failed', '0');
    is('a load where it starts takes the words away', (await says('1.0 · ')) && !(await row.innerText()).includes("Doesn't fully") && !(await details.innerText()).includes('Problem'));
    await fire('failed', '1');
    is('one that fails again is the row\'s to say', await says("Doesn't fully work"));
    is('and no dialog\'s', (await added.count()) === 0);

    // One with a developer tools panel beside its job: its details say so, and its row doesn't.
    await fire('failed', '0');
    await fire('panel', '1');
    is("its details say its developer tools panel doesn't show", await until(async () => (await details.innerText()).includes("Its panel in the developer tools doesn't show in Project B yet.")));
    is('and its row says nothing of it', !/doesn't/i.test(await row.innerText()), await row.innerText());
    await pictures('panel');
    await fire('failed', '1');
    is('one that also failed says that first, then the panel', await until(async () => /An update may fix that\. Its panel in/.test(await details.innerText())), await details.innerText());
    is("and its row says it doesn't fully work", await says("Doesn't fully work in Project B yet"));
    await fire('failed', '0');
    await fire('panel', '0');

    // It asks for user scripts, and isn't a script manager: the switch, and no word about it.
    await fire('failed', '0');
    await says('1.0 · ');
    is('its row says nothing of user scripts', !/user scripts/i.test(await row.innerText()), await row.innerText());
    const allow = details.getByRole('switch', { name: `Allow user scripts in ${name}` });
    is('its details have the switch, off', (await until(() => allow.isVisible())) && !(await allow.isChecked()));
    const words = details.getByText('Let it run scripts you add to it.');
    const apart = async () => {
      const [a, b, c] = [await details.getByText('Allow user scripts', { exact: true }).boundingBox(), await words.boundingBox(), await allow.boundingBox()];
      return a.y + a.height <= b.y + 1 && b.x + b.width <= c.x && a.x + a.width <= c.x && b.width >= 120 && c.x + c.width <= w.page.viewportSize().width;
    };
    is('its name, its words and the switch stand apart', await apart());
    await pictures('scripts');
    const size = w.page.viewportSize();
    // Beside a sidebar and Settings' own list, about 300 px are left: narrower, the whole page is cut off.
    await w.page.setViewportSize({ width: 780, height: size.height });
    await settle(w.page);
    is('in a narrow window too', await apart());
    await pictures('scripts-narrow');
    const under = details.getByRole('switch', { name: `Show notifications from ${name}` });
    const [text, turn] = [await details.getByText('Each one shows').boundingBox(), await under.boundingBox()];
    is('the words on notifications wrap beside their switch', text.x + text.width <= turn.x && text.width >= 120, JSON.stringify([text, turn]));
    await w.page.setViewportSize(size);
    await allow.click();
    is('turned on, it stays on', await until(() => allow.isChecked()));
    const notes = details.getByRole('switch', { name: `Show notifications from ${name}` });
    is('its notifications have a switch, on', await notes.isChecked());
    await notes.click();
    is('turned off, it stays off, and user scripts on', (await until(async () => !(await notes.isChecked()))) && (await allow.isChecked()));
    await pictures('notifications');
    await fire('failed', '1');
    await says("Doesn't fully work");

    const box = row.getByRole('switch');
    await box.click();
    is('off, the row is as usual', await until(async () => !(await box.isChecked()) && !(await row.innerText()).includes("Doesn't fully")));

    // 1Password starts, and can't reach its app on this computer: known by its id in the store. Last, as
    // an id that changes is an extension gone and another come.
    await fire('failed', '0');
    await box.click();
    await until(() => box.isChecked());
    await fire('id', 'aeblfdkhhhdcdjpifhhbdiojplfjncoa');
    is("one that needs its app says on its row that it doesn't fully work", await says("Doesn't fully work in Project B yet"));
    if (!(await details.isVisible())) await row.click({ button: 'right' }).then(() => s.getByRole('menuitem', { name: 'Details' }).click());
    is('and in its details why', await until(async () => (await details.innerText()).includes("Project B can't connect it to its app on this computer yet, so some of it won't work.")));
    await pictures('needs-app');
    await box.click();
    is('and off, its row is as usual too', await until(async () => !(await box.isChecked()) && !(await row.innerText()).includes("Doesn't fully")), await row.innerText());

    is('no errors', w.errors.length === 0, w.errors.join(' | '));
    await w.page.close();
    await lib.stop();
  }
  await browser.close();
  await lib.done();
})();
