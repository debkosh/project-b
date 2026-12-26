// The scene behind the bars too, an option of the Background panel (docs/wallpapers.md), in every
// web shell on the mock engine: its switch, Blur and Tint and their one undo; each bar showing
// the part of the window's picture it lies over, on a new tab and on a page; both schemes; and
// Plain. It leaves screenshots in build/e2e/behind-*.png.
// Run: node shell/e2e/behind.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, regions, settle, until } = lib;

const shot = (name) => path.join(lib.out, `behind-${name}.png`);
const saved = () => {
  try {
    return JSON.parse(fs.readFileSync(path.join(lib.profile, 'prefs.json'), 'utf8')).background || {};
  } catch {
    return {};
  }
};
const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });

// A picture of the window's size whose colour says where it is: red grows across it, green down it.
const map = ({ width, height }) => `url("data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}"><defs><linearGradient id="x"><stop stop-color="#000"/><stop offset="1" stop-color="#f00"/></linearGradient><linearGradient id="y" x2="0" y2="1"><stop stop-color="#000"/><stop offset="1" stop-color="#0f0"/></linearGradient></defs><rect width="100%" height="100%" fill="url(#x)"/><rect width="100%" height="100%" fill="url(#y)" style="mix-blend-mode:screen"/></svg>`).replace(/'/g, '%27')}")`;

(async () => {
  const browser = await chromium.launch();
  for (const id of ['pbshell', 'fxshell', 'arshell', 'mnshell', 'tmshell', 'mwshell']) {
    if (process.env.ONLY && process.env.ONLY !== id) continue;
    const phone = id === 'mwshell';
    fs.rmSync(path.join(lib.profile, 'prefs.json'), { force: true });
    await lib.start([`-use=${id}`]);
    const w = await lib.openWindow(browser, phone ? { viewport: { width: 412, height: 915 }, hasTouch: true, scale: 2 } : { scale: 2 });
    const { page, ui } = w;
    page.setDefaultTimeout(5000);
    const named = (what) => `${id}: ${what}`;
    await until(async () => (await regions()).shell === id, 10000);
    for (const site of ['one', 'two', 'three']) await send({ t: 'newTab', text: `https://${site}.test/` });
    await until(async () => (await regions()).tabs.length >= 4);
    const site = (await regions()).tabs.find((t) => t.url).id;
    if (phone) {
      // Grouped, so the strip shows too.
      await send({ t: 'createGroup', ids: (await regions()).tabs.filter((t) => t.url).map((t) => t.id) });
      await send({ t: 'setPref', name: 'bookmarksBar', value: 'true' });
    }
    await send({ t: 'setPref', name: 'background', value: '{"scene":"ranges","looks":{}}' });
    // The new tab's own page, not the last one's, which goes as it comes.
    await settle(page);
    const old = (await regions()).active;
    await send({ t: 'newTab' });
    await until(async () => (await regions()).active !== old);
    await until(async () => (await ui.locator('[data-background]').count()) === 1);
    await settle(page);
    const root = ui.locator(':root');
    const on = async () => (await root.getAttribute('data-behind')) !== null;
    const style = (name) => root.evaluate((e, n) => e.style.getPropertyValue(n), name);
    const back = ui.locator('[data-background]').last();
    const panel = phone ? ui.getByRole('dialog', { name: 'Background' }) : ui.getByRole('region', { name: 'Background' });
    // A real press: Curve's command bar is open over a new tab, and lets this one through.
    const button = ui.getByRole('button', { name: 'Background', exact: true });
    await until(() => button.isVisible());
    const spot = await button.boundingBox();
    await page.mouse.click(spot.x + spot.width / 2, spot.y + spot.height / 2);
    const more = panel.getByRole('switch', { name: phone ? 'Show behind the bars too' : 'Show behind the tabs too' });
    const [blur, tint] = ['Blur', 'Tint'].map((name) => panel.getByRole('slider', { name }));
    const undo = panel.getByRole('button', { name: 'Reset Blur and Tint' });
    // The colour slider opens as strong as the picked part, as it is once that part is pressed.
    const sky = panel.getByRole('slider', { name: 'Sky colour' });
    const track = () => sky.evaluate((e) => e.style.getPropertyValue('--track'));
    await until(() => sky.isVisible());
    const opened = await track();
    await panel.getByRole('button', { name: 'Sky', exact: true }).click();
    await settle(page);
    check(named('the panel opens with the slider in the part\'s own strength'), !!opened && opened === (await track()), `${opened.slice(0, 60)} and ${(await track()).slice(0, 60)}`);
    check(named('its switch is off at first, with no sliders'), (await until(() => more.isVisible())) && !(await more.isChecked()) && !(await blur.isVisible()) && !(await on()), JSON.stringify([await more.isVisible(), await more.isChecked(), await blur.isVisible(), await on()]));

    await more.check();
    check(named('on, the bars have the scene, and it is kept'), await until(async () => (await on()) && (await style('--behind-picture')).includes('data:image/jpeg') && saved().behind === true));
    check(named('both sliders start in the middle, with nothing to undo'), (await blur.inputValue()) === '0.5' && (await tint.inputValue()) === '0.5' && (await undo.isDisabled()));
    const wide = (await tint.boundingBox()).width;
    check(named('Tint starts at 55% in light'), (await style('--behind-layer')) === '55.00000000000001%' || parseFloat(await style('--behind-layer')).toFixed(1) === '55.0', await style('--behind-layer'));
    await settle(page);
    await page.screenshot({ path: shot(`${id}-panel`) });

    if (phone) check(named('the panel leaves the bars at the foot in view'), (await panel.boundingBox()).y + (await panel.boundingBox()).height <= (await ui.locator('.bars.foot').boundingBox()).y + 1);
    // Android's navigation bar, under the window, goes on from the toolbar's last row.
    const footed = async () => {
      const said = (await regions()).footColor;
      const { width, height } = page.viewportSize();
      const row = await page.screenshot({ clip: { x: 40, y: height - 1, width: width - 80, height: 1 } });  // clear of the test window's round corners
      const mean = await page.evaluate(async (src) => {
        const image = new Image();
        image.src = src;
        await image.decode();
        const c = Object.assign(document.createElement('canvas'), { width: image.width, height: 1 }).getContext('2d');
        c.drawImage(image, 0, 0);
        const d = c.getImageData(0, 0, image.width, 1).data;
        return [0, 1, 2].map((i) => d.filter((_, at) => at % 4 === i).reduce((a, b) => a + b, 0) / image.width);
      }, `data:image/png;base64,${row.toString('base64')}`);
      return { said, mean: mean.map(Math.round).join(','), same: /^#[0-9a-f]{6}$/.test(said) && mean.every((v, i) => Math.abs(v - parseInt(said.slice(1 + i * 2, 3 + i * 2), 16)) <= 5) };
    };
    if (phone) check(named("with the panel open the phone's own bar has the toolbar's colour"), await until(async () => (await footed()).same), JSON.stringify(await footed()));
    else check(named('and no colour for a bar of Android\'s'), (await regions()).footColor === '', (await regions()).footColor);
    const start = await style('--behind-picture');
    const pagePicture = () => back.evaluate((e) => e.style.backgroundImage);
    const own = await pagePicture();
    await blur.focus();
    await page.keyboard.press('Home');
    check(named('no blur draws another picture, and is kept'), await until(async () => (await style('--behind-picture')) !== start && saved().blur === 0));
    check(named('and leaves the page its own'), (await pagePicture()) === own);
    await tint.focus();
    await page.keyboard.press('Home');
    check(named('the least Tint is 35%'), await until(async () => parseFloat(await style('--behind-layer')).toFixed(1) === '35.0' && saved().tint === 0), await style('--behind-layer'));
    check(named('the sliders keep their width as undo comes on'), (await undo.isEnabled()) && (await tint.boundingBox()).width === wide);
    await settle(page);
    await page.screenshot({ path: shot(`${id}-least-panel`) });
    await undo.click();
    check(named('one undo puts both back'), await until(async () => saved().blur === 0.5 && saved().tint === 0.5 && (await style('--behind-picture')) === start) && (await until(() => undo.isDisabled())), JSON.stringify([saved().blur, saved().tint, (await style('--behind-picture')) === start, await undo.isDisabled()]));
    const r = await tint.boundingBox();
    await page.mouse.move(r.x + r.width / 2, r.y + r.height / 2);
    await page.mouse.down();
    await page.mouse.move(r.x + r.width - 2, r.y + r.height / 2, { steps: 5 });
    check(named('Tint follows a drag, kept only when let go'), await until(async () => parseFloat(await style('--behind-layer')) > 80) && saved().tint === 0.5);
    await page.mouse.up();
    check(named('let go, it is kept'), await until(() => saved().tint > 0.9));
    await undo.click();
    await until(() => saved().tint === 0.5);
    // In a short window the last row is scrolled to, and Close is still there to press.
    const tall = page.viewportSize();
    await page.setViewportSize({ width: tall.width, height: 420 });
    await tint.scrollIntoViewIfNeeded();
    const close = panel.getByRole('button', { name: 'Close' });
    const over = await close.evaluate((e) => { const c = e.getBoundingClientRect(); return e.contains(e.getRootNode().elementFromPoint(c.x + c.width / 2, c.y + c.height / 2)); });
    const above = await panel.evaluate((e) => { const p = e.getBoundingClientRect(); const at = e.getRootNode().elementFromPoint(p.x + p.width / 2, p.y + 3); return at?.closest('.ui-background-head') ? '' : `${at?.tagName} ${at?.className}`; });
    check(named('and nothing scrolled shows above the title'), !above, above);
    check(named('in a short window Tint is scrolled to with Close in reach'), over && (await tint.evaluate((e) => { const t = e.getBoundingClientRect(); return t.top >= 0 && t.bottom <= innerHeight; })));
    await page.setViewportSize(tall);
    await (phone ? send({ t: 'backKey' }) : page.keyboard.press('Escape'));
    if (!(await until(async () => !(await panel.isVisible()), 1000))) await page.keyboard.press('Escape');
    await until(async () => !(await panel.isVisible()));

    // placed: each bar, and the new tab's own page, shows the part of the picture it lies over.
    // Read from the screen, with the map for a picture and no tint, a little inside each edge.
    const placed = async (what) => {
      await settle(page);
      const kept = [await style('--behind-picture'), await style('--behind-layer')];
      const set = ([p, l]) => root.evaluate((e, [a, b]) => {
        e.style.setProperty('--behind-picture', a);
        e.style.setProperty('--behind-layer', b);
      }, [p, l]);
      const where = map(page.viewportSize());
      await set([where, '0%']);
      const hold = await ui.locator('body').evaluate((body, src) => {
        const s = document.createElement('style');
        // Only the bars' own paint is looked at, not what is on them.
        s.textContent = `.ui-behind * { visibility: hidden !important } .ui-behind .ui-behind, .ui-behind { visibility: visible !important; box-shadow: none !important; transition: none !important } [data-whole] { background-image: ${src} !important } [data-whole] > *, .ui-background { visibility: hidden !important }`;
        s.id = 'hold';
        document.head.append(s);
        return [...document.querySelectorAll('.ui-behind:not(.corner), [data-whole]')].map((e) => ({ r: e.getBoundingClientRect().toJSON(), name: e.className }));
      }, where);
      await settle(page);
      const seen = await page.screenshot();
      const wrong = await page.evaluate(async ([src, all]) => {
        const image = new Image();
        image.src = src;
        await image.decode();
        const c = Object.assign(document.createElement('canvas'), { width: innerWidth, height: innerHeight }).getContext('2d');
        c.drawImage(image, 0, 0, innerWidth, innerHeight);
        const bad = [];
        let count = 0;
        for (const { r, name } of all) {
          if (r.width < 4 || r.height < 4) continue;
          count++;
          for (const [x, y] of [[r.x + r.width * 0.3, r.y + r.height * 0.5], [r.x + r.width * 0.7, r.y + r.height * 0.5], [r.x + r.width * 0.5, r.y + r.height * 0.7]]) {
            const [red, green] = c.getImageData(Math.floor(x), Math.floor(y), 1, 1).data;
            const [ex, ey] = [(x / innerWidth) * 255, (y / innerHeight) * 255];
            if (Math.abs(red - ex) > 8 || Math.abs(green - ey) > 8) bad.push(`${name} at ${Math.round(x)},${Math.round(y)}: ${red},${green} not ${Math.round(ex)},${Math.round(ey)}`);
          }
        }
        return { bad, count };
      }, [`data:image/png;base64,${seen.toString('base64')}`, hold]);
      if (wrong.bad.length) await page.screenshot({ path: shot(`${id}-map`) });
      await ui.locator('#hold').evaluateAll((all) => all.forEach((e) => e.remove()));
      await set(kept);
      check(named(`${what}, every bar shows the part of the picture it lies over`), wrong.count > 1 && !wrong.bad.length, `${wrong.count} looked at; ${wrong.bad.slice(0, 4).join('; ')}`);
    };
    await placed('on a new tab');
    await settle(page);
    await page.screenshot({ path: shot(`${id}-light`) });
    await send({ t: 'activateTab', id: site });
    await until(async () => (await regions()).active === site);
    await placed('on a page');
    if (phone) {
      check(named("on a page the phone's own bar has it too"), await until(async () => (await footed()).same), JSON.stringify(await footed()));
      await ui.getByRole('button', { name: 'Menu', exact: true }).click();
      check(named('but its own while a sheet is over the toolbar'), await until(async () => (await regions()).footColor === ''), (await regions()).footColor);
      await send({ t: 'backKey' });
      check(named('and it has it again once the sheet is gone'), await until(async () => (await footed()).same), JSON.stringify(await footed()));
    }
    await settle(page);
    await page.screenshot({ path: shot(`${id}-page`) });
    const light = await style('--behind-picture');
    await page.setViewportSize(phone ? { width: 412, height: 800 } : { width: 1000, height: 640 });
    check(named('another size draws another picture'), await until(async () => (await style('--behind-picture')) !== light));
    await placed('and at that size');
    await send({ t: 'setPref', name: 'theme', value: 'dark' });
    check(named('dark has its own, Tint starting at 40%'), await until(async () => parseFloat(await style('--behind-layer')).toFixed(1) === '40.0'), await style('--behind-layer'));
    await settle(page);
    await page.screenshot({ path: shot(`${id}-dark`) });
    // What lies on a bar would cover the scene with the frame's own colour.
    const plain = await ui.locator('body').evaluate((body) => {
      const s = document.createElement('i');
      s.style.cssText = 'position:fixed;background:var(--g-frame, var(--frame))';
      body.append(s);
      const frame = getComputedStyle(s).backgroundColor;
      s.remove();
      return [...document.querySelectorAll('.ui-behind *')].filter((e) => e.getClientRects().length && getComputedStyle(e).backgroundColor === frame).map((e) => `${e.tagName} ${e.className}`);
    });
    check(named("nothing on the bars has the frame's plain colour"), !plain.length, plain.join('; '));
    // Words and icons on the bars are in the text's own colour.
    check(named('the bars have no muted words'), await ui.locator('.ui-behind').first().evaluate((e) => {
      const s = getComputedStyle(e);
      return s.getPropertyValue('--muted') === s.getPropertyValue('--text') && s.getPropertyValue('--icon') === s.getPropertyValue('--text');
    }));
    await send({ t: 'setPref', name: 'background', value: JSON.stringify({ ...saved(), blur: 0, tint: 0 }) });
    check(named('the least Tint in dark is 30%'), await until(async () => parseFloat(await style('--behind-layer')).toFixed(1) === '30.0'), await style('--behind-layer'));
    await settle(page);
    await page.screenshot({ path: shot(`${id}-dark-least`) });
    if (phone) check(named("and the phone's own bar follows"), await until(async () => (await footed()).same), JSON.stringify(await footed()));
    await send({ t: 'setPref', name: 'background', value: JSON.stringify({ ...saved(), scene: '' }) });
    if (phone) check(named("with Plain the phone's own bar has its own colour"), await until(async () => (await regions()).footColor === ''), (await regions()).footColor);
    check(named('Plain gives the bars back, and forgets no slider'), await until(async () => !(await on())) && saved().behind === true && saved().blur === 0);
    check(named('no errors'), w.errors.length === 0, w.errors.join('\n'));
    await page.close();
    await lib.stop();
  }
  await browser.close();
  lib.done();
})();
