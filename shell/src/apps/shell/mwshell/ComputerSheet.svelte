<script>
  import { untrack } from 'svelte';
  import { answerDialog, answerPasskey, focusPage, send, sheetDialog, state as go } from '@/sdk/svelte.svelte.js';
  import Sheet from './Sheet.svelte';

  // A computer's passkey request, from its QR code (docs/passkeys.md, The sheet): a dialog
  // of no tab, as one bottom sheet from the scan to the end. Go words each step, and this
  // draws it in the sheet that is up. Swiped down, or the back key, is the step's Cancel; a
  // tap beside it does nothing, as the person's eyes are on the computer.
  const dialog = $derived(sheetDialog(go));
  const step = $derived(dialog?.passkey);
  // Where the site sits in the words, set in bold; -1 for none.
  const hostAt = $derived(dialog?.host ? dialog.message.indexOf(dialog.host) : -1);
  const letter = $derived((dialog?.host || '').slice(0, 1).toUpperCase());

  // The keyboard is the sheet's while it is up, and the page's again after it.
  const up = $derived(!!dialog);
  $effect(() => {
    if (!up) return;
    send({ t: 'focusShell' });
    return () => untrack(focusPage);
  });

  const answer = (yes) => dialog && answerDialog(dialog.id, yes);
</script>

{#if dialog}
  <Sheet label={dialog.title} beside={false} onclose={() => answer(false)}>
    <div class="step">
      {#if step.busy}<div class="wait" role="progressbar" aria-label={dialog.title}><i></i></div>{/if}
      <h2 aria-live="polite">{dialog.title}</h2>
      {#if dialog.message}
        <p>
          {#if hostAt >= 0}{dialog.message.slice(0, hostAt)}<b>{dialog.host}</b>{dialog.message.slice(hostAt + dialog.host.length)}{:else}{dialog.message}{/if}
        </p>
      {/if}
      {#if step.accounts}
        <div class="accounts">
          {#each step.accounts as account, i (i)}
            <button type="button" class="account" onclick={() => answerPasskey(dialog.id, 'account', String(i))}>
              <span class="letter" aria-hidden="true">{letter}</span>
              <span class="who">
                <span class="name" class:unnamed={account.unnamed}>{account.title}</span>
                {#if account.secondary}<span class="name secondary">{account.secondary}</span>{/if}
              </span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
    {#snippet foot()}
      <div class="buttons">
        {#if dialog.cancel}<button type="button" class="text-button" onclick={() => answer(false)}>{dialog.cancel}</button>{/if}
        {#if dialog.ok}<button type="button" class="text-button primary" onclick={() => answer(true)}>{dialog.ok}</button>{/if}
      </div>
    {/snippet}
  </Sheet>
{/if}

<style>
  .step {
    padding: 0 20px;
    color: var(--text);
  }

  h2 {
    margin: 4px 0 8px;
    font-size: calc(17rem / 16);
    line-height: calc(24rem / 16);
    font-weight: 600;
    overflow-wrap: anywhere;
  }

  p {
    margin: 0;
    color: var(--muted);
    font-size: calc(15rem / 16);
    line-height: calc(22rem / 16);
    overflow-wrap: anywhere;
  }

  /* A piece that moves along a thin bar while the computer is looked for. */
  .wait {
    height: 3px;
    margin-bottom: 12px;
    border-radius: 2px;
    background: var(--accent-soft);
    overflow: hidden;
  }

  .wait i {
    display: block;
    width: 38%;
    height: 100%;
    border-radius: 2px;
    background: var(--accent);
    animation: along 1.4s linear infinite;
  }

  @keyframes along {
    from { transform: translateX(-100%); }
    to { transform: translateX(264%); }
  }

  @media (prefers-reduced-motion: reduce) {
    .wait i {
      animation: none;
      margin-left: 31%;
    }
  }

  /* The site's passkeys here: a hairline round them and between them, each a 56px row. */
  .accounts {
    margin-top: 12px;
    border: 1px solid var(--line);
    border-radius: 8px;
    overflow: hidden;
  }

  .account {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 56px;
    padding: 8px 12px;
    box-sizing: border-box;
    border: 0;
    background: none;
    color: var(--text);
    font: inherit;
    font-size: calc(15rem / 16);
    text-align: left;
  }

  .account + .account {
    border-top: 1px solid var(--line);
  }

  .letter {
    flex: none;
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 6px;
    background: var(--accent-soft);
    color: var(--accent);
    font-size: calc(14rem / 16);
    font-weight: 600;
  }

  .who {
    min-width: 0;
    display: flex;
    flex-direction: column;
  }

  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .secondary,
  .unnamed {
    color: var(--muted);
  }

  .secondary {
    font-size: calc(13rem / 16);
  }

  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    padding: 16px 20px 8px;
  }

  .buttons button {
    min-width: 64px;
    height: 48px;
    padding: 0 16px;
    font-size: calc(15rem / 16);
  }
</style>
