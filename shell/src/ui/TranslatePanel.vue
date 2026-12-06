<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { state } from '@/sdk/vue.js';
import {
  alwaysTranslateLanguage,
  cancelTranslate,
  downloadWords,
  languageChoices,
  failedWords,
  languageName,
  neverTranslateLanguage,
  neverTranslateSite,
  showOriginal,
  translateInto,
  translateNotNow,
  translatePage,
} from '@/sdk/translate.js';
import { pushEscape } from './escape.js';

// The translate panel (docs/translate.md, ux's mock): what the address field's 文A button
// opens, hanging from it as the star's panel hangs from the star, drawn from the tab's
// translate as it changes. Offered: "Translate from Japanese?", the language it goes into
// as a small chooser under it, Never translate Japanese as a quiet text button on the left,
// Not now and Translate; its ⋯ has Always translate Japanese and Never translate this site.
// Downloading: two lines, a thin bar and Cancel. Failed: why, a plain line under it, Not now
// and Try again. Translated: From and Into side by side, and Show original. choose is the
// page menu's Translate…: both languages to choose, Cancel and Translate, on any web page;
// once Translate is pressed the panel follows the tab. The root floats over the page: the
// caller marks it the shell's, places it, and closes it on close (Escape, a press outside).
const props = defineProps({ tab: Object, choose: Boolean });
const emit = defineEmits(['close']);

const root = ref(null);
const tr = computed(() => props.tab.translate || null);
const id = computed(() => props.tab.id);
const asked = ref(props.choose);
const mode = computed(() => {
  if (asked.value || !tr.value) return 'choose';
  const s = tr.value.state;
  if (s === 'downloading' || s === 'failed') return s;
  if (s === 'translating' || s === 'translated') return 'translated';
  return 'offered';
});

// The languages chosen: the tab's, or for a page offered nothing, the language pages go
// into, which the person changes to the one they want.
const into = ref('');
const from = ref('');
function reset() {
  const fallback = translateInto(state);
  from.value = tr.value?.from || fallback;
  into.value = tr.value?.into || fallback;
}
reset();
watch(() => [tr.value?.from, tr.value?.into], reset);
const choices = computed(() => languageChoices(state.translateLanguages, from.value, into.value));
const fromName = computed(() => languageName(tr.value?.from || from.value));
// What a download fetches: the languages other than English, which every translation goes
// through.
const fetching = computed(() => [tr.value?.from, tr.value?.into].filter((l) => l && l !== 'en').map(languageName).join(' and '));
const progress = computed(() => (tr.value?.total ? Math.min(100, Math.round((100 * (tr.value.done || 0)) / tr.value.total)) : 0));

function go() {
  translatePage(id.value, from.value, into.value);
  asked.value = false;
}
// A chooser changed on a translated page translates it again, at once.
function again() {
  if (from.value !== into.value) translatePage(id.value, from.value, into.value);
}
function answer(f) {
  f(id.value);
  emit('close');
}
function original() {
  showOriginal(id.value);
  emit('close');
}

// The ⋯ menu: its own, marked the shell's, as it hangs past the panel's edge.
const more = ref(false);
const moreButton = ref(null);
const moreMenu = ref(null);
let dropMore = null;
async function openMore() {
  more.value = true;
  dropMore = pushEscape(() => closeMore(true));
  await nextTick();
  moreMenu.value?.querySelector('[role="menuitem"]')?.focus();
}
function closeMore(refocus) {
  if (!more.value) return;
  more.value = false;
  dropMore?.();
  dropMore = null;
  if (refocus) moreButton.value?.focus();
}
function moreKey(e) {
  const list = [...(moreMenu.value?.querySelectorAll('[role="menuitem"]') || [])];
  const i = list.indexOf(document.activeElement);
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault();
    list[(i + (e.key === 'ArrowDown' ? 1 : -1) + list.length) % list.length]?.focus();
  } else if (e.key === 'Tab') closeMore(false);
}
const moreItems = computed(() => [
  { label: `Always translate ${fromName.value}`, run: () => answer(alwaysTranslateLanguage), id: 'always' },
  { label: 'Never translate this site', run: () => answer(neverTranslateSite), id: 'site' },
]);

function outside(e) {
  if (root.value?.contains(e.target) || moreMenu.value?.contains(e.target) || e.target.closest?.('[data-translate-button]')) return;
  if (more.value && !moreButton.value?.contains(e.target)) {
    closeMore(false);
    return;
  }
  emit('close');
}

