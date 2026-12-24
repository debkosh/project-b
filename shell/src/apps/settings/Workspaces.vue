<script setup>
import { computed, inject, nextTick, ref, watch } from 'vue';
import Dialog from '@/ui/Dialog.vue';
import LeavingLists from '@/ui/LeavingLists.vue';
import RowMenu from '@/ui/RowMenu.vue';
import Swatches from '@/ui/Swatches.vue';
import { next, paint, swatches } from '@/ui/hues.js';
import { useTints } from '@/ui/useTints.js';
import { send, state } from './state.js';

// The profile's workspaces, one at least: a list of rows, each with its colour, its name and
// the number of tabs open in it, and a menu to edit, move or delete it. New workspace and
// Edit open one dialog with the name and the colour; Delete asks first, saying what goes.
// Go owns the list and answers with it as it is now; it refuses a duplicate name and
// deleting the last one too, but the page says so first.

// The colours a workspace is offered: gulal's seven hues, then any with + (hues.js). A new
// one starts on the hue farthest from those in use, as Go's Main has the first.
// They are read again on a new palette, which brings them.
const tints = useTints();
const colors = computed(() => (tints.value, swatches()));

// Where the page's own heading names the list, its own gives way.
const titled = inject('settingsTitled', false);

const openTabs = (w) => state.workspaceTabs?.[w.id] || 0;

function tabs(w) {
  const n = openTabs(w);
  return n === 0 ? 'No tabs' : n === 1 ? '1 tab' : `${n} tabs`;
}

// The row menus by workspace id, so a right-click on a row opens its menu.
const menus = {};

function items(w, i) {
  return [
    { label: 'New tab in workspace', run: () => send({ t: 'openInWorkspace', id: w.id }) },
    { label: 'Edit…', run: () => edit(w) },
    { label: 'Move up', run: () => move(w, -1), disabled: i === 0 },
    { label: 'Move down', run: () => move(w, 1), disabled: i === state.workspaces.length - 1 },
    { separator: true },
    { label: 'Delete…', danger: true, run: () => send({ t: 'askWorkspace', id: w.id }), disabled: state.workspaces.length === 1 },
  ];
}

// The workspace being asked about before it is deleted. Delete… asks Go first which of its
// pages have unsaved work, and the question opens with the answer: at once, or in half a
// second for a page that hangs.
const deleting = ref(null);
watch(
  () => state.workspaceLoss,
  (loss) => (deleting.value = state.workspaces.find((w) => w.id === loss?.id) || null),
);
const list = ref(null);

// What deleting a workspace takes, in the confirm.
function lost(w) {
  const n = openTabs(w);
  // Those from one Arc profile share their sites' data, which stays while one of them does.
  const others = state.workspaces.filter((x) => w.sharesWith?.includes(x.id)).map((x) => x.name);
  if (others.length > 0) {
    const names = new Intl.ListFormat('en-GB').format(others);
    const stays = `Its cookies and site data stay, as ${names} ${others.length === 1 ? 'uses' : 'use'} them too.`;
    return n === 0 ? stays : `Its ${n} open ${n === 1 ? 'tab closes' : 'tabs close'}. ${stays}`;
  }
  if (n === 0) return 'Its cookies and site data are erased.';
  return `Its ${n} open ${n === 1 ? 'tab closes' : 'tabs close'}, and its cookies and site data are erased.`;
}

// The row goes once Go says so; focus then goes to the row that took its place, or the one
// above it at the end of the list.
function remove() {
  const w = deleting.value;
  const at = state.workspaces.findIndex((x) => x.id === w.id);
  deleting.value = null;
  send({ t: 'deleteWorkspace', id: w.id });
  const stop = watch(
    () => state.workspaces,
    async (now) => {
      if (now.some((x) => x.id === w.id)) return;
      stop();
      await nextTick();
      const buttons = list.value.querySelectorAll('.ui-row-menu > button');
      buttons[Math.min(at, buttons.length - 1)].focus();
    },
  );
}

// The row moves when Go answers, and the browser drops focus from a button that moves, so
// the moved row's menu button gets it back.
let moved = '';
function move(w, by) {
  moved = w.id;
  send({ t: 'moveWorkspace', id: w.id, by });
}
watch(
  () => state.workspaces,
  async () => {
    if (!moved) return;
    const id = moved;
    moved = '';
    await nextTick();
    if (document.activeElement === document.body) document.querySelector(`[data-workspace="${id}"] .ui-row-menu > button`)?.focus();
  },
);

