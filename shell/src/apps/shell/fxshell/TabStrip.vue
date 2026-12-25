<script setup>
import { paint } from '@/ui/hues.js';
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import AllTabs from './AllTabs.vue';
import TabIcon from './TabIcon.vue';
import { withKey } from './hints.js';
import { controlSpace, send, state, tabLabel, workspaceOf } from '@/sdk/vue.js';
import SoundBadge from '@/ui/SoundBadge.vue';
import SoundMark from '@/ui/SoundMark.vue';
import WindowButtons from '@/ui/WindowButtons.vue';
import { vTabInView } from '@/ui/tabInView.js';

// The top row is the title bar: the native window buttons' space, the tabs, New Tab right
// after the last one, then empty space that drags the window, and the list of all tabs.
// The tabs share their row between a minimum and a maximum width each. Once they no
// longer fit at the minimum the row scrolls sideways, with arrows at its ends, New Tab
// stays at its end, and the active tab is kept in view (ui/tabInView.js).
const scroller = ref(null);
const overflows = ref(false);
const atStart = ref(true);
const atEnd = ref(true);

function measure() {
  const s = scroller.value;
  overflows.value = s.scrollWidth - s.clientWidth > 1;
  atStart.value = s.scrollLeft <= 0;
  atEnd.value = s.scrollLeft + s.clientWidth >= s.scrollWidth - 1;
}

// An arrow moves the row by half of what it shows.
function scrollBy(direction) {
  const s = scroller.value;
  s.scrollBy({ left: (direction * s.clientWidth) / 2, behavior: 'smooth' });
}

// A mouse wheel turns the row sideways; a trackpad's sideways swipe already does.
function onWheel(e) {
  if (Math.abs(e.deltaY) > Math.abs(e.deltaX)) {
    e.preventDefault();
    scroller.value.scrollLeft += e.deltaY;
  }
}

const observer = new ResizeObserver(measure);
onMounted(() => observer.observe(scroller.value));
onBeforeUnmount(() => observer.disconnect());
watch(() => state.tabs.length, measure, { flush: 'post' });
</script>

<template>
  <div v-shell class="strip ui-behind" :class="{ mac: state.platform === 'mac' }">
    <div v-drag class="space" :style="{ width: controlSpace.left }"></div>
    <button v-if="overflows" class="icon-button arrow" type="button" aria-label="Scroll tabs left" :disabled="atStart" @click="scrollBy(-1)">
      <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M7.5 2 3.5 6l4 4" /></svg>
    </button>
    <div ref="scroller" v-tab-in-view class="tabs" role="tablist" aria-label="Open tabs" @scroll="measure" @wheel="onWheel">
      <div
        v-for="tab in state.tabs"
        :key="tab.id"
        class="tab"
        :class="{ active: tab.id === state.active }"
        role="tab"
        :data-tab="tab.id"
        tabindex="0"
        :aria-selected="tab.id === state.active"
        :title="tabLabel(tab)"
        @click="send({ t: 'activateTab', id: tab.id })"
        @keydown.enter="send({ t: 'activateTab', id: tab.id })"
        @mousedown.middle.prevent
        @auxclick.middle="send({ t: 'closeTab', id: tab.id })"
      >
        <span v-if="workspaceOf(tab)" class="workspace" role="img" :aria-label="`In ${workspaceOf(tab).name}`" :style="{ background: paint(workspaceOf(tab).color) }"></span>
        <span class="icon"><TabIcon :tab="tab" /><SoundBadge :tab="tab" narrow /></span>
        <span class="title">{{ tabLabel(tab) }}</span>
        <SoundMark :tab="tab" />
        <button class="close" type="button" :aria-label="`Close ${tabLabel(tab)}`" @click.stop="send({ t: 'closeTab', id: tab.id })">
          <svg width="9" height="9" viewBox="0 0 9 9" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M7.43.9.75 7.58M.9.75l6.68 6.68" /></svg>
        </button>
      </div>
    </div>
    <button v-if="overflows" class="icon-button arrow" type="button" aria-label="Scroll tabs right" :disabled="atEnd" @click="scrollBy(1)">
      <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m4.5 2 4 4-4 4" /></svg>
    </button>
    <button class="icon-button new-tab" type="button" aria-label="New Tab" :title="withKey('New Tab', 'tab.new')" @click="send({ t: 'newTab' })">
      <svg width="13" height="13" viewBox="0 0 13 13" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M6.5.75v11.5M.75 6.5h11.5" /></svg>
    </button>
    <div v-drag class="rest"></div>
    <AllTabs />
    <!-- The strip is the title bar: the window's own buttons end it where the frame is ours. -->
    <WindowButtons class="window-end" />
    <div v-drag class="space" :style="{ width: controlSpace.right }"></div>
  </div>
