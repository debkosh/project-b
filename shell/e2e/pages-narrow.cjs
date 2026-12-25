// History, Bookmarks and Downloads on a desktop with little room, on the mock engine: at
// widths down to 340px, at the normal text size and with larger text, nothing lies past the
// page's edge and every title can be read. On Bookmarks under 40rem, the folders are in the
// list, with the path back up (docs/bookmark-folders.md); the folder, its scroll and a
// search stay as the width crosses that, and a drag and Move to… still move a bookmark.
// It leaves screenshots in build/e2e/pages-narrow-*.png.
// Run: node shell/e2e/pages-narrow.cjs   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, fire, regions, settle, until } = lib;

const HEIGHT = 600;
const NARROW = 640;
const LONG = 'https://a-very-long-host-name-for-a-shop.example.com';

// past lists what a person can't see for want of width: a page that scrolls sideways, what
// ends past its own card or the page, and a title with under 90px that is cut.
function past() {
  const out = [];
  const box = document.querySelector('.content');
  const edge = box.getBoundingClientRect().left + box.clientWidth;
  if (document.documentElement.scrollWidth > innerWidth) out.push(`the document is ${document.documentElement.scrollWidth} wide`);
  if (box.scrollWidth > box.clientWidth) out.push(`the page scrolls sideways, ${box.scrollWidth} in ${box.clientWidth}`);
  const name = (e) => `${e.tagName.toLowerCase()}.${[...e.classList].join('.')} "${(e.innerText || e.getAttribute('aria-label') || '').trim().slice(0, 30)}"`;
  for (const e of document.querySelectorAll('button, input, h1, h2, .title, .host, .in, .name, .status, .value')) {
    if (e.matches('.hidden-heading')) continue;
    const r = e.getBoundingClientRect();
    const end = Math.min(edge, e.closest('.card')?.getBoundingClientRect().right ?? edge);
    if (r.width > 1 && r.height > 1 && e.checkVisibility() && r.right > end + 1) out.push(`${name(e)} ends at ${Math.round(r.right)}, past ${Math.round(end)}`);
  }
  for (const e of document.querySelectorAll('.card .title, .card .name')) {
    const r = e.getBoundingClientRect();
    if (r.height > 1 && r.width < 90 && e.scrollWidth > e.clientWidth) out.push(`${name(e)} has ${Math.round(r.width)}px`);
  }
  return [...new Set(out)];
}

