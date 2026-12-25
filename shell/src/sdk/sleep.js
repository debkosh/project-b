// What a shell shows and sends about a sleeping tab (docs/sleeping-tabs.md): one with no page in
// memory, slept or restored and not shown yet. It loads once it is shown.

import { send } from './channel.js';
import { shownRoot, tabsOf } from './splits.js';

// asleep says a tab is drawn asleep: its icon grey. A pinned one keeps its icon always.
export const asleep = (tab) => !!tab?.asleep && !tab.pin;

// tipOf is a tab's tip: its name, and that it sleeps.
export const tipOf = (tab, name) => (asleep(tab) ? `${name}\nSleeping` : name);

// asleepWords is that in words, to follow a name a screen reader says.
export const asleepWords = (tab) => (asleep(tab) ? ', sleeping' : '');

// sleeps says a tab's menu has Put Tab to Sleep: a site's page, awake and not on screen. Not on
// a phone, which has no such thing yet.
export function sleeps(state, tab) {
  const root = shownRoot(state);
  return state.platform !== 'android' && !!tab.url && !tab.page && !tab.asleep && !(root && tabsOf(root).includes(tab.id));
}

// sleepTab asks Go to put it to sleep; Go asks the person first when something would be lost.
export const sleepTab = (tab) => send({ t: 'sleepTab', id: tab.id });
