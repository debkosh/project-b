<script>
  import { state as go } from '@/sdk/svelte.svelte.js';
  import { saveOfferFor } from '@/sdk/passwords.js';
  import PasswordSavePanel from '@/ui/PasswordSavePanel.svelte';

  // The offer to save a password just signed in with, for tab (docs/password-autofill.md):
  // a word at the address, as Site is, whose panel opens as the offer comes and hangs under
  // it, square and flat. Escape or a press outside closes the panel; the word brings it
  // back, until the offer is answered.
  let { tab } = $props();
  const offer = $derived(saveOfferFor(go, tab?.id));
  const offerId = $derived(offer?.id);
  let open = $state(false);
  let key = $state();
  let at = $state({ left: 0, top: 0 });
  $effect(() => {
    open = !!offerId;
  });
  // Under the word, its right edge at the word's, 8px inside the window.
  $effect(() => {
    if (!open || !key) return;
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
      <div class="panel" style:left="{at.left}px" style:top="{at.top}px">
        <PasswordSavePanel {offer} onclose={() => (open = false)} />
      </div>
    {/key}
  {/if}
{/if}

<style>
  .save {
    font: 12px var(--mono);
    color: var(--accent);
  }

  .panel {
    position: fixed;
    z-index: 40;
  }

  /* Square and flat, as everything here is. */
  .panel :global(.ui-password-save) {
    border-radius: 0;
    box-shadow: none;
  }
</style>
