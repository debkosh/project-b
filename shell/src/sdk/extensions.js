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

// getExtensions opens the store beside the tab shown.
export function getExtensions() {
  send({ t: 'extensionOpenStore' });
}

// answerExtensionPrompt answers prompt, the question the shell shows: yes or no.
export function answerExtensionPrompt(prompt, on) {
  send({ t: 'extensionAnswerPrompt', question: prompt.number, on });
}

// Asks the person whether to allow what an extension's update asks for, one in asking.
export const allowExtension = (id) => send({ t: 'extensionAllow', extension: id });

// dismissExtensionPrompt closes the prompt with no answer, as Escape does.
export const dismissExtensionPrompt = () => send({ t: 'extensionDismissPrompt' });

// dismissRefused closes the word on an install a store's page began that failed.
export const dismissRefused = () => send({ t: 'extensionDismissRefused' });

// isTyping is whether a field of the shell's has the keyboard, which a word nobody asked for
// doesn't take from it.
export const isTyping = () => document.hasFocus() && !!document.activeElement?.matches('input, textarea, [contenteditable]');

// partlyWords is what is said of an extension just added that doesn't do its job yet: of a script
// manager whose scripts aren't allowed (ux, 2026-12-25), of one that is only a panel for the
// developer tools, or of one whose background couldn't start.
export const partlyWords = (p) =>
  p.scriptsOff ? 'User scripts are off until you allow them.' : p.panelOnly ? "It doesn't work in Project B yet." : "It doesn't fully work in Project B yet.";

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
