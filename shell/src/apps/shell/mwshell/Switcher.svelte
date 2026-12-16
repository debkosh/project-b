<script>
import { hostName } from '@/names.js';
  import { find } from '@/ui/filter.js';
  import { paint } from '@/ui/hues.js';
  import { send, shell, state as go, tabLabel } from '@/sdk/svelte.svelte.js';
  import Favicon from './Favicon.svelte';
  import BookmarkList from './BookmarkList.svelte';
  import Icon from './Icon.svelte';
  import { gesture } from './gesture.js';
  import { groupLabel, groupOf, tabCount } from './groups.js';

  // The tab switcher, over the page: the workspaces as chips while there are two or more, which
  // choose the cards shown, and New tab; then two columns of cards, the active one ringed.
  // A tab's card: a tap shows it, its × or a swipe sideways closes it, a long press opens
  // its menu (oncard), and held and dragged onto another card it joins that one's group or
  // starts one with it (ondrop). A
  // group is one card where its first tab is, with its colour along the top and its tabs'
  // favicons as pictures; a tap on it opens the group's sheet, where each tab is a row. A group's card lifts and swipes as a tab's does: let go where it is it gives the
  // group's menu (onholdgroup), dragged onto another card the group moves before it
  // (onmovegroup), swiped away it closes (onclosegroup, which asks first for more than one
  // tab). A held workspace chip gives its menu (onholdworkspace). It stays in the document while closed, so every tab is always an element
  // (docs/shells.md, rule 4). A card shows its page as it last looked, Go's tab.thumb,
  // cropped from the top, or its favicon or letter until there is a picture.
  // A search over the workspace's tabs, by title and address, sits at the top: always there
  // with four tabs or more, behind a search button with three or fewer.
  // While bookmarksSidebar is on, Tabs and Bookmarks at the very top choose between the cards
  // and the bookmarks (docs/bookmark-folders.md, Where bookmarks show): the folders from
  // the top, a tap on a bookmark opening it in a new tab (onopen, with its address).
  // The tabs show as Go's switcherView says (docs/design-system.md, On a phone): the grid of
  // cards, or a list, one 48px row a tab (its favicon, title, host and ×) and a group one row
  // that opens its sheet. The grid and list buttons at the top change it alone.
  let { open, groups, workspace = $bindable(), onpick, onclosetab, onnewtab, oncard, ongroup, onclosegroup, ondrop, onopen, onmovegroup, onholdgroup, onholdworkspace } = $props();
  let view = $state('tabs');
  const listed = $derived(go.prefs.switcherView === 'list');
  const setView = (value) => send({ t: 'setPref', name: 'switcherView', value });
  const marks = $derived(!!go.prefs.bookmarksSidebar && view === 'bookmarks');

  // The pictures that didn't load, as one of a tab closed meanwhile: its favicon instead. A
  // picture is drawn only while the switcher is open, so a new one is fetched only when it
  // can be seen, not each time Go makes one.
  const broken = $state({});
  let query = $state('');
  // Whether the field was opened with the search button, on a short list.
  let searching = $state(false);
  let field = $state();
  const inWorkspace = (tab) => (tab.workspace || '') === workspace;
  const long = $derived(go.tabs.filter(inWorkspace).length > 3);
  const words = $derived(query.trim().toLowerCase());
  // Every word typed, in any order, in a tab's title or address (filter.js).
  const found = $derived(new Set(find(go.tabs, (tab) => [tabLabel(tab), tab.url || ''], words).map((tab) => tab.id)));
  const matches = (tab) => !words || found.has(tab.id);
  // Each search starts afresh: closed, the switcher forgets it.
  $effect(() => {
    if (open) return;
    query = '';
    searching = false;
    view = 'tabs';
  });

  function search() {
    searching = true;
    queueMicrotask(() => field?.focus());
  }

  function clear() {
    query = '';
    if (long) field?.focus();
    else searching = false;
  }

  // Where a card was let go: on a group's card, or one of its tabs, it joins that group;
  // on a tab's card, that tab's group, or a new one of the two.
  function dropped(id, target) {
    if (target.dataset.group) return ondrop(id, { group: target.dataset.group });
    const other = Number(target.dataset.tab);
    const g = groupOf(groups, other);
    ondrop(id, g ? { group: g.id } : { tab: other });
  }

  // Where a group's card was let go: before the card it was let go on, a group's at its
  // first tab.
  function movedGroup(group, target) {
    const other = target.dataset.group ? groups.find((g) => g.id === target.dataset.group)?.tabs[0] : Number(target.dataset.tab);
    if (other) onmovegroup(group, other);
  }

  // What the grid shows, in Go's order: a tab, or a group at its first tab.
  const items = $derived.by(() => {
    const out = [];
    const done = new Set();
    for (const tab of go.tabs) {
      const g = groupOf(groups, tab.id);
      if (!g) out.push({ key: `t${tab.id}`, tab });
      else if (!done.has(g.id)) {
        done.add(g.id);
        out.push({ key: `g${g.id}`, group: g, tabs: g.tabs.map((id) => go.tabs.find((t) => t.id === id)).filter(Boolean) });
      }
    }
    return out;
  });
  // What the search leaves of the workspace's cards: a group's while any of its tabs match.
  const shows = (item) => (item.tab ? inWorkspace(item.tab) && matches(item.tab) : inWorkspace(item.tabs[0] || {}) && item.tabs.some(matches));
  const none = $derived(!!words && !items.some(shows));

  function menu(e, tab) {
    e.preventDefault();
    oncard(tab.id);
  }

  const workspaces = $derived(go.workspaces || []);
  const host = (url) => {
    try {
      return hostName(url).replace(/^www\./, '') || url;
    } catch {
      return url;
    }
  };
