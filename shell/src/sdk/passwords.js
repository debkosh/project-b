// What a shell does with saved passwords (docs/password-autofill.md): Go's offer of the
// saved logins at a field of a page, and its offer to save one just signed in with. What
// Go sends is state.passwordOffer, passwordGenerated, passwordSave and passwordSaveShown
// (shell.js); how each looks is the shell's own. Every desktop shell draws both
// (shell-contract.cjs): without the list a saved login never fills, and without the save
// prompt none is ever saved.

import { send } from './channel.js';
import { pageRect } from './regions.js';

// The list of saved logins.
//
// The page keeps the keyboard while the list shows: the arrow keys, Enter and Escape
// pressed in the field reach Go through the form script, and Go says which row is current
// (offer.at), fills it on Enter and takes the list away on Escape. A shell draws offer.at
// as the current row and says when the pointer moves to another. At a field for a new
// password the list offers Generate password under the logins; generating, the list shows
// what Go made in their place, each pick naming its kind, never the password.

// offerShowing is the offer when its tab's page shows in this window, else null.
export function offerShowing(state) {
  const o = state.passwordOffer;
  return o && pageRect(Number(o.tab)) ? o : null;
}

// generatedFor is what Go generated for offer, while the list shows it, else null.
export function generatedFor(state, offer) {
  return offer?.generating && state.passwordGenerated?.offer === offer.id ? state.passwordGenerated : null;
}

// placeOffer is where the list goes, {left, top, width}, in the window: under the field,
// at its left edge, as wide as it within min and max, 4px inside the window; or, when
// height doesn't fit under it, over it. null while the page shows nowhere. Give the
// list's height once it is drawn, 0 before.
export function placeOffer(offer, height = 0, min = 260, max = 380) {
  const page = offer && pageRect(Number(offer.tab));
  if (!page) return null;
  const width = Math.min(Math.max(offer.box.w, min), max);
  const left = Math.max(4, Math.min(page.left + offer.box.x, window.innerWidth - width - 4));
  const under = page.top + offer.box.y + offer.box.h + 4;
  if (height && under + height > window.innerHeight - 4) return { left, top: Math.max(4, page.top + offer.box.y - height - 4), width };
  return { left, top: under, width };
}

// A long host keeps its two ends, where the site is, and loses its middle: what fits the
// narrowest list beside "saved for".
export const shortHost = (host) => (host.length > 24 ? `${host.slice(0, 9)}…${host.slice(-14)}` : host);

// offerPicks is a list's presses, one per list shown. A press in the first half second of
// a list, or of a new set of generated passwords, is no pick: a page can't bring the list
// up under a press already on its way. Call shown() whenever the offer's id or the
// generated set changes.
export function offerPicks() {
  let since = 0;
  const ready = () => performance.now() - since >= 500;
  return {
    shown() {
      since = performance.now();
    },
    // A login fills.
    pick(offer, login) {
      if (ready()) send({ t: 'passwordPick', offer: offer.id, login: login.id });
    },
    // A generated password fills.
    pickKind(offer, kind) {
      if (ready()) send({ t: 'passwordGeneratePick', offer: offer.id, kind: kind.kind });
    },
  };
}

// overOffer says the pointer moved to row i, which is then the current one: Go keeps it,
// so Enter in the field fills the one the pointer is over too.
export function overOffer(offer, i) {
  if (offer.at !== i) send({ t: 'passwordAt', offer: offer.id, at: i });
}

// generatePasswords asks Go for passwords for offer's field, length characters, or 0 for
// Go's own.
export function generatePasswords(offer, length = 0) {
  send({ t: 'passwordGenerate', offer: offer.id, length });
}

// dismissOffer takes the list away, filling nothing.
export function dismissOffer(offer) {
  if (offer) send({ t: 'passwordDismiss', offer: offer.id });
}

// escapeOffer is Escape in the list: in the generated passwords it goes back to the
// logins; in the logins it takes the list away.
export function escapeOffer(offer) {
  if (offer?.generating) send({ t: 'passwordGenerateBack', offer: offer.id });
  else dismissOffer(offer);
}

// managePasswords takes the list away and opens Settings at Passwords.
export function managePasswords(offer) {
  dismissOffer(offer);
  send({ t: 'passwordsManage' });
}

// The offer to save a login.
//
// After a sign-in went through, Go offers to save it, or to update a saved login's
// password. A shell shows it in its address area, a key that opens a panel, open as the
// offer comes: the site, the username in a field the person may correct, the password as
// dots that Show shows, and Save or Update, Not now and Never for this site. Escape or a
// press outside only closes the panel: the offer waits at the key until it is answered.

// saveOfferFor is the offer to save, when it is for tab, else null.
export function saveOfferFor(state, tab) {
  return state.passwordSave && Number(state.passwordSave.tab) === tab ? state.passwordSave : null;
}

// savesAsUpdate is whether saving offer under username updates a login the site has.
export function savesAsUpdate(offer, username) {
  return (offer.usernames || []).includes(username.trim());
}

// saveTitle is the panel's title, its name for a screen reader too.
export const saveTitle = (offer, username) => (savesAsUpdate(offer, username) ? 'Update password?' : 'Save password?');

// answerSave answers offer: "save" under username, as the field has it, "never" or
// "dismiss".
export function answerSave(offer, choice, username) {
  send({ t: 'passwordSaveAnswer', offer: offer.id, choice, username });
}

// showSaved asks Go for the password the person typed, which comes as
// state.passwordSaveShown; savedShown is it, once it came, else "".
export function showSaved(offer) {
  send({ t: 'passwordSaveShow', offer: offer.id });
}
export function savedShown(state, offer) {
  return state.passwordSaveShown?.offer === offer.id ? state.passwordSaveShown.password : '';
}
