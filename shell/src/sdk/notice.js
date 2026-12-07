// A tab's notice, tab.notice: what Go gives a shell to draw over a page that has nothing to
// show, {kind, title, detail, actions}, each action {id, title, primary}. How it looks is
// the shell's own (docs/daily-driver.md).

import { send } from './channel.js';

// runNotice does one of a tab's notice's actions, by its id.
export function runNotice(tab, action) {
  send({ t: 'noticeAction', id: tab.id, action });
}

// noticeAnswers is a notice's actions in the order a shell draws them, with the way past a
// warning, id proceed (Open anyway, Continue to site), last whatever order Go sent it in: a
// warning's way past is its quietest answer, and its last (docs/ux-guide.md). A shell draws
// it as muted text, with no border or fill.
export function noticeAnswers(notice) {
  const all = notice?.actions || [];
  return [...all.filter((a) => a.id !== 'proceed'), ...all.filter((a) => a.id === 'proceed')];
}
