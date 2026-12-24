// Curve's model over Go's state: the Spaces, what the sidebar lists in the Space shown, the
// Favorites and pinned tabs, and the split views. docs/arshell.md says why it is shaped so.
//
// - A Space is a workspace, one to one, Main among them. The Space shown is the active
//   tab's: there is no other "current Space" to disagree with Go.
// - Favorites are kept for the profile (saveProfileData), per Space, by address: they
//   outlive a restart, and every window shows the same.
// - Pinned tabs are Go's pins, a Space's its workspace's; a pin's tab is the one whose pin
//   is its id (docs/windows.md, "Pinned tabs").
// - A split is this window's own data: tabs shown side by side, naming tabs by id.

import { activeTab, closePinFolder, focusPage, newPinFolder, saveData, saveProfileData, send, state as go } from '@/sdk/svelte.svelte.js';
import { hostName } from '@/names.js';

const MAX_FAVORITES = 12;
const MAX_SPLIT = 4;

// What only this window keeps (saveData): the sidebar's width and whether it shows, the tab
// each Space last showed, and the splits.
export const win = $state({ width: 240, hidden: false, last: {}, splits: [] });

// The least the sidebar can be for its top row to fit: past the Mac's window buttons, or with
// our own at its end, off the Mac. One saved narrower is drawn at the least and stays saved.
export const leastWidth = () => (go.platform === 'mac' ? 216 : 244);
export const sidebarWidth = () => Math.max(win.width, leastWidth());

// What is open over the window: the Command Bar, a menu, a dialog, and a short notice.
// created is how many workspaces there were when New Space asked Go for one.
export const ui = $state({ bar: null, menu: null, dialog: null, toast: '', created: null, barBottom: 0 });

// The tabs most recently shown, newest first, for Add to Split View.
let recent = [];
// What the next new tab is for: joining a split beside a tab.
let pending = null;
// Every tab id seen, so a new one is known as new.
let known = new Set();
let saved = '';

// --- Spaces ---------------------------------------------------------------------------

// spaces is every Space: the profile's workspaces, in the user's order.
export function spaces() {
  return go.workspaces;
}

// spaceOf is the id of a tab's Space: its workspace's, which is "" for Main.
export const spaceOf = (tab) => tab.workspace || '';

// spaceId is the Space shown: the active tab's workspace.
export function spaceId() {
  return spaceOf(activeTab(go));
}

export function space() {
  return spaces().find((s) => s.id === spaceId()) || { id: spaceId(), name: '', color: '' };
}

// tabsIn is a Space's tabs in Go's order.
export function tabsIn(id) {
  return go.tabs.filter((t) => spaceOf(t) === id);
}

// showSpace shows a Space: the tab it showed last, else its first, else a new tab in it.
export function showSpace(id) {
  if (id === spaceId()) return;
  const tabs = tabsIn(id);
  const last = tabs.find((t) => t.id === win.last[id]) || tabs[0];
  if (last) send({ t: 'activateTab', id: last.id });
  else send({ t: 'newTab', workspace: id });
}

// stepSpace shows the Space by places before or after the one shown, round the list.
export function stepSpace(by) {
  const list = spaces();
  const i = list.findIndex((s) => s.id === spaceId());
  showSpace(list[(i + by + list.length) % list.length].id);
}

// --- What the profile keeps -------------------------------------------------------------

function kept() {
  return { favorites: go.profileData?.favorites || {} };
}

function keep(change) {
  const next = structuredClone($state.snapshot(kept()));
  change(next);
  saveProfileData(next);
}

const entryOf = (tab) => ({ url: tab.url, title: tab.title, favicon: tab.favicon || '' });

const hostOf = (url) => {
  try {
    return hostName(url);
  } catch {
    return '';
  }
};

// --- Favorites --------------------------------------------------------------------------

export function favorites(id = spaceId()) {
  return kept().favorites[id] || [];
}

// favoriteTab is the tab a Favorite stands for in its Space: one at its address, else one
// on its site.
export function favoriteTab(fav, id = spaceId()) {
  const tabs = tabsIn(id);
  return tabs.find((t) => t.url === fav.url) || tabs.find((t) => hostOf(t.url) && hostOf(t.url) === hostOf(fav.url));
}

export function isFavorite(tab) {
  return favorites(spaceOf(tab)).some((f) => f.url === tab.url);
}

