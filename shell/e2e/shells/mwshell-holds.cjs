// What a hold, a swipe or a drag does in the Mobile shell, beyond a tap (docs/shells.md, What a
// hold gives): a hold on anything that is a page gives the link sheet with the thing's own
// rows after it; anything else, a sheet of its own rows. The tab count, the address field, a
// suggestion, the new tab page's sites, closed tabs, bookmarks and folders, a group's card and
// a workspace's chip in the switcher, the link sheet's head; a swipe up along the bar, and a
// drag down along it on top; the page's row while editing. On the mock engine, in a
// phone-sized window with a touch screen; a hold is a right click, which a phone's long press
// is to a page.
// Run: node shell/e2e/shells/mwshell-holds.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, fire, regions, until } = lib;

const id = 'mwshell';
// The test extension, as tools/pack-test-extension.py packs it into the mock store.
const packaged = path.join(lib.root, '.tools/extensions/crx/oepjjojhhaclfhmopocgmdfbeiffpheh_1.0.crx');
if (!fs.existsSync(packaged)) {
  console.error('No mock store: run tools/pack-test-extension.py first.');
  process.exit(2);
}
const W = 412;
const H = 915;

(async () => {
  fs.writeFileSync(path.join(lib.profile, 'workspaces.json'), JSON.stringify({ workspaces: [{ id: '0a1b2c3d', name: 'Work', color: '#3470d0' }] }));
  // Tiles, the density whose new tab and switcher these checks were written for; Compact and
  // List have their own part.
  fs.writeFileSync(path.join(lib.profile, 'prefs.json'), JSON.stringify({ density: 'tiles' }));
  await lib.start([`-use=${id}`]);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser, { viewport: { width: W, height: H }, hasTouch: true });
  const { page, ui } = w;
  page.setDefaultTimeout(5000);

  const field = ui.getByRole('textbox', { name: 'Address' });
  const tabsButton = ui.getByRole('button', { name: 'Tabs', exact: true });
  const switcher = ui.getByRole('dialog', { name: 'Tabs' });
  const linkSheet = ui.getByRole('dialog', { name: 'Link' });
  const note = ui.getByRole('status');
  const sheet = (name) => ui.getByRole('dialog', { name });
  const rowsOf = async (name) => (await sheet(name).getByRole('menuitem').allInnerTexts()).map((t) => t.trim());
  const tilesOf = () => linkSheet.locator('.tile').allInnerTexts().then((l) => l.map((t) => t.trim()));
  const active = async () => {
    const r = await regions();
    return r.tabs.find((t) => t.id === r.active);
  };
  const tabCount = (n) => until(async () => (await regions()).tabs.length === n);
  const inField = () => w.shell().evaluate(() => document.hasFocus() && document.activeElement?.getAttribute('aria-label') === 'Address');
  const newTabPage = () => ui.getByRole('region', { name: 'New tab' });
  const visit = async (text, url) => {
    await field.tap();
    await page.keyboard.press('ControlOrMeta+A');
    await page.keyboard.type(text);
    await page.keyboard.press('Enter');
    return until(async () => {
      const t = await active();
      return t.url === url && !t.loading;
    });
  };
  // What the shell sends Go, from here on.
  await w.shell().evaluate(() => {
    const send = window.chrome.send;
    window.sent = [];
    window.chrome.send = (channel, args) => {
      window.sent.push(JSON.parse(args[0]));
      return send.call(window.chrome, channel, args);
    };
  });
  const sentOf = (t) => w.shell().evaluate((t) => window.sent.filter((m) => m.t === t), t);
  const { controls: controlSelector } = await import('../../src/sdk/controls.js');
  // A picture of what shows, for the ux review and the README, in light and dark.
  const shot = async (what) => {
    const unheard = await lib.unheard(w.shell(), controlSelector);
    check(`all that is on top is there for a screen reader: ${what}`, unheard.length === 0, unheard.join(', '));
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await lib.settle(page);
      await page.screenshot({ path: path.join(lib.out, `${id}-hold-${what}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };
  const drag = async (x, y, dx, dy) => {
    await page.mouse.move(x, y);
    await page.mouse.down();
    for (let i = 1; i <= 6; i++) await page.mouse.move(x + (dx * i) / 6, y + (dy * i) / 6);
    await page.mouse.up();
  };

  check('the window loads the mobile shell', await until(async () => (await regions()).shell === id, 10000));
  await visit('example.com/one', 'https://example.com/one');
  await visit('example.com/two', 'https://example.com/two');

  // The tab count: New tab, and Close this tab; New tab in group only in a group.
  await tabsButton.click({ button: 'right' });
  check('a held tab count gives New tab and Close this tab', await until(() => sheet('Tab actions').isVisible()) &&
    JSON.stringify(await rowsOf('Tab actions')) === '["New tab","Close this tab"]', JSON.stringify(await rowsOf('Tab actions').catch(() => [])));
  await shot('count');
  check('and not the switcher', !(await switcher.isVisible()));
  await sheet('Tab actions').getByRole('menuitem', { name: 'New tab' }).tap();
  check('its New tab opens one, the address focused', await tabCount(2) && (await active()).url === '' && await until(inField));
  await tabsButton.click({ button: 'right' });
  await sheet('Tab actions').getByRole('menuitem', { name: 'Close this tab' }).tap();
  check('its Close this tab closes the one shown', await tabCount(1) && (await active()).url === 'https://example.com/two');

  // The address field at rest: Paste and go, saying what it will open, then Copy link and
  // Share; not the system's selection. With nothing copied, no Paste and go.
  const lines = async (name) => (await rowsOf(name)).map((t) => t.replace(/\s*\n\s*/g, ' | ').replace(/\u00a0/g, ' ').replace(/ \|(?= ·)/, ''));
  const rowsAre = (name, want) => until(async () => (await sheet(name).isVisible()) && JSON.stringify(await lines(name)) === JSON.stringify(want));
  await field.click({ button: 'right' });
  check('with nothing copied a held address gives Copy link and Share', await rowsAre('Address actions', ['Copy link', 'Share']), JSON.stringify(await lines('Address actions').catch(() => [])));
  await page.keyboard.press('Escape');
  await until(async () => !(await sheet('Address actions').isVisible()));
  await fire('clipboard', 'https://www.recipes.example/soup');
  await field.click({ button: 'right' });
  check('with an address copied, Paste and go first, showing it', await rowsAre('Address actions', ['Paste and go | recipes.example/soup', 'Copy link', 'Share']), JSON.stringify(await lines('Address actions').catch(() => [])));
  await shot('address');
  check('and the field isn\'t being edited', !(await inField()));
  await sheet('Address actions').getByRole('menuitem', { name: 'Copy link' }).tap();
  check('Copy link copies the page\'s address, and says so', await until(async () => (await regions()).clipboard === 'https://example.com/two') && await until(() => note.isVisible()) &&
    (await note.innerText()) === 'Link copied', (await regions()).clipboard);
  await shot('link-copied');
  await field.click({ button: 'right' });
  await sheet('Address actions').getByRole('menuitem', { name: 'Share' }).tap();
  check('Share hands it to the system\'s share sheet', await until(async () => (await regions()).sharedText === 'https://example.com/two'), (await regions()).sharedText);
  await field.click({ button: 'right' });
  await sheet('Address actions').getByRole('menuitem', { name: 'Paste and go' }).tap();
  check('Paste and go goes there in this tab', await until(async () => (await active()).url === 'https://www.recipes.example/soup' && !(await inField())) && (await regions()).tabs.length === 1, (await active()).url);
  await fire('clipboard', 'leek and\npotato soup');
  await field.click({ button: 'right' });
  check('words copied say what they search', await rowsAre('Address actions', ['Paste and go | Search DuckDuckGo: leek and potato soup', 'Copy link', 'Share']), JSON.stringify(await lines('Address actions').catch(() => [])));
  await sheet('Address actions').getByRole('menuitem', { name: 'Paste and go' }).tap();
  check('and Paste and go searches them', await until(async () => (await active()).url === 'https://duckduckgo.com/?q=leek+and+potato+soup'), (await active()).url);

  // What another app copied isn't read at the hold, which Android would tell the person of: the
  // row says no more than Paste and go, and reads it once chosen.
  await fire('clipboardTheirs', 'example.org/theirs');
  await field.click({ button: 'right' });
  check('what another app copied, Paste and go doesn\'t say', await rowsAre('Address actions', ['Paste and go', 'Copy link', 'Share']), JSON.stringify(await lines('Address actions').catch(() => [])));
  await shot('address-theirs');
  await sheet('Address actions').getByRole('menuitem', { name: 'Paste and go' }).tap();
  check('and choosing it goes there', await until(async () => (await active()).url === 'https://example.org/theirs'), (await active()).url);

  // On one of our pages and on Tabs, the held bar gives Paste and go in a new tab, then New tab.
  const bar = ui.locator('.toolbar');
  await fire('clipboard', 'example.org/pasted');
  for (const [where, show, hold] of [
    ['one of our pages', () => fire('menu', 'app.settings'), () => bar.getByText('Settings', { exact: true }).click({ button: 'right' })],
    ['Tabs', () => tabsButton.tap(), () => ui.getByRole('textbox', { name: 'Search tabs or visit a site' }).click({ button: 'right' })],
  ]) {
    await show();
    await until(() => (where === 'Tabs' ? switcher.isVisible() : bar.getByRole('button', { name: 'Close Settings' }).isVisible()));
    const before = (await regions()).tabs.length;
    await hold();
    check(`on ${where} the held bar gives Paste and go, in a new tab, and New tab`, await rowsAre('Bar actions', ['Paste and go | example.org/pasted · in a new tab', 'New tab']), JSON.stringify(await lines('Bar actions').catch(() => [])));
    await shot(where === 'Tabs' ? 'bar-tabs' : 'bar-settings');
    await sheet('Bar actions').getByRole('menuitem', { name: 'Paste and go' }).tap();
    check(`and Paste and go there opens it in a new tab, from ${where}`, await until(async () => (await regions()).tabs.length === before + 1 && (await active()).url === 'https://example.org/pasted') && !(await switcher.isVisible()), JSON.stringify(await active()));
    await lib.closeTab((await regions()).active);
    await tabCount(before);
  }
  await fire('clipboardTheirs', 'theirs.example/soup');
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  const beforeTheirs = (await regions()).tabs.length;
  await ui.getByRole('textbox', { name: 'Search tabs or visit a site' }).click({ button: 'right' });
  check('on Tabs too', await rowsAre('Bar actions', ['Paste and go', 'New tab']), JSON.stringify(await lines('Bar actions').catch(() => [])));
  await sheet('Bar actions').getByRole('menuitem', { name: 'Paste and go' }).tap();
  check('and there it opens in a new tab', await until(async () => (await regions()).tabs.length === beforeTheirs + 1 && (await active()).url === 'https://theirs.example/soup') && !(await switcher.isVisible()), JSON.stringify(await active()));
  await lib.closeTab((await regions()).active);
  await tabCount(beforeTheirs);
  await fire('clipboard', '');
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  await ui.getByRole('textbox', { name: 'Search tabs or visit a site' }).click({ button: 'right' });
  check('with nothing copied, New tab alone', await rowsAre('Bar actions', ['New tab']), JSON.stringify(await lines('Bar actions').catch(() => [])));
  await page.keyboard.press('Escape');
  check('and put away, it goes back to Tabs', await until(async () => (await switcher.isVisible()) && !(await sheet('Bar actions').isVisible())));
  await ui.getByRole('textbox', { name: 'Search tabs or visit a site' }).click({ button: 'right' });
  const beforeNew = (await regions()).tabs.length;
  await sheet('Bar actions').getByRole('menuitem', { name: 'New tab' }).tap();
  check('its New tab opens one, the address focused', await tabCount(beforeNew + 1) && await until(inField) && (await active()).url === '');
  await page.keyboard.press('Escape');
  await until(async () => !(await inField()));
  await field.click({ button: 'right' });
  await page.waitForTimeout(500);
  check('on an empty tab with nothing copied a hold gives no sheet, and no edit', !(await sheet('Address actions').isVisible()) && !(await inField()));
  await lib.closeTab((await regions()).active);
  await tabCount(beforeNew);
  for (const t of (await regions()).tabs.filter((t) => t.page)) await lib.closeTab(t.id);
  await visit('example.org/pasted', 'https://example.org/pasted');

  // A swipe up along the bar opens the switcher. As it goes the bar rises with the finger, a
  // third as fast past 40px, where it is armed: the count is pressed; back short, it isn't,
  // and let go short, nothing opens (docs/ux-guide.md, "Swipes and drags").
  const count = await tabsButton.boundingBox();
  // Where the field rests, for the tap after the swipes to wait for.
  const fieldHome = await field.boundingBox();
  const pressed = () => tabsButton.evaluate((e) => e.classList.contains('on'));
  await page.mouse.move(count.x + count.width / 2, count.y + count.height / 2);
  await page.mouse.down();
  await page.mouse.move(count.x + count.width / 2, count.y + count.height / 2 - 20);
  check('a swipe up along the bar raises it with the finger', /translateY\(-20px\)/.test((await bar.getAttribute('style')) || '') && !(await pressed()), await bar.getAttribute('style'));
  await page.mouse.move(count.x + count.width / 2, count.y + count.height / 2 - 70);
  check('past 40px it rises a third as fast and is armed: the count pressed', /translateY\(-50px\)/.test((await bar.getAttribute('style')) || '') && await pressed(), await bar.getAttribute('style'));
  await page.mouse.move(count.x + count.width / 2, count.y + count.height / 2 - 20);
  check('back short of it, the count isn\'t pressed', !(await pressed()));
  await page.mouse.up();
  check('let go short, no switcher, and the bar eases back', await until(async () => !((await bar.getAttribute('style')) || '').includes('translate')) && !(await switcher.isVisible()));
  await drag(count.x + count.width / 2, count.y + count.height / 2, 0, -120);
  check('a swipe up along the bar opens the switcher', await until(() => switcher.isVisible()));
  await page.keyboard.press('Escape');
  check('Escape closes it', await until(async () => !(await switcher.isVisible())));
  // The bar eases home from its rise: its style clears as it starts, and under load it was
  // still drawn 67px up when the tap came, so the tap missed the field and, tried again, became
  // a hold (gate-bt, 2026-12-15). Where the field is drawn, not the style, says it is home.
  check('and the bar is home, the field where it rests', await until(async () => Math.abs((await field.boundingBox()).y - fieldHome.y) < 1),
    JSON.stringify({ home: fieldHome.y, now: (await field.boundingBox()).y }));

  // The page's row while editing: a tap puts the whole address back, the caret at its end,
  // after Clear too, and so does its Edit.
  const thisPage = ui.getByRole('group', { name: 'This page' });
  const fieldNow = () => field.evaluate((el) => ({ value: el.value, start: el.selectionStart, end: el.selectionEnd }));
  const atEnd = async (url) => {
    const f = await fieldNow();
    return (await inField()) && f.value === url && f.start === url.length && f.end === url.length;
  };
  await field.tap();
  check('a tap on the field starts editing, its page\'s row shown', await until(() => thisPage.isVisible()));
  await ui.getByRole('button', { name: 'Clear' }).tap();
  await until(async () => (await fieldNow()).value === '');
  check('Cleared, the page\'s row stays', await thisPage.isVisible());
  await thisPage.locator('.whole').tap();
  check('a tap on the page\'s row puts its address back, the caret at the end', await until(() => atEnd('https://example.org/pasted')), JSON.stringify(await fieldNow()));
  await ui.getByRole('button', { name: 'Clear' }).tap();
  await until(async () => (await fieldNow()).value === '');
  await thisPage.getByRole('button', { name: 'Edit address' }).tap();
  check('and so does its Edit, after Clear', await until(() => atEnd('https://example.org/pasted')), JSON.stringify(await fieldNow()));

  // A held suggestion: the link sheet, and on a page from history Remove from history.
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.type('example.com/one');
  const suggestions = ui.getByRole('list', { name: 'Suggestions' }).getByRole('listitem');
  const fromHistory = ui.locator('.suggestions li[data-kind=history]').filter({ hasText: 'example.com/one' }).locator('.go');
  await until(async () => (await fromHistory.count()) > 0);
  await fromHistory.first().click({ button: 'right' });
  check('a held suggestion gives the link sheet: New tab, In group, Copy link, Share', await until(() => linkSheet.isVisible()) &&
    JSON.stringify(await tilesOf()) === '["New tab","In group","Copy link","Share"]', JSON.stringify(await tilesOf().catch(() => [])));
  check('then Remove from history', await linkSheet.getByRole('menuitem', { name: 'Remove from history' }).isVisible());
  await shot('suggestion');
  check('and the field lets go', !(await inField()));
  // does: forgetPage
  await linkSheet.getByRole('menuitem', { name: 'Remove from history' }).tap();
  check('Remove from history takes that page out of history', await until(async () => (await sentOf('forgetPage')).at(-1)?.url === 'https://example.com/one'));

  // The link sheet's head copies the address.
  const aLink = { link: 'https://example.com/files/press.zip', linkText: 'The press file' };
  await fire('contextMenu', JSON.stringify({ x: 40, y: 60, ...aLink }), { tab: (await regions()).active });
  await until(() => linkSheet.isVisible());
  await linkSheet.getByRole('button', { name: /^Copy / }).tap();
  check('a tap on the link sheet\'s head copies its address, says so, and closes it', await until(async () => (await regions()).clipboard === aLink.link) &&
    (await note.innerText()) === 'Link copied' && await until(async () => (await linkSheet.count()) === 0), (await regions()).clipboard);

  // The new tab page: sites, closed tabs, bookmarks and folders.
  const shellSend = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });
  const entries = lib.bookmarks;
  await fire('menu', 'bookmarks.show');
  await until(async () => (await regions()).tabs.some((t) => t.page === 'bookmarks'));
  const manager = (await regions()).tabs.find((t) => t.page === 'bookmarks').id;
  await fetch(`${lib.base}/bookmarks/send?tab=${manager}`, { method: 'POST', body: JSON.stringify({ t: 'newFolder', parent: '', title: 'Travel' }) });
  await until(() => entries().some((e) => e.kind === 'folder' && e.title === 'Travel'));
  const travel = entries().find((e) => e.kind === 'folder' && e.title === 'Travel').id;
  // And a second folder, for the first to move into.
  await fetch(`${lib.base}/bookmarks/send?tab=${manager}`, { method: 'POST', body: JSON.stringify({ t: 'newFolder', parent: '', title: 'Later' }) });
  await until(() => entries().some((e) => e.kind === 'folder' && e.title === 'Later'));
  const later = entries().find((e) => e.kind === 'folder' && e.title === 'Later').id;
  const newBookmark = async (title, url, parent = '') => {
    await shellSend({ t: 'bookmark', url, title });
    await until(() => entries().some((e) => e.url === url));
    const bid = entries().find((e) => e.url === url).id;
    await shellSend({ t: 'saveBookmark', bookmark: bid, title, parent });
    await until(() => entries().find((e) => e.id === bid).parent === parent);
  };
  await newBookmark('Hotels', 'https://hotels.example.com/', travel);
  await newBookmark('Maps', 'https://maps.example.com/', travel);
  await newBookmark('Shop', 'https://shop.example.com/');
  // The star's panel each bookmark brought: Shop's came with the folder last saved in, Travel,
  // and Shop was moved out of it, to the top; the panel follows it there and stays, as Mobile
  // has only the folders it shows. Then Escape closes it.
  const panelName = () => sheet('Bookmarked').getByRole('textbox').first().inputValue().catch(() => '');
  check('the star\'s panel stays up as its bookmark is moved out of the folder it came in', await until(async () => (await panelName()) === 'Shop'));
  await page.keyboard.press('Escape');
  await until(async () => !(await sheet('Bookmarked').isVisible()));
  await lib.closeTab(manager);
  await until(async () => !(await regions()).tabs.some((t) => t.page === 'bookmarks'));
  // A closed tab, for Recently closed.
  await fire('menu', 'tab.new');
  await tabCount(2);
  await visit('example.net/closed', 'https://example.net/closed');
  await lib.closeTab((await regions()).active);
  await tabCount(1);
  await fire('menu', 'tab.new');
  await tabCount(2);
  await until(() => newTabPage().isVisible());

  const sites = newTabPage().locator('.tiles').first().locator('.tile');
  await until(async () => (await sites.count()) > 0);
  const firstSite = (await sites.first().locator('.name').innerText()).trim();
  await sites.first().click({ button: 'right' });
  check('a held site gives the link sheet, then Remove', await until(() => linkSheet.isVisible()) &&
    JSON.stringify(await tilesOf()) === '["New tab","In group","Copy link","Share"]' && await linkSheet.getByRole('menuitem', { name: 'Remove', exact: true }).isVisible());
  check('and no × on the tiles', (await newTabPage().locator('.forget').count()) === 0);
  await shot('site');
  check('no note lies over a sheet: one opening takes it away', (await note.count()) === 0);
  await linkSheet.getByRole('menuitem', { name: 'Remove', exact: true }).tap();
  check('Remove takes the site out of history', await until(async () => (await sentOf('forgetSite')).length === 1 && !(await sites.locator('.name').allInnerTexts()).map((t) => t.trim()).includes(firstSite)),
    JSON.stringify(await sites.locator('.name').allInnerTexts()));

  // Recently closed is one row folded, which opens in place.
  await newTabPage().getByRole('button', { name: /^Recently closed/ }).tap();
  const closedRows = newTabPage().getByRole('group', { name: 'Recently closed' }).getByRole('button');
  await until(async () => (await closedRows.filter({ hasText: 'example.net' }).count()) === 1);
  await closedRows.filter({ hasText: 'example.net' }).click({ button: 'right' });
  check('a held closed tab gives the link sheet, then Remove from list', await until(() => linkSheet.isVisible()) &&
    await linkSheet.getByRole('menuitem', { name: 'Remove from list' }).isVisible());
  // does: forgetClosed
  await linkSheet.getByRole('menuitem', { name: 'Remove from list' }).tap();
  check('Remove from list takes it from Recently closed', await until(async () => (await closedRows.filter({ hasText: 'example.net' }).count()) === 0));

  const markTiles = newTabPage().getByRole('list', { name: 'Bookmarks' }).locator(':scope > li > .tile');
  await markTiles.filter({ hasText: 'Shop' }).click({ button: 'right' });
  check('a held bookmark gives the link sheet, then Edit bookmark and Delete', await until(() => linkSheet.isVisible()) &&
    JSON.stringify((await linkSheet.locator('.row').allInnerTexts()).map((t) => t.trim()).filter((t) => !t.startsWith('Open in'))) === '["Edit bookmark","Delete"]',
    JSON.stringify(await linkSheet.locator('.row').allInnerTexts()));
  await linkSheet.getByRole('menuitem', { name: 'Edit bookmark' }).tap();
  check('Edit bookmark opens the bookmark\'s panel', await until(() => sheet('Edit bookmark').isVisible()) && (await sheet('Edit bookmark').getByRole('textbox', { name: 'Name' }).inputValue()) === 'Shop');
  await page.keyboard.press('Escape');
  await until(async () => !(await sheet('Edit bookmark').isVisible()));
  await markTiles.filter({ hasText: 'Shop' }).click({ button: 'right' });
  await linkSheet.getByRole('menuitem', { name: 'Delete' }).tap();
  check('Delete takes the bookmark away', await until(() => !entries().some((e) => e.url === 'https://shop.example.com/')));

  await markTiles.filter({ hasText: 'Travel' }).click({ button: 'right' });
  check('a held folder gives Open all, Open all in a group, Rename, Move to… and Delete', await until(() => sheet('Folder actions').isVisible()) &&
    JSON.stringify(await rowsOf('Folder actions')) === '["Open all","Open all in a group","Rename","Move to…","Delete"]', JSON.stringify(await rowsOf('Folder actions').catch(() => [])));
  await shot('folder');
  await sheet('Folder actions').getByRole('menuitem', { name: 'Rename' }).tap();
  const nameField = sheet('Folder actions').getByRole('textbox');
  await until(() => nameField.isVisible());
  await nameField.fill('Trips');
  // does: renameBookmark
  await sheet('Folder actions').getByRole('button', { name: 'Save' }).tap();
  check('Rename names the folder anew', await until(() => entries().find((e) => e.id === travel)?.title === 'Trips'));
  // Move to…: the folders it can go into, the one it is in chosen, without itself and those
  // it holds.
  await markTiles.filter({ hasText: 'Trips' }).click({ button: 'right' });
  await until(() => sheet('Folder actions').isVisible());
  await sheet('Folder actions').getByRole('menuitem', { name: 'Move to…' }).tap();
  const moveSheet = sheet('Move “Trips” to');
  const moveButton = moveSheet.getByRole('button', { name: 'Move', exact: true });
  const places = moveSheet.getByRole('radio');
  const placesNow = async () => Promise.all((await places.all()).map(async (r) => `${(await r.locator('.title').innerText()).trim()}${(await r.getAttribute('aria-checked')) === 'true' ? ' ✓' : ''}`));
  check('Move to… lists the folders it can go into, the one it is in chosen, and not itself', await until(() => moveSheet.isVisible()) &&
    JSON.stringify(await placesNow()) === '["Bookmarks ✓","Later"]', JSON.stringify(await placesNow().catch(() => [])));
  check('Move waits for a folder other than the one it is in', await moveButton.isDisabled());
  await places.filter({ hasText: 'Later' }).tap();
  check('the folder chosen has its tick, and Move is ready', JSON.stringify(await placesNow()) === '["Bookmarks","Later ✓"]' &&
    (await places.filter({ hasText: 'Later' }).locator('.tick').count()) === 1 && (await places.locator('.tick').count()) === 1 && await moveButton.isEnabled(), JSON.stringify(await placesNow()));
  // Cancel and Move are the sheet's foot (Sheet.svelte): whole, inside the sheet, under the
  // folders, which alone scroll. Measured once the sheet's rise has ended, in the frame after:
  // mid-rise the whole sheet, Move with it, sits lower, its foot below the window.
  const boxes = await moveSheet.evaluate(async (el) => {
    await Promise.all(el.getAnimations({ subtree: true }).map((a) => a.finished));
    await new Promise(requestAnimationFrame);
    const r = (n) => { const b = n.getBoundingClientRect(); return { top: b.top, bottom: b.bottom, height: b.height }; };
    return { sheet: r(el), move: r(el.querySelector('.foot button.primary')), body: r(el.querySelector('.body')), inBody: !!el.querySelector('.body button.primary'), window: innerHeight };
  });
  check('Move is whole and inside the sheet, at its foot under the folders', !boxes.inBody && boxes.move.height >= 48 && boxes.move.top >= boxes.body.bottom &&
    boxes.move.bottom <= boxes.sheet.bottom && boxes.sheet.bottom <= boxes.window, JSON.stringify(boxes));
  await shot('folder-move');
  // does: moveBookmark
  await moveButton.tap();
  check('Move puts the folder in the one chosen', await until(() => entries().find((e) => e.id === travel)?.parent === later) && await until(async () => !(await moveSheet.isVisible())));
  await until(async () => (await markTiles.filter({ hasText: 'Trips' }).count()) === 0);
  await markTiles.filter({ hasText: 'Later' }).click({ button: 'right' });
  check('a folder with nowhere else to go, the others being inside it, has no Move to…', await until(() => sheet('Folder actions').isVisible()) &&
    JSON.stringify(await rowsOf('Folder actions')) === '["Rename","Delete"]', JSON.stringify(await rowsOf('Folder actions').catch(() => [])));
  await page.keyboard.press('Escape');
  await until(async () => !(await sheet('Folder actions').isVisible()));
  // Back to the top, and Later gone, for the checks that follow.
  await shellSend({ t: 'moveBookmark', bookmark: travel, parent: '' });
  await until(() => entries().find((e) => e.id === travel)?.parent === '');
  await shellSend({ t: 'removeBookmark', bookmark: later });
  await until(() => !entries().some((e) => e.id === later));
  await until(async () => (await markTiles.filter({ hasText: 'Trips' }).count()) === 1);
  await markTiles.filter({ hasText: 'Trips' }).click({ button: 'right' });
  await sheet('Folder actions').getByRole('menuitem', { name: 'Open all', exact: true }).tap();
  check('Open all opens its bookmarks, the first here and the rest behind, in no group', await tabCount(3) &&
    await until(async () => (await active()).url === 'https://maps.example.com/' && (await regions()).tabs.at(-1).url === 'https://hotels.example.com/') &&
    (await ui.getByRole('group', { name: /^Group / }).count()) === 0, JSON.stringify([(await active()).url, (await regions()).tabs.map((t) => t.url), await ui.getByRole('group', { name: /^Group / }).count()]));
  await fire('menu', 'tab.new');
  await tabCount(4);
  await until(() => newTabPage().isVisible());
  await markTiles.filter({ hasText: 'Trips' }).click({ button: 'right' });
  await sheet('Folder actions').getByRole('menuitem', { name: 'Open all in a group' }).tap();
  const strip = ui.getByRole('group', { name: /^Group / });
  check('Open all in a group opens them in a group named after it', await tabCount(5) && await until(async () => (await strip.getAttribute('aria-label').catch(() => '')) === 'Group Trips'));
  await tabsButton.click({ button: 'right' });
  check('in a group, the held tab count gives New tab in group too', await until(() => sheet('Tab actions').isVisible()) &&
    JSON.stringify(await rowsOf('Tab actions')) === '["New tab","New tab in group","Close this tab"]', JSON.stringify(await rowsOf('Tab actions').catch(() => [])));
  await page.keyboard.press('Escape');
  await until(async () => !(await sheet('Tab actions').isVisible()));

  // The switcher's group card: lifts and swipes as a tab's card does.
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  const groupCard = switcher.locator('[data-group]');
  await groupCard.click({ button: 'right' });
  check('a held group card gives Rename, Colour, Ungroup and Close group', await until(() => sheet('Group actions').isVisible()) &&
    JSON.stringify(await rowsOf('Group actions')) === '["Rename","Colour","Ungroup","Close group"]', JSON.stringify(await rowsOf('Group actions').catch(() => [])));
  await shot('group');
  await sheet('Group actions').getByRole('menuitem', { name: 'Rename' }).tap();
  await sheet('Group actions').getByRole('textbox').fill('Holiday');
  await page.keyboard.press('Enter');
  check('its Rename names the group, and the switcher is back', await until(async () => (await switcher.isVisible()) && (await groupCard.locator('.title').textContent()) === 'Holiday'));
  const colourOf = () => groupCard.evaluate((el) => el.style.getPropertyValue('--group'));
  const before = await colourOf();
  await groupCard.click({ button: 'right' });
  await sheet('Group actions').getByRole('menuitem', { name: 'Colour' }).tap();
  const colours = sheet('Colour').getByRole('menuitem');
  check('its Colour lists the colours, the group\'s marked', await until(() => sheet('Colour').isVisible()) && (await colours.count()) > 3 &&
    (await sheet('Colour').locator('[aria-current=page]').count()) === 1);
  await shot('colour');
  await sheet('Colour').locator('.row:not([aria-current])').first().tap();
  check('and one picked colours the group', await until(async () => (await colourOf()) !== before && (await switcher.isVisible())), `${before} -> ${await colourOf()}`);

  // Dragged onto another card, the group's tabs move before that tab, together.
  const loose = switcher.locator('.card:not([data-group])').filter({ visible: true });
  // The folder was opened twice, loose and in a group, so the addresses repeat: a failure
  // says the ids, Go's order before and after, and the group's.
  const order = async () => (await regions()).tabs.map((t) => `${t.id} ${t.url}`);
  // The card's favicons are pictures, not tabs of their own: their ids are on .member.
  const grouped = () => groupCard.locator('.member').evaluateAll((l) => l.map((t) => Number(t.dataset.tab)));
  const orderBefore = await order();
  const groupBefore = await grouped();
  const firstLoose = (await regions()).tabs[0].id;
  const from = await groupCard.locator('.title').boundingBox();
  const to = await switcher.locator(`.card[data-tab="${firstLoose}"]`).boundingBox();
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.waitForTimeout(500);
  for (let i = 1; i <= 8; i++) await page.mouse.move(from.x + from.width / 2 + ((to.x - from.x) * i) / 8, from.y + from.height / 2 + ((to.y - from.y) * i) / 8);
  await page.mouse.up();
  // does: moveGroup
  check('a group card dragged onto another card moves the group before it', await until(async () => {
    const r = await regions();
    return JSON.stringify(r.tabs.slice(0, 2).map((t) => t.id).sort()) === JSON.stringify([...(await grouped())].sort());
  }), JSON.stringify({ before: orderBefore, group: groupBefore, onto: firstLoose, from, to, after: await order(), groupAfter: await grouped() }));
  check('still a group, its card now first', (await groupCard.count()) === 1 && (await loose.count()) === 3 &&
    await until(async () => (await switcher.locator('.grid > .card').filter({ visible: true }).first().getAttribute('data-group')) !== null));

  // Swiped away, it asks first, as it holds two tabs.
  // From its title: a press on one of its tabs' favicons is that tab's.
  const card = await groupCard.locator('.title').boundingBox();
  await drag(card.x + 10, card.y + card.height / 2, 300, 0);
  const confirm = ui.getByRole('alertdialog', { name: 'Close 2 tabs?' });
  check('a group card swiped away asks first for more than one tab', await until(() => confirm.isVisible()) && (await confirm.locator('h2').innerText()) === 'Close 2 tabs?');
  // A question's buttons are a finger's size, 48px or more each way.
  const smallButtons = (dialog) => dialog.getByRole('button').evaluateAll((all) => all.map((b) => b.getBoundingClientRect()).filter((r) => r.width < 48 || r.height < 48).map((r) => `${r.width}x${r.height}`));
  check('its Cancel and Close are 48px or more each way', (await smallButtons(confirm)).length === 0, JSON.stringify(await smallButtons(confirm)));
  await confirm.getByRole('button', { name: 'Cancel' }).tap();
  check('Cancel keeps it', await until(async () => (await confirm.count()) === 0) && await tabCount(5));
  await page.keyboard.press('Escape');
  await until(async () => !(await sheet('Group').isVisible()));
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  await groupCard.click({ button: 'right' });
  await sheet('Group actions').getByRole('menuitem', { name: 'Ungroup' }).tap();
  check('its Ungroup ends the group, its tabs kept', await until(async () => (await groupCard.count()) === 0) && (await regions()).tabs.length === 5);

  // A workspace chip: Rename, Colour and Workspace settings.
  await until(() => switcher.isVisible());
  const chip = switcher.getByRole('radio', { name: 'Work' });
  await chip.click({ button: 'right' });
  check('a held workspace chip gives Rename, Colour and Workspace settings', await until(() => sheet('Workspace actions').isVisible()) &&
    JSON.stringify(await rowsOf('Workspace actions')) === '["Rename","Colour","Workspace settings"]', JSON.stringify(await rowsOf('Workspace actions').catch(() => [])));
  await shot('workspace');
  check('and doesn\'t choose it', (await ui.locator('.switcher .chip', { hasText: 'Work' }).getAttribute('aria-checked')) === 'false');
  await sheet('Workspace actions').getByRole('menuitem', { name: 'Rename' }).tap();
  await sheet('Workspace actions').getByRole('textbox').fill('Office');
  await page.keyboard.press('Enter');
  const workspaces = () => JSON.parse(fs.readFileSync(path.join(lib.profile, 'workspaces.json'), 'utf8')).workspaces;
  check('its Rename names the workspace', await until(() => workspaces().some((x) => x.id === '0a1b2c3d' && x.name === 'Office')));
  await until(() => switcher.getByRole('radio', { name: 'Office' }).isVisible());
  await switcher.getByRole('radio', { name: 'Office' }).click({ button: 'right' });
  await sheet('Workspace actions').getByRole('menuitem', { name: 'Colour' }).tap();
  await sheet('Colour').locator('.row:not([aria-current])').first().tap();
  check('its Colour colours it', await until(() => workspaces().find((x) => x.id === '0a1b2c3d').color !== '#3470d0'), JSON.stringify(workspaces()));
  await until(() => switcher.isVisible());
  await switcher.getByRole('radio', { name: 'Office' }).click({ button: 'right' });
  // does: openWorkspaceSettings
  await sheet('Workspace actions').getByRole('menuitem', { name: 'Workspace settings' }).tap();
  check('its Workspace settings opens Settings', await until(async () => (await regions()).tabs.some((t) => t.page === 'settings')));
  await lib.closeTab((await regions()).tabs.find((t) => t.page === 'settings').id);
  await tabCount(5);

  // The bar on top: a drag down along it reloads, as pulling the page does.
  await shellSend({ t: 'setAddressBarPosition', text: 'top' });
  await until(async () => (await ui.locator('.toolbar.top').count()) === 1);
  await shellSend({ t: 'activateTab', id: (await regions()).tabs[0].id });
  await until(async () => (await active()).url === 'https://hotels.example.com/');
  const reloads = (await sentOf('reload')).length;
  const top = await tabsButton.boundingBox();
  // As it goes, a reload chip comes down from under the bar, its ring closing by 40px, where
  // it is armed and filled; let go short, it goes back up and nothing reloads.
  const pullChip = ui.locator('.toolbar .chip');
  await page.mouse.move(top.x + top.width / 2, top.y + top.height / 2);
  await page.mouse.down();
  await page.mouse.move(top.x + top.width / 2, top.y + top.height / 2 + 24);
  check('a drag down along the bar on top brings the reload chip down with it', !(await pullChip.evaluate((e) => e.classList.contains('gone') || e.classList.contains('armed'))));
  await page.mouse.move(top.x + top.width / 2, top.y + top.height / 2 + 60);
  check('past 40px the chip is armed', await pullChip.evaluate((e) => e.classList.contains('armed')));
  await page.mouse.move(top.x + top.width / 2, top.y + top.height / 2 + 24);
  check('back short of it, it isn\'t', !(await pullChip.evaluate((e) => e.classList.contains('armed'))));
  await page.mouse.up();
  check('let go short, it goes back up and nothing reloads', await until(() => pullChip.evaluate((e) => e.classList.contains('gone'))) && (await sentOf('reload')).length === reloads);
  await drag(top.x + top.width / 2, top.y + top.height / 2, 0, 120);
  check('with the bar on top, a drag down along it reloads', await until(async () => (await sentOf('reload')).length === reloads + 1));
  check('and opens no switcher', !(await switcher.isVisible()));

  // History on a phone: two lines a row, Clear in a ⋮, and a hold gives the held link's sheet.
  await shellSend({ t: 'setAddressBarPosition', text: 'bottom' });
  await fire('menu', 'history.show');
  const history = page.frameLocator('iframe.our-page[data-page="history"]');
  const historyRows = history.getByRole('listitem');
  await until(async () => (await historyRows.count()) > 1);
  const row = historyRows.filter({ hasText: 'hotels.example.com' }).first();
  const [titleBox, hostBox] = [await row.locator('.title').boundingBox(), await row.locator('.host').boundingBox()];
  check('a history row on a phone is two lines, the title over the host', hostBox.y >= titleBox.y + titleBox.height - 1 && titleBox.width > W / 2, JSON.stringify([titleBox, hostBox]));
  check('with Clear history in a ⋮, not beside the search', (await history.getByRole('button', { name: 'Clear history…' }).count()) === 0);
  await history.getByRole('button', { name: 'More' }).click();
  const clearSheet = history.getByRole('dialog', { name: 'Clear history' });
  check('the ⋮ has The last hour, Today and All history', await until(() => clearSheet.isVisible()) &&
    JSON.stringify(await clearSheet.getByRole('button').allInnerTexts()) === '["The last hour","Today","All history"]', JSON.stringify(await clearSheet.getByRole('button').allInnerTexts().catch(() => [])));
  await page.keyboard.press('Escape');
  await until(async () => !(await clearSheet.isVisible()));
  await page.screenshot({ path: path.join(lib.out, `${id}-history-phone.png`) });
  await row.click({ button: 'right' });
  const rowSheet = history.getByRole('dialog').filter({ hasText: 'hotels.example.com' });
  check('a held row gives New tab, Copy link and Share, then Remove', await until(() => rowSheet.isVisible()) &&
    JSON.stringify((await rowSheet.getByRole('button').allInnerTexts()).map((t) => t.trim())) === '["New tab","Copy link","Share","Remove"]',
    JSON.stringify(await rowSheet.getByRole('button').allInnerTexts().catch(() => [])));
  await page.screenshot({ path: path.join(lib.out, `${id}-history-hold.png`) });
  // does: copyLink
  await rowSheet.getByRole('button', { name: 'Copy link' }).click();
  check('its Copy link copies the address', await until(async () => (await regions()).clipboard === 'https://hotels.example.com/'), (await regions()).clipboard);
  await row.click({ button: 'right' });
  // does: shareLink
  await rowSheet.getByRole('button', { name: 'Share' }).click();
  check('its Share shares it', await until(async () => (await regions()).sharedText === 'https://hotels.example.com/'));
  await row.click({ button: 'right' });
  await rowSheet.getByRole('button', { name: 'Remove' }).click();
  check('its Remove takes it from history', await until(async () => (await historyRows.filter({ hasText: 'hotels.example.com' }).count()) === 0));
  await lib.closeTab((await regions()).active);

  // Bookmarks on a phone: New folder a button, and the empty line names the ⋮ menu.
  await fire('menu', 'bookmarks.show');
  const bookmarksPage = page.frameLocator('iframe.our-page[data-page="bookmarks"]');
  const newFolderButton = bookmarksPage.getByRole('button', { name: 'New folder' });
  check('New folder on a phone is a button, with its edge', await until(() => newFolderButton.isVisible()) &&
    (await newFolderButton.evaluate((el) => getComputedStyle(el).borderTopStyle !== 'none' && getComputedStyle(el).borderTopColor !== 'rgba(0, 0, 0, 0)')));
  const pageTab = (await regions()).active;
  for (const e of entries().filter((x) => x.parent === '')) {
    await fetch(`${lib.base}/bookmarks/send?tab=${pageTab}`, { method: 'POST', body: JSON.stringify({ t: 'removeBookmark', id: e.id }) });
  }
  check('with none, it says to bookmark a page from the ⋮ menu', await until(async () => (await bookmarksPage.locator('.empty').innerText().catch(() => '')) === 'Bookmark a page from the ⋮ menu, and it shows here.'),
    await bookmarksPage.locator('.empty').innerText().catch(() => ''));

  // A hold on Back in the menu lists the tab's history, nearest first, and a row goes
  // there in one step; a hold on Forward then lists the pages ahead.
  await lib.closeTab(pageTab);
  for (const host of ['one', 'two', 'three']) await visit(`${host}.example.com`, `https://${host}.example.com/`);
  const menuButton = ui.getByRole('button', { name: 'Menu', exact: true });
  await menuButton.tap();
  // does: listHistory
  await sheet('Menu').getByRole('button', { name: 'Back', exact: true }).click({ button: 'right' });
  const backRows = async () => rowsOf('Back history');
  check('a held Back lists the pages back, nearest first, then Show full history', await until(async () => {
    const rows = await backRows();
    return rows[0]?.startsWith('Mock two.example.com') && rows[1]?.startsWith('Mock one.example.com') && rows.at(-1) === 'Show full history';
  }), await backRows().catch(() => []));
  await shot('back-history');
  // does: goToHistory
  await sheet('Back history').getByRole('menuitem', { name: /^Mock one\.example\.com/ }).tap();
  check('its row goes there in one step', await until(async () => (await active()).url.replace(/\/$/, '') === 'https://one.example.com' && !(await active()).loading), (await active()).url);
  await menuButton.tap();
  await sheet('Menu').getByRole('button', { name: 'Forward', exact: true }).click({ button: 'right' });
  check('a held Forward lists the pages ahead, nearest first', await until(async () => {
    const rows = await rowsOf('Forward history');
    return rows[0]?.startsWith('Mock two.example.com') && rows[1]?.startsWith('Mock three.example.com');
  }), await rowsOf('Forward history').catch(() => []));
  await page.keyboard.press('Escape');

  // A big folder's Open all asks first (docs/bookmark-folders.md, Open all): Go's question,
  // in its words, and nothing opens until Open all is pressed. Every bookmark is gone by
  // here, so a new folder, Many, gets sixteen.
  await fire('menu', 'bookmarks.show');
  await until(() => newFolderButton.isVisible());
  const makerTab = (await regions()).active;
  await fetch(`${lib.base}/bookmarks/send?tab=${makerTab}`, { method: 'POST', body: JSON.stringify({ t: 'newFolder', parent: '', title: 'Many' }) });
  await until(() => entries().some((e) => e.kind === 'folder' && e.title === 'Many'));
  const many = entries().find((e) => e.kind === 'folder' && e.title === 'Many').id;
  await lib.closeTab(makerTab);
  for (let i = 1; i <= 16; i++) await newBookmark(`Stop ${i}`, `https://stops.example.com/${i}`, many);
  await until(async () => (await panelName()) === 'Stop 16'); // It comes after Go has kept the bookmark.
  await page.keyboard.press('Escape');
  await until(async () => !(await sheet('Bookmarked').isVisible()));
  await fire('menu', 'tab.new');
  await until(() => newTabPage().isVisible());
  const tabsBefore = (await regions()).tabs.length;
  await markTiles.filter({ hasText: 'Many' }).click({ button: 'right' });
  // does: openFolder
  await sheet('Folder actions').getByRole('menuitem', { name: 'Open all', exact: true }).tap();
  const askOpen = ui.getByRole('dialog', { name: 'Open 16 bookmarks?' });
  check('Open all of sixteen bookmarks asks first, in Go\'s words, and opens nothing', await until(() => askOpen.isVisible()) &&
    (await askOpen.innerText()).includes('Each opens in a new tab.') && (await regions()).tabs.length === tabsBefore, await askOpen.innerText().catch(() => ''));
  // The back key is Cancel: the window is told so, or the key would be the page's behind it.
  await lib.settle(page);
  await fire('backKey');
  check('the back key takes it away, opens nothing and stays on the page', await until(async () => (await askOpen.count()) === 0) && (await regions()).tabs.length === tabsBefore && (await active()).url === '', JSON.stringify({ asks: await askOpen.count(), tabs: (await regions()).tabs.length, tabsBefore }));
  await markTiles.filter({ hasText: 'Many' }).click({ button: 'right' });
  await sheet('Folder actions').getByRole('menuitem', { name: 'Open all', exact: true }).tap();
  await until(() => askOpen.isVisible());
  await askOpen.getByRole('button', { name: 'Cancel' }).tap();
  check('Cancel opens nothing', await until(async () => !(await askOpen.isVisible())) && (await regions()).tabs.length === tabsBefore && (await active()).url === '');
  await markTiles.filter({ hasText: 'Many' }).click({ button: 'right' });
  await sheet('Folder actions').getByRole('menuitem', { name: 'Open all in a group' }).tap();
  const askGroup = ui.getByRole('dialog', { name: 'Open 16 bookmarks in a group?' });
  check('Open all in a group of sixteen asks so', await until(() => askGroup.isVisible()) && (await askGroup.innerText()).includes('They open as a new tab group.'), await askGroup.innerText().catch(() => ''));
  check('its Cancel and Open all are 48px or more each way', (await smallButtons(askGroup)).length === 0, JSON.stringify(await smallButtons(askGroup)));
  await shot('open-all-ask');
  // does: openFolderAnswer
  await askGroup.getByRole('button', { name: 'Open all' }).tap();
  check('its Open all opens them, the first here and the rest behind, in a group named after the folder', await tabCount(tabsBefore + 15) &&
    await until(async () => (await ui.getByRole('group', { name: /^Group / }).getAttribute('aria-label').catch(() => '')) === 'Group Many'), JSON.stringify([(await regions()).tabs.length, tabsBefore]));

  check('it logged no errors', w.errors.length === 0, w.errors.join(' | '));

  // An extension's install asks in the shell too, with buttons a finger's size as well. It is
  // begun as the settings tab's Install package… begins it, and the mock engine answers its
  // file chooser with the mock store's package.
  await page.close();
  await lib.stop();
  await lib.start([`-use=${id}`]);
  const again = await lib.openWindow(browser, { viewport: { width: W, height: H }, hasTouch: true });
  again.page.setDefaultTimeout(5000);
  await fire('menu', 'app.settings');
  await until(async () => (await regions()).settings !== 0);
  await fetch(`${lib.base}/mock/extensions/fire`, { method: 'POST', body: new URLSearchParams({ kind: 'choose', extension: '', value: packaged }) });
  await fetch(`${lib.base}/settings/send?tab=${(await regions()).settings}`, { method: 'POST', body: JSON.stringify({ t: 'extensionInstallPackage' }) });
  const addAsk = again.ui.locator('.pbx-prompt');
  check('an extension\'s install asks in the shell, its Cancel and Add extension 48px or more each way', await until(() => addAsk.isVisible()) &&
    (await smallButtons(addAsk)).length === 0, JSON.stringify(await smallButtons(addAsk).catch(() => [])));
  if (await addAsk.isVisible()) await addAsk.getByRole('button', { name: 'Cancel' }).tap();
  check('Cancel answers no: the question goes', await until(async () => (await addAsk.count()) === 0));
  check('it logged no errors there either', again.errors.length === 0, again.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
