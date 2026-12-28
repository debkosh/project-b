// The SDK every shell may build on: its copy of Go's state, the channel to Go, and the
// helpers every shell needs to draw tabs. It has no framework in it: the state is a
// plain object, and onChange says what changed, so a view in any framework, or in none,
// follows it (docs/shells.md). The managers own the truth: the state is only ever
// replaced by what they send, and a shell starts from a snapshot.

import { shown } from '@/keys.js';
import { paintTheme } from '@/theme.js';
import { channel, send } from './channel.js';
import { frame, measureNow, reportLayout } from './regions.js';
import { asksFolders, folderMessage } from './folders.js';
import { hostName } from '@/names.js';
import { toast } from '@/ui/toast.js';
import { takeBackground, wantPanel } from './background.js';

export { send };
export { setFrame } from './regions.js';

const { mark, end, painted, firstPaint, inputs } = channel.timeline;

mark('shell.script');

const emptyTab = { id: 0, url: '', title: '', loading: false, blocked: false, crashed: false, error: '' };

// state is everything Go sends, as it last sent it. Each field is replaced whole when it
// changes, never changed in place: a tab's new state comes as a new tabs list.
export const state = {
  // Whether Go's snapshot is in. Until it is, the shell has none of Go's data, not even
  // the layout, the theme or the accent, and draws a basic splash of its own; then
  // it draws its view from the data. It never goes back to false.
  loaded: false,
  // This window's tabs in order, and the active one's id. A tab open for a pin has the
  // pin's id in pin, and the pinned tabs come first.
  tabs: [],
  active: 0,
  // This window's tab groups, each {id, name, color, collapsed, tabs}, in the order made;
  // a tab's group is its id (docs/groups.md).
  groups: [],
  // This window's splits, tabs whose pages show together, each {id, root}, in the order
  // made; a node of root is {tab} or {dir, parts, sizes} (docs/split-view.md).
  splits: [],
  // Where the standard shell puts the tabs: 'vertical' (a sidebar) or 'horizontal' (a
  // strip on top).
  tabLayout: 'vertical',
  // Where the Mobile shell puts its address bar: 'bottom' or 'top'.
  addressBarPosition: 'bottom',
  // Go's prefs, all of them, by their names in the file: what setPref sets.
  prefs: {},
  // 'system', 'light' or 'dark', as Go's theme pref says.
  theme: 'system',
  // Where the native window controls are. Zero size when there are none.
  controls: { x: 0, y: 0, w: 0, h: 0 },
  // The radius the OS rounds the window's corners with, in CSS pixels. 0 in full screen.
  cornerRadius: 0,
  // The accent the user picked, "#rrggbb", or "" for None.
  windowColor: '',
  // Every colour a shell paints with, made by Go for the accent, light and dark:
  // {light, dark}, each the design system's tokens by name ('--accent' and so on). It comes
  // with windowColor, always together; null before the snapshot, when nothing is painted.
  tones: null,
  // What the updater is doing: phase '' (nothing), 'downloading', 'ready' or 'failed',
  // with the release's version and, when it failed, why; and how a check the user asked
  // for went.
  update: { phase: '' },
  // The version running, '' for a development build.
  running: '',
  // The platform, as the keymap names it, and the key each action shows, by action id.
  platform: 'mac',
  keys: {},
  // The profile's workspaces, each with its id, name and colour, the tones of its colour as
  // state.tones has the accent's, and tint, that colour as "#rrggbb" for a shell that tints its
  // frame, "" for our own grey; in the user's order: one at least once the snapshot is in. Main, the profile's own storage, has the id ''.
  workspaces: [],
  // The profile's pins, each {id, workspace, url, title, favicon}, in their order, a
  // workspace's in the order pinned. A pin has a tab in this window when a tab's pin is its
  // id. pins.js pins, unpins and opens one (docs/windows.md, "Pinned tabs").
  pins: [],
  // The shell's own menu, as Go last sent it when asked (menu.js).
  menu: [],
  // The menu bar's whole tree, off the Mac, as Go last sent it when asked (requestBarMenu).
  barMenu: [],
  // Go asking for the menu bar, off the Mac (Linux, Windows): open says F10's first menu
  // open, else Alt alone's bar for a moment with its first title focused; n counts the asks.
  menuBar: { open: false, n: 0 },
  // The report of the last run's crash, '' when it didn't crash or the notice was closed.
  crashLog: '',
  // macOS's report of that crash, or the folder it keeps its reports in; '' off the Mac.
  crashReport: '',
  // The extensions' buttons, null while the Extensions flag is off: installed, how many there
  // are, those turned off too; buttons, of those that are on, each {id, name, title, icon,
  // badge, badgeColor, badgeTextColor, enabled, pinned}, in the order the menu lists them; popup, the id of the extension whose popup is open, or ''; and prompt,
  // an install or a removal waiting for the user's answer, {id, name, version, icon,
  // permissions, remove}, or null.
  extensions: null,
  // The open right-click menu, or null (docs/daily-driver.md): its id, the tab and the
  // point in its page, what the press was on (link, linkText, src, media, selection,
  // editable), and actions, what can run there, each {id, title, group, enabled}, a
  // submenu with actions of its own. contextmenu.js answers it.
  contextMenu: null,
  // The profile's downloads, newest first, each {id, name, url, path, state, received,
  // total, paused}: state is progress, done, cancelled or failed, and total -1 when
  // unknown. downloads.js acts on one (docs/daily-driver.md).
  downloads: [],
  // The profile's bookmarks and folders, the tree as a flat list in its places, each {id,
  // parent, kind, title, url, added, modified, place} (ui/bookmarks.js): a shell shows a
  // star on an address that is one, and bookmark() sets it.
  bookmarks: [],
  // For a shell that asks for a folder at a time (folders.js): every folder, {id, parent,
  // title, place, count, sites}, the top's id '', and the ids of this window's tabs whose
  // address is bookmarked.
  bookmarkFolders: [],
  bookmarkedTabs: [],
  // The star's panel Go asks this window to show, {id, new}, new when the star or Cmd+D
  // has just made the bookmark id; null until the first. Each ask is a new object, so a
  // shell that closed the panel sees the next.
  bookmarkPanel: null,
  // The question Go asks this window before a big folder's Open all, {id, count, title,
  // line, yes} (bookmarks.js, openFolder); null until the first. Each is a new object.
  openFolderAsk: null,
  // The question Go asks this window before its pages close together, or the app ends, with
  // something to lose (docs/leave-site.md), or null: {id, title, lists, stay, leave}. Each
  // list is {kind, line, items, more, others}: kind pages or downloads, a row {name, note,
  // icon}, more how many are left out in words, others a row for each other profile. A shell
  // draws it over its pages, Stay with the keyboard, and answers answerLeaving {id, leave}.
  leaving: null,
  // The question Go asks this window before a page is installed as an app, or null, and the
  // app whose window this is, or null in a browser window (webapps.js).
  installApp: null,
  webApp: null,
  // The search engine typed words go to, {id, name}, for a field's placeholder.
  searchEngine: { id: '', name: '' },
  // The dialogs pages wait on, oldest first, each {id, tab, kind, title, message,
  // defaultText, ok, cancel, realm}: kind is alert, confirm, prompt, beforeunload or
  // signin, a site's request for a username and password, realm being its own words; ok and cancel
  // are the buttons' words, cancel "" for an alert. A shell shows its active tab's and
  // answers with answerDialog (dialogs.js). Kind passkey is a passkey request, whose
  // card changes in place: passkey is its step, {step, seq, primary, other, pin, accounts,
  // code, bluetooth} (docs/passkeys.md), host the site, ok its primary button or "", and
  // it is answered with answerPasskey; answerDialog with no cancels it. One with sheet is a
  // computer's, whose QR code a phone scanned: tab is 0, it shows over any tab as a bottom
  // sheet (sheetDialog), and its step's busy says something is waited for.
  dialogs: [],
  // The active tab's search while its find bar is open, or null: {tab, text, matches,
  // active}, active counting from 1 and 0 for none. find.js acts on it; focusFind asks the
  // shell to put the keyboard in its bar.
  find: null,
  // The tab whose page fills the screen in this window, as a video's full screen does, or
  // 0. While it does, the shell lays that page across the whole window and draws nothing
  // else; Go ends it on Escape (docs/daily-driver.md).
  pageFullScreen: 0,
  // The welcome tab while it has its window to itself, a first start's (docs/onboarding.md),
  // or 0: while it is the active tab a shell draws nothing around it but a strip to drag
  // the window by.
  welcome: 0,
  // The shell's own data, as it last saved it for this window, or null: what it needs to
  // lay itself out again after a reload. It comes only in the snapshot.
  data: null,
  // What the shell saved for the whole profile with saveProfileData, or null: kept on disk,
  // the same in every window, and there again after a restart.
  profileData: null,
  // The permission prompts open in the profile, each {id, tab, origin, kinds, once}: a
  // site asking to use its camera, microphone or notifications. A shell draws those of its
  // own tabs and answers with permissions.js (docs/daily-driver.md).
  permissionPrompts: [],
  openSites: {},
  // The saved logins offered at a field of a tab's page the person pressed, or null:
  // {id, tab, box, site, framed, field, logins: [{id, username, savedFor}]}, the box in
  // the tab's page. A shell lists them beside the field and answers passwordPick or
  // passwordDismiss (docs/password-autofill.md). It holds no password. generate says it
  // offers Generate password, which the shell asks for with passwordGenerate {offer,
  // length}; generating, that the list shows what was generated in its place.
  passwordOffer: null,
  // What Go generated for the offer showing, {offer, length, min, max, kinds: [{kind, tag,
  // password}]}, to this window alone, or null: it goes as the offer stops generating. A
  // pick sends passwordGeneratePick {offer, kind}, never the password.
  passwordGenerated: null,
  // The offer to save a login the person just signed in with, or to update a saved one's
  // password, or null: {id, tab, site, username, update, usernames}, usernames those the
  // site has saved already, for the shell to say Update while the name its field holds is one
  // of them. A shell asks and answers passwordSaveAnswer {offer, choice, username}: "save",
  // "never" or "dismiss", username the name to save under. passwordSaveShown is
  // what they typed, {offer, password}, once the shell asked for it with passwordSaveShow,
  // for them to look at; null otherwise.
  passwordSave: null,
  passwordSaveShown: null,
  // A tab's session history, as Go answers listHistory (history.js): {tab, entries,
  // current}, or null before any.
  history: null,
  // How many saved logins each tab's site has, by tab id, only the tabs with one or more:
  // the key in the address field shows it. sitePasswordsList is the panel of the site's
  // saved passwords, {tab, site, logins: [{id, username, savedFor}], check}, once the shell
  // asked for it with sitePasswordsList {tab}, with no password; check is whether Show and
  // Copy have the device check the person. sitePasswordAnswer is Go's last answer to the
  // panel's Show, Copy, Edit or Save: sitePasswordShown {id, password, heldUntil},
  // sitePasswordCopied {id, heldUntil}, sitePasswordEditing {id, username, password,
  // heldUntil} or sitePasswordSaved {id}, each with error in place of what was asked.
  sitePasswords: {},
  sitePasswordsList: null,
  sitePasswordAnswer: null,
  // The languages pages can be translated from and into, as core/translate names them
  // ("ja", "zh-Hans", "en"), English among them; empty before the catalogue comes. A tab's
  // translate is its page's translation, or null (translate.js, docs/translate.md).
  translateLanguages: [],
};

