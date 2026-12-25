// What a screen reader and the keyboard make of a sheet or a dialog drawn over a phone's
// window. It is a part of the shell's page, so nothing told TalkBack that one opened: it
// stayed on what was behind, silent (docs/fragility.md, "A sheet opened in silence"). While
// one is up, only the topmost can be reached. As it opens it has the keyboard, and TalkBack
// goes with that and reads its name, unless a field inside has taken it already. Once the last
// closes, what had it has it back: the button that opened it, or the page. A <dialog> marked so
// opens as a modal one, which keeps everything else out of reach by itself. The topmost is the one
// drawn on top (top.js), which isn't always the one that opened last.

import { place } from './top.js';

// over(focusShell, focusPage) makes the Svelte action: the shell's own two ways to move the
// keyboard between it and the page. The action's value is how far up its element is drawn.
export function over(focusShell, focusPage) {
  // Those up, {node, over}, the topmost last, and what is out of reach for it.
  const up = [];
  let held = [];
  // What had the keyboard before the first: an element of the shell's, or null for the page.
  let from;

  // Everything beside node, all the way up, but the backdrop, whose taps close the sheet, and a
  // dialog, which may open together with the sheet it lies over.
  function behind(node) {
    const found = [];
    for (let at = node; at !== document.body && at.parentElement; at = at.parentElement) {
      for (const el of at.parentElement.children) if (el !== at && el instanceof HTMLElement && !(el instanceof HTMLDialogElement) && !('backdrop' in el.dataset)) found.push(el);
    }
    return found;
  }

  // Leaves the topmost alone in reach. What is out of reach by its own doing isn't ours to give
  // back.
  function reach() {
    for (const el of held) el.inert = false;
    const top = up.at(-1)?.node;
    held = top && !(top instanceof HTMLDialogElement) ? behind(top).filter((el) => !el.inert) : [];
    for (const el of held) el.inert = true;
  }

  function take(node) {
    focusShell();
    if (!node.contains(document.activeElement)) node.focus({ preventScroll: true });
  }

  return (node, above = 0) => {
    if (from === undefined) from = document.hasFocus() && document.activeElement !== document.body ? document.activeElement : null;
    node.tabIndex = -1;
    if (node instanceof HTMLDialogElement) {
      node.showModal();
      // The whole question, not its first button.
      node.focus({ preventScroll: true });
    }
    const entry = { node, over: above };
    place(up, entry);
    reach();
    // After a field's own focus.
    setTimeout(() => up.at(-1) === entry && take(node));
    return {
      destroy() {
        up.splice(up.indexOf(entry), 1);
        reach();
        // In a moment, as another often opens in this one's place, or what it chose takes the
        // keyboard itself.
        setTimeout(() => {
          if (up.length) return take(up.at(-1).node);
          const to = from;
          from = undefined;
          if (to === undefined || (document.hasFocus() && document.activeElement !== document.body)) return;
          if (to?.isConnected) to.focus({ preventScroll: true });
          else focusPage();
        });
      },
    };
  };
}
