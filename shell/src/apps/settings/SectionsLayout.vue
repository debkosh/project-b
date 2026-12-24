<script setup>
import { computed, inject, nextTick, onBeforeUnmount, onMounted, provide, ref, watch, watchEffect } from 'vue';
import { upTo } from '@/ui/escape.js';
import { phone } from '@/phone.js';
import Cards from './Cards.vue';
import Icon from './Icon.vue';
import ListPage from './ListPage.vue';
import Results from './Results.vue';
import SearchBox from './SearchBox.vue';
import StatusLine from './StatusLine.vue';
import { lists, partsOf, resolve, sections } from './arrange.js';
import { hits, searching } from './search.js';
import { state } from './state.js';

// The settings in sections (docs/settings.md), as Chrome's: on a desktop the list at the
// left, with icons, and one section beside it; on a phone, or with less room than NARROW, the
// list alone, each section with a line saying what it is set to, a press going in and the
// back button out again. Search,
// at the top of the list, shows the rows that match from every section, under each
// section's name, and the list counts them; emptying it goes back to the section.

const go = inject('settingsGo');

// The room that is Settings' own, its document's, however the window, a split or the sidebar
// gives it, in rem, so larger text counts as less. 0 is a page not on the screen yet.
const NARROW = 40;
const tight = () => innerWidth > 0 && innerWidth < NARROW * parseFloat(getComputedStyle(document.documentElement).fontSize);
// Whether the list shows alone, and a section in its place.
const alone = ref(phone || tight());
// A section shown so has a heading of its own, over it, which names it.
provide('settingsTitled', alone);
const jumps = inject('settingsJumps');
const content = ref(null);
const navList = ref(null);

// The section showing. With the list beside it, the first when the address names none; with
// the list alone, the list.
const shown = computed(() => {
  const r = resolve(state.section, sections.value);
  if (!r.section && !alone.value) return { list: '', section: sections.value[0] };
  return r;
});

watchEffect(() => {
  const { list, section } = shown.value;
  if (phone || !(list || section)) document.title = 'Settings';
  else document.title = `Settings › ${list ? lists[list].label : section.label}`;
});

const above = computed(() => sections.value.filter((s) => !s.below));
const below = computed(() => sections.value.filter((s) => s.below));

// The current section's row is in sight in a list too long for the window, when Settings
// opens and when the section changes, from the list or from outside (a link, Go, search).
watch(
  () => shown.value.section?.id,
  async () => {
    await nextTick();
    navList.value?.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest' });
  },
  { immediate: true, flush: 'post' },
);

// Each new section starts at its top, and a part named in the address is scrolled to.
watch(
  () => [state.section, jumps.value],
  async () => {
    if (crossing) return;
    searchStays.value = false;
    await nextTick();
    if (content.value) content.value.scrollTop = 0;
  },
  { flush: 'post' },
);

// The width crossing NARROW changes how the page is arranged and nothing else: the section
// stays, at the row that was at its top, and what is typed or chosen in it, as its cards are
// the same ones.
let crossing = false;
// A search under way as the list went keeps its field, emptied too, until the page goes on.
const searchStays = ref(false);

async function resized() {
  if (phone || innerWidth === 0 || tight() === alone.value) return;
  crossing = true;
  const box = content.value;
  const top = box.getBoundingClientRect().top;
  const first = [...box.querySelectorAll('.row, h2')].find((e) => e.getBoundingClientRect().bottom > top);
  const was = box.scrollTop > 0 && first ? first.getBoundingClientRect().top : null;
  const had = document.activeElement;
  const typing = had?.closest('.search-box') ? [had.selectionStart, had.selectionEnd] : null;

  alone.value = !alone.value;
  searchStays.value = alone.value && searching.value;
  // The first section shows with no address beside the list; alone, that address is the list's.
  if (alone.value && !searching.value && !state.section) state.section = sections.value[0].id;
  await nextTick();

  if (was !== null && first.isConnected) box.scrollTop += first.getBoundingClientRect().top - was;
  if (had && had !== document.body && !had.isConnected) {
    const field = typing && document.querySelector('.search-box input');
    (field || box).focus({ preventScroll: true });
    field?.setSelectionRange(...typing);
  }
  crossing = false;
}

const opened = ref(false);
onMounted(() => {
  opened.value = true;
  window.addEventListener('resize', resized);
  resized();
});
onBeforeUnmount(() => window.removeEventListener('resize', resized));

// With the list alone, what was pressed goes as the page moves on, so the keyboard goes to
// the way back, or in the list to the section it came from. A phone has no keyboard to lose.
watch(
  () => [shown.value.list, shown.value.section?.id],
  async ([list, id], [, from]) => {
    if (phone || !alone.value || crossing) return;
    await nextTick();
    if (document.activeElement && document.activeElement !== document.body) return;
    content.value?.querySelector(list || id ? '.list-head .back' : `[data-section="${from}"]`)?.focus();
  },
  { flush: 'post' },
);
</script>

