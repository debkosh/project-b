// What a screen reader and the keyboard make of a sheet or a dialog drawn over a phone's
// window. It is a part of the shell's page, so nothing told TalkBack that one opened: it
// stayed on what was behind, silent (docs/fragility.md, "A sheet opened in silence"). While
// one is up, only the topmost can be reached. As it opens it has the keyboard, and TalkBack
// goes with that and reads its name, unless a field inside has taken it already. Once the last
// closes, what had it has it back: the button that opened it, or the page. A <dialog> marked so
// opens as a modal one, which keeps everything else out of reach by itself.

// over(focusShell, focusPage) makes the Svelte action: the shell's own two ways to move the
// keyboard between it and the page.
export function over(focusShell, focusPage) {
  const up = [];
  // How many of those up hold each element out of reach.
  const held = new Map();
  // What had the keyboard before the first: an element of the shell's, or null for the page.
  let from;

  function hold(el) {
    if (!held.has(el)) {
      // Out of reach by its own doing: not ours to give back.
      if (el.inert) return false;
      el.inert = true;
    }
    held.set(el, (held.get(el) || 0) + 1);
    return true;
  }

  function release(el) {
    const n = held.get(el) - 1;
    if (n) return held.set(el, n);
    held.delete(el);
    el.inert = false;
  }

  // Everything beside node, all the way up, but the backdrop, whose taps close the sheet, and a
  // dialog, which may open together with the sheet it lies over.
  function behind(node) {
    const found = [];
    for (let at = node; at !== document.body && at.parentElement; at = at.parentElement) {
      for (const el of at.parentElement.children) if (el !== at && el instanceof HTMLElement && !(el instanceof HTMLDialogElement) && !('backdrop' in el.dataset)) found.push(el);
    }
    return found;
  }

  function take(node) {
    focusShell();
    if (!node.contains(document.activeElement)) node.focus({ preventScroll: true });
  }

  return (node) => {
    if (from === undefined) from = document.hasFocus() && document.activeElement !== document.body ? document.activeElement : null;
    node.tabIndex = -1;
    const modal = node instanceof HTMLDialogElement;
    if (modal) {
      node.showModal();
      // The whole question, not its first button.
      node.focus({ preventScroll: true });
    }
    const hid = modal ? [] : behind(node).filter(hold);
    up.push(node);
    // After a field's own focus.
    setTimeout(() => up.at(-1) === node && take(node));
    return {
      destroy() {
        up.splice(up.indexOf(node), 1);
        hid.forEach(release);
        // In a moment, as another often opens in this one's place, or what it chose takes the
        // keyboard itself.
        setTimeout(() => {
          if (up.length) return take(up.at(-1));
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