export function addFavorite(tab) {
  if (!tab.url || isFavorite(tab)) return;
  if (favorites(spaceOf(tab)).length >= MAX_FAVORITES) {
    toast(`Favorites hold ${MAX_FAVORITES}`);
    return;
  }
  keep((k) => (k.favorites[spaceOf(tab)] = [...(k.favorites[spaceOf(tab)] || []), entryOf(tab)]));
}

export function removeFavorite(fav, id = spaceId()) {
  keep((k) => (k.favorites[id] = (k.favorites[id] || []).filter((f) => f.url !== fav.url)));
}

// openFavorite switches to the Favorite's tab, or opens it in a new tab in the Space.
export function openFavorite(fav) {
  const tab = favoriteTab(fav);
  if (tab) send({ t: 'activateTab', id: tab.id });
  else send({ t: 'newTab', workspace: spaceId(), text: fav.url });
}

// --- Pinned tabs ------------------------------------------------------------------------

// pins is a Space's pins, each with its tab in this window, if any.
export function pins(id = spaceId()) {
  return go.pins.filter((p) => p.workspace === id).map((p) => ({ ...p, tab: go.tabs.find((t) => t.pin === p.id) || null }));
}

// pinnedTabs is the ids of this window's tabs open for pins.
export function pinnedTabs() {
  return new Set(go.tabs.filter((t) => t.pin).map((t) => t.id));
}

// namePin turns a pin's or a folder's row into a box with its name; a folder just made is
// named at once, when Go lists it (newFolder keeps the ids there were).
export function namePin(id) {
  ui.naming = id;
}

let before = null;
export function newFolder(where) {
  before = new Set(go.pins.map((p) => p.id));
  if (where.folder) closePinFolder(where.folder, false);
  newPinFolder(where);
}

export function nameNewFolder(list) {
  const made = before && list.find((p) => p.isFolder && !before.has(p.id));
  if (!made) return;
  before = null;
  ui.naming = made.id;
}

export const isPinned = (tab) => !!tab.pin;

// closeTab closes a tab. A pinned tab's pin stays, with no tab until it is opened again.
export function closeTab(tab) {
  send({ t: 'closeTab', id: tab.id });
}

// --- Splits -----------------------------------------------------------------------------

export function splitOf(id) {
  return win.splits.find((s) => s.tabs.includes(id));
}

// shown is the tabs whose pages show: the active tab's split, or the active tab alone.
export function shown() {
  return splitOf(go.active)?.tabs || (go.active ? [go.active] : []);
}

// addToSplit puts tab beside the active tab, in its split or a new one of the two.
export function addToSplit(tab) {
  const active = activeTab(go);
  if (!active.id || tab.id === active.id || spaceOf(tab) !== spaceOf(active) || isPinned(tab) || isPinned(active)) return;
  for (const s of win.splits) s.tabs = s.tabs.filter((t) => t !== tab.id);
  const split = splitOf(active.id);
  if (split) {
    if (split.tabs.length >= MAX_SPLIT) {
      toast(`A split holds ${MAX_SPLIT}`);
      return;
    }
    split.tabs.push(tab.id);
    split.sizes = split.tabs.map(() => 1 / split.tabs.length);
  } else {
    win.splits.push({ tabs: [active.id, tab.id], sizes: [0.5, 0.5] });
  }
  fitSplits();
  save();
}

// splitWithRecent puts the tab most recently shown in this Space, not in the split, beside
// the active one.
export function splitWithRecent() {
  const here = new Set(tabsIn(spaceId()).map((t) => t.id));
  const taken = new Set([...shown(), ...pinnedTabs()]);
  const id = recent.find((r) => here.has(r) && !taken.has(r));
  const tab = go.tabs.find((t) => t.id === id);
  if (tab) addToSplit(tab);
}

// openInSplit opens an address in a new tab beside the active one.
export function openInSplit(text) {
  pending = { split: go.active };
  send({ t: 'newTab', workspace: spaceId(), text });
}

// separate ends the active tab's split: its tabs stay, each alone.
export function separate(id = go.active) {
  win.splits = win.splits.filter((s) => !s.tabs.includes(id));
  save();
}

// takeOut takes one tab out of its split.
export function takeOut(id) {
  const s = splitOf(id);
  if (!s) return;
  s.tabs = s.tabs.filter((t) => t !== id);
  fitSplits();
  save();
}

