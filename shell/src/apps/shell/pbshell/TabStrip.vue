<script setup>
import { soundOf } from '@/sdk/sound.js';
import { paint } from '@/ui/hues.js';
import { shown } from '@/keys.js';
import { computed } from 'vue';
import { controlSpace as controls, openPin, send, state, tabLabel, workspaceOf } from '@/sdk/vue.js';
import { vTabInView } from '@/ui/tabInView.js';
import { entries, groupLabel, hiddenTabs } from './groups.js';
import { joined } from './splits.js';
import SplitRow from './SplitRow.vue';
import { dragEnd, dragLeave, dragOver, dragStart, drop, dropClass } from './drag.js';
import { openMenu } from './menu.js';
import { toNewTab, view, waiting, workspaces } from './state.js';
import PinMark from './PinMark.vue';
import WorkspaceButton from './WorkspaceButton.vue';
import SoundBadge from '@/ui/SoundBadge.vue';
import SoundMark from '@/ui/SoundMark.vue';
import WindowButtons from '@/ui/WindowButtons.vue';

// The strip, flat: the pins and a rule after them, then a group's chip and its tabs, which
// carry the group for their rule; a split's tabs are one item.
const key = (it) => (it.pinsEnd ? 'pins-end' : it.chip ? 'g' + it.chip.id : it.split ? it.split.id : it.tab ? it.tab.id : 'p' + it.pin.id);
const items = computed(() =>
  joined(entries(state, view.workspace).flatMap((e) => (e.group ? [{ chip: e.group }, ...e.tabs.map((tab) => ({ tab, group: e.group }))] : [e]))),
);

// The strip is the title bar when the tabs are on top: it sits on the bar, leaves the
// native window controls their space, and moves the window wherever it has no tab or
// button. The tabs narrow to 56px as more come; past that they scroll sideways, by a
// trackpad or a wheel, New Tab staying after them with some empty strip to drag by, and
// the active one kept in view (ui/tabInView.js). Each tab is a row of the design system laid
// sideways: the selected one in --accent-soft, as Settings marks its section.

// A pinned tab's name, and as a screen reader hears it, with what its badges say.
const nameOf = (it) => (it.pin.named ? it.pin.title : tabLabel(it.tab));
const sounds = { muted: 'Muted', sound: 'Playing sound' };
const pinnedLabel = (it) => [nameOf(it), sounds[soundOf(it.tab)], waiting(it.tab) && 'Waiting for an answer'].filter(Boolean).join(', ');

// A mouse's wheel turns the strip sideways; a trackpad's sideways swipe already does.
function wheel(e) {
  if (Math.abs(e.deltaY) > Math.abs(e.deltaX)) e.currentTarget.scrollLeft += e.deltaY;
}
</script>

