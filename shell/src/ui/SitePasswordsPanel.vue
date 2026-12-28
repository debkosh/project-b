<script setup>
import { hostName } from '@/names.js';
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { state } from '@/sdk/vue.js';
import { shortSaved as short, siteListFor, sitePasswordsPanel } from '@/sdk/sitePasswords.js';
import LineIcon from './LineIcon.vue';
import { pushEscape } from './escape.js';

// The site's saved passwords (docs/password-autofill.md, "The key, its panel and editing"),
// from a press on the key in the address field while the tab's site has some: a row per
// login, drawn as Settings' Passwords draws one, with Show, Copy and Edit, and Manage
// passwords… at its foot, which opens Settings there. What each does is the sdk's
// (sitePasswords.js); SitePasswordsPanel.svelte is this panel for the Svelte shells, with
// these styles. Nothing here fills the page. It hangs from the key, as the save panel does:
// the caller marks it the shell's and places it.
const props = defineProps({ tab: Object });
const emit = defineEmits(['close']);

const root = ref(null);
// The list Go sent for this tab, asked for anew each time the panel opens.
const list = computed(() => siteListFor(state, props.tab.id));
const site = computed(() => {
  if (list.value) return list.value.site;
  try {
    return hostName(props.tab.url);
  } catch {
    return '';
  }
});
const heading = computed(() => `Passwords for ${site.value}`);
const who = (l) => l.username || site.value;

const view = reactive({ shown: {}, said: {}, editing: null });
const panel = sitePasswordsPanel(props.tab.id, view, {
  pushEscape,
  focusEdit: () => nextTick(() => root.value?.querySelector('.ui-site-passwords-edit input')?.focus()),
});
const { show, copy, edit, stopEditing, saveEdit } = panel;
watch(() => state.sitePasswordAnswer, panel.answer);

function manage() {
  panel.manage();
  emit('close');
}
function outside(e) {
  if (!root.value?.contains(e.target) && !e.target.closest?.('[data-site-passwords-key]')) emit('close');
}
// Escape gives the keyboard back to the key the panel hangs from, as a menu gives it back to
// its button.
function escape() {
  const key = document.querySelector('[data-site-passwords-key]');
  emit('close');
  key?.focus();
}

let pop = null;
onMounted(() => {
  panel.open(state);
  pop = pushEscape(escape);
  document.addEventListener('pointerdown', outside, true);
  root.value?.focus();
});
onUnmounted(() => {
  pop();
  document.removeEventListener('pointerdown', outside, true);
  panel.close(state);
});
</script>

<template>
  <div ref="root" class="ui-site-passwords" role="dialog" :aria-label="heading" tabindex="-1">
    <h2 class="ui-site-passwords-head">{{ heading }}</h2>
    <p v-if="list?.check" class="ui-site-passwords-note">Showing or copying one asks for Touch ID or your password.</p>
    <div v-if="list" class="ui-site-passwords-list">
      <template v-for="l in list.logins" :key="l.id">
        <form v-if="view.editing?.id === l.id" class="ui-site-passwords-edit" :aria-label="`Edit ${who(l)}`" @submit.prevent="saveEdit">
          <label class="ui-site-passwords-label">
            <span>Username</span>
            <input v-model="view.editing.username" class="text-field" type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" />
          </label>
          <label class="ui-site-passwords-label">
            <span>Password</span>
            <input v-model="view.editing.password" class="text-field ui-site-passwords-mono" type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" />
          </label>
          <span v-if="view.said[l.id]" class="secondary" :class="{ 'ui-site-passwords-err': view.said[l.id].bad }" role="status">{{ view.said[l.id].text }}</span>
          <div class="ui-site-passwords-buttons">
            <button type="button" class="text-button" @click="stopEditing">Cancel</button>
            <button type="submit" class="text-button primary" :disabled="!view.editing.password">Save</button>
          </div>
        </form>
        <div v-else class="ui-site-passwords-row">
          <span class="ui-site-passwords-who">
            <span class="ui-site-passwords-name" :class="{ none: !l.username }" :title="l.username">{{ l.username || 'No username' }}</span>
            <span v-if="view.shown[l.id]" class="ui-site-passwords-secret">{{ view.shown[l.id] }}</span>
            <span v-else class="ui-site-passwords-dots" aria-hidden="true">••••••••••</span>
            <span v-if="l.savedFor" class="secondary ui-site-passwords-name" :title="l.savedFor">saved for {{ short(l.savedFor) }}</span>
            <span v-if="view.said[l.id]" class="secondary" :class="{ 'ui-site-passwords-err': view.said[l.id].bad }" role="status">{{ view.said[l.id].text }}</span>
          </span>
          <button type="button" class="icon-button" :aria-label="`${view.shown[l.id] ? 'Hide' : 'Show'} the password for ${who(l)}`" :title="view.shown[l.id] ? 'Hide password' : 'Show password'" :aria-pressed="!!view.shown[l.id]" @click="show(l)">
            <LineIcon :name="view.shown[l.id] ? 'eyeOff' : 'eye'" />
          </button>
          <button type="button" class="icon-button" :aria-label="`Copy the password for ${who(l)}`" title="Copy password" @click="copy(l)">
            <LineIcon name="copy" />
          </button>
          <button type="button" class="icon-button" :aria-label="`Edit ${who(l)}`" title="Edit password" @click="edit(l)">
            <LineIcon name="edit" />
          </button>
        </div>
      </template>
    </div>
    <hr class="ui-site-passwords-rule" />
    <button type="button" class="link ui-site-passwords-manage" @click="manage">Manage passwords…</button>
  </div>
