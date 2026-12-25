<script setup>
import { computed } from 'vue';
import SiteIcon from './SiteIcon.vue';
import { send, size } from './state.js';

// One tab: its icon, title and what Go says of it, and its memory. A press goes to it; Sleep
// and close show while it is pointed at or has the keyboard. inside is one of the tabs that
// share their memory, whose figure their heading has.
const props = defineProps({ tab: Object, bytes: { type: Number, default: 0 }, most: { type: Number, default: 0 }, inside: Boolean });
const amount = computed(() => (props.tab.asleep && !props.bytes ? 'Sleeping' : props.inside ? (props.tab.asleep ? 'Sleeping' : '') : size(props.bytes)));
</script>

<template>
  <li class="row tab" :class="{ inside, asleep: tab.asleep }" :aria-label="tab.title">
    <button type="button" class="go" :title="tab.site ? `${tab.title}\n${tab.site}` : tab.title" @click="send({ t: 'show', id: tab.id })">
      <SiteIcon :tab="tab" />
      <span class="lines">
        <span class="name">{{ tab.title }}</span>
        <span v-if="tab.note" class="note">{{ tab.note }}</span>
      </span>
    </button>
    <span class="does">
      <button v-if="tab.sleeps" type="button" class="text-button sleep" :aria-label="`Put ${tab.title} to sleep`" @click="send({ t: 'sleep', id: tab.id })">
        <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round" aria-hidden="true"><path d="M13.2 9.8A5.8 5.8 0 0 1 6.2 2.8a5.8 5.8 0 1 0 7 7z" /></svg>Sleep
      </button>
      <button type="button" class="icon-button" :aria-label="`Close ${tab.title}`" title="Close" @click="send({ t: 'closeTab', id: tab.id })">
        <svg width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><path d="m2 2 6 6M8 2 2 8" /></svg>
      </button>
    </span>
    <span v-if="!inside && bytes" class="meter" aria-hidden="true"><i :style="{ width: `${(bytes / most) * 100}%` }"></i></span>
    <span class="amount" :class="{ muted: tab.asleep && (inside || !bytes) }">{{ amount }}</span>
  </li>
</template>
