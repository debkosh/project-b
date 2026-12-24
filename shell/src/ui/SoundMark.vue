<script setup>
import { computed } from 'vue';
import { foldedSound, soundOf, toggleMute } from '@/sdk/sound.js';
import { tabLabel } from '@/sdk/vue.js';
import { soundPaths } from './soundPaths.js';

// A tab's sound mark: a speaker while its page plays, struck through while the tab is
// muted. A press mutes the tab, or unmutes it, and leaves the active tab as it is. With
// hidden, not tab, it is a closed folder's or group's, for the tabs it hides (foldedSound).
const props = defineProps({ tab: Object, hidden: Array, small: Boolean });
const mark = computed(() =>
  props.hidden ? foldedSound(props.hidden) : { kind: soundOf(props.tab), what: tabLabel(props.tab), press: () => toggleMute(props.tab) },
);
const kind = computed(() => mark.value.kind);
const verb = computed(() => (kind.value === 'muted' ? 'Unmute' : 'Mute'));
</script>

<template>
  <button
    v-if="kind"
    class="sound-mark"
    :class="{ small }"
    type="button"
    data-sound
    :aria-label="`${verb} ${mark.what}`"
    :title="`${verb} ${hidden ? mark.what : 'Tab'}`"
    @pointerdown.stop
    @click.stop="mark.press()"
    @keydown.enter.stop
  >
    <svg :width="small ? 12 : 16" :height="small ? 12 : 16" viewBox="0 0 16 16" fill="none" stroke="currentColor" :stroke-width="small ? 1.6 : 1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="soundPaths[kind]" /></svg>
  </button>
</template>

<style scoped>
/* 24px round a 16px drawing; small is Minimal's and Terminal's, 20px round 12. */
.sound-mark {
  display: grid;
  place-items: center;
  flex: none;
  width: 24px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: 5px;
  background: none;
  color: inherit;
  cursor: pointer;
  opacity: 0.85;
}

.sound-mark.small {
  width: 20px;
  height: 20px;
  border-radius: 0;
}

.sound-mark:hover {
  background: color-mix(in srgb, currentColor 14%, transparent);
  opacity: 1;
}

.sound-mark:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}
</style>
