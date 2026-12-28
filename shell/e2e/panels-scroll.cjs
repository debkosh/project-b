// A panel hung from a button stays inside the window and scrolls: in every web shell, with 13
// logins saved for the site, 14 extensions, 14 downloads and 14 workspaces, in a window 700 high
// and in one of 400, each panel's foot is above the window's, a wheel over it reaches its last row,
// and so does the keyboard. The panels whose last row is a way to the rest, Manage passwords and Manage
// extensions, keep that row and their title in place and scroll only the list between.
// Run: node shell/e2e/panels-scroll.cjs   (from the repo root, after `npm run build` in shell/)
// SHELLS="fxshell mnshell" runs those alone. Pictures go to build/e2e/panels-scroll-*.png.

const { chromium } = require('playwright');
const fs = require('fs');
const os = require('os');
const path = require('path');
const lib = require('./lib.cjs');
const { fire, regions, settle, until } = lib;

const site = 'https://shop.example.com/account/sign-in';
const passwords = { name: 'saved passwords', opener: (ui) => ui.locator('[data-site-passwords-key]'), panel: '.ui-site-passwords', title: 'h2', foot: '.ui-site-passwords-manage', row: '.ui-site-passwords-row', button: 'button >> nth=-1' };
const extensions = { name: 'extensions', opener: (ui) => ui.getByRole('button', { name: 'Extensions', exact: true }), panel: '.pbx-menu', foot: '.pbx-manage', row: '.pbx-row, .row', button: 'button >> nth=-1' };
const downloads = { name: 'downloads', opener: (ui) => ui.getByRole('button', { name: 'Downloads', exact: true }), panel: '[role=dialog][aria-label=Downloads]', row: 'li', button: 'button >> nth=-1' };
const sitePanel = { name: 'site settings', opener: (ui) => ui.getByRole('button', { name: /Site settings$/ }), panel: '.ui-site-panel', row: 'button', button: null };
const star = { name: 'bookmark', opener: (ui) => ui.locator('[data-bookmark-star]'), panel: '.ui-bookmark-panel', row: 'button', button: null };
const workspaces = { name: 'workspaces', opener: (ui) => ui.getByRole('button', { name: /^Workspace: / }), panel: '[role=menu][aria-label=Workspaces]', row: 'button', button: null };
const shells = {
  pbshell: [passwords, extensions, downloads, sitePanel, star, workspaces],
  fxshell: [
    passwords, extensions, downloads, sitePanel,
    { name: 'menu', opener: (ui) => ui.getByRole('button', { name: 'Menu', exact: true }), panel: '[role=menu][aria-label=Menu]', row: 'button', button: null },
    { name: 'all tabs', opener: (ui) => ui.getByRole('button', { name: /all tabs/i }), panel: '[role=group][aria-label="All tabs"]', row: 'button', button: null },
  ],
  tmshell: [passwords, extensions, downloads],
  arshell: [passwords, extensions, downloads],
  mnshell: [passwords, extensions, downloads],
  mwshell: [
    {
      ...passwords, panel: '[role=dialog][aria-label^="Passwords for"]', foot: null, title: null, row: '.row',
      open: async (ui) => {
        await ui.getByRole('button', { name: 'Site settings', exact: true }).click();
        await ui.getByRole('dialog', { name: /^Site settings for / }).getByRole('button', { name: /^Passwords/ }).click();
      },
    },
    {
      ...extensions, panel: '[role=dialog][aria-label=Extensions]', foot: null,
      open: async (ui) => {
        await ui.getByRole('button', { name: 'Menu', exact: true }).click();
        await ui.getByRole('menuitem', { name: 'Extensions', exact: true }).click();
      },
    },
  ],
};

// Whether all of an element shows: inside the window and whatever clips it.
const shows = (el) => el.evaluate((el) => {
  const r = el.getBoundingClientRect();
  let [top, bottom] = [Math.max(r.top, 0), Math.min(r.bottom, innerHeight)];
  for (let p = el.parentElement; p; p = p.parentElement) {
    if (getComputedStyle(p).overflowY === 'visible') continue;
    const box = p.getBoundingClientRect();
    [top, bottom] = [Math.max(top, box.top), Math.min(bottom, box.bottom)];
  }
  return r.height > 0 && bottom - top > r.height - 1;
});

