// Translating a page, as a shell meets it (docs/translate.md). Go sends each tab's
// translate: null while there is nothing to offer, or {from, into, state, done, total,
// error}, the page's language and the one it is or would be translated into, as
// core/translate names them ("ja", "zh-Hans", "en"). state is offered (a shell may offer
// it), quiet (not offered, but Translate… knows the language), downloading (done and total
// are the download's bytes), translating, translated, or failed (error says why, in plain
// words). state.translateLanguages are the languages to choose from. Every choice is one
// message back to Go, with the tab's id.

import { send } from './channel.js';

import { languageName } from '@/ui/languages.js';

export { languageChoices, languageName } from '@/ui/languages.js';

// The language pages are translated into: Settings' choice, else the system's, which is
// the first of the browser's languages the list has.
export function translateInto(s) {
  if (s.prefs?.translateInto) return s.prefs.translateInto;
  const list = s.translateLanguages || [];
  for (const l of navigator.languages || [navigator.language]) {
    if (list.includes(l)) return l;
    const base = l.split('-')[0];
    if (list.includes(base)) return base;
  }
  return 'en';
}

// translateShown is whether a tab's translate draws anything: the desktop's button, the
// phone's card. Quiet draws nothing; Translate… in the page menu still knows it.
export function translateShown(tab) {
  const tr = tab?.translate;
  return !!tr && !!tr.state && tr.state !== 'quiet';
}

// translated is whether a tab's page shows a translation, or is on its way to one: the page
// menu then says Show original, and the desktop's button is drawn in the accent.
export function translated(tab) {
  const s = tab?.translate?.state;
  return s === 'translating' || s === 'translated';
}

// downloadWords is a download's second line: "24 of 50 MB".
export function downloadWords(tr) {
  const total = tr?.total || 0;
  const by = total >= 1e6 ? 1e6 : 1e3;
  const unit = by === 1e6 ? 'MB' : 'KB';
  return `${Math.round((tr?.done || 0) / by)} of ${Math.round(total / by)} ${unit}`;
}

// translatePage translates a tab's page, from and into as given, or the tab's own.
export function translatePage(tab, from, into) {
  const m = { t: 'translatePage', tab };
  if (from) m.from = from;
  if (into) m.into = into;
  send(m);
}

// showOriginal puts the page's own words back.
export function showOriginal(tab) {
  send({ t: 'translateOriginal', tab });
}

// cancelTranslate cancels the language's download.
export function cancelTranslate(tab) {
  send({ t: 'translateCancel', tab });
}

// translateNotNow answers the offer with Not now: the panel or card goes, the offer stays
// (the desktop button too), and a failure is forgotten.
export function translateNotNow(tab) {
  send({ t: 'translateNotNow', tab });
}

// neverTranslateLanguage, alwaysTranslateLanguage and neverTranslateSite keep the person's
// answer for the page's language or its site.
export function neverTranslateLanguage(tab) {
  send({ t: 'translateNeverLanguage', tab });
}

export function alwaysTranslateLanguage(tab) {
  send({ t: 'translateAlwaysLanguage', tab });
}

export function neverTranslateSite(tab) {
  send({ t: 'translateNeverSite', tab });
}

// failedWords is a failed translation's heading: the language that couldn't be downloaded,
// or the page that couldn't be translated. Go's error, when it has one, is the why under it.
export function failedWords(tr) {
  return tr?.failed ? `Failed: couldn't download ${languageName(tr.failed)}` : "Failed: couldn't translate the page";
}
