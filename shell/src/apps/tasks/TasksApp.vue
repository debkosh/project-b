<script setup>
import { computed, ref, watchEffect } from 'vue';
import { paintTheme } from '@/theme.js';
import { siteName } from '@/names.js';
import TaskRow from './TaskRow.vue';
import { hold, keyOf, size, state } from './state.js';

// The task manager (docs/sleeping-tabs.md): what the app uses in all, then what uses it, the
// biggest first, the tabs asleep last, and our own parts under one row.
watchEffect(() => paintTheme(state.tones, state.theme));

const own = computed(() => state.total - state.tabs);
const opened = ref(false);
// A bar compares the tabs with each other; the one on top has what we use ourselves.
const most = computed(() => Math.max(...state.rows.map((r) => r.bytes), 1));
const about = computed(() => {
  const mac = state.platform === 'mac';
  const line = `Project B's memory, of this ${mac ? 'Mac' : 'computer'}'s ${size(state.computer)}.`;
  return mac ? line : `${line} A system monitor may show more, as it can count shared memory too.`;
});

function embedded(row) {
  const sites = row.sites || [];
  if (!row.tabs.length) return 'Other embedded content';
  const name = sites.length ? siteName(sites[0]) : 'Embedded content';
  return `${name}${sites.length > 1 ? ` and ${sites.length - 1} more` : ''}, inside ${row.tabs.length} tabs`;
}
</script>

<template>
  <main v-if="state.ready" class="page">
    <div class="column">
      <h1 class="hidden-heading">Task Manager</h1>
      <p v-if="!state.read" class="about" role="status">{{ state.failed ? "The memory couldn't be read. Trying again." : 'Reading…' }}</p>
      <template v-else>
        <p class="total">{{ size(state.total) }}</p>
        <p class="about">{{ about }}</p>
        <div class="split" aria-hidden="true"><i class="tabs" :style="{ flexGrow: state.tabs }"></i><i class="own" :style="{ flexGrow: own }"></i></div>
        <p class="legend"><span><i class="tabs"></i>Tabs {{ size(state.tabs) }}</span><span><i class="own"></i>Project B itself {{ size(own) }}</span></p>

        <ul v-if="state.rows.length || state.asleep.length" class="card" role="list" aria-label="Tabs" @pointerenter="hold(true)" @pointerleave="hold(false)">
          <template v-for="row in state.rows" :key="keyOf(row)">
            <li v-if="row.embedded" class="row embedded" :aria-label="embedded(row)">
              <span class="go">
                <svg class="site-icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M4 2.5h5l3 3v8H4zM9 2.5v3h3" /></svg>
                <span class="lines">
                  <span class="name">{{ embedded(row) }}</span>
                  <span v-if="row.tabs.length" class="note">{{ row.tabs.map((t) => t.title).join(', ') }}</span>
                </span>
              </span>
              <span class="meter" aria-hidden="true"><i :style="{ width: `${(row.bytes / most) * 100}%` }"></i></span>
              <span class="amount">{{ size(row.bytes) }}</span>
            </li>
            <template v-else-if="row.tabs.length > 1">
              <li class="row shared">
                <span class="go">
                  <svg class="site-icon" viewBox="0 0 16 16" aria-hidden="true"><path d="M6.8 9.2 9.2 6.8M7.5 5l1.7-1.7a2.5 2.5 0 0 1 3.5 3.5L11 8.5M8.5 11l-1.7 1.7a2.5 2.5 0 0 1-3.5-3.5L5 7.5" /></svg>
                  <span class="name">{{ row.tabs.length }} tabs that share their memory</span>
                </span>
                <span class="meter" aria-hidden="true"><i :style="{ width: `${(row.bytes / most) * 100}%` }"></i></span>
                <span class="amount">{{ size(row.bytes) }}</span>
              </li>
              <TaskRow v-for="tab in row.tabs" :key="tab.id" :tab="tab" inside />
            </template>
            <TaskRow v-else :tab="row.tabs[0]" :bytes="row.bytes" :most="most" />
          </template>
          <TaskRow v-for="tab in state.asleep" :key="tab.id" :tab="tab" />
        </ul>

        <section class="card">
          <button type="button" class="row fold" :aria-expanded="opened" aria-controls="own-parts" @click="opened = !opened">
            <svg class="arrow" viewBox="0 0 16 16" aria-hidden="true"><path d="m6 3.5 4.5 4.5L6 12.5" /></svg>
            <span class="name">Project B itself</span>
            <span class="amount">{{ size(own) }}</span>
          </button>
          <ul v-if="opened" id="own-parts" role="list" aria-label="Project B itself">
            <li v-for="part in state.own" :key="part.name" class="row part"><span class="lines"><span class="name">{{ part.name }}</span><span v-if="part.name === 'Graphics' && state.platform === 'mac'" class="note">macOS can take part of this back, so it goes up and down.</span></span><span class="amount">{{ size(part.bytes) }}</span></li>
          </ul>
        </section>
      </template>
    </div>
  </main>
