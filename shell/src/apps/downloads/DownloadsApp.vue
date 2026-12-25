<script setup>
import { computed, reactive, ref, watchEffect } from 'vue';
import { paintTheme } from '@/theme.js';
import { phone } from '@/phone.js';
import { addressWords, nameParts, revealWords, vCutMiddle } from '@/ui/downloads.js';
import { act, clear, state } from './state.js';
import { status } from './words.js';
import PhoneDownloads from './PhoneDownloads.vue';
import { keepTop } from '@/ui/keepTop.js';

// The Downloads page (docs/daily-driver.md): the profile's downloads, newest first. A
// running one shows how far it has got, with Pause or Resume and Cancel; a finished one
// opens at a tap on its name and shows in the phone's Downloads, or Finder; any can be
// taken off the list, and Clear takes off every finished one. The files stay where they are.
// Each row opens out, at its Details control, to say where it came from, its whole address
// with Copy link, or what the app made it as, and where it is saved.
watchEffect(() => paintTheme(state.tones, state.theme));

const reveal = computed(() => revealWords(state.platform));
const finished = computed(() => state.downloads.some((d) => d.state !== 'progress'));

// The rows opened out, by id, and the one whose link was just copied.
const opened = reactive(new Set());
const copied = reactive({ id: 0 });
let copiedTimer = 0;
const toggle = (id) => (opened.has(id) ? opened.delete(id) : opened.add(id));

function copyLink(d) {
  act(d.id, 'copyLink');
  copied.id = d.id;
  clearTimeout(copiedTimer);
  copiedTimer = setTimeout(() => (copied.id = 0), 1500);
}

// Where a download is saved: a phone's shared Downloads, or the Mac's folder it is in.
const savedIn = (d) => (phone ? 'Downloads' : d.path.slice(0, d.path.lastIndexOf('/')) || '/');

const share = (d) => (d.total > 0 ? Math.min(1, d.received / d.total) : 0);

// Scrolled, the row at the top stays there as the page's width changes its rows.
const content = ref(null);
keepTop(content);
</script>

