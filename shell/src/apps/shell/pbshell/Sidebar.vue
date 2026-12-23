<script setup>
import { paint } from '@/ui/hues.js';
import { computed, ref, watch } from 'vue';
import { closePinFolder, openPin, pinIndent, pinsIn, send, state, tabLabel, unpin, workspaceOf } from '@/sdk/vue.js';
import { shown } from '@/keys.js';
import { vTabInView } from '@/ui/tabInView.js';
import { entries, groupLabel, hiddenTabs } from './groups.js';
import { joined } from './splits.js';
import SplitRow from './SplitRow.vue';
import { dragEnd, dragLeave, dragOver, dragStart, drop, dropClass } from './drag.js';
import { openMenu } from './menu.js';
import { named, naming } from './pins.js';
import { toNewTab, view, waiting, workspaces } from './state.js';
import PinMark from './PinMark.vue';
import SidebarBookmarks from './SidebarBookmarks.vue';
import SoundMark from '@/ui/SoundMark.vue';
import WorkspaceButton from './WorkspaceButton.vue';

// The list, flat: the pins with their folders and a rule under them, then a group's header and its tabs,
// which carry the group for their rule; a split's tabs are one row.
const key = (r) => (r.pinsEnd ? 'pins-end' : r.empty ? r.empty : r.folder ? 'p' + r.folder.id : r.header ? 'g' + r.header.id : r.split ? r.split.id : r.tab ? r.tab.id : 'p' + r.pin.id);
const rows = computed(() =>
  joined(entries(state, view.workspace, true).flatMap((e) => (e.group ? [{ header: e.group }, ...e.tabs.map((tab) => ({ tab, group: e.group }))] : [e]))),
);
const folderPath = 'M2.5 5a1.5 1.5 0 0 1 1.5-1.5h2.5l1.5 1.5h4A1.5 1.5 0 0 1 13.5 6.5V11A1.5 1.5 0 0 1 12 12.5H4A1.5 1.5 0 0 1 2.5 11Z';
const inset = (r) => (r.depth ? { paddingLeft: `${10 + pinIndent(r.depth, 12)}px` } : null);
// The tabs a closed folder hides, for its sound mark: those of the pins in it but the active
// one's, which shows under it.
const hiddenPins = (folder) =>
  pinsIn(state.pins, folder.id).flatMap((p) => {
    const tab = state.tabs.find((t) => t.pin === p.id && t.id !== state.active);
    return tab ? [{ tab, label: p.named ? p.title : tabLabel(tab) }] : [];
  });
const isNaming = (r) => naming.value && (r.folder || r.pin)?.id === naming.value;
const vName = { mounted: (box) => (box.focus(), box.select()) };

// The active tab is kept in view (ui/tabInView.js), also as the sidebar opens or another
// workspace's tabs are listed: each draws the list anew.
const opened = ref(0);
watch(() => view.sidebar, (on) => on && opened.value++);
</script>

