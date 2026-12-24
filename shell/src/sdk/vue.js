// The SDK for a shell written in Vue: the names a Vue shell uses, over the framework-free
// SDK (shell.js, regions.js). state is a reactive copy of the SDK's that follows it, so
// whatever reads it is drawn again when Go changes it, and the helpers read that copy.
// The region markers are directives: createApp(App).directive('shell', vShell)
// .directive('drag', vDrag).directive('page', vPage).

import { computed, nextTick, onBeforeUnmount, reactive, watchEffect } from 'vue';
import * as sdk from './shell.js';
import { drag, page, shell } from './regions.js';

export { vQuestion } from './question.js';
export { focusPage, isNewTab, saveData, saveProfileData, send, setFrame, setPref, tabLabel } from './shell.js';
export { chooseContextItem, closeContextMenu, contextMenuPoint } from './contextmenu.js';
export { clearDownloads, downloadAction } from './downloads.js';
export { answerDialog, answerPasskey, dialogFor, sheetDialog } from './dialogs.js';
export { closeFind, findNext, findText } from './find.js';
export { goToHistory, historyRows, listHistory } from './history.js';
export { closePinFolder, movePin, newPinFolder, openPin, pinFolderItems, pinIndent, pinItems, pinRows, pinsIn, pinTab, removePinFolder, renamePin, unpin } from './pins.js';
export { requestBarMenu, requestMenu, runMenuItem } from './menu.js';
export { chooseSuggestion, suggest, suggestionKinds, typedFirst } from './suggest.js';
export { answerOpenFolder, bookmark, folders, foldersAtATime, foldersFor, isBookmarked, moveBookmark, openFolder, removeBookmark, saveBookmark, searchBookmarks, topFolder } from './bookmarks.js';
export { asksFolders } from './folders.js';
import { showFolders, wholeTree as whole } from './folders.js';

// showingFolders says, while the component that calls it in its setup is there, the folders
// it shows: ids() is read as an effect, so a change of folder tells Go (folders.js). For a
// shell that asks for a folder at a time; for one with the whole tree it does nothing.
export function showingFolders(ids) {
  const key = {};
  watchEffect(() => showFolders(key, ids()));
  onBeforeUnmount(() => showFolders(key, []));
}

// wholeTree is every folder and bookmark, asked of Go once for a part that searches them all
// itself (folders.js).
export const wholeTree = () => whole(state);

export const state = reactive({ ...sdk.state });
sdk.onChange((fields) => Object.assign(state, fields));

export const activeTab = computed(() => sdk.activeTab(state));
export const controlSpace = computed(() => sdk.controlSpace(state));
export const workspaceOf = (tab) => sdk.workspaceOf(state, tab);
export const keyLabel = (action) => sdk.keyLabel(state, action);
export const crashPaths = () => sdk.crashPaths(state);

// connect, with Vue's nextTick as the wait for the view to draw.
export const connect = (handlers) => sdk.connect(handlers, nextTick);

// v-shell, v-drag and v-page="tab.id".
export const vShell = { mounted: shell.mark, unmounted: shell.unmark };
export const vDrag = { mounted: drag.mark, unmounted: drag.unmark };
export const vPage = {
  mounted: (el, { value }) => page.mark(el, value),
  updated: (el, { value }) => page.update(el, value),
  unmounted: page.unmark,
};
