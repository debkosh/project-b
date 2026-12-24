// What a shell shows and sends about a tab's sound (docs/popout-video.md).

import { send } from './channel.js';

// soundOf is what a tab's sound mark says: 'muted' while the tab is muted, playing or not, so
// it can always be unmuted from there, 'sound' while its page plays, '' for no mark.
export function soundOf(tab) {
  return tab.muted ? 'muted' : tab.audible ? 'sound' : '';
}

// toggleMute mutes a tab, or unmutes it, whichever it isn't, without making it active.
export function toggleMute(tab) {
  send({ t: 'muteTab', id: tab.id, on: !tab.muted });
}
