// The question before pages with unsaved work close together, or the app ends with a download
// running (docs/leave-site.md), as a shell draws it.

import { siteTile } from './tint.js';

// answerLeaving answers it: leave does what was asked, and staying leaves all as it is.
export const leavingAnswer = (question, leave) => ({ t: 'answerLeaving', id: question.id, leave });

// keepsKeyboard keeps the keyboard on the question while a page's dialog opens under it: that
// takes the keyboard for itself, and a Return meant for Stay would answer it unseen. What it
// returns ends that, and gives what wanted the keyboard meanwhile, or null.
export function keepsKeyboard(card, stay) {
  let wanted = null;
  const taken = (e) => {
    if (card.contains(e.target) || !e.target.closest?.('[role="alertdialog"]')) return;
    wanted = e.target;
    stay.focus();
  };
  document.addEventListener('focusin', taken);
  return () => {
    document.removeEventListener('focusin', taken);
    return wanted?.isConnected ? wanted : null;
  };
}

// fileParts cuts a file's name in two, the end whole, so a long one loses its middle and its
// ending still shows.
export function fileParts(name) {
  const at = Math.max(0, name.length - 14);
  return [name.slice(0, at), name.slice(at)];
}

// tileOf is a page's letter tile where it has no icon.
export function tileOf(row) {
  const tile = siteTile('https://' + row.note, 'surface', 16);
  return { letter: (row.note || row.name).slice(0, 1).toUpperCase(), style: `background:${tile.background};box-shadow:inset 0 0 0 1px ${tile.border};color:${tile.letter}` };
}
