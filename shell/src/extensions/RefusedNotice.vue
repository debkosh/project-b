<script setup>
import { onMounted, onUnmounted } from 'vue';
import { dismissRefused } from '@/sdk/extensions.js';
import { takeKeyboard } from '@/sdk/keyboard.js';
import Dialog from '@/ui/Dialog.vue';

// An extension a store's page began to install that wasn't, and why, over the page until the
// person has read it. refused is the shell SDK's state.extensions.refused, and focusPage the
// shell's.
const props = defineProps({ refused: Object, focusPage: Function });
onMounted(takeKeyboard);
onUnmounted(() => props.focusPage());
</script>

<template>
  <Dialog :title="`Couldn't add &quot;${refused.name}&quot;`" @close="dismissRefused()">
    <p>{{ refused.why }}</p>
    <template #buttons>
      <button type="button" class="text-button primary" @click="dismissRefused()">OK</button>
    </template>
  </Dialog>
</template>
