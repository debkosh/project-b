<script>
  import { focusPage, shell } from '@/sdk/svelte.svelte.js';
  import { runNotice } from '@/sdk/notice.js';
  import Icon from './Icon.svelte';

  // Over a page that failed, crashed, was blocked or has a bad certificate, which otherwise
  // shows blank: Go's notice (docs/daily-driver.md), its sentence, its second line and its
  // actions as buttons, the primary one first. A failed or crashed page's Details is one of
  // Go's actions, which opens its report in a tab (docs/crash-and-error-reports.md).
  let { tab } = $props();
  const notice = $derived(tab.notice);

  function run(id) {
    runNotice(tab, id);
    if (id !== 'back') focusPage();
  }
</script>

<div class="notice" use:shell role="alert" data-kind={notice.kind}>
  <span class="mark"><Icon name={notice.kind === 'crashed' ? 'reload' : 'warn'} size={32} /></span>
  <p class="said">{notice.title}</p>
  {#if notice.detail}<p class="code">{notice.detail}</p>{/if}
  {#if notice.actions.length}
    <div class="actions">
      {#each notice.actions as a (a.id)}
        <button class="text-button" class:primary={a.primary} class:quiet={!a.primary} onclick={() => run(a.id)}>{a.title}</button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .notice {
    position: absolute;
    inset: 0;
    z-index: 2;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 8px;
    padding: 24px;
    background: var(--bar);
    color: var(--text);
    text-align: center;
  }

  .mark {
    color: var(--muted);
  }

  [data-kind='certificate'] .mark,
  [data-kind='unsafe'] .mark {
    color: var(--danger);
  }

  p {
    margin: 0;
    overflow-wrap: anywhere;
  }

  .said {
    font-size: calc(15 * var(--capped-rem) / 16);
    font-weight: 600;
  }

  .code {
    max-width: 320px;
    color: var(--muted);
    font-size: calc(12 * var(--capped-rem) / 16);
    line-height: 1.45;
  }

  /* The primary action has a line of its own, the width of a phone's; the quiet ones sit
     in a row under it, wrapping when they must. */
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
    width: 100%;
    max-width: 360px;
    margin-top: 12px;
  }

  .primary {
    flex: 1 0 100%;
  }

  /* The native Mobile shell's corner, 8: a text button's 6 at a phone's size. */
  button {
    height: 48px;
    padding: 0 12px;
    border-radius: 8px;
  }
</style>
