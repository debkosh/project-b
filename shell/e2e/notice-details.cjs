// A warning's Details in every shell on the mock engine (docs/cert-error-page.md, "The
// warning"): the way past a bad certificate or a dangerous site is behind it, never on the
// first page. It opens in place: nothing moves, Open anyway never comes where Details was, and
// what it opens takes no press in its first half second (sdk/question.js). One too tall for
// its place scrolls, its top and its end in reach. A site with only http keeps its one press,
// after the half second.
//
// Run: node shell/e2e/notice-details.cjs [shell ...]   (from the repo root, after `npm run build` in shell/)
// Pictures go to build/e2e/notice-details-<shell>-<what>-<light|dark>.png.

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');

const { check, fire, regions, settle, until } = lib;
const shells = process.argv.slice(2).length ? process.argv.slice(2) : ['pbshell', 'fxshell', 'arshell', 'mnshell', 'tmshell', 'mwshell'];
// Each shell's sites are its own: the hosts opened anyway pass until the app quits.
let site = 0;

async function inShell(browser, id) {
  const phone = id === 'mwshell';
  const size = phone ? { width: 412, height: 860 } : { width: 1100, height: 760 };
  await lib.start([`-use=${id}`, ...(phone ? ['-platform=android'] : [])]);
  const w = await lib.openWindow(browser, { viewport: size, ...(phone ? { hasTouch: true } : {}) });
  const { page, ui } = w;
  await until(async () => (await regions()).shell === id);
  const is = (what, ok, detail) => check(`${id}: ${what}`, ok, detail);
  const send = (msg) => fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify(msg) });
  const active = async () => {
    const r = await regions();
    return r.tabs.find((t) => t.id === r.active);
  };
  const go = async (url) => {
    await send({ t: 'navigate', text: url });
    await until(async () => (await active())?.url === url && !(await active()).loading);
  };
  const shoot = async (what) => {
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `notice-details-${id}-${what}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };
  const warning = ui.getByRole('alert');
  const button = (name) => warning.getByRole('button', { name, exact: true });
  const details = button('Details');
  const anyway = button('Open anyway');
  const names = () => warning.getByRole('button').evaluateAll((bs) => bs.map((b) => b.textContent.trim()).join(','));
  const words = async () => (await warning.innerText()).replace(/\s+/g, ' ');
  const middle = async (b) => {
    const r = await b.boundingBox();
    return [r.x + r.width / 2, r.y + r.height / 2];
  };
  const bad = async (reason) => {
    const host = `warn${++site}.test`;
    await fire('certificate', `${reason} https://${host}/`);
    await until(async () => (await active())?.url === `https://${host}/` && !!(await active()).notice);
    await until(async () => (await words()).includes((await active()).notice.title.slice(0, 20)));
    return host;
  };

  await go('https://example.com/');
  await go('https://example.com/next');

  // 1. Closed, then open in place.
  let host = await bad('expired');
  is('the first page has Go back and Details, and no way past', (await until(async () => (await names()) === 'Go back,Details')), await names());
  is('Details is closed', (await details.getAttribute('aria-expanded')) === 'false');
  await shoot('closed');
  const before = [await button('Go back').boundingBox(), await details.boundingBox()];
  let [x, y] = await middle(details);
  await page.mouse.click(x, y);
  is('a press opens it', await until(async () => (await details.getAttribute('aria-expanded')) === 'true' && (await anyway.isVisible())));
  const now = [await button('Go back').boundingBox(), await details.boundingBox()];
  is('nothing moves as it opens', JSON.stringify(now) === JSON.stringify(before), JSON.stringify([before, now]));
  is('View certificate, then Open anyway last', (await names()) === 'Go back,Details,View certificate,Open anyway', await names());
  is('it says what is wrong and what to be careful of', (await words()).includes("It expired on 12 April 2015. If you open the site, don't type a password or a card number there."), await words());
  const way = await anyway.boundingBox();
  is('Open anyway is under Details, not where it is', way.y >= before[1].y + before[1].height, JSON.stringify([before[1], way]));
  is('the focus stays on Details', await details.evaluate((b) => b === b.ownerDocument.activeElement));
  await shoot('open');

  // 2. Its half second, from when it opened.
  await details.click();
  is('Details again closes it', await until(async () => (await details.getAttribute('aria-expanded')) === 'false' && (await anyway.count()) === 0));
  await page.waitForTimeout(700);
  const at = [way.x + way.width / 2, way.y + way.height / 2];
  await page.mouse.click(x, y);
  await page.mouse.click(...at);
  await page.waitForTimeout(150);
  is('a press on Open anyway as it opens does nothing', !!(await active()).notice && (await details.getAttribute('aria-expanded')) === 'true');
  await page.waitForTimeout(700);
  // Details pressed fast, again and again, never opens the site.
  for (let i = 0; i < 7; i++) await page.mouse.click(x, y);
  is('Details pressed seven times fast never opens the site', !!(await active()).notice);
  await until(async () => (await details.getAttribute('aria-expanded')) === 'false');

  // 3. By the keyboard: Tab goes on from Details to what it opened.
  await details.focus();
  await page.keyboard.press('Enter');
  await until(() => anyway.isVisible());
  await page.keyboard.press('Tab');
  is('Tab goes on to View certificate', await button('View certificate').evaluate((b) => b === b.ownerDocument.activeElement));
  await page.keyboard.press('Tab');
  is('and then to Open anyway', await anyway.evaluate((b) => b === b.ownerDocument.activeElement));

  // 4. Another notice closes it.
  await bad('untrusted');
  is('another site\'s warning comes with its Details closed', await until(async () => (await details.getAttribute('aria-expanded')) === 'false' && (await names()) === 'Go back,Details'), await names());
  await details.click();
  is('and says its own problem', await until(async () => (await words()).includes("It was issued by Example Issuing CA, which this device doesn't know.")), await words());

  // Its address typed in the field: the field says which site the warning is about.
  if (id === 'fxshell') {
    const field = ui.getByRole('combobox', { name: 'Address' });
    await field.click();
    await field.fill(`https://warn${site}.test/`);
    await page.keyboard.press('Enter');
    await until(async () => (await details.getAttribute('aria-expanded')) === 'false' && !(await active()).loading);
    is('typed in the address field, the site is still named there', await until(async () => (await field.inputValue()).includes(`warn${site}.test`)), await field.inputValue());
  }

  // 5. No way past.
  await bad('revoked');
  await details.click();
  is('a cancelled certificate has no way past in its Details either', await until(async () => (await names()) === 'Go back,Details,View certificate'), await names());
  is('and says so', (await words()).includes("Whoever issued it has cancelled it. This site can't be opened until its certificate is put right."), await words());
  await shoot('no-way');

  // 6. Three answers.
  await bad('wrong-host');
  await details.click();
  is('a certificate for the www. name: that name, Go back, Details', await until(async () => (await names()) === `Go to www.warn${site}.test,Go back,Details,View certificate,Open anyway`), await names());
  is('whose Details doesn\'t say again what the first page says', (await words()).endsWith("someone pretending to be it. " + `Go to www.warn${site}.test Go back Details If you open the site, don't type a password or a card number there. View certificate Open anyway`), await words());
  await shoot('www');

  // 7. A small window at the largest text: every word grows by the same amount, so the way
  // past is never the largest, and the top and the end are in reach.
  const sizes = () => warning.evaluate((a) => Object.fromEntries([...a.querySelectorAll('p, button')].map((e) => [e.textContent.trim().slice(0, 24), parseFloat(getComputedStyle(e).fontSize)])));
  const usual = await sizes();
  await page.setViewportSize(phone ? { width: 320, height: 420 } : { width: 640, height: 360 });
  await ui.locator('html').evaluate((h) => (h.style.fontSize = '32px'));
  await settle(page);
  const large = await sizes();
  const grew = Object.keys(usual).map((k) => large[k] / usual[k]);
  is('at large text its words, answers and links all grow by the same amount', grew.every((g) => Math.abs(g - 1.3) < 0.01), JSON.stringify([usual, large]));
  is('and Open anyway is no larger than the title', large['Open anyway'] <= large[Object.keys(large)[0]], JSON.stringify(large));
  const reach = await warning.evaluate((a) => {
    const box = [a, ...a.querySelectorAll('*')].find((e) => ['auto', 'scroll'].includes(getComputedStyle(e).overflowY) && e.scrollHeight > e.clientHeight + 1);
    if (!box) return 'nothing scrolls';
    const place = a.getBoundingClientRect();
    const title = [...a.querySelectorAll('p')][0];
    const buttons = [...a.querySelectorAll('button')];
    box.scrollTop = 0;
    const top = title.getBoundingClientRect().top >= place.top;
    box.scrollTop = box.scrollHeight;
    const end = buttons.at(-1).getBoundingClientRect().bottom <= place.bottom + 0.5;
    const wide = box.scrollWidth <= box.clientWidth + 1;
    box.scrollTop = 0;
    return { top, end, wide };
  });
  is('too tall for its place, it scrolls: its top and Open anyway in reach', reach.top && reach.end && reach.wide, JSON.stringify(reach));
  const d = await details.boundingBox();
  const o = await anyway.boundingBox();
  is('and Open anyway is still under Details', o.y >= d.y + d.height, JSON.stringify([d, o]));
  await shoot('small');
  // Opened past the edge, it comes into view, with Details still there.
  await details.click();
  await until(async () => (await details.getAttribute('aria-expanded')) === 'false');
  await warning.evaluate((a) => [a, ...a.querySelectorAll('*')].forEach((e) => (e.scrollTop = 0)));
  await details.focus();
  await page.keyboard.press('Enter');
  await until(() => anyway.isVisible());
  const seen = await warning.evaluate((a) => {
    const place = a.getBoundingClientRect();
    const [d, m] = [a.querySelector('[data-notice-details]'), a.querySelector('[id^=notice-more] p')].map((e) => e.getBoundingClientRect());
    return { place: [place.top, place.bottom], details: [d.top, d.bottom], text: [m.top, m.bottom] };
  });
  is('what Details opens past the edge comes into view, with Details still in sight', seen.details[0] >= seen.place[0] && seen.details[1] <= seen.place[1] && seen.text[0] < seen.place[1] - 10, JSON.stringify(seen));
  await shoot('small-opened');
  await ui.locator('html').evaluate((h) => (h.style.fontSize = ''));
  await page.setViewportSize(size);
  await until(async () => (await regions()).window?.W === size.width);

  // 8. Opened anyway, after the half second.
  host = await bad('expired');
  await details.click();
  await anyway.click();
  is('a calm press on Open anyway opens the site', await until(async () => (await active()).url === `https://${host}/` && !(await active()).notice && !(await active()).loading));

  // 9. A dangerous site: the same step, no certificate.
  await go('https://example.com/');
  await fire('navigate', 'https://phishing.blocking.test/login');
  is('a dangerous site has Go back and Details', await until(async () => (await names()) === 'Go back,Details'), await names());
  await details.click();
  is('its Details has Open anyway alone, and says what to be careful of', await until(async () => (await names()) === 'Go back,Details,Open anyway' &&
    (await words()).includes("Sites like this copy a real one to collect passwords and card numbers. If you open it, don't type anything there.")), await words());
  await shoot('dangerous');

  // 10. A site with only http: one press, after its half second.
  await go('https://example.com/next');
  const old = `old${site}.example.com`;
  await fire('httpOnly', `http://${old}/`);
  const on = button('Continue to site');
  await on.waitFor();
  await page.mouse.click(...(await middle(on)));
  await page.waitForTimeout(150);
  is('a press on Continue to site as it comes up does nothing', !!(await active()).notice && (await details.count()) === 0);
  await on.click();
  is('a calm one opens it', await until(async () => (await active()).url === `http://${old}/` && !(await active()).notice));

  is('no error in the console', w.errors.length === 0, JSON.stringify(w.errors));
  await page.context().close();
  await lib.stop();
}

(async () => {
  const browser = await chromium.launch();
  for (const id of shells) await inShell(browser, id);
  await browser.close();
  lib.done();
})().catch((e) => {
  console.log('FAIL', e.message);
  process.exit(1);
});
