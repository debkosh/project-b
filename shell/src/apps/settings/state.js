// The settings page's copy of what the managers own. It is only ever replaced by what
// they send, and the page starts from a snapshot.

import { reactive } from 'vue';
import { bridge } from '@/bridge.js';
import { extensionsMessage } from '@extensions';
import { importMessage } from '@/ui/imports.js';

const channel = bridge('settings');
export const send = channel.send;
export const { mark, end, firstPaint } = channel.timeline;

export const state = reactive({
  ready: false,
  windowColor: '',
  // Its tones, light and dark, from Go, which the page paints itself with: null until the
  // snapshot.
  tones: null,
  tabLayout: 'vertical',
  // Where a phone shell puts its address bar: 'bottom' or 'top'.
  addressBarPosition: 'bottom',
  // A phone's shells to choose from, and the one in use: {shell, shells}, null off a phone.
  androidShells: null,
  // What a start opens: 'continue', the windows and tabs as they were, or 'fresh', a window opened
  // as the shell opens one.
  start: 'continue',
  // 'system', 'light' or 'dark', as Go's theme pref says.
  theme: 'system',
  // The search engine typed words go to, by its id, and the list to choose from, each
  // {id, name}.
  searchEngine: '',
  searchEngines: [],
  // Secure DNS's providers, each {id, name, template}, and the last check of the provider
  // in use, {host, ok}, host "" before one answers (docs/secure-dns.md). dnsCustomOpen
  // shows the custom row while Custom is chosen and no template is kept yet.
  dnsProviders: [],
  dnsCheck: { host: '', ok: false },
  dnsCustomOpen: false,
  autoUpdate: true,
  // The channel updates come from, 'stable' or 'dev'.
  channel: 'stable',
  update: { phase: '' },
  // What Clear browsing data last cleared, as Go said, {since, history, siteData, cache,
  // downloads}; null before it has. clearCounts is how many pages each of its ranges
  // would take, by the range's name, as Go last said; null before the dialog asks.
  cleared: null,
  clearCounts: null,
  // The Downloads folder, the whole path, where downloads go while the pref downloadFolder
  // is "".
  downloadsFolder: '',
  // The person's home folder, which Save to shows as ~.
  homeFolder: '',
  // Whether the app is the system's default browser, as the page opened or since it asked.
  isDefault: false,
  // The Linux desktop, "gnome", "kde" or "other", whose own settings set the default browser;
  // "" off Linux.
  desktop: '',
  running: '',
  // The section showing: the one Go asks for when it opens the page at one, or the one the
  // user picked. '' is the first.
  section: '',
  // How many times Go has asked for a section since the page started, so asking again for
  // the one showing goes to it again.
  sectionAsked: 0,
  keyboard: { platform: 'mac', templates: [], template: '', following: true, groups: [], missing: [], gone: [], problems: [] },
  // Every flag with its saved value, whether its build has it, and whether it waits for a
  // relaunch.
  flags: [],
  // The web-features registry for this platform, the most needed first: each feature, what it
  // is, and what a person gets of it here. Read only.
  webFeatures: [],
  // Open source licences, once its page asks (docs/licences.md): {ours, chromium}, each a
  // list of parts {id, name, version, url}; and the texts read so far, by their part's id.
  licences: null,
  licenceTexts: {},
  // This profile in the list: its name, the template it was made from or last reset to,
  // the templates, the id of the shell it loads, and the shells to choose from, each with
  // its id and name. null in a copy on a folder named outright, which isn't listed.
  profile: null,
  // The profile's workspaces, each with its id, name and colour, in the user's order.
  workspaces: [],
  // The number of tabs open in each workspace, by its id; one with none isn't in it.
  workspaceTabs: {},
  // The sites installed as apps, each {id, name, site, workspace, icon}, icon an address to
  // draw, in the order they were installed (docs/web-apps.md).
  apps: [],
  // Each site's settings, by origin: each {origin, settings}, a setting being {kind, title,
  // value}, value 'allow' or 'block'.
  siteSettings: [],
  // Sites, one row per site, its registrable domain: {site, origins, hosts, cookies,
  // bytes}, its origins with a setting and its hosts whose storage keeps something, in
  // every workspace, as the engine last counted.
  sites: [],
  // The profile's own passkeys (docs/passkeys.md): how many, and, once the Passkeys page
  // asked for them, each as {id, site, title, secondary, unnamed, created}; null before.
  passkeyCount: 0,
  passkeys: null,
  // The profile's key doesn't open on this device, so its passkeys can't be shown.
  passkeysNotHere: false,
  // The desktop's keyring gave no key, so the passkeys couldn't be listed (keyring.js).
  passkeysKeyring: false,
  // The profile's saved logins (docs/passwords.md): how many, and, once the Passwords page
  // has asked, each {id, site, origin, username, created}, with no password. passwordAnswer
  // is Go's last answer to this page's Show or Copy: passwordShown {id, password} or
  // passwordCopied {id, what}, either with error in place of what was asked.
  // passwordsNever is the sites the person said never to offer to save a password on, each
  // {origin, site}, which comes with the list.
  passwordCount: 0,
  // passwordCheck is whether Show and Copy have the device check the person: not on Linux.
  passwordCheck: true,
  passwords: null,
  passwordsNever: [],
  passwordAnswer: null,
  // The person's sparks (docs/site-features.md): {id, name, description, match, runAt, on,
  // error}; the one whose source Go last sent, {id, source, fileName}; and Go's word on the
  // last save, '' when it took, null before one. An import's sparks the profile already
  // has, [{index, file, name, version, keptVersion, renameTo}], and then what it did,
  // {added, replaced, renamed, skipped: [{file, name, reason}]}; and the last export's zip,
  // {data (base64), count, fileName}. The system sparks, the app's own, are apart, each with
  // system: true.
  sparks: [],
  systemSparks: [],
  sparkSource: null,
  sparkProblem: null,
  sparkClashes: null,
  sparkImported: null,
  sparkZip: null,
  // The kinds of setting settings can set for a site, in order, each {kind, title}.
  siteKinds: [],
  // How each site's open pages reached them, by origin: {connection, note, danger},
  // connection 'secure' or 'insecure', note why in one line, danger {kind, list} while the
  // dangerous sites' lists name one of them.
  siteConnections: {},
  // The block lists (docs/blocking.md), as Go shows them: {downloaded, published, groups},
  // each group {id, title, about, blocker, on, onCount, total, lists}, each list {id, title,
  // about, home, licence, on, changed, size, downloaded}. The test group is never in it.
  blocking: { downloaded: false, groups: [] },
  // Go's prefs, all of them, by their names in the file, as a shell has them: what setPref
  // sets. Bookmarks reads where bookmarks show from them.
  prefs: {},
  // The bookmark folders (docs/bookmark-folders.md), for the bookmarks bar's folder list:
  // the page does without the whole tree Go would send as bookmarks.
  bookmarkFolders: [],
  // Sync (docs/sync.md): its status as Go sends it, {on, syncing, host, lastSynced, error,
  // problem, locked}; the bucket's address while it is on, which Reconnect fills in; and a
  // project-b://sync link Go was handed, which opens the set-up, '' once it has.
  // backup is its backup code, {made}, or null for none.
  sync: { on: false, syncing: false, host: '', lastSynced: 0, error: '', problem: '', locked: false, backup: null },
  syncAddress: '',
  // The address of the server to start with, which fills the set-up, and the one it had
  // before, which a device set up then has saved.
  syncStart: '',
  syncStartBefore: '',
  // What deleting a workspace would lose on its open pages, as Go last answered askWorkspace:
  // {id, lists}, the lists as a shell's leaving has them (docs/leave-site.md).
  workspaceLoss: null,
  // Whether this device can scan a backup code's QR (a phone).
  canScan: false,
  syncLink: '',
  // Sync details (docs/sync-details.md): what Go last answered syncDetails with, null before;
  // and whether its Reconnect… asked the Sync card to open its set-up.
  syncDetails: null,
  syncReconnect: false,
  // Translating pages (docs/translate.md): the languages there are, those downloaded, each
  // {lang, size}, and the system's language, as core/translate names them.
  translate: { languages: [], downloaded: [], system: '' },
});

