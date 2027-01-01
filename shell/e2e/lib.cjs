// What a test of a shell on the mock engine needs: the mock engine itself, on a free port
// and a profile of its own, so tests run side by side; a window in a real browser; and the
// checks. Every test prints ok or FAIL per check and ends with done().
//
//   const lib = require('./lib.cjs');
//   await lib.start(['-use=mnshell']);          // core/cmd/dev, on the built shell/dist
//   const w = await lib.openWindow(browser);    // the OS window, with the shell in it
//   lib.check('a tab shows', (await lib.regions()).visible.length === 1);
//   lib.done();                                 // stops the server, exits 1 if any failed

const { spawn, execFileSync } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');

const root = path.resolve(__dirname, '../..');
// Where tests leave their screenshots.
const out = path.join(root, 'build/e2e');
fs.mkdirSync(out, { recursive: true });
// This run's own folder: the server binary, and the profile, which outlives a restart so a
// test can see what a profile keeps. The server is built with extensions, which run
// unless the profile's flags.json has turned their flag off, or it runs as Android.
const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'project-b-e2e-'));
const profile = path.join(temp, 'profile');
fs.mkdirSync(profile);
const bin = path.join(temp, 'dev');
execFileSync('go', ['build', '-tags', 'sqlite_fts5,extensions', '-o', bin, './cmd/dev'], { cwd: path.join(root, 'core'), stdio: 'inherit' });

// A home folder with no browsers in it, which Import looks in unless a test names its own,
// such as lib.browsers, browserdata's: a Chrome of two profiles and a Firefox of one.
const noBrowsers = path.join(temp, 'no-browsers');
fs.mkdirSync(noBrowsers);

let server = null;
// The running server's address, such as http://127.0.0.1:53124, and what it has printed:
// the timeline, line by line.
const lib = { root, out, profile, base: '', log: '', browsers: path.join(root, 'browserdata/testdata/home') };

// start runs the mock engine with the built pages and the profile, and args, on a port
// the system gives it, and returns once it answers. The profile keeps what it keeps, but
// its windows and tabs start afresh, as the app would otherwise bring back the last run's:
// with keepTabs, they come back as the app brings them back.
lib.start = async (args = [], { keepTabs = false } = {}) => {
  if (!keepTabs) {
    fs.rmSync(path.join(profile, 'session.json'), { force: true });
  }
  server = spawn(bin, ['-addr=127.0.0.1:0', `-shell=${path.join(root, 'shell/dist')}`, `-profile=${profile}`, `-browsers=${noBrowsers}`, ...args], { stdio: ['ignore', 'ignore', 'pipe'] });
  lib.log = '';
  lib.base = await new Promise((resolve, reject) => {
    server.stderr.setEncoding('utf8');
    server.stderr.on('data', (text) => {
      lib.log += text;
      const m = /mock engine on (http:\/\/\S+)/.exec(lib.log);
      if (m) resolve(m[1]);
    });
    server.once('exit', (code) => reject(new Error(`the mock engine ended, ${code}:\n${lib.log}`)));
  });
};

// stop ends the server and returns once it has gone.
lib.stop = async () => {
  const gone = new Promise((r) => server.once('exit', r));
  server.kill('SIGTERM');
  await gone;
  server = null;
};

let failed = 0;
// check prints one check's result, and what went wrong when it did.
// The profile's bookmarks as Go keeps them, in its store.db (docs/store.md), each with the
// fields of a bookmarks entry; none before there is a store.
lib.bookmarks = () => {
  const { DatabaseSync } = require('node:sqlite');
  let db;
  try {
    db = new DatabaseSync(path.join(profile, 'store.db'), { readOnly: true });
    return db.prepare('SELECT id, parent, kind, title, url, added, edited AS modified, place FROM bookmarks ORDER BY place, id').all();
  } catch {
    return [];
  } finally {
    db?.close();
  }
};

lib.check = (name, ok, detail = '') => {
  console.log(`${ok ? 'ok  ' : 'FAIL'} ${name}${ok || !detail ? '' : ' -> ' + detail}`);
  if (!ok) failed++;
  return ok;
};
lib.failed = () => failed;

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
// until is whether test came true within ms.
lib.until = async (test, ms = 5000) => {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    if (await test()) return true;
    await sleep(50);
  }
  return false;
};

// settle returns once page has drawn what it holds now.
lib.settle = (page) => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => setTimeout(r, 60)))));

// regions is what the mock says of a window (core/cmd/dev, /mock/regions): its last layout,
// Go's tabs and active tab, the shell it loads, the tab last given the keyboard, and, with
// x and y, what a press there does.
lib.regions = async ({ window = 1, x, y } = {}) => {
  const q = new URLSearchParams({ window });
  if (x !== undefined) q.set('x', x), q.set('y', y);
  return (await fetch(`${lib.base}/mock/regions?${q}`)).json();
};

