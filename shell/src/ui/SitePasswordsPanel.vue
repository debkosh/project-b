<script setup>
import { hostName } from '@/names.js';
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { send, state } from '@/sdk/vue.js';
import LineIcon from './LineIcon.vue';
import { pushEscape } from './escape.js';
import { PASSWORD_WHY as WHY } from './passwordWhy.js';

// The site's saved passwords (docs/password-autofill.md, "The key, its panel and editing"),
// from a press on the key in the address field while the tab's site has some: a row per
// login, drawn as Settings' Passwords draws one, with Show and Copy, and Manage passwords…
// at its foot, which opens Settings there. Go lists the logins with no password. Show
// brings a password to its row until it is hidden again, the panel closes, or the check
// that showed it holds no more; Copy never brings it here, Go puts it on the clipboard. The
// device checks the person at the first of them, and Go holds that check for this panel:
// its opening and its closing tell Go, which ends it. Edit, after the same check, turns a row
// into its Username and Password, with Cancel and Save; one row at a time, and Escape is
// Cancel while one is open. Nothing here fills the page. It hangs from the key, as the save
// panel does: the caller marks it the shell's and places it.
const props = defineProps({ tab: Object });
const emit = defineEmits(['close']);

const root = ref(null);
// The list Go sent for this tab, asked for anew each time the panel opens.
const list = computed(() => (state.sitePasswordsList?.tab === props.tab.id ? state.sitePasswordsList : null));
const site = computed(() => {
  if (list.value) return list.value.site;
  try {
    return hostName(props.tab.url);
  } catch {
    return '';
  }
});
const heading = computed(() => `Passwords for ${site.value}`);
// A login saved for another host of the site says which, as the fill list does: a long
// host keeps its two ends, where the site is, and loses its middle.
const short = (host) => (host.length > 24 ? `${host.slice(0, 9)}…${host.slice(-14)}` : host);
const who = (l) => l.username || site.value;

// What a row shows of itself: its password, while shown, and a line that answers the last
// press, "Password copied" or why a password didn't open (Passwords.vue's own).
const shown = reactive({});
const said = reactive({});
const show = (l) => (shown[l.id] ? delete shown[l.id] : send({ t: 'sitePasswordShow', tab: props.tab.id, login: l.id }));
const copy = (l) => send({ t: 'sitePasswordCopy', tab: props.tab.id, login: l.id });

// Go's answers, to this window alone. A check the person said no to says nothing.
const saidFor = {};
function say(id, text, bad) {
  said[id] = { text, bad };
  clearTimeout(saidFor[id]);
  if (!bad) saidFor[id] = setTimeout(() => delete said[id], 2000);
}
// The row being edited, {id, username, password}, or null. Its Escape is Cancel.
const editing = ref(null);
let popEdit = null;
const edit = (l) => send({ t: 'sitePasswordEdit', tab: props.tab.id, login: l.id });
function stopEditing() {
  editing.value = null;
  popEdit?.();
  popEdit = null;
}
function saveEdit() {
  const e = editing.value;
  if (e.password) send({ t: 'sitePasswordSave', tab: props.tab.id, login: e.id, username: e.username, password: e.password });
}
// A password shown goes back to dots, and a row being edited closes unsaved, when the check
// that opened it holds no more.
function hideShown() {
  Object.keys(shown).forEach((id) => delete shown[id]);
  stopEditing();
}
let heldFor = 0;
function heldUntil(ms) {
  clearTimeout(heldFor);
  if (ms) heldFor = setTimeout(hideShown, Math.max(0, ms - Date.now()));
}
watch(
  () => state.sitePasswordAnswer,
  (m) => {
    if (!m) return;
    if (m.heldUntil !== undefined) heldUntil(m.heldUntil);
    if (m.error) {
      // A name another login has, or no password, leaves the row open to be put right.
      if (m.t === 'sitePasswordSaved' && m.error !== 'taken' && m.error !== 'empty') stopEditing();
      if (m.error !== 'denied') say(m.id, WHY[m.error] || WHY.failed, true);
    } else if (m.t === 'sitePasswordEditing') {
      delete said[m.id];
      delete shown[m.id];
      stopEditing();
      editing.value = { id: m.id, username: m.username, password: m.password };
      popEdit = pushEscape(stopEditing);
      nextTick(() => root.value?.querySelector('.ui-site-passwords-edit input')?.focus());
    } else if (m.t === 'sitePasswordSaved') {
      stopEditing();
      say(m.id, 'Saved', false);
    } else if (m.t === 'sitePasswordShown') {
      delete said[m.id];
      shown[m.id] = m.password;
    } else {
      say(m.id, 'Password copied', false);
    }
  },
);

