// The stage around the real app: the intro, then the mock OS page (core/cmd/dev/os.html),
// the desktop the core drives, with the app's icon, its menu bar and its windows. While
// the visitor watches, a pointer opens the app and tours its shells through the real
// menu; any press or key hands over. A log says what the visitor did, what the OS did,
// and what the app asked of the stand-in engine. The core runs in this page, started by
// index.html's head (core/cmd/webdemo).

// The opening lines, shown one after another before the desktop.
const OPENING = [
  'A browser in layers.',
  'Shell. Core. Renderer.',
  "Swap the shell, and the others don't notice.",
  'Like now: no renderer, and the rest is running in this tab.',
];

// The tour, once the window is open: View › Shell › each of the desktop's shells, by the
// names the registry gives them (shells.json), from the second, ending on the first, which
// the window opens on. Each is [id, name].
const TOUR = fetch('shells.json').then((r) => r.json()).then((all) => {
  const desk = all.filter((s) => !s.phone).map((s) => [s.id, s.name]);
  return [...desk.slice(1), desk[0]];
});
const TOUR_STEP_MS = 2200;

const $ = (id) => document.getElementById(id);
const desktop = $('desktop');
const osFrame = $('os');
const pointer = $('pointer');
const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;
const phone = globalThis.pbcoreOS === 'android' || innerWidth < 640;
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
if (phone) document.documentElement.classList.add('phone');

// ---- The log --------------------------------------------------------------------------

const lines = $('log-lines');
function log(who, text) {
  const li = document.createElement('li');
  li.className = 'fresh';
  const b = document.createElement('b');
  b.textContent = who + ': ';
  li.append(b, text);
  lines.append(li);
  while (lines.children.length > 80) lines.firstChild.remove();
  lines.scrollTop = lines.scrollHeight;
}
// What the app asks of the renderer, as the core's stand-in says it (stage.go).
globalThis.pbcoreLog = (line) => log('renderer', line);
const logEl = $('log');
if (phone) logEl.classList.add('collapsed');
$('log-toggle').addEventListener('click', () => {
  const collapsed = logEl.classList.toggle('collapsed');
  $('log-toggle').setAttribute('aria-expanded', String(!collapsed));
});

// ---- The tour: the pointer, until the visitor takes over -------------------------------

let touring = !reduced && !phone;
// While the intro plays, a press or key only ends the intro; the tour still follows.
let introPlaying = false;
// Whether the core has started, or failed to.
let settled = false;
globalThis.pbcoreStarted.then(() => { settled = true; }, () => { settled = true; });
function handOver() {
  if (!touring || introPlaying) return;
  touring = false;
  pointer.style.opacity = 0;
  logEl.classList.remove('touring');
  lines.scrollTop = lines.scrollHeight;
}
addEventListener('pointerdown', (e) => { if (e.isTrusted) handOver(); }, true);
addEventListener('keydown', (e) => { if (e.isTrusted) handOver(); }, true);

// What the OS page says (os.js).
addEventListener('message', (e) => {
  // Only the OS page in this page speaks here, not a window that opened or framed us.
  if (e.source !== osFrame.contentWindow) return;
  const m = e.data;
  if (!m || !m.pbOS) return;
  if (m.pbOS === 'log') log(m.who, m.text);
  if (m.pbOS === 'visitor') handOver();
  if (m.pbOS === 'layers') layersButton.setAttribute('aria-pressed', String(!!m.open));
  if (m.pbOS === 'launched' || m.pbOS === 'state') layersButton.hidden = phone || reduced || !(m.pbOS === 'launched' || m.shown > 0);
  if (m.pbOS === 'restart') {
    log('you', 'opened Project B again: it starts afresh');
    setTimeout(() => location.reload(), 400);
  }
});

const osDoc = () => osFrame.contentDocument;
// moveTo glides the pointer to the middle of an element in the OS page.
async function moveTo(el, dx = 0.5, dy = 0.55) {
  const r = el.getBoundingClientRect();
  pointer.style.opacity = 1;
  pointer.style.transform = `translate(${r.left + r.width * dx}px, ${r.top + r.height * dy}px)`;
  await wait(reduced ? 0 : 900);
}
async function press() {
  pointer.classList.add('click');
  await wait(110);
  pointer.classList.remove('click');
}
// until waits for find to give an element, or gives up.
async function until(find, ms = 4000) {
  for (let t = 0; t < ms; t += 100) {
    const el = find();
    if (el) return el;
    await wait(100);
  }
  return null;
}

