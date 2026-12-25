<script setup>
import { computed, ref, shallowRef } from 'vue';
import CrashNotice from './CrashNotice.vue';
import FindBar from '@/ui/FindBar.vue';
import InstallApp from '@/ui/InstallApp.vue';
import Leaving from '@/ui/Leaving.vue';
import PageDialog from '@/ui/PageDialog.vue';
import OpenFolderAsk from './OpenFolderAsk.vue';
import UpdateNotice from './UpdateNotice.vue';
import PageNotice from '@/ui/PageNotice.vue';
import CommandBox from './CommandBox.vue';
import NewTabSections from '@/ui/NewTabSections.vue';
import { vBackground } from '@/ui/background.js';
import { activeTab, isNewTab, send, state } from '@/sdk/vue.js';
import { gap } from './splits.js';
import { vSplitHandle } from '@/ui/splitHandle.js';
import { dragDivider, grabDivider, place, shownRoot, sizeSplit, splitOf } from '@/sdk/splits.js';

// What the window shows: the active tab's page, or its split's (docs/split-view.md), gap
// pixels apart, the frame between them. A divider dragged is drawn here until Go has it.
const root = computed(() => shownRoot(state));
const held = shallowRef(null);
const drawn = computed(() => (held.value?.root === root.value ? held.value.drawn : root.value));
const placed = computed(() => place(drawn.value, gap));
// The pages in the order of their tabs' ids, so one that moves keeps its element.
const panes = computed(() => placed.value.panes.map((p) => ({ ...p, page: state.tabs.find((t) => t.id === p.tab) || {} })).sort((a, b) => a.tab - b.tab));
const here = computed(() => panes.value.find((p) => p.tab === state.active)?.style);

const room = ref(null);
let dragging = false;
function grab(e, k) {
  if (e.button !== 0) return;
  e.preventDefault();
  e.currentTarget.setPointerCapture(e.pointerId);
  const { width, height } = room.value.getBoundingClientRect();
  held.value = grabDivider(root.value, k, e.clientX, e.clientY, width, height, gap);
  dragging = true;
}
function move(e) {
  if (dragging) held.value = dragDivider(held.value, e.clientX, e.clientY, gap);
}
function release() {
  if (!dragging) return;
  dragging = false;
  if (held.value.root === root.value && held.value.drawn !== root.value) sizeSplit(splitOf(state, state.active).id, held.value.drawn);
  else held.value = null;
}

// The command box shows where the page goes on a new tab, one with nothing loaded, which has
// no page to show; in a split, on the active one, the others showing the new tab's sections.
const shown = computed(() => !state.pageFullScreen && !state.webApp && isNewTab(activeTab.value));
const box = (p) => shown.value && p.tab === state.active;
const blank = (p) => p.tab !== state.active && isNewTab(p.page);
</script>

<!-- The page holes show the active tab, or its split's tabs. With no tabs no page shows there,
     and the shell draws the area itself, as its own: a press there reaches no page and
     doesn't drag. What hangs over the active page alone lies in .over, at its place. -->
<template>
  <div class="main">
    <CrashNotice v-if="!state.pageFullScreen && !state.webApp" />
    <div ref="room" class="stage">
      <div
        v-for="(d, k) in placed.dividers"
        :key="'d' + k"
        v-shell
        class="gap ui-behind"
        :class="d.dir"
        :style="d.style"
        role="separator"
        :aria-orientation="d.dir === 'row' ? 'vertical' : 'horizontal'"
        aria-label="Resize"
        @pointerdown="grab($event, k)"
        @pointermove="move"
        @pointerup="release"
        @pointercancel="release"
      ></div>
      <div v-for="p in panes" :key="p.tab" class="pane" :data-page="p.tab" :style="p.style">
        <CommandBox v-if="box(p)" />
        <div v-else-if="blank(p)" v-shell v-background class="blank" @pointerdown="send({ t: 'activateTab', id: p.tab })"><NewTabSections :tab="p.tab" /></div>
        <div v-else v-page="p.tab" class="page-view"></div>
        <PageNotice v-if="p.page.notice" v-shell :tab="p.page" />
        <span v-if="panes.length > 1 && p.tab === state.active" class="ring"></span>
        <div v-if="panes.length > 1" v-split-handle="p.tab"></div>
      </div>
      <div class="over" :style="here">
        <FindBar />
        <PageDialog />
        <InstallApp :tab="state.active" />
      </div>
      <OpenFolderAsk />
      <Leaving />
      <UpdateNotice v-if="!state.webApp" />
    </div>
  </div>
</template>

<style scoped>
/* The last run's crash notice is a strip of its own above the page, which it pushes down,
   so it covers nothing of the page. Under it the page is a plain rectangle: a hole in the
   shell with nothing painted on it. The update bubble is placed against the stage, so it
   sits in the page's corner in either layout. The stage is a layer of its own: what lies
   over the page (a notice, the find bar, a page's dialog) stays under the shell's bars and
   the menus and panels they open (design-system.md, Layers). */
.main {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  min-height: 0;
}

.stage {
  position: relative;
  isolation: isolate;
  flex: 1;
  min-width: 0;
  min-height: 0;
}

.pane,
.over,
.gap {
  position: absolute;
}

.page-view,
.blank {
  height: 100%;
}

/* A new tab in a split that isn't the active one: a press makes it so. */
.blank {
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding-top: max(48px, 16vh);
  box-sizing: border-box;
  overflow-y: auto;
  background: var(--surface);
}

.gap {
  background: var(--frame);
}

.gap.row {
  cursor: col-resize;
}

.gap.column {
  cursor: row-resize;
}

/* The active page of a split: the accent just inside its edges, over the page. */
.ring {
  position: absolute;
  inset: 0;
  box-shadow: inset 0 0 0 2px var(--accent);
  pointer-events: none;
}

/* Only a place: a press anywhere but on what lies in it is the page's. */
.over {
  pointer-events: none;
}

.over > * {
  pointer-events: auto;
}

</style>
