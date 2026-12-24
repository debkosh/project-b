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
//
// It asks again behind the layout that says the question covers the window, which regions.js
// sends in the next frame: until the window has it, a press where the question is drawn goes to
// the page, and the keyboard with it, and Escape would no longer close the question. The button
// is focused again only if it lost its ring by that, so a screen reader hears it once.
export function takeKeyboard(answer) {
  const take = () => {
    send({ t: 'focusShell' });
    if (!answer || answer.matches(':focus-visible')) return;
    answer.blur();
    answer.focus({ focusVisible: true });
  };
  take();
  requestAnimationFrame(() => setTimeout(() => (!answer || answer.isConnected) && take()));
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

// An extension the store took down, or warns of, is off until the person says otherwise. mark is
// "malware", "policy" or "unwanted", as Go sends it, and these are its words (ux, 2026-12-24):
// offFor the line under its name while it is off, onFor while it is on all the same, and
// markWords the question's, sites being what it could read, "all", "some" or "".
const marks = {
  malware: ["the store says it's harmful", "The store says it's harmful", 'The Chrome Web Store took it down as harmful.'],
  policy: ["it broke the store's rules", "The store says it broke its rules", 'The Chrome Web Store took it down for breaking its rules.'],
  unwanted: ['the store says it may be unwanted', 'The store says it may be unwanted', "The Chrome Web Store says it may do things you didn't ask for."],
};
export const offFor = (mark) => `Turned off: ${marks[mark][0]}`;
export const onFor = (mark) => marks[mark][1];
export function markWords({ mark, sites }) {
  const read = mark === 'malware' && sites ? ` While it was on, it could read and change what's on ${sites === 'some' ? 'some sites' : 'every site'}.` : '';
  return marks[mark][2] + read;
}

// The answers to that question. dismissMarked is none, as Escape is, and laterMarked puts off
// one that opened by itself over someone typing.
export const keepOff = () => send({ t: 'extensionKeepOff' });
export const turnOnAnyway = () => send({ t: 'extensionTurnOnAnyway' });
export const askRemove = () => send({ t: 'extensionAskRemove' });
export const dismissMarked = () => send({ t: 'extensionDismissMarked' });
export const laterMarked = () => send({ t: 'extensionLaterMarked' });
