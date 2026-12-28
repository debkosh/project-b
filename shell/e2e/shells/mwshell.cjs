// The mobile shell's own tests, on the mock engine in a phone-sized window with a touch
// screen: the one bar at the foot, the address pill and its editing with the suggestions
// over the field, a new tab in edit mode, the switcher (open, switch, close a card, the
// last tab, which leaves a new tab, and its Recently closed), the menu sheet and Escape, a swipe along the bar, the workspaces, light and
// dark, and where bookmarks show. The check covers what every shell does.
// Run: node shell/e2e/shells/mwshell.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const centred = (inner, outer) => Promise.all([inner.boundingBox(), outer.boundingBox()]).then(([i, o]) => Math.abs(i.x + i.width / 2 - (o.x + o.width / 2)) < 1);
const { check, fire, regions, settle, until } = lib;
// A finger, not the mouse: Chromium cancels a touch's pointer after its first move unless the
// swipe takes the touchmoves, and the mouse has no touchmove to show that.
const finger = async (page, x, y) => {
  const cdp = await page.context().newCDPSession(page);
  const at = { x, y };
  const send = (type) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x: Math.round(at.x), y: Math.round(at.y) }] });
  await send('touchStart');
  return {
    async to(tx, ty, steps = 8) {
      const from = { ...at };
      for (let i = 1; i <= steps; i++) {
        at.x = from.x + ((tx - from.x) * i) / steps;
        at.y = from.y + ((ty - from.y) * i) / steps;
        await send('touchMove');
        await page.waitForTimeout(30);
      }
    },
    async lift() {
      await send('touchEnd');
      await cdp.detach();
    },
  };
};

