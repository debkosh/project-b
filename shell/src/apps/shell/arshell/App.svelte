<script>
  import MenuBar from '@/ui/MenuBar.svelte';
  import PasswordOffer from '@/ui/PasswordOffer.svelte';
  import { newTabSuggestions } from '@/ui/newTab.js';
  import { onMount, tick } from 'svelte';
  import { activeTab, chooseContextItem, closeContextMenu, connect, contextMenuPoint, drag, focusPage, page, send, setFrame, state as go } from '@/sdk/svelte.svelte.js';
  import CommandBar from './CommandBar.svelte';
  import Menu from './Menu.svelte';
  import Panes from './Panes.svelte';
  import Sidebar from './Sidebar.svelte';
  import EditDialog from './EditDialog.svelte';
  import TopBar from './TopBar.svelte';
  import * as g from './arshell.svelte.js';
  import { tabDrag } from '@/ui/tabDrag.js';
  import { copy, newSpace } from './menus.js';
  import { arshellTones, styleOf } from './tokens.js';

  // Curve: the sidebar on the left, the page as a card inset in the frame, which is the
  // Space's colour. The window draws no band of its own: the frame is the shell's.
  setFrame(0);

  // Light or dark: the theme pref, or the system's.
  const media = window.matchMedia('(prefers-color-scheme: dark)');
  let systemDark = $state(media.matches);
  media.addEventListener('change', () => (systemDark = media.matches));
  const dark = $derived(go.theme === 'dark' || (go.theme !== 'light' && systemDark));
  // The Space's tones, or the profile's for a Space Go hasn't listed yet, once Go has sent any.
  const tones = $derived((g.space().tones || go.tones)?.[dark ? 'dark' : 'light']);
  const tokens = $derived(tones ? styleOf(arshellTones(g.space().tint, tones, dark)) : '');

  let bar = $state();
  let find = $state();

  // A page in full screen has the whole window: nothing of Curve's shows. So has a first
  // start's welcome (docs/onboarding.md), but for a strip over its top to move the window by.
  const welcome = $derived(go.welcome !== 0 && go.welcome === go.active);
  const pageFull = $derived((go.pageFullScreen !== 0 && go.pageFullScreen === go.active) || welcome);

  // Go's right-click menu, in Curve's own: its actions in Go's order, a line between
  // groups, a Space for each workspace to open a link in, and an extension's items under its row.
  const lines = { 'link.copy': 'keep', 'link.saveAs': 'keep', 'edit.undo': 'undo', 'edit.redo': 'undo' };
  function item(m, a) {
    if (a.type === 'separator') return { separator: true };
    return {
      label: a.title,
      icon: a.icon,
      from: a.from,
      disabled: !a.enabled,
      checked: a.type ? !!a.checked : undefined,
      items: a.actions?.map((s) => item(m, s)),
      action: a.id.startsWith('edit.') ? a.id : '',
      run: () => {
        chooseContextItem(m, a.id);
        focusPage();
      },
    };
  }
  $effect(() => {
    const m = go.contextMenu;
    if (!m) {
      if (g.ui.menu?.page) g.ui.menu = null;
      return;
    }
    const items = [];
    let section = '';
    for (const a of m.actions) {
      const s = lines[a.id] || a.group;
      if (section && s !== section) items.push({ separator: true });
      section = s;
      for (const one of a.actions && a.group !== 'extension' ? a.actions.map((w) => ({ ...w, title: `Open Link in ${w.title}` })) : [a]) {
        items.push(item(m, one));
      }
    }
    const at = contextMenuPoint(m);
    send({ t: 'focusShell' });
    g.ui.menu = {
      x: at.x,
      y: at.y,
      label: m.link ? 'Link' : m.src ? 'Image' : m.editable ? 'Text field' : m.selection ? 'Selection' : 'Page',
      items,
      page: true,
      onclose: () => {
        closeContextMenu(m);
        focusPage();
      },
    };
  });
  // The tab last made active, so each change of it is seen once.
  let active = 0;

  // While a tab is dragged the Command Bar is out of sight (CommandBar.svelte), and the tabs
  // it rests on open no bar and close none. Let go, the bar is as it was if the tab it was
  // over is the active one again, and gone if another is; coming is that tab, until Go has
  // made it so.
  let inHand = false;
  let coming = 0;
  function letGo(next) {
    inHand = false;
    coming = next;
    if (next !== active) {
      g.ui.bar = null;
      if (!next) active = 0;
    } else if (g.ui.bar) {
      send({ t: 'focusShell' });
      bar?.back();
    }
    activated();
  }

  // A tab that becomes active with nothing in it opens the Command Bar to say where to go;
  // one with a page has the keyboard from Go, as it changes
  // (docs/windows.md#focus-is-gos-decided-2026-12-04); the first, as the shell is made, as
  // when it reloads, asks for it here. A bar opened on a tab's address goes with the tab,
  // whatever is typed in it: Enter would take another tab there.
  function activated() {
    if (inHand) return;
    if (coming && go.active !== coming && go.tabs.some((t) => t.id === coming)) return;
    coming = 0;
    if (go.active === active) return;
    const made = !active;
    active = go.active;
    if (!go.active) {
      if (g.ui.bar?.mode === 'address') g.ui.bar = null;
      return;
    }
    if (activeTab(go).url === '') g.ui.choosing !== go.active && openBar('address');
    else if (g.ui.bar?.mode === 'address') closeBar();
    else if (made && !g.ui.bar) focusPage();
  }

  function openBar(mode) {
    const url = mode === 'address' ? activeTab(go).url : '';
    g.ui.bar = { mode, text: url, typed: false, at: Date.now() };
    send({ t: 'focusShell' });
    // The bar takes the keyboard once it has drawn: the first time, the window is made in the
    // same draw.
    tick().then(() => bar?.focus());
  }

  export function closeBar() {
    g.ui.bar = null;
    if (go.active) focusPage();
  }

  // Close Tab closes the bar alone when it is for a new tab: it would close the tab behind.
  // Go asks the shell while this says so.
  const newTabBar = $derived(g.ui.bar?.mode === 'new');
  $effect(() => send({ t: 'closeCloses', on: newTabBar }));

  // Curve's own actions, as the registry lists them: Go sends each while Curve is on.
  const actions = {
    'arshell.commandBar': () => (g.ui.bar?.mode === 'new' ? closeBar() : openBar('new')),
    'arshell.sidebar': () => g.showSidebar(g.win.hidden),
    'arshell.favorite': () => g.addFavorite(activeTab(go)),
    'arshell.copyAddress': copyAddress,
    'arshell.splitAdd': g.splitWithRecent,
    'arshell.splitRemove': () => g.separate(),
    'arshell.spacePrevious': () => g.stepSpace(-1),
    'arshell.spaceNext': () => g.stepSpace(1),
    'arshell.newSpace': newSpace,
  };
  for (let i = 1; i <= 9; i++) {
    actions['arshell.space' + i] = () => {
      const s = g.spaces()[i - 1];
      if (s) g.showSpace(s.id);
    };
  }

  export function copyAddress() {
    const url = activeTab(go).url;
    if (url) copy(url);
  }

  // New tabs open where New Tab is, over the Space's tabs.
  $effect(() => {
    if (go.loaded) send({ t: 'newTabsAt', text: 'start' });
  });

  connect({
    snapshot: () => {
      g.load(go.data);
      activated();
    },
    tabs: () => {
      g.follow();
      activated();
    },
    // A Space made here shows once Go lists it.
    workspaces: () => {
      if (g.ui.created !== null && go.workspaces.length > g.ui.created) {
        g.ui.created = null;
        g.showSpace(go.workspaces[go.workspaces.length - 1].id);
      }
    },
    // The active tab went somewhere by other means, a link or a key: a bar opened on its
    // address, with nothing typed, has nothing left to say.
    tab: (m) => {
      const bar = g.ui.bar;
      if (m.tab.id === go.active && bar?.mode === 'address' && !bar.typed && m.tab.url && m.tab.url !== bar.text) g.ui.bar = null;
    },
    focusAddressBar: () => openBar('address'),
    focusFind: () => find?.focus(),
    closeKey: () => newTabBar && closeBar(),
    suggestions: (m) => {
      bar?.suggestions(m);
      newTabSuggestions(m);
    },
    action: (m) => actions[m.id]?.(),
  });

  onMount(() => tabDrag({ gap: g.gap, along: () => 'y', group: 'Folder', level: 20, lifted: () => (inHand = true), ended: letGo }));
