import { computed, ref, watch } from 'vue';
import { goToHistory, historyRows, listHistory, send, state } from '@/sdk/vue.js';
import { shownAddress } from '@/names.js';

// The menu under Back or Forward on a desktop shell: a right-click or a long press asks Go
// for the tab's history, and once it comes the pages that way show, nearest first, each
// going there in one step, then Show full history. at is where the menu opens, under the
// button, null while it is shut; give it and items to ContextMenu, with max-width 360 so
// a long title is cut short.
export function useHistoryMenu() {
  const at = ref(null);
  const side = ref('');
  let asked = 0;
  // The history there was at the press: the menu waits for Go's newer answer, as an
  // earlier one for the same tab would list pages since gone.
  const before = ref(null);
  const host = (url) => shownAddress(url).replace(/^https?:\/\/(www\.)?/, '').replace(/\/$/, '');
  const items = computed(() => {
    const id = state.active;
    if (state.history === before.value) return [];
    const rows = historyRows(state.history, id, side.value).map((e) => ({ label: e.title || host(e.url), run: () => goToHistory(id, e.index) }));
    return rows.length ? [...rows, { separator: true }, { label: 'Show full history', run: () => send({ t: 'run', text: 'history.show' }) }] : [];
  });
  function open(which, button) {
    const r = button.getBoundingClientRect();
    side.value = which;
    asked = state.active;
    before.value = state.history;
    listHistory();
    at.value = { x: r.left, y: r.bottom + 4 };
    send({ t: 'focusShell' });
  }
  // The tab changed under the menu: it is another tab's history now.
  watch(() => state.active, (id) => id !== asked && (at.value = null));
  // A long press on the button opens it too, as a held Back does in other browsers.
  let timer = 0;
  function press(which, e) {
    if (e.button !== 0) return;
    const button = e.currentTarget;
    timer = setTimeout(() => {
      timer = 0;
      open(which, button);
    }, 500);
  }
  // The press ended or left the button before it was long.
  function release() {
    clearTimeout(timer);
    timer = 0;
  }
  // A click that ends a long press opened the menu, and goes nowhere.
  const held = () => at.value !== null;
  return { at, items, open, press, release, held };
}