// tabPlace is where the shell of window w draws tab id in its list: whether the row is whole
// in view, inside the list that scrolls it and the window; how far the list is scrolled,
// null when none scrolls; and how far the row is from the list's nearer edge, as the least
// scroll leaves it at one. The row is what the list holds, which may draw several tabs in
// one, as Terminal's chips do.
lib.tabPlace = (w, id) => w.shell().evaluate((id) => {
  const tab = [...document.querySelectorAll(`[role=tab][data-tab="${id}"]`)].find((el) => el.checkVisibility());
  if (!tab) return { whole: false, why: 'not drawn' };
  const scrolls = (el) => {
    const s = getComputedStyle(el);
    return (/auto|scroll/.test(s.overflowX) && el.scrollWidth > el.clientWidth) || (/auto|scroll/.test(s.overflowY) && el.scrollHeight > el.clientHeight);
  };
  let row = tab;
  while (row.parentElement && !scrolls(row.parentElement)) row = row.parentElement;
  const list = row.parentElement;
  if (!list) row = tab;
  const r = row.getBoundingClientRect();
  const l = list ? list.getBoundingClientRect() : { left: 0, top: 0, right: innerWidth, bottom: innerHeight };
  const inside = (b) => r.left > b.left - 1 && r.top > b.top - 1 && r.right < b.right + 1 && r.bottom < b.bottom + 1;
  const down = list && list.scrollHeight > list.clientHeight;
  return {
    whole: inside(l) && inside({ left: 0, top: 0, right: innerWidth, bottom: innerHeight }),
    scroll: list && Math.round(down ? list.scrollTop : list.scrollLeft),
    edge: Math.round(down ? Math.min(r.top - l.top, l.bottom - r.bottom) : Math.min(r.left - l.left, l.right - r.right)),
    row: [r.left, r.top, r.right, r.bottom].map(Math.round),
    list: [l.left, l.top, l.right, l.bottom].map(Math.round),
  };
}, id);

// scrollTabs scrolls the list tab id is in to its start, or its end, as a person does.
lib.scrollTabs = (w, id, end = false) => w.shell().evaluate(([id, end]) => {
  for (let el = document.querySelector(`[role=tab][data-tab="${id}"]`); el; el = el.parentElement) {
    if (!/auto|scroll/.test(getComputedStyle(el).overflow)) continue;
    el.scrollTo(end ? el.scrollWidth : 0, end ? el.scrollHeight : 0);
  }
}, [id, end]);

// toEnd moves the active tab, one just opened first in a side list, after the rest, for a test
// that wants its tabs in the order it opens them. Where a new tab goes is rule 38's.
lib.toEnd = async () => {
  const { tabs, active } = await lib.regions();
  if (tabs.at(-1).id === active) return;
  await fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify({ t: 'moveTab', id: active, index: tabs.length - 1 }) });
  await lib.until(async () => (await lib.regions()).tabs.at(-1).id === active);
};

// closeTab closes a tab as a shell asks for it.
lib.closeTab = (id, { window = 1 } = {}) =>
  fetch(`${lib.base}/shell/send?window=${window}`, { method: 'POST', body: JSON.stringify({ t: 'closeTab', id }) });

// fire does what a page or the user can (/mock/fire): kind 'menu' with an action's id runs
// it, 'focusTab' is a press in a tab's page, and every button of the mock page is a kind.
lib.fire = (kind, value = '', { window = 1, tab = 0 } = {}) =>
  fetch(`${lib.base}/mock/fire?window=${window}`, { method: 'POST', body: new URLSearchParams({ kind, value, tab }) });

// loadExtension installs the test extension from its folder, as Load unpacked does. The mock
// engine forgets what is installed when it stops.
lib.loadExtension = () =>
  fetch(`${lib.base}/mock/extensions/fire`, { method: 'POST', body: new URLSearchParams({ kind: 'load', extension: '', value: path.join(root, 'tools/test-extension') }) });

// watch collects a page's errors, its frames' too, into errors.
lib.watch = (page, errors) => {
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()));
};

