// question marks an element that asks the person something: a site's request, a dialog, a
// warning. A page can choose the moment a question opens, so a press meant for the page, the
// second of a double-click, could land on its Allow. So its controls take no press in its
// first half second, as Chrome's take none.
//
//   mark(el, { key, also })   key is which question it is: another one drawn in the same
//                             element starts the half second again. also is an element whose
//                             press answers the question too, as a sheet's backdrop.
//
// The half second runs from when the question has come to rest: it starts again as its slide
// ends, as it or the window changes size, but not as the person's own typing in it takes a line
// away, as the window shows again, and as anything closes that may have lain over it. The
// buttons look as they always do. A press of the mouse or a finger that comes too early does nothing and starts the half
// second again, so a page that has someone press fast gains nothing. Enter, Space or a screen
// reader's press that comes too early does nothing either, but leaves the time running, and
// once it is up a screen reader is told, once per question. A key held down since before
// presses nothing, however long it is held. Escape and the back key are not the question's
// controls and work at once.
//
// A press from a script (el.click()) isn't a person's, and passes.

import { whenClosed } from '@/ui/escape.js';

const WAIT = 500;
const touch = typeof matchMedia === 'function' && matchMedia('(pointer: coarse)').matches;
export const TOO_SOON = `Too soon, so nothing was chosen. ${touch ? 'Tap' : 'Press'} again.`;

// While it waits, nothing in it takes the pointer: no button looks pressed or is, and a
// press that began too early can't end on one. The element itself takes it.
let styled = false;
function style() {
  if (styled) return;
  styled = true;
  const sheet = new CSSStyleSheet();
  sheet.replaceSync('[data-waiting] * { pointer-events: none !important; }');
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
}

const guards = new Map();
const again = () => guards.forEach((g) => g !== pressed && (g.told ? g.asked() : g.start()));
whenClosed(again);

// The question a press on the way is in, past its half second: nothing lies over it there. A
// panel beside it that this press closes, as one that closes at any press outside it, mustn't
// make the press come too early. Heard before the panel's own listener, which is added later.
let pressed = null;
if (typeof window !== 'undefined') {
  window.addEventListener('pointerdown', (e) => {
    pressed = null;
    for (const g of guards.values()) if (!g.el.hasAttribute('data-waiting') && g.parts.some((p) => p.contains(e.target))) pressed = g;
  }, true);
  // Its click comes right after it is let go.
  const over = () => {
    const g = pressed;
    if (g) setTimeout(() => pressed === g && (pressed = null), 50);
  };
  window.addEventListener('pointerup', over, true);
  window.addEventListener('pointercancel', over, true);
}

class Guard {
  constructor(el, { key, also } = {}) {
    style();
    this.el = el;
    this.key = key;
    this.also = also || null;
    this.parts = [el, this.also].filter(Boolean);
    this.said = document.createElement('span');
    this.said.setAttribute('aria-live', 'polite');
    this.said.style.cssText = 'position:absolute;width:1px;height:1px;margin:-1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap';
    el.append(this.said);
    this.on = [];
    for (const part of this.parts) {
      for (const type of ['pointerdown', 'mousedown', 'pointerup', 'mouseup', 'click', 'auxclick', 'dblclick']) this.listen(part, type, (e) => this.press(e));
      for (const type of ['keydown', 'keyup']) this.listen(part, type, (e) => this.typed(e));
    }
    // Its own slide, not one of something in it.
    for (const type of ['animationend', 'transitionend']) this.listen(el, type, (e) => e.target === el && this.start());
    this.listen(document, 'visibilitychange', () => this.start());
    this.listen(window, 'resize', () => this.start());
    this.typedAt = -Infinity;
    let size = '';
    this.sizes = new ResizeObserver(() => {
      const now = `${el.offsetWidth} ${el.offsetHeight}`;
      if (now !== size && performance.now() - this.typedAt > 100) this.start();
      size = now;
    });
    this.sizes.observe(el);
    this.asked();
  }

  listen(target, type, f) {
    target.addEventListener(type, f, true);
    this.on.push(() => target.removeEventListener(type, f, true));
  }

  // A question is asked: the first, or another in its place.
  asked() {
    this.missed = false;
    this.told = false;
    this.said.textContent = '';
    this.start();
  }

  start() {
    this.wait(performance.now() + WAIT);
  }

  wait(until) {
    this.until = until;
    for (const part of this.parts) part.setAttribute('data-waiting', '');
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.ready(), Math.max(0, until - performance.now()));
  }

  get waiting() {
    return performance.now() < this.until;
  }

  ready() {
    // A timer may come a little early by the page's clock.
    if (this.waiting) {
      this.timer = setTimeout(() => this.ready(), this.until - performance.now() + 1);
      return;
    }
    for (const part of this.parts) part.removeAttribute('data-waiting');
    if (!this.missed || this.told) return;
    this.told = true;
    this.said.textContent = TOO_SOON;
  }

  drop(e) {
    e.preventDefault();
    e.stopImmediatePropagation();
  }

  press(e) {
    // ready() may be late: until it has run, the buttons don't have the pointer.
    if (!e.isTrusted || !this.el.hasAttribute('data-waiting')) return;
    if (e.type === 'pointerdown') {
      this.before = this.until;
      this.start();
    } else if (e.type === 'click' && !e.sourceCapabilities) {
      // No device made it: a screen reader's, which comes as a mouse's whole press, trusted and
      // counted as one click, its pointerdown first. It leaves the time running.
      this.missed = true;
      if (e.detail) this.wait(this.before);
    }
    this.drop(e);
  }

  typed(e) {
    if (e.isTrusted && e.target.matches?.('input, textarea')) this.typedAt = performance.now();
    if (!e.isTrusted || (e.key !== 'Enter' && e.key !== ' ')) return;
    // A field in the question is typed in at once; only Enter there answers.
    if (e.key === ' ' && e.target.matches?.('input:not([type=checkbox], [type=radio]), textarea')) return;
    if (e.type === 'keydown' && e.repeat) return this.drop(e);
    if (!this.waiting) return;
    if (e.type === 'keydown') this.missed = true;
    this.drop(e);
  }

  update({ key } = {}) {
    if (key === this.key) return;
    this.key = key;
    this.asked();
  }

  stop() {
    clearTimeout(this.timer);
    this.sizes.disconnect();
    for (const off of this.on) off();
    for (const part of this.parts) part.removeAttribute('data-waiting');
    this.said.remove();
  }
}

export const question = {
  mark(el, options) {
    if (options) guards.set(el, new Guard(el, options));
  },
  // With no options the element asks nothing for now.
  update(el, options) {
    if (!options) question.unmark(el);
    else if (guards.has(el)) guards.get(el).update(options);
    else question.mark(el, options);
  },
  unmark(el) {
    guards.get(el)?.stop();
    // One that is no layer of Escape's, as an extension's, may have lain over another.
    if (guards.delete(el)) again();
  },
};

// v-question="{ key, also }", for Vue. It is here and not in vue.js as the settings page's build
// has questions too: vue.js brings shell.js, which reports a layout, and Settings would be blank.
export const vQuestion = {
  mounted: (el, { value }) => question.mark(el, value),
  updated: (el, { value }) => question.update(el, value),
  unmounted: question.unmark,
};
