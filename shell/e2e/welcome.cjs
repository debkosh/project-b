// The welcome on the mock engine (docs/onboarding.md): with the flag Show the welcome at each
// start on, a start opens it over the whole window, Standard's bars hidden but for a strip at
// the top to drag the window by. A colour picked there is the profile's at once: the window,
// the page and the shell take it. Start browsing gives the window back to the shell and keeps
// that it was finished; Run setup again, in Settings, closes the app and the next
// start opens it over the whole window.
// Run: node shell/e2e/welcome.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, regions, settle, until } = lib;

const flags = (value) => fs.writeFileSync(path.join(lib.profile, 'flags.json'), JSON.stringify(value));
const welcomeTab = (r) => (r.tabs || []).find((t) => t.page === 'welcome');
const done = () => {
  try {
    return JSON.parse(fs.readFileSync(path.join(lib.profile, 'welcome.json'), 'utf8')).done;
  } catch {
    return undefined;
  }
};

// What a window's shell shows of itself: a tab, or a field to type in, as Standard's empty
// window has.
const bars = async (w) => (await w.ui.getByRole('tab').first().isVisible()) || (await w.ui.getByRole('combobox').first().isVisible());

(async () => {
  const browser = await chromium.launch();

  flags({ showWelcome: 'on' });
  await lib.start(['-use=pbshell']);
  let w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  const welcome = w.page.frameLocator('iframe.our-page[data-page="welcome"]');
  check('a start with the flag on opens the welcome, its tab the active one', await until(async () => {
    const r = await regions();
    return welcomeTab(r) && r.active === welcomeTab(r).id && r.visible.some((v) => v.tab === r.active);
  }));
  check('the shell draws no bars around it', await until(async () => !(await bars(w))));
  let r = await regions();
  check('a strip across the top drags the window', r.drag.length === 1 && r.drag[0].y === 0 && r.drag[0].h === 40 && (await regions({ x: 600, y: 20 })).hit === 'drag', JSON.stringify(r.drag));
  check('and the page has the rest of it', (await regions({ x: 600, y: 400 })).hit === 'page');
  check('welcome.json says it is not finished', done() === false, String(done()));
  await welcome.getByRole('button', { name: 'Get started' }).waitFor();
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-hello.png') });

  await welcome.getByRole('button', { name: 'Get started' }).click();
  // Which browser do you come from, the import wizard (shell/e2e/imports.cjs), then the style.
  await welcome.getByRole('heading', { name: 'Which browser do you come from?' }).waitFor();
  check('on the Mac it brings things from another browser on this Mac', await until(() => welcome.getByText('We bring your things over. Nothing leaves this Mac.').isVisible()));
  await welcome.getByRole('button', { name: "I'm new here" }).click();
  await welcome.getByRole('radio', { name: 'Blue' }).click();
  const rootOf = (name) => welcome.locator(':root').evaluate((el, n) => getComputedStyle(el).getPropertyValue(n).trim(), name);
  check('a colour picked is the window\'s and the page\'s at once', await until(async () => (await regions()).windowColor === '#5b7fd6' && (await rootOf('--frame')) === '#5b7fd6'));
  await welcome.getByRole('radio', { name: 'Tabs on top' }).click();
  check('Tabs on top is the profile\'s tab layout', await until(() => JSON.parse(fs.readFileSync(path.join(lib.profile, 'prefs.json'), 'utf8')).tabLayout === 'horizontal'));
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-style.png') });
  await welcome.getByRole('button', { name: 'Continue' }).click();

  // How you work: Personal and Work ticked, one added; the keys, Firefox's, with a few
  // shown. Continue makes the workspaces: Main becomes Personal.
  check('Continue goes on to How you work', await until(() => welcome.getByRole('heading', { name: 'How you work' }).isVisible()));
  const ticked = async (name) => welcome.getByRole('checkbox', { name, exact: true }).isChecked();
  check('Personal and Work are ticked, Reading isn\'t', (await ticked('Personal')) && (await ticked('Work')) && !(await ticked('Reading')));
  await welcome.getByRole('textbox', { name: 'Add a workspace' }).fill('Travel');
  await welcome.getByRole('textbox', { name: 'Add a workspace' }).press('Enter');
  check('one added is ticked', await until(() => ticked('Travel')));
  const keys = welcome.getByRole('list', { name: 'Keys' });
  check('Project B\'s keys are shown, Downloads on ⇧⌘J', await until(async () => (await keys.innerText()).includes('⇧⌘J')));
  await welcome.getByRole('radio', { name: 'Like Firefox' }).click();
  const keymap = () => { try { return JSON.parse(fs.readFileSync(path.join(lib.profile, 'keymap.json'), 'utf8')); } catch { return {}; } };
  check('Like Firefox makes the keymap Firefox\'s', await until(() => keymap().follows === 'firefox'), JSON.stringify(keymap()));
  check('and shows its keys: Downloads on ⌘J, page source on ⌘U', await until(async () => {
    const t = await keys.innerText();
    return t.includes('⌘J') && !t.includes('⇧⌘J') && t.includes('⌘U');
  }), await keys.innerText());
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-work.png') });
  await welcome.getByRole('button', { name: 'Continue' }).click();
  const spaces = () => { try { return JSON.parse(fs.readFileSync(path.join(lib.profile, 'workspaces.json'), 'utf8')).workspaces; } catch { return []; } };
  check('Continue makes the workspaces ticked, Main as Personal', await until(() => JSON.stringify(spaces().map((x) => x.name)) === JSON.stringify(['Personal', 'Work', 'Travel'])) && spaces()[0].id === '', JSON.stringify(spaces()));
  await welcome.getByRole('button', { name: 'Back' }).click();
  await welcome.getByRole('checkbox', { name: 'Travel', exact: true }).uncheck();
  await welcome.getByRole('button', { name: 'Continue' }).click();
  check('taken again, one no longer ticked goes', await until(() => JSON.stringify(spaces().map((x) => x.name)) === JSON.stringify(['Personal', 'Work'])), JSON.stringify(spaces()));
  // Protection (docs/blocking.md): Block ads and Warn before dangerous sites, each a switch
  // with its line, both on; one turned off is the profile's pref at once.
  const prefs = () => JSON.parse(fs.readFileSync(path.join(lib.profile, 'prefs.json'), 'utf8'));
  const blockAds = welcome.getByRole('switch', { name: 'Block ads' });
  const warn = welcome.getByRole('switch', { name: 'Warn before dangerous sites' });
  check('Protection offers Block ads and Warn before dangerous sites, both on, each with its line',
    await until(() => welcome.getByRole('heading', { name: 'Protection' }).isVisible()) && (await blockAds.isChecked()) && (await warn.isChecked()) &&
    (await welcome.getByText('Ads and trackers, from public lists kept up to date').isVisible()) && (await welcome.getByText('Malware and phishing, checked on this device; nothing is sent anywhere').isVisible()));
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-protection.png') });
  await warn.click();
  check('Warn before dangerous sites off is the profile\'s pref', await until(() => prefs().warnDangerous === false && prefs().blockAds === true));
  await warn.click();
  check('and on again', await until(() => prefs().warnDangerous === true));
  await welcome.getByRole('button', { name: 'Continue' }).click();
  // Make default browser asks the system, which the mock answers yes for.
  await welcome.getByRole('button', { name: 'Make default browser' }).click();
  check('Make default browser asks, and the page says it is the default', await until(() => welcome.getByText('This is your default browser').isVisible()));
  // On a Mac, macOS asks to let the app use its keychain key once after each update: the last
  // step says to choose Always Allow before the first time.
  check('on a Mac, the last step says to choose Always Allow when macOS asks for the key', await welcome.getByText('macOS will ask to let Project B use its key').isVisible() &&
    await welcome.getByText(/Choose Always Allow\./).isVisible());
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-done.png') });
  await welcome.getByRole('button', { name: 'Start browsing' }).click();
  check('Start browsing closes it and the shell comes back', await until(async () => !welcomeTab(await regions()) && (await bars(w))));
  check('and welcome.json says it was finished', done() === true, String(done()));
  check('it logged no errors', w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await lib.stop();

  // Finished, and the flag off: no welcome. Show the welcome again closes the app, and the
  // next start opens it over the whole window.
  flags({});
  await lib.start(['-use=pbshell']);
  w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  await until(async () => (await regions()).shell === 'pbshell');
  check('a start after it was finished opens none', !welcomeTab(await regions()));
  await lib.fire('menu', 'app.settings');
  await w.settings.locator('.nav [data-parts~="runSetup"]').click();
  await w.settings.getByRole('button', { name: 'Close the app' }).click();
  check('Run setup again, in Settings, closes the app', await until(async () => (await regions()).quit));
  check('and welcome.json says it is unfinished', done() === false, String(done()));
  await w.page.close();
  await lib.stop();
  await lib.start(['-use=pbshell']);
  w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  check('the next start opens it over the whole window', await until(async () => {
    const r = await regions();
    return welcomeTab(r) && r.active === welcomeTab(r).id && !(await bars(w));
  }));

  // The picture of the browser has the platform's window buttons: the Mac's lights at the
  // left, or Linux's own three at the right end of the top row; and New Tab's key as the
  // platform writes it.
  const picture = async (wn, platform) => {
    const at = wn.page.frameLocator('iframe.our-page[data-page="welcome"]');
    const win = at.locator('.window').first();
    await win.waitFor();
    const n = (sel) => win.locator(sel).count();
    const key = await win.locator('.vtab.new em').innerText();
    if (platform === 'mac') {
      check('on the Mac the picture has the lights and no window buttons', (await n('.lights')) === 1 && (await n('.window-buttons')) === 0);
      check('and New Tab reads ⌘T', key === '⌘T', key);
      return;
    }
    const bar = await win.locator('.bar').boundingBox();
    const buttons = win.locator('.window-buttons');
    const box = await buttons.boundingBox();
    check(`on ${platform} the picture has no lights`, (await n('.lights')) === 0);
    check('and three window buttons at the right end of the top row', (await buttons.locator('svg').count()) === 3 && box && box.x + box.width > bar.x + bar.width * 0.9, JSON.stringify({ bar, box }));
    check('and New Tab reads Ctrl+T', key === 'Ctrl+T', key);
  };
  await picture(w, 'mac');
  await w.page.close();
  await lib.stop();
  await lib.start(['-use=pbshell', '-platform=linux']);
  w = await lib.openWindow(browser, { viewport: { width: 1280, height: 800 } });
  await until(async () => welcomeTab(await regions()));
  await picture(w, 'linux');
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-linux-hello.png') });
  const lw = w.page.frameLocator('iframe.our-page[data-page="welcome"]');
  await lw.getByRole('button', { name: 'Get started' }).click();
  await lw.getByRole('heading', { name: 'Which browser do you come from?' }).waitFor();
  check('on Linux, from another browser on this computer', await until(() => lw.getByText('We bring your things over. Nothing leaves this computer.').isVisible()));
  await lw.getByRole('button', { name: "I'm new here" }).click();
  for (const [name, shot] of [['Tabs on the side', 'side'], ['Tabs on top', 'top'], ['Curve', 'arshell']]) {
    await lw.getByRole('radio', { name }).click();
    await settle(w.page);
    await w.page.screenshot({ path: path.join(lib.out, `welcome-linux-${shot}.png`) });
  }
  // No app can make itself the default browser on Linux: the last step says where the
  // desktop's settings set it, GNOME's for the mock, with no button; so does Settings.
  const set = lw.getByRole('heading', { name: "You're set" });
  for (let i = 0; i < 6 && !(await set.isVisible()); i++) {
    await lw.getByRole('button', { name: 'Continue' }).click();
    await settle(w.page);
  }
  check('on Linux, the last step says where to set the default browser', await until(() => lw.getByText('Set it in GNOME Settings, under Default Apps. Project B notices the next time it starts.').isVisible()) &&
    (await lw.getByRole('button', { name: 'Make default browser' }).count()) === 0);
  check('and says nothing of the Mac\'s keychain', (await lw.getByText('macOS will ask to let Project B use its key').count()) === 0);
  await w.page.screenshot({ path: path.join(lib.out, 'welcome-linux-done.png') });
  await lw.getByRole('button', { name: 'Start browsing' }).click();
  await lib.fire('menu', 'app.settings');
  const status = w.settings.getByRole('region', { name: 'Status' });
  check('and Settings\' card does too', await until(async () => ((await status.textContent().catch(() => '')) || '').includes('Project B isn\'t your default browser') &&
    ((await status.textContent()) || '').includes('Set it in GNOME Settings, under Default Apps. Project B notices the next time it starts.')) &&
    (await status.getByRole('button', { name: /^Make default/ }).count()) === 0, await status.textContent().catch((e) => String(e)));
  await settle(w.page);
  await w.page.screenshot({ path: path.join(lib.out, 'settings-linux-default.png') });
  // The card's × puts it away, and it stays away when Settings opens again.
  await status.getByRole('button', { name: 'Dismiss' }).click(); // does: setPref
  check('the card\'s × puts it away', await until(async () => (await status.count()) === 0));
  await w.page.reload();
  await settle(w.page);
  await w.settings.locator('.search-box').waitFor();
  check('and it stays away when Settings opens again', (await status.count()) === 0, await status.textContent().catch(() => ''));
  check('it logged no errors on Linux', w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await browser.close();
  await lib.done();
})();
