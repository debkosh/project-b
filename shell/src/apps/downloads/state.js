// The Downloads page's copy of what Go keeps (docs/daily-driver.md): the profile's
// downloads, newest first, each {id, name, url, path, state, received, total, paused}, as
// the shells get them in state.downloads. Only Go changes it; the page starts from a snapshot.

import { reactive } from 'vue';
import { bridge } from '@/bridge.js';

const channel = bridge('downloads');
export const send = channel.send;
export const { mark, firstPaint, inputs } = channel.timeline;

export const state = reactive({
  ready: false,
  theme: 'system',
  tones: null,
  // Go's platform, "mac" or "linux", for revealWords.
  platform: 'mac',
  downloads: [],
});

// act does one thing to download id: 'open' or 'reveal' its file once done, 'cancel',
// 'pause' or 'resume' it while it runs, or 'remove' it from the list, leaving the file.
export const act = (id, action) => send({ t: 'downloadAction', id, action });

// clear takes every finished download off the list, leaving the files.
export const clear = () => send({ t: 'clearDownloads' });

export function connect() {
  channel.listen(
    (m) => {
      switch (m.t) {
        case 'snapshot':
          Object.assign(state, { ready: true, theme: m.theme, tones: m.tones, platform: m.platform, downloads: m.downloads || [] });
          break;
        case 'downloads':
          state.downloads = m.downloads || [];
          break;
        // A running download's step: its row alone changes, so only its row draws again.
        case 'download': {
          const d = state.downloads.find((x) => x.id === m.download.id);
          if (!d) break;
          for (const k of Object.keys(d)) if (!(k in m.download)) delete d[k];
          Object.assign(d, m.download);
          break;
        }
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
