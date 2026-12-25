<script>
  import { tabLabel } from '@/sdk/svelte.svelte.js';
  import { asleep } from '@/sdk/sleep.js';
  import { siteHost } from '@/ui/tint.js';

  // A tab's or a saved address's icon: its favicon, else its site's first letter on the
  // accent's tint, so a site has one letter whatever its page is called. An empty tab and our
  // own pages are of no site, and have their label's.
  let { tab, size = 16 } = $props();
  const letter = $derived((/^https?:/.test(tab.url) ? siteHost(tab.url) : tab.title || tabLabel(tab)).slice(0, 1).toUpperCase());
</script>

{#if tab.favicon}
  <img class:tab-asleep={asleep(tab)} src={tab.favicon} alt="" width={size} height={size} />
{:else}
  <span class="letter" class:tab-asleep={asleep(tab)} style:width="{size}px" style:height="{size}px" style:font-size="{Math.round(size * 0.62)}px">{letter}</span>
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
    background: var(--accent-fill);
    color: var(--on-accent);
    font-weight: 600;
    line-height: 1;
  }
</style>
