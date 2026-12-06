// Translating a page on a phone, in the Mobile shell on the mock engine (docs/translate.md,
// ux's mock). As translate.cjs, this test plays the translate script of the page's top
// frame, world 1. Checked: the nudge card above the address bar, "Page in Japanese" with
// Translate, ⋯ and ×, gone when the page scrolls and not back on that page; its ⋯'s Never
// translate Japanese, Always translate Japanese and Never translate this site; × as Not now;
// the translated card, once, with Show original and no ×, gone after 8 seconds; the page
// menu's Translate…, a sheet with From and Into, and Show original on a translated page; a
// failed download's card with Try again; and the site sheet's Translate row.
// It leaves screenshots in build/e2e/translate-mobile-*.png.
// Run: node shell/e2e/translate-mobile.cjs   (from the repo root, after `npm run build` in shell/)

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
  const shot = (name) => w.page.screenshot({ path: path.join(lib.out, `translate-mobile-${name}.png`) });
  const go = async (url) => {
    await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'navigate', text: url }) });
    // Loaded: the translate script speaks only once its page has loaded, and a load that
    // finishes after it would clear the offer, as a new page's should.
    await until(async () => (await regions()).tabs.some((t) => t.url === url && !t.loading));
  };
  let docs = 0;
  const ready = async (origin, lang) => {
    const frame = { frame: 'main', document: `doc-${++docs}`, origin, top: true, secure: true, x: 0, y: 0 };
    await fire('form', JSON.stringify({ world: 1, frame, kind: 'ready', payload: { top: true, lang, sample: 'sample' } }));
    return frame;
  };
  const tell = (frame, kind, payload = {}) => fire('form', JSON.stringify({ world: 1, frame, kind, payload }));
  const tr = async () => {
    const r = await regions();
    return r.tabs.find((t) => t.id === r.active)?.translate || null;
  };
  const state = (want) => until(async () => (await tr())?.state === want);
  const told = async (kind) => ((await regions()).formsSent || []).filter((m) => m.world === 1 && m.kind === kind).length;
  const settled = () => w.shell().evaluate(() => !document.querySelector('.window[data-settling]'));
  const scroll = async (direction) => {
    await until(settled);
    await fire('scroll', direction, { tab: (await regions()).active });
  };

  const card = ui.getByRole('group', { name: 'Translate', exact: true });
  // The card rises in from nothing: a picture waits for its animations to end.
  const risen = () => card.evaluate((e) => Promise.all(e.getAnimations({ subtree: true }).map((a) => a.finished)));
  const words = async () => (await card.locator('.words').innerText()).replace(/\s+/g, ' ').trim();
  const more = ui.getByRole('menu', { name: 'More translate choices' });
  const menuButton = ui.getByRole('button', { name: 'Menu' });
  const menu = ui.getByRole('dialog', { name: 'Menu' });
  const sheet = ui.getByRole('dialog', { name: 'Translate this page' });

  // Offered: the card.
  await go('https://news.example.jp/weather');
  await ready('https://news.example.jp', 'ja');
  check('a Japanese page brings the card: Page in Japanese, Translate, ⋯ and ×', (await state('offered')) && (await until(() => card.isVisible())) && (await words()) === 'Page in Japanese' &&
    (await card.getByRole('button', { name: 'Translate', exact: true }).isVisible()) && (await card.getByRole('button', { name: 'More translate choices' }).isVisible()) &&
    (await card.getByRole('button', { name: 'Not now' }).isVisible()));
  const frame = await w.page.locator('iframe.shell').boundingBox();
  const toolbar = await ui.getByRole('textbox', { name: 'Address' }).boundingBox();
  // Once its rise has ended: it comes up from a little lower.
  let at;
  const above = await until(async () => {
    at = await card.boundingBox();
    return at && at.y + at.height <= toolbar.y;
  });
  check('it sits above the address bar', above, JSON.stringify({ at, toolbar }));
  await settle(w.page);
  check('and is the shell\'s own area', await until(async () => (await regions({ x: at.x - frame.x + 30, y: at.y - frame.y + 20 })).hit === 'shell'));
  await shot('offered');
  await card.getByRole('button', { name: 'More translate choices' }).tap();
  check('its ⋯ has Never translate Japanese, Always translate Japanese and Never translate this site', await until(() => more.isVisible()) &&
    JSON.stringify(await more.getByRole('menuitem').allInnerTexts()) === '["Never translate Japanese","Always translate Japanese","Never translate this site"]', JSON.stringify(await more.getByRole('menuitem').allInnerTexts()));
  await shot('more');
  await ui.locator('body').press('Escape');
  check('Escape closes it', await until(async () => (await more.count()) === 0) && (await card.isVisible()));

  // Gone on scroll, for this page.
  await scroll('down');
  check('the card goes as the page scrolls', await until(async () => (await card.count()) === 0));
  await scroll('up');
  await settle(w.page);
  check('and doesn\'t come back on that page', (await card.count()) === 0 && (await tr()).state === 'offered');

  // Translate, and the translated card once.
  await go('https://news.example.jp/second');
  const jp = await ready('https://news.example.jp', 'ja');
  await until(() => card.isVisible());
  await card.getByRole('button', { name: 'Translate', exact: true }).tap(); // does: translatePage
  check('Translate tells the page to translate', await until(async () => (await told('translate')) === 1) && (await state('translating')));
  await tell(jp, 'done');
  check('translated, the card says so once, with Show original and no ×', (await state('translated')) && (await until(async () => (await words()) === 'Translated from Japanese')) &&
    (await card.getByRole('button', { name: 'Show original' }).isVisible()) && (await card.getByRole('button', { name: 'Not now' }).count()) === 0);
  await risen();
  await shot('translated');
  await card.getByRole('button', { name: 'Show original' }).tap(); // does: translateOriginal
  check('Show original tells the page, and the card goes', await until(async () => (await told('original')) === 1) && (await until(async () => (await card.count()) === 0)));
  await settle(w.page);
  check('and the offer doesn\'t come back on that page', (await state('offered')) && (await card.count()) === 0);

  // The translated card goes after 8 seconds; then Show original is in the page menu.
  await go('https://news.example.jp/third');
  const jp3 = await ready('https://news.example.jp', 'ja');
  await until(() => card.isVisible());
  await card.getByRole('button', { name: 'Translate', exact: true }).tap();
  await state('translating');
  await tell(jp3, 'done');
  await until(async () => (await words().catch(() => '')) === 'Translated from Japanese');
  await w.page.waitForTimeout(8500);
  check('the translated card goes after 8 seconds', (await card.count()) === 0);
  await menuButton.tap();
  check('the page menu says Show original', await until(() => menu.getByRole('menuitem', { name: 'Show original' }).isVisible()));
  await shot('menu-show-original');
  await menu.getByRole('menuitem', { name: 'Show original' }).tap();
  check('which shows the original', await until(async () => (await told('original')) === 2) && (await state('offered')));

  // The page menu's Translate…, a sheet with From and Into.
  await until(async () => (await menu.count()) === 0);
  await menuButton.tap();
  await menu.getByRole('menuitem', { name: 'Translate…' }).tap();
  check('Translate… opens a sheet with From and Into, Japanese into English', await until(() => sheet.isVisible()) &&
    (await sheet.getByRole('combobox', { name: 'From' }).inputValue()) === 'ja' && (await sheet.getByRole('combobox', { name: 'Into' }).inputValue()) === 'en');
  await until(settled);
  await lib.settle(w.page);
  await shot('sheet');
  await sheet.getByRole('combobox', { name: 'Into' }).selectOption('fr');
  await sheet.getByRole('button', { name: 'Translate', exact: true }).tap();
  check('its Translate translates from Japanese into French', await until(async () => (await tr())?.into === 'fr' && (await tr())?.state === 'translating') && (await until(async () => (await sheet.count()) === 0)), JSON.stringify(await tr()));

  // × is Not now.
  await go('https://news.example.jp/fourth');
  await ready('https://news.example.jp', 'ja');
  await until(() => card.isVisible());
  await card.getByRole('button', { name: 'Not now' }).tap(); // does: translateNotNow
  check('× is Not now: the card goes for the page, and the offer stays for the page menu', (await until(async () => (await card.count()) === 0)) && (await state('offered')));

  // The ⋯'s three.
  await go('https://news.example.fr/');
  await ready('https://news.example.fr', 'fr');
  await until(() => card.isVisible());
  await card.getByRole('button', { name: 'More translate choices' }).tap();
  await more.getByRole('menuitem', { name: 'Never translate French' }).tap(); // does: translateNeverLanguage
  check('Never translate French quiets it', (await state('quiet')) && (await until(async () => (await card.count()) === 0)));
  await go('https://news.example.de/');
  const de = await ready('https://news.example.de', 'de');
  await until(() => card.isVisible());
  await card.getByRole('button', { name: 'More translate choices' }).tap();
  await more.getByRole('menuitem', { name: 'Always translate German' }).tap(); // does: translateAlwaysLanguage
  check('Always translate German translates it at once', await state('translating'));
  await tell(de, 'done');
  await state('translated');
  await go('https://other.example.jp/');
  await ready('https://other.example.jp', 'ja');
  await until(() => card.isVisible());
  await card.getByRole('button', { name: 'More translate choices' }).tap();
  await more.getByRole('menuitem', { name: 'Never translate this site' }).tap(); // does: translateNeverSite
  check('Never translate this site quiets it', (await state('quiet')) && (await until(async () => (await card.count()) === 0)));

  // The site sheet's Translate row says Never.
  await ui.getByRole('button', { name: 'Site settings', exact: true }).tap();
  const siteSheet = ui.getByRole('dialog', { name: /^Site settings for / });
  const row = siteSheet.getByRole('radiogroup', { name: 'Translate' });
  check('the site sheet has Translate, Never chosen', await until(() => row.isVisible()) && (await row.getByRole('radio', { name: 'Never' }).getAttribute('aria-checked')) === 'true');
  await shot('site-sheet');
  await row.getByRole('radio', { name: 'Offer' }).tap();
  check('Offer offers again', await until(async () => (await row.getByRole('radio', { name: 'Offer' }).getAttribute('aria-checked')) === 'true'));
  await ui.locator('body').press('Escape');
  await until(async () => (await siteSheet.count()) === 0);

  // Spanish fails: Failed, Try again and ×.
  await go('https://news.example.es/');
  await ready('https://news.example.es', 'es');
  await until(() => card.isVisible());
  await card.getByRole('button', { name: 'Translate', exact: true }).tap();
  check('a language that can\'t be downloaded fails, the card one line, Failed: couldn\'t download Spanish, with Try again and ×', (await state('failed')) &&
    (await until(async () => (await words()) === "Failed: couldn't download Spanish")) && (await card.getByRole('button', { name: 'Try again' }).isVisible()) && (await card.getByRole('button', { name: 'Not now' }).isVisible()), await words().catch(() => ''));
  await risen();
  await shot('failed');
  await card.getByRole('button', { name: 'Try again' }).tap();
  check('Try again tries again', await state('failed'));
  await card.getByRole('button', { name: 'Not now' }).tap();
  check('× puts it away, the offer kept for the page menu', (await state('offered')) && (await until(async () => (await card.count()) === 0)));

  check('no errors in the window', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
