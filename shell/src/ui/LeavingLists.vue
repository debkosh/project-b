<script setup>
import { computed } from 'vue';
import { fileParts, tileOf } from './leaving.js';
import './leaving.css';
import { useTints } from './useTints.js';

// What would be lost, in Go's words: the pages with unsaved work, then the downloads that
// would stop (docs/leave-site.md).
const props = defineProps({ lists: Array });
const tints = useTints();
const tile = computed(() => (tints.value, tileOf));
const shown = computed(() => props.lists.map((l) => ({ ...l, others: l.others || [] })));
</script>

<template>
  <section v-for="l in shown" :key="l.kind" class="leaving-list" :data-kind="l.kind">
    <p>{{ l.line }}</p>
    <ul>
      <li v-for="(row, i) in l.items" :key="i">
        <template v-if="l.kind === 'pages'">
          <img v-if="row.icon" :src="row.icon" alt="" />
          <span v-else class="tile" aria-hidden="true" :style="tile(row).style">{{ tile(row).letter }}</span>
          <span class="name" :title="row.name">{{ row.name }}</span>
        </template>
        <template v-else>
          <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 2v8M4.5 7 8 10.5 11.5 7M3 13.5h10" /></svg>
          <span class="file" :title="row.name"><span>{{ fileParts(row.name)[0] }}</span><span>{{ fileParts(row.name)[1] }}</span></span>
        </template>
        <span v-if="row.note" class="note">{{ row.note }}</span>
      </li>
      <li v-if="l.more" class="more">{{ l.more }}</li>
      <li v-for="o in l.others" :key="o.name" class="more">{{ o.name }}</li>
    </ul>
  </section>
</template>
