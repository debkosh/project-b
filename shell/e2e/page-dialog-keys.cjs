// A page's own dialog, and a passkey's card, keep the keyboard when the page is pressed just as
// they open (sdk/keyboard.js), on the mock, in every desktop shell. The window hears a frame
// later what a dialog covers, and a press before that goes to the page, with the keyboard. Here
// that frame is held back, so the press surely comes before it. Then the dialog has the keyboard
// again, its field with its words still chosen or its button with its ring, and Escape closes it.
// Run: node shell/e2e/page-dialog-keys.cjs [shell ...]

const { chromium } = require('playwright');
const lib = require('./lib.cjs');

const { check, fire, regions, until } = lib;
const shells = process.argv.slice(2).length ? process.argv.slice(2) : ['pbshell', 'fxshell', 'tmshell', 'arshell', 'mnshell'];

async function inShell(browser, id) {
  await lib.start([`-use=${id}`]);
  const { page, ui, errors, mockPage } = await lib.openWindow(browser);
  await until(async () => (await regions()).shell === id);
  await fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify({ t: 'newTab', text: 'https://start.test/' }) });
  await until(async () => {
    const r = await regions();
    return r.visible.length === 1 && r.visible[0].tab === r.active && !!r.tabs.find((t) => t.id === r.active)?.title.includes('start.test');
  });
  const root = ui.locator('body');
  // The shell's frames, held back from hold() until release(), as a slow one is, and the presses it gets.
  await root.evaluate(() => {
    const next = window.requestAnimationFrame.bind(window);
    let held = null;
    window.hold = () => (held = []);
    window.release = () => {
      const all = held;
      held = null;
      all.forEach(next);
    };
    window.presses = 0;
    window.requestAnimationFrame = (f) => (held ? held.push(f) : next(f));
    window.addEventListener('pointerdown', () => window.presses++, true);
  });
  const has = () => root.evaluate(() => document.hasFocus());
  // The mock page has buttons of its own, which a press on it mustn't work.
  await mockPage((await regions()).active).locator('body').evaluate(() => {
    for (const type of ['click', 'submit']) window.addEventListener(type, (e) => (e.preventDefault(), e.stopImmediatePropagation()), true);
  });

  for (const [kind, value] of [['confirm', 'Go on?'], ['prompt', 'Your name?'], ['signin', 'The office'], ['passkey', 'create']]) {
    const is = (what, ok, detail) => check(`${id}, ${kind}: ${what}`, ok, detail);
    const { active, visible } = await regions();
    const place = visible.find((v) => v.tab === active).rect;
    await page.mouse.click(place.x + 40, place.y + place.h - 40);
    is('the page has the keyboard first', await until(async () => !(await has())));

    // Nothing of the shell's lies over the page any more, as Curve's Command Bar does on a new tab.
    let was = '';
    await until(async () => {
      const r = await regions({ x: place.x + place.w / 2, y: place.y + 100 });
      const same = was === JSON.stringify(r.regions);
      was = JSON.stringify(r.regions);
      await page.waitForTimeout(100);
      return same && r.hit !== 'shell';
    });
    await root.evaluate(() => {
      window.hold();
      window.presses = 0;
    });
    await fire(kind, value, { tab: active });
    const card = ui.getByRole('alertdialog');
    await card.waitFor();
    const r = await card.locator('h2').first().boundingBox();
    const at = { x: r.x + r.width / 2, y: r.y + r.height / 2 };
    const before = (await regions(at)).hit;
    await page.mouse.click(at.x, at.y);
    const got = await root.evaluate(() => window.presses);
    is('a press before the window knows it is there goes to the page', before !== 'shell' && got === 0, JSON.stringify({ before, got }));
    await root.evaluate(() => window.release());
    is('and then the place is the dialog\'s', await until(async () => (await regions(at)).hit === 'shell'));
    is('and it has the keyboard', await until(has));
    const focused = await card.evaluate((el) => {
      const a = document.activeElement;
      return { inside: el.contains(a), ring: a.matches(':focus-visible'), field: a.tagName === 'INPUT', chosen: a.tagName === 'INPUT' ? a.value.slice(a.selectionStart, a.selectionEnd) === a.value : true };
    });
    is('its field or its button shows that it has it', focused.inside && focused.ring && focused.chosen && focused.field === ['prompt', 'signin'].includes(kind), JSON.stringify(focused));
    await page.keyboard.press('Escape');
    is('Escape closes it', await until(async () => (await card.count()) === 0, 2000));
    // The mock notes who it gave the keyboard to, and leaves it where it was.
    is('and the page has the keyboard back', await until(async () => (await regions()).focused === active));
    await until(async () => (await regions(at)).hit !== 'shell');
    if (kind !== 'signin') continue;
    // Tab pressed before that frame has come: the keyboard stays where it went.
    await root.evaluate(() => window.hold());
    await fire(kind, value, { tab: active });
    await card.waitFor();
    await until(has);
    await page.keyboard.press('Tab');
    const password = card.getByLabel('Password');
    const went = await password.evaluate((el) => el === document.activeElement);
    await root.evaluate(() => window.release());
    await until(async () => (await regions(at)).hit === 'shell');
    await page.waitForTimeout(200);
    is('Tab pressed at once goes to Password, and the keyboard stays there', went && (await password.evaluate((el) => el === document.activeElement && document.hasFocus())), String(went));
    await page.keyboard.press('Escape');
    await until(async () => (await card.count()) === 0 && (await regions(at)).hit !== 'shell');
  }
  check(`${id}: no error in the console`, errors.length === 0, JSON.stringify(errors));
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
