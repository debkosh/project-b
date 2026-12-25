// The task manager's copy of what Go read (docs/sleeping-tabs.md, "The task manager"): how much
// memory the app uses, its rows, each {tabs, bytes, embedded, sites}, the tabs asleep, and the
// app's own parts, {name, bytes}. The page asks for a reading every few seconds, only while it
// is on screen.

import { reactive } from 'vue';
import { bridge } from '@/bridge.js';

const channel = bridge('tasks');
export const send = channel.send;
export const { mark, inputs } = channel.timeline;

const EVERY = 3000;

export const state = reactive({
  ready: false,
  theme: 'system',
  tones: null,
  platform: 'mac',
  // read says there is a reading to show, and failed that the last try had none.
  read: false,
  failed: false,
  total: 0,
  tabs: 0,
  computer: 0,
  rows: [],
  asleep: [],
  own: [],
});

// keyOf names a row from one reading to the next.
export const keyOf = (row) => (row.embedded ? `in ${(row.sites || []).join(' ')}` : row.tabs.map((t) => t.id).join(' '));

// While the pointer is over the list its rows stay where they are, so none moves from under a
// press: new ones come last. The order is right again once the pointer leaves.
let held = null;
let fresh = [];

export function hold(on) {
  held = on ? state.rows.map(keyOf) : null;
  if (!on) state.rows = fresh;
}

function ordered(rows) {
  fresh = rows;
  if (!held) return rows;
  const at = (row) => (held.indexOf(keyOf(row)) + 1 || held.length + 1);
  return rows.map((row, i) => ({ row, i })).sort((a, b) => at(a.row) - at(b.row) || a.i - b.i).map(({ row }) => row);
}

const read = () => document.visibilityState === 'visible' && send({ t: 'read' });

export function connect() {
  channel.listen(
    (m) => {
      switch (m.t) {
        case 'snapshot':
          Object.assign(state, { ready: true, theme: m.theme, tones: m.tones, platform: m.platform });
          break;
        case 'usage':
          Object.assign(state, { read: true, failed: false, total: m.total, tabs: m.tabs, computer: m.computer, rows: ordered(m.rows), asleep: m.asleep, own: m.own || [] });
          break;
        case 'failed':
          state.failed = true;
          break;
        case 'theme':
          state.theme = m.theme;
          break;
        case 'tones':
          state.tones = m.tones;
          break;
      }
    },
    () => send({ t: 'ready' }),
  );
  setInterval(read, EVERY);
  document.addEventListener('visibilitychange', read);
}

// size is an amount of memory as Activity Monitor and a computer's own words have it, 1024 to
// the next unit.
export function size(bytes) {
  const mb = bytes / 2 ** 20;
  if (mb < 1000) return `${mb < 10 ? +mb.toFixed(1) : Math.round(mb)} MB`;
  const gb = bytes / 2 ** 30;
  return `${gb < 10 ? +gb.toFixed(1) : Math.round(gb)} GB`;
}
