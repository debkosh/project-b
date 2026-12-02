<script>
  import { onDestroy } from 'svelte';
  import { send, showingFolders, state as go } from '@/sdk/svelte.svelte.js';
  import { bookmarksUnder, hasFolder, inFolder, path } from '@/ui/bookmarks.js';
  import { densityOf, letterOf, markRows, newTabLists, openIn, perRow, reopenIn } from '@/ui/newTab.js';
  import { siteNames } from '@/ui/siteNames.js';
  import { folderTile, siteHost, siteTile, tints } from '@/ui/tint.js';
  import './newTab.css';

  // A desktop shell's new tab (docs/design-system.md), as NewTabSections.vue draws it for
  // the Vue shells: Frequently visited, one row of seven; Recently closed, folded to one
  // line that opens in place; Bookmarks, while bookmarksNewTab is on, two rows at most, with
  // All bookmarks for the rest. All in the density chosen, in fixed shapes; a folder is a
  // square with a folder mark, and opens in place, its path in the heading. A press loads
  // the site or bookmark in this tab (tab, when a shell shows several new tabs at once),
  // and reopens a closed tab in its place. on is what it sits on, 'surface' or 'bar'.
  let { tab = 0, on = 'surface' } = $props();

  const density = $derived(densityOf(go.prefs));
  let sites = $state([]);
  let closed = $state([]);
  let closedOpen = $state(false);
  // A site's name under its tile, the phone's rule: its host less its last part (siteNames.js).
  const names = $derived(siteNames(sites.map((s) => siteHost(s.url))));
  const lists = newTabLists(
    (items) => (sites = items),
    (items) => (closed = items),
  );
  onDestroy(lists.stop);

  // The folder shown in place, '' for the top one; a folder that goes shows the top again.
  let here = $state('');
  const showMarks = $derived(!!go.prefs.bookmarksNewTab);
  const entries = $derived(showMarks ? inFolder(go.bookmarks, here) : []);
  const few = $derived(density === 'list' ? entries.slice(0, 10) : entries.slice(0, perRow * markRows));
  const trail = $derived(path(go.bookmarks, here));
  $effect(() => {
    if (here && !go.bookmarks.some((e) => e.id === here)) here = '';
  });
  showingFolders(() => (showMarks ? ['', ...(here ? [here] : [])] : []));

  const size = $derived(density === 'tiles' ? 56 : density === 'list' ? 18 : 30);
  const nameOf = (e) => e.title || (e.kind === 'folder' ? 'Folder' : siteHost(e.url));
  const open = (url) => openIn(tab, go.active, url);
  const choose = (e) => (e.kind === 'folder' ? (here = e.id) : open(e.url));
</script>

{#snippet siteMark(url, title, n)}
  {@const t = ($tints, siteTile(url, on, n))}
  <span class="ui-new-tab-mark" style:background={t.background} style:box-shadow="inset 0 0 0 1px {t.border}" style:color={t.letter} aria-hidden="true">{letterOf(title, siteHost(url))}</span>
{/snippet}

{#snippet folderMark(id, n)}
  {@const t = ($tints, folderTile(id, on))}
  <span class="ui-new-tab-mark folder" style:background={t.background} style:border-color={t.border} aria-hidden="true">
    <svg width={n} height={n} viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><path d="M2 4.5h4l1.5 1.5H14v6.5H2z" /></svg>
  </span>
{/snippet}

{#if sites.length || closed.length || entries.length || here}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="ui-new-tab {density}" onmousedown={(e) => e.preventDefault()}>
    {#if sites.length}
      <section aria-label="Frequently visited">
        <div class="ui-new-tab-heading"><h2>Frequently visited</h2></div>
        {#if density === 'list'}
          <ul class="ui-new-tab-rows" role="list">
            {#each sites as s (s.url)}
              <li>
                <button type="button" class="ui-new-tab-row" title={s.url} onclick={() => open(s.url)}>
                  {@render siteMark(s.url, '', size)}
                  <span class="ui-new-tab-name">{s.title}</span>
                  <span class="host">{s.detail}</span>
                </button>
              </li>
            {/each}
          </ul>
        {:else}
          <div class="ui-new-tab-tiles">
            {#each sites as s, i (s.url)}
              <button type="button" class="ui-new-tab-tile" title={`${s.title}\n${s.url}`} onclick={() => open(s.url)}>
                {@render siteMark(s.url, '', size)}
                <span class="ui-new-tab-name">{names[i]}</span>
              </button>
            {/each}
          </div>
        {/if}
      </section>
    {/if}

    {#if closed.length}
      <section aria-label="Recently closed">
        <button type="button" class="ui-new-tab-fold" aria-expanded={closedOpen} onclick={() => (closedOpen = !closedOpen)}>
          <span>Recently closed</span>
          <span class="count">{closed.length} {closedOpen ? '⌄' : '›'}</span>
        </button>
        {#if closedOpen}
          <ul class="ui-new-tab-rows" role="list">
            {#each closed as c (c.url)}
              <li>
                <button type="button" class="ui-new-tab-row" title={c.url} onclick={() => reopenIn(tab, go.active, c)}>
                  {@render siteMark(c.url, '', 18)}
                  <span class="ui-new-tab-name">{c.title}</span>
                  <span class="host">{c.detail}</span>
                </button>
              </li>
            {/each}
          </ul>
        {/if}
      </section>
    {/if}

    {#if entries.length || here}
      <section aria-label="Bookmarks">
        <div class="ui-new-tab-heading">
          <h2>
            {#each trail as f, i (f.id)}
              {#if i === trail.length - 1}
                <span class:here={!!here}>{f.title}</span>
              {:else}
                <button type="button" onclick={() => (here = f.id)}>{f.title}</button>
                <span aria-hidden="true">›</span>
              {/if}
            {/each}
            {#if here}<span>{bookmarksUnder(go.bookmarks, here)}</span>{/if}
          </h2>
          <button type="button" class="all" onclick={() => send({ t: 'run', text: 'bookmarks.show' })}>All bookmarks ›</button>
        </div>
        {#if density === 'list' && few.length}
          <ul class="ui-new-tab-rows" role="list">
            {#each few as e (e.id)}
              <li>
                <button type="button" class="ui-new-tab-row" title={e.kind === 'folder' ? e.title : e.url} onclick={() => choose(e)}>
                  {#if e.kind === 'folder'}{@render folderMark(e.id, 12)}{:else}{@render siteMark(e.url, e.title, size)}{/if}
                  <span class="ui-new-tab-name">{nameOf(e)}</span>
                  <span class="host">{e.kind === 'folder' ? bookmarksUnder(go.bookmarks, e.id) : siteHost(e.url)}</span>
                </button>
              </li>
            {/each}
          </ul>
        {:else if few.length}
          <div class="ui-new-tab-tiles">
            {#each few as e (e.id)}
              <button type="button" class="ui-new-tab-tile" title={e.kind === 'folder' ? e.title : `${nameOf(e)}\n${e.url}`} onclick={() => choose(e)}>
                {#if e.kind === 'folder'}{@render folderMark(e.id, density === 'tiles' ? 24 : 16)}{:else}{@render siteMark(e.url, e.title, size)}{/if}
                <span class="ui-new-tab-name">{nameOf(e)}</span>
              </button>
            {/each}
          </div>
        {:else if hasFolder(go.bookmarks, here)}
          <p class="ui-new-tab-empty">This folder is empty.</p>
        {/if}
      </section>
    {/if}
  </div>
{/if}