// openByPointer glides to the app's icon and opens it, as a person double-clicks it.
async function openByPointer() {
  const icon = osDoc().getElementById('app-icon');
  pointer.style.transition = 'none';
  pointer.style.transform = `translate(${innerWidth * 0.62}px, ${innerHeight * 0.82}px)`;
  pointer.getBoundingClientRect();
  pointer.style.transition = '';
  await moveTo(icon.querySelector('img'));
  if (!touring) return false;
  for (let n = 0; n < 2; n++) {
    icon.classList.add('pressed');
    await press();
    icon.classList.remove('pressed');
    await wait(60);
  }
  if (!touring) return false;
  icon.click();
  return true;
}

// tour chooses each shell in turn from View › Shell, through the real menu.
async function tour() {
  const doc = osDoc();
  const topButton = (title) => [...doc.querySelectorAll('#menus > div > button')].find((b) => b.textContent === title);
  const item = (menu, title) => [...menu.querySelectorAll(':scope > .item')].find((b) => b.firstChild && b.firstChild.textContent === title);
  for (const [, shell] of await TOUR) {
    if (!touring) return;
    const view = await until(() => topButton('View'));
    if (!view || !touring) return;
    await moveTo(view);
    if (!touring) return;
    await press();
    // The visitor may have taken over while the pointer moved; their click is theirs.
    if (!touring) return;
    if (view.getAttribute('aria-expanded') !== 'true') view.click();
    const menu = await until(() => view.parentElement.querySelector(':scope > .menu'));
    const shellItem = menu && await until(() => item(menu, 'Shell'));
    if (!shellItem || !touring) return;
    await moveTo(shellItem, 0.3);
    if (!touring) return;
    shellItem.dispatchEvent(new PointerEvent('pointerenter'));
    const sub = await until(() => shellItem.querySelector(':scope > .submenu'));
    const choice = sub && await until(() => item(sub, shell));
    if (!choice || !touring) return;
    await moveTo(choice, 0.3);
    if (!touring) return;
    await press();
    if (!touring) return;
    choice.click();
    // Out of the way, so the new shell is seen whole.
    pointer.style.transform = `translate(${innerWidth * 0.55}px, ${innerHeight * 0.6}px)`;
    // After the menu's own line, which comes from the OS page.
    await wait(50);
    log('core', `same tabs and history; the shell is now ${shell}`);
    await wait(TOUR_STEP_MS);
  }
  // Last, the window pulled apart into its layers for a moment, so the button is found.
  if (touring && !layersButton.hidden) {
    await moveTo(layersButton);
    if (touring) {
      await press();
      if (touring) {
        await osFrame.contentWindow.pbLayers(true, 'tour');
        await wait(2500);
        if (osFrame.contentWindow.pbLayersOpen()) await osFrame.contentWindow.pbLayers(false, 'tour');
      }
    }
  }
  if (touring) {
    log('tour', 'your turn: try View › Shell');
    logEl.classList.add('ping');
  }
  logEl.classList.remove('touring');
  // Every line shows again: keep the newest in view.
  lines.scrollTop = lines.scrollHeight;
  handOver();
}

// ---- The intro ------------------------------------------------------------------------

