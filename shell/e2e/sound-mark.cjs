// A tab's sound mark where room is short (docs/popout-video.md): in tabs on top, the button
// while the tab is wide, and once it is too narrow for a second button the badge on its icon,
// never both and never neither, playing or muted; and in a wide window the tabs keep their
// usual width, which asking after a tab's own width can take away. Rule 39 of
// shell-contract.cjs has what the mark does. Leaves pictures of each width, light and dark,
// in build/e2e.
// Run: node shell/e2e/sound-mark.cjs   (from the repo root, after `npm run build` in shell/)

const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, fire, out, regions, settle, until } = lib;

const post = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });

(async () => {
  const browser = await chromium.launch();
  for (const id of ['pbshell', 'fxshell']) {
    await lib.start([`-use=${id}`]);
    const w = await lib.openWindow(browser);
    const { page, ui } = w;
    page.setDefaultTimeout(5000);
    await post({ t: 'setPref', name: 'tabLayout', value: 'horizontal' });
    const tabs = ui.locator('[role=tab]');
    await until(async () => (await tabs.count()) === 1);
    for (let n = 2; n <= 6; n++) {
      await post({ t: 'newTab', text: `https://site${n}.test/` });
      await until(async () => (await tabs.count()) === n);
    }
    // The second plays, the third is muted, and neither is active.
    const list = (await regions()).tabs;
    const [playing, muted] = [list[1].id, list[2].id];
    await fire('sound', 'on', { tab: playing });
    await fire('sound', 'on', { tab: muted });
    await post({ t: 'muteTab', id: muted, on: true });
    await until(async () => (await regions()).tabs.filter((t) => t.audible).length === 2 && (await regions()).tabs.some((t) => t.muted));

    const seen = async (tab) => {
      const el = ui.locator(`[role=tab][data-tab="${tab}"]`);
      return {
        width: Math.round((await el.boundingBox()).width),
        button: await el.locator('[data-sound]').isVisible(),
        badge: await el.locator('.sound-badge').isVisible(),
      };
    };
    let wide = 0;
    let narrow = 0;
    for (const width of [1400, 1100, 900, 800, 760, 720, 680, 640]) {
      await page.setViewportSize({ width, height: 500 });
      await until(async () => (await regions()).window.W === width);
      await settle(page);
      if (width === 1400) {
        const got = await tabs.evaluateAll((all) => all.map((el) => Math.round(el.getBoundingClientRect().width)));
        check(`${id}: six tabs in a wide window keep their usual width, far from the least`, got.length === 6 && got.every((v) => v >= 150), got.join(' '));
      }
      for (const [what, tab] of [['playing', playing], ['muted', muted]]) {
        const s = await seen(tab);
        if (s.button) wide++;
        if (s.badge) narrow++;
        check(`${id}: ${what}, a tab ${s.width}px wide has the button or the badge, one of them`, s.button !== s.badge, JSON.stringify(s));
        check(`${id}: ${what}, at ${s.width}px it is the ${s.width >= 100 ? 'button' : s.width <= 92 ? 'badge' : 'one or the other'}`, s.width >= 100 ? s.button : s.width <= 92 ? s.badge : true, JSON.stringify(s));
      }
      for (const theme of ['light', 'dark']) {
        await post({ t: 'setPref', name: 'theme', value: theme });
        await settle(page);
        await page.screenshot({ path: path.join(out, `sound-${id}-${width}-${theme}.png`), clip: { x: 0, y: 0, width, height: 110 } });
      }
    }
    check(`${id}: both were seen, the button and the badge`, wide > 0 && narrow > 0, `${wide} buttons, ${narrow} badges`);
    check(`${id}: it logged no errors`, w.errors.length === 0, w.errors.join(' | '));
    await page.close();
    await lib.stop();
  }
  await browser.close();
  await lib.done();
})();
