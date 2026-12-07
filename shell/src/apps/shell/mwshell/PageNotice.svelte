<script>
  import { focusPage, shell } from '@/sdk/svelte.svelte.js';
  import { noticeAnswers, runNotice } from '@/sdk/notice.js';
  import Icon from './Icon.svelte';

  // Over a page that failed, crashed, was blocked or has a bad certificate, which otherwise
  // shows blank: Go's notice (docs/daily-driver.md), its sentence, its second line and its
  // actions as buttons, the primary one first. A failed or crashed page's Details is one of
  // Go's actions, which opens its report in a tab (docs/crash-and-error-reports.md).
  // A certificate's notice has View certificate, which opens the certificate's sheet
  // (oncertificate, docs/cert-error-page.md); a wrong clock's has a clock for its mark.
  // A warning's answers, a certificate's, a clock's or any with a way past, stand one under
  // another: the safe one filled, the others in accent words, then View certificate, and
  // last the way past, Open anyway or Continue to site, in muted words, the quietest answer
  // (docs/ux-guide.md).
  let { tab, oncertificate } = $props();
  const notice = $derived(tab.notice);
  const answers = $derived(noticeAnswers(notice).filter((a) => a.id !== 'proceed'));
  const past = $derived(notice.actions.find((a) => a.id === 'proceed'));
  const stack = $derived(notice.kind === 'certificate' || notice.kind === 'clock' || !!past);
  const viewable = $derived(notice.kind === 'certificate' && !!tab.certificate && !!oncertificate);

  function run(id) {
    runNotice(tab, id);
    if (id !== 'back') focusPage();
  }
</script>

<div class="notice" use:shell role="alert" data-kind={notice.kind}>
  <span class="mark"><Icon name={notice.kind === 'crashed' ? 'reload' : notice.kind === 'clock' ? 'clock' : 'warn'} size={32} /></span>
  <p class="said">{notice.title}</p>
  {#if notice.detail}<p class="code">{notice.detail}</p>{/if}
  {#if notice.actions.length || viewable}
    <div class="actions" class:stack>
      {#each answers as a (a.id)}
        <button class="text-button" class:primary={a.primary} class:quiet={!a.primary} class:link={stack && !a.primary} onclick={() => run(a.id)}>{a.title}</button>
      {/each}
      {#if viewable}
        <button class="text-button link" data-notice-certificate onclick={oncertificate}>View certificate</button>
      {/if}
      {#if past}
        <button class="text-button quiet past" onclick={() => run(past.id)}>{past.title}</button>
      {/if}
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

  /* A warning's answers stand one under another, each the width of the first. */
  .stack {
    flex-direction: column;
    flex-wrap: nowrap;
    gap: 0;
  }

  /* flex: none, as the row's 100% basis would be a height in a column. */
  .stack button {
    flex: none;
    width: 100%;
  }

  .stack .primary {
    margin-bottom: 8px;
  }

  /* Its other answers and View certificate: accent words, no line or fill. */
  .link {
    border-color: transparent;
    background: none;
    color: var(--accent);
  }

  /* The way past a warning: muted words, last, the quietest answer. */
  .past {
    color: var(--muted);
  }

  /* The native Mobile shell's corner, 8: a text button's 6 at a phone's size. */
  button {
    height: 48px;
    padding: 0 12px;
    border-radius: 8px;
  }
</style>