(async () => {
  const made = fs.mkdtempSync(path.join(os.tmpdir(), 'panels-scroll-'));
  const names = Array.from({ length: 14 }, (_, i) => `Example extension ${i + 1}`);
  for (const [i, name] of names.entries()) {
    fs.mkdirSync(path.join(made, String(i)));
    fs.writeFileSync(path.join(made, String(i), 'manifest.json'), JSON.stringify({ manifest_version: 3, name, version: '1.0', action: {} }));
  }
  const browser = await chromium.launch();
  for (const shell of (process.env.SHELLS || Object.keys(shells).join(' ')).split(' ')) {
    const phone = shell === 'mwshell';
    await lib.start([`-use=${shell}`]);
    const send = (msg) => fetch(`${lib.base}/shell/send`, { method: 'POST', body: JSON.stringify(msg) });
    await fire('logins', JSON.stringify(Array.from({ length: 13 }, (_, i) => ({ Origin: 'https://shop.example.com', Username: `user${i + 1}@example.org`, Password: `made-up-${i}` }))));
    for (const i of names.keys()) await fetch(`${lib.base}/mock/extensions/fire`, { method: 'POST', body: new URLSearchParams({ kind: 'load', extension: '', value: path.join(made, String(i)) }) });
    if (shell === 'pbshell') for (let i = 1; i < 14; i++) await send({ t: 'createWorkspace', text: `Workspace ${i}`, color: '#d03434' });
    const w = await lib.openWindow(browser, { viewport: phone ? { width: 360, height: 700 } : undefined, hasTouch: phone });
    await until(async () => (await regions()).shell === shell);
    if (shell === 'fxshell') for (let i = 0; i < 20; i++) await send({ t: 'newTab', text: `https://tab${i}.example.net/` });
    await send({ t: 'navigate', text: site });
    await until(async () => { const r = await regions(); return r.tabs.find((t) => t.id === r.active)?.url === site; });
    if (!phone) {
      const { active: tab } = await regions();
      for (let i = 0; i < 14; i++) await fire('download', `https://example.com/files/${shell}-${i + 1}.zip`, { tab });
    }
    await w.ui.locator('body').evaluate(() => document.activeElement?.blur());

    for (const [height, layout] of [[700], [400], ...(shell === 'pbshell' ? [[400, 'horizontal']] : [])]) {
      if (layout) await send({ t: 'setPref', name: 'tabLayout', value: layout });
      await w.page.setViewportSize({ width: phone ? 360 : 1100, height });
      await settle(w.page);
      for (const p of shells[shell]) {
        const is = (what, ok, detail) => lib.check(`${shell}${layout ? ', tabs on top' : ''}, ${height} high, ${p.name}: ${what}`, ok, detail);
        const panel = w.ui.locator(p.panel);
        if (p.open) await p.open(w.ui);
        else await p.opener(w.ui).click();
        if (!is('it opens', await until(async () => (await panel.count()) === 1 && (await panel.evaluate((el) => el.getAnimations({ subtree: true }).length === 0))))) continue;
        await settle(w.page);
        const box = await panel.evaluate((el) => { const r = el.getBoundingClientRect(); return { top: r.top, bottom: r.bottom, window: innerHeight }; });
        is('it is inside the window', box.top >= 0 && box.bottom <= box.window, JSON.stringify(box));
        await w.page.screenshot({ path: path.join(lib.out, `panels-scroll-${shell}-${p.name.replace(' ', '-')}-${height}${layout ? '-top' : ''}.png`) });
        const last = panel.locator(p.row).last();
        const fixed = [p.title, p.foot].filter(Boolean).map((sel) => panel.locator(sel));
        const still = async () => (await Promise.all(fixed.map(shows))).every(Boolean);
        if (fixed.length) is('its title and its last button show as it opens', await still());
        const at = await panel.boundingBox();
        await w.page.mouse.move(at.x + at.width / 2, Math.min(at.y + at.height / 2, height - 20));
        await w.page.mouse.wheel(0, 5000);
        is('a wheel over it reaches its last row', await until(() => shows(last), 1500));
        if (fixed.length) is('and they still show then', await still());
        await w.page.mouse.wheel(0, -5000);
        await settle(w.page);
        const button = p.button ? last.locator(p.button) : last;
        await button.focus();
        is('the keyboard on its last row brings it into view', await until(() => shows(button), 1500));
        for (let i = 0; i < 3 && (await panel.count()); i++) {
          await w.page.keyboard.press('Escape');
          await until(async () => (await panel.count()) === 0, 600);
        }
        if (await panel.count()) await p.opener(w.ui).click();
      }
    }
    lib.check(`${shell}: no errors`, w.errors.length === 0, w.errors.join('; '));
    await w.page.close();
    await lib.stop();
  }
  fs.rmSync(made, { recursive: true, force: true });
  await browser.close();
  await lib.start();
  await lib.done();
})();
