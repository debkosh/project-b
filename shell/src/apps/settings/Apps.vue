<script setup>
import { inject, nextTick, ref } from 'vue';
import Dialog from '@/ui/Dialog.vue';
import RowMenu from '@/ui/RowMenu.vue';
import { siteName } from '@/names.js';
import { phone } from '@/phone.js';
import { send, state } from './state.js';

// The sites installed as apps (docs/web-apps.md): a row each, with its icon, its name, and its
// site and workspace, a button that opens it, and a menu to rename it, see its site's settings
// or remove it. Go owns the list and answers with it as it is now.

// Where the page's own heading names the list, its own gives way.
const titled = inject('settingsTitled', false);

// The row menus by app id, so a right-click on a row opens its menu.
const menus = {};

function where(a) {
  const w = state.workspaces.length > 1 && state.workspaces.find((x) => x.id === a.workspace);
  return siteName(a.site) + (w ? ` · ${w.name}` : '');
}

const items = (a) => [
  { label: 'Rename…', run: () => rename(a) },
  { label: 'Site settings', run: () => send({ t: 'appSite', id: a.id }) },
  { separator: true },
  { label: 'Remove…', danger: true, run: () => (removing.value = a) },
];

const renaming = ref(null);
const name = ref('');
const field = ref(null);

async function rename(a) {
  renaming.value = a;
  name.value = a.name;
  await nextTick();
  field.value.focus();
  field.value.select();
}

function save() {
  const text = name.value.trim();
  if (!text) return;
  send({ t: 'renameApp', id: renaming.value.id, name: text });
  renaming.value = null;
}

const removing = ref(null);

function remove() {
  send({ t: 'removeApp', id: removing.value.id });
  removing.value = null;
}
</script>

<template>
  <section aria-label="Apps">
    <h2 v-if="!titled">Apps</h2>
    <div class="card">
      <div v-if="!state.apps.length" class="row empty">{{ phone ? "No apps yet. Add one to your Home screen from a site's menu." : "No apps yet. Install one from a site's ☰ menu." }}</div>
      <div v-for="a in state.apps" :key="a.id" class="row" :data-app="a.id" @contextmenu.prevent="menus[a.id]?.open()">
        <img class="icon" :src="a.icon" alt="" />
        <span class="label">
          <span class="name" :title="a.name">{{ a.name }}</span>
          <span class="secondary">{{ where(a) }}</span>
        </span>
        <button type="button" class="text-button" :aria-label="`Open ${a.name}`" @click="send({ t: 'openApp', id: a.id })">Open</button>
        <RowMenu :ref="(m) => (menus[a.id] = m)" :items="items(a)" :label="`Actions for ${a.name}`" />
      </div>
    </div>
    <Dialog v-if="renaming" :title="`Rename ${renaming.name}`" @close="renaming = null">
      <form id="app-form" @submit.prevent="save">
        <div class="ui-dialog-part">
          <label for="app-name">Name</label>
          <input id="app-name" ref="field" v-model="name" class="text-field" spellcheck="false" />
        </div>
      </form>
      <template #buttons>
        <button type="button" class="text-button" @click="renaming = null">Cancel</button>
        <button type="submit" form="app-form" class="text-button primary" :disabled="!name.trim()">Save</button>
      </template>
    </Dialog>
    <Dialog v-if="removing" :title="`Remove ${removing.name}?`" @close="removing = null">
      <!-- Android lets no app take an icon off the Home screen, its own neither. -->
      <p class="stays"><template v-if="phone">Its Home screen icon stays until you remove it. </template>You stay signed in to {{ siteName(removing.site) }}.</p>
      <template #buttons>
        <button type="button" class="text-button" @click="removing = null">Cancel</button>
        <button type="button" class="text-button danger" @click="remove">Remove</button>
      </template>
    </Dialog>
  </section>
</template>

<style scoped>
.icon {
  flex: none;
  width: 32px;
  height: 32px;
  border-radius: 7px;
  object-fit: contain;
}

.name {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* An empty list is one muted row. */
.stays,
.empty {
  color: var(--muted);
}

.text-field {
  width: 100%;
}
</style>
