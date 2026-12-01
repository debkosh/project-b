// A page's download of a file the Downloads list has already (docs/daily-driver.md,
// "Downloaded already"), on the mock, in every shell: the tab's prompt card asks before a
// second copy, Open opens the file there and saves nothing, Download again saves the copy,
// and Escape (the back key's sheet close on a phone) saves nothing. Pictures of each shell's,
// light and dark, for ux.

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');

const { check, fire, regions, settle, until } = lib;

const url = 'https://files.example/q/annual-report.zip';
const question = 'annual-report.zip is already downloaded';

async function shots(page, what) {
  for (const scheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: scheme });
    await settle(page);
    await page.screenshot({ path: path.join(lib.out, `download-again-${what}-${scheme}.png`) });
  }
  await page.emulateMedia({ colorScheme: 'light' });
}

async function inShell(browser, id, viewport, hasTouch) {
  // Each shell starts with no downloads: the one before's would make the first one a repeat.
  fs.rmSync(path.join(lib.profile, 'downloads.json'), { force: true });
  fs.rmSync(path.join(lib.profile, 'Downloads'), { recursive: true, force: true });
  await lib.start([`-use=${id}`, ...(hasTouch ? ['-platform=android'] : [])]);
  const w = await lib.openWindow(browser, { viewport, hasTouch });
  await until(async () => (await regions()).active);
  const tab = (await regions()).active;
  await fire('navigate', 'https://files.example/q/', { tab });
  await until(async () => {
    const t = (await regions()).tabs.find((x) => x.id === tab);
    return t?.url === 'https://files.example/q/' && !t.loading;
  });
  // The last file handed to the system, as each finished download is.
  const saved = async () => (await regions()).published || '';
  const first = /annual-report\.zip$/;
  const copy = /annual-report \(1\)\.zip$/;

  await fire('download', url, { tab });
  check(`${id}: the first download saves with no question`, await until(async () => first.test(await saved()), 10000), await saved());

  // A shell whose Downloads list peeks as a download starts has put it away again, by itself,
  // before the question: the held one has not started, so it must not peek for it.
  const list = w.ui.getByRole('dialog', { name: 'Downloads' });
  await until(async () => !(await list.isVisible()), 10000);
  const card = w.ui.getByRole('dialog', { name: question });
  await fire('download', `${url}#pb-download=Annual%20report`, { tab });
  await settle(w.page);
  check(`${id}: and the held download doesn't open the Downloads list`, !(await list.isVisible()));
  check(`${id}: the same address again asks first, with Download again and Open`,
    (await until(() => card.isVisible())) &&
      JSON.stringify(await card.getByRole('button').allInnerTexts()) === JSON.stringify(['Download again', 'Open']),
    JSON.stringify(await card.getByRole('button').allInnerTexts()));
  await shots(w.page, id);
  await card.getByRole('button', { name: 'Open' }).click();
  check(`${id}: Open opens the file there and saves nothing again`,
    (await until(async () => {
      const r = await regions();
      return !(await card.isVisible()) && ((r.openedFiles || []).some((f) => f.endsWith('annual-report.zip')) || r.tabs.some((t) => t.url?.endsWith('annual-report.zip')));
    })) &&
      first.test(await saved()), await saved());

  await fire('download', url, { tab });
  await until(() => card.isVisible());
  await card.getByRole('button', { name: 'Download again' }).click();
  check(`${id}: Download again saves a second copy`, await until(async () => !(await card.isVisible()) && copy.test(await saved()), 10000), await saved());

  await fire('download', url, { tab });
  await until(() => card.isVisible());
  await w.page.keyboard.press('Escape');
  await settle(w.page);
  check(`${id}: Escape saves nothing`, await until(async () => !(await card.isVisible())) && copy.test(await saved()), await saved());

  // One still downloading: asked too, with Show, which opens the Downloads page.
  const running = 'https://files.example/q/raw-footage.mov';
  await fire('download', running, { tab });
  await fire('downloadsStall');
  await until(async () => !(await list.isVisible()), 10000);
  const runningCard = w.ui.getByRole('dialog', { name: 'raw-footage.mov is already downloading' });
  await fire('download', running, { tab });
  check(`${id}: one still downloading asks with Download again and Show`,
    (await until(() => runningCard.isVisible())) &&
      JSON.stringify(await runningCard.getByRole('button').allInnerTexts()) === JSON.stringify(['Download again', 'Show']),
    JSON.stringify(await runningCard.getByRole('button').allInnerTexts()));
  await settle(w.page);
  check(`${id}: and doesn't open the Downloads list either`, !(await list.isVisible()));
  await shots(w.page, `${id}-running`);
  await runningCard.getByRole('button', { name: 'Show' }).click();
  check(`${id}: Show opens the Downloads page`, await until(async () => !(await runningCard.isVisible()) &&
    (await regions()).tabs.some((t) => /downloads/.test(t.url || '') || t.page === 'downloads')), JSON.stringify((await regions()).tabs.map((t) => t.url)));
  check(`${id}: no errors in the page`, w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await lib.stop();
}

(async () => {
  const browser = await chromium.launch();
  const only = process.argv[2];
  for (const id of ['pbshell', 'arshell', 'fxshell', 'tmshell', 'mnshell'].filter((x) => !only || x === only)) await inShell(browser, id, { width: 1100, height: 700 }, false);
  if (!only || only === 'mwshell') await inShell(browser, 'mwshell', { width: 412, height: 915 }, true);
  await browser.close();
  await lib.done();
})();
