// A tab's sound mark where room is short (docs/popout-video.md): in tabs on top, the button
// while its title keeps 40px beside it, and in a narrower tab the badge on its icon,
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
  // The width under which the badge stands for the button.
  for (const [id, least] of [['pbshell', 128], ['fxshell', 140]]) {
    await lib.start([`-use=${id}`]);
    const w = await lib.openWindow(browser);
    const { page, ui } = w;
    page.setDefaultTimeout(5000);
    await post({ t: 'setPref', name: 'tabLayout', value: 'horizontal' });
    const tabs = ui.locator('[role=tab]');
    await until(async () => (await tabs.count()) === 1);
    const shoot = async (name, width) => {
      for (const theme of ['light', 'dark']) {
        await post({ t: 'setPref', name: 'theme', value: theme });
        await settle(page);
        await page.screenshot({ path: path.join(out, `sound-${id}-${name}-${theme}.png`), clip: { x: 0, y: 0, width, height: 110 } });
      }
    };
    await page.setViewportSize({ width: 900, height: 500 });
    await until(async () => (await regions()).window.W === 900);
    await shoot('one-tab', 900);
    for (let n = 2; n <= 6; n++) {
      await post({ t: 'newTab', text: `https://site${n}.test/` });
      await until(async () => (await tabs.count()) === n);
    }
    // The second plays and the third is muted, with no icon; the fourth and fifth are the same
    // with one. None is active.
    const list = (await regions()).tabs;
    const icon = `data:image/svg+xml,${encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" rx="4" fill="#2563c9"/></svg>')}`;
    const cases = [['playing', 1], ['muted', 2], ['playing, with an icon', 3], ['muted, with an icon', 4]].map(([what, i]) => [what, list[i].id]);
    for (const [what, tab] of cases) {
      await fire('sound', 'on', { tab });
      if (what.startsWith('muted')) await post({ t: 'muteTab', id: tab, on: true });
      if (what.endsWith('icon')) await fire('favicon', icon, { tab });
    }
    const ready = await until(async () => {
      const now = (await regions()).tabs;
      return now.filter((t) => t.audible).length === 4 && now.filter((t) => t.muted).length === 2 && (await ui.locator('[role=tab] img').count()) === 2;
    });
    check(`${id}: four tabs play, two of them muted and two with an icon`, ready);

    const seen = async (tab) => {
      const el = ui.locator(`[role=tab][data-tab="${tab}"]`);
      return {
        width: Math.round((await el.boundingBox()).width),
        button: await el.locator('[data-sound]').isVisible(),
        badge: await el.locator('.sound-badge').isVisible(),
        title: Math.round(await el.locator('.title').evaluate((t) => t.getBoundingClientRect().width)),
        // How far the badge's middle is from the tab's, and from the left of the title.
        ...(await el.evaluate((row) => {
          const [t, b, text] = [row, row.querySelector('.sound-badge'), row.querySelector('.title')].map((e) => e && e.getBoundingClientRect());
          return b && b.width ? { size: b.width, off: Math.round(b.top + b.height / 2 - t.top - t.height / 2), before: Math.round(text.left - b.left) } : {};
        })),
      };
    };
    let wide = 0;
    let narrow = 0;
    for (const width of [1400, 1100, 1000, 900, 800, 720, 640]) {
      await page.setViewportSize({ width, height: 500 });
      await until(async () => (await regions()).window.W === width);
      await settle(page);
      if (width === 1400) {
        const got = await tabs.evaluateAll((all) => all.map((el) => Math.round(el.getBoundingClientRect().width)));
        check(`${id}: six tabs in a wide window keep their usual width, far from the least`, got.length === 6 && got.every((v) => v >= 150), got.join(' '));
      }
      for (const [what, tab] of cases) {
        const s = await seen(tab);
        if (s.button) wide++;
        if (s.badge) narrow++;
        check(`${id}: ${what}, a tab ${s.width}px wide has the button or the badge, one of them`, s.button !== s.badge, JSON.stringify(s));
        check(`${id}: ${what}, at ${s.width}px it is the ${s.width >= least ? 'button' : 'badge'}`, s.width >= least ? s.button : s.badge, JSON.stringify(s));
        if (s.button) check(`${id}: ${what}, at ${s.width}px the title keeps 40px beside the button`, s.title >= 40, JSON.stringify(s));
        if (s.badge && id === 'pbshell' && !what.endsWith('icon')) {
          check(`${id}: ${what}, at ${s.width}px the badge stands where an icon would, 16px, level with the title`, s.size === 16 && s.off === 0 && s.before === 24, JSON.stringify(s));
        }
      }
      await shoot(width, width);
    }
    check(`${id}: both were seen, the button and the badge`, wide > 0 && narrow > 0, `${wide} buttons, ${narrow} badges`);
    check(`${id}: it logged no errors`, w.errors.length === 0, w.errors.join(' | '));
    await page.close();
    await lib.stop();
  }
  await browser.close();
  await lib.done();
})();
