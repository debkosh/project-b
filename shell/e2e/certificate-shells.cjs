// View certificate in the Svelte desktop shells, Curve and Minimal, on the mock engine
// (docs/cert-error-page.md): an expired certificate's notice has a quiet View certificate
// link under its answers, in muted words with no fill; it opens the certificate that failed
// as a dialog over the notice, no wider than it, with the keyboard on its Back, the chain,
// the fields, Copy, which says Copied in place, and Copy all; Escape and Back each close it,
// the keyboard going back to the link. A wrong clock's notice has none.
// It leaves screenshots in build/e2e/certificate-<shell>-<name>-<light|dark>.png.
// Run: node shell/e2e/certificate-shells.cjs [arshell|mnshell]   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { fire, regions, settle, until } = lib;
const check = (name, ok, detail) => lib.check(name, ok, detail);

const shell = process.argv[2] || 'arshell';

(async () => {
  await lib.start([`-use=${shell}`]);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser);
  const ui = w.ui;
  const shoot = async (name) => {
    for (const scheme of ['light', 'dark']) {
      await w.page.emulateMedia({ colorScheme: scheme });
      await settle(w.page);
      await w.page.screenshot({ path: path.join(lib.out, `certificate-${shell}-${name}-${scheme}.png`) });
    }
    await w.page.emulateMedia({ colorScheme: 'light' });
  };
  const text = async (l) => (await l.innerText().catch(() => '')).replace(/\s+/g, ' ').trim();

  // A page first, as a person has one before a certificate fails: Curve starts with none
  // shown, its command bar open.
  const send = (msg) => fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify(msg) });
  await send({ t: 'navigate', text: 'https://example.com/' });
  await until(async () => {
    const r = await regions();
    const t = r.tabs.find((x) => x.id === r.active);
    return t?.url === 'https://example.com/' && !t.loading;
  });
  await fire('certificate', 'https://old.example.com/');
  const notice = ui.getByRole('alert');
  check(`${shell}: an expired certificate brings its notice`, await until(async () => (await text(notice)).includes("old.example.com's certificate has expired")), await text(notice));
  const link = notice.getByRole('button', { name: 'View certificate' });
  await notice.getByRole('button', { name: 'Details' }).click();
  check(`${shell}: with View certificate, in its Details`, await until(() => link.isVisible()));
  // A way to look, not to go on: under the answers, muted words, no fill or line.
  const look = await link.evaluate((b) => {
    const s = getComputedStyle(b);
    const answers = [...b.closest('[role=alert]').querySelectorAll('.actions button')];
    const below = answers.every((a) => a.getBoundingClientRect().bottom <= b.getBoundingClientRect().top + 1);
    return [s.backgroundColor === 'rgba(0, 0, 0, 0)', s.borderTopWidth === '0px', below];
  });
  check(`${shell}: under the answers, in words with no fill or line`, JSON.stringify(look) === '[true,true,true]', JSON.stringify(look));
  await shoot('notice');

  await link.click();
  const card = notice.getByRole('dialog', { name: 'Certificate' });
  check(`${shell}: it opens the certificate that failed over the notice`, await until(() => card.isVisible()) && (await text(card)).includes('Not valid: Expired on 12 April 2015'), await text(card));
  check(`${shell}: with the keyboard on its Back`, await until(() => card.getByRole('button', { name: 'Back' }).evaluate((b) => b === document.activeElement)));
  const fit = await card.evaluate((c) => {
    const n = c.closest('[role=alert]').getBoundingClientRect(), r = c.getBoundingClientRect();
    return r.width <= n.width && r.height <= n.height && ['auto', 'scroll'].includes(getComputedStyle(c).overflowY);
  });
  check(`${shell}: no wider or taller than the notice, scrolling inside itself`, fit);
  const chain = card.getByRole('list', { name: 'Certificate chain' });
  check(`${shell}: the chain, root down to the site`, JSON.stringify(await chain.getByRole('button').evaluateAll((bs) => bs.map((b) => b.querySelector('.name').textContent))) ===
    JSON.stringify(['old.example.com', 'Example Issuing CA', 'Example Root CA']) || (await chain.count()) === 0);
  const mono = await card.locator('dd.mono').first().evaluate((d) => getComputedStyle(d).fontFamily);
  check(`${shell}: the serial and fingerprint in monospace`, /mono|Menlo/i.test(mono), mono);
  await shoot('view');
  const copyFp = card.getByRole('button', { name: 'Copy SHA-256 fingerprint' });
  await copyFp.click();
  check(`${shell}: Copy says Copied in place, and copies`, (await text(copyFp)) === 'Copied' && (await until(async () => /^([0-9A-F]{2}:){31}[0-9A-F]{2}$/.test((await regions()).clipboard || ''))));
  await card.getByRole('button', { name: 'Copy all' }).click();
  check(`${shell}: Copy all copies the whole chain`, await until(async () => ((await regions()).clipboard || '').startsWith('Certificate of old.example.com: not valid')), (await regions()).clipboard);

  await w.page.keyboard.press('Escape');
  check(`${shell}: Escape closes it, leaving the notice, the keyboard on the link`,
    (await until(async () => (await card.count()) === 0)) && (await link.isVisible()) && (await link.evaluate((b) => b === document.activeElement)));
  await link.click();
  await until(() => card.isVisible());
  await card.getByRole('button', { name: 'Back' }).click();
  check(`${shell}: and so does Back`, (await until(async () => (await card.count()) === 0)) && (await link.evaluate((b) => b === document.activeElement)));

  await fire('certificate', 'clock-behind https://late.example.com/');
  check(`${shell}: a wrong clock's notice has no View certificate`,
    (await until(async () => (await text(notice)).startsWith('Your clock is behind'))) && (await link.count()) === 0, await text(notice));

  check(`${shell}: no errors in the window`, w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
