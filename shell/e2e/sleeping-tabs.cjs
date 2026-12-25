// Sleeping tabs and the task manager (docs/sleeping-tabs.md), in Standard and Curve: Put Tab to
// Sleep in a tab's menu, the grey icon and what a screen reader hears, waking on a press, the
// question when something typed would be lost; the page with the total, its rows and what they do;
// and the setting. Pictures, light and dark, go to build/e2e/sleeping-tabs-*.png.
// Run: node shell/e2e/sleeping-tabs.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, fire, regions, settle, until } = lib;

const post = (body) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(body) });
const icon = (colour) => `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" rx="4" fill="${colour}"/></svg>`)}`;
const MB = 2 ** 20;

async function shots(page, what) {
  for (const scheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: scheme });
    await settle(page);
    await page.screenshot({ path: path.join(lib.out, `sleeping-tabs-${what}-${scheme}.png`) });
  }
  await page.emulateMedia({ colorScheme: 'light' });
}

// Opens a site in a tab of its own, with an icon, and gives its id once it has loaded.
async function open(url, colour) {
  await post({ t: 'newTab', text: url });
  let tab;
  await until(async () => (tab = (await regions()).tabs.find((t) => t.url === url)) && !tab.loading);
  await fire('favicon', icon(colour), { tab: tab.id });
  return tab.id;
}

const tabOf = async (id) => (await regions()).tabs.find((t) => t.id === id);

async function shell(browser, id) {
  fs.rmSync(path.join(lib.profile, 'pins.json'), { force: true }); // The other shell's pin.
  await lib.start([`-use=${id}`]);
  const w = await lib.openWindow(browser);
  await until(async () => (await regions()).shell === id);
  await post({ t: 'setPref', name: 'tabLayout', value: 'vertical' });
  const budget = await open('https://budget.example/', '#4338ca');
  const recipes = await open('https://recipes.example/', '#c2410c');
  const weather = await open('https://weather.example/', '#0e7490');
  const row = (tab) => w.ui.locator(`[data-tab="${tab}"]`).first();
  const menu = async (tab) => {
    await row(tab).click({ button: 'right' });
    return w.ui.getByRole('menuitem', { name: 'Put Tab to Sleep' });
  };

  let item = await menu(weather);
  await until(() => w.ui.getByRole('menuitem', { name: 'Duplicate Tab' }).isVisible());
  check(`${id}: the tab on screen has no Put Tab to Sleep`, (await item.count()) === 0);
  await w.page.keyboard.press('Escape');

  item = await menu(recipes);
  await item.click();
  check(`${id}: Put Tab to Sleep in another's menu puts it to sleep`, await until(async () => (await tabOf(recipes)).asleep), JSON.stringify(await tabOf(recipes)));
  const grey = () => row(recipes).locator('img').first().evaluate((el) => getComputedStyle(el).filter);
  check(`${id}: its icon goes grey`, await until(async () => (await grey()).includes('grayscale(1)')), await grey());
  check(`${id}: and an awake one's doesn't`, (await row(budget).locator('img').first().evaluate((el) => getComputedStyle(el).filter)) === 'none');
  check(`${id}: a screen reader hears that it sleeps`, ((await row(recipes).getAttribute('aria-label')) || '').endsWith(', sleeping'), await row(recipes).getAttribute('aria-label'));
  check(`${id}: and its tip says so`, ((await row(recipes).getAttribute('title')) || '').endsWith('\nSleeping'), await row(recipes).getAttribute('title'));
  item = await menu(recipes);
  await until(() => w.ui.getByRole('menuitem', { name: 'Duplicate Tab' }).isVisible());
  check(`${id}: a sleeping tab isn't offered it again`, (await item.count()) === 0);
  await w.page.keyboard.press('Escape');
  await shots(w.page, `${id}-list`);

  await row(recipes).click();
  check(`${id}: a press wakes it`, await until(async () => !(await tabOf(recipes)).asleep && (await regions()).active === recipes), JSON.stringify(await tabOf(recipes)));

  // Something typed there: asked first.
  await fire('awake', 'typed', { tab: budget });
  await (await menu(budget)).click();
  const question = w.ui.getByRole('alertdialog', { name: / to sleep\?$/ });
  check(`${id}: with something typed it asks first, and says what is lost`, await until(async () => (await question.isVisible()) && (await question.innerText()).includes('What you typed there will be lost.')));
  await shots(w.page, `${id}-question`);
  await question.getByRole('button', { name: 'Cancel' }).click();
  check(`${id}: Cancel leaves it awake`, await until(async () => (await question.count()) === 0) && !(await tabOf(budget)).asleep);
  await (await menu(budget)).click();
  await question.getByRole('button', { name: 'Put to sleep' }).click();
  check(`${id}: Put to sleep does it`, await until(async () => (await tabOf(budget)).asleep), JSON.stringify(await tabOf(budget)));

  await taskManager(w, id, { budget, recipes, weather });

  // Pinned and in a folder, a tab sleeps too: its icon keeps its colour, and a press wakes that tab.
  await post({ t: 'pinTab', id: recipes });
  await until(async () => (await tabOf(recipes)).pin);
  await post({ t: 'newPinFolder', pin: (await tabOf(recipes)).pin });
  check(`${id}: a pinned tab is in a folder`, await until(async () => (await w.ui.locator('[data-pin-folder]').count()) === 1 && (await row(recipes).isVisible())));
  await post({ t: 'sleepTab', id: recipes });
  check(`${id}: and goes to sleep there`, await until(async () => (await tabOf(recipes)).asleep), JSON.stringify(await tabOf(recipes)));
  await settle(w.page);
  check(`${id}: its icon keeps its colour`, (await grey()) === 'none', await grey());
  await shots(w.page, `${id}-pinned`);
  await row(recipes).click();
  check(`${id}: a press on the pin wakes it`, await until(async () => !(await tabOf(recipes)).asleep && (await regions()).active === recipes), JSON.stringify(await tabOf(recipes)));

  check(`${id}: no errors in the page`, w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await lib.stop();
}