// The dialog: editing is the workspace being edited, or null for a new one. Enter saves
// from anywhere in it, a swatch too.
const open = ref(false);
const editing = ref(null);
const name = ref('');
const color = ref('');
const error = ref('');
const nameInput = ref(null);

function create() {
  editing.value = null;
  name.value = '';
  color.value = next(state.workspaces.map((w) => w.color));
  show();
}

function edit(w) {
  editing.value = w;
  name.value = w.name;
  color.value = w.color;
  show();
}

async function show() {
  error.value = '';
  open.value = true;
  await nextTick();
  nameInput.value.focus();
  nameInput.value.select();
}

// Names are unique in the list whatever their case, as Go keeps them.
function validate(text) {
  if (!text) return 'A workspace needs a name';
  const same = state.workspaces.find((w) => w !== editing.value && w.name.toLowerCase() === text.toLowerCase());
  return same ? `There's already a workspace called ${same.name}` : '';
}

function onInput() {
  if (error.value) error.value = validate(name.value.trim());
}

function save() {
  const text = name.value.trim();
  error.value = validate(text);
  if (error.value) {
    nameInput.value.focus();
    return;
  }
  if (editing.value) send({ t: 'editWorkspace', id: editing.value.id, text, color: color.value });
  else send({ t: 'createWorkspace', text, color: color.value });
  open.value = false;
}

const title = computed(() => (editing.value ? 'Edit workspace' : 'New workspace'));
</script>

<template>
  <section aria-label="Workspaces">
    <div class="heading">
      <h2 v-if="!titled">Workspaces</h2>
      <button type="button" class="text-button" @click="create">New workspace…</button>
    </div>
    <div ref="list" class="card">
      <div
        v-for="(w, i) in state.workspaces"
        :key="w.id"
        class="row"
        :data-workspace="w.id"
        @contextmenu.prevent="menus[w.id]?.open()"
      >
        <span class="dot" :style="{ background: paint(w.color) }" aria-hidden="true"></span>
        <span class="label">
          <span class="name" :title="w.name">{{ w.name }}</span>
          <span class="secondary">{{ tabs(w) }}</span>
        </span>
        <RowMenu :ref="(m) => (menus[w.id] = m)" :items="items(w, i)" :label="`Actions for ${w.name}`" />
      </div>
    </div>
    <Dialog v-if="open" :title="title" @close="open = false">
      <form id="workspace-form" @submit.prevent="save" @keydown.enter.prevent="save">
        <div class="ui-dialog-part">
          <label for="workspace-name">Name</label>
          <input
            id="workspace-name"
            ref="nameInput"
            v-model="name"
            class="text-field"
            :class="{ invalid: error }"
            spellcheck="false"
            :aria-invalid="error ? 'true' : undefined"
            aria-describedby="workspace-name-error"
            @input="onInput"
          />
          <div v-if="error" id="workspace-name-error" class="text-field-error" role="alert">{{ error }}</div>
        </div>
        <div class="ui-dialog-part">
          <label>Colour</label>
          <Swatches v-model="color" :colors="colors" label="Colour" custom :item="name.trim() || 'Workspace'" />
        </div>
      </form>
      <template #buttons>
        <button type="button" class="text-button" @click="open = false">Cancel</button>
        <button type="submit" form="workspace-form" class="text-button primary">{{ editing ? 'Save' : 'Create' }}</button>
      </template>
    </Dialog>
    <Dialog v-if="deleting" :title="`Delete ${deleting.name}?`" @close="deleting = null">
      <p>{{ lost(deleting) }}</p>
      <div v-if="state.workspaceLoss.lists.length" class="loss"><LeavingLists :lists="state.workspaceLoss.lists" /></div>
      <template #buttons>
        <button type="button" class="text-button" @click="deleting = null">Cancel</button>
        <button type="button" class="text-button danger" @click="remove">Delete</button>
      </template>
    </Dialog>
  </section>
</template>

<style scoped>
/* The heading row is 30px high, as it is with no button. */
.heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  height: 30px;
}

.heading > .text-button {
  margin-left: auto;
}

.loss {
  margin-top: 12px;
}

.dot {
  flex: none;
  width: 12px;
  height: 12px;
  border-radius: 50%;
  box-shadow: inset 0 0 0 1px var(--line);
}

.name {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.text-field {
  width: 100%;
}
</style>