<template>
  <div v-shell v-drag class="strip">
    <div class="space" :style="{ width: controls.left }"></div>
    <WorkspaceButton v-if="workspaces.length" class="strip-ws" compact />
    <div :key="view.workspace" v-shell v-tab-in-view class="tabs" role="tablist" aria-label="Open tabs" @wheel="wheel">
    <template v-for="it in items" :key="key(it)">
    <div v-if="it.pinsEnd" class="pins-end" role="separator"></div>
    <!-- A pin is its icon alone, its name the tooltip; its menu unpins and closes it. With no
         tab here, a press opens one. -->
    <div
      v-else-if="it.pin && !it.tab"
      class="tab pinned"
      role="button"
      tabindex="0"
      :data-pin="it.pin.id"
      :aria-label="it.pin.title || it.pin.url"
      :title="it.pin.title || it.pin.url"
      @click="openPin(it.pin.id)"
      @keydown.enter="openPin(it.pin.id)"
      @contextmenu="openMenu('pin', it.pin.id, $event)"
      @keydown.shift.f10="openMenu('pin', it.pin.id, $event)"
    >
      <span class="icon"><PinMark :pin="it.pin" /></span>
    </div>
    <span v-else-if="it.chip" class="folded" :style="{ '--group': paint(it.chip.color) }">
      <button
        type="button"
        class="chip"
        :data-group="it.chip.id"
        :aria-expanded="!it.chip.collapsed"
        :title="groupLabel(it.chip)"
        @click="send({ t: 'editGroup', group: it.chip.id, collapsed: !it.chip.collapsed })"
        @contextmenu="openMenu('group', it.chip.id, $event)"
        @keydown.shift.f10="openMenu('group', it.chip.id, $event)"
      >
        <span class="swatch"></span>
        <span class="chip-name" :class="{ muted: !it.chip.name }">{{ groupLabel(it.chip) }}</span>
      </button>
      <SoundMark v-if="it.chip.collapsed" :hidden="hiddenTabs(state, it.chip)" />
    </span>
    <SplitRow
      v-else-if="it.split"
      class="split-item"
      :class="{ grouped: it.group }"
      :style="{ '--group': it.group && paint(it.group.color), width: `${it.tabs.length === 2 ? 248 : 148 + 26 * Math.min(4, it.tabs.length - 1)}px` }"
      :split="it.split"
      :tabs="it.tabs"
      along="x"
      :icons="4"
    />
    <div
      v-else
      class="tab"
      :class="[{ active: it.tab.id === state.active, grouped: it.group, pinned: it.pin }, dropClass(it.tab.id)]"
      :style="it.group ? { '--group': paint(it.group.color) } : null"
      role="tab"
      :data-tab="it.tab.id"
      tabindex="0"
      :aria-selected="it.tab.id === state.active"
      :aria-label="it.pin ? pinnedLabel(it) : null"
      :title="it.pin ? nameOf(it) : null"
      @click="send({ t: 'activateTab', id: it.tab.id })"
      @keydown.enter="send({ t: 'activateTab', id: it.tab.id })"
      @keydown.shift.f10="openMenu('tab', it.tab.id, $event)"
      @auxclick.middle="send({ t: 'closeTab', id: it.tab.id })"
      @contextmenu="openMenu('tab', it.tab.id, $event)"
      draggable="true"
      @dragstart="dragStart($event, it.tab.id)"
      @dragover="dragOver($event, it.tab.id, 'x')"
      @dragleave="dragLeave($event, it.tab.id)"
      @drop="drop"
      @dragend="dragEnd"
    >
      <span v-if="it.pin" class="icon"><PinMark :pin="it.pin" :tab="it.tab" /><SoundBadge :tab="it.tab" /><span v-if="waiting(it.tab)" class="waiting"></span></span>
      <template v-else>
        <span v-if="it.tab.favicon || soundOf(it.tab)" class="icon" :class="{ 'only-badge': !it.tab.favicon }"><img v-if="it.tab.favicon" :src="it.tab.favicon" alt="" width="16" height="16" /><SoundBadge :tab="it.tab" narrow :alone="!it.tab.favicon" /></span>
        <span class="title">{{ tabLabel(it.tab) }}</span>
        <span v-if="waiting(it.tab)" class="waiting" role="img" aria-label="Waiting for an answer" title="Waiting for an answer"></span>
        <span v-else-if="workspaceOf(it.tab)" class="workspace" role="img" :aria-label="`In ${workspaceOf(it.tab).name}`" :title="workspaceOf(it.tab).name" :style="{ background: paint(workspaceOf(it.tab).color) }"></span>
        <SoundMark :tab="it.tab" />
        <button class="close" type="button" :aria-label="`Close ${tabLabel(it.tab)}`" @click.stop="send({ t: 'closeTab', id: it.tab.id })">
          <svg width="9" height="9" viewBox="0 0 9 9" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M7.43.9.75 7.58M.9.75l6.68 6.68"/></svg>
        </button>
      </template>
    </div>
    </template>
    </div>
    <button class="new-tab" type="button" aria-label="New Tab" :title="state.keys['tab.new'] ? `New Tab (${shown(state.keys['tab.new'], state.platform)})` : 'New Tab'" @click="toNewTab">
      <svg width="13" height="13" viewBox="0 0 13 13" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M6.44.75v11.39M.75 6.19h11.39"/></svg>
    </button>
    <!-- With the tabs on top the strip is the title bar: the window's own buttons end it where
         the frame is ours. -->
    <WindowButtons class="window-end" />
    <div class="space end" :style="{ width: controls.right }"></div>
  </div>
</template>

<style scoped>
.window-end {
  margin-left: auto;
}

/* The bar's colour inside the window's band: the band is the strip's padding, in the
   frame colour. */
.strip {
  display: flex;
  align-items: center;
  flex: none;
  height: calc(44px + var(--top-band, var(--frame-width)));
  padding: var(--top-band, var(--frame-width)) var(--frame-width) 0;
  box-sizing: border-box;
  background: linear-gradient(var(--bar), var(--bar)) content-box, var(--frame);
  color: var(--text);
}

.space {
  flex: none;
  height: 100%;
}

/* The room the window controls need when they are on the right, at the strip's end; after
   our own buttons, which already take the free room, it adds none of its own. */
.end {
  margin-left: auto;
}

.window-end ~ .end {
  margin-left: 0;
}

/* The tabs, scrolling when they don't fit. 2px of its own at each end, taken back outside,
   shows a dragged tab's line there, and 3px over and under a group's rule; the strip drags
   the window above and below it. */
.tabs {
  display: flex;
  align-items: center;
  flex: 0 1 auto;
  min-width: 0;
  height: 36px;
  margin: 0 -2px;
  padding: 0 2px;
  box-sizing: border-box;
  overflow: auto hidden;
  scrollbar-width: none;
}

/* With no icon, the badge's place is there only while the tab is too narrow for the mark. */
.only-badge {
  display: none;
}

/* A tab under 128px, 108 inside its padding: with the button, a title beside an icon would
   have less than 40px, so the badge stands for it. */
@container tab (width < 108px) {
  .icon.only-badge {
    display: block;
  }

  .tab :deep(.sound-mark) {
    display: none;
  }

  .tab :deep(.sound-badge.narrow) {
    display: grid;
  }
}