// The page, from what the engine says of its processes: Budget asleep, Recipes and Weather in one
// process, two more tabs of their own, and a player two tabs embed.
async function taskManager(w, id, { budget, recipes, weather }) {
  const photos = await open('https://photos.example/', '#15803d');
  const library = await open('https://library.example/', '#7e22ce');
  await fire('awake', 'playing', { tab: photos });
  const tabProcess = (mb, tabs) => ({ Kind: 'renderer', Bytes: mb * MB, Tabs: tabs, Pages: tabs });
  const processes = (photosMB) => [
    { Kind: 'browser', Bytes: 150 * MB }, { Kind: 'gpu', Bytes: 180 * MB }, { Kind: 'network', Bytes: 40 * MB },
    tabProcess(photosMB, [photos]), tabProcess(380, [recipes, weather]), tabProcess(140, [library]),
    { Kind: 'renderer', Bytes: 90 * MB, Tabs: [photos, library], Pages: [], Sites: ['player.example'] },
  ];
  const says = (mb) => fire('memory', JSON.stringify({ Computer: 16 * 1024 * MB, Processes: processes(mb) }));
  await says(610);
  await fire('menu', 'tasks.show');
  const page = w.page.frameLocator('iframe.our-page[data-page="tasks"]');
  const text = () => page.locator('main').innerText().catch((e) => e.message.split('\n')[0]);
  check(`${id}: Task Manager opens with the total`, await until(async () => (await text()).includes('1.6 GB')), await text());
  check(`${id}: and says what it counts`, (await text()).includes("Project B's memory, of this Mac's 16 GB."), await text());
  const list = page.getByRole('list', { name: 'Tabs' });
  const order = () => list.getByRole('listitem').evaluateAll((l) => l.map((li) => li.innerText.replace(/\s+/g, ' ').trim()));
  const said = await order();
  check(`${id}: the biggest first, the shared together, the embedded site its own, the sleeping last`,
    /610 MB/.test(said[0]) && /^2 tabs that share their memory 380 MB/.test(said[1]) && /140 MB/.test(said[4]) &&
    /inside 2 tabs.*90 MB/.test(said[5]) && /Sleeping$/.test(said[6]) && said.length === 7, JSON.stringify(said));
  check(`${id}: a tab that plays says why it stays awake`, said[0].includes('Playing, so it stays awake'), said[0]);
  await page.locator('.total').hover(); // A row pointed at has its buttons in the bar's place.
  const bars = await list.locator('.meter i').evaluateAll((l) => l.map((i) => Math.round((i.offsetWidth / i.parentElement.offsetWidth) * 100)));
  check(`${id}: a tab's bar is measured against the biggest tab's`, bars[0] === 100 && Math.abs(bars[1] - 62) <= 1, JSON.stringify(bars));
  await shots(w.page, `${id}-tasks`);

  // The order holds while the pointer is over the list.
  const libraryRow = list.getByRole('listitem').nth(4);
  await libraryRow.hover();
  check(`${id}: pointing at a tab offers Sleep and close`, await until(async () => (await libraryRow.getByRole('button', { name: /^Put .* to sleep$/ }).isVisible()) && (await libraryRow.getByRole('button', { name: /^Close / }).isVisible())));
  await shots(w.page, `${id}-tasks-hover`);
  await says(100);
  check(`${id}: a new reading comes by itself, and nothing moves under the pointer`, await until(async () => /100 MB/.test((await order())[0]), 9000), JSON.stringify(await order()));
  await page.locator('.total').hover();
  check(`${id}: until it leaves`, await until(async () => /380 MB/.test((await order())[0])), JSON.stringify(await order()));

  const own = page.getByRole('button', { name: /^Project B itself/ });
  await own.click();
  check(`${id}: Project B itself opens to its parts`, await until(async () => {
    const parts = await page.getByRole('list', { name: 'Project B itself' }).innerText().catch(() => '');
    return parts.includes('Graphics') && parts.includes('Browser') && parts.includes('Network');
  }));
  check(`${id}: with no bar of its own, and a word on why Graphics moves`, (await own.locator('.meter').count()) === 0 && (await page.getByRole('listitem').filter({ hasText: 'Graphics' }).innerText()).includes('macOS can take part of this back, so it goes up and down.'));
  await shots(w.page, `${id}-tasks-own`);

  const rowOf = (host) => list.getByRole('listitem', { name: new RegExp(`^Mock ${host}`) });
  await rowOf('library.example').hover();
  await rowOf('library.example').getByRole('button', { name: /^Put .* to sleep$/ }).click();
  check(`${id}: Sleep there puts a tab to sleep`, await until(async () => (await tabOf(library)).asleep), JSON.stringify(await tabOf(library)));
  await rowOf('budget.example').hover();
  await rowOf('budget.example').getByRole('button', { name: /^Close / }).click();
  check(`${id}: its × closes a tab`, await until(async () => !(await tabOf(budget))));
  await rowOf('photos.example').getByRole('button').first().click();
  check(`${id}: and a press goes to it`, await until(async () => (await regions()).active === photos));
}

// The setting, in Start and search.
async function setting(browser) {
  await lib.start();
  const w = await lib.openWindow(browser);
  await fire('menu', 'app.settings');
  const choice = w.settings.getByRole('combobox', { name: 'Sleeping tabs' });
  const section = () => w.settings.getByRole('link', { name: 'Start and search' }).or(w.settings.getByRole('button', { name: 'Start and search' })).first().click();
  await section();
  check('Settings has Sleeping tabs, after 2 hours', await until(async () => (await choice.inputValue()) === '120'));
  check('with Never among its choices', (await choice.locator('option').allInnerTexts()).join() === 'After 30 minutes,After 1 hour,After 2 hours,After 6 hours,Never');
  await choice.scrollIntoViewIfNeeded();
  await shots(w.page, 'setting');
  await choice.selectOption('0');
  await w.page.reload();
  await section();
  check('and keeps what is chosen', await until(async () => (await choice.inputValue()) === '0'), await choice.inputValue().catch((e) => e.message.split('\n')[0]));
  await w.page.close();
  await lib.stop();
}

(async () => {
  const browser = await chromium.launch();
  await shell(browser, 'pbshell');
  await shell(browser, 'arshell');
  await setting(browser);
  await browser.close();
  await lib.done();
})();
