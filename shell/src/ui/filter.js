// Searching a list: what the shell's and our pages' search fields keep as a person types.
// The items that have it as it was typed, in one of their texts, are what was meant, and hide
// the rest: "page a" is Page A, though Page B at localhost has a "page" and an "a" too. With
// none, every word typed must be in the item, in any order, each with one typo forgiven, so
// "sbi shankuan" finds the sbi.co.in login whose username is shankuand. uFuzzy does that
// (github.com/leeoniya/uFuzzy); the list keeps its own order. core/bookmarks/match.go is Go's.

import uFuzzy from '@leeoniya/ufuzzy';

const fuzzy = new uFuzzy({ intraMode: 1 });

// find gives the items whose texts, joined, match what was typed; all of them when nothing
// is. texts(item) is the item's searchable words: a site and a username, a title and an
// address. Words uFuzzy can't take apart, such as a script it doesn't split, are found only as
// typed.
export function find(items, texts, query) {
  const typed = (query || '').trim();
  if (!typed) return items;
  const lower = typed.toLowerCase();
  const exact = items.filter((item) => texts(item).some((t) => t && t.toLowerCase().includes(lower)));
  if (exact.length) return exact;
  const hay = items.map((item) => texts(item).filter((t) => t).join(' '));
  const [found] = fuzzy.search(hay, typed, 1, 0);
  const kept = new Set(found || []);
  return items.filter((_, i) => kept.has(i));
}
