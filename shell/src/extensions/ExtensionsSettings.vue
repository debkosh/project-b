<script setup>
import { computed, nextTick, onUnmounted, ref, watch } from 'vue';
import { send, state } from '@/apps/settings/state.js';
import Row from '@/apps/settings/Row.vue';
import { phone } from '@/phone.js';
import { offFor, onFor } from '@/sdk/extensions.js';
import Dialog from '@/ui/Dialog.vue';
import RowMenu from '@/ui/RowMenu.vue';
import { pushEscape } from '@/ui/escape.js';
import CanWords from './CanWords.vue';
import ExtensionIcon from './ExtensionIcon.vue';
import { details, extensions } from './state.js';

// The extension manager: what is installed, the ways to add one from this machine, and the
// way to the store. Go owns all of it; the page shows it and sends the user's changes back. A
// question, about an install or an update, is the shell's alone, over the window.
const view = computed(() => extensions.value || {});

// On a phone extensions are off until turned on here, by their flag, from the next start.
const flag = computed(() => state.flags.find((f) => f.id === 'extensions'));
const installed = computed(() => view.value.installed || []);
const pinned = (id) => (view.value.pinned || []).includes(id);

// The one extension whose details are open. Escape closes them while nothing above takes it.
const open = ref('');
let popDetails = null;
watch(open, (id) => {
  popDetails?.();
  popDetails = id ? pushEscape(() => (open.value = '')) : null;
});
onUnmounted(() => popDetails?.());

// The shell's word on one just added that doesn't fully work leads to its details.
watch(
  details,
  async (id) => {
    if (!id) return;
    details.value = '';
    open.value = id;
    await nextTick();
    list.value?.querySelector('.pbx-details')?.scrollIntoView({ block: 'nearest' });
    list.value?.querySelector('.pbx-scripts')?.scrollIntoView({ block: 'nearest' });
  },
  { immediate: true },
);

// Each row's menu, by extension, so a right-click on the row opens it.
const menus = {};

function items(e) {
  return [
    { label: open.value === e.id ? 'Hide details' : 'Details', run: () => (open.value = open.value === e.id ? '' : e.id) },
    ...(e.optionsPage && e.enabled ? [{ label: 'Options', run: () => send({ t: 'extensionOptions', extension: e.id }) }] : []),
    // A phone has no toolbar.
    !phone &&
      (pinned(e.id)
        ? { label: 'Unpin from toolbar', run: () => send({ t: 'extensionPin', extension: e.id, on: false }) }
        : { label: 'Pin to toolbar', run: () => send({ t: 'extensionPin', extension: e.id, on: true }) }),
    { separator: true },
    { label: 'Remove…', danger: true, run: () => (removing.value = e) },
  ].filter(Boolean);
}

// One whose update asks for more, or that the store marked, stays off until the question is
// answered: the switch says so.
function turn(e, box) {
  send({ t: 'extensionSetEnabled', extension: e.id, on: box.checked });
  if (e.asks?.length || (e.mark && !e.enabled)) box.checked = false;
}

// The extension being asked about before it is removed, with its data.
const removing = ref(null);
const list = ref(null);

// Removing takes the row away once Go says so; focus then goes to the row that took its
// place, or to Load unpacked… when none is left.
// problem is what an extension's details say doesn't work (ux, 2026-12-25): the part that couldn't
// start first, then the app on this computer it can't reach, then the panel our developer tools don't show.
function problem(e) {
  const says = [];
  if (e.failed) says.push("Part of it couldn't start. It probably needs something Project B doesn't have yet, so some or all of it won't work. An update may fix that.");
  if (e.needsApp) says.push("Project B can't connect it to its app on this computer yet, so some of it won't work.");
  if (e.panel === 'only') says.push("It works through a panel in the developer tools, and Project B doesn't show those yet.");
  if (e.panel === 'too') says.push("Its panel in the developer tools doesn't show in Project B yet.");
  return says.join(' ');
}

function remove() {
  const e = removing.value;
  const at = installed.value.findIndex((x) => x.id === e.id);
  removing.value = null;
  send({ t: 'extensionRemove', extension: e.id });
  const stop = watch(installed, async (now) => {
    if (now.some((x) => x.id === e.id)) return;
    stop();
    if (open.value === e.id) open.value = '';
    await nextTick();
    const buttons = list.value?.querySelectorAll('.ui-row-menu > .icon-button') || [];
    (buttons[Math.min(at, buttons.length - 1)] || document.getElementById('pbx-load-unpacked'))?.focus();
  });
}
</script>

