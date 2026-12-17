<script setup>
import { computed, nextTick, onUnmounted, ref, watch } from 'vue';
import { pushEscape } from '@/ui/escape.js';
// The design system's dialog styles: .ui-dialog, its title and its buttons.
import '@/ui/Dialog.vue';
import { letterIcon } from '@/ui/letterIcon.js';
import { siteName } from '@/names.js';
import { focusPage, send, state } from '@/sdk/vue.js';
import { answerInstall } from '@/sdk/webapps.js';
import { phone } from '@/phone.js';

// Go's question before the page of a tab is installed as an app (docs/web-apps.md): the
// design system's dialog over that page, with the app's icon, its name to keep or change, and
// the site, with the workspace where there is more than one. Install waits for the icon; one that
// can't be had is drawn from the name in the field. The caller mounts it in the box that holds
// the page of tab.
const props = defineProps({ tab: Number });

const ask = computed(() => (state.installApp?.tab === props.tab ? state.installApp : null));
const where = computed(() => {
  const w = state.workspaces.length > 1 && state.workspaces.find((x) => x.id === ask.value.workspace);
  return siteName(ask.value.site) + (w ? ` · ${w.name}` : '');
});
const name = ref('');
const field = ref(null);
const close = ref(null);
const icon = computed(() => {
  const a = ask.value;
  return a?.drawn ? letterIcon(name.value || a.name, a.theme, state.tones.light['--accent']) : a?.icon || '';
});
// On a wide Android window the icon goes on the Home screen.
const title = computed(() => (ask.value.refused ? `Couldn’t install ${ask.value.name}` : phone ? `Add ${ask.value.name} to Home screen?` : `Install ${ask.value.name}?`));
const ready = computed(() => icon.value !== '' && name.value.trim() !== '');
let pop = null;

watch(
  () => ask.value !== null,
  async (on) => {
    pop?.();
    pop = null;
    if (!on) return;
    name.value = ask.value.name;
    pop = pushEscape(() => answer(false));
    send({ t: 'focusShell' });
    await nextTick();
    (field.value ?? close.value)?.focus();
    field.value?.select();
  },
  { immediate: true },
);
onUnmounted(() => pop?.());

function answer(yes) {
  if (yes && !ready.value) return;
  answerInstall(yes, name.value.trim(), yes && ask.value.drawn ? icon.value : '');
  if (!yes) focusPage();
}
</script>

<template>
  <div v-if="ask" v-shell class="install-app">
    <div v-if="ask.refused" class="ui-dialog card" role="alertdialog" aria-modal="true" :aria-label="title">
      <h2 class="ui-dialog-title">{{ title }}</h2>
      <p class="refused">This desktop wouldn’t add it to your apps. You can keep using it in this tab.</p>
      <div class="ui-dialog-buttons">
        <button ref="close" type="button" class="text-button primary" @click="answer(false)">Close</button>
      </div>
    </div>
    <div v-else class="ui-dialog card" role="dialog" aria-modal="true" :aria-label="title">
      <h2 class="ui-dialog-title">{{ title }}</h2>
      <div class="what">
        <img v-if="icon" class="icon" :src="icon" alt="" />
        <span v-else class="icon empty"></span>
        <div class="named">
          <label for="pb-install-name">Name</label>
          <input id="pb-install-name" ref="field" v-model="name" class="text-field" type="text" spellcheck="false" @keydown.enter.prevent="answer(true)" />
          <p class="where">{{ where }}</p>
        </div>
      </div>
      <div class="ui-dialog-buttons">
        <button type="button" class="text-button" @click="answer(false)">Cancel</button>
        <button type="button" class="text-button primary" :disabled="!ready" @click="answer(true)">{{ phone ? 'Add' : 'Install' }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* Over the page's place, as a page's own dialog is (PageDialog.vue). */
.install-app {
  position: absolute;
  inset: 0;
  z-index: 5;
  display: grid;
  place-items: start center;
  padding-top: 64px;
  background: color-mix(in srgb, var(--bar) 70%, transparent);
}

.card {
  display: block;
}

.what {
  display: flex;
  align-items: center;
  gap: 12px;
}

.icon {
  flex: none;
  width: 48px;
  height: 48px;
  border-radius: 10px;
  object-fit: contain;
}

/* The icon's place until it has come. */
.icon.empty {
  background: var(--accent-tint);
}

.named {
  flex: 1;
  min-width: 0;
  font-size: calc(13rem / 16);
}

.named label,
.where {
  display: block;
  margin: 0;
  color: var(--muted);
  font-size: calc(12rem / 16);
  line-height: 1.4;
}

.named .text-field {
  width: 100%;
  margin: 4px 0;
  box-sizing: border-box;
}

.where {
  overflow-wrap: anywhere;
}

.refused {
  margin: 0;
  font-size: calc(13rem / 16);
  line-height: 1.5;
}

.card .ui-dialog-buttons {
  margin-top: 16px;
}
</style>
