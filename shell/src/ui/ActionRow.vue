<script setup>
import { paint } from '@/ui/hues.js';

// What a list of Go's suggestions shows for an action, in every shell (ActionRow.svelte is a
// Svelte shell's): the mark, its name, with the workspace's dot where it takes a tab to one,
// what else it does, that it is an action, and its key.
defineProps({ row: Object });
</script>

<template>
  <span class="ui-action">
    <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M9 2 4 9h4l-1 5 5-7H8z" /></svg>
    <span class="ui-action-words">
      <span class="ui-action-name">{{ row.title.slice(0, row.title.length - (row.place || '').length) }}<i v-if="row.place" :style="{ background: paint(row.color) }"></i>{{ row.place }}</span>
      <span v-if="row.note" class="ui-action-note">{{ row.note }}</span>
    </span>
    <span class="ui-action-tag">Action</span>
    <span v-if="row.detail" class="ui-action-key">{{ row.detail }}</span>
  </span>
</template>