(async () => {
  const browser = await chromium.launch();
  const errors = [];
  await lib.start();
  const active = async () => (await regions()).active;
  const visit = async (url) => {
    const tab = await active();
    await fire('navigate', url, { tab });
    await until(async () => {
      const t = (await regions()).tabs.find((x) => x.id === tab);
      return t?.url === url && !t.loading && t.title !== '';
    });
  };
  // Bookmarks enough to scroll, two of them from a host as long as they come.
  for (const url of [`${LONG}/a`, ...Array.from({ length: 24 }, (_, i) => `https://site-${i}.test/`), `${LONG}/b`]) {
    await visit(url);
    await fire('menu', 'bookmarks.toggle');
  }
  check('the bookmarks are kept', await until(() => lib.bookmarks().length === 26), String(lib.bookmarks().length));

  const page = await browser.newPage({ viewport: { width: 1000, height: HEIGHT } });
  lib.watch(page, errors);
  const cdp = await page.context().newCDPSession(page);
  const wide = async (width) => {
    await page.setViewportSize({ width, height: HEIGHT });
    await settle(page);
  };
  const shoot = async (name) => {
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `pages-narrow-${name}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };
  const opened = async (kind, name) => {
    await fire('menu', kind);
    let id = 0;
    await until(async () => {
      const r = await regions();
      id = r.active;
      return r.tabs.find((t) => t.id === id)?.page === name;
    });
    return `${lib.base}/${name}/?tab=${id}`;
  };

  // A running download, one with a long name, one failed, and as many from one site as leave
  // some waiting for their turn.
  const files = 'https://files.example.com';
  await fire('download', `${files}/a-very-long-name-for-a-report-that-was-saved-from-a-page-in-2026.zip`);
  await page.waitForTimeout(1500);
  await fire('download', `${files}/failed-on-its-way-with-quite-a-long-name-too.zip`);
  await fire('downloadsFail');
  for (let i = 0; i < 8; i++) await fire('download', `${files}/a-long-name-for-running-download-number-${i}.zip`, { tab: await active() });
  await fire('downloadsStall');

  const urls = {
    downloads: await opened('downloads.show', 'downloads'),
    history: await opened('history.show', 'history'),
    bookmarks: await opened('bookmarks.show', 'bookmarks'),
  };
  const rows = page.locator('.card > .row');
  const tree = page.getByRole('navigation', { name: 'Folders' });
  const crumbs = page.getByRole('list', { name: 'Path' });
  const heading = page.getByRole('heading', { level: 1 });
  const search = page.getByRole('searchbox', { name: 'Search bookmarks' });
  const show = async (name) => {
    await page.goto(urls[name]);
    await rows.first().waitFor();
    await settle(page);
  };

  await show('downloads');
  const kinds = await rows.evaluateAll((all) => all.map((e) => `${[...e.classList].join(' ')}: ${e.querySelector('.status').textContent}`));
  check('Downloads has one done, one failed, one running and one waiting its turn', ['done', 'failed', 'progress'].every((k) => kinds.some((s) => s.startsWith(`row ${k}`))) && kinds.some((s) => s.includes('Waiting: starts')), kinds.join(' | '));

  for (const scale of [1, 1.3]) {
    await cdp.send('Emulation.setEmulatedOSTextScale', scale === 1 ? {} : { scale });
    await show('bookmarks');
    const turns = Math.ceil(NARROW / 16 * (await page.evaluate(() => parseFloat(getComputedStyle(document.documentElement).fontSize))));
    for (const width of [turns + 100, turns, turns - 1, 480, 340]) {
      await wide(width);
      for (const name of Object.keys(urls)) {
        await show(name);
        const bad = await page.evaluate(past);
        if (name === 'downloads') {
          // Each row's details too.
          for (const b of await page.getByRole('button', { name: /^Details of / }).all()) await b.click();
          await settle(page);
          bad.push(...(await page.evaluate(past)).map((b) => `opened: ${b}`));
        }
        if (name === 'bookmarks') {
          check(`${width}px, text ×${scale}: the folders are ${width < turns ? 'in the list alone' : 'on the left'}`, (await tree.isVisible()) === (width >= turns));
          await search.fill('a-very-long');
          await until(async () => (await rows.count()) === 2);
          bad.push(...(await page.evaluate(past)).map((b) => `search: ${b}`));
        }
        check(`${width}px, text ×${scale}: ${name} fits`, bad.length === 0, bad.slice(0, 8).join(' | '));
      }
    }
  }
  await cdp.send('Emulation.setEmulatedOSTextScale', {});

  for (const width of [NARROW, NARROW - 1, 340]) {
    await wide(width);
    for (const name of Object.keys(urls)) {
      await show(name);
      await shoot(`${width}-${name}`);
    }
  }

  // Bookmarks, narrow: a folder made, a bookmark dragged into it, and one by Move to….
  await show('bookmarks');
  const titleOf = (id) => lib.bookmarks().find((b) => b.id === id)?.title;
  const parentOf = (part) => titleOf(lib.bookmarks().find((b) => b.url?.includes(part))?.parent);
  await page.getByRole('button', { name: 'New folder' }).click();
  await page.getByRole('textbox', { name: 'New folder name' }).fill('Reading');
  await shoot('340-new-folder');
  await page.getByRole('button', { name: 'Make' }).click();
  const reading = rows.filter({ hasText: 'Reading' });
  check('narrow, New folder makes one, first in the list', await until(async () => (await rows.first().getAttribute('aria-label')) === 'Reading'));
  await rows.filter({ hasText: 'site-23.test' }).dragTo(reading);
  check('a bookmark dragged onto a folder in the list moves into it', await until(() => parentOf('site-23') === 'Reading'), String(parentOf('site-23')));
  const act = async (row, item) => {
    await row.hover();
    await row.getByRole('button', { name: /^Actions for / }).click();
    await page.getByRole('menuitem', { name: item }).click();
  };
  await act(rows.filter({ hasText: 'site-22.test' }), 'Move to…');
  await page.getByRole('dialog').getByText('Reading', { exact: true }).click();
  check('its folders\' marks stand level with their names', await page.locator('.target').first().evaluate((e) => {
    const middle = (x) => x.getBoundingClientRect().top + x.getBoundingClientRect().height / 2;
    return Math.abs(middle(e.querySelector('.glyph')) - middle(e.querySelector('span'))) < 2;
  }));
  await shoot('340-move');
  await page.getByRole('button', { name: 'Move', exact: true }).click();
  check('and Move to… moves one too', await until(() => parentOf('site-22') === 'Reading'), String(parentOf('site-22')));

  await reading.getByRole('button').first().click();
  check('a folder opens in the list\'s place, the path over it', await until(async () => (await heading.innerText()) === 'Reading' && (await rows.count()) === 2 && (await crumbs.isVisible())));
  await shoot('340-folder');
  await act(rows.first(), 'Edit…');
  check('a bookmark can be edited there', (await page.evaluate(past)).length === 0 && (await page.getByRole('textbox', { name: 'Address' }).evaluate((e) => e.clientWidth)) > 200);
  await shoot('340-edit');
  await page.getByRole('button', { name: 'Cancel' }).click();
  await wide(1000);
  check('wider, the same folder shows, chosen on the left', (await heading.innerText()) === 'Reading' && (await tree.locator('[aria-current]').innerText()).includes('Reading'));
  await wide(480);
  await rows.filter({ hasText: 'site-22.test' }).dragTo(crumbs.getByRole('button', { name: 'Bookmarks' }));
  check('dragged onto the path, a bookmark goes back up', await until(() => parentOf('site-22') !== 'Reading'));
  await page.evaluate(() => history.back());
  check('Back goes to the top, the page staying', await until(async () => (await heading.innerText()) === 'Bookmarks'));

  // Crossing the width with a scroll, then a search.
  const first = () => page.evaluate(() => {
    const top = document.querySelector('.content').getBoundingClientRect().top;
    return [...document.querySelectorAll('.card > .row')].find((e) => e.getBoundingClientRect().bottom > top + 1).getAttribute('aria-label');
  });
  await wide(1000);
  await page.locator('.content').evaluate((e) => (e.scrollTop = 400));
  const was = await first();
  await wide(480);
  const now = await first();
  check('narrower, the row at the top of a scrolled list stays there', now === was, `${was} then ${now}`);
  await wide(1000);
  check('and wider again', (await first()) === was, `${was} then ${await first()}`);
  await search.fill('site-1');
  await until(async () => (await rows.count()) === 11);
  await wide(480);
  check('a search stays, its keyboard too', (await search.inputValue()) === 'site-1' && (await rows.count()) === 11 && (await search.evaluate((e) => e === document.activeElement)), String(await rows.count()));

  check('no errors in the page', errors.length === 0, errors.join(' | '));
  await browser.close();
  await lib.done();
})().catch(async (e) => {
  check('the checks ran to their end', false, e.message.split('\n').slice(0, 6).join(' / '));
  await lib.done();
});
