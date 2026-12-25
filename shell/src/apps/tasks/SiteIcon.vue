<script setup>
import { computed } from 'vue';
import { tileOf } from '@/ui/leaving.js';
import { useTints } from '@/ui/useTints.js';

// A tab's icon, or its site's letter, grey while the tab sleeps, as in the tab list.
const props = defineProps({ tab: Object });
const tints = useTints();
const tile = computed(() => (tints.value, tileOf({ name: props.tab.title, note: props.tab.site })));
</script>

<template>
  <img v-if="tab.icon" class="site-icon" :class="{ 'tab-asleep': tab.asleep }" :src="tab.icon" alt="" width="16" height="16" />
  <span v-else class="site-icon tile" :class="{ 'tab-asleep': tab.asleep }" aria-hidden="true" :style="tile.style">{{ tile.letter }}</span>
</template>
