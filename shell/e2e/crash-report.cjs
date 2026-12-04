// The crash report on the desktop's shell, Standard (docs/crash-and-error-reports.md): the
// last run's crash notice offers Details, which opens the Report tab beside the page: the
// whole report, the last run's crash log in it, to read before choosing what to do with it.
// Copy puts it on the clipboard, Share hands it to the system's share sheet (on the mock,
// it says what it was given), and Save report keeps it as a finished download, in
// Downloads and the Downloads list, whose panel opens by itself to show it.
// In every shell, the notice is a strip of its own and covers nothing of the page.
// Run: node shell/e2e/crash-report.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, regions, settle, until } = lib;

(async () => {
  fs.writeFileSync(path.join(lib.profile, 'crash.log'), 'pid 1, started 2026-11-14 09:00:00\npanic: the last run\n');
  await lib.start(['-use=pbshell']);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser);
  const details = w.ui.getByRole('button', { name: 'Details' });
  check('the last run\'s crash notice offers Details', await until(() => details.isVisible(), 10000));
  check('and no longer Share report or Save report, which are on the Report page', (await w.ui.getByRole('button', { name: /^(Share|Save) report$/ }).count()) === 0);
  const said = () => w.ui.getByRole('status').filter({ hasText: 'crashed last time' }).textContent();
  check('its sentence fits its line: it says the app crashed last time, with Details and Dismiss, and no path', /^\s*Project B crashed last time\s*Details\s*Dismiss\s*$/.test(await said()), await said());
  const line = await w.ui.getByRole('status').filter({ hasText: 'crashed last time' }).locator('span').first().evaluate((e) => ({ fits: e.scrollWidth <= e.clientWidth, lines: Math.round(e.getBoundingClientRect().height / parseFloat(getComputedStyle(e).lineHeight)) }));
  check('and it is one line, none of it cut', line.fits && line.lines === 1, JSON.stringify(line));
  const paths = await w.ui.getByRole('status').filter({ hasText: 'crashed last time' }).locator('[title]').first().getAttribute('title').catch(() => '');
  check('with the whole paths in its tooltip, the log\'s and macOS\'s report\'s', paths.includes(lib.profile) && paths.includes('/crash-') && paths.split('\n').length === 2, paths);
  await details.click(); // does: crashDetails
  check('Details opens the Report tab, and it is the active one', await until(async () => {
    const r = await regions();
    return r.report > 0 && r.active === r.report;
  }), JSON.stringify((await regions()).report));
  const report = await browser.newPage();
  await report.goto(`${lib.base}/report/?tab=${(await regions()).report}`);
  const text = report.locator('pre');
  check('the Report page shows the whole crash report, the last run\'s crash log in it',
    await until(async () => (await text.textContent().catch(() => '')).includes('panic: the last run')), await text.textContent().catch(() => ''));
  check('it says nothing has been sent', (await report.getByText('Nothing has been sent').count()) === 1);
  check('the tab is titled by what it is about', (await report.title()) === 'Crash report', await report.title());
  const heading = await report.getByRole('heading', { name: 'Crash report' }).boundingBox();
  check('and on the desktop the page repeats it only to screen readers, its heading drawn nowhere', !!heading && heading.width <= 1 && heading.height <= 1, JSON.stringify(heading));
  await report.getByRole('button', { name: 'Copy' }).click(); // does: copy
  check('Copy puts the report on the clipboard', await until(async () => ((await regions()).clipboard || '').includes('panic: the last run')));
  await report.getByRole('button', { name: 'Share' }).click(); // does: share
  check('Share hands the system the report as text', await until(async () => ((await regions()).sharedText || '').includes('panic: the last run')));
  await report.getByRole('button', { name: 'Save report' }).click(); // does: save
  await until(async () => (await regions()).published);
  const saved = (await regions()).published;
  check('Save report keeps a report in Downloads as a finished download, with the crash log in it',
    /Downloads\/project-b-report-.*Z\.txt$/.test(saved || '') && fs.readFileSync(saved, 'utf8').includes('panic: the last run'), saved);
  const panel = w.ui.getByRole('dialog', { name: 'Downloads' });
  check('the Downloads panel opens by itself with the report in it, as the app\'s own',
    await until(async () => (await panel.getByRole('listitem').first().textContent().catch(() => '')).includes(path.basename(saved))),
    await panel.textContent().catch(() => ''));
  // A long name is cut in the middle: its end, the last 12 characters with the extension,
  // shows whole, and the name still reads whole. The cut is measured as the row is laid out,
  // a frame after its name is in the page, so wait for it before reading the row.
  await until(async () => (await panel.getByRole('listitem').first().locator('.name.cut').count()) === 1);
  const cut = await panel.getByRole('listitem').first().locator('.name').evaluate((e) => {
    const [head, tail] = e.children;
    const box = e.getBoundingClientRect();
    const end = tail.getBoundingClientRect();
    return { whole: e.textContent, tail: tail.textContent, cut: head.scrollWidth > head.clientWidth, shown: end.right <= box.right + 0.5 && end.width > 0, join: getComputedStyle(tail, '::before').content, gap: head.clientWidth - Number.parseFloat(head.style.width) };
  });
  check('a long name is cut in the middle, its last 12 characters and extension whole', cut.whole === path.basename(saved) && cut.tail === path.basename(saved).slice(-12) && cut.cut && cut.shown, JSON.stringify(cut));
  check('joined by an ellipsis with no gap: the start is as wide as its letters that fit', cut.join === '"…"' && Math.abs(cut.gap) < 1, JSON.stringify(cut));
  await report.close();
  // Its Close takes the notice away, and Go forgets the crash: a reload of the shell brings no notice.
  await w.page.keyboard.press('Escape');
  const notice = w.ui.getByRole('status').filter({ hasText: 'crashed last time' });
  await notice.getByRole('button', { name: 'Dismiss' }).click(); // does: dismissCrash
  check('its Dismiss takes the crash notice away', await until(async () => !(await details.isVisible())));
  await w.page.reload();
  await settle(w.page);
  check('and it stays away when the shell loads again, as Go has forgotten the crash',
    await until(async () => (await notice.count()) === 0) && !(await details.isVisible()));
  check('no errors in the page', w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await lib.stop();

  // Linux keeps no crash reports of its own: the notice names the log alone.
  fs.writeFileSync(path.join(lib.profile, 'crash.log'), 'pid 1, started 2026-11-14 09:00:00\npanic: the last run\n');
  await lib.start(['-use=pbshell', '-platform=linux']);
  const lw = await lib.openWindow(browser);
  const linuxNotice = lw.ui.getByRole('status').filter({ hasText: 'crashed last time' });
  const linuxPaths = () => linuxNotice.locator('[title]').first().getAttribute('title').catch(() => '');
  check('on Linux the notice\'s tooltip names the log alone, no macOS report', await until(async () => /\/crash-[^/]*\.log$/.test((await linuxPaths()) || ''), 10000), await linuxPaths());
  await lw.page.close();
  await lib.stop();

  // In every shell that has it, the notice is a strip of its own, which the page lies beside:
  // it covers nothing of the page, as a page's own search box at its top-left.
  for (const [id, viewport, hasTouch] of [['pbshell'], ['fxshell'], ['mnshell'], ['mwshell', { width: 412, height: 915 }, true]]) {
    fs.writeFileSync(path.join(lib.profile, 'crash.log'), 'pid 1, started 2026-11-14 09:00:00\npanic: the last run\n');
    await lib.start([`-use=${id}`]);
    const sw = await lib.openWindow(browser, { ...(viewport ? { viewport } : {}), hasTouch: !!hasTouch });
    await until(async () => (await regions()).shell === id);
    await fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify({ t: 'newTab', text: 'https://example.com/' }) });
    const bar = sw.ui.getByRole('status').filter({ hasText: 'crashed last time' });
    let page = null;
    let box = null;
    const apart = async () => {
      const r = await regions();
      page = r.visible.length === 1 ? r.visible[0].rect : null;
      box = await bar.boundingBox().catch(() => null);
      return !!page && !!box && (box.y + box.height <= page.y + 0.5 || page.y + page.h <= box.y + 0.5);
    };
    check(`${id}: the crash notice and the page don't overlap`, await until(apart, 10000), JSON.stringify({ page, box }));
    await sw.page.close();
    await lib.stop();
  }
  await browser.close();
  await lib.done();
})();