// Each line is fully in view for LINE_MS before the next comes, and the last holds for
// LAST_MS. Any key or press ends it at once, with a short fade. After the lines it gives the
// core CORE_MS more, saying how far it has come; one not there by then, or when the intro is
// skipped, leaves the visitor the homepage by itself (pageFirst). It gives whether the core
// has settled, started or failed.
const LINE_MS = 1100;
const LAST_MS = 1600;
const CORE_MS = 1500;
const FADE_MS = 300;
async function intro() {
  const el = $('intro');
  introPlaying = true;
  let skipped = false;
  let wake = () => {};
  const skip = () => { skipped = true; wake(); };
  addEventListener('pointerdown', skip, true);
  addEventListener('keydown', skip, true);
  // pause waits ms, or less once skipped.
  const pause = (ms) => new Promise((r) => { const t = setTimeout(r, ms); wake = () => { clearTimeout(t); r(); }; });
  // Each line its own part of one hierarchy (stage.css): the headline, the three parts as
  // separate words, a quieter line, and the last as the page's "running" chip.
  const ps = OPENING.map((t, i) => {
    const p = document.createElement('p');
    p.className = 'l' + (i + 1);
    if (i === 1) {
      for (const w of t.split(/\s+/)) {
        const s = document.createElement('span');
        s.textContent = w.replace(/\.$/, '');
        p.append(s);
      }
      p.setAttribute('aria-label', t);
    } else if (i === 3) {
      const s = document.createElement('span');
      s.textContent = t;
      p.append(s);
    } else {
      p.textContent = t;
    }
    el.append(p);
    return p;
  });
  const hint = $('intro-hint');
  const status = $('intro-status');
  if (phone) hint.textContent = 'Tap to skip';
  setTimeout(() => hint.classList.add('shown'), reduced ? 0 : 1500);
  if (reduced) {
    // No motion: the lines all at once, for a moment or until a key.
    ps.forEach((p) => p.classList.add('shown'));
    await pause(3000);
  } else {
    await pause(150);
    for (const [i, p] of ps.entries()) {
      if (skipped) break;
      p.classList.add('shown');
      await pause(FADE_MS + (i === ps.length - 1 ? LAST_MS : LINE_MS));
    }
  }
  // The core, if it isn't there yet: how much of it has come.
  const giveUp = performance.now() + CORE_MS;
  while (!settled && !skipped && performance.now() < giveUp) {
    status.classList.add('shown');
    const got = globalThis.pbcoreBytes || 0;
    const all = globalThis.pbcoreTotal || 0;
    status.textContent = all ? `core.wasm · ${(got / 1048576).toFixed(1)} of ${(all / 1048576).toFixed(1)} MB` : 'core.wasm · starting';
    await wait(120);
  }
  removeEventListener('pointerdown', skip, true);
  removeEventListener('keydown', skip, true);
  const page = settled ? null : pageFirst();
  el.classList.add(skipped ? 'leaving-fast' : 'leaving');
  await wait(skipped ? 250 : 600);
  el.remove();
  await page;
  introPlaying = false;
}

// pageFirst shows the homepage by itself while the core loads on behind it, so a visitor can
// always read it and download. The demo is offered once it's ready, and opens only when
// pressed; a core that fails is never offered.
async function pageFirst() {
  const page = document.createElement('div');
  page.id = 'page';
  page.innerHTML = '<iframe src="mock-page.html?alone" title="Project B"></iframe><div role="status"></div>';
  document.body.append(page);
  const frame = page.querySelector('iframe');
  frame.addEventListener('load', () => frame.contentWindow.focus(), { once: true });
  try {
    await globalThis.pbcoreStarted;
  } catch (e) {
    await new Promise(() => {});
  }
  const open = document.createElement('button');
  open.type = 'button';
  open.textContent = 'Open the live demo';
  page.querySelector('[role=status]').append(open);
  await new Promise((r) => open.addEventListener('click', r, { once: true }));
  page.remove();
}

// ---- See the layers: the window pulled apart (the OS page's pbLayers) ----------------

const layersButton = $('layers-button');
layersButton.addEventListener('click', (e) => {
  const os = osFrame.contentWindow;
  if (os.pbLayers) os.pbLayers(undefined, e.isTrusted ? 'you' : 'tour');
});
addEventListener('keydown', (e) => {
  const os = osFrame.contentWindow;
  if (e.key === 'Escape' && os && os.pbLayersOpen && os.pbLayersOpen()) os.pbLayers(false, 'you');
});

// ---- Download -------------------------------------------------------------------------

const dlButton = $('download-button');
const dlMenu = $('download-menu');
dlMenu.querySelectorAll('a').forEach((a) => { a.target = '_blank'; a.rel = 'noopener'; });
dlButton.addEventListener('click', (e) => {
  e.stopPropagation();
  const open = dlMenu.hidden;
  dlMenu.hidden = !open;
  dlButton.setAttribute('aria-expanded', String(open));
});
const closeDownload = () => { dlMenu.hidden = true; dlButton.setAttribute('aria-expanded', 'false'); };
document.addEventListener('click', closeDownload);
addEventListener('keydown', (e) => { if (e.key === 'Escape') closeDownload(); });

// ---- Full screen ----------------------------------------------------------------------

// The demo is best with the whole screen: a quiet button offers it where the browser can,
// and hides while the page is in full screen or on a phone.
const fsButton = $('fullscreen');
const fsShow = () => {
  fsButton.hidden = phone || !document.fullscreenEnabled || !!document.fullscreenElement;
};
fsButton.addEventListener('click', (e) => {
  e.stopPropagation();
  document.documentElement.requestFullscreen?.().catch(() => {});
});
document.addEventListener('fullscreenchange', fsShow);
fsShow();

// ---- Full screen, offered first ----------------------------------------------------------

