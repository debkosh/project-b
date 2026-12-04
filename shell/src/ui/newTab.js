// What the desktop shells' new tab shares (docs/design-system.md, "The desktop's new tab has
// the phone's sections"): the sites visited most, one row of seven; the tabs closed lately,
// folded to one line; and the top bookmark folder, two rows at most, a folder opening in
// place. Go's list for nothing typed gives the first two (docs/daily-driver.md, A new tab),
// as it gives a phone's new tab. How they look is each shell's: NewTabSections.vue and
// NewTabSections.svelte draw them as tiles or rows in the density chosen, Terminal as lines.

import { send } from '@/sdk/channel.js';
import { suggest } from '@/sdk/suggest.js';

// How many a row holds, the sites' one row and the bookmarks' two.
export const perRow = 7;
export const markRows = 2;

// densityOf is the density the prefs choose: Compact unless Tiles or List.
export const densityOf = (prefs) => (['tiles', 'list'].includes(prefs?.density) ? prefs.density : 'compact');

// The asks' ids count from far above any a shell's own fields count to, so an answer
// reaches the part that asked.
let last = 2 ** 40;
const asking = new Set();

// newTabSuggestions gives Go's suggestions message to the new tabs that asked: a shell's
// connect calls it beside its own fields'.
export function newTabSuggestions(m) {
  for (const take of asking) take(m);
}

// newTabLists asks Go for the sites visited most and the tabs closed lately, and gives each
// answer to its callback, each closed address once. ask asks again; stop ends it.
export function newTabLists(onSites, onClosed) {
  const ids = { sites: 0, closed: 0 };
  const take = (m) => {
    const items = m.items || [];
    if (m.id === ids.sites) onSites(items.slice(0, perRow));
    if (m.id === ids.closed) onClosed(items.filter((row, i) => items.findIndex((r) => r.url === row.url) === i));
  };
  asking.add(take);
  const ask = () => {
    suggest((ids.sites = ++last), '', ['history']);
    suggest((ids.closed = ++last), '', ['closed']);
  };
  ask();
  return { ask, stop: () => asking.delete(take) };
}

// openIn loads url in the new tab tab, making it the active one first when it isn't, as a
// press in a pane does.
export function openIn(tab, active, url) {
  if (tab && tab !== active) send({ t: 'activateTab', id: tab });
  send({ t: 'navigate', text: url });
}

// reopenIn reopens a closed tab's row in the new tab's place.
export function reopenIn(tab, active, row) {
  if (tab && tab !== active) send({ t: 'activateTab', id: tab });
  send({ t: 'chooseSuggestion', row, newTab: false });
}

// letterOf is the letter on a site's mark: its name's first, else its host's.
export const letterOf = (title, host) => ((title || '').trim()[0] || host[0] || '?').toUpperCase();
