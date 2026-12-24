<script setup>
import { onMounted, onUnmounted, ref } from 'vue';
import { askRemove, dismissMarked, isTyping, keepOff, laterMarked, markWords, turnOnAnyway } from '@/sdk/extensions.js';
import { takeKeyboard } from '@/sdk/keyboard.js';
import { vQuestion } from '@/sdk/question.js';
import Dialog from '@/ui/Dialog.vue';

// The question about an extension that is off as the store took it down, or warns of it. marked
// is the shell SDK's state.extensions.marked, and focusPage the shell's. One nobody asked for
// waits while someone types. The way to turn it on is there only where Go says, and is the
// quietest answer.
const props = defineProps({ marked: Object, focusPage: Function });
const later = props.marked.unasked && isTyping();
if (later) laterMarked();
const keep = ref(null);
onMounted(() => keep.value && takeKeyboard(keep.value));
onUnmounted(() => later || props.focusPage());
</script>

<template>
  <Dialog v-if="!later" v-question="{ key: marked.id }" :title="`&quot;${marked.name}&quot; was turned off`" @close="dismissMarked()">
    <p>{{ markWords(marked) }}</p>
    <template #buttons>
      <button v-if="marked.anyway" type="button" class="text-button quiet pbx-anyway" @click="turnOnAnyway()">Turn on anyway</button>
      <button type="button" class="text-button" @click="askRemove()">Remove</button>
      <button ref="keep" type="button" class="text-button primary" @click="keepOff()">Keep off</button>
    </template>
  </Dialog>
</template>

<style scoped>
.pbx-anyway {
  margin-right: auto;
}
</style>
