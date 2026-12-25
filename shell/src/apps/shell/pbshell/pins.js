import { ref, watch } from 'vue';
import { closePinFolder, newPinFolder, pinFolderItems, pinItems, renamePin, state } from '@/sdk/vue.js';

// The sidebar's pins and their folders, being named: naming is the id of the row whose name
// is typed over. A folder just made is named at once, when Go lists it.
export const naming = ref('');

let before = null;
function newFolder(where) {
  before = new Set(state.pins.map((p) => p.id));
  if (where.folder) closePinFolder(where.folder, false);
  newPinFolder(where);
}
watch(
  () => state.pins,
  (list) => {
    const made = before && list.find((p) => p.isFolder && !before.has(p.id));
    if (!made) return;
    before = null;
    naming.value = made.id;
  },
);

// named keeps the name typed, unless it is empty or as it was.
export function named(pin, text) {
  if (naming.value !== pin.id) return;
  naming.value = '';
  if (text.trim() && text.trim() !== pin.title) renamePin(pin.id, text);
}

const name = (id) => (naming.value = id);
const beside = (row) => state.pins.filter((p) => p.workspace === row.workspace);
export const choices = (pin) => pinItems(pin, beside(pin), name, newFolder);
export const folderChoices = (folder) => pinFolderItems(folder, beside(folder), name, newFolder);
