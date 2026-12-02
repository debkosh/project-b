// What the prompt line and the active pane's new tab share (NewTabLines.vue): the lines
// that have a number, each as what opening it does, so the keys 1 to 9 open one while
// nothing is typed.
import { shallowRef } from 'vue';

export const numbered = shallowRef([]);

// openLine opens line n, counted from 1, and says whether there is one.
export function openLine(n) {
  const open = numbered.value[n - 1];
  if (open) open();
  return !!open;
}