<template>
  <div class="body">
    <nav v-if="!alone" class="nav sections-nav" aria-label="Settings sections">
      <SearchBox class="nav-search" :focus="!opened" />
      <!-- The sections scroll under the search in a window too short for them. -->
      <div ref="navList" class="nav-list">
        <template v-for="(group, i) in [above, below]" :key="i">
          <div v-if="i === 1" class="nav-line" role="separator"></div>
          <button
            v-for="s in group"
            :key="s.id"
            type="button"
            class="nav-item"
            :class="{ below: s.below, dim: searching && !hits.by[s.id] }"
            :data-section="s.id"
            :data-parts="partsOf(s).join(' ')"
            :aria-current="!searching && shown.section?.id === s.id ? 'page' : undefined"
            @click="go(s.id)"
          >
            <Icon :name="s.icon" />
            {{ s.label }}
            <span v-if="searching && hits.by[s.id]" class="count">{{ hits.by[s.id] }}</span>
          </button>
        </template>
      </div>
    </nav>
    <main ref="content" class="content" :class="{ alone, searching }" tabindex="-1">
      <div class="column">
        <!-- Search's results: every section's rows that match, under the section's name. -->
        <!-- Alone, the list is searched from its top; the field stays as the results come. -->
        <SearchBox v-if="alone && (searching || searchStays || !shown.section)" class="list-search" :focus="!phone && !opened" />
        <!-- The status line tops every section beside the list, and the list alone. -->
        <StatusLine v-if="!searching && (alone ? !shown.section : !shown.list)" />
        <template v-if="searching">
          <Results />
          <section v-for="s in sections" v-show="hits.by[s.id]" :key="s.id" class="found" :aria-label="s.label">
            <h2 class="crumb"><Icon :name="s.icon" />{{ s.label }}</h2>
            <Cards :section="s" titled />
          </section>
        </template>
        <ListPage v-else-if="shown.list" :list="shown.list" :back="shown.section" />
        <template v-else-if="shown.section">
          <div v-if="alone" class="list-head">
            <button type="button" class="icon-button back" aria-label="Back to Settings" @click="upTo('', go)">
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10 3.5 5.5 8l4.5 4.5" /></svg>
            </button>
            <h2 class="list-title">{{ shown.section.label }}</h2>
          </div>
          <Cards :key="shown.section.id" :section="shown.section" />
        </template>
        <!-- The list alone, each section saying what it is set to. -->
        <template v-else>
          <div v-for="(group, i) in [above, below]" :key="i" class="card section-list" :class="{ below: i === 1 }">
            <button v-for="s in group" :key="s.id" type="button" class="row section-row" :data-section="s.id" :data-parts="partsOf(s).join(' ')" @click="go(s.id)">
              <span v-if="i === 0" class="section-icon"><Icon :name="s.icon" /></span>
              <span class="label">
                {{ s.label }}
                <span v-if="s.summary()" class="secondary">{{ s.summary() }}</span>
              </span>
              <svg class="chevron" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 3.5 10.5 8 6 12.5" /></svg>
            </button>
          </div>
        </template>
      </div>
    </main>
  </div>
</template>

<style scoped>
.sections-nav {
  width: 220px;
}

.nav-search {
  flex: none;
  margin-bottom: 12px;
}

.list-search {
  margin-bottom: 16px;
}

.searching .list-search {
  margin-bottom: 0;
}

.found {
  margin-top: 20px;
}

.crumb {
  display: flex;
  align-items: center;
  gap: 6px;
}

.crumb .icon {
  color: var(--icon);
}

.nav-item .icon {
  flex: none;
  color: var(--icon);
}

.nav-item.below {
  color: var(--muted);
  font-weight: 400;
}

.nav-line {
  height: 1px;
  margin: 8px 12px;
  background: var(--line);
}

.list-head {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  margin: 0 0 8px -8px;
}

.list-title {
  color: var(--text);
  font-size: calc(17rem / 16);
  font-weight: 600;
}

.section-list + .section-list {
  margin-top: 16px;
}

/* Each section is one button the width of the card. */
.section-row {
  width: 100%;
  min-height: 60px;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
}

/* A section's name on one line, and the line under it on two at most: what doesn't fit ends
   in an ellipsis, however narrow the phone, and a larger font size shows the words rather
   than fewer of them. */
.section-row .label {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

/* Inside the label, which keeps its name on one line. */
.section-row .secondary {
  display: -webkit-box;
  overflow: hidden;
  white-space: normal;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.section-list .section-row + .section-row {
  border-top: 1px solid var(--line);
}

.section-row:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}

.below .label {
  color: var(--muted);
  font-weight: 400;
}

.section-icon {
  flex: none;
  display: grid;
  place-items: center;
  width: calc(36 * var(--capped-rem) / 16);
  height: calc(36 * var(--capped-rem) / 16);
  border-radius: 8px;
  background: var(--accent-tint);
  color: var(--accent);
}

.section-icon .icon {
  width: var(--capped-rem);
  height: var(--capped-rem);
}

.chevron {
  flex: none;
  color: var(--icon);
}
</style>
