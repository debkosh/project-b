<script>
  import { activeTab, state as go } from '@/sdk/svelte.svelte.js';
  import { saveOfferFor } from '@/sdk/passwords.js';
  import PasswordSavePanel from '@/ui/PasswordSavePanel.svelte';
  import Icon from './Icon.svelte';

  // The offer to save a password just signed in with, for the tab shown (docs/password-
  // autofill.md): a key at the address, whose panel opens as the offer comes and hangs
  // under it. Escape or a press outside closes the panel; the key brings it back, until the
  // offer is answered.
  let { class: cls = '' } = $props();
  const offer = $derived(saveOfferFor(go, activeTab(go)?.id));
  const offerId = $derived(offer?.id);
  let open = $state(false);
  let key = $state();
  let at = $state({ left: 0, top: 0 });
  $effect(() => {
    open = !!offerId;
  });
  // Under the key, its right edge at the key's, 8px inside the window.
  $effect(() => {
    if (!open || !key) return;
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
      <div class="save" style:left="{at.left}px" style:top="{at.top}px">
        <PasswordSavePanel {offer} onclose={() => (open = false)} />
      </div>
    {/key}
  {/if}
{/if}

<style>
  /* In the accent while its offer waits, as every shell's key is. */
  button.g-icon.waiting {
    color: var(--accent);
  }

  .save {
    position: fixed;
    z-index: 40;
  }
</style>
