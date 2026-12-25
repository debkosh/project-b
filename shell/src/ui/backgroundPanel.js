// The Background panel (docs/wallpapers.md): the scenes, a colour for each part of the one
// chosen on one slider, the ready-made sets, whether the sun and moon follow the time, and
// whether what can move does, and the scene behind the bars too, with its blur and tint. At the side of a computer's new tab, a sheet from the foot on a phone. Everything shows on the
// page at once, and is kept when a slider is let go. It has no framework in it, so a Vue and a
// Svelte shell open the same one.

import { shell as region } from '@/sdk/regions.js';
import { setPref, state } from '@/sdk/shell.js';
import { askChoices } from '@/sdk/background.js';
import { isDark } from '@/theme.js';
import { icon } from './background.js';
import { wantsStill } from './backgroundMoves.js';
import { pushEscape } from './escape.js';
import { hexOf, oklchOf } from './hues.js';

const icons = {
  close: 'm4 4 8 8M12 4l-8 8',
  none: 'M11 5 5 11',
  undo: 'M6 3.5 3 6.5l3 3M3 6.5h6.5a3.5 3.5 0 0 1 0 7H7',
  shuffle: 'M2 4.5h2.5l6 7H14M2 11.5h2.5l1.6-1.9M8.9 6.4l1.6-1.9H14M12 2.5l2 2-2 2M12 9.5l2 2-2 2',
};

// A hue as a word, for a screen reader.
const words = [[15, 'pink'], [45, 'red'], [75, 'orange'], [110, 'yellow'], [160, 'green'], [210, 'teal'], [280, 'blue'], [325, 'purple'], [361, 'pink']];
const word = (hue) => words.find(([to]) => hue < to)[1];
const wordOf = (hex) => word(oklchOf(hex).h);
const phases = ['New moon', 'Waxing crescent', 'First quarter', 'Waxing gibbous', 'Full moon', 'Waning gibbous', 'Last quarter', 'Waning crescent'];
const capital = (s) => s[0].toUpperCase() + s.slice(1);

// A softer part than this hardly shows its hue as the slider turns it.
const least = 0.05;

function el(tag, attrs = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (v !== undefined) e.setAttribute(k, v);
  }
  e.append(...children);
  return e;
}