</script>

<svelte:window
  onkeydown={(e) => {
    if (e.key === 'Escape' && g.ui.menu) {
      const m = g.ui.menu;
      g.ui.menu = null;
      m.onclose?.();
    }
  }}
/>

<!-- Until Go's data is in, Curve knows nothing of the window, not even its Space's colour:
     its splash is the window's own colour, which the engine paints under it, and the app's
     name. When the data comes Curve is made, and the two cross-fade. -->
<div class="splash" aria-busy={!go.loaded}>Project B</div>
{#if go.loaded}
<div class="arshell" style={tokens} class:dark>
  <MenuBar hidden={pageFull} />
  {#if pageFull}
    <main class="page-full" use:page={go.active}></main>
    {#if welcome}<div class="welcome-drag" use:drag></div>{/if}
  {:else}
  {#if g.win.hidden}
    <TopBar onaddress={() => openBar('address')} oncopy={copyAddress} />
  {/if}
  <div class="body">
    {#if !g.win.hidden}
      <Sidebar onaddress={() => openBar('address')} oncopy={copyAddress} onnew={() => send({ t: 'newTab', workspace: g.spaceId() })} onclosebar={() => (g.ui.bar = null)} />
    {/if}
    <Panes hidden={g.win.hidden} bind:find />
  </div>
  {/if}
  <!-- The saved logins Go offers at a page's field, under it. -->
  <PasswordOffer />
  {#if g.ui.bar}
    <CommandBar bind:this={bar} close={closeBar} />
  {/if}
  {#if g.ui.menu}
    <Menu menu={g.ui.menu} />
  {/if}
  {#if g.ui.dialog}
    <EditDialog dialog={g.ui.dialog} />
  {/if}
  {#if g.ui.toast}
    <div class="toast" role="status">{g.ui.toast}</div>
  {/if}
</div>
{/if}
