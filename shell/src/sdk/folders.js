// Bookmarks a folder at a time (docs/bookmark-folders.md, "A folder at a time"). A shell, or
// the Bookmarks page, that calls foldersAtATime() before connect says in its ready that it
// does without the whole tree, and Go sends it every folder, with its count and first sites,
// and the entries of the folders it says it shows (showFolders). state.bookmarks keeps the
// tree's shape from them: every folder, and what each shown folder holds, in their places,
// so the tree's helpers (ui/bookmarks.js) read it as they read the whole tree, its counts and
// sites coming from Go's. Whether an address is bookmarked comes from state.bookmarkedTabs,
// by the tab.

let atATime = false;
// send is how what this asks goes to Go: the shell's channel, or the page's.
let send = null;

// foldersAtATime has this shell or page ask for a folder at a time, sending on via. Call it
// once, before connect.
export function foldersAtATime(via) {
  atATime = true;
  send = via;
}

// asksFolders says whether this shell does: what its ready says without.
export const asksFolders = () => atATime;

// What each shown folder holds, as Go last sent it: kept while a folder is shown again, so
// its rows stay until its new copy comes.
const held = new Map();
let folderList = [];

// The folders each part of the shell shows, by a key of its own, and their union as last
// sent to Go.
const demand = new Map();
let asked = '';

// showFolders says the folders a part of the shell shows now, by its key; [] when it shows
// none. Go is told the union of every part's, when it changes.
export function showFolders(key, ids) {
  if (!atATime) return;
  if (ids.length) demand.set(key, ids);
  else demand.delete(key);
  const all = [...new Set([...demand.values()].flat())].sort();
  const now = JSON.stringify(all);
  if (now === asked) return;
  asked = now;
  // A folder no longer shown is forgotten: Go stops sending it, and what it held would go
  // stale, a bookmark moved out of it still in it.
  for (const id of held.keys()) if (!all.includes(id)) held.delete(id);
  send({ t: 'showFolders', folders: all });
}

// tree is state.bookmarks made from what Go sent: the folders, then each shown folder's
// entries, sorted by their places as the whole tree is; with the folders' counts and sites
// beside it, as the helpers read them.
function tree() {
  const seen = new Set();
  const out = [];
  for (const f of folderList) {
    if (f.id === '') continue;
    seen.add(f.id);
    out.push({ id: f.id, parent: f.parent, kind: 'folder', title: f.title, url: '', place: f.place });
  }
  for (const entries of held.values()) {
    for (const e of entries) {
      if (seen.has(e.id)) continue;
      seen.add(e.id);
      out.push(e);
    }
  }
  out.sort((a, b) => (a.place < b.place ? -1 : a.place > b.place ? 1 : 0));
  // Beside the entries, not among them; writable, so a framework's proxy may wrap them.
  const beside = (name, value) => Object.defineProperty(out, name, { value, writable: true, configurable: true });
  beside('held', new Set(held.keys()));
  beside('counts', new Map(folderList.map((f) => [f.id, f.count])));
  beside('sites', new Map(folderList.map((f) => [f.id, { sites: f.sites || [], own: f.own || 0 }])));
  return out;
}

// The searches asked and not yet answered, by id.
const searches = new Map();
let nextSearch = 0;

// searchBookmarks is the bookmarks in folder, '' for all, whose title or address has every
// word of text, a hundred at a time from the from'th: {found, more}.
export function searchBookmarks(text, folder = '', from = 0, limit = 0) {
  const id = ++nextSearch;
  send({ t: 'bookmarkSearch', id, text, folder, from, ...(limit ? { limit } : {}) });
  return new Promise((resolve) => searches.set(id, resolve));
}

// wholeTree is the whole tree, every folder and every bookmark, in its places, as a shell
// that has it whole keeps it: asked of Go once, for a part that searches every bookmark
// itself while it is open, such as Standard's command box. For a shell with the whole tree
// it is that.
export async function wholeTree(state) {
  if (!atATime) return state.bookmarks;
  const { found } = await searchBookmarks('', '', 0, 100000);
  const folders = folderList.filter((f) => f.id !== '').map((f) => ({ id: f.id, parent: f.parent, kind: 'folder', title: f.title, url: '', place: f.place }));
  return [...folders, ...found].sort((a, b) => (a.place < b.place ? -1 : a.place > b.place ? 1 : 0));
}

// folderMessage takes what Go sends about folders, and gives state's fields that change, or
// null for a message of another kind.
export function folderMessage(m) {
  if (!atATime) return null;
  switch (m.t) {
    case 'snapshot':
      // A shell reloaded starts again: Go sends a folder only once it is asked again.
      held.clear();
      asked = '';
      folderList = m.bookmarkFolders || [];
      if (demand.size) showFolders(null, []);
      return { bookmarks: tree() };
    case 'bookmarkFolders':
      folderList = m.bookmarkFolders;
      return { bookmarkFolders: folderList, bookmarks: tree() };
    case 'bookmarkFolder':
      held.set(m.id, m.entries);
      return { bookmarks: tree() };
    case 'bookmarkSearch':
      searches.get(m.id)?.({ found: m.found, more: m.more });
      searches.delete(m.id);
      return {};
  }
  return null;
}
