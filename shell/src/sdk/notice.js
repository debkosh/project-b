// A tab's notice, tab.notice: what Go gives a shell to draw over a page that has nothing to
// show, {kind, title, detail, actions, more}, each action {id, title, primary}. How it looks is
// the shell's own (docs/daily-driver.md).
//
// more, {text, actions}, is what a certificate's or a dangerous site's warning has behind a
// Details button, and the way past, Open anyway, is there alone. The shell opens it in place,
// under the answers, whose room it keeps from the start: nothing moves as it opens, and Open
// anyway never comes where Details was pressed. A certificate's has View certificate in it.

import { send } from './channel.js';

// runNotice does one of a tab's notice's actions, by its id.
export function runNotice(tab, action) {
  send({ t: 'noticeAction', id: tab.id, action });
}

// noticeKey tells one notice of a tab from the next: its Details closes when it changes.
export const noticeKey = (tab) => `${tab.id} ${tab.url} ${tab.notice?.title}`;

// noticeAsks is what question.js marks a notice with whose way past is on its page, as Continue
// to site is: it waits half a second as a question's answers do; undefined for others.
export const noticeAsks = (tab) => (tab.notice?.actions.some((a) => a.id === 'proceed') ? { key: noticeKey(tab) } : undefined);

// noticeAnswers is a notice's actions in the order a shell draws them, with the way past a
// warning, id proceed (Open anyway, Continue to site), last whatever order Go sent it in: a
// warning's way past is its quietest answer, and its last (docs/ux-guide.md). A shell draws
// it as muted text, with no border or fill.
export function noticeAnswers(notice) {
  const all = notice?.actions || [];
  return [...all.filter((a) => a.id !== 'proceed'), ...all.filter((a) => a.id === 'proceed')];
}

// showOpened brings what Details opened into view where it lies past the notice's edge: at
// once, no further than it needs, and never so far that Details itself goes. more is what it
// opened, in the element that scrolls. Its half second starts in the same moment.
export function showOpened(more) {
  const box = more.parentElement;
  const place = box.getBoundingClientRect();
  const past = more.getBoundingClientRect().bottom + parseFloat(getComputedStyle(box).paddingBottom) - place.bottom;
  const room = box.querySelector('[data-notice-details]').getBoundingClientRect().top - 8 - place.top;
  box.scrollTop += Math.max(0, Math.min(past, room));
}
