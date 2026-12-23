// The names behind a button that stands for several, as a split's "+2" does
// (docs/split-view.md): a list under it while it is pointed at or has the keyboard, which a
// title shows only for the pointer. Over the pages too, so the shell's. Hidden from a screen
// reader, as the button's own name says them.
//
// A Svelte action, use:namesTip={names}, and a Vue directive, v-names-tip="names" with
// vNamesTip below; names is an array of strings.

import { shell } from '@/sdk/regions.js';

export function namesTip(button, names) {
  let tip = null;

  function hide() {
    if (!tip) return;
    shell.unmark(tip);
    tip.remove();
    tip = null;
  }

  function show() {
    hide();
    tip = document.createElement('div');
    tip.className = 'names-tip';
    tip.setAttribute('aria-hidden', 'true');
    for (const name of names) tip.appendChild(document.createElement('div')).textContent = name;
    // Beside the button, for the shell's own colours, which may be set below the body; fixed, so
    // the list it is in doesn't cut it.
    button.parentElement.append(tip);
    // Under the button, or over it without room below; whole in the window.
    const at = button.getBoundingClientRect();
    const { width, height } = tip.getBoundingClientRect();
    tip.style.left = `${Math.max(8, Math.min(at.left, innerWidth - width - 8))}px`;
    tip.style.top = `${at.bottom + 4 + height > innerHeight ? at.top - 4 - height : at.bottom + 4}px`;
    shell.mark(tip);
  }

  const focused = () => button.matches(':focus-visible') && show();
  const events = { pointerenter: show, focus: focused, pointerleave: hide, blur: hide, click: hide };
  for (const [name, fn] of Object.entries(events)) button.addEventListener(name, fn);
  // The row scrolled from under the pointer leaves no list behind.
  addEventListener('scroll', hide, true);

  return {
    update(now) {
      names = now;
      if (tip) show();
    },
    destroy() {
      hide();
      removeEventListener('scroll', hide, true);
      for (const [name, fn] of Object.entries(events)) button.removeEventListener(name, fn);
    },
  };
}

const kept = new WeakMap();
export const vNamesTip = {
  mounted: (el, { value }) => kept.set(el, namesTip(el, value)),
  updated: (el, { value }) => kept.get(el).update(value),
  unmounted: (el) => kept.get(el).destroy(),
};
