// Taking a tab, a pin or a folder of pins to another workspace, for a drag onto its button and
// for a menu, which say the same words. Go does it (core/tabs/toworkspace.go).

import { send } from './shell.js';

// toWorkspace is what takes a tab, or with pin a pin or a folder, to workspace w: {label, run},
// or null when it can't go there. A tab opens again there but where the two share their storage.
export function toWorkspace(row, w, pin = false) {
  if (row.workspace === w.id) return null;
  if (pin) return { label: `Move to ${w.name}`, run: () => send({ t: 'movePin', pin: row.id, workspace: w.id }) };
  if (!row.url) return null;
  const loads = !row.page && !w.sharesWith?.includes(row.workspace);
  return { label: `${loads ? 'Reopen in' : 'Move to'} ${w.name}`, run: () => send({ t: 'tabToWorkspace', id: row.id, workspace: w.id }) };
}
