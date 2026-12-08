<script setup>
import { computed, ref, watch } from 'vue';
import { activeTab, state } from '@/sdk/vue.js';
import { saveOfferFor } from '@/sdk/passwords.js';
import PasswordSavePanel from '@/ui/PasswordSavePanel.vue';

// The offer to save a password just signed in with, for the tab shown (docs/password-
// autofill.md): a key among the prompt line's tools, whose panel opens as the offer comes,
// over the line, as this shell's lists open. Escape or a press outside closes the panel;
// the key brings it back, until the offer is answered. It is drawn on the body, out of the
// line's form.
const offer = computed(() => saveOfferFor(state, activeTab.value?.id));
const open = ref(false);
const key = ref(null);
const at = ref({ left: 0, bottom: 0 });
watch(
  () => offer.value?.id,
  (id) => (open.value = !!id),
  { immediate: true },
);
// Over the key, at its left edge, 8px inside the window.
watch([open, key], () => {
  if (!open.value || !key.value) return;
  const r = key.value.getBoundingClientRect();
  at.value = { left: Math.max(8, Math.min(r.left, window.innerWidth - 340 - 8)), bottom: window.innerHeight - r.top + 8 };
});
</script>

<template>
  <button
    v-if="offer"
    ref="key"
    type="button"
    class="tool save"
    :class="{ open }"
    data-password-key
    :aria-label="offer.update ? 'Update password' : 'Save password'"
    :title="offer.update ? 'Update password' : 'Save password'"
    :aria-expanded="open"
    @mousedown.prevent
    @click="open = !open"
  >
    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <circle cx="3.75" cy="8.25" r="2.5" />
      <path d="M5.5 6.5 10.5 1.5M8.5 3.5l1.25 1.25" />
    </svg>
  </button>
  <Teleport to="body">
    <PasswordSavePanel v-if="offer && open" :key="offer.id" v-shell class="tm-save" :style="{ left: at.left + 'px', bottom: at.bottom + 'px' }" :offer="offer" @close="open = false" />
  </Teleport>
</template>

<style>
/* Square, as the rest of this shell, with the shadow its floating lists have. */
.tm-save.ui-password-save {
  position: fixed;
  z-index: 40;
  border-radius: 0;
  font-family: ui-monospace, 'SF Mono', Menlo, monospace;
}

.tm-save .text-field,
.tm-save .text-button {
  border-radius: 0;
}
</style>

<style scoped>
/* As the line's other tools, in the accent while an offer waits. */
.tool {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: none;
  color: var(--accent);
  cursor: pointer;
}

.tool:hover,
.tool.open {
  background: var(--accent-tint);
}

.tool:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}
</style>
