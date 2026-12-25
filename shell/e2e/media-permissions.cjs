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
    await page.waitForTimeout(400); // A sheet slides up.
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

// A site asking for the person's location, (docs/location.md): the question, the OS's
// no to the app, Location off for the whole Mac or phone, and the site panel's row.
async function location(browser, id, os) {
  const phone = os === 'Android';
  fs.rmSync(path.join(lib.profile, 'sites.json'), { force: true });
  await lib.start([`-use=${id}`, ...(phone ? ['-platform=android'] : [])]);
  const w = await lib.openWindow(browser, { viewport: phone ? { width: 412, height: 915 } : { width: 1100, height: 700 }, hasTouch: phone });
  await until(async () => (await regions()).active);
  const tab = (await regions()).active;
  await fire('navigate', 'https://maps.example/near', { tab });
  await until(async () => {
    const t = (await regions()).tabs.find((x) => x.id === tab);
    return t?.url === 'https://maps.example/near' && !t.loading;
  });
  const answers = async () => JSON.stringify((await regions()).permissions.map((p) => p.statuses));
  await fire('permission', 'geolocation', { tab });
  const site = w.ui.getByRole('dialog', { name: 'maps.example wants to use your location' });
  check(`${id}: a site asks for the location, with the camera's three answers`,
    (await until(() => site.isVisible())) &&
      JSON.stringify(await site.getByRole('button').allInnerTexts()) === '["Block","Always allow","Allow this time"]');
  await shots(w.page, `${id}-location-question`);
  await site.getByRole('button', { name: 'Always allow', exact: true }).click();
  check(`${id}: allowed by the site and ${os}, the page has it`, await until(async () => (await answers()) === '[[1]]'), await answers());

  for (const [what, fired, title, line, note] of [
    ['refused', 'refuse geolocation', `${os} hasn't let Project B use your location`,
      `So maps.example can't use it, though you've allowed it. ${phone ? "Turn it on in Project B's app settings." : 'Turn on Project B in System Settings › Privacy & Security › Location Services.'}`,
      `Turned off for Project B in ${phone ? 'Android settings' : 'System Settings'}`],
    ['off', 'off geolocation', `Location is off on this ${phone ? 'phone' : 'Mac'}`,
      `So maps.example can't use it, though you've allowed it. ${phone ? "Turn it on in Android's settings." : 'Turn on Location Services in System Settings › Privacy & Security.'}`,
      `Turned off in ${phone ? 'Android settings' : 'System Settings'}`],
  ]) {
    // Not now is kept for the page, so each asks on a page of its own.
    await fire('navigate', `https://maps.example/${what}`, { tab });
    await until(async () => {
      const t = (await regions()).tabs.find((x) => x.id === tab);
      return t?.url === `https://maps.example/${what}` && !t.loading;
    });
    await fire('mediaOS', fired);
    const before = JSON.parse(await answers()).length;
    await fire('permission', 'geolocation', { tab });
    const card = w.ui.getByRole('dialog', { name: title });
    check(`${id}: ${what}, ${os}'s no in its words`, (await until(() => card.isVisible())) && (await card.innerText()).includes(line));
    await shots(w.page, `${id}-location-${what}`);
    await card.getByRole('button', { name: 'Not now' }).click();
    check(`${id}: ${what}, Not now denies the page`, await until(async () => JSON.stringify(JSON.parse(await answers())[before]) === '[2]'), await answers());
    // Curve has no site panel (docs/shells.md).
    if (id === 'arshell') continue;
    await w.ui.getByRole('button', { name: 'Site settings', exact: true }).click();
    const row = w.ui.locator(phone ? '.permissions .row' : '.ui-site-row').filter({ has: w.ui.getByText('Location', { exact: true }) });
    check(`${id}: ${what}, the site panel's row says so`, (await until(() => row.isVisible())) && (await row.innerText()).includes(note), await row.allInnerTexts().then(String));
    await shots(w.page, `${id}-location-${what}-panel`);
    await w.page.keyboard.press('Escape');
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
  await location(browser, 'pbshell', 'macOS');
  await location(browser, 'arshell', 'macOS');
  await location(browser, 'mwshell', 'Android');
  await browser.close();
  await lib.done();
})();
