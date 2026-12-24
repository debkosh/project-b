<script>
  import WindowButtons from '@/ui/WindowButtons.svelte';
  import { extensionsBuilt } from '@extensions';
  import { activeTab, closePinFolder, controlSpace, drag, openPin, pinIndent, pinRows, pinsIn, renamePin, send, shell, state, tabLabel, unpin } from '@/sdk/svelte.svelte.js';
  import { siteMark } from '@/sdk/sites.js';
  import { shownAddress, shownParts } from '@/names.js';
  import AddressShown from '@/ui/AddressShown.svelte';
  import Extensions from './Extensions.svelte';
  import Favicon from './Favicon.svelte';
  import Downloads from './Downloads.svelte';
  import Icon from './Icon.svelte';
  import PasswordKey from './PasswordKey.svelte';
  import Nav from './Nav.svelte';
  import SoundMark from '@/ui/SoundMark.svelte';
  import SoundBadge from '@/ui/SoundBadge.svelte';
  import TabRow from './TabRow.svelte';
  import { favoriteMenu, folderMenu, newSpace, pinFolderMenu, pinMenu, spaceMenu, tabMenu } from './menus.js';
  import { paint } from '@/ui/hues.js';
  import { tabInView } from '@/ui/tabInView.js';
  import * as g from './arshell.svelte.js';
  import { hint } from './hint.js';

  // The sidebar, top to bottom: the window's buttons and the navigation, the address, the
  // Space's Favorites, its name and menu, its pinned tabs, New Tab, which stays at the
  // top of the list as the tabs under it scroll, its tabs with the
  // folders and splits among them, the active one kept in view (ui/tabInView.js), and at the foot the extensions, the Spaces, New Space
  // and Settings. Its right edge drags to resize it.
  let { onaddress, oncopy, onnew, onclosebar } = $props();

  const tab = $derived(activeTab(state));
  const host = $derived(g.hostOf(tab.url) || tab.url);
  // A site's address shows whole, its host in full ink and the rest muted, or the site's name
  // alone as a setting has it (docs/ux-guide.md, "The address at rest").
  const parts = $derived(tab.url ? shownParts(tab.url, !!state.prefs.addressSiteOnly) : null);
  const said = $derived(parts && !state.prefs.addressSiteOnly ? shownAddress(tab.url) : host);
  // Dangerous for a site the dangerous sites' lists name, opened anyway, or Not secure: the
  // warning alone at the field's start, in --danger, the word in its tooltip and in the field's
  // name. The narrow field has no room for the word beside a whole address: with it, the host
  // was cut at its end (ux, 2026-12-07).
  const marked = $derived(siteMark(tab));
  const space = $derived(g.space());
  const favorites = $derived(g.favorites());
  const pins = $derived(g.pins());
  const rows = $derived(pinRows(pins, (p) => p.tab?.id === state.active));
  $effect(() => g.nameNewFolder(state.pins));

  // A name typed over a pin's or a folder's: Return or leaving the box keeps it, Escape the
  // old one.
  function named(pin, text) {
    if (g.ui.naming !== pin.id) return;
    g.ui.naming = null;
    if (text.trim() && text.trim() !== pin.title) renamePin(pin.id, text);
  }
  function focusAll(box) {
    box.focus();
    box.select();
  }
  const entries = $derived(g.listing());
  let menuButton;

  function openMenu(e, label, items) {
    e.preventDefault();
    g.ui.menu = { x: e.clientX, y: e.clientY, label, items };
  }

  // What a closed folder still shows is the entry the person is on, a split whole; the tabs of
  // the rest are hidden, and its sound mark is for those.
  const tabsIn = (child) => (child.kind === 'tab' ? [child.tab] : child.tabs);
  const shows = (child) => tabsIn(child).some((t) => t.id === state.active);
  const hiddenIn = (children) => children.filter((c) => !shows(c)).flatMap(tabsIn).map((t) => ({ tab: t, label: tabLabel(t) }));
  const hiddenPins = (folder) =>
    pinsIn(pins, folder)
      .filter((p) => p.tab && p.tab.id !== state.active)
      .map((p) => ({ tab: p.tab, label: p.named ? p.title : tabLabel(p.tab) }));

  function toggle(group) {
    send({ t: 'editGroup', group: group.id, collapsed: !group.collapsed });
  }

  // The edge: a drag sets the width, from the least to 400; a double press puts it back to 240,
  // or the least.
  let resizing = null;
  function grab(e) {
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    resizing = { from: e.clientX, width: g.sidebarWidth() };
  }
  function move(e) {
    if (resizing) g.win.width = Math.round(Math.min(400, Math.max(g.leastWidth(), resizing.width + e.clientX - resizing.from)));
  }
  function release() {
    if (!resizing) return;
    resizing = null;
    g.save();
  }