// Before the intro, where the browser can and the page isn't already full screen: "Go full
// screen" (its press is the gesture full screen needs), or "Not now". Esc, any other key, a
// press elsewhere, or FS_MS passing starts the intro as it is. The countdown waits while the
// pointer rests on the offer. Phones never see it.
const FS_MS = 2000;
function offerFullScreen() {
  if (phone || !document.fullscreenEnabled || document.fullscreenElement) return Promise.resolve();
  return new Promise((done) => {
    const el = document.createElement('div');
    el.id = 'fs-prompt';
    el.setAttribute('role', 'dialog');
    el.setAttribute('aria-label', 'Best experienced in full screen');
    el.innerHTML = '<div class="eyebrow">Best experienced in full screen</div>' +
      '<div class="row"><button class="go" type="button"><svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="M2 6V2h4M10 2h4v4M14 10v4h-4M6 14H2v-4"/></svg>Go full screen</button>' +
      '<button class="later" type="button">Not now</button></div><div class="time" aria-hidden="true"><i></i></div>';
    el.style.setProperty('--fs-ms', FS_MS + 'ms');
    document.body.append(el);
    const go = el.querySelector('.go');
    go.focus({ preventScroll: true });
    let left = FS_MS;
    let since = performance.now();
    let timer = setTimeout(() => finish(false), left);
    let over = false;
    const finish = (full) => {
      if (!el.isConnected || el.classList.contains('leaving')) return;
      clearTimeout(timer);
      removeEventListener('keydown', onKey, true);
      if (full) document.documentElement.requestFullscreen?.().catch(() => {});
      el.classList.add('leaving');
      setTimeout(() => { el.remove(); done(); }, reduced ? 0 : 250);
    };
    // Resting on the offer holds the countdown, so reaching for the button never loses it.
    const card = el.querySelector('.row');
    card.addEventListener('pointerenter', () => {
      if (over) return;
      over = true;
      clearTimeout(timer);
      left -= performance.now() - since;
      el.classList.add('paused');
    });
    card.addEventListener('pointerleave', () => {
      if (!over) return;
      over = false;
      since = performance.now();
      timer = setTimeout(() => finish(false), Math.max(left, 300));
      el.classList.remove('paused');
    });
    go.addEventListener('click', (e) => { e.stopPropagation(); finish(true); });
    el.querySelector('.later').addEventListener('click', (e) => { e.stopPropagation(); finish(false); });
    el.addEventListener('click', () => finish(false));
    const onKey = (e) => {
      if (e.key === 'Tab') return;
      if ((e.key === 'Enter' || e.key === ' ') && document.activeElement === go) {
        e.preventDefault();
        finish(true);
        return;
      }
      if ((e.key === 'Enter' || e.key === ' ') && el.contains(document.activeElement)) return;
      e.preventDefault();
      finish(false);
    };
    addEventListener('keydown', onKey, true);
  });
}

// ---- Start ----------------------------------------------------------------------------

(async () => {
  // The intro plays on every load while the core starts; one who asked for less motion sees
  // its lines still, then the desktop, with no tour.
  await offerFullScreen();
  const introDone = intro();
  let started = true;
  try {
    await globalThis.pbcoreStarted;
  } catch (e) {
    started = false;
  }
  await introDone;
  if (!started) {
    // The page on its own, with a word on why.
    location.replace('mock-page.html?nocore');
    return;
  }
  log('core', `Go, ${Math.round((globalThis.pbcoreTotal || 0) / 1048576)} MB of WebAssembly, started in ${globalThis.pbcoreStartMs} ms`);
  desktop.hidden = false;
  if (!reduced) desktop.classList.add('arriving');
  osFrame.src = 'os.html' + (phone ? '?phone' : '');
  await new Promise((r) => osFrame.addEventListener('load', r, { once: true }));
  osDoc().addEventListener('click', closeDownload);
  // The other shells, fetched while the first one shows, so switching is quick.
  for (const [id] of (await TOUR).slice(0, -1)) {
    for (const ext of ['js', 'css']) {
      const l = document.createElement('link');
      l.rel = 'prefetch';
      l.href = `shell/${id}/${id}.${ext}`;
      document.head.append(l);
    }
  }
  if (reduced || phone) {
    // A phone opens the app by itself, as no tour does it there.
    if (phone && !reduced) await wait(600);
    // No tour opens it here, so the log says the system did.
    osFrame.contentWindow.pbActor = 'system';
    osDoc().getElementById('app-icon').click();
    osFrame.contentWindow.pbActor = undefined;
    return;
  }
  if (!touring) return;
  await wait(500);
  if (!touring) return;
  logEl.classList.add('touring');
  if (!(await openByPointer())) { logEl.classList.remove('touring'); return; }
  await wait(1800);
  await tour();
})();
