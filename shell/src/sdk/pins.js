// What a shell sends about pinned tabs. What Go sends is state.pins (shell.js), and on each
// tab the pin it is open for; whether and how a shell draws them is its own
// (docs/windows.md, "Pinned tabs").

import { send } from './channel.js';

// pinTab pins tab id: a pin of its address at the end of its workspace's, with the tab open
// for it; or, as movePin has them, in a folder and before another row there. A tab of ours,
// or one with no address yet, isn't pinned.
export function pinTab(id, folder = '', before = '') {
  send({ t: 'pinTab', id, folder, before });
}

// unpin removes a pin, by its id. A tab open for it stays, as an ordinary tab.
export function unpin(pin) {
  send({ t: 'unpin', pin });
}

// openPin shows this window's tab for a pin, or opens one for it at its address.
export function openPin(pin) {
  send({ t: 'openPin', pin });
}

// renamePin gives a pin or a folder a name of the person's.
export function renamePin(pin, text) {
  send({ t: 'renamePin', pin, text });
}

// movePin puts a pin, or a folder with what is in it, into a folder, or at the top level
// for "": before another row there, or last for "".
export function movePin(pin, folder, before = '') {
  send({ t: 'movePin', pin, folder, before });
}

// pinToWorkspace puts a pin, or a folder with what is in it, last in another workspace, its
// open tabs with it.
export function pinToWorkspace(pin, workspace) {
  send({ t: 'movePin', pin, workspace });
}

// newPinFolder makes a folder round a pin, in its place, or last inside another folder.
export function newPinFolder({ pin = '', folder = '' }) {
  send({ t: 'newPinFolder', pin, folder });
}

export function closePinFolder(pin, closed) {
  send({ t: 'closePinFolder', pin, closed });
}

// removePinFolder removes a folder; what is in it moves out to where it was.
export function removePinFolder(pin) {
  send({ t: 'removePinFolder', pin });
}

// pinRows is the rows a list shows for one workspace's pins, in order: {key, pin, depth}
// for a pin or a folder, and {key, empty, depth} under an open folder with nothing in it, empty
// being its id.
// What is in a closed folder is left out, but for the pin isActive says the person is on,
// which shows right under it.
export function pinRows(pins, isActive) {
  const at = new Map();
  const full = new Set(pins.map((p) => p.folder));
  const rows = [];
  for (const pin of pins) {
    const up = at.get(pin.folder);
    const depth = up ? up.depth + 1 : 0;
    const under = up?.under || (up?.closed ? up : null); // the outermost closed folder it is in
    at.set(pin.id, { depth, under, closed: pin.closed });
    if (under) {
      if (!pin.isFolder && isActive(pin)) rows.push({ key: pin.id, pin, depth: under.depth + 1 });
      continue;
    }
    rows.push({ key: pin.id, pin, depth });
    if (pin.isFolder && !pin.closed && !full.has(pin.id)) rows.push({ key: pin.id + '-empty', empty: pin.id, depth: depth + 1 });
  }
  return rows;
}

// pinsIn is the pins inside a folder, in the folders in it too, the folders themselves left out.
export function pinsIn(pins, folder) {
  const inside = new Set([folder]);
  return pins.filter((p) => inside.has(p.folder) && !(p.isFolder && inside.add(p.id)));
}

// pinIndent is how far in a row at depth sits, a level being step pixels: past three levels
// they are 8, so a name keeps some room.
export const pinIndent = (depth, step) => step * Math.min(depth, 3) + 8 * Math.max(0, depth - 3);

// pinPlace is where a row dropped on row at goes: {folder, before} as movePin has them, depth,
// how many folders deep, and above, whether that is above at. part is how far down at it is
// dropped, 0 to 1: above it in its upper half, else below; but on the last row of a folder the
// upper third is above it, the middle one below it, and the lower one after the folder, which
// has no other place at the end of the list. moved is the row in hand, '' for a tab not pinned
// yet; null is where that already is.
export function pinPlace(pins, at, part, moved = '') {
  const get = (id) => pins.find((p) => p.id === id);
  const beside = (row) => pins.filter((p) => p.folder === row.folder && p.workspace === row.workspace);
  const after = (row, rows) => rows[rows.indexOf(row) + 1]?.id || '';
  const others = (row) => beside(row).filter((p) => p === row || p.id !== moved);
  let next = after(at, others(at));
  const last = !next && !!get(at.folder);
  const above = part < (last ? 1 / 3 : 1 / 2);
  if (above) next = at.id;
  while (last && part >= 2 / 3 && !next && get(at.folder)) {
    at = get(at.folder);
    next = after(at, others(at));
  }
  const mine = get(moved);
  if (mine && mine.folder === at.folder && next === after(mine, beside(mine))) return null;
  let depth = 0;
  for (let up = get(at.folder); up; up = get(up.folder)) depth++;
  return { folder: at.folder, before: next, depth, above };
}

// pinHolds says whether row id is the pin or folder top, or in it at any depth.
export function pinHolds(pins, top, id) {
  for (let p = pins.find((q) => q.id === id); p; p = pins.find((q) => q.id === p.folder)) if (p.id === top) return true;
  return false;
}

// moveItems is a row's Move to Folder, pins being its workspace's: the folders it can go into,
// each by its path, and Top Level for a row in one. With nowhere to go there is no such item.
function moveItems(row, pins) {
  const path = (f) => {
    const up = pins.find((p) => p.id === f.folder);
    return (up ? path(up) + ' › ' : '') + f.title;
  };
  const items = pins.filter((p) => p.isFolder && p.id !== row.folder && !pinHolds(pins, row.id, p.id)).map((f) => ({ label: path(f), run: () => movePin(row.id, f.id) }));
  if (row.folder) items.unshift({ label: 'Top Level', run: () => movePin(row.id, '') });
  return items.length ? [{ label: 'Move to Folder', items }] : [];
}

// pinItems is what a pin's menu has of its name and folder, each {label, run} or with items
// of its own; name(id) starts naming a row and newFolder(where) makes a folder to name.
// pins is its workspace's.
export function pinItems(pin, pins, name, newFolder) {
  return [
    { label: 'Rename…', run: () => name(pin.id) },
    { label: 'New Folder with This', run: () => newFolder({ pin: pin.id }) },
    ...moveItems(pin, pins),
  ];
}

// pinFolderItems is a folder's menu, pins its workspace's.
export function pinFolderItems(folder, pins, name, newFolder) {
  return [
    { label: 'Rename…', run: () => name(folder.id) },
    { label: 'New Folder Inside', run: () => newFolder({ folder: folder.id }) },
    ...moveItems(folder, pins),
    { separator: true },
    { label: 'Remove Folder', run: () => removePinFolder(folder.id) },
  ];
}