let pop = null;
onMounted(() => {
  pop = pushEscape(() => emit('close'));
  document.addEventListener('pointerdown', outside, true);
});
onUnmounted(() => {
  pop();
  dropMore?.();
  document.removeEventListener('pointerdown', outside, true);
});
</script>

<template>
  <div ref="root" class="ui-translate" role="dialog" :aria-label="mode === 'choose' ? 'Translate this page' : 'Translate'" :data-state="mode">
    <template v-if="mode === 'downloading'">
      <div class="ui-translate-head">
        <div class="ui-translate-title">
          <h2>Downloading {{ fetching }}</h2>
          <p class="ui-translate-sub">{{ downloadWords(tr) }}</p>
        </div>
      </div>
      <div class="ui-translate-bar" role="progressbar" :aria-label="`Downloading ${fetching}`" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="progress">
        <i :style="{ width: progress + '%' }"></i>
      </div>
      <div class="ui-translate-buttons">
        <button type="button" class="text-button" @click="cancelTranslate(id)">Cancel</button>
      </div>
    </template>

    <template v-else-if="mode === 'failed'">
      <div class="ui-translate-head">
        <div class="ui-translate-title">
          <h2>{{ failedWords(tr) }}</h2>
          <p v-if="tr.error" class="ui-translate-sub">{{ tr.error }}</p>
        </div>
      </div>
      <div class="ui-translate-buttons">
        <button type="button" class="text-button" @click="answer(translateNotNow)">Not now</button>
        <button type="button" class="text-button primary" @click="translatePage(id)">Try again</button>
      </div>
    </template>

    <template v-else-if="mode === 'translated'">
      <div class="ui-translate-head">
        <div class="ui-translate-title">
          <h2>{{ tr.state === 'translating' ? `Translating from ${fromName}…` : `Translated from ${fromName}` }}</h2>
        </div>
        <button ref="moreButton" type="button" class="icon-button ui-translate-more" aria-label="More translate choices" title="More" aria-haspopup="menu" :aria-expanded="more" @click="more ? closeMore(true) : openMore()">
          <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true"><circle cx="3.5" cy="8" r="1.25" /><circle cx="8" cy="8" r="1.25" /><circle cx="12.5" cy="8" r="1.25" /></svg>
        </button>
      </div>
      <div class="ui-translate-pair">
        <label class="ui-translate-choose">
          <small>From</small>
          <select v-model="from" aria-label="From" @change="again">
            <option v-for="c in choices" :key="c.value" :value="c.value">{{ c.label }}</option>
          </select>
        </label>
        <label class="ui-translate-choose">
          <small>Into</small>
          <select v-model="into" aria-label="Into" @change="again">
            <option v-for="c in choices" :key="c.value" :value="c.value">{{ c.label }}</option>
          </select>
        </label>
      </div>
      <div class="ui-translate-buttons">
        <button type="button" class="text-button" @click="original">Show original</button>
      </div>
    </template>

    <template v-else-if="mode === 'choose'">
      <div class="ui-translate-head">
        <div class="ui-translate-title"><h2>Translate this page</h2></div>
      </div>
      <div class="ui-translate-pair">
        <label class="ui-translate-choose">
          <small>From</small>
          <select v-model="from" aria-label="From">
            <option v-for="c in choices" :key="c.value" :value="c.value">{{ c.label }}</option>
          </select>
        </label>
        <label class="ui-translate-choose">
          <small>Into</small>
          <select v-model="into" aria-label="Into">
            <option v-for="c in choices" :key="c.value" :value="c.value">{{ c.label }}</option>
          </select>
        </label>
      </div>
      <div class="ui-translate-buttons">
        <button type="button" class="text-button" @click="emit('close')">Cancel</button>
        <button type="button" class="text-button primary" :disabled="from === into" @click="go">Translate</button>
      </div>
    </template>

    <template v-else>
      <div class="ui-translate-head">
        <div class="ui-translate-title">
          <h2>Translate from {{ fromName }}?</h2>
          <label class="ui-translate-into">
            into
            <select v-model="into" aria-label="Into">
              <option v-for="c in choices" :key="c.value" :value="c.value">{{ c.label }}</option>
            </select>
          </label>
        </div>
        <button ref="moreButton" type="button" class="icon-button ui-translate-more" aria-label="More translate choices" title="More" aria-haspopup="menu" :aria-expanded="more" @click="more ? closeMore(true) : openMore()">
          <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true"><circle cx="3.5" cy="8" r="1.25" /><circle cx="8" cy="8" r="1.25" /><circle cx="12.5" cy="8" r="1.25" /></svg>
        </button>
      </div>
      <div class="ui-translate-buttons">
        <button type="button" class="text-button quiet ui-translate-never" @click="answer(neverTranslateLanguage)">Never translate {{ fromName }}</button>
        <button type="button" class="text-button" @click="answer(translateNotNow)">Not now</button>
        <button type="button" class="text-button primary" :disabled="from === into" @click="go">Translate</button>
      </div>
    </template>

    <div v-if="more" ref="moreMenu" v-shell class="ui-translate-menu" role="menu" aria-label="More translate choices" @keydown="moreKey">
      <button v-for="m in moreItems" :key="m.id" type="button" role="menuitem" class="ui-translate-item" @click="closeMore(false); m.run()">{{ m.label }}</button>
    </div>
  </div>
