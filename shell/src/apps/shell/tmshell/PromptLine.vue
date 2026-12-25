<script setup>
import { addressOf, shownAddress, shownParts } from '@/names.js';
import AddressShown from '@/ui/AddressShown.vue';
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { activeTab, focusPage, isNewTab, send, state, tabLabel } from '@/sdk/vue.js';
import { hasSite, openSiteSettings, siteMark } from '@/sdk/sites.js';
import { heirAsked } from './panes.js';
import { prompt } from './prompt.js';
import { openLine } from './newTabLines.js';
import PasswordKey from './PasswordKey.vue';

// The foot of the window: back, forward and reload for the active pane, then its address
// after a prompt mark. Typing asks Go for suggestions, listed above the line. On a new tab
// with nothing typed, the keys 1 to 9 open that line of the new tab (NewTabLines.vue), and
// / starts a search: after it, numbers are typed as any key is.
const input = ref(null);
const focused = ref(false);
const text = ref('');
const typed = ref('');
const items = ref([]);
const highlight = ref(-1);
let latest = 0;
// / was pressed on a new tab: what follows is typed, numbers too.
let searching = false;

const open = computed(() => focused.value && items.value.length > 0);
// One of our tabs, such as settings: no address to type, its title in the field's place.
const ours = computed(() => !!activeTab.value.page);
// Dangerous or Not secure: the site control's warning, and the start of its name.
const marked = computed(() => siteMark(activeTab.value));
// A site's address at rest, while the line holds it untouched, shows through AddressShown:
// whole, its host in full ink and the rest muted, or the site's name alone as a setting has
// it (docs/ux-guide.md, "The address at rest").
const parts = computed(() => {
  const url = activeTab.value.url;
  if (focused.value || !url || (text.value !== url && text.value !== shownAddress(url))) return null;
  return shownParts(url, !!state.prefs.addressSiteOnly);
});

function act(t) {
  send({ t });
  focusPage();
}

function close() {
  items.value = [];
  highlight.value = -1;
  latest++;
}

function onInput() {
  typed.value = text.value;
  highlight.value = -1;
  if (text.value.trim() === '') {
    close();
    return;
  }
  send({ t: 'suggest', id: ++latest, text: text.value });
}

// Up and Down show each suggestion in the line in turn; past either end is what was typed.
function move(delta) {
  const next = highlight.value + delta;
  if (next < 0 || next >= items.value.length) {
    highlight.value = -1;
    text.value = typed.value;
    return;
  }
  highlight.value = next;
  text.value = items.value[next].url;
}

function onKeydown(e) {
  if (isNewTab(activeTab.value) && text.value === '' && !searching && !e.metaKey && !e.ctrlKey && !e.altKey) {
    if (e.key === '/') {
      e.preventDefault();
      searching = true;
      return;
    }
    if (/^[1-9]$/.test(e.key) && openLine(Number(e.key))) {
      e.preventDefault();
      return;
    }
  }
  if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && open.value) {
    e.preventDefault();
    move(e.key === 'ArrowDown' ? 1 : -1);
  } else if (e.key === 'Escape') {
    e.preventDefault();
    text.value = shownAddress(activeTab.value.url);
    input.value?.blur();
    focusPage();
  }
}

function go(target) {
  const value = (target ?? text.value).trim();
  if (value === '') return;
  text.value = value;
  close();
  send({ t: 'navigate', text: addressOf(value, activeTab.value.url), typed: true });
  input.value?.blur();
  focusPage();
}

function onFocus() {
  focused.value = true;
  typed.value = text.value;
  nextTick(() => input.value?.select());
}

function onBlur() {
  focused.value = false;
  searching = false;
  close();
  text.value = shownAddress(activeTab.value.url);
}

onMounted(() => {
  prompt.suggestions = (id, list) => {
    if (id === latest) {
      items.value = list;
      highlight.value = -1;
    }
  };
  prompt.focus = () => input.value?.focus();
});

// A pane that becomes active with nothing in it wants an address, as does a window left
// with no panes; one with a page has the keyboard in its page from Go, as it changes
// (docs/windows.md#focus-is-gos-decided-2026-12-04). The shell has to hold the keyboard
// before its field can. The line is made once Go's data is in, so the state it is made in
// counts too: made afresh, as when the shell reloads, it asks for the page itself. Not
// while Go is being asked for the heir of a pane that closed.
function activated(made) {
  if (heirAsked.value) return;
  searching = false;
  close();
  text.value = shownAddress(activeTab.value.url);
  if (activeTab.value.url === '' && input.value) {
    send({ t: 'focusShell' });
    input.value.focus();
  } else {
    input.value?.blur();
    if (made === true) focusPage();
  }
}
watch(() => state.active, activated);
onMounted(() => activated(true));

watch(
  () => activeTab.value.url,
  (url) => {
    if (!focused.value) text.value = url;
  },
);
</script>

