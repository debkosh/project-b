<script>
  import { send, shell, showingFolders, state as go } from '@/sdk/svelte.svelte.js';
  import { chooseSuggestion } from '@/sdk/suggest.js';
  import { bookmarksUnder, hasFolder, inFolder, ownSites, path } from '@/ui/bookmarks.js';
  import Icon from './Icon.svelte';
  import Mark from './Mark.svelte';
  import { folderTile, siteHost, tints } from '@/ui/tint.js';
  import { background, chooseBackground } from '@/ui/background.js';
  import { nextQuery } from './queries.js';
  import { siteNames as namesOf } from '@/ui/siteNames.js';

  // Over a new tab, which has no page yet (docs/daily-driver.md, A new tab): the sites
  // visited most as tiles, named by their host; then up to three tabs closed lately, a tap
  // reopening one in this tab's place (onreopen); then while bookmarksNewTab is on the top
  // bookmark folder as tiles, its folders first (docs/bookmark-folders.md, Where bookmarks
  // show), then All bookmarks and History. The sites are Go's list for nothing typed. A tap
  // loads a site or a bookmark in this tab. A hold gives what a hold on a page gives, the
  // link sheet (onholdlink), with the thing's own rows after it: a site's Remove, which
  // takes the site out of history; a closed tab's Remove from list; a bookmark's
  // bookmarkRows, Edit bookmark and Delete. A held folder gives its own (onholdfolder): Open
  // all, Open all in a group, Rename and Delete. A folder's tile shows the first four of its
  // bookmarks, and a tap opens it in place, in a card under its row: what it holds, as
  // tiles, and Open all (onopenall). The keyboard stays down: a tap on the address field
  // starts typing.
  //
  // The density (docs/design-system.md, On a phone) sets how much it fits: Tiles is the
  // above; Compact makes every tile a 30px square, five to a row, a folder one with a folder
  // mark, one row of sites and two of bookmarks, with All for the rest; List makes every
  // section one-line rows. In both, a folder opens in place, in the Bookmarks section, its
  // path in the heading. In every density Recently closed folds to one row that opens in
  // place, each address in it once. A section's ⋯ chooses the density (ondensity).
  //
  // Under it, while the Downloads list has anything, one row of the same kind: Downloads,
  // with the latest file's name, or a running one's with how far it has got, a tap opening
  // the Downloads page.
  let { onopenall, onreopen, onholdlink, onholdfolder, bookmarkRows, ondensity, onbackground } = $props();
  const density = $derived(['tiles', 'list'].includes(go.prefs.density) ? go.prefs.density : 'compact');
  // Compact's tiles: a row of five; the sites one row, the bookmarks two.
  const fewSites = $derived(density === 'compact' ? 5 : density === 'tiles' ? 4 : 5);
  const fewMarks = 10;
  let closedOpen = $state(false);

  const sites = $state({ id: 0, items: [] });
  const closed = $state({ id: 0, items: [] });

  // A site's name under its tile (ui/siteNames.js), as the desktop's new tab names it.
  const siteNames = $derived.by(() => {
    const names = namesOf(sites.items.map((row) => siteHost(row.url) || row.detail));
    return new Map(sites.items.map((row, i) => [row.url, names[i]]));
  });
  // A closed tab's title, else its address without its scheme.
  const closedTitle = (row) => (row.title && row.title !== row.url ? row.title : row.url.replace(/^https?:\/\//, ''));
  // Each address once, the latest first, as Go lists them.
  // The download the row names: one running, else the latest; its percent while it runs, or
  // Waiting while its network is gone, kept whole after the name, which a long one cuts first.
  const download = $derived(go.downloads.find((d) => d.state === 'progress') || go.downloads[0]);
  const downloadPercent = $derived(download?.waitsFor ? ' · Waiting' : download?.state === 'progress' && download.total > 0 ? ` · ${Math.floor((100 * download.received) / download.total)}%` : '');
  const closedOnce = $derived(closed.items.filter((row, i, all) => all.findIndex((r) => r.url === row.url) === i));

  function ask() {
    sites.id = nextQuery();
    send({ t: 'suggest', id: sites.id, text: '', kinds: ['history'] });
  }
  ask();
  function askClosed() {
    closed.id = nextQuery();
    send({ t: 'suggest', id: closed.id, text: '', kinds: ['closed'] });
  }
  askClosed();

  // Asks for both again, as tabs may have closed since.
  export function refresh() {
    ask();
    askClosed();
  }

  // Go's answers to its asks.
  export function suggestions(m) {
    if (m.id === sites.id) sites.items = m.items;
    if (m.id === closed.id) closed.items = m.items;
  }

  // A hold, on a phone: the sheet the page's long press gives.
  function held(e, url, title, rows) {
    e.preventDefault();
    onholdlink(url, title, rows);
  }

  function heldSite(e, row) {
    held(e, row.url, row.detail, [{ icon: 'close', label: 'Remove', danger: true, run: () => {
      send({ t: 'forgetSite', url: row.url });
      ask();
    } }]);
  }

  function heldClosed(e, row) {
    held(e, row.url, row.title, [{ icon: 'close', label: 'Remove from list', danger: true, run: () => {
      send({ t: 'forgetClosed', url: row.url });
      askClosed();
    } }]);
  }

  function heldEntry(e, entry) {
    e.preventDefault();
    if (entry.kind === 'folder') onholdfolder(entry);
    else onholdlink(entry.url, entry.title, bookmarkRows(entry));
  }

  // Four tiles to a row, as the sites have.
  const perRow = 4;
  const marks = $derived(go.prefs.bookmarksNewTab ? inFolder(go.bookmarks, '') : []);
  // The top folder's folder whose card is open, and the folder the card shows: that one, or
  // a folder in it the person went into. The card goes when its folder does.
  let open = $state('');
  let shown = $state('');
  const at = $derived(marks.findIndex((e) => e.id === open));
  // The card follows the last tile of the open folder's row.
  const cardAfter = $derived(at < 0 ? -1 : Math.min(marks.length - 1, at - (at % perRow) + perRow - 1));
  const card = $derived(at < 0 ? [] : inFolder(go.bookmarks, shown));
  const cardBookmarks = $derived(card.filter((e) => e.kind === 'bookmark'));
  const cardTitle = $derived(at < 0 ? '' : path(go.bookmarks, shown).at(-1).title);
  // Whether what the card's folder holds has come: until it has, the card says neither how
  // many it holds nor that it is empty, so nothing flashes empty.
  const cardHeld = $derived(hasFolder(go.bookmarks, shown));
  // Compact's and List's folder open in place: the section shows it, its path in the heading.
  let here = $state('');
  const hereEntries = $derived(go.prefs.bookmarksNewTab ? inFolder(go.bookmarks, here) : []);
  const herePath = $derived(path(go.bookmarks, here));
  // The top folder's tiles, and the card's folder while one is open, or the folder in place.
  showingFolders(() => (go.prefs.bookmarksNewTab ? ['', ...(density === 'tiles' ? (at < 0 ? [] : [shown]) : here ? [here] : [])] : []));

  function toggle(id) {
    open = open === id ? '' : id;
    shown = open;
  }

  function choose(entry) {
    if (entry.kind === 'folder') shown = entry.id;
    else send({ t: 'navigate', text: entry.url });
  }
</script>

<!-- A bookmark's tile or a folder's, on where it sits: the page's bar, or a card's surface. -->
{#snippet tile(entry, onclick, on)}
  <button class="tile" class:open={entry.id === open} aria-expanded={entry.kind === 'folder' ? entry.id === open : undefined} {onclick} oncontextmenu={(e) => heldEntry(e, entry)}>
    {#if entry.kind === 'folder'}
      {@const some = ownSites(go.bookmarks, entry.id)}
      {@const t = ($tints, folderTile(entry.id, on))}
      <span class="folder" class:one={some.length === 1} style:background={t.background} style:border-color={t.border} aria-hidden="true">
        {#each some as b (b.url)}<Mark url={b.url} title={b.title} size={20} />{:else}<Icon name="folder" />{/each}
      </span>
    {:else}
      <Mark url={entry.url} title={entry.title} {on} />
    {/if}
    <span class="name">{entry.title || entry.url}</span>
  </button>
{/snippet}

<!-- Compact's tile: a fixed 30px square, a folder's with its folder mark, the name one line. -->
{#snippet small(entry, onclick)}
  <button class="tile small" {onclick} oncontextmenu={(e) => heldEntry(e, entry)}>
    {#if entry.kind === 'folder'}
      {@const t = ($tints, folderTile(entry.id, 'bar'))}
      <span class="folder small" style:background={t.background} style:border-color={t.border} aria-hidden="true"><Icon name="folder" size={18} /></span>
    {:else}
      <Mark url={entry.url} title={entry.title} size={30} on="bar" />
    {/if}
    <span class="name">{entry.title || entry.url}</span>
  </button>
{/snippet}

<!-- List's row: one line, the name, then the host in --muted at its end, or a folder's count. -->
{#snippet line(entry, onclick)}
  <button class="row line" {onclick} oncontextmenu={(e) => heldEntry(e, entry)}>
    {#if entry.kind === 'folder'}
      {@const t = ($tints, folderTile(entry.id, 'surface'))}
      <span class="folder small" style:background={t.background} style:border-color={t.border} aria-hidden="true"><Icon name="folder" size={16} /></span>
      <span class="name">{entry.title}</span>
      <span class="host">{bookmarksUnder(go.bookmarks, entry.id)}</span><Icon name="chevron" size={16} />
    {:else}
      <Mark url={entry.url} title={entry.title} size={24} />
      <span class="name">{entry.title || entry.url}</span>
      <span class="host">{siteHost(entry.url)}</span>
    {/if}
  </button>
{/snippet}

<!-- A section's heading, with its ⋯, which chooses the density. -->
{#snippet heading(title)}
  <div class="heading">
    <h2>{title}</h2>
    <button class="dots" aria-label="Density" onclick={() => ondensity?.()}><Icon name="dots" size={18} /></button>
  </div>
{/snippet}

<div class="new-tab" use:shell use:background={{ sheet: true, onopen: onbackground }} role="region" aria-label="New tab" data-density={density}>
  <div class="content">
  {#if sites.items.length}
    {@render heading('Frequently visited')}
    {#if density === 'list'}
      <div class="rows" role="group" aria-label="Frequently visited">
        {#each sites.items.slice(0, fewSites) as row (row.url)}
          <button class="row line" oncontextmenu={(e) => heldSite(e, row)} onclick={() => chooseSuggestion(row)}>
            <Mark url={row.url} size={24} />
            <span class="name">{siteNames.get(row.url)}</span>
          </button>
        {/each}
      </div>
    {:else}
      <ul class="tiles" class:five={density === 'compact'}>
        {#each sites.items.slice(0, fewSites) as row (row.url)}
          <li>
            <button class="tile" class:small={density === 'compact'} oncontextmenu={(e) => heldSite(e, row)} onclick={() => chooseSuggestion(row)}>
              <Mark url={row.url} on="bar" size={density === 'compact' ? 30 : 56} />
              <span class="name">{siteNames.get(row.url)}</span>
            </button>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
  {#if closedOnce.length}
    <div class="rows fold">
      <button class="row line" aria-expanded={closedOpen} onclick={() => (closedOpen = !closedOpen)}>
        <span class="name">Recently closed</span>
        <span class="count">{closedOnce.length}</span><span class="turn" class:open={closedOpen}><Icon name="chevron" size={16} /></span>
      </button>
      {#if closedOpen}
        <div class="rows inner" role="group" aria-label="Recently closed">
          {#each closedOnce as row (row.url)}
            <button class="row line closed" onclick={() => onreopen(row)} oncontextmenu={(e) => heldClosed(e, row)}>
              <Mark url={row.url} size={24} />
              <span class="name">{closedTitle(row)}</span>
              <span class="host">{siteHost(row.url) || row.detail}</span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
  {/if}
  {#if download}
    <div class="rows fold">
      <button class="row line" onclick={() => send({ t: 'run', text: 'downloads.show' })}>
        <span class="name">Downloads</span>
        <span class="count note"><span class="file">{download.name}</span>{#if downloadPercent}<span class="percent">{downloadPercent}</span>{/if}</span><span class="turn"><Icon name="chevron" size={16} /></span>
      </button>
    </div>
  {/if}
  {#if density === 'tiles'}
    {#if marks.length}
      <h2>Bookmarks</h2>
      <ul class="tiles" aria-label="Bookmarks">
        {#each marks as entry, i (entry.id)}
          <li>{@render tile(entry, () => (entry.kind === 'folder' ? toggle(entry.id) : choose(entry)), 'bar')}</li>
          {#if i === cardAfter}
            <li class="card" role="group" aria-label={cardTitle} style:--col={at % perRow}>
              <div class="head">
                {#if shown !== open}
                  <button class="back" aria-label="Back" onclick={() => (shown = path(go.bookmarks, shown).at(-2).id)}><Icon name="back" /></button>
                {/if}
                <span class="title">{cardTitle}</span>
                {#if cardHeld}<span class="count">· {cardBookmarks.length}</span>{/if}
                {#if cardBookmarks.length}
                  <button class="open-all" onclick={() => onopenall(shown)}>Open all</button>
                {/if}
              </div>
              {#if card.length}
                <ul class="tiles">
                  {#each card as entry (entry.id)}
                    <li>{@render tile(entry, () => choose(entry), 'surface')}</li>
                  {/each}
                </ul>
              {:else if cardHeld}
                <p class="empty">This folder is empty.</p>
              {/if}
            </li>
          {/if}
        {/each}
      </ul>
    {/if}
    <div class="rows">
      <button class="row link" onclick={() => send({ t: 'run', text: 'bookmarks.show' })}><Icon name="star" /><span class="name">All bookmarks</span></button>
      <button class="row link" onclick={() => send({ t: 'run', text: 'history.show' })}><Icon name="history" /><span class="name">History</span></button>
    </div>
  {:else if go.prefs.bookmarksNewTab && (marks.length || here)}
    <!-- The section's heading is the open folder's path: a tap on a folder above goes back. -->
    <div class="heading">
      <h2 class="path">
        {#each herePath as f, i (f.id)}
          {#if i}<span class="sep" aria-hidden="true">›</span>{/if}
          {#if i < herePath.length - 1}<button class="crumb" onclick={() => (here = f.id)}>{f.title}</button>{:else}<span>{f.title}</span>{/if}
        {/each}
      </h2>
      <button class="all" onclick={() => send({ t: 'run', text: 'bookmarks.show' })}>All</button>
    </div>
    {#if density === 'list'}
      <div class="rows" role="group" aria-label={herePath.at(-1).title}>
        {#each hereEntries.slice(0, fewMarks) as entry (entry.id)}
          {@render line(entry, () => (entry.kind === 'folder' ? (here = entry.id) : choose(entry)))}
        {/each}
      </div>
    {:else}
      <ul class="tiles five" aria-label={herePath.at(-1).title}>
        {#each hereEntries.slice(0, fewMarks) as entry (entry.id)}
          <li>{@render small(entry, () => (entry.kind === 'folder' ? (here = entry.id) : choose(entry)))}</li>
        {/each}
      </ul>
    {/if}
    {#if !hereEntries.length && hasFolder(go.bookmarks, here)}<p class="empty">This folder is empty.</p>{/if}
  {/if}
  <!-- The picture behind the page (docs/wallpapers.md). -->
  <div class="rows">
    <button class="row link" onclick={chooseBackground}><Icon name="image" /><span class="name">Background</span></button>
  </div>
  </div>
</div>

<style>
  .new-tab {
    position: absolute;
    inset: 0;
    z-index: 2;
    overflow-y: auto;
    scrollbar-width: none;
    padding: 24px 16px;
    box-sizing: border-box;
    background: var(--bar);
    color: var(--text);
    font-size: calc(13rem / 16);
  }

  /* The text is 13px at one weight, but for the names under tiles, 12px so five fit a row,
     and an open folder's title. */
  h2 {
    margin: 0 0 12px 4px;
    color: var(--muted);
    font-size: inherit;
    font-weight: 400;
  }

  .tiles {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 16px 8px;
    margin: 0 0 28px;
    padding: 0;
    list-style: none;
  }

  .tiles li {
    position: relative;
  }

  .tile {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    width: 100%;
    min-height: 48px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--text);
    font-size: calc(12rem / 16);
  }

  /* A folder: the first four of its bookmarks, two by two, on a tile the size of a site's. */
  .folder {
    display: grid;
    grid-template-columns: repeat(2, 20px);
    place-content: center;
    gap: 4px;
    width: 56px;
    height: 56px;
    box-sizing: border-box;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: var(--surface);
    color: var(--icon);
  }

  /* One bookmark shows in the middle: two by two only from two. */
  .folder.one {
    grid-template-columns: 20px;
  }

  .folder > :global(svg) {
    grid-column: 1 / -1;
    justify-self: center;
  }

  .tile.open .folder {
    border: 2px solid var(--text);
  }

  /* The open folder's card, the width of the grid under its folder's row, a notch on its
     edge under the folder. */
  .card {
    position: relative;
    grid-column: 1 / -1;
    padding: 4px 8px 16px;
    border: 1px solid var(--line);
    border-radius: 16px;
    background: var(--surface);
  }

  .card::before {
    content: '';
    position: absolute;
    top: -7px;
    left: calc((var(--col) + 0.5) * 25% - 6px);
    width: 12px;
    height: 12px;
    border-top: 1px solid var(--line);
    border-left: 1px solid var(--line);
    background: var(--surface);
    transform: rotate(45deg);
  }

  .card .head {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 48px;
    padding-left: 8px;
  }

  .card .back {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    margin-left: -12px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--icon);
  }

  .card .title {
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    font-size: calc(15rem / 16);
    font-weight: 600;
  }

  .card .count {
    flex: 1;
    color: var(--muted);
  }

  .open-all {
    flex: none;
    height: 48px;
    padding: 0 8px;
    border: 0;
    background: none;
    color: var(--text);
    font-size: calc(13rem / 16);
  }

  .card .tiles {
    margin: 8px 0 0;
  }

  .empty {
    margin: 8px;
    color: var(--muted);
  }

  .tile .name {
    max-width: 76px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .rows {
    display: flex;
    flex-direction: column;
    margin-bottom: 20px;
    overflow: hidden;
    border-radius: 16px;
    background: var(--surface);
  }

  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 52px;
    padding: 0 16px;
    border: 0;
    border-top: 1px solid var(--line);
    background: none;
    color: var(--text);
    text-align: left;
    font-size: calc(13rem / 16);
  }

  .row:first-child {
    border-top: 0;
  }

  .host {
    flex: none;
    max-width: 45%;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--muted);
  }

  .row .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  /* Downloads' row: its name whole, the file's after it, cut at its end, and a running one's
     percent whole after that. */
  .row .name:has(+ .note) {
    flex: none;
  }

  .note {
    flex: 1;
    min-width: 0;
    display: flex;
    justify-content: flex-end;
    white-space: pre;
  }

  .note .file {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .note .percent {
    flex: none;
  }

  .row.link {
    color: var(--icon);
  }

  .row.link .name {
    color: var(--muted);
  }

  /* Compact's: five to a row, each a fixed 30px square over a one-line name. */
  .tiles.five {
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 12px 4px;
    margin-bottom: 20px;
  }

  .tile.small {
    gap: 4px;
    min-height: 48px;
  }

  .tile.small .name {
    width: 100%;
    max-width: 100%;
    text-align: center;
  }

  .folder.small {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    grid-template-columns: none;
    border-radius: 9px;
  }

  .row .folder.small {
    width: 24px;
    height: 24px;
    border-radius: 7px;
  }

  /* A section's heading with what is at its end: ⋯, or All. */
  .heading {
    display: flex;
    align-items: center;
    min-height: 48px;
    margin: -12px 0 0;
  }

  .heading h2 {
    flex: 1;
    min-width: 0;
    margin: 0 0 0 4px;
  }

  .dots,
  .all,
  .crumb {
    min-width: 48px;
    height: 48px;
    padding: 0 4px;
    border: 0;
    background: none;
    color: var(--muted);
    font: inherit;
  }

  .dots {
    color: var(--icon);
  }

  .crumb {
    min-width: 0;
  }

  .path {
    display: flex;
    align-items: center;
    gap: 2px;
    overflow: hidden;
    white-space: nowrap;
  }

  .path > span:last-child {
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* An open folder's name stands out from the steps above it. Bookmarks alone is a heading
     like Frequently visited, and has none. */
  .path > .sep + span {
    color: var(--text);
  }

  .sep {
    color: var(--muted);
  }

  /* One-line rows of 48px: Compact's and List's, and Recently closed folded. */
  .row.line {
    flex: none;
    gap: 10px;
    height: 48px;
    padding: 0 12px;
  }

  .count {
    color: var(--muted);
  }

  .turn {
    display: grid;
    color: var(--muted);
    transition: transform 0.15s;
  }

  .turn.open {
    transform: rotate(90deg);
  }

  .rows.inner {
    margin: 0;
    border-top: 1px solid var(--line);
    border-radius: 0;
  }
</style>
