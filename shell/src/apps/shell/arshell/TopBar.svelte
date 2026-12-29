<script>
  import WindowButtons from '@/ui/WindowButtons.svelte';
  import { activeTab, controlSpace, drag, send, shell, state, tabLabel } from '@/sdk/svelte.svelte.js';
  import { siteMark } from '@/sdk/sites.js';
  import { shownAddress, shownParts } from '@/names.js';
  import AddressShown from '@/ui/AddressShown.svelte';
  import Downloads from './Downloads.svelte';
  import Icon from './Icon.svelte';
  import PasswordKey from './PasswordKey.svelte';
  import Nav from './Nav.svelte';
  import * as g from './arshell.svelte.js';
  import { hint } from './hint.js';

  // With the sidebar hidden, a slim bar over the page keeps the window's buttons off it:
  // Show Sidebar, the navigation, and the address in the middle. Its gaps drag the window.
  let { onaddress, oncopy } = $props();
  const tab = $derived(activeTab(state));
  // One of our own pages has a name, and no address to copy.
  const host = $derived(tab.page ? tabLabel(tab) : g.hostOf(tab.url) || tab.url);
  // A site's address shows whole, its host in full ink and the rest muted, or the site's name
  // alone as a setting has it (docs/ux-guide.md, "The address at rest").
  const parts = $derived(tab.url ? shownParts(tab.url, !!state.prefs.addressSiteOnly) : null);
  const said = $derived(parts && !state.prefs.addressSiteOnly ? shownAddress(tab.url) : host);
  // Dangerous or Not secure, as the sidebar's field says it.
  const marked = $derived(siteMark(tab));
</script>

<div class="topbar ui-behind" class:mac={state.platform === 'mac'} use:shell use:drag style:padding-left={controlSpace(state).left} style:padding-right={controlSpace(state).right}>
  <button class="g-icon" aria-label="Show Sidebar" title={hint('Show Sidebar', 'arshell.sidebar')} onclick={() => g.showSidebar(true)}><Icon name="sidebar" /></button>
  <Nav />
  <span class="gap"></span>
  <button class="field" aria-haspopup="dialog" aria-label="Address bar, {marked ? `${marked}, ` : ''}{said || 'empty'}" onclick={onaddress}>{#if marked}<span class="marked"><Icon name="warn" size={14} />{marked}</span>{/if}{#if parts}<span class="where"><AddressShown {parts} /></span>{:else}{host || 'Search or enter an address'}{/if}</button>
  <PasswordKey />
  {#if tab.url && !tab.page}<button class="g-icon" aria-label="Copy Address" onclick={oncopy}><Icon name="link" /></button>{/if}
  <span class="gap"></span>
  <button class="g-icon" aria-label="New Tab" title={hint('New Tab', 'tab.new')} onclick={() => send({ t: 'newTab', workspace: g.spaceId() })}><Icon name="plus" /></button>
  <Downloads />
  <button class="g-icon" aria-label="Settings" onclick={() => send({ t: 'run', text: 'app.settings' })}><Icon name="gear" /></button>
  <WindowButtons />
</div>

<style>
  .topbar {
    flex: none;
    display: flex;
    align-items: center;
    gap: 2px;
    height: 36px;
    padding-top: 4px;
    background: var(--g-frame);
  }

  /* Level with the Mac's window buttons, 26px down, as the sidebar's row is. */
  .topbar.mac {
    box-sizing: border-box;
    height: 48px;
  }

  .gap {
    flex: 1;
  }

  .field {
    width: min(420px, 50%);
    height: 28px;
    padding: 0 12px;
    border: 0;
    border-radius: 8px;
    background: var(--g-field);
    color: var(--g-ink);
    font: inherit;
    text-align: center;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .marked {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    margin-right: 6px;
    color: var(--danger);
    vertical-align: middle;
  }

  /* A site's address, centred in its own room in the field, after the warning if any. */
  .field:has(.where) {
    display: flex;
    align-items: center;
  }
  .where {
    position: relative;
    flex: 1;
    min-width: 0;
    align-self: stretch;
  }
  .where :global(.address-shown) {
    justify-content: center;
  }

  .field:hover {
    background: var(--g-row-hover);
  }
</style>
