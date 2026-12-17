// Sites installed as apps (docs/web-apps.md), on the mock: the question in each desktop shell,
// with the site's icon and with one drawn when it doesn't load; the tab going on in the app's
// own window; that window's bar, on the app's site and on another's, its Downloads button and
// its menu; removing; and Settings, Apps. On Android, in each web shell, an app's page in the one
// window: no bars, Back, its links, its icon and Project B's. On Linux the desktop may refuse.
// Pictures of each, light and dark, for ux.

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');

const { check, fire, regions, settle, until } = lib;
const site = 'https://recipes.example/';

// still returns once what is sliding in has come to rest, as a phone's sheet does; an
// animation that never ends is left after a second.
const still = (page) =>
  Promise.all(page.frames().map((f) => f.evaluate(() =>
    Promise.race([Promise.allSettled(document.getAnimations().map((a) => a.finished)).then(() => {}), new Promise((r) => setTimeout(r, 1000))])).catch(() => {})));

async function shots(page, what) {
  await still(page);
  for (const scheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: scheme });
    await settle(page);
    await page.screenshot({ path: path.join(lib.out, `web-apps-${what}-${scheme}.png`) });
  }
  await page.emulateMedia({ colorScheme: 'light' });
}

// The icon the site has: a white plate on orange, 512px.
const drawIcon = (page) =>
  page.evaluate(() => {
    const c = document.createElement('canvas');
    c.width = c.height = 512;
    const pen = c.getContext('2d');
    pen.fillStyle = '#c2410c';
    pen.fillRect(0, 0, 512, 512);
    pen.fillStyle = '#fff';
    pen.arc(256, 256, 130, 0, 7);
    pen.fill();
    return c.toDataURL('image/png');
  });

// A new profile's first window in shell id, its tab on the site, which offers itself.
async function offering(browser, id, icon, platform = 'mac', size = undefined) {
  for (const f of ['webapps.json', 'webapps']) fs.rmSync(path.join(lib.profile, f), { recursive: true, force: true });
  await lib.start([`-use=${id}`, `-platform=${platform}`]);
  const w = await lib.openWindow(browser, size && { viewport: size, hasTouch: true });
  await until(async () => (await regions()).active);
  const tab = (await regions()).active;
  await fire('navigate', site, { tab });
  await until(async () => {
    const t = (await regions()).tabs.find((x) => x.id === tab);
    return t?.url === site && !t.loading;
  });
  const url = icon ?? (await drawIcon(w.page));
  await fire('manifest', JSON.stringify({
    Page: site, ID: site, Name: 'Recipes', Start: site, StartGiven: true, Scope: site, Display: 'standalone', Theme: '#c2410c',
    Icons: [{ URL: url, Size: 512, Plain: true }],
  }), { tab });
  return { w, tab };
}

const question = (w, name = 'Recipes') => w.ui.getByRole('dialog', { name: `Install ${name}?` });

