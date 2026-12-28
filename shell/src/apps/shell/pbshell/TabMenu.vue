<script setup>
import { paint } from '@/ui/hues.js';
import { computed } from 'vue';
import { sleeps, sleepTab } from '@/sdk/sleep.js';
import { soundOf, toggleMute } from '@/sdk/sound.js';
import { soundPaths } from '@/ui/soundPaths.js';
import ContextMenu from '@/ui/ContextMenu.vue';
import { moveInSplit, separate, takeOut } from '@/ui/splitActions.js';
import { keyLabel, openPin, pinTab, send, state, tabLabel, unpin } from '@/sdk/vue.js';
import { groupLabel } from './groups.js';
import { closeMenu, menu } from './menu.js';
import { choices, folderChoices } from './pins.js';
import { view } from './state.js';
import { gap, roomBeside, splitWithActive } from './splits.js';
import { splitOf } from '@/sdk/splits.js';

// A tab's own menu, a pin's with no tab here, or a folder's of pins, by a right-click on it
// or Shift+F10: the design system's context menu (docs/design-system.md, Context menus).
// What it does is Go's: actions that act on the active tab run once the tab is made active.

const tab = computed(() => (menu.kind === 'tab' ? state.tabs.find((t) => t.id === menu.id) || null : null));

const pin = computed(() => (menu.kind === 'pin' ? state.pins.find((p) => p.id === menu.id) || null : null));

const icons = {
  rename: '<path d="M3 13l.7-2.8 7-7a1.4 1.4 0 0 1 2 2l-7 7zM9.5 4.4l2 2"/>',
  duplicate: '<rect x="5.5" y="5.5" width="8" height="8" rx="1.5"/><path d="M10.5 5.5V3.5A1 1 0 0 0 9.5 2.5h-6a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2"/>',
  group: '<rect x="2" y="4" width="8" height="8" rx="1.5"/><path d="M12 5v6M14 6.5v3"/>',
  workspace: '<circle cx="8" cy="8" r="5.5"/>',
  window: '<rect x="2.5" y="3" width="11" height="10" rx="1.5"/><path d="M2.5 6h11"/>',
  split: '<rect x="2.5" y="3" width="11" height="10" rx="1.5"/><path d="M8 3v10"/>',
  pin: '<path d="M6 2.5h4M7 2.5v4L4.5 9h7L9 6.5v-4M8 9v4.5"/>',
  sleep: '<path d="M13.2 9.8A5.8 5.8 0 0 1 6.2 2.8a5.8 5.8 0 1 0 7 7z"/>',
  close: '<path d="m4.5 4.5 7 7M11.5 4.5l-7 7"/>',
};

// run makes the tab active when an action needs it to be, then sends msg.
const onTab = (t, msg) => () => {
  if (t.id !== state.active) send({ t: 'activateTab', id: t.id });
  send(msg);
};

