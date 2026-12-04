// A profile of years on the mock engine: core/perf's Heavy (100,000 pages of history, 5,000
// bookmarks and passwords, 100 downloads, 500 sites with a setting, 200 tabs), or its Light
// to compare, seeded by core/perf/cmd/seed. Each section a person meets is timed as the window
// draws it: start-up, typing in the address field, the new tab page, the switcher, a star,
// and the History, Bookmarks, Downloads, Settings and Passwords pages; wall time and the
// renderer's main thread busy time (CDP's TaskDuration), for Standard on a desktop and for
// Mobile on a phone, whose CPU is slowed four times as a mid phone's is.
// With the heavy profile each section's busy time stays under a budget, 200 ms on a desktop
// and 400 ms on the slowed phone: twice what the slowest takes on a quiet Mac, where Settings'
// Passwords took 0.8 s and 2.9 s before its list was drawn as it is scrolled. And no single
// task (Chromium's long tasks, in the window and its frames) holds the main thread over
// 100 ms on a desktop or 150 ms on the phone, where Passwords held it 1.75 s at once.
// Run: node shell/e2e/big-profile.cjs [desktop|phone] [heavy|light]   (after `npm run build`);
// with none, both layouts with the heavy profile. It prints one line per section:
// "time <section> <wall ms> <busy ms>", and PB_PROFILE=<section> prints where that one went.

const { execFileSync, spawnSync } = require('child_process');
const { chromium } = require('playwright');

if (!process.argv[2]) {
  let code = 0;
  for (const l of ['desktop', 'phone']) {
    console.log(`=== ${l}`);
    code = code || spawnSync(process.execPath, [__filename, l, 'heavy'], { stdio: 'inherit' }).status;
  }
  process.exit(code);
}

const [layout, size = 'heavy'] = process.argv.slice(2);
const budget = layout === 'phone' ? 400 : 200;
// And no one task holds the main thread longer than this: a page stuck that long is felt.
const longestTask = layout === 'phone' ? 150 : 100;
const phone = layout === 'phone';
const lib = require('./lib.cjs');
const { regions, until, fire } = lib;

execFileSync('go', ['run', '-tags', 'sqlite_fts5', './perf/cmd/seed', `-dir=${lib.profile}`, ...(size === 'light' ? ['-light'] : [])], { cwd: `${lib.root}/core`, stdio: 'inherit' });