.tab {
  container: tab / inline-size;
  position: relative;
  display: flex;
  align-items: center;
  width: 168px;
  min-width: 56px;
  height: 30px;
  padding: 0 8px 0 12px;
  border-radius: 6px;
  font-size: calc(13 * var(--capped-rem) / 16);
  font-weight: 500;
  cursor: pointer;
  box-sizing: border-box;
}

/* A pin, as wide as its icon needs, whatever room there is. */
.tab.pinned {
  flex: none;
  justify-content: center;
  width: 36px;
  min-width: 0;
  padding: 0;
}

.tab.pinned .icon {
  margin: 0;
}

/* Over the icon's corner, the sound's badge having the one below. */
.tab.pinned .waiting {
  position: absolute;
  top: -3px;
  right: -4px;
  margin: 0;
}

/* Narrowing as the tabs do, down to its icons. */
.tabs .split-item {
  position: relative;
  flex: 0 1 auto;
  min-width: min-content;
  height: 30px;
}

.tab + .tab,
.tab + .split-item,
.split-item + .tab,
.split-item + .split-item {
  margin-left: 2px;
}

/* Where a dragged tab would land: a line in the accent on that side of the tab. */
.tab.drop-before {
  box-shadow: -2px 0 0 var(--accent);
}

.tab.drop-after {
  box-shadow: 2px 0 0 var(--accent);
}

/* A group's chip: its colour and name; a press folds or opens it. */
.chip {
  display: flex;
  align-items: center;
  flex: none;
  max-width: 140px;
  height: 24px;
  padding: 0 8px;
  border: 0;
  border-radius: 6px;
  background: color-mix(in srgb, var(--group) 18%, transparent);
  color: var(--text);
  font: inherit;
  font-size: calc(12 * var(--capped-rem) / 16);
  font-weight: 500;
  cursor: pointer;
}

/* The chip, and while its group is closed the mark for the sound of the tabs it hides, over
   the chip's end: a button can't hold another. */
.folded {
  position: relative;
  display: flex;
  flex: none;
  margin: 0 2px 0 6px;
}

.folded > .sound-mark {
  position: absolute;
  top: 0;
  right: 2px;
}

.folded:has(> .sound-mark) .chip {
  padding-right: 28px;
}

.chip:hover {
  background: color-mix(in srgb, var(--group) 28%, transparent);
}

.chip:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}

.chip .swatch {
  flex: none;
  width: 8px;
  height: 8px;
  margin-right: 6px;
  border-radius: 2px;
  background: var(--group);
}

.chip-name {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.pins-end {
  flex: none;
  width: 1px;
  height: 16px;
  margin: 0 2px;
  background: var(--line);
}

.chip-name.muted {
  color: var(--muted);
}

/* A grouped tab has a rule in its group's colour along its foot. */
.split-item.grouped::after,
.tab.grouped::after {
  content: '';
  position: absolute;
  left: 6px;
  right: 6px;
  bottom: -3px;
  height: 2px;
  border-radius: 1px;
  background: var(--group);
}

/* The tints let the bar through: a badge has both, so it is on the tab's own colour and the
   icon behind it doesn't show. */
.tab:hover:not(.active) {
  --badge-surface: linear-gradient(var(--accent-tint), var(--accent-tint)), var(--bar);
  background: var(--accent-tint);
}

.tab:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring-inset);
}

.tab.active {
  --badge-surface: linear-gradient(var(--accent-soft), var(--accent-soft)), var(--bar);
  background: var(--accent-soft);
}

/* A page waiting on a dialog while another tab shows: an accent dot, ringed, in the
   workspace dot's place. */
.waiting {
  flex: none;
  width: 6px;
  height: 6px;
  margin: 0 6px;
  border-radius: 50%;
  background: var(--accent);
  box-shadow: 0 0 0 2px var(--accent-soft);
}

/* The workspace a tab is in, as a dot in its colour. */
.workspace {
  flex: none;
  width: 6px;
  height: 6px;
  margin: 0 6px;
  border-radius: 50%;
}

.icon {
  position: relative;
  display: block;
  flex: none;
  width: 16px;
  height: 16px;
  margin-right: 8px;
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
  width: 16px;
  height: 16px;
  margin-left: 4px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: none;
  color: inherit;
  cursor: pointer;
  visibility: hidden;
}

.tab:hover .close,
.tab.active .close,
.tab:focus-within .close {
  visibility: visible;
}

.close {
  color: var(--muted);
}

.close:hover {
  background: var(--press);
}

.new-tab {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 28px;
  height: 28px;
  margin: 0 24px 0 6px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: none;
  color: var(--icon);
  cursor: pointer;
}

.new-tab:hover {
  background: var(--accent-tint);
}

/* Touch: tabs and their close buttons a finger hits, a close on every tab, as a finger
   has no hover to show it, 8px from the next tab (docs/large-screens.md). */
@media (pointer: coarse) and (not (any-pointer: fine)) {
  .strip {
    height: calc(52px + var(--top-band, var(--frame-width)));
  }
  .tabs {
    height: 46px;
  }
  .tab,
  .tabs .split-item {
    height: 40px;
  }
  .close {
    width: 28px;
    height: 28px;
    visibility: visible;
  }
}
</style>
