<script>
  import { tabLabel } from '@/sdk/svelte.svelte.js';
  import Mark from './Mark.svelte';

  // A tab's favicon, or while it has none its site's letter tile, in the colour the site has
  // everywhere (tint.js), or for a tab with no site the first letter of its label on the
  // accent's tint.
  let { tab, size = 20 } = $props();
</script>

{#if tab.favicon}
  <img src={tab.favicon} alt="" width={size} height={size} />
{:else if tab.url}
  <Mark url={tab.url} title={tabLabel(tab)} {size} />
{:else}
  <span class="letter" style:width="{size}px" style:height="{size}px" style:font-size="{Math.round(size * 0.6)}px">{tabLabel(tab).slice(0, 1).toUpperCase()}</span>
{/if}

<style>
  img {
    flex: none;
    object-fit: contain;
  }

  .letter {
    flex: none;
    display: grid;
    place-items: center;
    border-radius: 4px;
    background: var(--accent-soft);
    color: var(--text);
    font-weight: 600;
    line-height: 1;
  }
</style>