async function end(w, id) {
  check(`${id}: no errors in the window`, w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
}

// In the question: the title, the name's label, its field, the site and the buttons come one
// under another, the icon left of them, all inside the card.
function apart(ask) {
  const box = (sel) => ask.querySelector(sel).getBoundingClientRect();
  const card = ask.getBoundingClientRect();
  const rows = ['.ui-dialog-title', 'label', 'input', '.where', '.ui-dialog-buttons'].map(box);
  return rows.every((r, i) => r.height > 0 && r.left >= card.left && r.right <= card.right && r.bottom <= (rows[i + 1]?.top ?? card.bottom))
    && box('.icon').right <= box('input').left;
}

// The question in one shell: it shows, Escape and Cancel take it away and install nothing.
async function asks(browser, id) {
  const { w } = await offering(browser, id);
  await fire('menu', 'app.install');
  const ask = question(w);
  check(`${id}: Install asks, with the site's icon`, (await until(() => ask.isVisible())) && (await until(async () => (await ask.locator('img.icon').count()) === 1)));
  check(`${id}: the name is in the field, selected`, await until(() => ask.getByLabel('Name').evaluate((f) => f.value === 'Recipes' && document.activeElement === f && f.selectionEnd - f.selectionStart === 7)));
  check(`${id}: with the site under it and no workspace, as there is one`, (await ask.locator('.where').innerText()) === 'recipes.example');
  // A shell's own styles can reach in: mnshell's .words, a 28px button, once held the name.
  check(`${id}: its icon, name, site and buttons are clear of each other`, await ask.evaluate(apart));
  await shots(w.page, `${id}-install`);
  await w.page.keyboard.press('Escape');
  check(`${id}: Escape takes it away`, await until(async () => (await ask.count()) === 0));
  await fire('menu', 'app.install');
  await until(() => ask.isVisible());
  await ask.getByLabel('Name').fill('  ');
  check(`${id}: with no name it can't be installed`, await ask.getByRole('button', { name: 'Install', exact: true }).isDisabled());
  await ask.getByRole('button', { name: 'Cancel' }).click();
  check(`${id}: Cancel takes it away, and nothing is installed`, (await until(async () => (await ask.count()) === 0)) && !fs.existsSync(path.join(lib.profile, 'webapps.json')));
  await end(w, id);
  await lib.stop();
}

async function theApp(browser) {
  const { w, tab } = await offering(browser, 'pbshell', 'gone:icon');
  await fire('menu', 'app.install');
  const ask = question(w);
  check('with no icon from the site, one is drawn and Install is on',
    (await until(async () => (await ask.locator('img.icon[src^="data:image/png"]').count()) === 1)) && (await ask.getByRole('button', { name: 'Install', exact: true }).isEnabled()));
  await shots(w.page, 'drawn-icon');
  await ask.getByLabel('Name').fill('My Recipes');
  await ask.getByRole('button', { name: 'Install', exact: true }).click();
  check('Install opens a window', await until(async () => (await regions()).windows.length === 2));
  const win = (await regions()).windows.find((x) => x !== 1);
  const app = await lib.openWindow(browser, { window: win, viewport: { width: 1000, height: 680 } });
  const here = () => regions({ window: win });
  check('its page is the app page, with the tab itself in it', await until(async () => (await here()).shell === 'app' && (await here()).active === tab));
  check('and the browser keeps a new tab', await until(async () => {
    const { tabs, active } = await regions();
    return tabs.length === 1 && tabs[0].id === active && active !== tab && tabs[0].url === '';
  }), JSON.stringify((await regions()).tabs));
  const bar = app.ui.locator('header.bar');
  check("the bar has the app's name and no address", (await until(() => bar.getByText('My Recipes', { exact: true }).isVisible())) && (await bar.locator('.host').count()) === 0);
  check("the window's own buttons are level with the bar's", await until(async () => {
    const own = await app.page.locator('.controls').first().boundingBox();
    const back = await bar.getByRole('button', { name: 'Back' }).boundingBox();
    return own && back && Math.abs(own.y + own.height / 2 - (back.y + back.height / 2)) <= 1;
  }));
  await shots(app.page, 'window');

  await fire('navigate', 'https://signin.example/', { tab });
  check("on another site its address is under the name", await until(async () => (await bar.locator('.host').count()) === 1 && (await bar.locator('.host').innerText()) === 'signin.example'));
  await shots(app.page, 'window-away');
  await fire('navigate', 'http://signin.example/', { tab });
  check('and Not secure is before it on http', await until(async () => (await bar.locator('.mark').count()) === 1 && (await bar.locator('.mark').innerText()).trim() === 'Not secure'));
  await shots(app.page, 'window-not-secure');
  await fire('navigate', site, { tab });
  await until(async () => (await bar.locator('.host').count()) === 0);

  const menu = app.ui.getByRole('menu', { name: 'My Recipes' });
  await bar.getByRole('button', { name: 'Menu' }).click();
  check('its menu has three items', (await until(() => menu.isVisible())) && (await menu.getByRole('menuitem').allInnerTexts()).map((s) => s.trim()).join('|') === 'Open in a tab|Site settings|Remove My Recipes…',
    (await menu.getByRole('menuitem').allInnerTexts()).join('|'));
  check('on a card of its own over the page', await menu.evaluate((m) => {
    const s = getComputedStyle(m);
    return s.backgroundColor !== 'rgba(0, 0, 0, 0)' && s.boxShadow !== 'none';
  }));
  await shots(app.page, 'window-menu');
  await app.page.keyboard.press('Escape');

  await fire('badge', JSON.stringify({ Workspace: (await here()).tabs.find((t) => t.id === tab)?.workspace ?? '', URL: site, Count: 3 }));
  check("the site's count is on the Dock icon", await until(async () => (await regions()).dockBadge === '3'), (await regions()).dockBadge);

  // Settings, Apps, in the browser's window.
  await lib.fire('menu', 'app.settings', { window: 1 });
  const settings = w.settings;
  await settings.getByRole('button', { name: /^Apps/ }).click();
  const row = settings.locator('[data-app]');
  check('Settings lists the app, with its site', (await until(() => row.isVisible())) && (await row.locator('.name').innerText()) === 'My Recipes' && (await row.locator('.secondary').innerText()) === 'recipes.example');
  await shots(w.page, 'settings');
  await row.getByRole('button', { name: 'Actions for My Recipes' }).click();
  await settings.getByRole('menuitem', { name: 'Rename…' }).click();
  await settings.getByRole('dialog', { name: 'Rename My Recipes' }).getByLabel('Name').fill('Recipes');
  await settings.getByRole('button', { name: 'Save' }).click();
  check("Rename renames it there and in its window", (await until(async () => (await row.locator('.name').innerText()) === 'Recipes')) && (await until(() => bar.getByText('Recipes', { exact: true }).isVisible())));

  await bar.getByRole('button', { name: 'Menu' }).click();
  await app.ui.getByRole('menuitem', { name: 'Remove Recipes…' }).click();
  const remove = app.ui.getByRole('alertdialog', { name: 'Remove Recipes?' });
  check('Remove asks, with one line', (await until(() => remove.isVisible())) && (await remove.locator('.words').innerText()) === 'You stay signed in to recipes.example.');
  await shots(app.page, 'window-remove');
  check("the app's window: no errors", app.errors.length === 0, app.errors.join(' | '));
  await remove.getByRole('button', { name: 'Remove', exact: true }).click();
  check('Removed, its window is gone and Settings has none',
    (await until(async () => !(await regions()).windows.includes(win))) && (await until(async () => (await row.count()) === 0)) && (await settings.getByText('No apps yet.').isVisible()));
  check('and its count with it', await until(async () => (await regions()).dockBadge === ''));
  await shots(w.page, 'settings-none');
  await app.page.close();
  await end(w, 'the browser window');
  await lib.stop();
}

// On Android an app is a page of the one window, in the phone's shell and a wide window's.
async function onAndroid(browser, id, size) {
  const { w, tab } = await offering(browser, id, undefined, 'android', size);
  const say = (what) => `Android, ${id}: ${what}`;
  const whole = async () => {
    const p = (await regions()).visible.find((x) => x.tab === tab)?.rect;
    return !!p && p.x === 0 && p.y === 0 && p.w === size.width && p.h === size.height;
  };
  const backKey = async () => {
    await settle(w.page);
    await fire('backKey');
  };
  // The installed apps as Go last saved them, none before it has.
  const apps = () => {
    const file = path.join(lib.profile, 'webapps.json');
    return fs.existsSync(file) ? JSON.parse(fs.readFileSync(file, 'utf8')).apps : [];
  };
  // The mock's window starts wide, so a phone's has Standard until its own size has settled
  // (core/app/shellpick.go). Only Mobile gives a page the window's whole width.
  check(say('its shell shows the page'), await until(async () =>
    new RegExp(`/shell/${id}/`).test(w.shell()?.url() || '') &&
    (await regions()).visible.some((p) => p.tab === tab && (id !== 'mwshell' || p.rect.w === size.width))), w.shell()?.url());
  if (id === 'mwshell') {
    await w.ui.getByRole('button', { name: 'Menu' }).tap();
    await w.ui.getByRole('menuitem', { name: 'Add to Home screen…' }).tap();
  } else await fire('menu', 'app.install');
  const ask = w.ui.getByRole('dialog', { name: 'Add Recipes to Home screen?' });
  check(say('the menu asks about the Home screen, with the icon and the name'), (await until(async () => (await ask.locator('img.icon').count()) === 1)) && (await ask.getByLabel('Name').inputValue()) === 'Recipes');
  const left = async (what) => Math.round((await what.boundingBox()).x);
  const [field, host] = [ask.getByLabel('Name'), ask.locator('.where')];
  check(say('its host is under the name, lined up with it'), (await left(field)) === (await left(host)) && (await host.boundingBox()).y > (await field.boundingBox()).y);
  check(say('and Cancel is outlined'), await ask.getByRole('button', { name: 'Cancel' }).evaluate((b) => getComputedStyle(b).borderTopWidth === '1px'));
  await shots(w.page, `${id}-android-add`);
  await ask.getByRole('button', { name: 'Add', exact: true }).tap();
  check(say('added, its page has the whole window, with no bar of ours'), await until(whole), JSON.stringify((await regions()).visible));
  check(say('and no list of tabs has it, the window a new tab of its own'), await until(async () => {
    const { tabs, active, windows } = await regions();
    return windows.length === 1 && active === tab && tabs.length === 1 && tabs[0].id !== tab;
  }), JSON.stringify((await regions()).tabs));
  check(say("Android's bars are the site's colour"), await until(async () => (await regions()).windowColor === '#c2410c'), (await regions()).windowColor);
  await shots(w.page, `${id}-android-app`);

  await fire('navigate', 'http://signin.example/', { tab });
  const bar = w.ui.locator('.app-bar');
  check(say("another site has a slim bar, its host and Not secure"), (await until(() => bar.isVisible())) && (await bar.locator('.host').innerText()) === 'signin.example' && (await bar.locator('.mark').innerText()).trim() === 'Not secure');
  await shots(w.page, `${id}-android-away`);
  await bar.getByRole('button', { name: 'Back to Recipes' }).tap(); // does: webAppReturn
  check(say("its close goes back to the app's page"), (await until(async () => (await bar.count()) === 0)) && (await until(whole)));

  // Project B's own icon, then the app's.
  await fire('icon', '');
  check(say("Project B's icon shows the browser, with its bars"), await until(async () => (await regions()).active !== tab && (await regions()).windowColor !== '#c2410c'));
  await until(() => apps().length === 1);
  const [{ id: app }] = apps();
  await fire('icon', app);
  check(say("the app's icon shows its page again"), (await until(async () => (await regions()).active === tab)) && (await until(whole)));

  // A link to a new tab opens it in the browser; Back at its start is the app again.
  await fire('open', 'https://blog.example/', { tab });
  check(say('its link opens an ordinary tab'), await until(async () => (await regions()).active !== tab && (await regions()).tabs.some((t) => t.url === 'https://blog.example/')));
  await shots(w.page, `${id}-android-link`);
  await backKey();
  check(say('Back there shows the app, and the tab stays'), (await until(async () => (await regions()).active === tab)) && (await regions()).tabs.some((t) => t.url === 'https://blog.example/'));

  // Settings, Apps: the icon is the person's to remove.
  await fire('icon', '');
  await until(async () => (await regions()).active !== tab);
  await fire('menu', 'app.settings');
  await w.settings.getByRole('button', { name: /^Apps/ }).tap();
  const row = w.settings.locator('[data-app]');
  await until(() => row.isVisible());
  await shots(w.page, `${id}-android-settings`);
  await row.getByRole('button', { name: 'Actions for Recipes' }).tap();
  await w.settings.getByRole('menuitem', { name: 'Remove…' }).tap();
  const remove = w.settings.getByRole('dialog', { name: 'Remove Recipes?' });
  check(say('Remove says the icon stays'), (await until(() => remove.isVisible())) && (await remove.locator('.stays').innerText()) === 'Its Home screen icon stays until you remove it. You stay signed in to recipes.example.', await remove.locator('.stays').innerText());
  await shots(w.page, `${id}-android-remove`);
  await remove.getByRole('button', { name: 'Remove', exact: true }).tap();
  check(say('removed, its page is gone'), (await until(async () => (await row.count()) === 0)) && !(await regions()).visible.some((p) => p.tab === tab));
  await end(w, say('the window'));
  await lib.stop();
}

// On Linux the desktop has the last word (docs/web-apps.md). It can't add the icon: the window says
// so, and nothing is installed. It can the next time: the site is.
async function onLinux(browser, id) {
  const { w } = await offering(browser, id, undefined, 'linux');
  const say = (what) => `on Linux, ${id}: ${what}`;
  const installed = () => fs.existsSync(path.join(lib.profile, 'webapps.json'));
  const ask = question(w);
  const install = async () => {
    await fire('menu', 'app.install');
    const button = ask.getByRole('button', { name: 'Install', exact: true });
    await until(() => button.isEnabled());
    await button.click();
  };
  await lib.fire('iconAnswer', 'turnedDown');
  await install();
  check(say("after the person's no to the desktop nothing more is said, and nothing is installed"),
    (await until(async () => (await ask.count()) === 0)) && (await w.ui.getByRole('alertdialog').count()) === 0 && !installed());
  await lib.fire('iconAnswer', 'refused');
  await install();
  const told = w.ui.getByRole('alertdialog', { name: 'Couldn’t install Recipes' });
  check(say("when the desktop can't add it, the window says so"), (await until(() => told.isVisible())) && /This desktop wouldn’t add it to your apps\. You can keep using it in this tab\./.test(await told.innerText()));
  check(say('with the keyboard on Close'), await until(() => told.getByRole('button', { name: 'Close' }).evaluate((b) => document.activeElement === b)));
  await shots(w.page, `${id}-refused`);
  await w.page.keyboard.press('Escape');
  check(say('Escape closes it, and nothing is installed'), (await until(async () => (await told.count()) === 0)) && !installed() && (await regions()).windows.length === 1);
  await lib.fire('iconAnswer', 'added');
  await install();
  check(say('once the desktop adds it, it is installed, in a window of its own'), (await until(async () => (await regions()).windows.length === 2)) && installed());
  await lib.fire('menu', 'app.settings', { window: 1 });
  await w.settings.getByRole('button', { name: /^Apps/ }).click();
  check(say('Settings lists it'), await until(async () => (await w.settings.locator('[data-app] .name').innerText()) === 'Recipes'));
  await end(w, say('the window'));
  await lib.stop();
}

(async () => {
  const browser = await chromium.launch();
  for (const id of ['pbshell', 'arshell', 'fxshell', 'tmshell', 'mnshell']) await asks(browser, id);
  await theApp(browser);
  await onAndroid(browser, 'mwshell', { width: 412, height: 915 });
  await onAndroid(browser, 'pbshell', { width: 1000, height: 700 });
  for (const id of ['pbshell', 'arshell']) await onLinux(browser, id);
  await browser.close();
  await lib.done();
})();
