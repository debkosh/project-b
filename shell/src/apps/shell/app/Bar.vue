<script setup>
import { computed, ref } from 'vue';
import ContextMenu from '@/ui/ContextMenu.vue';
import Downloads from '@/ui/Downloads.vue';
import WindowButtons from '@/ui/WindowButtons.vue';
// The menu's card and rows, which the shells have with the RowMenus they draw. Before
// PasswordOffer's styles, which set it apart (App.vue imports that after this).
import '@/ui/RowMenu.vue';
import { hostName } from '@/names.js';
import { activeTab, controlSpace as controls, focusPage, send, state } from '@/sdk/vue.js';
import { siteMark } from '@/sdk/sites.js';
import { webAppSite, webAppToTab } from '@/sdk/webapps.js';
import { downloads } from './downloads.js';

// The app's bar: Back, Reload, the app's name and its menu. On another site's page, as when
// signing in, that site's address shows under the name, as the address field would have it,
// with the word for one that isn't safe before it. The page's own title never shows, as a site
// could call itself anything.
const emit = defineEmits(['remove']);

const host = computed(() => {
  if (!state.webApp.away) return '';
  try {
    return hostName(activeTab.value.url);
  } catch {
    return activeTab.value.url;
  }
});
const mark = computed(() => (host.value ? siteMark(activeTab.value) : ''));

// The Mac's own buttons are in the middle of the bar's height, level with the bar's.
const height = computed(() => (state.controls?.h > 0 ? Math.max(44, state.controls.y * 2 + state.controls.h) : 44));

const button = ref(null);
const at = ref(null);
const items = computed(() => [
  { label: 'Open in a tab', run: webAppToTab },
  { label: 'Site settings', run: webAppSite },
  { separator: true },
  { label: `Remove ${state.webApp.name}…`, danger: true, run: () => emit('remove') },
]);

function act(t) {
  send({ t });
  focusPage();
}

function open() {
  const r = button.value.getBoundingClientRect();
  at.value = { x: r.right, y: r.bottom + 4 };
  send({ t: 'focusShell' });
}
</script>

<template>
  <header v-shell v-drag class="bar" :style="{ height: `${height}px` }">
    <div class="side">
      <div class="space" :style="{ width: controls.left }"></div>
      <button class="icon-button" type="button" aria-label="Back" title="Back" :disabled="!activeTab.canGoBack" @click="act('back')">
        <svg width="14" height="12" viewBox="0 0 14 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5.93.81.81 5.93l5.12 5.13M1.23 5.93H13.2"/></svg>
      </button>
      <button class="icon-button" type="button" aria-label="Reload" title="Reload" @click="act('reload')">
        <svg width="15" height="15" viewBox="0 0 15 15" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m12.35 1.4.24 4.28-3.78.22"/><path d="M11.68 9.55a5.15 5.15 0 1 1 .19-4.39"/></svg>
      </button>
    </div>
    <div class="title">
      <span class="name">{{ state.webApp.name }}</span>
      <span v-if="host" class="site">
        <span v-if="mark" class="mark">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 4l8.5 15h-17zM12 10v4M12 16.8h.01"/></svg>{{ mark }}</span>
        <span class="host"><bdi dir="ltr">{{ host }}</bdi></span>
      </span>
    </div>
    <div class="side end">
      <Downloads v-if="downloads.begun" peek />
      <button ref="button" class="icon-button" type="button" aria-label="Menu" title="Menu" aria-haspopup="menu" :aria-expanded="!!at" @click="at ? (at = null) : open()">
        <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true"><circle cx="3.5" cy="8" r="1.25" /><circle cx="8" cy="8" r="1.25" /><circle cx="12.5" cy="8" r="1.25" /></svg>
      </button>
      <WindowButtons />
      <div class="space" :style="{ width: controls.right }"></div>
    </div>
    <div class="progress" :class="{ on: activeTab.loading }" :style="{ width: activeTab.progress * 100 + '%' }"></div>
    <ContextMenu v-if="at" v-shell :items="items" :x="at.x" :y="at.y" :label="state.webApp.name" @close="at = null" />
  </header>
</template>

<style scoped>
/* The sides are as wide as each other, so the name is in the window's middle, and it gives
   way to them in a narrow one. */
.bar {
  position: relative;
  z-index: 1;
  display: grid;
  grid-template-columns: minmax(max-content, 1fr) minmax(0, auto) minmax(max-content, 1fr);
  flex: none;
  align-items: center;
  background: var(--bar);
  color: var(--text);
  box-shadow: inset 0 -1px 0 var(--line);
}

.side {
  display: flex;
  align-items: center;
  gap: 4px;
  height: 100%;
}

.side.end {
  justify-content: flex-end;
}

.space {
  flex: none;
  height: 100%;
}

.title {
  display: flex;
  flex-direction: column;
  align-items: center;
  min-width: 0;
  padding: 0 12px;
  line-height: 1.25;
}

.name,
.host {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.name {
  max-width: 100%;
  font-size: calc(13rem / 16);
  font-weight: 600;
}

.site {
  display: flex;
  gap: 6px;
  max-width: 100%;
  color: var(--muted);
  font-size: calc(11rem / 16);
}

/* A long address loses its start, not its end: the end says whose site it is. */
.host {
  direction: rtl;
}

.mark {
  display: flex;
  flex: none;
  align-items: center;
  gap: 4px;
  color: var(--danger);
  font-weight: 600;
}

.progress {
  position: absolute;
  left: 0;
  bottom: 0;
  height: 2px;
  background: var(--accent);
  opacity: 0;
  transition: width var(--motion) var(--ease);
}

.progress.on {
  opacity: 1;
}
</style>