</template>

<style>
/* The count at the corner of a shell's key while the site has saved logins: the shells'
   keys carry it, each in its own place. */
.ui-site-passwords-badge {
  position: absolute;
  right: -3px;
  bottom: -2px;
  min-width: calc(13 * var(--capped-rem) / 16);
  height: calc(13 * var(--capped-rem) / 16);
  padding: 0 3px;
  box-sizing: border-box;
  border-radius: 7px;
  background: var(--accent-fill);
  color: var(--on-accent);
  box-shadow: 0 0 0 1.5px var(--surface);
  font-size: calc(9 * var(--capped-rem) / 16);
  font-weight: 700;
  line-height: calc(13 * var(--capped-rem) / 16);
  text-align: center;
  pointer-events: none;
}

/* As the save panel: 340px, hanging from the key. */
.ui-site-passwords {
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
  outline: none;
  overflow-y: auto;
}

/* The logins scroll between the heading and Manage passwords, by the panel's edge. */
.ui-site-passwords-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 40px;
  margin: 0 -16px;
  padding: 0 16px;
  overflow-y: auto;
  overscroll-behavior: contain;
}

.ui-site-passwords-list > * {
  flex: none;
}

.ui-site-passwords-head {
  margin: 0;
  font-size: calc(14rem / 16);
  font-weight: 600;
  overflow-wrap: anywhere;
}

.ui-site-passwords-note {
  margin: 0 0 4px;
  color: var(--muted);
  font-size: calc(12rem / 16);
}

/* A login is one row: who it is, then Show and Copy. */
.ui-site-passwords-row {
  display: flex;
  align-items: center;
  gap: 4px;
  min-height: 40px;
}

.ui-site-passwords-who {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.ui-site-passwords-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ui-site-passwords-name.none {
  color: var(--muted);
}

.ui-site-passwords-dots {
  color: var(--muted);
  font-size: calc(12rem / 16);
  letter-spacing: 1px;
}

/* The password, once shown, under its username, as Settings' Passwords shows it: every
   character told apart, and all of it there, wrapped. */
.ui-site-passwords-secret {
  margin-top: 2px;
  overflow-wrap: anywhere;
  user-select: text;
  font:
    calc(13rem / 16) / calc(20rem / 16) ui-monospace,
    SFMono-Regular,
    Menlo,
    monospace;
}

/* A row being edited: its two fields, and Cancel and Save, on a tint that marks it as the
   mock draws it. */
.ui-site-passwords-edit {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0 -8px;
  padding: 8px;
  border-radius: 8px;
  background: var(--accent-tint);
}

.ui-site-passwords-label {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.ui-site-passwords-label > span {
  color: var(--muted);
  font-size: calc(12rem / 16);
}

.ui-site-passwords-label > .text-field {
  width: 100%;
}

.ui-site-passwords-mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}

.ui-site-passwords-buttons {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.ui-site-passwords-err {
  color: var(--danger);
}

.ui-site-passwords-rule {
  margin: 4px -16px;
  border: 0;
  border-top: 1px solid var(--line);
}

.ui-site-passwords-manage {
  align-self: flex-start;
  min-height: 28px;
}
</style>
