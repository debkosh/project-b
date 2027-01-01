// The check every shell passes: "What every shell does" in docs/shells.md, rule by rule, on
// the mock engine in a real browser, with extensions on, as in a new profile. It knows nothing of a
// shell but what the rules say: the tabs are role=tab with data-tab, the basic controls
// are found by their role and name, pages show where the layout puts them, and Go's state
// comes through the mock (/mock/regions, /mock/fire).
// Run: node shell/e2e/shell-contract.cjs [id]   (from the repo root, after `npm run build`
// in shell/; with no id, every shell in core/shells/registry.json)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { regions, fire, settle, until } = lib;

const registry = JSON.parse(fs.readFileSync(path.join(lib.root, 'core/shells/registry.json'), 'utf8'));
// A native shell is no page, so the mock can't load it: tools/drive_android.py checks it.
const ids = process.argv[2] ? [process.argv[2]] : registry.filter((s) => !s.native).map((s) => s.id);

const rules = {
  1: 'It says ready, draws the snapshot, and says shown; the window shows its pages only after the frame with the layout that places them',
  2: "The active tab's page shows, after every change, and no page is given the keyboard before it shows",
  3: "The pages it shows lie inside the band it asked for, don't overlap, and are all tabs of this window",
  4: 'Each tab is an element with role=tab and data-tab, the active one aria-selected; a click makes it active, on the shell or in a sheet one of its controls opens',
  5: 'focusAddressBar puts the keyboard in the field named Address, where an address and Enter take the active tab there, while a web tab is active',
  6: 'Every control it draws is the shell\'s: a press on it reaches the shell',
  7: 'A press in the middle of a page it shows reaches that page',
  8: 'Some space is marked drag, and no page lies under the native window buttons',
  9: 'Reloaded, it comes back showing the same pages',
  10: 'Switched to and away from, it starts from Go\'s data alone',
  11: 'Settings is one press away, or two: a control named Settings, on the shell or in a menu one of its controls opens, opens the settings tab or shows it',
  12: 'The basic controls are somewhere in the shell, found by role and name, and each does its job',
  13: 'It logs no errors',
  14: 'Before Go\'s data comes it draws a splash of its own, marked aria-busy="true", with none of its controls; when the data comes the splash goes and the UI shows',
  15: 'A page\'s alert, confirm and prompt show as an alertdialog with Go\'s buttons by name, a prompt with a field; the answer reaches the page; another tab shown hides it, and back shows it; one that asks whether to leave shows, its tab brought to the front',
  16: 'On a desktop, a right click in a page opens a menu of Go\'s actions there; choosing one makes Go do it; Escape, or a press outside, closes it',
  17: 'A control named Downloads shows once there is a download, and opens a list of them by file name, in the shell or in the Downloads page, a finished one with Show in Finder (on a phone, Show in Downloads, which may be in its ⋮), and Details, its whole address with Copy link (on a phone, Copy link in its ⋮); a failed one with Report in its Details (on a phone, in its ⋮), which opens the Report page',
  18: 'A new tab has nothing loaded: New Tab shows one, active, and the shell draws its new tab where the page goes, as its own; closing the last tab closes the window',
  19: 'For one of our tabs, it shows the page\'s title where the address goes, with a way to close the tab, and no field to type in',
  20: 'The find key (on a phone, the menu) opens a text box named Find in page with the keyboard in it; typing searches and shows the count; Enter shows the next match; Escape (a phone\'s back key) closes it',
  21: 'A page in full screen covers the whole window with nothing of the shell on it, and when it ends (Escape, or a phone\'s back key) the window is as it was',
  22: 'A site\'s sign-in shows as an alertdialog with text boxes named Username and Password, and Go\'s Sign in answers with both',
  30: 'A site asking for its camera, microphone, notifications or local network in the active tab brings a dialog named by its question, with Block and Allow, or Block, Always allow and Allow this time; an Allow grants it, Block denies it, Escape dismisses it',
  31: 'On a web page, a control named Site settings opens settings on that site, at once or from its panel\'s Details',
  33: 'The Site settings control opens a panel over the page, a dialog named Site settings for the site\'s host, with a switch named Ad blocker, a switch named Sparks with the names of the sparks that run on the page, a choice of Links to other sites, Allow or Block, and a switch named Use HTTP/3 for an https site, each Go\'s and each changing Go\'s setting; a change that applies when the page loads again says so, with a Reload button; Escape closes it; a popup Links to other sites closed shows in the address field as a button named by its count, which opens the panel; a pop-up opened with no tap closes and counts too, under the panel\'s choice of Pop-ups, Block by default or Allow, beside Open it, which opens the last one in a tab',
  34: 'On a desktop, a press on a page\'s field with saved logins shows a menu named Saved passwords for the site, under the field, as the shell\'s own area over the page, with each login by its username and no password; a press on one after its first half second fills it, and the menu goes; Escape takes it away with nothing filled',
  35: 'On a desktop, a sign-in that went through brings a control named Save password, with a dialog named Save password? open: the username in a text box named Username, Save, Not now and Never for this site, and no password; Save saves the login, and both go',
  36: 'On a desktop, a site with saved logins shows a control in the address area named "N saved passwords for this site", whose press opens a dialog named Passwords for the site, as the shell\'s own area over the page, with a row per login by its username and no password, and Manage passwords…, which opens Settings',
  32: 'A page that failed to load, has a bad certificate or is a dangerous site\'s is covered by an alert with Go\'s sentence and its actions as buttons; Try again loads it again, Turn off HTTP/3 for this site on a QUIC failure does so and loads it again, Go back leaves a dangerous site, and Open anyway opens it, a dangerous one with a control named Dangerous · Site settings, or, in a shell with no site control yet, an address field named Dangerous; a site with only http brings Go\'s http alert, Go back first, and Continue to site opens it over http, its site panel then saying it is Allowed without HTTPS until a day, with Remove, which forgets it',
  37: 'On a desktop, the active tab is whole in view in its list whenever it becomes active, is moved, or the list is first drawn; a resize keeps it in view if it was; nothing else scrolls the list',
  38: 'On a desktop, a new tab opens at the end of the list nearest New Tab: first, after the pinned tabs, where New Tab is over the tabs, and last where it is after them',
  39: 'A tab whose page plays sound has a control named "Mute" and its label (on a phone, in the switcher), which mutes that tab and makes no other active, then reads "Unmute"; while muted it stays when the sound stops; with no sound and no mute there is none',
  40: 'Go\'s question before pages with unsaved work close together shows once, over the pages, as an alertdialog with Go\'s words; Stay has the keyboard, and it, Escape and a press outside change nothing; the other answer does it',
};

// The desktop shells that don't draw the right-click menu yet, and who brings it to each
// (docs/daily-driver.md). Rule 16 holds every other desktop shell to it.
const noMenuYet = {
};

// The shells that don't draw a page's dialogs yet, and who brings each. Rule 15 holds
// every other shell to them.
const noDialogsYet = {
};

// The desktop shells that don't lay a page in full screen across the window yet, and who
// brings each. Rule 21 holds every other desktop shell to it.
const noPageFullYet = {
};

// The desktop shells that don't draw a find bar yet, and who brings each. Rule 20 holds
// every other desktop shell to it.
const noFindYet = {
};

// The desktop shells that don't draw the downloads list yet, and who brings it to each.
// Rule 17 holds every other desktop shell to it.
const noDownloadsYet = {
};

// The shells that don't draw a splash yet, and who brings it to each. Rule 14 holds every
// other shell to it.
const noSplashYet = {
  mwshell: 'r3 brings it',
};

// The shells that don't draw our tabs' title yet, and who brings it to each: their
// owners. Rule 19 holds every other shell to it.
const noTitleYet = {
  arshell: 'r6 brings it',
  mkshell: 'r8, the native mobile shell\'s session, brings it',
};

// The shells that don't draw the permission prompt and the Site settings control yet, and
// who brings them to each (docs/daily-driver.md). Rules 30 and 31 hold every other shell to
// them.
const noPromptYet = {
  mkshell: 'the native mobile shell session brings it',
};

// The shells with no Site settings control yet, and why. Rule 31 holds every other shell to it.
const noSiteControlYet = {
  arshell: 'the daily driver session brings it',
  mkshell: 'the native mobile shell session brings it',
};

// The shells whose Site settings control goes straight to settings, without the site panel,
// and why (docs/site-features.md). Rule 33 holds every other shell to the panel.
const noPanelYet = {
  mnshell: 'goes straight to settings, as a minimal shell',
  tmshell: 'the terminal session brings it',
  arshell: 'the daily driver session brings it',
  mkshell: 'the native mobile shell is on hold',
};

// The shells that don't draw Go's notice over a page yet, and who brings it to each
// (docs/daily-driver.md). Rule 32 holds every other shell to it.
const noNoticeYet = {
  mkshell: 'it draws a notice of its own; the native mobile shell session moves it to Go\'s',
};

