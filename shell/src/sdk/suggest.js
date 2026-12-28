// What a shell sends about suggestions: one ranked list from Go for any field that takes an
// address or a search, each row {kind, title, detail, url, tab, action, inline}, kind being
// address, search, tab, history, action, bookmark or closed (docs/daily-driver.md). The
// answer comes as the suggestions message, {id, items}; how the list looks is the shell's
// own.

import { send } from './channel.js';

// Every kind of row, for a shell that draws them all. A closed row, a tab closed lately, comes
// only with nothing typed.
export const suggestionKinds = ['address', 'search', 'tab', 'history', 'action', 'bookmark', 'closed'];

// suggest asks for the list for text, with rows of the kinds named; id comes back with the
// answer, so a late one for an earlier text is told apart. With nothing typed the list is
// what a new tab offers, eight rows at most: with closed asked for, the tabs closed lately,
// three at most; then the sites visited most, as history rows, and the newest bookmarks.
export function suggest(id, text, kinds = suggestionKinds) {
  send({ t: 'suggest', id, text, kinds });
}

// chooseSuggestion runs a row: Go loads its address or search in the active tab, or in a
// new one, shows its tab, in whichever window it is, reopens a closed tab, or runs its
// action. A new tab is beside the active one, in its group, as a link's is; with a workspace,
// last in that workspace and in no group, as New tab's is.
export function chooseSuggestion(row, newTab = false, workspace = undefined) {
  send({ t: 'chooseSuggestion', row, newTab, ...(workspace === undefined ? {} : { workspace }) });
}

// pageKinds and pageRows are for a field that lists only pages: Go's list for the kinds, without
// its search, which Enter does unlisted, unless an action goes first and leaves it one row away.
export const pageKinds = ['search', 'history', 'action'];
export const pageRows = (items) => (items[0]?.kind === 'action' ? items : items.filter((r) => r.kind !== 'search'));

// enterRuns says whether Enter runs the list's first action, with none of its rows chosen: Go puts
// one ahead of the search only then. Its row is tinted as a chosen one is.
export const enterRuns = (items, chosen = -1) => chosen < 0 && items[0]?.kind === 'action' && items.some((r) => r.kind === 'search');

// typedFirst is a list after a delete, when Enter must be what was typed: the row that is
// the typed text, the address or else the search whose title is the text, goes first, and
// the completing row, which may be an address row for a host, keeps its place with no
// completion. The search is otherwise last (docs/daily-driver.md, What the address field
// suggests).
export function typedFirst(list, text) {
  if (list[0]?.kind === 'action') return list; // Named by what is typed as it is.
  const rows = list.map((r, i) => (i === 0 ? { ...r, inline: '' } : r));
  const own = rows.findIndex((r, i) => i > 0 && (r.kind === 'address' || r.kind === 'search') && r.title === text.trim());
  return own > 0 ? [rows[own], ...rows.slice(0, own), ...rows.slice(own + 1)] : rows;
}
