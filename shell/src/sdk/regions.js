// Tells the window manager, in one layout message, which rectangles are shell, which
// drag the window and which of the controls in those stay the shell's, and which tabs
// show and where. The manager decides what each point does; this only measures.
//
// A shell marks what is its own with shell, a bar or an empty space in the top row that
// should move the window with drag, and each place a tab's page shows with page. Each
// marker has mark(el) and unmark(el), called as the element comes and goes, and page has
// update(el, tab) for another tab there; a framework's adapter calls them as its view
// draws (sdk/vue.js). One batcher measures once per frame, and only when something may
// have changed, and sends only when the layout differs. ResizeObserver misses moves, so
// a running animation or transition keeps it measuring until it ends, and a drag bar's
// subtree is watched, so a control that comes or goes in it is measured without the
// shell doing anything.

import { send } from './channel.js';
import { controls } from './controls.js';

const marked = new Set();
// Each element marked drag, and what watches its subtree.
const draggable = new Map();
// Each element marked page, and the tab whose page shows there: 0 or none for no tab.
const pages = new Map();
let scheduled = false;
let soon = false;
// How many transitions and animations run on each element.
const animating = new Map();
let last = '';
// The band around the window's edge the shell wants, in CSS pixels: setFrame sets it.
export let frame = 0;
let asked = 0;
let unpainted = false;
// The colour setFoot was given.
let foot = '';

function rectOf(el) {
  const r = el.getBoundingClientRect();
  return { x: r.x, y: r.y, w: r.width, h: r.height };
}

const shown = (r) => r.w > 0 && r.h > 0;

// The parts of a drag bar that stay the shell's: each control in it that shows, and
// anything in it marked shell, such as a list that floats out of it. One that clips what it
// holds, as a strip of tabs that scrolls, stands for its controls: those scrolled out of it
// would claim places where they don't show.
function claimedIn(bar) {
  const held = [...marked].filter((el) => el !== bar && bar.contains(el));
  const clips = held.filter((el) => getComputedStyle(el).overflowX !== 'visible');
  const found = [...bar.querySelectorAll(controls)].filter((el) => el.checkVisibility({ visibilityProperty: true }) && !clips.some((c) => c.contains(el)));
  return [...found, ...held].map(rectOf);
}

function schedule() {
  if (!scheduled) {
    scheduled = true;
    requestAnimationFrame(() => {
      scheduled = false;
      measure();
    });
  }
}

// The layout once the view has drawn the change it is in, with no frame's wait: a framework
// draws a change whole before any other microtask, one element going and another coming.
function measureSoon() {
  if (soon) return;
  soon = true;
  queueMicrotask(() => {
    soon = false;
    measure();
  });
}

// The layout as it is now, sent even if it hasn't changed: the shell sends it before it
// says it shows Go's state, so the manager has the regions before anything is clicked.
export function reportLayout() {
  measure(true);
}

// The pages in the order they are in the document, so the layout lists them as the
// shell shows them.
function tabs() {
  return [...pages]
    .filter(([, tab]) => tab)
    .sort(([a], [b]) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1))
    .map(([el, tab]) => ({ tab, rect: rectOf(el) }))
    .filter((t) => shown(t.rect));
}

function measure(always = false) {
  const layout = {
    t: 'layout',
    shell: [...marked].map(rectOf).filter(shown),
    controls: [...draggable.keys()].flatMap(claimedIn).filter(shown),
    drag: [...draggable.keys()].map(rectOf).filter(shown),
    tabs: tabs(),
    viewW: window.innerWidth,
    viewH: window.innerHeight,
    frame,
    foot,
  };
  const json = JSON.stringify(layout);
  if (always || json !== last) {
    last = json;
    send(layout);
  }

  // One taken out of the page as it moves never says it ended.
  for (const el of animating.keys()) if (!el.isConnected) animating.delete(el);
  if (animating.size) schedule();
}

const observer = new ResizeObserver(schedule);

window.addEventListener('resize', schedule);
function began({ target }) {
  animating.set(target, (animating.get(target) || 0) + 1);
  schedule();
}
function ended({ target }) {
  const left = (animating.get(target) || 0) - 1;
  if (left > 0) animating.set(target, left);
  else animating.delete(target);
  schedule();
}
for (const type of ['transitionrun', 'animationstart']) document.addEventListener(type, began);
for (const type of ['transitionend', 'transitioncancel', 'animationend', 'animationcancel']) document.addEventListener(type, ended);

// shell: this element belongs to the shell, wherever it sits in the page.
export const shell = {
  mark(el) {
    marked.add(el);
    observer.observe(el);
    schedule();
  },
  unmark(el) {
    marked.delete(el);
    observer.unobserve(el);
    schedule();
  },
};

// drag: this element moves the window wherever it has no control: an empty space in the
// top row, or a whole bar of controls, whose gaps then drag. Its controls, and what it
// holds marked shell, stay the shell's.
export const drag = {
  mark(el) {
    const watch = new MutationObserver(schedule);
    watch.observe(el, { subtree: true, childList: true, attributes: true, characterData: true });
    draggable.set(el, watch);
    observer.observe(el);
    schedule();
  },
  unmark(el) {
    draggable.get(el).disconnect();
    draggable.delete(el);
    observer.unobserve(el);
    schedule();
  },
};

// pageRect is where tab's page shows in the window, or null when it shows nowhere.
export function pageRect(tab) {
  for (const [el, t] of pages) if (t === tab) return el.getBoundingClientRect();
  return null;
}

// page: tab's page shows in this element; 0 for none. It isn't shell, so a press on it
// reaches the page. Another tab there, by update(el, tab) or as a new element in the old
// one's place, goes in the layout at once, not a frame later: until the layout has it, the
// window shows no page and the keyboard is in no page.
export const page = {
  mark(el, tab) {
    pages.set(el, tab);
    observer.observe(el);
    if (tab) measureSoon();
    else schedule();
  },
  update(el, tab) {
    if (pages.get(el) !== tab) {
      pages.set(el, tab);
      measure();
    }
  },
  unmark(el) {
    pages.delete(el);
    observer.unobserve(el);
    schedule();
  },
};

// setFrame asks the window for a band width px wide around its edge, or none for 0, as a
// shell that never calls it has. The window draws it in the frame colour over the shell
// and the pages, so the shell keeps its pages inside it; the width goes on the root as
// --frame-width for the shell's own strips.
export function setFrame(width) {
  asked = width;
  frame = unpainted ? 0 : asked;
  document.documentElement.style.setProperty('--frame-width', width + 'px');
  schedule();
}

// leaveFrame has the window paint no band while on, as the shell's own strips under it show
// something else: the scene behind the bars (ui/behind.js). They keep their width.
export function leaveFrame(on) {
  unpainted = on;
  frame = unpainted ? 0 : asked;
  schedule();
}

// setFoot has Android's navigation bar take a colour, "#rrggbb", to go on from the bar over it,
// or its own again for "" (ui/behind.js).
export function setFoot(color) {
  if (foot === color) return;
  foot = color;
  measure();
}

// measureNow sends the layout at once, when it changed. Asking for a tab's keyboard goes
// after it, so the tab is already showing when it gets it.
export function measureNow() {
  measure();
}
