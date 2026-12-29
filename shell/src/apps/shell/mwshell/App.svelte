<script>
  import { shownAddress } from '@/names.js';
  import { closeInnermost } from '@/ui/escape.js';
  import { tick } from 'svelte';
  import { activeTab, answerOpenFolder, connect, drag, focusPage, foldersAtATime, goToHistory, historyRows, listHistory, openFolder as openAllOf, page, searchBookmarks, send, setFrame, shell, showingFolders, state as go, tabLabel } from '@/sdk/svelte.svelte.js';
  import { bookmarksUnder, byId, foldersFor, hasFolder } from '@/ui/bookmarks.js';
  import { untrack } from 'svelte';
  import { chooseSuggestion } from '@/sdk/suggest.js';
  import { toolbarAtFoot } from '@/ui/behind.js';
  import { bareURL } from './queries.js';
  import { extensionsBuilt } from '@extensions';
  import AppBar from './AppBar.svelte';
  import BookmarkSheet from './BookmarkSheet.svelte';
  import CardMenu from './CardMenu.svelte';
  import CrashBar from './CrashBar.svelte';
  import DownloadBar from './DownloadBar.svelte';
  import FindBar from './FindBar.svelte';
  import FolderSheet from './FolderSheet.svelte';
  import Extensions from './Extensions.svelte';
  import GroupSheet from './GroupSheet.svelte';
  import InstallSheet from './InstallSheet.svelte';
  import LinkSheet from './LinkSheet.svelte';
  import MarksBar from './MarksBar.svelte';
  import MenuSheet from './MenuSheet.svelte';
  import MoveSheet from './MoveSheet.svelte';
  import OpenFolderAsk from './OpenFolderAsk.svelte';
  import SiteSheet from './SiteSheet.svelte';
  import TranslateCard from './TranslateCard.svelte';
  import TranslateSheet from './TranslateSheet.svelte';
  import SitePasswordsSheet from './SitePasswordsSheet.svelte';
  import CertificateSheet from './CertificateSheet.svelte';
  import ComputerSheet from './ComputerSheet.svelte';
  import Leaving from './Leaving.svelte';
  import PageDialog from './PageDialog.svelte';
  import PageNotice from './PageNotice.svelte';
  import PasswordBar from './PasswordBar.svelte';
  import PasswordSaveSheet from './PasswordSaveSheet.svelte';
  import PermissionSheet from './PermissionSheet.svelte';
  import RowsSheet from './RowsSheet.svelte';
  import { paint, swatches } from '@/ui/hues.js';
  import { answerPermission, promptFor } from '@/sdk/sites.js';
  import NewTab from './NewTab.svelte';
  import Strip from './Strip.svelte';
  import Switcher from './Switcher.svelte';
  import Toolbar from './Toolbar.svelte';
  import UpdateBar from './UpdateBar.svelte';
  import { groupLabel, groupOf } from './groups.js';

  // The phone's shell: the page, and under it one bar, the address, the tab count and ⋯,
  // with the group strip over the bar while the active tab is in a group, and the bookmarks
  // bar over those while it is on (under the address bar on top). Everything else
  // is a sheet one of them opens: the switcher over the page, the rest from the bottom. The
  // page reaches the window's edges: no band.
  setFrame(0);

  const tab = $derived(activeTab(go));
  // The installed app whose page shows, which has the window to itself: no bar of ours but
  // AppBar's on another site (docs/web-apps.md, "On Android, in the one window").
  const app = $derived(go.webApp);
  $effect(() => {
    if (app) editing = false;
  });
  // Go's question before the shown tab's site goes on the Home screen.
  const install = $derived(go.installApp && go.installApp.tab === go.active ? go.installApp : null);
  // The address bar on top, as a setting has it, rather than at the foot. The group strip
  // stays at the foot either way, as Chrome's does.
  const top = $derived(go.addressBarPosition === 'top');
  // What is open over the page: '', 'switcher', 'menu', 'extensions', 'group' (the active
  // tab's, or the one in sheetGroup), 'card' (cardTab's menu), 'link' (a long press in
  // the page), 'bookmark' (the star's panel) or 'folder' (a folder of the bookmarks bar,
  // sheetFolder), 'hold' (what a hold on something gave, held).
  let sheet = $state('');
  // The sheet the certificate's sheet goes back to: "site", or "" from a notice.
  let certFrom = $state('');
  let sheetGroup = $state('');
  let sheetFolder = $state('');
  let cardTab = $state(0);
  // The star's panel Go asks for once the menu's Bookmark has bookmarked the page
  // (docs/bookmark-folders.md), and a new key for each ask, so each starts afresh.
  let marked = $state(null);
  let asks = 0;
  $effect(() => {
    const p = go.bookmarkPanel;
    if (!p) return;
    untrack(() => {
      marked = { ...p, key: ++asks };
      sheet = 'bookmark';
    });
  });
  // The panel's bookmark: Go sends it with the panel, and once its folder, shown while the
  // panel is, has come, the tree has it as it is now. Gone from that folder, it was moved,
  // here or elsewhere, or removed: it is asked of Go by its address, and followed to its
  // folder, or the panel closes. Meanwhile the panel keeps the copy it has.
  const markedFolder = $derived(marked?.bookmark?.parent ?? '');
  const markedHere = $derived(marked && hasFolder(go.bookmarks, markedFolder) ? byId(go.bookmarks, marked.id) : undefined);
  const markedBookmark = $derived(marked && (markedHere || marked.bookmark));
  showingFolders(() => (marked && sheet === 'bookmark' ? [markedFolder] : []));
  $effect(() => {
    if (!marked || sheet !== 'bookmark' || markedHere || !hasFolder(go.bookmarks, markedFolder)) return;
    const ask = marked;
    searchBookmarks(ask.bookmark.url, '', 0, 100000).then(({ found }) => {
      if (marked !== ask) return;
      const b = found.find((e) => e.id === ask.id);
      if (b) marked = { ...ask, bookmark: b };
      else if (sheet === 'bookmark') sheet = '';
    });
  });
  // The offer to save a password just signed in with, when it is for the tab shown.
  const saveOffer = $derived(go.passwordSave && Number(go.passwordSave.tab) === go.active ? go.passwordSave : null);
  // The shown tab's permission prompt, a sheet over the window, which the back key dismisses.
  const permission = $derived(promptFor(go, go.active));
  // What a long press in the page was on, for the 'link' sheet.
  let pressed = $state(null);
  // Where a card's menu was opened from: the switcher, which it goes back to, or the strip.
  let cardFrom = $state('switcher');

  // What a hold gives (docs/shells.md, What a hold gives). Anything that is a page, a link,
  // a bookmark or a tab gives the link sheet, with the thing's own rows after it; anything
  // else a sheet of its own rows. held is { link: { url, title, rows } } or { label, head,
  // rows }, and back, the sheet it goes back to once done, as the switcher for a group's
  // card or a workspace's chip.
  let held = $state(null);
  function hold(what) {
    held = what;
    sheet = 'hold';
  }
  function holdLink(url, title, rows = []) {
    hold({ link: { url, title, rows } });
  }
  // The density, from a new tab section's ⋯: the one choice Settings, Appearance has too.
  const densityNames = { compact: 'Compact', tiles: 'Tiles', list: 'List' };
  function chooseDensity() {
    const now = densityNames[go.prefs.density] ? go.prefs.density : 'compact';
    hold({
      label: 'Density',
      head: 'Density',
      rows: Object.entries(densityNames).map(([value, label]) => ({ label, icon: value === now ? 'check' : '', current: value === now, run: () => send({ t: 'setPref', name: 'density', value }) })),
    });
  }
  // A hold on Back or Forward in the menu: the pages that way, nearest first, as Go lists
  // the tab's history, each going there in one step; then the whole of History.
  // The answer is a history newer than the one there was at the hold: an earlier answer
  // for the same tab would show pages since gone.
  let historySide = $state('');
  let historyBefore = null;
  function holdHistory(side) {
    historyBefore = go.history;
    historySide = side;
    listHistory();
  }
  $effect(() => {
    const side = historySide;
    if (!side || go.history === historyBefore || go.history?.tab !== go.active) return;
    const id = go.active;
    const host = (url) => shownAddress(url).replace(/^https?:\/\/(www\.)?/, '').replace(/\/$/, '');
    const rows = historyRows(go.history, id, side).map((e) => ({ key: e.index, flush: true, label: e.title || host(e.url), detail: e.title ? host(e.url).split('/')[0] : '', run: () => goToHistory(id, e.index) }));
    untrack(() => {
      historySide = '';
      const name = side === 'back' ? 'Back history' : 'Forward history';
      hold({ label: name, head: name, rows: [...rows, { key: 'all', icon: 'history', label: 'Show full history', run: () => send({ t: 'run', text: 'history.show' }) }] });
    });
  });

  // A short note over the foot of the page, as Link copied, gone after a moment.
  let note = $state('');
  let noted = 0;
  // A sheet opening takes any note away, so none lies over its rows.
  $effect(() => {
    if (sheet) untrack(() => (note = ''));
  });
  function say(text) {
    note = text;
    clearTimeout(noted);
    noted = setTimeout(() => (note = ''), 2000);
  }
  // The workspace new tabs open in, and the switcher shows: the active tab's, until the
  // user picks another.
  let workspace = $state('');
  let address = $state();
  // The tab last made active, so each change of it is seen once.
  let active = 0;
  // Whether the address is being edited, which the phone's back key ends, as it closes a
  // sheet: while either is so, the engine gives the key to the shell (backCloses).
  let editing = $state(false);
  // The Tabs page's field: what it holds, forgotten as the page closes, whether it has the
  // keyboard, and how much of the cards its rows cover.
  let tabsField = $state();
  let query = $state('');
  let typing = $state(false);
  let covered = $state(0);
  let switcher = $state();
  $effect(() => {
    if (sheet !== 'switcher') query = '';
  });
  // Whether a dialog shows, the shown tab's page's or a computer's request.
  const asking = $derived(go.dialogs.some((d) => d.tab === go.active || d.sheet));
  // The shown tab's find bar, in the toolbar's place, which the back key closes.
  let findBar = $state();
  // The new tab page, while the shown tab has no page yet.
  let newTabPage = $state();
  // Back from the switcher, where tabs may have closed, its lists are asked for again.
  let wasOnTabs = false;
  $effect(() => {
    const onTabs = sheet === 'switcher';
    if (wasOnTabs && !onTabs) untrack(() => newTabPage?.refresh());
    wasOnTabs = onTabs;
  });
  // Whether its Background panel is open, which the back key closes.
  let choosing = $state(false);
  const finding = $derived(!!go.find && go.find.tab === go.active);
  // While the phone's soft keyboard is up the bars under the page step aside, so a dialog
  // or a field in the page has the room down to the keyboard; they stay while the shell's
  // own field has it, the address, the Tabs page's or find (docs/design-system.md, On a phone).
  let keyboard = $state(false);
  // A bar at the page's foot under a finger dragging it: the page's area over the bars.
  let lifted = $state(false);
  const aside = $derived(keyboard && !editing && !typing && !finding);
  $effect(() => send({ t: 'backCloses', on: !!sheet || !!go.leaving || !!openAsk || editing || asking || finding || !!permission || !!install || choosing }));

  // The phone's back key: of what has a layer (escape.js), as a sheet, the page's dialog and Go's
  // question have, the one on top closes, a question answered no; else the site's question, the find
  // bar or the editing ends.
  function backKey() {
    if (closeInnermost()) return;
    if (sheet) sheet = '';
    else if (permission) answerPermission(permission, 'dismiss');
    else if (finding) findBar.close();
    else if (editing) {
      address.blur();
      focusPage();
    }
  }

  // The bars hide while the page scrolls down and come back when it scrolls up, for another
  // tab, the address, a sheet or a page that starts loading (docs/shells.md, Bars that hide
  // on scroll). The page's room changes only while the bars cover it, so nothing but the page
  // ever shows where they were, and the page is resized once each way:
  // - Going, the page takes their room first, under them (over), and once it has drawn
  //   there they slide off it (away).
  // - Coming back, they slide in over the page, and once they are in the page gives their
  //   room back.
  // A change of mind mid-slide turns the slide round where it is. shown is what was last
  // asked for, which the window carries as data-bars for a test; over and away follow it.
  let over = $state(false);
  let away = $state(false);
  let shown = $state(true);
  // Each ask's number, so a slide that ends after another ask leaves the room alone.
  let asked = 0;
  // The bars' heights, for the margins that lay them over the page; and --covered, how much
  // of the page's foot they cover while over it and in place, which what floats at the
  // foot keeps clear of.
  let headHeight = $state(0);
  let stripHeight = $state(0);
  let footHeight = $state(0);
  // Whether the page has just taken the bars' room or given it back. Resizing the page
  // under a finger is a scroll of its own to content: the page moves under the finger, or
  // its end comes closer, and content says the direction changed. Taken for the person's,
  // that turned the bars back and forth near the top of a page. A direction while
  // settling, settle ms from a resize, is the resize's, and is let go; it also keeps a
  // finger's small wobble from turning the bars at once. The window carries data-settling
  // meanwhile, for a test to wait on.
  let settling = $state(false);
  let settled = 0;
  const settle = 300;

  function room(give) {
    if (over === give) return;
    over = give;
    settling = true;
    clearTimeout(settled);
    settled = setTimeout(() => (settling = false), settle);
  }

  // A few frames: the page's new room goes to Go in the next one, and the page draws into
  // it in the ones after, still under the bars.
  function frames(n, then) {
    requestAnimationFrame(() => (n > 1 ? frames(n - 1, then) : then()));
  }

  async function bars(show) {
    if (show === shown) return;
    shown = show;
    const ask = ++asked;
    if (show) {
      // In over the page from wherever they are, and the room back once they're in: when
      // their slides end, or at once with none, as when they never left, under reduced
      // motion, or while they aren't drawn.
      away = false;
      await tick();
      const slides = [...document.querySelectorAll('.bars')].flatMap((bar) => bar.getAnimations());
      await Promise.allSettled(slides.map((slide) => slide.finished));
      if (ask === asked) room(false);
    } else {
      room(true);
      frames(3, () => ask === asked && (away = true));
    }
  }

  // The toolbar is right over Android's navigation bar, with nothing over either; the
  // Background panel leaves both in view.
  $effect(() => toolbarAtFoot(shown && !top && !app && !full && !keyboard && !sheet && !permission && !install && !openAsk && !go.leaving));

  // A page that starts loading in the active tab brings the bars back, as Chrome's do.
  let loading = '';
  $effect(() => {
    const now = tab.loading ? tab.url : '';
    if (now && now !== loading) bars(true);
    loading = now;
  });

  function scrolled(m) {
    const editing = document.activeElement?.getAttribute('aria-label') === 'Address';
    if (m.tab === go.active) translateCard?.scrolled();
    if (settling || app) return;
    if (m.tab === go.active && !sheet && !editing && !finding) bars(m.direction !== 'down');
  }

  $effect(() => {
    if (sheet) bars(true);
  });

  // Space for the native window buttons, which a phone hasn't: a desktop window, as on
  // the mock, keeps the page from under them.
  // A page in full screen, the shown tab's: the shell draws nothing over it, its bars and
  // notices gone and their room the page's, and a sheet open or the address being edited
  // ends as it starts. Go ends it on the back key.
  // A first start's welcome has the screen so too, with the system's bars kept
  // (docs/onboarding.md).
  const full = $derived((go.pageFullScreen !== 0 && go.pageFullScreen === go.active) || (go.welcome !== 0 && go.welcome === go.active));
  $effect(() => {
    if (!full) return;
    sheet = '';
    address?.blur();
  });
  const clear = $derived(go.controls?.h > 0 ? go.controls.y + go.controls.h : 0);

  // Go's tab groups (docs/groups.md): the active tab's, and the one whose sheet is open.
  const group = $derived(groupOf(go.groups, go.active));
  const tabsOf = (g) => g.tabs.map((id) => go.tabs.find((t) => t.id === id)).filter(Boolean);
  const shownGroup = $derived(go.groups.find((g) => g.id === sheetGroup) || null);

  // The bookmarks bar, while its pref is on (docs/bookmark-folders.md, Where bookmarks
  // show): one of the bars, under the address bar on top, else in the strip's part, over
  // the group strip, so it hides with them and the page's room counts it. A bookmark in it,
  // or in a folder's sheet, loads in the shown tab.
  const marksBar = $derived(!!go.prefs.bookmarksBar);
  function openMark(url) {
    sheet = '';
    send({ t: 'navigate', text: url });
    focusPage();
  }
  function openFolder(id) {
    sheetFolder = id;
    sheet = 'folder';
  }

  // A tab that becomes active with a page has the keyboard from Go, as it changes
  // (docs/windows.md#focus-is-gos-decided-2026-12-04); the first, as the shell is made, as
  // when it reloads, asks for it here. One with nothing in it that the person asked for has
  // the address focused, the keyboard up, to type where to go; another, as at a start or once
  // the last tab closed, shows the new tab page with the keyboard down, covering none of it.
  let wanted = false;
  function activated() {
    if (go.active === active) return;
    const made = !active;
    active = go.active;
    bars(true);
    workspace = tab.workspace || '';
    pasted = null;
    address?.blur();
    if (wanted && !tab.url && !tab.page) address?.focus();
    else if (made && tab.url !== '') focusPage();
    wanted = false;
  }

  // A new tab the person asked for, or with a tab's id, one in that tab's group, starting
  // one with it when it has none.
  function newTab(groupWith = 0) {
    sheet = '';
    wanted = true;
    send(groupWith ? { t: 'newTab', groupWith } : { t: 'newTab', workspace });
  }

  // The holds of the bar: the tab count's, and the rest of it.
  function holdCount() {
    hold({
      label: 'Tab actions',
      rows: [
        { icon: 'plus', label: 'New tab', run: () => newTab() },
        group && { icon: 'group', label: 'New tab in group', run: () => newTab(go.active) },
        { icon: 'close', label: 'Close this tab', run: () => closeTabs([go.active]) },
      ].filter(Boolean),
    });
  }
  // Held, the bar asks Go what is copied would open (pasteTarget), and its sheet opens with
  // the answer, so no row comes in under the finger: Paste and go first, saying where, unless
  // nothing is copied. On a page it goes there in this tab, with the page's Copy link and
  // Share after it; on Tabs or one of our pages, in a new tab, with New tab after it. An empty
  // tab with nothing copied has no row to give, and gives no sheet. What another app copied
  // Go leaves unread, as Android tells the person when it is read: the row then says no more
  // than Paste and go, and choosing it asks again, to read it.
  // pasted is what to do with Go's answer, while one is waited for.
  let pasted = null;
  function holdBar() {
    pasted = openHold;
    send({ t: 'pasteTarget' });
  }
  function openHold(row, unread) {
    const tabs = sheet === 'switcher';
    const ours = tabs || !!tab.page;
    // A document's address is a file's, which is no link.
    const link = tab.document ? '' : tab.url;
    const open = (row) => {
      if (!row) say('Nothing to paste');
      else if (ours) openRow(row);
      else {
        chooseSuggestion(row);
        focusPage();
      }
    };
    const paste = (row || unread) && {
      icon: 'paste',
      label: 'Paste and go',
      note: !row ? '' : row.kind === 'search' ? `${row.detail}: ${row.title}` : bareURL(row.url),
      where: row && ours ? 'in a new tab' : '',
      run: () => {
        if (row) return open(row);
        pasted = open;
        send({ t: 'pasteTarget', read: true });
      },
    };
    const rows = ours
      ? [paste, { icon: 'plus', label: 'New tab', run: () => newTab() }]
      : [
          paste,
          link && { icon: 'copy', label: 'Copy link', run: () => {
            send({ t: 'copyText', text: link });
            say('Link copied');
          } },
          link && { icon: 'share', label: 'Share', run: () => send({ t: 'shareText', text: link }) },
        ];
    if (!rows.some(Boolean)) return;
    hold({
      label: ours ? 'Bar actions' : 'Address actions',
      back: tabs ? 'switcher' : '',
      head: ours ? '' : tab.title || tab.url,
      sub: !ours && tab.title && link ? bareURL(link) : '',
      rows: rows.filter(Boolean),
    });
  }

  // What was typed on the Tabs page, or pasted there or over one of our pages, in a new tab:
  // the row, or the text itself before there is one.
  function openRow(row, text) {
    sheet = '';
    if (row) chooseSuggestion(row, true, workspace);
    else send({ t: 'newTab', workspace, text, typed: true });
  }
  // Enter on the Tabs page shows the first tab found, and says whether there was one.
  function enterTabs() {
    const id = switcher.firstFound();
    if (id) pick(id);
    return !!id;
  }

  // A bookmark's own rows, on the new tab page: Edit bookmark opens the star's panel for
  // it, Delete takes it away.
  function bookmarkRows(b) {
    return [
      { icon: 'edit', label: 'Edit bookmark', run: () => {
        marked = { id: b.id, new: false, bookmark: b, key: ++asks };
        sheet = 'bookmark';
      } },
      { icon: 'close', label: 'Delete', danger: true, run: () => send({ t: 'removeBookmark', bookmark: b.id }) },
    ];
  }
  // A folder's: Open all, in this tab and new ones behind it; Open all in a group; Rename;
  // Move to…, a sheet of the folders it can go into, while there is another to go into;
  // and Delete, which asks first while it holds anything.
  // Its bookmarks may not have come when Mobile asks for a folder at a time (sdk/folders.js):
  // whether it has any of its own and holds anything are then Go's, its tile's sites and its
  // count, every folder being there; Go opens them (openFolder).
  let moving = $state('');
  function holdFolder(f) {
    const list = go.bookmarks;
    const all = list.filter((e) => e.parent === f.id);
    const there = hasFolder(list, f.id);
    const own = there ? all.some((e) => e.kind === 'bookmark') : (list.sites?.get(f.id)?.own || 0) > 0;
    const holds = all.length > 0 || bookmarksUnder(list, f.id) > 0;
    hold({
      label: 'Folder actions',
      head: f.title,
      rows: [
        own && { icon: 'tab', label: 'Open all', run: () => openAllOf(f.id, { here: true }) },
        own && { icon: 'group', label: 'Open all in a group', run: () => openAll(f.id) },
        { icon: 'edit', label: 'Rename', name: { value: f.title, onsave: (title) => send({ t: 'renameBookmark', bookmark: f.id, title }) } },
        foldersFor(list, f.id).some((p) => p.id !== f.parent) && { icon: 'folder', label: 'Move to…', run: () => {
          moving = f.id;
          sheet = 'move';
        } },
        {
          icon: 'close',
          label: 'Delete',
          danger: true,
          ask: holds ? { title: `Delete ${f.title} and all it holds?`, yes: 'Delete' } : null,
          run: () => send({ t: 'removeBookmark', bookmark: f.id }),
        },
      ].filter(Boolean),
    });
  }
  // The colours a group or a workspace can take, as rows, the one it has marked.
  function colourRows(current, onpick) {
    return swatches().map((c) => ({ dot: c.paint, label: c.name, current: c.color === current, run: () => onpick(c.color) }));
  }
  // A group card's hold, in the switcher: Rename, Colour, Ungroup and Close group.
  function holdGroup(id) {
    const g = go.groups.find((x) => x.id === id);
    if (!g) return;
    hold({
      label: 'Group actions',
      back: 'switcher',
      head: groupLabel(g),
      rows: [
        { icon: 'edit', label: 'Rename', name: { value: g.name, onsave: (name) => send({ t: 'editGroup', group: id, name }) } },
        { dot: paint(g.color), label: 'Colour', run: () => hold({ label: 'Colour', back: 'switcher', head: groupLabel(g), rows: colourRows(g.color, (color) => send({ t: 'editGroup', group: id, color })) }) },
        { icon: 'tab', label: 'Ungroup', run: () => send({ t: 'ungroup', group: id }) },
        { icon: 'close', label: 'Close group', danger: true, run: () => askToCloseGroup(id) },
      ],
    });
  }
  // A workspace chip's: Rename, Colour and Workspace settings.
  function holdWorkspace(id) {
    const w = (go.workspaces || []).find((x) => x.id === id);
    if (!w) return;
    hold({
      label: 'Workspace actions',
      back: 'switcher',
      head: w.name,
      rows: [
        { icon: 'edit', label: 'Rename', name: { value: w.name, onsave: (text) => send({ t: 'renameWorkspace', workspace: id, text }) } },
        { dot: paint(w.color) || 'var(--muted)', label: 'Colour', run: () => hold({ label: 'Colour', back: 'switcher', head: w.name, rows: colourRows(w.color, (color) => send({ t: 'editWorkspace', workspace: id, text: w.name, color })) }) },
        { icon: 'settings', label: 'Workspace settings', run: () => {
          sheet = '';
          send({ t: 'openWorkspaceSettings' });
        } },
      ],
    });
  }

  // Open all, on a bookmark folder of the new tab page: the first bookmark in this tab, the
  // rest behind it, in a group with it named after the folder, as Chrome's Open all in a
  // new tab group. Go opens them (the SDK's openFolder), and of a big folder asks first: its question,
  // go.openFolderAsk, shows as a small dialog in its words, as a held folder's Delete asks.
  function openAll(folder) {
    openAllOf(folder, { asGroup: true, here: true });
  }
  let openAsk = $state(null);
  $effect(() => {
    openAsk = go.openFolderAsk;
  });
  function answerOpen(open) {
    const ask = openAsk;
    openAsk = null;
    answerOpenFolder(ask, open);
  }

  // A closed tab, from the new tab page: Go reopens it and shows it, and the new tab it was
  // chosen on then goes, unless it has started a page of its own.
  let leaving = $state(0);
  function reopen(row) {
    leaving = go.active;
    chooseSuggestion(row);
  }
  $effect(() => {
    if (!leaving || go.active === leaving) return;
    if (go.tabs.some((t) => t.id === leaving && !t.url && !t.loading)) send({ t: 'closeTab', id: leaving });
    leaving = 0;
  });

  function pick(id) {
    sheet = '';
    if (id !== go.active) send({ t: 'activateTab', id });
    else focusPage();
  }

  // Closing the active tab of a group goes to its neighbour in the group, as the strip
  // shows it. No tabs is a new tab: closing the last ones leaves one, in the workspace new
  // tabs open in, opened first so the window is never without a tab (docs/daily-driver.md,
  // A new tab). Back on it closes it, and with it the app.
  function closeTabs(ids) {
    if (ids.length >= go.tabs.length) {
      sheet = '';
      send({ t: 'newTab', workspace });
    } else if (ids.includes(go.active) && group) {
      const left = group.tabs.filter((id) => !ids.includes(id));
      const at = group.tabs.indexOf(go.active);
      const next = left[Math.min(at, left.length - 1)];
      if (next) send({ t: 'activateTab', id: next });
    }
    for (const id of ids) send({ t: 'closeTab', id });
  }

  // The tab before or after the active one: in its group while it is in one.
  function swipe(by) {
    const next = beside(by);
    if (next) send({ t: 'activateTab', id: next.id });
  }

  // The tab a swipe that way goes to, or null at the end.
  function beside(by) {
    const ids = group ? group.tabs : go.tabs.map((t) => t.id);
    const id = ids[ids.indexOf(go.active) + by];
    return (id && go.tabs.find((t) => t.id === id)) || null;
  }

  function onsheet(name) {
    // A picture of the page as it is now for its card, asked for before the switcher
    // covers it (docs/shells.md, captureTab).
    if (name === 'switcher') {
      send({ t: 'captureTab' });
      workspace = tab.workspace || '';
    }
    if (name === 'group') sheetGroup = group?.id || '';
    // A sheet opening ends the address's editing, the typed text dropped and the keyboard
    // gone, as the native shell's does: the count and ⋯ stay live while it is edited.
    if (name) address?.blur();
    pasted = null;
    sheet = name;
  }

  // The download bar, which draws Go's download news.
  let downloadBar = $state();
  // The translate card, which the page's scroll puts away (docs/translate.md).
  let translateCard = $state();

  // Closes a group's tabs, Go asking first over whatever shows (Leaving.svelte), but for a
  // group of one with nothing to lose: that is closing its tab. With the last tabs Go opens
  // a new one first, as closing the last tab does. The sheet goes with the group.
  function closeGroup(g) {
    send({ t: 'closeGroup', group: g.id, ask: g.tabs.length > 1, spare: workspace });
  }
  $effect(() => {
    if (sheet === 'group' && !shownGroup) sheet = '';
  });

  function askToCloseGroup(id) {
    const g = go.groups.find((x) => x.id === id);
    if (!g) return;
    if (g.tabs.length > 1) openGroup(id);
    closeGroup(g);
  }

  function openGroup(id) {
    sheetGroup = id;
    sheet = 'group';
  }

  // Bookmarks a folder at a time (docs/bookmark-folders.md): the whole tree, thousands of
  // them, held the phone's main thread at every start and every change.
  foldersAtATime();
  connect({
    snapshot: activated,
    tabs: activated,
    // The find key, or Find in page from the menu: the bar shows with the keyboard in it.
    focusFind: () => {
      sheet = '';
      bars(true);
      queueMicrotask(() => findBar?.focus());
    },
    focusAddressBar: () => {
      sheet = '';
      bars(true);
      address?.focus();
    },
    scroll: scrolled,
    // Go's right-click menu: the sheet opens on one for the shown tab. Go drops it when
    // the tab changes, and says so with null.
    contextMenu: ({ contextMenu: m }) => {
      if (!m || m.tab !== go.active) return;
      // The same menu again brings its image's picture: the sheet takes it where it is.
      if (m.id === pressed?.id && sheet !== 'link') return;
      pressed = m;
      sheet = 'link';
    },
    backKey,
    pasteTarget: ({ row, unread }) => {
      const then = pasted;
      pasted = null;
      then?.(row, unread);
    },
    downloadNews: (m) => downloadBar?.news(m),
    keyboard: ({ on }) => (keyboard = on),
    suggestions: (m) => {
      address?.suggestions(m);
      tabsField?.suggestions(m);
      newTabPage?.suggestions(m);
    },
  });
