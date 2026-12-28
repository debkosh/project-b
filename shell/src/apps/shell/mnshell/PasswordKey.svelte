<script>
  import { state as go } from '@/sdk/svelte.svelte.js';
  import { saveOfferFor } from '@/sdk/passwords.js';
  import { savedBadge, savedHere, savedWord } from '@/sdk/sitePasswords.js';
  import PasswordSavePanel from '@/ui/PasswordSavePanel.svelte';
  import SitePasswordsPanel from '@/ui/SitePasswordsPanel.svelte';

  // A word at the address for tab's passwords (docs/password-autofill.md), as Site is. While
  // an offer to save a password just signed in with waits, it says Save password, in the
  // accent, and its panel opens as the offer comes; Escape or a press outside closes the
  // panel, and the word brings it back until the offer is answered. Otherwise, while the site
  // has saved logins, it says how many and opens the site's saved passwords. Either panel
  // hangs under it, square and flat. The count, as Standard's key, waits while the address is
  // being edited (editing).
  let { tab, editing = false } = $props();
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
  // Under the word, its right edge at the word's, 8px inside the window.
  $effect(() => {
    if (!(open || savedOpen) || !key) return;
    const r = key.getBoundingClientRect();
    at = { left: Math.max(8, Math.min(r.right - 340, innerWidth - 340 - 8)), top: r.bottom + 4 };
  });
</script>

{#if offer}
  <button
    bind:this={key}
    class="words save"
    data-password-key
    aria-label={offer.update ? 'Update password' : 'Save password'}
    title={offer.update ? 'Update password' : 'Save password'}
    aria-expanded={open}
    onmousedown={(e) => e.preventDefault()}
    onclick={() => (open = !open)}>{offer.update ? 'Update password' : 'Save password'}</button
  >
  {#if open}
    {#key offer.id}
      <div class="panel ui-hang" style:left="{at.left}px" style:top="{at.top}px">
        <PasswordSavePanel {offer} onclose={() => (open = false)} />
      </div>
    {/key}
  {/if}
{:else if saved && !editing}
  <button
    bind:this={key}
    class="words count"
    data-site-passwords-key
    aria-label={savedWord(saved)}
    title={savedWord(saved)}
    aria-expanded={savedOpen}
    onmousedown={(e) => e.preventDefault()}
    onclick={() => (savedOpen = !savedOpen)}>{saved === 1 ? '1 password' : `${savedBadge(saved)} passwords`}</button
  >
  {#if savedOpen}
    {#key tabId}
      <div class="panel ui-hang" style:left="{at.left}px" style:top="{at.top}px">
        <SitePasswordsPanel {tab} onclose={() => (savedOpen = false)} />
      </div>
    {/key}
  {/if}
{/if}

<style>
  .save {
    font: 12px var(--mono);
    color: var(--accent);
  }

  /* Site's look beside it, a pair of segments: ink while its panel is open. */
  .count {
    font: 12px var(--mono);
    color: var(--muted);
  }

  .count[aria-expanded='true'] {
    color: var(--text);
  }

  /* The panel in it scrolls, not this: its shadow shows. */
  .panel {
    display: flex;
    flex-direction: column;
    overflow: visible;
    z-index: 40;
  }

  /* Square and flat, as everything here is. */
  .panel :global(.ui-password-save),
  .panel :global(.ui-site-passwords),
  .panel :global(.ui-site-passwords-edit) {
    border-radius: 0;
    box-shadow: none;
  }
</style>