// The messages that are only state: each sets the fields it carries, whole. The one
// exception is tabs, whose tabs carry no favicon: each keeps the one it had (below).
const updates = new Set(['theme', 'windowColor', 'controls', 'keys', 'workspaces', 'update', 'crashLog', 'tabLayout', 'addressBarPosition', 'extensions', 'profileData', 'contextMenu', 'downloads', 'dialogs', 'prefs', 'find', 'pageFullScreen', 'welcome', 'searchEngine', 'permissionPrompts', 'openSites', 'bookmarks', 'bookmarkPanel', 'openFolderAsk', 'leaving', 'installApp', 'webApp', 'pins', 'menu', 'barMenu', 'passwordOffer', 'passwordSave', 'passwordSaveShown', 'bookmarkedTabs', 'sitePasswords', 'sitePasswordsList', 'translateLanguages']);

const listeners = [];

// onChange calls fn after each change to state, with the fields that changed and their
// new values: on each message from Go that carries state, and on saveData.
export function onChange(fn) {
  listeners.push(fn);
}

function change(fields) {
  Object.assign(state, fields);
  for (const fn of listeners) fn(fields);
}

// The root's colours follow the accent and the theme.
onChange((fields) => {
  if ('tones' in fields || 'theme' in fields) paintTheme(state.tones, state.theme);
});

