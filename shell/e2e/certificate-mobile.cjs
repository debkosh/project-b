// A site's certificate on a phone, in the Mobile shell on the mock engine
// (docs/cert-error-page.md, ux's mock): the site sheet's Certificate row, right under the
// connection, which opens the certificate's sheet, with the chain, the fields, Copy and Copy
// all, and Back to the site sheet; a failed certificate's notice, with View certificate, which
// opens the same sheet, and, opened anyway, the row's Certificate not valid with why; a wrong
// clock's notice, Set date and time first and no Open anyway; and a wrong host's, its three
// answers one under another. Every control a finger presses is at least 48px each way.
// It leaves screenshots in build/e2e/certificate-mobile-<name>-<light|dark>.png.
// Run: node shell/e2e/certificate-mobile.cjs   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { fire, regions, settle, until } = lib;
const check = (name, ok, detail) => lib.check(name, ok, detail);

(async () => {
  await lib.start(['-use=mwshell']);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser, { viewport: { width: 412, height: 860 }, hasTouch: true });
  const ui = w.ui;
  const send = (msg) => fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify(msg) });
  const active = async () => {
    const r = await regions();
    return r.tabs.find((t) => t.id === r.active);
  };
  const go = async (url) => {
    await send({ t: 'navigate', text: url });
    await until(async () => {
      const t = await active();
      return t?.url === url && !t.loading;
    });
  };
  const shoot = async (name) => {
    for (const scheme of ['light', 'dark']) {
      await w.page.emulateMedia({ colorScheme: scheme });
      await settle(w.page);
      await w.page.waitForTimeout(250);
      await w.page.screenshot({ path: path.join(lib.out, `certificate-mobile-${name}-${scheme}.png`) });
    }
    await w.page.emulateMedia({ colorScheme: 'light' });
  };
  const text = async (l) => (await l.innerText().catch(() => '')).replace(/\s+/g, ' ').trim();
  // Every button in a sheet or notice is a finger's size.
  const small = (l) => l.locator('button:visible').evaluateAll((bs) => bs.map((b) => [b.textContent.trim() || b.getAttribute('aria-label'), Math.round(b.getBoundingClientRect().width), Math.round(b.getBoundingClientRect().height)]).filter(([, wd, h]) => wd < 48 || h < 48));

  await go('https://example.com/');
  await ui.getByRole('button', { name: 'Site settings' }).first().tap();
  const site = ui.getByRole('dialog', { name: 'Site settings for example.com' });
  const row = site.locator('[data-site-certificate]');
  check('a secure site\'s sheet has a Certificate row', await until(async () => (await text(row)) === 'Certificate'), await text(row));
  check('right under the connection', await site.evaluate((s) => s.querySelector('.head').nextElementSibling?.hasAttribute('data-site-certificate')));
  await shoot('site-secure');
  await row.tap();
  const sheet = ui.getByRole('dialog', { name: 'Certificate' });
  check('it opens the certificate\'s sheet in its place', await until(() => sheet.isVisible()) && (await site.count()) === 0);
  check('which says it is valid', (await text(sheet)).includes('Valid, and from an authority this device trusts'), await text(sheet));
  const field = (label) => sheet.locator('.field', { has: w.page.locator('dt', { hasText: new RegExp(`^${label}$`) }) }).locator('dd');
  check('Issued to example.com, by Example Issuing CA', (await text(field('Issued to'))) === 'example.com' && (await text(field('Issued by'))) === 'Example Issuing CA Example Trust');
  const sha = (await active()).certificate.chain[0].sha256;
  check('the fingerprint in colon pairs', (await text(field('SHA-256 fingerprint'))) === sha);
  check('every button is a finger\'s size', (await small(sheet)).length === 0, JSON.stringify(await small(sheet)));
  await shoot('sheet');
  await sheet.getByRole('button', { name: 'Copy SHA-256 fingerprint' }).tap();
  check('Copy puts the fingerprint on the clipboard', await until(async () => (await regions()).clipboard === sha));
  await sheet.getByRole('list', { name: 'Certificate chain' }).getByRole('button', { name: /Example Issuing CA/ }).tap();
  check('choosing the issuer shows its fields', await until(async () => (await text(field('Issued to'))) === 'Example Issuing CA Example Trust'));
  await sheet.getByRole('button', { name: 'Back' }).tap();
  check('Back goes to the site sheet', await until(async () => (await row.isVisible()) && (await sheet.count()) === 0));
  await w.page.keyboard.press('Escape');
  await until(async () => (await site.count()) === 0);

  // An expired certificate.
  await fire('certificate', 'https://old.example.com/');
  const notice = ui.getByRole('alert');
  const viewIt = notice.getByRole('button', { name: 'View certificate' });
  const details = notice.getByRole('button', { name: 'Details' });
  await details.tap();
  check('an expired certificate\'s notice has View certificate, in its Details', await until(() => viewIt.isVisible()));
  check('every button on it is a finger\'s size', (await small(notice)).length === 0, JSON.stringify(await small(notice)));
  // Each answer's weight: the safe one filled, then Details, open; in it View certificate in
  // accent words, and the way past last, in muted words (docs/ux-guide.md).
  // And each answer a finger's height, under the words, whatever its weight.
  const sized = () => notice.locator('.stack button').evaluateAll((bs) => {
    const words = Math.max(...[...document.querySelectorAll('.notice .said, .notice .said ~ p')].map((p) => p.getBoundingClientRect().bottom));
    return bs.map((b) => [b.textContent.trim(), Math.round(b.getBoundingClientRect().height), b.getBoundingClientRect().top >= words]).filter(([, h, below]) => h !== 48 || !below);
  });
  const weights = () => notice.locator('.stack button').evaluateAll((bs) => {
    const accent = getComputedStyle(document.documentElement).getPropertyValue('--accent').trim();
    const muted = getComputedStyle(document.querySelector('.notice .code')).color;
    const probe = document.createElement('span');
    probe.style.color = accent;
    document.body.append(probe);
    const accentRGB = getComputedStyle(probe).color;
    probe.remove();
    return bs.map((b) => {
      const s = getComputedStyle(b);
      const filled = s.backgroundColor !== 'rgba(0, 0, 0, 0)';
      return [b.textContent.trim(), filled ? 'filled' : s.color === accentRGB ? 'accent' : s.color === muted ? 'muted' : s.color];
    });
  });
  check('Go back filled, View certificate in accent, Open anyway last and muted', JSON.stringify((await weights()).filter(([n]) => n !== 'Details')) === JSON.stringify([['Go back', 'filled'], ['View certificate', 'accent'], ['Open anyway', 'muted']]), JSON.stringify(await weights()));
  check('each answer 48px high, under the words', (await sized()).length === 0, JSON.stringify(await sized()));
  await shoot('notice-expired');
  await viewIt.tap();
  check('which opens the certificate that failed', await until(async () => (await sheet.isVisible()) && (await text(sheet)).includes('Not valid: Expired on 12 April 2015')), await text(sheet));
  await shoot('notice-sheet');
  // A sheet's foot stays in view, whatever the window's height: only the body above it
  // scrolls (docs/design-system.md, On a phone). A certificate just short enough not to need the
  // scroll, or just long enough to, left Copy all half under the sheet's fold on a phone.
  const fits = (dlg, last) => dlg.evaluate((d, last) => {
    const s = d.getBoundingClientRect();
    const body = d.querySelector(':scope > .body');
    body.scrollTop = body.scrollHeight;
    const b = [...d.querySelectorAll('button')].filter((x) => x.textContent.trim() === last).pop();
    const r = b.getBoundingClientRect();
    return {
      shown: r.top >= s.top && r.bottom <= s.bottom + 0.5 && r.bottom <= innerHeight + 0.5 && r.height >= 48,
      scrolls: body.scrollHeight > body.clientHeight,
      floor: Math.abs(s.bottom - innerHeight) < 1,
      at: [s.top, s.bottom, r.top, r.bottom, innerHeight, body.scrollTop, body.scrollHeight, body.clientHeight].map(Math.round),
    };
  }, last);
  const heights = [];
  for (let h = 360; h <= 1500; h += 40) heights.push(h);
  const sweep = async (dlg, last) => {
    const bad = [], scrolled = [];
    for (const h of heights) {
      await w.page.setViewportSize({ width: 412, height: h });
      await settle(w.page);
      // A row the sheet draws a moment late, as the menu's, makes the body taller after the
      // scroll to its foot: measure again until it holds, so only a foot that stays out of
      // view fails.
      let f;
      await until(async () => (f = await fits(dlg, last)).shown && f.floor, 3000);
      if (!f.shown || !f.floor) bad.push({ h, at: f.at });
      if (f.scrolls) scrolled.push(h);
    }
    await w.page.setViewportSize({ width: 412, height: 860 });
    await settle(w.page);
    return { bad, scrolled };
  };
  const cert = await sweep(sheet, 'Copy all');
  check('Copy all whole and in view at every window height, scrolled or not', cert.bad.length === 0 && cert.scrolled.length > 0 && cert.scrolled.length < heights.length, JSON.stringify(cert));
  await sheet.getByRole('button', { name: 'Back' }).tap();
  check('Back from there closes it, leaving the notice', await until(async () => (await sheet.count()) === 0) && (await viewIt.isVisible()));
  await notice.getByRole('button', { name: 'Open anyway' }).tap();
  await until(async () => (await active()).url === 'https://old.example.com/' && !(await active()).notice);
  await ui.getByRole('button', { name: /Site settings/ }).first().tap();
  const oldSite = ui.getByRole('dialog', { name: 'Site settings for old.example.com' });
  check('opened anyway, the row says Certificate not valid, with why', await until(async () => (await text(oldSite.locator('[data-site-certificate]'))) === 'Certificate not valid Expired on 12 April 2015'), await text(oldSite.locator('[data-site-certificate]')));
  await shoot('site-not-valid');
  await w.page.keyboard.press('Escape');
  await until(async () => (await oldSite.count()) === 0);

  // A sheet with no foot, the menu, still sits on the window's floor, its last row reached by
  // its scroll.
  await ui.getByRole('button', { name: 'Menu', exact: true }).first().tap();
  const menu = ui.getByRole('dialog', { name: 'Menu' });
  await until(() => menu.isVisible());
  const lastItem = await menu.locator('button').evaluateAll((bs) => bs.map((b) => b.textContent.trim()).filter(Boolean).pop());
  const noFoot = await sweep(menu, lastItem);
  check('a sheet with no foot sits on the floor, its last row reached at every height', noFoot.bad.length === 0 && noFoot.scrolled.length > 0 && noFoot.scrolled.length < heights.length, JSON.stringify({ lastItem, ...noFoot }));
  await w.page.keyboard.press('Escape');
  await until(async () => (await menu.count()) === 0);

  // A wrong clock.
  await fire('certificate', 'clock-ahead https://late.example.com/');
  check('a wrong clock brings its own notice', await until(async () => (await text(notice)).startsWith('Your clock is ahead')), await text(notice));
  check('Set date and time filled, then Try again in accent, and no Open anyway', JSON.stringify(await weights()) === JSON.stringify([['Set date and time', 'filled'], ['Try again', 'accent']]), JSON.stringify(await weights()));
  check('its address says Not secure, not Failed', await until(() => ui.getByRole('button', { name: /^Not secure/ }).first().isVisible()) && !(await ui.locator('body').innerText()).includes('Failed'));
  check('each answer 48px high, under the words', (await sized()).length === 0, JSON.stringify(await sized()));
  await shoot('notice-clock');

  // A wrong host: three answers, each a line of its own.
  await fire('certificate', 'wrong-host https://shop.example.com/');
  check('a wrong host offers its www. name', await until(() => notice.getByRole('button', { name: 'Go to www.shop.example.com' }).isVisible()));
  check('Go to www. filled, Go back in accent, Details muted, and in it View certificate in accent and Open anyway muted', JSON.stringify(await weights()) ===
    JSON.stringify([['Go to www.shop.example.com', 'filled'], ['Go back', 'accent'], ['Details', 'muted'], ['View certificate', 'accent'], ['Open anyway', 'muted']]), JSON.stringify(await weights()));
  const ys = await notice.locator('.stack button').evaluateAll((bs) => bs.map((b) => Math.round(b.getBoundingClientRect().y)));
  check('each a line of its own', ys.every((y, i) => i === 0 || y > ys[i - 1]), JSON.stringify(ys));
  check('each answer 48px high, under the words', (await sized()).length === 0, JSON.stringify(await sized()));
  await shoot('notice-wrong-host');

  check('no errors in the window', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
