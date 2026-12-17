// What a shell sends about sites installed as apps (docs/web-apps.md). What Go sends is
// state.installApp, the question before the page of a tab is installed, {tab, name, site,
// workspace, icon, drawn, theme}: icon is '' until it has come, and drawn says it can't, so the
// shell draws one on theme, the site's colour or '' (ui/letterIcon.js), and sends it with the
// answer. An app's own window hears state.webApp, {id, name, site, away}: away says its page
// is another site's, whose address its bar then shows. In Android's one window it also has tab,
// the app's page, which is in no list of tabs, and theme, the site's colour or ''.

import { send } from './channel.js';

// answerInstall answers the question: with yes the page is installed as name, with icon when
// the shell drew it, and its tab becomes the app's window.
export function answerInstall(yes, name = '', icon = '') {
  send({ t: 'installAnswer', install: yes, name, icon });
}

// webAppToTab moves an app's page to a browser tab, and its window closes.
export function webAppToTab() {
  send({ t: 'webAppToTab' });
}

// webAppReturn leaves another site for the app's own page it came from.
export function webAppReturn() {
  send({ t: 'webAppReturn' });
}

// webAppSite opens Site settings on the app's site.
export function webAppSite() {
  send({ t: 'webAppSite' });
}

// removeWebApp removes the app whose window this is, which closes.
export function removeWebApp() {
  send({ t: 'webAppRemove' });
}
