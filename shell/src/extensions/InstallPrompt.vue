<script setup>
import { onMounted, onUnmounted, ref } from 'vue';
import { answerExtensionPrompt, dismissExtensionPrompt } from '@/sdk/extensions.js';
import { takeKeyboard } from '@/sdk/keyboard.js';
import { vQuestion } from '@/sdk/question.js';
import CanWords from './CanWords.vue';
import ExtensionIcon from './ExtensionIcon.vue';

// The engine asking whether to install an extension, or with prompt.remove whether to
// remove one a store's page asked to remove, or with prompt.update whether to allow what an
// update asks for beyond what the user agreed to, or with prompt.more what the extension asks for
// itself while it runs, as a modal dialog. The shell shows it over
// the window, whoever asked: a store's page, or Settings where a package is picked. It has the
// keyboard while it is up, and Go takes it away once it is answered.
// focusPage, the shell's, gives it back to the page.
const props = defineProps({ prompt: Object, focusPage: Function });

const dialog = ref(null);
const answer = (on) => answerExtensionPrompt(props.prompt, on);

// Escape closes the question with no answer, and only that: it is taken before the shell sees it.
function onKey(e) {
  if (e.key !== 'Escape') return;
  e.preventDefault();
  dismissExtensionPrompt();
}

onMounted(() => {
  dialog.value.showModal();
  takeKeyboard(dialog.value.querySelector('.pbx-prompt-buttons button'));
  window.addEventListener('keydown', onKey, true);
});
onUnmounted(() => {
  window.removeEventListener('keydown', onKey, true);
  props.focusPage();
});
</script>

<template>
  <dialog v-if="prompt.remove" ref="dialog" v-question="{ key: prompt.number }" class="pbx-prompt" :aria-label="`Remove ${prompt.name}`">
    <div class="pbx-prompt-head">
      <ExtensionIcon :src="prompt.icon" :name="prompt.name" :size="32" />
      <h2 class="pbx-prompt-title">Remove "{{ prompt.name }}"?</h2>
    </div>
    <p class="pbx-prompt-text">Its data is deleted too.</p>
    <div class="pbx-prompt-buttons">
      <button type="button" class="text-button" @click="answer(false)">Cancel</button>
      <button type="button" class="text-button danger" @click="answer(true)">Remove</button>
    </div>
  </dialog>
  <dialog v-else-if="prompt.update || prompt.more" ref="dialog" v-question="{ key: prompt.number }" class="pbx-prompt" :aria-label="`${prompt.name} asks for more${prompt.more ? ' permissions' : ''}`">
    <div class="pbx-prompt-head">
      <ExtensionIcon :src="prompt.icon" :name="prompt.name" :size="32" />
      <h2 class="pbx-prompt-title">"{{ prompt.name }}" asks for more{{ prompt.more ? ' permissions' : '' }}</h2>
    </div>
    <p class="pbx-prompt-label">{{ prompt.more ? 'It also wants to:' : `Version ${prompt.version} also wants:` }}</p>
    <ul class="pbx-prompt-list">
      <li v-for="c in prompt.can" :key="c.words"><CanWords :can="c" /></li>
    </ul>
    <div class="pbx-prompt-buttons">
      <button type="button" class="text-button" @click="answer(false)">{{ prompt.more ? "Don't allow" : 'Keep off' }}</button>
      <button type="button" class="text-button primary" @click="answer(true)">Allow</button>
    </div>
  </dialog>
  <dialog v-else ref="dialog" v-question="{ key: prompt.number }" class="pbx-prompt" :aria-label="`Add ${prompt.name}`">
    <div class="pbx-prompt-head">
      <ExtensionIcon :src="prompt.icon" :name="prompt.name" :size="32" />
      <div>
        <h2 class="pbx-prompt-title">Add "{{ prompt.name }}"?</h2>
        <div class="pbx-prompt-version">Version {{ prompt.version }}</div>
        <div v-if="prompt.file">From a file, not from the store</div>
      </div>
    </div>
    <template v-if="prompt.can.length">
      <p class="pbx-prompt-label">It can</p>
      <ul class="pbx-prompt-list">
        <li v-for="c in prompt.can" :key="c.words"><CanWords :can="c" /></li>
      </ul>
    </template>
    <p v-else class="pbx-prompt-text">No special access</p>
    <div class="pbx-prompt-buttons">
      <button type="button" class="text-button" @click="answer(false)">Cancel</button>
      <button type="button" class="text-button primary" @click="answer(true)">Add extension</button>
    </div>
  </dialog>
</template>

<style scoped>
.pbx-prompt {
  width: 360px;
  max-width: calc(100% - 32px);
  padding: 20px;
  box-sizing: border-box;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  color: var(--text);
  box-shadow: var(--shadow-float);
}

/* The page behind fades toward the bar's colour. */
.pbx-prompt::backdrop {
  background: color-mix(in srgb, var(--bar) 70%, transparent);
}

.pbx-prompt-head {
  display: flex;
  align-items: center;
  gap: 12px;
}

.pbx-prompt-title {
  margin: 0;
  text-wrap: balance;
  color: var(--text);
  font-size: calc(15rem / 16);
  font-weight: 600;
}

.pbx-prompt-version {
  color: var(--muted);
  font-size: calc(12rem / 16);
}

.pbx-prompt-text {
  margin: 16px 0 0;
}

.pbx-prompt-label {
  margin: 16px 0 0;
  color: var(--muted);
  font-size: calc(13rem / 16);
  font-weight: 500;
}

/* What it can do, in a hairline box that scrolls past six. */
.pbx-prompt-list {
  max-height: 168px;
  margin: 6px 0 0;
  padding: 4px 0;
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: 6px;
  list-style: none;
  font-size: calc(13rem / 16);
}

.pbx-prompt-list li {
  padding: 4px 12px;
  overflow-wrap: anywhere;
}

.pbx-prompt-buttons {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 20px;
}
</style>
