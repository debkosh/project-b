// What a shell sends about sites installed as apps (docs/web-apps.md). What Go sends is
// state.installApp, the question before the page of a tab is installed, {tab, name, site,
// workspace, icon, failed}: icon is '' until it has come, and failed says it can't, so the
// app can't be installed. An app's own window hears state.webApp, {id, name, away}: away says
// its page is another site's, whose address its bar then shows.

import { send } from './channel.js';

// answerInstall answers the question: with yes the page is installed as name, and opens.
export function answerInstall(yes, name = '') {
  send({ t: 'installAnswer', install: yes, name });
}

// webAppToTab moves an app's page to a browser tab, and its window closes.
export function webAppToTab() {
  send({ t: 'webAppToTab' });
}

// webAppSite opens Site settings on the app's site.
export function webAppSite() {
  send({ t: 'webAppSite' });
}

// removeWebApp removes the app whose window this is, which closes.
export function removeWebApp() {
  send({ t: 'webAppRemove' });
}
