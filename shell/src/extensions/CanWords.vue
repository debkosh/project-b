<script setup>
// One thing an extension can do, in Go's words. When they have room for only some of its sites,
// they open to every one, so nobody allows a site they can't see.
defineProps({ can: Object });
</script>

<template>
  <details v-if="can.sites" class="pbx-sites">
    <summary>{{ can.words }}</summary>
    <ul>
      <li v-for="s in can.sites" :key="s">{{ s }}</li>
    </ul>
  </details>
  <template v-else>{{ can.words }}</template>
</template>

<style scoped>
.pbx-sites summary {
  cursor: pointer;
}

.pbx-sites ul {
  margin: 4px 0 0;
  padding: 0 0 0 16px;
  color: var(--muted);
  list-style: none;
}
</style>
