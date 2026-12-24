<script setup>
import { computed } from 'vue';
import { send, state, tabLabel } from '@/sdk/vue.js';
import { drawing, rowOf } from '@/sdk/splits.js';
import { soundWords } from '@/sdk/sound.js';
import { vNamesTip } from '@/ui/namesTip.js';
import { vNarrowPart } from '@/ui/narrowPart.js';
import SoundBadge from '@/ui/SoundBadge.vue';
import SoundMark from '@/ui/SoundMark.vue';
import { dragEnd, dragLeave, dragOver, dragStart, drop, dropClass } from './drag.js';
import { openMenu } from './menu.js';
import { waiting } from './state.js';
import SiteMark from './SiteMark.vue';

// A split in the list of tabs (docs/split-view.md): one row, a small drawing of how its pages
// lie and a part for each. Two keep their names; from three the active one does, or the first,
// and the rest are icons, icons of them at most, the last then saying how many more. A tab with
// no icon has its site's letter on its tile. One that plays has the sound's mark after its name,
// or a badge where it is an icon or narrow. A press on a part shows the split with that page
// the active one. along is 'y' in the sidebar, 'x' in the strip.
const props = defineProps({ split: Object, tabs: Array, along: String, icons: Number });

const on = computed(() => props.tabs.some((t) => t.id === state.active));
const row = computed(() => rowOf(props.tabs, state.active, props.icons));
const panes = computed(() => drawing(props.split.root, 14, 12, 1.5));
const activate = (t) => send({ t: 'activateTab', id: t.id });
</script>

<template>
  <div class="split" :class="{ on, two: tabs.length === 2 }" :data-split="split.id" role="presentation">
    <svg class="drawing" width="14" height="12" viewBox="0 0 14 12" fill="currentColor" aria-hidden="true">
      <rect v-for="p in panes" :key="p.tab" :x="p.x" :y="p.y" :width="p.w" :height="p.h" rx="1" :opacity="p.tab === row.named ? 1 : 0.45" />
    </svg>
    <div
      v-for="p in row.parts"
      :key="p.tab.id"
      v-narrow-part
      class="part"
      :class="[{ active: p.tab.id === state.active, named: p.named }, dropClass(p.tab.id)]"
      role="tab"
      tabindex="0"
      :data-tab="p.tab.id"
      :aria-selected="p.tab.id === state.active"
      :aria-label="`${tabLabel(p.tab)}, in a split${soundWords(p.tab)}${waiting(p.tab) ? ', waiting for an answer' : ''}`"
      :title="tabLabel(p.tab)"
      draggable="true"
      @click="activate(p.tab)"
      @keydown.enter.self="activate(p.tab)"
      @keydown.shift.f10="openMenu('tab', p.tab.id, $event)"
      @auxclick.middle="send({ t: 'closeTab', id: p.tab.id })"
      @contextmenu="openMenu('tab', p.tab.id, $event)"
      @dragstart="dragStart($event, p.tab.id)"
      @dragover="dragOver($event, p.tab.id, along)"
      @dragleave="dragLeave($event, p.tab.id)"
      @drop="drop"
      @dragend="dragEnd"
    >
      <span class="icon">
        <img v-if="p.tab.favicon" :src="p.tab.favicon" alt="" width="16" height="16" />
        <SiteMark v-else :url="p.tab.url" :letter="p.tab.url ? '' : tabLabel(p.tab).slice(0, 1).toUpperCase()" :on="p.tab.id === state.active ? 'surface' : 'bar'" />
        <SoundBadge :tab="p.tab" :narrow="p.named" :inside="tabs.length > 4" />
        <span v-if="waiting(p.tab)" class="waiting" title="Waiting for an answer"></span>
      </span>
      <span v-if="p.named" class="name" :class="{ muted: !p.tab.title }">{{ tabLabel(p.tab) }}</span>
      <SoundMark v-if="p.named" :tab="p.tab" />
      <button v-if="p.named" class="close" type="button" :aria-label="`Close ${tabLabel(p.tab)}`" @click.stop="send({ t: 'closeTab', id: p.tab.id })">
        <svg width="9" height="9" viewBox="0 0 9 9" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M7.43.9.75 7.58M.9.75l6.68 6.68"/></svg>
      </button>
    </div>
    <button v-if="row.more.length" class="more" type="button" :aria-label="`${row.more.length} more in this split: ${row.more.map(tabLabel).join(', ')}`" v-names-tip="row.more.map(tabLabel)" @click="activate(row.more[0])">+{{ row.more.length }}</button>
  </div>
</template>

<style scoped>
.split {
  display: flex;
  align-items: center;
  gap: 2px;
  height: 32px;
  padding: 0 2px 0 9px;
  border: 1px solid var(--line);
  border-radius: 6px;
  box-sizing: border-box;
  color: var(--text);
  font-size: calc(13 * var(--capped-rem) / 16);
  font-weight: 500;
}

/* The split the window shows, as the selected tab's row, its active page on it. */
.split.on {
  border-color: transparent;
  background: var(--accent-soft);
}

.drawing {
  flex: none;
  margin-right: 4px;
  color: var(--icon);
}

.part {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 24px;
  height: 26px;
  border-radius: 4px;
  box-sizing: border-box;
  cursor: pointer;
}

.part.named {
  flex: 1 1 0;
  justify-content: flex-start;
  width: auto;
  min-width: 24px;
  padding: 0 4px;
}

/* From three on, room for 72px of the name after its icon; the icons give way. */
.split:not(.two) .part.named {
  min-width: 102px;
}

.part:hover {
  background: var(--accent-tint);
}

.part.active {
  background: var(--surface);
}

.part:focus-visible,
.more:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring-inset);
}

.part.drop-before {
  box-shadow: -2px 0 0 var(--accent);
}

.part.drop-after {
  box-shadow: 2px 0 0 var(--accent);
}

.icon {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 16px;
  height: 16px;
}

/* The badge for the mark's button. */
.part[data-narrow] :deep(.sound-mark) {
  display: none;
}

.part[data-narrow] :deep(.sound-badge.narrow) {
  display: grid;
}

/* On the icon's corner, as an icon alone has no room beside it. */
.waiting {
  position: absolute;
  top: -2px;
  right: -2px;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}

.name {
  flex: 1;
  min-width: 0;
  margin-left: 6px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.name.muted {
  color: var(--muted);
}

.close {
  display: none;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 16px;
  height: 16px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: none;
  color: var(--muted);
  cursor: pointer;
}

.part:hover .close,
.part:focus-within .close {
  display: flex;
}

.close:hover {
  background: var(--press);
  color: var(--text);
}

.more {
  flex: none;
  height: 26px;
  padding: 0 4px;
  border: 0;
  border-radius: 4px;
  background: none;
  color: var(--muted);
  font: inherit;
  font-size: calc(12 * var(--capped-rem) / 16);
  cursor: pointer;
}

.more:hover {
  background: var(--accent-tint);
}

@media (pointer: coarse) and (not (any-pointer: fine)) {
  .split {
    height: 44px;
  }
  .part {
    width: 32px;
    height: 36px;
  }
}
</style>
