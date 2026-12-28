<script setup>
import { computed, ref, watch } from 'vue';
import { allowExtension, manageExtensions, offFor, pinExtension, pressExtension } from '@/sdk/extensions.js';
import ExtensionIcon from './ExtensionIcon.vue';
import InstallPrompt from './InstallPrompt.vue';
import MarkedQuestion from './MarkedQuestion.vue';
import PinIcon from './PinIcon.vue';
import PartlyNotice from './PartlyNotice.vue';
import RefusedNotice from './RefusedNotice.vue';

// The toolbar's extensions, as Chrome has them: a button for each pinned one, then the
// puzzle piece, whose menu lists those that are on. With none installed there is nothing but
// the install prompt, which the first one asks with. A press only tells Go where the button
// is. The engine opens the popup under it, in a view of its own, so the shell never draws it.
// extensions is what Go sends, the shell SDK's state.extensions, and what goes back is the
// SDK's too (sdk/extensions.js).
// focusPage is the shell's too, given as this is in the settings page's build as well.
const props = defineProps({ extensions: Object, focusPage: Function });
const pinned = computed(() => props.extensions.buttons.filter((b) => b.pinned));
// Those whose question, an update's or the store's mark's, the person hasn't answered. One they said no to keeps its row in
// the menu, and calls for nothing.
const waiting = computed(() => props.extensions.asking.filter((a) => !a.answered).length);
// What the puzzle piece is called: with how many updates wait for an answer, which its dot
// shows.
const name = computed(() => {
  const n = waiting.value;
  return n ? `Extensions, ${n} ${n === 1 ? 'is' : 'are'} waiting for you` : 'Extensions';
});
const toolbar = ref(null);
const puzzle = ref(null);
const menu = ref(false);

// From the menu, the popup opens under the puzzle piece.
function openFromMenu(id) {
  menu.value = false;
  pressExtension(id, puzzle.value);
}

// The question of one that is off for its update or the store's word, over the window.
function allow(id) {
  menu.value = false;
  allowExtension(id);
}

function manage() {
  menu.value = false;
  manageExtensions();
}

// The menu closes on Escape, on a press anywhere else in the shell, and when the page
// takes the focus from the shell.
function onKey(e) {
  if (e.key === 'Escape') menu.value = false;
}
function onPress(e) {
  if (!toolbar.value.contains(e.target)) menu.value = false;
}
function onBlur() {
  menu.value = false;
}

// The last one removed takes the menu with it, so the next one's button comes back shut.
watch(() => props.extensions?.installed, (n) => {
  if (!n) menu.value = false;
});

watch(menu, (on) => {
  if (on) {
    window.addEventListener('keydown', onKey);
    window.addEventListener('pointerdown', onPress, true);
    window.addEventListener('blur', onBlur);
  } else {
    window.removeEventListener('keydown', onKey);
    window.removeEventListener('pointerdown', onPress, true);
    window.removeEventListener('blur', onBlur);
  }
});
</script>

<template>
  <div v-if="extensions?.installed" ref="toolbar" class="pbx-toolbar">
    <button
      v-for="b in pinned"
      :key="b.id"
      class="icon-button pbx-action"
      :class="{ 'pbx-open': extensions.popup === b.id }"
      :data-extension="b.id"
      type="button"
      :disabled="!b.enabled"
      :aria-label="b.title || b.name"
      :title="b.title || b.name"
      @click="pressExtension(b.id, $event.currentTarget)"
    >
      <ExtensionIcon :src="b.icon" :name="b.name" />
      <span v-if="b.badge" class="pbx-badge" :style="{ background: b.badgeColor || null, color: b.badgeTextColor || null }">{{ b.badge.slice(0, 4) }}</span>
    </button>
    <div class="pbx-puzzle">
      <!-- A puzzle piece, Chrome's sign for extensions, at the toolbar's 1.5px stroke. -->
      <button
        ref="puzzle"
        class="icon-button"
        :class="{ 'pbx-open': menu }"
        type="button"
        :aria-label="name"
        :title="name"
        :aria-expanded="menu"
        @click="menu = !menu"
      >
        <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linejoin="round"><path d="M20.5 11H19V7a2 2 0 0 0-2-2h-4V3.5a2.5 2.5 0 0 0-5 0V5H4a2 2 0 0 0-2 2v3.8h1.5a2.7 2.7 0 0 1 0 5.4H2V20a2 2 0 0 0 2 2h3.8v-1.5a2.7 2.7 0 0 1 5.4 0V22H17a2 2 0 0 0 2-2v-4h1.5a2.5 2.5 0 0 0 0-5Z"/></svg>
        <span v-if="waiting" class="pbx-dot"></span>
      </button>
      <div v-if="menu" v-shell class="pbx-menu ui-hang" role="group" aria-label="Extensions menu">
        <div class="pbx-list">
          <div v-for="b in extensions.buttons" :key="b.id" class="pbx-row">
            <button type="button" class="pbx-item" :disabled="!b.enabled" @click="openFromMenu(b.id)">
              <ExtensionIcon :src="b.icon" :name="b.name" />
              <span class="pbx-name">{{ b.name }}</span>
            </button>
            <button
              type="button"
              class="icon-button pbx-pin"
              :class="{ 'pbx-pinned': b.pinned }"
              :aria-label="(b.pinned ? 'Unpin ' : 'Pin ') + b.name"
              :title="b.pinned ? 'Unpin from the toolbar' : 'Pin to the toolbar'"
              @click="pinExtension(b.id, !b.pinned)"
            >
              <PinIcon :on="b.pinned" />
            </button>
          </div>
          <button v-for="a in extensions.asking" :key="a.id" type="button" class="pbx-item pbx-asking" @click="allow(a.id)">
            <ExtensionIcon :src="a.icon" :name="a.name" />
            <span class="pbx-lines">
              <span class="pbx-name">{{ a.name }}</span>
              <span class="pbx-asks">{{ a.mark ? offFor(a.mark) : 'Asks for more permissions' }}</span>
            </span>
          </button>
          <p v-if="!extensions.buttons.length && !extensions.asking.length" class="pbx-empty">All extensions are off</p>
        </div>
        <div class="pbx-line"></div>
        <button type="button" class="pbx-item pbx-manage" @click="manage">Manage extensions</button>
      </div>
    </div>
  </div>
  <!-- Every question about an extension asks here, over the page, the first one's too, and
       one Settings began. The cover makes the whole window the shell's while it does, so no press reaches the page. -->
  <div v-if="extensions?.prompt" v-shell class="pbx-cover">
    <InstallPrompt :prompt="extensions.prompt" :focus-page="focusPage" />
  </div>
  <div v-else-if="extensions?.refused" v-shell class="pbx-cover">
    <RefusedNotice :refused="extensions.refused" :focus-page="focusPage" />
  </div>
  <div v-else-if="extensions?.marked" v-shell class="pbx-cover">
    <MarkedQuestion :key="extensions.marked.id" :marked="extensions.marked" :focus-page="focusPage" />
  </div>
  <div v-else-if="extensions?.partly" v-shell class="pbx-cover">
    <PartlyNotice :partly="extensions.partly" :focus-page="focusPage" />
  </div>
