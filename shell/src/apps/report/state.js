// The Report page's copy of what Go sends (docs/crash-and-error-reports.md): the report's
// title and text, whether the net log's account is still being read, and whether the
// system has a share sheet. Only Go changes it.

import { reactive } from 'vue';
import { bridge } from '@/bridge.js';

const channel = bridge('report');
export const send = channel.send;
export const { mark, inputs } = channel.timeline;

export const state = reactive({
  ready: false,
  theme: 'system',
  tones: null,
  title: '',
  text: '',
  pending: false,
  share: false,
});

export function connect() {
  channel.listen(
    (m) => {
      switch (m.t) {
        case 'snapshot':
          Object.assign(state, { theme: m.theme, tones: m.tones });
          break;
        case 'report':
          Object.assign(state, { ready: true, title: m.title, text: m.text, pending: m.pending, share: m.share });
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
}
