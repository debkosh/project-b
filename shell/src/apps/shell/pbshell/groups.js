// Go's tab groups (docs/groups.md) as the standard shell lays them out: each group once,
// where its first tab is in the window's order, holding its tabs in the group's own order.
// A collapsed group shows only its active tab, or that one's split, if it holds the active one.

import { splitOf, tabsOf } from '@/sdk/splits.js';

import { pinRows, tabLabel } from '@/sdk/vue.js';

// groupLabel is what a group's header says: its name, or how many tabs it has.
export function groupLabel(g) {
  return g.name || `${g.tabs.length} ${g.tabs.length === 1 ? 'tab' : 'tabs'}`;
}

// stillShown is the ids of the tabs a collapsed group shows after its header if it holds them:
// the active one, and all in its split, which is one row.
function stillShown(state) {
  const split = splitOf(state, state.active);
  return split ? tabsOf(split.root) : [state.active];
}

// hiddenTabs is the tabs a collapsed group hides, each {tab, label} for its sound mark.
export function hiddenTabs(state, g) {
  const shown = stillShown(state);
  return state.tabs.filter((t) => g.tabs.includes(t.id) && !shown.includes(t.id)).map((tab) => ({ tab, label: tabLabel(tab) }));
}

// entries turns the window's tabs into what the list draws, in order. First Go's pins
// (docs/windows.md, "Pinned tabs"): { tab, pin } for one with its tab in this window,
// { pin } for one without, then { pinsEnd } once if there were any. With folders, as the
// sidebar has them, each has its depth, and there are { folder, depth } for a folder of pins
// and { empty, emptyIn, depth } under an open one, emptyIn, with nothing in it; the strip leaves folders out.
// Then { tab } for a tab in no group, and { group, tabs } for a group, tabs being the ones it
// shows. With workspace, only that workspace's; a group is in one workspace, so it comes
// whole or not at all.
export function entries(state, workspace = null, folders = false) {
  const shown = workspace === null ? state.tabs : state.tabs.filter((t) => t.workspace === workspace);
  const pins = (state.pins || []).filter((p) => workspace === null || p.workspace === workspace);
  const tabOf = (pin) => shown.find((t) => t.pin === pin.id);
  const row = (pin, depth) => ({ pin, depth, ...(tabOf(pin) && { tab: tabOf(pin) }) });
  const out = folders
    ? pinRows(pins, (p) => tabOf(p)?.id === state.active).map((r) => (r.empty ? { empty: r.key, emptyIn: r.empty, depth: r.depth } : r.pin.isFolder ? { folder: r.pin, depth: r.depth } : row(r.pin, r.depth)))
    : pins.filter((p) => !p.isFolder).map((p) => row(p, 0));
  if (out.length) out.push({ pinsEnd: true });
  const byId = new Map(shown.map((t) => [t.id, t]));
  const groups = new Map((state.groups || []).map((g) => [g.id, g]));
  const done = new Set();
  for (const tab of shown) {
    if (tab.pin) continue;
    const g = tab.group && groups.get(tab.group);
    if (!g) {
      out.push({ tab });
      continue;
    }
    if (done.has(g.id)) continue;
    done.add(g.id);
    const all = g.tabs.map((id) => byId.get(id)).filter(Boolean);
    const open = stillShown(state);
    const tabs = g.collapsed ? all.filter((t) => open.includes(t.id)) : all;
    out.push({ group: g, tabs });
  }
  return out;
}
