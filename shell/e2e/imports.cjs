// Bringing things over from another browser on the mock engine (docs/onboarding.md): the
// import wizard, in the welcome and in Settings, from a copy of browserdata's test home: a
// Chrome of two profiles, an Opera and a Zen, forks, a Firefox and a Safari, whose folder
// has no permissions, as macOS's Full Disk Access refuses it; and a Thorium elsewhere, a
// fork no one named, whose folder is chosen. The welcome lists the browsers, each with its
// logo; Chrome shows its profiles and what to bring; Import ticks each kind as it lands,
// then says what came. Safari asks for the access, and once it is given shows its own.
// Settings' Import is the same wizard: a folder chosen is a browser, one of no browser
// says so, and a profile's extensions install from a store
// of this run's own, those no store can have left out with why.
// Run: node shell/e2e/imports.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, settle, until } = lib;

const flags = (value) => fs.writeFileSync(path.join(lib.profile, 'flags.json'), JSON.stringify(value));
const read = (name) => {
  try {
    return JSON.parse(fs.readFileSync(path.join(lib.profile, name), 'utf8'));
  } catch {
    return null;
  }
};
const folders = () => lib.bookmarks().filter((e) => e.kind === 'folder' && e.parent === '').map((e) => e.title);

// A store of this run's own for the mock engine (-store): the test extension packed as the
// mock reads a package, a CRX3 header with its id and its folder zipped, unsigned, as only
// the real engine checks a signature. So the test needs nothing fetched.
const packStore = () => {
  const store = path.join(lib.profile, '..', 'store');
  require('child_process').execFileSync('python3', ['-I', '-c', `
import io, os, struct, sys, zipfile
src, out, ext = sys.argv[1:4]
buf = io.BytesIO()
with zipfile.ZipFile(buf, 'w') as z:
    for n in sorted(os.listdir(src)):
        z.write(os.path.join(src, n), n)
key = bytes((ord(ext[2*i]) - 97) << 4 | (ord(ext[2*i+1]) - 97) for i in range(16))
header = bytes([0x82, 0xf1, 0x04, 18, 0x0a, 16]) + key
os.makedirs(os.path.join(out, 'crx'), exist_ok=True)
open(os.path.join(out, 'crx', ext + '_1.0.crx'), 'wb').write(b'Cr24' + struct.pack('<II', 3, len(header)) + header + buf.getvalue())
`, path.join(lib.root, 'tools/test-extension'), store, 'oepjjojhhaclfhmopocgmdfbeiffpheh']);
  return store;
};

// The test home, copied, with Safari locked until unlock.
const home = path.join(lib.profile, '..', 'browsers');
fs.cpSync(lib.browsers, home, { recursive: true });
// A made-up browser known only by its folder, its profiles Chrome's.
fs.cpSync(path.join(home, 'Library/Application Support/Google/Chrome'), path.join(home, 'Elsewhere/Numbat'), { recursive: true });
const safari = path.join(home, 'Library/Safari');
const lock = () => fs.chmodSync(safari, 0);
const unlock = () => fs.existsSync(safari) && fs.chmodSync(safari, 0o755);
process.on('exit', unlock);

// Back to the browsers from what came: past the profiles, for a browser of several.
const another = async (frame) => {
  await frame.getByRole('button', { name: /^(Bring another profile|Another browser)$/ }).click();
  const back = frame.getByRole('button', { name: 'Another browser', exact: true });
  await until(async () => (await back.isVisible()) || (await frame.getByRole('button', { name: /^From / }).first().isVisible()));
  if (await back.isVisible()) await back.click();
};

// What the importing list says now.
let w; // the window open now
const pictures = async (name) => {
  for (const scheme of ['light', 'dark']) {
    await w.page.emulateMedia({ colorScheme: scheme });
    await settle(w.page);
    await w.page.screenshot({ path: path.join(lib.out, `${name}-${scheme}.png`) });
  }
  await w.page.emulateMedia({ colorScheme: 'light' });
};
const said = (frame, from) => frame.getByRole('list', { name: `From ${from}` }).innerText().catch(() => '');

