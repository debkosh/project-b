<script setup>
import { ref } from 'vue';

// A field that finds as its words are typed: v-model is what it holds, the rest is the
// input's own. A phone's keyboard keeps the word being typed its own, underlined, until a
// space or Enter ends it, and Vue's v-model on an input waits for that; this reads the field.
const text = defineModel({ type: String, default: '' });
const input = ref(null);
defineExpose({ focus: (how) => input.value?.focus(how), select: () => input.value?.select() });
</script>

<template>
  <input ref="input" :value="text" spellcheck="false" @input="text = $event.target.value" />
</template>