// While an extension's popup is open, a press anywhere in the shell closes it. The one
// exception is the popup's own button, which the shell marks data-extension="<id>": that
// press goes to Go as any press on it does, and Go closes the popup it finds open. The
// engine closes it for a press outside the shell.
function closePopup(e) {
  const own = e.target.closest('[data-extension]');
  if (!own || own.dataset.extension !== state.extensions.popup) send({ t: 'extensionClosePopup' });
}
onChange((fields) => {
  if (!('extensions' in fields)) return;
  if (state.extensions?.popup) addEventListener('pointerdown', closePopup, true);
  else removeEventListener('pointerdown', closePopup, true);
});

// setPref sets one of Go's prefs, by its name in prefs (frameColor, theme, tabLayout,
// shell, addressBarPosition), with the checks the settings page's writes get: a value Go
// refuses changes nothing. Every window hears the change, as prefs and as the field it
// has of its own (windowColor, theme, ...).
export function setPref(name, value) {
  send({ t: 'setPref', name, value });
}

// saveData keeps value, any JSON, as this window's copy of the shell's own data, in place
// of what it was. Go keeps it and never reads it.
export function saveData(value) {
  change({ data: value });
  send({ t: 'data', data: value });
}

// saveProfileData keeps value, any JSON, as what this shell saves for the whole profile,
// in place of what it was. Go writes it to the profile and sends it to the shell in every
// window, this one too, as profileData; it never reads it.
export function saveProfileData(value) {
  change({ profileData: value });
  send({ t: 'profileData', data: value });
}