</template>

<style scoped>
.pbx-cover {
  position: fixed;
  inset: 0;
}

/* The same 4px apart as the other toolbar buttons, and 12px from the address bar. */
.pbx-toolbar {
  flex: none;
  display: flex;
  align-items: center;
  gap: 4px;
  margin-left: 12px;
}

.pbx-action {
  position: relative;
}

/* A button whose popup is open, or the puzzle piece with its menu open, stays pressed. */
.pbx-open,
.pbx-open:hover:not(:disabled) {
  background: var(--accent-soft);
}

/* Chrome's badge: a small rounded label over the icon's bottom-right corner. */
.pbx-badge {
  position: absolute;
  right: 1px;
  bottom: 2px;
  min-width: 8px;
  height: 12px;
  padding: 0 2px;
  border-radius: 3px;
  background: var(--accent-fill);
  color: var(--on-accent);
  font-size: calc(9rem / 16);
  font-weight: 600;
  line-height: calc(12rem / 16);
  text-align: center;
  white-space: nowrap;
  pointer-events: none;
}

.pbx-puzzle {
  position: relative;
  anchor-name: --puzzle;
}

/* A floating surface under the puzzle piece, over the page's top-right, with the shadow
   the address bar's suggestions have. */
.pbx-menu {
  top: calc(anchor(--puzzle bottom) + 8px);
  right: anchor(--puzzle right);
  z-index: 10;
  display: flex;
  flex-direction: column;
  width: 280px;
  padding: 4px;
  box-sizing: border-box;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 8px;
  box-shadow: var(--shadow-float);
}

/* What scrolls, over Manage extensions. */
.pbx-list {
  min-height: 32px;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.pbx-row {
  display: flex;
  align-items: center;
  gap: 2px;
}

.pbx-item {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 10px;
  height: 32px;
  padding: 0 8px;
  border: 0;
  border-radius: 4px;
  background: none;
  color: var(--text);
  font: inherit;
  font-size: calc(13rem / 16);
  text-align: left;
  cursor: pointer;
}

.pbx-item:hover:not(:disabled) {
  background: var(--accent-tint);
}

.pbx-item:disabled {
  opacity: 0.4;
  cursor: default;
}

.pbx-item:focus-visible {
  outline: none;
  box-shadow: inset 0 0 0 2px var(--accent-soft);
}

.pbx-manage {
  flex: none;
  width: 100%;
}

.pbx-name {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

/* One whose update waits for an answer: its name over why. */
.pbx-asking {
  width: 100%;
  height: 44px;
}

.pbx-lines {
  min-width: 0;
  display: grid;
  gap: 2px;
}

.pbx-asks {
  color: var(--muted);
  font-size: calc(12rem / 16);
}

/* On the puzzle piece while an update waits for an answer. */
.pbx-dot {
  position: absolute;
  top: 3px;
  right: 3px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
  pointer-events: none;
}

.pbx-pinned {
  color: var(--accent);
}

.pbx-empty {
  margin: 0;
  padding: 8px;
  color: var(--muted);
  font-size: calc(13rem / 16);
}

.pbx-line {
  flex: none;
  height: 1px;
  margin: 4px 0;
  background: var(--line);
}
</style>
