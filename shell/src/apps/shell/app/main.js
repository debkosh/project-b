import { createApp, nextTick } from 'vue';
import '@/design.css';
import App from './App.vue';
import { connect, vDrag, vPage, vShell } from '@/sdk/vue.js';
import { downloadsPanel } from '@/ui/downloads.js';
import { downloads } from './downloads.js';

createApp(App).directive('shell', vShell).directive('drag', vDrag).directive('page', vPage).mount('#app');
connect({
  // The bar has the Downloads button from the first one begun in this window, whose list
  // opens by itself as a shell's does.
  downloadStarted: async () => {
    downloads.begun = true;
    await nextTick();
    downloadsPanel.started();
  },
});
