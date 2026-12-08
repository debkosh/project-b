// The bookmark tree as Go sends it (docs/bookmark-folders.md): a flat list of entries, each
// {id, parent, kind, title, url, added, modified, place}, kind bookmark or folder, parent ''
// for the top folder, in their places. What the star's panel and the Bookmarks page read
// of it.

// The top folder's name. It is no entry: its id is ''.
export const topFolder = 'Bookmarks';

// folders is every folder as a place a bookmark can go: the top first, then each folder
// under the one it is in, in their places, each {id, title, depth}.
export function folders(list) {
  const under = new Map();
  for (const e of list) {
    if (e.kind !== 'folder') continue;
    if (!under.has(e.parent)) under.set(e.parent, []);
    under.get(e.parent).push(e);
  }
  const out = [{ id: '', title: topFolder, depth: 0 }];
  const walk = (parent, depth) => {
    for (const f of under.get(parent) || []) {
      out.push({ id: f.id, title: f.title, depth });
      walk(f.id, depth + 1);
    }
  };
  walk('', 1);
  return out;
}

// foldersFor is the folders entry id can go into, as folders gives them: every one for a
// bookmark; for a folder, not itself nor one it holds, which Go refuses too.
export function foldersFor(list, id) {
  const out = [];
  let inside = 0;
  for (const f of folders(list)) {
    if (inside && f.depth > inside) continue;
    inside = f.id === id ? f.depth : 0;
    if (!inside) out.push(f);
  }
  return out;
}

// Each list's index, made once: Go sends a new list for each change, never changing one, and
// a shell asks of it at every draw, folder by folder, so reading thousands of entries for each
// question showed (core/perf's big profile). byId is each entry by its id; under what each
// folder holds, its folders first, then its bookmarks, each in their places; and children
// what it holds in their places, folders and bookmarks mixed.
const indexes = new WeakMap();

function indexOf(list) {
  let index = indexes.get(list);
  if (index) return index;
  const byId = new Map();
  const folders = new Map();
  const marks = new Map();
  for (const e of list) {
    byId.set(e.id, e);
    const into = e.kind === 'folder' ? folders : marks;
    if (!into.has(e.parent)) into.set(e.parent, []);
    into.get(e.parent).push(e);
  }
  const under = new Map();
  const children = new Map();
  for (const e of list) {
    if (!children.has(e.parent)) children.set(e.parent, []);
    children.get(e.parent).push(e);
  }
  for (const id of children.keys()) under.set(id, [...(folders.get(id) || []), ...(marks.get(id) || [])]);
  index = { byId, under, children };
  indexes.set(list, index);
  return index;
}

// inFolder is what folder id holds: its folders first, then its bookmarks, each in their
// places. The list it gives is shared: a caller reads it and doesn't change it.
export function inFolder(list, id) {
  return indexOf(list).under.get(id) || [];
}

// hasFolder says whether the list holds what folder id holds: the whole tree always does; one
// made from the folders a shell asked for, once that folder has come (sdk/folders.js).
export function hasFolder(list, id) {
  return !list.held || list.held.has(id);
}

// byId is the entry of that id, or undefined.
export function byId(list, id) {
  return indexOf(list).byId.get(id);
}

// childrenOf is what folder id holds in their places, folders and bookmarks mixed, as the
// bookmarks bar shows them. Shared, as inFolder's is.
export function childrenOf(list, id) {
  return indexOf(list).children.get(id) || [];
}

// bookmarksUnder is how many bookmarks folder id holds, in it and in its folders.
export function bookmarksUnder(list, id) {
  return bookmarkCounts(list).get(id) || 0;
}

// Each list's counts, made once: Go sends a new list for each change, never changing one.
const counted = new WeakMap();

// bookmarkCounts is how many bookmarks each folder holds, in it and in its folders, by its
// id, the top's ''; a folder with none isn't in it. One pass over the list: counting folder
// by folder read the whole list for each, which thousands of bookmarks in hundreds of
// folders made slow.
function bookmarkCounts(list) {
  // A tree made from the folders a shell asked for has Go's counts (sdk/folders.js).
  if (list.counts) return list.counts;
  let counts = counted.get(list);
  if (counts) return counts;
  const parent = new Map();
  for (const e of list) if (e.kind === 'folder') parent.set(e.id, e.parent);
  counts = new Map();
  for (const e of list) {
    if (e.kind === 'folder') continue;
    // Up to the top, each folder once: a loop in the tree, which Go never makes, ends.
    const seen = new Set();
    for (let at = e.parent; !seen.has(at); at = parent.get(at) ?? '') {
      seen.add(at);
      counts.set(at, (counts.get(at) || 0) + 1);
      if (at === '') break;
    }
  }
  counted.set(list, counts);
  return counts;
}

// folderSites is the addresses of up to n bookmarks a folder's tile shows: its own first,
// then its folders', in their places; Go's, for a tree made from the folders a shell asked
// for, which hasn't every bookmark (sdk/folders.js).
export function folderSites(list, id, n = 4) {
  if (list.sites) return (list.sites.get(id)?.sites || []).slice(0, n).map((s) => s.url);
  const out = [];
  const walk = (f) => {
    const here = inFolder(list, f);
    for (const e of here) if (e.kind === 'bookmark' && out.length < n) out.push(e.url);
    for (const e of here) if (e.kind === 'folder' && out.length < n) walk(e.id);
  };
  walk(id);
  return out;
}

// ownSites is up to n of a folder's own bookmarks, {url, title}, in their places, as a
// folder's tile on the phone shows them.
export function ownSites(list, id, n = 4) {
  if (list.sites) {
    const f = list.sites.get(id);
    return f ? f.sites.slice(0, Math.min(n, f.own)) : [];
  }
  return inFolder(list, id)
    .filter((e) => e.kind === 'bookmark')
    .slice(0, n);
}

// path is the folders from the top down to folder id, the top and id among them.
export function path(list, id) {
  const out = [];
  for (let at = id; at; ) {
    const f = indexOf(list).byId.get(at);
    if (!f) break;
    out.unshift({ id: f.id, title: f.title });
    at = f.parent;
  }
  return [{ id: '', title: topFolder }, ...out];
}