</template>

<style>
/* As wide as its widest row, at least 372px: Never translate Portuguese, Not now and
   Translate stay inside it. In a narrow window it stops at the window's edge, and its
   buttons wrap. */
.ui-translate {
  position: relative;
  width: max-content;
  min-width: min(372px, calc(100vw - 16px));
  max-width: calc(100vw - 16px);
  box-sizing: border-box;
  padding: 14px 16px 12px;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 8px;
  box-shadow: var(--shadow-float);
  color: var(--text);
}

.ui-translate-head {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.ui-translate-title {
  flex: 1;
  min-width: 0;
}

.ui-translate-title h2 {
  margin: 0;
  font-size: calc(14rem / 16);
  font-weight: 600;
  overflow-wrap: anywhere;
}

.ui-translate-sub {
  margin: 2px 0 0;
  color: var(--muted);
  font-size: calc(12.5rem / 16);
}

.ui-translate-more {
  flex: none;
  margin: -4px -6px 0 0;
}

/* "into English ▾": the target as a small chooser under the question, its words plain. */
.ui-translate-into {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-top: 2px;
  color: var(--muted);
  font-size: calc(12.5rem / 16);
}

.ui-translate-into select {
  /* As wide as the language it shows, so "into English ▾" reads as one. */
  field-sizing: content;
  height: 22px;
  padding: 0 20px 0 4px;
  border-color: transparent;
  background-position:
    right 10px center,
    right 5px center,
    0 0;
  background-color: transparent;
  color: var(--text);
  font-size: calc(12.5rem / 16);
  font-weight: 500;
}

/* From and Into, side by side: each a box with its small label over the language. */
.ui-translate-pair {
  display: flex;
  gap: 8px;
  margin-top: 10px;
}

.ui-translate-choose {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  padding: 2px 0 0;
  border: 1px solid var(--line);
  border-radius: 6px;
}

.ui-translate-choose:focus-within {
  box-shadow: var(--focus-ring);
}

.ui-translate-choose small {
  padding: 0 10px;
  color: var(--muted);
  font-size: calc(11rem / 16);
  line-height: 1;
}

.ui-translate-choose select {
  width: 100%;
  height: 22px;
  padding-left: 10px;
  border: 0;
  background-color: transparent;
  font-size: calc(13rem / 16);
}

.ui-translate-choose select:focus-visible {
  box-shadow: none;
}

.ui-translate-bar {
  height: 4px;
  margin-top: 10px;
  overflow: hidden;
  border-radius: 2px;
  background: var(--line);
}

.ui-translate-bar i {
  display: block;
  height: 100%;
  background: var(--accent);
  transition: width 0.2s;
}

.ui-translate-buttons {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 14px;
}

/* Never translate Japanese, quiet, on the left. */
.ui-translate-never {
  margin-right: auto;
  margin-left: -8px;
}

.ui-translate-menu {
  position: absolute;
  top: 40px;
  right: -16px;
  z-index: 11;
  min-width: 220px;
  padding: 4px;
  box-sizing: border-box;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  box-shadow: var(--shadow-float);
}

.ui-translate-item {
  display: flex;
  align-items: center;
  width: 100%;
  min-height: 32px;
  padding: 0 12px;
  border: 0;
  border-radius: 4px;
  background: none;
  color: var(--text);
  font: inherit;
  font-size: calc(13rem / 16);
  text-align: left;
  white-space: nowrap;
  cursor: pointer;
}

.ui-translate-item:hover,
.ui-translate-item:focus-visible {
  outline: none;
  background: var(--accent-tint);
}
</style>
