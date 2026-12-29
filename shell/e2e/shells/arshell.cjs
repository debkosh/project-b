// Curve's own tests, on the mock engine: the sidebar of the Space shown, the Command Bar,
// Favorites and Go's pins kept for the profile across a restart, folders on Go's tab
// groups, split view, Spaces as workspaces, the sidebar hidden, Not secure in the address
// field, and the card a window with no tabs shows. The contract every shell keeps is
// shell-contract.cjs's. It leaves light and dark screenshots of the window in
// build/e2e/arshell-*.png.
// Run: node shell/e2e/shells/arshell.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, fire, regions, settle, until } = lib;

(async () => {
  // A second Space: a workspace.
  fs.writeFileSync(path.join(lib.profile, 'workspaces.json'), JSON.stringify({ version: 2, workspaces: [{ id: '', name: 'Main', color: '#2e9d5b' }, { id: '0a1b2c3d', name: 'Work', color: '#3470d0' }] }));
  await lib.start(['-use=arshell']);
  const browser = await chromium.launch();
  let w = await lib.openWindow(browser);
  let { page, ui } = w;
  page.setDefaultTimeout(5000);

  const tab = (id) => ui.locator(`[role=tab][data-tab="${id}"]`);
  const bar = ui.getByRole('dialog', { name: 'Command Bar' });
  const field = ui.getByRole('combobox', { name: 'Address' });
  // Go writes these files a moment after the page shows the change, so until() reads a file
  // not yet there, or half written, as empty and asks again.
  const json = (file, empty) => {
    try { return JSON.parse(fs.readFileSync(path.join(lib.profile, ...file), 'utf8')); } catch { return empty; }
  };
  const kept = () => json(['shells', 'arshell.json'], {});
  const pins = () => json(['pins.json'], []);
  const active = async () => {
    const r = await regions();
    return r.tabs.find((t) => t.id === r.active);
  };
  const at = (url) => until(async () => {
    const t = await active();
    return t?.url === url && !t.loading && t.title !== '';
  });
  const shown = async () => (await regions()).visible.map((v) => v.tab).sort((a, b) => a - b);
  const frame = () => w.shell().evaluate(() => getComputedStyle(document.querySelector('.arshell')).getPropertyValue('--g-frame').trim());
  const menuItem = (name) => ui.getByRole('menuitem', { name: new RegExp(`^${name}`) });
  const shoot = async (name) => {
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `arshell-${name}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };
  // The Command Bar: open it as the key does, type, and Enter.
  const command = async (text, { enter = true } = {}) => {
    await fire('menu', 'arshell.commandBar');
    await field.waitFor();
    await field.fill(text);
    if (enter) await field.press('Enter');
  };

  check('comes up', await until(async () => (await regions()).shell === 'arshell' && (await regions()).visible.length === 1, 10000));
  const t1 = (await regions()).active;
  check('a new window\'s empty tab opens the Command Bar on the address', await until(() => bar.isVisible()));
  await field.fill('mail.test');
  await field.press('Enter');
  check('an address and Enter take the tab there, and the bar closes', (await at('https://mail.test')) && (await until(async () => !(await bar.isVisible()))));
  check('the Space is Main, with both Spaces at the foot', (await ui.locator('.space-head').innerText()).trim() === 'Main' && (await ui.locator('.foot .space').count()) === 2);

  // Favorites, kept for the profile.
  await fire('menu', 'arshell.favorite');
  check('Add to Favorites puts a tile at the top', await until(() => ui.getByRole('button', { name: 'Favorite Mock mail.test' }).isVisible()));
  check('and the profile keeps it', await until(() => kept().favorites?.['']?.[0]?.url === 'https://mail.test'));

  // Open Command Bar opens a new tab in the Space.
  await command('docs.test');
  check('Enter in the empty Command Bar opens a new tab there', await until(async () => (await regions()).tabs.length === 2) && (await at('https://docs.test')));
  const t2 = (await regions()).active;
  // Words look among the tabs first.
  await command('mail', { enter: false });
  check('the bar lists the open tab that matches', await until(() => ui.getByRole('option', { name: /Mock mail\.test/ }).isVisible()));
  await page.keyboard.press('Enter');
  check('and Enter switches to it', await until(async () => (await regions()).active === t1));
  await command('/zoom', { enter: false });
  check('a leading / lists actions by name, with their keys', await until(() => ui.getByRole('option', { name: /Zoom In/ }).isVisible()));
  await page.keyboard.press('Escape');
  check('Escape closes the bar', await until(async () => !(await bar.isVisible())));

  // Tab and Shift+Tab choose as the arrows do, round both ends, and the field keeps the keyboard.
  await command('/zoom', { enter: false });
  const rows = bar.getByRole('option');
  await until(async () => (await rows.count()) >= 3);
  const last = (await rows.count()) - 1;
  const chosen = () => rows.evaluateAll((all) => all.findIndex((o) => o.getAttribute('aria-selected') === 'true'));
  const pressed = async (...keys) => {
    for (const k of keys) await page.keyboard.press(k);
    return chosen();
  };
  check('Tab chooses the next line in the bar', (await chosen()) === 0 && (await pressed('Tab')) === 1 && (await pressed('Tab')) === 2, await chosen());
  check('Shift+Tab goes back, and from the first line to the last', (await pressed('Shift+Tab', 'Shift+Tab')) === 0 && (await pressed('Shift+Tab')) === last, await chosen());
  check('and Tab from the last to the first, as the arrows do', (await pressed('Tab')) === 0 && (await pressed('ArrowUp')) === last && (await pressed('ArrowDown')) === 0, await chosen());
  await field.fill('/no such thing');
  await until(async () => (await rows.count()) === 0);
  await page.keyboard.press('Tab');
  await page.keyboard.press('Shift+Tab');
  const typing = () => field.evaluate((e) => e.getRootNode().activeElement === e);
  check('with no list Tab does nothing, and the field keeps the keyboard', (await typing()) && (await field.inputValue()) === '/no such thing');

  // Close Tab closes the bar alone when it is for a new tab.
  const count = async () => (await regions()).tabs.length;
  const two = await count();
  await fire('menu', 'tab.close');
  check('Close Tab with the bar for a new tab closes only the bar', (await until(async () => !(await bar.isVisible()))) && (await count()) === two && (await regions()).active === t1, await count());
  // On a page's address it closes the tab and the bar, typed in or not.
  for (const typed of ['', 'half an addr']) {
    await command('gone.test');
    await at('https://gone.test');
    await fire('menu', 'address.focus');
    await field.waitFor();
    if (typed) await field.fill(typed);
    await fire('menu', 'tab.close');
    check(`Close Tab with the bar on a page's address closes both${typed ? ', with something typed too' : ''}`, await until(async () => (await count()) === two && !(await bar.isVisible())), await count());
    check('and no bar comes up on the next tab', !(await bar.isVisible()) && (await active()).url !== '');
  }
  // Another tab becoming the active one closes a bar opened on an address.
  await fire('menu', 'address.focus');
  await field.waitFor();
  await field.fill('half an addr');
  await fire('menu', 'tab.next');
  check('a bar on an address closes when the tab behind it changes', await until(async () => !(await bar.isVisible())));
  if ((await regions()).active !== t1) await tab(t1).click();
  await until(async () => (await regions()).active === t1);
  await shoot('command-bar-closed');

  // A favourite whose tab is open switches to it.
  await tab(t2).click();
  await ui.getByRole('button', { name: 'Favorite Mock mail.test' }).click();
  check('a Favorite switches to its open tab', await until(async () => (await regions()).active === t1 && (await regions()).tabs.length === 2));

  // An empty tab the page takes somewhere closes the bar it opened.
  await ui.getByRole('button', { name: 'New Tab' }).click();
  check('New Tab opens an empty tab with the Command Bar', await until(async () => (await regions()).tabs.length === 3 && (await bar.isVisible())));
  const empty = (await regions()).active;
  const letter = (id) => tab(id).locator('.letter').innerText();
  check('an empty tab has its label\'s letter', (await letter(empty)) === 'N', await letter(empty));
  await fire('navigate', 'https://elsewhere.test/', { tab: empty });
  check('a page that goes somewhere by itself closes the bar', await until(async () => !(await bar.isVisible())));
  await ui.getByRole('button', { name: /^Close Mock elsewhere/ }).click();
  await until(async () => (await regions()).tabs.length === 2);

  // Pinning, Go's, keeps a tab at the top of its Space, for the profile.
  await tab(t2).click();
  await until(async () => (await tab(t2).getAttribute('aria-selected')) === 'true');
  await fire('menu', 'tab.pin');
  check('Pin Tab moves it above New Tab', await until(async () => (await ui.locator('.pinned [role=tab]').count()) === 1 && (await ui.locator('.pinned [role=tab]').getAttribute('data-tab')) === String(t2)));
  check('and the profile keeps its address', pins()[0]?.url === 'https://docs.test' && pins()[0]?.workspace === '');
  check('its letter is its site\'s, not its title\'s', (await letter(t2)) === 'D', await letter(t2));

  // Folders are Go's tab groups.
  await command('one.test');
  await at('https://one.test');
  const t3 = (await regions()).active;
  check('as is a tab\'s that isn\'t pinned', await until(async () => (await letter(t3)) === 'O'), await letter(t3));
  await tab(t3).click({ button: 'right' });
  await menuItem('Add to New Folder').click();
  check('Add to New Folder makes a folder of the tab', await until(() => ui.locator('.folder').isVisible()));
  await tab(t3).click({ button: 'right' });
  await menuItem('New Tab in Folder').click();
  check('New Tab in Folder opens a tab in it', await until(async () => (await regions()).tabs.length === 4));
  const t4 = (await regions()).active;
  await field.fill('two.test');
  await field.press('Enter');
  await at('https://two.test');
  check('both tabs are in the folder', await until(async () => (await ui.locator('.folded ~ [role=tab]').count()) >= 2));
  await ui.locator('.folder').click();
  check('a closed folder still shows its active tab', await until(async () => (await tab(t4).isVisible()) && !(await tab(t3).isVisible())));
  await ui.locator('.folder').click();
  check('and opens again', await until(() => tab(t3).isVisible()));

  // Split view.
  await fire('menu', 'arshell.splitAdd');
  check('Add to Split shows two pages side by side', await until(async () => (await shown()).length === 2));
  let r = await regions();
  const [a, b] = r.visible.map((v) => v.rect).sort((x, y) => x.x - y.x);
  check('apart, on one line, the same height', a.x + a.w + 8 <= b.x + 1 && Math.abs(a.y - b.y) <= 1 && Math.abs(a.h - b.h) <= 1, JSON.stringify(r.visible));
  check('the split is one row in the sidebar', await until(async () => (await ui.locator('.split [role=tab]').count()) === 2));
  await page.frameLocator(`iframe.mock-page[data-tab="${r.active}"]`).getByRole('button', { name: 'Navigate' }).waitFor();
  await shoot('split');
  await fire('menu', 'arshell.splitRemove');
  check('Separate Split shows one page again', await until(async () => (await shown()).length === 1));
  await tab(t1).click();
  await at('https://mail.test');
  await page.frameLocator(`iframe.mock-page[data-tab="${t1}"]`).getByRole('button', { name: 'Navigate' }).waitFor();
  await shoot('home');

  // Copy Address from the menu bar or its keys, which bring no click: Go puts the address
  // on the clipboard, as the real app refuses the shell's own write.
  await fire('menu', 'tab.copyAddress');
  check('Copy Address from the menu bar puts the page\'s address on the clipboard', await until(async () => (await regions()).clipboard === (await active()).url), (await regions()).clipboard);
  check('and says it copied', await until(async () => (await ui.locator('.ui-toast').textContent().catch(() => '')) === 'Address copied'));

  // One of our own pages has its name there, and no address to copy.
  const webTab = (await active()).id;
  await fire('menu', 'app.settings');
  check('Settings has its name in the address box', await until(async () => (await ui.getByRole('button', { name: 'Address bar, Settings' }).count()) === 1));
  check('and no Copy Address', (await ui.getByRole('button', { name: 'Copy Address' }).count()) === 0);
  await fire('menu', 'tab.close');
  check('a page has both again', await until(async () => (await active()).id === webTab && (await ui.getByRole('button', { name: 'Copy Address' }).count()) === 1));

  // Spaces.
  const home = await frame();
  await ui.getByRole('button', { name: 'Space Work' }).click();
  check('an empty Space opens a tab in it, with the Command Bar', await until(async () => (await active())?.workspace === '0a1b2c3d' && (await bar.isVisible())));
  check('the frame takes the Space\'s colour', await until(async () => (await frame()) !== home), await frame());
  await field.fill('work.test');
  await shoot('command-bar');
  await field.press('Enter');
  await at('https://work.test');
  check('the sidebar lists only the Space\'s tabs', (await ui.locator('.list [role=tab]').count()) === 1 && (await ui.locator('.space-head').innerText()).trim() === 'Work');
  check('the Favorites are the Space\'s own', (await ui.locator('.fav').count()) === 0);
  await page.frameLocator('iframe.mock-page').getByRole('button', { name: 'Navigate' }).waitFor();
  await shoot('work');
  await fire('menu', 'arshell.space1');
  check('Space 1 goes back to Main, to the tab it showed last', await until(async () => (await regions()).active === t1));
  await fire('menu', 'arshell.spaceNext');
  check('Next Space goes to Work', await until(async () => (await active())?.workspace === '0a1b2c3d'));
  await fire('menu', 'arshell.spacePrevious');
  check('Previous Space comes back to Main', await until(async () => !(await active())?.workspace));

  // New Space.
  await ui.getByRole('button', { name: 'New Space' }).click();
  await ui.getByRole('textbox', { name: 'Name' }).fill('Play');
  await ui.getByRole('button', { name: 'Create' }).click();
  check('New Space makes a workspace and shows it', await until(async () => {
    const t = await active();
    return t && t.workspace && t.workspace !== '0a1b2c3d' && (await ui.locator('.space-head').innerText()).trim() === 'Play';
  }));
  // Its colour is one of ours, kept as a hue's number, where Main's and Work's are hex.
  for (const scheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: scheme });
    await settle(page);
    const dots = await ui.locator('.space-dot').evaluateAll((list) => list.map((e) => getComputedStyle(e).backgroundColor));
    check(`every Space's dot at the foot has its colour, the new one its heading's, in ${scheme}`, dots.length === 4 && new Set(dots.slice(1)).size === 3 && dots[3] === dots[0] && !dots.includes('rgba(0, 0, 0, 0)'), JSON.stringify(dots));
  }
  await page.emulateMedia({ colorScheme: 'light' });
  await page.keyboard.press('Escape');
  await fire('menu', 'arshell.space1');
  await until(async () => (await regions()).active === t1);

  // The Mac puts the window's buttons 26px down (engine/browser/window_mac.mm, "An empty
  // unified toolbar puts the buttons 26px down"; the mock's are there too), and Curve's top
  // row is level with them: its icons were at 20px. Whoever changes one changes the other.
  const level = (bar, first) => async () => {
    const buttons = ui.locator(`${bar} > .g-icon`);
    const boxes = await buttons.evaluateAll((list) => list.map((e) => e.getBoundingClientRect()).map((b) => ({ x: b.left, middle: b.top + b.height / 2 })));
    row = JSON.stringify(boxes);
    return boxes.length >= 4 && (await buttons.first().getAttribute('aria-label')) === first && boxes.every((b) => b.middle === 26 && b.x >= clear);
  };
  let row = '';
  let clear = 79; // where the window's buttons end; in full screen there are none
  check('the sidebar\'s top row is level with the window\'s buttons, and clear of them', await until(level('.sidebar .top', 'Hide Sidebar')), row);
  clear = 0;
  await fire('menu', 'view.fullScreen');
  check('and stays there in full screen, where they are gone', await until(async () => (await ui.locator('.sidebar .top').evaluate((e) => e.style.paddingLeft)) === '8px' && (await level('.sidebar .top', 'Hide Sidebar')())), row);
  await fire('menu', 'view.fullScreen');
  clear = 79;
  await until(level('.sidebar .top', 'Hide Sidebar'));

  // The sidebar hidden: a slim bar keeps the window's buttons off the page.
  await fire('menu', 'arshell.sidebar');
  check('Show or Hide Sidebar hides it', await until(async () => (await ui.locator('.sidebar').count()) === 0 && (await ui.getByRole('button', { name: 'Show Sidebar' }).isVisible())));
  check('the page widens, and stays clear of the window\'s buttons', await until(async () => {
    r = await regions();
    return r.visible.length === 1 && r.visible[0].rect.x <= 8 && r.visible[0].rect.y >= 36;
  }), JSON.stringify(r.visible));
  check('its icons are level with the window\'s buttons too', await until(level('.topbar', 'Show Sidebar')), row);
  // The Command Bar's scrim starts where that bar ends, so all of its buttons stay in reach.
  await fire('menu', 'arshell.commandBar');
  const ends = async () => [await ui.locator('.topbar').evaluate((e) => e.getBoundingClientRect().bottom), await ui.locator('.scrim').evaluate((e) => e.getBoundingClientRect().top)];
  check('with the Command Bar open too', await until(async () => (await bar.isVisible()) && new Set(await ends()).size === 1), JSON.stringify(await ends().catch(String)));
  await fire('menu', 'arshell.commandBar');
  await until(async () => (await bar.count()) === 0);
  const round = await lib.tabRound(w);
  check('all the Tab key lands on shows', round.length > 3 && round.every((c) => c.shows), JSON.stringify(round));
  // Each button goes with its bar: the page has the keyboard then.
  const pageHas = async () => { const now = await regions(); return now.active !== 0 && now.focused === now.active; };
  await ui.getByRole('button', { name: 'Show Sidebar' }).click();
  check('Show Sidebar brings it back', await until(() => ui.locator('.sidebar').isVisible()));
  check('and the page has the keyboard', await until(pageHas), JSON.stringify(await regions()));
  await ui.getByRole('button', { name: 'Hide Sidebar' }).focus();
  await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'focusTab', id: 0 }) });
  await until(async () => (await regions()).focused === 0);
  await ui.getByRole('button', { name: 'Hide Sidebar' }).press('Enter');
  check('Hide Sidebar from the keyboard gives it to the page', await until(async () => (await ui.locator('.sidebar').count()) === 0 && (await pageHas())), JSON.stringify(await regions()));
  await fire('menu', 'arshell.sidebar');
  await until(() => ui.locator('.sidebar').isVisible());

  // Closing a pinned tab closes it and keeps the pin, which shows with no tab; its Unpin
  // button removes it.
  await tab(t2).click();
  await ui.getByRole('button', { name: 'Close Mock docs.test' }).click();
  check('closing a pinned tab closes it and keeps the pin', await until(async () => !(await regions()).tabs.some((t) => t.id === t2) && pins().length === 1 && (await ui.locator('.unloaded').count()) === 1));
  await ui.getByRole('button', { name: 'Unpin Mock docs.test', exact: true }).click();
  check('Unpin removes it', await until(async () => pins().length === 0 && (await ui.locator('.unloaded').count()) === 0));

  // Kept across a restart: the Favorites and a pinned tab, which then opens on a press.
  await tab(t3).click();
  await until(async () => (await tab(t3).getAttribute('aria-selected')) === 'true');
  await fire('menu', 'tab.pin');
  await until(() => pins().length === 1);
  await page.close();
  await lib.stop();
  await lib.start(['-use=arshell']);
  w = await lib.openWindow(browser);
  ({ page, ui } = w);
  page.setDefaultTimeout(5000);
  check('after a restart, the Favorite is there', await until(() => ui.getByRole('button', { name: 'Favorite Mock mail.test' }).isVisible(), 10000));
  const pinRow = ui.locator('.unloaded');
  check('and the pinned tab, waiting to be opened', await until(() => pinRow.isVisible()));
  await page.keyboard.press('Escape');
  await pinRow.click();
  check('a press opens it at its address, pinned', await until(async () => (await active())?.url === 'https://one.test' && (await ui.locator('.pinned [role=tab]').count()) === 1));

  // An http page says Not secure with the warning alone at the address field's start, in
  // --danger, the word in its tooltip and in the field's name: the narrow field has no room
  // for the word beside the whole address (ux, 2026-12-07). Curve has no site control yet
  // (shell-contract.cjs's rule 32 checks Dangerous the same way, and Go's notice over the page).
  await fire('navigate', 'http://plain.test/', { tab: (await active()).id });
  await until(async () => (await active())?.connection === 'insecure');
  const notSecure = ui.getByRole('button', { name: /^Address bar, Not secure, http:\/\/plain\.test\// });
  check('an http page\'s address field is named Not secure, then the whole address', await until(() => notSecure.isVisible()));
  const look = await notSecure.locator('.marked').evaluate((el) => {
    const probe = document.createElement('span');
    probe.style.color = 'var(--danger)';
    document.body.append(probe);
    const danger = getComputedStyle(probe).color;
    probe.remove();
    return { text: el.textContent.trim(), tip: el.title, icon: !!el.querySelector('svg'), color: getComputedStyle(el).color, danger };
  });
  check('and its warning is in --danger, alone, with Not secure as its tooltip', look.text === '' && look.icon && look.tip === 'Not secure' && look.color === look.danger, JSON.stringify(look));
  // At the sidebar's narrowest, 216px, a host is never cut at its end, the end that names who
  // owns it: the path gives way, then http://, and a host still too wide is cut at its start.
  const edge = ui.getByRole('separator', { name: 'Resize sidebar' });
  const grip = await edge.boundingBox();
  await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2);
  await page.mouse.down();
  await page.mouse.move(grip.x - 200, grip.y + grip.height / 2, { steps: 5 });
  await page.mouse.up();
  const addressField = ui.locator('.sidebar').getByRole('button', { name: /^Address bar, / });
  const endShown = () => addressField.locator('.address-shown .host').evaluate((el) => {
    const [box, all, text] = [el.getBoundingClientRect(), el.closest('.address-shown').getBoundingClientRect(), el.querySelector('bdi').getBoundingClientRect()];
    return { text: el.textContent, end: text.right <= Math.min(box.right, all.right) + 0.5, sidebar: Math.round(el.closest('.sidebar').getBoundingClientRect().width) };
  });
  for (const url of ['http://plain.test/news/today?page=2', 'http://a-longer-name.plain-pages.example/news/today']) {
    await fire('navigate', url, { tab: (await active()).id });
    const host = new URL(url).host;
    check(`at the sidebar's narrowest, ${host} is never cut at its end`, await until(async () => {
      const e = await endShown().catch(() => null);
      return e && e.sidebar === 216 && e.text === host && e.end;
    }), JSON.stringify(await endShown().catch((x) => String(x))));
  }
  // Everything in the top row lies wholly inside the sidebar: Reload ran under the page at 184px,
  // and off the Mac the window's own Close button, over the edge at 240px.
  let inside = '';
  const rowInside = (width, last) => async () => {
    const r = await ui.locator('.sidebar .top').evaluate((top) => {
      const s = top.closest('.sidebar').getBoundingClientRect();
      const all = [...top.querySelectorAll('button')].map((e) => ({ name: e.getAttribute('aria-label'), left: e.getBoundingClientRect().left, right: e.getBoundingClientRect().right }));
      return { width: s.width, all, out: all.filter((b) => b.left < s.left || b.right > s.right).map((b) => b.name) };
    });
    inside = JSON.stringify(r);
    return r.width === width && r.out.length === 0 && r.all[r.all.length - 1].name === last;
  };
  check('and the whole top row is inside the sidebar there', await until(rowInside(216, 'Reload')), inside);
  check('and the top row keeps clear of the window\'s buttons there', await until(level('.sidebar .top', 'Hide Sidebar')), row);
  await edge.dblclick();

  // A new tab loads nothing, so no page shows on its card: the shell draws a backdrop in
  // the page's colour there, as its own.
  await fire('menu', 'tab.new');
  const blank = ui.locator('.blank');
  check('New Tab opens a new tab, and its card is a backdrop of the shell\'s', await until(() => blank.isVisible()));
  const card = await blank.boundingBox();
  check('a press there reaches the shell', await until(async () => (await regions({ x: card.x + card.width / 2, y: card.y + 40 })).hit === 'shell'));
  await page.mouse.move(1099, 699);
  await settle(page);
  await page.screenshot({ path: path.join(lib.out, 'arshell-empty-light.png') });
  // The new tab is never blank (docs/design-system.md): the new tab's sections are on the
  // card, under the Command Bar.
  check('the new tab\'s card shows the sites visited most', await until(async () => (await blank.getByRole('region', { name: 'Frequently visited' }).getByRole('button').count()) > 0));

  check('it logged no errors', w.errors.length === 0, w.errors.join(' | '));
  // Off the Mac the window's own buttons end the row. A sidebar saved narrower than it needs is
  // drawn wide enough, and what was saved stays.
  await page.close();
  await lib.stop();
  await lib.start(['-use=arshell', '-platform=linux']);
  w = await lib.openWindow(browser);
  ({ page, ui } = w);
  check('off the Mac the window\'s Close button is wholly inside the sidebar', await until(rowInside(244, 'Close')), inside);
  await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'data', data: { width: 184 } }) });
  await page.reload();
  check('and so it is when the sidebar was saved narrower', await until(async () => (await w.shell().evaluate(() => !!document.querySelector('.sidebar .top'))) && (await rowInside(244, 'Close')())), inside);

  check('it logged no errors there', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
