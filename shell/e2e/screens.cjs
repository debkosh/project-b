// The screen catalogue's runner (docs/screens.md): brings up every entry of
// shell/e2e/screens.json in every web shell it is for, on the mock engine, light and dark, and
// writes build/screens/index.html, the entries by kind, each with its when-line and a picture
// per shell. An entry whose "shows" never comes fails, by its id and shell.
//
// Run: node shell/e2e/screens.cjs [entry id or shell id]...   (from the repo root, after
// `npm run build` in shell/). With ids, only those entries or shells. --from=<entry id> starts
// at that entry, in the catalogue's order, to carry on a run that was stopped: each entry ends
// with a "done <id>" line, so the next one is the one after the log's last.
//
// The steps are data, the same for every shell and for the native one's runner
// (tools/drive_android.py): send (a message to Go, as a shell sends it), fire (what a page or
// the user does, /mock/fire, in the tab shown), click, hold (a phone's long press, a right
// click here), key, type, extension (the test extension installed), and wait (ms, "loaded", or a
// role and name to show). A step
// {"phone": true} keeps the entry to phone shells, {"desktop": true} to the others.

const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');
const lib = require('./lib.cjs');

const registry = JSON.parse(fs.readFileSync(path.join(lib.root, 'core/shells/registry.json'), 'utf8'));
const entries = JSON.parse(fs.readFileSync(path.join(__dirname, 'screens.json'), 'utf8'));
const out = path.join(lib.root, 'build/screens');
const PHONE = { width: 412, height: 915 };
const DESKTOP = { width: 1100, height: 700 };

// A name as JSON gives it: a plain string matches exactly, "/…/" is a pattern.
const named = (name) => (typeof name === 'string' && name.length > 1 && name.startsWith('/') && name.endsWith('/') ? new RegExp(name.slice(1, -1)) : name);
// What a step or "shows" points at: a role and name, in the shell's frame unless "in" (the
// target's or the entry's) says the settings page, "settings", or another of our pages
// shown, "page". An alert or a status has no name of its own: its name is its text. A list
// of targets is any of them, for a screen whose control is named or shaped apart in some
// shells (the address is a textbox on a phone and a combobox on a desktop).
function locate(w, entry, target) {
  if (Array.isArray(target)) return target.map((t) => locate(w, entry, t)).reduce((a, b) => a.or(b)).first();
  const { role, name, in: where = entry.in } = target;
  const root = where === 'settings' ? w.settings : where === 'page' ? w.page.frameLocator('iframe.our-page[style*="block"]') : w.ui;
  if (name === undefined) return root.getByRole(role).first();
  if (role === 'alert' || role === 'status') return root.getByRole(role).filter({ hasText: named(name) }).first();
  return root.getByRole(role, { name: named(name), exact: typeof named(name) === 'string' }).first();
}

// Whether an entry is for a shell: its phone or desktop step agrees with the shell. Which
// shells have it is not the catalogue's to say: the run finds out, and writes each shell's
// own list.
function isFor(entry, shell) {
  if (entry.steps.some((s) => s.phone) && !shell.phone) return false;
  if (entry.steps.some((s) => s.desktop) && shell.phone) return false;
  return true;
}

// Whether the runner brings an entry up: it has steps and something of the shell's to show.
const runs = (entry) => entry.steps.length > 0 && [entry.shows].flat().some((t) => t.role);

async function step(s, entry, w, phone) {
  const { page } = w;
  const active = async () => {
    const r = await lib.regions();
    return r.tabs.find((t) => t.id === r.active);
  };
  if (s.send) {
    await fetch(`${lib.base}/shell/send?window=1`, { method: 'POST', body: JSON.stringify(s.send) });
  } else if (s.fire) {
    const [kind, value = ''] = s.fire;
    await lib.fire(kind, value, { tab: (await active())?.id ?? 0 });
  } else if (s.click) {
    const target = locate(w, entry, s.click);
    await (phone ? target.tap() : target.click());
  } else if (s.hold) {
    await locate(w, entry, s.hold).click({ button: 'right' });
  } else if (s.key) {
    await page.keyboard.press(s.key);
  } else if (s.type !== undefined) {
    await page.keyboard.type(s.type);
  } else if (s.extension) {
    await lib.loadExtension();
  } else if (s.wait !== undefined) {
    if (typeof s.wait === 'number') await new Promise((r) => setTimeout(r, s.wait));
    else if (s.wait === 'loaded') await lib.until(async () => !(await active())?.loading, 10000);
    else await locate(w, entry, s.wait).waitFor({ state: 'visible', timeout: 10000 });
  } else if (!s.phone && !s.desktop) {
    throw new Error(`a step with no verb this runner knows: ${JSON.stringify(s)}`);
  }
}

