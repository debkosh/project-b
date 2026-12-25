// Folders of pinned tabs, in Curve's sidebar and the standard shell's, on the mock engine:
// a folder made from a pin's menu is named in place, holds others, closes but for the active
// tab, says Empty with nothing in it, and removed leaves its pins where it was. Rename and
// Move to Folder in a pin's menu, and a folder's; all of it kept across a restart. Light and dark shots.
// Run: node shell/e2e/shells/pin-folders.cjs   (from the repo root, after `npm run build`
// in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, settle, until } = lib;

const planted = ['news', 'mail', 'maps'].map((n) => ({ id: `0000000${n.length}${n}`, workspace: '', url: `https://${n}.example.com/`, title: n, favicon: '' }));

async function drive(browser, shell) {
  fs.writeFileSync(path.join(lib.profile, 'pins.json'), JSON.stringify(planted));
  await lib.start([`-use=${shell}`]);
  let w = await lib.openWindow(browser, { viewport: { width: 1000, height: 600 } });
  w.page.setDefaultTimeout(5000);
  const say = (what) => `${shell}: ${what}`;
  const row = (title) => w.ui.locator('.sidebar [data-pin], .sidebar [data-pin-folder]').filter({ hasText: title });
  const folder = (title) => w.ui.locator('.sidebar [data-pin-folder]').filter({ hasText: title });
  const item = (name) => w.ui.getByRole('menuitem', { name, exact: true });
  const box = () => w.ui.locator('.sidebar').getByRole('textbox', { name: 'Name', exact: true });
  // The rows shown: a folder's name with a slash, and an Empty. The names alone: a pin with
  // no icon has its first letter for one.
  const rows = () => w.shell().evaluate(() => [...document.querySelectorAll('.sidebar [data-pin], .sidebar [data-pin-folder], .sidebar .empty')]
    .map((e) => (e.querySelector('input')?.value ?? (e.querySelector('.label, .title') || e).innerText.trim()) + (e.dataset.pinFolder ? '/' : '')).join(' '));
  const shows = (what, want) => until(async () => (await rows()) === want).then(async (ok) => check(say(what), ok, await rows()));
  const choose = async (title, ...names) => {
    await row(title).first().click({ button: 'right' });
    for (const n of names) await item(n).click();
  };
  const left = async (title) => (await row(title).first().locator('.label, .title').boundingBox()).x;

  await shows('the pins, in no folder', 'news mail maps');
  await choose('mail', 'New Folder with This');
  check(say('a new folder takes the pin\'s place, its name ready to type over'), await until(async () => (await rows()) === 'news New Folder/ mail maps' && (await box().evaluate((e) => document.activeElement === e && e.selectionEnd - e.selectionStart === e.value.length))), await rows());
  await box().fill('Trips');
  await box().press('Enter');
  await shows('Return keeps the name', 'news Trips/ mail maps');
  check(say('what is in a folder sits further in'), (await left('mail')) > (await left('news')), `${await left('mail')} ${await left('news')}`);

  await choose('maps', 'Move to Folder', 'Trips');
  await shows('Move to Folder puts a pin in it, last', 'news Trips/ mail maps');
  await choose('Trips', 'New Folder Inside');
  await box().waitFor();
  await box().press('Escape');
  await shows('a folder inside, Escape keeping New Folder, says Empty', 'news Trips/ mail maps New Folder/ Empty');
  await choose('New Folder', 'Rename…');
  await box().fill('Lisbon');
  await box().press('Enter');
  await choose('maps', 'Move to Folder', 'Trips › Lisbon');
  await shows('a pin goes in the folder inside', 'news Trips/ mail Lisbon/ maps');
  await choose('maps', 'Rename…');
  await box().fill('City map');
  await box().press('Enter');
  await shows('a pin has the name given', 'news Trips/ mail Lisbon/ City map');
  await row('City map').click();
  check(say('and keeps it once its tab is open'), await until(async () => (await row('City map').getAttribute('data-tab')) || (await row('City map').locator('[data-tab]').count())), await rows());
  for (const scheme of ['light', 'dark']) {
    await w.page.emulateMedia({ colorScheme: scheme });
    await settle(w.page);
    await w.page.screenshot({ path: path.join(lib.out, `pin-folders-${shell}-${scheme}.png`) });
  }
  await w.page.emulateMedia({ colorScheme: 'light' });

  // The folders to move to, with a long name cut, in a submenu; Escape closes that alone.
  await choose('mail', 'Rename…');
  await box().fill('Post office opening hours, parcels and everything else');
  await box().press('Enter');
  await choose('Post office', 'Move to Folder');
  await item('Trips › Lisbon').waitFor();
  for (const scheme of ['light', 'dark']) {
    await w.page.emulateMedia({ colorScheme: scheme });
    await settle(w.page);
    await w.page.screenshot({ path: path.join(lib.out, `pin-folders-${shell}-move-${scheme}.png`) });
  }
  await w.page.emulateMedia({ colorScheme: 'light' });
  await w.page.keyboard.press('Escape');
  check(say('Escape closes the folders alone'), await until(async () => (await item('Rename…').isVisible()) && !(await item('Trips › Lisbon').isVisible())));
  if (shell === 'arshell') {
    const [menu, sub] = [w.ui.getByRole('menu').first(), w.ui.getByRole('menu', { name: 'Move to Folder', exact: true })];
    await item('Move to Folder').press('ArrowRight');
    await item('Trips › Lisbon').waitFor();
    const beside = async () => [await menu.boundingBox(), await sub.boundingBox()];
    // The two share the pixel of their borders.
    let [m, s] = await beside();
    check(say('the folders open at the menu\'s right'), s.x === m.x + m.width - 1, `${m.x}+${m.width} ${s.x}`);
    await w.page.keyboard.press('ArrowLeft');
    check(say('Left closes them, the menu staying'), await until(async () => (await sub.count()) === 0 && (await item('Move to Folder').evaluate((e) => e === document.activeElement))));
    await w.page.keyboard.press('Escape');

    // The sidebar at its widest in a narrow window leaves no room at the right.
    const edge = await w.ui.getByRole('separator', { name: 'Resize sidebar' }).boundingBox();
    await w.page.mouse.move(edge.x + 1, 300);
    await w.page.mouse.move(edge.x + 2, 300);
    await w.page.mouse.down();
    await w.page.mouse.move(edge.x + 300, 300, { steps: 4 });
    await w.page.mouse.up();
    await w.page.setViewportSize({ width: 660, height: 600 });
    await settle(w.page);
    const pin = await row('Post office').first().boundingBox();
    await w.page.mouse.click(pin.x + pin.width - 60, pin.y + pin.height / 2, { button: 'right' });
    await item('Move to Folder').click();
    await item('Trips › Lisbon').waitFor();
    [m, s] = await beside();
    check(say('with no room there, at its left'), s.x >= 8 && s.x + s.width === m.x + 1, `${s.x}+${s.width} ${m.x}`);
    await w.page.screenshot({ path: path.join(lib.out, 'pin-folders-arshell-move-left.png') });
    await w.page.keyboard.press('Escape');
    await w.page.setViewportSize({ width: 1000, height: 600 });
  }
  await w.page.keyboard.press('Escape');
  check(say('a second Escape closes it'), await until(async () => (await w.ui.getByRole('menu').count()) === 0));
  await choose('Post office', 'Rename…');
  await box().fill('mail');
  await box().press('Enter');
  await shows('named again', 'news Trips/ mail Lisbon/ City map');

  await folder('Trips').click();
  await shows('closed, a folder still shows the active tab in it', 'news Trips/ City map');
  await w.page.close();
  await lib.stop();
  await lib.start([`-use=${shell}`]);
  w = await lib.openWindow(browser, { viewport: { width: 1000, height: 600 } });
  w.page.setDefaultTimeout(5000);
  await shows('a restart keeps the folder closed, its tab not open', 'news Trips/');
  await w.page.keyboard.press('Escape');
  await folder('Trips').click();
  await shows('a press opens it, all as it was', 'news Trips/ mail Lisbon/ City map');
  await choose('City map', 'Move to Folder', 'Top Level');
  await shows('Top Level takes a pin out', 'news Trips/ mail Lisbon/ Empty City map');
  await choose('Lisbon', 'Move to Folder', 'Top Level');
  await shows('and a folder', 'news Trips/ mail City map Lisbon/ Empty');
  await choose('Lisbon', 'Move to Folder', 'Trips');
  await shows('a folder goes into another from its menu', 'news Trips/ mail Lisbon/ Empty City map');
  await row('Trips').first().click({ button: 'right' });
  await item('New Folder Inside').waitFor();
  check(say('one with no folder to go into but its own doesn\'t offer it'), (await item('Move to Folder').count()) === 0);
  await w.page.keyboard.press('Escape');
  await item('New Folder Inside').waitFor({ state: 'detached' });
  await choose('Trips', 'Remove Folder');
  await shows('Remove Folder leaves what was in it in its place', 'news mail Lisbon/ Empty City map');
  check(say('no errors in the pages'), w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await lib.stop();
}

(async () => {
  const browser = await chromium.launch();
  for (const shell of ['arshell', 'pbshell']) await drive(browser, shell);
  await browser.close();
  await lib.done();
})();