// fitSplits keeps the splits to Go's tabs: a tab gone or pinned, as a pinned tab shows
// alone, leaves its split, a split of one ends, and the shares are made to add up again.
function fitSplits() {
  const live = new Set(go.tabs.filter((t) => !t.pin).map((t) => t.id));
  for (const s of win.splits) {
    const kept = s.tabs.map((t, i) => [t, s.sizes?.[i] || 0]).filter(([t]) => live.has(t));
    const total = kept.reduce((a, [, size]) => a + size, 0) || 1;
    s.tabs = kept.map(([t]) => t);
    s.sizes = kept.map(([, size]) => (size > 0 ? size / total : 1 / kept.length));
  }
  win.splits = win.splits.filter((s) => s.tabs.length > 1);
}

// --- Following Go -----------------------------------------------------------------------

// load takes this window's own data, none for a new window, and fits it to Go's tabs.
export function load(data) {
  Object.assign(win, { width: 240, hidden: false, last: {}, splits: [] }, data || {});
  known = new Set(go.tabs.map((t) => t.id));
  saved = JSON.stringify(data || null);
  follow();
}

// follow fits what this window keeps to Go's tabs, after each change of them.
export function follow() {
  const live = new Set(go.tabs.map((t) => t.id));
  const fresh = go.tabs.filter((t) => !known.has(t.id));
  known = live;
  if (pending && fresh.length) {
    const tab = fresh[fresh.length - 1];
    // The new tab is active now, so it goes beside the tab the split was asked from.
    const beside = pending.split;
    if (beside && live.has(beside)) {
      const split = splitOf(beside);
      if (!split) win.splits.push({ tabs: [beside, tab.id], sizes: [0.5, 0.5] });
      else if (split.tabs.length < MAX_SPLIT) {
        split.tabs.push(tab.id);
        split.sizes = split.tabs.map(() => 1 / split.tabs.length);
      }
    }
    pending = null;
  }
  fitSplits();
  if (go.active) {
    win.last[spaceId()] = go.active;
    recent = [go.active, ...recent.filter((r) => r !== go.active && live.has(r))];
  }
  for (const id of Object.keys(win.last)) if (!live.has(win.last[id])) delete win.last[id];
  save();
}

// save hands Go this window's data when it changed.
export function save() {
  const json = JSON.stringify($state.snapshot(win));
  if (json === saved) return;
  saved = json;
  saveData(JSON.parse(json));
}

// showSidebar shows the sidebar, or the slim bar that stands for it. The one that goes is taken
// away, and the keyboard with it if it was there, as after a press on its button: the page gets
// it then, or it would be nowhere.
export function showSidebar(on) {
  const held = document.activeElement?.closest('.sidebar, .topbar');
  win.hidden = !on;
  save();
  if (held && go.active) focusPage();
}

// --- Notices ----------------------------------------------------------------------------

let toastTimer = 0;
export function toast(text) {
  ui.toast = text;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (ui.toast = ''), 1600);
}

export { hostOf };

// --- The sidebar's list ---------------------------------------------------------------

// listing is what the sidebar lists under the pinned tabs, in Go's order: a tab, a split
// (one row for its tabs, where its first is), or a folder, a tab group, where its first
// tab is, holding its own tabs and splits.
export function listing() {
  const pinned = pinnedTabs();
  const tabs = tabsIn(spaceId()).filter((t) => !pinned.has(t.id));
  const byId = new Map(go.tabs.map((t) => [t.id, t]));
  const groups = new Map((go.groups || []).map((g) => [g.id, g]));
  const splitsDone = new Set();
  const groupsDone = new Set();
  const entry = (t) => {
    const s = splitOf(t.id);
    if (!s) return { kind: 'tab', key: 't' + t.id, tab: t };
    if (splitsDone.has(s)) return null;
    splitsDone.add(s);
    return { kind: 'split', key: 's' + s.tabs[0], split: s, tabs: s.tabs.map((id) => byId.get(id)).filter(Boolean) };
  };
  const out = [];
  for (const t of tabs) {
    const g = t.group ? groups.get(t.group) : null;
    if (!g) {
      const e = entry(t);
      if (e) out.push(e);
    } else if (!groupsDone.has(g.id)) {
      groupsDone.add(g.id);
      // In the group's own order, which needn't be the window's (docs/groups.md).
      const children = g.tabs.map((id) => byId.get(id)).filter(Boolean).map(entry).filter(Boolean);
      out.push({ kind: 'folder', key: 'g' + g.id, group: g, children });
    }
  }
  return out;
}