// How the shell's view waits until it has drawn what just changed: what connect was given.
let afterDraw;

// focusPage gives the keyboard to the active tab's page. The layout goes first, so the
// window already shows the tab when it gets the keyboard: once the view has drawn the
// change that asked for it, as a page marker learns the tab it shows only then.
export function focusPage() {
  afterDraw(() => {
    measureNow();
    send({ t: 'focusTab', id: state.active });
  });
}

// The helpers below each read the state they are given: the SDK's, or a framework's
// reactive copy of it, which then knows what was read.

// activeTab is the tab the address bar, back, forward and reload act on.
export function activeTab(s) {
  // An installed app's page in Android's one window is in no list of tabs: webApp has it.
  if (s.webApp?.tab?.id === s.active) return s.webApp.tab;
  return s.tabs.find((t) => t.id === s.active) || emptyTab;
}

// workspaceOf is the workspace a tab is in, for a shell to show it by: undefined while the
// profile has one workspace only, as every tab is then in it, and for one the list doesn't
// hold.
export function workspaceOf(s, tab) {
  if (s.workspaces.length < 2) return undefined;
  return s.workspaces.find((w) => w.id === tab.workspace);
}

// isNewTab says a tab has nothing loaded: a new tab, which starts no renderer until it has
// an address, so no page shows under the shell there. The shell draws its new tab there,
// or at least a backdrop in the page's colour (docs/windows.md#every-window-has-a-tab-decided-2026-11-18).
export function isNewTab(tab) {
  return !!tab && tab.id !== 0 && !tab.url && !tab.loading && !tab.page && !tab.notice;
}

// tabLabel is what a tab's entry says: the name the person gave it, else the title, else the host while the page is on its
// way, else New Tab.
export function tabLabel(tab) {
  if (tab.name || tab.title) return tab.name || tab.title;
  if (tab.url) {
    try {
      return hostName(tab.url) || tab.url;
    } catch {
      return tab.url;
    }
  }
  return 'New Tab';
}

// crashPaths is the crash notice's tooltip: the whole paths it names.
export function crashPaths(s = state) {
  return [s.crashLog, s.crashReport].filter(Boolean).join('\n');
}

// keyLabel is the key an action shows, as the menus show it, or '' when it has none.
export function keyLabel(s, action) {
  const keys = s.keys[action];
  return keys ? shown(keys, s.platform) : '';
}

