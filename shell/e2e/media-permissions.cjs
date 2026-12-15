// A page's camera and microphone when the OS refuses what the site is allowed
// (docs/media-permissions.md), on the mock: the site's question, then the OS's no as the
// prompt's state in the OS's words, Open settings and Not now, and the site panel's line, in
// Standard and Curve (the mock playing macOS) and Mobile (playing Android), with pictures of
// each for ux.

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');

const { check, fire, regions, settle, until } = lib;

async function shots(page, what) {
  for (const scheme of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: scheme });
    await settle(page);
    await page.screenshot({ path: path.join(lib.out, `media-permissions-${what}-${scheme}.png`) });
  }
  await page.emulateMedia({ colorScheme: 'light' });
}

// The checks in one shell: os is the OS's name in its words.
async function inShell(browser, id, os, viewport, hasTouch) {
  // Each shell meets the site as a new profile does: what the one before allowed would
  // answer its question with no prompt.
  fs.rmSync(path.join(lib.profile, 'sites.json'), { force: true });
  await lib.start([`-use=${id}`, ...(os === 'Android' ? ['-platform=android'] : [])]);
  const w = await lib.openWindow(browser, { viewport, hasTouch });
  await until(async () => (await regions()).active);
  const tab = (await regions()).active;
  await fire('navigate', 'https://meet.example/call', { tab });
  await until(async () => {
    const t = (await regions()).tabs.find((x) => x.id === tab);
    return t?.url === 'https://meet.example/call' && !t.loading;
  });
  await fire('permission', 'camera,microphone', { tab });
  const site = w.ui.getByRole('dialog', { name: 'meet.example wants to use your camera and microphone' });
  check(`${id}: the site's question`, await until(() => site.isVisible()));
  await shots(w.page, `${id}-question`);
  await site.getByRole('button', { name: 'Always allow', exact: true }).click();
  await until(async () => (await regions()).permissions.length === 1);

  await fire('mediaOS', 'refuse camera microphone');
  await fire('permission', 'camera,microphone', { tab });
  const title = `${os} hasn't let Project B use your camera and microphone`;
  const card = w.ui.getByRole('dialog', { name: title });
  check(`${id}: the OS's no, in its words, with Open settings and Not now`,
    (await until(() => card.isVisible())) &&
      (await card.getByRole('button', { name: 'Open settings' }).count()) === 1 &&
      (await card.getByRole('button', { name: 'Not now' }).count()) === 1);
  const line = os === 'Android'
    ? "So meet.example can't use them, though you've allowed them. Turn them on in Project B's app settings."
    : "So meet.example can't use them, though you've allowed them. Turn on Project B in System Settings › Privacy & Security › Camera and Microphone.";
  check(`${id}: and the line saying why`, (await card.innerText()).includes(line), await card.innerText());
  await shots(w.page, `${id}-os`);
  await card.getByRole('button', { name: 'Not now' }).click();
  check(`${id}: Not now denies the page`, await until(async () => JSON.stringify((await regions()).permissions[1]?.statuses) === '[2,2]'));
  // Notifications on a phone, whose own permission the OS keeps too (docs/daily-driver.md,
  // Notifications); the mock Mac's are the app's own.
  if (os === 'Android') {
    await fire('permission', 'notifications', { tab });
    await w.ui.getByRole('dialog', { name: 'meet.example wants to show notifications' }).getByRole('button', { name: 'Allow', exact: true }).click();
    check(`${id}: notifications, allowed by the site and the OS`, await until(async () => JSON.stringify((await regions()).permissions[2]?.statuses) === '[1]'),
      JSON.stringify((await regions()).permissions));
    await fire('mediaOS', 'refuse notifications');
    await fire('permission', 'notifications', { tab });
    const off = w.ui.getByRole('dialog', { name: "Android hasn't let Project B show notifications" });
    const why = "So meet.example can't show them, though you've allowed it to. Turn them on in Project B's app settings.";
    check(`${id}: refused by the OS, its words say so`, (await until(() => off.isVisible())) && (await off.innerText()).includes(why));
    await shots(w.page, `${id}-os-notifications`);
    await off.getByRole('button', { name: 'Not now' }).click();
    check(`${id}: and Not now denies the page`, await until(async () => JSON.stringify((await regions()).permissions[3]?.statuses) === '[2]'));
    await w.ui.getByRole('button', { name: 'Site settings', exact: true }).click();
    const sheet = w.ui.getByRole('dialog', { name: /^Site settings for / });
    const row = sheet.locator('.permissions .row').filter({ hasText: 'Notifications' });
    check(`${id}: the site sheet's row says Android turned them off, with Open settings`,
      (await until(() => row.isVisible())) && (await row.innerText()).includes('Turned off for Project B in Android settings') &&
        (await row.getByRole('button', { name: 'Open settings' }).count()) === 1);
    await row.scrollIntoViewIfNeeded();
    await shots(w.page, `${id}-site-notifications`);
  }
  check('no errors in the page', w.errors.length === 0, w.errors.join(' | '));
  await w.page.close();
  await lib.stop();
}

(async () => {
  const browser = await chromium.launch();
  await inShell(browser, 'pbshell', 'macOS', { width: 1100, height: 700 }, false);
  await inShell(browser, 'arshell', 'macOS', { width: 1100, height: 700 }, false);
  await inShell(browser, 'mwshell', 'Android', { width: 412, height: 915 }, true);
  await browser.close();
  await lib.done();
})();
