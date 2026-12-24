<script setup>
import { choicesOf } from './imports.js';

// What a profile can bring over, a row each with its box and how many: the import wizard's
// profile step, whose list and rows these are. The model is the ids ticked. title names the
// profile for a screen reader; platform is the one the app runs on.
const props = defineProps({ profile: Object, title: String, platform: String });
const model = defineModel({ type: Array, default: () => [] });

function toggle(id, on) {
  model.value = on ? [...model.value, id] : model.value.filter((x) => x !== id);
}
</script>

<template>
  <div class="list" role="group" :aria-label="`What to bring over from ${props.title}`">
    <label v-for="c in choicesOf(props.profile, props.platform)" :key="c.id" class="item ui-import-choice">
      <input type="checkbox" :checked="model.includes(c.id)" @change="toggle(c.id, $event.target.checked)" />
      <span class="what">
        <span class="label">{{ c.label }}</span>
        <span v-for="n in c.notes" :key="n" class="state">{{ n }}</span>
      </span>
    </label>
  </div>
</template>

<style>
.ui-import-choice input {
  flex: none;
  width: 18px;
  height: 18px;
  margin: 0;
  accent-color: var(--accent-fill);
}
</style>
