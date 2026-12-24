// What a shell shows and sends about a tab's sound (docs/popout-video.md).

import { send } from './channel.js';

// soundOf is what a tab's sound mark says: 'muted' while the tab is muted, playing or not, so
// it can always be unmuted from there, 'sound' while its page plays, '' for no mark.
export function soundOf(tab) {
  return tab.muted ? 'muted' : tab.audible ? 'sound' : '';
}

// soundWords is that in words, to follow a name a screen reader says.
export const soundWords = (tab) => ({ muted: ', muted', sound: ', playing sound' })[soundOf(tab)] || '';

// toggleMute mutes a tab, or unmutes it, whichever it isn't, without making it active.
export function toggleMute(tab) {
  send({ t: 'muteTab', id: tab.id, on: !tab.muted });
}

// foldedSound is the one mark a closed folder or group has for the tabs it hides, each
// {tab, label}: 'sound' while any is heard, and a press mutes those; 'muted' while none is and
// a muted one plays on, and a press unmutes those; '' with nothing playing. A muted tab that
// is silent isn't counted, as the folder is silent anyway; its own mark shows once it opens.
// what is whom a press is for: the one tab's label, or how many.
export function foldedSound(hidden) {
  const playing = hidden.filter((h) => h.tab.audible);
  const heard = playing.filter((h) => !h.tab.muted);
  const those = heard.length ? heard : playing;
  return {
    kind: heard.length ? 'sound' : those.length ? 'muted' : '',
    what: those.length === 1 ? those[0].label : `${those.length} tabs`,
    press: () => those.forEach((h) => toggleMute(h.tab)),
  };
}