const items = computed(() => {
  const p = pin.value;
  if (p?.isFolder) return folderChoices(p);
  // A pin's name and folder are the sidebar's: the strip draws no folders, and names nothing.
  const inSidebar = state.prefs.tabLayout !== 'horizontal';
  if (p) return [{ label: 'Open', run: () => openPin(p.id) }, ...(inSidebar ? choices(p) : []), { separator: true }, { label: 'Unpin', icon: icons.pin, run: () => unpin(p.id) }];
  const t = tab.value;
  if (!t) return [];
  const own = t.pin && state.pins.find((x) => x.id === t.pin);
  // The groups a tab can join: its window's, in its workspace, but its own.
  const groups = (state.groups || []).filter((g) => g.id !== t.group && state.tabs.find((x) => x.id === g.tabs[0])?.workspace === t.workspace);
  const elsewhere = (state.workspaces || []).filter((w) => w.id !== t.workspace);
  // The other tabs this window lists: the workspace shown's, or all.
  const others = state.tabs.filter((x) => x.id !== t.id && (view.workspace === null || x.workspace === view.workspace));
  // Moving a tab in its split or taking it out, or splitting the active page with it, for whom a drag is
  // no way to (docs/split-view.md).
  const split = state.platform === 'android' ? null : splitOf(state, t.id);
  const side = split ? '' : roomBeside(t);
  const out = [
    ...(split
      ? [
          ...moveInSplit(split, t.id, document.querySelector('.stage'), gap),
          { label: 'Take Out of Split', icon: icons.split, run: () => takeOut(t.id) },
          { label: 'Separate All', run: () => separate(split.id) },
          { separator: true },
        ]
      : side
        ? [{ label: 'Open in Split', icon: icons.split, run: () => splitWithActive(t, side) }, { separator: true }]
        : []),
    { label: 'Duplicate Tab', icon: icons.duplicate, key: keyLabel('tab.duplicate'), run: onTab(t, { t: 'run', text: 'tab.duplicate' }) },
    ...(own && inSidebar ? choices(own) : []),
    ...(t.pin || !t.url ? [] : [{ label: 'Rename…', icon: icons.rename, key: keyLabel('tab.rename'), run: () => send({ t: 'askTabName', id: t.id }) }]),
    // Go pins a web tab with an address: not a tab of ours, nor one with nothing in it yet.
    t.pin
      ? { label: 'Unpin Tab', icon: icons.pin, key: keyLabel('tab.pin'), run: () => unpin(t.pin) }
      : { label: 'Pin Tab', icon: icons.pin, key: keyLabel('tab.pin'), disabled: !t.url || !!t.page, run: () => pinTab(t.id) },
  ];
  if (soundOf(t)) out.push({ label: t.muted ? 'Unmute Tab' : 'Mute Tab', icon: `<path d="${soundPaths[t.muted ? 'sound' : 'muted']}"/>`, key: keyLabel('tab.mute'), run: () => toggleMute(t) });
  if (sleeps(state, t)) out.push({ label: 'Put Tab to Sleep', icon: icons.sleep, run: () => sleepTab(t) });
  // A pinned tab is in no group (docs/windows.md, "Pinned tabs").
  if (!t.pin) out.push(
    {
      label: 'Add Tab to Group',
      icon: icons.group,
      items: [
        { label: 'New Group', run: () => send({ t: 'createGroup', ids: [t.id] }) },
        ...groups.map((g) => ({ label: groupLabel(g), dot: paint(g.color), run: () => send({ t: 'addToGroup', id: t.id, group: g.id }) })),
      ],
    },
  );
  if (t.group) out.push({ label: 'Remove from Group', run: () => send({ t: 'removeFromGroup', id: t.id }) });
  // A tab's workspace is fixed (docs/workspaces.md): another workspace gets the same address
  // in a tab of its own.
  if (elsewhere.length && t.url) {
    out.push({
      label: 'Open in Workspace',
      icon: icons.workspace,
      items: elsewhere.map((w) => ({ label: w.name, dot: paint(w.color), run: () => send({ t: 'newTab', workspace: w.id, text: t.url }) })),
    });
  }
  out.push(
    { label: 'Move Tab to New Window', icon: icons.window, key: keyLabel('tab.moveToNewWindow'), disabled: state.tabs.length < 2, run: onTab(t, { t: 'run', text: 'tab.moveToNewWindow' }) },
    { separator: true },
    { label: 'Close Tab', icon: icons.close, key: t.id === state.active ? keyLabel('tab.close') : '', run: () => send({ t: 'closeTab', id: t.id }) },
    { label: 'Close Other Tabs', disabled: !others.length, run: () => send({ t: 'closeTabs', ids: others.map((x) => x.id) }) },
  );
  return out;
});

const label = computed(() => (pin.value ? pin.value.title || pin.value.url : tab.value ? `Tab ${tabLabel(tab.value)}` : 'Tab'));
</script>

<template>
  <ContextMenu
    v-if="tab || pin"
    :key="menu.kind + menu.id"
    v-shell
    :items="items"
    :x="menu.x"
    :y="menu.y"
    :label="label"
    :keyboard="menu.keyboard"
    @close="closeMenu"
  />
</template>
