// The sound of tabs in a closed folder or group (docs/popout-video.md), in Standard's sidebar
// and strip and in Curve's sidebar, on the mock engine: its row has one speaker for the tabs it
// hides, which mutes those heard and unmutes them, without opening it or going anywhere; the
// active tab, which still shows, isn't counted, nor are those in a split with it; opened, the marks are the tabs' own. Then
// folders of pinned tabs, one in another. Leaves pictures, light and dark, in build/e2e.
// Run: node shell/e2e/closed-sound.cjs   (from the repo root, after `npm run build` in shell/)

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');
const { check, fire, out, regions, settle, until } = lib;

const post = (m) => fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(m) });

// News is in Outer, Mail and Maps in Inner, in it; both closed.
const planted = [
  { id: 'outer', workspace: '', title: 'Outer', isFolder: true, closed: true },
  { id: 'news', workspace: '', folder: 'outer', url: 'https://news.example/', title: 'News' },
  { id: 'inner', workspace: '', folder: 'outer', title: 'Inner', isFolder: true, closed: true },
  { id: 'mail', workspace: '', folder: 'inner', url: 'https://mail.example/', title: 'Mail' },
];

(async () => {
  const browser = await chromium.launch();
  for (const [id, layout] of [['pbshell', 'vertical'], ['pbshell', 'horizontal'], ['arshell', '']]) {
    fs.writeFileSync(path.join(lib.profile, 'pins.json'), JSON.stringify(planted));
    await lib.start([`-use=${id}`]);
    const w = await lib.openWindow(browser, { viewport: { width: 1000, height: 600 } });
    const { page, ui } = w;
    page.setDefaultTimeout(5000);
    const say = (what) => `${id}${layout === 'horizontal' ? ', tabs on top' : ''}: ${what}`;
    if (layout) await post({ t: 'setPref', name: 'tabLayout', value: layout });
    for (let n = 1; n <= 4; n++) {
      await post({ t: 'newTab', text: `https://site${n}.test/` });
      await until(async () => (await regions()).tabs.length === n + 1);
    }
    // Each loaded first, as a page that has loaded gives its own title.
    await until(async () => (await regions()).tabs.slice(1).every((t) => !t.loading && t.title.startsWith('Mock ')));
    const ids = (await regions()).tabs.map((t) => t.id);
    const goTab = async (tab) => (await regions()).tabs.find((t) => t.id === tab);
    const [away, a, b, c] = ids;
    for (const [tab, title] of [[a, 'Song'], [b, 'Talk'], [c, 'A long title that would not fit beside the speaker']]) await fire('title', title, { tab });
    await post({ t: 'createGroup', ids: [a, b, c] });
    await until(async () => !!(await goTab(c)).group);
    const group = (await goTab(c)).group;
    await post({ t: 'editGroup', group, name: 'A group with a name far too long for its row', collapsed: true });
    await post({ t: 'activateTab', id: away });

    // The row that opens and closes it, and its mark beside it.
    const row = (name) => ui.locator('[aria-expanded]').filter({ hasText: name });
    const mark = (name) => ui.locator('.folded').filter({ has: ui.locator('[aria-expanded]').filter({ hasText: name }) }).locator('[data-sound]');
    const says = (name, want) => until(async () => (await mark(name).count() ? await mark(name).getAttribute('aria-label') : '') === want);
    const now = async (name) => (await mark(name).count() ? await mark(name).getAttribute('aria-label') : 'no mark');
    const G = 'A group';
    const closed = async (name) => (await row(name).getAttribute('aria-expanded')) === 'false';
    const muted = async (tab, on) => until(async () => !!(await goTab(tab)).muted === on);
    const shoot = async (name) => {
      for (const theme of ['light', 'dark']) {
        await post({ t: 'setPref', name: 'theme', value: theme });
        await settle(page);
        await page.screenshot({ path: path.join(out, `closed-sound-${id}${layout === 'horizontal' ? '-top' : ''}-${name}-${theme}.png`), clip: { x: 0, y: 0, width: 640, height: 360 } });
      }
    };

    check(say('the group is closed, with no speaker while nothing in it plays'), (await until(() => closed(G))) && (await says(G, '')), await now(G));
    await fire('sound', 'on', { tab: a });
    check(say('one hidden tab plays: the speaker names it'), await says(G, 'Mute Song'), await now(G));
    await fire('sound', 'on', { tab: b });
    check(say('two do: it says how many'), await says(G, 'Mute 2 tabs'), await now(G));
    check(say('and so does its tip'), (await mark(G).getAttribute('title')) === 'Mute 2 tabs', await mark(G).getAttribute('title'));
    await shoot('playing');

    // The name ends before the mark, the mark inside the row and clear of what follows it.
    const at = await row(G).evaluate((r) => {
      const box = (e) => (({ left, right, top, bottom }) => ({ left, right, top, bottom }))(e.getBoundingClientRect());
      const m = r.parentElement.querySelector('[data-sound]');
      const chevron = r.querySelector('.chevron');
      return { row: box(r), mark: box(m), name: box(r.querySelector('.title, .label, .chip-name')), chevron: chevron && box(chevron) };
    });
    check(say('the mark is in the row, after the name and clear of the chevron'),
      at.mark.top >= at.row.top && at.mark.bottom <= at.row.bottom && at.mark.right <= at.row.right && at.name.right <= at.mark.left &&
      (!at.chevron || at.chevron.right <= at.mark.left || at.chevron.left >= at.mark.right), JSON.stringify(at));

    await mark(G).click();
    check(say('a press mutes both'), (await muted(a, true)) && (await muted(b, true)));
    check(say('and it offers to unmute them'), await says(G, 'Unmute 2 tabs'), await now(G));
    check(say('the group still closed, the active tab as it was'), (await closed(G)) && (await regions()).active === away);
    await shoot('muted');
    await fire('sound', 'on', { tab: c });
    check(say('a third starts: the speaker is for the one heard'), await until(async () => /^Mute A long title/.test(await now(G))), await now(G));
    await fire('sound', '', { tab: c });
    check(say('and back once it stops'), await says(G, 'Unmute 2 tabs'), await now(G));

    // By the keyboard, as a tab's own.
    await mark(G).focus();
    await page.keyboard.press('Enter');
    check(say('Enter on it unmutes them'), (await muted(a, false)) && (await muted(b, false)) && (await says(G, 'Mute 2 tabs')), await now(G));
    check(say('and doesn\'t open the group'), await closed(G));

    await post({ t: 'activateTab', id: a });
    check(say('the active tab, still shown, isn\'t counted'), await says(G, 'Mute Talk'), await now(G));
    check(say('and has a speaker of its own'), await until(async () => (await ui.locator(`[role=tab][data-tab="${a}"] [data-sound]`).count()) === 1));
    // In a split with it, another shows as well, and hides with it.
    await post({ t: 'splitTab', id: b, with: a, side: 'right' });
    check(say('nor is one in a split with it, which still shows too'), await says(G, ''), await now(G));
    await fire('sound', 'on', { tab: c });
    check(say('one outside the split is'), await until(async () => /^Mute A long title/.test(await now(G))), await now(G));
    await fire('sound', '', { tab: c });
    await post({ t: 'activateTab', id: away });
    check(say('both count once another tab is active and the split hides'), await says(G, 'Mute 2 tabs'), await now(G));
    await post({ t: 'unsplitTab', id: b });
    await until(async () => !(await ui.locator(`[role=tab][data-tab="${b}"]`).count()));
    await says(G, 'Mute 2 tabs');

    await mark(G).click();
    await muted(b, true);
    await fire('sound', '', { tab: a });
    await fire('sound', '', { tab: b });
    check(say('muted tabs gone silent leave none on the closed group'), await says(G, ''), await now(G));
    await fire('sound', 'on', { tab: b });
    check(say('one that starts again brings it back, still muted'), await says(G, 'Unmute Talk'), await now(G));
    await fire('sound', '', { tab: b });
    await says(G, '');
    await row(G).click();
    check(say('opened, the group has none and its muted tabs show their own'),
      (await until(async () => (await ui.locator(`[role=tab][data-tab="${b}"] [data-sound]`).count()) === 1)) && (await mark(G).count()) === 0);

    // Folders of pinned tabs: the strip has none.
    if (layout !== 'horizontal') {
      await post({ t: 'openPin', pin: 'mail' });
      const pinned = async () => (await regions()).tabs.find((t) => t.pin === 'mail');
      await until(pinned);
      const mail = (await pinned()).id;
      await post({ t: 'activateTab', id: away });
      await until(async () => (await regions()).active === away);
      await fire('title', 'Inbox', { tab: mail });
      await fire('sound', 'on', { tab: mail });
      check(say('a tab two closed folders in shows on the outer one'), await until(async () => /^Mute /.test(await now('Outer'))), await now('Outer'));
      check(say('the inner one not there to show it'), (await row('Inner').count()) === 0);
      await post({ t: 'closePinFolder', pin: 'outer', closed: false });
      check(say('the outer one open, it is on the inner'), (await until(async () => /^Mute /.test(await now('Inner')))) && (await mark('Outer').count()) === 0, await now('Inner'));
      await shoot('folders');
      await mark('Inner').click();
      check(say('a press there mutes the tab, and leaves the folder closed'), (await muted(mail, true)) && (await closed('Inner')));
    }
    check(say('it logged no errors'), w.errors.length === 0, w.errors.join(' | '));
    await page.close();
    await lib.stop();
  }
  await browser.close();
  await lib.done();
})();
