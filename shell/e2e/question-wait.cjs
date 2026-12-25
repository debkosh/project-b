// A question takes no press in its first half second (sdk/question.js), on the mock, in every
// shell: a site's request, whose moment the page chooses. An early press of the mouse does
// nothing, starts the half second again and shows no button pressed; one held until after it
// does nothing either; the first press after it answers. The next request, drawn in the same
// place at once, has a half second of its own. Enter too early does nothing, is said once the
// time is up, and Enter again answers. Escape works at once. One that lay under a page's message
// waits anew once the message closes.
// Run: node shell/e2e/question-wait.cjs [shell ...]

const { chromium } = require('playwright');
const lib = require('./lib.cjs');

const { check, fire, regions, until } = lib;
const shells = process.argv.slice(2).length ? process.argv.slice(2) : ['pbshell', 'fxshell', 'arshell', 'mnshell', 'tmshell', 'mwshell'];

// Each part of each shell has a site of its own: they share a profile, which keeps the answers.
let site = 0;

async function inShell(browser, id) {
  const phone = id === 'mwshell';
  await lib.start([`-use=${id}`, ...(phone ? ['-platform=android'] : [])]);
  const w = await lib.openWindow(browser, phone ? { viewport: { width: 412, height: 915 }, hasTouch: true } : {});
  const { page, ui } = w;
  await until(async () => (await regions()).active && (await regions()).shell === id);
  const tab = (await regions()).active;
  const visit = async () => {
    const url = `https://ask${++site}.test/`;
    await fire('navigate', url, { tab });
    await until(async () => (await regions()).tabs.some((t) => t.id === tab && t.url === url && !t.loading));
    return `ask${site}.test`;
  };
  const answers = async () => (await regions()).permissions.map((p) => p.statuses);
  const question = (host, asks) => ui.getByRole('dialog', { name: `${host} wants to ${asks}` });
  const button = (q, name) => q.getByRole('button', { name, exact: true });
  const waits = (q) => q.evaluate((el) => el.hasAttribute('data-waiting'));
  const ready = (q) => until(async () => !(await waits(q)));
  // Where a button is once it stands still: a phone's sheet slides up, and the half second runs
  // from its end.
  const middle = async (b) => {
    await b.evaluate((e) => Promise.all(e.closest('[role="dialog"]').getAnimations().map((a) => a.finished)));
    let was = '';
    let r;
    await until(async () => {
      r = await b.boundingBox();
      const now = JSON.stringify(r);
      const same = now === was;
      was = now;
      if (!same) await page.waitForTimeout(60);
      return same;
    });
    return [r.x + r.width / 2, r.y + r.height / 2];
  };
  // The question is there and unanswered.
  const still = async (q, n) => (await q.isVisible()) && (await answers()).length === n;

  // 1. The mouse: too early, held over the end of the wait, then calm.
  let host = await visit();
  let n = (await answers()).length;
  await fire('permission', 'camera', { tab });
  let q = question(host, 'use your camera');
  await q.waitFor();
  let allow = button(q, 'Allow this time');
  let [x, y] = await middle(allow);
  check(`${id}: a question waits as it is drawn`, await waits(q));
  await page.mouse.move(x, y);
  await page.mouse.down();
  check(`${id}: a press then shows no button pressed`, (await allow.evaluate((b) => b.matches(':active'))) === false);
  await page.mouse.up();
  await page.waitForTimeout(100);
  check(`${id}: and does nothing`, await still(q, n), JSON.stringify(await answers()));
  // Pressed again and again, never calm for half a second: it never answers.
  for (let i = 0; i < 6; i++) {
    await page.waitForTimeout(200);
    await page.mouse.click(x, y);
  }
  check(`${id}: a page that has someone press fast gets no answer`, await still(q, n), JSON.stringify(await answers()));
  await page.mouse.down();
  await ready(q);
  await page.mouse.up();
  await page.waitForTimeout(150);
  check(`${id}: a press begun too early and let go after the wait does nothing`, await still(q, n), JSON.stringify(await answers()));
  check(`${id}: the wait ends`, await ready(q));
  await page.mouse.click(x, y);
  check(`${id}: the first calm press answers`, await until(async () => JSON.stringify((await answers())[n]) === '[1]'), JSON.stringify(await answers()));

  // 2. Two requests: the second opens in the first's place at once, with its own wait.
  host = await visit();
  n = (await answers()).length;
  await fire('permission', 'camera', { tab });
  await fire('permission', 'notifications', { tab });
  q = question(host, 'use your camera');
  await q.waitFor();
  await ready(q);
  await button(q, 'Allow this time').click();
  q = question(host, 'show notifications');
  await q.waitFor();
  check(`${id}: the next request, in the same place, waits anew`, await waits(q));
  await page.mouse.click(...(await middle(button(q, 'Allow'))));
  await page.waitForTimeout(100);
  check(`${id}: and an early press on it does nothing`, await still(q, n + 1), JSON.stringify(await answers()));
  await ready(q);
  await page.mouse.click(...(await middle(button(q, 'Allow'))));
  check(`${id}: a calm one answers it`, await until(async () => JSON.stringify((await answers())[n + 1]) === '[1]'), JSON.stringify(await answers()));

  // 3. The keyboard.
  host = await visit();
  n = (await answers()).length;
  await fire('permission', 'camera', { tab });
  q = question(host, 'use your camera');
  await q.waitFor();
  allow = button(q, 'Allow this time');
  const said = q.locator('[aria-live="polite"]');
  check(`${id}: where an early key is said is there from the start, empty`, (await said.count()) === 1 && (await said.textContent()) === '');
  await allow.focus();
  await page.keyboard.press('Enter');
  check(`${id}: Enter too early does nothing, the focus kept`, (await still(q, n)) && (await allow.evaluate((b) => b === b.ownerDocument.activeElement)), JSON.stringify(await answers()));
  await ready(q);
  check(`${id}: once the wait is over, a screen reader is told`, await until(async () => /^Too soon, so nothing was chosen\. (Press|Tap) again\.$/.test(await said.textContent()), 1000), await said.textContent());
  await page.keyboard.press('Enter');
  check(`${id}: and Enter again answers`, await until(async () => JSON.stringify((await answers())[n]) === '[1]'), JSON.stringify(await answers()));

  // 4. Escape, at once.
  host = await visit();
  n = (await answers()).length;
  await fire('permission', 'camera', { tab });
  q = question(host, 'use your camera');
  await q.waitFor();
  const waited = await waits(q);
  await page.keyboard.press('Escape');
  check(`${id}: Escape dismisses it at once`, waited && (await until(async () => (await q.count()) === 0 && (await answers()).length === n + 1, 2000)), JSON.stringify(await answers()));

  // 5. Under a page's message, its time long up: it starts again as the message closes.
  host = await visit();
  n = (await answers()).length;
  await fire('permission', 'camera', { tab });
  q = question(host, 'use your camera');
  await q.waitFor();
  [x, y] = await middle(button(q, 'Allow this time'));
  await ready(q);
  await fire('confirm', 'Go on?', { tab });
  const message = ui.getByRole('alertdialog');
  await message.waitFor();
  await page.waitForTimeout(700);
  check(`${id}: under a page's message, a question's time runs out`, !(await waits(q)));
  await message.getByRole('button', { name: 'OK', exact: true }).click();
  await until(async () => (await message.count()) === 0);
  await page.mouse.click(x, y);
  await page.waitForTimeout(100);
  check(`${id}: once that is answered it waits anew, and a quick press does nothing`, (await waits(q)) && (await still(q, n)), JSON.stringify(await answers()));
  await ready(q);
  await page.mouse.click(x, y);
  check(`${id}: and a calm one answers it`, await until(async () => JSON.stringify((await answers())[n]) === '[1]'), JSON.stringify(await answers()));

  // 6. A panel beside a question that a press outside it closes, as Standard's downloads that
  // peeked: the press that closes it answers too, as nothing lay over the question.
  if (id === 'pbshell') {
    host = await visit();
    n = (await answers()).length;
    await fire('permission', 'camera', { tab });
    q = question(host, 'use your camera');
    await q.waitFor();
    [x, y] = await middle(button(q, 'Allow this time'));
    await fire('download', 'https://files.test/report.pdf', { tab });
    const list = ui.getByRole('dialog', { name: 'Downloads' });
    await list.waitFor();
    await ready(q);
    check(`${id}: a panel is open beside a question that is ready`, (await list.isVisible()) && !(await waits(q)));
    await page.mouse.click(x, y);
    check(`${id}: a press on a question that also closes the panel beside it answers it`, await until(async () => JSON.stringify((await answers())[n]) === '[1]', 2000), JSON.stringify(await answers()));
    check(`${id}: and the panel is closed`, await until(async () => (await list.count()) === 0));
  }
  check(`${id}: no error in the console`, w.errors.length === 0, JSON.stringify(w.errors));
  await w.page.context().close();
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