</script>

{#snippet entry(e, depth)}
  {#if e.kind === 'tab'}
    <TabRow tab={e.tab} {depth} />
  {:else if e.kind === 'split'}
    <div class="split" style:margin-left="{depth * 20}px" class:active={e.tabs.some((t) => t.id === state.active)}>
      <span class="split-icon" title="Split View"><Icon name="split" size={14} /></span>
      {#each e.tabs as t (t.id)}
        <div
          class="part"
          class:on={t.id === state.active}
          role="tab"
          tabindex="0"
          data-tab={t.id}
          aria-selected={t.id === state.active}
          title={tabLabel(t)}
          onclick={() => send({ t: 'activateTab', id: t.id })}
          onkeydown={(ev) => ev.key === 'Enter' && send({ t: 'activateTab', id: t.id })}
          oncontextmenu={(ev) => openMenu(ev, tabLabel(t), tabMenu(t))}
        >
          <span class="icon"><Favicon tab={t} size={14} /><SoundBadge tab={t} narrow /></span>
          <span class="label">{tabLabel(t)}</span>
          <SoundMark tab={t} />
          <button class="g-icon x" aria-label="Close {tabLabel(t)}" onclick={(ev) => (ev.stopPropagation(), g.closeTab(t))}><Icon name="close" size={12} /></button>
        </div>
      {/each}
    </div>
  {:else}
    {@const group = e.group}
    <div class="folded">
      <button
        class="g-row folder"
        style:padding-left="{4 + depth * 20}px"
        aria-expanded={!group.collapsed}
        title={group.name || 'Folder'}
        onclick={() => toggle(group)}
        oncontextmenu={(ev) => openMenu(ev, group.name || 'Folder', folderMenu(group))}
      >
        <span class="chevron"><Icon name={group.collapsed ? 'chevronRight' : 'chevronDown'} size={14} /></span>
        <span class="folder-icon" style:color={paint(group.color)}><Icon name="folder" /></span>
        <span class="label">{group.name || 'Folder'}</span>
      </button>
      {#if group.collapsed}<SoundMark hidden={hiddenIn(e.children)} />{/if}
    </div>
    {#each e.children as child (child.key)}
      <!-- A closed folder still shows its active tab under it. -->
      {#if !group.collapsed || shows(child)}
        {@render entry(child, depth + 1)}
      {/if}
    {/each}
  {/if}
{/snippet}

<aside class="sidebar" use:shell style:width="{g.sidebarWidth()}px" onpointerdowncapture={() => g.ui.bar && onclosebar()}>
  <div class="top" class:mac={state.platform === 'mac'} use:drag style:padding-left={controlSpace(state).left}>
    <span class="gap"></span>
    <button class="g-icon" aria-label="Hide Sidebar" title={hint('Hide Sidebar', 'arshell.sidebar')} onclick={() => g.showSidebar(false)}><Icon name="sidebar" /></button>
    <Nav />
    <!-- Off the Mac, the window's own buttons, until Curve has a Linux frame of its own. -->
    <WindowButtons />
  </div>

  <div class="address">
    <button class="field" aria-haspopup="dialog" aria-label="Address bar, {marked ? `${marked}, ` : ''}{said || 'empty'}" title={hint('Search or enter an address', 'address.focus')} onclick={onaddress}>
      {#if marked}<span class="marked" title={marked}><Icon name="warn" size={14} /></span>{/if}
      {#if parts}<span class="where"><AddressShown {parts} /></span>{:else}<span class="host">{host || 'Search or enter an address'}</span>{/if}
    </button>
    {#if tab.url}
      <span class="tools">
        <PasswordKey />
        <button class="g-icon" aria-label="Copy Address" title={hint('Copy Address', 'arshell.copyAddress')} onclick={oncopy}><Icon name="link" /></button>
      </span>
    {/if}
  </div>

  {#if favorites.length}
    <div class="favorites" role="group" aria-label="Favorites">
      {#each favorites as fav (fav.url)}
        {@const open = g.favoriteTab(fav)}
        <button
          class="fav"
          class:active={open && open.id === state.active}
          aria-label="Favorite {fav.title || fav.url}"
          title={fav.title || fav.url}
          onclick={() => g.openFavorite(fav)}
          oncontextmenu={(e) => openMenu(e, fav.title || fav.url, favoriteMenu(fav))}
        >
          <span class="icon"><Favicon tab={fav} size={20} />{#if open}<SoundBadge tab={open} />{/if}</span>
          {#if open}<span class="dot"></span>{/if}
        </button>
      {/each}
    </div>
  {/if}

  <div class="space-head">
    <span class="space-dot" style:background={paint(space.color)}></span>
    <span class="label">{space.name}</span>
    <button
      bind:this={menuButton}
      class="g-icon"
      aria-label="Space menu"
      aria-haspopup="menu"
      aria-expanded={g.ui.menu?.label === space.name + ' menu'}
      onclick={() => (g.ui.menu = { anchor: menuButton, label: space.name + ' menu', items: spaceMenu(space) })}
    ><Icon name="more" /></button>
  </div>

  <div class="list" use:tabInView role="tablist" aria-label="Tabs in {space.name}" aria-orientation="vertical">
    {#each rows as r (r.key)}
      {@const p = r.pin}
      {@const inset = pinIndent(r.depth, 20)}
      {#if r.empty}
        <div class="g-row empty" style:padding-left="{8 + inset}px">Empty</div>
      {:else if g.ui.naming === p.id}
        <div class="g-row naming" data-pin={p.isFolder ? undefined : p.id} data-pin-folder={p.isFolder ? p.id : undefined} style:padding-left="{(p.isFolder ? 4 : 8) + inset}px">
          {#if p.isFolder}
            <span class="chevron"><Icon name={p.closed ? 'chevronRight' : 'chevronDown'} size={14} /></span>
            <span class="folder-icon"><Icon name="folder" /></span>
          {:else}<Favicon tab={p.tab || p} />{/if}
          <input
            use:focusAll
            type="text"
            aria-label="Name"
            maxlength="200"
            value={p.title}
            onkeydown={(e) => {
              if (e.key === 'Enter') named(p, e.currentTarget.value);
              else if (e.key === 'Escape') g.ui.naming = null;
            }}
            onblur={(e) => named(p, e.currentTarget.value)}
          />
        </div>
      {:else if p.isFolder}
        <div class="folded">
          <button
            class="g-row folder"
            data-pin-folder={p.id}
            style:padding-left="{4 + inset}px"
            aria-expanded={!p.closed}
            title={p.title}
            onclick={() => closePinFolder(p.id, !p.closed)}
            oncontextmenu={(e) => openMenu(e, p.title, pinFolderMenu(p))}
          >
            <span class="chevron"><Icon name={p.closed ? 'chevronRight' : 'chevronDown'} size={14} /></span>
            <span class="folder-icon"><Icon name="folder" /></span>
            <span class="label">{p.title}</span>
          </button>
          {#if p.closed}<SoundMark hidden={hiddenPins(p.id)} />{/if}
        </div>
      {:else if p.tab}
        <div class="pinned" data-pin={p.id}><TabRow tab={p.tab} depth={r.depth} name={p.named ? p.title : ''} /></div>
      {:else}
        <div class="g-row unloaded" data-pin={p.id} style:padding-left="{8 + inset}px" role="button" tabindex="0" title={p.title || p.url} onclick={() => openPin(p.id)} onkeydown={(e) => e.key === 'Enter' && openPin(p.id)} oncontextmenu={(e) => openMenu(e, p.title || p.url, pinMenu(p))}>
          <Favicon tab={p} />
          <span class="label">{p.title || p.url}</span>
          <button class="g-icon x" aria-label="Unpin {p.title || p.url}" title="Unpin" onclick={(e) => (e.stopPropagation(), unpin(p.id))}><Icon name="close" size={14} /></button>
        </div>
      {/if}
    {/each}
    {#if pins.length}<div class="divider" role="separator"></div>{/if}
    <button class="g-row new" data-over-tabs title={hint('New Tab', 'tab.new')} onclick={onnew}><Icon name="plus" /><span class="label">New Tab</span></button>
    {#each entries as e (e.key)}
      {@render entry(e, 0)}
    {/each}
  </div>

  {#if state.update?.phase === 'ready'}
    <button class="g-row notice" onclick={() => send({ t: 'relaunch' })}><Icon name="update" /><span class="label">{state.update.version ? `Relaunch to update to ${state.update.version}` : 'Relaunch to update'}</span></button>
  {/if}
  {#if state.crashLog}
    <div class="g-row notice">
      <Icon name="warn" /><span class="label" title={state.crashLog}>Crashed last time</span>
      <button class="g-icon" aria-label="Details" title="Details" onclick={() => send({ t: 'crashDetails' })}><Icon name="more" size={14} /></button>
      <button class="g-icon" aria-label="Dismiss" onclick={() => send({ t: 'dismissCrash' })}><Icon name="close" size={14} /></button>
    </div>
  {/if}

  <div class="foot">
    {#if extensionsBuilt}<Extensions extensions={state.extensions} />{/if}
    <div class="spaces" role="group" aria-label="Spaces">
      {#each g.spaces() as s, i (s.id)}
        <button
          class="g-icon space"
          class:on={s.id === space.id}
          aria-label="Space {s.name}"
          aria-pressed={s.id === space.id}
          title={hint(s.name, i < 9 ? 'arshell.space' + (i + 1) : '')}
          onclick={() => g.showSpace(s.id)}
          oncontextmenu={(e) => openMenu(e, s.name, spaceMenu(s))}
        ><span class="space-dot" style:background={paint(s.color)}></span></button>
      {/each}
    </div>
    <button class="g-icon" aria-label="New Space" title={hint('New Space', 'arshell.newSpace')} onclick={newSpace}><Icon name="plus" /></button>
    <Downloads />
    <button class="g-icon" aria-label="Settings" title={hint('Settings', 'app.settings')} onclick={() => send({ t: 'run', text: 'app.settings' })}><Icon name="gear" /></button>
  </div>
</aside>
<div class="edge" use:shell role="separator" aria-orientation="vertical" aria-label="Resize sidebar" onpointerdown={grab} onpointermove={move} onpointerup={release} onpointercancel={release} ondblclick={() => ((g.win.width = 240), g.save())}></div>

<style>
  .icon {
    position: relative;
    flex: none;
    display: grid;
  }

  .part {
    container: tab / inline-size;
  }

  /* A part of a split's row under 96px has the badge for the button. */
  @container tab (width < 88px) {
    .part :global(.sound-mark) {
      display: none;
    }

    .part :global(.sound-badge.narrow) {
      display: grid;
    }
  }

  .sidebar {
    flex: none;
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-height: 0;
    padding: 8px 0 8px 8px;
    box-sizing: border-box;
    background: var(--g-frame);
  }

  .edge {
    flex: none;
    width: 4px;
    background: var(--g-frame);
    cursor: col-resize;
  }

  .top {
    display: flex;
    align-items: center;
    gap: 2px;
    height: 28px;
    margin-top: -2px;
  }

  /* The Mac puts its window buttons 26px down (engine/browser/window_mac.mm, "An empty unified
     toolbar"), and the row's icons are level with them: 8px of padding, less 2, and half of
     40. In full screen too, with the buttons gone, so nothing moves. */
  .top.mac {
    height: 40px;
    margin-bottom: -4px;
  }

  .gap {
    flex: 1;
  }

  .address {
    position: relative;
    display: flex;
    align-items: center;
  }

  .field {
    flex: 1;
    min-width: 0;
    height: 36px;
    padding: 0 36px 0 12px;
    border: 0;
    border-radius: 8px;
    background: var(--g-field);
    color: var(--g-ink);
    font: inherit;
    text-align: left;
  }

  .field:hover {
    background: var(--g-row-hover);
  }

  .field:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }

  .field:has(.marked, .where) {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  /* The address, drawn over its own room in the field. */
  .where {
    position: relative;
    flex: 1;
    min-width: 0;
    align-self: stretch;
  }

  .marked {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--danger);
  }

  .host {
    display: block;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* Copy Address, and before it the key while a password waits to be saved. */
  .tools {
    position: absolute;
    right: 4px;
    display: flex;
  }

  .address:has(:global([data-password-key], [data-site-passwords-key])) .field {
    padding-right: 64px;
  }

  .favorites {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 8px;
  }

  .fav {
    position: relative;
    display: grid;
    place-items: center;
    height: 44px;
    padding: 0;
    border: 0;
    border-radius: 8px;
    background: var(--g-tile);
  }

  .fav:hover {
    background: var(--g-row-hover);
  }

  .fav.active {
    background: var(--g-row-active);
  }

  .fav .dot {
    position: absolute;
    bottom: 5px;
    width: 4px;
    height: 4px;
    border-radius: 50%;
    background: var(--g-icon);
  }

  .space-head {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding-left: 8px;
    font-weight: 600;
  }

  .space-head .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .space-dot {
    flex: none;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    box-shadow: 0 0 0 1px var(--g-line);
  }

  /* A layer of its own, so New Tab's z-index is over the tabs only, not over the menus. */
  .list {
    isolation: isolate;
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin-top: -4px;
    overflow: hidden auto;
    scrollbar-width: none;
  }

  .list > :global(*) {
    flex: none;
  }

  /* A folder's row, and while it is closed the mark for the sound of the tabs it hides, over
     the row's end: a button can't hold another. */
  .folded {
    position: relative;
    display: flex;
  }

  .folded > .folder {
    flex: 1;
    min-width: 0;
  }

  .folded > :global(.sound-mark) {
    position: absolute;
    top: 4px;
    right: 4px;
  }

  .folded:has(> :global(.sound-mark)) .label {
    margin-right: 28px;
  }

  .empty {
    color: var(--g-ink-muted);
  }

  .empty:hover {
    background: none;
  }

  .naming input {
    flex: 1;
    min-width: 0;
    height: 24px;
    margin-left: -6px;
    padding: 0 5px;
    border: 1px solid var(--accent);
    border-radius: 4px;
    outline: none;
    background: var(--surface);
    color: var(--text);
    font: inherit;
  }

  .unloaded:not(:hover, :focus-within) .x {
    display: none;
  }

  .x {
    width: 24px;
    height: 24px;
    color: inherit;
  }

  .divider {
    height: 1px;
    margin: 6px 8px;
    background: var(--g-line);
  }

  /* At the top of the list once the pinned tabs over it have scrolled away, the tabs under
     it going behind: solid, its hover drawn over the frame. */
  .new {
    position: sticky;
    top: 0;
    z-index: 1;
    color: var(--g-ink-muted);
    background: var(--g-frame);
  }

  .list > .new:hover {
    background: linear-gradient(var(--g-row-hover), var(--g-row-hover)), var(--g-frame);
  }

  .chevron,
  .folder-icon {
    display: grid;
    place-items: center;
  }

  .chevron {
    color: var(--g-icon);
    width: 16px;
  }

  /* A split: one row, a part for each of its tabs. */
  .split {
    display: flex;
    align-items: center;
    gap: 2px;
    height: 32px;
    padding: 0 4px 0 8px;
    border-radius: 8px;
  }

  .split.active {
    background: var(--g-row-active);
    color: var(--g-active-ink);
  }

  .split-icon {
    display: grid;
    place-items: center;
    color: var(--g-icon);
  }

  .part {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 2px 0 6px;
    border-radius: 6px;
    white-space: nowrap;
  }

  .part + .part {
    box-shadow: -1px 0 0 var(--g-line);
  }

  .part:hover {
    background: var(--g-row-hover);
  }

  .part.on {
    font-weight: 600;
  }

  .part .label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .part:not(:hover) .x {
    display: none;
  }

  .part .x {
    width: 20px;
    height: 20px;
  }

  .notice {
    color: var(--g-ink);
    background: var(--g-tile);
  }

  .foot {
    display: flex;
    align-items: center;
    gap: 2px;
    height: 28px;
  }

  .spaces {
    flex: 1;
    min-width: 0;
    display: flex;
    justify-content: center;
    gap: 4px;
    overflow: hidden;
  }

  .space.on {
    background: var(--g-row-active);
  }
</style>