function manage() {
  send({ t: 'passwordsManage' });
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
  state.sitePasswordsList = null;
  state.sitePasswordAnswer = null;
  send({ t: 'sitePasswordsList', tab: props.tab.id });
  pop = pushEscape(escape);
  document.addEventListener('pointerdown', outside, true);
  root.value?.focus();
});
onUnmounted(() => {
  popEdit?.();
  pop();
  document.removeEventListener('pointerdown', outside, true);
  Object.values(saidFor).forEach(clearTimeout);
  clearTimeout(heldFor);
  state.sitePasswordAnswer = null;
  send({ t: 'sitePasswordsClosed' });
});
</script>

<template>
  <div ref="root" class="ui-site-passwords" role="dialog" :aria-label="heading" tabindex="-1">
    <h2 class="ui-site-passwords-head">{{ heading }}</h2>
    <p v-if="list?.check" class="ui-site-passwords-note">Showing or copying one asks for Touch ID or your password.</p>
    <template v-if="list">
      <template v-for="l in list.logins" :key="l.id">
        <form v-if="editing?.id === l.id" class="ui-site-passwords-edit" :aria-label="`Edit ${who(l)}`" @submit.prevent="saveEdit">
          <label class="ui-site-passwords-label">
            <span>Username</span>
            <input v-model="editing.username" class="text-field" type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" />
          </label>
          <label class="ui-site-passwords-label">
            <span>Password</span>
            <input v-model="editing.password" class="text-field ui-site-passwords-mono" type="text" spellcheck="false" autocapitalize="off" autocorrect="off" autocomplete="off" />
          </label>
          <span v-if="said[l.id]" class="secondary" :class="{ 'ui-site-passwords-err': said[l.id].bad }" role="status">{{ said[l.id].text }}</span>
          <div class="ui-site-passwords-buttons">
            <button type="button" class="text-button" @click="stopEditing">Cancel</button>
            <button type="submit" class="text-button primary" :disabled="!editing.password">Save</button>
          </div>
        </form>
        <div v-else class="ui-site-passwords-row">
          <span class="ui-site-passwords-who">
            <span class="ui-site-passwords-name" :class="{ none: !l.username }" :title="l.username">{{ l.username || 'No username' }}</span>
            <span v-if="shown[l.id]" class="ui-site-passwords-secret">{{ shown[l.id] }}</span>
            <span v-else class="ui-site-passwords-dots" aria-hidden="true">••••••••••</span>
            <span v-if="l.savedFor" class="secondary ui-site-passwords-name" :title="l.savedFor">saved for {{ short(l.savedFor) }}</span>
            <span v-if="said[l.id]" class="secondary" :class="{ 'ui-site-passwords-err': said[l.id].bad }" role="status">{{ said[l.id].text }}</span>
          </span>
          <button type="button" class="icon-button" :aria-label="`${shown[l.id] ? 'Hide' : 'Show'} the password for ${who(l)}`" :title="shown[l.id] ? 'Hide password' : 'Show password'" :aria-pressed="!!shown[l.id]" @click="show(l)">
            <LineIcon :name="shown[l.id] ? 'eyeOff' : 'eye'" />
          </button>
          <button type="button" class="icon-button" :aria-label="`Copy the password for ${who(l)}`" title="Copy password" @click="copy(l)">
            <LineIcon name="copy" />
          </button>
          <button type="button" class="icon-button" :aria-label="`Edit ${who(l)}`" title="Edit password" @click="edit(l)">
            <LineIcon name="edit" />
          </button>
        </div>
      </template>
    </template>
    <hr class="ui-site-passwords-rule" />
    <button type="button" class="link ui-site-passwords-manage" @click="manage">Manage passwords…</button>
  </div>
</template>

<style>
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
