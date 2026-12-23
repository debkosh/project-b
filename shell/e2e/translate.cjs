// Translating a page in the Standard shell on the mock engine (docs/translate.md, ux's
// mock). The mock runs no page, so this test plays the translate script of a page's top
// frame, world 1, as an engine would carry it: ready with the page's language, and done once
// the page is translated. The mock has Japanese, German and French on disk, and Spanish
// listed but not downloadable, so its download fails. Checked: the quiet 文A button in the
// address field, whose panel opens only on a press; the offer's Translate, Not now, Never
// translate Japanese and its ⋯'s Always translate Japanese and Never translate this site; the
// translated panel with From and Into and Show original, the button in the accent; the page
// menu's Translate… on any web page, and Show original on a translated one; a failed
// download's panel and Try again; the site panel's Translate row; and Settings › Languages.
// Cancel can't be pressed on the mock: a download there fails at once.
// It leaves screenshots in build/e2e/translate-*.png.
// Run: node shell/e2e/translate.cjs   (from the repo root, after `npm run build` in shell/)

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
  const shot = (name) => w.page.screenshot({ path: path.join(lib.out, `translate-${name}.png`) });
  // The same picture in dark, as translate-<name>-dark.png, for ux.
  const dark = async (name) => {
    await w.page.emulateMedia({ colorScheme: 'dark' });
    await lib.settle(w.page);
    await shot(`${name}-dark`);
    await w.page.emulateMedia({ colorScheme: 'light' });
    await lib.settle(w.page);
  };
  const go = async (url) => {
    await fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify({ t: 'navigate', text: url }) });
    // Loaded: the translate script speaks only once its page has loaded, and a load that
    // finishes after it would clear the offer, as a new page's should.
    await until(async () => (await regions()).tabs.some((t) => t.url === url && !t.loading));
  };
  // The translate script of the page's top frame, played.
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

  const button = ui.locator('[data-translate-button]');
  const panel = ui.getByRole('dialog', { name: 'Translate', exact: true });
  const choose = ui.getByRole('dialog', { name: 'Translate this page' });

  // The sizes and weights of the panel's words under its title, each once.
  const type = () => panel.evaluate((el) => [...new Set([...el.querySelectorAll('p, label, select, .text-button')].map((e) => { const s = getComputedStyle(e); return `${s.fontSize} ${s.fontWeight}`; }))].join(', '));

  // Offered: the button alone.
  await go('https://news.example.jp/weather');
  const jp = await ready('https://news.example.jp', 'ja');
  check('a Japanese page is offered, into English', (await state('offered')) && (await tr()).from === 'ja' && (await tr()).into === 'en', JSON.stringify(await tr()));
  check('the address field shows the quiet translate button', await until(() => button.isVisible()) && (await button.getAttribute('aria-label')) === 'Translate this page');
  await settle(w.page);
  check('its panel doesn\'t open by itself', (await panel.count()) === 0);
  await shot('offered');

  // Pressed: the panel.
  await button.click();
  check('a press opens the panel: Translate from Japanese?, into English', await until(() => panel.isVisible()) &&
    (await panel.getByRole('heading').innerText()) === 'Translate from Japanese?' && (await panel.getByRole('combobox', { name: 'Into' }).inputValue()) === 'en');
  check('with Never translate Japanese, Not now and Translate', (await panel.getByRole('button', { name: 'Never translate Japanese' }).isVisible()) &&
    (await panel.getByRole('button', { name: 'Not now' }).isVisible()) && (await panel.getByRole('button', { name: 'Translate', exact: true }).isVisible()));
  const at = await panel.boundingBox();
  const frame = await w.page.locator('iframe.shell').boundingBox();
  await settle(w.page);
  check('the panel is the shell\'s own area over the page', await until(async () => (await regions({ x: at.x - frame.x + 20, y: at.y - frame.y + 20 })).hit === 'shell'));
  const inside = async () => {
    const box = await panel.boundingBox();
    const buttons = await panel.locator('.ui-translate-buttons button').evaluateAll((bs) => bs.map((b) => b.getBoundingClientRect().toJSON()));
    const frame = await w.page.locator('iframe.shell').boundingBox();
    return buttons.every((b) => b.left + frame.x >= box.x && b.right + frame.x <= box.x + box.width + 0.5);
  };
  check('its buttons, Never translate Japanese the longest, sit inside the panel', await inside());
  check('under its title the words are one size and one weight', (await type()) === '13px 400', await type());
  await shot('panel');
  await dark('panel');
  await panel.getByRole('button', { name: 'More translate choices' }).click();
  const more = ui.getByRole('menu', { name: 'More translate choices' });
  check('its ⋯ has Always translate Japanese and Never translate this site', await until(() => more.isVisible()) &&
    JSON.stringify(await more.getByRole('menuitem').allInnerTexts()) === '["Always translate Japanese","Never translate this site"]', JSON.stringify(await more.getByRole('menuitem').allInnerTexts()));
  await shot('more');
  await w.page.keyboard.press('Escape');
  check('Escape closes the ⋯ menu, and the panel stays', await until(async () => (await more.count()) === 0) && (await panel.isVisible()));

  // Translate.
  await panel.getByRole('button', { name: 'Translate', exact: true }).click(); // does: translatePage
  check('Translate tells the page to translate', await until(async () => (await told('translate')) === 1) && (await state('translating')));
  await tell(jp, 'done');
  check('once the page is done it is translated, and the button is in the accent', (await state('translated')) &&
    (await until(async () => (await button.getAttribute('class')).includes('on'))) && (await button.getAttribute('aria-label')) === 'Translated · Translate choices');
  check('the panel says Translated from Japanese, with From and Into side by side, and Show original', await until(async () => (await panel.getByRole('heading').innerText()) === 'Translated from Japanese') &&
    (await panel.getByRole('combobox', { name: 'From' }).inputValue()) === 'ja' && (await panel.getByRole('combobox', { name: 'Into' }).inputValue()) === 'en' &&
    (await panel.getByRole('button', { name: 'Show original' }).isVisible()));
  check('they are one size and one weight there too', (await type()) === '13px 400', await type());
  await shot('translated-panel');
  await dark('translated-panel');
  await panel.getByRole('button', { name: 'Show original' }).click(); // does: translateOriginal
  check('Show original tells the page, the panel closes, and the page is offered again', await until(async () => (await told('original')) === 1) && (await state('offered')) && (await until(async () => (await panel.count()) === 0)));

  // Not now: the panel goes, the button stays for a change of mind.
  await button.click();
  await panel.getByRole('button', { name: 'Not now' }).click(); // does: translateNotNow
  check('Not now closes the panel, and the button stays', (await until(async () => (await panel.count()) === 0)) && (await state('offered')) && (await button.isVisible()));

  // The page menu: Translate… on a web page, with both languages to choose.
  const pageMenu = ui.getByRole('menu', { name: 'Page' });
  await fire('contextMenu', JSON.stringify({ x: 60, y: 60 }));
  check('the page menu has Translate…', await until(() => pageMenu.getByRole('menuitem', { name: /^Translate…/ }).isVisible()));
  await pageMenu.getByRole('menuitem', { name: /^Translate…/ }).click();
  check('it opens Translate this page, from Japanese into English', await until(() => choose.isVisible()) &&
    (await choose.getByRole('combobox', { name: 'From' }).inputValue()) === 'ja' && (await choose.getByRole('combobox', { name: 'Into' }).inputValue()) === 'en');
  await shot('page-menu-translate');
  await choose.getByRole('button', { name: 'Cancel' }).click();
  check('Cancel closes it', await until(async () => (await choose.count()) === 0));
  await fire('contextMenu', JSON.stringify({ x: 60, y: 60 }));
  await pageMenu.getByRole('menuitem', { name: /^Translate…/ }).click();
  await choose.getByRole('button', { name: 'Translate', exact: true }).click();
  check('its Translate translates the page', await until(async () => (await told('translate')) === 2) && (await state('translating')));
  await tell(jp, 'done');
  await state('translated');
  await fire('contextMenu', JSON.stringify({ x: 60, y: 60 }));
  check('on a translated page the page menu says Show original', await until(() => pageMenu.getByRole('menuitem', { name: /^Show original/ }).isVisible()));
  await pageMenu.getByRole('menuitem', { name: /^Show original/ }).click();
  check('which shows the original', await until(async () => (await told('original')) === 2) && (await state('offered')));

  // A page in a language the person reads: Translate… still, From and Into the same until
  // one is changed.
  await go('https://news.example.com/');
  await ready('https://news.example.com', 'en');
  check('an English page is offered nothing: no button', await until(async () => (await tr()) === null) && (await button.count()) === 0);
  await fire('contextMenu', JSON.stringify({ x: 60, y: 60 }));
  await pageMenu.getByRole('menuitem', { name: /^Translate…/ }).click();
  check('Translate… opens on it too, Translate waiting for another language', await until(() => choose.isVisible()) &&
    (await choose.getByRole('button', { name: 'Translate', exact: true }).isDisabled()));
  await choose.getByRole('combobox', { name: 'Into' }).selectOption('ja');
  await choose.getByRole('button', { name: 'Translate', exact: true }).click();
  check('choosing Japanese and Translate translates it from English into Japanese', await until(async () => (await tr())?.into === 'ja' && (await tr())?.from === 'en'), JSON.stringify(await tr()));
  await w.page.keyboard.press('Escape');

  // The site panel's Translate row: on a page offered, Offer · Never.
  await go('https://news.example.jp/second');
  const jp2 = await ready('https://news.example.jp', 'ja');
  await state('offered');
  await ui.getByRole('button', { name: 'Site settings', exact: true }).click();
  const site = ui.getByRole('dialog', { name: 'Site settings for news.example.jp' });
  const row = site.getByRole('radiogroup', { name: 'Translate' });
  check('the site panel has Translate, Offer chosen', await until(() => row.isVisible()) && (await row.getByRole('radio', { name: 'Offer' }).getAttribute('aria-checked')) === 'true');
  const order = await site.locator('.ui-site-row').evaluateAll((rs) => rs.map((r) => r.querySelector('.ui-site-text > span')?.textContent.trim()));
  check('after Pop-ups, before Use HTTP/3', order.indexOf('Translate') === order.indexOf('Pop-ups') + 1 && order.indexOf('Translate') < order.indexOf('Use HTTP/3'), JSON.stringify(order));
  await shot('site-panel');
  await row.getByRole('radio', { name: 'Never' }).click();
  check('Never is kept for the site', await until(async () => (await row.getByRole('radio', { name: 'Never' }).getAttribute('aria-checked')) === 'true'));
  await row.getByRole('radio', { name: 'Offer' }).click();
  await until(async () => (await row.getByRole('radio', { name: 'Offer' }).getAttribute('aria-checked')) === 'true');
  await w.page.keyboard.press('Escape');

  // Always translate Japanese, from the ⋯.
  await button.click();
  await panel.getByRole('button', { name: 'More translate choices' }).click();
  await more.getByRole('menuitem', { name: 'Always translate Japanese' }).click(); // does: translateAlwaysLanguage
  check('Always translate Japanese translates the page at once', await state('translating'));
  await tell(jp2, 'done');
  await state('translated');

  // Never translate French.
  await go('https://news.example.fr/');
  await ready('https://news.example.fr', 'fr');
  await state('offered');
  await button.click();
  await panel.getByRole('button', { name: 'Never translate French' }).click(); // does: translateNeverLanguage
  check('Never translate French quiets it', (await state('quiet')) && (await until(async () => (await button.count()) === 0)));

  // Never translate this site.
  await go('https://news.example.de/');
  await ready('https://news.example.de', 'de');
  await state('offered');
  await button.click();
  await panel.getByRole('button', { name: 'More translate choices' }).click();
  await more.getByRole('menuitem', { name: 'Never translate this site' }).click(); // does: translateNeverSite
  check('Never translate this site quiets it', await state('quiet'));
  await ui.getByRole('button', { name: 'Site settings', exact: true }).click();
  const deRow = ui.getByRole('dialog', { name: 'Site settings for news.example.de' }).getByRole('radiogroup', { name: 'Translate' });
  check('and the site panel says Never', await until(async () => (await deRow.getByRole('radio', { name: 'Never' }).getAttribute('aria-checked')) === 'true'));
  await w.page.keyboard.press('Escape');

  // Spanish fails to download: Failed, and Try again.
  await go('https://news.example.es/');
  await ready('https://news.example.es', 'es');
  await state('offered');
  await button.click();
  await panel.getByRole('button', { name: 'Translate', exact: true }).click();
  check('a language that can\'t be downloaded fails, naming it', (await state('failed')) && (await tr()).failed === 'es', JSON.stringify(await tr()));
  check('the panel says Failed: couldn\'t download Spanish, no line under it when why isn\'t known, Not now and Try again',
    (await until(async () => (await panel.getByRole('heading').innerText()) === "Failed: couldn't download Spanish")) &&
    (await panel.locator('.ui-translate-sub').count()) === 0 && (await panel.getByRole('button', { name: 'Try again' }).isVisible()), await panel.innerText());
  await shot('failed');
  await panel.getByRole('button', { name: 'Try again' }).click();
  check('Try again tries again, and fails again', await state('failed'));
  await panel.getByRole('button', { name: 'Not now' }).click();
  check('Not now forgets the failure', (await state('offered')) && !(await tr()).failed);

  // Settings › Languages.
  await fire('menu', 'app.settings');
  await until(async () => (await regions()).settings !== 0);
  const page = await browser.newPage({ viewport: { width: 1000, height: 760 } });
  const errors = [];
  lib.watch(page, errors);
  await page.goto(`${lib.base}/settings/?tab=${(await regions()).settings}`);
  await page.getByRole('heading', { name: 'Settings' }).waitFor();
  const sends = (t) => page.waitForRequest((r) => r.url().includes('/settings/send') && JSON.parse(r.postData() || '{}').t === t, { timeout: 5000 }).then((r) => JSON.parse(r.postData()), () => null);
  await page.locator('.nav [data-parts~="languages"]').click();
  const langs = page.getByRole('region', { name: 'Languages' });
  check('Languages opens with its line', await until(() => langs.isVisible()) && (await langs.innerText()).includes('Pages are translated on this device: their words never leave it.'));
  const offer = langs.getByRole('switch', { name: 'Offer to translate pages' });
  check('Offer to translate pages is on', (await offer.isChecked()));
  const never = page.locator('[aria-label="Never translate"]');
  const downloaded = page.locator('[aria-label="Downloaded languages"]');
  check('Always translate has Japanese', (await page.locator('[aria-label="Always translate"]').innerText()).includes('Japanese'));
  check('Never translate has French, and news.example.de with Site under it', (await never.innerText()).includes('French') && (await never.locator('[data-site="https://news.example.de"]').innerText()).replace(/\s+/g, ' ').includes('news.example.de Site'), await never.innerText());
  const have = await downloaded.innerText();
  check('Downloaded languages has Japanese, German and French, each with its size', ['Japanese', 'German', 'French'].every((l) => have.includes(l)) && /\d+ MB/.test(have), have);
  await page.screenshot({ path: path.join(lib.out, 'translate-settings.png'), fullPage: true });

  let sent = sends('translateRemove');
  await downloaded.getByRole('button', { name: 'Remove German' }).click(); // does: translateRemove
  check('Remove on a downloaded language asks Go to remove it', JSON.stringify(await sent) === '{"t":"translateRemove","lang":"de"}');
  check('and it goes from the list', await until(async () => !(await downloaded.innerText()).includes('German')));
  sent = sends('translateLanguages');
  await page.getByRole('button', { name: 'Remove Japanese from always translate' }).click(); // does: translateLanguages
  const lists = await sent;
  check('Remove on Always translate sends the lists without it', lists && JSON.stringify(lists.always) === '[]' && JSON.stringify(lists.never) === '["fr"]', JSON.stringify(lists));
  sent = sends('translateLanguages');
  await langs.getByRole('combobox', { name: 'Add a language you read' }).selectOption('fr');
  const added = await sent;
  check('Add… adds a language you read', added && added.read.includes('fr'), JSON.stringify(added));
  check('and it shows as a chip with its ×', await until(() => langs.getByRole('button', { name: 'Remove French from languages you read' }).isVisible()));
  sent = sends('setPref');
  await langs.getByRole('combobox', { name: 'Translate into' }).selectOption('de');
  check('Translate into sets the pref', JSON.stringify(await sent) === '{"t":"setPref","name":"translateInto","value":"de"}');
  sent = sends('forgetSiteSetting');
  await page.getByRole('button', { name: 'Remove news.example.de from never translate' }).click();
  check('Remove on a site forgets its Translate', JSON.stringify(await sent) === '{"t":"forgetSiteSetting","origin":"https://news.example.de","kind":"translate"}');
  sent = sends('setPref');
  await offer.click();
  check('the switch turns the offer off', JSON.stringify(await sent) === '{"t":"setPref","name":"translateOffer","value":"false"}');
  check('no errors in the settings page', errors.length === 0, errors.join(' | '));

  check('no errors in the window', w.errors.length === 0, w.errors.join(' | '));
  await browser.close();
  await lib.done();
})();
