<script>
  import { hostName } from '@/names.js';
  import { siteMark } from '@/sdk/sites.js';
  import { webAppReturn } from '@/sdk/webapps.js';
  import { shell } from '@/sdk/svelte.svelte.js';
  import Icon from './Icon.svelte';

  // The slim bar over an installed app's page while it shows another site, as when signing in
  // (docs/web-apps.md, "On Android, in the one window"): that site's host, as the address field
  // would have it, and a close that goes back to the app. The page's own title never shows, as a
  // site could call itself anything.
  let { tab, name } = $props();

  const host = $derived.by(() => {
    try {
      return hostName(tab.url);
    } catch {
      return tab.url;
    }
  });
  const mark = $derived(siteMark(tab));
</script>

<header use:shell class="app-bar">
  <button type="button" aria-label="Back to {name}" onclick={webAppReturn}><Icon name="close" /></button>
  {#if mark}<span class="mark"><Icon name="warn" size={16} />{mark}</span>{/if}
  <!-- Cut at its start: the end of a host is whose it is. -->
  <span class="host"><bdi>{host}</bdi></span>
</header>

<style>
  .app-bar {
    display: flex;
    align-items: center;
    gap: 8px;
    flex: none;
    height: 48px;
    padding-right: 16px;
    background: var(--bar);
    border-bottom: 1px solid var(--line);
    font-size: calc(15rem / 16);
  }

  button {
    flex: none;
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--text);
  }

  .mark {
    flex: none;
    display: flex;
    align-items: center;
    gap: 4px;
    color: var(--danger);
  }

  .host {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    direction: rtl;
    text-align: left;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
