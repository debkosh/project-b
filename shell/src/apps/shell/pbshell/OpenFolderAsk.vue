<script setup>
import { nextTick, onUnmounted, ref, watch } from 'vue';
import { pushEscape } from '@/ui/escape.js';
// The design system's dialog styles: .ui-dialog, its title and its buttons.
import '@/ui/Dialog.vue';
import { answerOpenFolder, send, state } from '@/sdk/vue.js';

// Go's question before a big folder's Open all (docs/bookmark-folders.md, Open all): the
// design system's dialog over the page's place, in Go's words, with Cancel and Go's Open
// all. Go asks each time anew, so the one shown is the last asked and not yet answered.
// Escape is Cancel.
const ask = ref(null);
const yes = ref(null);
let pop = null;

watch(
  () => state.openFolderAsk,
  async (asked) => {
    pop?.();
    pop = null;
    ask.value = asked;
    if (!asked) return;
    pop = pushEscape(() => answer(false));
    send({ t: 'focusShell' });
    await nextTick();
    yes.value?.focus();
  },
);

onUnmounted(() => pop?.());

function answer(open) {
  const asked = ask.value;
  if (!asked) return;
  pop?.();
  pop = null;
  ask.value = null;
  answerOpenFolder(asked, open);
}
</script>

<template>
  <div v-if="ask" v-shell class="open-folder-ask">
    <div :key="ask.id" class="ui-dialog card" role="alertdialog" aria-modal="true" :aria-label="ask.title">
      <h2 class="ui-dialog-title">{{ ask.title }}</h2>
      <p class="words">{{ ask.line }}</p>
      <div class="ui-dialog-buttons">
        <button type="button" class="text-button" @click="answer(false)">Cancel</button>
        <button ref="yes" type="button" class="text-button primary" @click="answer(true)">{{ ask.yes }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* Over the page's place, as a page's own dialog is (PageDialog.vue): the shell's while it
   waits, the page fading toward the bar's colour. */
.open-folder-ask {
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

.words {
  margin: 0;
}

.card .ui-dialog-buttons {
  margin-top: 16px;
}
</style>
