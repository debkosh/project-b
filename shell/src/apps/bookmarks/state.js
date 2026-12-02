// The Bookmarks page's copy of what Go keeps (docs/bookmark-folders.md): the profile's
// bookmarks and folders, asked for a folder at a time, as the shells do ("A folder at a
// time", sdk/folders.js): every folder with its count, and what the folder shown holds. Its
// search is Go's. Only Go changes it; the page starts from a snapshot.

import { reactive } from 'vue';
import { bridge } from '@/bridge.js';
import { folderMessage, foldersAtATime } from '@/sdk/folders.js';

const channel = bridge('bookmarks');
export const send = channel.send;
export { searchBookmarks, showFolders } from '@/sdk/folders.js';
foldersAtATime(send);
export const { mark, firstPaint, inputs } = channel.timeline;

export const state = reactive({
  ready: false,
  theme: 'system',
  tones: null,
  // The tree as a flat list in its places, each {id, parent, kind, title, url, added,
  // modified, place} (ui/bookmarks.js): every folder, and what the folder shown holds.
  bookmarks: [],
  // Go's refusal of the last edit, {id, error}, or null.
  refused: null,
  // How much a phone fits (docs/design-system.md, On a phone): compact, tiles or list.
  density: 'compact',
});

export function connect() {
  channel.listen(
    (m) => {
      const folders = folderMessage(m);
      // Each change sends the folders, so an edit that took clears its refusal.
      if (m.t === 'bookmarkFolders') state.refused = null;
      if (folders && m.t !== 'snapshot') {
        Object.assign(state, folders);
        return;
      }
      switch (m.t) {
        case 'snapshot':
          Object.assign(state, { ready: true, theme: m.theme, tones: m.tones, density: m.density || 'compact', ...folders });
          break;
        case 'error':
          state.refused = { id: m.id, error: m.error };
          break;
        case 'theme':
          state.theme = m.theme;
          break;
        case 'density':
          state.density = m.density;
          break;
        case 'tones':
          state.tones = m.tones;
          break;
      }
    },
    () => send({ t: 'ready', without: ['bookmarks'] }),
  );
}
