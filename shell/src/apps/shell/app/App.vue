<script setup>
import { computed, ref, watch } from 'vue';
import Bar from './Bar.vue';
import RemoveAsk from './RemoveAsk.vue';
import Leaving from '@/ui/Leaving.vue';
import PageDialog from '@/ui/PageDialog.vue';
import PageMenu from '@/ui/PageMenu.vue';
import PageNotice from '@/ui/PageNotice.vue';
import PasswordOffer from '@/ui/PasswordOffer.vue';
import PasswordSavePanel from '@/ui/PasswordSavePanel.vue';
import PermissionPrompt from '@/ui/PermissionPrompt.vue';
import { activeTab, setFrame, state } from '@/sdk/vue.js';
import { saveOfferFor } from '@/sdk/passwords.js';
import { promptFor } from '@/sdk/sites.js';

// The window of a site installed as an app (docs/web-apps.md), the same whichever shell the
// profile uses: a bar with the app's name over its page, and nothing of the browser's but what
// the page itself needs answered. It speaks to Go as a shell does, and its window has the one
// tab. Until Go's snapshot is in, the window shows its own colour and no name of ours, as the
// app is what is opening. The bar reaches the window's edges, so it asks for no band.
setFrame(0);

const pageFull = computed(() => state.pageFullScreen !== 0 && state.pageFullScreen === state.active);
const prompt = computed(() => promptFor(state, state.active));
// The offer to save a password opens by itself; closed unanswered, it is gone here, as there
// is no key in an address field to wait at.
const offer = computed(() => saveOfferFor(state, state.active));
const closed = ref(0);
const removing = ref(false);
watch(() => state.active, () => (removing.value = false));
</script>

<template>
  <div v-if="state.loaded && state.webApp" class="app">
    <Bar v-show="!pageFull" @remove="removing = true" />
    <div class="stage">
      <div v-page="state.active" class="page"></div>
      <PageNotice v-if="activeTab.notice" v-shell :tab="activeTab" />
      <PermissionPrompt v-if="prompt" :key="prompt.id" v-shell class="ask" :prompt="prompt" />
      <PasswordSavePanel v-else-if="offer && offer.id !== closed" :key="offer.id" v-shell class="ask end" :offer="offer" @close="closed = offer.id" />
      <PageDialog />
      <Leaving />
      <RemoveAsk v-if="removing" :name="state.webApp.name" :site="state.webApp.site" @close="removing = false" />
    </div>
    <PasswordOffer />
    <PageMenu />
  </div>
</template>

<style scoped>
.app {
  display: flex;
  flex-direction: column;
  height: 100%;
  overflow: hidden;
}

/* A layer of its own: what lies over the page stays under the bar and its menu
   (design-system.md, Layers). */
.stage {
  position: relative;
  isolation: isolate;
  flex: 1;
  min-height: 0;
}

.page {
  height: 100%;
}

.ask {
  position: absolute;
  top: 8px;
  left: 8px;
  z-index: 3;
}

.ask.end {
  left: auto;
  right: 8px;
}
</style>