</script>

<div class="switcher" hidden={!open} use:shell role="dialog" aria-label="Tabs">
  {#if go.prefs.bookmarksSidebar}
    <div class="views" role="radiogroup" aria-label="Show">
      <button role="radio" aria-checked={!marks} onclick={() => (view = 'tabs')}>Tabs · {go.tabs.filter(inWorkspace).length}</button>
      <button role="radio" aria-checked={marks} onclick={() => (view = 'bookmarks')}>Bookmarks</button>
    </div>
  {/if}
  {#if marks}
    <div class="marks" role="region" aria-label="Bookmarks">
      <BookmarkList list={go.bookmarks} {onopen} />
    </div>
  {/if}
  <div class="head" hidden={marks}>
    {#if workspaces.length > 1}
      <div class="chips" role="radiogroup" aria-label="Workspace">
        {#each workspaces as w (w.id)}
          <button class="chip" role="radio" aria-checked={workspace === w.id} onclick={() => (workspace = w.id)} oncontextmenu={(e) => {
            e.preventDefault();
            onholdworkspace(w.id);
          }}>
            {#if w.color}<span class="dot" style:background={paint(w.color)}></span>{/if}<span>{w.name}</span>
          </button>
        {/each}
      </div>
    {:else}
      <span class="spacer"></span>
    {/if}
    {#if !long && !searching}
      <button class="new" aria-label="Search tabs" onclick={search}><Icon name="search" /></button>
    {/if}
    <button class="new small" aria-pressed={!listed} aria-label="Grid" onclick={() => setView('grid')}><Icon name="grid" size={18} /></button>
    <button class="new small" aria-pressed={listed} aria-label="List" onclick={() => setView('list')}><Icon name="list" size={18} /></button>
    <button class="new" aria-label="New Tab" onclick={onnewtab}><Icon name="plus" /></button>
  </div>
  {#if !marks && (long || searching)}
    <div class="search" role="search" aria-label="Search tabs">
      <Icon name="search" size={18} />
      <input
        bind:this={field}
        bind:value={query}
        aria-label="Search tabs"
        placeholder="Search tabs"
        autocomplete="off"
        autocapitalize="off"
        spellcheck="false"
        enterkeyhint="search"
        onkeydown={(e) => {
          // Enter shows the first tab found.
          const first = e.key === 'Enter' && items.find((item) => item.tab && shows(item));
          if (first) onpick(first.tab.id);
        }}
      />
      {#if query || !long}
        <button class="clear" aria-label="Clear search" onmousedown={(e) => e.preventDefault()} onclick={clear}><Icon name="close" size={18} /></button>
      {/if}
    </div>
  {/if}
  <div class="grid" class:list={listed} hidden={marks}>
    {#if none}<p class="none">No tabs found</p>{/if}
    {#each items as item (item.key)}
      {#if item.tab}
        {@const tab = item.tab}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <div
          class="card"
          class:active={tab.id === go.active}
          hidden={!shows(item)}
          role="tab"
          tabindex="0"
          data-tab={tab.id}
          aria-selected={tab.id === go.active}
          onclick={() => onpick(tab.id)}
          oncontextmenu={(e) => menu(e, tab)}
          use:gesture={{ onclose: () => onclosetab(tab.id), onmenu: () => oncard(tab.id), ondrop: (target) => dropped(tab.id, target) }}
          onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && onpick(tab.id)}
        >
          <div class="top">
            <span class="title">{tabLabel(tab)}</span>
            <button class="close" aria-label="Close {tabLabel(tab)}" onclick={(e) => { e.stopPropagation(); onclosetab(tab.id); }}><Icon name="close" size={16} /></button>
          </div>
          <div class="body">
            {#if listed}
              <Favicon {tab} size={24} />
            {:else if open && tab.thumb && !broken[tab.thumb]}
              <img class="thumb" src={tab.thumb} alt="" draggable="false" onerror={() => (broken[tab.thumb] = true)} />
            {:else}
              <Favicon {tab} size={32} />
            {/if}
          </div>
          <span class="host">{tab.url ? host(tab.url) : listed ? '' : 'New tab'}</span>
        </div>
      {:else}
        {@const g = item.group}
        <!-- svelte-ignore a11y_click_events_have_key_events -->
        <div
          class="card group"
          class:active={g.tabs.includes(go.active)}
          hidden={!shows(item)}
          style:--group={paint(g.color)}
          role="button"
          tabindex="0"
          aria-label="Group {groupLabel(g)}{g.name ? `, ${tabCount(g)}` : ''}"
          data-group={g.id}
          onclick={() => ongroup(g.id)}
          oncontextmenu={(e) => {
            e.preventDefault();
            onholdgroup(g.id);
          }}
          use:gesture={{ onclose: () => onclosegroup(g.id), onmenu: () => onholdgroup(g.id), ondrop: (target) => movedGroup(g.id, target) }}
          onkeydown={(e) => (e.key === 'Enter' || e.key === ' ') && ongroup(g.id)}
        >
          <div class="top">
            <span class="title">{groupLabel(g)}</span>
            <button class="close" aria-label="Close group {groupLabel(g)}" onclick={(e) => { e.stopPropagation(); onclosegroup(g.id); }}><Icon name="close" size={16} /></button>
          </div>
          <!-- Its tabs' favicons are pictures: the card is one tap, to the group's sheet, where
               each tab is a whole row. -->
          <div class="body cluster" aria-hidden="true">
            {#each item.tabs as tab, i (tab.id)}
              <span class="member" hidden={i > 3} data-tab={tab.id}><Favicon {tab} size={28} /></span>
            {/each}
          </div>
          <span class="host">{g.name || listed ? tabCount(g) : ''}</span>
          {#if listed}<span class="opens"><Icon name="chevron" size={16} /></span>{/if}
        </div>
      {/if}
    {/each}
  </div>
</div>

<style>
  .switcher {
    position: absolute;
    inset: 0;
    z-index: 4;
    display: flex;
    flex-direction: column;
    background: var(--bar);
    animation: rise var(--motion) var(--ease);
  }

  .switcher[hidden] {
    display: none;
  }

  /* Tabs and Bookmarks: two halves of a pill, the one shown raised on it. */
  .views {
    position: relative;
    isolation: isolate;
    flex: none;
    display: flex;
    margin: 2px 12px 0;
    padding: 0 3px;
  }

  /* The pill: 42px with its 3px inside, so each half is drawn 36px high, 6px above and
     below it in its 48px target. */
  .views::before {
    content: '';
    position: absolute;
    z-index: -2;
    inset: 3px 0;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--accent-tint);
  }

  .views button {
    position: relative;
    flex: 1;
    height: 48px;
    border: 0;
    background: none;
    color: var(--muted);
    font-size: calc(14rem / 16);
    font-weight: 500;
  }

  .views button::before {
    content: '';
    position: absolute;
    z-index: -1;
    inset: 6px 0;
    border-radius: 9px;
  }

  .views button[aria-checked='true'] {
    color: var(--text);
    font-weight: 600;
  }

  .views button[aria-checked='true']::before {
    background: var(--surface);
    box-shadow: 0 0 0 1px var(--line);
  }

  .marks {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: 0 12px 12px;
  }

  .head[hidden],
  .grid[hidden] {
    display: none;
  }

  .head {
    flex: none;
    display: flex;
    align-items: center;
    gap: 8px;
    height: 48px;
    padding: 0 4px 0 12px;
  }

  .chips {
    flex: 1;
    min-width: 0;
    display: flex;
    gap: 8px;
    overflow-x: auto;
    scrollbar-width: none;
  }

  .spacer {
    flex: 1;
  }

  /* A chip is a 32px pill in a 48px target. */
  .chip {
    position: relative;
    flex: none;
    display: flex;
    align-items: center;
    gap: 6px;
    height: 48px;
    padding: 0 12px;
    border: 0;
    background: none;
    color: var(--text);
    font-size: calc(13rem / 16);
    font-weight: 500;
  }

  .chip::before {
    content: '';
    position: absolute;
    inset: 8px 0;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: var(--surface);
  }

  .chip[aria-checked='true']::before {
    border-color: transparent;
    background: var(--accent-soft);
  }

  .chip > span {
    position: relative;
  }

  .dot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
  }

  .new {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    padding: 0;
    border: 0;
    border-radius: 20px;
    background: none;
    color: var(--icon);
  }

  /* The search: a field the width of the grid, on the surface, its clear reaching 48px. */
  .search {
    flex: none;
    display: flex;
    align-items: center;
    gap: 8px;
    height: 40px;
    margin: 0 12px 8px;
    padding: 0 0 0 14px;
    border-radius: 20px;
    background: var(--surface);
    color: var(--muted);
  }

  .search input {
    flex: 1;
    min-width: 0;
    height: 48px;
    margin: -4px 0;
    padding: 0;
    border: 0;
    outline: none;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: calc(14rem / 16);
  }

  .search input::placeholder {
    color: var(--muted);
  }

  .search .clear {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    margin: -4px 0;
    padding: 0;
    border: 0;
    border-radius: 24px;
    background: none;
    color: var(--icon);
  }

  .none {
    grid-column: 1 / -1;
    margin: 24px 0;
    color: var(--muted);
    text-align: center;
  }

  /* A card swiped or dragged past the side leaves the screen; the grid doesn't scroll to it. */
  .grid {
    flex: 1;
    min-height: 0;
    overflow: hidden auto;
    overscroll-behavior: contain;
    display: grid;
    align-content: start;
    gap: 12px;
    padding: 0 12px 12px;
    /* A tablet's is the phone's, wider. */
    grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
  }

  .card {
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    box-sizing: border-box;
    /* None of a popover's own, which it is while lifted. */
    margin: 0;
    padding: 0;
    color: inherit;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    overflow: hidden;
    outline: none;
  }

  .card {
    touch-action: pan-y;
  }

  /* The list: one 48px row a tab, its favicon, title, host at the end, and ×; a group's
     row its colour on the left, its name, its count and a chevron. */
  .grid.list {
    grid-template-columns: 1fr;
    gap: 0;
  }

  .list .card {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr) auto 48px;
    grid-template-areas: 'icon title host close';
    align-items: center;
    column-gap: 10px;
    height: 48px;
    padding-left: 12px;
    border-width: 0 0 1px;
    border-radius: 0;
  }

  .list .card:first-child {
    border-radius: 12px 12px 0 0;
  }

  .list .card:last-child {
    border-bottom: 0;
    border-radius: 0 0 12px 12px;
  }

  .list .card:only-child {
    border-radius: 12px;
  }

  .list .card.active,
  .list .card.group.active {
    border-color: var(--line);
    box-shadow: inset 3px 0 0 var(--accent);
  }

  .list .top {
    display: contents;
  }

  .list .title {
    grid-area: title;
  }

  .list .close {
    grid-area: close;
  }

  .list .body {
    grid-area: icon;
    aspect-ratio: auto;
    margin: 0;
    overflow: visible;
    border-radius: 0;
    background: none;
  }

  .list .host {
    grid-area: host;
    max-width: 40vw;
    padding: 0;
  }

  .list .group {
    box-shadow: inset 3px 0 0 var(--group);
  }

  .list .group .cluster,
  .list .group .close {
    display: none;
  }

  .list .group::before {
    content: '';
    grid-area: icon;
    width: 24px;
    height: 24px;
    border-radius: 7px;
    background: var(--group);
    opacity: 0.35;
  }

  .opens {
    grid-area: close;
    display: grid;
    place-items: center;
    color: var(--muted);
  }

  .new.small {
    width: 48px;
    color: var(--muted);
  }

  .new.small[aria-pressed='true'] {
    color: var(--icon);
  }

  /* A swiped card rides over its neighbour, which it may cross; past a third of its width,
     letting go closes it, and its contents fade to half, its surface staying solid: a card at
     half over another mixed the two cards' words. */
  .card:global(.swiping) {
    z-index: 2;
  }

  .card:global(.swiping) > * {
    transition: opacity 100ms;
  }

  .card:global(.armed) > * {
    opacity: 0.5;
  }

  /* Where a lifted card would go: the card or row under it, outlined in the accent. */
  .switcher :global([data-tab]),
  .switcher :global([data-group]) {
    outline: 2px solid transparent;
    transition: outline-color 100ms, background-color 100ms;
  }

  /* With an 8% accent wash on its surface, as a home screen's folder under an icon. */
  .switcher :global(.drop-target) {
    outline-color: var(--accent);
    background-color: color-mix(in srgb, var(--accent) 8%, var(--surface));
  }

  /* Lifted, it grows and shrinks around the finger in --motion, 100ms, at once with reduced
     motion. */
  .card:global(.lifted) {
    z-index: 2;
    box-shadow: var(--shadow-float);
    transition: box-shadow var(--motion) var(--ease), scale var(--motion) var(--ease);
  }

  /* Lifted, and until it is back in its place, it is over everything (gesture.js, raise), with
     a card's corners all round, a row of the list too. */
  .grid .card:popover-open {
    position: fixed;
    inset: auto;
    border-radius: 12px;
  }

  .card[hidden] {
    display: none;
  }

  .card.active {
    border-color: var(--accent);
    box-shadow: 0 0 0 1px var(--accent);
  }

  .card.group.active {
    border-top-color: var(--group);
  }

  .card:focus-visible {
    box-shadow: var(--focus-ring);
  }

  .top {
    flex: none;
    display: flex;
    align-items: center;
    height: 48px;
    padding-left: 12px;
  }

  .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--text);
    font-size: calc(13rem / 16);
    font-weight: 500;
  }

  .close {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--icon);
  }

  .card.group {
    border-top: 4px solid var(--group);
  }

  .cluster {
    grid-template-columns: 1fr 1fr;
    gap: 4px;
    padding: 8px;
  }

  .member {
    display: grid;
    place-items: center;
    width: 100%;
    height: 100%;
  }

  .member[hidden] {
    display: none;
  }

  /* The picture's place: a phone's page, upright, 3:4, the same for every card so the
     grid stays even. The picture fills it without stretching, cropped from the top, as
     Chrome's are; without one, the favicon or letter sits in the middle. */
  .body {
    position: relative;
    aspect-ratio: 3 / 4;
    display: grid;
    place-items: center;
    margin: 0 8px;
    overflow: hidden;
    border-radius: 8px;
    background: var(--accent-tint);
  }

  .thumb {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: top;
  }

  .host {
    flex: none;
    height: 28px;
    padding: 0 12px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--muted);
    font-size: calc(12rem / 16);
    line-height: calc(28rem / 16);
  }

  button:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }

  @keyframes rise {
    from { transform: translateY(24px); opacity: 0; }
  }
</style>