<template>
  <div>
    <section v-if="phone && flag" aria-label="Use extensions">
      <div class="card">
        <Row label="Use extensions" hint="Experimental. Add extensions from the Chrome Web Store. They can read and change the pages you visit, as far as you allow each one." for="pbx-use">
          <template #default="{ named }">
            <input id="pbx-use" v-bind="named" type="checkbox" role="switch" class="switch" :checked="flag.value === 'on'" :aria-checked="String(flag.value === 'on')" @change="send({ t: 'setFlag', id: 'extensions', text: $event.target.checked ? 'on' : '' })" />
          </template>
        </Row>
        <Row v-if="flag.pending" :label="`Relaunch to turn extensions ${flag.value === 'on' ? 'on' : 'off'}. Your tabs come back.`">
          <button type="button" class="text-button" @click="send({ t: 'relaunch' })">Relaunch</button>
        </Row>
      </div>
    </section>

    <section v-if="extensions" aria-labelledby="pbx-installed">
      <div class="pbx-heading">
        <h2 id="pbx-installed">Installed</h2>
        <span v-if="!phone" class="pbx-adds">
          <button id="pbx-load-unpacked" type="button" class="text-button" @click="send({ t: 'extensionLoadUnpacked' })">Load unpacked…</button>
          <button type="button" class="text-button" @click="send({ t: 'extensionInstallPackage' })">Install package…</button>
        </span>
      </div>
      <div ref="list" class="card">
        <div v-if="view.error" class="row" role="alert">
          <span class="label pbx-error" :title="view.error">Couldn't add the extension.</span>
          <button type="button" class="text-button quiet" @click="send({ t: 'extensionDismissError' })">Dismiss</button>
        </div>
        <div v-if="!installed.length" class="row">
          <span class="label pbx-muted">No extensions installed</span>
        </div>
        <template v-for="e in installed" :key="e.id">
          <div
            class="row pbx-extension"
            :class="{ 'pbx-off': !e.enabled }"
            :aria-label="e.name"
            role="group"
            @contextmenu.prevent="menus[e.id]?.open()"
          >
            <ExtensionIcon :src="e.icon" :name="e.name" :size="24" />
            <span class="label">
              <span class="pbx-name" :title="e.name">{{ e.name }}</span>
              <span v-if="e.mark" class="secondary pbx-line">{{ e.enabled ? onFor(e.mark) : offFor(e.mark) }}</span>
              <span v-else-if="e.asks?.length" class="secondary pbx-line">Off: its update asks for more permissions</span>
              <span v-else-if="e.failed || e.needsApp || e.panel === 'only'" class="secondary pbx-line pbx-partly">
                {{ e.version }} ·
                <svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" aria-hidden="true"><circle cx="8" cy="8" r="6.5" /><path d="M8 4.75v3.75M8 11.25v.01" /></svg>
                {{ e.failed || e.needsApp ? "Doesn't fully work" : "Doesn't work" }} in Project B yet
              </span>
              <span v-else-if="e.scriptsOff" class="secondary pbx-line">{{ e.version }} · User scripts are off: allow them in Details</span>
              <span v-else class="secondary pbx-line" :title="e.description">{{ e.version }}<template v-if="e.description"> · {{ e.description }}</template></span>
            </span>
            <input
              type="checkbox"
              role="switch"
              class="switch"
              :aria-label="`${e.name} on`"
              :checked="e.enabled"
              :aria-checked="String(e.enabled)"
              @change="turn(e, $event.target)"
            />
            <RowMenu :ref="(m) => (menus[e.id] = m)" :label="`Actions for ${e.name}`" :items="items(e)" />
          </div>
          <dl v-if="open === e.id" class="pbx-details" :aria-label="`Details of ${e.name}`">
            <template v-if="e.failed || e.needsApp || e.panel">
              <dt>Problem</dt>
              <dd>{{ problem(e) }}</dd>
            </template>
            <template v-if="e.userScripts">
              <div class="pbx-option pbx-scripts">
                <dt>Allow user scripts</dt>
                <dd :id="`pbx-scripts-${e.id}`">Let it run scripts you add to it. Nobody has checked them, and they can read and change the pages they run on. Reload open pages to see it work.</dd>
                <dd class="pbx-option-switch"><input
                  type="checkbox"
                  role="switch"
                  class="switch"
                  :aria-label="`Allow user scripts in ${e.name}`"
                  :aria-describedby="`pbx-scripts-${e.id}`"
                  :checked="e.userScripts === 'on'"
                  :aria-checked="String(e.userScripts === 'on')"
                  @change="send({ t: 'extensionSetUserScripts', extension: e.id, on: $event.target.checked })"
                /></dd>
              </div>
            </template>
            <template v-if="e.notifications">
              <div class="pbx-option">
                <dt>Show notifications</dt>
                <dd :id="`pbx-notes-${e.id}`">Each one shows the extension's name. If none appear, allow Project B's notifications in System Settings.</dd>
                <dd class="pbx-option-switch"><input
                  type="checkbox"
                  role="switch"
                  class="switch"
                  :aria-label="`Show notifications from ${e.name}`"
                  :aria-describedby="`pbx-notes-${e.id}`"
                  :checked="e.notifications === 'on'"
                  :aria-checked="String(e.notifications === 'on')"
                  @change="send({ t: 'extensionSetNotifications', extension: e.id, on: $event.target.checked })"
                /></dd>
              </div>
            </template>
            <dt>ID</dt>
            <dd>{{ e.id }}</dd>
            <dt>Version</dt>
            <dd>{{ e.version }}</dd>
            <dt>Source</dt>
            <dd>{{ e.unpacked ? `Unpacked, from ${e.path}` : 'Package' }}</dd>
            <template v-if="e.can.length">
              <dt>It can</dt>
              <dd>
                <ul>
                  <li v-for="c in e.can" :key="c.words"><CanWords :can="c" /></li>
                </ul>
              </dd>
            </template>
            <dt v-else class="pbx-alone">No special access</dt>
            <template v-if="!phone">
              <dt>Toolbar button</dt>
              <dd>{{ e.hasAction ? 'Yes' : 'No' }}</dd>
            </template>
          </dl>
        </template>
      </div>
    </section>

    <!-- The store is a website: an extension is installed from its own page. -->
    <section v-if="extensions" aria-labelledby="pbx-store">
      <h2 id="pbx-store">Store</h2>
      <div class="card">
        <div class="row">
          <span class="label">Chrome Web Store</span>
          <button type="button" class="text-button" @click="send({ t: 'extensionOpenStore' })">Open</button>
        </div>
      </div>
    </section>

    <Dialog v-if="removing" :title="`Remove ${removing.name}?`" @close="removing = null">
      <p>Its data is deleted too.</p>
      <template #buttons>
        <button type="button" class="text-button" @click="removing = null">Cancel</button>
        <button type="button" class="text-button danger" @click="remove">Remove</button>
      </template>
    </Dialog>
  </div>