(async () => {
  const browser = await chromium.launch();
  await lib.start([`-use=${phone ? 'mwshell' : 'pbshell'}`], { keepTabs: true });
  const viewport = phone ? { width: 412, height: 860 } : { width: 1100, height: 700 };
  const page = await browser.newPage({ viewport, hasTouch: phone });
  const errors = [];
  lib.watch(page, errors);
  // Every task of 50 ms or more, in the window and each frame in it, kept in the window's
  // longTasks: a task that long holds the main thread, and the page feels stuck meanwhile.
  await page.addInitScript(() => {
    const into = () => {
      try {
        return (window.top.longTasks ||= []);
      } catch {
        return [];
      }
    };
    new PerformanceObserver((l) => into().push(...l.getEntries().map((e) => e.duration))).observe({ type: 'longtask' });
  });
  const longest = () => page.evaluate(() => {
    const all = window.longTasks || [];
    window.longTasks = [];
    return Math.round(Math.max(0, ...all));
  });
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Performance.enable');
  if (phone) await cdp.send('Emulation.setCPUThrottlingRate', { rate: 4 });
  const busy = async () => (await cdp.send('Performance.getMetrics')).metrics.find((m) => m.name === 'TaskDuration').value * 1000;
  const results = [];
  // time runs act, then waits for done, and keeps the wall time and the main thread's.
  const time = async (section, act, done, ms = 20000) => {
    await longest();
    const b0 = await busy();
    // PB_PROFILE=<section> prints where that section's main thread went, by function.
    const profiling = process.env.PB_PROFILE === section;
    if (profiling) {
      await cdp.send('Profiler.enable');
      await cdp.send('Profiler.setSamplingInterval', { interval: 100 });
      await cdp.send('Profiler.start');
    }
    const t0 = Date.now();
    await act();
    const ok = await until(done, ms);
    const wall = Date.now() - t0;
    // What the window does once it has it: drawing, and any work the answer started.
    await lib.settle(page);
    const b = (await busy()) - b0;
    const held = await longest();
    if (profiling) {
      const { profile } = await cdp.send('Profiler.stop');
      const self = new Map();
      const dt = (profile.endTime - profile.startTime) / profile.samples.length / 1000;
      const byId = new Map(profile.nodes.map((n) => [n.id, n]));
      for (const id of profile.samples) {
        const f = byId.get(id).callFrame;
        const k = `${f.functionName || '(anon)'} ${f.url.split('/').pop()}:${f.lineNumber}`;
        self.set(k, (self.get(k) || 0) + dt);
      }
      for (const [k, ms] of [...self].sort((a, b) => b[1] - a[1]).slice(0, 25)) console.log(`profile ${ms.toFixed(1).padStart(7)} ms  ${k}`);
      // Who called the native work, by the nearest script frame of ours above it.
      const parent = new Map();
      for (const n of profile.nodes) for (const c of n.children || []) parent.set(c, n.id);
      const callers = new Map();
      for (const id of profile.samples) {
        let n = byId.get(id);
        if (n.callFrame.url) continue;
        const name = n.callFrame.functionName;
        if (!name || name.startsWith('(')) continue;
        let at = parent.get(n.id);
        const chain = [];
        while (at && chain.length < 4) {
          const f = byId.get(at).callFrame;
          if (f.url) chain.push(`${f.functionName || '(anon)'}@${f.url.split('/').pop()}:${f.lineNumber}:${f.columnNumber}`);
          at = parent.get(at);
        }
        const k = `${name} <- ${chain.join(' <- ')}`;
        callers.set(k, (callers.get(k) || 0) + dt);
      }
      for (const [k, ms] of [...callers].sort((a, b) => b[1] - a[1]).slice(0, 8)) console.log(`caller ${ms.toFixed(1).padStart(7)} ms  ${k}`);
    }
    results.push([section, wall, Math.round(b), held]);
    console.log(`time ${section.padEnd(28)} ${String(wall).padStart(6)} ${String(Math.round(b)).padStart(6)} ${String(held).padStart(6)}${ok ? '' : '  (never came)'}`);
    lib.check(`${section} came`, ok);
    if (size === 'heavy') lib.check(`${section} keeps under ${budget} ms of the main thread with a profile of years`, b <= budget, `${Math.round(b)} ms`);
    if (size === 'heavy') lib.check(`${section} holds the main thread under ${longestTask} ms at a time with a profile of years`, held <= longestTask, `${held} ms`);
    if (!ok) console.log(errors.join('\n'));
    if (!ok) await page.screenshot({ path: `${lib.out}/big-profile-${layout}-${section.replace(/\W+/g, '-')}.png` });
  };
  const ui = page.frameLocator('iframe.shell');
  const ourPage = (name) => page.frameLocator(`iframe.our-page[data-page="${name}"]`);
  const active = async () => {
    const r = await regions();
    return r.tabs.find((t) => t.id === r.active) || {};
  };

  await time('start-up', () => page.goto(`${lib.base}/?window=1`), async () => (await page.locator('#window.pages-shown').count()) > 0);

  // Typing, a letter at a time, until the list shows the page asked for.
  const field = ui.locator(phone ? 'input[aria-label="Address"]' : '[role=combobox][aria-label="Address"]').first();
  // The tap that opens the field: on a phone with nothing typed it shows the bookmarks as a row
  // of tiles.
  await time('address field: open', () => (phone ? field.tap() : field.click()),
    async () => (phone ? (await ui.locator('.marks .tiles li').count()) > 0 : await field.evaluate((e) => e === e.ownerDocument.activeElement)));
  if (phone && size === 'heavy') {
    const tiles = ui.locator('.marks .tiles li:not(.more)');
    lib.check('the row of bookmarks draws 40 tiles at first', (await tiles.count()) === 40, String(await tiles.count()));
    await ui.locator('.marks .tiles').evaluate((e) => (e.scrollLeft = e.scrollWidth));
    lib.check('and more as it is scrolled sideways', await until(async () => (await tiles.count()) > 40), String(await tiles.count()));
  }
  await time('address field: site42', () => field.pressSequentially('site42', { delay: 0 }),
    async () => (await ui.locator(phone ? '.suggestions li' : '[role=option]', { hasText: 'site42' }).count()) > 0);
  await field.press('Escape');

  if (phone) {
    await time('new tab page', () => fire('menu', 'tab.new'), async () => (await ui.locator('[aria-label="New tab"] :is(a, button)').count()) > 2);
    await lib.closeTab((await regions()).active);
    await time('switcher', () => ui.getByRole('button', { name: 'Tabs', exact: true }).tap(), async () => (await ui.locator('.switcher:visible [role=tab]').count()) > 0);
    await page.keyboard.press('Escape');
    await lib.settle(page);
  }

  await time('star a page', () => fire('menu', 'bookmarks.toggle'), async () => lib.bookmarks().length > 0 && lib.bookmarks().some((b) => b.title !== '' && b.url.includes('site')));
  // A phone answers the star with its Bookmarked sheet, which lies over the lower two thirds of
  // the pages after it until it is put away: Settings' rows were pressed under it.
  if (phone) {
    await ui.getByRole('button', { name: 'Done', exact: true }).tap();
    await lib.settle(page);
  }

  await time('history page', () => fire('menu', 'history.show'), async () => (await ourPage('history').locator('[role=listitem]').count()) > 0);
  // Each page of ours holds a connection to the mock open, and a browser opens six to a host.
  const closePage = async () => lib.closeTab((await regions()).active);
  await closePage();
  await time('bookmarks page', () => fire('menu', 'bookmarks.show'), async () => (await ourPage('bookmarks').locator('.card [role=listitem]').count()) > 0);
  // Its search is Go's, a hundred at a time: every bookmark's title has "topic".
  const marks = ourPage('bookmarks').locator('.card [role=listitem]');
  const find = ourPage('bookmarks').locator('input[aria-label="Search bookmarks"]');
  await time('bookmarks page: search', () => find.fill('topic'), async () => (await marks.count()) === 100);
  if (size === 'heavy') {
    await marks.last().scrollIntoViewIfNeeded();
    lib.check('the Bookmarks page draws more found as it is scrolled', await until(async () => (await marks.count()) > 100), String(await marks.count()));
    // With a slip in each word, as every search field forgives (ui/filter.js).
    await find.fill('Bokmark 4999 abuot');
    lib.check('and finds a bookmark in a folder not shown, a slip in its words forgiven', await until(async () => (await marks.count()) === 1), String(await marks.count()));
  }
  await closePage();
  await time('downloads page', () => fire('menu', 'downloads.show'), async () => (await ourPage('downloads').locator('[role=listitem]').count()) > 0);
  await closePage();
  await time('settings page', () => fire('menu', 'app.settings'), async () => (await active()).page === 'settings' && (await ourPage('settings').locator('h1:visible', { hasText: 'Settings' }).count()) > 0);
  const settings = ourPage('settings');
  // The section's row: a press as the page is still coming can be lost, so pressed until it opens.
  const section = phone ? settings.locator('.section-row[data-parts~="passwords"]') : settings.locator('.nav [data-parts~="passwords"]');
  const row = settings.locator('button.open[aria-label="Passwords"]:visible').first();
  const opened = await until(async () => {
    if (await row.count()) return true;
    await section.click();
    await lib.settle(page);
    return (await row.count()) > 0;
  }, 10000);
  lib.check('the Passwords section opens', opened);
  await time('passwords page', () => row.click(), async () => (await settings.locator('section.passwords .row.login').count()) > 0);

  lib.check('no errors in the window', errors.length === 0, errors.join(' | '));
  if (size === 'heavy') {
    const logins = settings.locator('section.passwords .row.login');
    lib.check('Passwords draws 100 rows at first', (await logins.count()) === 100, String(await logins.count()));
    await logins.last().scrollIntoViewIfNeeded();
    lib.check('and more as the list is scrolled', await until(async () => (await logins.count()) > 100), String(await logins.count()));
    await settings.locator('input[aria-label="Search passwords"]').fill('person4999@');
    lib.check('a search finds a login not drawn yet', await until(async () => (await logins.count()) === 1), String(await logins.count()));
  }
  console.log(`json ${JSON.stringify({ layout, size, results })}`);
  await browser.close();
  await lib.done();
})();