<template>
  <!-- Hidden, it is still here, no wider than nothing: inert keeps the Tab key and a screen
       reader out of what nobody sees. -->
  <nav v-shell class="sidebar" :class="{ closed: !view.sidebar }" :inert="!view.sidebar" aria-label="Tabs">
    <div class="inner">
      <button class="row new-tab" type="button" @click="toNewTab">
        <span class="icon">
          <svg width="13" height="13" viewBox="0 0 13 13" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M6.44.75v11.39M.75 6.19h11.39"/></svg>
        </span>
        <span class="title">New Tab</span>
        <span v-if="state.keys['tab.new']" class="hint" aria-hidden="true">{{ shown(state.keys['tab.new'], state.platform) }}</span>
      </button>
      <div :key="`${view.workspace} ${opened}`" v-tab-in-view class="tabs" role="tablist" aria-label="Open tabs">
        <template v-for="r in rows" :key="key(r)">
        <div v-if="r.pinsEnd" class="pins-end" role="separator"></div>
        <div v-else-if="r.empty" class="row empty" :style="inset(r)"><span class="icon"></span><span class="title muted">Empty</span></div>
        <!-- A pin or a folder being named: Return or leaving the box keeps what is typed,
             Escape the name it had. -->
        <div v-else-if="isNaming(r)" class="row naming" :data-pin="r.pin?.id" :data-pin-folder="r.folder?.id" :style="inset(r)">
          <span class="icon">
            <svg v-if="r.folder" class="folder-icon" viewBox="0 0 16 16"><path :d="folderPath" /></svg>
            <img v-else-if="(r.tab || r.pin).favicon" :src="(r.tab || r.pin).favicon" alt="" width="16" height="16" />
          </span>
          <input
            v-name
            type="text"
            aria-label="Name"
            maxlength="200"
            :value="(r.folder || r.pin).title"
            @keydown.enter="named(r.folder || r.pin, $event.target.value)"
            @keydown.esc="naming = ''"
            @blur="named(r.folder || r.pin, $event.target.value)"
          />
        </div>
        <!-- A folder of pins: a plain icon where a group has its colour; a press opens or
             closes it. -->
        <div v-else-if="r.folder" class="folded">
          <button
            type="button"
            class="row"
            :data-pin-folder="r.folder.id"
            :style="inset(r)"
            :aria-expanded="!r.folder.closed"
            :title="r.folder.title"
            @click="closePinFolder(r.folder.id, !r.folder.closed)"
            @contextmenu="openMenu('pin', r.folder.id, $event)"
            @keydown.shift.f10="openMenu('pin', r.folder.id, $event)"
          >
            <span class="icon"><svg class="folder-icon" viewBox="0 0 16 16"><path :d="folderPath" /></svg></span>
            <span class="title">{{ r.folder.title }}</span>
            <span class="chevron" :class="{ collapsed: r.folder.closed }" aria-hidden="true"></span>
          </button>
          <SoundMark v-if="r.folder.closed" :hidden="hiddenPins(r.folder)" />
        </div>
        <!-- A pin with no tab here, a place like the others; a press opens its tab, and its ×
             unpins it. -->
        <div
          v-else-if="r.pin && !r.tab"
          :style="inset(r)"
          @contextmenu="openMenu('pin', r.pin.id, $event)"
          @keydown.shift.f10="openMenu('pin', r.pin.id, $event)"
          class="row tab pin-closed"
          role="button"
          tabindex="0"
          :data-pin="r.pin.id"
          :title="r.pin.title || r.pin.url"
          @click="openPin(r.pin.id)"
          @keydown.enter="openPin(r.pin.id)"
        >
          <span class="icon">
            <PinMark :pin="r.pin" />
          </span>
          <span class="title">{{ r.pin.title || r.pin.url }}</span>
          <button class="close" type="button" :aria-label="`Unpin ${r.pin.title || r.pin.url}`" title="Unpin" @click.stop="unpin(r.pin.id)">
            <svg width="9" height="9" viewBox="0 0 9 9" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M7.43.9.75 7.58M.9.75l6.68 6.68"/></svg>
          </button>
        </div>
        <div v-else-if="r.header" class="folded">
          <button
            type="button"
            class="row group"
            :data-group="r.header.id"
            :aria-expanded="!r.header.collapsed"
            :title="groupLabel(r.header)"
            @click="send({ t: 'editGroup', group: r.header.id, collapsed: !r.header.collapsed })"
            @contextmenu="openMenu('group', r.header.id, $event)"
            @keydown.shift.f10="openMenu('group', r.header.id, $event)"
          >
            <span class="icon"><span class="swatch" :style="{ background: paint(r.header.color) }"></span></span>
            <span class="title" :class="{ muted: !r.header.name }">{{ groupLabel(r.header) }}</span>
            <span class="chevron" :class="{ collapsed: r.header.collapsed }" aria-hidden="true"></span>
          </button>
          <SoundMark v-if="r.header.collapsed" :hidden="hiddenTabs(state, r.header)" />
        </div>
        <SplitRow
          v-else-if="r.split"
          class="split-row"
          :class="{ grouped: r.group }"
          :style="r.group ? { '--group': paint(r.group.color) } : null"
          :split="r.split"
          :tabs="r.tabs"
          along="y"
          :icons="r.group ? 3 : 4"
        />
        <div
          v-else
          class="row tab"
          :class="[{ active: r.tab.id === state.active, grouped: r.group, pinned: r.pin }, dropClass(r.tab.id)]"
          :style="r.group ? { '--group': paint(r.group.color) } : inset(r)"
          role="tab"
          :data-tab="r.tab.id"
          :data-pin="r.pin?.id"
          tabindex="0"
          :aria-selected="r.tab.id === state.active"
          @click="send({ t: 'activateTab', id: r.tab.id })"
          @keydown.enter="send({ t: 'activateTab', id: r.tab.id })"
          @keydown.shift.f10="openMenu('tab', r.tab.id, $event)"
          @auxclick.middle="send({ t: 'closeTab', id: r.tab.id })"
          @contextmenu="openMenu('tab', r.tab.id, $event)"
          draggable="true"
          @dragstart="dragStart($event, r.tab.id)"
          @dragover="dragOver($event, r.tab.id, 'y')"
          @dragleave="dragLeave($event, r.tab.id)"
          @drop="drop"
          @dragend="dragEnd"
        >
          <span class="icon">
            <PinMark v-if="r.pin" :pin="r.pin" :tab="r.tab" />
            <img v-else-if="r.tab.favicon" :src="r.tab.favicon" alt="" width="16" height="16" />
          </span>
          <span class="title" :class="{ muted: !r.tab.title && !r.pin?.named }">{{ r.pin?.named ? r.pin.title : tabLabel(r.tab) }}</span>
          <span v-if="waiting(r.tab)" class="waiting" role="img" aria-label="Waiting for an answer" title="Waiting for an answer"></span>
          <span v-else-if="workspaceOf(r.tab)" class="workspace" role="img" :aria-label="`In ${workspaceOf(r.tab).name}`" :title="workspaceOf(r.tab).name" :style="{ background: paint(workspaceOf(r.tab).color) }"></span>
          <SoundMark :tab="r.tab" />
          <button class="close" type="button" :aria-label="`Close ${tabLabel(r.tab)}`" @click.stop="send({ t: 'closeTab', id: r.tab.id })">
            <svg width="9" height="9" viewBox="0 0 9 9" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M7.43.9.75 7.58M.9.75l6.68 6.68"/></svg>
          </button>
        </div>
        </template>
      </div>
      <div class="rest"></div>
      <SidebarBookmarks v-if="state.prefs.bookmarksSidebar" />
      <WorkspaceButton v-if="workspaces.length" class="foot" />
    </div>
  </nav>
