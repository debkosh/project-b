// The SDK for a shell written in Svelte 5, over the framework-free SDK (shell.js,
// regions.js). state is a $state copy of the SDK's that follows it, so markup and $derived
// that read it are drawn again when Go changes it; give it to the SDK's helpers,
// activeTab(state) and the rest, and what they read is followed too. The region markers
// are actions: use:shell, use:drag, use:page={tab.id}.

import { tick } from 'svelte';
import * as sdk from './shell.js';
import * as regions from './regions.js';
import { question as asks } from './question.js';

export { activeTab, controlSpace, crashPaths, focusPage, isNewTab, keyLabel, saveData, saveProfileData, send, setFrame, setPref, tabLabel, workspaceOf } from './shell.js';
export { chooseContextItem, closeContextMenu, contextMenuPoint } from './contextmenu.js';
export { clearDownloads, downloadAction } from './downloads.js';
export { answerDialog, answerPasskey, dialogFor, sheetDialog } from './dialogs.js';
export { closeFind, findNext, findText } from './find.js';
export { goToHistory, historyRows, listHistory } from './history.js';
export { closePinFolder, movePin, newPinFolder, openPin, pinFolderItems, pinIndent, pinItems, pinRows, pinsIn, pinTab, removePinFolder, renamePin, unpin } from './pins.js';
export { requestBarMenu, requestMenu, runMenuItem } from './menu.js';
export { chooseSuggestion, suggest, suggestionKinds, typedFirst } from './suggest.js';
export { answerOpenFolder, bookmark, folders, foldersAtATime, foldersFor, isBookmarked, moveBookmark, openFolder, removeBookmark, saveBookmark, searchBookmarks, topFolder } from './bookmarks.js';
import { showFolders } from './folders.js';
export { asksFolders } from './folders.js';

// showingFolders says, while the component that calls it is there, the folders it shows:
// ids() is read as an effect, so a change of folder tells Go (folders.js). For a shell that
// asks for a folder at a time; for one that has the whole tree it does nothing.
export function showingFolders(ids) {
  const key = {};
  $effect(() => showFolders(key, ids()));
  $effect(() => () => showFolders(key, []));
}

export const state = $state({ ...sdk.state });
sdk.onChange((fields) => Object.assign(state, fields));

// connect, with Svelte's tick as the wait for the view to draw.
export const connect = (handlers) => sdk.connect(handlers, (fn) => tick().then(fn));

export function shell(el) {
  regions.shell.mark(el);
  return { destroy: () => regions.shell.unmark(el) };
}

// question: the element asks the person something, and takes no press in its first half
// second (question.js): use:question={{ key, also }}.
export function question(el, options) {
  asks.mark(el, options);
  return { update: (next) => asks.update(el, next), destroy: () => asks.unmark(el) };
}

export function drag(el) {
  regions.drag.mark(el);
  return { destroy: () => regions.drag.unmark(el) };
}

export function page(el, tab) {
  regions.page.mark(el, tab);
  return { update: (next) => regions.page.update(el, next), destroy: () => regions.page.unmark(el) };
}
