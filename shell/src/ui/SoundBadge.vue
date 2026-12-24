<script setup>
import { computed } from 'vue';
import { soundOf } from '@/sdk/sound.js';
import { soundPaths } from './soundPaths.js';

// A tab's sound on its icon, where there is no room for the mark's button (SoundMark).
const props = defineProps({ tab: { type: Object, required: true }, narrow: Boolean, inside: Boolean, alone: Boolean });
const size = computed(() => (props.alone ? 16 : props.inside ? 10 : 12));
const kind = computed(() => soundOf(props.tab));
</script>

<template>
  <span v-if="kind" class="sound-badge" :class="{ narrow, inside, alone }" role="img" :aria-label="kind === 'muted' ? 'Muted' : 'Playing sound'">
    <svg :width="size" :height="size" viewBox="0 0 16 16" fill="none" stroke="currentColor" :stroke-width="alone ? 1.5 : 1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="soundPaths[kind]" /></svg>
  </span>
</template>

<style scoped>
/* On the corner of the icon, whose box is positioned: a picture, no button, as the tab's
   menu mutes it. inside keeps it off the next icon, where they stand close. */
.sound-badge {
  position: absolute;
  right: -6px;
  bottom: -5px;
  display: grid;
  place-items: center;
  width: 13px;
  height: 13px;
  border-radius: 4px;
  background: var(--badge-surface, var(--bar));
  color: var(--badge-ink, var(--text));
  pointer-events: none;
}

.sound-badge.inside {
  right: 0;
  bottom: 0;
  width: 11px;
  height: 11px;
}

/* alone: with no icon to sit on, it stands where one would, as large as the mark. */
.sound-badge.alone {
  position: static;
  width: 16px;
  height: 16px;
  background: none;
  color: inherit;
  opacity: 0.85;
}

/* narrow: hidden until the tab has no room for the button (SoundMark), at a width of the
   shell's own, as its paddings are: the title keeps 40px beside an icon and the button. */
.sound-badge.narrow {
  display: none;
}
</style>