(async () => {
  const from = process.argv.slice(2).find((a) => a.startsWith('--from='))?.slice('--from='.length);
  const only = process.argv.slice(2).filter((a) => !a.startsWith('--from='));
  if (from && !entries.some((e) => e.id === from)) throw new Error(`--from: no entry ${from}`);
  const shells = registry.filter((s) => !s.native && (!only.some((o) => registry.some((r) => r.id === o)) || only.includes(s.id)));
  const chosen = entries
    .slice(from ? entries.findIndex((e) => e.id === from) : 0)
    .filter((e) => !only.some((o) => entries.some((x) => x.id === o)) || only.includes(e.id));
  fs.rmSync(out, { recursive: true, force: true });
  fs.mkdirSync(out, { recursive: true });
  const browser = await chromium.launch();
  const shown = {};
  for (const entry of chosen) {
    shown[entry.id] = {};
    // An entry with no steps yet, or one the OS or engine draws with nothing of the shell's to
    // find (an empty "shows"), is listed, with its todo, and run nowhere.
    if (!runs(entry)) continue;
    for (const shell of shells.filter((s) => isFor(entry, s))) {
      // A profile of its own, with what "start" puts in it, and the mock started with its
      // args: a flag on, a crash last time, the platform (-platform=linux).
      fs.rmSync(lib.profile, { recursive: true, force: true });
      fs.mkdirSync(lib.profile);
      for (const [file, body] of Object.entries(entry.start?.files || {})) {
        fs.mkdirSync(path.dirname(path.join(lib.profile, file)), { recursive: true });
        fs.writeFileSync(path.join(lib.profile, file), typeof body === 'string' ? body : JSON.stringify(body));
      }
      await lib.start([`-use=${shell.id}`, ...(entry.start?.args || [])]);
      const phone = !!shell.phone;
      const w = await lib.openWindow(browser, { viewport: phone ? PHONE : DESKTOP, hasTouch: phone });
      const { page } = w;
      page.setDefaultTimeout(10000);
      let ok = false;
      let why = '';
      // Which step it got to, so a failure says where it stopped, with a picture of it.
      let at = 'start';
      try {
        await lib.until(async () => (await lib.regions()).shell === shell.id, 10000);
        for (const [i, s] of entry.steps.entries()) {
          at = `step ${i + 1} ${JSON.stringify(s).slice(0, 80)}`;
          await step(s, entry, w, phone);
        }
        at = 'shows';
        await locate(w, entry, entry.shows).waitFor({ state: 'visible', timeout: 10000 });
        for (const scheme of ['light', 'dark']) {
          await page.emulateMedia({ colorScheme: scheme });
          await lib.settle(page);
          await page.screenshot({ path: path.join(out, `${entry.id}-${shell.id}-${scheme}.png`) });
        }
        ok = true;
      } catch (e) {
        why = `at ${at}: ${e.message.split('\n')[0]}`;
        await page.screenshot({ path: path.join(out, `${entry.id}-${shell.id}-failed.png`) }).catch(() => {});
      }
      lib.check(`${entry.id} shows in ${shell.id}`, ok, why);
      shown[entry.id][shell.id] = ok;
      await page.close();
      await lib.stop();
    }
    console.log(`done ${entry.id}`);
  }
  await browser.close();
  fs.writeFileSync(path.join(out, 'index.html'), gallery(chosen, shown));
  // Each shell's own copy: the entries it showed and those it didn't.
  for (const shell of shells) {
    const of = (want) => chosen.filter((e) => shown[e.id][shell.id] === want).map((e) => e.id);
    fs.writeFileSync(path.join(out, `${shell.id}.json`), JSON.stringify({ shows: of(true), missing: of(false) }, null, 1) + '\n');
  }
  console.log(`\n${path.relative(lib.root, path.join(out, 'index.html'))}`);
  await lib.done();
})();

// The page of pictures: the entries by kind, each with its when-line and its shells' pictures.
function gallery(chosen, shown) {
  const esc = (t) => String(t).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
  const kinds = [...new Set(chosen.map((e) => e.kind))].sort();
  const body = kinds.map((kind) => {
    const items = chosen.filter((e) => e.kind === kind).map((e) => {
      const pics = Object.entries(shown[e.id]).map(([shell, ok]) => ok
        ? `<figure><figcaption>${esc(shell)}</figcaption><picture><source srcset="${esc(`${e.id}-${shell}-dark.png`)}" media="(prefers-color-scheme: dark)"><img src="${esc(`${e.id}-${shell}-light.png`)}" alt="${esc(`${e.name} in ${shell}`)}" loading="lazy"></picture></figure>`
        : `<figure class="failed"><figcaption>${esc(shell)}</figcaption><p>Didn't show</p></figure>`).join('');
      const todo = runs(e) ? '' : `<p class="todo">Not brought up yet: ${esc(e.todo || 'no steps')}</p>`;
      return `<section id="${esc(e.id)}"><h3>${esc(e.name)} <code>${esc(e.id)}</code></h3><p>${esc(e.when)}</p>${todo}<div class="pics">${pics}</div></section>`;
    }).join('');
    return `<h2>${esc(kind)}</h2>${items}`;
  }).join('');
  return `<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Screens</title>
<style>
:root { color-scheme: light dark; --bg: #fff; --fg: #1d1d1f; --muted: #6e6e73; --line: #e5e5ea; }
@media (prefers-color-scheme: dark) { :root { --bg: #161618; --fg: #f2f2f7; --muted: #98989d; --line: #2c2c2e; } }
body { margin: 0; padding: 16px; background: var(--bg); color: var(--fg); font: 15px/1.45 system-ui, sans-serif; }
h2 { text-transform: capitalize; border-bottom: 1px solid var(--line); padding-bottom: 4px; }
h3 code { color: var(--muted); font-weight: normal; font-size: 13px; }
section > p { color: var(--muted); }
.todo { font-style: italic; }
.pics { display: flex; gap: 12px; overflow-x: auto; padding-bottom: 8px; }
figure { margin: 0; flex: none; }
figcaption { font-size: 13px; color: var(--muted); }
img { height: 420px; border: 1px solid var(--line); border-radius: 8px; }
.failed p { width: 190px; height: 420px; display: grid; place-items: center; border: 1px dashed #d70015; border-radius: 8px; color: #d70015; margin: 0; }
</style>
<h1>Screens</h1><p>Every screen in docs/screens.md, brought up from its steps in each shell. Light or dark follows this page's.</p>${body}`;
}