</template>

<style scoped>
/* The sidebar collapses to nothing; the page follows. Frame colour underneath, as for
   every tracked component, with its surface drawn on top. */
.sidebar {
  flex: none;
  width: 220px;
  overflow: hidden;
  background: var(--frame);
  transition: width var(--motion) var(--ease);
}

.sidebar.closed {
  width: 0;
}

.inner {
  display: flex;
  flex-direction: column;
  width: 220px;
  height: 100%;
  padding: 8px;
  box-sizing: border-box;
  background: var(--bar);
}

.tabs {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-top: 4px;
  overflow-y: auto;
  scrollbar-width: none;
}

.rest {
  flex: 1;
}

.row {
  display: flex;
  align-items: center;
  flex: none;
  height: 32px;
  padding: 0 6px 0 10px;
  border: 1px solid transparent;
  border-radius: 6px;
  background: none;
  color: var(--text);
  font: inherit;
  font-size: calc(13 * var(--capped-rem) / 16);
  font-weight: 500;
  text-align: left;
  cursor: pointer;
  box-sizing: border-box;
}

.row:hover {
  background: var(--accent-tint);
}

/* A folder's or a group's row, and while it is closed the mark for the sound of the tabs it
   hides, over the row's end before the chevron: a button can't hold another. */
.folded {
  position: relative;
  display: flex;
  flex: none;
}

