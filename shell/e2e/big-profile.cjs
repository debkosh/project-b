// A profile of years on the mock engine: core/perf's Heavy (100,000 pages of history, 5,000
// bookmarks and passwords, 100 downloads, 500 sites with a setting, 200 tabs), or its Light
// to compare, seeded by core/perf/cmd/seed. Each section a person meets is timed as the window
// draws it: start-up, typing in the address field, the new tab page, the switcher, a star,
// and the History, Bookmarks, Downloads, Settings and Passwords pages; wall time and the
// renderer's main thread busy time (CDP's TaskDuration), for Standard on a desktop and for
// Mobile on a phone, whose CPU is slowed four times as a mid phone's is.
// Run: node shell/e2e/big-profile.cjs <desktop|phone> <heavy|light>   (after `npm run build`)
// It prints one line per section: "time <section> <wall ms> <busy ms>".

const { execFileSync } = require('child_process');
const { chromium } = require('playwright');

const [layout = 'desktop', size = 'heavy'] = process.argv.slice(2);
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
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Performance.enable');
  if (phone) await cdp.send('Emulation.setCPUThrottlingRate', { rate: 4 });
  const busy = async () => (await cdp.send('Performance.getMetrics')).metrics.find((m) => m.name === 'TaskDuration').value * 1000;
  const results = [];
  // time runs act, then waits for done, and keeps the wall time and the main thread's.
  const time = async (section, act, done, ms = 20000) => {
    const b0 = await busy();
    const t0 = Date.now();
    await act();
    const ok = await until(done, ms);
    const wall = Date.now() - t0;
    // What the window does once it has it: drawing, and any work the answer started.
    await lib.settle(page);
    const b = (await busy()) - b0;
    results.push([section, wall, Math.round(b)]);
    console.log(`time ${section.padEnd(28)} ${String(wall).padStart(6)} ${String(Math.round(b)).padStart(6)}${ok ? '' : '  (never came)'}`);
    lib.check(`${section} came`, ok);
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
  const field = phone ? ui.getByRole('textbox', { name: 'Address' }) : ui.getByRole('combobox', { name: 'Address' });
  if (phone) await field.tap();
  else await field.click();
  await time('address field: site42', () => field.pressSequentially('site42', { delay: 0 }),
    async () => (await (phone ? ui.getByRole('list', { name: 'Suggestions' }).getByRole('listitem') : ui.getByRole('option')).allInnerTexts()).some((t) => t.includes('site42')));
  await field.press('Escape');

  if (phone) {
    await time('new tab page', () => fire('menu', 'tab.new'), async () => (await ui.getByRole('region', { name: 'New tab' }).getByRole('link').count()) > 0
      || (await ui.getByRole('region', { name: 'New tab' }).getByRole('button').count()) > 2);
    await lib.closeTab((await regions()).active);
    const switcher = ui.getByRole('dialog', { name: 'Tabs' });
    await time('switcher', () => ui.getByRole('button', { name: 'Tabs', exact: true }).tap(), async () => (await switcher.isVisible()) && (await switcher.getByRole('tab').count()) > 0);
    await page.keyboard.press('Escape');
    await lib.settle(page);
  }

  await time('star a page', () => fire('menu', 'bookmarks.toggle'), async () => lib.bookmarks().length > 0 && lib.bookmarks().some((b) => b.title !== '' && b.url.includes('site')));

  await time('history page', () => fire('menu', 'history.show'), async () => (await ourPage('history').getByRole('listitem').count()) > 0);
  // Each page of ours holds a connection to the mock open, and a browser opens six to a host.
  const closePage = async () => lib.closeTab((await regions()).active);
  await closePage();
  await time('bookmarks page', () => fire('menu', 'bookmarks.show'), async () => (await ourPage('bookmarks').locator('.card').getByRole('listitem').count()) > 0);
  await closePage();
  await time('downloads page', () => fire('menu', 'downloads.show'), async () => (await ourPage('downloads').getByRole('listitem').count()) > 0
    || (await ourPage('downloads').locator('.row, li').count()) > 0);
  await closePage();
  await time('settings page', () => fire('menu', 'app.settings'), async () => (await active()).page === 'settings' && await ourPage('settings').getByRole('heading', { name: 'Settings' }).isVisible().catch(() => false));
  const settings = ourPage('settings');
  if (phone) await settings.locator('.section-row[data-parts~="passwords"]').click();
  else await settings.locator('.nav [data-parts~="passwords"]').click();
  const row = settings.locator('.row', { hasText: 'Passwords' }).first();
  await row.waitFor();
  await time('passwords page', () => row.getByRole('button').first().click(), async () => (await settings.getByRole('region', { name: 'Passwords', exact: true }).locator('.row.login').count()) > 0);

  lib.check('no errors in the window', errors.length === 0, errors.join(' | '));
  console.log(`json ${JSON.stringify({ layout, size, results })}`);
  await browser.close();
  await lib.done();
})();