</template>

<style>
body {
  background: var(--bar);
}

.page {
  height: 100%;
  padding: 28px 24px;
  overflow: auto;
  box-sizing: border-box;
  container-type: inline-size;
}

.column {
  max-width: 720px;
  margin: 0 auto;
}

.hidden-heading {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

p,
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.total {
  font-size: calc(28rem / 16);
  font-weight: 700;
  line-height: 1.2;
}

.about,
.legend {
  margin-top: 4px;
  color: var(--muted);
  font-size: calc(13rem / 16);
}

.split {
  display: flex;
  gap: 2px;
  height: 10px;
  margin-top: 16px;
}

.split i {
  flex-basis: 0;
  min-width: 2px;
  border-radius: 3px;
}

.tabs,
.meter i {
  background: var(--accent);
}

i.own {
  background: var(--icon);
}

.legend {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 20px;
  margin-top: 8px;
}

.legend i {
  display: inline-block;
  width: 8px;
  height: 8px;
  margin-right: 6px;
  border-radius: 2px;
}

.card {
  margin-top: 20px;
  padding: 4px 0;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.card + .card {
  margin-top: 16px;
}

.row {
  display: flex;
  align-items: center;
  gap: 16px;
  min-height: 48px;
  padding: 0 16px;
  box-sizing: border-box;
}

.go {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  align-self: stretch;
  gap: 12px;
  padding: 6px 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
}

button.go {
  cursor: pointer;
}

button.go:focus-visible,
.fold:focus-visible {
  outline: none;
  border-radius: 6px;
  box-shadow: var(--focus-ring-inset);
}

.tab:hover,
.fold:hover {
  background: var(--accent-tint);
}

.site-icon {
  flex: none;
  width: 16px;
  height: 16px;
  object-fit: contain;
  fill: none;
  stroke: var(--icon);
  stroke-width: 1.4;
  stroke-linecap: round;
  stroke-linejoin: round;
}

.tile {
  display: grid;
  place-items: center;
  border-radius: 4px;
  font-size: calc(10rem / 16);
  font-weight: 600;
  line-height: 1;
}

.lines {
  flex: 1;
  min-width: 0;
  display: grid;
}

.name,
.note {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.note {
  color: var(--muted);
  font-size: calc(12rem / 16);
}

.shared,
.inside,
.part {
  min-height: 32px;
}

.shared {
  min-height: 40px;
}

.inside .go {
  padding-left: 28px;
}

.meter {
  flex: none;
  width: 110px;
  height: 6px;
  overflow: hidden;
  border-radius: 3px;
  background: var(--line);
}

.meter i {
  display: block;
  height: 100%;
  border-radius: 3px;
}

.amount {
  flex: none;
  min-width: 64px;
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.amount.muted {
  color: var(--muted);
}

/* What a row can do takes the bar's place while the row is pointed at or has the keyboard. */
.does {
  display: flex;
  align-items: center;
  gap: 4px;
}

.tab:not(:hover, :focus-within) .does {
  position: absolute;
  opacity: 0;
  pointer-events: none;
}

.tab:is(:hover, :focus-within) .meter {
  display: none;
}

.sleep {
  display: flex;
  align-items: center;
  gap: 6px;
}

.fold {
  width: 100%;
  gap: 12px;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.fold .name {
  flex: 1;
}

.arrow {
  width: 16px;
  height: 16px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.5;
  stroke-linecap: round;
  stroke-linejoin: round;
  transition: transform var(--motion) var(--ease);
}

[aria-expanded='true'] .arrow {
  transform: rotate(90deg);
}

.part .lines {
  padding: 4px 0 4px 28px;
}

/* With little room the bars go: the figures say it. */
@container (width < 30rem) {
  .meter {
    display: none;
  }

  .row {
    gap: 8px;
    padding: 0 12px;
  }
}
</style>
