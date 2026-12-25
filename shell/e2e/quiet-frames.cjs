// A shell with nothing moving asks for no frames (sdk/regions.js), on the mock engine, in every
// web shell: at rest, after a fade that ended, and after one whose element was taken out of the
// page midway, which never says it ended. And while something moves it asks for one a frame,
// however often another tab is shown meanwhile.
// Run: node shell/e2e/quiet-frames.cjs   (from the repo root, after `npm run build` in shell/)

const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, regions, until } = lib;
const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });

(async () => {
  const browser = await chromium.launch();
  for (const id of ['pbshell', 'fxshell', 'arshell', 'mnshell', 'tmshell', 'mwshell']) {
    await lib.start([`-use=${id}`]);
    const { page, ui } = await lib.openWindow(browser, id === 'mwshell' ? { viewport: { width: 412, height: 915 }, hasTouch: true } : {});
    await until(async () => (await regions()).shell === id, 10000);
    for (const site of ['one', 'two']) await send({ t: 'newTab', text: `https://${site}.test/` });
    await until(async () => (await regions()).tabs.length >= 3);
    const body = ui.locator('body');
    await body.evaluate(() => {
      const ask = window.requestAnimationFrame.bind(window);
      window.asked = 0;
      window.requestAnimationFrame = (f) => {
        window.asked++;
        return ask(f);
      };
    });
    // Whether a whole half second comes with no frame asked for, before long.
    const quiet = () => until(async () => {
      const before = await body.evaluate(() => window.asked);
      await page.waitForTimeout(500);
      return (await body.evaluate(() => window.asked)) === before;
    }, 12000);
    const fade = (midway) => body.evaluate(async (b, midway) => {
      const e = document.createElement('div');
      e.style.cssText = 'position: fixed; width: 9px; height: 9px; transition: opacity 400ms';
      b.append(e);
      const said = (type) => new Promise((r) => e.addEventListener(type, r, { once: true }));
      const wait = said(midway ? 'transitionstart' : 'transitionend');
      e.getBoundingClientRect();
      e.style.opacity = 0;
      await wait;
      e.remove();
    }, midway);
    check(`${id}: at rest it asks for no frames`, await quiet());
    await fade(false);
    check(`${id}: nor after a fade that ended`, await quiet());
    await fade(true);
    check(`${id}: nor after one taken out of the page midway`, await quiet());
    // Another tab shown is measured at once, between frames; what moves goes on once a frame.
    await body.evaluate((b) => {
      window.slow = document.createElement('div');
      window.slow.style.cssText = 'position: fixed; width: 9px; height: 9px; transition: opacity 20s';
      b.append(window.slow);
      window.slow.getBoundingClientRect();
      window.slow.style.opacity = 0;
    });
    for (const at of [0, 1, 0, 1]) {
      const { tabs } = await regions();
      await send({ t: 'activateTab', id: tabs[at].id });
      await until(async () => (await regions()).active === tabs[at].id);
    }
    // Whatever the tab brought has settled: the least of a few looks, each over some frames.
    const most = await body.evaluate(async () => {
      let least = Infinity;
      for (let look = 0; look < 8; look++) {
        const before = window.asked;
        let frames = 0;
        await new Promise((done) => {
          const next = () => (++frames < 10 ? requestAnimationFrame(next) : done());
          requestAnimationFrame(next);
        });
        least = Math.min(least, (window.asked - before) / 10 - 1);
      }
      window.slow.remove();
      return least;
    });
    check(`${id}: while something moves it asks once a frame`, most < 1.5, `${most} in one`);
    await page.close();
    await lib.stop();
  }
  await browser.close();
  lib.done();
})();
