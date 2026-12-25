// Settings on a desktop with little room (docs/settings.md, "With little room"), on the mock
// engine: under 40rem of its own the list of sections shows alone, and a section in its
// place. In every section and list page, at widths around that one and down to 340px, and
// with larger text, nothing lies past the page's edge and no row's words are squeezed out.
// Crossing the width, with the section, its scroll, a word half typed and a search kept; and
// the keyboard's way in and back.
// It leaves screenshots in build/e2e/settings-narrow-*.png.
// Run: node shell/e2e/settings-narrow.cjs   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, regions, settle, until } = lib;

const HEIGHT = 700;
const NARROW = 640;

// past lists what a person can't see for want of width: a page that scrolls sideways, what
// lies past the edge, and a row whose words have under 90px.
function past() {
  const out = [];
  const box = document.querySelector('.content');
  const edge = box.getBoundingClientRect().left + box.clientWidth;
  if (document.documentElement.scrollWidth > innerWidth) out.push(`the document is ${document.documentElement.scrollWidth} wide`);
  if (box.scrollWidth > box.clientWidth) out.push(`the page scrolls sideways, ${box.scrollWidth} in ${box.clientWidth}`);
  const name = (e) => `${e.tagName.toLowerCase()}.${[...e.classList].join('.')} "${(e.innerText || e.getAttribute('aria-label') || '').trim().slice(0, 30)}"`;
  // A card cuts off what runs past it, a tag as well as a control.
  for (const e of box.querySelectorAll('button, input, select, textarea, h2, .row, .label, .tag, kbd')) {
    const r = e.getBoundingClientRect();
    const end = Math.min(edge, e.closest('.card')?.getBoundingClientRect().right ?? edge);
    if (r.width > 1 && r.height > 1 && e.checkVisibility() && r.right > end + 1) out.push(`${name(e)} ends at ${Math.round(r.right)}, past ${Math.round(end)}`);
  }
  for (const e of box.querySelectorAll('.row > .label')) {
    const r = e.getBoundingClientRect();
    if (r.height > 1 && r.width < 90 && e.scrollWidth > r.width) out.push(`${name(e)} has ${Math.round(r.width)}px`);
  }
  return [...new Set(out)];
}

