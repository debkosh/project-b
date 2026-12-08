// The site's saved passwords at the key in the address field (docs/password-autofill.md,
// "The key, its panel and editing"): how many logins the active tab's site has, and the panel
// a press on the key opens, a row per login with Show, Copy and Edit, and Manage passwords…
// at its foot. Go sends the counts as state.sitePasswords, the panel's list as
// state.sitePasswordsList and its answers as state.sitePasswordAnswer (shell.js); how the key
// and the panel look is the shell's own. Every desktop shell draws them (shell-contract.cjs).
// Nothing here fills the page.

import { send } from './channel.js';
import { PASSWORD_WHY as WHY } from '../ui/passwordWhy.js';

// savedHere is how many logins tab's site has, 0 while an offer to save waits: the key
// offers that first, and the count comes back once it is answered.
export function savedHere(state, tab, saveOffer) {
  return saveOffer ? 0 : state.sitePasswords[tab] || 0;
}

// savedWord is the key's name, its title too.
export const savedWord = (n) => (n === 1 ? '1 saved password for this site' : `${n} saved passwords for this site`);

// savedBadge is what the badge at the key's corner says.
export const savedBadge = (n) => (n > 9 ? '9+' : String(n));

// A login saved for another host of the site says which, as the fill list does: a long
// host keeps its two ends, where the site is, and loses its middle.
export const shortSaved = (host) => (host.length > 24 ? `${host.slice(0, 9)}…${host.slice(-14)}` : host);

// sitePasswordsPanel is one panel's doings, for tab's id, on view, an object the shell makes
// reactive in its own way: {shown: {}, said: {}, editing: null}. shown has a password by
// login id while it shows; said a line {text, bad} answering the last press on a row,
// "Password copied" or why a password didn't open; editing the row being edited, {id,
// username, password}, or null. Show brings a password to its row until it is hidden again,
// the panel closes, or the check that showed it holds no more; Copy never brings it here, Go
// puts it on the clipboard. The device checks the person at the first of them, and Go holds
// that check for this panel: open() and close() tell Go, which ends it. Edit, after the same
// check, turns a row into its fields; one row at a time, and Escape is Cancel while one is
// open: the shell gives escape a stack function, pushEscape. focusEdit is called once a row
// opens for editing, for the shell to put the keyboard in its first field.
export function sitePasswordsPanel(tab, view, { pushEscape, focusEdit = () => {} }) {
  const saidFor = {};
  let popEdit = null;
  let heldFor = 0;

  function say(id, text, bad) {
    view.said[id] = { text, bad };
    clearTimeout(saidFor[id]);
    if (!bad) saidFor[id] = setTimeout(() => delete view.said[id], 2000);
  }
  function stopEditing() {
    view.editing = null;
    popEdit?.();
    popEdit = null;
  }
  // A password shown goes back to dots, and a row being edited closes unsaved, when the check
  // that opened it holds no more.
  function hideShown() {
    Object.keys(view.shown).forEach((id) => delete view.shown[id]);
    stopEditing();
  }
  function heldUntil(ms) {
    clearTimeout(heldFor);
    if (ms) heldFor = setTimeout(hideShown, Math.max(0, ms - Date.now()));
  }

  return {
    show(l) {
      if (view.shown[l.id]) delete view.shown[l.id];
      else send({ t: 'sitePasswordShow', tab, login: l.id });
    },
    copy: (l) => send({ t: 'sitePasswordCopy', tab, login: l.id }),
    edit: (l) => send({ t: 'sitePasswordEdit', tab, login: l.id }),
    stopEditing,
    saveEdit() {
      const e = view.editing;
      if (e?.password) send({ t: 'sitePasswordSave', tab, login: e.id, username: e.username, password: e.password });
    },
    // answer takes Go's answer, state.sitePasswordAnswer, to this window alone. A check the
    // person said no to says nothing.
    answer(m) {
      if (!m) return;
      if (m.heldUntil !== undefined) heldUntil(m.heldUntil);
      if (m.error) {
        // A name another login has, or no password, leaves the row open to be put right.
        if (m.t === 'sitePasswordSaved' && m.error !== 'taken' && m.error !== 'empty') stopEditing();
        if (m.error !== 'denied') say(m.id, WHY[m.error] || WHY.failed, true);
      } else if (m.t === 'sitePasswordEditing') {
        delete view.said[m.id];
        delete view.shown[m.id];
        stopEditing();
        view.editing = { id: m.id, username: m.username, password: m.password };
        popEdit = pushEscape(stopEditing);
        focusEdit();
      } else if (m.t === 'sitePasswordSaved') {
        stopEditing();
        say(m.id, 'Saved', false);
      } else if (m.t === 'sitePasswordShown') {
        delete view.said[m.id];
        view.shown[m.id] = m.password;
      } else {
        say(m.id, 'Password copied', false);
      }
    },
    // manage opens Settings at Passwords; the shell closes the panel.
    manage: () => send({ t: 'passwordsManage' }),
    // open asks Go for the list, anew each time the panel opens; state is the shell's.
    open(state) {
      state.sitePasswordsList = null;
      state.sitePasswordAnswer = null;
      send({ t: 'sitePasswordsList', tab });
    },
    close(state) {
      popEdit?.();
      Object.values(saidFor).forEach(clearTimeout);
      clearTimeout(heldFor);
      state.sitePasswordAnswer = null;
      send({ t: 'sitePasswordsClosed' });
    },
  };
}

// siteListFor is the list Go sent for tab, while it is that tab's, else null.
export function siteListFor(state, tab) {
  return state.sitePasswordsList?.tab === tab ? state.sitePasswordsList : null;
}
