// The picture behind the new tab and the panel that chooses it (docs/wallpapers.md), in every
// web shell on the mock engine: Plain until a scene is chosen; the scenes, a part's colour on
// the slider, Reset, the ready-made sets, the sun and moon held, and Movement; kept across tabs and a
// restart; and Settings' Background. It leaves screenshots in build/e2e/background-*.png.
// Run: node shell/e2e/background.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, fire, regions, settle, until } = lib;

const shot = (name) => path.join(lib.out, `background-${name}.png`);
const saved = () => {
  try {
    return JSON.parse(fs.readFileSync(path.join(lib.profile, 'prefs.json'), 'utf8')).background || {};
  } catch {
    return {};
  }
};
const send = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });
const plain = () => send({ t: 'setPref', name: 'background', value: '{"scene":"","looks":{}}' });

(async () => {
  const browser = await chromium.launch();
  for (const id of ['pbshell', 'fxshell', 'arshell', 'mnshell', 'tmshell', 'mwshell']) {
    if (process.env.ONLY && process.env.ONLY !== id) continue;
    const phone = id === 'mwshell';
    fs.rmSync(path.join(lib.profile, 'prefs.json'), { force: true });
    await lib.start([`-use=${id}`]);
    // Two pixels for each point, as a Retina Mac and a phone have.
    let w = await lib.openWindow(browser, phone ? { viewport: { width: 412, height: 915 }, hasTouch: true, scale: 2 } : { scale: 2 });
    const { page, ui } = w;
    page.setDefaultTimeout(5000);
    const named = (what) => `${id}: ${what}`;
    await until(async () => (await regions()).shell === id, 10000);
    // Something to list, so the sections show.
    for (const site of ['one', 'two', 'three']) await send({ t: 'newTab', text: `https://${site}.test/` });
    await until(async () => (await regions()).tabs.length >= 4);
    // A new tab asks for the sites visited most once, as it opens: the visits must be in by then.
    await page.waitForTimeout(1000);
    await send({ t: 'newTab' });
    const back = ui.locator('[data-background]').last();
    const picture = () => back.evaluate((e) => e.style.backgroundImage.slice(0, 40));
    const whole = () => back.evaluate((e) => e.style.backgroundImage);
    const open = ui.getByRole('button', { name: 'Background', exact: true });
    const panel = phone ? ui.getByRole('dialog', { name: 'Background' }) : ui.getByRole('region', { name: 'Background' });
    const press = (name) => panel.getByRole('button', { name, exact: true }).click();
    await until(() => open.isVisible());
    check(named('a new tab is plain, with a Background button'), (await picture()) === '' && (await back.getAttribute('data-scene')) === null);

    // A real press: Curve's command bar is open over a new tab, and lets this one through.
    const spot = await open.boundingBox();
    await page.mouse.click(spot.x + spot.width / 2, spot.y + spot.height / 2);
    check(named('the button opens the panel, Plain chosen'), await until(() => panel.getByRole('button', { name: 'Plain', pressed: true }).isVisible()));
    check(named('eighteen scenes, Plain first'), (await panel.getByRole('group', { name: 'Scenes' }).getByRole('button').count()) === 18);
    check(named('with Plain there are no colours'), !(await panel.getByRole('slider').first().isVisible()));
    await press('Dunes');
    check(named('a scene shows behind the page at once'), await until(async () => (await picture()).includes('data:image/jpeg')));
    check(named('and is kept'), await until(() => saved().scene === 'dunes'));
    // The picture has the screen's own pixels: a shell's own background rule must not undo its fit,
    // or a sharp screen shows only a corner of it.
    const fit = () => back.evaluate((e) => `${getComputedStyle(e).backgroundSize} ${getComputedStyle(e).backgroundPosition}`);
    check(named('the picture fits the page on a sharp screen too'), (await fit()) === 'cover 50% 50%', await fit());
    const hue = panel.getByRole('slider', { name: 'Sky colour' });
    check(named('its parts: sky, dunes, sun and moon'), await until(async () => (await panel.getByRole('group', { name: 'Parts' }).innerText()).replace(/\s+/g, ' ') === 'Sky Dunes Sun Moon'));

    // The slider: a drag shows as it goes and is kept when let go; keys step it.
    const own = await whole();
    await hue.scrollIntoViewIfNeeded();
    const r = await hue.boundingBox();
    await page.mouse.move(r.x + r.width * 0.2, r.y + r.height / 2);
    await page.mouse.down();
    await page.mouse.move(r.x + r.width * 0.6, r.y + r.height / 2, { steps: 6 });
    check(named('the page follows the slider'), await until(async () => (await whole()) !== own));
    check(named('nothing is kept while it is dragged'), !saved().looks?.dunes);
    await page.mouse.up();
    check(named('let go, the sky is kept, and only the sky'), await until(() => {
      const c = saved().looks?.dunes?.colours;
      return !!c && /^#/.test(c[0]) && !c[1] && !c[2] && !c[3];
    }), JSON.stringify(saved()));
    const before = Number(await hue.inputValue());
    await hue.focus();
    await page.keyboard.press('ArrowRight');
    check(named('an arrow turns it 5 degrees'), Math.abs(Number(await hue.inputValue()) - before - 5) <= 1, `${before} to ${await hue.inputValue()}`);
    check(named('its value is a colour word'), /^[A-Z][a-z]+$/.test(await hue.getAttribute('aria-valuetext')));
    await until(() => panel.getByRole('button', { name: 'Reset Sky' }).isEnabled());
    await press('Reset Sky');
    check(named("Reset gives the scene's own sky back"), await until(() => !saved().looks?.dunes) && await until(async () => (await whole()) === own));

    // A part's colour shows whatever the time: the sun by night, the moon by day.
    await press('Sun');
    await settle(page);
    await press('Moon');
    check(named('Moon picks the slider for the moon'), await panel.getByRole('slider', { name: 'Moon colour' }).isVisible());

    const sets = panel.getByRole('group', { name: 'Ready-made colours' }).getByRole('button');
    check(named('six ready-made sets'), (await sets.count()) === 6);
    const names = await sets.evaluateAll((all) => all.map((b) => b.title));
    await sets.nth(3).click();
    check(named('a set colours every part'), await until(() => saved().looks?.dunes?.colours.every((c) => c) && saved().looks.dunes.strong));
    check(named('and shows as chosen'), await until(async () => (await sets.nth(3).getAttribute('aria-pressed')) === 'true'));
    await press('Shuffle');
    check(named('Shuffle brings six others'), await until(async () => String(await sets.evaluateAll((all) => all.map((b) => b.title))) !== String(names)));

    // Another scene, and back: each keeps its own colours.
    await press('Aura');
    check(named('a scene with no sky has no sun and moon switch'), await until(async () => !(await panel.getByRole('switch', { name: 'Sun and moon follow the time' }).isVisible())));
    await press('Dunes');
    check(named('back on Dunes, its colours are as they were'), await until(() => saved().scene === 'dunes' && !!saved().looks?.dunes?.strong));

    const follow = panel.getByRole('switch', { name: 'Sun and moon follow the time' });
    await until(() => follow.isVisible());
    await follow.uncheck();
    const time = panel.getByRole('slider', { name: 'Time' });
    check(named('held, the time and the moon have sliders'), await until(async () => (await time.isVisible()) && (await panel.getByRole('slider', { name: 'Moon phase' }).isVisible())));
    await time.fill('21');
    check(named('the time is kept'), await until(() => saved().held && saved().hour === 21));
    await panel.getByRole('slider', { name: 'Moon phase' }).fill('0.25');
    check(named('and the moon, by its name'), await until(async () => saved().phase === 0.25 && (await panel.getByRole('slider', { name: 'Moon phase' }).getAttribute('aria-valuetext')) === 'First quarter'));
    await settle(page);
    await page.screenshot({ path: shot(`${id}-panel`) });

    // Movement: off at first, only where something can move, and nothing drawn again for it.
    const movement = panel.getByRole('switch', { name: 'Movement' });
    check(named('a scene where nothing moves has no Movement'), !(await movement.isVisible()));
    await press('Clouds');
    check(named('Clouds has it, off'), await until(() => movement.isVisible()) && !(await movement.isChecked()));
    const pieces = back.locator('.ui-background-moves > div');
    check(named('off, nothing lies over the picture'), (await pieces.count()) === 0);
    const at = () => pieces.first().evaluate((e) => e.getBoundingClientRect().left);
    await movement.check();
    check(named('on, it is kept, and its clouds are there'), await until(async () => saved().moving === true && (await pieces.count()) === 2));
    const drawn = await whole();
    const first = await at();
    check(named('they move'), await until(async () => (await at()) > first + 1, 5000));
    check(named('and the picture under them is the same one'), (await whole()) === drawn);
    await page.screenshot({ path: shot(`${id}-moving`) });
    const running = () => pieces.evaluateAll((all) => all.some((e) => e.getAnimations().some((a) => a.playState === 'running')));
    await page.keyboard.press('x');
    // A pause takes the next frame: where they rest is read after it.
    const stopped = await until(async () => !(await running()), 1000);
    await settle(page);
    const rested = await at();
    check(named('a letter typed stops them where they are'), stopped && (await until(async () => Math.abs((await at()) - rested) > 0.5, 700)) === false);
    await movement.uncheck();
    check(named('off again, they are gone'), await until(async () => (await pieces.count()) === 0 && saved().moving === false));
    await movement.check();
    await until(async () => (await pieces.count()) === 2);
    check(named('on again, they go on from where they were'), Math.abs((await at()) - rested) < 40, `${rested} to ${await at()}`);
    await press('Dunes');
    check(named('another scene takes them away'), await until(async () => (await pieces.count()) === 0));

    if (phone) await send({ t: 'backKey' });
    else await page.keyboard.press('Escape');
    if (phone && !(await until(async () => !(await panel.isVisible()), 1000))) await page.keyboard.press('Escape');
    check(named('Escape closes the panel'), await until(async () => !(await panel.isVisible())));
    await until(async () => (await picture()).includes('data:'));
    await settle(page);
    await page.screenshot({ path: shot(`${id}-light`) });
    // Down the page's left edge, clear of its cards, the screen has what the picture has there.
    const seen = await page.screenshot({ clip: await back.boundingBox() });
    const apart = await page.evaluate(async (srcs) => {
      const [a, b] = await Promise.all(srcs.map(async (src) => {
        const image = new Image();
        image.src = src;
        await image.decode();
        const c = Object.assign(document.createElement('canvas'), { width: 100, height: 100 }).getContext('2d');
        c.drawImage(image, 0, 0, 100, 100);
        return c.getImageData(1, 0, 1, 80).data;
      }));
      return Math.round(a.reduce((sum, v, i) => sum + Math.abs(v - b[i]), 0) / 80);
    }, [`data:image/png;base64,${seen.toString('base64')}`, (await whole()).slice(5, -2)]);
    check(named('the whole scene shows, not a corner of it'), apart < 12, `${apart} apart`);
    if (process.env.APART) console.log(`     ${id}: ${apart} apart`);
    // Read before dark is asked for: it can come at once.
    const light = await whole();
    await send({ t: 'setPref', name: 'theme', value: 'dark' });
    check(named('the picture follows the theme'), await until(async () => (await whole()) !== light));
    await settle(page);
    await page.screenshot({ path: shot(`${id}-dark`) });
    await send({ t: 'setPref', name: 'theme', value: 'light' });

    const colours = saved().looks;
    // It asks again as the sky moves, and never while hidden. The clock is the test's own.
    let asks = 0;
    const count = (r) => (asks += /"t":"background"/.test(r.postData() || '') ? 1 : 0);
    page.on('request', count);
    const hide = (hidden) => back.evaluate((e, now) => {
      Object.defineProperty(document, 'hidden', { value: now, configurable: true });
      document.dispatchEvent(new Event('visibilitychange'));
    }, hidden);
    await page.clock.install();
    // From quiet: the theme's own asks, just before, are not to be counted.
    await until(async () => (await whole()) === light);
    await settle(page);
    asks = 0;
    await hide(false);
    await until(() => asks === 1);
    await settle(page);
    await page.clock.runFor(6 * 60000);
    check(named('shown, it is asked for again within five minutes'), await until(() => asks === 2), `${asks} asks`);
    await hide(true);
    await page.clock.runFor(30 * 60000);
    check(named('hidden, it is not asked for in half an hour'), asks === 2, `${asks} asks`);
    await hide(false);
    check(named('shown again, it is asked for at once'), await until(() => asks === 3), `${asks} asks`);
    page.off('request', count);

    // The next new tab opens with the picture; Settings' Background opens the panel on one.
    await until(async () => (await whole()) === light);
    // Over a new tab the pieces keep clear of the cards; where the system asks for less motion
    // there are none.
    await send({ t: 'setPref', name: 'background', value: JSON.stringify({ ...saved(), scene: 'clouds', moving: true }) });
    const layer = ui.locator('.ui-background-moves').last();
    check(named('a new tab plays them, cut out round its cards'), await until(async () => (await layer.count()) === 1 && /evenodd/.test(await layer.evaluate((e) => e.style.clipPath))));
    const playing = () => layer.evaluate((e) => e.getAnimations({ subtree: true }).some((a) => a.playState === 'running'));
    check(named('they are moving'), await until(playing));
    await hide(true);
    check(named('hidden, they stop'), await until(async () => !(await playing()), 1000));
    await hide(false);
    check(named('shown again, they stay at rest'), !(await until(playing, 1500)));
    let old = (await regions()).active;
    await send({ t: 'newTab' });
    // The one before goes first, with its own at rest.
    await until(async () => (await regions()).active !== old);
    check(named('the next new tab plays its own'), await until(async () => (await layer.count()) === 1 && (await playing())));
    // Another window in use, as when one covers it.
    await back.evaluate(() => window.dispatchEvent(new Event('blur')));
    check(named('another window in use, they stop'), await until(async () => !(await playing()), 1000));
    // Another tab in front takes the new tab's page away with them. So this can fail only in a
    // shell that keeps the page behind the other tab.
    const site = (await regions()).tabs.find((t) => t.url).id;
    old = (await regions()).active;
    await send({ t: 'activateTab', id: site });
    check(named('behind another tab nothing moves'), await until(async () => (await ui.locator('.ui-background-moves').count()) === 0 || !(await playing())));
    await send({ t: 'activateTab', id: old });
    await until(async () => (await regions()).active === old);
    await page.emulateMedia({ reducedMotion: 'reduce' });
    old = (await regions()).active;
    await send({ t: 'newTab' });
    await until(async () => (await regions()).active !== old);
    await settle(page);
    check(named('with motion reduced nothing moves'), await until(async () => (await picture()).includes('data:')) && (await until(async () => (await layer.count()) > 0, 1500)) === false);
    await page.emulateMedia({ reducedMotion: null });
    await send({ t: 'setPref', name: 'background', value: JSON.stringify({ ...saved(), scene: 'dunes', moving: false, looks: colours }) });
    await until(async () => (await whole()) === light);
    await send({ t: 'newTab' });
    check(named('the next new tab has it'), await until(async () => (await ui.locator('[data-background]').last().evaluate((e) => e.style.backgroundImage)) === light));
    check(named('and what it lists, on the card'), await until(() => ui.getByText(/^frequently visited$/i).last().isVisible()));
    if (id === 'pbshell') {
      // A split's other page, empty, has it too.
      const [a, b] = (await regions()).tabs.filter((t) => !t.url).map((t) => t.id).slice(-2);
      await send({ t: 'splitTab', id: a, with: b, side: 'left' });
      check(named('both empty pages of a split have it'), await until(async () => (await ui.locator('.pane [data-background]').evaluateAll((all) => all.filter((e) => e.style.backgroundImage.includes('data:')).length)) === 2));
      await settle(page);
      await page.screenshot({ path: shot(`${id}-split`) });
      await send({ t: 'unsplitTab', id: a });
      await until(async () => (await ui.locator('[data-background]').count()) === 1);
    }
    if (id === 'arshell') {
      const scrim = ui.locator('.scrim');
      check(named('the command bar over it leaves the picture its own colours'), await until(async () => (await scrim.evaluate((e) => getComputedStyle(e).backgroundColor)) === 'rgba(0, 0, 0, 0)'));
      const gap = async () => (await ui.locator('[data-background] .ui-new-tab').last().boundingBox()).y - (await scrim.locator('.bar').evaluate((e) => e.getBoundingClientRect().bottom));
      check(named("and the page's card starts under the bar"), await until(async () => (await gap()) >= 0), String(await gap()));
    }
    await fire('menu', 'app.settings');
    const row = w.settings.getByRole('button', { name: 'Choose…' });
    if (phone) await w.settings.getByRole('button', { name: /^Appearance/ }).click();
    else await w.settings.getByRole('button', { name: 'Appearance' }).first().click();
    await row.click();
    check(named("Settings' Background opens the panel on a new tab"), await until(() => panel.isVisible()));
    if (id === 'arshell') check(named('with no command bar over it'), await until(async () => (await ui.locator('.scrim').count()) === 0));
    await until(() => panel.getByRole('button', { name: 'Plain' }).isVisible());
    await press('Plain');
    check(named('Plain takes the picture away, and forgets no colours'), await until(async () => (await ui.locator('[data-background]').last().getAttribute('data-scene')) === null && saved().scene === '' && !!saved().looks?.dunes));
    check(named('no errors'), w.errors.length === 0, w.errors.join('\n'));
    await plain();
    await page.close();
    await lib.stop();
  }
  await browser.close();
  lib.done();
})();