<template>
  <footer v-shell class="line ui-behind">
    <button class="tool" type="button" aria-label="Back" :disabled="!activeTab.canGoBack" @click="act('back')">
      <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 1.5 1 6l4.5 4.5M1.5 6H11"/></svg>
    </button>
    <button class="tool" type="button" aria-label="Forward" :disabled="!activeTab.canGoForward" @click="act('forward')">
      <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"><path d="M6.5 1.5 11 6l-4.5 4.5M10.5 6H1"/></svg>
    </button>
    <button class="tool" type="button" aria-label="Reload" :disabled="!activeTab.url" @click="act('reload')">
      <svg width="12" height="12" viewBox="0 0 15 15" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m12.35 1.4.24 4.28-3.78.22"/><path d="M11.68 9.55a5.15 5.15 0 1 1 .19-4.39"/></svg>
    </button>
    <!-- A web page's site has settings of its own, marked when the dangerous sites' lists
         name it or its connection isn't secure. -->
    <button
      v-if="hasSite(activeTab)"
      class="tool"
      :class="{ insecure: marked }"
      type="button"
      :aria-label="marked ? `${marked} · Site settings` : 'Site settings'"
      :title="marked ? `${marked} · Site settings` : 'Site settings'"
      @click="openSiteSettings()"
    >
      <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round"><path d="M1 3h4M8 3h3M1 9h2M6 9h5"/><rect x="5" y="1.5" width="3" height="3"/><rect x="3" y="7.5" width="3" height="3"/></svg>
    </button>
    <PasswordKey />
    <!-- One of our tabs, such as settings, has nothing to type: its title, after the mark. -->
    <span v-if="ours" class="field ours"><span class="mark" aria-hidden="true">&gt;</span><span class="page-name">{{ tabLabel(activeTab) }}</span></span>
    <form v-else class="field" @submit.prevent="go()">
      <span class="mark" aria-hidden="true">&gt;</span>
      <span class="entry">
      <input
        ref="input"
        v-model="text"
        aria-label="Address"
        role="combobox"
        :aria-expanded="open"
        aria-controls="suggestions"
        :aria-activedescendant="highlight >= 0 ? `suggestion-${highlight}` : undefined"
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        @input="onInput"
        @keydown="onKeydown"
        @focus="onFocus"
        @blur="onBlur"
        :class="{ shown: parts }"
      />
      <AddressShown v-if="parts" :parts="parts" />
      </span>
      <ul v-if="open" id="suggestions" v-shell class="list" role="listbox" @mousedown.prevent>
        <li
          v-for="(item, i) in items"
          :id="`suggestion-${i}`"
          :key="item.url"
          role="option"
          :aria-selected="i === highlight"
          :class="{ active: i === highlight }"
          @mouseenter="highlight = i"
          @click="go(item.url)"
        >
          <span class="title">{{ item.title || item.url }}</span>
          <span v-if="item.title" class="url">{{ item.url }}</span>
        </li>
      </ul>
    </form>
    <span v-if="state.update.phase === 'ready'" class="status">
      {{ state.update.version ? state.update.version + ' ready' : 'Update ready' }}
      <button class="text-button relaunch" type="button" @click="send({ t: 'relaunch' })">Relaunch</button>
    </span>
  </footer>
</template>

<style scoped>
/* One row on the bar, under a hairline. */
.line {
  display: flex;
  align-items: center;
  flex: none;
  gap: 4px;
  height: 28px;
  padding: 0 4px;
  box-sizing: border-box;
  border-top: 1px solid var(--line);
  background: var(--bar);
  color: var(--text);
}

.tool {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: none;
  color: var(--icon);
  cursor: pointer;
}

.tool:hover:not(:disabled) {
  background: var(--accent-tint);
}

.tool.insecure {
  color: var(--danger);
}

.tool:disabled {
  opacity: 0.5;
  cursor: default;
}

.tool:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}

.ours {
  color: var(--text);
}

.ours .page-name {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.field {
  position: relative;
  display: flex;
  align-items: center;
  flex: 1;
  min-width: 0;
  height: 20px;
  margin: 0 0 0 4px;
}

.mark {
  flex: none;
  width: 16px;
  color: var(--icon);
  font-weight: 500;
}

/* The field's one focus mark, beside the caret. */
.field:focus-within .mark {
  color: var(--accent);
}

input {
  flex: 1;
  min-width: 0;
  height: 100%;
  padding: 0;
  border: 0;
  outline: none;
  background: transparent;
  color: inherit;
  font: inherit;
  caret-color: var(--accent);
}

/* The line and, at rest, the address drawn over it, which hides the line's own text. */
.entry {
  position: relative;
  flex: 1;
  min-width: 0;
  align-self: stretch;
  display: flex;
}
input.shown {
  color: transparent;
}

/* Floating, so it has the shadow, square as the rest of this shell. */
.list {
  position: absolute;
  bottom: calc(100% + 8px);
  left: 0;
  right: 0;
  z-index: 10;
  margin: 0;
  padding: 4px 0;
  list-style: none;
  background: var(--surface);
  border: 1px solid var(--line);
  box-shadow: var(--shadow-float);
}

li {
  display: flex;
  align-items: center;
  gap: 16px;
  height: 24px;
  padding: 0 12px 0 16px;
  cursor: pointer;
}

li.active {
  background: var(--accent-tint);
}

.title,
.url {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.title {
  flex: none;
  max-width: 60%;
}

.url {
  flex: 1;
  min-width: 0;
  color: var(--muted);
}

.status {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 4px;
  color: var(--muted);
}

/* The shared text button, at the line's density. */
.relaunch {
  height: 20px;
  padding: 0 8px;
  border-radius: 4px;
  font: inherit;
}
</style>
