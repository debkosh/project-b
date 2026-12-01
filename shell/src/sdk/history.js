// What a shell sends about a tab's session history, for a hold on Back or Forward. Go
// answers listHistory with state.history (shell.js): {tab, entries, current}, the entries
// oldest first, each {url, title}, and the index of the one shown. How the list looks is
// the shell's own.

import { send } from './channel.js';

// listHistory asks for the active tab's history.
export function listHistory() {
  send({ t: 'listHistory' });
}

// goToHistory moves tab to the entry at index of the history Go gave, in one step.
export function goToHistory(tab, index) {
  send({ t: 'goToHistory', id: tab, index });
}

// The most a list under Back or Forward shows: a long trail would make a sheet taller
// than the screen, and Show full history has the rest.
export const HISTORY_ROWS = 12;

// historyRows is one side of the history, nearest first, for the list under Back
// ("back") or Forward ("forward"), at most HISTORY_ROWS: each entry with its index, for
// goToHistory. None until Go has answered for tab.
export function historyRows(history, tab, side) {
  if (!history || history.tab !== tab) return [];
  const rows = history.entries.map((e, index) => ({ ...e, index }));
  return (side === 'back' ? rows.slice(0, history.current).reverse() : rows.slice(history.current + 1)).slice(0, HISTORY_ROWS);
}
