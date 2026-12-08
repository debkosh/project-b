// What a shell sends about bookmarks (docs/bookmark-folders.md): the star, and the panel it
// opens. What Go sends is state.bookmarks, the tree, and state.bookmarkPanel, the panel to
// show (shell.js). The Bookmarks page, a tab of ours, makes folders and moves entries.

import { send } from './channel.js';
import { asksFolders, foldersAtATime as atATime } from './folders.js';

export { folders, foldersFor, topFolder } from '@/ui/bookmarks.js';
export { searchBookmarks, showFolders } from './folders.js';

// foldersAtATime has the shell ask for its bookmarks a folder at a time (folders.js). Call it
// once, before connect.
export const foldersAtATime = () => atATime(send);

// bookmark is the star: Go bookmarks url with title into the folder last saved in, or finds
// its bookmark, and answers with bookmarkPanel, the panel for it.
export function bookmark(url, title) {
  send({ t: 'bookmark', url, title });
}

// saveBookmark is the panel's Enter: the bookmark's title and folder, where the next goes too.
export function saveBookmark(id, title, parent) {
  send({ t: 'saveBookmark', bookmark: id, title, parent });
}

// removeBookmark is the panel's Remove.
export function removeBookmark(id) {
  send({ t: 'removeBookmark', bookmark: id });
}

// moveBookmark puts a folder, or a bookmark, first in folder parent, '' the top: a held
// folder's Move to… on a phone.
export function moveBookmark(id, parent) {
  send({ t: 'moveBookmark', bookmark: id, parent });
}

// The addresses bookmarked in each list, made once: Go sends a new list for each change.
const addresses = new WeakMap();

// isBookmarked says whether url, tab's address, is one of state's bookmarks. The star asks at
// each change of the window, and looking through thousands each time showed (core/perf's big
// profile). A shell that asks for a folder at a time hasn't every bookmark: Go says which tabs
// are bookmarked.
export function isBookmarked(state, url, tab) {
  if (!url) return false;
  if (asksFolders() && tab !== undefined) return state.bookmarkedTabs.includes(tab);
  const list = state.bookmarks;
  let urls = addresses.get(list);
  if (!urls) {
    urls = new Set();
    for (const b of list) if (b.kind === 'bookmark') urls.add(b.url);
    addresses.set(list, urls);
  }
  return urls.has(url);
}