</template>

<style scoped>
/* The heading row: the ways to add an extension on its right, at the 30px every heading
   row has. */
.pbx-heading {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-height: 30px;
}

.pbx-heading h2 {
  flex: 1 1 auto;
}

/* With no room beside the heading, both go under it. */
.pbx-adds {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.pbx-error {
  color: var(--danger);
  font-weight: 400;
}

.pbx-muted {
  color: var(--muted);
  font-weight: 400;
}

.pbx-extension {
  gap: 12px;
}

.pbx-name,
.pbx-line {
  display: block;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

/* The words in the text's own ink: nothing here is the person's to mend. */
.pbx-partly {
  color: var(--text);
}

.pbx-partly svg {
  vertical-align: -2px;
}

/* A switched-off extension's icon and name fade, as its button does on the toolbar. */
.pbx-off :deep(.pbx-icon),
.pbx-off .pbx-name {
  opacity: 0.5;
}

/* The details open under their row, on the tint an open row has, lined up with the name. */
.pbx-details {
  display: grid;
  grid-template-columns: 120px 1fr;
  gap: 4px 16px;
  margin: 0;
  padding: 8px 16px 12px 52px;
  border-top: 1px solid var(--line);
  background: var(--accent-tint);
  font-size: calc(13rem / 16);
}

.pbx-details dt {
  color: var(--muted);
}

.pbx-details .pbx-alone {
  grid-column: 1 / -1;
}

.pbx-details dd {
  min-width: 0;
  margin: 0;
  overflow-wrap: anywhere;
}

.pbx-details ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

/* What a person can change here: a setting's row each, over the facts. */
.pbx-details .pbx-option {
  grid-column: 1 / -1;
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 2px 16px;
  align-items: center;
  margin-bottom: 4px;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--line);
}

/* A switch straight after a fact, as after Problem: the same line and room as between two switches. */
.pbx-details > dd + .pbx-option {
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px solid var(--line);
}

.pbx-details .pbx-option dt {
  color: var(--text);
}

.pbx-details .pbx-option dd {
  color: var(--muted);
}

.pbx-details .pbx-option .pbx-option-switch {
  grid-area: 1 / 2 / 3;
  display: flex;
}

.pbx-details + .row {
  border-top: 1px solid var(--line);
}

/* The card's corners stay round when the last row's details are open. */
.pbx-details:last-child {
  border-radius: 0 0 8px 8px;
}
</style>
