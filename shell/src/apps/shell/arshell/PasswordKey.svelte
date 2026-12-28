<script>
  import { activeTab, state as go } from '@/sdk/svelte.svelte.js';
  import { saveOfferFor } from '@/sdk/passwords.js';
  import { savedBadge, savedHere, savedWord } from '@/sdk/sitePasswords.js';
  import PasswordSavePanel from '@/ui/PasswordSavePanel.svelte';
  import SitePasswordsPanel from '@/ui/SitePasswordsPanel.svelte';
  import Icon from './Icon.svelte';

  // The key at the address (docs/password-autofill.md), for the tab shown. While an offer to
  // save a password just signed in with waits, it is in the accent and its panel opens as the
  // offer comes; Escape or a press outside closes the panel, and the key brings it back until
  // the offer is answered. Otherwise, while the site has saved logins, it carries their count
  // and opens the site's saved passwords. Either panel hangs under it, its right edge at the
  // key's, 8px inside the window.
  let { class: cls = '' } = $props();
  const tab = $derived(activeTab(go));
  const offer = $derived(saveOfferFor(go, tab?.id));
  const offerId = $derived(offer?.id);
  const saved = $derived(savedHere(go, tab?.id, offer));
  let open = $state(false);
  let savedOpen = $state(false);
  let key = $state();
  let at = $state({ left: 0, top: 0 });
  $effect(() => {
    open = !!offerId;
  });
  // Another tab, or a site with none, closes the site's panel.
  const tabId = $derived(tab?.id);
  $effect(() => {
    tabId;
    return () => (savedOpen = false);
  });
  $effect(() => {
    if (!saved) savedOpen = false;
  });
  $effect(() => {
    if (!(open || savedOpen) || !key) return;
    const r = key.getBoundingClientRect();
    at = { left: Math.max(8, Math.min(r.right - 340, innerWidth - 340 - 8)), top: r.bottom + 6 };
  });
</script>

{#if offer}
  <button
    bind:this={key}
    class="g-icon waiting {cls}"
    data-password-key
    aria-label={offer.update ? 'Update password' : 'Save password'}
    title={offer.update ? 'Update password' : 'Save password'}
    aria-expanded={open}
    onmousedown={(e) => e.preventDefault()}
    onclick={() => (open = !open)}><Icon name="key" /></button
  >
  {#if open}
    {#key offer.id}
      <div class="save ui-hang" style:left="{at.left}px" style:top="{at.top}px">
        <PasswordSavePanel {offer} onclose={() => (open = false)} />
      </div>
    {/key}
  {/if}
{:else if saved}
  <button
    bind:this={key}
    class="g-icon counted {cls}"
    data-site-passwords-key
    aria-label={savedWord(saved)}
    title={savedWord(saved)}
    aria-expanded={savedOpen}
    onmousedown={(e) => e.preventDefault()}
    onclick={() => (savedOpen = !savedOpen)}><Icon name="key" /><span class="ui-site-passwords-badge" aria-hidden="true">{savedBadge(saved)}</span></button
  >
  {#if savedOpen}
    {#key tab.id}
      <div class="save ui-hang" style:left="{at.left}px" style:top="{at.top}px">
        <SitePasswordsPanel {tab} onclose={() => (savedOpen = false)} />
      </div>
    {/key}
  {/if}
{/if}

<style>
  /* In the accent while its offer waits, as every shell's key is. */
  button.g-icon.waiting {
    color: var(--accent);
  }

  button.g-icon.counted {
    position: relative;
  }

  /* The panel in it scrolls, not this: its shadow shows. */
  .save {
    display: flex;
    flex-direction: column;
    overflow: visible;
    z-index: 40;
  }
</style>