const id = 'mwshell';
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
  // Console messages for a page picture that failed to load, as lib.watch words them.
  const thumbMisses = [];
  page.on('console', (m) => m.type() === 'error' && /\/mock\/thumb\//.test(m.location().url) && thumbMisses.push(m.text()));
  page.setDefaultTimeout(5000);

  const field = ui.getByRole('textbox', { name: 'Address' });
  const tabsButton = ui.getByRole('button', { name: 'Tabs', exact: true });
  const menuButton = ui.getByRole('button', { name: 'Menu' });
  const switcher = ui.getByRole('dialog', { name: 'Tabs' });
  const menu = ui.getByRole('dialog', { name: 'Menu' });
  const cards = switcher.getByRole('tab');
  const suggestions = ui.getByRole('list', { name: 'Suggestions' }).getByRole('listitem');
  // Whether the list on screen is Go's answer for text, rather than an earlier text's.
  const listAnswers = (text) => until(async () => (await ui.getByRole('list', { name: 'Suggestions' }).getAttribute('data-answers').catch(() => null)) === text);
  const box = (selector) => w.shell().evaluate((s) => document.querySelector(s)?.getBoundingClientRect().toJSON(), selector);
  const active = async () => {
    const r = await regions();
    return r.tabs.find((t) => t.id === r.active);
  };
  const tabCount = (n) => until(async () => (await regions()).tabs.length === n);
  const inField = () => w.shell().evaluate(() => document.hasFocus() && document.activeElement?.getAttribute('aria-label') === 'Address');
  // A tab with nothing in it shows the new tab page, with the keyboard down at a start or once
  // the last tab closed, and up, the address focused, for one the person asked for
  // (docs/daily-driver.md, A new tab).
  const newTabPage = async () => (await ui.getByRole('region', { name: 'New tab' }).isVisible()) && !(await inField());
  const newTabTyping = async () => (await ui.getByRole('region', { name: 'New tab' }).isVisible()) && await inField();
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
  // Every control a finger presses is 48px or more each way, Android's least (48dp; a CSS
  // pixel is a dp on a phone). Lists those that aren't.
  const { controls: controlSelector } = await import('../../src/sdk/controls.js');
  // How long a press is a hold, not a tap, as the shell's own (ui/holdName.js).
  const { HOLD } = await import('../../src/ui/holdName.js');
  const smallTargets = () => w.shell().evaluate((sel) => [...document.querySelectorAll(sel)]
    .filter((el) => el.checkVisibility({ visibilityProperty: true }) && el.getBoundingClientRect().width > 0)
    // The strip's × badge is a 32px target on purpose, so its tile keeps its size (ux).
    .filter((el) => !el.hasAttribute('data-badge'))
    .map((el) => ({ what: el.getAttribute('aria-label') || el.textContent.trim().slice(0, 20) || el.tagName, r: el.getBoundingClientRect() }))
    .filter(({ r }) => r.width < 47.5 || r.height < 47.5)
    .map(({ what, r }) => `${what} ${Math.round(r.width)}x${Math.round(r.height)}`), controlSelector);
  // Every button and switch has a name of its own: a button its words or aria-label, a switch
  // or checkbox its aria-label. Android reads none from a <label> around a switch, nor from
  // aria-labelledby, and then names it nothing.
  const nameless = () => w.shell().evaluate(() => [...document.querySelectorAll('button, [role=switch], input[type=checkbox]')]
    .filter((el) => el.checkVisibility({ visibilityProperty: true }) && el.getBoundingClientRect().width > 0)
    .filter((el) => {
      const own = el.tagName === 'BUTTON' ? el.textContent : '';
      return !`${el.getAttribute('aria-label') || ''}${own}`.trim();
    })
    .map((el) => el.outerHTML.slice(0, 80)));
  const shots = async (what) => {
    const small = await smallTargets();
    check(`every control is 48px or more each way: ${what}`, small.length === 0, small.join(', '));
    const unnamed = await nameless();
    check(`every button and switch has a name of its own: ${what}`, unnamed.length === 0, unnamed.join(' | '));
    const unheard = await lib.unheard(w.shell(), controlSelector);
    check(`all that is on top is there for a screen reader: ${what}`, unheard.length === 0, unheard.join(', '));
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `${id}-${what}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };

  check('the window loads the mobile shell with its one tab', await until(async () => (await regions()).shell === id && (await regions()).visible.length === 1, 10000));
  let r = await regions();
  check('it asks for no band', r.frameWidth === 0, String(r.frameWidth));

  // The one bar, at the foot: 48px, the page above it.
  const bar = await box('.toolbar');
  check('the toolbar is the window\'s foot, 48px', bar.bottom === H && bar.height === 48, JSON.stringify(bar));
  r = await regions();
  const shown = r.visible[0].rect;
  check('the page fills the window down to the toolbar', shown.x === 0 && shown.w === W && shown.y + shown.h === H - 48, JSON.stringify(shown));
  const pill = await field.boundingBox();
  check('the address pill fills the bar beside New tab, the count and ⋯', pill.width > W - 192, JSON.stringify(pill));

  // A first tab with nothing in it shows the new tab page, the keyboard down.
  check('the first, empty tab shows the new tab page, the keyboard down', await until(newTabPage));
  await visit('example.com/docs/release', 'https://example.com/docs/release');
  check('an address and Enter take the tab there', true);
  await settle(page);
  // At rest the pill shows the whole address, the field holding it whole and drawing it in
  // parts over itself: the host in full ink, the rest after it muted (docs/ux-guide.md, "The
  // address at rest"); with Show only the site's name on, the host alone.
  const atRest = () => ui.locator('.address .address-shown').evaluate((el) => {
    const part = (c) => el.querySelector(`.${c}`);
    return { lead: part('lead')?.textContent ?? '', host: part('host')?.textContent ?? '', rest: part('rest')?.textContent ?? '',
      muted: part('rest') ? getComputedStyle(part('rest')).color !== getComputedStyle(part('host')).color : null };
  }).catch(() => null);
  check('at rest the pill shows the whole address: its host in full ink, the path muted, https:// left out',
    await until(async () => (await field.inputValue()) === 'https://example.com/docs/release' &&
      JSON.stringify(await atRest()) === JSON.stringify({ lead: '', host: 'example.com', rest: '/docs/release', muted: true })),
    JSON.stringify({ value: await field.inputValue(), shown: await atRest() }));
  await fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify({ t: 'setPref', name: 'addressSiteOnly', value: 'true' }) });
  check('with Show only the site\'s name on, the host alone',
    await until(async () => (await field.inputValue()) === 'example.com' && JSON.stringify(await atRest()) === JSON.stringify({ lead: '', host: 'example.com', rest: '', muted: null })),
    JSON.stringify({ value: await field.inputValue(), shown: await atRest() }));
  await fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify({ t: 'setPref', name: 'addressSiteOnly', value: 'false' }) });
  check('and off again, the whole address', await until(async () => (await field.inputValue()) === 'https://example.com/docs/release'), await field.inputValue());
  check('with a lock, the page being https', (await ui.locator('.address .mark').count()) === 1);
  // A page whose connection isn't secure says so in words at the pill's start, in --danger,
  // and the words are the site's mark, which opens the site's sheet.
  const notSecure = ui.getByRole('button', { name: 'Not secure · Site settings' });
  check('a secure page has no Not secure', (await notSecure.count()) === 0);
  await visit('http://example.com/plain', 'http://example.com/plain');
  check('an http page says Not secure at the pill\'s start', await until(() => notSecure.isVisible()) && (await notSecure.innerText()).trim() === 'Not secure');
  // Beside Not secure, a phone's bar has no room for http://, the host and the path: the
  // path gives way first, then the scheme, whole, so the host shows alone. The scheme shown
  // whole where there is room is the walk's below, on hosts of growing length.
  check('and with no room for its scheme beside Not secure, the host alone, the path gone with the scheme', await until(async () => JSON.stringify(await atRest()) === JSON.stringify({ lead: '', host: 'example.com', rest: '', muted: null })), JSON.stringify(await atRest()));
  const danger = await w.shell().evaluate(() => {
    const probe = document.createElement('i');
    probe.style.color = 'var(--danger)';
    document.body.append(probe);
    const c = getComputedStyle(probe).color;
    probe.remove();
    return c;
  });
  check('in --danger', (await notSecure.evaluate((el) => getComputedStyle(el).color)) === danger);
  const notSecureBox = await notSecure.boundingBox();
  check('before the host', notSecureBox.x + notSecureBox.width <= (await field.boundingBox()).x + 1);
  await shots('not-secure');
  await notSecure.tap();
  const siteSheet = ui.getByRole('dialog', { name: /^Site settings for / });
  check('a tap on it opens the site\'s sheet, which says why', await until(async () => (await siteSheet.isVisible()) && /Not secure/.test(await siteSheet.innerText())), await siteSheet.innerText().catch(() => ''));
  await page.keyboard.press('Escape');
  check('Escape closes it', await until(async () => (await siteSheet.count()) === 0));
  await fire('certificate', 'https://old.test/');
  const certificate = ui.getByRole('alert');
  check('a bad certificate brings Go\'s notice over the page', await until(async () => (await active()).notice && (await certificate.getByRole('button', { name: 'Details' }).isVisible())), JSON.stringify((await active()).notice));
  await certificate.getByRole('button', { name: 'Details' }).tap();
  await certificate.getByRole('button', { name: 'Open anyway' }).tap();
  check('an https page whose certificate was passed with Open anyway says Not secure too', await until(async () => (await active()).url === 'https://old.test/' && (await notSecure.isVisible())));
  await visit('example.com/docs/rollout', 'https://example.com/docs/rollout');
  await visit('example.org/release-notes', 'https://example.org/release-notes');
  await shots('page');

  // Editing: a tap selects the whole address; typing lists suggestions over the field,
  // the closest nearest it.
  await field.tap();
  check('a tap on the pill puts the whole address in the field, selected', await until(async () => (await field.inputValue()) === 'https://example.org/release-notes' &&
    await w.shell().evaluate(() => { const f = document.activeElement; return f.selectionStart === 0 && f.selectionEnd === f.value.length; })));
  await page.keyboard.type('example.com/docs');
  check('typing lists suggestions', await listAnswers('example.com/docs') && await until(async () => (await suggestions.count()) >= 2), String(await suggestions.count()));
  const list = await box('.suggestions');
  const fieldBox = await field.boundingBox();
  check('they lie over the field, the toolbar under them', list.bottom <= fieldBox.y, JSON.stringify({ list, fieldBox }));
  check('and span the screen, edge to edge', Math.round(list.left) === 0 && Math.round(list.right) === W, JSON.stringify(list));
  const rows = await suggestions.evaluateAll((els) => els.map((e) => e.getBoundingClientRect().height));
  check('each row is 48px', rows.every((h) => Math.round(h) === 48 || Math.round(h) === 49), JSON.stringify(rows));
  check('a press on them reaches the shell, over the page', await until(async () => (await regions({ x: 100, y: list.bottom - 10 })).hit === 'shell'));
  await shots('suggestions');
  // A row's address, from its arrow's name.
  const rowURL = async (row) => (await row.getByRole('button', { name: /^Edit / }).getAttribute('aria-label')).slice('Edit '.length);
  const nearest = suggestions.last();
  const target = await rowURL(nearest);
  // Which way a row's arrow points: at the field, under the rows here.
  const arrow = () => suggestions.locator('.fill path').first().getAttribute('d');
  check('with the bar at the foot, a row\'s arrow points down at the field', (await arrow()).startsWith('M7 17'), await arrow());
  await nearest.getByRole('button', { name: /^Edit / }).tap();
  check('the arrow puts its address in the field and keeps editing', await until(async () => (await field.inputValue()).endsWith(target) && await inField()), await field.inputValue());
  await page.keyboard.press('Escape');
  check('Escape puts the address back and gives the page the keyboard', await until(async () => (await field.inputValue()) === 'https://example.org/release-notes' && (await regions()).focused === (await regions()).active));
  await field.tap();
  await page.keyboard.type('example.com/docs/re');
  await listAnswers('example.com/docs/re');
  await until(async () => (await suggestions.count()) >= 1);
  const go = (await rowURL(suggestions.last())).replace(/\/$/, '');
  await suggestions.last().getByRole('button').first().tap();
  check('a tap on a suggestion goes there', await until(async () => (await active()).url.replace(/\/$/, '') === go && (await suggestions.count()) === 0), JSON.stringify({ go, now: (await active()).url }));

  // A new tab from the menu starts in edit mode. The page loaded first, so the menu offers
  // Reload rather than Stop.
  await until(async () => !(await active()).loading);
  await menuButton.tap();
  check('⋯ opens the menu sheet', await until(() => menu.isVisible()));
  check('with Back, as the tab has somewhere to go back to', await menu.getByRole('button', { name: 'Back' }).isVisible());
  // Shaped for a phone: the page's actions in a row, a flat list, the places as tiles,
  // Settings, and More last (docs/shells.md, "The menu sheet").
  const menuItem = (name) => menu.getByRole('menuitem', { name, exact: true });
  const actionRow = () => menu.locator('.actions').first().locator('button').evaluateAll((els) => els.map((e) => e.getAttribute('aria-label')));
  check('its row of the page\'s actions: Back, Forward, Bookmark, Reload and New tab', await until(async () => JSON.stringify(await actionRow()) === JSON.stringify(['Back', 'Forward', 'Bookmark', 'Reload', 'New Tab'])), JSON.stringify(await actionRow()));
  // The server here runs as a desktop, whose extensions are on; a phone's build has none, and no row.
  check('then the flat list: Translate…, as on any web page, Workspaces, as there are two, and Extensions', await until(async () => JSON.stringify(await menu.getByRole('menu', { name: 'Page' }).getByRole('menuitem').evaluateAll((els) => els.map((e) => e.getAttribute('aria-label')))) === JSON.stringify(['Translate…', 'Workspaces', 'Extensions'])),
    JSON.stringify(await menu.getByRole('menu', { name: 'Page' }).getByRole('menuitem').evaluateAll((els) => els.map((e) => e.getAttribute('aria-label')))));
  const tileRow = menu.getByRole('menu', { name: 'Places' }).getByRole('menuitem');
  check('History, Bookmarks, Downloads, Find and Print are a second row of icon tiles, named whole', JSON.stringify(await tileRow.evaluateAll((els) => els.map((e) => e.getAttribute('aria-label')))) === JSON.stringify(['History', 'Bookmarks', 'Downloads', 'Find in page', 'Print…']) &&
    new Set(await tileRow.evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().top)))).size === 1);
  check('then Settings, and More last', JSON.stringify(await menu.getByRole('menu', { name: 'App' }).getByRole('menuitem').evaluateAll((els) => els.map((e) => e.getAttribute('aria-label')))) === JSON.stringify(['Settings', 'More']));
  check('and none of the menu bar\'s menus at its top level', (await menuItem('File').count()) === 0 && (await menuItem('View').count()) === 0);
  await shots('menu');
  // The star bookmarks the page, and its sheet takes the menu's place, to change the name or
  // the folder (docs/bookmark-folders.md); the star is filled while it is one, and a second
  // tap shows the sheet to edit, whose Remove takes it away.
  const star = menu.getByRole('button', { name: 'Bookmark' });
  const bookmarked = lib.bookmarks;
  const marked = (url) => JSON.stringify(bookmarked()).includes(url);
  const starredUrl = (await active()).url;
  await star.tap();
  const added = ui.getByRole('dialog', { name: 'Bookmarked' });
  check('Bookmark bookmarks the page, and its sheet takes the menu\'s place', await until(async () => (await added.isVisible()) && !(await menu.isVisible()) && marked(starredUrl)), JSON.stringify(bookmarked()));
  await shots('bookmark-sheet');
  await added.getByRole('textbox', { name: 'Name' }).fill('Docs page');
  await added.getByRole('button', { name: 'Done' }).tap();
  check('Done saves the name and closes it', await until(async () => !(await added.isVisible()) && JSON.stringify(bookmarked()).includes('Docs page')));
  await menuButton.tap();
  await until(() => menu.isVisible());
  const starOn = menu.getByRole('button', { name: 'Edit bookmark' });
  // Its name says it is on: aria-pressed would make it a ToggleButton on Android, which
  // carries no name there (docs/fragility.md, "The phone's star and folders with no names").
  check('the menu\'s star is filled, and named Edit bookmark', await until(async () => (await starOn.isVisible()) && (await starOn.getAttribute('aria-pressed')) === null));
  await shots('menu-bookmarked');
  await starOn.tap();
  const editing = ui.getByRole('dialog', { name: 'Edit bookmark' });
  await until(() => editing.isVisible());
  await editing.getByRole('button', { name: 'Remove' }).tap();
  check('a second tap shows it to edit, and Remove takes the bookmark away', await until(async () => !(await editing.isVisible()) && !marked(starredUrl)));
  // The tiles run Go's actions: History and Bookmarks open those pages of ours, in tabs.
  for (const [name, kind] of [['History', 'history'], ['Bookmarks', 'bookmarks']]) {
    if (!(await menu.isVisible())) {
      await menuButton.tap();
      await until(() => menu.isVisible());
    }
    await menuItem(name).tap();
    const ours = async () => (await regions()).tabs.find((t) => t.page === kind);
    check(`the ${name} tile opens the ${name} page, a tab of ours, shown`, await until(async () => (await ours())?.id === (await regions()).active), JSON.stringify((await regions()).tabs.map((t) => [t.id, t.page, t.url])));
    await ui.getByRole('button', { name: `Close ${name}` }).tap();
    await until(async () => !(await ours()));
  }
  await until(async () => (await active()).url === starredUrl);
  await menuButton.tap();
  await until(() => menu.isVisible());
  await page.keyboard.press('Escape');
  check('Escape closes it', await until(async () => !(await menu.isVisible())));
  // A swipe down on its handle: the panel follows the finger, up it resists a fifth as fast,
  // past a third of its height the dim behind it is at half, and back short it isn't; let go
  // short it eases back, let go armed it closes (docs/ux-guide.md, "Swipes and drags").
  // The panel rises over --motion, longer than settle waits: measured mid-rise, the handle
  // read low, and on a loaded Mac the press took the menu's first row and closed it.
  const risen = () => menu.evaluate((e) => Promise.all(e.getAnimations({ subtree: true }).map((a) => a.finished.catch(() => {}))));
  await menuButton.tap();
  await until(() => menu.isVisible());
  await risen();
  await lib.settle(page);
  const handle = (await menu.locator('.handle').boundingBox());
  const panelHeight = (await menu.boundingBox()).height;
  const backdrop = ui.locator('.backdrop');
  const dimmed = () => backdrop.evaluate((e) => e.classList.contains('lit'));
  const hx = handle.x + handle.width / 2;
  const hy = handle.y + handle.height / 2;
  await page.mouse.move(hx, hy);
  await page.mouse.down();
  await page.mouse.move(hx, hy + 30);
  check('a swipe down on the sheet\'s handle moves the panel with it', /translateY\(30px\)/.test((await menu.getAttribute('style')) || '') && !(await dimmed()), await menu.getAttribute('style'));
  await page.mouse.move(hx, hy + panelHeight / 3 + 20);
  check('past a third of its height it is armed: the dim at half', await dimmed());
  await page.mouse.move(hx, hy + 30);
  check('back short of it, it isn\'t', !(await dimmed()));
  await page.mouse.up();
  check('let go short, it eases back up and stays', await until(async () => !((await menu.getAttribute('style')) || '').includes('translate')) && await menu.isVisible());
  // Its style clears at once, the panel still easing back: a press before it is home misses it.
  await until(async () => Math.abs((await menu.locator('.handle').boundingBox()).y - handle.y) < 1);
  await page.mouse.move(hx, hy);
  await page.mouse.down();
  await page.mouse.move(hx, hy - 20);
  await page.mouse.move(hx, hy - 50);
  check('upward it resists, a fifth as fast', /translateY\(-10px\)/.test((await menu.getAttribute('style')) || ''), await menu.getAttribute('style'));
  await page.mouse.up();
  check('and let go, it stays', await until(async () => !((await menu.getAttribute('style')) || '').includes('translate')) && await menu.isVisible());
  await until(async () => Math.abs((await menu.locator('.handle').boundingBox()).y - handle.y) < 1);
  await page.mouse.move(hx, hy);
  await page.mouse.down();
  for (let i = 1; i <= 6; i++) await page.mouse.move(hx, hy + ((panelHeight / 3 + 30) * i) / 6);
  await page.mouse.up();
  check('let go armed, it closes', await until(async () => !(await menu.isVisible())));
  await menuButton.tap();
  await until(() => menu.isVisible());
  await risen();
  await lib.settle(page);
  {
    const f = await finger(page, hx, hy);
    await f.to(hx, hy + panelHeight / 3 + 30);
    check('a finger on the handle moves the panel and arms it too', ((await menu.getAttribute('style')) || '').includes('translateY') && await dimmed(), await menu.getAttribute('style'));
    await f.lift();
  }
  check('and lifted armed, it closes', await until(async () => !(await menu.isVisible())));
  await menuButton.tap();
  await menu.getByRole('button', { name: 'Back' }).tap();
  check('Back in the menu goes back, and closes it', await until(async () => (await active()).url === 'https://example.org/release-notes' && !(await menu.isVisible())));
  await menuButton.tap();
  await menu.getByRole('button', { name: 'New Tab' }).tap();
  await tabCount(2);
  check('New tab opens an empty tab with the new tab page, the address focused to type in', await until(async () => (await active()).url === '' && await newTabTyping()));
  await shots('new-tab-typing');
  check('the count says 2', (await tabsButton.innerText()) === '2');
  await visit('example.net/mail', 'https://example.net/mail');

  // What the field suggests, and when (docs/daily-driver.md). What the shell sends and Go's
  // answers are watched in the shell's frame, each sent message with whether the switcher
  // showed.
  await w.shell().evaluate(() => {
    const send = window.chrome.send;
    window.sent = [];
    window.chrome.send = (channel, args) => {
      const m = JSON.parse(args[0]);
      window.sent.push({ t: m.t, text: m.text, switcher: !document.querySelector('.switcher')?.hidden });
      if (m.t === 'suggest') window.lastSuggest = m;
      return send.call(window.chrome, channel, args);
    };
    const receive = window.__shellReceive;
    window.__shellReceive = (json) => {
      const m = JSON.parse(json);
      if (m.t === 'suggestions') window.lastAnswer = m;
      receive(json);
    };
  });
  const lastSuggest = () => w.shell().evaluate(() => window.lastSuggest);
  const lastAnswer = () => w.shell().evaluate(() => window.lastAnswer);
  const sentOf = (t) => w.shell().evaluate((t) => window.sent.filter((m) => m.t === t), t);
  const thisPage = ui.getByRole('group', { name: 'This page' });
  const fieldNow = () => field.evaluate((el) => ({ value: el.value, start: el.selectionStart, end: el.selectionEnd }));
  const onPageNow = await active();

  // Nothing typed, on a page: the page's own row, with Copy, Share and Edit, and nothing else
  // from Go; it covers the page from the field to the window's top.
  await w.shell().evaluate(() => (window.lastSuggest = null));
  await field.tap();
  check('a tap on the bar on a page shows the page\'s row, its title and address', await until(() => thisPage.isVisible()) &&
    (await thisPage.locator('.url').innerText()) === onPageNow.url.replace(/^https?:\/\/(www\.)?/, ''), await thisPage.innerText().catch(() => ''));
  check('with Copy, Share and Edit', (await thisPage.getByRole('button', { name: 'Copy address' }).count()) === 1 &&
    (await thisPage.getByRole('button', { name: 'Share' }).count()) === 1 && (await thisPage.getByRole('button', { name: 'Edit address' }).count()) === 1);
  check('and asks Go for nothing: no sites, no open or closed tabs', (await lastSuggest()) === null && (await suggestions.count()) === 0, JSON.stringify(await lastSuggest()));
  const cover = await box('.drop');
  const pageRow = await thisPage.boundingBox();
  check('one layer: it covers the page from the field up, the page\'s row nearest the field', Math.round(cover.top) <= 4 && cover.bottom <= (await field.boundingBox()).y && pageRow.y + pageRow.height >= cover.bottom - 1, JSON.stringify({ cover, pageRow }));
  await shots('this-page');
  await thisPage.getByRole('button', { name: 'Copy address' }).tap();
  check('Copy hands the page\'s address to the clipboard, and the field lets go', await until(async () => (await sentOf('copyText')).at(-1)?.text === onPageNow.url && !(await inField())), JSON.stringify(await sentOf('copyText')));
  await field.tap();
  await until(() => thisPage.isVisible());
  await thisPage.getByRole('button', { name: 'Share' }).tap();
  check('Share hands it to the system\'s share sheet, and the field lets go', await until(async () => (await sentOf('shareText')).at(-1)?.text === onPageNow.url && !(await inField())), JSON.stringify(await sentOf('shareText')));
  await field.tap();
  await until(() => thisPage.isVisible());
  await thisPage.getByRole('button', { name: 'Edit address' }).tap();
  check('Edit puts the caret at the address\'s end, still editing', await until(async () => {
    const f = await fieldNow();
    return await inField() && f.value === onPageNow.url && f.start === f.value.length && f.end === f.value.length;
  }), JSON.stringify(await fieldNow()));

  // The rest of an address is drawn after what is typed and never put in the field: a phone's
  // keyboard deleted it there by an old count, letters typed since with it, and Enter opened
  // another page; one that composes typed its word again over it ("llocalhost").
  const rested = ui.locator('.address .drawn');
  const restNow = async () => ((await rested.count()) ? rested.textContent() : '');
  const shownNow = async () => ({ ...(await fieldNow()), rest: await restNow() });
  const shows = (typedText, restText) => until(async () => {
    const f = await shownNow();
    return f.value === typedText && f.rest === restText && f.start === typedText.length && f.end === f.start;
  });
  const composeLetter = (letter, from) => field.evaluate((el, [l, f]) => {
    el.dispatchEvent(new CompositionEvent('compositionstart', { data: '', bubbles: true }));
    el.value = f + l;
    el.setSelectionRange(el.value.length, el.value.length);
    el.dispatchEvent(new InputEvent('input', { inputType: 'insertCompositionText', data: l, isComposing: true, bubbles: true }));
    el.dispatchEvent(new CompositionEvent('compositionend', { data: l, bubbles: true }));
  }, [letter, from]);
  await field.evaluate((el) => (el.value = ''));
  await composeLetter('e', '');
  check('while the keyboard composes, the rest is drawn and the field holds only its letter', await listAnswers('e') &&
    await shows('e', (await lastAnswer())?.items?.[0]?.inline) && (await restNow()) !== '', JSON.stringify({ field: await shownNow(), got: (await lastAnswer())?.items?.[0] }));
  // It deletes by putting a shorter word in, with no delete to tell.
  await composeLetter('x', 'e');
  await until(async () => (await restNow()) !== '' && (await fieldNow()).value === 'ex');
  await composeLetter('', 'e');
  await listAnswers('e');
  await settle(page);
  check('a composing keyboard\'s Backspace declines it', (await shownNow()).value === 'e' && (await restNow()) === '', JSON.stringify(await shownNow()));
  // A new edit completes again.
  await page.keyboard.press('Escape');
  await until(async () => !(await inField()));
  await field.tap();
  await until(() => inField());

  // One letter: Enter's row and four more at most, matched where a host or a title's word
  // starts, completed after the caret.
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.type('e');
  check('a letter asks Go for five rows of every kind the field draws', await until(async () => {
    const m = await lastSuggest();
    return m?.text === 'e' && m.rows === 5 && JSON.stringify(m.kinds) === JSON.stringify(['address', 'search', 'tab', 'history', 'action', 'bookmark']);
  }), JSON.stringify(await lastSuggest()));
  check('and lists Go\'s answer, five rows at most, no headings', await listAnswers('e') && (await suggestions.count()) >= 1 && (await suggestions.count()) <= 5 && (await ui.locator('.suggestions li.heading').count()) === 0, String(await suggestions.count()));
  const oneLetter = await lastAnswer();
  check('Go\'s first row nearest the field', (await suggestions.last().locator('.title').innerText()) === oneLetter.items[0].title, JSON.stringify(oneLetter.items[0]));
  check('the page\'s row gone once something is typed', (await thisPage.count()) === 0);
  check('Go completes the letter to a site visited', !!oneLetter.items[0].inline, JSON.stringify(oneLetter.items[0]));
  check('the rest of it is drawn after the caret, the field holding only the letter', await shows('e', oneLetter.items[0].inline), JSON.stringify(await shownNow()));
  check('a screen reader is told once, politely', (await ui.locator('.address [aria-live="polite"]').textContent()) === 'Completes to e' + oneLetter.items[0].inline);
  // It starts where the field's own letters end, and reads on its wash.
  const drawnAt = () => field.evaluate((el) => {
    const s = getComputedStyle(el);
    const c = document.createElement('canvas').getContext('2d');
    c.font = `${s.fontWeight} ${s.fontSize} ${s.fontFamily}`;
    const d = document.querySelector('.address .drawn');
    const r = d.getBoundingClientRect();
    const f = el.getBoundingClientRect();
    return { off: r.left - (f.left + c.measureText(el.value).width), middle: r.top + r.height / 2 - (f.top + f.height / 2), over: r.right - f.right, font: getComputedStyle(d).font === s.font };
  });
  const place = await drawnAt();
  check('it starts where the field\'s letters end, in the same type', Math.abs(place.off) < 1 && Math.abs(place.middle) < 1 && place.font, JSON.stringify(place));
  {
    const cdp = await page.context().newCDPSession(page);
    for (const scale of [1.3, 2]) {
      await cdp.send('Emulation.setEmulatedOSTextScale', { scale });
      check(`and at Android's font size ${scale}`, await until(async () => {
        const at = await drawnAt();
        return Math.abs(at.off) < 1 && Math.abs(at.middle) < 1 && at.font;
      }), JSON.stringify(await drawnAt()));
      await page.screenshot({ path: path.join(lib.root, 'build/e2e', `mwshell-completes-font-${scale}.png`) });
    }
    await cdp.send('Emulation.setEmulatedOSTextScale', { scale: 1 });
    await cdp.detach();
    await settle(page);
  }
  check('an open tab\'s row says Switch to tab and has no ↖; a page\'s has ↖', await until(async () => {
    const kinds = (await lastAnswer()).items.map((r) => r.kind);
    const tabRows = suggestions.filter({ has: ui.locator('.switch-tab') });
    return (await tabRows.count()) === kinds.filter((k) => k === 'tab').length && (await tabRows.getByRole('button', { name: /^Edit / }).count()) === 0 &&
      (await suggestions.getByRole('button', { name: /^Edit / }).count()) === kinds.length - kinds.filter((k) => k === 'tab').length;
  }), JSON.stringify((await lastAnswer()).items.map((r) => r.kind)));
  const tabPill = await ui.locator('.suggestions .switch-tab').first().evaluate((el) => ({ text: el.innerText, w: el.getBoundingClientRect().width }));
  check('the pill reads Switch to tab, whole', tabPill.text === 'Switch to tab' && tabPill.w > 70, JSON.stringify(tabPill));
  check('the search second, a tap from the field, while an address completes', (await lastAnswer()).items.at(-1).kind === 'search' && (await suggestions.nth((await suggestions.count()) - 2).locator('.url').innerText()).startsWith('Search '), await suggestions.allInnerTexts().then((t) => JSON.stringify(t)));
  await shots('one-letter');
  // A key that matches the completion's next letter keeps it on show.
  const rest = oneLetter.items[0].inline;
  await page.keyboard.type(rest[0]);
  check('a key matching the completion keeps the rest of it drawn', await shows('e' + rest[0], rest.slice(1)), JSON.stringify(await shownNow()));
  // With the caret elsewhere nothing is drawn, and back at the end it is again.
  await listAnswers('e' + rest[0]);
  await field.evaluate((el) => el.setSelectionRange(1, 1));
  check('with the caret moved nothing is drawn, and the search is nearest the field', await until(async () => (await restNow()) === '' && (await suggestions.last().locator('.url').innerText()).startsWith('Search ')), JSON.stringify(await shownNow()));
  await field.evaluate((el) => el.setSelectionRange(2, 2));
  check('back at the end it is drawn again', await shows('e' + rest[0], rest.slice(1)), JSON.stringify(await shownNow()));
  // Backspace takes the last letter and declines the address, for the same letter too.
  await page.keyboard.press('Backspace');
  await listAnswers('e');
  await settle(page);
  check('Backspace takes the last letter, and nothing completes', (await fieldNow()).value === 'e' && (await restNow()) === '', JSON.stringify(await shownNow()));
  await page.keyboard.type(rest[0]);
  await listAnswers('e' + rest[0]);
  await settle(page);
  check('the same letter again completes nothing, so Enter is what was typed', (await fieldNow()).value === 'e' + rest[0] && (await restNow()) === '', JSON.stringify(await shownNow()));
  check('the search, what was typed, moves nearest the field', (await suggestions.last().locator('.url').innerText()).startsWith('Search '), await suggestions.last().innerText());
  // Emptied, it completes again; a tap on the rest takes it, the caret at its end.
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Backspace');
  await page.keyboard.type('e');
  check('the field emptied, it completes again', await shows('e', rest), JSON.stringify(await shownNow()));
  await rested.tap();
  check('a tap on the rest takes it, the caret at its end', await inField() && await shows('e' + rest, ''), JSON.stringify(await shownNow()));

  // A page with a long address: the rest is cut at the field's edge. What is typed so far
  // that no room is left shows no rest, and Enter then goes to what is typed.
  const longPath = 'example.net/' + 'a-long-address-'.repeat(6);
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.type(longPath);
  await page.keyboard.press('Enter');
  await until(async () => (await active()).url === 'https://' + longPath && !(await active()).loading);
  await field.tap();
  await until(() => inField());
  await page.keyboard.type('example.net/a');
  check('a long address: the rest is cut at the field\'s edge, the typed letters in view', await shows('example.net/a', longPath.slice(13)) && (await drawnAt()).over <= 0 && Math.abs((await drawnAt()).off) < 1 &&
    await field.evaluate((el) => el.scrollLeft === 0), JSON.stringify(await drawnAt().catch(() => null)));
  await shots('completes-long');
  const nearlyAll = longPath.slice(0, -3);
  await page.keyboard.type(nearlyAll.slice(13));
  await listAnswers(nearlyAll);
  await settle(page);
  check('typed past the field\'s edge, no rest shows', (await lastAnswer()).items[0].inline === 'ss-' && (await restNow()) === '', JSON.stringify(await shownNow()));
  await page.keyboard.press('Enter');
  check('and Enter goes to what is typed, not to what doesn\'t show', await until(async () => (await active()).url === 'https://' + nearlyAll), JSON.stringify(await active()));
  await visit('example.net/mail', 'https://example.net/mail');
  await field.tap();
  await until(() => inField());

  // From three letters, as many rows as fit above the keyboard, five at least.
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.type('example.net/m');
  check('from three letters it asks for the rows that fit, five to eight', await until(async () => {
    const m = await lastSuggest();
    return m?.text === 'example.net/m' && m.rows >= 5 && m.rows <= 8;
  }), JSON.stringify(await lastSuggest()));
  await listAnswers('example.net/m');
  check('and gets no more', (await suggestions.count()) <= (await lastSuggest()).rows);
  // Enter takes Enter's row, the completion: example.net/mail, the page this tab shows, which
  // is never offered as a tab to switch to, so its row is the page's.
  const enterRow = (await lastAnswer()).items[0];
  await page.keyboard.press('Enter');
  check('Enter takes Enter\'s row while the list answers what is typed: this tab\'s page, completed, not a tab to switch to', enterRow.kind === 'history' && enterRow.inline === 'ail' && await until(async () => !(await inField()) && (await active()).url === 'https://example.net/mail'), JSON.stringify({ enterRow, now: await active() }));
  await until(async () => !(await active()).loading);

  // An open tab's row shows that tab.
  const now = await regions();
  const other = now.tabs.find((t) => t.id !== now.active && t.url);
  await field.tap();
  await page.keyboard.type(other.url.replace(/^https?:\/\/(www\.)?/, ''));
  await until(async () => (await ui.locator('.suggestions .switch-tab').count()) >= 1);
  await suggestions.filter({ has: ui.locator('.switch-tab') }).first().getByRole('button').first().tap();
  check('a tap on an open tab\'s row shows that tab, and the list goes', await until(async () => (await regions()).active === other.id && (await suggestions.count()) === 0), JSON.stringify(other));

  // Enter goes to what is typed when the list isn't the answer for it: keys and Enter sent in
  // one go, before Go can answer the new text, as a fast typist's do.
  await field.tap();
  await page.keyboard.type('exa');
  await listAnswers('exa');
  await field.evaluate((el) => {
    el.select();
    document.execCommand('insertText', false, 'example.com/typed-fast');
    el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
  });
  check('typing and Enter before Go answers goes to what was typed, not a row of an earlier list', await until(async () => (await active()).url === 'https://example.com/typed-fast' && !(await active()).loading), JSON.stringify(await active()));

  // Over a new tab nothing covers the page: the new tab page is the list.
  await fire('menu', 'tab.new');
  await until(newTabPage);
  await w.shell().evaluate(() => (window.lastSuggest = null));
  await field.tap();
  await settle(page);
  check('on a new tab the field asks for nothing and draws no list, the new tab page showing', await inField() && (await lastSuggest()) === null && (await ui.locator('.drop').count()) === 0 &&
    await ui.getByRole('region', { name: 'New tab' }).isVisible(), JSON.stringify(await lastSuggest()));
  await page.keyboard.type('example');
  check('typing lists over it, covering it', await until(async () => (await suggestions.count()) >= 1 && Math.round((await box('.drop')).top) <= 4));
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Backspace');
  check('and emptying the field takes the list away', await until(async () => (await ui.locator('.drop').count()) === 0));
  await page.keyboard.press('Escape');
  await lib.closeTab((await regions()).active);
  await tabCount(2);
  await fire('menu', 'tab.select2');
  await until(async () => (await active()).url === 'https://example.net/mail');

  // The switcher, opened by the count while the address is edited: the count stays live then.
  await field.tap();
  await until(() => field.evaluate((el) => el === document.activeElement));
  await page.keyboard.type('half typed');
  // While editing the count acts on the press: a bar at the foot drops under the finger as the
  // keyboard goes, and the release lands on the page. The release's click lets it be.
  await tabsButton.dispatchEvent('pointerdown', { pointerType: 'touch', isPrimary: true });
  check('while the address is edited, the count opens the switcher on its press', await until(() => switcher.isVisible()));
  await tabsButton.dispatchEvent('click');
  // Once it has slid in.
  check('the count opens the switcher over the page, the toolbar still under it', await until(async () => await switcher.isVisible() && (await box('.switcher')).bottom === H - 48), JSON.stringify(await box('.switcher')));
  // The bar is the Tabs page's: no address shown or focused, the count pressed (docs/ux-guide.md, The phone).
  check('opening it ends the edit: no field has the keyboard and the address isn\'t shown', await until(async () => !(await field.isVisible()) && await w.shell().evaluate(() => !document.activeElement?.matches('input, textarea'))), await w.shell().evaluate(() => document.activeElement?.outerHTML.slice(0, 120)));
  check('and the count shows pressed', (await tabsButton.getAttribute('aria-expanded')) === 'true' && /\bon\b/.test(await tabsButton.getAttribute('class')));
  const captures = (await w.shell().evaluate(() => window.sent)).filter((m) => m.t === 'captureTab');
  check('opening, it asks Go for a picture of the page first, before it covers it', captures.length === 1 && captures[0].switcher === false, JSON.stringify(captures));
  check('a card per tab, the active one selected', (await cards.count()) === 2 && (await cards.nth(1).getAttribute('aria-selected')) === 'true');
  const card = await cards.first().boundingBox();
  check('two columns', card.width > 150 && card.width < W / 2, JSON.stringify(card));
  await shots('switcher');
  // The bar's field on the Tabs page filters the cards, and two rows beside it open what is
  // typed in a new tab (docs/ux-guide.md, "The Tabs page owns the bar").
  const searchField = ui.getByRole('textbox', { name: 'Search tabs or visit a site' });
  const tabRows = ui.getByRole('list', { name: 'In a new tab' }).getByRole('button');
  const plusInBar = ui.getByRole('group', { name: 'Toolbar' }).getByRole('button', { name: 'New tab', exact: true });
  check('the bar has one field, Search tabs or visit a site, not focused, with New tab filled beside it', (await searchField.isVisible()) && !(await searchField.evaluate((el) => el === document.activeElement)) &&
    (await plusInBar.locator('.filled').count()) === 1);
  check('and the page has neither a search nor a New tab of its own', (await switcher.getByRole('textbox').count()) === 0 && (await switcher.getByRole('button', { name: /New tab|Search tabs/i }).count()) === 0);
  await searchField.tap();
  await fire('keyboard', 'up');
  check('a tap focuses it, the bar up over the keyboard and New tab giving it the room', await until(async () => (await searchField.evaluate((el) => el === document.activeElement)) && (await searchField.isVisible()) && (await plusInBar.count()) === 0));
  await page.keyboard.type('MAIL');
  check('typing keeps the cards whose title or address holds it, any case', await until(async () => (await cards.filter({ visible: true }).count()) === 1 && /example\.net/.test(await cards.filter({ visible: true }).first().innerText())), await switcher.innerText());
  const rowsSay = () => tabRows.allInnerTexts().then((l) => l.map((t) => t.replace(/\s*\n\s*/g, ' | ').trim()));
  check('words make one row, the search in a new tab', await until(async () => JSON.stringify(await rowsSay()) === '["MAIL | Search DuckDuckGo in a new tab"]'), JSON.stringify(await rowsSay()));
  await ui.getByRole('button', { name: 'Clear search' }).tap();
  check('its × clears it, every card and no row, the keyboard staying', await until(async () => (await cards.filter({ visible: true }).count()) === 2 && (await tabRows.count()) === 0) && await searchField.evaluate((el) => el === document.activeElement));
  await page.keyboard.type('mock example.c');
  check('a tab that has it as typed hides one that only has its words, the c of Mock', await until(async () => (await cards.filter({ visible: true }).count()) === 1 && /example\.com/.test(await cards.filter({ visible: true }).first().innerText())), await switcher.innerText());
  await searchField.fill('mail mock');
  check('and with none that has it so, its words in any order find the tab', await until(async () => (await cards.filter({ visible: true }).count()) === 1 && /example\.net/.test(await cards.filter({ visible: true }).first().innerText())), await switcher.innerText());
  await searchField.fill('');
  await page.keyboard.type('recipes.example/soup');
  check('an address makes two, visiting it first, then its search', await until(async () => JSON.stringify(await rowsSay()) === '["recipes.example/soup | Visit in a new tab","recipes.example/soup | Search DuckDuckGo in a new tab"]'), JSON.stringify(await rowsSay()));
  check('and no tab found says so', await until(() => switcher.getByText('No tabs found').isVisible()));
  const rowsBox = await ui.getByRole('list', { name: 'In a new tab' }).boundingBox();
  const barNow = await box('.toolbar');
  check('the rows are the window\'s width, against the bar', rowsBox.x === 0 && rowsBox.width === W && Math.abs(rowsBox.y + rowsBox.height - barNow.top) <= 1, JSON.stringify({ rowsBox, barNow }));
  await shots('switcher-search');
  await fire('keyboard', 'down');
  await page.keyboard.press('Escape');
  await until(async () => !(await switcher.isVisible()));
  await tabsButton.tap();
  check('closed and opened again, the field is empty and every card there', await until(async () => (await searchField.inputValue()) === '' && (await cards.filter({ visible: true }).count()) === 2));
  // Enter: the first tab found, else the first row; and a row itself.
  const secondTab = (await regions()).tabs[1].id;
  await searchField.tap();
  await page.keyboard.type('mail');
  await until(async () => (await cards.filter({ visible: true }).count()) === 1);
  await page.keyboard.press('Enter');
  check('Enter shows the first tab found', await until(async () => !(await switcher.isVisible()) && (await regions()).active === secondTab && (await regions()).tabs.length === 2));
  for (const [how, open, url] of [
    ['Enter with no tab found takes the first row, the address', () => page.keyboard.press('Enter'), 'https://recipes.example/soup'],
    ['Enter before any row has come goes to what was typed', null, 'https://recipes.example/soup'],
    ['a tap on the search row searches', () => tabRows.nth(1).tap(), 'https://duckduckgo.com/?q=recipes.example%2Fsoup'],
  ]) {
    await tabsButton.tap();
    await searchField.tap();
    await page.keyboard.type('recipes.example/soup');
    if (open) {
      await until(async () => (await tabRows.count()) === 2);
      await open();
    } else await page.keyboard.press('Enter');
    check(`${how}, in a new tab`, await until(async () => !(await switcher.isVisible()) && (await regions()).tabs.length === 3 && (await active()).url === url), JSON.stringify(await active()));
    await lib.closeTab((await regions()).active);
    await tabCount(2);
    await fire('menu', 'tab.select2');
    await until(async () => (await regions()).active === secondTab);
  }
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  // Page pictures: a card shows tab.thumb, Go's picture of its page, cropped from the top
  // of a phone-shaped place; one without shows its favicon or letter. The engine's pictures
  // come on their own branch; here one is handed to the shell as Go sends a tab.
  const pictured = (await regions()).tabs.find((t) => t.url === 'https://example.net/mail');
  const thumb = 'data:image/svg+xml,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="412" height="1200"><rect width="412" height="1200" fill="#fff"/><rect width="412" height="96" fill="#24292f"/><text x="24" y="60" font-family="sans-serif" font-size="32" fill="#fff">example.net</text><text x="24" y="190" font-family="sans-serif" font-size="40" font-weight="700" fill="#111">Mail</text><rect x="24" y="230" width="364" height="18" fill="#ddd"/><rect x="24" y="266" width="260" height="18" fill="#ddd"/><rect x="24" y="320" width="160" height="56" rx="8" fill="#1f883d"/><rect y="1100" width="412" height="100" fill="#d33"/></svg>');
  await w.shell().evaluate(({ tab, thumb }) => window.__shellReceive(JSON.stringify({ t: 'tab', tab: { ...tab, thumb } })), { tab: pictured, thumb });
  const picture = switcher.locator(`[data-tab="${pictured.id}"] img.thumb`);
  check('a card with a picture shows it', await until(() => picture.isVisible()));
  const pic = await picture.evaluate((img) => ({ fit: getComputedStyle(img).objectFit, at: getComputedStyle(img).objectPosition, box: img.getBoundingClientRect().toJSON(), place: img.parentElement.getBoundingClientRect().toJSON() }));
  check('filling an upright, phone-shaped place, cropped from the top', pic.fit === 'cover' && pic.at.startsWith('50% 0') && Math.abs(pic.place.width / pic.place.height - 3 / 4) < 0.02 && Math.abs(pic.box.height - pic.place.height) < 1, JSON.stringify(pic));
  // The other tab as Go sends one with no picture yet.
  const { thumb: _, ...unpictured } = (await regions()).tabs.find((t) => t.id !== pictured.id);
  await w.shell().evaluate((tab) => window.__shellReceive(JSON.stringify({ t: 'tab', tab })), unpictured);
  const plain = switcher.locator(`.card[data-tab="${unpictured.id}"]`);
  check('one without a picture keeps its favicon or letter', await until(async () => (await plain.locator('img.thumb').count()) === 0 && (await plain.locator('.body .letter, .body .mark, .body img').count()) === 1));
  await shots('switcher-thumb');
  const first = (await regions()).tabs[0].id;
  await cards.first().tap();
  check('a tap on a card shows its tab and closes the switcher', await until(async () => (await regions()).active === first && !(await switcher.isVisible())));
  await tabsButton.tap();
  await cards.nth(1).getByRole('button', { name: /^Close / }).tap();
  check('its × closes that tab and keeps the switcher open', await tabCount(1) && await switcher.isVisible());
  // No tabs is a new tab: the last card's × leaves one, with the new tab page, and the tab
  // just closed under Recently closed, whose row reopens it in the new tab's place.
  const lastOne = (await regions()).tabs[0];
  await cards.first().getByRole('button', { name: /^Close / }).tap();
  check('closing the last tab leaves one new tab, with the new tab page, and shuts the switcher', await until(async () =>
    (await regions()).tabs.length === 1 && (await regions()).active !== lastOne.id && (await active()).url === '' && await newTabPage() && !(await switcher.isVisible())), JSON.stringify((await regions()).tabs));
  await until(() => ui.getByRole('button', { name: /^Recently closed/ }).isVisible());
  await ui.getByRole('button', { name: /^Recently closed/ }).tap();
  const closedRows = ui.getByRole('group', { name: 'Recently closed' }).getByRole('button');
  check('its page lists that tab first under Recently closed, folded to a row that opens in place, by its title and host', await until(async () =>
    (await closedRows.count()) >= 1 && (await closedRows.count()) <= 3 && (await closedRows.first().innerText()).includes(new URL(lastOne.url).host)), await ui.getByRole('region', { name: 'New tab' }).innerText().catch(() => ''));
  const row = await closedRows.first().boundingBox();
  check('each row one line, 48px high', Math.round(row.height) === 48, JSON.stringify(row));
  await shots('new-tab-closed');
  await closedRows.first().tap();
  check('a tap on the row reopens the tab, and the new tab it was chosen on goes', await until(async () =>
    (await regions()).tabs.length === 1 && (await active()).url === lastOne.url), JSON.stringify((await regions()).tabs));
  // A window always has a tab: New Tab opens an empty one, with the new tab page, and
  // closing the last tab from Go closes the window (the contract's rule 18).
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  const old = (await regions()).tabs[0].id;
  await plusInBar.tap();
  check('the Tabs page\'s New tab opens an empty tab with the new tab page, the address focused', await until(async () => (await regions()).tabs.length === 2 && (await active()).url === '' && await newTabTyping()));
  check('and shuts the switcher', await until(async () => !(await switcher.isVisible())));
  // Another tab closed in the switcher, while this new tab is the shown one and stays so.
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  await switcher.locator(`.card[data-tab="${old}"]`).getByRole('button', { name: /^Close / }).tap();
  await tabCount(1);
  await tabsButton.tap();
  await until(async () => !(await switcher.isVisible()));
  await settle(page);
  await until(() => ui.getByRole('button', { name: /^Recently closed/ }).isVisible());
  await ui.getByRole('button', { name: /^Recently closed/ }).tap();
  await closedRows.first().tap();
  check('back on the new tab that was open already, the tab closed in the switcher is first under Recently closed', await until(async () => (await active()).url === lastOne.url), JSON.stringify((await regions()).tabs));

  // A swipe along the bar goes to the tab after or before.
  await visit('example.com/one', 'https://example.com/one');
  await fire('menu', 'tab.new');
  await tabCount(2);
  await visit('example.com/two', 'https://example.com/two');
  const [one, two] = (await regions()).tabs.map((t) => t.id);
  const swipe = async (from, to) => {
    const y = H - 24;
    await page.mouse.move(from, y);
    await page.mouse.down();
    await page.mouse.move((from + to) / 2, y);
    await page.mouse.move(to, y);
    await page.mouse.up();
  };
  await swipe(150, 330);
  check('a swipe right along the bar goes to the tab before', await until(async () => (await regions()).active === one));
  await swipe(330, 150);
  check('a swipe left goes to the tab after', await until(async () => (await regions()).active === two));
  check('and leaves the field alone', !(await inField()));
  // As it goes, the pill's content follows the finger and the next tab's name comes in; past
  // 48px it is armed, and back short of that it isn't; let go short, nothing switches and it
  // eases back (docs/ux-guide.md, "Swipes and drags").
  const y = H - 24;
  const incoming = ui.locator('.toolbar .incoming');
  const moving = ui.locator('.toolbar .moving');
  await page.mouse.move(150, y);
  await page.mouse.down();
  await page.mouse.move(180, y);
  check('a swipe along the bar brings the next tab\'s name in as it goes', await until(async () => (await incoming.count()) === 1 && /example/.test(await incoming.innerText())), await incoming.count());
  check('and the pill\'s content moves with the finger', /translateX\(30px\)/.test((await moving.getAttribute('style')) || ''), await moving.getAttribute('style'));
  check('short of 48px it isn\'t armed', !(await incoming.evaluate((e) => e.classList.contains('armed'))));
  await page.mouse.move(220, y);
  check('past 48px it is armed: the name in full ink, the pill\'s content at half', await incoming.evaluate((e) => e.classList.contains('armed')) && await moving.evaluate((e) => e.classList.contains('armed')));
  await page.mouse.move(180, y);
  check('back short of it, it isn\'t', !(await moving.evaluate((e) => e.classList.contains('armed'))));
  await page.mouse.up();
  check('let go short, it stays on the tab', (await regions()).active === two);
  check('and eases back, the name gone', await until(async () => (await incoming.count()) === 0 && !((await moving.getAttribute('style')) || '').includes('translate')));
  // With no tab that way it follows a third as fast and never arms.
  await page.mouse.move(150, y);
  await page.mouse.down();
  await page.mouse.move(120, y);
  await page.mouse.move(60, y);
  check('with no tab that way, it follows a third as fast and never arms', /translateX\(-30px\)/.test((await moving.getAttribute('style')) || '') && (await incoming.count()) === 0 &&
    !(await moving.evaluate((e) => e.classList.contains('armed'))), await moving.getAttribute('style'));
  await page.mouse.up();
  check('and let go, it stays', await until(async () => !((await moving.getAttribute('style')) || '').includes('translate')) && (await regions()).active === two);
  {
    const f = await finger(page, 150, y);
    await f.to(220, y);
    check('a finger along the bar moves the pill\'s content and arms it too', ((await moving.getAttribute('style')) || '').includes('translateX') && await moving.evaluate((e) => e.classList.contains('armed')), await moving.getAttribute('style'));
    await f.to(170, y);
    await page.waitForTimeout(200);
    await f.lift();
  }
  check('and lifted short, it stays on the tab', await until(async () => !((await moving.getAttribute('style')) || '').includes('translate')) && (await regions()).active === two);

  // Workspaces: chips in the switcher, and where new tabs open.
  await tabsButton.tap();
  const chips = switcher.getByRole('radio');
  check('the switcher has a chip per workspace, Main first', await until(async () => (await chips.allInnerTexts()).join() === 'Main,Work'), await switcher.locator('.head').innerHTML());
  await chips.nth(1).tap();
  check('Work shows none of Main\'s cards', await until(async () => (await cards.filter({ visible: true }).count()) === 0));
  await plusInBar.tap();
  check('+ there opens a tab in Work', await until(async () => (await regions()).tabs.length === 3 && (await active()).workspace === '0a1b2c3d'), JSON.stringify(await active()));
  await visit('example.com/work', 'https://example.com/work');
  await tabsButton.tap();
  check('the switcher opens on the active tab\'s workspace', await until(async () => (await chips.nth(1).getAttribute('aria-checked')) === 'true' && (await cards.filter({ visible: true }).count()) === 1));
  await page.keyboard.press('Escape');

  // Groups. A long press on a card opens its menu; New group makes a group of its tab and a
  // new one, which starts in edit mode.
  const strip = ui.getByRole('group', { name: /^Group / });
  const stripTabs = strip.locator('button[data-tab]');
  const groupSheet = ui.getByRole('dialog', { name: 'Group' });
  const cardMenu = ui.getByRole('dialog', { name: 'Tab' });
  await tabsButton.tap();
  await chips.first().tap();
  await until(async () => (await cards.filter({ visible: true }).count()) === 2);
  const [g1] = (await regions()).tabs.map((t) => t.id);
  await cards.filter({ visible: true }).first().click({ button: 'right' });
  check('a long press on a card opens its menu', await until(() => cardMenu.isVisible()));
  await cardMenu.getByRole('menuitem', { name: 'Add to group' }).tap();
  await cardMenu.getByRole('menuitem', { name: 'New group' }).tap();
  check('New group opens an empty tab with the new tab page, the keyboard down', await until(async () => (await regions()).tabs.length === 4 && (await active()).url === '' && await newTabPage()));
  check('and the strip shows the group, the tab and the new one', await until(async () => (await strip.isVisible()) && (await stripTabs.count()) === 2));
  const stripBox = await box('[role=group][aria-label^="Group "]');
  check('the strip is 49px with its hairline, just over the toolbar', Math.round(stripBox.height) === 49 && Math.round(stripBox.bottom) === H - 48, JSON.stringify(stripBox));
  check('the page ends over the strip', await until(async () => {
    const v = (await regions()).visible[0].rect;
    return v.y + v.h === H - 48 - 49;
  }), JSON.stringify((await regions()).visible));
  await visit('example.com/group/two', 'https://example.com/group/two');
  const g2 = (await regions()).active;
  // Tiles from the left, a new one at the end: nothing there moves as a tab opens.
  const tilesX = () => stripTabs.evaluateAll((els) => els.map((e) => Math.round(e.querySelector('.tile').getBoundingClientRect().x)));
  const twoAt = await tilesX();
  await strip.getByRole('button', { name: 'New tab in group' }).tap();
  check('+ in the strip opens a third tab in the group', await until(async () => (await stripTabs.count()) === 3 && (await active()).url === ''));
  check('and its tile goes at the end, the others where they were', await until(async () => JSON.stringify((await tilesX()).slice(0, 2)) === JSON.stringify(twoAt)), JSON.stringify({ before: twoAt, after: await tilesX() }));
  await visit('example.com/group/three', 'https://example.com/group/three');
  const g3 = (await regions()).active;
  check('the strip lists the group\'s tabs in order', JSON.stringify(await stripTabs.evaluateAll((els) => els.map((e) => Number(e.dataset.tab)))) === JSON.stringify([g1, g2, g3]));
  await shots('strip');
  await stripTabs.first().tap();
  check('a tap on a favicon in the strip goes to its tab', await until(async () => (await regions()).active === g1));
  await swipe(330, 150);
  check('a swipe along the bar stays in the group', await until(async () => (await regions()).active === g2));

  // The group sheet, as Chromium's: one 48px line on top, the group's colour, its name, +
  // and ⋮, then its tabs; Tiles shows them as the switcher's cards, two across.
  await strip.getByRole('button', { name: /^Group / }).tap();
  check('the strip\'s up arrow opens the group\'s sheet', await until(() => groupSheet.isVisible()));
  const groupName = groupSheet.getByRole('button', { name: /^Rename group / });
  check('its header is one 48px line, the name, + and ⋮', (await groupName.boundingBox()).height === 48 &&
    await groupSheet.getByRole('button', { name: 'New tab in group' }).isVisible() && await groupSheet.getByRole('button', { name: 'Group options' }).isVisible());
  check('an unnamed group reads how many tabs it has, muted', (await groupName.innerText()) === '3 tabs' &&
    (await groupName.evaluate((e) => getComputedStyle(e).color)) !== (await groupSheet.locator('.go .title').first().evaluate((e) => getComputedStyle(e).color)));
  check('no name box, colours or buttons under the tabs until asked', (await groupSheet.getByRole('textbox').count()) === 0 &&
    (await groupSheet.getByRole('radio').count()) === 0 && (await groupSheet.getByRole('button', { name: /^(Ungroup|Close group)/ }).count()) === 0);
  const groupRows = groupSheet.locator('.row');
  const rowBoxes = () => groupRows.evaluateAll((els) => els.map((e) => e.getBoundingClientRect().toJSON()));
  check('in Tiles its tabs are cards, two across', await until(async () => {
    const b = await rowBoxes();
    return b.length === 3 && b[0].y === b[1].y && b[2].y > b[0].y && b[0].height > 48;
  }), JSON.stringify(await rowBoxes()));
  await shots('group');
  await groupName.tap();
  const nameField = groupSheet.getByRole('textbox', { name: 'Group name' });
  check('a tap on the name renames it in place', await until(() => nameField.isVisible()) && await nameField.evaluate((e) => e === document.activeElement));
  await page.keyboard.type('Release');
  await shots('group-renaming');
  await page.keyboard.press('Enter');
  check('a name and Enter rename the group', await until(async () => (await strip.getAttribute('aria-label')) === 'Group Release' && (await groupName.innerText().catch(() => '')) === 'Release'));
  const groupMenu = ui.getByRole('menu', { name: 'Group options' });
  await groupSheet.getByRole('button', { name: 'Group options' }).tap();
  check('⋮ opens Rename, Colour, Ungroup and Close group…', await until(() => groupMenu.isVisible()) &&
    JSON.stringify(await groupMenu.getByRole('menuitem').allInnerTexts()) === '["Rename","Ungroup","Close group…"]', JSON.stringify(await groupMenu.getByRole('menuitem').allInnerTexts().catch(() => [])));
  check('its colours are gulal\'s seven in a row, the group\'s ringed, with no +', (await groupMenu.getByRole('radio').count()) === 7 &&
    (await groupMenu.getByRole('radio', { checked: true }).count()) === 1 && (await ui.getByRole('button', { name: 'Custom colour' }).count()) === 0);
  // The sheet is modal, so with the keyboard left in it a screen reader is shown nothing else.
  check('the menu has the keyboard on its first row, the sheet under it out of reach', await until(() => groupMenu.getByRole('menuitem', { name: 'Rename' }).evaluate((e) => e === document.activeElement)) && await ui.locator('.sheet').evaluate((e) => e.inert));
  await shots('group-menu');
  await groupMenu.getByRole('radio', { name: 'Indigo' }).tap();
  check('a colour gives the group that colour', await until(async () => (await groupMenu.getByRole('radio', { name: 'Indigo' }).getAttribute('aria-checked')) === 'true'));
  await page.keyboard.press('Escape');
  check('Escape closes the menu and keeps the sheet, which has the keyboard again', await until(async () => !(await groupMenu.isVisible())) && await groupSheet.isVisible() && await until(() => groupSheet.evaluate((e) => e.contains(document.activeElement))));
  await groupSheet.getByRole('button', { name: 'Group options' }).tap();
  await groupMenu.getByRole('menuitem', { name: 'Rename' }).tap();
  check('the menu\'s Rename puts the name in place to edit', await until(() => nameField.isVisible()) && !(await groupMenu.isVisible()) && await until(() => nameField.evaluate((e) => e === document.activeElement)));
  await page.keyboard.type('Gone');
  await page.keyboard.press('Escape');
  check('Escape undoes a rename and keeps the sheet', await until(async () => !(await nameField.isVisible())) && await groupSheet.isVisible() &&
    (await strip.getAttribute('aria-label')) === 'Group Release');
  await page.keyboard.press('Escape');

  // The switcher shows the group as one card.
  await tabsButton.tap();
  const groupCard = switcher.locator('[data-group]');
  check('the switcher shows the group as one card, its tabs\' favicons in it as pictures, no tap of their own', await until(async () => (await groupCard.count()) === 1 && (await groupCard.locator('.member').count()) === 3 && (await groupCard.getByRole('tab').count()) === 0));
  check('its name says the group and its count', await until(async () => (await groupCard.getAttribute('aria-label')) === 'Group Release, 3 tabs'), await groupCard.getAttribute('aria-label'));
  check('named, and the ungrouped tab beside it', (await groupCard.locator('.title').innerText()) === 'Release' && (await switcher.locator('.card:not([data-group]):visible').count()) === 1);
  await shots('switcher-group');
  await groupCard.locator('.title').tap();
  check('a tap on the group card opens its sheet', await until(() => groupSheet.isVisible()));
  // The sheet took the switcher's place, so Escape leaves neither open.
  await page.keyboard.press('Escape');
  // In List, as in Compact, the sheet's tabs are 48px rows, each its tile, title and ×.
  await tabsButton.tap();
  await switcher.getByRole('button', { name: 'List' }).tap();
  await groupCard.tap();
  check('in List the group sheet\'s tabs are 48px rows', await until(async () => {
    const b = await rowBoxes();
    return (await groupSheet.isVisible()) && b.length === 3 && b.every((r) => Math.round(r.height) === 48) && b[1].y > b[0].y;
  }), JSON.stringify(await rowBoxes()));
  check('each with a × of its own', (await groupSheet.getByRole('button', { name: /^Close / }).count()) === 3);
  await shots('group-list');
  await page.keyboard.press('Escape');
  await tabsButton.tap();
  await switcher.getByRole('button', { name: 'Grid' }).tap();
  // Go has the grid before the reload below, which would otherwise bring back the List it
  // last saved, where a group's card has no × of its own.
  check('and Grid puts the switcher back, kept by Go', await until(() => { try { return JSON.parse(fs.readFileSync(path.join(lib.profile, 'prefs.json'), 'utf8')).switcherView === 'grid'; } catch { return false; } }));
  await page.keyboard.press('Escape');

  // Reloaded, the shell draws the groups Go keeps.
  await w.shell().evaluate(() => location.reload());
  check('reloaded, the group comes back from Go', await until(async () => (await strip.getAttribute('aria-label').catch(() => '')) === 'Group Release' && (await stripTabs.count()) === 3, 10000));

  // The strip: the same tile for every tab, the active one ringed, a small × on its corner.
  await until(async () => (await regions()).active === g2);
  const tileBoxes = () => stripTabs.evaluateAll((els) => els.map((e) => e.querySelector('.tile').getBoundingClientRect().toJSON()));
  const tilesAt = JSON.stringify(await tileBoxes());
  const stripLeft = await strip.locator('[role=tablist]').evaluate((e) => e.getBoundingClientRect().x);
  check('every tile is 36px, from the strip\'s left, a 48px slot each and 4px between', JSON.parse(tilesAt).every((b) => b.width === 36 && b.height === 36) &&
    (() => { const b = JSON.parse(tilesAt); return Math.abs(b[0].x - (stripLeft + 6)) < 1 && b.every((t, i) => i === 0 || Math.abs(t.x - b[i - 1].x - 52) < 1); })(), JSON.stringify({ stripLeft, tilesAt }));
  check('only the active one has a × on it', (await strip.getByRole('button', { name: /^Close / }).count()) === 1);
  check('a tile with no favicon shows its site\'s letter, not its title\'s', await until(async () => {
    const letters = await strip.locator('.mark').allInnerTexts();
    return letters.length > 0 && letters.every((l) => l === 'E');
  }), JSON.stringify(await strip.locator('.mark').allInnerTexts()));
  await stripTabs.nth(0).tap();
  await until(async () => (await regions()).active === g1);
  check('a switch moves nothing', JSON.stringify(await tileBoxes()) === tilesAt, JSON.stringify(await tileBoxes()));
  await stripTabs.nth(1).tap();
  await until(async () => (await regions()).active === g2);
  await stripTabs.nth(1).tap();
  await page.waitForTimeout(300);
  check('a tap on the active tile does nothing, so a second tap closes nothing', (await regions()).active === g2 && (await stripTabs.count()) === 3);
  // A tile swiped up closes its tab, any tile (docs/ux-guide.md, "The phone"): it rides up
  // with the finger over the page, armed past 18px with its picture at half; short it comes
  // back, armed it goes, and the tiles after it ease into its place.
  const firstSlot = strip.locator('.slot').first();
  const tileLook = () => firstSlot.evaluate((el) => ({
    over: el.matches(':popover-open'),
    transform: el.style.transform,
    armed: el.classList.contains('armed'),
    picture: getComputedStyle(el.querySelector('.tile')).opacity,
    top: Math.round(el.getBoundingClientRect().y),
  }));
  const at0 = await stripTabs.nth(0).boundingBox();
  const sx = at0.x + at0.width / 2;
  const sy = at0.y + at0.height / 2;
  let tf = await finger(page, sx, sy);
  await tf.to(sx, sy - 14, 4);
  await page.waitForTimeout(150);
  const tileShort = await tileLook();
  check('a tile swiped up follows the finger over the page, not yet armed', tileShort.over && tileShort.transform === 'translateY(-14px)' && !tileShort.armed && tileShort.picture === '1', JSON.stringify(tileShort));
  await tf.lift();
  check('let go short, it eases back into the strip, its tab kept', await until(async () => { const l = await tileLook(); return !l.over && l.transform === ''; }) && (await stripTabs.count()) === 3, JSON.stringify(await tileLook()));
  await shots('strip-swipe-short');
  const beforeX = await tilesX();
  tf = await finger(page, sx, sy);
  await tf.to(sx, sy - 40, 8);
  await page.waitForTimeout(200);
  const armedLook = await tileLook();
  check('past 18px it is armed, its picture at half', armedLook.over && armedLook.armed && armedLook.picture === '0.5' && armedLook.top < at0.y - 20, JSON.stringify(armedLook));
  await shots('strip-swipe-armed');
  await tf.lift();
  check('let go armed, its tab closes, the one shown stays', await until(async () => (await stripTabs.count()) === 2 && !(await regions()).tabs.some((t) => t.id === g1)) && (await regions()).active === g2);
  check('and the tiles after it ease into its place', await until(async () => JSON.stringify(await tilesX()) === JSON.stringify(beforeX.slice(0, 2))), JSON.stringify({ before: beforeX, after: await tilesX() }));
  check('a swipe sideways on the strip closes nothing', await (async () => {
    const g = await finger(page, sx, sy);
    await g.to(sx - 60, sy, 6);
    await g.lift();
    await page.waitForTimeout(300);
    return (await stripTabs.count()) === 2;
  })());
  // Up to six, at 412px and at 411, a common phone's width, which 412 hid: they fit, the
  // last one's × aside, which the strip doesn't scroll for, so each new tile goes at the end
  // with the others where they were, each slot its whole 48px (ux).
  const slotWidths = () => strip.locator('.slot').evaluateAll((els) => els.map((e) => e.getBoundingClientRect().width));
  for (const width of [412, 411]) {
    await page.setViewportSize({ width, height: H });
    await until(async () => (await stripTabs.count()) === 2);
    const sixIds = [];
    for (let n = 3; n <= 6; n++) {
      const was = await tilesX();
      await strip.getByRole('button', { name: 'New tab in group' }).tap();
      await until(async () => (await stripTabs.count()) === n);
      await page.waitForTimeout(150);
      const now = await tilesX();
      check(`${width}px wide, opening tab ${n} leaves the ${n - 1} before it where they were`, JSON.stringify(now.slice(0, n - 1)) === JSON.stringify(was) &&
        (await strip.locator('[role=tablist]').evaluate((e) => e.scrollLeft)) === 0, JSON.stringify({ was, now }));
      sixIds.push((await regions()).active);
    }
    check(`${width}px wide, every slot of six is its whole 48px`, (await slotWidths()).every((w) => w === 48), JSON.stringify(await slotWidths()));
    // Two again, for the next width; at the end three, g2 shown, for the × below.
    for (const id of sixIds.slice(width === 411 ? 1 : 0)) await lib.closeTab(id);
  }
  await page.setViewportSize({ width: W, height: H });
  await until(async () => (await stripTabs.count()) === 3);
  await stripTabs.nth(0).tap();
  await until(async () => (await regions()).active === g2);
  const badge = await strip.getByRole('button', { name: /^Close / }).boundingBox();
  const tileAt = await stripTabs.nth(1).boundingBox();
  check('its × is a target 32px wide and 20 tall over the ring\'s corner, clear of the tile\'s centre',
    Math.round(badge.width) === 32 && Math.round(badge.height) === 20 && badge.y + badge.height < tileAt.y + tileAt.height / 2, JSON.stringify(badge));
  // A tap on its circle, 14 by 8 into the target.
  await strip.getByRole('button', { name: /^Close / }).tap({ position: { x: 14, y: 8 } });
  check('the × closes it, and the strip goes to the next in the group', await until(async () => (await regions()).active === g3 && (await stripTabs.count()) === 2));
  await stripTabs.last().click({ button: 'right' });
  check('a long press on a favicon gives its card\'s menu, closing nothing', await until(() => cardMenu.isVisible()) && (await stripTabs.count()) === 2);
  await cardMenu.getByRole('menuitem', { name: 'Close' }).tap();
  check('its Close closes the tab, and the group stays with its last tab', await until(async () => (await regions()).tabs.length === 3 && (await strip.isVisible()) && (await stripTabs.count()) === 1 && !(await cardMenu.isVisible())));
  // A group of one: Close group closes its tab without asking; here Ungroup ends it, the tab kept.
  await strip.getByRole('button', { name: /^Group / }).tap();
  await until(() => groupSheet.isVisible());
  await groupSheet.getByRole('button', { name: 'Group options' }).tap();
  check('a group of one\'s menu has Close group, with no question to follow', await until(() => groupMenu.getByRole('menuitem', { name: 'Close group', exact: true }).isVisible()));
  await groupMenu.getByRole('menuitem', { name: 'Ungroup' }).tap();
  check('Ungroup ends it, its tab kept', await until(async () => (await regions()).tabs.length === 3 && !(await strip.isVisible())));

  // Add to group, Remove from group, and Close group with its confirm.
  await tabsButton.tap();
  await until(async () => (await cards.filter({ visible: true }).count()) === 2);
  await cards.filter({ visible: true }).nth(1).click({ button: 'right' });
  await cardMenu.getByRole('menuitem', { name: 'Add to group' }).tap();
  await cardMenu.getByRole('menuitem', { name: 'New group' }).tap();
  await until(async () => (await regions()).tabs.length === 3);
  await visit('example.com/again', 'https://example.com/again');
  await tabsButton.tap();
  const loose = switcher.locator('.card:not([data-group])').filter({ visible: true });
  await until(async () => (await loose.count()) === 1);
  await loose.first().click({ button: 'right' });
  await cardMenu.getByRole('menuitem', { name: 'Add to group' }).tap();
  await cardMenu.getByRole('menuitem', { name: '2 tabs' }).tap();
  check('Add to group puts a card\'s tab in that group', await until(async () => (await groupCard.locator('.member').count()) === 3 && (await loose.count()) === 0));
  // A tab comes out of its group from its menu: a held favicon in the strip gives it.
  await page.keyboard.press('Escape');
  await until(() => strip.isVisible());
  await stripTabs.first().click({ button: 'right' });
  await cardMenu.getByRole('menuitem', { name: 'Remove from group' }).tap();
  await tabsButton.tap();
  check('Remove from group takes it out', await until(async () => (await groupCard.locator('.member').count()) === 2 && (await loose.count()) === 1));
  for (const t of (await regions()).tabs) await fire('unsaved', 'yes', { tab: t.id });
  await groupCard.getByRole('button', { name: /^Close group/ }).tap();
  const confirm = ui.getByRole('alertdialog', { name: 'Close 2 tabs?' });
  check('Close group asks first: Close 2 tabs?', await until(async () => (await confirm.isVisible()) && (await confirm.locator('h2').innerText()) === 'Close 2 tabs?'));
  check('the whole question has the keyboard, not its first button, so TalkBack reads what it asks', await until(() => confirm.evaluate((d) => d === d.ownerDocument.activeElement)));
  check('and names both pages, whose work would be lost', await until(async () => (await confirm.locator('.leaving-list li').count()) === 2) && /Changes on these pages may not be saved:/.test(await confirm.innerText()), await confirm.innerText());
  // A page's site sits beside its title, and under it where a large text size leaves the title
  // no room, on a small phone too (docs/leave-site.md).
  {
    const under = () => confirm.locator('.leaving-list li').first().evaluate((li) => {
      const [name, note] = ['.name', '.note'].map((s) => li.querySelector(s).getBoundingClientRect());
      return { under: note.top >= name.bottom - 1, name: Math.round(name.width), cut: note.right > li.getBoundingClientRect().right + 1 };
    });
    await shots('leaving-group');
    const at = await under();
    check('a page\'s site is beside its title', !at.under && !at.cut, JSON.stringify(at));
    const was = page.viewportSize();
    const cdp = await page.context().newCDPSession(page);
    await page.setViewportSize({ width: 360, height: 740 });
    await cdp.send('Emulation.setEmulatedOSTextScale', { scale: 2 });
    await settle(page);
    const large = await until(async () => (await under()).under);
    const now = await under();
    check('at the largest text size on a small phone it goes under it, both in the card', large && now.name > 100 && !now.cut, JSON.stringify(now));
    const answers = await confirm.evaluate((card) => {
      const c = card.getBoundingClientRect();
      return [...card.querySelectorAll('button')].map((b) => { const r = b.getBoundingClientRect(); return { word: b.innerText, whole: r.left >= c.left + 16 && r.right <= c.right - 16 && r.top >= c.top && r.bottom <= c.bottom && b.scrollWidth <= b.clientWidth, left: Math.round(r.left), right: Math.round(r.right) }; });
    });
    check('and both answers are whole in the card', answers.length === 2 && answers.every((a) => a.whole), JSON.stringify(answers));
    check('one above the other, they are as wide as each other', answers[0].left === answers[1].left && answers[0].right === answers[1].right && answers[1].right - answers[1].left > 200, JSON.stringify(answers));
    await shots('leaving-group-large-text');
    await cdp.send('Emulation.setEmulatedOSTextScale', { scale: 1 });
    await cdp.detach();
    await page.setViewportSize(was);
    await settle(page);
  }
  const before = (await regions()).tabs.length;
  // Over the group's sheet: the back key answers the question, not the sheet behind it.
  await settle(page);
  await fire('backKey');
  check('the back key takes the question away, and the sheet it came from and the tabs stay', await until(async () => (await confirm.count()) === 0) &&
    await groupSheet.isVisible() && (await regions()).tabs.length === before, JSON.stringify({ asks: await confirm.count(), sheet: await groupSheet.isVisible(), tabs: (await regions()).tabs.length }));
  await groupSheet.getByRole('button', { name: 'Group options' }).tap();
  await groupMenu.getByRole('menuitem', { name: /^Close group/ }).tap();
  await until(() => confirm.isVisible());
  // The page's own question comes up under it meanwhile, and waits its turn.
  await fire('confirm', 'Still there?');
  const pages = ui.getByRole('alertdialog').filter({ hasText: 'Still there?' });
  await until(async () => (await pages.count()) === 1);
  const steps = [];
  for (let i = 0; i < 3; i++) {
    await settle(page);
    await fire('backKey');
    await settle(page);
    await page.waitForTimeout(500);
    steps.push([await confirm.count(), await pages.count(), await groupSheet.count()].join(''));
  }
  check('each back key takes one away, the top one first: the question, the page\'s own under it, the sheet', steps.join(' ') === '011 001 000', steps.join(' '));
  await tabsButton.tap();
  await groupCard.getByRole('button', { name: /^Close group/ }).tap();
  await until(() => confirm.isVisible());
  await confirm.getByRole('button', { name: 'Close tabs', exact: true }).tap();
  check('and Close tabs closes them', await until(async () => (await regions()).tabs.length === before - 2), String((await regions()).tabs.length));
  for (const t of (await regions()).tabs) await fire('unsaved', '', { tab: t.id });

  // Slice 3: a swipe sideways closes a card; a card held and dragged onto another makes a
  // group of the two.
  // stopped: the finger stands still before it lifts, so it is no fling.
  const swipeCard = async (card, by, stopped = false) => {
    const b = await card.boundingBox();
    const y = b.y + b.height / 2;
    await page.mouse.move(b.x + b.width / 2, y);
    await page.mouse.down();
    for (let i = 1; i <= 6; i++) await page.mouse.move(b.x + b.width / 2 + (by * i) / 6, y);
    if (stopped) await page.waitForTimeout(200);
    await page.mouse.up();
  };
  const dragCard = async (from, to) => {
    const a = await from.boundingBox();
    const b = await to.boundingBox();
    await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2);
    await page.mouse.down();
    await page.waitForTimeout(500);
    for (let i = 1; i <= 8; i++) await page.mouse.move(a.x + a.width / 2 + ((b.x - a.x) * i) / 8, a.y + a.height / 2 + ((b.y - a.y) * i) / 8);
    await page.mouse.up();
  };
  for (let i = (await regions()).tabs.length; i < 4; i++) await fire('menu', 'tab.new');
  await tabCount(4);
  for (const t of (await regions()).tabs) if (!t.url) await fire('navigate', `https://example.com/card/${t.id}`, { tab: t.id });
  await until(async () => (await regions()).tabs.every((t) => t.url && !t.loading));
  await tabsButton.tap();
  const visibleCards = switcher.locator('.card:not([data-group])').filter({ visible: true });
  await until(async () => (await visibleCards.count()) >= 3 && (await box('.switcher')).bottom === H - 48);
  // A card other than the active tab's, whose picture Go may be making as the switcher
  // opens, once its own picture, if it has one, has loaded: a tab closed while its picture
  // is on its way has none to load.
  const doomedCard = switcher.locator('.card:not([data-group]):not(.active)').filter({ visible: true }).last();
  const doomed = Number(await doomedCard.getAttribute('data-tab'));
  await until(() => doomedCard.locator('img.thumb').evaluateAll((els) => els.every((e) => e.complete)));
  await swipeCard(doomedCard, -170);
  check('a swipe sideways closes a card', await until(async () => !(await regions()).tabs.some((t) => t.id === doomed)) && await switcher.isVisible(), JSON.stringify({ doomed, tabs: (await regions()).tabs.map((t) => t.id), open: await switcher.isVisible() }));
  const small = Number(await visibleCards.nth(0).getAttribute('data-tab'));
  // As it goes it follows at full opacity; past a third of its width it is armed, at half,
  // and back short it isn't (docs/ux-guide.md, "Swipes and drags").
  {
    const card = visibleCards.nth(0);
    const b = await card.boundingBox();
    const y = b.y + b.height / 2;
    const armed = () => card.evaluate((e) => e.classList.contains('armed'));
    await page.mouse.move(b.x + b.width / 2, y);
    await page.mouse.down();
    await page.mouse.move(b.x + b.width / 2 + 30, y);
    // Its contents' opacities, and the card's own.
    const faded = () => card.evaluate((e) => [getComputedStyle(e).opacity, ...[...e.children].map((c) => getComputedStyle(c).opacity)].join());
    check('a card swiped follows the finger at full opacity, over its neighbour', /translateX\(30px\)/.test((await card.getAttribute('style')) || '') && !(await armed()) &&
      /^1(,1)+$/.test(await faded()) && (await card.evaluate((e) => getComputedStyle(e).zIndex)) === '2', `${await card.getAttribute('style')} ${await faded()}`);
    await page.mouse.move(b.x + b.width / 2 + b.width / 3 + 20, y);
    check('past a third of its width it is armed: its contents at half, its surface solid', await armed() && await until(async () => /^1(,0\.5)+$/.test(await faded())), await faded());
    await page.mouse.move(b.x + b.width / 2 + 30, y);
    check('back short of it, it isn\'t', !(await armed()));
    await page.waitForTimeout(200);
    await page.mouse.up();
    check('let go short, it eases back to its place, closing nothing', await until(async () => !((await card.getAttribute('style')) || '').includes('translate')) &&
      (await regions()).tabs.some((t) => t.id === small));
    const f = await finger(page, b.x + b.width / 2, y);
    await f.to(b.x + b.width / 2 + b.width / 3 + 20, y);
    check('a finger on a card moves it and arms it too', ((await card.getAttribute('style')) || '').includes('translateX') && await armed(), await card.getAttribute('style'));
    await f.to(b.x + b.width / 2 + 30, y);
    await page.waitForTimeout(200);
    await f.lift();
    check('and lifted short, it eases back, closing nothing', await until(async () => !((await card.getAttribute('style')) || '').includes('translate')) &&
      (await regions()).tabs.some((t) => t.id === small));
  }
  await swipeCard(visibleCards.nth(0), 40, true);
  check('a short one puts it back, and does not open it', await until(async () => (await regions()).tabs.some((t) => t.id === small)) && await switcher.isVisible());
  // A lifted card over another shrinks to 0.6 so that one shows, outlined and washed in the
  // accent as where it would go; moved off, both step back.
  {
    // At rest first: the swipe let go short above is still easing back.
    await until(() => visibleCards.nth(0).evaluate((e) => e.style.transform === '' && e.getAnimations().length === 0));
    const a = await visibleCards.nth(0).boundingBox();
    const b = await visibleCards.nth(1).boundingBox();
    const target = () => visibleCards.nth(1).evaluate((e) => e.classList.contains('drop-target'));
    await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2);
    await page.mouse.down();
    await page.waitForTimeout(500);
    for (let i = 1; i <= 8; i++) await page.mouse.move(a.x + a.width / 2 + ((b.x - a.x) * i) / 8, a.y + a.height / 2 + ((b.y - a.y) * i) / 8);
    const size = () => visibleCards.nth(0).evaluate((e) => e.style.scale);
    const wash = () => visibleCards.nth(1).evaluate((e) => getComputedStyle(e).backgroundColor);
    const plain = await visibleCards.nth(2).evaluate((e) => getComputedStyle(e).backgroundColor).catch(() => '');
    check('a lifted card over another outlines that one in the accent', await target());
    check('and shrinks to 0.6 so most of it shows, its surface washed in the accent', (await size()) === '0.6' && await until(async () => (await wash()) !== plain), `${await size()} ${await wash()} ${plain}`);
    await page.mouse.move(a.x + a.width / 2 + 20, a.y + a.height / 2 + 20);
    check('moved off it, the outline goes and the card is its lifted size', !(await target()) && (await size()) === '1.04', await size());
    // Over the bars, not cut off by them: what is drawn at a point of it up there is the card,
    // and its place in the grid stays held.
    const overAll = (at) => visibleCards.nth(0).evaluate((e, p) => e.contains(document.elementFromPoint(p.x, p.y)), at);
    const second = (await visibleCards.nth(1).boundingBox()).x;
    await page.mouse.move(a.x + a.width / 2, 24);
    check('dragged over the top bar it is drawn over it', await until(() => overAll({ x: a.x + a.width / 2, y: 24 })));
    await page.mouse.move(a.x + a.width / 2, H - 24);
    check('and over the bar at the foot', await until(() => overAll({ x: a.x + a.width / 2, y: H - 24 })));
    check('its place in the grid held meanwhile, the next card where it was', second === b.x && (await visibleCards.nth(1).boundingBox()).y === b.y, JSON.stringify({ was: b, now: await visibleCards.nth(1).boundingBox() }));
    await page.mouse.up();
    check('let go over none, it eases back to its place', await until(async () => !((await visibleCards.nth(0).getAttribute('style')) || '').includes('translate')) &&
      (await switcher.locator('[data-group]').filter({ visible: true }).count()) === 0);
    const home = async () => JSON.stringify(await visibleCards.nth(0).boundingBox());
    check('and is a card of the grid again, where it was', await until(async () => (await visibleCards.nth(0).getAttribute('popover')) === null && (await home()) === JSON.stringify(a)), `${await home()} ${JSON.stringify(a)}`);
  }
  // A card past the grid's right edge leaves the screen; nothing scrolls sideways to it.
  {
    const c = await visibleCards.nth(1).boundingBox();
    const y = c.y + c.height / 2;
    await page.mouse.move(c.x + c.width / 2, y);
    await page.mouse.down();
    await page.mouse.move(c.x + c.width / 2 + 40, y);
    const out = (await visibleCards.nth(1).boundingBox()).x + c.width;
    await page.mouse.wheel(200, 0);
    await page.waitForTimeout(200);
    const grid = await switcher.locator('.grid').evaluate((e) => ({ left: e.scrollLeft, bar: e.offsetHeight - e.clientHeight }));
    check('a card past the right edge leaves the screen, the grid not scrolling to it nor showing a scrollbar', out > W && grid.left === 0 && grid.bar === 0, JSON.stringify({ out, ...grid }));
    await page.waitForTimeout(200);
    await page.mouse.up();
    await until(async () => !((await visibleCards.nth(1).getAttribute('style')) || '').includes('translate'));
  }
  const [x, y2] = [Number(await visibleCards.nth(0).getAttribute('data-tab')), Number(await visibleCards.nth(1).getAttribute('data-tab'))];
  await dragCard(visibleCards.nth(0), visibleCards.nth(1));
  check('a card held and dropped on another makes a group of the two', await until(async () => (await switcher.locator('[data-group]').filter({ visible: true }).count()) === 1 &&
    (await switcher.locator('[data-group] .member').evaluateAll((els) => els.map((e) => Number(e.dataset.tab)).sort().join())) === [x, y2].sort().join()));
  await page.keyboard.press('Escape');

  // Slice 6: the bars slide away while the page scrolls down, and give the page their room;
  // they come back when it scrolls up, or for another tab.
  const pageRect = async () => (await regions()).visible[0].rect;
  const act = (await regions()).active;
  // With the bars: down to the toolbar, or to the strip while the tab is in a group.
  const foot = async () => H - 48 - ((await strip.isVisible()) ? 49 : 0);
  await until(async () => (await pageRect()).y + (await pageRect()).h === await foot());
  const withBars = await pageRect();
  // The shell lets go of a direction while the bars' own resize settles (data-settling on
  // the window); a person's scroll comes after it.
  const settled = () => w.shell().evaluate(() => !document.querySelector('.window[data-settling]'));
  const scroll = async (direction) => {
    await until(settled);
    await fire('scroll', direction, { tab: act });
  };
  // The page's room changes only while the bars cover it. The shell's frame notes each
  // change of the toolbar's classes as it happens, with where the page's part ends then and
  // whether the toolbar is still moving.
  await w.shell().evaluate(() => {
    const foot = document.querySelector('.bars.foot');
    const state = () => ({ over: foot.classList.contains('over'), away: foot.classList.contains('away') });
    let was = state();
    window.barsSeen = [];
    new MutationObserver(() => {
      const now = state();
      if (now.over === was.over && now.away === was.away) return;
      was = now;
      window.barsSeen.push({ ...now, pageFoot: Math.round(document.querySelector('main').getBoundingClientRect().bottom), moving: foot.getAnimations().length > 0, transform: getComputedStyle(foot).transform });
    }).observe(foot, { attributes: true, attributeFilter: ['class'] });
    // Waits for the bars to settle where the shell last asked for them (data-bars), the
    // resize's pause over and nothing moving, and says how they are; in 5 s at most, saying
    // what holds them.
    window.barsSettled = () => new Promise((resolve) => {
      const until = Date.now() + 5000;
      const look = () => {
        const win = document.querySelector('.window');
        const settling = win.hasAttribute('data-settling');
        const moving = foot.getAnimations().length > 0;
        const hidden = win.dataset.bars === 'hidden';
        const there = state().over === hidden && state().away === hidden;
        if (!settling && !moving && there) resolve(state());
        else if (Date.now() > until) resolve({ ...state(), stuck: { settling, moving, asked: win.dataset.bars } });
        else setTimeout(look, 16);
      };
      setTimeout(look, 50);
    });
  });
  // The changes seen, once there are two: the room and the slide, one way.
  const seen = async () => {
    await until(async () => (await w.shell().evaluate(() => window.barsSeen.length)) >= 2);
    return w.shell().evaluate(() => window.barsSeen.splice(0));
  };
  await scroll('down');
  check('scrolling down, the bars go and the page takes the window to its foot', await until(async () => {
    const v = await pageRect();
    return v.y === withBars.y && v.y + v.h === H;
  }), JSON.stringify(await pageRect()));
  const going = await seen();
  check('going, the page takes their room under them first, and only then do they slide off it',
    going.length === 2 && going[0].over && !going[0].away && going[0].pageFoot === H && going[1].over && going[1].away, JSON.stringify(going));
  await shots('scrolled');
  await scroll('up');
  check('scrolling up, they come back', await until(async () => JSON.stringify(await pageRect()) === JSON.stringify(withBars) && (await box('.toolbar')).bottom === H), JSON.stringify({ now: await pageRect(), withBars, bar: await box('.toolbar') }));
  const coming = await seen();
  check('coming back, they slide in over the page, and it gives their room back only once they are in',
    coming.length === 2 && coming[0].over && !coming[0].away && !coming[1].over && !coming[1].away && !coming[1].moving && coming[1].transform === 'none', JSON.stringify(coming));
  // In the shell's frame: wait for the bars to settle, the resize's pause over and nothing
  // moving, and say how they are.
  // Content's report of the resize itself comes at once: the shell's frame hands it in, as
  // Go would send it, the moment the page takes the bars' room or gives it back.
  const echo = (over, direction) => w.shell().evaluate(({ over, direction, tab }) => {
    window.barsAnswer = new Promise((resolve) => {
      const foot = document.querySelector('.bars.foot');
      const seen = new MutationObserver(() => {
        if (foot.classList.contains('over') !== over) return;
        seen.disconnect();
        window.__shellReceive(JSON.stringify({ t: 'scroll', tab, direction }));
        resolve(window.barsSettled());
      });
      seen.observe(foot, { attributes: true, attributeFilter: ['class'] });
      setTimeout(() => resolve({ never: over ? 'took the room' : 'gave it back' }), 5000);
    });
  }, { over, direction, tab: act });
  const barsAnswer = () => w.shell().evaluate(() => window.barsAnswer);
  await until(settled);
  await echo(true, 'up');
  await fire('scroll', 'down', { tab: act });
  const afterUp = await barsAnswer();
  check('scrolling up just as the page took their room is the resize\'s own, and they stay away', afterUp.over && afterUp.away, JSON.stringify(afterUp));
  await until(settled);
  await echo(false, 'down');
  await fire('scroll', 'up', { tab: act });
  const afterDown = await barsAnswer();
  check('and scrolling down just as it gave the room back leaves them there', !afterDown.over && !afterDown.away, JSON.stringify(afterDown));
  // A change of mind mid-slide turns the bars round where they are. The shell's frame asks
  // for the other way as the slide starts, and notes every change on the way.
  const turn = (first, then) => w.shell().evaluate(({ first, then }) => new Promise((resolve) => {
    const foot = document.querySelector('.bars.foot');
    const changes = [];
    const away = first.t === 'scroll' && first.direction === 'down';
    const watch = new MutationObserver(() => {
      changes.push({ over: foot.classList.contains('over'), away: foot.classList.contains('away') });
    });
    watch.observe(foot, { attributes: true, attributeFilter: ['class'] });
    const started = new MutationObserver(() => {
      if (foot.classList.contains('away') !== away) return;
      started.disconnect();
      window.__shellReceive(JSON.stringify(then));
      window.barsSettled().then((end) => {
        watch.disconnect();
        resolve({ changes, end });
      });
    });
    started.observe(foot, { attributes: true, attributeFilter: ['class'] });
    setTimeout(() => resolve({ never: 'started', changes }), 5000);
    window.__shellReceive(JSON.stringify(first));
  }), { first, then });
  const barsSettled = () => w.shell().evaluate(() => window.barsSettled());
  await barsSettled();
  const outThenIn = await turn({ t: 'scroll', tab: act, direction: 'down' }, { t: 'focusAddressBar' });
  check('called back as they slide off, they come back from where they are, and the page gives their room back once they are in',
    outThenIn.end && !outThenIn.end.over && !outThenIn.end.away && outThenIn.changes.at(-1).over === false && outThenIn.changes.at(-2)?.away === false, JSON.stringify(outThenIn));
  await page.keyboard.press('Escape');
  await until(async () => !(await inField()) && JSON.stringify(await pageRect()) === JSON.stringify(withBars));
  await scroll('down');
  check('with the address left, scrolling down sends them away once more', await until(async () => (await pageRect()).h > withBars.h), JSON.stringify(await pageRect()));
  await barsSettled();
  const inThenOut = await turn({ t: 'scroll', tab: act, direction: 'up' }, { t: 'scroll', tab: act, direction: 'down' });
  check('scrolled down as they slide in, they go again from where they are, and the page keeps their room all along',
    inThenOut.end?.over && inThenOut.end.away && inThenOut.changes.every((c) => c.over), JSON.stringify(inThenOut));
  await w.shell().evaluate((tab) => window.__shellReceive(JSON.stringify({ t: 'scroll', tab, direction: 'up' })), act);
  await until(async () => JSON.stringify(await pageRect()) === JSON.stringify(withBars));
  await scroll('down');
  check('scrolling down after that sends them away again', await until(async () => (await pageRect()).h > withBars.h));
  await fire('navigate', 'https://example.com/scrolled/next', { tab: act });
  check('a page that starts loading brings them back', await until(async () => (await box('.toolbar')).bottom === H && JSON.stringify(await pageRect()) === JSON.stringify(withBars)));
  await until(async () => !(await active()).loading);
  await scroll('down');
  check('and down again, they go', await until(async () => (await pageRect()).h > withBars.h));
  await fire('key', 'focusAddressBar', { tab: act });
  check('the address bar called for brings them back', await until(async () => (await box('.toolbar')).bottom === H && await inField()));
  await page.keyboard.press('Escape');

  // The phone's back key closes what the shell has open, then goes back in the page.
  // A person's press comes a moment after the sheet opens, once the shell has told Go.
  const backKey = async () => {
    await settle(page);
    await fire('backKey');
  };
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  await backKey();
  check('the back key closes the switcher', await until(async () => !(await switcher.isVisible())));
  await menuButton.tap();
  await until(() => menu.isVisible());
  await backKey();
  check('and the menu', await until(async () => !(await menu.isVisible())));
  {
    // A sheet is all the keyboard and TalkBack can reach while it is up, and it has the keyboard
    // as it opens, which is what TalkBack goes to and reads (src/ui/over.js).
    const reader = () => ui.locator('body').evaluate((body) => {
      const at = body.ownerDocument.activeElement;
      const name = (el) => (el === body ? '' : el.getAttribute('aria-label') || el.textContent.trim());
      const free = [...body.querySelectorAll('button, input, [role="button"]')].filter((el) => !el.closest('[inert]') && el.checkVisibility({ visibilityProperty: true }));
      const dialog = [...body.querySelectorAll('[role="dialog"], [role="alertdialog"]')].at(-1);
      return { at: name(at), dialog: dialog?.getAttribute('aria-label') || '', within: !!dialog?.contains(at), outside: free.filter((el) => !dialog?.contains(el)).map(name) };
    });
    await menuButton.focus();
    await menuButton.tap();
    await until(() => menu.isVisible());
    // The button is named Menu too.
    await until(async () => (await reader()).within);
    let read = await reader();
    check('a sheet has the keyboard as it opens, so TalkBack reads its name', read.at === 'Menu' && read.within, JSON.stringify(read));
    check('and nothing behind it can be reached', read.outside.length === 0, JSON.stringify(read));
    for (let i = 0; i < 3; i++) await page.keyboard.press('Tab');
    read = await reader();
    check('Tab goes from one of its controls to the next', read.within && read.at !== 'Menu', JSON.stringify(read));
    await backKey();
    await until(async () => !(await menu.isVisible()));
    check('closed, the button that opened it has the keyboard again', await until(async () => (await reader()).at === (await menuButton.getAttribute('aria-label'))), JSON.stringify(await reader()));
    check('and everything can be reached again', (await reader()).outside.length > 3 && await ui.locator('[inert]').count() === 0, JSON.stringify(await reader()));
    // A site's question, with the keyboard the page's before it.
    await ui.locator('body').evaluate((body) => body.ownerDocument.activeElement.blur());
    await fire('permission', 'camera', { tab: (await regions()).active });
    const question = ui.getByRole('dialog', { name: /wants to use your camera$/ });
    await until(() => question.isVisible());
    check('a site\'s question has the keyboard, so TalkBack reads all of it', await until(async () => / wants to use your camera$/.test((await reader()).at)), JSON.stringify(await reader()));
    // What was being typed in the page as it opened.
    for (const k of ['a', 'Space', 'Enter']) await page.keyboard.press(k);
    await lib.settle(page);
    check('letters, Space and Enter typed as it opens don\'t answer it', await question.isVisible());
    await fire('confirm', 'Leave this page? What you typed will be lost.');
    const over = ui.getByRole('alertdialog');
    await until(() => over.isVisible());
    check('a dialog over it can be reached alone', await until(async () => (await reader()).within) && (await reader()).outside.length === 0, JSON.stringify(await reader()));
    await over.getByRole('button').first().tap();
    await until(async () => (await over.count()) === 0);
    check('and closed, the question has the keyboard again', await until(async () => / wants to use your camera$/.test((await reader()).at)), JSON.stringify(await reader()));
    await lib.settle(page);
    await question.getByRole('button', { name: 'Block' }).tap();
    check('Block answers it, and nothing is left out of reach', await until(async () => (await question.count()) === 0 && (await ui.locator('[inert]').count()) === 0));
    // The other way round: a site's question comes up under a dialog already there.
    await fire('confirm', 'Still there?');
    await until(() => over.isVisible());
    await fire('permission', 'microphone', { tab: (await regions()).active });
    const asks = await until(() => ui.locator('body').evaluate((body) => !!body.querySelector('[role="dialog"][aria-label$="wants to use your microphone"]')));
    await lib.settle(page);
    const next = ui.getByRole('dialog', { name: /wants to use your microphone$/ });
    const reached = await over.evaluate((d) => ({ out: !!d.closest('[inert]'), at: d.contains(d.ownerDocument.activeElement) }), null, { timeout: 2000 }).catch(() => ({ out: true }));
    check('a site\'s question that comes up under a dialog leaves the dialog in reach, and waits out of it', asks && !reached.out && reached.at && await next.evaluate((d) => !!d.closest('[inert]')), JSON.stringify({ asks, ...reached }));
    await backKey();
    check('the back key answers the dialog, not the question under it', await until(async () => (await over.count()) === 0) && (await next.count()) === 1, JSON.stringify({ over: await over.count(), next: await next.count() }));
    await backKey();
    check('which the next press closes', await until(async () => (await next.count()) === 0));
    await fire('confirm', 'Still there?');
    await until(() => over.isVisible());
    await fire('permission', 'microphone', { tab: (await regions()).active });
    await until(() => ui.locator('body').evaluate((body) => !!body.querySelector('[role="dialog"][aria-label$="wants to use your microphone"]')));
    await lib.settle(page);
    await over.getByRole('button').first().tap();
    check('so a tap answers the dialog, and the question is next, with the keyboard', await until(async () => (await over.count()) === 0 && (await next.count()) === 1 && (await reader()).within));
    await lib.settle(page);
    await page.waitForTimeout(600);
    await next.getByRole('button', { name: 'Block' }).tap();
    check('and nothing is left out of reach after it', await until(async () => (await next.count()) === 0 && (await ui.locator('[inert]').count()) === 0));
  }
  await field.tap();
  await until(inField);
  await backKey();
  check('and ends editing the address', await until(async () => !(await inField())));
  const here = await active();
  await fire('navigate', 'https://example.com/back/one', { tab: here.id });
  await until(async () => (await active()).url === 'https://example.com/back/one' && !(await active()).loading);
  await fire('navigate', 'https://example.com/back/two', { tab: here.id });
  await until(async () => (await active()).url === 'https://example.com/back/two' && !(await active()).loading);
  await backKey();
  check('with nothing open, it goes back in the page', await until(async () => (await active()).url === 'https://example.com/back/one'));

  // Slice 5: a long press on a link in the page. The shell draws the menu, a dense sheet: a
  // row of tiles, New tab first, then In group, which opens the link behind, in the tab's
  // group, starting one when it has none.
  const linkSheet = ui.getByRole('dialog', { name: 'Link' });
  await fire('menu', 'tab.new');
  await until(inField);
  await visit('example.com/article', 'https://example.com/article');
  const reader = (await regions()).active;
  const before5 = (await regions()).tabs.length;
  await fire('contextMenu', 'https://example.com/linked/one', { tab: reader });
  check('a long press on a link opens the shell\'s menu for it', await until(() => linkSheet.isVisible()));
  const tileNames = async (group) => (await linkSheet.getByRole('group', { name: group }).getByRole('menuitem').allInnerTexts()).map((t) => t.trim());
  check('its tiles are New tab, In group, Copy link, Download and Share', JSON.stringify(await tileNames('Link')) === JSON.stringify(['New tab', 'In group', 'Copy link', 'Download', 'Share']), JSON.stringify(await tileNames('Link')));
  check('and Copy link text is a row under them', await linkSheet.getByRole('menuitem', { name: 'Copy link text' }).isVisible());
  check('a plain link\'s one row of tiles has no heading', (await linkSheet.locator('.heading').count()) === 0);
  await shots('link');
  await linkSheet.getByRole('menuitem', { name: 'In group' }).tap();
  check('it opens the link behind, in a group with this tab', await until(async () => {
    const r = await regions();
    const opened = r.tabs.find((t) => t.url === 'https://example.com/linked/one');
    return r.tabs.length === before5 + 1 && r.active === reader && opened && (await stripTabs.count()) === 2;
  }), JSON.stringify((await regions()).tabs.map((t) => [t.id, t.url])));
  await fire('contextMenu', 'https://example.com/linked/two', { tab: reader });
  await linkSheet.getByRole('menuitem', { name: 'In group' }).tap();
  check('a second joins the same group, still behind', await until(async () => (await stripTabs.count()) === 3 && (await regions()).active === reader));
  await shots('link-group');
  await stripTabs.nth(2).tap();
  check('and the strip goes to it', await until(async () => (await active()).url === 'https://example.com/linked/two'));
  await fire('contextMenu', 'https://example.com/linked/three', { tab: (await regions()).active });
  await linkSheet.getByRole('menuitem', { name: 'New tab', exact: true }).tap();
  check('New tab opens it behind too', await until(async () => (await regions()).tabs.some((t) => t.url === 'https://example.com/linked/three')) &&
    (await active()).url === 'https://example.com/linked/two');
  await fire('contextMenu', 'https://example.com/linked/four', { tab: (await regions()).active });
  await until(() => linkSheet.isVisible());
  await backKey();
  check('the back key closes the link menu', await until(async () => !(await linkSheet.isVisible())));

  // While the phone's soft keyboard is up the bars under the page step aside, so a dialog or
  // a field in the page has the room down to it; the toolbar stays while its own address
  // field has the keyboard.
  const toolbar = ui.getByRole('group', { name: 'Toolbar' });
  const pageBottom = async () => {
    const v = (await regions()).visible[0].rect;
    return v.y + v.h;
  };
  const barsOn = await pageBottom();
  await fire('keyboard', 'up');
  check('the keyboard up puts the toolbar aside, and the page takes its room', await until(async () => !(await toolbar.isVisible()) && (await pageBottom()) > barsOn),
    JSON.stringify({ barsOn, now: await pageBottom() }));
  await fire('keyboard', 'down');
  check('the keyboard down brings it back, and the page gives the room back', await until(async () => (await toolbar.isVisible()) && (await pageBottom()) === barsOn));
  await field.tap();
  await until(inField);
  await fire('keyboard', 'up');
  check('the address field in edit keeps the toolbar with the keyboard up', (await until(inField)) && (await toolbar.isVisible()));
  await backKey();
  await fire('keyboard', 'down');
  await until(async () => !(await inField()));

  // A page that fails, crashes or is blocked gets a plain notice over it, not a blank.
  const notice = ui.getByRole('alert');
  const nowTab = (await regions()).active;
  await fire('fail', 'not-found ERR_NAME_NOT_RESOLVED', { tab: nowTab });
  check('a page that fails to load says so over it, with the error and Try again', await until(async () => (await notice.isVisible()) &&
    /Can't find/.test(await notice.innerText()) && /ERR_NAME_NOT_RESOLVED/.test(await notice.innerText())), await notice.innerText().catch(() => ''));
  check('a press on the notice reaches the shell', await until(async () => {
    const b = await notice.boundingBox();
    return (await regions({ x: b.x + b.width / 2, y: b.y + 20 })).hit === 'shell';
  }));
  await shots('failed');
  await notice.getByRole('button', { name: 'Try again' }).tap();
  check('Try again loads the page again, and the notice goes', await until(async () => !(await notice.isVisible())));
  await fire('crash', '', { tab: nowTab });
  check('a page that crashed says so, with Reload', await until(async () => (await notice.isVisible()) && /crashed/.test(await notice.innerText())));
  await notice.getByRole('button', { name: 'Details' }).tap(); // does: noticeAction details
  check('Details opens the Report tab over it', await until(async () => {
    const r = await regions();
    return r.report > 0 && r.active === r.report;
  }));
  const reportPage = page.frameLocator('iframe.our-page[data-page="report"]');
  check('the Report page shows the crash report, and says nothing has been sent', await until(async () =>
    (await reportPage.locator('pre').textContent().catch(() => '')).includes("This run's timeline") &&
    (await reportPage.getByText('Nothing has been sent').isVisible().catch(() => false))));
  await reportPage.getByRole('button', { name: 'Save report' }).tap();
  await until(async () => (await regions()).published);
  const saved = (await regions()).published;
  check('its Save report keeps the report as a finished download, for the engine to put in the phone\'s Downloads',
    /Downloads\/project-b-report-.*Z\.txt$/.test(saved || '') && fs.readFileSync(saved, 'utf8').includes("This run's timeline"), saved);
  const savedBar = ui.getByRole('group', { name: 'Download' });
  check('and the download bar says the crash report is saved to Downloads, with Open', await until(async () =>
    (await savedBar.innerText().catch(() => '')).includes('Crash report saved to Downloads') && (await savedBar.getByRole('button', { name: 'Open' }).isVisible())),
    await savedBar.innerText().catch(() => ''));
  await reportPage.getByRole('button', { name: 'Back' }).tap(); // does: close
  check('its ← leaves the Report tab, and the crashed page shows again', await until(async () => (await regions()).report === 0 && (await notice.isVisible())));
  await notice.getByRole('button', { name: 'Reload' }).tap();
  check('Reload brings it back', await until(async () => !(await notice.isVisible()) && !(await active()).crashed));

  // The back key with nothing open: back in the page, then on a tab with no history the
  // tab closes and the one used before it shows, down to the last tab, whose closing closes
  // the window, and on a phone the app (tools/drive_android.py checks that).
  await settle(page);
  const hadTabs = (await regions()).tabs.length;
  const used = (await regions()).active;
  await fire('menu', 'tab.new');
  await until(async () => (await regions()).tabs.length === hadTabs + 1);
  await visit('example.com/fresh', 'https://example.com/fresh');
  const fresh = (await regions()).active;
  // Back to the new tab's blank page first, then the tab has no history left.
  for (let i = 0; i < 3 && (await regions()).tabs.some((t) => t.id === fresh); i++) {
    await backKey();
    await until(async () => !(await regions()).tabs.some((t) => t.id === fresh), 1500);
  }
  check('the back key on a tab with no history closes it, and the tab used before it shows', await until(async () =>
    !(await regions()).tabs.some((t) => t.id === fresh) && (await regions()).active === used), JSON.stringify({ used, now: (await regions()).active }));
  for (let i = 0; i < 40 && (await regions()).tabs.length > 1; i++) {
    const n = (await regions()).tabs.length;
    await backKey();
    await until(async () => (await regions()).tabs.length < n || (await active())?.url !== undefined, 3000);
  }
  check('back after back closes every tab but the last', await until(async () => (await regions()).tabs.length === 1 && !(await regions()).closed));
  // A page's dialog: in the middle over the dimmed window, its buttons a finger's size,
  // and the back key answers it no, as Android's dialogs go.
  const ask = ui.getByRole('alertdialog');
  const answers = async () => (await regions()).dialogAnswers || [];
  await fire('confirm', 'Leave this page? What you typed will be lost.');
  check('a page\'s confirm shows as an alertdialog', await until(() => ask.isVisible()));
  const asked = await ask.boundingBox();
  check('in the middle of the screen', Math.abs(asked.x + asked.width / 2 - W / 2) < 2 && Math.abs(asked.y + asked.height / 2 - H / 2) < 2, JSON.stringify(asked));
  await shots('dialog');
  const had = (await answers()).length;
  await backKey();
  check('the back key answers it Cancel', await until(async () => (await answers()).length === had + 1 && (await answers()).at(-1).ok === false));
  check('and it goes', await until(async () => (await ask.count()) === 0));
  // Our own passkeys (docs/passkeys.md): on a phone the only way, drawn as a dialog. Save,
  // the OS's check, the site's passkeys as rows, and a site with none refused at once.
  const passkeys = async (action) => ((await regions()).passkeyAnswers || []).filter((x) => x.action === action);
  const texts = async () => ask.locator('.buttons button').allInnerTexts();
  await fire('passkey', 'get only');
  check('a sign-in for a site with no passkey here is refused, with no dialog', await until(async () => (await passkeys('cancel')).length === 1) && (await ask.count()) === 0);
  await fire('passkey', 'create only');
  check('a page making a passkey is asked to save it in Project B', (await until(() => ask.isVisible())) && (await ask.getAttribute('aria-label')) === 'Create a passkey' && (await ask.locator('p').first().innerText()) === 'Save a passkey for example.com in Project B?' && JSON.stringify(await texts()) === '["Cancel","Save"]', JSON.stringify(await texts()));
  await shots('passkey-save');
  // A step takes no press in its first half second (sdk/question.js), nor a new one in its place.
  const calm = async (button) => {
    await settle(page);
    await until(() => ask.evaluate((el) => !el.hasAttribute('data-waiting')));
    await button.tap();
  };
  const waits = () => ask.evaluate((el) => el.hasAttribute('data-waiting')).catch(() => false);
  await calm(ask.getByRole('button', { name: 'Save' }));
  check('Save has the OS check the person, and the passkey is made', await until(async () => (await passkeys('made')).length === 1 && (await ask.count()) === 0), JSON.stringify((await regions()).passkeyAnswers));
  check('the OS was asked by the site\'s name', JSON.stringify((await regions()).personChecks.at(-1)) === '{"Reason":"save a passkey for example.com","Title":"Save your passkey","Subtitle":"example.com"}');
  await fire('passkey', 'get only');
  const mine = ask.locator('button.account');
  check('a sign-in shows the site\'s passkeys here, a row each, with Cancel alone', (await until(() => ask.isVisible())) && (await ask.getAttribute('aria-label')) === 'Sign in to example.com' && (await mine.count()) === 1 && (await mine.first().innerText()).replace(/\s+/g, ' ') === 'Asha Rao asha@example.com' && JSON.stringify(await texts()) === '["Cancel"]', JSON.stringify(await texts()));
  check('a row is a finger\'s height', (await mine.first().boundingBox()).height >= 48);
  await shots('passkey-own');
  await calm(mine.first());
  check('a tap on a row signs in with it', await until(async () => (await passkeys('signed')).length === 1 && (await ask.count()) === 0), JSON.stringify((await regions()).passkeyAnswers));
  await fire('personCheck', 'noScreenLock');
  await fire('passkey', 'create only user=work');
  await until(() => ask.isVisible());
  check('a passkey\'s question waits as it comes', await waits());
  const saveAt = await ask.getByRole('button', { name: 'Save' }).boundingBox();
  for (let i = 0; i < 4; i++) {
    await page.touchscreen.tap(saveAt.x + saveAt.width / 2, saveAt.y + saveAt.height / 2);
    await page.waitForTimeout(100);
  }
  check('taps on Save as it comes do nothing', (await ask.getAttribute('aria-label')) === 'Create a passkey' && (await waits()));
  await calm(ask.getByRole('button', { name: 'Save' }));
  check('with no screen lock, Save says to set one, with Close alone', await until(async () => (await ask.getAttribute('aria-label').catch(() => '')) === 'Set a screen lock first' && JSON.stringify(await texts()) === '["Close"]'), JSON.stringify(await texts()));
  check('and the step in its place waits anew', await waits());
  await shots('passkey-no-lock');
  await calm(ask.getByRole('button', { name: 'Close' }));
  check('Close ends the request', await until(async () => (await ask.count()) === 0 && (await passkeys('ownFailed')).at(-1)?.text === 'no-screen-lock'));
  await fire('personCheck', 'verified');
  await fire('signin', 'Staff only');
  await until(() => ask.isVisible());
  check('a sign-in starts with the keyboard in Username', await until(async () => (await w.shell().evaluate(() => document.activeElement?.id)) === 'm-sign-in-user'));
  await shots('sign-in');
  // The room the keyboard leaves: the card's title and buttons stay in sight, and only
  // what is between them scrolls.
  await w.page.setViewportSize({ width: W, height: 300 });
  const room = await ask.evaluate((el) => {
    const inSight = (n) => { const r = n.getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight; };
    const body = el.querySelector('.body');
    return { title: inSight(el.querySelector('h2')), buttons: inSight(el.querySelector('.buttons')), scrolls: body.scrollHeight > body.clientHeight, whole: el.scrollHeight <= el.clientHeight };
  });
  check('with little room, as over the keyboard, its title and buttons stay in sight and only its body scrolls', room.title && room.buttons && room.scrolls && room.whole, JSON.stringify(room));
  await w.page.setViewportSize({ width: W, height: H });
  await backKey();
  check('and the back key answers it no too', await until(async () => (await answers()).at(-1).ok === false && (await ask.count()) === 0));

  // Over a sheet, the back key is the dialog's, not the sheet's behind it.
  await menuButton.tap();
  await until(() => menu.isVisible());
  await fire('confirm', 'Leave this page? What you typed will be lost.');
  await until(() => ask.isVisible());
  const answered = (await answers()).length;
  await backKey();
  check('over a sheet too, with one press, and the sheet behind it stays', await until(async () => (await answers()).length === answered + 1 && (await ask.count()) === 0) &&
    (await answers()).at(-1).ok === false && await menu.isVisible(), JSON.stringify({ answers: (await answers()).slice(answered), asks: await ask.count(), sheet: await menu.isVisible() }));
  await backKey();
  check('which the next press closes', await until(async () => !(await menu.isVisible())));

  // A download seen as it happens: a bar over the foot of the page, above the toolbar,
  // "big.zip", its name alone, then "big.zip downloaded" with Open; a failed one says so with
  // Retry. What it says is kept as it changes, as a mock download takes a moment. The
  // first, while notifications aren't allowed, offers them, once, with Allow only.
  const dlBar = ui.getByRole('group', { name: 'Download' });
  await w.shell().evaluate(() => {
    window.barSaid = [];
    new MutationObserver(() => {
      const t = document.querySelector('[role=group][aria-label=Download] .words')?.textContent.trim();
      if (t && window.barSaid.at(-1) !== t) window.barSaid.push(t);
    }).observe(document.body, { subtree: true, childList: true, characterData: true });
  });
  const barSaid = () => w.shell().evaluate(() => window.barSaid);
  // A press on the bar reaches it once the bar has risen into place and the window routes
  // that point to the shell, its first half second over (sdk/question.js): its region goes to Go, and back to the window, a moment after
  // it draws. Pressed before, it goes to the page, and the bar never feels it.
  const barPressable = async (dx, dy) => {
    await until(async () => (await dlBar.evaluate((el) => el.getAnimations().length === 0 && !el.hasAttribute('data-waiting')).catch(() => false)));
    const b = await dlBar.boundingBox();
    await until(async () => (await regions({ x: Math.round(b.x + dx), y: Math.round(b.y + dy) })).hit === 'shell');
    return b;
  };
  // Its bytes held, so the offer stays up through its pictures; failed after, to be done.
  // It starts with the keyboard up, as one from the address does: the bar keeps its news out
  // of sight until the keyboard goes. The mock is a Mac, which allows the app's notifications
  // from the start; here it is a new phone, which hasn't been asked.
  await fire('mediaOS', 'unasked');
  await fire('keyboard', 'up');
  await fire('download', 'https://example.com/files/offered.zip');
  await fire('downloadsStall');
  await page.waitForTimeout(500);
  check('a download starting with the keyboard up keeps its bar out of sight', (await barSaid()).at(-1) === 'Downloading offered.zip' && !(await dlBar.isVisible()), JSON.stringify(await barSaid()));
  await fire('keyboard', 'down');
  check('the first download offers notifications on its bar, on a line of its own, with Allow only', await until(async () => (await barSaid()).at(-1) === 'Downloading offered.zip' &&
    (await dlBar.locator('.ask').textContent()) === 'Show progress in notifications?' &&
    (await dlBar.getByRole('button').count()) === 1 && (await dlBar.getByRole('button', { name: 'Allow' }).isVisible())), JSON.stringify(await barSaid()));
  await shots('download-offer');
  // The bar takes no press in its first half second (sdk/question.js).
  await until(() => dlBar.evaluate((el) => !el.hasAttribute('data-waiting')));
  await dlBar.getByRole('button', { name: 'Allow' }).tap();
  check('Allow asks the system, and the bar goes', await until(async () => (await regions()).notificationsAllowed === true && !(await dlBar.isVisible())), JSON.stringify((await regions()).notificationsAllowed));
  await fire('downloadsFail');
  await until(async () => (await barSaid()).at(-1) === "Couldn't download offered.zip: the connection stopped");
  await fire('download', 'https://example.com/files/big.zip');
  check('a download starting says big.zip in a bar, its name alone, with no offer again', await until(async () => (await barSaid()).includes('big.zip')), JSON.stringify(await barSaid()));
  check('and once done, big.zip downloaded, with Open', await until(async () => (await barSaid()).at(-1) === 'big.zip downloaded' && (await dlBar.getByRole('button', { name: 'Open' }).isVisible())), JSON.stringify(await barSaid()));
  const early = await dlBar.getByRole('button', { name: 'Open' }).boundingBox();
  await page.mouse.click(early.x + early.width / 2, early.y + early.height / 2);
  await page.waitForTimeout(100);
  check('a press on Open as it comes does nothing', await dlBar.isVisible());
  // Where it ends once it has risen.
  const barBox = await dlBar.evaluate(async (el) => {
    await Promise.all(el.getAnimations().map((a) => a.finished));
    return el.getBoundingClientRect().toJSON();
  });
  const toolTop = (await box('.toolbar')).top;
  check('the bar lies over the page, just above the toolbar', barBox.bottom <= toolTop && barBox.bottom > toolTop - 24, JSON.stringify({ barBox, toolTop }));
  check('a press on it reaches the shell', (await regions({ x: barBox.x + 40, y: barBox.y + barBox.height / 2 })).hit === 'shell');
  await dlBar.getByRole('button', { name: 'Open' }).tap();
  check('Open opens the file, as the Downloads page\'s Open does, and the bar goes', await until(async () => ((await regions()).openedFiles || []).some((f) => f.endsWith('big.zip')) && !(await dlBar.isVisible())), JSON.stringify((await regions()).openedFiles));
  // A download whose bytes stop: Pause and Cancel on the bar while it runs, and no Retry,
  // which is for one that failed; Cancel stops it, and the bar goes. On a phone they are
  // icons (docs/ux-guide.md): Pause two bars, Cancel a square, as stop is, since a cross is
  // Remove; each named for TalkBack and when held, the name whole with no "Downloading".
  const stalled = 'a-long-name-for-a-stalled-download-of-2026.zip';
  await fire('download', `https://example.com/files/${stalled}`);
  await fire('downloadsStall');
  const barButtons = () => dlBar.locator('.acts button').evaluateAll((l) => l.map((b) => b.getAttribute('aria-label') || b.textContent.trim()));
  check('a running download has Pause and Cancel on its bar, and no Retry', await until(async () => (await barSaid()).at(-1) === stalled &&
    (await dlBar.isVisible()) && JSON.stringify(await barButtons()) === '["Pause","Cancel"]'), JSON.stringify([await barSaid(), await barButtons().catch(() => [])]));
  // The bar goes 2 seconds after its news: held, on its words, it stays for the checks and
  // the pictures, as it does for a finger.
  const held = await barPressable(64, 24);
  // What the shell heard while held, so a bar gone before the lift says why: a pointercancel
  // or an early pointerup ends the hold, and the news' 2 seconds start then.
  await dlBar.evaluate((el) => {
    const w = el.ownerDocument.defaultView;
    w.__heard = [];
    const t0 = w.performance.now();
    for (const type of ['pointerdown', 'pointerup', 'pointercancel', 'lostpointercapture', 'contextmenu']) {
      w.addEventListener(type, (e) => w.__heard.push(`${type}:${e.pointerType || ''}@${Math.round(w.performance.now() - t0)}`), true);
    }
  });
  // Read from the shell's window, not through the bar, which may be gone by then.
  const heard = () => w.shell().evaluate(() => (window.__heard || []).join(' ')).catch((e) => `(unread: ${e.message.split('\n')[0]})`);
  await page.mouse.move(held.x + 64, held.y + 24);
  await page.mouse.down();
  const pressedAt = Date.now();
  check('its name whole, with no word Downloading', !(await dlBar.innerText()).includes('Downloading') &&
    (await dlBar.locator('.words').evaluate((el) => el.scrollHeight <= el.clientHeight + 1)), await dlBar.innerText());
  const iconOf = (name) => dlBar.getByRole('button', { name }).locator('path').getAttribute('d');
  check('Pause and Cancel are icons, no words: two bars, and a square for Cancel, not a cross',
    (await dlBar.locator('.acts button').allTextContents()).every((t) => !t.trim()) &&
    (await iconOf('Pause')) === 'M9 6v12M15 6v12' && (await iconOf('Cancel')) === 'M7 7h10v10H7z',
    JSON.stringify([await iconOf('Pause'), await iconOf('Cancel')]));
  const round = await dlBar.getByRole('button', { name: 'Cancel' }).evaluate((el) => {
    const c = getComputedStyle(el);
    return { w: el.offsetWidth, h: el.offsetHeight, r: c.borderRadius, edge: c.borderTopWidth };
  });
  check('each a 44px round button in a 48px target', round.w === 48 && round.h === 48 && round.r === '50%' && round.edge === '2px', JSON.stringify(round));
  await shots('download-running');
  const through = { shown: await dlBar.isVisible(), said: (await barSaid()).at(-1), heard: await heard() };
  check('held through the pictures, the bar is still there', through.shown, JSON.stringify(through));
  // A press on its name shorter than HOLD is a tap, which opens Downloads (DownloadBar.svelte,
  // held); the checks and pictures take about 360ms on an idle Mac, so the hold lasts past it.
  await page.waitForTimeout(Math.max(0, HOLD + 200 - (Date.now() - pressedAt)));
  await page.mouse.up();
  // Gone at the lift, what took it: the news' time, a tap on its name (the Downloads page), or a
  // sheet over it, which hides it.
  check('let go, it is still there, with Pause', await until(() => dlBar.getByRole('button', { name: 'Pause' }).isVisible(), 1000),
    JSON.stringify({ shown: await dlBar.isVisible(), said: (await barSaid()).at(-1), heard: await heard(), page: (await active())?.page,
      sheet: await w.shell().evaluate(() => [...document.querySelectorAll('[role=dialog]')].map((d) => d.getAttribute('aria-label'))) }));
  // Held, Pause shows its name, as Android's tooltip, and the lift doesn't press it: the bar
  // stays, where a press would put it away.
  const pauseBox = await dlBar.getByRole('button', { name: 'Pause' }).boundingBox();
  await page.mouse.move(pauseBox.x + 24, pauseBox.y + 24);
  await page.mouse.down();
  await page.waitForTimeout(700);
  const named = await ui.getByRole('tooltip').textContent().catch(() => '');
  check('held, Pause shows its name over it', named === 'Pause', named);
  for (const scheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: scheme });
    await page.screenshot({ path: path.join(lib.out, `${id}-download-hold-${scheme}.png`) });
  }
  await page.emulateMedia({ colorScheme: 'light' });
  await page.mouse.up();
  check('and the lift does not pause it: the bar stays, with Pause', (await dlBar.isVisible()) && JSON.stringify(await barButtons()) === '["Pause","Cancel"]', JSON.stringify(await barButtons().catch(() => [])));
  await dlBar.getByRole('button', { name: 'Cancel' }).tap();
  check('Cancel stops it, and the bar goes', await until(async () => !(await dlBar.isVisible())), JSON.stringify(await barSaid()));
  // A phone's network going (daily-driver.md, "Its network goes"): a bar that shows the
  // download says what it waits for, in place, with Resume and Cancel, and goes in its own
  // time; one that doesn't show stays away. The Downloads page and the new tab's row say it.
  await fire('download', 'https://example.com/files/film.mp4');
  await fire('downloadsStall');
  await until(async () => (await barSaid()).at(-1) === 'film.mp4' && (await dlBar.isVisible()));
  const waitBox = await barPressable(64, 24);
  await page.mouse.move(waitBox.x + 64, waitBox.y + 24);
  await page.mouse.down();
  const waitPressed = Date.now();
  await fire('downloadsWait', 'wifi');
  check('its network gone, a bar that shows it says Waiting for Wi-Fi, with Resume and Cancel', await until(async () => (await barSaid()).at(-1) === 'Waiting for Wi-Fi: film.mp4' &&
    JSON.stringify(await barButtons()) === '["Resume","Cancel"]'), JSON.stringify([await barSaid(), await barButtons().catch(() => [])]));
  for (const scheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: scheme });
    await page.screenshot({ path: path.join(lib.out, `${id}-download-waiting-${scheme}.png`) });
  }
  await page.emulateMedia({ colorScheme: 'light' });
  // Longer than HOLD, or the lift is a tap, which opens Downloads, where no bar shows.
  await page.waitForTimeout(Math.max(0, HOLD + 200 - (Date.now() - waitPressed)));
  await page.mouse.up();
  check('let go, it is still there, over the page', (await dlBar.isVisible()) && (await active()).page !== 'downloads', (await active()).page);
  await until(async () => !(await dlBar.isVisible()), 5000);
  const saidBefore = (await barSaid()).length;
  await fire('downloadsWait', '');
  await fire('downloadsWait', 'network');
  await page.waitForTimeout(1000);
  check('and one that isn\'t shown stays away as the network comes and goes', !(await dlBar.isVisible()) && (await barSaid()).length === saidBefore, JSON.stringify(await barSaid()));
  await fire('downloadsWait', '');
  await fire('downloadsFail');
  // A tap on the name: Downloads while it runs; the file once it's done.
  await fire('download', 'https://example.com/files/named.zip');
  await fire('downloadsStall');
  await until(async () => (await barSaid()).at(-1) === 'named.zip' && (await dlBar.isVisible()));
  await dlBar.locator('.name').tap();
  check('a tap on a running download\'s name opens Downloads', await until(async () => (await active()).page === 'downloads'));
  await fire('downloadsFail');
  await lib.closeTab((await regions()).active);
  await until(async () => (await active()).page !== 'downloads');
  await fire('download', 'https://example.com/files/opened.zip');
  await until(async () => (await barSaid()).at(-1) === 'opened.zip downloaded' && (await dlBar.isVisible()));
  await dlBar.locator('.name').tap();
  check('a tap on a done one\'s name opens the file', await until(async () => ((await regions()).openedFiles || []).some((f) => f.endsWith('opened.zip'))) && !(await dlBar.isVisible()),
    JSON.stringify((await regions()).openedFiles));
  await fire('download', 'https://example.com/files/broken.zip');
  await fire('downloadsFail');
  check('a download that fails says so, with Retry', await until(async () => (await barSaid()).at(-1) === "Couldn't download broken.zip: the connection stopped" && (await dlBar.getByRole('button', { name: 'Retry' }).isVisible())), JSON.stringify(await barSaid()));
  check('Retry alone, an icon: a circular arrow', JSON.stringify(await barButtons()) === '["Retry"]' && (await iconOf('Retry')) === 'M19 12a7 7 0 1 1-2.05-4.95M19 4.5V8h-3.5', JSON.stringify(await barButtons()));
  await dlBar.getByRole('button', { name: 'Retry' }).tap();
  check('Retry runs it again, and the bar says so as it ends', await until(async () => (await barSaid()).at(-1) === 'broken.zip downloaded' && (await dlBar.isVisible())), JSON.stringify(await barSaid()));
  // A swipe follows the finger (ui/swipeAway.js): short of the point of no return the bar is
  // whole and comes back; past it, armed, its contents at half and its surface solid, and let
  // go there it slides off. From the press until then it rides over the toolbar (main.lifted).
  // Gone within a second of the lift is the slide: let go, its news has two seconds again.
  const look = () =>
    dlBar.evaluate((el) => ({
      armed: el.classList.contains('armed'),
      transform: el.style.transform,
      surface: getComputedStyle(el).opacity,
      contents: getComputedStyle(el.firstElementChild).opacity,
      lifted: el.closest('main').classList.contains('lifted'),
    }));
  const b = await barPressable(40, 10);
  const high = (await dlBar.boundingBox()).height;
  await page.mouse.move(b.x + 40, b.y + 10);
  await page.mouse.down();
  await page.mouse.move(b.x + 40, b.y + 20, { steps: 4 });
  await page.waitForTimeout(150);
  const short = await look();
  check('a short drag down follows the finger, not armed, over the toolbar', short.transform === 'translate(0px, 10px)' && !short.armed && short.contents === '1' && short.lifted, JSON.stringify(short));
  await page.mouse.move(b.x + 40, b.y + 20);
  await page.mouse.up();
  check('let go short, it eases back and stays, back under the toolbar', await until(async () => { const l = await look(); return l.transform === '' && !l.lifted; }) && (await dlBar.isVisible()), JSON.stringify(await look()));
  const fb = await barPressable(40, 10);
  await page.mouse.move(fb.x + 40, fb.y + 10);
  await page.mouse.down();
  await page.mouse.move(fb.x + 40, fb.y + 10 + high / 2 + 10, { steps: 8 });
  await page.waitForTimeout(200);
  const armed = await look();
  check('past half its height down, it is armed: its contents at half, its surface solid', armed.armed && armed.contents === '0.5' && armed.surface === '1' && armed.lifted, JSON.stringify(armed));
  await page.mouse.up();
  check('let go armed, it slides off down and goes', await until(async () => !(await dlBar.isVisible()), 1000));
  await fire('download', 'https://example.com/files/sideways.zip');
  await until(() => dlBar.isVisible());
  const sb = await barPressable(40, 10);
  const wide = (await dlBar.boundingBox()).width;
  await page.mouse.move(sb.x + 40, sb.y + 10);
  await page.mouse.down();
  await page.mouse.move(sb.x + 40 + wide / 3 + 20, sb.y + 14, { steps: 10 });
  await page.waitForTimeout(200);
  const along = await look();
  check('sideways it follows along only, armed past a third of its width', along.transform === `translate(${wide / 3 + 20}px, 0px)` && along.armed && along.surface === '1', JSON.stringify(along));
  await page.mouse.up();
  check('and a swipe sideways slides it off', await until(async () => !(await dlBar.isVisible()), 1000));
  // A finger, not the mouse, in steps of 8px as a finger's touchmoves come: Chromium cancels a
  // touch's pointer after its first move unless the bar takes the touchmoves.
  await fire('download', 'https://example.com/files/touched.zip');
  await until(() => dlBar.isVisible());
  // Pressed once its rise has ended and the shell has the point, as the mouse's swipes are.
  const tb = await barPressable(40, 20);
  const f = await finger(page, tb.x + 40, tb.y + 20);
  await f.to(tb.x + 40, tb.y + tb.height / 2 + 64, 8);
  await page.waitForTimeout(200);
  const touched = await look();
  check('a finger down follows and arms the bar too, over the toolbar', touched.transform !== '' && touched.armed && touched.lifted, JSON.stringify(touched));
  await f.lift();
  check('and lifted armed, it slides off at once', await until(async () => !(await dlBar.isVisible()), 1000));
  // News goes after 2 seconds, but not while a finger holds it.
  // Pressed only once the bar is held.zip's: sideways.zip's end, put away while it ran, can
  // still come after, on a bar of its own that goes after its time.
  await fire('download', 'https://example.com/files/held.zip');
  await until(async () => (await barSaid()).at(-1)?.includes('held.zip') && (await dlBar.isVisible()));
  const hb = await barPressable(40, 10);
  await page.mouse.move(hb.x + 40, hb.y + 10);
  await page.mouse.down();
  await page.waitForTimeout(3500);
  check('a press keeps the bar while held, past its 2 seconds', await dlBar.isVisible());
  await page.mouse.up();
  check('and once let go it goes after its time', await until(async () => !(await dlBar.isVisible()), 5000));
  await fire('download', 'https://example.com/files/third.zip');
  check('another download brings it back', await until(() => dlBar.isVisible()));
  await page.mouse.click(4, H - 24);
  check('and a tap elsewhere puts it away', await until(async () => !(await dlBar.isVisible())));
  // A sheet that opens on its own, as a long press in the page opens one, puts it away
  // too, and it doesn't come back over what the person went on to.
  await fire('download', 'https://example.com/files/fourth.zip');
  await until(() => dlBar.isVisible());
  const pressSheet = ui.getByRole('dialog', { name: 'Link' });
  await fire('contextMenu', 'https://example.com/linked/sheet', { tab: (await regions()).active });
  check('a sheet opening puts it away, never under the bar', await until(async () => (await pressSheet.isVisible()) && !(await dlBar.isVisible())));
  await page.keyboard.press('Escape');
  check('and once the sheet closes it stays away', await until(async () => (await pressSheet.count()) === 0) && !(await dlBar.isVisible()));
  // Pictures of it, after the checks, as it lasts only a few seconds.
  await fire('download', 'https://example.com/files/picture.zip');
  await until(async () => (await barSaid()).at(-1) === 'picture.zip downloaded');
  await shots('download-bar');
  await fire('download', 'https://example.com/files/failing.zip');
  await fire('downloadsFail');
  await until(async () => (await barSaid()).at(-1) === "Couldn't download failing.zip: the connection stopped");
  await shots('download-failed');
  await page.mouse.click(4, H - 24);
  await until(async () => !(await dlBar.isVisible()));

  // The long-press sheet's other actions are Go's: Copy link, Share and Download for a link,
  // and for an image Copy image, Download, Share and Copy image address, its picture in the
  // head. A linked image has both rows of tiles.
  const press = async (what, item, group) => {
    await fire('contextMenu', JSON.stringify({ x: 40, y: 60, ...what }), { tab: (await regions()).active });
    await until(() => linkSheet.isVisible());
    const scope = group ? linkSheet.getByRole('group', { name: group }) : linkSheet;
    await scope.getByRole('menuitem', { name: item, exact: true }).tap();
    return until(async () => (await linkSheet.count()) === 0);
  };
  const aLink = { link: 'https://example.com/files/press.zip', linkText: 'The press file' };
  check('Copy link copies it, through Go, and the sheet goes', (await press(aLink, 'Copy link')) &&
    await until(async () => (await regions()).clipboard === aLink.link), (await regions()).clipboard);
  await press(aLink, 'Copy link text');
  check('Copy link text copies its words', await until(async () => (await regions()).clipboard === 'The press file'), (await regions()).clipboard);
  await press(aLink, 'Share');
  check('Share hands the link to the share sheet', await until(async () => (await regions()).sharedText === aLink.link), (await regions()).sharedText);
  await press(aLink, 'Download');
  check('Download starts it at once, with no Save As', await until(async () => (await barSaid()).includes('press.zip')), JSON.stringify(await barSaid()));
  await page.mouse.click(4, H - 24);
  await until(async () => !(await dlBar.isVisible()));

  const linked = { ...aLink, src: 'https://example.com/photo.png', media: 'image' };
  await fire('contextMenu', JSON.stringify({ x: 40, y: 60, ...linked }), { tab: (await regions()).active });
  const imageSheet = ui.getByRole('dialog', { name: 'Link' });
  await until(() => imageSheet.isVisible());
  check('a linked image has the link\'s tiles and the image\'s: New tab, Copy image, Download, Share', JSON.stringify(await tileNames('Image')) === JSON.stringify(['New tab', 'Copy image', 'Download', 'Share']) &&
    (await tileNames('Link')).length === 5, JSON.stringify([await tileNames('Link'), await tileNames('Image')]));
  check('and each row says whose it is, Link then Image', JSON.stringify(await imageSheet.locator('.heading').allInnerTexts()) === '["Link","Image"]',
    JSON.stringify(await imageSheet.locator('.heading').allInnerTexts()));
  check('and its picture shows in the head once Go has it', await until(async () => ((await imageSheet.locator('.thumb img').getAttribute('src').catch(() => '')) || '').startsWith('data:image/png;base64,')));
  check('Copy image address is a row', await imageSheet.getByRole('menuitem', { name: 'Copy image address' }).isVisible());
  await shots('linked-image');
  await imageSheet.getByRole('menuitem', { name: 'Copy image', exact: true }).tap();
  check('Copy image puts the image itself on the clipboard', await until(async () => /shared\/image-\d+\.png$/.test((await regions()).copiedImage || '')), (await regions()).copiedImage);
  await press(linked, 'Share', 'Image');
  check('the image\'s Share hands the image file to the share sheet', await until(async () => /shared\/image-\d+\.png$/.test((await regions()).shared || '')), (await regions()).shared);
  await press(linked, 'Copy image address');
  check('Copy image address copies its address', await until(async () => (await regions()).clipboard === linked.src), (await regions()).clipboard);

  // Downloads: always in the menu, with how many are running, and it opens the Downloads
  // page, a tab of ours, its title where the address goes.
  await fire('download', 'https://example.com/files/report.pdf');
  await menuButton.tap();
  await until(() => menu.isVisible());
  const downloadsItem = ui.getByRole('menuitem', { name: 'Downloads' });
  check('the menu has Downloads', await downloadsItem.isVisible());
  await downloadsItem.tap();
  const downloadsTab = async () => (await regions()).tabs.find((t) => t.page === 'downloads');
  check('which opens the Downloads page in a tab of ours, shown', await until(async () => (await downloadsTab())?.id === (await regions()).active));
  const dlFrame = page.frameLocator('iframe.our-page[data-page="downloads"]');
  check('the page lists the download by its name, with its actions', await until(async () => (await dlFrame.getByRole('listitem', { name: 'report.pdf' }).getByRole('button', { name: 'Actions for report.pdf' }).count()) > 0));
  check('and the bar says nothing over it, as the page says it all', !(await dlBar.isVisible()));
  check('and the pill says Downloads, with a close', await ui.getByRole('button', { name: 'Close Downloads' }).isVisible());
  await shots('downloads');
  await ui.getByRole('button', { name: 'Close Downloads' }).tap();
  check('its close closes it', await until(async () => !(await downloadsTab())));

  // The bar's +: a new tab, made and shown; it goes while the address is edited. The new tab
  // page has Downloads, one row under Recently closed while the list has anything, naming
  // the latest file, and a tap opens the Downloads page.
  const plusButton = ui.getByRole('button', { name: 'New tab', exact: true });
  const tabsBeforePlus = (await regions()).tabs.length;
  check('the bar has a New tab button, between the address and the tab count', await plusButton.isVisible() &&
    (await plusButton.boundingBox()).x < (await tabsButton.boundingBox()).x);
  await plusButton.tap();
  check('which makes a new tab and shows it', await until(async () => (await regions()).tabs.length === tabsBeforePlus + 1 && await newTabTyping()));
  await field.tap();
  check('while the address is edited, it goes, and the field has its room', await until(async () => !(await plusButton.isVisible())));
  await shots('bar-editing');
  await page.keyboard.press('Escape');
  await until(() => plusButton.isVisible());
  const dlRow = ui.getByRole('region', { name: 'New tab' }).getByRole('button', { name: /^Downloads/ });
  check('the new tab has a Downloads row, naming the latest file', await until(async () => (await dlRow.innerText()).includes('report.pdf')), await dlRow.innerText().catch(() => ''));
  await shots('new-tab-downloads');
  await dlRow.tap();
  check('a tap on it opens the Downloads page', await until(async () => (await downloadsTab())?.id === (await regions()).active));
  await ui.getByRole('button', { name: 'Close Downloads' }).tap();
  await until(async () => !(await downloadsTab()));
  // A running one is what the row names, over the latest, with how far it has got: a long
  // name is cut, its percent whole after it.
  const running = 'a-long-name-for-a-running-download-of-2026.zip';
  await fire('download', `https://example.com/files/${running}`);
  await fire('downloadsStall');
  // The tab left is a new tab too, and its row names the download as well: wait until it has
  // gone, so the row measured is the one that stays.
  const rowLeft = await dlRow.elementHandle();
  await plusButton.tap();
  check('the new tab takes the place of the one left', await until(() => rowLeft.evaluate((row) => !row.isConnected)));
  check('while a download runs, the row names it', await until(async () => (await dlRow.innerText()).includes(running)), await dlRow.innerText().catch(() => ''));
  const rowEnd = () => dlRow.evaluate((row) => {
    const percent = [...row.querySelectorAll('span')].find((s) => /^ · (\d+%|Waiting)$/.test(s.textContent));
    const file = [...row.querySelectorAll('span')].find((s) => s.textContent.endsWith('.zip') && !s.children.length);
    if (!percent || !file) return { text: row.innerText };
    const p = percent.getBoundingClientRect();
    const r = row.getBoundingClientRect();
    return { whole: percent.scrollWidth <= percent.clientWidth + 1 && p.right <= r.right && p.width > 0, cut: file.scrollWidth > file.clientWidth + 1, end: percent.textContent, text: row.innerText };
  });
  const shownPercent = await rowEnd();
  check('a long one is cut, and its percent shows whole after it', shownPercent.whole === true && shownPercent.cut === true && shownPercent.end !== ' · Waiting', JSON.stringify(shownPercent));
  await shots('new-tab-download-running');
  // Its network gone, the row says Waiting in the percent's place, and the page what it waits
  // for and how far it got, its actions Resume and Cancel.
  await fire('downloadsWait', 'wifi');
  check('its network gone, the row says Waiting, whole, in the percent\'s place', await until(async () => (await rowEnd()).end === ' · Waiting') && (await rowEnd()).whole === true, JSON.stringify(await rowEnd()));
  await shots('new-tab-download-waiting');
  await dlRow.tap();
  await until(async () => (await downloadsTab())?.id === (await regions()).active);
  const waitingRow = dlFrame.getByRole('listitem', { name: running });
  check('and its row on the Downloads page says Waiting for Wi-Fi, then how far it got', await until(async () => /Waiting for Wi-Fi · [\d.]+ K?B of [\d.]+ [KM]?B/.test(await waitingRow.innerText())), await waitingRow.innerText().catch(() => ''));
  await waitingRow.getByRole('button', { name: `Actions for ${running}` }).tap();
  const waitingSheet = dlFrame.getByRole('dialog', { name: running });
  await until(() => waitingSheet.isVisible());
  const waitingActs = await waitingSheet.getByRole('button').allInnerTexts().catch(() => []);
  check('with Resume and Cancel, and no Pause or Retry', JSON.stringify(waitingActs) === '["Resume","Cancel","Copy link"]', JSON.stringify(waitingActs));
  await waitingSheet.getByRole('button', { name: 'Resume' }).tap();
  check('and Resume runs it at once', await until(async () => !/Waiting/.test(await waitingRow.innerText())), await waitingRow.innerText().catch(() => ''));
  await ui.getByRole('button', { name: 'Close Downloads' }).tap();
  await until(async () => !(await downloadsTab()));
  await fire('downloadsFail');

  // Find in page, from the menu: a bar in the toolbar's place, the keyboard in it, closed
  // by its × as by the back key. An empty tab has nothing to find in.
  await visit('example.com/find', 'https://example.com/find');
  await menuButton.tap();
  await until(() => menu.isVisible());
  await ui.getByRole('menuitem', { name: 'Find in page' }).tap();
  const findField = ui.getByRole('textbox', { name: 'Find in page' });
  check('Find in page in the menu opens the find bar, with the keyboard in it', await until(async () => (await findField.isVisible()) && (await findField.evaluate((el) => el === document.activeElement))));
  const findBox = await ui.getByRole('search', { name: 'Find in page' }).boundingBox();
  const toolBox = await ui.getByRole('group', { name: 'Toolbar' }).boundingBox();
  check('in the toolbar\'s place', Math.abs(findBox.y - toolBox.y) < 1 && Math.abs(findBox.height - toolBox.height) < 1, JSON.stringify({ findBox, toolBox }));
  await findField.pressSequentially('mock');
  check('typing searches, and the count shows', await until(async () => /\d+\/\d+/.test(await ui.getByRole('status').filter({ visible: true }).first().innerText())));
  await shots('find');
  await ui.getByRole('button', { name: 'Close find' }).tap();
  check('its × closes it', await until(async () => (await findField.count()) === 0));

  // More, last in the sheet: the menu bar's menus for this window, as Go gives them
  // (docs/menus-shortcuts.md, "The shell's menu"), so nothing in them is out of reach: a
  // submenu opens in the sheet, with a row back; nothing of the whole program's, nor the
  // desktop's.
  await menuButton.tap();
  await until(() => menu.isVisible());
  const item = (name) => menu.getByRole('menuitem', { name, exact: true });
  await item('More').tap();
  check('More lists the menu bar\'s menus: Settings…, File, View, History, Bookmarks, Tab and Downloads',
    await until(async () => (await Promise.all(['Settings…', 'File', 'View', 'History', 'Bookmarks', 'Tab', 'Downloads'].map((n) => item(n).count()))).every((n) => n === 1)));
  check('and nothing of the whole program\'s, such as Quit', (await item('Quit Project B').count()) === 0);
  await item('View').tap();
  check('View opens in the sheet, with Reload This Page and a row back', await until(async () => (await item('Reload This Page').isVisible()) && (await menu.getByRole('menuitem', { name: 'Back to the menu' }).isVisible())));
  check('and without the desktop\'s, such as Full Screen', (await item('Full Screen').count()) === 0);
  await menu.getByRole('menuitem', { name: 'Back to the menu' }).tap();
  check('the row back shows the menus again', await until(() => item('File').isVisible()));
  await menu.getByRole('menuitem', { name: 'Back to the menu' }).tap();
  check('and from there, the sheet\'s own rows', await until(() => item('Settings').isVisible()) && (await item('File').count()) === 0);

  // Settings, from the menu. The menu opening made its tab ahead, out of sight, as Settings
  // is a tap away (docs/windows.md): no tab to the person, so not counted, not a card in
  // the switcher, not shown; the tap shows that tab.
  const ahead = await regions();
  check('the menu opening makes the settings tab ahead, out of sight', ahead.prepared !== 0 && ahead.settings === 0
    && !ahead.tabs.some((t) => t.id === ahead.prepared) && !ahead.visible.some((v) => v.tab === ahead.prepared), JSON.stringify({ prepared: ahead.prepared, tabs: ahead.tabs.map((t) => t.id), visible: ahead.visible }));
  check('the toolbar counts the tabs as before', (await tabsButton.innerText()).trim() === String(ahead.tabs.length));
  await page.keyboard.press('Escape');
  await until(async () => !(await menu.isVisible()));
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  check('the switcher has no card for it', await until(async () => (await cards.count()) === ahead.tabs.length)
    && (await switcher.locator(`[data-tab="${ahead.prepared}"]`).count()) === 0);
  await tabsButton.tap();
  await until(async () => !(await switcher.isVisible()));
  await menuButton.tap();
  await until(() => menu.isVisible());
  check('a menu opened again makes no other', (await regions()).prepared === ahead.prepared);
  await item('Settings').tap();
  check('Settings in the menu opens the settings tab, the one made ahead', await until(async () => (await regions()).settings === ahead.prepared && (await regions()).active === ahead.prepared));

  // The address bar on top, from settings on a phone: the toolbar moves under the status
  // bar, the strip stays at the foot, the suggestions grow down. Settings opens at its list
  // of sections; the address bar is Appearance's.
  await w.settings.locator('.section-row[data-section="appearance"]').tap();
  await w.settings.getByRole('radiogroup', { name: 'Address bar' }).getByRole('radio', { name: 'Top' }).tap();
  // The settings page's message goes on its tab's channel, which a closed tab no longer has,
  // so the tab closes only once Go has kept the choice.
  const pref = () => JSON.parse(fs.readFileSync(path.join(lib.profile, 'prefs.json'), 'utf8')).addressBarPosition;
  check('Top in settings reaches Go', await until(async () => fs.existsSync(path.join(lib.profile, 'prefs.json')) && pref() === 'top'));
  await lib.closeTab((await regions()).settings);
  await until(async () => (await regions()).settings === 0);
  const clear = (await regions()).window.Controls;
  const topY = clear.h > 0 ? clear.y + clear.h : 0;
  check('Top in settings moves the toolbar to the top', await until(async () => {
    const b = await box('.toolbar');
    return b && Math.round(b.y) === topY && b.height === 48;
  }), JSON.stringify(await box('.toolbar')));
  check('the page lies under it, down to the foot or the strip', await until(async () => {
    const v = (await regions()).visible[0].rect;
    return v.y === topY + 48 && v.y + v.h === H - ((await strip.isVisible()) ? 49 : 0);
  }), JSON.stringify((await regions()).visible));
  await fire('menu', 'tab.new');
  await until(newTabPage);
  await field.tap();
  await until(inField);
  await page.keyboard.type('example.com/docs');
  await listAnswers('example.com/docs');
  await until(async () => (await suggestions.count()) >= 2);
  const below = await box('.suggestions');
  check('the suggestions grow down from the field', below.y >= topY + 48 - 4 && below.y < topY + 60, JSON.stringify(below));
  check('and a row\'s arrow points up at it', (await arrow()).startsWith('M7 7'), await arrow());
  await shots('top-suggestions');
  await page.keyboard.press('Enter');
  await until(async () => !(await inField()));
  await tabsButton.tap();
  check('the switcher opens under the toolbar', await until(async () => {
    const b = await box('.switcher');
    return (await switcher.isVisible()) && Math.round(b.y) === topY + 48 && b.bottom === H;
  }), JSON.stringify(await box('.switcher')));
  await page.keyboard.press('Escape');
  await fire('menu', 'tab.select1');
  const firstTab = (await regions()).tabs[0].id;
  await until(async () => (await regions()).active === firstTab);
  await menuButton.tap();
  await menu.getByRole('button', { name: 'New Tab' }).tap();
  await until(inField);
  await page.keyboard.press('Escape');
  await tabsButton.tap();
  const lastCard = cards.filter({ visible: true }).first();
  await lastCard.click({ button: 'right' });
  await cardMenu.getByRole('menuitem', { name: 'Add to group' }).tap();
  await cardMenu.getByRole('menuitem', { name: 'New group' }).tap();
  check('with the toolbar on top, the strip is at the foot', await until(async () => {
    const b = await box('[role=group][aria-label^="Group "]');
    return b && Math.round(b.bottom) === H;
  }), JSON.stringify(await box('[role=group][aria-label^="Group "]')));
  await page.keyboard.press('Escape');
  await shots('top-strip');

  // Where bookmarks show (docs/bookmark-folders.md), each while its pref is on. A tree to
  // show: folders made as the Bookmarks page makes them, and bookmarks as the star makes
  // them, then put in their folders as its panel does; each new one goes first, so they are
  // made last first.
  const shellSend = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });
  // A pref set as a shell sets one, once Go has kept it.
  const setPref = async (name, value) => {
    await shellSend({ t: 'setPref', name, value: String(value) });
    await until(() => String(JSON.parse(fs.readFileSync(path.join(lib.profile, 'prefs.json'), 'utf8'))[name]) === String(value));
  };
  const entries = lib.bookmarks;
  await fire('menu', 'bookmarks.show');
  await until(async () => (await regions()).tabs.some((t) => t.page === 'bookmarks'));
  const manager = (await regions()).tabs.find((t) => t.page === 'bookmarks').id;
  const newFolder = async (title, parent = '') => {
    await fetch(`${lib.base}/bookmarks/send?tab=${manager}`, { method: 'POST', body: JSON.stringify({ t: 'newFolder', parent, title }) });
    await until(() => entries().some((e) => e.kind === 'folder' && e.title === title));
    return entries().find((e) => e.kind === 'folder' && e.title === title).id;
  };
  const newBookmark = async (title, url, parent = '') => {
    await shellSend({ t: 'bookmark', url, title });
    await until(() => entries().some((e) => e.url === url));
    const id = entries().find((e) => e.url === url).id;
    await shellSend({ t: 'saveBookmark', bookmark: id, title, parent });
    await until(() => entries().find((e) => e.id === id).parent === parent);
  };
  const travel = await newFolder('Travel');
  await newFolder('Packing', travel);
  const recipes = await newFolder('Recipes');
  const reading = await newFolder('Reading');
  const baking = await newFolder('Baking', recipes);
  await newBookmark('Shop', 'https://shop.example.com/');
  await newBookmark('Bank', 'https://bank.example.com/');
  await newBookmark('Hotels', 'https://hotels.example.com/', travel);
  await newBookmark('Maps', 'https://maps.example.com/', travel);
  await newBookmark('Science', 'https://science.example.com/', reading);
  await newBookmark('News', 'https://news.example.com/', reading);
  await newBookmark('Bread', 'https://bread.example.com/', baking);
  const recipeMarks = [['Salads', 'salads'], ['Curry', 'curry'], ['Flatbread', 'flatbread'], ['Lentil soup', 'soup'], ['Pasta', 'pasta']];
  for (const [title, host] of recipeMarks) await newBookmark(title, `https://${host}.example.com/`, recipes);
  // Each bookmark brings the star's panel to the shell, after Go has kept the bookmark: Escape
  // goes once the last one's is up, or it can come after the key and lie over the new tab.
  const starPanel = ui.getByRole('dialog', { name: 'Bookmarked' });
  check('the last bookmark\'s panel is up', await until(async () => (await starPanel.getByRole('textbox').first().inputValue().catch(() => '')) === 'Pasta'));
  await page.keyboard.press('Escape');
  check('Escape closes it', await until(async () => !(await starPanel.isVisible())));
  await lib.closeTab(manager);
  await until(async () => !(await regions()).tabs.some((t) => t.page === 'bookmarks'));

  // The new tab page (bookmarksNewTab, on by default): the top folder as tiles, folders
  // first; a folder's tile shows its first bookmarks two by two, and opens in place.
  await fire('menu', 'tab.new');
  await until(newTabPage);
  const newTabMarks = ui.getByRole('region', { name: 'New tab' }).getByRole('list', { name: 'Bookmarks' });
  const markTiles = newTabMarks.locator(':scope > li > .tile');
  check('the new tab shows the top folder as tiles, its folders first', await until(async () => JSON.stringify(await markTiles.locator('.name').allInnerTexts()) === JSON.stringify(['Reading', 'Recipes', 'Travel', 'Bank', 'Shop'])), JSON.stringify(await markTiles.locator('.name').allInnerTexts()));
  const recipesTile = markTiles.filter({ hasText: 'Recipes' });
  check('a folder\'s tile shows its first four bookmarks, two by two', (await recipesTile.locator('.folder > .mark').allInnerTexts()).join('') === 'PLFC');
  await recipesTile.tap();
  const folderCard = newTabMarks.getByRole('group', { name: 'Recipes' });
  // What it holds comes from Go once it is shown (docs/bookmark-folders.md, A folder at a time).
  check('a tap on a folder opens it in place, under its row, with how many it holds', await until(async () => (await folderCard.isVisible()) && (await folderCard.locator('.count').innerText().catch(() => '')) === '· 5') &&
    (await folderCard.boundingBox()).y > (await recipesTile.boundingBox()).y + (await recipesTile.boundingBox()).height && (await recipesTile.getAttribute('aria-expanded')) === 'true');
  check('its folders first, then its bookmarks', await until(async () => JSON.stringify(await folderCard.locator('.tile .name').allInnerTexts()) === JSON.stringify(['Baking', 'Pasta', 'Lentil soup', 'Flatbread', 'Curry', 'Salads'])), JSON.stringify(await folderCard.locator('.tile .name').allInnerTexts()));
  const bakingFolder = folderCard.locator('.tile').filter({ hasText: 'Baking' }).locator('.folder');
  check('a folder with one bookmark shows it in the middle of its tile', await centred(bakingFolder.locator('.mark'), bakingFolder));
  await shots('bookmarks-new-tab');
  await folderCard.locator('.tile').filter({ hasText: 'Baking' }).tap();
  const bakingCard = newTabMarks.getByRole('group', { name: 'Baking' });
  check('a folder in it opens in the card, with a way back', await until(async () => (await bakingCard.isVisible()) && JSON.stringify(await bakingCard.locator('.tile .name').allInnerTexts()) === '["Bread"]'));
  await bakingCard.getByRole('button', { name: 'Back' }).tap();
  await until(() => folderCard.isVisible());
  await recipesTile.tap();
  check('a second tap on the folder closes it', await until(async () => (await folderCard.count()) === 0));
  const travelTile = markTiles.filter({ hasText: 'Travel' });
  await travelTile.tap();
  const packing = newTabMarks.getByRole('group', { name: 'Travel' }).locator('.tile').filter({ hasText: 'Packing' }).locator('.folder');
  check('an empty folder shows a folder mark in the middle of its tile', await until(async () => (await packing.locator('svg').count()) === 1) && await centred(packing.locator('svg'), packing));
  await travelTile.tap();
  await until(async () => (await newTabMarks.getByRole('group', { name: 'Travel' }).count()) === 0);
  const newTabId = (await regions()).active;
  await markTiles.filter({ hasText: 'Bank' }).tap();
  check('a tap on a bookmark loads it in this tab', await until(async () => (await regions()).active === newTabId && (await active()).url === 'https://bank.example.com/' && !(await ui.getByRole('region', { name: 'New tab' }).isVisible())));
  // Open all: the first in this tab, the rest behind it, in a group named after the folder.
  await fire('menu', 'tab.new');
  await until(newTabPage);
  const openAllTab = (await regions()).active;
  const tabsBefore = (await regions()).tabs.length;
  await recipesTile.tap();
  await until(() => folderCard.isVisible());
  await folderCard.getByRole('button', { name: 'Open all' }).tap();
  const grouped = async () => {
    const r = await regions();
    const ids = await stripTabs.evaluateAll((els) => els.map((e) => Number(e.dataset.tab)));
    return ids.map((id) => r.tabs.find((t) => t.id === id)?.url).join();
  };
  const recipeUrls = recipeMarks.map(([, host]) => `https://${host}.example.com/`).reverse().join();
  check('Open all loads the first in this tab and the rest behind it, in a group with it named after the folder', await until(async () => {
    const r = await regions();
    return r.active === openAllTab && r.tabs.length === tabsBefore + 4 && (await strip.getAttribute('aria-label').catch(() => '')) === 'Group Recipes' && (await grouped()) === recipeUrls;
  }), JSON.stringify({ urls: await grouped(), label: await strip.getAttribute('aria-label').catch(() => '') }));
  // Off, the new tab has no bookmarks.
  await setPref('bookmarksNewTab', false);
  await fire('menu', 'tab.new');
  await until(newTabPage);
  check('with bookmarksNewTab off, the new tab has no bookmarks', await until(async () => (await newTabMarks.count()) === 0) && (await ui.getByRole('region', { name: 'New tab' }).getByRole('heading', { name: 'Bookmarks' }).count()) === 0);
  await setPref('bookmarksNewTab', true);
  check('and on again, they are back', await until(() => newTabMarks.isVisible()));

  // The switcher (bookmarksSidebar, off by default): Tabs and Bookmarks at its top, the
  // folders from the top, a bookmark opening in a new tab.
  const views = switcher.getByRole('radiogroup', { name: 'Show' });
  const marksView = switcher.getByRole('region', { name: 'Bookmarks' });
  const marksTrail = () => marksView.getByRole('navigation', { name: 'Path' }).getByRole('button').allInnerTexts();
  const marksRows = () => marksView.getByRole('listitem').locator('.title').allInnerTexts();
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  check('with bookmarksSidebar off, the switcher has its tabs alone', (await views.count()) === 0);
  await page.keyboard.press('Escape');
  await setPref('bookmarksSidebar', true);
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  check('on, Tabs and Bookmarks at its top, Tabs chosen', await until(() => views.isVisible()) && (await views.getByRole('radio', { name: /^Tabs · \d+$/ }).getAttribute('aria-checked')) === 'true');
  // What the tap on Bookmarks met, for a failure below to say: the switcher's drawn box at
  // the tap against where it rests after, the radio's box, and where the tap's events went.
  const marksRadio = views.getByRole('radio', { name: 'Bookmarks' });
  await switcher.evaluate(() => {
    const log = (window.marksTap = []);
    const name = (n) => n?.getAttribute?.('aria-label') || n?.textContent?.trim().slice(0, 30) || n?.nodeName;
    for (const t of ['pointerdown', 'pointerup', 'click']) {
      window.addEventListener(t, (e) => log.push(`${t} ${Math.round(e.clientX)},${Math.round(e.clientY)} on ${e.target.getAttribute?.('role') || e.target.nodeName} "${name(e.target)}"`), { capture: true });
    }
  });
  const atTap = { switcher: await switcher.boundingBox(), radio: await marksRadio.boundingBox() };
  await marksRadio.tap();
  const marksTapped = async () => JSON.stringify({
    atTap,
    switcherNow: await switcher.boundingBox(),
    radioNow: await marksRadio.boundingBox(),
    checked: await marksRadio.getAttribute('aria-checked'),
    events: await switcher.evaluate(() => window.marksTap),
    rows: await marksRows(),
  });
  check('Bookmarks shows the top folder in place of the cards, its folders first', await until(async () => JSON.stringify(await marksRows()) === JSON.stringify(['Reading', 'Recipes', 'Travel', 'Bank', 'Shop'])) && (await cards.filter({ visible: true }).count()) === 0, await marksTapped());
  await marksView.getByRole('button').filter({ hasText: 'Recipes' }).tap();
  check('a folder opens in the list, under its path', await until(async () => JSON.stringify(await marksTrail()) === JSON.stringify(['Bookmarks', 'Recipes']) && (await marksRows()).length === 6), JSON.stringify(await marksTrail()));
  await shots('bookmarks-switcher');
  await marksView.getByRole('navigation', { name: 'Path' }).getByRole('button', { name: 'Bookmarks' }).tap();
  check('its path leads back up', await until(async () => JSON.stringify(await marksTrail()) === JSON.stringify(['Bookmarks']) && (await marksRows()).length === 5));
  await marksView.getByRole('button').filter({ hasText: 'Recipes' }).tap();
  await until(async () => (await marksRows()).length === 6);
  const tabsBeforeOpen = (await regions()).tabs.length;
  await marksView.getByRole('button').filter({ hasText: 'Flatbread' }).tap();
  check('a tap on a bookmark opens it in a new tab and closes the switcher', await until(async () => (await regions()).tabs.length === tabsBeforeOpen + 1 && (await active()).url === 'https://flatbread.example.com/' && !(await switcher.isVisible())), JSON.stringify(await active()));
  await tabsButton.tap();
  check('it opens on Tabs again', await until(async () => (await views.getByRole('radio', { name: /^Tabs/ }).getAttribute('aria-checked')) === 'true' && (await cards.filter({ visible: true }).count()) > 0));
  await page.keyboard.press('Escape');

  // The address (bookmarksCommandBox, on by default): on a page with nothing typed, every
  // bookmark as one row of tiles, beside the page's row: under it with the bar on top, over
  // it with the bar at the foot. Typing replaces them, and bookmarks join the typed rows.
  const addressMarks = ui.locator('.drop').getByRole('region', { name: 'Bookmarks' });
  const addressTiles = () => addressMarks.locator('.tile .name').allInnerTexts();
  const recipeTitles = recipeMarks.map(([title]) => title).reverse();
  await field.tap();
  check('the address tapped on a page shows every bookmark as one row of tiles, no folders', await until(() => addressMarks.isVisible()) &&
    JSON.stringify(await addressTiles()) === JSON.stringify(['News', 'Science', 'Bread', ...recipeTitles, 'Maps', 'Hotels', 'Bank', 'Shop']) && (await addressMarks.getByRole('radiogroup').count()) === 0, JSON.stringify(await addressTiles()));
  const topField = await field.boundingBox();
  const topRow = await thisPage.boundingBox();
  check('with the bar on top, the page\'s row under the field, the bookmarks under it', topRow.y >= topField.y + topField.height && (await addressMarks.boundingBox()).y >= topRow.y + topRow.height, JSON.stringify({ topRow, marks: await addressMarks.boundingBox() }));
  await shots('bookmarks-address-top');
  await page.keyboard.type('example');
  check('typing replaces them with the suggestions', await until(async () => (await addressMarks.count()) === 0 && (await suggestions.count()) >= 1));
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Backspace');
  check('emptying the field brings them back', await until(() => addressMarks.isVisible()));
  const fromAddress = (await regions()).active;
  await addressMarks.locator('.tile').filter({ hasText: 'Curry' }).tap();
  check('a tap on one loads it in this tab, and the field lets go', await until(async () => (await regions()).active === fromAddress && (await active()).url === 'https://curry.example.com/' && !(await inField())));
  await until(async () => !(await active()).loading);
  // The shell was loaded again since the suggests were first watched.
  await w.shell().evaluate(() => {
    const send = window.chrome.send;
    window.lastSuggest = null;
    window.chrome.send = (channel, args) => {
      const m = JSON.parse(args[0]);
      if (m.t === 'suggest') window.lastSuggest = m;
      return send.call(window.chrome, channel, args);
    };
  });
  await setPref('addressBarPosition', 'bottom');
  await until(async () => (await box('.toolbar')).bottom === H);
  await field.tap();
  await until(() => addressMarks.isVisible());
  const footField = await field.boundingBox();
  const marksBox = await addressMarks.boundingBox();
  const footRow = await thisPage.boundingBox();
  check('with the bar at the foot, the page\'s row over the field, the bookmarks over it', footRow.y + footRow.height <= footField.y && marksBox.y + marksBox.height <= footRow.y + 1, JSON.stringify({ marksBox, footRow, footField }));
  await shots('bookmarks-address');
  await page.keyboard.type('cu');
  check('typed, bookmarks are among the rows asked for', await until(async () => (await lastSuggest())?.kinds.includes('bookmark')), JSON.stringify(await lastSuggest()));
  check('and a bookmark whose title starts with the letters is a row, with its star', await until(async () => (await suggestions.filter({ hasText: 'Curry' }).count()) >= 1), JSON.stringify((await lastAnswer().catch(() => null))?.items));
  await page.keyboard.press('Escape');
  // suggestionsFromTop: the same rows the other way up, the best match first, at the screen's
  // top, over the same bar.
  const titles = () => suggestions.locator('.title').allInnerTexts();
  await field.tap();
  await until(() => thisPage.isVisible());
  await page.keyboard.type('cu');
  await listAnswers('cu');
  await settle(page);
  const upwards = await titles();
  await page.keyboard.press('Escape');
  await setPref('suggestionsFromTop', true);
  await field.tap();
  await until(() => thisPage.isVisible());
  const rowBy = await thisPage.boundingBox();
  check('listing from the top, the page\'s row stays by the field', rowBy.y + rowBy.height > footField.y - 10, JSON.stringify({ rowBy, footField }));
  await page.keyboard.type('cu');
  await listAnswers('cu');
  check('typed, the rows are the other way up, the best first', upwards.length > 1 && await until(async () => JSON.stringify(await titles()) === JSON.stringify([...upwards].reverse())), JSON.stringify({ upwards, now: await titles() }));
  const firstRow = await suggestions.first().boundingBox();
  check('from the top of the screen', firstRow.y < 8, JSON.stringify(firstRow));
  await shots('suggestions-from-top');
  await page.keyboard.press('Escape');
  await setPref('suggestionsFromTop', false);
  await setPref('bookmarksCommandBox', false);
  await field.tap();
  await until(() => thisPage.isVisible());
  check('with bookmarksCommandBox off, the page\'s row alone', (await addressMarks.count()) === 0);
  await page.keyboard.type('cu');
  check('and the typed rows ask for no bookmarks', await until(async () => (await lastSuggest())?.text === 'cu' && !(await lastSuggest()).kinds.includes('bookmark')), JSON.stringify(await lastSuggest()));
  await page.keyboard.press('Escape');
  await setPref('bookmarksCommandBox', true);

  // The bookmarks bar (bookmarksBar, off by default): the chosen folder's entries as chips,
  // the top's when it is gone, laid with the bars: over the foot's, the group strip too, or
  // under the address bar on top. It hides and comes back with them, and the page's room
  // counts it.
  const marksBar = ui.getByRole('toolbar', { name: 'Bookmarks bar' });
  const barChips = () => marksBar.locator('.name').allInnerTexts();
  const pageNow = async () => {
    const r = await regions();
    return r.visible.find((v) => v.tab === r.active)?.rect;
  };
  const scrollNow = async (direction) => {
    await until(settled);
    await fire('scroll', direction, { tab: (await regions()).active });
  };
  check('with bookmarksBar off, there is no bookmarks bar', (await marksBar.count()) === 0);
  await setPref('bookmarksBar', true);
  check('on, the bar shows the top folder\'s entries, its folders first', await until(async () => JSON.stringify(await barChips()) === JSON.stringify(['Reading', 'Recipes', 'Travel', 'Bank', 'Shop'])), JSON.stringify(await barChips()));
  const barAt = await box('.marks-bar');
  check('with the address at the foot, just over the toolbar, 49px with its hairline', Math.round(barAt.bottom) === H - 48 && Math.round(barAt.height) === 49, JSON.stringify(barAt));
  check('the page ends over it', await until(async () => {
    const v = await pageNow();
    return v.y + v.h === H - 48 - 49;
  }), JSON.stringify(await pageNow()));
  await shots('bookmarks-bar');
  await marksBar.getByRole('button', { name: 'Bank' }).tap();
  check('a tap on a bookmark loads it in the tab', await until(async () => (await active()).url === 'https://bank.example.com/'));
  await marksBar.getByRole('button', { name: 'Recipes' }).tap();
  const barFolder = ui.getByRole('dialog', { name: 'Recipes' });
  check('a tap on a folder opens a sheet of what it holds', await until(async () => (await barFolder.isVisible()) && (await barFolder.getByRole('listitem').count()) === 6));
  await shots('bookmarks-bar-folder');
  await barFolder.getByRole('button').filter({ hasText: 'Salads' }).tap();
  check('and a bookmark in it loads in the tab, the sheet closing', await until(async () => (await active()).url === 'https://salads.example.com/' && (await barFolder.count()) === 0));
  await setPref('bookmarksBarFolder', recipes);
  check('bookmarksBarFolder chooses the folder it shows', await until(async () => JSON.stringify(await barChips()) === JSON.stringify(['Baking', ...recipeTitles])), JSON.stringify(await barChips()));
  await setPref('bookmarksBarFolder', '0123456789abcdef');
  check('and a folder that is gone shows the top', await until(async () => (await barChips())[0] === 'Reading'), JSON.stringify(await barChips()));
  // In a group, the group strip under it.
  const groupTab = Number(await stripTabs.first().getAttribute('data-tab').catch(() => 0)) || (await regions()).tabs.find((t) => t.url === 'https://pasta.example.com/').id;
  await shellSend({ t: 'activateTab', id: groupTab });
  await until(async () => (await regions()).active === groupTab && (await strip.isVisible()));
  await until(async () => !(await active()).loading);
  check('with the active tab in a group, it lies over the group strip', await until(async () => {
    const b = await box('.marks-bar');
    const g = await box('[role=group][aria-label^="Group "]');
    return Math.round(b.bottom) === Math.round(g.top) && Math.round(g.bottom) === H - 48;
  }), JSON.stringify({ bar: await box('.marks-bar'), strip: await box('[role=group][aria-label^="Group "]') }));
  // The shell lays the page out once the strip has drawn, a frame or more after it shows.
  check('and the page ends over both', await until(async () => {
    const v = await pageNow();
    return v.y + v.h === H - 48 - 49 - 49;
  }), JSON.stringify(await pageNow()));
  const withMarks = await pageNow();
  await shots('bookmarks-bar-group');
  await scrollNow('down');
  check('scrolling down, it goes with the bars, and the page takes the window to its foot', await until(async () => {
    const v = await pageNow();
    return v.y + v.h === H && (await box('.marks-bar')).top >= H;
  }), JSON.stringify({ page: await pageNow(), bar: await box('.marks-bar') }));
  await w.shell().evaluate(() => window.barsSettled());
  await scrollNow('up');
  check('scrolling up, it comes back with them, and the page gives their room back', await until(async () => JSON.stringify(await pageNow()) === JSON.stringify(withMarks) && Math.round((await box('.marks-bar')).bottom) === H - 48 - 49),
    JSON.stringify({ page: await pageNow(), bar: await box('.marks-bar') }));
  // On top: under the address bar.
  await setPref('addressBarPosition', 'top');
  check('with the address on top, it lies under the toolbar, and the page under it', await until(async () => {
    const t = await box('.toolbar');
    const b = await box('.marks-bar');
    const v = await pageNow();
    return t && b && Math.round(b.top) === Math.round(t.bottom) && v.y === Math.round(b.bottom) && v.y + v.h === H - 49;
  }), JSON.stringify({ toolbar: await box('.toolbar'), bar: await box('.marks-bar'), page: await pageNow() }));
  const topWithMarks = await pageNow();
  await shots('bookmarks-bar-top');
  await w.shell().evaluate(() => window.barsSettled());
  await scrollNow('down');
  check('scrolling down, it goes up with the toolbar, and the page takes their room to the top', await until(async () => {
    const v = await pageNow();
    return v.y === topWithMarks.y - 48 - 49 && (await box('.marks-bar')).bottom <= v.y;
  }), JSON.stringify({ page: await pageNow(), bar: await box('.marks-bar') }));
  await w.shell().evaluate(() => window.barsSettled());
  await scrollNow('up');
  check('and back with it', await until(async () => JSON.stringify(await pageNow()) === JSON.stringify(topWithMarks) && Math.round((await box('.marks-bar')).top) === Math.round((await box('.toolbar')).bottom)),
    JSON.stringify({ page: await pageNow(), bar: await box('.marks-bar') }));
  await setPref('bookmarksBar', false);
  check('off, it goes and the page has its room', await until(async () => (await marksBar.count()) === 0 && (await pageNow()).y === topWithMarks.y - 49));

  // Compact and List (docs/design-system.md, On a phone). Compact: the new tab's sites and
  // bookmarks 30px squares, five to a row, a one-line name under each; a folder opens in
  // place, its path in the heading, Bookmarks a way back. A section's ⋯ chooses the density;
  // List makes every section one-line rows of 48px and the switcher a list of 48px rows, and
  // the switcher's Grid button changes it alone.
  await setPref('addressBarPosition', 'bottom');
  await setPref('bookmarksNewTab', true);
  await fire('menu', 'tab.new');
  const dense = ui.getByRole('region', { name: 'New tab' });
  await until(() => dense.isVisible());
  await setPref('density', 'compact');
  await until(async () => (await dense.getAttribute('data-density')) === 'compact');
  const smallMarks = dense.locator('.tiles.five').first().locator('.tile.small .mark');
  check('Compact: the sites are 30px squares, five to a row at most', await until(async () => (await smallMarks.count()) > 0 && (await smallMarks.count()) <= 5) &&
    Math.round((await smallMarks.first().boundingBox()).width) === 30, String(await smallMarks.count()));
  const smallNames = await dense.locator('.tile.small .name').evaluateAll((els) => els.map((e) => e.getBoundingClientRect().height));
  // The words' sizes and weights, those under tiles apart: 12px, so five fit a row.
  const typeOf = (sel) => dense.evaluate((el, sel) => [...new Set([...el.querySelectorAll(sel)].map((e) => { const s = getComputedStyle(e); return `${s.fontSize} ${s.fontWeight}`; }))].join(', '), sel);
  const words = 'h2, .row .name, .row .host, .row .count, .crumb, .all';
  check('the names under tiles are 12px, every other word 13px, all one weight', (await typeOf('.tile .name')) === '12px 400' && (await typeOf(words)) === '13px 400', `${await typeOf('.tile .name')}; ${await typeOf(words)}`);
  const colours = await dense.evaluate((el) => ['.all', '.heading h2'].map((s) => getComputedStyle(el.querySelector(s)).color));
  check('All is in the headings\' colour, --muted, not the icons\', which some frames make too pale for words', colours[0] === colours[1], colours.join('; '));
  check('each name one line', smallNames.length > 0 && smallNames.every((h) => h < 20), JSON.stringify(smallNames));
  check('the folders are squares with a folder mark', await until(async () => (await dense.locator('.tile.small .folder.small svg').count()) >= 1));
  await dense.locator('.tile.small').filter({ hasText: 'Recipes' }).tap();
  check('a folder opens in place, its path in the heading', await until(async () => (await dense.locator('.path').innerText()).replace(/\s+/g, ' ').includes('Bookmarks › Recipes')),
    await dense.locator('.path').innerText());
  const inkOf = (l) => l.evaluate((el) => getComputedStyle(el).color);
  check('an open folder\'s name is darker than the steps above it', (await inkOf(dense.locator('.path > span').last())) !== (await inkOf(dense.locator('.path > .sep').first())));
  await dense.locator('.path').getByRole('button', { name: 'Bookmarks' }).tap();
  check('and Bookmarks in it goes back to the top', await until(async () => !(await dense.locator('.path').innerText()).includes('Recipes')));
  check('where Bookmarks, alone, is in a quiet heading\'s colour, as All is', (await inkOf(dense.locator('.path > span').last())) === (await inkOf(dense.locator('.heading .all'))));
  await dense.getByRole('button', { name: 'Density' }).first().tap();
  const densitySheet = ui.getByRole('dialog', { name: 'Density' });
  check('a section\'s ⋯ opens Density, Compact chosen', await until(() => densitySheet.isVisible()) &&
    (await densitySheet.getByRole('menuitem', { name: 'Compact' }).getAttribute('aria-current')) === 'page');
  await densitySheet.getByRole('menuitem', { name: 'List' }).tap();
  check('List there makes every section one-line rows of 48px', await until(async () => (await dense.getAttribute('data-density')) === 'list') &&
    await until(async () => {
      const hs = await dense.locator('.row.line').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().height)));
      return hs.length > 0 && hs.every((h) => h === 48);
    }));
  check('its rows 13px, one weight', (await typeOf(words)) === '13px 400', await typeOf(words));
  await tabsButton.tap();
  await until(() => switcher.isVisible());
  check('and the switcher a list, one 48px row a tab', await until(async () => Math.round((await cards.first().boundingBox()).height) === 48));
  await switcher.getByRole('button', { name: 'Grid', exact: true }).tap();
  const prefsNow = () => JSON.parse(fs.readFileSync(path.join(lib.profile, 'prefs.json'), 'utf8'));
  check('its Grid button makes it the grid alone, the density still List', await until(() => prefsNow().switcherView === 'grid' && prefsNow().density === 'list') &&
    await until(async () => Math.round((await cards.first().boundingBox()).height) > 48));
  await switcher.getByRole('button', { name: 'List', exact: true }).tap();
  await page.keyboard.press('Escape');
  await setPref('density', 'tiles');

  // A site's host too long for the pill is cut from its start, so its end, which names who owns
  // it, shows, and the path is hidden; a short one reads as it is, from the left. Both keep
  // their port at the end, the host isolated left to right inside the right-to-left box
  // (docs/ux-guide.md, "The address at rest"). On http, Not secure's words take the room a
  // short host with a port needs in a phone's narrow bar: it is cut at its start too, its end
  // and port whole, and a short one reads whole on https.
  const cut = () => w.shell().evaluate(() => {
    const c = document.querySelector('.address .address-shown .host');
    const t = c?.querySelector('bdi');
    if (!c || !t) return null;
    const [cr, tr] = [c.getBoundingClientRect(), t.getBoundingClientRect()];
    return { text: t.textContent, startCut: tr.left < cr.left - 1, endShown: Math.abs(tr.right - cr.right) <= 1, fromLeft: Math.abs(tr.left - cr.left) <= 1 };
  });
  const longHost = 'a-rather-long-subdomain-for-the-address-pill.plain-pages.example-test.net';
  await visit(`http://${longHost}:57020/a`, `http://${longHost}:57020/a`);
  check('a host too long for the pill is cut at its start, its end and port whole', await until(async () => {
    const c = await cut();
    return c && c.text === `${longHost}:57020` && c.startCut && c.endShown && (await field.inputValue()) === `http://${longHost}:57020/a`;
  }), JSON.stringify(await cut()));
  await shots('pill-long-host-port');
  await visit('http://example.com:57020/a', 'http://example.com:57020/a');
  check('on http beside Not secure, a short one with a port is cut at its start alone, its end and port whole', await until(async () => {
    const c = await cut();
    return c && c.text === 'example.com:57020' && c.endShown && (c.startCut || c.fromLeft);
  }), JSON.stringify(await cut()));
  await shots('pill-http-port');
  // On http the scheme shows whole or not at all: hosts a letter or two longer each time pass
  // the width where http:// and the host stop fitting, and at none is the scheme cut, as it
  // was to "http:" against the host, read "httplocalhost". With the scheme gone, the path,
  // which gives way first, is gone too; a short host still has it.
  const lead = () => w.shell().evaluate(() => {
    const l = document.querySelector('.address .address-shown .lead');
    return { lead: l ? l.textContent : '', whole: !l || l.scrollWidth <= l.clientWidth + 1, rest: !!document.querySelector('.address .address-shown .rest') };
  });
  const leads = [];
  for (let n = 1; n <= 24; n += 2) {
    const h = `${'e'.repeat(n)}.test`;
    await visit(`http://${h}/a`, `http://${h}/a`);
    await until(async () => (await cut())?.text === h);
    leads.push({ h, ...(await lead()) });
  }
  check('on http the scheme is whole or gone, never cut, and the path goes with it',
    leads.every((l) => l.whole && (l.lead === 'http://' || !l.rest)) && leads.some((l) => l.lead === 'http://') && leads.some((l) => l.lead === ''),
    JSON.stringify(leads));
  await visit('https://example.com/a', 'https://example.com/a');
  check('a short one reads as it is, from the left', await until(async () => {
    const c = await cut();
    return c && c.text === 'example.com' && c.fromLeft && !c.startCut;
  }), JSON.stringify(await cut()));

  // A tab's picture is let go as the tab closes, so one on its way then fails to load, and
  // its card, gone or going, shows the favicon: not an error.
  const errors = [...w.errors];
  for (const miss of thumbMisses) errors.splice(errors.indexOf(miss) >>> 0, errors.includes(miss) ? 1 : 0);
  check('it logged no errors', errors.length === 0, errors.join(' | '));
  await browser.close();
  await lib.done();
})();
