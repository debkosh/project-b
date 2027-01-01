<script setup>
import { computed, ref } from 'vue';
import FilterField from '@/ui/FilterField.vue';
import { find } from '@/ui/filter.js';
import { state } from './state.js';

// The web-features registry (core/webfeatures/registry.json), as Go sends it for this
// platform, the most needed first: each feature's name, what it is, how well it works here
// and, where that isn't the whole of it, what a person gets. It only shows; the registry
// changes with the code.

const statusText = {
  works: 'Works',
  partly: 'Partly works',
  quiet: "Doesn't work",
  absent: "Doesn't work",
  off: 'Turned off',
  kills: 'Crashes the page',
  unknown: 'Not tested',
};
// The groups by number, as the registry's ranks have them.
const groupText = ['', 'Everyday basics', 'Needed most weeks', 'Useful now and then', 'For special sites and devices', 'Behind the scenes'];

// The filter keeps the features whose name, words or status has what was typed. What is
// turned off or crashes doesn't work either, and people type "missing" for all of them.
const lacks = (f) => ['quiet', 'absent', 'off', 'kills'].includes(f.status);
const texts = (f) => [f.name, f.what, f.now, statusText[f.status], lacks(f) ? "Doesn't work, not working, missing" : ''];
const filter = ref('');
const groups = computed(() => {
  const found = find(state.webFeatures, texts, filter.value.replace(/\u2019/g, "'"));
  return groupText.map((title, n) => ({ title, rows: found.filter((f) => f.group === n) })).filter((g) => g.rows.length);
});

// Escape in the filter empties it, or leaves it when it is empty; never the page.
function onFilterEscape(e) {
  e.preventDefault();
  if (filter.value) filter.value = '';
  else e.target.blur();
}
</script>

<template>
  <div class="web-features">
    <p class="intro">What sites can do in Project B, the most needed first.</p>
    <section class="filter-section" aria-label="Filter">
      <FilterField
        v-model="filter"
        class="text-field filter"
        type="text"
        aria-label="Filter web features"
        placeholder="Filter, such as camera or doesn't work"
        @keydown.esc="onFilterEscape"
      />
    </section>
    <section v-if="!groups.length" aria-label="No matches">
      <div class="card">
        <div class="row empty">No features match</div>
      </div>
    </section>
    <section v-for="g in groups" :key="g.title" :aria-label="g.title">
      <h2>{{ g.title }}</h2>
      <div class="card">
        <div v-for="f in g.rows" :key="f.id" class="row">
          <div class="label">
            <div class="head">
              <span class="name">{{ f.name }}</span>
              <span class="status" :class="{ tag: f.status !== 'works' }">{{ statusText[f.status] }}</span>
            </div>
            <span class="secondary what">{{ f.what }}</span>
            <span v-if="f.now" class="now">{{ f.now }}</span>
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

.filter-section {
  margin-top: 8px;
}

.filter {
  width: 100%;
}

.empty {
  color: var(--muted);
}

/* The status is at the end of the name's line, or under the name where both don't fit. */
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 4px 16px;
}

.name {
  min-width: 0;
  overflow-wrap: anywhere;
}

/* What works says so quietly; anything less has a tag, so it is found by looking down the
   edge. */
.status:not(.tag) {
  color: var(--muted);
  font-size: calc(12rem / 16);
  font-weight: 400;
}

.what,
.now {
  margin-top: 2px;
  overflow-wrap: anywhere;
}

.now {
  display: block;
  font-size: calc(12rem / 16);
  font-weight: 400;
}
</style>
