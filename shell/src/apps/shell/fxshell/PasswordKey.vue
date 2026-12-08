<script setup>
import { computed, ref, watch } from 'vue';
import { activeTab, state } from '@/sdk/vue.js';
import { saveOfferFor } from '@/sdk/passwords.js';
import { savedBadge, savedHere, savedWord } from '@/sdk/sitePasswords.js';
import PasswordSavePanel from '@/ui/PasswordSavePanel.vue';
import SitePasswordsPanel from '@/ui/SitePasswordsPanel.vue';

// The key in the address field (docs/password-autofill.md), for the tab shown. While an
// offer to save a password just signed in with waits, it is in the accent and its panel opens
// as the offer comes; Escape or a press outside closes the panel, and the key brings it back
// until the offer is answered. Otherwise, while the site has saved logins, it carries their
// count and opens the site's saved passwords. Either panel hangs under it, at the field's
// end. The field is a form, so a panel, a form of its own or with one, is drawn on the body.
// The count, as Standard's key, waits while the address is being edited (editing).
const props = defineProps({ editing: Boolean });
const offer = computed(() => saveOfferFor(state, activeTab.value?.id));
const saved = computed(() => savedHere(state, activeTab.value?.id, offer.value));
const savedOpen = ref(false);
watch(() => state.active, () => (savedOpen.value = false));
watch(saved, (n) => n || (savedOpen.value = false));
const open = ref(false);
const key = ref(null);
const at = ref({ left: 0, top: 0 });
watch(
  () => offer.value?.id,
  (id) => (open.value = !!id),
  { immediate: true },
);
// Under the key, its right edge at the key's, 8px inside the window.
watch([open, savedOpen, key], () => {
  if (!(open.value || savedOpen.value) || !key.value) return;
  const r = key.value.getBoundingClientRect();
  at.value = { left: Math.max(8, Math.min(r.right - 340, window.innerWidth - 340 - 8)), top: r.bottom + 10 };
});
</script>

<template>
  <button
    v-if="offer"
    ref="key"
    type="button"
    class="key"
    :class="{ open }"
    data-password-key
    :aria-label="offer.update ? 'Update password' : 'Save password'"
    :title="offer.update ? 'Update password' : 'Save password'"
    :aria-expanded="open"
    @mousedown.prevent
    @click="open = !open"
  >
    <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <circle cx="5.25" cy="10.75" r="3.25" />
      <path d="M7.6 8.4 13.75 2.25M11 5l1.75 1.75M13 3l1.5 1.5" />
    </svg>
  </button>
  <button
    v-else-if="saved && !props.editing"
    ref="key"
    type="button"
    class="key counted"
    :class="{ open: savedOpen }"
    data-site-passwords-key
    :aria-label="savedWord(saved)"
    :title="savedWord(saved)"
    :aria-expanded="savedOpen"
    @mousedown.prevent
    @click="savedOpen = !savedOpen"
  >
    <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <circle cx="5.25" cy="10.75" r="3.25" />
      <path d="M7.6 8.4 13.75 2.25M11 5l1.75 1.75M13 3l1.5 1.5" />
    </svg>
    <span class="ui-site-passwords-badge" aria-hidden="true">{{ savedBadge(saved) }}</span>
  </button>
  <Teleport to="body">
    <SitePasswordsPanel v-if="!offer && saved && savedOpen" :key="activeTab.id" v-shell class="fx-save" :style="{ left: at.left + 'px', top: at.top + 'px' }" :tab="activeTab" @close="savedOpen = false" />
    <PasswordSavePanel v-if="offer && open" :key="offer.id" v-shell class="fx-save" :style="{ left: at.left + 'px', top: at.top + 'px' }" :offer="offer" @close="open = false" />
  </Teleport>
</template>

<style scoped>
/* As the site button: 24px, radius 4, the accent while an offer waits. */
.key {
  flex: none;
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  margin-right: 4px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: none;
  color: var(--accent);
  cursor: pointer;
}

/* The site's count, as the address field's other buttons are. */
.key.counted {
  position: relative;
  color: var(--muted);
}

.key:hover,
.key.open {
  background: var(--accent-tint);
}

.key:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}
</style>

<style>
.fx-save {
  position: fixed;
  z-index: 40;
}
</style>