(async () => {
  const browser = await chromium.launch();
  const errors = [];
  await lib.start();
  await lib.loadExtension();
  await lib.fire('logins', JSON.stringify([{ Origin: 'https://a-rather-long-name.shop.example.com', Username: 'someone.with.a.long.name@example.com', Password: 'x' }]));
  await lib.fire('menu', 'app.settings');
  await until(async () => (await regions()).settings !== 0);
  const url = `${lib.base}/settings/?tab=${(await regions()).settings}`;
  const page = await browser.newPage({ viewport: { width: 1000, height: HEIGHT } });
  lib.watch(page, errors);
  const cdp = await page.context().newCDPSession(page);
  const wide = async (width, height = HEIGHT) => {
    await page.setViewportSize({ width, height });
    await settle(page);
  };
  const shoot = async (name) => {
    await settle(page);
    await page.screenshot({ path: path.join(lib.out, `settings-narrow-${name}.png`) });
  };
  const open = async () => {
    await page.goto(url);
    await page.getByRole('heading', { name: 'Settings', exact: true }).waitFor();
    await settle(page);
  };
  const nav = page.locator('.sections-nav');
  const list = page.locator('.section-row');
  const title = page.locator('.list-head .list-title');
  const search = page.getByRole('searchbox', { name: 'Search settings' });
  const back = page.getByRole('button', { name: 'Back to Settings' });
  const focused = () => page.evaluate(() => {
    const e = document.activeElement;
    return e.dataset.section || e.getAttribute('aria-label') || e.className || e.tagName;
  });

  await open();
  const ids = await nav.locator('[data-section]').evaluateAll((all) => all.map((e) => e.dataset.section));
  check('wide, the sections are beside the one showing', ids.length > 12 && (await list.count()) === 0 && (await title.count()) === 0, ids.join(' '));

  // Every section and each list its rows open, at each width, at the normal text size and
  // with larger text, where the width it changes at grows with the text.
  for (const scale of [1, 1.3]) {
    await cdp.send('Emulation.setEmulatedOSTextScale', scale === 1 ? {} : { scale });
    await open();
    const turns = Math.ceil(NARROW / 16 * (await page.evaluate(() => parseFloat(getComputedStyle(document.documentElement).fontSize))));
    check(`text ×${scale}: it changes at ${turns}px`, scale === 1 ? turns === NARROW : turns > NARROW * 1.2);
    for (const width of [turns + 100, turns, turns - 1, 480, 340]) {
      await page.setViewportSize({ width, height: HEIGHT });
      await open();
      const alone = width < turns;
      check(`${width}px, text ×${scale}: the list is ${alone ? 'alone' : 'beside its section'}`, (await nav.count()) === (alone ? 0 : 1) && (await list.count()) === (alone ? ids.length : 0));
      const bad = [];
      const look = async (at) => {
        await settle(page);
        for (const p of await page.evaluate(past)) bad.push(`${at}: ${p}`);
      };
      if (alone) await look('the list');
      const place = (id) => (alone ? page.locator(`.section-row[data-section="${id}"]`) : nav.locator(`[data-section="${id}"]`));
      for (const id of ids) {
        await place(id).click();
        await look(id);
        const lists = await page.locator('.content .row [data-section]').evaluateAll((all) => all.map((e) => e.dataset.section));
        for (const l of lists) {
          await page.locator(`.content .row [data-section="${l}"]`).click();
          await page.locator('.list-page').waitFor();
          await look(`${id} › ${l}`);
          await page.locator('.list-page .back').click();
          await page.locator('.list-page').waitFor({ state: 'detached' });
        }
        if (alone) {
          await back.click();
          await list.first().waitFor();
        }
      }
      check(`${width}px, text ×${scale}: nothing is past the edge or squeezed out, in any section or list`, bad.length === 0, bad.join('\n     '));
    }
  }
  await cdp.send('Emulation.setEmulatedOSTextScale', {});

  // Pictures, before and after the width, and as the smallest window has it.
  for (const scheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: scheme });
    for (const width of [NARROW, NARROW - 1, 340]) {
      await page.setViewportSize({ width, height: HEIGHT });
      await open();
      await shoot(`${width}-list-${scheme}`);
      for (const id of ['appearance', 'extensions', 'keyboard', 'webFeatures']) {
        await (width < NARROW ? page.locator(`.section-row[data-section="${id}"]`) : nav.locator(`[data-section="${id}"]`)).click();
        await shoot(`${width}-${id}-${scheme}`);
        if (width < NARROW) await back.click();
      }
    }
  }
  await page.emulateMedia({ colorScheme: 'light' });

  // Narrow from the start: the list, the cursor in its search, as beside a section.
  await page.setViewportSize({ width: 500, height: HEIGHT });
  await open();
  check('opened narrow, it shows the list, the cursor in its search', (await list.count()) === ids.length && (await focused()) === 'Search settings', await focused());
  // Profile's is its name, which this one has none of.
  const lines = await list.evaluateAll((rs) => rs.filter((r) => !r.closest('.below') && r.dataset.section !== 'profile' && !r.querySelector('.secondary')).map((r) => r.dataset.section));
  check('every section over the line says what it is set to', lines.length === 0, lines.join(' '));

  // Sparks keep their name under Extensions, whose heading isn't theirs.
  await page.locator('.section-row[data-section="extensions"]').click();
  check('under Extensions, Sparks have their own heading', await until(() => page.getByRole('heading', { name: 'Sparks', exact: true }).isVisible()));
  await back.click();

  // The keyboard: Enter goes in, and the way back is under it; back, the section it came from.
  await page.locator('.section-row[data-section="privacy"]').focus();
  await page.keyboard.press('Enter');
  check('Enter opens a section, the keyboard on the way back', await until(async () => (await title.textContent().catch(() => '')) === 'Privacy and sites' && (await focused()) === 'Back to Settings'), await focused());
  await page.keyboard.press('Enter');
  check('and Enter there is the list again, the keyboard on that section', await until(async () => (await list.count()) === ids.length && (await focused()) === 'privacy'), await focused());
  await page.keyboard.press('Enter');
  await until(async () => (await title.count()) === 1);
  await page.goBack();
  check('Back does the same, and stays in Settings', await until(async () => (await list.count()) === ids.length) && page.url() === url);

  // Beside the list the first section shows with no address: it stays as the list goes, and
  // Back is the list, not out of Settings.
  await wide(1000);
  await open();
  await page.getByLabel('Profile name').waitFor({ timeout: 2000 }).catch(() => {});
  await wide(600);
  check('narrowed, the first section stays, under its name', (await title.textContent().catch(() => '')) === 'Profile', await title.textContent().catch(() => 'no name'));
  await page.goBack();
  check('and Back is the list', await until(async () => (await list.count()) === ids.length) && page.url() === url);

  // The scroll: the row at the top is there still, narrower and wide again.
  await wide(1000, 400);
  await nav.locator('[data-section="keyboard"]').click();
  await settle(page);
  const topRow = () => page.evaluate(() => {
    const box = document.querySelector('.content');
    const top = box.getBoundingClientRect().top;
    return [...box.querySelectorAll('.row, h2')].find((e) => e.getBoundingClientRect().bottom > top)?.innerText.split('\n')[0];
  });
  await page.locator('.content').evaluate((e) => { e.scrollTop = e.scrollHeight / 2; });
  await settle(page);
  const was = await topRow();
  await wide(560, 400);
  check('narrowed, a section scrolled half-way has the same row at its top', (await topRow()) === was && (await title.count()) === 1, `${was} -> ${await topRow()}`);
  await wide(1000, 400);
  check('and wide again', (await topRow()) === was && (await nav.locator('[aria-current]').getAttribute('data-section')) === 'keyboard', `${was} -> ${await topRow()}`);

  // A word half typed in a section's field, and the cursor in it.
  await wide(1000);
  await page.goto('about:blank');
  await open();
  await nav.locator('[data-section="workspaces"]').click();
  await page.getByRole('button', { name: /New workspace|Add workspace|^New$|^Add/ }).first().click();
  const field = page.locator('.content input[type=text], .content input:not([type]), [role=dialog] input').first();
  await field.waitFor();
  await field.fill('Half ty');
  const same = await field.evaluateHandle((e) => e);
  const kept = () => same.evaluate((e) => e.isConnected && e.value === 'Half ty' && document.activeElement === e);
  await wide(560);
  check('narrowed, a word half typed is there, and the cursor in it', await kept());
  await wide(1000);
  check('and wide again', await kept());

  // A search: its words, what it found and the cursor stay, and emptied, the section is back.
  await page.goto('about:blank');
  await open();
  await nav.locator('[data-section="appearance"]').click();
  await search.fill('theme');
  await search.evaluate((e) => e.setSelectionRange(2, 2));
  await wide(560);
  const at = () => search.evaluate((e) => [document.activeElement === e, e.value, e.selectionStart].join(' ')).catch(() => 'no field');
  check('narrowed, a search stays, the cursor where it was', (await at()) === 'true theme 2' && (await page.getByRole('radiogroup', { name: 'Theme' }).isVisible()), await at());
  await search.fill('');
  check('emptied, the section is back, the field still there to type in', await until(async () => (await title.textContent().catch(() => '')) === 'Appearance') && (await at()) === 'true  0', await at());
  await search.fill('theme');
  await wide(1000);
  check('wide again, the search is in the list\'s field', (await search.count()) === 1 && (await at()).startsWith('true theme'), await at());

  check('no errors in the page', errors.length === 0, errors.join(' | '));
  await browser.close();
  await lib.done();
})();
