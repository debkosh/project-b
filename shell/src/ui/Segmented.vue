<script setup>
import { nextTick, ref, watch } from 'vue';

// Two to four short choices side by side, one of them on: Theme's System, Light and Dark.
// The one that is on takes the accent's tint, never its fill (docs/design-system.md).
// It is one Tab stop; the arrow keys move the choice, as a radio group's do. options is a
// list of { value, label }.
const props = defineProps({ modelValue: String, options: Array, label: String });
const emit = defineEmits(['update:modelValue']);

const group = ref(null);
// The choice as the user last made it, ahead of the owner's answer, so quick presses
// count from it and focus follows it at once.
const current = ref(props.modelValue);
watch(() => props.modelValue, (v) => (current.value = v));

function choose(v) {
  current.value = v;
  emit('update:modelValue', v);
}

async function onKey(e) {
  const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
  if (!step) return;
  e.preventDefault();
  const i = props.options.findIndex((o) => o.value === current.value);
  choose(props.options[(i + step + props.options.length) % props.options.length].value);
  await nextTick();
  group.value?.querySelector('[aria-checked="true"]')?.focus();
}
</script>

<template>
  <div ref="group" class="ui-segmented" role="radiogroup" :aria-label="label" @keydown="onKey">
    <button
      v-for="o in options"
      :key="o.value"
      type="button"
      role="radio"
      :aria-checked="o.value === current"
      :tabindex="o.value === current ? 0 : -1"
      @click="choose(o.value)"
    >{{ o.label }}</button>
  </div>
</template>

<style>
.ui-segmented {
  flex: none;
  display: inline-flex;
  height: 30px;
  padding: 2px;
  box-sizing: border-box;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--bar);
}

.ui-segmented button {
  height: 24px;
  padding: 0 12px;
  border: 0;
  border-radius: 4px;
  background: none;
  color: var(--muted);
  font: inherit;
  font-size: calc(13rem / 16);
  font-weight: 500;
  cursor: pointer;
}

.ui-segmented button:hover {
  color: var(--text);
}

.ui-segmented button[aria-checked='true'] {
  background: var(--accent-tint);
  color: var(--accent);
}

.ui-segmented button:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}

.touch .ui-segmented {
  height: 44px;
}

.touch .ui-segmented button {
  height: 38px;
}
</style>