(async () => {
  const browser = await chromium.launch();

  // The welcome.
  flags({ showWelcome: 'on' });
  lock();
  await lib.start(['-use=pbshell', `-browsers=${home}`]);
  w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  const welcome = w.page.frameLocator('iframe.our-page[data-page="welcome"]');
  await welcome.getByRole('button', { name: 'Get started' }).click();
  check('Get started asks which browser you come from', await until(() => welcome.getByRole('heading', { name: 'Which browser do you come from?' }).isVisible()));
  const rows = welcome.getByRole('button', { name: /^From / });
  const names = () => rows.evaluateAll((b) => b.map((x) => x.getAttribute('aria-label')).join(', '));
  check('a row for each browser found, forks among them', await until(async () =>
    (await names()) === 'From Chrome, From Opera, From Firefox, From Zen, From Safari'), await names());
  check('no Continue until something is asked for: a browser, or I\'m new here', (await welcome.getByRole('button', { name: 'Continue' }).count()) === 0 && (await welcome.getByRole('button', { name: "I'm new here" }).isVisible()) && (await welcome.getByRole('button', { name: 'Another browser…' }).isVisible()));
  check('each says what it has', (await welcome.getByText('2 profiles').isVisible()) && (await welcome.getByText('Needs Full Disk Access, once').isVisible()));
  // Every browser's logo ships with us: the test home has none of the apps.
  check('each browser shows its logo', await until(async () => (await welcome.locator('img.ui-browser-icon').evaluateAll((imgs) => imgs.filter((i) => i.complete && i.naturalWidth > 0).length)) === 5));

  await welcome.getByRole('button', { name: 'From Chrome' }).click();
  check('a browser shows its profiles, the first picked', await until(() => welcome.getByRole('heading', { name: 'Chrome', exact: true }).isVisible()) &&
    (await welcome.getByRole('radio', { name: /Personal/ }).isChecked()) && (await welcome.getByText('4 bookmarks', { exact: true }).isVisible()) && (await welcome.getByText('3 pages', { exact: true }).isVisible()));
  const boxes = welcome.getByRole('group', { name: 'What to bring over from Chrome · Personal' }).getByRole('checkbox');
  check('and what to bring, all ticked but the extensions, which install things', (await boxes.count()) === 3 &&
    (await boxes.evaluateAll((b) => b.map((x) => x.checked).join())) === 'true,true,false' && (await welcome.getByRole('checkbox', { name: /Extensions/, checked: false }).count()) === 1);
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-bring.png') });
  await welcome.getByRole('button', { name: 'Bring over', exact: true }).click();
  check('Import ticks each kind as it lands, then says what came', await until(async () => {
    const t = await said(welcome, 'Chrome · Personal');
    return t.includes('4 bookmarks, 5 folders') && t.includes('under From Chrome · Personal') && t.includes('3 pages of history') && (await welcome.getByRole('heading', { name: 'Your things are here' }).isVisible());
  }), await said(welcome, 'Chrome · Personal'));
  check('the bookmarks are in From Chrome · Personal', folders().includes('From Chrome · Personal'), JSON.stringify(folders()));
  check('nothing about the import is kept', read('imports.json') === null);
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-brought.png') });

  await another(welcome);
  await welcome.getByRole('button', { name: 'From Safari' }).click();
  check('Safari shows how to give the access', await until(() => welcome.getByRole('heading', { name: "Allow Safari's things" }).isVisible()));
  check('and opens System Settings at Full Disk Access', await until(() => lib.log.includes('imports: opening System Settings at Full Disk Access')));
  check('it waits for the access', await welcome.getByRole('status').getByText('Waiting for access…').isVisible());
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-allow.png') });
  unlock();
  check('given the access, Safari shows what it holds', await until(() => welcome.getByRole('heading', { name: 'Safari', exact: true }).isVisible(), 10000) && (await welcome.getByText('4 bookmarks', { exact: true }).isVisible()) && (await welcome.getByText('2 pages', { exact: true }).isVisible()),
    lib.log.split('\n').filter((l) => l.includes('imports:')).slice(-4).join(' | '));
  await welcome.getByRole('button', { name: 'Continue' }).click();
  check('Continue goes on to the style', await until(() => welcome.getByRole('heading', { name: 'Pick your style' }).isVisible()));
  await welcome.getByRole('button', { name: 'Skip setup' }).click();
  check('the welcome logged no errors', w.errors.length === 0, w.errors.join(' | '));

  // Settings' Import: the same wizard. A folder chosen is a browser; one of no browser
  // says so.
  await lib.fire('menu', 'app.settings');
  await w.settings.locator('.nav [data-parts~="import"]').click();
  const imp = w.settings.getByRole('region', { name: 'Import' });
  check('Import lists the browsers', await until(() => imp.getByRole('button', { name: 'From Chrome' }).isVisible()));
  await lib.fire('choose', path.join(home, 'Library'));
  await imp.getByRole('button', { name: 'From another browser' }).click();
  check('a folder of no browser says so', await until(() => imp.getByRole('alert').getByText(/holds no Chrome-based or Firefox-based browser/).isVisible()));
  await lib.fire('choose', path.join(home, 'Elsewhere/Thorium/User Data'));
  await imp.getByRole('button', { name: 'From another browser' }).click();
  check('a folder chosen is the browser it holds, named after it', await until(() => imp.getByRole('heading', { name: 'Thorium', exact: true }).isVisible()));
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'settings-import.png') });
  await imp.getByRole('button', { name: 'Bring over', exact: true }).click();
  check('and its things come over', await until(async () => (await said(imp, 'Thorium · Me')).includes('1 bookmark')), await said(imp, 'Thorium · Me'));
  await another(imp);
  await imp.getByRole('button', { name: 'From Firefox' }).click();
  await imp.getByRole('checkbox', { name: /History/ }).uncheck();
  await imp.getByRole('button', { name: 'Bring over', exact: true }).click();
  check('Firefox\'s bookmarks alone come over', await until(async () => {
    const t = await said(imp, 'Firefox · default-release');
    return t.includes('2 bookmarks') && !t.includes('history');
  }), await said(imp, 'Firefox · default-release'));
  check('each into a folder of its own, after the others', JSON.stringify(folders()) === JSON.stringify(['From Chrome · Personal', 'From Thorium · Me', 'From Firefox · default-release']), JSON.stringify(folders()));
  check('Settings logged no errors', w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await lib.stop();

  // A store to install from: a profile's extensions can come too, unticked, installed by id
  // with no prompt from a store of this run's own that has the test extension and not
  // uBlock Origin Lite, which fails; those no store can have are left out, each with why.
  flags({});
  await lib.start(['-use=pbshell', '-skip-welcome', `-browsers=${home}`, `-store=${packStore()}`]);
  w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  await lib.fire('menu', 'app.settings');
  await w.settings.locator('.nav [data-parts~="import"]').click();
  const ex = w.settings.getByRole('region', { name: 'Import' });
  await ex.getByRole('button', { name: 'From Chrome' }).click();
  const ext = ex.getByRole('checkbox', { name: /Extensions/ });
  check('a profile offers its 2 extensions, unticked', await until(() => ext.isVisible()) && (await ex.getByText('2 extensions', { exact: true }).isVisible()) && !(await ext.isChecked()));
  for (const name of [/Bookmarks/, /History/]) await ex.getByRole('checkbox', { name }).uncheck();
  await ext.check();
  // While it runs, Retry and Cancel; cancelled, what didn't come says so, with Try again.
  // The mock store holds its installs here, as a store that doesn't answer.
  const hold = (on) => fetch(`${lib.base}/mock/extensions/hold`, { method: 'POST', body: new URLSearchParams({ on: on ? '1' : '0' }) });
  await hold(true);
  await ex.getByRole('button', { name: 'Bring over', exact: true }).click();
  check('a running import has Retry and Cancel', await until(() => ex.getByRole('button', { name: 'Cancel' }).isVisible()) && (await ex.getByRole('button', { name: 'Retry' }).isVisible()));
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'settings-import-running.png') });
  await ex.getByRole('button', { name: 'Cancel' }).click();
  check('Cancel stops it, and says what didn\'t come', await until(() => ex.getByRole('heading', { name: 'Cancelled importing from Chrome · Personal' }).isVisible()) && (await said(ex, 'Chrome · Personal')).includes('Not brought over'));
  await hold(false);
  await ex.getByRole('button', { name: 'Try again' }).click();
  check('the store\'s installs, one the store hasn\'t fails, and those left out say why', await until(async () => {
    const t = await said(ex, 'Chrome · Personal');
    return t.includes('1 extension installed') && t.includes('Project B test extension') && t.includes("uBlock Origin Lite didn't install") &&
      t.includes('Old Notes left out') && t.includes('Manifest V2') && t.includes('my-extension left out') && t.includes('Other Store Helper left out');
  }, 10000), await said(ex, 'Chrome · Personal'));
  check('no install prompt was left over the page', (await w.settings.getByRole('dialog').count()) === 0);
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'settings-extensions.png') });
  check('the extensions import logged no errors', w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await lib.stop();

  // With a passwords store, passwords come over too: Chrome's through the keychain (the
  // mock's gives the test home's secret), Zen's with its primary password, typed, and a
  // folder chosen whose name says nothing with the keychain item the person picks (the
  // mock's keychain lists Chrome's and Wombat's). Files a person exported come over in
  // Settings too: bookmarks and passwords.
  await lib.start(['-use=pbshell', '-skip-welcome', `-browsers=${home}`, '-password-store', '-keychain=test-safe-storage', '-keychain-items=Chrome,Wombat=another-browsers-key']);
  w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  await lib.fire('menu', 'app.settings');
  await w.settings.locator('.nav [data-parts~="import"]').click();
  const pw = w.settings.getByRole('region', { name: 'Import' });
  // Settings' page never scrolls: its content does, and in a window too short for them its
  // sections, under the search. The file rows' hidden inputs, below the fold, stay in their
  // rows; nothing stretches the page past the window, which classic scrollbars (Linux) showed
  // as a second bar.
  await until(() => pw.getByLabel('Passwords file').count());
  // Measured once the short window has reached Settings' frame: before, its page is the tall
  // window's and fits it, which says nothing.
  const doc = () => w.settings.locator('html').evaluate((e) => [e.scrollHeight, e.clientHeight]);
  const [, tall] = await doc();
  await w.page.setViewportSize({ width: 1280, height: 420 });
  check('in a short window, only Settings\' content and its sections scroll, not its page', await until(async () => { const [s, c] = await doc(); return c > 0 && c < tall && s === c; }, 10000), `${await doc()} from ${tall}`);
  const navList = w.settings.locator('.nav-list');
  const searchTop = () => w.settings.locator('.nav-search input').evaluate((e) => Math.round(e.getBoundingClientRect().top));
  const before = await searchTop();
  const scrolled = await navList.evaluate((e) => { e.scrollTop = 60; return e.scrollTop; });
  check('the sections scroll under the search, which stays put', scrolled > 0 && (await searchTop()) === before, `scrolled ${scrolled}, search at ${before} then ${await searchTop()}`);
  await w.page.screenshot({ path: path.join(lib.out, 'settings-short-window.png') });
  await navList.evaluate((e) => { e.scrollTop = 0; });
  // Opened at a section from outside, About by Check for Updates…, the list shows its row.
  await lib.fire('menu', 'app.checkUpdate');
  const current = w.settings.locator('.nav-list [aria-current]');
  const inSight = () => current.evaluate((row) => { const r = row.getBoundingClientRect(); const l = row.closest('.nav-list').getBoundingClientRect(); return (row.textContent.includes('About') && r.top >= l.top && r.bottom <= l.bottom) || `${row.textContent.trim()} ${Math.round(r.top)}-${Math.round(r.bottom)} in ${Math.round(l.top)}-${Math.round(l.bottom)}`; }).catch((e) => e.message);
  check('opened at About in a short window, the list scrolls its row into sight', await until(async () => (await inSight()) === true), await inSight());
  await w.settings.locator('[data-section="profile"]').click();
  await w.page.setViewportSize({ width: 1280, height: 800 });
  await pw.getByRole('button', { name: 'From Chrome' }).click();
  check('a profile offers its passwords, ticked', await until(() => pw.getByRole('checkbox', { name: /Passwords/ }).isChecked()) && (await pw.getByText('3 passwords. macOS asks you first').isVisible()));
  for (const name of [/Bookmarks/, /History/]) await pw.getByRole('checkbox', { name }).uncheck();
  await pw.getByRole('button', { name: 'Bring over', exact: true }).click();
  check('Chrome\'s passwords come over', await until(async () => (await said(pw, 'Chrome · Personal')).includes('3 passwords')), await said(pw, 'Chrome · Personal'));
  await another(pw);
  await pw.getByRole('button', { name: 'From Zen' }).click();
  const primary = pw.getByRole('textbox', { name: "Zen's primary password" }).or(pw.getByLabel("Zen's primary password"));
  check('Zen asks for its primary password', await until(() => primary.isVisible()));
  await primary.fill('letmein');
  await pw.getByRole('checkbox', { name: /Bookmarks/ }).uncheck();
  await pw.getByRole('checkbox', { name: /History/ }).uncheck();
  await pw.getByRole('button', { name: 'Bring over', exact: true }).click();
  check('and with it, its password comes over', await until(async () => (await said(pw, 'Zen · Default (release)')).includes('1 password')), await said(pw, 'Zen · Default (release)'));
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'settings-passwords.png') });
  await another(pw);
  await lib.fire('choose', path.join(home, 'Elsewhere/Numbat'));
  await pw.getByRole('button', { name: 'From another browser' }).click();
  check('a folder of a browser no one named is chosen', await until(() => pw.getByRole('heading', { name: 'Numbat', exact: true }).isVisible()));
  await pw.getByRole('radio', { name: /Personal/ }).check();
  for (const name of [/Bookmarks/, /History/]) await pw.getByRole('checkbox', { name }).uncheck();
  const keys = pw.getByRole('radiogroup', { name: "Numbat's key in the keychain" });
  check('its folder names no keychain item: the keychain\'s are offered, and Import waits for one', await until(() => keys.isVisible()) &&
    (await keys.getByRole('radio').count()) === 2 && (await pw.getByRole('button', { name: 'Bring over', exact: true }).isDisabled()));
  await keys.getByRole('radio', { name: 'Wombat Safe Storage' }).check();
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'settings-safe-storage.png') });
  await pw.getByRole('button', { name: 'Bring over', exact: true }).click();
  // Wombat's item is another browser's: nothing comes, the step says which item it was,
  // and the person picks another.
  check('an item that is another browser\'s brings no passwords, and the step says which it was', await until(async () => (await said(pw, 'Numbat · Personal')).includes("they didn't open with Wombat Safe Storage")) &&
    !/\d+ (passwords?|saved)/.test(await said(pw, 'Numbat · Personal')), await said(pw, 'Numbat · Personal'));
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'settings-safe-storage-wrong.png') });
  await pw.getByRole('button', { name: 'Pick another key' }).click();
  check('Pick another key goes back to the choice, which says so in place of its line, with none picked', await until(() => keys.isVisible()) &&
    (await pw.getByRole('alert').innerText()) === "The passwords didn't open with Wombat Safe Storage. Pick another and import again." &&
    (await keys.getByRole('radio', { checked: true }).count()) === 0 && (await pw.getByRole('button', { name: 'Bring over', exact: true }).isDisabled()), await pw.innerText());
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'settings-safe-storage-again.png') });
  await keys.getByRole('radio', { name: 'Chrome Safe Storage' }).check();
  await pw.getByRole('button', { name: 'Bring over', exact: true }).click();
  check('with the right one picked, its passwords open', await until(async () => (await said(pw, 'Numbat · Personal')).includes('3 saved already')), await said(pw, 'Numbat · Personal'));
  await another(pw);
  await pw.getByLabel('Passwords file').setInputFiles({ name: 'Passwords.csv', mimeType: 'text/csv', buffer: Buffer.from('Title,URL,Username,Password,Notes,OTPAuth\nnew,https://new.example.com/,nina,n3w,,\nagain,https://example.org/,bob,hunter2,,\n') });
  check('a passwords file comes over, and says to delete it', await until(async () => (await said(pw, 'Passwords.csv')).includes('1 password') && (await pw.getByText('Delete Passwords.csv now').isVisible())), await said(pw, 'Passwords.csv'));
  await pw.getByRole('button', { name: 'Import another' }).click();
  await pw.getByLabel('Bookmarks file').setInputFiles({ name: 'bookmarks.html', mimeType: 'text/html', buffer: Buffer.from('<!DOCTYPE NETSCAPE-Bookmark-file-1>\n<DL><p>\n<DT><H3>Reading</H3>\n<DL><p>\n<DT><A HREF="https://example.com/file">From a file</A>\n</DL><p>\n</DL><p>\n') });
  check('a bookmarks file comes over into its own folder', await until(async () => (await said(pw, 'bookmarks.html')).includes('1 bookmark')) && folders().includes('From bookmarks'), JSON.stringify(folders()));
  // What came over is kept: Settings' Passwords lists it, by site, with no password.
  await w.settings.locator('.nav [data-parts~="passwords"]').click();
  const kept = w.settings.locator('.row', { hasText: 'Passwords' }).first();
  check('the passwords brought over are counted on its Passwords row', await until(async () => /\b[4-9] passwords\b/.test((await kept.innerText().catch(() => '')).replace(/\s+/g, ' '))), await kept.innerText().catch(() => ''));
  await kept.getByRole('button').first().click();
  const keptList = w.settings.getByRole('region', { name: 'Passwords', exact: true });
  check('and listed on its page, the file\'s among them, with no password shown', await until(async () => (await keptList.locator('.row.login', { hasText: 'new.example.com' }).count()) === 1) &&
    (await keptList.locator('.row.login').count()) >= 4 && !(await keptList.innerText()).includes('n3w') && !(await keptList.innerText()).includes('hunter2'), await keptList.innerText().catch(() => ''));
  check('passwords and files logged no errors', w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await lib.stop();

  // A keychain with one browser's item: it is taken with nothing asked, and an import of
  // passwords alone has no line about bookmarks under its heading.
  await lib.start(['-use=pbshell', '-skip-welcome', `-browsers=${home}`, '-password-store', '-keychain=test-safe-storage', '-keychain-items=Chrome']);
  w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  await lib.fire('menu', 'app.settings');
  await w.settings.locator('.nav [data-parts~="import"]').click();
  const one = w.settings.getByRole('region', { name: 'Import' });
  await lib.fire('choose', path.join(home, 'Elsewhere/Numbat'));
  await one.getByRole('button', { name: 'From another browser' }).click();
  await until(() => one.getByRole('heading', { name: 'Numbat', exact: true }).isVisible());
  await one.getByRole('radio', { name: /Personal/ }).check();
  for (const name of [/Bookmarks/, /History/]) await one.getByRole('checkbox', { name }).uncheck();
  check('with one item in the keychain, none is asked for and Import is ready', (await one.getByRole('radiogroup', { name: "Numbat's key in the keychain" }).count()) === 0 &&
    (await one.getByRole('button', { name: 'Bring over', exact: true }).isEnabled()));
  await one.getByRole('button', { name: 'Bring over', exact: true }).click();
  // The passwords were brought in the start before, and the store is kept between starts.
  check('and its passwords open with it', await until(async () => (await said(one, 'Numbat · Personal')).includes('3 saved already')), await said(one, 'Numbat · Personal'));
  check('with no bookmarks brought, the done page has no line about them', await until(() => one.getByRole('button', { name: 'Bring another profile' }).isVisible()) &&
    !(await one.innerText()).includes('Bookmarks are on'), await one.innerText());
  await w.page.close();
  await lib.stop();

  // No browser in the home folder: the step still offers another browser's folder.
  flags({ showWelcome: 'on' });
  await lib.start(['-use=pbshell']);
  w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  const again = w.page.frameLocator('iframe.our-page[data-page="welcome"]');
  await again.getByRole('button', { name: 'Get started' }).click();
  check('with no other browser, the step offers another browser\'s folder', await until(async () => (await again.getByRole('button', { name: /^From / }).count()) === 0 && (await again.getByRole('button', { name: 'Another browser…' }).isVisible())));
  check('and the steps are six', (await again.getByRole('list', { name: 'Steps' }).getByRole('listitem').count()) === 6);
  await again.getByRole('button', { name: "I'm new here" }).click();
  check("I'm new here goes on to the style", await until(() => again.getByRole('heading', { name: 'Pick your style' }).isVisible()));
  await w.page.close();
  await lib.stop();

  // Someone who comes from Arc, on a new profile: its Spaces are listed first, ticked, and
  // come over as workspaces with what is in them. The style is on Curve, with Curve's keys;
  // How you work has no workspaces to start with, as theirs have come. Brought in Settings
  // later, a second profile's come too and change neither.
  for (const f of ['workspaces.json', 'pins.json', 'prefs.json', 'keymap.json', 'shells', 'session.json']) fs.rmSync(path.join(lib.profile, f), { recursive: true, force: true });
  await lib.start(['-use=pbshell', `-browsers=${path.join(lib.root, 'browserdata/testdata/arc')}`]);
  w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  const arc = w.page.frameLocator('iframe.our-page[data-page="welcome"]');
  await arc.getByRole('button', { name: 'Get started' }).click();
  await until(() => arc.getByRole('button', { name: 'From Arc' }).isVisible());
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-arc-which.png') });
  await arc.getByRole('button', { name: 'From Arc' }).click();
  const spacesBox = arc.getByRole('checkbox', { name: /^Spaces/ });
  check('Arc offers its Spaces, ticked, by name, with what is in them', await until(() => spacesBox.isChecked()) &&
    (await arc.getByText('Home and Work, in their colours').isVisible()) && (await arc.getByText('2 Favorites · 4 pinned tabs · 3 open tabs').isVisible()) && (await arc.getByText("2 items can't come over").isVisible()));
  // Where the dots are in the welcome's page: from its middle and its foot. The page itself
  // grows by the frame's band as the style goes to Curve, which shows it without one.
  const dots = async () => {
    const page = await w.page.locator('iframe.our-page[data-page="welcome"]').boundingBox();
    const at = await arc.getByRole('list', { name: 'Steps' }).boundingBox();
    return { x: at.x + at.width / 2 - page.x - page.width / 2, y: page.y + page.height - at.y };
  };
  // Arc has closed, and may be gone from the computer: nothing asks for it to be opened.
  const opens = /\b(open|quit|launch|start) arc\b/i;
  check('and nothing says to open Arc', !opens.test(await arc.locator('body').innerText()));
  const before2 = await dots();
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-arc-bring.png') });
  await arc.getByRole('button', { name: 'Bring over', exact: true }).click();
  check('its Spaces come over, and what can\'t is said last', await until(async () => {
    const t = await said(arc, 'Arc · Personal');
    return t.includes('2 Spaces: Home and Work') && t.includes('2 Favorites · 4 pinned tabs, 2 folders') && t.includes('3 open tabs') && t.includes('2 items left out') && t.trim().endsWith("Such as easels, notes and Arc's own pages");
  }), await said(arc, 'Arc · Personal'));
  const after2 = await dots();
  check('the dots stay where they were as Continue comes', (await arc.getByRole('button', { name: 'Continue' }).isVisible()) && Math.abs(before2.x - after2.x) < 1 && Math.abs(before2.y - after2.y) < 1, JSON.stringify([before2, after2]));
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-arc-came.png') });
  const list = () => (read('workspaces.json') || { workspaces: [] }).workspaces;
  check('they are the profile\'s workspaces, the first in Main\'s place', list().map((x) => x.name).join() === 'Home,Work' && list()[0].id === '', JSON.stringify(list()));
  await arc.getByRole('button', { name: 'Continue' }).click();
  check('the style is on Curve', await until(async () => (await arc.getByRole('radio', { name: 'Curve' }).isChecked()) && read('prefs.json')?.shell === 'arshell'));
  // Curve's keys are Curve's alone: another style has Project B's, whose Cmd+T it knows.
  await arc.getByRole('radio', { name: 'Tabs on the side' }).click();
  check('the standard style has Project B\'s keys', await until(() => read('prefs.json')?.shell === 'pbshell' && read('keymap.json')?.follows === 'project-b'), JSON.stringify(read('keymap.json')));
  await arc.getByRole('radio', { name: 'Curve' }).click();
  check('and Curve\'s come back with it', await until(() => read('prefs.json')?.shell === 'arshell' && read('keymap.json')?.follows === 'arshell'), JSON.stringify(read('keymap.json')));
  await arc.getByRole('button', { name: 'Continue' }).click();
  check('with Curve\'s keys, and no workspaces to start with', await until(async () => (await arc.getByRole('radio', { name: 'Curve', exact: true }).isChecked()) && read('keymap.json')?.follows === 'arshell') &&
    (await arc.getByRole('checkbox').count()) === 0 && (await arc.getByText('Your Spaces are here, as workspaces.').isVisible()));
  const firstKey = await arc.getByRole('list', { name: 'Keys' }).getByRole('listitem').first().innerText();
  check('New tab is the first key, Curve\'s own for it', /New tab\s*⌘T/.test(firstKey), firstKey);
  const drawn = arc.locator('.picture .window');
  check('the picture is Curve, open on their first Space, a dot for each', (await drawn.locator('.space').innerText()).trim() === 'Home' && (await drawn.locator('.dots b').count()) === 2 &&
    (await arc.getByText('All workspaces').count()) === 0);
  const card = await arc.locator('.picture .spaces .item').allInnerTexts();
  check('and a card names their Spaces', card.map((t) => t.trim()).join() === 'Home,Work', JSON.stringify(card));
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-arc-work.png') });
  // Firefox's keys, once picked, stay whatever the style.
  const follows = (name) => until(() => read('keymap.json')?.follows === name);
  const style = async (name, shell) => {
    await arc.getByRole('radio', { name }).click();
    return until(() => read('prefs.json')?.shell === shell);
  };
  await arc.getByRole('radio', { name: 'Like Firefox' }).click();
  await follows('firefox');
  await arc.getByRole('button', { name: 'Back' }).click();
  await style('Tabs on the side', 'pbshell');
  await settle(w.page);
  const left = read('keymap.json')?.follows;
  await style('Curve', 'arshell');
  await settle(w.page);
  check('Like Firefox stays through another style and back', left === 'firefox' && read('keymap.json')?.follows === 'firefox', JSON.stringify([left, read('keymap.json')]));
  await arc.getByRole('button', { name: 'Continue' }).click();
  await arc.getByRole('radio', { name: 'Curve', exact: true }).click();
  await follows('arshell');
  await arc.getByRole('button', { name: 'Continue' }).click();
  await until(() => arc.getByRole('heading', { name: 'Protection' }).isVisible());
  check('and going on makes no others', list().length === 2, JSON.stringify(list()));
  await arc.getByRole('button', { name: 'Skip setup' }).click();
  await until(async () => (await lib.regions()).shell === 'arshell');
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'arc-in-curve.png') });
  check('its folders of pinned tabs are there, one in the other', JSON.stringify(await w.ui.locator('[data-pin-folder]').allInnerTexts()) === JSON.stringify(['Trips', 'Lisbon']), JSON.stringify(await w.ui.locator('[data-pin-folder]').allInnerTexts()));
  await w.page.close();
  await lib.stop();
  fs.writeFileSync(path.join(lib.profile, 'prefs.json'), JSON.stringify({ ...read('prefs.json'), shell: 'pbshell' }));
  const arcHome = path.join(lib.profile, '..', 'arc');
  fs.cpSync(path.join(lib.root, 'browserdata/testdata/arc'), arcHome, { recursive: true });
  await lib.start(['-skip-welcome', `-browsers=${arcHome}`]);
  w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  await lib.fire('menu', 'app.settings');
  await w.settings.locator('.nav [data-parts~="import"]').click();
  const second = w.settings.getByRole('region', { name: 'Import' });
  await second.getByRole('button', { name: 'From Arc' }).click();
  await second.getByRole('radio', { name: /Studio/ }).check();
  await second.getByRole('button', { name: 'Bring over', exact: true }).click();
  check('Settings brings another profile\'s Spaces, and leaves the shell', await until(async () => (await said(second, 'Arc · Studio')).includes('1 Space: Space 1')) && list().length === 3 && read('prefs.json').shell === 'pbshell', JSON.stringify(list()));
  check('those of one Arc profile share sign-ins, the other\'s have their own', list()[1].storage === 'main' && !list()[2].storage, JSON.stringify(list()));
  // An Arc's sidebar that can't be read: one that turned so after it was listed says that
  // nothing came, and listed so it offers no Spaces and says why.
  const sidebar = path.join(arcHome, 'Library/Application Support/Arc/StorableSidebar.json');
  const had = JSON.stringify([list(), read('pins.json')]);
  await second.getByRole('button', { name: 'Bring another profile' }).click();
  await until(() => second.getByRole('checkbox', { name: /^Spaces/ }).isChecked());
  fs.writeFileSync(sidebar, fs.readFileSync(sidebar, 'utf8').replaceAll('"savedURL"', '"address"'));
  await second.getByRole('button', { name: 'Bring over', exact: true }).click();
  const why = "We couldn't read all of Arc's sidebar, so we brought none of it";
  check('an Arc\'s sidebar that can\'t be read brings nothing, and says so', await until(async () => {
    const t = await second.getByRole('list').innerText();
    return t.includes("Spaces didn't come") && t.includes(why);
  }) && (await second.getByRole('heading', { name: "Couldn't finish importing from Arc · Personal" }).isVisible()) && (await second.getByText('You will sign in').count()) === 0 && (await second.locator('.steps .problem .mark svg').count()) === 1 && JSON.stringify([list(), read('pins.json')]) === had, await second.innerText());
  await w.page.screenshot({ path: path.join(lib.out, 'arc-unread-brought.png') });
  await w.settings.locator('.nav [data-parts~="workspaces"]').click();
  await w.settings.locator('.nav [data-parts~="import"]').click();
  await second.getByRole('button', { name: 'From Arc' }).click();
  check('and listed so, offers no Spaces and says why', await until(() => second.getByText("Your Spaces and tabs can't come over: we couldn't read all of Arc's sidebar.").isVisible()) &&
    (await second.getByRole('checkbox', { name: /^Spaces/ }).count()) === 0, await second.innerText());
  await w.page.screenshot({ path: path.join(lib.out, 'arc-unread-listed.png') });
  // Arc's own export, for someone without Arc's folder: its Spaces come with everything
  // pinned, and a file that isn't written as Arc's brings nothing.
  await w.settings.locator('.nav [data-parts~="workspaces"]').click();
  await w.settings.locator('.nav [data-parts~="import"]').click();
  const picks = (text) => second.getByLabel("Arc's export").setInputFiles({ name: 'Arc Data Export.md', mimeType: 'text/markdown', buffer: Buffer.from(text) });
  const exported = '# Travel\n\n## Favorites\n- https://www.example.com/map\n- https://museum.example.org/visit/opening-hours-and-tickets?lang=en&from=map\n- arc://boosts\n\n## Plans\n- https://example.com/plan\n- https://trains.example.net/\n';
  await until(() => second.getByText('From a file').isVisible());
  const held = JSON.stringify([list(), read('pins.json')]);
  await second.getByText('From a file').scrollIntoViewIfNeeded();
  await pictures('arc-export-row');
  await picks('# Arc Data Export\n\n' + exported);
  check('a file that isn\'t Arc\'s export brings nothing, and says so', await until(() => second.getByRole('heading', { name: "Couldn't import from Arc Data Export.md" }).isVisible()) &&
    (await said(second, 'Arc Data Export.md')).includes("This doesn't look like Arc's export, so nothing was imported.") && JSON.stringify([list(), read('pins.json')]) === held, await second.innerText());
  await pictures('arc-export-unread');
  await second.getByRole('button', { name: 'Import another' }).click();
  await picks(exported);
  check('Arc\'s export brings its Spaces, everything pinned, and says what can\'t come', await until(() => second.getByRole('heading', { name: 'Imported from Arc Data Export.md' }).isVisible()) &&
    /1 Space: Travel\s+4 pinned tabs, 1 folder\s+1 item left out\s+It isn't a web page/.test(await said(second, 'Arc Data Export.md')) && (await second.getByText('All your tabs are pinned').isVisible()) &&
    !opens.test(await second.innerText()), await second.innerText());
  check('as a workspace with its own sign-ins, its pins named by their addresses', await until(() => list().some((x) => x.name === 'Travel' && !x.storage)) &&
    JSON.stringify(read('pins.json')).includes('"example.com/map"'), JSON.stringify(list()));
  await pictures('arc-export-came');
  // Deleting one of the two that share says the other keeps the sites' data.
  await w.settings.locator('.nav [data-parts~="workspaces"]').click();
  await w.settings.getByRole('button', { name: /Work/ }).last().click();
  await w.settings.getByRole('menuitem', { name: 'Delete…' }).click();
  check('deleting one that shares names the other', await until(() => w.settings.getByText('Its cookies and site data stay, as Home uses them too.').isVisible()), await w.settings.getByRole('dialog').innerText().catch(() => ''));
  check('coming from Arc logged no errors', w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await lib.stop();
  // What the export brought, in Standard's sidebar and in Curve's: a tab with no title goes
  // by its address, its end cut off when it is long.
  const travel = list().find((x) => x.name === 'Travel').id;
  for (const shell of ['pbshell', 'arshell']) {
    fs.writeFileSync(path.join(lib.profile, 'prefs.json'), JSON.stringify({ ...read('prefs.json'), shell }));
    await lib.start(['-skip-welcome']);
    w = await lib.openWindow(browser, { viewport: { width: 1000, height: 600 } });
    await until(async () => (await lib.regions()).shell === shell);
    await fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify({ t: 'newTab', workspace: travel, text: 'https://news.example.org/' }) });
    const long = w.ui.locator('.sidebar [data-pin]').filter({ hasText: 'museum.example.org' }).locator('.label, .title');
    check(`${shell}: a long address starts with its site and is cut at its end`, await until(() => long.isVisible()) &&
      (await long.evaluate((e) => e.innerText.startsWith('museum.example.org/visit') && e.scrollWidth > e.clientWidth && getComputedStyle(e).textOverflow === 'ellipsis')), await long.innerText().catch(() => ''));
    await pictures(`arc-export-${shell}`);
    check(`${shell}: the export's tabs logged no errors`, w.errors.length === 0, w.errors.join(' | '));
    await w.page.close();
    await lib.stop();
  }
  // Opened, a pin has its page's title and icon, and keeps them once its tab is closed and
  // over a restart, in either shell; one never opened has its address still, and its site's
  // letter.
  const dot = (color) => `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="7" fill="${color}"/></svg>`)}`;
  const icons = { 'www.example.com': dot('#0f8a6a'), 'museum.example.org': dot('#b3541e'), 'trains.example.net': dot('#2f5fd0') };
  const pinAt = (site) => read('pins.json').find((p) => p.url.includes(site));
  for (const shell of ['pbshell', 'arshell']) {
    fs.writeFileSync(path.join(lib.profile, 'prefs.json'), JSON.stringify({ ...read('prefs.json'), shell }));
    await lib.start(['-skip-welcome']);
    w = await lib.openWindow(browser, { viewport: { width: 1000, height: 600 } });
    await until(async () => (await lib.regions()).shell === shell);
    await fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify({ t: 'newTab', workspace: travel, text: 'https://news.example.org/' }) });
    const row = (site) => w.ui.locator(`.sidebar [data-pin="${pinAt(site).id}"]`);
    if (shell === 'pbshell') {
      for (const [site, icon] of Object.entries(icons)) {
        const opened = async () => (await lib.regions()).tabs.find((t) => t.url.includes(site));
        await row(site).first().click();
        await until(async () => (await opened())?.title === `Mock ${site}`);
        const { id } = await opened();
        await lib.fire('favicon', icon, { tab: id });
        await until(async () => (await opened()).favicon === icon);
        await fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify({ t: 'closeTab', id }) });
        await until(async () => !(await opened()));
      }
    }
    for (const [site, icon] of Object.entries(icons)) {
      const shown = async () => [await row(site).locator('.label, .title').innerText(), await row(site).locator('img').getAttribute('src')];
      check(`${shell}: ${site}'s pin keeps its page's title and icon with no tab`, await until(async () => (await shown()).join() === `Mock ${site},${icon}`), (await shown().catch((e) => [String(e)])).join());
    }
    check(`${shell}: one never opened has its address and a letter`, (await row('example.com/plan').locator('.label, .title').innerText()) === 'example.com/plan' && (await row('example.com/plan').locator('img').count()) === 0 && (await row('example.com/plan').locator('.letter').innerText()) === 'E');
    await pictures(`pins-kept-${shell}`);
    if (shell === 'pbshell') {
      await lib.fire('menu', 'view.tabsTop');
      check('and on top the strip has them too, each with a mark', await until(async () => (await w.ui.locator('.strip [data-pin] .icon > *').count()) === (await w.ui.locator('.strip [data-pin]').count()) && (await w.ui.locator('.strip [data-pin] img').count()) === 3));
      await pictures('pins-kept-strip');
      await lib.fire('menu', 'view.tabsSide');
    }
    check(`${shell}: the pins logged no errors`, w.errors.length === 0, w.errors.join(' | '));
    await w.page.close();
    await lib.stop();
  }
  await browser.close();
  await lib.done();
})();