</script>

<!-- Escape closes the switcher; a Sheet closes itself, through escape.js. -->
<svelte:window onkeydown={(e) => e.key === 'Escape' && sheet === 'switcher' && ((sheet = ''), e.preventDefault())} />

<div class="window" data-settling={settling || undefined} data-bars={shown ? 'shown' : 'hidden'} style:--head="{headHeight}px" style:--strip="{stripHeight}px" style:--foot="{app ? 0 : footHeight}px" style:--covered="{over && !away ? stripHeight + footHeight : 0}px">
  {#if clear && !full}
    <div class="clear ui-behind" use:shell use:drag style:height="{clear}px"></div>
  {/if}
  {#if app}
    {#if app.away && !full}<AppBar {tab} name={app.name} />{/if}
  {:else if top}
    <div class="bars head" class:away class:over class:full bind:offsetHeight={headHeight}>
      <div class="tool">
        <Toolbar {tab} top count={go.tabs.length} {sheet} {onsheet} onswipe={swipe} {beside} onedit={(on) => (editing = on)} onclose={(id) => closeTabs([id])} onholdcount={holdCount} onnewtab={() => newTab()} onhold={holdBar} onholdlink={holdLink} onentertabs={enterTabs} onopentyped={openRow} bind:tabsField bind:query bind:typing bind:covered onpull={() => send({ t: 'reload' })} bind:address />
        {#if finding}<FindBar bind:this={findBar} />{/if}
      </div>
      {#if marksBar}<MarksBar list={go.bookmarks} folder={go.prefs.bookmarksBarFolder} top onopen={openMark} onfolder={openFolder} />{/if}
    </div>
  {/if}
  <div class="stage">
    <main use:page={go.active} class:lifted>
      {#if !full && tab.notice}
        <PageNotice {tab} oncertificate={() => ((certFrom = ''), (sheet = 'certificate'))} />
      {:else if !full && !app && !tab.url && !tab.loading}
        {#key tab.id}<NewTab bind:this={newTabPage} onopenall={openAll} onreopen={reopen} onholdlink={holdLink} onholdfolder={holdFolder} {bookmarkRows} ondensity={chooseDensity} onbackground={(on) => (choosing = on)} />{/key}
      {/if}
      <!-- A download as it happens, over the foot of the page; never over a sheet, nor over
           the Downloads page, which shows it already. -->
      <DownloadBar bind:this={downloadBar} hidden={!!sheet || full || tab.page === 'downloads'} away={aside} onlifted={(on) => (lifted = on)} />
      <!-- The saved logins offered at a field of the page, over its foot: above the keyboard
           while it is up. Never over a sheet. -->
      <PasswordBar tab={go.active} hidden={!!sheet || full} {keyboard} onlifted={(on) => (lifted = on)} />
      <!-- The offer to translate the page, and how it goes, above the bars. -->
      <TranslateCard bind:this={translateCard} {tab} hidden={!!sheet || full || editing || !!app} />
    </main>
    {#if !app && (group || (marksBar && !top))}
      <div class="bars strip" class:away class:over class:full bind:offsetHeight={stripHeight}>
        {#if marksBar && !top}<MarksBar list={go.bookmarks} folder={go.prefs.bookmarksBarFolder} onopen={openMark} onfolder={openFolder} />{/if}
        {#if group}<Strip {group} tabs={tabsOf(group)} active={go.active} onsheet={() => onsheet('group')} onpick={pick} onclosetab={(id) => closeTabs([id])} onnewtab={() => newTab(go.active)} oncard={(id) => {
          cardTab = id;
          cardFrom = '';
          sheet = 'card';
        }} />{/if}
      </div>
    {/if}
    <!-- The switcher has the whole window, its bars being the shell's already: so the app tells it
         from a new tab, over which a small video may lie (docs/popout-video.md). -->
    {#if sheet === 'switcher'}<div class="whole" use:shell></div>{/if}
    <Switcher
      bind:this={switcher}
      {query}
      {covered}
      {top}
      open={sheet === 'switcher'}
      groups={go.groups}
      bind:workspace
      onpick={pick}
      onclosetab={(id) => closeTabs([id])}
      onopen={(url) => {
        sheet = '';
        send({ t: 'newTab', workspace, text: url });
      }}
      oncard={(id) => {
        cardTab = id;
        cardFrom = 'switcher';
        sheet = 'card';
      }}
      ongroup={(id) => openGroup(id)}
      ondrop={(id, to) => send(to.group ? { t: 'addToGroup', id, group: to.group } : { t: 'createGroup', ids: [to.tab, id] })}
      onmovegroup={(group, before) => send({ t: 'moveGroup', group, id: before })}
      onclosegroup={askToCloseGroup}
      onholdgroup={holdGroup}
      onholdworkspace={holdWorkspace}
    />
  </div>
  {#if !app}
    <div class="bars foot" class:away class:over class:full class:aside bind:offsetHeight={footHeight}>
      <CrashBar />
      <UpdateBar />
      {#if !top}
        <div class="tool">
          <Toolbar {tab} count={go.tabs.length} {sheet} {onsheet} onswipe={swipe} {beside} onedit={(on) => (editing = on)} onclose={(id) => closeTabs([id])} onholdcount={holdCount} onnewtab={() => newTab()} onhold={holdBar} onholdlink={holdLink} onentertabs={enterTabs} onopentyped={openRow} bind:tabsField bind:query bind:typing bind:covered bind:address />
          {#if finding}<FindBar bind:this={findBar} />{/if}
        </div>
      {/if}
    </div>
  {/if}
  {#if sheet === 'menu'}
    <MenuSheet {tab} {group} {workspace} onholdhistory={holdHistory} onclose={() => (sheet = '')} onnewtab={(inGroup) => newTab(inGroup ? go.active : 0)} {onsheet} onworkspace={(id) => (workspace = id)} />
  {:else if sheet === 'site' && /^https?:/.test(tab.url || '')}
    <SiteSheet {tab} onclose={() => (sheet = '')} onpasswords={() => (sheet = 'passwords')} oncertificate={() => ((certFrom = 'site'), (sheet = 'certificate'))} />
  {:else if sheet === 'translate' && /^https?:/.test(tab.url || '')}
    <!-- The page menu's Translate…: both languages to choose. -->
    {#key tab.id}
      <TranslateSheet {tab} onclose={() => (sheet = '')} />
    {/key}
  {:else if sheet === 'certificate' && tab.certificate}
    <!-- The certificate, from the site sheet's row or a notice's View certificate; Back goes
         to the site sheet it came from, or closes. -->
    {#key tab.id}
      <CertificateSheet {tab} onclose={() => (sheet = '')} onback={() => (sheet = certFrom)} />
    {/key}
  {:else if sheet === 'passwords' && /^https?:/.test(tab.url || '')}
    <!-- The site's saved passwords, from the site sheet's Passwords row. -->
    {#key tab.id}
      <SitePasswordsSheet {tab} onclose={() => (sheet = '')} />
    {/key}
  {:else if !sheet && install}
    {#key install}<InstallSheet ask={install} />{/key}
  {:else if !sheet && permission}
    <!-- A site's question about its camera, microphone or notifications, or the OS's no. -->
    <PermissionSheet prompt={permission} />
  {:else if !sheet && saveOffer}
    <!-- The offer to save a password just signed in with: the tab's own, over the window. -->
    <PasswordSaveSheet offer={saveOffer} />
  {:else if sheet === 'bookmark' && markedBookmark}
    {#key marked.key}
      <BookmarkSheet bookmark={markedBookmark} list={go.bookmarks} added={marked.new} onclose={() => (sheet = '')} />
    {/key}
  {:else if sheet === 'move' && byId(go.bookmarks, moving)}
    {#key moving}
      <MoveSheet entry={byId(go.bookmarks, moving)} list={go.bookmarks} onclose={() => (sheet = '')} />
    {/key}
  {:else if sheet === 'group' && shownGroup}
    {#key shownGroup.id}
      <GroupSheet
        group={shownGroup}
        tabs={tabsOf(shownGroup)}
        onclose={() => (sheet = '')}
        onchange={(fields) => send({ t: 'editGroup', group: shownGroup.id, ...fields })}
        onpick={pick}
        onclosetab={(id) => closeTabs([id])}
        onnewtab={() => newTab(shownGroup.tabs.at(-1))}
        onungroup={() => {
          send({ t: 'ungroup', group: shownGroup.id });
          sheet = '';
        }}
        onclosegroup={() => closeGroup(shownGroup)}
      />
    {/key}
  {:else if sheet === 'folder' && byId(go.bookmarks, sheetFolder)}
    {#key sheetFolder}
      <FolderSheet list={go.bookmarks} folder={sheetFolder} onclose={() => (sheet = '')} onopen={openMark} />
    {/key}
  {:else if sheet === 'link' && pressed}
    <LinkSheet
      menu={pressed}
      onclose={() => (sheet = '')}
      oncopied={say}
      onopen={(m) => {
        sheet = '';
        send({ t: 'newTab', ...m });
      }}
    />
  {:else if sheet === 'hold' && held?.link}
    {#key held}
      <LinkSheet
        item={held.link}
        onclose={() => (sheet = '')}
        oncopied={say}
        onopen={(m) => {
          sheet = '';
          send({ t: 'newTab', ...(m.workspace ? {} : { workspace }), ...m });
        }}
      />
    {/key}
  {:else if sheet === 'hold' && held}
    {#key held}
      <RowsSheet label={held.label} head={held.head} sub={held.sub} rows={held.rows} onclose={() => (sheet = held.back || '')} />
    {/key}
  {:else if sheet === 'card' && go.tabs.some((t) => t.id === cardTab)}
    {@const t = go.tabs.find((x) => x.id === cardTab)}
    {@const own = groupOf(go.groups, cardTab)}
    <CardMenu
      tab={t}
      group={own}
      groups={go.groups.filter((g) => g !== own && (tabsOf(g)[0]?.workspace || '') === (t.workspace || ''))}
      onclose={() => (sheet = '')}
      onrename={() => {
        const name = { value: tabLabel(t), empty: t.title, onsave: (text) => send({ t: 'renameTab', id: t.id, text: text === t.title ? '' : text }) };
        hold({ label: 'Rename tab', back: cardFrom, head: tabLabel(t), rows: [{ label: 'Rename', name }] });
      }}
      onadd={(id) => {
        send({ t: 'addToGroup', id: cardTab, group: id });
        sheet = cardFrom;
      }}
      onnewgroup={() => {
        // A group is what was asked for, not a page to go to: no keyboard.
        sheet = '';
        send({ t: 'newTab', groupWith: cardTab });
      }}
      onremove={() => {
        send({ t: 'removeFromGroup', id: cardTab });
        sheet = cardFrom;
      }}
      onclosetab={() => {
        closeTabs([cardTab]);
        if (sheet === 'card') sheet = cardFrom;
      }}
    />
  {/if}
  <ComputerSheet />
  {#if note}<div class="note" role="status">{note}</div>{/if}
  {#if extensionsBuilt && go.extensions}
    <Extensions extensions={go.extensions} open={sheet === 'extensions'} onclose={() => (sheet = '')} />
  {/if}
</div>
{#if openAsk}
  {#key openAsk.id}
    <OpenFolderAsk ask={openAsk} onanswer={answerOpen} />
  {/key}
{/if}
<PageDialog />
<Leaving />

<style>
  .window {
    position: relative;
    display: flex;
    flex-direction: column;
    height: 100%;
    color: var(--text);
    font-size: calc(14rem / 16);
    -webkit-user-select: none;
    user-select: none;
  }

  /* A short note, as Link copied, over the foot of the page and over any sheet. */
  .note {
    position: absolute;
    left: 50%;
    bottom: calc(var(--foot) + 16px);
    z-index: 20;
    max-width: calc(100% - 32px);
    padding: 10px 16px;
    box-sizing: border-box;
    transform: translateX(-50%);
    border-radius: 8px;
    background: var(--text);
    color: var(--bar);
    font-size: calc(13rem / 16);
    white-space: nowrap;
    pointer-events: none;
  }

  .clear {
    flex: none;
    background: var(--bar);
  }

  .stage {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  /* The page's area is a layer of its own: what lies over the page (a notice, the find bar, a
     page's dialog) stays under the shell's bars and the menus and panels they open
     (design-system.md, Layers). */
  main {
    position: relative;
    isolation: isolate;
    flex: 1;
    min-height: 0;
  }

  .whole {
    position: fixed;
    inset: 0;
    visibility: hidden;
  }

  /* While a bar at the page's foot is dragged down, it rides over the toolbar, so how far
     it has gone, and its fade once letting go would close it, stay in sight (ux, 2026-12-14).
     The page's area is clear where the page shows: only what floats on it comes up. */
  main.lifted {
    z-index: 4;
  }

  .tool {
    position: relative;
  }

  .bars {
    flex: none;
    display: flex;
    flex-direction: column;
    transition: transform var(--motion) var(--ease);
  }

  /* Where the window is from each bar, for the scene behind them (ui/background.css): the bars
     slide, so it goes with them. */
  .head {
    --behind-at: left 0 top 0 / 100vw 100vh;
  }

  .strip {
    --behind-at: left 0 bottom calc(-1 * var(--foot)) / 100vw 100vh;
  }

  .foot {
    --behind-at: left 0 bottom 0 / 100vw 100vh;
  }

  /* Over the page, which has their room: each bar's margin takes its own height back, so
     the page's part runs on under it, the strip staying above the toolbar. Above the
     page's notices; under the switcher and the sheets. */
  .bars.over {
    position: relative;
    z-index: 3;
  }

  .head.over {
    margin-bottom: calc(-1 * var(--head));
  }

  .strip.over {
    margin-top: calc(-1 * (var(--strip) + var(--foot)));
    margin-bottom: var(--foot);
  }

  .foot.over {
    margin-top: calc(-1 * var(--foot));
  }

  /* Off the screen: each one by its own height and those of the bars beyond it. */
  .head.away {
    transform: translateY(-100%);
  }

  .strip.away {
    transform: translateY(calc(100% + var(--foot)));
  }

  .foot.aside {
    display: none;
  }

  .foot.away {
    transform: translateY(100%);
  }

  /* Under a page in full screen: not there at all, to the eye or a screen reader. */
  .bars.full {
    display: none;
  }


  :global(button) {
    font-family: inherit;
    -webkit-tap-highlight-color: transparent;
  }

  /* A field's caret in the accent, as native Mobile's. */
  :global(input) {
    caret-color: var(--accent);
  }

  /* What is selected in a field: Android's own blue hides the words on it in dark. */
  :global(input::selection) {
    background: var(--accent-soft);
    color: var(--text);
  }
</style>
