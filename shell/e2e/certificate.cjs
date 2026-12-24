// A site's certificate in the Standard shell on the mock engine (docs/cert-error-page.md, ux's
// mock): the site panel's Certificate row, which opens the certificate in the panel's place,
// with the chain to choose from, its fields, Copy on the fingerprint and Copy all, and Back;
// a certificate that failed, from its notice's View certificate and, opened anyway, from the
// panel's Certificate not valid with its reason; a wrong clock's notice, with Set date and
// time and Try again and no Open anyway; and a wrong host's, Go to www. first, which loads
// the page there. The mock's chain is example.com's, issued by Example Issuing CA, issued by
// Example Root CA; an expired one ended 12 April 2015.
// It leaves screenshots in build/e2e/certificate-<name>-<light|dark>.png.
// Run: node shell/e2e/certificate.cjs   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { fire, regions, settle, until } = lib;
const check = (name, ok, detail) => lib.check(name, ok, detail);

(async () => {
  await lib.start(['-use=pbshell']);
  const browser = await chromium.launch();
  const w = await lib.openWindow(browser);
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
      await w.page.screenshot({ path: path.join(lib.out, `certificate-${name}-${scheme}.png`) });
    }
    await w.page.emulateMedia({ colorScheme: 'light' });
  };
  const text = async (l) => (await l.innerText().catch(() => '')).replace(/\s+/g, ' ').trim();

  // A secure site: the Certificate row, right under the connection line.
  await go('https://example.com/');
  const control = ui.getByRole('button', { name: 'Site settings' }).first();
  const panel = ui.getByRole('dialog', { name: 'Site settings for example.com' });
  await control.click();
  const row = panel.locator('[data-site-certificate]');
  check('a secure site\'s panel has a Certificate row', await until(async () => (await text(row)) === 'Certificate'), await text(row));
  const order = await panel.evaluate((p) => [...p.querySelectorAll('.ui-site-note, [data-site-certificate], .ui-site-row')].map((e) => e.className));
  check('right under the connection line', order[0] === 'ui-site-note' && order[1].includes('ui-site-link'), JSON.stringify(order));
  await shoot('panel-secure');
  await row.click();
  const view = panel.getByRole('region', { name: 'Certificate' });
  check('it opens the certificate in the panel\'s place', await until(() => view.isVisible()) && (await panel.locator('[data-site-certificate]').count()) === 0);
  check('which says it is valid', (await text(view)).includes('Valid, and from an authority this device trusts'), await text(view));
  const chain = view.getByRole('list', { name: 'Certificate chain' });
  const steps = await chain.getByRole('button').evaluateAll((bs) => bs.map((b) => b.querySelector('.name').textContent));
  check('the chain reads from the root down to the site', JSON.stringify(steps) === JSON.stringify(['example.com', 'Example Issuing CA', 'Example Root CA']) &&
    (await chain.evaluate((l) => [...l.querySelectorAll('.name')].map((n) => Math.round(n.getBoundingClientRect().y)))).every((y, i, a) => i === 0 || y < a[i - 1]), JSON.stringify(steps));
  const field = (label) => view.locator('.ui-cert-field', { has: w.page.locator('dt', { hasText: new RegExp(`^${label}$`) }) }).locator('dd');
  check('the site\'s own is shown first: Issued to example.com', (await text(field('Issued to'))) === 'example.com');
  check('Issued by its issuer, with the organisation under it', (await text(field('Issued by'))) === 'Example Issuing CA Example Trust', await text(field('Issued by')));
  check('the key and both dates', (await text(field('Key'))) === 'ECDSA 256-bit' && /^\d{1,2} [A-Z][a-z]+ \d{4}$/.test(await text(field('Valid until'))), await text(field('Valid until')));
  const sha = (await active()).certificate.chain[0].sha256;
  check('the fingerprint in colon pairs, in monospace', (await text(field('SHA-256 fingerprint'))) === sha && /^([0-9A-F]{2}:){31}[0-9A-F]{2}$/.test(sha) &&
    /mono/i.test(await field('SHA-256 fingerprint').evaluate((d) => getComputedStyle(d).fontFamily)));
  // Each line of the fingerprint starts with a whole pair: it breaks only after a colon.
  const starts = await field('SHA-256 fingerprint').locator('.value').evaluate((v) => {
    const r = document.createRange(), out = [];
    let top = null, at = 0;
    for (const n of v.childNodes) {
      if (n.nodeType !== 3) continue;
      for (let i = 0; i < n.length; i++, at++) {
        r.setStart(n, i);
        r.setEnd(n, i + 1);
        const y = Math.round(r.getBoundingClientRect().top);
        if (y !== top) out.push([at, n.data[i]]);
        top = y;
      }
    }
    return out;
  });
  check('the fingerprint breaks between pairs, never inside one', starts.length > 1 && starts.every(([i, ch]) => i % 3 === 0 && ch !== ':'), JSON.stringify(starts));
  check('the names it covers', (await text(field('Names it covers'))) === 'example.com *.example.com', await text(field('Names it covers')));
  await shoot('view');
  await view.getByRole('button', { name: 'Copy SHA-256 fingerprint' }).click();
  check('Copy puts the fingerprint on the clipboard, and says Copied', await until(async () => (await regions()).clipboard === sha) && (await text(view.getByRole('button', { name: 'Copy SHA-256 fingerprint' }))) === 'Copied');
  await chain.getByRole('button', { name: /Example Root CA/ }).click();
  check('choosing the root shows its fields', await until(async () => (await text(field('Issued to'))) === 'Example Root CA Example Trust') && (await text(field('Key'))) === 'RSA 4096-bit', await text(field('Issued to')));
  check('and it has no names', (await view.locator('dt', { hasText: 'Names it covers' }).count()) === 0);
  await view.getByRole('button', { name: 'Copy all' }).click();
  const all = await until(async () => /^Certificate of example\.com\n\nexample\.com\n {2}Issued to: example\.com/.test((await regions()).clipboard)) && (await regions()).clipboard;
  check('Copy all copies the whole chain as text', !!all && all.includes('Root: Example Root CA') && all.includes(`SHA-256 fingerprint: ${sha}`), all);
  await w.page.keyboard.press('Escape');
  check('Escape goes back to the panel', await until(async () => (await row.isVisible()) && (await view.count()) === 0));
  await row.click();
  await view.getByRole('button', { name: 'Back' }).click();
  check('and so does Back', await until(() => row.isVisible()));
  await w.page.keyboard.press('Escape');
  await until(async () => (await panel.count()) === 0);

  // An expired certificate: its notice's Details has View certificate, which shows the one that
  // failed (more of Details in notice-details.cjs).
  await fire('certificate', 'https://old.example.com/');
  const warning = ui.getByRole('alert');
  check('an expired certificate brings its notice', await until(async () => (await text(warning)).includes("old.example.com's certificate has expired")));
  const viewIt = warning.getByRole('button', { name: 'View certificate' });
  await warning.getByRole('button', { name: 'Details' }).click();
  check('with View certificate, in its Details', await until(() => viewIt.isVisible()));
  // The way past is the quietest answer, and the last: muted words, as the detail's, with no
  // line or fill (docs/ux-guide.md).
  const past = await warning.locator('.ui-notice-ways button').evaluateAll((bs) => {
    const b = bs[bs.length - 1], s = getComputedStyle(b);
    return [b.textContent.trim(), s.color === getComputedStyle(document.querySelector('.ui-notice-detail')).color, s.borderTopWidth === '0px', s.backgroundColor === 'rgba(0, 0, 0, 0)'];
  });
  check('Open anyway last, in muted words with no line or fill', JSON.stringify(past) === JSON.stringify(['Open anyway', true, true, true]), JSON.stringify(past));
  await shoot('notice-expired');
  await viewIt.click();
  const over = warning.getByRole('dialog', { name: 'Certificate' });
  check('which shows the certificate that failed over the notice', await until(() => over.isVisible()) && (await text(over)).includes('Not valid: Expired on 12 April 2015'), await text(over));
  check('its Valid until in --danger, saying expired', (await text(over.locator('dd.danger'))).includes('12 April 2015 (expired)'), await text(over.locator('dd.danger')));
  await shoot('notice-view');
  await w.page.keyboard.press('Escape');
  check('Escape closes it, leaving the notice', await until(async () => (await over.count()) === 0) && (await viewIt.isVisible()));
  await warning.getByRole('button', { name: 'Open anyway' }).click();
  await until(async () => (await active()).url === 'https://old.example.com/' && !(await active()).notice);
  const notSecure = ui.getByRole('button', { name: /Site settings/ }).first();
  await notSecure.click();
  const oldPanel = ui.getByRole('dialog', { name: 'Site settings for old.example.com' });
  const oldRow = oldPanel.locator('[data-site-certificate]');
  check('opened anyway, the panel says Certificate not valid, with why', await until(async () => (await text(oldRow)) === 'Certificate not valid Expired on 12 April 2015'), await text(oldRow));
  check('in --danger', /rgb/.test(await oldRow.locator('.ui-site-danger').evaluate((e) => getComputedStyle(e).color)));
  await shoot('panel-not-valid');
  await w.page.keyboard.press('Escape');

  // A wrong clock: its own notice, no Open anyway.
  await fire('certificate', 'clock-behind https://late.example.com/');
  check('a wrong clock brings its own notice', await until(async () => (await text(warning)).startsWith('Your clock is behind This device says it\'s ')), await text(warning));
  const buttons = await warning.getByRole('button').evaluateAll((bs) => bs.map((b) => b.textContent.trim()));
  check('Set date and time first, then Try again, and no Open anyway', JSON.stringify(buttons) === JSON.stringify(['Set date and time', 'Try again']), JSON.stringify(buttons));
  check('its mark is a clock', (await warning.locator('svg.ui-notice-mark circle').count()) === 1);
  check('its address says Not secure, as a certificate\'s does, and not Failed', await until(() => ui.getByRole('button', { name: 'Not secure · Site settings' }).isVisible()) &&
    !(await ui.locator('body').innerText()).includes('Failed'));
  await shoot('notice-clock');
  await warning.getByRole('button', { name: 'Set date and time' }).click();
  check('Set date and time opens the OS\'s date settings', await until(async () => (await regions()).dateSettings === 1));

  // A wrong host whose certificate is for its www. name.
  await fire('certificate', 'wrong-host https://shop.example.com/cart?item=4');
  check('a wrong host says whose the certificate is', await until(async () => (await text(warning)).includes("It's for www.shop.example.com.")), await text(warning));
  const hostButtons = await warning.locator('.ui-notice-actions button').evaluateAll((bs) => bs.map((b) => [b.textContent.trim(), b.classList.contains('primary')]));
  check('Go to www. first and primary, then Go back, then Details', JSON.stringify(hostButtons) === JSON.stringify([['Go to www.shop.example.com', true], ['Go back', false], ['Details', false]]), JSON.stringify(hostButtons));
  await shoot('notice-wrong-host');
  await warning.getByRole('button', { name: 'Go to www.shop.example.com' }).click();
  check('which loads the same page there', await until(async () => (await active()).url === 'https://www.shop.example.com/cart?item=4' && !(await active()).notice), (await active()).url);

  check('no errors in the window', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
