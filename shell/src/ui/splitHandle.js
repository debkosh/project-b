// The handle of a page in a split (docs/split-view.md): pointing at the middle of the page's
// top edge brings up a small card to move it by, Take Out of Split, and Close Tab. Pointing at
// a page is the page's own business, so a strip along that edge is the shell's: 6px high and
// no wider than the card, all the page gives up. A tab's menu does the same for the keyboard.
//
// On an empty element in the page's pane, there while the pane is one of several: a Svelte
// action, use:splitHandle={tab}, and a Vue directive, v-split-handle="tab" with vSplitHandle
// below; tab is the page's tab's id. Its look is .split-handle in design.css.

import { send } from '@/sdk/channel.js';
import { shell } from '@/sdk/regions.js';
import { unsplitTab } from '@/sdk/splits.js';
import { pushEscape } from './escape.js';

// How long the pointer rests on the strip first, so one on its way into the page passes.
const rest = 120;
// How long the card stays once the pointer has left it, as a hand going for a small button
// slips off for a moment.
const linger = 250;

// Built by hand, as the shell's content policy lets only Vue and Svelte set markup.
function icon(...shapes) {
  const make = (name, attrs) => {
    const node = document.createElementNS('http://www.w3.org/2000/svg', name);
    for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, v);
    return node;
  };
  const svg = make('svg', { width: 16, height: 16, viewBox: '0 0 16 16', fill: 'none', stroke: 'currentColor', 'stroke-width': 1.5, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' });
  svg.append(...shapes.map((d) => make('path', { d })));
  return svg;
}

function button(what, name, path) {
  const el = document.createElement('button');
  el.type = 'button';
  el.dataset.do = what;
  el.title = name;
  el.setAttribute('aria-label', name);
  el.append(icon(path));
  return el;
}

function tools() {
  const el = document.createElement('div');
  el.className = 'tools';
  const grip = document.createElement('span');
  grip.className = 'grip';
  grip.title = 'Drag to move';
  // Dots: lines of no length with round ends.
  grip.append(icon(...[6, 10].flatMap((x) => [4, 8, 12].map((y) => `M${x} ${y}h.01`))));
  el.append(
    grip,
    button('out', 'Take Out of Split', 'M7 3.5H4.5a1.5 1.5 0 0 0-1.5 1.5v6.5A1.5 1.5 0 0 0 4.5 13H11a1.5 1.5 0 0 0 1.5-1.5V9M9.5 3H13v3.5M13 3 7.5 8.5'),
    button('close', 'Close Tab', 'm4.5 4.5 7 7M11.5 4.5l-7 7'),
  );
  return el;
}

export function splitHandle(el, tab) {
  let timer = 0;
  let unescape = null;
  el.classList.add('split-handle');
  el.append(tools());

  const enter = () => {
    clearTimeout(timer);
    if (!unescape) timer = setTimeout(open, rest);
  };
  const open = () => {
    unescape = pushEscape(close);
    el.classList.add('open');
  };
  const close = () => {
    clearTimeout(timer);
    unescape?.();
    unescape = null;
    el.classList.remove('open');
  };
  const leave = () => {
    clearTimeout(timer);
    if (unescape) timer = setTimeout(close, linger);
  };
  const click = (e) => {
    const what = e.target.closest('[data-do]')?.dataset.do;
    if (!what) return;
    close();
    if (what === 'out') unsplitTab(tab);
    else send({ t: 'closeTab', id: tab });
  };
  const events = { pointerenter: enter, pointerleave: leave, click };
  for (const [name, fn] of Object.entries(events)) el.addEventListener(name, fn);
  // A press on a page takes the keyboard from the shell.
  window.addEventListener('blur', close);
  shell.mark(el);

  return {
    update(now) {
      tab = now;
    },
    destroy() {
      close();
      window.removeEventListener('blur', close);
      shell.unmark(el);
      for (const [name, fn] of Object.entries(events)) el.removeEventListener(name, fn);
    },
  };
}

const kept = new WeakMap();
export const vSplitHandle = {
  mounted: (el, { value }) => kept.set(el, splitHandle(el, value)),
  updated: (el, { value }) => kept.get(el).update(value),
  unmounted: (el) => kept.get(el).destroy(),
};
