<script setup>
import { computed, onBeforeUnmount, ref, watch, watchEffect } from 'vue';
import { send, showingFolders, state } from '@/sdk/vue.js';
import { inFolder, path } from '@/ui/bookmarks.js';
import { markRows, newTabLists, openIn, perRow, reopenIn } from '@/ui/newTab.js';
import { siteNames } from '@/ui/siteNames.js';
import { siteHost } from '@/ui/tint.js';
import { numbered } from './newTabLines.js';

// Terminal's new tab (docs/design-system.md, "No shell opens a new tab on a blank page"):
// the new tab's sections as monospace text. The sites visited most and the bookmarks are
// numbered, up to nine in all, and the keys 1 to 9 open one while nothing is typed
// (PromptLine.vue); / starts a search in the prompt. Recently closed is one line that
// unfolds; a folder, marked ▸ and ending in /, opens in place, with .. to go back up.
const props = defineProps({ tab: { type: Number, required: true } });

const sites = ref([]);
const closed = ref([]);
const closedOpen = ref(false);
// A site's line is its name, the phone's rule: its host less its last part (siteNames.js).
const names = computed(() => siteNames(sites.value.map((s) => siteHost(s.url))));
const lists = newTabLists(
  (items) => (sites.value = items),
  (items) => (closed.value = items),
);
onBeforeUnmount(lists.stop);

const here = ref('');
const entries = computed(() => (state.prefs.bookmarksNewTab ? inFolder(state.bookmarks, here.value).slice(0, perRow * markRows) : []));
const trail = computed(() => path(state.bookmarks, here.value));
watch(
  () => state.bookmarks,
  (list) => {
    if (here.value && !list.some((e) => e.id === here.value)) here.value = '';
  },
);
showingFolders(() => (state.prefs.bookmarksNewTab ? ['', ...(here.value ? [here.value] : [])] : []));

const open = (url) => openIn(props.tab, state.active, url);
const choose = (e) => (e.kind === 'folder' ? (here.value = e.id) : open(e.url));
const up = () => (here.value = trail.value[trail.value.length - 2].id);
const nameOf = (e) => e.title || (e.kind === 'folder' ? 'Folder' : siteHost(e.url));

// The numbers: the sites first, then the bookmarks, nine in all.
const siteNumber = (i) => (i < 9 ? i + 1 : 0);
const markNumber = (i) => (sites.value.length + i < 9 ? sites.value.length + i + 1 : 0);
const mine = computed(() => props.tab === state.active);
watchEffect(() => {
  if (!mine.value) return;
  numbered.value = [...sites.value.map((s) => () => open(s.url)), ...entries.value.map((e) => () => choose(e))].slice(0, 9);
});
onBeforeUnmount(() => mine.value && (numbered.value = []));
</script>

<template>
  <div v-if="sites.length || closed.length || entries.length || here" class="lines" @mousedown.prevent>
    <template v-if="sites.length">
      <p class="rule">frequently visited</p>
      <p class="items">
        <button v-for="(s, i) in sites" :key="s.url" type="button" :title="s.url" @click="open(s.url)"><span v-if="siteNumber(i)" class="n">{{ siteNumber(i) }}</span>{{ names[i] }}</button>
      </p>
    </template>
    <template v-if="closed.length">
      <p class="rule">
        <button type="button" :aria-expanded="closedOpen" @click="closedOpen = !closedOpen">recently closed ({{ closed.length }}) {{ closedOpen ? '▾' : '▸' }}</button>
      </p>
      <p v-if="closedOpen" class="rows">
        <button v-for="c in closed" :key="c.url" type="button" :title="c.url" @click="reopenIn(tab, state.active, c)">{{ c.title }} <span class="dim">{{ c.detail }}</span></button>
      </p>
    </template>
    <template v-if="entries.length || here">
      <p class="rule">{{ trail.map((f) => f.title.toLowerCase()).join('/') }}</p>
      <p class="items">
        <button v-if="here" type="button" @click="up">..</button>
        <button v-for="(e, i) in entries" :key="e.id" type="button" :title="e.kind === 'folder' ? e.title : e.url" @click="choose(e)"><span v-if="markNumber(i)" class="n">{{ markNumber(i) }}</span>{{ e.kind === 'folder' ? `▸ ${nameOf(e)}/` : nameOf(e) }}</button>
        <button type="button" class="dim" @click="send({ t: 'run', text: 'bookmarks.show' })">all bookmarks ›</button>
      </p>
    </template>
    <p class="hint">press 1–9 to open · / to search</p>
  </div>
</template>

<style scoped>
/* Text on the surface, in the terminal's own type, a column from the pane's left third. */
.lines {
  width: min(560px, 86%);
  margin: 0 auto;
  color: var(--text);
}

p {
  margin: 0 0 6px;
}

/* A section's name on a rule: ── name ────── */
.rule {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 10px;
  color: var(--muted);
}

.rule::before,
.rule::after {
  content: '';
  height: 1px;
  background: var(--line);
}

.rule::before {
  width: 16px;
}

.rule::after {
  flex: 1;
  max-width: 96px;
}

.items {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 24px;
}

.rows {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  padding-left: 24px;
}

button {
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

button:hover {
  color: var(--accent);
}

button:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}

.n {
  margin-right: 8px;
  color: var(--muted);
}

.dim {
  color: var(--muted);
}

.hint {
  margin-top: 20px;
  color: var(--muted);
}
</style>
