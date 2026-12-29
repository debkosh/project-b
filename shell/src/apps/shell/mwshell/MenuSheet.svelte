<script>
  import { paint } from '@/ui/hues.js';
  import { bookmark, isBookmarked, requestMenu, send, state as go } from '@/sdk/svelte.svelte.js';
  import { extensionsBuilt } from '@extensions';
  import Icon from './Icon.svelte';
  import Sheet from './Sheet.svelte';
  import { showOriginal, translated } from '@/sdk/translate.js';

  // The ⋯ sheet, shaped for a phone as Firefox's is (docs/shells.md, "The menu sheet"):
  // 1. a row of the page's actions: Back and Forward, each greyed out while there is nowhere
  //    to go, so the row keeps its places, Bookmark, Reload or Stop, and New tab; a
  //    hold on Back or Forward lists the pages that way (onholdhistory);
  // 2. a second row of icon tiles, as the first (docs/design-system.md, On a phone):
  //    History, Bookmarks, Downloads (with how many are running), Find and Print;
  // 3. a flat list: what else Go's menu lifts to its top, Translate… on a web page (Show
  //    original on a translated one), New tab in group while the tab
  //    is in one, Workspaces, where new tabs open, while there are two or more, and
  //    Extensions while their flag is on;
  // 4. the update while one is ready, then Settings;
  // 5. More, the menu bar's whole tree as Go gives it, so nothing in it is out of reach.
  // Each acts and closes the sheet, but Bookmark, which shows its star filled, and
  // Workspaces, Extensions and More, which open their own.
  let { tab, group, workspace, onclose, onnewtab, onsheet, onworkspace, onholdhistory = () => {} } = $props();
  // What the sheet shows: '' its own rows, 'workspaces', or 'more', the menu bar's tree.
  let list = $state('');

  function act(msg) {
    send(msg);
    onclose();
  }

  // Go's menu for this window, which it sends as the sheet opens (docs/menus-shortcuts.md,
  // "The shell's menu"). The sheet runs Go's actions by their ids, and shows at its top
  // level what the tree has there that the sheet has no place of its own for: the entries
  // marked "shell": "top", Print… the first.
  requestMenu();
  // Settings is a tap away: Go starts its page out of sight now, so the tap shows it drawn.
  send({ t: 'menuOpened' });
  const placed = new Set(['app.settings', 'find.open', 'history.show', 'bookmarks.show', 'downloads.show', 'page.print']);
  // A check that can't apply here isn't shown, as Chrome hides Desktop site on its own pages.
  const lifted = $derived((go.menu || []).filter((item) => item.action && !item.items && !placed.has(item.action) && !(item.checkable && !item.enabled)));
  const liftedIcons = { 'page.print': 'print', 'page.desktopSite': 'desktop', 'app.install': 'home', 'scan.code': 'qr', 'document.save': 'download', 'document.openOutside': 'external' };
  // The menu bar's names in this sheet's own capitals.
  const liftedNames = { 'document.save': 'Save a copy', 'document.openOutside': 'Open in another app' };
  const liftedName = (item) => liftedNames[item.action] || item.title;
  // An action's item in the tree, wherever it is, for whether it can run now.
  function find(items, action) {
    for (const item of items || []) {
      if (item.action === action) return item;
      const inner = find(item.items, action);
      if (inner) return inner;
    }
    return null;
  }
  const enabled = (action) => find(go.menu, action)?.enabled ?? true;
  const run = (action) => act({ t: 'run', text: action });

  // The star bookmarks the page shown, into the folder last saved in, or finds its bookmark,
  // and Go answers with the panel, which takes this sheet's place, as Standard's does.
  const web = $derived(/^https?:/.test(tab.url || '') && !tab.page);
  const starred = $derived(isBookmarked(go, tab.url, tab.id));

  // The second row, each a tile running Go's action: short labels, their whole names for a
  // screen reader.
  const running = $derived(go.downloads.filter((d) => d.state === 'progress').length);
  const tiles = $derived([
    { name: 'History', icon: 'history', action: 'history.show' },
    { name: 'Bookmarks', icon: 'star', action: 'bookmarks.show' },
    { name: 'Downloads', icon: 'download', action: 'downloads.show', note: running ? `${running} running` : '' },
    { name: 'Find in page', label: 'Find', icon: 'find', action: 'find.open' },
    { name: 'Print…', label: 'Print', icon: 'print', action: 'page.print' },
  ]);

  // In More, the submenus open, by index, with a row back up, and from the top back to the
  // sheet's own rows.
  let path = $state([]);
  const menu = $derived(path.reduce((items, i) => items[i]?.items || [], go.menu || []));
  const icons = { 'find.open': 'find', 'downloads.show': 'download', 'app.settings': 'settings', 'history.show': 'history', 'bookmarks.show': 'star', 'page.print': 'print' };
  function choose(item, i) {
    if (item.items) path = [...path, i];
    else run(item.action);
  }

  const workspaces = $derived(go.workspaces || []);
  const ready = $derived(go.update?.phase === 'ready');
