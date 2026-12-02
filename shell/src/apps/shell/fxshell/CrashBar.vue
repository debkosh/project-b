<script setup>
import { crashPaths, send, state } from '@/sdk/vue.js';

// Says the last run crashed, in a sentence that fits its line, until the user dismisses it;
// where its log is and, on the Mac, macOS's report, on pointing at it. Go decides whether
// there is one. Details opens the whole report in a tab (docs/crash-and-error-reports.md).
</script>

<template>
  <div v-if="state.crashLog" v-shell class="notice">
    <div class="bar" role="status">
      <span class="text" :title="crashPaths()">Project B crashed last time</span>
      <button class="text-button quiet" type="button" @click="send({ t: 'crashDetails' })">Details</button>
      <button class="text-button quiet" type="button" @click="send({ t: 'dismissCrash' })">Dismiss</button>
    </div>
  </div>
</template>

<style scoped>
/* A bar under the navigation bar, between the frame's side bands, its sentence on one line. */
.notice {
  flex: none;
  padding: 0 var(--frame-width);
  background: var(--frame);
}

.bar {
  display: flex;
  align-items: center;
  gap: 4px;
  min-height: 36px;
  padding: 4px 4px 4px 12px;
  box-sizing: border-box;
  background: var(--bar);
  border-bottom: 1px solid var(--line);
  font-size: 12px;
}

.text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
</style>
