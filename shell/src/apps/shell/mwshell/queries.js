import { shownAddress } from '@/names.js';

// One count for every suggest this shell sends, so each answer reaches the part that asked:
// the address field, the Tabs page's, or the new tab page.
let last = 0;

export function nextQuery() {
  return ++last;
}

// An address as a row shows it: without its scheme and www., nor a bare site's slash.
export const bareURL = (url) => shownAddress(url).replace(/^https?:\/\/(www\.)?/, '').replace(/^([^/]*)\/$/, '$1');
