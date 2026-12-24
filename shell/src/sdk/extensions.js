// What a shell sends about extensions. What Go sends is state.extensions (shell.js); how
// the buttons, their menu and the install prompt look is the shell's own. The engine
// draws an extension's popup itself, in a view of its own, under the button that opened
// it, and a press anywhere else in the shell closes it (shell.js).

import { send } from './channel.js';

// pressExtension is a press on extension id's button, the element el: Go opens its popup
// under el, closes it when it is the one open, or tells the extension it was clicked.
export function pressExtension(id, el) {
  const r = el.getBoundingClientRect();
  send({ t: 'extensionClick', extension: id, rect: { x: r.x, y: r.y, w: r.width, h: r.height } });
}

// pinExtension puts extension id's button on the toolbar, or takes it off.
export function pinExtension(id, on) {
  send({ t: 'extensionPin', extension: id, on });
}

// manageExtensions opens settings at its Extensions section.
export function manageExtensions() {
  send({ t: 'extensionsManage' });
}

// answerExtensionPrompt answers prompt, the question the shell shows: yes or no.
export function answerExtensionPrompt(prompt, on) {
  send({ t: 'extensionAnswerPrompt', question: prompt.number, on });
}

// Asks the person whether to allow what an extension's update asks for, one in asking.
export const allowExtension = (id) => send({ t: 'extensionAllow', extension: id });

// dismissExtensionPrompt closes the prompt with no answer, as Escape does.
export const dismissExtensionPrompt = () => send({ t: 'extensionDismissPrompt' });

// takeKeyboard gives the shell the keyboard for a question about an extension. The page had
// it, and gets it back by the shell's own focusPage once the question is gone: importing that
// here would bring shell.js, which reports a layout, into the settings page (channel.js).
// answer, the safe one of a question's, is the button that has it, and shows that it has: a
// question opened with the mouse has no ring else, nor does a button showModal focused already.
export function takeKeyboard(answer) {
  send({ t: 'focusShell' });
  answer?.blur();
  answer?.focus({ focusVisible: true });
}

// dismissRefused closes the word on an install a store's page began that failed.
export const dismissRefused = () => send({ t: 'extensionDismissRefused' });

// isTyping is whether a field of the shell's has the keyboard, which a word nobody asked for
// doesn't take from it.
export const isTyping = () => document.hasFocus() && !!document.activeElement?.matches('input, textarea, [contenteditable]');

// dismissPartly closes the word on an extension just added that doesn't fully work, and
// partlyDetails opens Settings at its row, its details open.
export const dismissPartly = () => send({ t: 'extensionDismissPartly' });
export const partlyDetails = (id) => send({ t: 'extensionDetails', extension: id });
