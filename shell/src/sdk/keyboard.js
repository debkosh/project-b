// takeKeyboard gives the shell the keyboard for a question it draws over a page: a page's own
// dialog, a passkey's card, a question about an extension. The page had it, and gets it back by
// the shell's own focusPage once the question is gone. This imports the channel alone: the
// settings page has the extension files too, and shell.js would report a layout from there.
//
// answer is what in the question has the keyboard, its safe button or its field, and shows
// that it has: a question opened with the mouse has no ring else, nor does a button showModal
// focused already.
//
// It asks again behind the layout that says the question covers its place, which regions.js
// sends in the next frame: until the window has it, a press where the question is drawn goes to
// the page, and the keyboard with it, and Escape would no longer close the question. The button
// is focused again only if it lost its ring by that, so a screen reader hears it once, and not
// if another control has the keyboard by then, as one Tab was pressed to.

import { send } from './channel.js';

export function takeKeyboard(answer) {
  const focus = () => {
    if (!answer || answer.matches(':focus-visible')) return;
    answer.blur();
    answer.focus({ focusVisible: true });
  };
  send({ t: 'focusShell' });
  focus();
  requestAnimationFrame(() => setTimeout(() => {
    if (answer && !answer.isConnected) return;
    send({ t: 'focusShell' });
    const now = answer?.getRootNode().activeElement;
    if (!now || now === answer || now === document.body) focus();
  }));
}
