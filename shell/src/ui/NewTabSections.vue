<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { send, showingFolders, state } from '@/sdk/vue.js';
import { bookmarksUnder, hasFolder, inFolder, path } from '@/ui/bookmarks.js';
import { densityOf, letterOf, markRows, newTabLists, openIn, perRow, reopenIn } from '@/ui/newTab.js';
import { siteNames } from '@/ui/siteNames.js';
import { folderTile, siteHost, siteTile } from '@/ui/tint.js';
import { useTints } from '@/ui/useTints.js';
import './newTab.css';

// A desktop shell's new tab, under its search (docs/design-system.md): Frequently visited,
// one row of seven; Recently closed, folded to one line that opens in place; Bookmarks,
// while bookmarksNewTab is on, two rows at most, with All bookmarks for the rest. All in
// the density chosen, in fixed shapes: Compact's 30px squares, Tiles' 56px, List's one-line
// rows; a folder is a square with a folder mark, and opens in place, its path in the
// heading. A press loads the site or bookmark in this tab (tab, when a shell shows several
// new tabs at once), and reopens a closed tab in its place. on is what it sits on,
// 'surface' or 'bar'; marks false leaves the bookmarks to the shell; openAll, when a shell
// has groups, opens a folder's bookmarks as one (urls, name).
const props = defineProps({
  tab: { type: Number, default: 0 },
  on: { type: String, default: 'surface' },
  marks: { type: Boolean, default: true },
  openAll: { type: Function, default: null },
});

const density = computed(() => densityOf(state.prefs));
const sites = ref([]);
const closed = ref([]);
// A site's name under its tile, the phone's rule: its host less its last part (siteNames.js).
const names = computed(() => siteNames(sites.value.map((s) => siteHost(s.url))));
const closedOpen = ref(false);
const lists = newTabLists(
  (items) => (sites.value = items),
  (items) => (closed.value = items),
);
onBeforeUnmount(lists.stop);

// The folder shown in place, '' for the top one; a folder that goes shows the top again.
const here = ref('');
const showMarks = computed(() => props.marks && state.prefs.bookmarksNewTab);
const entries = computed(() => (showMarks.value ? inFolder(state.bookmarks, here.value) : []));
const few = computed(() => (density.value === 'list' ? entries.value.slice(0, 10) : entries.value.slice(0, perRow * markRows)));
const trail = computed(() => path(state.bookmarks, here.value));
const urls = computed(() => entries.value.filter((e) => e.kind === 'bookmark').map((e) => e.url));
watch(
  () => state.bookmarks,
  (list) => {
    if (here.value && !list.some((e) => e.id === here.value)) here.value = '';
  },
);
showingFolders(() => (showMarks.value ? ['', ...(here.value ? [here.value] : [])] : []));

const tints = useTints();
const size = computed(() => (density.value === 'tiles' ? 56 : density.value === 'list' ? 18 : 30));
const siteStyle = (url, n = size.value) => {
  const t = (tints.value, siteTile(url, props.on, n));
  return { background: t.background, boxShadow: `inset 0 0 0 1px ${t.border}`, color: t.letter };
};
const folderStyle = (id) => {
  const t = (tints.value, folderTile(id, props.on));
  return { background: t.background, borderColor: t.border };
};
const nameOf = (e) => e.title || (e.kind === 'folder' ? 'Folder' : siteHost(e.url));
const open = (url) => openIn(props.tab, state.active, url);
const choose = (e) => (e.kind === 'folder' ? (here.value = e.id) : open(e.url));
// openFirst loads the site visited most, as Enter in a shell's empty box does.
defineExpose({ openFirst: () => sites.value[0] && open(sites.value[0].url) });
</script>

