<script setup>
import { computed, nextTick, onUnmounted, ref, watch } from 'vue';
import { pushEscape } from '@/ui/escape.js';
import { OVER_ALL } from '@/ui/top.js';
// The design system's dialog styles: .ui-dialog, its title and its buttons.
import '@/ui/Dialog.vue';
import LeavingLists from '@/ui/LeavingLists.vue';
import { keepsKeyboard, leavingAnswer } from '@/ui/leaving.js';
import { focusPage, send, state } from '@/sdk/vue.js';

// Go's one question before this window's pages close together, or the app ends
// (docs/leave-site.md): what would be lost, Stay, which has the keyboard, and what was asked
// for. Escape and a press outside are Stay. The caller mounts it once, over the page's place.
const question = computed(() => state.leaving);
const card = ref(null);
const stay = ref(null);
let pop = null;
let release = null;

watch(
  () => question.value?.id,
  async (id) => {
    pop?.();
    pop = null;
    release?.();
    release = null;
    if (!id) return;
    pop = pushEscape(() => answer(false), OVER_ALL);
    send({ t: 'focusShell' });
    await nextTick();
    if (!stay.value) return;
    stay.value.focus();
    release = keepsKeyboard(card.value, stay.value);
  },
  { immediate: true },
);
onUnmounted(() => {
  pop?.();
  release?.();
});

function answer(leave) {
  if (!question.value) return;
  send(leavingAnswer(question.value, leave));
  if (leave) return;
  const wanted = release?.();
  if (wanted) wanted.focus();
  else focusPage();
}

// Tab goes round the two buttons.
function trap(e) {
  const all = [...card.value.querySelectorAll('button')];
  e.preventDefault();
  all[(all.indexOf(document.activeElement) + 1) % all.length].focus();
}
</script>

<template>
  <div v-if="question" v-shell class="leaving" @click.self="answer(false)">
    <div :key="question.id" ref="card" class="ui-dialog card" role="alertdialog" aria-modal="true" :aria-label="question.title" aria-describedby="pb-leaving" @keydown.tab="trap">
      <h2 class="ui-dialog-title">{{ question.title }}</h2>
      <div id="pb-leaving"><LeavingLists :lists="question.lists" /></div>
      <div class="ui-dialog-buttons">
        <button ref="stay" type="button" class="text-button stay" @click="answer(false)">{{ question.stay }}</button>
        <button type="button" class="text-button primary" @click="answer(true)">{{ question.leave }}</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* Over the page's place, as a page's own dialog is (PageDialog.vue), and over one that waits
   there: it is about the whole window. */
.leaving {
  position: absolute;
  inset: 0;
  z-index: 6;
  display: grid;
  place-items: start center;
  grid-template-columns: minmax(0, 1fr);
  padding-top: 64px;
  background: var(--leaving-scrim, color-mix(in srgb, var(--bar) 70%, transparent));
}

.card {
  display: block;
  border-radius: var(--leaving-radius, 8px);
  box-shadow: var(--leaving-shadow, var(--shadow-float));
}

/* Return means Stay, so its ring shows however the question came, a press included. */
.stay:focus {
  outline: none;
  box-shadow: var(--focus-ring);
}

.card .ui-dialog-buttons {
  margin-top: 16px;
}
</style>
