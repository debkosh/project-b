<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { state, vQuestion } from '@/sdk/vue.js';
import { answerSave, savedShown, saveTitle, savesAsUpdate, showSaved } from '@/sdk/passwords.js';
import { pushEscape } from './escape.js';

// The offer to save a password (docs/password-autofill.md), after a sign-in went through:
// the username, in a field the person may correct, the password as dots, which Show shows
// as the person typed it a moment ago, and Save or Update, Not now, and Never for this site.
// The field doesn't take the focus, Save keeps it, so Enter saves, after the first half second,
// in which nothing on it takes a press (sdk/question.js); Enter in the
// field saves too. A name the site already has a login for (offer.usernames) is Update.
// Escape or a press outside only closes it: the offer waits at the key in the address
// field, which brings it back, until it is answered. It hangs from that key, as the star's panel hangs
// from the star: the caller marks it the shell's and places it.
const props = defineProps({ offer: Object });
const emit = defineEmits(['close']);

const root = ref(null);
const primary = ref(null);
const shown = computed(() => savedShown(state, props.offer));
const showing = ref(false);
const username = ref(props.offer.username);
const update = computed(() => savesAsUpdate(props.offer, username.value));
const title = computed(() => saveTitle(props.offer, username.value));

// The answer carries the name in the field, which Save saves under, changed or not.
function answer(choice) {
  answerSave(props.offer, choice, username.value);
  emit('close');
}
function show() {
  showing.value = !showing.value;
  if (showing.value && !shown.value) showSaved(props.offer);
}
function outside(e) {
  if (!root.value?.contains(e.target) && !e.target.closest?.('[data-password-key]')) emit('close');
}

let pop = null;
onMounted(() => {
  pop = pushEscape(() => emit('close'));
  document.addEventListener('pointerdown', outside, true);
  primary.value?.focus();
});
onUnmounted(() => {
  pop();
  document.removeEventListener('pointerdown', outside, true);
});
</script>

<template>
  <form ref="root" v-question="{ key: offer.id }" class="ui-password-save" role="dialog" :aria-label="title" @submit.prevent.stop="answer('save')">
    <h2 class="ui-password-save-head">{{ title }}</h2>
    <p class="ui-password-save-site">For <b>{{ offer.site }}</b></p>
    <label class="ui-password-save-label">
      <span>Username</span>
      <input v-model="username" class="text-field" type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" />
    </label>
    <div class="ui-password-save-label">
      <span>Password</span>
      <div class="ui-password-save-row">
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M5 7V5a3 3 0 0 1 6 0v2M3.75 7h8.5v6.5h-8.5z" />
        </svg>
        <span class="ui-password-save-value" :class="{ secret: showing && shown }">{{ showing && shown ? shown : '••••••••' }}</span>
        <button type="button" class="text-button quiet ui-password-save-show" :aria-label="showing ? 'Hide the password' : 'Show the password'" @click="show">{{ showing ? 'Hide' : 'Show' }}</button>
      </div>
    </div>
    <div class="ui-password-save-buttons">
      <button type="button" class="text-button quiet never" @click="answer('never')">Never for this site</button>
      <button type="button" class="text-button" @click="answer('dismiss')">Not now</button>
      <button ref="primary" type="submit" class="text-button primary">{{ update ? 'Update' : 'Save' }}</button>
    </div>
  </form>
</template>

<style>
.ui-password-save {
  display: flex;
  flex-direction: column;
  gap: 8px;
  width: 340px;
  max-width: calc(100vw - 16px);
  box-sizing: border-box;
  padding: 16px;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 8px;
  box-shadow: var(--shadow-float);
  color: var(--text);
}

.ui-password-save-head {
  margin: 0;
  font-size: calc(14rem / 16);
  font-weight: 600;
}

.ui-password-save-site {
  margin: 0 0 4px;
  color: var(--muted);
  font-size: calc(12rem / 16);
}

.ui-password-save-site b {
  color: var(--text);
  font-weight: 600;
}

.ui-password-save-label {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.ui-password-save-label > span {
  color: var(--muted);
  font-size: calc(12rem / 16);
}

.ui-password-save-label > .text-field {
  width: 100%;
}

.ui-password-save-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 32px;
}

.ui-password-save-row > svg {
  flex: none;
  color: var(--icon);
}

/* Show is an action, in the accent as the phone's is, not the quiet grey that reads as off. */
.ui-password-save-show.text-button.quiet,
.ui-password-save-show.text-button.quiet:hover:not(:disabled) {
  color: var(--accent);
}

.ui-password-save-value {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ui-password-save-value.secret {
  font:
    calc(13rem / 16)/20px ui-monospace,
    SFMono-Regular,
    Menlo,
    monospace;
  user-select: text;
}

.ui-password-save-buttons {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 8px;
}

.ui-password-save-buttons .never {
  margin-right: auto;
  margin-left: -8px;
}
</style>
