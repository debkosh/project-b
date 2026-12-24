<script setup>
import { provide, ref, watch, watchEffect } from 'vue';
import { paintTheme } from '@/theme.js';
import { pageHistory } from '@/ui/escape.js';
import SectionsLayout from './SectionsLayout.vue';
import { query } from './search.js';
import { state } from './state.js';

// The settings page: one of our pages, in a tab of ours. Its colours come from the frame
// colour and the theme, as the shell's do.
watchEffect(() => paintTheme(state.tones, state.theme));

// What the page shows is state.section, an address (docs/settings.md): a section, a part
// or one of the long lists, which Go may name as it opens the page. go shows one, and
// counts a jump, so asking for the one showing goes to it again. Going somewhere ends a
// search.
const jumps = ref(0);
provide('settingsJumps', jumps);
const go = (address) => {
  query.value = '';
  state.section = address;
  jumps.value++;
};
provide('settingsGo', go);
// Go asking for a section, as a link to Sync does, goes there as go does, even to the one
// showing, scrolled away from.
watch(
  () => state.sectionAsked,
  () => go(state.section),
);

// Each address the page goes to, by the person or as Go opens it at one, is an entry in
// the tab's history, so the phone's back key and Back go to the one before, not out of
// Settings (docs/shells.md, "Back on our pages"). It starts once the snapshot has said
// where the page opens.
watch(
  () => state.ready,
  (ready) => {
    if (!ready) return;
    const went = pageHistory(() => state.section, go);
    watch(() => state.section, went);
  },
  { immediate: true },
);
</script>

<template>
  <div v-if="state.ready" class="page">
    <!-- The page's name is the tab's title, which the shell shows; the heading is kept for
         a screen reader, and out of sight. -->
    <h1 class="hidden-heading">Settings</h1>
    <SectionsLayout />
  </div>
</template>

<style>
/* Surfaces from the preferences design, at a page's size. Type and the controls are
   design.css's; the tones come from Go (core/tones). */
body {
  background: var(--bar);
}

.page {
  display: flex;
  flex-direction: column;
  height: 100%;
}


.hidden-heading {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.body {
  flex: 1;
  display: flex;
  min-height: 0;
  padding-top: 16px;
  box-sizing: border-box;
}

/* In a window too short for them, the sections scroll on their own under the search
   (SectionsLayout's .nav-list), as the content does: the page itself never scrolls. */
.nav {
  flex: none;
  display: flex;
  flex-direction: column;
  width: 200px;
  padding: 8px 12px;
  box-sizing: border-box;
}

.nav-list {
  flex: 0 1 auto;
  min-height: 0;
  overflow-y: auto;
}

.nav-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 34px;
  padding: 0 12px;
  border: 0;
  border-radius: 6px;
  background: none;
  color: inherit;
  font: inherit;
  font-weight: 500;
  text-align: left;
  cursor: pointer;
}

.nav-item.dim {
  opacity: 0.5;
}

.count {
  margin-left: auto;
  color: var(--muted);
  font-size: calc(12rem / 16);
  font-weight: 400;
}

.nav-item:hover {
  background: var(--accent-tint);
}

.nav-item[aria-current] {
  background: var(--accent-soft);
}

.content {
  flex: 1;
  min-width: 0;
  overflow: auto;
  padding: 8px 32px 32px 8px;
}

.column {
  max-width: 720px;
}

/* The keyboard's place when what had it goes as the list does (SectionsLayout.vue). */
.content:focus {
  outline: none;
}

/* With no list of sections at its left, the cards keep the same gutter each side. */
.content.alone {
  padding: 8px 16px 32px;
}

.content.alone .column {
  max-width: none;
}

.block + .block,
section + section {
  margin-top: 24px;
}

/* A heading row is 30px high, with a button on its right or none. */
h2 {
  margin: 0;
  line-height: calc(30rem / 16);
  font-size: calc(13rem / 16);
  font-weight: 500;
  color: var(--muted);
}

.card {
  margin-top: 8px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.row {
  display: flex;
  align-items: center;
  gap: 16px;
  min-height: 48px;
  padding: 8px 16px;
  box-sizing: border-box;
}

.row + .row {
  border-top: 1px solid var(--line);
}

.label {
  flex: 1;
  min-width: 0;
  font-weight: 500;
}

.nav-item:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}

/* Search's results: what was found, marked; a card or a block with no row found goes. */
mark.hit {
  border-radius: 2px;
  background: var(--accent-soft);
  color: inherit;
}

.searching .card:not(:has(.row)),
.searching .block:not(:has(.row)) {
  display: none;
}

/* Fingers need bigger targets than a mouse does, and a touch screen has no hover. */
.touch .row {
  flex-wrap: wrap;
  row-gap: 8px;
}

</style>
