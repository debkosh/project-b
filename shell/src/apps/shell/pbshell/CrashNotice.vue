<script setup>
import { crashPaths, send, state } from '@/sdk/vue.js';

// Says the last run crashed, in a sentence that fits its line, until the user dismisses it;
// where its log is and, on the Mac, macOS's report, on pointing at it. Go decides whether
// there is one. Details opens the whole report in a tab, to read before choosing to share
// or save it there (docs/crash-and-error-reports.md).
</script>

<template>
  <div v-if="state.crashLog" v-shell class="crash" role="status">
    <span :title="crashPaths()">Project B crashed last time</span>
    <button class="word" type="button" @click="send({ t: 'crashDetails' })">Details</button>
    <button class="word" type="button" @click="send({ t: 'dismissCrash' })">Dismiss</button>
  </div>
</template>

<style scoped>
/* A strip of its own above the page, the page's width, its sentence on one line. */
.crash {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  padding: 3px 12px;
  box-sizing: border-box;
  border-bottom: 1px solid var(--line);
  background: var(--bar);
  color: var(--text);
  font-size: calc(12 * var(--capped-rem) / 16);
  line-height: calc(16 * var(--capped-rem) / 16);
}

.crash span {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.word {
  flex: none;
  height: 20px;
  padding: 0 8px;
  border: 1px solid var(--line);
  border-radius: 4px;
  background: var(--surface);
  color: var(--text);
  font: inherit;
  font-size: calc(12 * var(--capped-rem) / 16);
}

.word:hover {
  background: var(--accent-tint);
}

.word:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}
</style>
