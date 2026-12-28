<script setup>
import { computed, ref, watch } from 'vue';
import { activeTab, state } from '@/sdk/vue.js';
import { saveOfferFor } from '@/sdk/passwords.js';
import { savedHere, savedWord } from '@/sdk/sitePasswords.js';
import PasswordSavePanel from '@/ui/PasswordSavePanel.vue';
import SitePasswordsPanel from '@/ui/SitePasswordsPanel.vue';

// A key among the prompt line's tools, for the tab shown (docs/password-autofill.md). While
// an offer to save a password just signed in with waits, it is in the accent and its panel
// opens as the offer comes; Escape or a press outside closes the panel, and the key brings it
// back until the offer is answered. Otherwise, while the site has saved logins, it says how
// many beside the key and opens the site's saved passwords. Either panel opens over the line,
// as this shell's lists open, drawn on the body, out of the line's form.
const offer = computed(() => saveOfferFor(state, activeTab.value?.id));
const saved = computed(() => savedHere(state, activeTab.value?.id, offer.value));
const savedOpen = ref(false);
watch(() => state.active, () => (savedOpen.value = false));
watch(saved, (n) => n || (savedOpen.value = false));
const open = ref(false);
const key = ref(null);
const at = ref({ left: 0, bottom: 0 });
watch(
  () => offer.value?.id,
  (id) => (open.value = !!id),
  { immediate: true },
);
// Over the key, at its left edge, 8px inside the window.
watch([open, savedOpen, key], () => {
  if (!(open.value || savedOpen.value) || !key.value) return;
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
  <button
    v-else-if="saved"
    ref="key"
    type="button"
    class="tool counted"
    :class="{ open: savedOpen }"
    data-site-passwords-key
    :aria-label="savedWord(saved)"
    :title="savedWord(saved)"
    :aria-expanded="savedOpen"
    @mousedown.prevent
    @click="savedOpen = !savedOpen"
  >
    <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <circle cx="3.75" cy="8.25" r="2.5" />
      <path d="M5.5 6.5 10.5 1.5M8.5 3.5l1.25 1.25" />
    </svg>
    <span aria-hidden="true">{{ saved > 9 ? '9+' : saved }}</span>
  </button>
  <Teleport to="body">
    <SitePasswordsPanel v-if="!offer && saved && savedOpen" :key="activeTab.id" v-shell class="tm-save ui-hang ui-hang-up" :style="{ left: at.left + 'px', bottom: at.bottom + 'px' }" :tab="activeTab" @close="savedOpen = false" />
    <PasswordSavePanel v-if="offer && open" :key="offer.id" v-shell class="tm-save ui-hang ui-hang-up" :style="{ left: at.left + 'px', bottom: at.bottom + 'px' }" :offer="offer" @close="open = false" />
  </Teleport>
</template>

<style>
/* Square, as the rest of this shell, with the shadow its floating lists have. */
.tm-save.ui-password-save,
.tm-save.ui-site-passwords {
  z-index: 40;
  border-radius: 0;
  font-family: ui-monospace, 'SF Mono', Menlo, monospace;
}

.tm-save .text-field,
.tm-save .text-button,
.tm-save .icon-button,
.tm-save .ui-site-passwords-edit {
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

/* The site's count: the key and how many, in the line's own words. */
.tool.counted {
  gap: 3px;
  width: auto;
  padding: 0 4px;
  color: var(--muted);
  font: 11px ui-monospace, 'SF Mono', Menlo, monospace;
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