export function openPanel(page, onclose) {
  let choice = structuredClone(plain(state.prefs.background));
  let part = 0;
  let round = 0;
  let scenes = [];
  let sets = [];
  // The picked part's strength, kept while its hue turns: read from its colour each time it
  // is picked, never from what the slider made, which may be weaker where a hue has no room.
  let strength = least;
  let show = '';
  let asks = 0;

  const scene = () => scenes.find((s) => s.id === choice.scene);
  const colourOf = (i) => choice.looks[choice.scene]?.colours[i] || scene().parts[i].own;

  const button = (name, d, onclick) => el('button', { type: 'button', class: 'icon-button', 'aria-label': name, title: name, onclick }, icon(d));
  const thumbs = el('div', { class: 'ui-background-scenes', role: 'group', 'aria-label': 'Scenes' });
  const parts = el('div', { class: 'ui-background-parts', role: 'group', 'aria-label': 'Parts' });
  const hue = el('input', { type: 'range', min: 0, max: 360, step: 1, class: 'ui-background-hue' });
  const undo = button('Reset', icons.undo, reset);
  const looks = el('div', { class: 'ui-background-sets', role: 'group', 'aria-label': 'Ready-made colours' });
  const follow = el('input', { type: 'checkbox', role: 'switch', class: 'switch' });
  const time = el('input', { type: 'range', min: 0, max: 23.75, step: 0.25, 'aria-label': 'Time' });
  const moon = el('input', { type: 'range', min: 0, max: 0.99, step: 0.01, 'aria-label': 'Moon phase' });
  const followRow = el('label', { class: 'ui-background-row' }, el('span', {}, 'Sun and moon follow the time'), follow);
  const timeRow = el('label', { class: 'ui-background-row' }, el('span', {}, 'Time'), time);
  const moonRow = el('label', { class: 'ui-background-row' }, el('span', {}, 'Moon phase'), moon);
  // Where the system asks for less motion nothing moves, and the row says why.
  const moving = el('input', { type: 'checkbox', role: 'switch', class: 'switch' });
  moving.disabled = wantsStill();
  const movingName = el('span', {}, 'Movement');
  const movingRow = el('label', { class: 'ui-background-row' }, movingName, moving);
  const behind = el('input', { type: 'checkbox', role: 'switch', class: 'switch' });
  const behindRow = el('label', { class: 'ui-background-row' }, el('span', {}, page.sheet ? 'Show behind the bars too' : 'Show behind the tabs too'), behind);
  const slider = (name) => el('input', { type: 'range', min: 0, max: 1, step: 0.01, 'aria-label': name });
  const blur = slider('Blur');
  const tint = slider('Tint');
  const bothBack = button('Reset Blur and Tint', icons.undo, () => {
    choice = { ...choice, blur: 0.5, tint: 0.5 };
    keep();
    blur.focus();
  });
  const barsRow = el('div', { class: 'ui-background-bars' },
    el('div', {}, ...[blur, tint].map((s) => el('label', { class: 'ui-background-row' }, el('span', {}, s.getAttribute('aria-label')), s))), bothBack);
  const hueRow = el('div', { class: 'ui-background-line' }, hue, undo);
  const setsRow = el('div', { class: 'ui-background-line' }, looks, button('Shuffle', icons.shuffle, () => { round++; offer(); }));
  const shut = button('Close', icons.close, () => close());
  const box = el(page.sheet ? 'dialog' : 'section', { class: 'ui-background-panel', 'aria-label': 'Background' },
    el('div', { class: 'ui-background-head' }, el('h2', {}, 'Background'), shut),
    thumbs, parts, hueRow, setsRow, followRow, timeRow, moonRow, movingRow, behindRow, barsRow);

  // offer asks Go for what the panel shows, for the choice as it is; only the last ask's
  // answer is drawn.
  async function offer() {
    const n = ++asks;
    const size = page.sheet ? [88, 66] : [48, 36];
    const [w, h] = size.map((v) => Math.round(v * window.devicePixelRatio));
    const m = await askChoices({ choice, dark: isDark(state.theme), round, w, h });
    if (n !== asks || closed) return;
    ({ scenes, sets } = m);
    movingName.textContent = moving.disabled ? 'Movement, off as your system reduces motion' : m.saving ? 'Movement, resting to save battery' : 'Movement';
    draw();
  }

  // keep has the page show the choice, and keeps it.
  function keep() {
    page.try({ choice, show });
    setPref('background', JSON.stringify(choice));
    offer();
  }

  function pickScene(id) {
    choice = { ...choice, scene: id };
    part = 0;
    show = '';
    strength = 0;
    keep();
  }

  function pickPart(i) {
    part = i;
    strength = 0;
    const name = scene().parts[i].label;
    show = name === 'Sun' ? 'sun' : name === 'Moon' ? 'moon' : '';
    page.try({ choice, show });
    draw();
  }

  function setColour(hex) {
    const now = choice.looks[choice.scene] || { colours: [], strong: false };
    const colours = scene().parts.map((_, i) => (i === part ? hex : now.colours[i] || ''));
    const look = colours.some((c) => c) ? { colours, strong: now.strong } : { colours: [], strong: false };
    choice = { ...choice, looks: { ...choice.looks, [choice.scene]: look } };
  }

  function reset() {
    setColour('');
    strength = 0;
    keep();
    hue.focus();
  }

  function pickSet(s) {
    choice = { ...choice, looks: { ...choice.looks, [choice.scene]: { colours: s.colours, strong: s.strong } } };
    strength = 0;
    keep();
  }

  // turn is the slider moved: the page follows with drafts, one at a time.
  function turn(h) {
    setColour(hexOf(0.64, strength, h));
    page.try({ choice, show, draft: true });
    drawHue(h);
    parts.children[part].firstChild.style.background = tone(h);
  }

  const lightness = () => (isDark(state.theme) ? 0.62 : 0.78);
  const tone = (h) => `oklch(${lightness()} ${strength} ${h})`;

  function drawHue(h) {
    hue.value = String(Math.round(h));
    hue.setAttribute('aria-valuetext', capital(word(h)));
    hue.style.setProperty('--track', `linear-gradient(90deg, ${Array.from({ length: 13 }, (_, k) => tone(k * 30)).join(',')})`);
    hue.style.setProperty('--thumb', tone(h));
  }

  // fill makes list's children anew, and keeps the keyboard where it was among them.
  function fill(list, children) {
    const at = [...list.children].indexOf(document.activeElement);
    const left = list.scrollLeft;
    list.replaceChildren(...children);
    list.scrollLeft = left;
    list.children[at]?.focus({ preventScroll: true });
  }

  function draw() {
    const s = scene();
    fill(thumbs, [{ id: '', name: 'Plain' }, ...scenes].map((o) => {
      const b = el('button', { type: 'button', 'aria-label': o.name, title: o.name, 'aria-pressed': String(o.id === (s ? s.id : '')), onclick: () => pickScene(o.id) });
      if (o.thumb) b.style.backgroundImage = `url("${o.thumb}")`;
      else b.append(icon(icons.none));
      return b;
    }));
    for (const e of [parts, hueRow, setsRow, behindRow]) e.hidden = !s;
    barsRow.hidden = !s || !choice.behind;
    behind.checked = !!choice.behind;
    behind.setAttribute('aria-checked', String(behind.checked));
    drawBars();
    followRow.hidden = !s?.sky;
    movingRow.hidden = !s?.moves;
    moving.checked = !!choice.moving && !moving.disabled;
    moving.setAttribute('aria-checked', String(moving.checked));
    timeRow.hidden = moonRow.hidden = !s?.sky || !choice.held;
    if (!s) return;
    const picked = oklchOf(colourOf(part));
    strength ||= Math.max(least, picked.c);
    const name = s.parts[part].label;
    fill(parts, s.parts.map((p, i) => {
      const dot = el('span', { class: 'dot' });
      dot.style.background = p.shown;
      return el('button', { type: 'button', 'aria-pressed': String(i === part), onclick: () => pickPart(i) }, dot, el('span', {}, p.label));
    }));
    hue.setAttribute('aria-label', `${name} colour`);
    drawHue(picked.h);
    undo.title = `Reset ${name}`;
    undo.setAttribute('aria-label', undo.title);
    undo.disabled = !choice.looks[choice.scene]?.colours[part];
    const now = choice.looks[choice.scene];
    fill(looks, sets.map((o) => {
      const on = !!now && now.strong === o.strong && o.colours.every((c, i) => c === now.colours[i]);
      const label = `${capital(wordOf(o.colours[0]))} and ${wordOf(o.colours[1])}, ${o.strong ? 'strong' : 'soft'}`;
      const b = el('button', { type: 'button', 'aria-label': label, title: label, 'aria-pressed': String(on), onclick: () => pickSet(o) });
      b.append(...o.shown.map((c) => {
        const bar = el('span');
        bar.style.background = c;
        return bar;
      }));
      return b;
    }));
    follow.checked = !choice.held;
    follow.setAttribute('aria-checked', String(follow.checked));
    drawHeld();
  }

  function drawBars() {
    for (const [input, at] of [[blur, choice.blur], [tint, choice.tint]]) {
      input.value = String(at);
      input.style.setProperty('--at', String(at));
      input.setAttribute('aria-valuetext', `${Math.round(at * 100)}%`);
    }
    // Its room is kept: the sliders would shrink under the pointer that first moves one.
    bothBack.disabled = choice.blur === 0.5 && choice.tint === 0.5;
  }

  function drawHeld() {
    time.value = String(choice.hour);
    moon.value = String(choice.phase);
    for (const e of [time, moon]) e.style.setProperty('--at', String(e.value / e.max));
    const at = new Date(2026, 0, 1, 0, Math.round(choice.hour * 60));
    time.setAttribute('aria-valuetext', at.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }));
    moon.setAttribute('aria-valuetext', phases[Math.round(choice.phase * 8) % 8]);
  }

  hue.addEventListener('input', () => turn(Number(hue.value)));
  hue.addEventListener('keydown', (e) => {
    const now = Number(hue.value);
    const to = {
      ArrowRight: now + 5, ArrowUp: now + 5, ArrowLeft: now - 5, ArrowDown: now - 5,
      PageUp: now + 30, PageDown: now - 30, Home: 0, End: 360,
    }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    turn(Math.min(360, Math.max(0, to)));
    keep();
  });
  hue.addEventListener('change', keep);
  follow.addEventListener('change', () => {
    choice = { ...choice, held: !follow.checked };
    if (choice.held) {
      // Held, they start where they are now.
      const now = new Date();
      const months = (now - 947182440000) / (86400000 * 29.530588853);
      choice.hour = Math.round((now.getHours() + now.getMinutes() / 60) * 4) / 4 % 24;
      choice.phase = Math.floor((months % 1) * 100) / 100;
    }
    show = '';
    keep();
  });
  moving.addEventListener('change', () => {
    choice = { ...choice, moving: moving.checked };
    keep();
  });
  behind.addEventListener('change', () => {
    choice = { ...choice, behind: behind.checked };
    keep();
    if (behind.checked) barsRow.scrollIntoView({ block: 'nearest' });
  });
  for (const [input, field] of [[blur, 'blur'], [tint, 'tint']]) {
    input.addEventListener('input', () => {
      choice = { ...choice, [field]: Number(input.value) };
      drawBars();
      page.try({ choice, show, draft: 'bars' });
    });
    input.addEventListener('change', keep);
  }
  for (const [input, field, shows] of [[time, 'hour', ''], [moon, 'phase', 'phase']]) {
    input.addEventListener('input', () => {
      choice = { ...choice, [field]: Number(input.value) };
      show = shows;
      drawHeld();
      page.try({ choice, show, draft: true });
    });
    input.addEventListener('change', keep);
  }

  // Until the scenes are in, which rows there are isn't known.
  for (const row of [parts, hueRow, setsRow, followRow, timeRow, moonRow, movingRow, behindRow, barsRow]) row.hidden = true;

  let closed = false;
  let pop = null;
  const back = document.activeElement;
  function close() {
    if (closed) return;
    closed = true;
    pop();
    if (page.sheet) {
      box.close();
      region.unmark(box);
    }
    box.remove();
    page.el.removeAttribute('data-choosing');
    page.try(null);
    onclose();
    if (back?.isConnected) back.focus({ preventScroll: true });
  }

  page.el.setAttribute('data-choosing', '');
  if (page.sheet) {
    box.addEventListener('cancel', (e) => {
      e.preventDefault();
      close();
    });
    // A tap outside the sheet lands on the dialog itself, over or under its box.
    box.addEventListener('click', (e) => e.target === box && !inside(e.clientY, box.getBoundingClientRect()) && close());
    // Over the bars at the foot, not on them: they show what Blur and Tint do.
    box.style.marginBottom = `${Math.max(0, window.innerHeight - page.el.getBoundingClientRect().bottom)}px`;
    document.body.append(box);
    region.mark(box);
    box.showModal();
  } else page.host.append(box);
  pop = pushEscape(close);
  shut.focus({ preventScroll: true });
  offer().then(() => thumbs.querySelector('[aria-pressed=true]')?.scrollIntoView({ inline: 'center', block: 'nearest' }));
  return close;
}

const inside = (y, r) => y >= r.top && y <= r.bottom;

// plain is the pref with no framework's wrapping, and whole when there is none yet.
const plain = (c) => JSON.parse(JSON.stringify({ scene: '', looks: {}, held: false, hour: 10, phase: 0.5, moving: false, behind: false, blur: 0.5, tint: 0.5, ...c }));
