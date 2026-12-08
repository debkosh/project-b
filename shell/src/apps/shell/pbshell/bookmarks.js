// What Standard's bookmark places share (docs/bookmark-folders.md, "Where bookmarks show"):
// a bookmark's mark, and the ways one or a folder of them opens. Each place shows only while
// its pref is on, read from state.prefs where it is drawn.

import { reactive } from 'vue';
import { openFolder, send, state } from '@/sdk/vue.js';
import { folders, inFolder, topFolder } from '@/ui/bookmarks.js';
import { find } from '@/ui/filter.js';
import { hostName } from '@/names.js';

export function host(url) {
  try {
    return hostName(url).replace(/^www\./, '');
  } catch {
    return url;
  }
}

// mark is what stands for a bookmark: the favicon of a tab that has its address open, else
// its site's first letter, on its site's tile (tint.js).
export function mark(url) {
  const h = host(url);
  return { favicon: tabFor(url)?.favicon || '', letter: (h[0] || '?').toUpperCase() };
}

// tabFor is this window's tab that has url open, if one does.
export function tabFor(url) {
  return state.tabs.find((t) => t.url === url);
}

// openHere loads url as the command box takes a row, in the new tab the box is on.
export function openHere(url) {
  send({ t: 'navigate', text: url });
}

// openTab shows url's tab when one has it open, else opens it in a new tab.
export function openTab(url) {
  const tab = tabFor(url);
  send(tab ? { t: 'activateTab', id: tab.id } : { t: 'newTab', text: url });
}

// What the sidebar's bookmarks show open, for as long as the window's shell runs: the
// section, and the folders unfolded, every one folded at first.
export const sidebarTree = reactive({ open: true, folders: new Set() });

// openGroup opens a folder's own bookmarks as a new tab group named after it, the first tab
// in front: Go's openFolder, which asks first of a big folder (OpenFolderAsk.vue).
export function openGroup(folder) {
  openFolder(folder, { asGroup: true });
}

// What the command box's bookmarks list on their left: All bookmarks, then every folder under
// the one it is in, each {id, title, depth}. All bookmarks is the top folder, searched whole.
export function finderFolders(list) {
  return [{ id: '', title: 'All bookmarks', depth: 0 }, ...folders(list).slice(1)];
}

// under is every bookmark in folder id and in its folders, in the tree's order.
export function under(list, id) {
  return inFolder(list, id).flatMap((e) => (e.kind === 'folder' ? under(list, e.id) : [e]));
}

// finderResults is what the command box's bookmarks list on their right for folder at and
// the text typed: the folder's bookmarks, its folders' too, whose title and address have every
// word typed, in any order (filter.js); then, with something typed, those elsewhere, after a rule. Each is {e, folder,
// elsewhere}: folder names the folder it is in when that isn't at, else ''.
export function finderResults(list, at, text) {
  const q = text.trim().toLowerCase();
  const found = new Set(find(list, (e) => [e.title, e.url], q).map((e) => e.id));
  const match = (e) => !q || found.has(e.id);
  const name = (id) => (id ? list.find((e) => e.id === id)?.title || '' : topFolder);
  const here = under(list, at).filter(match);
  const out = here.map((e) => ({ e, folder: e.parent === at ? '' : name(e.parent), elsewhere: false }));
  if (q && at) {
    const seen = new Set(here);
    for (const e of under(list, '')) if (!seen.has(e) && match(e)) out.push({ e, folder: name(e.parent), elsewhere: true });
  }
  return out;
}