// Go's answers to what Sync asked, each heard by every function here.
export const syncAnswers = new Set();
// What Sync asks of Go for an answer goes with a number, n, which the answer brings back
// (docs/sync.md). A Dialog takes the answer to what it asked last and no other: the answer to
// what was asked before a Cancel can come after the Dialog was opened again and asked anew.
let syncAsks = 0;
export const numbered = (m) => ({ ...m, n: ++syncAsks });
const syncAnswerTypes = new Set(['syncProposal', 'syncBucket', 'syncConnected', 'syncPassphraseChanged', 'syncDisconnected', 'syncStartedFresh', 'syncSuggested', 'syncBackupMade', 'syncBackupSettled', 'syncBackupChecked', 'syncBackupCopied', 'syncBackupScanned']);

// setPref sets one of Go's prefs by its name in prefs, as a shell's does.
export function setPref(name, value) {
  send({ t: 'setPref', name, value: String(value) });
}

export function connect() {
  channel.listen(
    (m) => {
      extensionsMessage(m);
      if (importMessage(m)) return;
      if (syncAnswerTypes.has(m.t)) {
        for (const f of syncAnswers) f(m);
        return;
      }
      switch (m.t) {
        case 'snapshot':
          Object.assign(state, {
            windowColor: m.windowColor,
            tones: m.tones,
            tabLayout: m.tabLayout,
            addressBarPosition: m.addressBarPosition,
            androidShells: m.androidShells || null,
            theme: m.theme,
            start: m.start,
            searchEngine: m.searchEngine,
            searchEngines: m.searchEngines || [],
            autoUpdate: m.autoUpdate,
            channel: m.channel || 'stable',
            isDefault: !!m.isDefault,
            desktop: m.desktop || '',
            update: m.update,
            running: m.running,
            keyboard: m.keyboard,
            flags: m.flags,
            webFeatures: m.webFeatures,
            section: m.section,
            profile: m.profile || null,
            workspaces: m.workspaces,
            workspaceTabs: m.workspaceTabs,
            apps: m.apps || [],
            siteSettings: m.siteSettings,
            sites: m.sites || [],
            passkeyCount: m.passkeyCount || 0,
            passwordCount: m.passwordCount || 0,
            passwordCheck: m.passwordCheck !== false,
            downloadsFolder: m.downloadsFolder || '',
            dnsProviders: m.dnsProviders || [],
            dnsCheck: m.dnsCheck || { host: '', ok: false },
            homeFolder: m.homeFolder || '',
            sparks: m.sparks || [],
            systemSparks: m.systemSparks || [],
            siteKinds: m.siteKinds,
            siteConnections: m.siteConnections,
            blocking: m.blocking || state.blocking,
            prefs: m.prefs || {},
            bookmarkFolders: m.bookmarkFolders || [],
            sync: m.sync || state.sync,
            syncAddress: m.syncAddress || '',
            syncStart: m.syncStart || '',
            syncStartBefore: m.syncStartBefore || '',
            canScan: !!m.canScan,
            translate: m.translate || state.translate,
            ready: true,
          });
          mark('settings.snapshot');
          break;
        case 'searchEngine':
          state.searchEngine = m.searchEngine;
          break;
        case 'start':
          state.start = m.start;
          break;
        case 'theme':
          state.theme = m.theme;
          break;
        case 'tabLayout':
          state.tabLayout = m.tabLayout;
          break;
        case 'addressBarPosition':
          state.addressBarPosition = m.addressBarPosition;
          break;
        case 'androidShells':
          state.androidShells = m.androidShells;
          break;
        case 'autoUpdate':
          state.autoUpdate = m.autoUpdate;
          break;
        case 'channel':
          state.channel = m.channel;
          break;
        case 'update':
          state.update = m.update;
          break;
        case 'dataCleared':
          state.cleared = m;
          break;
        case 'clearDataCounts':
          state.clearCounts = m.pages;
          break;
        case 'isDefault':
          state.isDefault = m.isDefault;
          break;
        case 'windowColor':
          state.windowColor = m.windowColor;
          state.tones = m.tones;
          break;
        case 'section':
          state.section = m.section;
          state.sectionAsked++;
          break;
        case 'keyboard':
          state.keyboard = m.keyboard;
          break;
        case 'flags':
          state.flags = m.flags;
          break;
        case 'licences':
          state.licences = m.licences;
          break;
        case 'licence':
          state.licenceTexts[m.id] = m.text;
          break;
        case 'profile':
          state.profile = m.profile;
          break;
        case 'workspaceLoss':
          state.workspaceLoss = m.workspaceLoss;
          break;
        case 'workspaces':
          state.workspaces = m.workspaces;
          break;
        case 'apps':
          state.apps = m.apps;
          break;
        case 'workspaceTabs':
          state.workspaceTabs = m.workspaceTabs;
          break;
        case 'siteConnections':
          state.siteConnections = m.siteConnections;
          break;
        case 'blocking':
          state.blocking = m.blocking;
          break;
        case 'sparks':
          state.sparks = m.sparks;
          state.systemSparks = m.systemSparks || [];
          break;
        case 'sparkSource':
          state.sparkSource = { id: m.id, source: m.source, fileName: m.fileName };
          break;
        case 'sparkSaved':
          state.sparkProblem = m.problem;
          break;
        case 'sparkClashes':
          state.sparkClashes = m.clashes;
          break;
        case 'sparkImported':
          state.sparkImported = m.imported;
          break;
        case 'sparkZip':
          state.sparkZip = { data: m.data, count: m.count, fileName: m.fileName };
          break;
        case 'siteSettings':
          state.siteSettings = m.siteSettings;
          break;
        case 'sites':
          state.sites = m.sites;
          break;
        case 'passkeyCount':
          state.passkeyCount = m.passkeyCount;
          break;
        case 'passwordCount':
          state.passwordCount = m.passwordCount;
          break;
        case 'passwords':
          state.passwords = m.passwords;
          state.passwordsNever = m.never || [];
          break;
        case 'passwordShown':
        case 'passwordCopied':
          state.passwordAnswer = m;
          break;
        case 'passkeys':
          state.passkeys = m.passkeys;
          state.passkeysNotHere = !!m.notHere;
          state.passkeysKeyring = !!m.keyring;
          break;
        case 'prefs':
          state.prefs = m.prefs;
          break;
        case 'dnsCheck':
          state.dnsCheck = { host: m.host, ok: m.ok };
          break;
        case 'bookmarkFolders':
          state.bookmarkFolders = m.bookmarkFolders;
          break;
        case 'sync':
          state.sync = m.sync;
          state.syncAddress = m.address || '';
          break;
        case 'syncDetails':
          state.syncDetails = m.details;
          break;
        case 'translate':
          state.translate = m.translate;
          break;
        case 'syncLink':
          state.syncLink = m.link;
          break;
      }
    },
    () => send({ t: 'ready', without: ['bookmarks'] }),
  );
}
