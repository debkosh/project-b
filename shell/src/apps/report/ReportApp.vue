<script setup>
import { ref, watchEffect } from 'vue';
import { paintTheme } from '@/theme.js';
import { phone } from '@/phone.js';
import LineIcon from '@/ui/LineIcon.vue';
import { pageHistory } from '@/ui/escape.js';
import { send, state } from './state.js';

// The Report page (docs/crash-and-error-reports.md): a failed load's or a crash's report,
// everything the app knows of it, to read before choosing whom to send it to. One line says
// so and that nothing was sent; then Copy, Save report and, where the system has a share
// sheet, Share, three peers alike in one quiet kind; then the report itself, monospace, wrapping. The tab is titled by what the
// report is about. On a phone the bar has ←, which leaves the page as the back key does.
if (phone) pageHistory(() => '', () => {});
watchEffect(() => paintTheme(state.tones, state.theme));
watchEffect(() => (document.title = state.title || 'Report'));

// Copy says Copied for a moment after.
const copied = ref(false);
let copiedTimer = 0;
function copy() {
  send({ t: 'copy' });
  copied.value = true;
  clearTimeout(copiedTimer);
  copiedTimer = setTimeout(() => (copied.value = false), 1500);
}
</script>

<template>
  <div v-if="state.ready" class="page" :class="{ phone }">
    <header v-if="phone" class="top">
      <button type="button" class="icon" aria-label="Back" @click="send({ t: 'close' })"><LineIcon name="back" /></button>
      <h1 class="title">{{ state.title }}</h1>
    </header>
    <h1 v-else class="hidden-heading">{{ state.title }}</h1>
    <div class="intro">
      <p class="said">This is everything the report holds. Nothing has been sent.</p>
      <div class="actions">
        <button type="button" class="text-button quiet" @click="copy">{{ copied ? 'Copied' : 'Copy' }}</button>
        <button type="button" class="text-button quiet" @click="send({ t: 'save' })">Save report</button>
        <button v-if="state.share" type="button" class="text-button quiet" @click="send({ t: 'share' })">Share</button>
      </div>
    </div>
    <main class="content">
      <pre class="text" :aria-busy="state.pending">{{ state.text }}</pre>
    </main>
  </div>
</template>

<style>
body {
  background: var(--bar);
}

.page {
  display: flex;
  flex-direction: column;
  height: 100%;
  color: var(--text);
}

.page.phone {
  background: var(--surface);
}

.top {
  flex: none;
  display: flex;
  align-items: center;
  gap: 4px;
  height: 52px;
  padding: 0 4px;
  border-bottom: 1px solid var(--line);
  box-sizing: border-box;
}

.title {
  flex: 1;
  min-width: 0;
  margin: 0 0 0 4px;
  overflow: hidden;
  font-size: calc(18rem / 16);
  font-weight: 600;
  white-space: nowrap;
  text-overflow: ellipsis;
}

/* The desktop's heading is for screen readers: the tab already says what the report is of. */
.hidden-heading {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.icon {
  flex: none;
  display: grid;
  place-items: center;
  width: 48px;
  height: 48px;
  border: 0;
  border-radius: 50%;
  background: none;
  color: var(--text);
}

.intro {
  flex: none;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 16px;
  padding: 16px 24px;
}

.phone .intro {
  padding: 12px 16px;
}

.said {
  flex: 1 1 240px;
  margin: 0;
  color: var(--muted);
  font-size: calc(13rem / 16);
  line-height: calc(18rem / 16);
}

.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.phone .actions .text-button {
  min-height: 48px;
}

.content {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 0 24px 24px;
}

.phone .content {
  padding: 0 16px 16px;
}

.text {
  margin: 0;
  padding: 16px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  color: var(--text);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: calc(12rem / 16);
  line-height: calc(18rem / 16);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: text;
}

.text[aria-busy='true'] {
  color: var(--muted);
}
</style>