</script>

<Sheet label="Menu" {onclose}>
  {#if list === 'workspaces'}
    <div class="rows" role="menu" aria-label="Workspaces">
      {#each workspaces as w (w.id)}
        <button class="row" role="menuitemradio" aria-checked={workspace === w.id} onclick={() => { onworkspace(w.id); onclose(); }}>
          <span class="dot" style:background={paint(w.color) || 'var(--muted)'}></span>
          <span class="name">{w.name}</span>
          {#if workspace === w.id}<Icon name="check" />{/if}
        </button>
      {/each}
    </div>
  {:else if list === 'more'}
    <div class="rows" role="menu" aria-label="Menu bar">
      <button class="row" role="menuitem" aria-label="Back to the menu" onclick={() => (path.length ? (path = path.slice(0, -1)) : (list = ''))}>
        <Icon name="back" />
        <span class="name">{path.length ? path.reduce((items, i, n) => (n === path.length - 1 ? items[i] : items[i].items), go.menu)?.title : 'More'}</span>
      </button>
      {#each menu as item, i (i)}
        {#if item.separator}
          <div class="rule" role="separator"></div>
        {:else}
          <button class="row" role={item.checkable ? 'menuitemcheckbox' : 'menuitem'} aria-label={item.title} aria-checked={item.checkable ? String(!!item.checked) : undefined} disabled={!item.items && !item.enabled} onclick={() => choose(item, i)}>
            {#if icons[item.action]}<Icon name={icons[item.action]} />{:else}<span class="blank"></span>{/if}
            <span class="name">{item.title}</span>
            {#if item.action === 'downloads.show' && running}<span class="note">{running} running</span>{/if}
            {#if item.checked}<Icon name="check" />{/if}
            {#if item.items}<Icon name="chevron" />{/if}
          </button>
        {/if}
      {/each}
    </div>
  {:else}
    <div class="actions">
      <button aria-label="Back" disabled={!tab.canGoBack} onclick={() => act({ t: 'back' })} oncontextmenu={(e) => { e.preventDefault(); onholdhistory('back'); }}><Icon name="back" /><span aria-hidden="true">Back</span></button>
      <button aria-label="Forward" disabled={!tab.canGoForward} onclick={() => act({ t: 'forward' })} oncontextmenu={(e) => { e.preventDefault(); onholdhistory('forward'); }}><Icon name="forward" /><span aria-hidden="true">Forward</span></button>
      <button class:on={starred} aria-label={starred ? 'Edit bookmark' : 'Bookmark'} disabled={!web} onclick={() => bookmark(tab.url, tab.title)}><Icon name="star" filled={starred} /><span aria-hidden="true">{starred ? 'Bookmarked' : 'Bookmark'}</span></button>
      {#if tab.loading}
        <button aria-label="Stop" onclick={() => run('nav.stop')}><Icon name="stop" /><span aria-hidden="true">Stop</span></button>
      {:else}
        <button aria-label="Reload" disabled={!tab.url} onclick={() => act({ t: 'reload' })}><Icon name="reload" /><span aria-hidden="true">Reload</span></button>
      {/if}
      <button aria-label="New Tab" onclick={() => { onnewtab(false); onclose(); }}><Icon name="plus" /><span aria-hidden="true">New tab</span></button>
    </div>
    <div class="actions places" role="menu" aria-label="Places">
      {#each tiles as t (t.name)}
        <button role="menuitem" aria-label={t.name} aria-describedby={t.note ? `tile-note-${t.icon}` : undefined} disabled={!enabled(t.action)} onclick={() => run(t.action)}>
          <Icon name={t.icon} />
          <span aria-hidden="true">{t.label || t.name}</span>
          {#if t.note}<span class="badge" id="tile-note-{t.icon}" aria-label={t.note}>{running}</span>{/if}
        </button>
      {/each}
    </div>
    <div class="rows" role="menu" aria-label="Page">
      {#each lifted as item (item.action)}
        <button class="row" role={item.checkable ? 'menuitemcheckbox' : 'menuitem'} aria-label={liftedName(item)} aria-checked={item.checkable ? String(!!item.checked) : undefined} disabled={!item.enabled} onclick={() => run(item.action)}>
          {#if liftedIcons[item.action]}<Icon name={liftedIcons[item.action]} />{:else}<span class="blank"></span>{/if}
          <span class="name">{liftedName(item)}</span>
          {#if item.checked}<Icon name="check" />{/if}
        </button>
      {/each}
      <!-- Translate… on every web page, with both languages to choose; Show original on a
           translated one (docs/translate.md). -->
      {#if web}
        {#if translated(tab)}
          <button class="row" role="menuitem" aria-label="Show original" onclick={() => { showOriginal(tab.id); onclose(); }}>
            <Icon name="translate" />
            <span class="name">Show original</span>
          </button>
        {:else}
          <button class="row" role="menuitem" aria-label="Translate…" onclick={() => onsheet('translate')}>
            <Icon name="translate" />
            <span class="name">Translate…</span>
          </button>
        {/if}
      {/if}
      {#if group}
        <button class="row" role="menuitem" aria-label="New tab in group" onclick={() => { onnewtab(true); onclose(); }}>
          <Icon name="group" />
          <span class="name">New tab in group</span>
        </button>
      {/if}
      {#if workspaces.length > 1}
        <button class="row" role="menuitem" aria-label="Workspaces" onclick={() => (list = 'workspaces')}>
          <Icon name="workspace" />
          <span class="name">Workspaces</span>
          <Icon name="chevron" />
        </button>
      {/if}
      {#if extensionsBuilt && go.extensions}
        <button class="row" role="menuitem" aria-label="Extensions" onclick={() => onsheet('extensions')}>
          <Icon name="extensions" />
          <span class="name">Extensions</span>
          <Icon name="chevron" />
        </button>
      {/if}
    </div>
    <div class="rows" role="menu" aria-label="App">
      {#if ready}
        <button class="row" role="menuitem" onclick={() => act({ t: 'relaunch' })}>
          <Icon name="update" />
          <span class="name">{go.update.version ? `Install update to ${go.update.version}` : 'Install update'}</span>
        </button>
      {/if}
      <button class="row" role="menuitem" aria-label="Settings" onclick={() => run('app.settings')}>
        <Icon name="settings" />
        <span class="name">Settings</span>
      </button>
      <button class="row quiet" role="menuitem" aria-label="More" onclick={() => { path = []; list = 'more'; }}>
        <span class="blank"></span>
        <span class="name">More</span>
        <Icon name="chevron" />
      </button>
    </div>
  {/if}
</Sheet>

<style>
  /* Icons beside the rows' and tiles' names grow with the text up to 1.3 times. */
  .row :global(svg),
  .blank {
    width: calc(20 * var(--capped-rem) / 16);
    height: calc(20 * var(--capped-rem) / 16);
  }

  .note {
    color: var(--muted);
    font-size: calc(12rem / 16);
  }

  .actions {
    display: flex;
    justify-content: space-around;
    padding: 4px 8px 8px;
    border-bottom: 1px solid var(--line);
  }

  /* Rows of five icon tiles, 64px high, a 20px icon over an 11.5px label. */
  .actions button {
    position: relative;
    flex: 1 1 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    min-width: 0;
    height: 64px;
    padding: 6px 0 0;
    border: 0;
    border-radius: 8px;
    background: none;
    color: var(--icon);
  }

  .actions span {
    max-width: 100%;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--muted);
    font-size: calc(11.5rem / 16);
  }

  .actions.places {
    padding-top: 8px;
  }

  /* How many downloads run, on Downloads' icon. */
  .actions .badge {
    position: absolute;
    top: 4px;
    left: calc(50% + 6px);
    min-width: calc(16rem / 16);
    height: calc(16rem / 16);
    padding: 0 4px;
    box-sizing: border-box;
    border-radius: calc(8rem / 16);
    background: var(--accent-fill);
    color: var(--on-accent);
    font-size: calc(10rem / 16);
    line-height: calc(16rem / 16);
    text-align: center;
  }

  .actions button.on {
    color: var(--accent);
  }

  .actions button:disabled {
    opacity: 0.4;
  }

  .rows {
    display: flex;
    flex-direction: column;
    padding: 4px 0;
  }

  .rule {
    margin: 4px 0;
    border-top: 1px solid var(--line);
  }

  .row:disabled {
    opacity: 0.4;
  }

  /* An icon's room, so each row's name starts in one column. */
  .blank {
    flex: none;
    width: 20px;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 16px;
    height: 48px;
    padding: 0 20px;
    border: 0;
    background: none;
    color: var(--icon);
    text-align: left;
    font-size: calc(14rem / 16);
  }

  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    color: var(--text);
  }

  /* More is the way to everything else, not a thing to do: quiet, last. */
  .row.quiet .name {
    color: var(--muted);
  }


</style>