</template>

<style scoped>
/* On the frame colour, inside the frame's top and side bands. Inactive tabs and the
   row's buttons take the colour that reads on the frame. */
.strip {
  position: relative;
  z-index: 2;
  display: flex;
  align-items: center;
  flex: none;
  height: calc(40px + var(--top-band, var(--frame-width)));
  padding: var(--top-band, var(--frame-width)) var(--frame-width) 0;
  box-sizing: border-box;
  background: var(--frame);
  color: var(--text);
}

/* The Mac puts its window buttons 26px down (engine/browser/window_mac.mm, "An empty unified
   toolbar"), and the tabs are level with them: 4px more over them, in the same height. In full
   screen too, with the buttons gone, so nothing moves. */
.strip.mac {
  padding-top: calc(4px + var(--top-band, var(--frame-width)));
}

/* On the frame's colour, as the strip's other buttons are. */
.strip :deep(.window-buttons .icon-button:not(.close:hover)) {
  color: inherit;
}

.space {
  flex: none;
  align-self: stretch;
}

.rest {
  flex: 1 0 24px;
  align-self: stretch;
}

.tabs {
  position: relative;
  display: flex;
  align-items: center;
  gap: 4px;
  flex: 0 1 auto;
  min-width: 0;
  height: 100%;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
}

/* A badge is on what the tab is on: the frame, or for the active one the bar. */
.icon {
  position: relative;
  flex: none;
  --badge-surface: var(--frame);
  --badge-ink: currentColor;
}

.active .icon {
  --badge-surface: var(--bar);
}

.tab {
  container: tab / inline-size;
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  /* A width, not a flex basis: a container gives the strip, which is as wide as its tabs,
     no width of its own, and every tab came out at the least. */
  flex: 0 1 auto;
  width: 224px;
  min-width: 76px;
  height: 32px;
  padding: 0 6px 0 10px;
  box-sizing: border-box;
  border-radius: 6px;
  font-size: 13px;
  cursor: default;
}

/* A tab under 140px, 124 inside its padding: with the button and the close button, its title
   would have less than 40px, so the badge stands for it. */
@container tab (width < 124px) {
  .tab :deep(.sound-mark) {
    display: none;
  }

  .tab :deep(.sound-badge.narrow) {
    display: grid;
  }
}

.tab:hover:not(.active) {
  background: var(--frame-hover);
}

.tab.active {
  background: var(--frame-open);
  color: var(--text);
  box-shadow: var(--shadow-float);
}

.tab:focus-visible {
  outline: none;
  box-shadow: inset 0 0 0 2px var(--accent-soft);
}

.tab.active:focus-visible {
  box-shadow: var(--shadow-float), inset 0 0 0 2px var(--accent-soft);
}

/* The workspace the tab is in, as a line in its colour along the top edge. */
.workspace {
  position: absolute;
  top: 0;
  left: 8px;
  right: 8px;
  height: 2px;
}

.title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.close {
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
  color: inherit;
  cursor: pointer;
}

/* An inactive tab shows its close control only while pointed at, and gives its room to
   the title otherwise: a narrow tab has little to spare. */
.tab:not(.active, :hover, :focus-within) .close {
  display: none;
}

.tab.active .close {
  color: var(--muted);
}

.close:hover {
  background: color-mix(in srgb, currentColor 16%, transparent);
}

.close:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}

/* The row's own buttons sit on the frame colour, not the bar. */
.strip > .icon-button {
  color: inherit;
}

.strip > .icon-button:hover:not(:disabled),
.strip :deep(.window-buttons .icon-button:hover:not(.close)) {
  background: var(--frame-hover);
}

.arrow {
  width: 20px;
  margin: 0 4px;
}

.new-tab {
  margin-left: 4px;
}
</style>
