<script setup>
import { onMounted, onUnmounted, ref } from 'vue';
import { dismissPartly, isTyping, partlyDetails } from '@/sdk/extensions.js';
import { takeKeyboard } from '@/sdk/keyboard.js';
import Dialog from '@/ui/Dialog.vue';

// An extension just added whose background couldn't start, said once, over the page, and not
// to someone typing: Settings' row says it too. partly is the shell SDK's
// state.extensions.partly, and focusPage the shell's.
const props = defineProps({ partly: Object, focusPage: Function });
const typing = isTyping();
if (typing) dismissPartly();
const ok = ref(null);
onMounted(() => ok.value && takeKeyboard(ok.value));
onUnmounted(() => typing || props.focusPage());
</script>

<template>
  <Dialog v-if="!typing" :title="`Added &quot;${partly.name}&quot;`" @close="dismissPartly()">
    <p>It doesn't fully work in Project B yet.</p>
    <template #buttons>
      <button type="button" class="text-button" @click="partlyDetails(partly.id)">Details</button>
      <button ref="ok" type="button" class="text-button primary" @click="dismissPartly()">OK</button>
    </template>
  </Dialog>
</template>
