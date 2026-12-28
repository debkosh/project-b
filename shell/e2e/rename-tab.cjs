// Renaming a tab, on the mock: Rename Tab… asks in the dialog of a page's prompt in every desktop
// shell, over the page in front; Standard's and Curve's tab menus have Rename… for any tab, and
// one behind keeps its place there; on the phone Rename is the first row of a card's menu. The
// name stands where the title did, and an empty one gives the title back.
// Run: node shell/e2e/rename-tab.cjs [shell ...]; SHOTS=dir keeps pictures.

const { chromium } = require('playwright');
const lib = require('./lib.cjs');

const { check, regions, until } = lib;
const shells = process.argv.slice(2).length ? process.argv.slice(2) : ['pbshell', 'fxshell', 'tmshell', 'arshell', 'mnshell', 'mwshell'];
const post = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });
const shot = (page, name) => process.env.SHOTS && page.screenshot({ path: `${process.env.SHOTS}/rename-${name}.png` });

async function open(url) {
  await post({ t: 'newTab', text: url });
  let tab;
  await until(async () => (tab = (await regions()).tabs.find((t) => t.url === url)) && !tab.loading && !!tab.title);
  return tab;
}

async function inShell(browser, id) {
  const phone = id === 'mwshell';
  await lib.start([`-use=${id}`]);
  const { page, ui, errors } = await lib.openWindow(browser, phone ? { viewport: { width: 412, height: 915 }, hasTouch: true } : {});
  await until(async () => (await regions()).shell === id);
  const behind = await open('https://rota.example/');
  const front = await open('https://news.example/');
  const is = (what, ok, detail) => check(`${id}: ${what}`, ok, detail);
  const says = (text) => until(async () => (await ui.locator('body').innerText()).includes(text), 3000);

  if (phone) {
    const card = ui.locator(`.switcher [data-tab="${behind.id}"]`).first();
    const menu = ui.getByRole('dialog', { name: 'Tab', exact: true });
    const field = ui.getByRole('textbox', { name: 'Rename' });
    const rename = async (name, as) => {
      await until(() => card.isVisible());
      await card.click({ button: 'right' });
      await until(() => menu.isVisible());
      is('Rename is the first row of a card\'s menu', (await menu.getByRole('menuitem').first().innerText()).trim() === 'Rename');
      if (as) await shot(page, `${id}-menu`);
      await menu.getByRole('menuitem', { name: 'Rename' }).tap();
      await until(() => field.isVisible());
      is('the field has the name now, all of it chosen', await until(() => field.evaluate((el) => el === document.activeElement && !!el.value && el.selectionEnd - el.selectionStart === el.value.length)));
      await field.fill('');
      is('empty, it shows the page\'s own title', (await field.getAttribute('placeholder')) === behind.title, await field.getAttribute('placeholder'));
      if (as) await shot(page, `${id}-field`);
      await field.fill(name);
      await field.press('Enter');
    };
    await ui.getByRole('button', { name: 'Tabs', exact: true }).tap();
    await rename('Night rota', true);
    is('the card has the new name', await until(async () => (await card.isVisible()) && (await card.innerText()).includes('Night rota')));
    await shot(page, `${id}-named`);
    await rename('');
    is('an empty name gives the title back', await until(async () => (await card.isVisible()) && (await card.innerText()).includes(behind.title)));
  } else {
    const card = ui.getByRole('alertdialog', { name: 'Rename tab' });
    const field = card.getByRole('textbox');
    const answer = async (tab, name, as) => {
      await card.waitFor();
      is('the dialog\'s field has the name now, all of it chosen', await until(() => field.evaluate((el) => document.hasFocus() && el === document.activeElement && !!el.value && el.selectionEnd - el.selectionStart === el.value.length)));
      if (as) await shot(page, as);
      await field.fill(name);
      await page.keyboard.press('Enter');
      is('Enter answers it', await until(async () => (await card.count()) === 0));
      is('and the tab in front stays there', (await regions()).active === front.id);
    };
    await post({ t: 'run', text: 'tab.rename' });
    await answer(front, 'Morning paper', `${id}-dialog`);
    is('the tab has the new name', await says('Morning paper'));
    // Its strip calls a tab by its site, and its pane by its title.
    if (id === 'tmshell') is('and so does the strip', (await ui.locator('body').innerText()).split('Morning paper').length === 3);
    await post({ t: 'run', text: 'tab.rename' });
    await card.waitFor();
    await field.fill('Not this');
    await page.keyboard.press('Escape');
    is('Escape changes nothing', (await until(async () => (await card.count()) === 0)) && !(await says('Not this')) && (await says('Morning paper')));
    await post({ t: 'run', text: 'tab.rename' });
    await answer(front, '');
    is('an empty name gives the title back', await says(front.title));

    if (['pbshell', 'arshell'].includes(id)) {
      for (const layout of id === 'pbshell' ? ['vertical', 'horizontal'] : ['vertical']) {
        await post({ t: 'setPref', name: 'tabLayout', value: layout });
        const row = ui.locator(`[data-tab="${behind.id}"]`).first();
        await until(() => row.isVisible());
        for (const name of ['Night rota', '']) {
          await row.click({ button: 'right' });
          const item = ui.getByRole('menuitem', { name: /^Rename…/ });
          await item.waitFor();
          if (name) await shot(page, `${id}-${layout}-menu`);
          await item.click();
          await answer(behind, name, name && `${id}-${layout}-dialog`);
          is(`${layout}: ${name ? 'a tab behind has its new name' : 'and its title back'}`, await until(async () => (await row.innerText()).includes(name || behind.title)), await row.innerText());
          if (name) await shot(page, `${id}-${layout}-named`);
        }
      }
    }
  }
  is('no error in the console', errors.length === 0, JSON.stringify(errors));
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