// openWindow opens one of Go's windows in a page of browser, the OS window: the shell in a
// frame, and a mock page for each tab the layout shows (core/cmd/dev/window.html); with
// hasTouch, a touch screen's, as a phone's is. With held, the shell's first ready waits
// until release(): Go answers ready with the snapshot and sends a shell nothing before it
// (docs/shells.md, The messages), so until then the shell has none of Go's data. It has
//
//   page          the window, whose mouse, keyboard and screenshots are the window's
//   ui            a locator into the shell's frame, which survives it loading again
//   shell()       the shell's frame itself, to evaluate in
//   mockPage(t)   a locator into the mock page of tab t
//   settings      a locator into the settings page, which the window's settings tab shows
//   errors        every error the window and its frames logged
//   waiting()     with held, whether the shell has said ready and waits for the snapshot
//   release()     with held, lets its ready through, and the snapshot comes
lib.openWindow = async (browser, { window = 1, viewport = { width: 1100, height: 700 }, hasTouch = false, held = false, scale = 1 } = {}) => {
  const page = await browser.newPage({ viewport, hasTouch, deviceScaleFactor: scale });
  const errors = [];
  lib.watch(page, errors);
  const sends = (url) => url.pathname === '/shell/send';
  let ready = null;
  const hold = (route) => (JSON.parse(route.request().postData()).t === 'ready' ? (ready = route) : route.continue());
  if (held) await page.route(sends, hold);
  // A touch screen in every frame from its first script: our pages read navigator.maxTouchPoints
  // once as they load (src/phone.js), and under a full run's load a page in an iframe now and
  // then loaded before hasTouch's emulation reached it, and drew itself as a desktop's.
  if (hasTouch) await page.addInitScript(() => Object.defineProperty(Navigator.prototype, 'maxTouchPoints', { get: () => 5, configurable: true }));
  // What the shell had drawn when the window first showed its pages: the tabs, for the
  // check that the pages wait for the layout's frame.
  await page.addInitScript(() => {
    if (window !== window.top) return;
    new MutationObserver((records, observer) => {
      if (!document.querySelector('#window.pages-shown')) return;
      observer.disconnect();
      window.pagesShownWith = document.querySelector('iframe.shell').contentDocument.querySelectorAll('[role=tab]').length;
    }).observe(document, { subtree: true, attributes: true, attributeFilter: ['class'] });
  });
  await page.goto(`${lib.base}/?window=${window}`);
  const shellURL = new RegExp(`/shell/[a-z0-9-]+/\\?window=${window}$`);
  return {
    page,
    errors,
    ui: page.frameLocator('iframe.shell'),
    shell: () => page.frame({ url: shellURL }),
    mockPage: (tab) => page.frameLocator(`iframe.mock-page[data-tab="${tab}"]`),
    waiting: () => ready !== null,
    release: async () => {
      await ready.continue();
      await page.unroute(sends, hold);
    },
    settings: page.frameLocator('iframe.our-page[data-page="settings"]'),
  };
};

// tabRound presses Tab all the way round the shell of window w, from where the keyboard is, and
// returns what took it there: each control's name, and whether any of it shows, inside whatever
// clips it. It ends when the first comes again, or after most presses.
lib.tabRound = async (w, most = 150) => {
  const seen = [];
  await w.shell().evaluate(() => { window.pbRound = new Map(); });
  for (let i = 0; i < most; i++) {
    await w.page.keyboard.press('Tab');
    const at = await w.shell().evaluate(() => {
      const el = document.activeElement;
      if (!el || el === document.body || el.tagName === 'IFRAME' || !document.hasFocus()) return null;
      if (window.pbRound.has(el)) return { again: window.pbRound.get(el) };
      window.pbRound.set(el, window.pbRound.size);
      let { left, top, right, bottom } = el.getBoundingClientRect();
      for (let p = el.parentElement; p; p = p.parentElement) {
        if (getComputedStyle(p).overflow === 'visible') continue;
        const box = p.getBoundingClientRect();
        [left, top, right, bottom] = [Math.max(left, box.left), Math.max(top, box.top), Math.min(right, box.right), Math.min(bottom, box.bottom)];
      }
      return { name: el.getAttribute('aria-label') || el.innerText.trim().split('\n')[0] || el.tagName, shows: right > left && bottom > top };
    });
    if (!at) continue;
    if (at.again === 0) break;
    if (at.name !== undefined) seen.push(at);
  }
  return seen;
};

// done stops the server, says how it went, and ends the test.
lib.done = async () => {
  if (server) await lib.stop();
  fs.rmSync(temp, { recursive: true, force: true });
  console.log(failed ? `\n${failed} FAILED` : '\nall passed');
  process.exit(failed ? 1 : 0);
};

// A test that throws ends here, with its server.
process.on('unhandledRejection', (e) => {
  console.error(e);
  server?.kill('SIGKILL');
  process.exit(1);
});

// unheard lists the controls a person sees on top but a screen reader is not shown: those that
// are inert, or outside the modal element that has the keyboard, as Chromium leaves out all
// that is (docs/fragility.md, "A sheet's own menu hidden from TalkBack"). What a sheet covers is
// not on top. Inert is taken off for the look alone, as an inert control is never at a point.
lib.unheard = (frame, controls) => frame.evaluate((sel) => {
  const inert = [...document.querySelectorAll('[inert]')];
  const modal = document.activeElement?.closest('[aria-modal="true"]');
  for (const el of inert) el.inert = false;
  const out = [...document.querySelectorAll(sel)].filter((el) => {
    const r = el.getBoundingClientRect();
    const top = r.width > 0 && document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
    if (!top || !el.contains(top)) return false;
    return inert.some((i) => i.contains(el)) || (modal && !modal.contains(el));
  }).map((el) => el.getAttribute('aria-label') || el.textContent.trim().slice(0, 20) || el.tagName);
  for (const el of inert) el.inert = true;
  return out;
}, controls);

lib.halfTyped = require('./halfTyped.cjs');

module.exports = lib;