// How much room each end of the top row leaves: the native window controls' space on
// whichever side they are, counted from inside the band the shell asked for, and 8px, the
// same gap the controls get, on an end without them.
export function controlSpace(s) {
  const c = s.controls;
  if (c.w <= 0) return { left: '8px', right: '8px' };
  const onLeft = c.x + c.w / 2 < window.innerWidth / 2;
  return onLeft
    ? { left: c.x + c.w + 8 - frame + 'px', right: '8px' }
    : { left: '8px', right: window.innerWidth - c.x + 8 - frame + 'px' };
}

// connect says ready, and from then on keeps state as Go sends it. handlers are the
// shell's own, by message kind, each called with the message after state has it and
// onChange has heard of it: suggestions, focusAddressBar, or any other. Once the snapshot
// is drawn it reports the layout and says shown. afterDraw(fn) calls fn once the view
// has drawn what changed: Vue's nextTick, Svelte's tick. Left out, the view is taken to
// draw as it hears of a change, as a shell with no framework does in its onChange. Call
// it once, as the shell's view is made.
export function connect(handlers = {}, drawn = (fn) => fn()) {
  afterDraw = drawn;
  mark('shell.mounted');
  firstPaint();
  inputs();
  channel.listen(
    (m) => {
      // A shell that asks for a folder at a time keeps its bookmarks from them (folders.js).
      const folders = folderMessage(m);
      switch (m.t) {
        case 'snapshot': {
          const { t, ...all } = m;
          change({ ...all, ...folders, loaded: true });
          mark('shell.snapshot');
          break;
        }
        // Go asks for a span to end once what it just sent is drawn.
        case 'paint':
          painted(() => end(m.span));
          break;
        case 'tab':
          change({ tabs: state.tabs.map((t) => (t.id === m.tab.id ? m.tab : t)) });
          break;
        // A running download's step: its row alone, the list otherwise as it was.
        case 'download':
          change({ downloads: state.downloads.map((d) => (d.id === m.download.id ? m.download : d)) });
          break;
        case 'menuBar':
          change({ menuBar: { open: !!m.open, n: state.menuBar.n + 1 } });
          break;
        // Go leaves the favicons out of the list, a data URL each it would send again on
        // every change: a tab keeps the favicon it had. A tab new to the window comes with
        // its own in a tab message after this.
        case 'tabs': {
          const { t, ...fields } = m;
          const had = new Map(state.tabs.map((x) => [x.id, x.favicon]));
          fields.tabs = m.tabs.map((x) => (had.get(x.id) ? { ...x, favicon: had.get(x.id) } : x));
          change(fields);
          break;
        }
        case 'history':
          change({ history: { tab: m.tab, entries: m.entries || [], current: m.current } });
          break;
        // The passwords generated go as soon as the list no longer shows them.
        case 'passwordOffer':
          change(m.passwordOffer?.generating ? { passwordOffer: m.passwordOffer } : { passwordOffer: m.passwordOffer, passwordGenerated: null });
          break;
        case 'passwordGenerated':
          change({ passwordGenerated: m });
          break;
        case 'sitePasswordShown':
        case 'sitePasswordCopied':
        case 'sitePasswordEditing':
        case 'sitePasswordSaved':
          change({ sitePasswordAnswer: m });
          break;
        // What an action of Go's did, where nothing else shows it.
        case 'toast':
          toast(m.text);
          break;
        // The picture behind the new tab, and what its panel offers, to whoever asked.
        case 'background':
        case 'backgroundChoices':
        case 'backgroundMoves':
          takeBackground(m);
          break;
        // Settings' Background: the new tab it opened opens its panel.
        case 'chooseBackground':
          wantPanel();
          break;
        case 'bookmarkFolders':
        case 'bookmarkFolder':
        case 'bookmarkSearch':
          if (folders) change(folders);
          break;
        default:
          if (updates.has(m.t)) {
            const { t, ...fields } = m;
            change(fields);
          }
      }
      handlers[m.t]?.(m);
      // Once the page shows it, and Go has its regions to route clicks, Go marks the app
      // ready.
      if (m.t === 'snapshot') {
        afterDraw(() => {
          reportLayout();
          send({ t: 'shown' });
        });
      }
    },
    () => send(asksFolders() ? { t: 'ready', without: ['bookmarks'] } : { t: 'ready' }),
  );
}