.folded > .row {
  flex: 1;
  min-width: 0;
}

.folded > .sound-mark {
  position: absolute;
  top: 4px;
  right: 25px;
}

.folded:has(> .sound-mark) .title {
  margin-right: 26px;
}

.row:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring-inset);
}

/* The selected tab as Settings marks its selected section: --accent-soft. */
.row.active {
  background: var(--accent-soft);
}

.new-tab {
  color: var(--icon);
}

.icon {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 16px;
  height: 16px;
}

.icon img {
  display: block;
  width: 16px;
  height: 16px;
}

.title {
  flex: 1;
  min-width: 0;
  margin-left: 10px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.folder-icon {
  width: 16px;
  height: 16px;
  fill: none;
  stroke: var(--icon);
  stroke-width: 1.5;
  stroke-linejoin: round;
}

.row.empty {
  cursor: default;
}

.row.empty:hover {
  background: none;
}

.naming input {
  flex: 1;
  min-width: 0;
  height: 24px;
  margin-left: 4px;
  padding: 0 5px;
  border: 1px solid var(--accent);
  border-radius: 4px;
  outline: none;
  background: var(--surface);
  color: var(--text);
  font: inherit;
}

.pins-end {
  flex: none;
  height: 1px;
  margin: 2px 6px;
  background: var(--line);
}

.title.muted {
  color: var(--muted);
}

/* Where a dragged tab would land: a line in the accent on that side of the row. */
.tab.drop-before {
  box-shadow: 0 -2px 0 var(--accent);
}

.tab.drop-after {
  box-shadow: 0 2px 0 var(--accent);
}

/* A group's header: its colour, its name, and a chevron that folds it. */
.group .swatch {
  width: 10px;
  height: 10px;
  border-radius: 3px;
}

.chevron {
  flex: none;
  width: 6px;
  height: 6px;
  margin: 0 6px 2px;
  border-right: 1.5px solid var(--icon);
  border-bottom: 1.5px solid var(--icon);
  transform: rotate(45deg);
}

.chevron.collapsed {
  margin-bottom: 0;
  transform: rotate(-45deg);
}

/* A grouped tab sits in from the edge, on a rule in its group's colour. */
.split-row {
  flex: none;
}

.split-row.grouped,
.tab.grouped {
  position: relative;
  margin-left: 12px;
}

.split-row.grouped::before,
.tab.grouped::before {
  content: '';
  position: absolute;
  left: -8px;
  top: -2px;
  bottom: -2px;
  width: 2px;
  border-radius: 1px;
  background: var(--group);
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

.hint {
  flex: none;
  margin-right: 4px;
  color: var(--muted);
  font-size: calc(13 * var(--capped-rem) / 16);
  opacity: 0.6;
}

.close {
  display: flex;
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
  visibility: hidden;
}

.row:hover .close,
.row.active .close,
.row:focus-within .close {
  visibility: visible;
}

.close:hover {
  background: var(--press);
  color: var(--text);
}

/* Touch: rows a finger hits, a close button as large on every row, as a finger has no
   hover to show it, and no shortcut hints, which a finger has no keys for
   (docs/large-screens.md). */
@media (pointer: coarse) and (not (any-pointer: fine)) {
  .row {
    height: 44px;
  }
  .close {
    width: 32px;
    height: 32px;
    visibility: visible;
  }
  .hint {
    display: none;
  }
}
</style>
