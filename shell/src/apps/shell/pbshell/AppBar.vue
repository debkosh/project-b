<script setup>
import { computed } from 'vue';
import { hostName } from '@/names.js';
import { activeTab, state } from '@/sdk/vue.js';
import { siteMark } from '@/sdk/sites.js';
import { webAppReturn } from '@/sdk/webapps.js';

// The slim bar over an installed app's page on Android while it shows another site, as the
// phone shell's AppBar.svelte: that site's host, and a close that goes back to the app.
const host = computed(() => {
  try {
    return hostName(activeTab.value.url);
  } catch {
    return activeTab.value.url;
  }
});
const mark = computed(() => siteMark(activeTab.value));
</script>

<template>
  <header v-shell class="app-bar">
    <button type="button" :aria-label="`Back to ${state.webApp.name}`" @click="webAppReturn">
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="M7 7l10 10M17 7L7 17"/></svg>
    </button>
    <span v-if="mark" class="mark">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 4l8.5 15h-17zM12 10v4M12 16.8h.01"/></svg>{{ mark }}</span>
    <!-- Cut at its start: the end of a host is whose it is. -->
    <span class="host"><bdi>{{ host }}</bdi></span>
  </header>
</template>

<style scoped>
.app-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
  height: 48px;
  padding-right: 16px;
  background: var(--bar);
  border-bottom: 1px solid var(--line);
  color: var(--text);
  font-size: calc(15rem / 16);
}

button {
  flex: none;
  display: grid;
  place-items: center;
  width: 48px;
  height: 48px;
  padding: 0;
  border: 0;
  background: none;
  color: inherit;
}

.mark {
  flex: none;
  display: flex;
  align-items: center;
  gap: 4px;
  color: var(--danger);
}

.host {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  direction: rtl;
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