<template>
  <div v-if="sites.length || closed.length || entries.length || here" class="ui-new-tab" :class="density" @mousedown.prevent>
    <section v-if="sites.length" aria-label="Frequently visited">
      <div class="ui-new-tab-heading"><h2>Frequently visited</h2></div>
      <ul v-if="density === 'list'" class="ui-new-tab-rows" role="list">
        <li v-for="s in sites" :key="s.url">
          <button type="button" class="ui-new-tab-row" :title="s.url" @click="open(s.url)">
            <span class="ui-new-tab-mark" :style="siteStyle(s.url)" aria-hidden="true">{{ letterOf('', siteHost(s.url)) }}</span>
            <span class="ui-new-tab-name">{{ s.title }}</span>
            <span class="host">{{ s.detail }}</span>
          </button>
        </li>
      </ul>
      <div v-else class="ui-new-tab-tiles">
        <button v-for="(s, i) in sites" :key="s.url" type="button" class="ui-new-tab-tile" :title="`${s.title}\n${s.url}`" @click="open(s.url)">
          <span class="ui-new-tab-mark" :style="siteStyle(s.url)" aria-hidden="true">{{ letterOf('', siteHost(s.url)) }}</span>
          <span class="ui-new-tab-name">{{ names[i] }}</span>
        </button>
      </div>
    </section>

    <section v-if="closed.length" aria-label="Recently closed">
      <button type="button" class="ui-new-tab-fold" :aria-expanded="closedOpen" @click="closedOpen = !closedOpen">
        <span>Recently closed</span>
        <span class="count">{{ closed.length }} {{ closedOpen ? '⌄' : '›' }}</span>
      </button>
      <ul v-if="closedOpen" class="ui-new-tab-rows" role="list">
        <li v-for="c in closed" :key="c.url">
          <button type="button" class="ui-new-tab-row" :title="c.url" @click="reopenIn(tab, state.active, c)">
            <span class="ui-new-tab-mark" :style="siteStyle(c.url, 18)" aria-hidden="true">{{ letterOf('', siteHost(c.url)) }}</span>
            <span class="ui-new-tab-name">{{ c.title }}</span>
            <span class="host">{{ c.detail }}</span>
          </button>
        </li>
      </ul>
    </section>

    <section v-if="entries.length || here" aria-label="Bookmarks">
      <div class="ui-new-tab-heading">
        <h2>
          <template v-for="(f, i) in trail" :key="f.id">
            <span v-if="i === trail.length - 1" :class="{ here: !!here }">{{ f.title }}</span>
            <button v-else type="button" @click="here = f.id">{{ f.title }}</button>
            <span v-if="i < trail.length - 1" aria-hidden="true">›</span>
          </template>
          <span v-if="here">{{ bookmarksUnder(state.bookmarks, here) }}</span>
        </h2>
        <button v-if="here && openAll" type="button" :disabled="!urls.length" @click="openAll(urls, trail[trail.length - 1].title)">Open all as a group</button>
        <button type="button" class="all" @click="send({ t: 'run', text: 'bookmarks.show' })">All bookmarks ›</button>
      </div>
      <ul v-if="density === 'list' && few.length" class="ui-new-tab-rows" role="list">
        <li v-for="e in few" :key="e.id">
          <button type="button" class="ui-new-tab-row" :title="e.kind === 'folder' ? e.title : e.url" @click="choose(e)">
            <span v-if="e.kind === 'folder'" class="ui-new-tab-mark folder" :style="folderStyle(e.id)" aria-hidden="true">
              <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><path d="M2 4.5h4l1.5 1.5H14v6.5H2z" /></svg>
            </span>
            <span v-else class="ui-new-tab-mark" :style="siteStyle(e.url)" aria-hidden="true">{{ letterOf(e.title, siteHost(e.url)) }}</span>
            <span class="ui-new-tab-name">{{ nameOf(e) }}</span>
            <span class="host">{{ e.kind === 'folder' ? bookmarksUnder(state.bookmarks, e.id) : siteHost(e.url) }}</span>
          </button>
        </li>
      </ul>
      <div v-else-if="few.length" class="ui-new-tab-tiles">
        <button v-for="e in few" :key="e.id" type="button" class="ui-new-tab-tile" :title="e.kind === 'folder' ? e.title : `${nameOf(e)}\n${e.url}`" @click="choose(e)">
          <span v-if="e.kind === 'folder'" class="ui-new-tab-mark folder" :style="folderStyle(e.id)" aria-hidden="true">
            <svg :width="density === 'tiles' ? 24 : 16" :height="density === 'tiles' ? 24 : 16" viewBox="0 0 16 16" fill="none" stroke="currentColor" :stroke-width="density === 'tiles' ? 1.25 : 1.5" stroke-linejoin="round"><path d="M2 4.5h4l1.5 1.5H14v6.5H2z" /></svg>
          </span>
          <span v-else class="ui-new-tab-mark" :style="siteStyle(e.url)" aria-hidden="true">{{ letterOf(e.title, siteHost(e.url)) }}</span>
          <span class="ui-new-tab-name">{{ nameOf(e) }}</span>
        </button>
      </div>
      <p v-else-if="hasFolder(state.bookmarks, here)" class="ui-new-tab-empty">This folder is empty.</p>
    </section>
  </div>
</template>
