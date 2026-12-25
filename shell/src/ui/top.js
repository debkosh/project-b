// How far up something open is drawn, whatever opened after it: a phone's page dialog is over every
// sheet, and a modal <dialog> over that. A sheet, a menu and the rest, 0, are in the order they
// opened. A page can open a question of its own, or ask for the camera, under one already up.
export const OVER_SHEETS = 1;
export const OVER_ALL = 2;

// place puts entry, {over, ...}, where it is drawn among those open, the last the one on top.
export function place(open, entry) {
  let at = open.length;
  while (at && open[at - 1].over > entry.over) at--;
  open.splice(at, 0, entry);
}
