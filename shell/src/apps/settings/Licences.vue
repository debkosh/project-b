<script setup>
import { computed, nextTick, reactive, ref } from 'vue';
import { find } from '@/ui/filter.js';
import { send, state } from './state.js';

// Open source licences (docs/licences.md): every part the app is made of, ours and then
// Chromium's, each row opening its licence in place. Go sends the names when the page shows
// and a text when its row first opens. All the rows are drawn, so the browser's own Find
// reaches each name.
if (!state.licences) send({ t: 'licences' });

// The field's words as they are typed: a phone's keyboard keeps a word its own until it ends,
// and v-model would wait for that.
const filter = ref('');
const kept = (list) => find(list || [], (p) => [p.name], filter.value);
const cards = computed(() =>
  [
    { id: 'ours', title: 'In Project B', parts: kept(state.licences?.ours) },
    { id: 'chromium', title: 'In Chromium', parts: kept(state.licences?.chromium) },
  ].filter((c) => c.parts.length),
);
const count = computed(() => cards.value.reduce((n, c) => n + c.parts.length, 0));
// What a screen reader says as the filter keeps fewer.
const said = computed(() => (!filter.value.trim() || !count.value ? '' : `${count.value} ${count.value === 1 ? 'part matches' : 'parts match'}`));

const opened = reactive({});
function toggle(id) {
  opened[id] = !opened[id];
  if (opened[id] && !(id in state.licenceTexts)) send({ t: 'licence', id });
}
const home = (id) => send({ t: 'openLicenceHome', id });
const shortURL = (url) => url.replace(/^https?:\/\/(www\.)?/, '').replace(/\/$/, '');

// Chromium's parts come after all of ours: a link at the top goes down to them, emptying the
// filter first, as it may have left none.
const headings = {};
async function toChromium() {
  filter.value = '';
  await nextTick();
  headings.chromium?.scrollIntoView({ block: 'start' });
  headings.chromium?.focus({ preventScroll: true });
}

// Escape in the filter empties it, or leaves it when it is empty; never the page.
function onFilterEscape(e) {
  e.preventDefault();
  if (filter.value) filter.value = '';
  else e.target.blur();
}
</script>

<template>
  <div class="licences">
    <p class="intro">
      Project B is open source under the MIT licence. <button type="button" class="link" @click="home('ours')">Source code</button>
    </p>
    <p class="intro">
      It's built on Chromium and the parts below.
      <button v-if="state.licences?.chromium.length" type="button" class="link" @click="toChromium">Go to Chromium's parts</button>
    </p>
    <section class="filter-section" aria-label="Filter">
      <input
        :value="filter"
        class="text-field filter"
        type="text"
        spellcheck="false"
        aria-label="Filter open source licences by name"
        placeholder="Filter by name"
        @input="filter = $event.target.value"
        @keydown.esc="onFilterEscape"
      />
      <span class="said" role="status">{{ said }}</span>
    </section>
    <section v-if="state.licences && !count" aria-label="No matches">
      <div class="card">
        <div class="row empty">No parts match</div>
      </div>
    </section>
    <section v-for="c in cards" :key="c.id" :aria-label="c.title" :data-licences="c.id">
      <h2 :ref="(el) => (headings[c.id] = el)" tabindex="-1">{{ c.title }}</h2>
      <p v-if="c.id === 'chromium'" class="intro under"><button type="button" class="link" @click="home('chromium')">Chromium's source code</button></p>
      <div class="card">
        <div v-for="p in c.parts" :key="p.id" class="part" :data-licence="p.id">
          <button type="button" class="row opens" :aria-expanded="!!opened[p.id]" @click="toggle(p.id)">
            <span class="name">{{ p.name }}</span>
            <span v-if="p.version" class="version">{{ p.version }}</span>
            <svg class="chevron" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 3.5 10.5 8 6 12.5" /></svg>
          </button>
          <div v-if="opened[p.id]" class="licence">
            <button v-if="p.url" type="button" class="link home" @click="home(p.id)">{{ shortURL(p.url) }}</button>
            <pre v-if="p.id in state.licenceTexts">{{ state.licenceTexts[p.id] }}</pre>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.intro {
  margin: 8px 0 0;
  color: var(--muted);
  font-size: calc(13rem / 16);
}

.intro + .intro {
  margin-top: 4px;
}

.intro.under {
  margin: 0 0 8px;
}

.filter-section {
  margin-top: 12px;
}

.filter {
  width: 100%;
}

/* Only a screen reader's. */
.said {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

h2:focus {
  outline: none;
}

.empty {
  color: var(--muted);
}

.part + .part {
  border-top: 1px solid var(--line);
}

.opens {
  width: 100%;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.opens:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring-inset);
}

.name {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}

/* A long version, such as a Go module's with no release, wraps rather than squeeze the name. */
.version {
  max-width: 45%;
  overflow-wrap: anywhere;
  color: var(--muted);
  font-size: calc(12rem / 16);
  text-align: right;
}

.chevron {
  flex: none;
  color: var(--icon);
  transition: transform var(--motion) var(--ease);
}

.opens[aria-expanded='true'] .chevron {
  transform: rotate(90deg);
}

.licence {
  padding: 0 16px 16px;
}

.home {
  margin-bottom: 8px;
  overflow-wrap: anywhere;
  text-align: left;
}

/* The licence as its authors wrote it: their lines, wrapped only where one doesn't fit. */
pre {
  margin: 0;
  color: var(--text);
  font: calc(12rem / 16)/1.5 ui-monospace, SFMono-Regular, Menlo, monospace;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
