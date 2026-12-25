// Dragging pins and folders of pins in the list (shell/src/ui/tabDrag.js, docs/split-view.md),
// in Curve's sidebar and Standard's, and pins in Standard's strip: beside another, into a
// folder and out of it, a tab in among the pins, which pins it there, and a pin among the
// tabs, which unpins it. Real pointer moves; Go's order is what is checked.
// Run: node shell/e2e/shells/pin-drag.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('../lib.cjs');
const { check, settle, until } = lib;

const row = (id, title, more = {}) => ({ id, workspace: '', url: more.isFolder ? '' : `https://${title}.example.com/`, title, favicon: '', ...more });
const planted = [row('a1', 'news'), row('f1', 'Trips', { isFolder: true }), row('a2', 'mail', { folder: 'f1' }), row('f2', 'Bare', { isFolder: true }), row('a3', 'maps')];
const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });

async function drive(browser, shell, layout) {
  const strip = layout === 'horizontal';
  const name = shell + (strip ? '-strip' : '');
  fs.writeFileSync(path.join(lib.profile, 'pins.json'), JSON.stringify(planted));
  await lib.start([`-use=${shell}`]);
  const w = await lib.openWindow(browser, { viewport: { width: 1200, height: 700 } });
  const { page, ui } = w;
  page.setDefaultTimeout(5000);
  await until(async () => (await lib.regions()).visible.length === 1, 10000);
  await send({ t: 'setTabLayout', text: strip ? 'horizontal' : 'vertical' });
  await send({ t: 'navigate', text: 'https://one.example.com/' });
  await until(async () => (await lib.regions()).tabs[0].url.startsWith('https://one.'));
  await send({ t: 'newTab', text: 'https://two.example.com/' });
  await until(async () => (await lib.regions()).tabs.length === 2);
  await page.keyboard.press('Escape');
  await settle(page);

  const pinRow = (id) => ui.locator(`[role=tablist] :is([data-pin="${id}"], [data-pin-folder="${id}"])`);
  const tabRow = (id) => ui.locator(`[role=tablist] [data-tab="${id}"]`);
  const say = () => ui.locator('.tab-hand .say').textContent();
  // The pins as Go keeps them: a folder's name with a slash, and what is in it in brackets.
  const pins = () => {
    let list;
    try { list = JSON.parse(fs.readFileSync(path.join(lib.profile, 'pins.json'), 'utf8')); } catch { return ''; }
    const under = (folder) => list.filter((p) => (p.folder || '') === folder).map((p) => (p.isFolder ? `${p.title}/[${under(p.id)}]` : new URL(p.url).hostname.split('.')[0])).join(' ');
    return under('');
  };
  // The list draws a move a moment after Go keeps it, so the next press waits for its rows.
  const drawn = async () => {
    const order = JSON.parse(fs.readFileSync(path.join(lib.profile, 'pins.json'), 'utf8')).map((p) => p.id);
    const ids = await ui.locator('[role=tablist] :is([data-pin], [data-pin-folder])').evaluateAll((els) => els.map((e) => e.dataset.pin || e.dataset.pinFolder));
    return ids.join() === order.filter((id) => ids.includes(id)).join();
  };
  const holds = async (what, want) => {
    check(`${name}: ${what}`, (await until(() => pins() === want)) && (await until(drawn)), pins());
    await settle(page);
  };
  // pick lifts a row by its middle; to goes to a part of another, 0 its start and 1 its end.
  const pick = async (from) => {
    const b = await from.boundingBox();
    const [x, y] = [b.x + b.width / 2, b.y + b.height / 2];
    await page.mouse.move(x - 1, y);
    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x + 4, y + 4);
    await page.mouse.move(x + 8, y + 8);
    await ui.locator('.tab-hand').waitFor();
  };
  const to = async (on, part) => {
    const b = await on.boundingBox();
    await page.mouse.move(...(strip ? [b.x + b.width * part, b.y + b.height / 2] : [b.x + b.width / 2, b.y + b.height * part]), { steps: 5 });
  };
  const drag = async (from, on, part, words) => {
    await pick(from);
    await to(on, part);
    const ok = await until(async () => (await say()) === words);
    check(`${name}: the hand says "${words}"`, ok, await say());
    await page.mouse.up();
    await until(async () => (await ui.locator('.tab-drag, [data-dragged]').count()) === 0);
  };
  const shoot = async (what) => {
    for (const scheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme: scheme });
      await settle(page);
      await page.screenshot({ path: path.join(lib.out, `${name}-pin-drag-${what}-${scheme}.png`) });
    }
    await page.emulateMedia({ colorScheme: 'light' });
  };
  // By address: a new tab is first in one layout and last in another.
  const tabs = (await lib.regions()).tabs;
  const [one, two] = ['one', 'two'].map((n) => tabs.find((t) => t.url.startsWith(`https://${n}.`)).id);

  if (strip) {
    // The strip has the pins alone, in Go's order, whatever folder each is in.
    await drag(pinRow('a3'), pinRow('a1'), 0.2, 'Move here');
    await holds('a pin goes before another', 'maps news Trips/[mail] Bare/[]');
    await drag(tabRow(two), pinRow('a1'), 0.2, 'Pin here');
    await holds('a tab let go among the pins is pinned there', 'maps two news Trips/[mail] Bare/[]');
  } else {
    // Beside: above and below another, and nothing where it already is.
    await drag(pinRow('a3'), pinRow('a1'), 0.2, 'Move here');
    await holds('a pin goes above another', 'maps news Trips/[mail] Bare/[]');
    await drag(pinRow('a3'), pinRow('a1'), 0.1, '');
    await holds('and stays when let go where it is', 'maps news Trips/[mail] Bare/[]');
    // Into a folder: on its row, on the row that says Empty, and beside a pin in it.
    await pick(pinRow('a3'));
    await to(pinRow('f1'), 0.5);
    check(`${name}: a folder that takes it has the ring`, await until(async () => (await ui.locator('.tab-ring').isVisible()) && (await say()) === 'Add to Trips'), await say());
    await shoot('folder');
    await page.mouse.up();
    await holds('a pin goes last in a folder', 'news Trips/[mail maps] Bare/[]');
    await drag(pinRow('a1'), ui.locator('[data-pin-empty="f2"]'), 0.5, 'Add to Bare');
    await holds('and into an empty one', 'Trips/[mail maps] Bare/[news]');
    await drag(pinRow('a1'), pinRow('a3'), 0.2, 'Add to Trips');
    await holds('and between two in a folder', 'Trips/[mail news maps] Bare/[]');
    // Out of it: the last third of a folder's last row is after the folder.
    await pick(pinRow('a2'));
    await to(pinRow('a3'), 0.4);
    await until(async () => (await say()) === 'Move here');
    const inner = await ui.locator('.tab-line').boundingBox();
    await to(pinRow('a3'), 0.7);
    // A place holds for 3 pixels past its edge, both ways.
    const last = await pinRow('a3').boundingBox();
    const edge = last.y + (last.height * 2) / 3;
    const lineAt = async (y) => {
      await page.mouse.move(last.x + last.width / 2, y);
      await settle(page);
      return (await ui.locator('.tab-line').boundingBox()).x;
    };
    const out = await lineAt(edge + 5);
    const xs = [];
    for (const by of [-1, 1, -2, 1, -5, -1, 1, 2, 5]) xs.push((await lineAt(edge + by)) === out ? 'out' : 'in');
    check(`${name}: the line holds its place just past an edge`, xs.join() === 'out,out,out,out,in,in,in,in,out', xs.join());
    check(`${name}: below a folder's last row the line is further left`, await until(async () => (await ui.locator('.tab-line').boundingBox()).x < inner.x), JSON.stringify(inner));
    await shoot('out');
    // Let go while the line is held, it goes where the line is and not where the pointer is.
    check(`${name}: 2 pixels past the edge the line still says after the folder`, (await lineAt(edge - 2)) === out);
    await page.mouse.up();
    await holds('and the pin is out, after the folder', 'Trips/[news maps] mail Bare/[]');
    // A folder goes with what is in it, and not into itself.
    await drag(pinRow('f1'), pinRow('a1'), 0.2, '');
    await holds('a folder doesn\'t go into itself', 'Trips/[news maps] mail Bare/[]');
    await drag(pinRow('f1'), pinRow('f2'), 0.5, 'Add to Bare');
    await holds('a folder goes into another, with what is in it', 'mail Bare/[Trips/[news maps]]');
    await drag(pinRow('f1'), pinRow('a2'), 0.2, 'Move here');
    await holds('and out again', 'Trips/[news maps] mail Bare/[]');
    // The last folder: the space under its last row is after it, also under a row that says
    // Empty, and a long name is cut in the words.
    const below = async (on) => {
      const b = await on.boundingBox();
      await page.mouse.move(b.x + b.width / 2, b.y + b.height + 2, { steps: 5 });
    };
    await pick(pinRow('f1'));
    await below(ui.locator('[data-pin-empty="f2"]'));
    check(`${name}: under the last folder the words are for after it`, await until(async () => (await say()) === 'Move here'), await say());
    await page.mouse.up();
    await holds('a folder goes after the last one', 'mail Bare/[] Trips/[news maps]');
    await send({ t: 'renamePin', pin: 'f1', text: 'Trips to plan for next summer' });
    await until(async () => (await pinRow('f1').innerText()).includes('summer'));
    await pick(pinRow('a2'));
    await to(pinRow('a3'), 0.6);
    check(`${name}: in the last folder the words name it`, await until(async () => (await say()) === 'Add to Trips to plan for next summer'), await say());
    const hand = await ui.locator('.tab-hand').boundingBox();
    check(`${name}: and the tab in hand is no wider for them`, hand.width <= 320 && (await ui.locator('.tab-hand .say').evaluate((e) => e.scrollWidth > e.clientWidth)), JSON.stringify(hand));
    await shoot('last-inside');
    await below(pinRow('a3'));
    await until(async () => (await say()) === 'Move here');
    await shoot('last-after');
    await page.mouse.up();
    await send({ t: 'renamePin', pin: 'f1', text: 'Trips' });
    await holds('and under it a pin goes after the folder', 'Bare/[] Trips/[news maps] mail');
    await drag(pinRow('f2'), pinRow('a2'), 0.8, 'Move here');
    await holds('a folder goes below a pin', 'Trips/[news maps] mail Bare/[]');
    // Resting on a closed folder opens it.
    await pinRow('f1').click();
    await until(async () => (await pinRow('a1').count()) === 0);
    await pick(pinRow('a2'));
    await to(pinRow('f1'), 0.5);
    check(`${name}: resting on a closed folder opens it, the drag still on`, (await until(async () => (await pinRow('a1').count()) === 1)) && (await ui.locator('.tab-hand').count()) === 1);
    await page.keyboard.press('Escape');
    await page.mouse.up();
    await until(async () => (await ui.locator('.tab-drag').count()) === 0);
    await holds('and Escape leaves the pins as they were', 'Trips/[news maps] mail Bare/[]');
    // A tab among the pins is pinned there, still open.
    await pick(tabRow(two));
    await to(pinRow('a2'), 0.2);
    await until(async () => (await say()) === 'Pin here');
    await shoot('pin');
    await page.keyboard.press('Escape');
    await page.mouse.up();
    await until(async () => (await ui.locator('.tab-drag').count()) === 0);
    await drag(tabRow(two), pinRow('a3'), 0.2, 'Add to Trips');
    await holds('a tab let go in a folder is pinned there', 'Trips/[news two maps] mail Bare/[]');
  }
  check(`${name}: its tab stays open for it`, await until(async () => (await lib.regions()).tabs.length === 2 && (await tabRow(two).count()) === 1));

  // A pin has no place in a page: no box shows, and letting go there does nothing.
  const before = pins();
  const its = ui.locator(`[role=tablist] [data-tab="${two}"]`);
  await pick(its);
  const v = (await lib.regions()).visible[0].rect;
  await page.mouse.move(v.x + v.w * 0.8, v.y + v.h / 2, { steps: 5 });
  await settle(page);
  check(`${name}: over a page a pin has no boxes`, (await ui.locator('.tab-box').count()) === 0 && (await say()) === '');
  await page.mouse.up();
  await holds('and nothing happens there', before);

  // Among the tabs it is an ordinary tab again; a pin with no tab open has nothing to put there.
  await pick(pinRow('a2'));
  await to(tabRow(one), 0.8);
  await settle(page);
  check(`${name}: a pin with no tab goes nowhere among the tabs`, (await say()) === '' && !(await ui.locator('.tab-line').isVisible()), await say());
  await page.mouse.up();
  await holds('and stays a pin', before);
  if (shell === 'arshell') {
    await pick(its);
    await page.mouse.move(150, 118, { steps: 5 });
    await settle(page);
    check(`${name}: over the sidebar's top nothing shows`, (await say()) === '' && !(await ui.locator('.tab-line').isVisible()) && !(await ui.locator('.tab-ring').isVisible()), await say());
    await page.keyboard.press('Escape');
    await page.mouse.up();
    await holds('and Escape puts it back', before);
  }
  await pick(its);
  await to(tabRow(one), 0.8);
  await until(async () => (await say()) === 'Unpin here');
  // Escape just before leaves the keyboard's ring on its row, which the drag hides.
  if (shell === 'arshell') {
    const ring = await its.evaluate((e) => [e.matches(':focus-visible'), getComputedStyle(e).boxShadow]);
    check(`${name}: the row in hand has no focus ring`, ring[0] && ring[1] === 'none', JSON.stringify(ring));
  }
  await shoot('unpin');
  await page.keyboard.press('Escape');
  await page.mouse.up();
  await until(async () => (await ui.locator('.tab-drag').count()) === 0);
  if (shell === 'arshell') {
    const ring = await its.evaluate((e) => [e.matches(':focus-visible'), getComputedStyle(e).boxShadow]);
    check(`${name}: after Escape the row has its focus ring again`, ring[0] && ring[1] !== 'none', JSON.stringify(ring));
  }
  await drag(its, tabRow(one), 0.8, 'Unpin here');
  await holds('a pin let go among the tabs is unpinned', before.replace('two ', ''));
  check(`${name}: and its tab is there, after the other`, await until(async () => (await lib.regions()).tabs.map((t) => t.id).join() === `${one},${two}`), JSON.stringify((await lib.regions()).tabs.map((t) => t.id)));
  check(`${name}: no errors in the pages`, w.errors.length === 0, w.errors.join(' | '));
  await page.close();
  await lib.stop();
}

(async () => {
  const browser = await chromium.launch();
  await drive(browser, 'arshell', 'vertical');
  await drive(browser, 'pbshell', 'vertical');
  await drive(browser, 'pbshell', 'horizontal');
  await browser.close();
  await lib.done();
})();
