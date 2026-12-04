<script setup>
import { onMounted } from 'vue';
import ImportWizard from '@/ui/ImportWizard.vue';
import { send, state } from './state.js';

// Import (docs/onboarding.md): the import wizard, as the welcome has it. Go looks for the
// browsers each time the section opens.
onMounted(() => send({ t: 'findBrowsers' }));
</script>

<template>
  <section aria-label="Import">
    <ImportWizard :send="send" files :platform="state.keyboard.platform" />
  </section>
</template>

<style scoped>
/* In Settings the wizard is as wide as the column, as every section's cards are; the
   welcome keeps its own 600px. */
section :deep(.ui-import-wizard) {
  max-width: none;
}
</style>
