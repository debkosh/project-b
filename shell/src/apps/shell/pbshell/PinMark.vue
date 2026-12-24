<script setup>
import { computed } from 'vue';
import SiteMark from './SiteMark.vue';

// A pin's icon, with its tab when that is open: the tab's, else the one the pin keeps while
// the tab is at its address, else its site's letter on its tile, as a bookmark's. It is
// 16px square whichever it is, so nothing moves as an icon arrives.
const props = defineProps({ pin: Object, tab: Object });
const icon = computed(() => props.tab?.favicon || ((!props.tab || props.tab.url === props.pin.url) && props.pin.favicon));
</script>

<template>
  <img v-if="icon" class="pin-mark" :src="icon" alt="" width="16" height="16" />
  <SiteMark v-else :url="pin.url" on="bar" />
</template>

<style scoped>
.pin-mark {
  flex: none;
  display: block;
  object-fit: contain;
}
</style>
