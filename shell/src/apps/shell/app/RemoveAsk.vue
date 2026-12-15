<script setup>
import { nextTick, onMounted, onUnmounted, ref } from 'vue';
import { pushEscape } from '@/ui/escape.js';
// The design system's dialog styles: .ui-dialog, its title and its buttons.
import '@/ui/Dialog.vue';
import { siteName } from '@/names.js';
import { focusPage, send } from '@/sdk/vue.js';
import { removeWebApp } from '@/sdk/webapps.js';

// The question before an app is removed from its own window, over its page. Cancel has the
// keyboard, as what it asks about goes.
defineProps({ name: String, site: String });
const emit = defineEmits(['close']);

const cancel = ref(null);
let pop = null;
onMounted(async () => {
  pop = pushEscape(stay);
  send({ t: 'focusShell' });
  await nextTick();
  cancel.value?.focus();
});
onUnmounted(() => pop());

function stay() {
  emit('close');
  focusPage();
}
</script>

<template>
  <div v-shell class="remove-ask">
    <div class="ui-dialog card" role="alertdialog" aria-modal="true" :aria-label="`Remove ${name}?`">
      <h2 class="ui-dialog-title">Remove {{ name }}?</h2>
      <p class="words">You stay signed in to {{ siteName(site) }}.</p>
      <div class="ui-dialog-buttons">
        <button ref="cancel" type="button" class="text-button" @click="stay">Cancel</button>
        <button type="button" class="text-button danger" @click="removeWebApp">Remove</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* Over the page's place, as a page's own dialog is (PageDialog.vue). */
.remove-ask {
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
  color: var(--muted);
  font-size: calc(13rem / 16);
  line-height: 1.4;
}

.card .ui-dialog-buttons {
  margin-top: 16px;
}
</style>