(async () => {
  // What a control is, as the SDK has it: the same selector it finds them in a drag bar by.
  const { controls: control } = await import('../src/sdk/controls.js');
  const browser = await chromium.launch();
  const summary = [];
  // A spark that runs on the contract's pages, for the panel's Sparks switch (rule 33).
  fs.mkdirSync(path.join(lib.profile, 'sparks'), { recursive: true });
  fs.writeFileSync(path.join(lib.profile, 'sparks', '0000c0de.user.js'), '// ==UserScript==\n// @name Contract spark\n// @match https://contract.test/*\n// ==/UserScript==\n');
  fs.writeFileSync(path.join(lib.profile, 'sparks', 'sparks.json'), JSON.stringify([{ id: '0000c0de', on: true }]));
  for (const id of ids) {
    if (!registry.some((s) => s.id === id)) throw new Error(`no shell ${id} in core/shells/registry.json`);
    console.log(`\n=== the ${id} shell`);
    // Each shell meets the sites as a new profile does: what the shell before it allowed
    // or blocked (rules 30 and 31) would answer its questions with no prompt.
    fs.rmSync(path.join(lib.profile, 'sites.json'), { force: true });
    const broken = new Set();
    // rule records one check of rule n.
    const rule = (n, name, ok, detail) => {
      if (!lib.check(`${n}. ${name}`, ok, detail)) broken.add(n);
      return ok;
    };
    await lib.start([`-use=${id}`]);
    // A phone's shell runs on a touch screen, which our pages read too (shell/src/phone.js).
    const w = await lib.openWindow(browser, { held: true, hasTouch: !!registry.find((s) => s.id === id).phone });
    const { page, ui } = w;
    page.setDefaultTimeout(5000);
    const tabEls = ui.locator('[role=tab]');
    // A tab made as a shell asks for one, by its newTab message. New Tab the action may be
    // the shell's own to run, which by itself makes no tab.
    // Each tab the check opens holds a page of its own, by newTab with an address: a shell
    // may draw its own view over a tab with no address, as a shell that takes New Tab
    // does, and rule 2 is about pages.
    let opened = 0;
    const openTab = () => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify({ t: 'newTab', text: `https://contract.test/tab-${++opened}` }) });
    // Whether the keyboard is in a field of the shell's to type in: its focused element is
    // a text field, a text area, editable, or has a text box's role.
    const inTextField = () => w.shell().evaluate(() => {
      const el = document.activeElement;
      if (!el || el === document.body) return false;
      const role = el.getAttribute('role');
      return (el.tagName === 'INPUT' && ['text', 'search', 'url', ''].includes(el.getAttribute('type') || '')) ||
        el.tagName === 'TEXTAREA' || el.isContentEditable || ['textbox', 'combobox', 'searchbox'].includes(role);
    });

    // The window as Go and the mock have it now, and the tabs as the shell draws them.
    const drawn = () => tabEls.evaluateAll((els) => els.map((el) => ({ tab: Number(el.dataset.tab), selected: el.getAttribute('aria-selected') })));
    const shows = (r) => r.visible.some((v) => v.tab === r.active);
    // A new tab, the active one with nothing loaded, has no page: the shell draws it.
    const fresh = (r) => {
      const t = r.tabs.find((t) => t.id === r.active);
      return !!t && !t.url && !t.loading && !t.page;
    };
    // The shell is up when it loads this shell, draws a tab for each of Go's, and shows the
    // active one: its page, or for a new tab the shell's own view.
    const up = async () => {
      const r = await regions();
      return r.shell === id && (await tabEls.count()) === r.tabs.length && (shows(r) || fresh(r));
    };

    // 14. Before Go's data, a splash with none of the shell's controls; then the UI. The
    // window holds the shell's ready, so Go's snapshot doesn't come until it lets it go.
    if (!(await until(w.waiting, 10000))) {
      rule(14, 'not checked: the shell never said ready', false);
    } else if (noSplashYet[id]) {
      rule(14, `not checked yet: ${noSplashYet[id]}`, true);
      await w.release();
    } else {
      // Rule 12's controls, by role and name, wherever they show on the shell.
      const name = /^(Back|Forward|Reload|Stop|New Tab|Close|Settings|Extensions)\b/;
      const basics = ui.getByRole('button', { name }).or(ui.getByRole('menuitem', { name }))
        .or(ui.getByRole('textbox', { name: 'Address', exact: true })).or(ui.getByRole('combobox', { name: 'Address', exact: true }));
      const busy = ui.locator('[aria-busy="true"]');
      const html = (locator) => locator.evaluateAll((els) => els.map((el) => el.outerHTML.slice(0, 80)).join(' | '));
      rule(14, 'before Go\'s data comes it draws a splash, marked aria-busy="true"', await until(async () => (await busy.filter({ visible: true }).count()) > 0));
      rule(14, 'with none of its controls', (await basics.count()) === 0, await html(basics));
      await w.release();
      // The splash and the UI cross-fade; once the transitions are over the splash is gone.
      const over = () => w.shell().evaluate(() => !document.getAnimations().some((a) => a instanceof CSSTransition));
      await until(async () => (await up()) && (await over()), 10000);
      rule(14, 'when the data comes, once the transition is over, no aria-busy="true" is left', (await busy.count()) === 0, await html(busy));
      rule(14, 'and its controls are there', (await basics.count()) > 0);
    }

    // 1. ready, the snapshot drawn, shown.
    let ready = await until(up, 10000);
    rule(1, 'it draws the snapshot: a tab for each of Go\'s', ready, JSON.stringify({ drawn: await tabEls.count(), go: (await regions()).tabs.length }));
    rule(1, 'and says shown, so Go marks the app ready', await until(() => /\bapp\.ready\b/.test(lib.log)));
    // The window shows its pages after the shell's next frame once the layout that places
    // them comes, so the shell sends that layout only once it has drawn what it measured.
    // The window starts on a new tab, which has no page to show; the rules after this one
    // start from a page, so the check opens one, as a shell does, by its newTab, and closes
    // the new tab, and they hold the shell to the rest as ever.
    if (fresh(await regions())) {
      rule(1, 'the window shows its pages only after the shell has drawn the layout that places them: it starts on a new tab, with no page to show', true);
      const first = (await regions()).active;
      await openTab();
      await until(async () => (await regions()).tabs.length === 2 && (await up()));
      await fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify({ t: 'closeTab', id: first }) });
      ready = ready && (await until(async () => (await regions()).tabs.length === 1 && (await up())));
    } else {
      await until(() => page.evaluate(() => window.pagesShownWith !== undefined));
      const drawnThen = await page.evaluate(() => window.pagesShownWith);
      const go = (await regions()).tabs.length;
      rule(1, 'the window shows its pages only after the shell has drawn the layout that places them: a tab for each of Go\'s',
        drawnThen === go, JSON.stringify({ drawnThen, go }));
    }

    // 3, for the layout as it is now.
    const insideAndApart = async (when) => {
      const r = await regions();
      const f = r.frameWidth;
      const W = r.window.W;
      const H = r.window.H;
      const outside = r.visible.filter(({ rect: p }) => p.x < f || p.y < f || p.x + p.w > W - f || p.y + p.h > H - f);
      const overlap = r.visible.some((a, i) => r.visible.some((b, j) => j > i &&
        a.rect.x < b.rect.x + b.rect.w && b.rect.x < a.rect.x + a.rect.w && a.rect.y < b.rect.y + b.rect.h && b.rect.y < a.rect.y + a.rect.h));
      const strangers = r.visible.filter((v) => !r.tabs.some((t) => t.id === v.tab));
      rule(3, `${when}: the pages lie inside the band, apart, and are this window's tabs`, outside.length === 0 && !overlap && strangers.length === 0,
        JSON.stringify({ visible: r.visible, frame: f, window: [W, H], tabs: r.tabs.map((t) => t.id) }));
    };
    // 2, after a change: Go's active tab is one the layout shows, and the dev window shows
    // a page for it.
    const activeShows = async (when) => {
      const ok = await until(async () => {
        const r = await regions();
        return shows(r) && (await page.locator(`iframe.mock-page[data-tab="${r.active}"]`).isVisible());
      });
      rule(2, `${when}: the active tab's page shows`, ok, JSON.stringify(await regions().then((r) => ({ active: r.active, visible: r.visible }))));
      // Go gives the active tab the keyboard as it changes, and the shell holds it until the
      // layout shows the tab: once it does, nothing waits (docs/windows.md#focus-is-gos-decided-2026-12-04).
      const waiting = (await regions()).focusWaiting;
      rule(2, `${when}: once the layout shows the active tab, no keyboard waits for it`, waiting === 0, String(waiting));
      await insideAndApart(when);
    };
    // 2, with the shell's frames held back: change makes another tab active, and the layout with
    // its page comes with no frame between. Until it does, the window shows no page. The frames
    // asked for before run first, as one of them would send that layout.
    const showsWithNoFrame = async (when, change) => {
      const before = (await regions()).active;
      await w.shell().evaluate(() => {
        const next = window.requestAnimationFrame;
        const held = [];
        window.requestAnimationFrame = (f) => held.push(f);
        window.giveFrames = () => {
          window.requestAnimationFrame = next;
          held.forEach((f) => next.call(window, f));
        };
        return new Promise((done) => next.call(window, () => next.call(window, done)));
      });
      await change();
      const ok = await until(async () => {
        const r = await regions();
        return r.active !== before && shows(r);
      });
      const r = await regions();
      await w.shell().evaluate(() => window.giveFrames());
      rule(2, `${when}: the layout with the active tab's page waits for no frame`, ok, JSON.stringify({ before, active: r.active, visible: r.visible }));
    };
    const tabCount = async (n) => until(async () => (await regions()).tabs.length === n && (await drawn()).length === n);
    // The settings page opens in a tab of the window, which becomes active.
    const settingsShown = () => until(async () => {
      const r = await regions();
      return r.settings !== 0 && r.active === r.settings;
    });
    // And closes as any tab does, the window then showing the tab made active.
    const closeSettings = async () => {
      await lib.closeTab((await regions()).settings);
      await until(async () => {
        const r = await regions();
        return r.settings === 0 && shows(r);
      });
    };

    // The field named Address, as a text box or a combo box.
    const address = ui.getByRole('textbox', { name: 'Address', exact: true }).or(ui.getByRole('combobox', { name: 'Address', exact: true }));
    // A control by its name: a button or a menu item, whose name may end with its key.
    const byName = (name) => {
      const pattern = new RegExp(`^(${name})\\b`);
      return ui.getByRole('button', { name: pattern }).or(ui.getByRole('menuitem', { name: pattern }));
    };
    // reach is the first of what locator finds that shows: on the shell, or once one of the
    // shell's controls that open something is pressed. One that shows nothing is closed again
    // with Escape. null when none shows it.
    // The controls that open something, to look in what each opens: those that say they open
    // a popup first, then other expanders, as a sidebar's toggle is one too and Escape
    // doesn't undo it.
    const openersOf = async () => [...await ui.locator('[aria-haspopup]').filter({ visible: true }).all(),
      ...await ui.locator('[aria-expanded]:not([aria-haspopup])').filter({ visible: true }).all()];
    const reach = async (locator) => {
      const shown = locator.filter({ visible: true });
      if (await shown.count()) return shown.first();
      for (const opener of await openersOf()) {
        await opener.click();
        if (await until(async () => (await shown.count()) > 0, 500)) return shown.first();
        await page.keyboard.press('Escape');
      }
      return null;
    };
    // The controls the shell shows, and those a press on misses: the layout follows what the
    // shell draws a frame or more later, so this looks until every control is the shell's.
    const shellsControls = async () => {
      let controls = [];
      let outsideShell = [];
      await until(async () => {
        controls = await w.shell().evaluate((control) => [...document.querySelectorAll(control)]
          .filter((el) => el.checkVisibility({ visibilityProperty: true, opacityProperty: true }))
          .map((el) => ({ what: el.outerHTML.slice(0, 60), rect: el.getBoundingClientRect().toJSON() }))
          .filter(({ rect }) => rect.width > 0 && rect.height > 0 && rect.right > 0 && rect.bottom > 0 && rect.left < innerWidth && rect.top < innerHeight), control);
        outsideShell = [];
        for (const c of controls) {
          const x = Math.min(Math.max(c.rect.x + c.rect.width / 2, 0), 1099);
          const y = Math.min(Math.max(c.rect.y + c.rect.height / 2, 0), 699);
          if ((await regions({ x, y })).hit !== 'shell') outsideShell.push(c.what);
        }
        return controls.length > 0 && outsideShell.length === 0;
      });
      return { controls, outsideShell };
    };

    // A check that throws fails the rule it was checking, and leaves the rest unchecked.
    let current = 2;
    if (!ready) {
      for (let n = 2; n <= 12; n++) rule(n, 'not checked: the shell never came up', false);
    } else {
      try {
        await activeShows('at the start');
        await openTab();
        await tabCount(2);
        await activeShows('after a new tab');
        await openTab();
        await tabCount(3);
        await activeShows('after another');
        // A shell may put new tabs first or last (newTabsAt), so the active one is either.
        let r = await regions();
        const another = r.active === r.tabs[0].id ? 'tab.selectLast' : 'tab.select1';
        await showsWithNoFrame('as another tab is made active', () => fire('menu', another));
        await activeShows('after another tab was made active');
        r = await regions();
        await fire('open', 'https://opened.test/', { tab: r.active });
        await tabCount(4);
        await activeShows('after a page opened a tab');
        await showsWithNoFrame('as the active tab closes', () => fire('menu', 'tab.close'));
        await tabCount(3);
        await activeShows('after the active tab closed');
        await page.setViewportSize({ width: 900, height: 600 });
        await until(async () => (await regions()).window.W === 900);
        await activeShows('after a resize');
        await page.setViewportSize({ width: 1100, height: 700 });
        await until(async () => (await regions()).window.W === 1100);
        await activeShows('after a resize back');

        // 4. The tabs as elements.
        current = 4;
        r = await regions();
        let d = await drawn();
        rule(4, 'each of Go\'s tabs is an element with role=tab and its data-tab, in order', JSON.stringify(d.map((t) => t.tab)) === JSON.stringify(r.tabs.map((t) => t.id)), JSON.stringify({ drawn: d, go: r.tabs.map((t) => t.id) }));
        rule(4, 'the active one, and only it, is aria-selected', d.every((t) => (t.selected === 'true') === (t.tab === r.active)), JSON.stringify({ drawn: d, active: r.active }));
        const other = r.tabs.find((t) => t.id !== r.active).id;
        // A tab may be in a sheet one of the shell's controls opens, as a phone's switcher
        // is: each is pressed in turn until the tab shows, and closed again with Escape.
        const otherEl = tabEls.nth(r.tabs.findIndex((t) => t.id === other));
        for (const opener of await openersOf()) {
          if (await otherEl.isVisible()) break;
          await opener.click();
          if (!(await until(() => otherEl.isVisible(), 500))) await page.keyboard.press('Escape');
        }
        await otherEl.click();
        rule(4, 'a click on a tab makes it active', await until(async () => (await regions()).active === other && (await drawn()).find((t) => t.tab === other)?.selected === 'true'), JSON.stringify(await regions().then((r) => r.active)));
        // Tab groups are Go's, whatever the shell makes of them (docs/groups.md): with two
        // tabs in one, every tab is still an element, and a click still makes it active.
        r = await regions();
        await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'createGroup', ids: r.tabs.slice(0, 2).map((t) => t.id) }) });
        await settle(page);
        d = await drawn();
        rule(4, 'with two tabs in a group, each tab is still an element', r.tabs.every((t) => d.some((x) => x.tab === t.id)), JSON.stringify(d));
        const grouped = r.tabs[1].id === r.active ? r.tabs[0].id : r.tabs[1].id;
        const groupedEl = tabEls.nth((await drawn()).findIndex((t) => t.tab === grouped));
        for (const opener of await openersOf()) {
          if (await groupedEl.isVisible()) break;
          await opener.click();
          if (!(await until(() => groupedEl.isVisible(), 500))) await page.keyboard.press('Escape');
        }
        await groupedEl.click();
        rule(4, 'and a click on one in the group makes it active', await until(async () => (await regions()).active === grouped), JSON.stringify(await regions().then((r) => r.active)));
        await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'activateTab', id: other }) });
        await until(async () => (await regions()).active === other);
        await settle(page);

        // 5. The address bar.
        current = 5;
        await fire('key', 'focusAddressBar', { tab: other });
        const inField = () => address.evaluateAll((els) => document.hasFocus() && els.includes(document.activeElement));
        rule(5, 'focusAddressBar puts the keyboard in the text field named Address', await until(inField), await w.shell().evaluate(() => document.activeElement?.outerHTML.slice(0, 80)));
        await page.keyboard.press('ControlOrMeta+A');
        await page.keyboard.type('contract.test/typed');
        await page.keyboard.press('Enter');
        rule(5, 'an address and Enter take the active tab there', await until(async () => (await regions()).tabs.find((t) => t.id === other)?.url === 'https://contract.test/typed'), JSON.stringify((await regions()).tabs.find((t) => t.id === other)));
        await activeShows('after a navigation');

        // 6. What the shell draws to be pressed is the shell's.
        current = 6;
        const { controls, outsideShell } = await shellsControls();
        rule(6, `every one of the ${controls.length} controls is the shell's`, controls.length > 0 && outsideShell.length === 0, outsideShell.join(' | '));

        // 7. A press in the middle of each page it shows.
        current = 7;
        r = await regions();
        for (const v of r.visible) {
          const x = v.rect.x + v.rect.w / 2;
          const y = v.rect.y + v.rect.h / 2;
          // The keyboard goes elsewhere first, as a shell can send it.
          // Its end is the shell's frame holding the keyboard too, which the window gives it
          // a moment after Go has it; a press before that would lose the keyboard to it.
          await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'focusTab', id: 0 }) });
          await until(async () => (await regions()).focused === 0 && (await w.shell().evaluate(() => document.hasFocus())));
          // With the middle button: the middle of a mock page may hold one of its buttons,
          // which a left press would set off, and a right press opens the right-click menu,
          // which a shell draws and gives the keyboard (rule 16).
          // The pointer over the page first: the window lets presses through the shell's frame
          // to the page under it once it has seen the pointer there (core/cmd/dev).
          await page.mouse.move(x - 1, y);
          await until(() => page.evaluate(() => document.querySelector('iframe.shell').style.pointerEvents === 'none'));
          await page.mouse.click(x, y, { button: 'middle' });
          rule(7, `a press in the middle of tab ${v.tab}'s page reaches it`, (await regions({ x, y })).hit === 'page' && await until(async () => (await regions()).focused === v.tab), JSON.stringify(await regions({ x, y }).then((h) => ({ hit: h.hit, focused: h.focused }))));
        }
        await activeShows('after a press in a page');

        // 8. Drag space, and the native buttons over no page.
        current = 8;
        r = await regions();
        rule(8, 'some space is marked drag', r.drag.length > 0, JSON.stringify(r.drag));
        const c = r.window.Controls;
        const under = r.visible.filter(({ rect: p }) => c.w > 0 && p.x < c.x + c.w && c.x < p.x + p.w && p.y < c.y + c.h && c.y < p.y + p.h);
        rule(8, 'no page lies under the native window buttons', under.length === 0, JSON.stringify({ controls: c, under }));

        // 9. Reloaded, the same pages.
        current = 9;
        const shownSet = (r) => JSON.stringify(r.visible.map((v) => v.tab).sort((a, b) => a - b));
        const before = shownSet(await regions());
        await w.shell().evaluate(() => { window.beforeReload = true; location.reload(); });
        const reloaded = await until(async () => (await w.shell()?.evaluate(() => !window.beforeReload).catch(() => false)) && up(), 10000);
        await settle(page);
        const after = shownSet(await regions());
        rule(9, 'reloaded, it comes back showing the same pages', reloaded && before === after, JSON.stringify({ before, after }));

        // 10. Away to another shell and back, through the pref, as View, Shell does.
        current = 10;
        const away = registry.find((s) => s.id !== id).id;
        await fire('menu', `shells:${away}`);
        rule(10, `switched away, the window loads ${away}`, await until(async () => (await regions()).shell === away && shows(await regions()), 10000), JSON.stringify((await regions()).shell));
        await fire('menu', `shells:${id}`);
        ready = await until(up, 10000);
        rule(10, 'switched back, it comes up from Go\'s data: its tabs, and the active one shown', ready, JSON.stringify(await drawn().catch((e) => e.message)));
        await insideAndApart('after switching back');

        // 11. Settings: a control named so, on the shell or in a menu one of its controls
        // opens. A menu item may show its key after the name.
        current = 11;
        const named = /^Settings\b/;
        const settings = ui.getByRole('button', { name: named }).or(ui.getByRole('menuitem', { name: named })).filter({ visible: true });
        // None on the shell: each control that opens something is pressed in turn, until
        // one shows it.
        const openers = await openersOf();
        // One that shows nothing is closed again with Escape, as rule 12 does.
        while ((await settings.count()) === 0 && openers.length > 0) {
          await openers.shift().click();
          if (!(await until(async () => (await settings.count()) > 0, 500))) await page.keyboard.press('Escape');
        }
        const found = (await settings.count()) > 0;
        rule(11, 'a control named Settings is on the shell, or in a menu one of its controls opens', found);
        if (found) {
          await settings.first().click();
          rule(11, 'pressed, it opens the settings tab', await settingsShown());
          await closeSettings();
        }

        // 12. The basic controls, each found only by its role and its name, as a screen
        // reader finds it, on the shell or in a menu one of its controls opens, and pressed
        // or typed into to see it work.
        current = 12;
        const escaped = (text) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        // basic checks one control: that it is there, and that pressing it does what done
        // waits for.
        const basic = async (what, locator, press, done) => {
          const found = await reach(locator);
          if (!rule(12, `${what}: found by its role and name`, !!found)) return;
          const which = await found.evaluate((el) => el.outerHTML.slice(0, 80));
          await press(found);
          rule(12, `${what}: does its job`, await done(), which);
        };
        const click = (el) => el.click();
        const active = async () => {
          const r = await regions();
          return r.tabs.find((t) => t.id === r.active);
        };
        // Whether the active tab has loaded url.
        const at = (url) => until(async () => {
          const t = await active();
          return t.url === url && !t.loading;
        });

        // History to go back and forward in, made as a page makes it.
        const tab = (await regions()).active;
        await fire('navigate', 'https://contract.test/one', { tab });
        await at('https://contract.test/one');
        await fire('navigate', 'https://contract.test/two', { tab });
        await at('https://contract.test/two');
        await basic('Back', byName('Back'), click, () => at('https://contract.test/one'));
        await basic('Forward', byName('Forward'), click, () => at('https://contract.test/two'));
        // Reload loads the page again, which its mock page shows.
        const mockPage = await (await page.locator(`iframe.mock-page[data-tab="${tab}"]`).elementHandle()).contentFrame();
        await mockPage.evaluate(() => {
          const shown = document.getElementById('state');
          window.states = [];
          new MutationObserver(() => window.states.push(shown.textContent)).observe(shown, { childList: true, characterData: true, subtree: true });
        });
        await basic('Reload', byName('Reload'), click, async () =>
          await until(() => mockPage.evaluate(() => window.states.includes('Loading'))) && at('https://contract.test/two'));

        // New Tab is a way to a new tab: the press makes one, or puts the keyboard in a field
        // where an address and Enter make one.
        const had = (await regions()).tabs.map((t) => t.id);
        let opened = 0;
        const fresh = async (url) => {
          const r = await regions();
          const t = r.tabs.find((t) => !had.includes(t.id));
          opened = t?.id || 0;
          return opened !== 0 && r.active === opened && (!url || (t.url === url && !t.loading));
        };
        await basic('New Tab', byName('New Tab'), click, async () => {
          if (!(await until(async () => (await fresh()) || (await inTextField())))) return false;
          if (await fresh()) return true;
          await page.keyboard.type('contract.test/new');
          await page.keyboard.press('Enter');
          return until(() => fresh('https://contract.test/new'));
        });
        await basic('the text field named Address', address, async (field) => {
          await field.click();
          await page.keyboard.press('ControlOrMeta+A');
          await page.keyboard.type('close.test/tab');
          await page.keyboard.press('Enter');
        }, () => at('https://close.test/tab'));
        // The tab just opened has a title of its own, which no other tab has.
        await until(async () => (await active()).title !== '');
        const title = (await active()).title;
        await basic(`a way to close a tab, Close Tab or Close ${title}`, byName(`Close Tab|Close ${escaped(title)}`), click,
          () => until(async () => !(await regions()).tabs.some((t) => t.id === opened)));

        await basic('Settings', byName('Settings'), click, settingsShown);
        await closeSettings();
        // Extensions, whose menu's Manage extensions opens the settings page. A desktop's
        // button shows only once an extension is installed; a phone's row is in its menu.
        if (!registry.find((s) => s.id === id).phone) {
          const button = ui.getByRole('button', { name: 'Extensions', exact: true });
          rule(12, 'Extensions: no button while none is installed', (await button.count()) === 0);
          await lib.loadExtension();
          rule(12, 'Extensions: a button once one is', await until(() => button.isVisible()));
        }
        await basic('Extensions', byName('Extensions'), async (el) => {
          await el.click();
          await byName('Manage extensions').filter({ visible: true }).first().click();
        }, settingsShown);
        await closeSettings();
      } catch (e) {
        rule(current, 'its checks ran to their end', false, e.message.split('\n')[0]);
        for (let n = current + 1; n <= 12; n++) rule(n, 'not checked: an earlier check ended the run', false);
      }
    }

    // 15. A page's dialogs, on every shell.
    if (noDialogsYet[id]) {
      rule(15, `not checked yet: ${noDialogsYet[id]}`, true);
    } else {
      try {
        const ask = ui.getByRole('alertdialog');
        const answers = async () => (await regions()).dialogAnswers || [];
        const before = (await answers()).length;
        await fire('confirm', 'Go on?');
        rule(15, 'a confirm shows as an alertdialog with its words', await until(async () => (await ask.isVisible()) && (await ask.innerText()).includes('Go on?')));
        rule(15, "with Go's buttons, OK and Cancel, by name", (await ask.getByRole('button', { name: 'OK' }).count()) === 1 && (await ask.getByRole('button', { name: 'Cancel' }).count()) === 1);
        // A screen reader reads the control with the keyboard, not the words above it.
        if (!registry.find((s) => s.id === id).phone) {
          rule(15, 'the button with the keyboard is described by the words', await until(() => ask.evaluate((card) => {
            const at = card.ownerDocument.activeElement;
            return card.contains(at) && at.tagName === 'BUTTON' && card.ownerDocument.getElementById(at.getAttribute('aria-describedby'))?.innerText === 'Go on?';
          })));
        }
        const home = (await regions()).active;
        await openTab();
        rule(15, 'another tab shown hides it', await until(async () => (await regions()).active !== home && (await ask.count()) === 0));
        // By its tab where one shows; a phone's tabs sit in a switcher that's shut, so there
        // Go shows it, as the switcher would.
        const homeTab = ui.locator(`[role=tab][data-tab="${home}"]`).first();
        if (await homeTab.isVisible()) await homeTab.click({ force: true });
        else await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'activateTab', id: home }) });
        rule(15, 'and showing its tab again brings it back', await until(() => ask.isVisible()));
        await ask.getByRole('button', { name: 'OK' }).click();
        rule(15, 'OK answers the page yes', await until(async () => (await answers()).length === before + 1 && (await answers()).at(-1).ok === true));
        await fire('prompt', 'Name?');
        await until(() => ask.isVisible());
        const field = ask.getByRole('textbox');
        rule(15, 'a prompt has a field', (await field.count()) === 1);
        await field.fill('Ada');
        await ask.getByRole('button', { name: 'OK' }).click();
        rule(15, "and OK answers with the field's text", await until(async () => (await answers()).at(-1)?.text === 'Ada'));
        // Closing a tab behind another with unsaved work: its question can't wait unseen.
        const behind = (await regions()).tabs.map((t) => t.id).find((t) => t !== home);
        await lib.fire('beforeunload', '', { tab: behind });
        rule(15, 'a tab behind that asks whether to leave comes to the front with its question', await until(async () => (await regions()).active === behind && (await ask.isVisible()) && (await ask.innerText()).includes('Leave site?')));
        await ask.getByRole('button', { name: 'Leave' }).click();
        await until(async () => (await ask.count()) === 0);
        await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'activateTab', id: home }) });
        // On the screen too, as what the page asks next is asked of the tab shown.
        await until(async () => { const r = await regions(); return r.active === home && r.visible.some((v) => v.tab === home); });
      } catch (e) {
        // What the window was when it stopped: which tab Go had active and showed, and a
        // picture, so a confirm that never came can be told from one drawn somewhere else.
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/contract-15-failed-${id}.png`) }).catch(() => {});
        const r = await regions().catch(() => ({}));
        const was = JSON.stringify({ active: r.active, visible: (r.visible || []).map((v) => v.tab), tabs: (r.tabs || []).map((t) => [t.id, t.url, t.loading]), settings: r.settings });
        rule(15, 'its checks ran to their end', false, `${e.message.split('\n')[0]} | ${was} | alertdialogs ${await ui.getByRole('alertdialog').count().catch(() => '?')}`);
      }
    }

    // 22. A site's sign-in, on every shell that draws dialogs.
    if (noDialogsYet[id]) {
      rule(22, `not checked yet: ${noDialogsYet[id]}`, true);
    } else {
      try {
        const ask = ui.getByRole('alertdialog');
        await fire('signin', 'Staff only');
        rule(22, 'a sign-in shows as an alertdialog with Username and Password', await until(async () => (await ask.isVisible()) && (await ask.getByRole('textbox', { name: 'Username' }).count()) === 1 && (await ask.getByLabel('Password').count()) === 1));
        await ask.getByRole('textbox', { name: 'Username' }).fill('ada');
        await ask.getByLabel('Password').fill('secret');
        await ask.getByRole('button', { name: 'Sign in' }).click();
        rule(22, "Go's Sign in answers with both", await until(async () => ((await regions()).dialogAnswers || []).at(-1)?.text === 'ada:secret'));
      } catch (e) {
        rule(22, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 16. The right-click menu, on a desktop shell.
    const shell = registry.find((s) => s.id === id);
    if (shell.phone) {
      // A phone's right click is its long press, opening the same sheet; with a mouse, as in
      // a narrow window on a tablet, the sheet closes on Escape and a press outside
      // (docs/large-screens.md). large-screens.cjs sees its rows light under a mouse.
      try {
        const sheet = ui.getByRole('dialog', { name: 'Link' });
        const open = async (link) => {
          await fire('contextMenu', JSON.stringify({ x: 60, y: 60, link }));
          return until(() => sheet.isVisible());
        };
        const closed = () => until(async () => (await sheet.count()) === 0);
        rule(16, 'a right click on a link opens the sheet a long press does', await open('https://contract.test/menu'));
        await page.keyboard.press('Escape');
        rule(16, 'Escape closes it', await closed());
        await open('https://contract.test/outside');
        await page.mouse.click(10, 10);
        rule(16, 'a press outside closes it', await closed());
      } catch (e) {
        rule(16, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    } else if (noMenuYet[id]) {
      rule(16, `not checked yet: ${noMenuYet[id]}`, true);
    } else {
      try {
        const menu = ui.getByRole('menu').first();
        const open = async (link) => {
          await fire('contextMenu', JSON.stringify({ x: 60, y: 60, link }));
          return until(() => menu.isVisible());
        };
        const closed = () => until(async () => (await ui.getByRole('menu').count()) === 0);
        rule(16, 'a right click on a link opens a role=menu', await open('https://contract.test/menu'));
        const copy = ui.getByRole('menuitem', { name: /^Copy Link/ });
        rule(16, "Go's Copy Link is a menuitem by its title", (await copy.count()) === 1, JSON.stringify(await ui.getByRole('menuitem').allInnerTexts()));
        await copy.click();
        rule(16, 'choosing it makes Go do it, and the menu goes', (await until(async () => (await regions()).clipboard === 'https://contract.test/menu')) && (await closed()));
        await open('https://contract.test/escape');
        await menu.press('Escape');
        rule(16, 'Escape closes it', await closed());
        await open('https://contract.test/outside');
        const v = (await regions()).visible[0].rect;
        await page.mouse.click(v.x + v.w - 20, v.y + v.h - 20);
        rule(16, 'a press outside closes it, and nothing ran', (await closed()) && (await regions()).clipboard === 'https://contract.test/menu');
      } catch (e) {
        rule(16, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 30. The permission prompt.
    if (noPromptYet[id]) {
      rule(30, `not checked yet: ${noPromptYet[id]}`, true);
    } else {
      try {
        const asked = (host, kinds) => ui.getByRole('dialog', { name: `${host} wants to ${kinds}` });
        // Go's statuses, as the mock reports them: 0 ask, 1 granted, 2 denied.
        const answered = async (n) => {
          let a = [];
          await until(async () => (a = (await regions()).permissions).length === n);
          return a[n - 1]?.statuses || [];
        };
        // Whether tab has committed url: Go has the address from the load's start.
        const loaded = (tab, url) => until(async () => {
          const t = (await regions()).tabs.find((x) => x.id === tab);
          return t?.url === url && !t.loading;
        });
        const tab = (await regions()).active;
        await fire('navigate', 'https://contract.test/call', { tab });
        await loaded(tab, 'https://contract.test/call');
        await fire('permission', 'camera,microphone', { tab });
        const prompt = asked('contract.test', 'use your camera and microphone');
        rule(30, 'a request for the camera and microphone brings a dialog named by its question, with the site', await until(() => prompt.isVisible()));
        await prompt.getByRole('button', { name: 'Allow this time', exact: true }).click();
        rule(30, 'Allow this time grants both, and the dialog goes', JSON.stringify(await answered(1)) === '[1,1]' && (await until(async () => (await prompt.count()) === 0)));
        await fire('permission', 'notifications', { tab });
        const notify = asked('contract.test', 'show notifications');
        await until(() => notify.isVisible());
        rule(30, 'a notifications question has Block and Allow, and no Allow this time', (await notify.getByRole('button', { name: 'Allow', exact: true }).count()) === 1 && (await notify.getByRole('button', { name: 'Allow this time' }).count()) === 0);
        await notify.getByRole('button', { name: 'Block' }).click();
        rule(30, 'Block denies it', JSON.stringify(await answered(2)) === '[2]');
        await fire('navigate', 'https://other.test/call', { tab });
        await loaded(tab, 'https://other.test/call');
        await fire('permission', 'camera', { tab });
        const again = asked('other.test', 'use your camera');
        await until(() => again.isVisible());
        await page.keyboard.press('Escape');
        rule(30, 'Escape dismisses it, answering neither', JSON.stringify(await answered(3)) === '[0]' && (await until(async () => (await again.count()) === 0)));
        // The OS refusing what the site is allowed (docs/media-permissions.md): the mock
        // system plays macOS here.
        await fire('navigate', 'https://os.test/call', { tab });
        await loaded(tab, 'https://os.test/call');
        await fire('permission', 'camera', { tab });
        const site = asked('os.test', 'use your camera');
        await until(() => site.isVisible());
        await site.getByRole('button', { name: 'Always allow', exact: true }).click();
        await answered(4);
        await fire('mediaOS', 'refuse camera');
        await fire('permission', 'camera', { tab });
        const os = ui.getByRole('dialog', { name: "macOS hasn't let Project B use your camera" });
        rule(30, "the OS's no, for a site allowed, is the prompt's state in the OS's words, the page waiting", (await until(() => os.isVisible())) && (await regions()).permissions.length === 4);
        await os.getByRole('button', { name: 'Open settings' }).click();
        await fire('mediaOS', 'refuse');
        await fire('mediaOS', 'return');
        rule(30, 'Open settings, then back with the OS allowing, gives the page the camera and the prompt goes', JSON.stringify(await answered(5)) === '[1]' && (await until(async () => (await os.count()) === 0)));
        await fire('mediaOS', 'refuse camera');
        await fire('navigate', 'https://os.test/again', { tab });
        await loaded(tab, 'https://os.test/again');
        await fire('permission', 'camera', { tab });
        await until(() => os.isVisible());
        await os.getByRole('button', { name: 'Not now' }).click();
        rule(30, 'Not now denies the page, and the prompt goes', JSON.stringify(await answered(6)) === '[2]' && (await until(async () => (await os.count()) === 0)));
        await fire('mediaOS', 'refuse');
        // A page's downloads (docs/video-streams.md): the engine asks about each as a request
        // of the kind automatic-downloads, from a click or not.
        await fire('navigate', 'https://files.test/list', { tab });
        await loaded(tab, 'https://files.test/list');
        const many = asked('files.test', 'download several files');
        await fire('permissionQuiet', 'automatic-downloads', { tab });
        rule(30, "a page's first download with no click goes, unasked", JSON.stringify(await answered(7)) === '[1]' && (await many.count()) === 0);
        await fire('permissionQuiet', 'automatic-downloads', { tab });
        rule(30, 'its second with no click asks, "site wants to download several files", with Block and Allow', (await until(() => many.isVisible())) && (await many.innerText()).includes('files.test') && (await many.getByRole('button', { name: 'Allow', exact: true }).count()) === 1 && (await many.getByRole('button', { name: 'Block', exact: true }).count()) === 1 && (await regions()).permissions.length === 7);
        await fire('permission', 'automatic-downloads', { tab });
        rule(30, 'one started by a click goes meanwhile', JSON.stringify(await answered(8)) === '[1]');
        await many.getByRole('button', { name: 'Allow', exact: true }).click();
        const let9 = JSON.stringify(await answered(9)) === '[1]';
        await fire('permissionQuiet', 'automatic-downloads', { tab });
        rule(30, "Allow lets it go, and the site's later ones with no question", let9 && JSON.stringify(await answered(10)) === '[1]' && (await many.count()) === 0);
        // A secure page reaching the local network (docs/local-network.md): Chrome's words,
        // with Block and Allow and no Allow this time, and no press needed.
        await fire('navigate', 'https://lan.test/printer', { tab });
        await loaded(tab, 'https://lan.test/printer');
        await fire('permissionQuiet', 'local-network', { tab });
        const lan = asked('lan.test', 'access other devices on your local network');
        rule(30, 'a page reaching the local network asks in Chrome\'s words, with Block and Allow and no Allow this time', (await until(() => lan.isVisible())) && (await lan.getByRole('button', { name: 'Allow', exact: true }).count()) === 1 && (await lan.getByRole('button', { name: 'Allow this time' }).count()) === 0);
        await lan.getByRole('button', { name: 'Allow', exact: true }).click();
        rule(30, 'Allow grants it, and the dialog goes', JSON.stringify(await answered(11)) === '[1]' && (await until(async () => (await lan.count()) === 0)));
        // Reading what the person copied: never unasked, and no question without a press.
        await fire('permissionQuiet', 'clipboard-read', { tab });
        const paste = asked('lan.test', 'see the text and images you copy');
        rule(30, 'a page that reads the clipboard with no press gets nothing, and no question', JSON.stringify(await answered(12)) === '[0]' && (await paste.count()) === 0);
        await fire('permission', 'clipboard-read', { tab });
        rule(30, 'from a press it asks, with Allow this time', (await until(() => paste.isVisible())) && (await paste.getByRole('button', { name: 'Allow this time' }).count()) === 1);
        await paste.getByRole('button', { name: 'Allow this time' }).click();
        rule(30, 'Allow this time lets it read', JSON.stringify(await answered(13)) === '[1]' && (await until(async () => (await paste.count()) === 0)));
      } catch (e) {
        rule(30, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 31. Site settings, from the page's site.
    if (noSiteControlYet[id]) {
      rule(31, `not checked yet: ${noSiteControlYet[id]}`, true);
    } else {
      try {
        const tab = (await regions()).active;
        await fire('navigate', 'https://contract.test/site', { tab });
        await until(async () => {
          const t = (await regions()).tabs.find((x) => x.id === tab);
          return t?.url === 'https://contract.test/site' && !t.loading;
        });
        await fire('focusTab', '', { tab });
        const control = ui.getByRole('button', { name: 'Site settings' });
        rule(31, 'on a web page, a control named Site settings is there', await until(() => control.first().isVisible()));
        await control.first().click();
        if (!noPanelYet[id]) {
          await ui.getByRole('dialog', { name: 'Site settings for contract.test' }).getByRole('button', { name: 'Details' }).click();
        }
        const site = page.frameLocator('iframe.our-page[data-page="settings"]').getByRole('region', { name: 'contract.test' });
        rule(31, 'pressed, it opens settings on that site', (await settingsShown()) && (await until(async () => (await site.count()) === 1)));
        await closeSettings();
      } catch (e) {
        rule(31, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 33. The site panel.
    if (noPanelYet[id]) {
      rule(33, `not checked yet: ${noPanelYet[id]}`, true);
    } else {
      try {
        const tab = (await regions()).active;
        await fire('navigate', 'https://contract.test/panel', { tab });
        await until(async () => {
          const t = (await regions()).tabs.find((x) => x.id === tab);
          return t?.url === 'https://contract.test/panel' && !t.loading;
        });
        await fire('focusTab', '', { tab });
        const control = ui.getByRole('button', { name: 'Site settings' }).first();
        const panel = ui.getByRole('dialog', { name: 'Site settings for contract.test' });
        const reopen = async () => {
          await page.keyboard.press('Escape');
          await until(async () => (await panel.count()) === 0);
          await control.click();
          return until(() => panel.isVisible());
        };
        const tabsBefore = (await regions()).tabs.length;
        await control.click();
        rule(33, 'pressed, it opens a dialog named for the site', await until(() => panel.isVisible()));
        await page.waitForTimeout(200);
        fs.mkdirSync(path.join(__dirname, '../../build/e2e'), { recursive: true });
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/site-panel-${id}.png`) });
        const ads = panel.getByRole('switch', { name: /Ad blocker/ });
        rule(33, 'the ad blocker is on, as Go has it', await until(() => ads.isChecked()));
        await ads.click();
        await reopen();
        rule(33, 'switched off, Go keeps it off', await until(async () => !(await ads.isChecked())));
        const sparks = panel.getByRole('switch', { name: /^Sparks/ });
        rule(33, 'Sparks is on, naming the sparks that run here', (await until(() => sparks.isChecked())) && (await panel.getByText('Contract spark').isVisible()));
        await sparks.click();
        const reloadNow = panel.getByRole('button', { name: 'Reload', exact: true });
        rule(33, 'a change the page needs again says so, with Reload', await until(() => reloadNow.isVisible()));
        await reloadNow.click();
        rule(33, 'Reload reloads the page, and the line goes', await until(async () => (await reloadNow.count()) === 0));
        await reopen();
        rule(33, 'switched off, Go keeps sparks off on the site', await until(async () => !(await sparks.isChecked())));
        await sparks.click();
        const block = panel.getByRole('radiogroup', { name: 'Links to other sites' }).getByRole('radio', { name: 'Block' });
        await block.click();
        await reopen();
        rule(33, 'Links to other sites set to Block, Go keeps it', await until(async () => (await block.getAttribute('aria-checked')) === 'true'));
        // HTTP/3 (docs/http3.md): on unless turned off, with a hint only when off.
        const http3 = panel.getByRole('switch', { name: 'Use HTTP/3' });
        const without = panel.getByText('This site loads without HTTP/3');
        rule(33, 'Use HTTP/3 is on, as Go has it, with no hint', (await until(() => http3.isChecked())) && (await without.count()) === 0);
        await http3.click();
        rule(33, 'switched, the page needs loading again, with Reload', await until(() => reloadNow.isVisible()));
        await reopen();
        rule(33, 'switched off, Go keeps it off, and the row says the site loads without HTTP/3', (await until(async () => !(await http3.isChecked()))) && (await without.isVisible()));
        await page.waitForTimeout(400);
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/site-panel-http3-off-${id}.png`) });
        await http3.click();
        await reopen();
        rule(33, 'switched on again, Go has it on', await until(() => http3.isChecked()));
        // Frames that went to a dangerous site were stopped (docs/blocking.md): the panel names
        // the site for one, and says how many, with their sites, for more.
        await fire('frame', 'https://malware.blocking.test/ad', { tab });
        rule(33, 'a stopped frame shows, with its site', await until(() => panel.getByText('Stopped 1 dangerous frame: malware.blocking.test').isVisible()));
        await fire('frame', 'https://malware.blocking.test/other', { tab });
        await fire('frame', 'https://phishing.blocking.test/', { tab });
        rule(33, 'more of them show how many, and their sites', (await until(() => panel.getByText('Stopped 3 dangerous frames').isVisible())) && (await panel.getByText('malware.blocking.test, phishing.blocking.test').isVisible()));
        for (const more of ['xn--mnchen-3ya', 'xn--exmple-4nf']) await fire('frame', `https://${more}.blocking.test/`, { tab });
        rule(33, 'three sites are named, and how many more', await until(async () => /malware\.blocking\.test, phishing\.blocking\.test, \S+ and 1 more/.test(await panel.innerText())));
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/site-panel-frames-${id}.png`) });
        // Under Block, a popup the page opens to another site closes at once, and the
        // address field counts it: a press opens the panel.
        await page.keyboard.press('Escape');
        await until(async () => (await panel.count()) === 0);
        await fire('open', 'https://elsewhere.test/', { tab });
        const popups = ui.getByRole('button', { name: '1 pop-up blocked' });
        rule(33, 'a popup to another site under Block closes, and the field counts it', (await until(() => popups.isVisible())) && (await regions()).tabs.length === tabsBefore);
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/popups-field-1-${id}.png`) });
        await popups.click();
        rule(33, 'the count opens the panel', await until(() => panel.isVisible()));
        await page.waitForTimeout(200);
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/popups-panel-1-${id}.png`) });
        await ads.click();
        await panel.getByRole('radiogroup', { name: 'Links to other sites' }).getByRole('radio', { name: 'Allow' }).click();
        await page.keyboard.press('Escape');
        rule(33, 'Escape closes it', await until(async () => (await panel.count()) === 0));
        // A pop-up, a tab the page opens with no tap first, closes while Allow pop-ups is
        // off, as it is by default, and counts; the panel's Open it opens it beside.
        await fire('popup', 'https://contract.test/first', { tab });
        await fire('popup', 'https://contract.test/popup', { tab });
        const two = ui.getByRole('button', { name: '3 pop-ups blocked' });
        rule(33, 'a pop-up opened with no tap closes, and the field counts it', (await until(() => two.isVisible())) && (await regions()).tabs.length === tabsBefore);
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/popups-field-3-${id}.png`) });
        await two.click();
        const once = panel.getByRole('button', { name: 'Open the last one' });
        const popupChoice = (word) => panel.getByRole('radiogroup', { name: 'Pop-ups' }).getByRole('radio', { name: word });
        rule(33, 'the panel says how many were blocked, with Open the last one and Pop-ups at Block', (await until(() => once.isVisible())) && (await panel.getByText('3 blocked on this page').isVisible()) && (await popupChoice('Block').getAttribute('aria-checked')) === 'true');
        await page.waitForTimeout(200);
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/popups-panel-3-${id}.png`) });
        await once.click();
        const popupTab = async () => (await regions()).tabs.find((x) => x.url === 'https://contract.test/popup');
        rule(33, 'Open the last one opens the pop-up in a tab, and the panel closes', (await until(async () => !!(await popupTab()))) && (await regions()).tabs.length === tabsBefore + 1 && (await panel.count()) === 0);
        await fire('menu', 'tab.close');
        await until(async () => (await regions()).tabs.length === tabsBefore);
        await fire('focusTab', '', { tab });
        // Pop-ups at Allow, the next one opens.
        await control.click();
        await until(() => panel.isVisible());
        await popupChoice('Allow').click();
        await reopen();
        rule(33, 'Pop-ups set to Allow, Go keeps it', await until(async () => (await popupChoice('Allow').getAttribute('aria-checked')) === 'true'));
        await page.keyboard.press('Escape');
        await until(async () => (await panel.count()) === 0);
        await fire('popup', 'https://contract.test/allowed', { tab });
        rule(33, 'under Allow, a pop-up opens', await until(async () => (await regions()).tabs.length === tabsBefore + 1));
        await fire('menu', 'tab.close');
        await until(async () => (await regions()).tabs.length === tabsBefore);
        await fire('focusTab', '', { tab });
        await control.click();
        await until(() => panel.isVisible());
        await popupChoice('Block').click();
        await page.keyboard.press('Escape');
        await until(async () => (await panel.count()) === 0);
      } catch (e) {
        rule(33, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 32. The notice over a page with nothing to show.
    if (noNoticeYet[id]) {
      rule(32, `not checked yet: ${noNoticeYet[id]}`, true);
    } else {
      try {
        const tab = (await regions()).active;
        const tabNow = async () => (await regions()).tabs.find((x) => x.id === tab);
        const loaded = (url) => until(async () => {
          const t = await tabNow();
          return t?.url === url && !t.loading && !t.notice;
        });
        const alert = (text) => ui.getByRole('alert').filter({ hasText: text });
        // A page refused for its site failed at nothing: while its alert is up, the shell's
        // word for it is the site's, Not secure or Dangerous, never Failed, which reads as the
        // network's fault and hides the reason.
        const markOf = (word, host) => noSiteControlYet[id]
          ? ui.getByRole('button', { name: new RegExp(`^Address bar, ${word}, (https?://)?${host.replace(/\./g, '\\.')}`) })
          : ui.getByRole('button', { name: `${word} · Site settings` });
        const saysFailed = async () => (await ui.getByText('Failed', { exact: true }).count()) > 0;
        await fire('navigate', 'https://contract.test/down', { tab });
        await loaded('https://contract.test/down');
        await fire('fail', 'refused ERR_CONNECTION_REFUSED', { tab });
        const failed = alert("Can't reach contract.test");
        rule(32, 'a load that fails brings an alert with Go\'s sentence', await until(() => failed.isVisible()));
        await failed.getByRole('button', { name: 'Try again' }).click();
        rule(32, 'Try again loads the page again, and the alert goes', (await loaded('https://contract.test/down')) && (await until(async () => (await ui.getByRole('alert').count()) === 0)));
        // A QUIC failure offers HTTP/3 off for the site (docs/http3.md), beside Try again.
        await fire('fail', 'unreachable ERR_QUIC_PROTOCOL_ERROR', { tab });
        const quic = alert("Can't reach contract.test");
        const off = quic.getByRole('button', { name: 'Turn off HTTP/3 for this site' });
        rule(32, 'a QUIC failure offers Turn off HTTP/3 for this site', await until(() => off.isVisible()));
        // A phone's notice at a phone's width, where its actions no longer fit on one line.
        const phone = !!registry.find((s) => s.id === id).phone;
        if (phone) {
          await page.setViewportSize({ width: 412, height: 800 });
          await until(async () => (await regions()).window.W === 412);
          await page.waitForTimeout(200);
        }
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/notice-quic-${id}.png`) });
        if (phone) {
          await page.setViewportSize({ width: 1100, height: 700 });
          await until(async () => (await regions()).window.W === 1100);
        }
        await off.click();
        rule(32, 'which loads the page again, and the alert goes', (await loaded('https://contract.test/down')) && (await until(async () => (await ui.getByRole('alert').count()) === 0)));
        await fire('certificate', 'https://old.test/', { tab });
        const warning = alert("old.test's certificate has expired");
        rule(32, 'a bad certificate brings an alert that says what is wrong with it', await until(() => warning.isVisible()));
        rule(32, 'and meanwhile the address says Not secure, not Failed', (await until(() => markOf('Not secure', 'old.test').first().isVisible())) && !(await saysFailed()));
        rule(32, 'with Details, which alone has Open anyway', (await warning.getByRole('button', { name: 'Open anyway' }).count()) === 0);
        await warning.getByRole('button', { name: 'Details' }).click();
        await warning.getByRole('button', { name: 'Open anyway' }).click();
        rule(32, 'Open anyway opens the page, which is then not secure', (await loaded('https://old.test/')) && (await tabNow()).connection === 'insecure' && (await until(async () => (await ui.getByRole('alert').count()) === 0)));
        // HTTPS first (docs/https-first.md): a site with only http stops on Go's http notice,
        // Go back first; Continue to site opens it over http and allows its host, which its
        // site panel says, with Remove.
        await fire('httpOnly', 'http://old.example.com/menu', { tab });
        const httpOnly = alert("old.example.com doesn't support a secure connection");
        rule(32, 'a site with only http brings an alert that says so, with Go back first, then Continue to site',
          (await until(() => httpOnly.isVisible())) &&
          (await until(async () => (await httpOnly.getByRole('button').evaluateAll((bs) => bs.map((b) => b.textContent.trim()))).join(',') === 'Go back,Continue to site')));
        rule(32, 'and meanwhile its address says Not secure, not Failed', (await until(() => markOf('Not secure', 'old.example.com').first().isVisible())) && !(await saysFailed()));
        await settle(page);
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/notice-http-${id}.png`) });
        await httpOnly.getByRole('button', { name: 'Continue to site' }).click();
        rule(32, 'Continue to site opens it over http, not secure, its host allowed',
          (await loaded('http://old.example.com/menu')) && (await until(async () => {
            const t = await tabNow();
            return t.connection === 'insecure' && t.httpAllowedUntil > 0;
          })));
        if (!noPanelYet[id] && !noSiteControlYet[id]) {
          await fire('focusTab', '', { tab });
          await ui.getByRole('button', { name: /Site settings/ }).first().click();
          const sitePanel = ui.getByRole('dialog', { name: 'Site settings for old.example.com' });
          const remove = sitePanel.getByRole('button', { name: 'Remove', exact: true });
          rule(32, 'its site panel says it is allowed without HTTPS, until a day, with Remove',
            (await until(() => remove.isVisible())) && (await sitePanel.getByText('Allowed without HTTPS').isVisible()) && /Until \d+ [A-Z][a-z]+/.test(await sitePanel.textContent()));
          await page.waitForTimeout(200);
          await page.screenshot({ path: path.join(__dirname, `../../build/e2e/site-panel-http-allowed-${id}.png`) });
          await remove.click();
          rule(32, 'Remove forgets it', await until(async () => !(await tabNow()).httpAllowedUntil && (await remove.count()) === 0));
          await page.keyboard.press('Escape');
          await until(async () => (await sitePanel.count()) === 0);
        }
        // Two plain pages after it, for the checks after these: a refused site adds no entry,
        // so their Go back goes to the page before the one shown, which is then a plain one,
        // not old.example.com, which warns again once removed.
        for (const after of ['https://contract.test/after-http', 'https://contract.test/after-http-2']) {
          await fire('navigate', after, { tab });
          await loaded(after);
        }
        // A site the dangerous sites' lists name (the dev app's test hosts, as
        // tools/lists/test-phishing.txt has them): the unsafe notice, Go back first.
        const unsafe = alert('phishing.blocking.test may be trying to steal your information');
        await fire('navigate', 'https://phishing.blocking.test/login', { tab });
        rule(32, 'a dangerous site brings an alert that says what it may do, and which list named it',
          (await until(() => unsafe.isVisible())) && (await unsafe.textContent()).includes('Project B test: phishing lists it as a phishing site.'));
        const goBack = unsafe.getByRole('button', { name: 'Go back' });
        const openAnyway = unsafe.getByRole('button', { name: 'Open anyway' });
        const answersNow = () => unsafe.getByRole('button').evaluateAll((bs) => bs.map((b) => b.textContent.trim()).join(','));
        rule(32, 'with Go back first, then Details', (await goBack.isVisible()) && (await answersNow()) === 'Go back,Details');
        await unsafe.getByRole('button', { name: 'Details' }).click();
        rule(32, 'which says what to be careful of, with Open anyway last', (await until(() => openAnyway.isVisible())) && (await answersNow()) === 'Go back,Details,Open anyway' &&
          (await unsafe.innerText()).includes("don't type anything there"));
        rule(32, 'and meanwhile the address says Dangerous, not Failed', (await until(() => markOf('Dangerous', 'phishing.blocking.test').first().isVisible())) && !(await saysFailed()));
        await goBack.click();
        rule(32, 'Go back leaves it, and the alert goes', await until(async () => {
          const t = await tabNow();
          return !t.loading && !t.notice && !t.url.includes('blocking.test') && (await ui.getByRole('alert').count()) === 0;
        }));
        await fire('navigate', 'https://phishing.blocking.test/login', { tab });
        await until(() => unsafe.isVisible());
        await unsafe.getByRole('button', { name: 'Details' }).click();
        await unsafe.getByRole('button', { name: 'Open anyway' }).click();
        rule(32, 'Open anyway opens a dangerous site', (await loaded('https://phishing.blocking.test/login')) && (await until(async () => (await ui.getByRole('alert').count()) === 0)));
        // Opened anyway, the site's control says Dangerous, as Not secure stays after a
        // certificate is passed; a shell with no site control yet says it in its address
        // field's name.
        await fire('focusTab', '', { tab });
        const dangerous = markOf('Dangerous', 'phishing.blocking.test');
        rule(32, noSiteControlYet[id] ? 'and the address field is named Dangerous, then the site' : 'and the address field\'s site control is named Dangerous · Site settings',
          await until(async () => (await tabNow()).danger?.list === 'Project B test: phishing' && (await dangerous.first().isVisible())));
        await settle(page);
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/dangerous-${id}.png`) });
      } catch (e) {
        rule(32, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 17. Downloads. On a phone the control may be an item of the menu one of the shell's
    // controls opens, and the file shows in the phone's Downloads rather than Finder.
    if (noDownloadsYet[id]) {
      rule(17, `not checked yet: ${noDownloadsYet[id]}`, true);
    } else {
      try {
        const reveal = shell.phone ? 'Show in Downloads' : 'Show in Finder';
        const control = ui.getByRole('button', { name: 'Downloads' }).or(ui.getByRole('menuitem', { name: 'Downloads' }));
        await fire('download', 'https://contract.test/files/contract.pdf');
        const menu = ui.getByRole('button', { name: 'Menu', exact: true });
        const shows = async () => {
          if (await control.first().isVisible()) return true;
          if (shell.phone && await menu.isVisible()) await menu.click();
          return control.first().isVisible();
        };
        rule(17, 'a download brings a control named Downloads', await until(shows));
        await control.first().click();
        // The list is the shell's own, or the Downloads page, one of our tabs, which the
        // control opens.
        const inShell = ui.getByRole('listitem', { name: 'contract.pdf' });
        const inPage = page.frameLocator('iframe.our-page[data-page="downloads"]').getByRole('listitem', { name: 'contract.pdf' });
        let entry = null;
        rule(17, 'which opens a list with the download by its file name', await until(async () => {
          entry = (await inShell.isVisible()) ? inShell : (await inPage.isVisible()) ? inPage : null;
          return entry !== null;
        }));
        // A phone's dense page keeps it in the row's ⋮, a sheet of actions.
        let holder = entry;
        const actions = entry.getByRole('button', { name: 'Actions for contract.pdf' });
        if (await actions.count()) {
          await actions.click();
          holder = page.frameLocator('iframe.our-page[data-page="downloads"]').getByRole('dialog', { name: 'contract.pdf' });
        }
        // Its Details (docs/daily-driver.md, "Details"): a row opens out at its Details
        // control to its whole address, with Copy link; a phone's sheet has Copy link.
        const from = 'https://contract.test/files/contract.pdf';
        if (holder === entry) {
          const more = entry.getByRole('button', { name: 'Details of contract.pdf' });
          rule(17, 'it has Details, closed', (await more.count()) === 1 && (await more.getAttribute('aria-expanded')) === 'false');
          if (await more.count()) {
            await more.click();
            const opened = entry.locator('dl');
            rule(17, 'which open out to say where it came from, its whole address', await until(async () => (await opened.count()) === 1 && (await opened.innerText()).includes(from)));
            await opened.getByRole('button', { name: 'Copy link' }).click();
            rule(17, 'with Copy link, which copies it', await until(async () => (await regions()).clipboard === from), (await regions()).clipboard);
          }
        } else {
          rule(17, 'its sheet has Copy link', await until(async () => (await holder.getByRole('button', { name: 'Copy link' }).count()) === 1));
        }
        rule(17, `finished, it has ${reveal}`, await until(async () => (await holder.getByRole('button', { name: reveal }).count()) === 1));
        await holder.getByRole('button', { name: reveal }).click();
        rule(17, `${reveal} makes Go show the file`, await until(async () => (await regions()).shown?.length > 0));
        // A failed one has Report, which opens the Report page with why it failed
        // (docs/crash-and-error-reports.md): in its Details, or on a phone in its ⋮.
        await fire('download', 'https://contract.test/files/broken.zip');
        await fire('downloadsStall');
        await fire('downloadsFail');
        const failedIn = (scope) => scope.getByRole('listitem', { name: 'broken.zip' });
        let failed = null;
        await until(async () => {
          failed = (await failedIn(ui).isVisible()) ? failedIn(ui) : (await failedIn(page.frameLocator('iframe.our-page[data-page="downloads"]')).isVisible()) ? failedIn(page.frameLocator('iframe.our-page[data-page="downloads"]')) : null;
          return failed !== null && (await failed.innerText()).includes('Failed');
        });
        let report = null;
        if (failed) {
          const failedActions = failed.getByRole('button', { name: 'Actions for broken.zip' });
          if (await failedActions.count()) {
            await failedActions.click();
            report = page.frameLocator('iframe.our-page[data-page="downloads"]').getByRole('dialog', { name: 'broken.zip' }).getByRole('button', { name: 'Report' });
          } else {
            await failed.getByRole('button', { name: 'Details of broken.zip' }).click();
            report = failed.locator('dl').getByRole('button', { name: 'Report' });
          }
        }
        rule(17, `a failed one has Report${shell.phone ? ' in its ⋮' : ' in its Details'}`, !!report && await until(async () => (await report.count()) === 1));
        if (report && await report.count()) {
          await report.click();
          rule(17, 'which opens the Report page', await until(async () => (await regions()).report > 0));
          if ((await regions()).report > 0) {
            await fetch(`${lib.base}/report/send?tab=${(await regions()).report}`, { method: 'POST', body: JSON.stringify({ t: 'close' }) });
            await until(async () => (await regions()).report === 0);
          }
        }
        // The page closes as any tab; the shell's list with Escape.
        const downloadsTab = (await regions()).tabs.find((t) => t.page === 'downloads');
        if (downloadsTab) {
          await lib.closeTab(downloadsTab.id);
          await until(async () => !(await regions()).tabs.some((t) => t.page === 'downloads'));
        } else {
          await page.keyboard.press('Escape');
        }
      } catch (e) {
        rule(17, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 20. Find in page. A phone has no find key, so its menu runs the action, and its back
    // key closes the bar rather than Escape.
    if (noFindYet[id]) {
      rule(20, `not checked yet: ${noFindYet[id]}`, true);
    } else {
      try {
        const field = ui.getByRole('textbox', { name: 'Find in page' });
        await fire('menu', 'find.open');
        rule(20, 'the find key opens a text box named Find in page, with the keyboard in it', await until(async () => (await field.isVisible()) && (await field.evaluate((el) => el === document.activeElement))));
        const shows = (s) => until(async () => (await ui.locator('body').innerText()).includes(s));
        const ended = await lib.halfTyped(w.page, field, 'mock');
        rule(20, 'it searches for a word the keyboard hasn\'t ended, as a phone\'s or Japanese\'s holds it', await shows('3'));
        await ended();
        await field.fill('');
        await field.pressSequentially('mock');
        rule(20, 'typing searches, and the count shows', await shows('3'));
        await field.press('Enter');
        rule(20, 'Enter shows the next match', await shows('2'));
        if (shell.phone) await fire('backKey');
        else await field.press('Escape');
        rule(20, `${shell.phone ? 'The back key' : 'Escape'} closes it, and Go ends the search`, await until(async () => (await field.count()) === 0 && (await regions()).findsStopped?.length > 0));
      } catch (e) {
        rule(20, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 34. The saved logins at a page's field. Every desktop shell draws the list: without
    // it a saved login never fills (docs/password-autofill.md). A phone's is its keyboard
    // bar, which password-fill-mobile.cjs checks.
    // The mock runs no page, so the check plays the form script of the page's frame.
    const tellForm = (frame, kind, payload) => lib.fire('form', JSON.stringify({ frame, kind, payload }));
    const formFields = { fields: [
      { ref: 'f1', form: 'F1', tag: 'input', type: 'email', name: 'email', guess: 'username', visible: true, focusable: true, empty: true },
      { ref: 'f2', form: 'F1', tag: 'input', type: 'password', name: 'password', guess: 'password', visible: true, focusable: true, empty: true },
    ] };
    const formsSent = async (kind) => ((await regions()).formsSent || []).filter((m) => m.kind === kind);
    if (shell.phone) {
      rule(34, 'a phone lists saved logins in its keyboard bar (password-fill-mobile.cjs)', true);
    } else {
      try {
        await lib.fire('logins', JSON.stringify([{ Origin: 'https://contract.test', Username: 'contract-user', Password: 'contract-secret' }]));
        const tab = (await regions()).active;
        await fire('navigate', 'https://contract.test/login', { tab });
        await until(async () => (await regions()).tabs.some((t) => t.id === tab && t.url === 'https://contract.test/login' && !t.loading));
        const frame = { frame: 'main', document: 'contract-doc-1', origin: 'https://contract.test', top: true, secure: true, x: 0, y: 0 };
        const box = { x: 40, y: 60, w: 280, h: 32 };
        const list = ui.getByRole('menu', { name: 'Saved passwords for contract.test' });
        const up = async () => {
          await tellForm(frame, 'pressed', { ref: 'f2', box });
          return until(() => list.isVisible());
        };
        await tellForm(frame, 'fields', formFields);
        rule(34, 'a press on a field with saved logins shows a menu named Saved passwords for the site', await up());
        const login = list.getByRole('menuitem').filter({ hasText: 'contract-user' });
        rule(34, 'with the login by its username, and no password in the shell', (await login.count()) === 1 && !(await ui.locator('body').innerHTML()).includes('contract-secret'));
        const v = (await regions()).visible[0].rect;
        const at = await list.boundingBox();
        const shellFrame = await page.locator('iframe.shell').boundingBox();
        const x = at.x - shellFrame.x;
        const y = at.y - shellFrame.y;
        rule(34, 'it lies under the field', y >= v.y + box.y + box.h - 1 && y <= v.y + box.y + box.h + 12 && Math.abs(x - (v.x + box.x)) <= 8, JSON.stringify({ x, y, v, box }));
        await settle(page);
        rule(34, 'and is the shell\'s own area over the page', await until(async () => (await regions({ x: x + 20, y: y + 12 })).hit === 'shell'), (await regions({ x: x + 20, y: y + 12 })).hit);
        const filled = (await formsSent('fill')).length;
        await list.getByRole('menuitem').first().focus();
        await page.keyboard.press('Escape');
        rule(34, 'Escape takes it away with nothing filled', await until(async () => (await list.count()) === 0) && (await formsSent('fill')).length === filled);
        // The early press is timed in the shell, from the list's own coming: a press from
        // here comes after round trips to the mock, which under load take longer than the
        // half second itself. A new press on the field is a new offer, with a new half
        // second; two frames after its first login shows, the press lands on it.
        const inShell = await (await page.locator('iframe.shell').elementHandle()).contentFrame();
        await inShell.evaluate(() => {
          window.__early = null;
          const find = () => [...document.querySelectorAll('[role=menu][aria-label="Saved passwords for contract.test"] [role=menuitem]')].find((e) => e.textContent.includes('contract-user'));
          const watch = new MutationObserver(() => {
            const item = find();
            if (!item) return;
            watch.disconnect();
            const shown = performance.now();
            requestAnimationFrame(() => requestAnimationFrame(() => {
              item.click();
              window.__early = Math.round(performance.now() - shown);
            }));
          });
          watch.observe(document.body, { childList: true, subtree: true });
        });
        await up();
        await until(async () => (await inShell.evaluate(() => window.__early)) !== null);
        const early = await inShell.evaluate(() => window.__early);
        rule(34, 'a press in its first half second fills nothing', early !== null && early < 400 && (await formsSent('fill')).length === filled && (await list.isVisible()), `pressed ${early} ms after the list showed`);
        await page.waitForTimeout(600);
        await login.click();
        rule(34, 'a press on the login after that fills it, and the menu goes', await until(async () => (await formsSent('fill')).length === filled + 1) && (await until(async () => (await list.count()) === 0)));
      } catch (e) {
        // Playwright's call log says why a press waited: covered, moving, or gone.
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/contract-34-failed-${id}.png`) }).catch(() => {});
        rule(34, 'its checks ran to their end', false, e.message.split('\n').filter((l) => l.trim()).slice(0, 1).concat(e.message.split('\n').filter((l) => l.trim()).slice(-6)).join(' | '));
      }
    }

    // 35. The offer to save a login. Every desktop shell draws it: without it no login is
    // ever saved to fill. A phone's is its own sheet, which password-save-mobile.cjs checks.
    if (shell.phone) {
      rule(35, 'a phone offers to save in its own sheet (password-save-mobile.cjs)', true);
    } else {
      try {
        const tab = (await regions()).active;
        const visit = async (url) => {
          await fire('navigate', url, { tab });
          await until(async () => (await regions()).tabs.some((t) => t.id === tab && t.url === url && !t.loading));
        };
        await visit('https://contract.test/signin');
        const frame = { frame: 'main', document: 'contract-doc-2', origin: 'https://contract.test', top: true, secure: true, x: 0, y: 0 };
        await tellForm(frame, 'fields', formFields);
        await tellForm(frame, 'submitted', { form: 'F1', values: { f1: 'new-person', f2: 'new-secret' } });
        await visit('https://contract.test/account');
        const save = ui.getByRole('dialog', { name: 'Save password?' });
        const key = ui.getByRole('button', { name: 'Save password', exact: true });
        rule(35, 'a sign-in that went through brings a control named Save password, with a dialog named Save password? open', await until(() => save.isVisible(), 8000) && (await key.count()) === 1);
        const name = save.getByRole('textbox', { name: 'Username' });
        rule(35, 'the username in a text box named Username, Save, Not now and Never for this site, and no password', (await name.inputValue()) === 'new-person' &&
          (await save.getByRole('button', { name: 'Save', exact: true }).count()) === 1 && (await save.getByRole('button', { name: 'Not now' }).count()) === 1 &&
          (await save.getByRole('button', { name: 'Never for this site' }).count()) === 1 && !(await ui.locator('body').innerHTML()).includes('new-secret'));
        await save.getByRole('button', { name: 'Save', exact: true }).click();
        rule(35, 'Save saves the login, and both go', await until(async () => (await save.count()) === 0 && (await key.count()) === 0));
        await visit('https://contract.test/login');
        const frame3 = { frame: 'main', document: 'contract-doc-3', origin: 'https://contract.test', top: true, secure: true, x: 0, y: 0 };
        await tellForm(frame3, 'fields', formFields);
        await tellForm(frame3, 'pressed', { ref: 'f2', box: { x: 40, y: 60, w: 280, h: 32 } });
        const list = ui.getByRole('menu', { name: 'Saved passwords for contract.test' });
        rule(35, 'and the saved login is offered at the field', await until(async () => (await list.getByRole('menuitem').filter({ hasText: 'new-person' }).count()) === 1));
        await list.getByRole('menuitem').first().focus();
        await page.keyboard.press('Escape');
        await until(async () => (await list.count()) === 0);
      } catch (e) {
        rule(35, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 36. A site's saved passwords at a key in the address area. Every desktop shell draws it:
    // without it a site's logins are only in Settings. A phone's is its site sheet's Passwords
    // row, which site-passwords-mobile.cjs checks.
    if (shell.phone) {
      rule(36, 'a phone lists the site\'s saved passwords in its site sheet (site-passwords-mobile.cjs)', true);
    } else {
      try {
        await lib.fire('logins', JSON.stringify([
          { Origin: 'https://count.test', Username: 'count-one', Password: 'count-secret-1' },
          { Origin: 'https://count.test', Username: 'count-two', Password: 'count-secret-2' },
        ]));
        const tab = (await regions()).active;
        await fire('navigate', 'https://count.test/', { tab });
        await until(async () => (await regions()).tabs.some((t) => t.id === tab && t.url === 'https://count.test/' && !t.loading));
        // At rest, as while the page is read: a count in the address field waits while the
        // address is being edited.
        await ui.locator('body').evaluate(() => document.activeElement?.blur());
        const key = ui.getByRole('button', { name: '2 saved passwords for this site', exact: true });
        rule(36, 'a site with saved logins shows a control named "2 saved passwords for this site"', await until(() => key.isVisible(), 8000));
        await key.click();
        const panel = ui.getByRole('dialog', { name: 'Passwords for count.test' });
        const rows = panel.locator('.ui-site-passwords-row');
        rule(36, 'a press opens a dialog named "Passwords for count.test", with a row per login', await until(async () => (await rows.count()) === 2));
        const html = await ui.locator('body').innerHTML();
        rule(36, 'with each username and no password', (await panel.innerText()).includes('count-one') && (await panel.innerText()).includes('count-two') && !html.includes('count-secret'));
        rule(36, 'and is the shell\'s own area over the page', await until(async () => {
          const at = await panel.boundingBox();
          const shellFrame = await page.locator('iframe.shell').boundingBox();
          return (await regions({ x: at.x - shellFrame.x + 20, y: at.y - shellFrame.y + 20 })).hit === 'shell';
        }));
        await panel.getByRole('button', { name: 'Manage passwords…' }).click();
        rule(36, 'Manage passwords… opens Settings, and the dialog goes', (await settingsShown()) && (await until(async () => (await panel.count()) === 0)));
        await closeSettings();
      } catch (e) {
        await page.screenshot({ path: path.join(__dirname, `../../build/e2e/contract-36-failed-${id}.png`) }).catch(() => {});
        rule(36, 'its checks ran to their end', false, e.message.split('\n').filter((l) => l.trim()).slice(0, 1).concat(e.message.split('\n').filter((l) => l.trim()).slice(-4)).join(' | '));
      }
    }

    // 21. A page in full screen. A phone ends it with its back key rather than Escape.
    if (noPageFullYet[id]) {
      rule(21, `not checked yet: ${noPageFullYet[id]}`, true);
    } else {
      try {
        const before = (await regions()).visible.map((v) => v.rect);
        const screen = page.viewportSize();
        await fire('pageFullscreen', '');
        rule(21, 'a page in full screen covers the whole window', await until(async () => {
          const r = await regions();
          return r.visible.length === 1 && r.visible[0].rect.x === 0 && r.visible[0].rect.y === 0 && Math.round(r.visible[0].rect.w) === screen.width && Math.round(r.visible[0].rect.h) === screen.height;
        }), JSON.stringify((await regions()).visible));
        const controls = await ui.locator(control).evaluateAll((els) => els.filter((el) => el.getClientRects().length > 0)
          .map((el) => el.getAttribute('aria-label') || el.title || el.textContent.trim().slice(0, 30) || el.tagName));
        rule(21, 'with nothing of the shell on it', controls.length === 0, `${controls.length} controls show: ${controls.join(' | ')}`);
        await fire(...(shell.phone ? ['backKey'] : ['key', 'escape']));
        rule(21, `${shell.phone ? 'The back key' : 'Escape'} ends it, and the window is as it was`, await until(async () => JSON.stringify((await regions()).visible.map((v) => v.rect)) === JSON.stringify(before)));
      } catch (e) {
        rule(21, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 37. More tabs than the list has room for, in a small window, with the tabs on the side
    // and on top: a shell with one layout is checked in it twice.
    if (ready && !shell.phone) {
      const say = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });
      const place = async (tab) => {
        await settle(page);
        return lib.tabPlace(w, tab);
      };
      const activate = async (tab) => {
        await say({ t: 'activateTab', id: tab });
        await until(async () => (await drawn()).find((t) => t.tab === tab)?.selected === 'true');
        return place(tab);
      };
      const before = (await regions()).tabs.map((t) => t.id);
      const many = 24;
      try {
        await page.setViewportSize({ width: 760, height: 420 });
        for (const [layout, action] of [['on the side', 'view.tabsSide'], ['on top', 'view.tabsTop']]) {
          const is = (name, ok, at) => rule(37, `tabs ${layout}: ${name}`, ok, JSON.stringify(at));
          await fire('menu', action);
          await until(up);
          while ((await regions()).tabs.length < many) {
            const n = (await regions()).tabs.length;
            await openTab();
            await tabCount(n + 1);
          }
          const ids = (await regions()).tabs.map((t) => t.id);
          const last = ids[many - 1];
          let at = await activate(last);
          is('the last of 24 tabs, made active, is whole in view, in a list that scrolls', at.whole && at.scroll > 0, at);
          at = await activate(ids[0]);
          is('and the first', at.whole && at.scroll !== null, at);
          at = await activate(ids[12]);
          is('one in the middle, by the least scroll: at an edge of the list, not its centre', at.whole && at.scroll > 0 && at.edge <= 2, at);
          await openTab();
          await tabCount(many + 1);
          const made = (await regions()).active;
          at = await place(made);
          is('a new tab', at.whole && at.scroll !== null, at);

          // Scrolled away from by hand, it stays away until another tab is active.
          await activate(last);
          await lib.scrollTabs(w, last);
          at = await place(last);
          is('scrolled to its start by hand, the list stays there', !at.whole && at.scroll === 0, at);
          await lib.closeTab(made);
          await tabCount(many);
          at = await place(last);
          is('a tab closed elsewhere doesn\'t scroll it', !at.whole && at.scroll === 0, at);
          await say({ t: 'moveTab', id: ids[2], index: 4 });
          await until(async () => (await regions()).tabs[2].id !== ids[2]);
          at = await place(last);
          is('nor does another tab moved', !at.whole && at.scroll === 0, at);
          await page.setViewportSize({ width: 720, height: 390 });
          at = await place(last);
          is('nor a resize, with the active tab out of view', !at.whole && at.scroll === 0, at);
          at = await activate(ids[1]);
          is('nor another tab made active that shows already', at.whole && at.scroll === 0, at);
          await page.setViewportSize({ width: 760, height: 420 });
          await activate(last);
          await page.setViewportSize({ width: 720, height: 390 });
          at = await place(last);
          is('a resize keeps the active tab in view when it was', at.whole && at.scroll > 0, at);
          await page.setViewportSize({ width: 760, height: 420 });

          await say({ t: 'moveTab', id: last, index: 0 });
          await until(async () => (await regions()).tabs[0].id === last);
          at = await place(last);
          is('moved to the start, the active tab is in view there', at.whole && at.scroll !== null, at);
          await say({ t: 'moveTab', id: last, index: many - 1 });
          await until(async () => (await regions()).tabs[many - 1].id === last);
          at = await place(last);
          is('and back at the end', at.whole && at.scroll > 0, at);
          await w.shell().evaluate(() => { window.beforeReload = true; location.reload(); });
          await until(async () => (await w.shell()?.evaluate(() => !window.beforeReload).catch(() => false)) && up(), 10000);
          at = await place(last);
          is('and as the list is first drawn', at.whole && at.scroll > 0, at);
        }
      } catch (e) {
        rule(37, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }

      // 38. In each layout, a tab in the middle active: where New Tab is drawn, by the tabs, says
      // where one goes, asked for by newTab.
      try {
        for (const [layout, action] of [['on the side', 'view.tabsSide'], ['on top', 'view.tabsTop']]) {
          await fire('menu', action);
          await until(up);
          await settle(page);
          const now = (await regions()).tabs.map((t) => t.id);
          await activate(now[0]);
          const over = await w.shell().evaluate((first) => {
            const seen = (el) => el.checkVisibility();
            const button = [...document.querySelectorAll('button')].find((el) => seen(el) && /^New Tab\b/.test(el.getAttribute('aria-label') || el.innerText.trim()));
            const row = [...document.querySelectorAll(`[role=tab][data-tab="${first}"]`)].find(seen);
            if (!button || !row) return null;
            const b = button.getBoundingClientRect();
            const t = row.getBoundingClientRect();
            return b.bottom <= t.top + 1 || (b.right <= t.left + 1 && b.top < t.bottom && t.top < b.bottom);
          }, now[0]);
          rule(38, `tabs ${layout}: New Tab is by the tabs`, over !== null);
          await activate(now[Math.floor(now.length / 2)]);
          await openTab();
          await tabCount(now.length + 1);
          let r = await regions();
          const shown = async () => (await drawn()).map((t) => t.tab);
          const end = (list) => (over ? list[0] : list.at(-1));
          rule(38, `tabs ${layout}: with New Tab ${over ? 'over' : 'after'} the tabs, a new one opens ${over ? 'first' : 'last'}, in Go's list and as drawn`,
            end(r.tabs.map((t) => t.id)) === r.active && end(await shown()) === r.active, JSON.stringify({ active: r.active, go: r.tabs.map((t) => t.id), drawn: await shown() }));
          await lib.closeTab(r.active);
          await tabCount(now.length);
        }
      } catch (e) {
        rule(38, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
      await fire('menu', 'view.tabsSide');
      for (const t of (await regions()).tabs) if (!before.includes(t.id)) await lib.closeTab(t.id);
      await page.setViewportSize({ width: 1100, height: 700 });
      await until(async () => (await regions()).window.W === 1100 && (await tabCount(before.length)) && (await up()));
    }

    // 39. A tab's sound: its mark mutes it, whichever tab is active (docs/popout-video.md).
    try {
      const tab = (await regions()).active;
      const goTab = async () => (await regions()).tabs.find((t) => t.id === tab) || {};
      const mark = (word) => ui.getByRole('button', { name: new RegExp(`^${word} `) });
      // Only what shows: looking behind each opener would press Hide sidebar too, and leave the
      // tabs, with their marks, under the page. The last check looks again where the mark was.
      rule(39, 'a silent tab has no sound mark', (await mark('Mute').filter({ visible: true }).count()) === 0);
      await fire('sound', 'on', { tab });
      await until(async () => (await goTab()).audible);
      const mute = await reach(mark('Mute'));
      if (rule(39, 'a playing tab has a control named Mute and its label', !!mute)) {
        await mute.click();
        rule(39, 'a press mutes the tab', await until(async () => (await goTab()).muted === true), JSON.stringify(await goTab()));
        rule(39, 'and leaves the active tab as it was', (await regions()).active === tab);
        await fire('sound', '', { tab });
        await until(async () => !(await goTab()).audible);
        const unmute = await reach(mark('Unmute'));
        if (rule(39, 'muted, it reads Unmute, the sound stopped too', !!unmute)) {
          await unmute.click();
          rule(39, 'a press unmutes it, and with no sound the mark goes', await until(async () => !(await goTab()).muted && (await mark('Unmute').or(mark('Mute')).filter({ visible: true }).count()) === 0));
        }
      }
      // A phone's switcher, where the mark is, closes as Escape closes it.
      await page.keyboard.press('Escape');
    } catch (e) {
      const over = e.message.split('\n').find((line) => line.includes('intercepts pointer events'));
      rule(39, 'its checks ran to their end', false, `${e.message.split('\n')[0]} ${over || ''}`);
    }

    // 40. The one question before pages with unsaved work close together, or the app ends
    // (docs/leave-site.md).
    try {
      const tell = (msg) => fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify(msg) });
      const home = (await regions()).active;
      const count = (await regions()).tabs.length;
      await openTab();
      await until(async () => (await regions()).active !== home);
      const other = (await regions()).active;
      await fire('unsaved', 'yes', { tab: other });
      const ask = ui.getByRole('alertdialog');
      const up = () => until(() => ask.isVisible());
      const gone = () => until(async () => (await ask.count()) === 0);
      const kept = async () => (await regions()).tabs.length === count + 1 && !(await regions()).closed;
      await tell({ t: 'window', text: 'close' });
      rule(40, 'closing the last window with a page that has unsaved work asks, in Go\'s words', await up() && /Quit Project B\?/.test(await ask.innerText()) && /Changes on this page may not be saved:/.test(await ask.innerText()), await ask.innerText().catch(() => 'no question'));
      const stay = ask.getByRole('button', { name: 'Stay', exact: true });
      rule(40, 'with Stay and Quit', (await stay.count()) === 1 && (await ask.getByRole('button', { name: 'Quit', exact: true }).count()) === 1);
      if (!registry.find((s) => s.id === id).phone) {
        rule(40, 'and Stay has the keyboard', await until(() => stay.evaluate((b) => b === b.ownerDocument.activeElement)));
        await page.keyboard.press('Tab');
        await page.keyboard.press('Tab');
        rule(40, 'which Tab brings back to it, round the two', await stay.evaluate((b) => b === b.ownerDocument.activeElement));
        await page.keyboard.press('Enter');
        rule(40, 'so Return stays', await gone() && await kept());
        await tell({ t: 'window', text: 'close' });
        await up();
      }
      await page.keyboard.press('Escape');
      rule(40, 'Escape stays', await gone() && await kept());
      // The page asks something of its own meanwhile, under the question.
      await tell({ t: 'window', text: 'close' });
      await up();
      await fire('confirm', 'Still there?', { tab: other });
      const both = await until(async () => (await ask.count()) === 2);
      await lib.settle(page);
      if (!shell.phone) rule(40, 'a dialog the page opens under it doesn\'t take the keyboard from Stay', both && await stay.evaluate((b) => b === b.ownerDocument.activeElement));
      await page.keyboard.press('Escape');
      const left = () => ask.allInnerTexts().then((all) => all.join(' | '));
      rule(40, 'Escape answers the question on top, and the page\'s waits', both && await until(async () => (await ask.count()) === 1) && /Still there\?/.test(await left()) && await kept(), await left());
      if (!shell.phone) rule(40, 'with the keyboard, now it is its turn', await until(() => ask.evaluate((d) => d.contains(d.ownerDocument.activeElement))));
      await page.keyboard.press('Escape');
      rule(40, 'and the next Escape answers that', await gone() && await kept());
      await tell({ t: 'window', text: 'close' });
      await up();
      const at = await ask.boundingBox();
      const beside = { x: at.x + at.width / 2, y: at.y + at.height + 24 };
      rule(40, 'a press beside the question is the shell\'s, not the page\'s under it', await until(async () => (await regions(beside)).hit === 'shell'));
      // The window follows its layout a moment after Go has it.
      await lib.settle(page);
      await page.mouse.click(beside.x, beside.y);
      rule(40, 'a press outside stays', await gone() && await kept());
      await tell({ t: 'closeTabs', ids: [other] });
      await up();
      await ask.getByRole('button', { name: 'Close tab', exact: true }).click();
      rule(40, 'the other answer does it', await gone() && await until(async () => (await regions()).tabs.length === count));
    } catch (e) {
      await page.screenshot({ path: path.join(__dirname, `../../build/e2e/contract-40-failed-${id}.png`) }).catch(() => {});
      rule(40, 'its checks ran to their end', false, e.message.split('\n')[0]);
    }

    // 19. One of our tabs: the settings tab, with its title where the address goes, no
    // field to type in, and a way to close it.
    if (noTitleYet[id]) {
      rule(19, `not checked yet: ${noTitleYet[id]}`, true);
    } else if (ready) {
      try {
        await fire('menu', 'app.settings');
        const shown = await until(async () => {
          const r = await regions();
          return r.settings !== 0 && r.active === r.settings && r.tabs.find((t) => t.id === r.settings).title !== '';
        });
        const r = await regions();
        const title = r.tabs.find((t) => t.id === r.settings)?.title;
        rule(19, 'the settings tab shows, with its title', shown, JSON.stringify(r.tabs));
        await settle(page);
        const field = ui.getByRole('textbox', { name: 'Address', exact: true }).or(ui.getByRole('combobox', { name: 'Address', exact: true }));
        rule(19, 'no field named Address shows for it', (await field.filter({ visible: true }).count()) === 0);
        // Waited for: the title outside the tabs draws a frame after the tab's own, later
        // than one settle on a loaded Mac (2026-11-24, at a load of 30). And the title asked
        // for is the tab's at each try: Settings names itself again as it opens its first
        // section ("Settings › Profile"), which can come after the title read above.
        let now = title;
        const titled = await until(async () => {
          const r = await regions();
          now = r.tabs.find((t) => t.id === r.settings)?.title || now;
          return (await ui.getByText(now, { exact: true }).filter({ visible: true })
            .evaluateAll((els) => els.filter((el) => !el.closest('[role=tab]')).length)) > 0;
        });
        const bar = titled ? '' : await w.shell().evaluate(() => [...document.querySelectorAll('[role=tab], [role=toolbar] *, header *')]
          .filter((el) => el.children.length === 0 && el.textContent.trim()).map((el) => el.textContent.trim().slice(0, 40)).join(' | '));
        rule(19, 'its title shows outside the tabs', titled, titled ? now : `the tab's title is ${now}; the shell shows: ${bar}`);
        const close = ui.getByRole('button', { name: /^Close Tab\b/ }).or(ui.getByRole('button', { name: `Close ${now}` })).filter({ visible: true });
        if (rule(19, 'a way to close it shows', (await close.count()) > 0)) {
          await close.first().click();
          rule(19, 'and closes it', await until(async () => (await regions()).settings === 0));
        }
      } catch (e) {
        rule(19, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 18. New Tab shows a new tab, which has nothing loaded: the shell draws its new tab
    // where the page goes, as its own. Then its tabs closed one at a time, as Close Tab
    // does: the last closes the window, so it runs last.
    if (!ready) {
      rule(18, 'not checked: the shell never came up', false);
    } else {
      try {
        // Where the page shows, which the shell draws itself on a new tab.
        const where = (await regions()).visible[0].rect;
        const middle = { x: where.x + where.w / 2, y: where.y + where.h / 2 };
        const newTab = await reach(byName('New Tab'));
        if (rule(18, 'New Tab: found by its role and name', !!newTab)) {
          await newTab.click();
          rule(18, 'New Tab shows a new tab, with nothing loaded, the active one', await until(async () => fresh(await regions())), JSON.stringify(await regions().then((r) => ({ tabs: r.tabs.map((t) => [t.id, t.url]), active: r.active }))));
          rule(18, 'the shell draws its new tab where the page goes: a press there reaches the shell', await until(async () => (await regions(middle)).hit === 'shell'), JSON.stringify({ where, hit: (await regions(middle)).hit }));
        }
        for (let n = (await regions()).tabs.length; n > 1; n--) {
          await fire('menu', 'tab.close');
          await tabCount(n - 1);
        }
        rule(18, 'closing tabs keeps the window while it has one', !(await regions()).closed);
        await fire('menu', 'tab.close');
        rule(18, 'closing the last tab closes the window', await until(async () => (await regions()).closed === true));
      } catch (e) {
        rule(18, 'its checks ran to their end', false, e.message.split('\n')[0]);
      }
    }

    // 13.
    rule(13, 'it logged no errors', w.errors.length === 0, w.errors.join(' | '));

    await w.page.close();
    await lib.stop();
    for (const [n, name] of Object.entries(rules)) summary.push(`${broken.has(+n) ? 'FAIL' : 'ok  '} ${id} ${n}. ${name}`);
  }
  await browser.close();
  console.log('\n' + summary.join('\n'));
  await lib.done();
})();
