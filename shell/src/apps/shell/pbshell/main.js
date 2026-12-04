import { createApp } from 'vue';
import '@/design.css';
import App from './App.vue';
import { connect, foldersAtATime, vDrag, vPage, vShell } from '@/sdk/vue.js';
import { findBar } from '@/ui/find.js';
import { downloadsPanel } from '@/ui/downloads.js';
import { newTabSuggestions } from '@/ui/newTab.js';
import { addressBar, newTabBox, toNewTab } from './state.js';

createApp(App).directive('shell', vShell).directive('drag', vDrag).directive('page', vPage).mount('#app');
// Bookmarks a folder at a time (docs/bookmark-folders.md): the whole tree, thousands of them,
// held the main thread at every start and every change.
foldersAtATime();
connect({
  suggestions: (m) => {
    addressBar.suggestions(m.id, m.items || []);
    newTabBox.suggestions(m.id, m.items || []);
    newTabSuggestions(m);
  },
  focusAddressBar: () => addressBar.focus(),
  focusFind: () => findBar.focus(),
  downloadStarted: () => downloadsPanel.started(),
  // Standard takes New Tab (core/shells/registry.json): it goes to the window's new tab.
  action: (m) => m.id === 'tab.new' && toNewTab(),
});