<template>
  <!-- A phone has its own, denser page (docs/design-system.md, "On a phone"). -->
  <PhoneDownloads v-if="state.ready && phone" />
  <div v-else-if="state.ready" class="page">
    <h1 class="hidden-heading">Downloads</h1>
    <header class="header column">
      <span class="count">{{ state.downloads.length ? `${state.downloads.length} ${state.downloads.length === 1 ? 'file' : 'files'}` : '' }}</span>
      <button v-if="finished" type="button" class="text-button quiet clear" @click="clear">Clear all</button>
    </header>
    <main ref="content" class="content"><div class="column">
      <p v-if="!state.downloads.length" class="empty">Files you download show here.</p>
      <ul v-else class="card" role="list">
        <li v-for="d in state.downloads" :key="d.id" class="row" role="listitem" :aria-label="d.name" :class="d.state">
          <svg class="mark" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M7 3.5h6.5L18 8v12.5H7zM13.5 3.5V8H18" /></svg>
          <button v-if="d.state === 'done'" type="button" class="lines go" :title="d.path" @click="act(d.id, 'open')">
            <span v-cut-middle class="name cut-middle"><span>{{ nameParts(d.name)[0] }}</span><span>{{ nameParts(d.name)[1] }}</span></span>
            <span class="status">{{ status(d) }}</span>
          </button>
          <span v-else class="lines">
            <span v-cut-middle class="name cut-middle"><span>{{ nameParts(d.name)[0] }}</span><span>{{ nameParts(d.name)[1] }}</span></span>
            <span class="status">{{ status(d) }}</span>
            <span v-if="d.state === 'progress' && !d.queued" class="bar" :class="{ unknown: d.total <= 0 && !d.waitsFor }"><i :style="{ width: d.total > 0 ? `${share(d) * 100}%` : '' }"></i></span>
          </span>
          <!-- A queued one starts now if asked, past its site's six, or leaves the queue. -->
          <template v-if="d.queued">
            <button type="button" class="text-button quiet" @click="act(d.id, 'start')">Start now</button>
            <button type="button" class="text-button quiet" @click="act(d.id, 'cancel')">Cancel</button>
          </template>
          <template v-else-if="d.state === 'progress'">
            <button type="button" class="text-button quiet" @click="act(d.id, d.paused || d.waitsFor ? 'resume' : 'pause')">{{ d.paused || d.waitsFor ? 'Resume' : 'Pause' }}</button>
            <button type="button" class="text-button quiet" @click="act(d.id, 'cancel')">Cancel</button>
          </template>
          <template v-else-if="d.state === 'done'">
            <button type="button" class="text-button quiet open" @click="act(d.id, 'open')">Open</button>
            <button type="button" class="text-button quiet" @click="act(d.id, 'reveal')">{{ reveal }}</button>
          </template>
          <!-- No Retry where trying again can't help: a protected video, a format not read. -->
          <template v-else-if="d.url && !d.noRetry">
            <button type="button" class="text-button quiet" @click="act(d.id, 'retry')">Retry</button>
          </template>
          <button
            type="button"
            class="icon-button more"
            :aria-expanded="opened.has(d.id)"
            :aria-controls="`details-${d.id}`"
            :aria-label="`Details of ${d.name}`"
            title="Details"
            @click="toggle(d.id)"
          >
            <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m3 4.5 3 3 3-3" /></svg>
          </button>
          <button v-if="d.state !== 'progress'" type="button" class="icon-button remove" :aria-label="`Remove ${d.name} from the list`" title="Remove from the list" @click="act(d.id, 'remove')">
            <svg width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="m2 2 6 6M8 2 2 8" /></svg>
          </button>
          <dl v-if="opened.has(d.id)" :id="`details-${d.id}`" class="details">
            <!-- A failed one, not one stopped, whose row says why: why, in words, and Report, which opens the Report page. -->
            <div v-if="d.state === 'failed' && !d.stopped">
              <dt>Failed</dt>
              <dd><span v-if="status(d) !== 'Failed'" class="value">{{ status(d).replace(/^Failed: /, '') }}</span>
                <button type="button" class="text-button quiet" @click="act(d.id, 'report')">Report</button>
              </dd>
            </div>
            <div>
              <dt>{{ addressWords(d)[0] }}</dt>
              <dd v-if="d.url"><span class="value">{{ d.url }}</span>
                <button type="button" class="text-button quiet" @click="copyLink(d)">{{ copied.id === d.id ? 'Copied' : 'Copy link' }}</button>
              </dd>
              <dd v-else><span class="value">{{ d.from || 'This app' }}</span></dd>
            </div>
            <!-- A stopped one that was redirected: the dangerous site's own address. -->
            <div v-if="d.via">
              <dt>{{ addressWords(d)[1] }}</dt>
              <dd><span class="value">{{ d.via }}</span></dd>
            </div>
            <!-- One named after its page keeps the name its server gave it. -->
            <div v-if="d.original">
              <dt>Named</dt>
              <dd><span class="value">from {{ d.original }}</span></dd>
            </div>
            <div v-if="d.path">
              <dt>{{ d.state === 'done' ? 'Saved in' : 'Saving to' }}</dt>
              <dd><span class="value">{{ savedIn(d) }}</span></dd>
            </div>
          </dl>
        </li>
      </ul>
    </div></main>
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
  container-type: inline-size;
}

.header {
  flex: none;
  display: flex;
  align-items: center;
  gap: 12px;
  height: 52px;
  padding: 0 24px;
  box-sizing: border-box;
}

.count {
  flex: 1;
  color: var(--muted);
  font-size: calc(12rem / 16);
}

.content {
  flex: 1;
  overflow: auto;
  padding: 0 24px 24px;
}

.card {
  margin: 0;
  padding: 4px 0;
  list-style: none;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-height: 56px;
  padding: 4px 8px 4px 16px;
  box-sizing: border-box;
}

