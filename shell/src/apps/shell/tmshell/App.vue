<script setup>
import { computed, watchEffect } from 'vue';
import PaneTree from './PaneTree.vue';
import MenuBar from '@/ui/MenuBar.vue';
import PageMenu from '@/ui/PageMenu.vue';
import PasswordOffer from '@/ui/PasswordOffer.vue';
import { findBar } from '@/ui/find.js';
import PromptLine from './PromptLine.vue';
import TopStrip from './TopStrip.vue';
import { connect, send, setFrame, state } from '@/sdk/vue.js';
import { focusToward, follow, load, resizeToward, shown, split, zoom, zoomed } from './panes.js';
import { prompt } from './prompt.js';
import { newTabSuggestions } from '@/ui/newTab.js';

// A terminal's window: a strip of windows on top, the shown window's panes in the body, and
// a prompt line at the foot that is the active pane's address bar, inside the window's
// 4px band. A page in full screen has the whole window: no band, no strip, no line, no
// other pane; each part is hidden rather than taken away, so it keeps what it holds.
const pageFull = computed(() => state.pageFullScreen !== 0 && state.pageFullScreen === state.active);
watchEffect(() => setFrame(pageFull.value ? 0 : 4));

// Its own actions, as the registry lists them, which Go sends while this shell is on: the
// splits, as the panes' buttons do; moving to the pane beside, by Ctrl+Cmd and an arrow;
// moving a divider, with Shift too; and zooming the active pane.
const actions = {
  'tmshell.splitRight': () => split(state.active, 'row'),
  'tmshell.splitDown': () => split(state.active, 'column'),
  'tmshell.focusLeft': () => focusToward('left'),
  'tmshell.focusRight': () => focusToward('right'),
  'tmshell.focusUp': () => focusToward('up'),
  'tmshell.focusDown': () => focusToward('down'),
  'tmshell.resizeLeft': () => resizeToward('left'),
  'tmshell.resizeRight': () => resizeToward('right'),
  'tmshell.resizeUp': () => resizeToward('up'),
  'tmshell.resizeDown': () => resizeToward('down'),
  'tmshell.zoom': () => zoom(),
};

connect({
  snapshot: () => load(state.data),
  tabs: follow,
  suggestions: (m) => {
    prompt.suggestions(m.id, m.items || []);
    newTabSuggestions(m);
  },
  focusAddressBar: () => prompt.focus(),
  focusFind: () => findBar.focus(),
  action: (m) => actions[m.id](),
});
</script>

<!-- The frame's bands are painted as the window paints them, and nothing is painted under
     the panes, so their pages show through. Until Go's snapshot is in, the shell knows
     nothing of the window: its splash is the window's own colour, which the engine paints
     under the shell, and the app's name. When the data comes the UI is made, and the two
     cross-fade. -->
<template>
  <div class="splash" :aria-busy="!state.loaded">Project B</div>
  <div v-if="state.loaded" class="app">
    <MenuBar :hidden="pageFull" />
    <div v-show="!pageFull" v-drag class="band ui-behind across top"></div>
    <div class="middle">
      <div v-show="!pageFull" class="band ui-behind side"></div>
      <div class="inner">
        <TopStrip v-show="!pageFull" />
        <div class="body">
          <div v-if="pageFull" v-page="state.active" class="full"></div>
          <PaneTree v-else-if="shown" :node="zoomed ? { tab: zoomed } : shown" />
        </div>
        <PromptLine v-show="!pageFull" />
      </div>
      <div v-show="!pageFull" class="band ui-behind side"></div>
    </div>
    <div v-show="!pageFull" class="band ui-behind across"></div>
    <PageMenu />
    <!-- The saved logins Go offers at a page's field, under it: in this shell's ink, square,
         its rows as its other lists', without the key. -->
    <PasswordOffer class="tm-offer" />
  </div>
</template>

<style>
.app {
  position: relative;
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
  font-family: ui-monospace, 'SF Mono', Menlo, monospace;
  font-size: 12px;
  line-height: 16px;
  transition: opacity var(--motion) var(--ease);
}

/* A notice's answers are this shell's size, and grow as its words do. */
.app .ui-notice-actions .text-button {
  font-size: calc(12 * var(--capped-rem) / 16);
}

/* The UI fades in as it is made, as the splash fades out. */
@starting-style {
  .app {
    opacity: 0;
  }
}

/* The splash is only a picture, so a press goes through it to the UI while it fades; then
   it goes. In the terminal's own type. */
.splash {
  position: fixed;
  inset: 0;
  display: grid;
  place-items: center;
  font: 500 15px/1 ui-monospace, 'SF Mono', Menlo, monospace;
  letter-spacing: 0.02em;
  color: rgb(255 255 255 / 0.85);
  user-select: none;
  pointer-events: none;
  transition: opacity var(--motion) var(--ease), display var(--motion) allow-discrete;
}

.splash[aria-busy='false'] {
  display: none;
  opacity: 0;
}

.band {
  flex: none;
  background: var(--frame);
}

.band.across {
  height: var(--frame-width);
}

/* None under a kept menu bar, which is the window's top then (ui/MenuBar.vue). */
.band.across.top {
  height: var(--top-band, var(--frame-width));
}

.band.side {
  width: var(--frame-width);
}

.full {
  flex: 1;
}

.middle {
  display: flex;
  flex: 1;
  min-height: 0;
}

.inner {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
}

.body {
  display: flex;
  flex: 1;
  min-height: 0;
}

/* A word button, hairline and square-cornered as the strip's chips are. */

/* The saved passwords list, as this shell's other lists: square, 24px rows in the line's
   monospace, the current one tinted, and no key. */
.tm-offer.password-offer,
.tm-offer.password-offer .ui-menu-item {
  border-radius: 0;
}

.tm-offer.password-offer {
  padding: 4px 0;
  font-family: ui-monospace, 'SF Mono', Menlo, monospace;
}

.tm-offer.password-offer .login,
.tm-offer.password-offer .made {
  min-height: 24px;
  padding-top: 2px;
  padding-bottom: 2px;
}

.tm-offer.password-offer .login {
  grid-template-columns: minmax(0, 1fr) auto;
}

.tm-offer.password-offer .login .key {
  display: none;
}

.tm-offer.password-offer .for {
  grid-column: 1 / 3;
}
</style>