.row + .row {
  border-top: 1px solid var(--line);
}

.mark {
  flex: none;
  color: var(--icon);
}

.cancelled .mark,
.failed .mark {
  color: var(--muted);
}

.lines {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 4px 4px;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
}

.go {
  cursor: pointer;
  border-radius: 6px;
}

.go:hover {
  background: var(--accent-tint);
}

.name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.status {
  color: var(--muted);
  font-size: calc(12rem / 16);
}

.failed .status {
  color: var(--danger);
}

.bar {
  position: relative;
  height: 3px;
  margin-top: 4px;
  overflow: hidden;
  border-radius: 2px;
  background: var(--line);
}

.bar i {
  position: absolute;
  inset: 0 auto 0 0;
  background: var(--accent);
}

.bar.unknown i {
  width: 30%;
  animation: slide 1.2s linear infinite;
}

@keyframes slide {
  from { transform: translateX(-100%); }
  to { transform: translateX(340%); }
}

@media (prefers-reduced-motion: reduce) {
  .bar.unknown i { animation: none; }
}

.more svg {
  transition: transform 0.15s;
}

.more[aria-expanded='true'] svg {
  transform: rotate(180deg);
}

/* Opened out: under the name, a label column and its values, each address or folder whole,
   broken wherever it must be. */
.details {
  flex-basis: 100%;
  margin: 0 0 8px;
  padding: 8px 0 0 32px;
  display: grid;
  gap: 6px;
  font-size: calc(12rem / 16);
}

.details > div {
  display: grid;
  grid-template-columns: 72px 1fr;
  align-items: baseline;
  gap: 8px;
}

.details dt {
  color: var(--muted);
}

.details dd {
  margin: 0;
  min-width: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px 8px;
}

.details .value {
  min-width: 0;
  overflow-wrap: anywhere;
  user-select: text;
}

.details .text-button {
  min-height: 24px;
  padding: 0 6px;
  font-size: calc(12rem / 16);
  color: var(--accent);
}

.open,
.clear {
  color: var(--accent);
  font-weight: 600;
}

.empty {
  margin: 48px 0;
  color: var(--muted);
  text-align: center;
}

.hidden-heading {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.column {
  width: 100%;
  max-width: 720px;
  margin: 0 auto;
  box-sizing: border-box;
}

.header.column {
  max-width: 768px;
}

/* A desktop page with little room: a row's actions go under its name, which has the width;
   in rem, so larger text counts as less room. */
@container (width < 30rem) {
  html:not(.touch) .header {
    padding: 0 16px;
  }

  html:not(.touch) .content {
    padding: 0 16px 24px;
  }

  html:not(.touch) .lines {
    flex-basis: calc(100% - 28px);
    box-sizing: border-box;
  }

  html:not(.touch) .mark + .lines + :is(.text-button, .more) {
    margin-left: 20px;
  }

  html:not(.touch) .more {
    margin-left: auto;
  }

  html:not(.touch) .details {
    padding-left: 28px;
  }
}

/* A phone: the page's sides are the screen's, each control a finger's 48px, and a row's
   actions under its name, so the name has the width. */
.touch .header,
.touch .content {
  padding-left: 12px;
  padding-right: 12px;
}

.touch .card {
  border-radius: 12px;
}

.touch .row {
  flex-wrap: wrap;
  padding: 8px 4px 4px 12px;
}

.touch .lines {
  flex-basis: calc(100% - 40px);
}

.touch .row .text-button,
.touch .row .icon-button {
  min-width: 48px;
  height: 48px;
}

.touch .row .text-button:first-of-type {
  margin-left: 32px;
}

.touch .row .more {
  margin-left: auto;
}

.touch .details {
  padding-left: 32px;
  font-size: calc(13rem / 16);
}

.touch .details > div {
  grid-template-columns: 1fr;
  gap: 2px;
}

.touch .row .details .text-button {
  height: 44px;
  min-width: 0;
  margin-left: 0;
}

.touch .clear {
  height: 48px;
}
</style>
